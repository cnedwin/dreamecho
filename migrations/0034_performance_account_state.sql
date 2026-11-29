-- S2B account state only. Core supplies fully admitted RFC8785/JCS bytes.
-- SQL checks exact raw SHA/fixed envelopes and bounded semantic closure; valid
-- JSON/raw SHA alone does not prove full JCS or the public projection schema.
-- No wallet, account_holds, quota, world, turn or dispatch state is changed.
SET ROLE dreamecho_migration_owner;

CREATE FUNCTION dreamecho_commerce.performance_owner_scope_hash(t text,p text,r text)
RETURNS text LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT 'sha256:'||encode(sha256(convert_to('{"principalId":'||to_json(p)::text||',"region":'||to_json(r)::text||',"tenantId":'||to_json(t)::text||'}','UTF8')),'hex');
$$;
CREATE FUNCTION dreamecho_commerce.performance_account_raw_hash(b text)
RETURNS text LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT 'sha256:'||encode(sha256(convert_to(b,'UTF8')),'hex');
$$;
-- PostgreSQL timestamps are microsecond projections. The immutable raw UTC
-- strings remain authoritative for grant instants, including all nine digits.
CREATE FUNCTION dreamecho_commerce.performance_account_timestamp_ns(s text)
RETURNS numeric LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE SET search_path=pg_catalog AS $$
DECLARE whole timestamptz; fraction text;
BEGIN
 IF length(s) NOT BETWEEN 20 AND 30 OR s !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$' THEN
  RAISE EXCEPTION 'Exact bounded UTC timestamp required' USING ERRCODE='22007';
 END IF;
 whole:=(substr(s,1,19)||'Z')::timestamptz;
 IF to_char(whole AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS')<>substr(s,1,19) THEN
  RAISE EXCEPTION 'Valid UTC calendar instant required' USING ERRCODE='22007';
 END IF;
 fraction:=CASE WHEN length(s)=20 THEN '0' ELSE rpad(substr(s,21,length(s)-21),9,'0') END;
 RETURN trunc(extract(epoch FROM whole))*1000000000+fraction::numeric;
END $$;
CREATE FUNCTION dreamecho_commerce.performance_preference_etag(p text,s text,n bigint,h text)
RETURNS text LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT '"dreamecho-performance-preferences-'||encode(sha256(convert_to('{"contentHash":'||to_json(h)::text||',"ownerScopeHash":'||to_json(s)::text||',"principalId":'||to_json(p)::text||',"revision":'||n::text||'}','UTF8')),'hex')||'"';
$$;
CREATE FUNCTION dreamecho_commerce.performance_entitlement_etag(n bigint,h text,i text)
RETURNS text LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT '"dreamecho-entitlement-event-'||encode(sha256(convert_to('{"entitlementRevision":'||n::text||',"eventHash":'||to_json(h)::text||',"operationId":'||to_json(i)::text||'}','UTF8')),'hex')||'"';
$$;
CREATE FUNCTION dreamecho_commerce.performance_account_fingerprint(k text,m text,i text,b text)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT dreamecho_commerce.performance_account_raw_hash(CASE
 WHEN k='entitlement.grant' THEN '{"ifMatch":'||to_json(m)::text||',"kind":"dreamecho.commerce.entitlement.grant.v1","request":'||b||'}'
 WHEN k='entitlement.revoke' THEN '{"kind":"dreamecho.commerce.entitlement.revoke.v1","periodId":'||to_json(i)::text||',"request":'||b||'}'
 WHEN k='performance_preferences.replace' THEN '{"ifMatch":'||to_json(m)::text||',"kind":"dreamecho.commerce.performance_preferences.replace.v1","request":'||b||'}'
 ELSE NULL END);
$$;

CREATE FUNCTION dreamecho_commerce.performance_account_has_role(t text,r text,k text)
RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT k IN ('PLAYER','OPERATOR') AND t=nullif(current_setting('dreamecho.tenant_id',true),'')
 AND r=nullif(current_setting('dreamecho.region',true),'')
 AND EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)
 WHERE c.tenant_id=t AND c.region=r AND c.principal_id=nullif(current_setting('dreamecho.principal_id',true),'')
 AND c.active AND m.role_name=k AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp());
$$;
CREATE FUNCTION dreamecho_commerce.lock_performance_account_actor(t text,r text,k text,e bigint DEFAULT NULL,v bigint DEFAULT NULL)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_identity.session_controls%ROWTYPE; m dreamecho_identity.memberships%ROWTYPE; a dreamecho_operations.authority_continuity%ROWTYPE;
BEGIN
 IF k IS NULL OR k NOT IN ('PLAYER','OPERATOR') OR t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')
 OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')
 OR nullif(current_setting('dreamecho.instance_id',true),'') IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'') IS NOT NULL THEN
  RAISE EXCEPTION 'Current owner-scoped account actor required' USING ERRCODE='42501';
 END IF;
 SELECT * INTO c FROM dreamecho_identity.session_controls WHERE tenant_id=t AND region=r
 AND principal_id=nullif(current_setting('dreamecho.principal_id',true),'') FOR SHARE;
 IF NOT FOUND OR NOT c.active OR (e IS NOT NULL AND c.session_epoch<>e) OR (v IS NOT NULL AND c.authorization_version<>v) THEN
  RAISE EXCEPTION 'Current active account session required' USING ERRCODE='42501';
 END IF;
 SELECT * INTO m FROM dreamecho_identity.memberships WHERE tenant_id=t AND region=r AND principal_id=c.principal_id
 AND role_name=k AND authorization_version=c.authorization_version ORDER BY valid_until DESC,membership_id LIMIT 1 FOR SHARE;
 -- Recheck the clock AFTER a possibly unchanged tuple's row-lock wait.
 IF NOT FOUND OR m.valid_until<=clock_timestamp() THEN RAISE EXCEPTION 'Current unexpired account role required' USING ERRCODE='42501'; END IF;
 SELECT * INTO a FROM dreamecho_operations.authority_continuity WHERE tenant_id=t AND region=r AND principal_id=c.principal_id ORDER BY generation DESC LIMIT 1 FOR SHARE;
 IF NOT FOUND OR a.ready IS NOT TRUE OR a.old_writer_fenced IS NOT TRUE OR a.proof_expires_at IS NULL OR a.proof_expires_at<=clock_timestamp() THEN
  RAISE EXCEPTION 'Current account writer continuity required' USING ERRCODE='42501';
 END IF;
 -- Detailed attachment/history evidence remains the Core authority witness.
END $$;
CREATE FUNCTION dreamecho_commerce.lock_performance_account(t text,p text,r text,k text,e bigint,v bigint,w boolean)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q bigint;
BEGIN
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,k,e,v);
 IF p IS NULL OR p !~ '^de_principal_[0-9a-hjkmnp-tv-z]{26}$' OR (k='PLAYER' AND p IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'')) THEN
  RAISE EXCEPTION 'Actual same-realm account target required' USING ERRCODE='42501';
 END IF;
 -- EXACT existing 0033 lock namespace, not a content hash/JCS identity.
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.performance.policy.catalog.v1',t,r)::text,0));
 q:=hashtextextended('dreamecho.performance.account.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0);
 IF w THEN PERFORM pg_advisory_xact_lock(q); ELSE PERFORM pg_advisory_xact_lock_shared(q); END IF;
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,k,e,v);
END $$;

CREATE TABLE dreamecho_commerce.performance_account_controls (
 tenant_id dreamecho_identity.opaque_id NOT NULL, principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64), owner_scope_hash dreamecho_identity.digest NOT NULL,
 entitlement_revision dreamecho_identity.safe_counter NOT NULL, entitlement_event_operation_id dreamecho_identity.opaque_id,
 preference_revision dreamecho_identity.safe_counter NOT NULL, preference_operation_id dreamecho_identity.opaque_id,
 retained_period_operation_ids text[] NOT NULL CHECK(cardinality(retained_period_operation_ids)<=128 AND array_position(retained_period_operation_ids,NULL) IS NULL),
 PRIMARY KEY(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 CHECK(owner_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,principal_id,region)),
 CHECK((entitlement_revision=0)=(entitlement_event_operation_id IS NULL)),
 CHECK((preference_revision=0)=(preference_operation_id IS NULL))
);
CREATE TABLE dreamecho_commerce.performance_entitlement_events (
 tenant_id dreamecho_identity.opaque_id NOT NULL, principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64), operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_[0-9a-hjkmnp-tv-z]{26}$'),
 issuer_principal_id dreamecho_identity.opaque_id NOT NULL, owner_scope_hash dreamecho_identity.digest NOT NULL, issuer_scope_hash dreamecho_identity.digest NOT NULL,
 entitlement_revision dreamecho_identity.safe_counter NOT NULL CHECK(entitlement_revision>0), event_kind text NOT NULL CHECK(event_kind IN ('grant','revoke')),
 grant_period_id text, revoked_grant_operation_id dreamecho_identity.opaque_id, grant_origin text,
 valid_from timestamptz, valid_until timestamptz, effective_at timestamptz,
 event_json text NOT NULL, event_hash dreamecho_identity.digest NOT NULL,
 source_policy_id dreamecho_identity.opaque_id, source_policy_revision dreamecho_identity.safe_counter, source_policy_hash dreamecho_identity.digest,
 benefits_json text, benefits_hash dreamecho_identity.digest,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 UNIQUE(tenant_id,principal_id,region,entitlement_revision,operation_id),
 UNIQUE(tenant_id,principal_id,region,entitlement_revision), UNIQUE(tenant_id,principal_id,region,grant_period_id),
 UNIQUE(tenant_id,principal_id,region,revoked_grant_operation_id),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,issuer_principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region,revoked_grant_operation_id) REFERENCES dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,region,source_policy_id,source_policy_revision) REFERENCES dreamecho_operations.performance_policy_revisions(tenant_id,region,policy_id,revision),
 CHECK(owner_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,principal_id,region)),
 CHECK(issuer_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,issuer_principal_id,region)),
 CHECK(octet_length(event_json)<=65536 AND jsonb_typeof(event_json::jsonb)='object' AND event_hash=dreamecho_commerce.performance_account_raw_hash(event_json)),
 CHECK(CASE WHEN event_kind='grant' THEN grant_period_id IS NOT NULL AND grant_period_id ~ '^de_entitlement_period_[0-9a-hjkmnp-tv-z]{26}$'
 AND revoked_grant_operation_id IS NULL AND grant_origin IS NOT NULL AND grant_origin IN ('operations_grant','development_fixture')
 AND valid_from IS NOT NULL AND valid_until IS NOT NULL AND effective_at IS NULL
 AND dreamecho_commerce.performance_account_timestamp_ns(event_json::jsonb->>'validUntil')>dreamecho_commerce.performance_account_timestamp_ns(event_json::jsonb->>'validFrom')
 AND dreamecho_commerce.performance_account_timestamp_ns(event_json::jsonb->>'validUntil')<=dreamecho_commerce.performance_account_timestamp_ns(event_json::jsonb->>'validFrom')+31622400000000000
 AND source_policy_id IS NOT NULL AND source_policy_revision IS NOT NULL AND source_policy_revision>0 AND source_policy_hash IS NOT NULL
 AND benefits_json IS NOT NULL AND benefits_hash IS NOT NULL AND octet_length(benefits_json)<=32768 AND benefits_hash=dreamecho_commerce.performance_account_raw_hash(benefits_json)
 ELSE grant_period_id IS NULL AND revoked_grant_operation_id IS NOT NULL AND grant_origin IS NULL AND valid_from IS NULL AND valid_until IS NULL AND effective_at IS NOT NULL
 AND source_policy_id IS NULL AND source_policy_revision IS NULL AND source_policy_hash IS NULL AND benefits_json IS NULL AND benefits_hash IS NULL END)
);
CREATE TABLE dreamecho_commerce.performance_preference_revisions (
 tenant_id dreamecho_identity.opaque_id NOT NULL, principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64), revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_[0-9a-hjkmnp-tv-z]{26}$'), owner_scope_hash dreamecho_identity.digest NOT NULL,
 definition_json text NOT NULL, content_hash dreamecho_identity.digest NOT NULL, etag text NOT NULL, updated_at timestamptz NOT NULL,
 accepted_catalog_tag text NOT NULL, accepted_entitlement_revision dreamecho_identity.safe_counter NOT NULL,
 accepted_policy_id dreamecho_identity.opaque_id, accepted_policy_revision dreamecho_identity.safe_counter, accepted_policy_hash dreamecho_identity.digest,
 catalog_json text NOT NULL, admission_valid_until timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,revision), UNIQUE(tenant_id,principal_id,region,revision,operation_id),
 UNIQUE(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,region,accepted_policy_id,accepted_policy_revision) REFERENCES dreamecho_operations.performance_policy_revisions(tenant_id,region,policy_id,revision),
 CHECK(owner_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,principal_id,region)),
 CHECK(octet_length(definition_json)<=8192 AND jsonb_typeof(definition_json::jsonb)='object' AND content_hash=dreamecho_commerce.performance_account_raw_hash(definition_json)),
 CHECK(etag=dreamecho_commerce.performance_preference_etag(principal_id,owner_scope_hash,revision,content_hash)),
 CHECK(octet_length(catalog_json)<=262144 AND jsonb_typeof(catalog_json::jsonb)='object'
 AND accepted_catalog_tag='"dreamecho-capability-catalog-'||substr(dreamecho_commerce.performance_account_raw_hash(catalog_json),8)||'"'),
 CHECK((accepted_policy_id IS NULL AND accepted_policy_revision IS NULL AND accepted_policy_hash IS NULL)
 OR (accepted_policy_id IS NOT NULL AND accepted_policy_revision IS NOT NULL AND accepted_policy_revision>0 AND accepted_policy_hash IS NOT NULL))
);
CREATE TABLE dreamecho_commerce.performance_account_commands (
 tenant_id dreamecho_identity.opaque_id NOT NULL, region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 issuer_principal_id dreamecho_identity.opaque_id NOT NULL, operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_[0-9a-hjkmnp-tv-z]{26}$'),
 target_principal_id dreamecho_identity.opaque_id NOT NULL, owner_scope_hash dreamecho_identity.digest NOT NULL, issuer_scope_hash dreamecho_identity.digest NOT NULL,
 operation_kind text NOT NULL CHECK(operation_kind IN ('entitlement.grant','entitlement.revoke','performance_preferences.replace')),
 target_id text NOT NULL CHECK(length(target_id) BETWEEN 1 AND 80), idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_json text NOT NULL, if_match text, request_fingerprint dreamecho_identity.digest NOT NULL,
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL, accepted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(accepted_authorization_version>0),
 previous_entitlement_revision dreamecho_identity.safe_counter, result_entitlement_revision dreamecho_identity.safe_counter,
 previous_preference_revision dreamecho_identity.safe_counter, result_preference_revision dreamecho_identity.safe_counter,
 response_json text NOT NULL, response_hash dreamecho_identity.digest NOT NULL, recorded_at timestamptz NOT NULL,
 allow_development_fixture_benefits boolean NOT NULL,
 PRIMARY KEY(tenant_id,region,issuer_principal_id,operation_id), CONSTRAINT performance_account_original_key UNIQUE(tenant_id,region,issuer_principal_id,idempotency_key),
 FOREIGN KEY(tenant_id,issuer_principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,target_principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 CHECK(owner_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,target_principal_id,region)),
 CHECK(issuer_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,issuer_principal_id,region)),
 CHECK(octet_length(request_json)<=16384 AND jsonb_typeof(request_json::jsonb)='object'),
 CHECK(request_fingerprint=dreamecho_commerce.performance_account_fingerprint(operation_kind,if_match,target_id,request_json)),
 CHECK(octet_length(response_json)<=65536 AND jsonb_typeof(response_json::jsonb)='object' AND response_hash=dreamecho_commerce.performance_account_raw_hash(response_json)),
 CHECK(CASE WHEN operation_kind='performance_preferences.replace' THEN issuer_principal_id=target_principal_id AND owner_scope_hash=issuer_scope_hash
 AND target_id='performance-preferences' AND if_match IS NOT NULL AND previous_preference_revision IS NOT NULL AND result_preference_revision IS NOT NULL
 AND result_preference_revision=previous_preference_revision+1 AND previous_entitlement_revision IS NULL AND result_entitlement_revision IS NULL
 ELSE previous_entitlement_revision IS NOT NULL AND result_entitlement_revision IS NOT NULL AND result_entitlement_revision=previous_entitlement_revision+1
 AND previous_preference_revision IS NULL AND result_preference_revision IS NULL
 AND ((operation_kind='entitlement.grant' AND target_id='account-entitlement-grants' AND if_match IS NOT NULL)
 OR (operation_kind='entitlement.revoke' AND target_id ~ '^de_entitlement_period_[0-9a-hjkmnp-tv-z]{26}$' AND if_match IS NULL)) END)
);
ALTER TABLE dreamecho_commerce.performance_account_controls ADD FOREIGN KEY(tenant_id,principal_id,region,entitlement_revision,entitlement_event_operation_id)
 REFERENCES dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,entitlement_revision,operation_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_commerce.performance_account_controls ADD FOREIGN KEY(tenant_id,principal_id,region,preference_revision,preference_operation_id)
 REFERENCES dreamecho_commerce.performance_preference_revisions(tenant_id,principal_id,region,revision,operation_id) DEFERRABLE INITIALLY DEFERRED;
-- MATCH SIMPLE permits the two explicit zero-revision/null-head virtual sides.
ALTER TABLE dreamecho_commerce.performance_entitlement_events ADD FOREIGN KEY(tenant_id,region,issuer_principal_id,operation_id)
 REFERENCES dreamecho_commerce.performance_account_commands(tenant_id,region,issuer_principal_id,operation_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_commerce.performance_preference_revisions ADD FOREIGN KEY(tenant_id,region,principal_id,operation_id)
 REFERENCES dreamecho_commerce.performance_account_commands(tenant_id,region,issuer_principal_id,operation_id) DEFERRABLE INITIALLY DEFERRED;

CREATE FUNCTION dreamecho_commerce.performance_account_closed(j jsonb,ks text[])
RETURNS boolean LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT CASE WHEN jsonb_typeof(j)='object' THEN j ?& ks AND (SELECT count(*) FROM jsonb_object_keys(j))=cardinality(ks) ELSE false END;
$$;
CREATE FUNCTION dreamecho_commerce.guard_performance_account_control()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE k text; ev dreamecho_commerce.performance_entitlement_events%ROWTYPE; i text; until_ns numeric; now_ns numeric;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Account control cannot be removed' USING ERRCODE='23514'; END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.entitlement_revision<>0 OR NEW.preference_revision<>0 OR cardinality(NEW.retained_period_operation_ids)<>0 THEN
   RAISE EXCEPTION 'Account starts with explicit empty heads' USING ERRCODE='23514';
  END IF;
  k:=CASE WHEN dreamecho_commerce.performance_account_has_role(NEW.tenant_id,NEW.region,'OPERATOR') THEN 'OPERATOR' ELSE 'PLAYER' END;
 ELSE
  IF (NEW.tenant_id,NEW.principal_id,NEW.region,NEW.owner_scope_hash) IS DISTINCT FROM (OLD.tenant_id,OLD.principal_id,OLD.region,OLD.owner_scope_hash) THEN
   RAISE EXCEPTION 'Account owner is immutable' USING ERRCODE='23514';
  END IF;
  IF NEW.entitlement_revision=OLD.entitlement_revision+1 AND NEW.entitlement_event_operation_id IS DISTINCT FROM OLD.entitlement_event_operation_id
  AND (NEW.preference_revision,NEW.preference_operation_id) IS NOT DISTINCT FROM (OLD.preference_revision,OLD.preference_operation_id) THEN k:='OPERATOR';
  ELSIF NEW.preference_revision=OLD.preference_revision+1 AND NEW.preference_operation_id IS DISTINCT FROM OLD.preference_operation_id
  AND (NEW.entitlement_revision,NEW.entitlement_event_operation_id,NEW.retained_period_operation_ids) IS NOT DISTINCT FROM (OLD.entitlement_revision,OLD.entitlement_event_operation_id,OLD.retained_period_operation_ids) THEN k:='PLAYER';
  ELSE RAISE EXCEPTION 'Exactly one account stream advances by one' USING ERRCODE='23514'; END IF;
 END IF;
 PERFORM dreamecho_commerce.lock_performance_account(NEW.tenant_id,NEW.principal_id,NEW.region,k,NULL,NULL,true);
 now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 IF NEW.retained_period_operation_ids IS DISTINCT FROM coalesce((SELECT array_agg(DISTINCT x ORDER BY x) FROM unnest(NEW.retained_period_operation_ids)x),ARRAY[]::text[]) THEN
  RAISE EXCEPTION 'Bounded period references require unique sorted identities' USING ERRCODE='23514';
 END IF;
 IF TG_OP='UPDATE' AND k='OPERATOR' THEN
  SELECT * INTO ev FROM dreamecho_commerce.performance_entitlement_events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id
  AND region=NEW.region AND operation_id=NEW.entitlement_event_operation_id AND entitlement_revision=NEW.entitlement_revision;
  IF NOT FOUND THEN RAISE EXCEPTION 'New entitlement head requires its exact event' USING ERRCODE='23514'; END IF;
  FOREACH i IN ARRAY NEW.retained_period_operation_ids LOOP
   IF NOT(i=ANY(OLD.retained_period_operation_ids)) AND NOT(ev.event_kind='grant' AND i=ev.operation_id) THEN
    RAISE EXCEPTION 'Unrelated retained grant cannot be adopted' USING ERRCODE='23514';
   END IF;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id
   AND g.region=NEW.region AND g.operation_id=i AND g.event_kind='grant'
   AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.revoked_grant_operation_id=g.operation_id)) THEN
    RAISE EXCEPTION 'Retained reference requires its real unrevoked grant' USING ERRCODE='23514';
   END IF;
  END LOOP;
  FOREACH i IN ARRAY OLD.retained_period_operation_ids LOOP
   IF NOT(i=ANY(NEW.retained_period_operation_ids)) THEN
     SELECT dreamecho_commerce.performance_account_timestamp_ns(event_json::jsonb->>'validUntil') INTO until_ns FROM dreamecho_commerce.performance_entitlement_events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=i AND event_kind='grant';
     IF until_ns IS NULL OR (until_ns>now_ns AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z
    WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.revoked_grant_operation_id=i)) THEN
     RAISE EXCEPTION 'A live unrevoked grant cannot be pruned' USING ERRCODE='23514';
    END IF;
   END IF;
  END LOOP;
   IF ev.event_kind='grant' AND dreamecho_commerce.performance_account_timestamp_ns(ev.event_json::jsonb->>'validUntil')>now_ns AND NOT(ev.operation_id=ANY(NEW.retained_period_operation_ids)) THEN
   RAISE EXCEPTION 'New live grant must enter bounded current index' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_account_control_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_account_controls
FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_account_control();

CREATE FUNCTION dreamecho_commerce.guard_performance_entitlement_event()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_controls%ROWTYPE; g dreamecho_commerce.performance_entitlement_events%ROWTYPE; j jsonb; now_ns numeric;
BEGIN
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
CREATE TRIGGER performance_entitlement_event_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_entitlement_events
FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_entitlement_event();

CREATE FUNCTION dreamecho_commerce.guard_performance_preference_revision()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_controls%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Preference revisions are immutable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_commerce.lock_performance_account(NEW.tenant_id,NEW.principal_id,NEW.region,'PLAYER',NULL,NULL,true);
 SELECT * INTO c FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region FOR UPDATE;
 IF NOT FOUND OR NEW.revision<>c.preference_revision+1 OR NEW.accepted_entitlement_revision<>c.entitlement_revision THEN
  RAISE EXCEPTION 'Exact preference and entitlement predecessor required' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_preference_revision_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_preference_revisions
FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_preference_revision();

CREATE FUNCTION dreamecho_commerce.guard_performance_account_command()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE k text;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Account original commands are immutable' USING ERRCODE='23514'; END IF;
 IF NEW.issuer_principal_id IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'') THEN
  RAISE EXCEPTION 'Actual original command issuer required' USING ERRCODE='42501';
 END IF;
 k:=CASE WHEN NEW.operation_kind='performance_preferences.replace' THEN 'PLAYER' ELSE 'OPERATOR' END;
 PERFORM dreamecho_commerce.lock_performance_account(NEW.tenant_id,NEW.target_principal_id,NEW.region,k,NEW.accepted_session_epoch,NEW.accepted_authorization_version,true);
 IF NEW.allow_development_fixture_benefits IS DISTINCT FROM (coalesce(current_setting('dreamecho.performance_fixture_origin_enabled',true),'off')='on') THEN
  RAISE EXCEPTION 'Current trusted origin policy must match accepted command' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_account_command_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_account_commands
FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_account_command();

DO $account_rls$
DECLARE n text; p text;
BEGIN
 FOREACH n IN ARRAY ARRAY['performance_account_controls','performance_entitlement_events','performance_preference_revisions','performance_account_commands'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_commerce.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_commerce.%I FORCE ROW LEVEL SECURITY',n);
  IF n='performance_account_commands' THEN
   p:='issuer_principal_id=nullif(current_setting(''dreamecho.principal_id'',true),'''') AND dreamecho_commerce.performance_account_has_role(tenant_id,region,CASE WHEN operation_kind=''performance_preferences.replace'' THEN ''PLAYER'' ELSE ''OPERATOR'' END)';
  ELSE
   p:='(dreamecho_commerce.performance_account_has_role(tenant_id,region,''OPERATOR'') OR (principal_id=nullif(current_setting(''dreamecho.principal_id'',true),'''') AND dreamecho_commerce.performance_account_has_role(tenant_id,region,''PLAYER'')))';
  END IF;
  EXECUTE format('CREATE POLICY account_read ON dreamecho_commerce.%I FOR SELECT TO dreamecho_core USING(%s)',n,p);
  EXECUTE format('CREATE POLICY account_insert ON dreamecho_commerce.%I FOR INSERT TO dreamecho_core WITH CHECK(%s)',n,p);
  EXECUTE format('REVOKE ALL ON dreamecho_commerce.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_commerce.%I TO dreamecho_core',n);
 END LOOP;
END $account_rls$;
CREATE POLICY account_control_update ON dreamecho_commerce.performance_account_controls FOR UPDATE TO dreamecho_core
USING(dreamecho_commerce.performance_account_has_role(tenant_id,region,'OPERATOR') OR (principal_id=nullif(current_setting('dreamecho.principal_id',true),'') AND dreamecho_commerce.performance_account_has_role(tenant_id,region,'PLAYER')))
WITH CHECK(dreamecho_commerce.performance_account_has_role(tenant_id,region,'OPERATOR') OR (principal_id=nullif(current_setting('dreamecho.principal_id',true),'') AND dreamecho_commerce.performance_account_has_role(tenant_id,region,'PLAYER')));
GRANT UPDATE(entitlement_revision,entitlement_event_operation_id,preference_revision,preference_operation_id,retained_period_operation_ids) ON dreamecho_commerce.performance_account_controls TO dreamecho_core;

CREATE FUNCTION dreamecho_commerce.performance_account_active_modes(t text,p text,r text,f boolean)
RETURNS text[] LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 WITH instant AS MATERIALIZED(SELECT extract(epoch FROM clock_timestamp())*1000000000 AS ns)
 SELECT coalesce(array_agg(DISTINCT m ORDER BY m),ARRAY[]::text[])
 FROM dreamecho_commerce.performance_account_controls c
 CROSS JOIN instant
 CROSS JOIN LATERAL unnest(c.retained_period_operation_ids)i
 JOIN dreamecho_commerce.performance_entitlement_events g ON g.tenant_id=c.tenant_id AND g.principal_id=c.principal_id AND g.region=c.region AND g.operation_id=i AND g.event_kind='grant'
 CROSS JOIN LATERAL jsonb_array_elements_text(g.event_json::jsonb->'benefits'->'subscription'->'grantedModeKeys')m
 WHERE c.tenant_id=t AND c.principal_id=p AND c.region=r
 AND dreamecho_commerce.performance_account_timestamp_ns(g.event_json::jsonb->>'validFrom')<=instant.ns
 AND dreamecho_commerce.performance_account_timestamp_ns(g.event_json::jsonb->>'validUntil')>instant.ns
 AND (g.grant_origin='operations_grant' OR (g.grant_origin='development_fixture' AND f))
 AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.revoked_grant_operation_id=g.operation_id);
$$;
CREATE FUNCTION dreamecho_commerce.performance_preferences_eligible(t text,p text,r text,b jsonb,d jsonb,f boolean,u timestamptz)
RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE granted text[]; active text[]; selected text; item jsonb; cap text; mode text; offer text; ordinal integer; previous integer:=-1; found_offer jsonb; found_mode jsonb;
BEGIN
 IF dreamecho_commerce.performance_account_closed(d,ARRAY['schemaVersion','selectedModeKey','offerSelections']) IS NOT TRUE
 OR d->'schemaVersion' IS DISTINCT FROM to_jsonb('1'::text) OR jsonb_typeof(d->'offerSelections') IS DISTINCT FROM 'array' THEN RETURN false; END IF;
 IF jsonb_array_length(d->'offerSelections')>13 OR (u IS NOT NULL AND u<=clock_timestamp()) THEN RETURN false; END IF;
 IF b IS NULL THEN RETURN d->'selectedModeKey'='null'::jsonb AND d->'offerSelections'='[]'::jsonb; END IF;
 granted:=dreamecho_commerce.performance_account_active_modes(t,p,r,f);
 SELECT coalesce(array_agg(x->>'key'),ARRAY[]::text[]) INTO active FROM jsonb_array_elements(b->'modes')x WHERE x->'enabled'='true'::jsonb AND x->>'key'=ANY(granted);
 IF d->'selectedModeKey'<>'null'::jsonb THEN
  selected:=d->>'selectedModeKey';IF NOT(selected=ANY(active)) THEN RETURN false; END IF;
 END IF;
 FOR item IN SELECT value FROM jsonb_array_elements(d->'offerSelections') LOOP
  IF dreamecho_commerce.performance_account_closed(item,ARRAY['capability','modeKey','offerKey']) IS NOT TRUE THEN RETURN false; END IF;
  cap:=item->>'capability';mode:=item->>'modeKey';offer:=item->>'offerKey';
  IF offer IS NULL OR offer!~'^[a-z][a-z0-9_]{0,63}$' OR offer~'[^a-z0-9_]' THEN RETURN false; END IF;
  IF cap IN ('chat_text','chat_tts') THEN
   ordinal:=CASE mode WHEN 'quick_chat' THEN 0 WHEN 'deep_story' THEN 2 WHEN 'soul_mate' THEN 4 ELSE -1 END;
   IF ordinal<0 OR NOT(mode=ANY(active)) THEN RETURN false; END IF;
   IF cap='chat_tts' THEN ordinal:=ordinal+1; END IF;
   SELECT value INTO found_mode FROM jsonb_array_elements(b->'modes') WHERE value->>'key'=mode AND value->'enabled'='true'::jsonb;
   IF found_mode IS NULL OR NOT(coalesce(found_mode->CASE WHEN cap='chat_text' THEN 'textOfferKeys' ELSE 'ttsOfferKeys' END,'[]'::jsonb) ? offer) THEN RETURN false; END IF;
  ELSE
   IF item->'modeKey' IS DISTINCT FROM 'null'::jsonb THEN RETURN false; END IF;
   ordinal:=CASE cap WHEN 'story_image' THEN 6 WHEN 'story_video' THEN 7 WHEN 'ugc_text' THEN 8 WHEN 'ugc_tags' THEN 9 WHEN 'ugc_image' THEN 10 WHEN 'ugc_video' THEN 11 WHEN 'voice_clone' THEN 12 ELSE -1 END;
  END IF;
  IF ordinal<=previous THEN RETURN false; END IF;previous:=ordinal;
  SELECT value INTO found_offer FROM jsonb_array_elements(b->'offers') WHERE value->>'key'=offer AND value->>'capability'=cap AND value->'enabled'='true'::jsonb AND value->'userSelectable'='true'::jsonb;
  IF found_offer IS NULL THEN RETURN false; END IF;
  IF jsonb_array_length(found_offer->'requiredModeKeys')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(found_offer->'requiredModeKeys')x WHERE x=ANY(active)) THEN RETURN false; END IF;
 END LOOP;
 RETURN true;
END $$;

CREATE FUNCTION dreamecho_commerce.close_performance_account_control()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_controls%ROWTYPE;
BEGIN
 SELECT * INTO c FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
 IF NOT FOUND OR (c.entitlement_revision=0 AND c.preference_revision=0)
 OR c.entitlement_revision<>coalesce((SELECT max(entitlement_revision) FROM dreamecho_commerce.performance_entitlement_events WHERE tenant_id=c.tenant_id AND principal_id=c.principal_id AND region=c.region),0)
 OR c.preference_revision<>coalesce((SELECT max(revision) FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=c.tenant_id AND principal_id=c.principal_id AND region=c.region),0) THEN
  RAISE EXCEPTION 'Account heads require exact latest immutable effects' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_account_control_closed AFTER INSERT OR UPDATE ON dreamecho_commerce.performance_account_controls
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_account_control();

CREATE FUNCTION dreamecho_commerce.close_performance_entitlement_event()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_commands%ROWTYPE; j jsonb; req jsonb; response jsonb; receipt jsonb; metadata jsonb; source jsonb; sub jsonb; expected_quotas jsonb; old_grant dreamecho_commerce.performance_entitlement_events%ROWTYPE; policy_tag text;
BEGIN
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
CREATE CONSTRAINT TRIGGER performance_entitlement_event_closed AFTER INSERT ON dreamecho_commerce.performance_entitlement_events
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_entitlement_event();

CREATE FUNCTION dreamecho_commerce.close_performance_preference_revision()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_commands%ROWTYPE; req jsonb; response jsonb; receipt jsonb; metadata jsonb; previous jsonb; source jsonb; actual_policy text; actual_revision bigint; actual_hash text; old_hash text; old_tag text; old_time timestamptz;
BEGIN
 SELECT * INTO c FROM dreamecho_commerce.performance_account_commands WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND issuer_principal_id=NEW.principal_id AND operation_id=NEW.operation_id;
 IF NOT FOUND OR c.operation_kind<>'performance_preferences.replace' OR c.target_principal_id<>NEW.principal_id
 OR c.previous_preference_revision IS DISTINCT FROM NEW.revision-1 OR c.result_preference_revision IS DISTINCT FROM NEW.revision
 OR c.owner_scope_hash<>NEW.owner_scope_hash OR c.issuer_scope_hash<>NEW.owner_scope_hash OR c.recorded_at IS DISTINCT FROM NEW.updated_at
 OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_account_controls x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region
 AND x.preference_revision>=NEW.revision AND x.entitlement_revision=NEW.accepted_entitlement_revision) THEN
  RAISE EXCEPTION 'Preference requires exact original, target and entitlement heads' USING ERRCODE='23514';
 END IF;
 PERFORM dreamecho_commerce.lock_performance_account_actor(c.tenant_id,c.region,'PLAYER',c.accepted_session_epoch,c.accepted_authorization_version);
 req:=c.request_json::jsonb;response:=c.response_json::jsonb;receipt:=response->'receipt';metadata:=receipt->'metadata';previous:=receipt->'previousMetadata';
 IF NEW.revision=1 THEN
  old_hash:=dreamecho_commerce.performance_account_raw_hash('{"offerSelections":[],"schemaVersion":"1","selectedModeKey":null}');
  old_tag:=dreamecho_commerce.performance_preference_etag(NEW.principal_id,NEW.owner_scope_hash,0,old_hash);
 ELSE
  SELECT content_hash,etag,updated_at INTO old_hash,old_tag,old_time FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND revision=NEW.revision-1;
 END IF;
 IF c.if_match IS DISTINCT FROM old_tag OR dreamecho_commerce.performance_account_closed(req,ARRAY['catalogTag','entitlementRevision','definition','ownerScopeHash']) IS NOT TRUE
 OR req->>'ownerScopeHash' IS DISTINCT FROM NEW.owner_scope_hash OR req->>'catalogTag' IS DISTINCT FROM NEW.accepted_catalog_tag
 OR (req->>'entitlementRevision')::bigint IS DISTINCT FROM NEW.accepted_entitlement_revision OR req->'definition' IS DISTINCT FROM NEW.definition_json::jsonb
 OR dreamecho_commerce.performance_account_closed(response,ARRAY['kind','receipt','snapshot']) IS NOT TRUE OR response->>'kind' IS DISTINCT FROM 'located'
 OR dreamecho_commerce.performance_account_closed(receipt,ARRAY['operationId','operationType','targetId','idempotencyKey','requestFingerprint','previousMetadata','metadata','acceptedCatalogTag','acceptedEntitlementRevision','ownerScopeHash']) IS NOT TRUE
 OR receipt->>'operationId' IS DISTINCT FROM c.operation_id OR receipt->>'operationType' IS DISTINCT FROM c.operation_kind OR receipt->>'targetId' IS DISTINCT FROM c.target_id
 OR receipt->>'idempotencyKey' IS DISTINCT FROM c.idempotency_key OR receipt->>'requestFingerprint' IS DISTINCT FROM c.request_fingerprint
 OR receipt->>'ownerScopeHash' IS DISTINCT FROM NEW.owner_scope_hash OR receipt->>'acceptedCatalogTag' IS DISTINCT FROM NEW.accepted_catalog_tag
 OR (receipt->>'acceptedEntitlementRevision')::bigint IS DISTINCT FROM NEW.accepted_entitlement_revision
 OR dreamecho_commerce.performance_account_closed(metadata,ARRAY['principalId','revision','contentHash','etag','updatedAt','ownerScopeHash']) IS NOT TRUE
 OR metadata->>'principalId' IS DISTINCT FROM NEW.principal_id OR metadata->>'ownerScopeHash' IS DISTINCT FROM NEW.owner_scope_hash
 OR (metadata->>'revision')::bigint IS DISTINCT FROM NEW.revision OR metadata->>'contentHash' IS DISTINCT FROM NEW.content_hash OR metadata->>'etag' IS DISTINCT FROM NEW.etag
 OR (metadata->>'updatedAt')::timestamptz IS DISTINCT FROM NEW.updated_at
 OR dreamecho_commerce.performance_account_closed(previous,ARRAY['principalId','revision','contentHash','etag','updatedAt','ownerScopeHash']) IS NOT TRUE
 OR previous->>'principalId' IS DISTINCT FROM NEW.principal_id OR previous->>'ownerScopeHash' IS DISTINCT FROM NEW.owner_scope_hash
 OR (previous->>'revision')::bigint IS DISTINCT FROM NEW.revision-1 OR previous->>'contentHash' IS DISTINCT FROM old_hash OR previous->>'etag' IS DISTINCT FROM old_tag
 OR (previous->>'updatedAt')::timestamptz IS DISTINCT FROM old_time
 OR dreamecho_commerce.performance_account_closed(response->'snapshot',ARRAY['metadata','definition']) IS NOT TRUE
 OR response->'snapshot'->'metadata' IS DISTINCT FROM metadata OR response->'snapshot'->'definition' IS DISTINCT FROM NEW.definition_json::jsonb THEN
  RAISE EXCEPTION 'Exact immutable preference response and predecessor proof required' USING ERRCODE='23514';
 END IF;
 SELECT b.definition_json::jsonb,r.policy_id,r.revision,r.content_hash INTO source,actual_policy,actual_revision,actual_hash FROM dreamecho_operations.performance_policy_heads h
 JOIN dreamecho_operations.performance_policy_revisions r USING(tenant_id,region,policy_id,revision,operation_id)
 JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash) WHERE h.tenant_id=NEW.tenant_id AND h.region=NEW.region;
 IF (NEW.accepted_policy_id,NEW.accepted_policy_revision,NEW.accepted_policy_hash) IS DISTINCT FROM (actual_policy,actual_revision,actual_hash)
 OR (source IS NULL AND NEW.catalog_json::jsonb->>'kind' IS DISTINCT FROM 'not_configured')
 OR (source IS NOT NULL AND NEW.catalog_json::jsonb->>'kind' IS DISTINCT FROM 'configured') THEN
  RAISE EXCEPTION 'Preference pins actual current policy and public catalog version' USING ERRCODE='23514';
 END IF;
 IF dreamecho_commerce.performance_preferences_eligible(NEW.tenant_id,NEW.principal_id,NEW.region,source,NEW.definition_json::jsonb,(c.allow_development_fixture_benefits AND coalesce(current_setting('dreamecho.performance_fixture_origin_enabled',true),'off')='on'),NEW.admission_valid_until) IS NOT TRUE THEN
  RAISE EXCEPTION 'Preference requires current unexpired and origin-allowed eligibility' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_preference_revision_closed AFTER INSERT ON dreamecho_commerce.performance_preference_revisions
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_preference_revision();

CREATE FUNCTION dreamecho_commerce.close_performance_account_command()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.operation_kind='performance_preferences.replace' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_preference_revisions x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.target_principal_id AND x.region=NEW.region AND x.operation_id=NEW.operation_id AND x.revision=NEW.result_preference_revision) THEN
   RAISE EXCEPTION 'Original command requires exact preference effect' USING ERRCODE='23514';
  END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.target_principal_id AND x.region=NEW.region AND x.operation_id=NEW.operation_id AND x.entitlement_revision=NEW.result_entitlement_revision AND x.issuer_principal_id=NEW.issuer_principal_id) THEN
   RAISE EXCEPTION 'Original command requires exact entitlement effect' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_account_command_closed AFTER INSERT ON dreamecho_commerce.performance_account_commands
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_account_command();

DO $account_functions$
DECLARE f record;
BEGIN
 FOR f IN SELECT p.oid::regprocedure AS signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE n.nspname='dreamecho_commerce' AND p.proname IN ('performance_owner_scope_hash','performance_account_raw_hash','performance_account_timestamp_ns','performance_preference_etag','performance_entitlement_etag','performance_account_fingerprint','performance_account_has_role','lock_performance_account_actor','lock_performance_account','performance_account_closed','guard_performance_account_control','guard_performance_entitlement_event','guard_performance_preference_revision','guard_performance_account_command','performance_account_active_modes','performance_preferences_eligible','close_performance_account_control','close_performance_entitlement_event','close_performance_preference_revision','close_performance_account_command') LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);
  EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);
 END LOOP;
END $account_functions$;
RESET ROLE;
