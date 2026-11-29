-- Narrow name-resolution fixes; bodies sourced from canonical migration 0067.
-- Source SHA-256 ba0077b4a6f579e1286b9a5865930cc721417e3a3e7b9a3a867bad9dcb5cdd41
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_commerce.retail_display_lease_v1(t text,p text,r text,subject_until timestamptz,order_ids text[])RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE actor text=nullif(current_setting('dreamecho.principal_id',true),'');issued timestamptz;expiry timestamptz;member_until timestamptz;proof_until timestamptz;grant_until timestamptz;checkouts jsonb;actor_role_name text;
BEGIN
 PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,'read');issued=clock_timestamp();actor_role_name=CASE WHEN actor=p THEN'PLAYER'ELSE'OPERATOR'END;
 IF coalesce(cardinality(order_ids),0)>64 OR EXISTS(SELECT 1 FROM unnest(order_ids)id WHERE id IS NULL OR id!~'^de_purchase_[0-9a-hjkmnp-tv-z]{26}$')OR(SELECT count(DISTINCT id)FROM unnest(order_ids)id)<>coalesce(cardinality(order_ids),0)THEN RAISE EXCEPTION 'Bounded exact original order display identities required' USING ERRCODE='23514';END IF;
 SELECT max(m.valid_until)INTO member_until FROM dreamecho_identity.memberships m JOIN dreamecho_identity.session_controls c USING(tenant_id,principal_id,region)WHERE(m.tenant_id,m.principal_id,m.region,m.role_name)=(t,actor,r,actor_role_name)AND c.active AND m.authorization_version=c.authorization_version AND m.valid_until>issued;
 SELECT a.proof_expires_at INTO proof_until FROM dreamecho_operations.authority_continuity a WHERE(a.tenant_id,a.principal_id,a.region)=(t,actor,r)ORDER BY generation DESC LIMIT 1;
 expiry=least(issued+interval '15 seconds',subject_until,member_until,proof_until);IF actor<>p THEN grant_until=dreamecho_commerce.retail_finance_read_deadline_v1(t,p,r);IF grant_until IS NULL THEN RAISE EXCEPTION 'Current scoped retail read grant required' USING ERRCODE='42501';END IF;expiry=least(expiry,grant_until);END IF;
 IF subject_until IS NULL OR member_until IS NULL OR proof_until IS NULL OR expiry<=clock_timestamp()OR floor(extract(epoch FROM(expiry-issued))*1000)<1 THEN RAISE EXCEPTION 'Current finite subject/member/writer display authority required' USING ERRCODE='42501';END IF;
 IF(SELECT count(*)FROM dreamecho_commerce.retail_orders_v1 o WHERE(o.tenant_id,o.principal_id,o.region)=(t,p,r)AND o.order_id=ANY(order_ids))<>coalesce(cardinality(order_ids),0)THEN RAISE EXCEPTION 'Only actually read original orders receive display deadlines' USING ERRCODE='42501';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('orderId',o.order_id,'expiresAt',o.checkout_expires_at,'available',coalesce(o.state='OPEN'AND o.cancellation<>'cancelled'AND o.checkout_url<>''AND o.checkout_expires_at>issued,false))ORDER BY wanted.n),'[]'::jsonb)INTO checkouts FROM unnest(order_ids)WITH ORDINALITY wanted(id,n)JOIN dreamecho_commerce.retail_orders_v1 o ON(o.tenant_id,o.principal_id,o.region,o.order_id)=(t,p,r,wanted.id);
 RETURN jsonb_build_object('schemaVersion','1','tenantId',t,'ownerPrincipalId',p,'region',r,'ownerScopeHash',dreamecho_commerce.performance_owner_scope_hash(t,p,r),'issuedAt',issued,'expiresAt',expiry,'maxAgeMs',floor(extract(epoch FROM(expiry-issued))*1000),'checkouts',checkouts);
END $$;

CREATE OR REPLACE FUNCTION dreamecho_commerce.guard_performance_entitlement_event()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_controls%ROWTYPE; g dreamecho_commerce.performance_entitlement_events%ROWTYPE; j jsonb; now_ns numeric;
BEGIN
 IF TG_OP='INSERT'AND NEW.retail_event_id IS NOT NULL THEN
  PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'reconcile');
  IF dreamecho_commerce.retail_paid_event_valid_v1(NEW)IS NOT TRUE THEN RAISE EXCEPTION 'Exact signed retail payment and account predecessor required' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_account_controls account_control WHERE(account_control.tenant_id,account_control.principal_id,account_control.region)=(NEW.tenant_id,NEW.principal_id,NEW.region)AND account_control.entitlement_revision=NEW.entitlement_revision-1)THEN RAISE EXCEPTION 'Exact paid entitlement predecessor required' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Entitlement events are immutable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_commerce.lock_performance_account(NEW.tenant_id,NEW.principal_id,NEW.region,'OPERATOR',NULL,NULL,true);
 IF NEW.issuer_principal_id IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'') THEN
  RAISE EXCEPTION 'Actual entitlement issuer required' USING ERRCODE='42501';
 END IF;
 SELECT * INTO c FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region FOR UPDATE;
 IF NOT FOUND OR NEW.entitlement_revision<>c.entitlement_revision+1 THEN RAISE EXCEPTION 'Exact entitlement predecessor required' USING ERRCODE='23514'; END IF;
  now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 j:=NEW.event_json::jsonb;
 IF j->>'kind' IS DISTINCT FROM NEW.event_kind OR j->>'targetPrincipalId' IS DISTINCT FROM NEW.principal_id OR j->>'issuerPrincipalId' IS DISTINCT FROM NEW.issuer_principal_id
 OR j->>'ownerScopeHash' IS DISTINCT FROM NEW.owner_scope_hash OR j->>'issuerScopeHash' IS DISTINCT FROM NEW.issuer_scope_hash THEN
  RAISE EXCEPTION 'Entitlement event scope mismatch' USING ERRCODE='23514';
 END IF;
 IF NEW.event_kind='grant' THEN
  IF dreamecho_commerce.performance_account_closed(j,ARRAY['kind','periodId','targetPrincipalId','origin','validFrom','validUntil','benefits','benefitsHash','issuerPrincipalId','recordedAt','issuerScopeHash','ownerScopeHash']) IS NOT TRUE
  OR j->>'periodId' IS DISTINCT FROM NEW.grant_period_id OR j->>'origin' IS DISTINCT FROM NEW.grant_origin
  OR (j->>'validFrom')::timestamptz IS DISTINCT FROM NEW.valid_from OR (j->>'validUntil')::timestamptz IS DISTINCT FROM NEW.valid_until
  OR j->'benefits' IS DISTINCT FROM NEW.benefits_json::jsonb OR j->>'benefitsHash' IS DISTINCT FROM NEW.benefits_hash
   OR dreamecho_commerce.performance_account_timestamp_ns(j->>'validFrom')<now_ns-300000000000
   OR dreamecho_commerce.performance_account_timestamp_ns(j->>'validFrom')>now_ns+31622400000000000 THEN
   RAISE EXCEPTION 'Exact bounded grant event required' USING ERRCODE='23514';
  END IF;
  IF NEW.grant_origin='development_fixture' AND coalesce(current_setting('dreamecho.performance_fixture_origin_enabled',true),'off')<>'on' THEN
   RAISE EXCEPTION 'Fixture grants require explicit current server origin policy' USING ERRCODE='42501';
  END IF;
 ELSE
  SELECT * INTO g FROM dreamecho_commerce.performance_entitlement_events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.revoked_grant_operation_id AND event_kind='grant';
  IF NOT FOUND OR dreamecho_commerce.performance_account_closed(j,ARRAY['kind','periodId','targetPrincipalId','effectiveAt','reason','issuerPrincipalId','recordedAt','issuerScopeHash','ownerScopeHash']) IS NOT TRUE
  OR j->>'periodId' IS DISTINCT FROM g.grant_period_id OR (j->>'effectiveAt')::timestamptz IS DISTINCT FROM NEW.effective_at
  OR (j->>'reason' IN ('support_request','fraud','operator_correction','development_reset')) IS NOT TRUE THEN
   RAISE EXCEPTION 'Revocation requires its immutable same-owner grant' USING ERRCODE='23514';
  END IF;
  IF j->>'reason'='development_reset' AND (g.grant_origin<>'development_fixture' OR coalesce(current_setting('dreamecho.performance_fixture_origin_enabled',true),'off')<>'on') THEN
   RAISE EXCEPTION 'Explicit fixture origin required for development reset' USING ERRCODE='42501';
  END IF;
 END IF;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_commerce.close_performance_entitlement_event()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_commands%ROWTYPE; j jsonb; req jsonb; response jsonb; receipt jsonb; metadata jsonb; source jsonb; sub jsonb; expected_quotas jsonb; old_grant dreamecho_commerce.performance_entitlement_events%ROWTYPE; policy_tag text;
BEGIN
 IF NEW.retail_event_id IS NOT NULL THEN
  PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'reconcile');
  IF dreamecho_commerce.retail_paid_event_valid_v1(NEW)IS NOT TRUE OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_account_controls account_control WHERE(account_control.tenant_id,account_control.principal_id,account_control.region)=(NEW.tenant_id,NEW.principal_id,NEW.region)AND account_control.entitlement_revision>=NEW.entitlement_revision)THEN RAISE EXCEPTION 'Same-UOW signed payment/period/control closure required' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 SELECT * INTO c FROM dreamecho_commerce.performance_account_commands WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND issuer_principal_id=NEW.issuer_principal_id AND operation_id=NEW.operation_id;
 IF NOT FOUND OR c.target_principal_id<>NEW.principal_id OR c.operation_kind<>'entitlement.'||NEW.event_kind OR c.result_entitlement_revision IS DISTINCT FROM NEW.entitlement_revision
 OR c.previous_entitlement_revision IS DISTINCT FROM NEW.entitlement_revision-1 OR c.owner_scope_hash<>NEW.owner_scope_hash OR c.issuer_scope_hash<>NEW.issuer_scope_hash
 OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_account_controls x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.entitlement_revision>=NEW.entitlement_revision) THEN
  RAISE EXCEPTION 'Entitlement requires exact original command and head' USING ERRCODE='23514';
 END IF;
 PERFORM dreamecho_commerce.lock_performance_account_actor(c.tenant_id,c.region,'OPERATOR',c.accepted_session_epoch,c.accepted_authorization_version);
 j:=NEW.event_json::jsonb;req:=c.request_json::jsonb;response:=c.response_json::jsonb;receipt:=response->'receipt';metadata:=receipt->'metadata';
 IF req->>'issuerScopeHash' IS DISTINCT FROM c.issuer_scope_hash OR req->>'targetPrincipalId' IS DISTINCT FROM NEW.principal_id
 OR (j->>'recordedAt')::timestamptz IS DISTINCT FROM c.recorded_at
 OR dreamecho_commerce.performance_account_closed(response,ARRAY['kind','receipt','event']) IS NOT TRUE OR response->>'kind' IS DISTINCT FROM 'located' OR response->'event' IS DISTINCT FROM j
 OR dreamecho_commerce.performance_account_closed(receipt,ARRAY['operationId','operationType','targetId','idempotencyKey','requestFingerprint','issuerPrincipalId','targetPrincipalId','previousEntitlementRevision','metadata','issuerScopeHash','ownerScopeHash']) IS NOT TRUE
 OR receipt->>'operationId' IS DISTINCT FROM c.operation_id OR receipt->>'operationType' IS DISTINCT FROM c.operation_kind OR receipt->>'targetId' IS DISTINCT FROM c.target_id
 OR receipt->>'idempotencyKey' IS DISTINCT FROM c.idempotency_key OR receipt->>'requestFingerprint' IS DISTINCT FROM c.request_fingerprint
 OR receipt->>'issuerPrincipalId' IS DISTINCT FROM c.issuer_principal_id OR receipt->>'targetPrincipalId' IS DISTINCT FROM c.target_principal_id
 OR receipt->>'issuerScopeHash' IS DISTINCT FROM c.issuer_scope_hash OR receipt->>'ownerScopeHash' IS DISTINCT FROM c.owner_scope_hash
 OR (receipt->>'previousEntitlementRevision')::bigint IS DISTINCT FROM c.previous_entitlement_revision
 OR dreamecho_commerce.performance_account_closed(metadata,ARRAY['operationId','entitlementRevision','eventHash','etag']) IS NOT TRUE
 OR metadata->>'operationId' IS DISTINCT FROM c.operation_id OR (metadata->>'entitlementRevision')::bigint IS DISTINCT FROM NEW.entitlement_revision
 OR metadata->>'eventHash' IS DISTINCT FROM NEW.event_hash OR metadata->>'etag' IS DISTINCT FROM dreamecho_commerce.performance_entitlement_etag(NEW.entitlement_revision,NEW.event_hash,NEW.operation_id) THEN
  RAISE EXCEPTION 'Exact immutable entitlement response proof required' USING ERRCODE='23514';
 END IF;
 IF NEW.event_kind='grant' THEN
  IF dreamecho_commerce.performance_account_closed(req,ARRAY['targetPrincipalId','subscriptionOfferKey','validFrom','validUntil','origin','issuerScopeHash']) IS NOT TRUE
  OR req->>'origin' IS DISTINCT FROM NEW.grant_origin OR req->'validFrom' IS DISTINCT FROM j->'validFrom' OR req->'validUntil' IS DISTINCT FROM j->'validUntil'
  OR (NEW.grant_origin='development_fixture' AND (NOT c.allow_development_fixture_benefits OR coalesce(current_setting('dreamecho.performance_fixture_origin_enabled',true),'off')<>'on')) THEN
   RAISE EXCEPTION 'Exact trusted grant request and current origin required' USING ERRCODE='23514';
  END IF;
  SELECT b.definition_json::jsonb,r.etag INTO source,policy_tag FROM dreamecho_operations.performance_policy_heads h
  JOIN dreamecho_operations.performance_policy_revisions r USING(tenant_id,region,policy_id,revision,operation_id)
  JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash)
  WHERE h.tenant_id=NEW.tenant_id AND h.region=NEW.region AND r.policy_id=NEW.source_policy_id AND r.revision=NEW.source_policy_revision AND r.content_hash=NEW.source_policy_hash;
  IF NOT FOUND OR c.if_match IS DISTINCT FROM policy_tag THEN RAISE EXCEPTION 'Grant pins current immutable source policy' USING ERRCODE='23514'; END IF;
  SELECT value INTO sub FROM jsonb_array_elements(source->'subscriptions') WHERE value->>'key'=req->>'subscriptionOfferKey' AND value->'enabled'='true'::jsonb;
  SELECT coalesce(jsonb_agg(q.value ORDER BY wanted.n),'[]'::jsonb) INTO expected_quotas
  FROM jsonb_array_elements_text(sub->'quotaPolicyKeys')WITH ORDINALITY wanted(k,n)
  JOIN LATERAL (SELECT value FROM jsonb_array_elements(source->'quotaPolicies') WHERE value->>'key'=wanted.k)q ON true;
  IF sub IS NULL OR dreamecho_commerce.performance_account_closed(NEW.benefits_json::jsonb,ARRAY['schemaVersion','sourcePolicy','subscription','quotaPolicies']) IS NOT TRUE
  OR NEW.benefits_json::jsonb->'schemaVersion' IS DISTINCT FROM to_jsonb('1'::text)
  OR NEW.benefits_json::jsonb->'sourcePolicy' IS DISTINCT FROM jsonb_build_object('policyId',NEW.source_policy_id,'revision',NEW.source_policy_revision,'contentHash',NEW.source_policy_hash)
  OR NEW.benefits_json::jsonb->'subscription' IS DISTINCT FROM sub OR NEW.benefits_json::jsonb->'quotaPolicies' IS DISTINCT FROM expected_quotas THEN
   RAISE EXCEPTION 'Grant freezes exact source subscription and ordered quota values' USING ERRCODE='23514';
  END IF;
 ELSE
  SELECT * INTO old_grant FROM dreamecho_commerce.performance_entitlement_events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.revoked_grant_operation_id;
  IF dreamecho_commerce.performance_account_closed(req,ARRAY['targetPrincipalId','reason','issuerScopeHash']) IS NOT TRUE
  OR c.target_id IS DISTINCT FROM old_grant.grant_period_id OR req->'reason' IS DISTINCT FROM j->'reason'
  OR NEW.effective_at IS DISTINCT FROM c.recorded_at THEN RAISE EXCEPTION 'Exact revocation original required' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;

RESET ROLE;
