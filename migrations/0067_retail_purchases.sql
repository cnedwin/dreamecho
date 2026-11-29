-- Real account purchases. No World identity or second wallet/entitlement clock.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_commerce.retail_payment_authorities_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,authority_id dreamecho_identity.opaque_id NOT NULL CHECK(authority_id~'^de_paymentauth_'),revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 service_login name NOT NULL,active boolean NOT NULL,is_current boolean NOT NULL,authority_json jsonb NOT NULL,valid_from timestamptz NOT NULL,valid_until timestamptz NOT NULL CHECK(valid_until>valid_from),approval_operation_id dreamecho_identity.opaque_id NOT NULL,approval_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,region,authority_id,revision),CHECK(authority_json->>'authorityId'=authority_id AND(authority_json->>'revision')::bigint=revision)
);
CREATE UNIQUE INDEX retail_current_authority_v1 ON dreamecho_commerce.retail_payment_authorities_v1(tenant_id,region,authority_id)WHERE is_current;
CREATE TABLE dreamecho_commerce.retail_finance_grants_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,finance_principal_id dreamecho_identity.opaque_id NOT NULL,owner_principal_id dreamecho_identity.opaque_id NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,permission text NOT NULL CHECK(permission IN('read','reconcile','refund')),service_login name NOT NULL,valid_until timestamptz NOT NULL,revoked_at timestamptz,approval_operation_id dreamecho_identity.opaque_id NOT NULL,approval_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,region,grant_id),FOREIGN KEY(tenant_id,finance_principal_id,region)REFERENCES dreamecho_identity.principals,FOREIGN KEY(tenant_id,owner_principal_id,region)REFERENCES dreamecho_identity.principals
);
ALTER TABLE dreamecho_commerce.retail_payment_authorities_v1 ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_commerce.retail_payment_authorities_v1 FORCE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_commerce.retail_finance_grants_v1 ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_commerce.retail_finance_grants_v1 FORCE ROW LEVEL SECURITY;
CREATE POLICY retail_registry_v1 ON dreamecho_commerce.retail_payment_authorities_v1 TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin()OR(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND service_login=session_user))WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
CREATE POLICY retail_finance_v1 ON dreamecho_commerce.retail_finance_grants_v1 TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin()OR(dreamecho_operations.context_matches(tenant_id,finance_principal_id,region)AND service_login=session_user))WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
CREATE FUNCTION dreamecho_commerce.retail_registry_guard_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()OR NOT dreamecho_operations.author_execution_login_safe(NEW.service_login,false)THEN RAISE EXCEPTION 'Independent audited retail finance registration required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'AND(to_jsonb(NEW)-ARRAY['active','is_current','revoked_at'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['active','is_current','revoked_at'])THEN RAISE EXCEPTION 'Immutable retail registration revision' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER retail_registry_guard_v1 BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.retail_payment_authorities_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_registry_guard_v1();
CREATE TRIGGER retail_finance_guard_v1 BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.retail_finance_grants_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_registry_guard_v1();
CREATE FUNCTION dreamecho_commerce.retail_finance_allowed_v1(t text,p text,r text,permission_name text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT dreamecho_commerce.performance_account_has_role(t,r,'OPERATOR')AND EXISTS(SELECT 1 FROM dreamecho_commerce.retail_finance_grants_v1 g WHERE(g.tenant_id,g.owner_principal_id,g.region,g.permission,g.service_login)=(t,p,r,permission_name,session_user)AND dreamecho_operations.context_matches(t,g.finance_principal_id,r)AND g.revoked_at IS NULL AND g.valid_until>clock_timestamp());
$$;
CREATE FUNCTION dreamecho_commerce.retail_authority_v1(t text,r text,id text)RETURNS jsonb LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT a.authority_json FROM dreamecho_commerce.retail_payment_authorities_v1 a WHERE(a.tenant_id,a.region,a.authority_id,a.service_login,a.active,a.is_current)=(t,r,id,session_user,true,true)AND a.valid_from<=clock_timestamp()AND a.valid_until>clock_timestamp()AND t=nullif(current_setting('dreamecho.tenant_id',true),'')AND r=nullif(current_setting('dreamecho.region',true),'')AND dreamecho_operations.author_execution_login_safe(session_user,false);
$$;
CREATE FUNCTION dreamecho_commerce.retail_account_lock_v1(t text,p text,r text,permission_name text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE actor text=nullif(current_setting('dreamecho.principal_id',true),'');k text;
BEGIN
 IF nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL THEN RAISE EXCEPTION 'Account purchase has no World context' USING ERRCODE='42501';END IF;
 IF actor=p THEN k='PLAYER';IF permission_name='refund'THEN RAISE EXCEPTION 'Independent refund approver required' USING ERRCODE='42501';END IF;
 ELSE k='OPERATOR';IF NOT dreamecho_commerce.retail_finance_allowed_v1(t,p,r,permission_name)THEN RAISE EXCEPTION 'Exact current retail finance grant required' USING ERRCODE='42501';END IF;END IF;
 PERFORM dreamecho_commerce.lock_performance_account(t,p,r,k,NULL,NULL,true);
END $$;
CREATE TABLE dreamecho_commerce.retail_orders_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,order_id dreamecho_identity.opaque_id NOT NULL CHECK(order_id~'^de_purchase_'),original_key text NOT NULL CHECK(original_key~'^[A-Za-z0-9_-]{16,128}$'),request_json jsonb NOT NULL,request_hash dreamecho_identity.digest NOT NULL,binding_json jsonb NOT NULL,binding_hash dreamecho_identity.digest NOT NULL,
 state text NOT NULL CHECK(state IN('CREATED','CONSUMED','OPEN','UNKNOWN','PAID','REFUNDED','REVOKED','UNPAID')),revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),checkout_url text NOT NULL DEFAULT '',checkout_expires_at timestamptz,cancellation text NOT NULL DEFAULT 'none'CHECK(cancellation IN('none','requested','cancelled')),last_evidence_hash text NOT NULL DEFAULT '',pending_action text NOT NULL DEFAULT ''CHECK(pending_action IN('','checkout','cancel','refund','reconciliation_required')),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,order_id),UNIQUE(tenant_id,principal_id,region,original_key),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 CHECK(octet_length(binding_json::text)<=65536 AND binding_json->>'orderId'=order_id AND binding_json->>'originalKey'=original_key AND binding_json->>'tenantId'=tenant_id AND binding_json->>'ownerPrincipalId'=principal_id AND binding_json->>'region'=region AND binding_json->>'ownerScopeHash'=dreamecho_commerce.performance_owner_scope_hash(tenant_id,principal_id,region)AND binding_json->>'audience'='dreamecho.core.retail_payment.v1'AND(binding_json->>'fence')::bigint=1)
);
CREATE TABLE dreamecho_commerce.retail_dispatches_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,order_id dreamecho_identity.opaque_id NOT NULL,command_id dreamecho_identity.opaque_id NOT NULL CHECK(command_id~'^de_purchasecommand_'),command_kind text NOT NULL CHECK(command_kind IN('checkout','cancel','refund')),original_key text NOT NULL,payload_json jsonb NOT NULL,payload_hash dreamecho_identity.digest NOT NULL,actor_principal_id dreamecho_identity.opaque_id NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),consumed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,command_id),UNIQUE(tenant_id,principal_id,region,order_id,command_kind,original_key),UNIQUE(tenant_id,principal_id,region,original_key),FOREIGN KEY(tenant_id,principal_id,region,order_id)REFERENCES dreamecho_commerce.retail_orders_v1,
 CHECK(payload_json->>'commandId'=command_id AND payload_json->>'kind'=command_kind AND payload_json->>'originalKey'=original_key)
);
CREATE UNIQUE INDEX retail_one_checkout_v1 ON dreamecho_commerce.retail_dispatches_v1(tenant_id,principal_id,region,order_id)WHERE command_kind='checkout';
CREATE TABLE dreamecho_commerce.retail_receipts_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,order_id dreamecho_identity.opaque_id NOT NULL,authority_id dreamecho_identity.opaque_id NOT NULL,event_id text NOT NULL,event_kind text NOT NULL CHECK(event_kind IN('checkout','invoice_paid','refund','revoked','cancelled','unpaid')),invoice_id text NOT NULL,original_invoice_id text NOT NULL,refund_id text NOT NULL,envelope_json text NOT NULL,evidence_hash dreamecho_identity.digest NOT NULL,actor_principal_id dreamecho_identity.opaque_id NOT NULL,entitlement_operation_id dreamecho_identity.opaque_id,existing_revocation_operation_id dreamecho_identity.opaque_id,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(tenant_id,principal_id,region,existing_revocation_operation_id)REFERENCES dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,operation_id),
 PRIMARY KEY(tenant_id,region,authority_id,event_id),UNIQUE(tenant_id,principal_id,region,entitlement_operation_id),FOREIGN KEY(tenant_id,principal_id,region,order_id)REFERENCES dreamecho_commerce.retail_orders_v1,
 CHECK(octet_length(envelope_json)<=131072 AND evidence_hash=dreamecho_commerce.performance_account_raw_hash(envelope_json))
);
CREATE UNIQUE INDEX retail_invoice_once_v1 ON dreamecho_commerce.retail_receipts_v1(tenant_id,region,authority_id,invoice_id)WHERE event_kind='invoice_paid';
CREATE UNIQUE INDEX retail_refund_once_v1 ON dreamecho_commerce.retail_receipts_v1(tenant_id,region,authority_id,refund_id)WHERE event_kind='refund';
CREATE UNIQUE INDEX retail_period_reverse_once_v1 ON dreamecho_commerce.retail_receipts_v1(tenant_id,region,authority_id,original_invoice_id)WHERE event_kind IN('refund','revoked');
CREATE TABLE dreamecho_commerce.retail_conflicts_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,order_id dreamecho_identity.opaque_id NOT NULL,evidence_hash dreamecho_identity.digest NOT NULL,original_evidence_hash text NOT NULL,reason text NOT NULL CHECK(reason IN('event_replay','invoice_replay','invalid_transition','order_binding')),envelope_json text NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(tenant_id,principal_id,region,order_id,evidence_hash),FOREIGN KEY(tenant_id,principal_id,region,order_id)REFERENCES dreamecho_commerce.retail_orders_v1
);
-- An explicit empty recharge configuration is represented by this audited table.
-- No SKU/price, fake initial balance or second wallet is seeded.
CREATE TABLE dreamecho_commerce.retail_credit_skus_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,sku_key text NOT NULL CHECK(sku_key~'^[a-z][a-z0-9_]{0,63}$'),revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),enabled boolean NOT NULL DEFAULT false,label_json jsonb NOT NULL CHECK(dreamecho_commerce.performance_account_closed(label_json,ARRAY['en','zh'])AND jsonb_typeof(label_json->'en')='string'AND jsonb_typeof(label_json->'zh')='string'AND length(label_json->>'en')BETWEEN 1 AND 120 AND length(label_json->>'zh')BETWEEN 1 AND 120 AND label_json->>'en'!~'[[:cntrl:]]'AND label_json->>'zh'!~'[[:cntrl:]]'),currency text NOT NULL CHECK(currency~'^[A-Z]{3}$'),amount_minor dreamecho_commerce.credit_units NOT NULL CHECK(amount_minor>0),credit_units dreamecho_commerce.credit_units NOT NULL CHECK(credit_units>0),approval_hash dreamecho_identity.digest NOT NULL,PRIMARY KEY(tenant_id,region,sku_key,revision)
);
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_commerce.retail_credit_skus_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
ALTER TABLE dreamecho_commerce.retail_credit_skus_v1 ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_commerce.retail_credit_skus_v1 FORCE ROW LEVEL SECURITY;
CREATE POLICY retail_credit_configuration_v1 ON dreamecho_commerce.retail_credit_skus_v1 TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin())WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
DO $rls$DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['retail_orders_v1','retail_dispatches_v1','retail_receipts_v1','retail_conflicts_v1']LOOP
  EXECUTE format('ALTER TABLE dreamecho_commerce.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_commerce.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY retail_owner_v1 ON dreamecho_commerce.%I FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,''read''))',n);
  EXECUTE format('CREATE POLICY retail_write_v1 ON dreamecho_commerce.%I FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,''reconcile'')OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,''refund''))',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_commerce.%I TO dreamecho_core',n);
  IF n<>'retail_orders_v1'THEN EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_commerce.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);END IF;
 END LOOP;
END $rls$;
CREATE POLICY retail_order_update_v1 ON dreamecho_commerce.retail_orders_v1 FOR UPDATE TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile')OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'refund'))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile')OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'refund'));
GRANT UPDATE(state,revision,checkout_url,checkout_expires_at,cancellation,last_evidence_hash,pending_action)ON dreamecho_commerce.retail_orders_v1 TO dreamecho_core;
-- Credit products have no seeded price. Only enabled independently approved
-- SKUs can reach the same existing CREDIT wallet and balanced ledger.
CREATE FUNCTION dreamecho_commerce.retail_existing_wallet_id_v1(t text,p text,r text,kind text)RETURNS text LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE part text;input text='';raw bytea;acc bigint=0;bits integer=0;n integer;result text='';alphabet text='0123456789abcdefghjkmnpqrstvwxyz';
BEGIN
 FOREACH part IN ARRAY ARRAY[t,p,r,'CREDIT',kind]LOOP input=input||octet_length(part)::text||':'||part;END LOOP;raw=substr(sha256(convert_to(input,'UTF8')),1,16);
 FOR n IN 0..15 LOOP acc=(acc<<8)|get_byte(raw,n);bits=bits+8;WHILE bits>=5 LOOP bits=bits-5;result=result||substr(alphabet,((acc>>bits)&31)::integer+1,1);END LOOP;acc=acc&((1::bigint<<bits)-1);END LOOP;
 IF bits>0 THEN result=result||substr(alphabet,((acc<<(5-bits))&31)::integer+1,1);END IF;RETURN'de_wallet_'||result;
END $$;
CREATE TABLE dreamecho_commerce.retail_credit_effects_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,authority_id dreamecho_identity.opaque_id NOT NULL,event_id text NOT NULL,
 nominal_units dreamecho_commerce.credit_units NOT NULL CHECK(nominal_units>0),wallet_delta dreamecho_commerce.signed_units NOT NULL,debt_delta dreamecho_commerce.signed_units NOT NULL,ledger_id dreamecho_identity.opaque_id,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,authority_id,event_id),
 FOREIGN KEY(tenant_id,region,authority_id,event_id)REFERENCES dreamecho_commerce.retail_receipts_v1(tenant_id,region,authority_id,event_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,ledger_id)REFERENCES dreamecho_commerce.ledger_transactions DEFERRABLE INITIALLY DEFERRED,
 CHECK((wallet_delta=0)=(ledger_id IS NULL))
);
ALTER TABLE dreamecho_commerce.retail_credit_effects_v1 ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_commerce.retail_credit_effects_v1 FORCE ROW LEVEL SECURITY;
CREATE POLICY retail_credit_effect_scope_v1 ON dreamecho_commerce.retail_credit_effects_v1 TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'read'))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile'));
GRANT SELECT,INSERT ON dreamecho_commerce.retail_credit_effects_v1 TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_commerce.retail_credit_effects_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_commerce.retail_credit_debt_v1(t text,p text,r text)RETURNS numeric LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$ SELECT coalesce(sum(debt_delta),0)FROM dreamecho_commerce.retail_credit_effects_v1 WHERE(tenant_id,principal_id,region)=(t,p,r) $$;
CREATE POLICY retail_sku_catalog_v1 ON dreamecho_commerce.retail_credit_skus_v1 FOR SELECT TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND(dreamecho_commerce.performance_account_has_role(tenant_id,region,'PLAYER')OR dreamecho_commerce.performance_account_has_role(tenant_id,region,'OPERATOR')));
GRANT SELECT ON dreamecho_commerce.retail_credit_skus_v1 TO dreamecho_core;
CREATE FUNCTION dreamecho_commerce.retail_credit_products_v1(t text,p text,r text,currency_name text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE result jsonb;BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.accounts a WHERE(a.tenant_id,a.principal_id,a.region,a.account_id,a.currency,a.allow_negative)=(t,p,r,dreamecho_commerce.retail_existing_wallet_id_v1(t,p,r,'user'),'CREDIT',false))OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.accounts a WHERE(a.tenant_id,a.principal_id,a.region,a.account_id,a.currency,a.allow_negative)=(t,p,r,dreamecho_commerce.retail_existing_wallet_id_v1(t,p,r,'clearing'),'CREDIT',true))THEN RETURN'[]'::jsonb;END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('schemaVersion','1','kind','credit_topup','productKey',sku_key,'policyTag','retail-credit-sku:'||sku_key||':'||revision::text||':'||approval_hash,'benefitsHash',dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(snapshot)),'benefits',NULL,'currency',currency,'amountMinor',amount_minor::text,'creditUnits',credit_units::text,'creditSku',snapshot)ORDER BY sku_key),'[]'::jsonb)INTO result
 FROM(SELECT DISTINCT ON(sku_key)*,jsonb_build_object('key',sku_key,'revision',revision,'label',label_json,'currency',currency,'amountMinor',amount_minor::text,'creditUnits',credit_units::text,'approvalHash',approval_hash)snapshot FROM dreamecho_commerce.retail_credit_skus_v1 WHERE tenant_id=t AND region=r ORDER BY sku_key,revision DESC)s WHERE enabled AND currency=currency_name;RETURN result;
END $$;
-- A registered finance actor sees/writes only wallet metadata for an account
-- granted that exact purpose. Immutable financial receipt linkage still guards
-- the new effects; ordinary wallet solvency/balance/creation guards stay active.
DO $finance_wallet$DECLARE n text;predicate text;BEGIN
 FOREACH n IN ARRAY ARRAY['accounts','ledger_transactions','ledger_entries','wallet_clocks']LOOP
  EXECUTE format('CREATE POLICY retail_finance_wallet_read_v1 ON dreamecho_commerce.%I FOR SELECT TO dreamecho_core USING(dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,''read''))',n);
  IF n='accounts'THEN CONTINUE;END IF;
  predicate=format('dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,''reconcile'')AND EXISTS(SELECT 1 FROM dreamecho_commerce.retail_credit_effects_v1 effect JOIN dreamecho_commerce.retail_receipts_v1 receipt ON(receipt.tenant_id,receipt.principal_id,receipt.region,receipt.authority_id,receipt.event_id)=(effect.tenant_id,effect.principal_id,effect.region,effect.authority_id,effect.event_id)WHERE(effect.tenant_id,effect.principal_id,effect.region)=(%I.tenant_id,%I.principal_id,%I.region)AND effect.creation_xid=pg_current_xact_id()AND receipt.creation_xid=pg_current_xact_id()AND receipt.actor_principal_id=nullif(current_setting(''dreamecho.principal_id'',true),'''')',n,n,n);
  IF n='ledger_transactions'THEN predicate=predicate||format('AND effect.ledger_id=%I.transaction_id AND %I.currency=''CREDIT'')',n,n);
  ELSIF n='ledger_entries'THEN predicate=predicate||format('AND effect.ledger_id=%I.transaction_id AND %I.currency=''CREDIT''AND((%I.account_id=dreamecho_commerce.retail_existing_wallet_id_v1(effect.tenant_id,effect.principal_id,effect.region,''user'')AND %I.units=effect.wallet_delta)OR(%I.account_id=dreamecho_commerce.retail_existing_wallet_id_v1(effect.tenant_id,effect.principal_id,effect.region,''clearing'')AND %I.units=-effect.wallet_delta)))',n,n,n,n,n,n);
  ELSE predicate=predicate||format('AND %I.account_id IN(dreamecho_commerce.retail_existing_wallet_id_v1(effect.tenant_id,effect.principal_id,effect.region,''user''),dreamecho_commerce.retail_existing_wallet_id_v1(effect.tenant_id,effect.principal_id,effect.region,''clearing'')))',n);END IF;
  EXECUTE format('CREATE POLICY retail_finance_wallet_insert_v1 ON dreamecho_commerce.%I FOR INSERT TO dreamecho_core WITH CHECK(%s)',n,predicate);
 END LOOP;
END $finance_wallet$;
CREATE POLICY retail_finance_wallet_clock_v1 ON dreamecho_commerce.wallet_clocks FOR UPDATE TO dreamecho_core USING(dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile'))WITH CHECK(dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile'));
CREATE POLICY retail_finance_wallet_lock_v1 ON dreamecho_commerce.accounts FOR UPDATE TO dreamecho_core USING(dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile'))WITH CHECK(false);
CREATE POLICY retail_finance_hold_read_v1 ON dreamecho_commerce.account_holds FOR SELECT TO dreamecho_core USING(dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'read'));
CREATE FUNCTION dreamecho_commerce.retail_credit_apply_v1(receipt dreamecho_commerce.retail_receipts_v1)RETURNS void LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE o dreamecho_commerce.retail_orders_v1%ROWTYPE;user_id text;clearing_id text;nominal numeric;balance numeric;held numeric;debt numeric;delta numeric;change numeric;ledger text;
BEGIN
 SELECT *INTO STRICT o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region,order_id)=(receipt.tenant_id,receipt.principal_id,receipt.region,receipt.order_id);IF o.binding_json#>>'{product,kind}'<>'credit_topup'OR receipt.event_kind NOT IN('invoice_paid','refund','revoked')THEN RAISE EXCEPTION 'Real credit SKU financial receipt required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.funding.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(receipt.tenant_id,receipt.principal_id,receipt.region),0));
 user_id=dreamecho_commerce.retail_existing_wallet_id_v1(receipt.tenant_id,receipt.principal_id,receipt.region,'user');clearing_id=dreamecho_commerce.retail_existing_wallet_id_v1(receipt.tenant_id,receipt.principal_id,receipt.region,'clearing');
 PERFORM 1 FROM dreamecho_commerce.accounts WHERE(tenant_id,principal_id,region)=(receipt.tenant_id,receipt.principal_id,receipt.region)AND account_id IN(user_id,clearing_id)ORDER BY account_id FOR UPDATE;
 SELECT coalesce(sum(units),0)INTO balance FROM dreamecho_commerce.ledger_entries WHERE(tenant_id,principal_id,region,account_id)=(receipt.tenant_id,receipt.principal_id,receipt.region,user_id);SELECT coalesce(sum(held_units),0)INTO held FROM dreamecho_commerce.account_holds WHERE(tenant_id,principal_id,region,account_id)=(receipt.tenant_id,receipt.principal_id,receipt.region,user_id);
 nominal=(o.binding_json#>>'{product,creditUnits}')::numeric;debt=dreamecho_commerce.retail_credit_debt_v1(receipt.tenant_id,receipt.principal_id,receipt.region);
 IF receipt.event_kind='invoice_paid'THEN change=-least(debt,nominal);delta=nominal+change;ELSE delta=-least(nominal,greatest(0,balance-held));change=nominal+delta;END IF;
 IF delta<>0 THEN
  ledger=dreamecho_commerce.retail_id_v1('ledger',receipt.tenant_id||':'||receipt.principal_id||':'||receipt.authority_id||':'||receipt.event_id);
 END IF;
 INSERT INTO dreamecho_commerce.retail_credit_effects_v1(tenant_id,principal_id,region,authority_id,event_id,nominal_units,wallet_delta,debt_delta,ledger_id)VALUES(receipt.tenant_id,receipt.principal_id,receipt.region,receipt.authority_id,receipt.event_id,nominal,delta,change,ledger);
 IF delta<>0 THEN
  INSERT INTO dreamecho_commerce.ledger_transactions(tenant_id,principal_id,region,transaction_id,currency,operation_key)VALUES(receipt.tenant_id,receipt.principal_id,receipt.region,ledger,'CREDIT','retail:'||receipt.event_id);
  INSERT INTO dreamecho_commerce.ledger_entries(tenant_id,principal_id,region,transaction_id,entry_id,account_id,currency,units)VALUES
   (receipt.tenant_id,receipt.principal_id,receipt.region,ledger,dreamecho_commerce.retail_id_v1('ledgerentry',ledger||':user'),user_id,'CREDIT',delta),
   (receipt.tenant_id,receipt.principal_id,receipt.region,ledger,dreamecho_commerce.retail_id_v1('ledgerentry',ledger||':clearing'),clearing_id,'CREDIT',-delta);
 END IF;

END $$;
CREATE FUNCTION dreamecho_commerce.retail_credit_effect_guard_v1()RETURNS trigger LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE receipt dreamecho_commerce.retail_receipts_v1%ROWTYPE;delta numeric;entries integer;debt numeric;balance numeric;held numeric;expected_wallet numeric;expected_debt numeric;user_id text;clearing_id text;expected_ledger text;BEGIN
 SELECT *INTO STRICT receipt FROM dreamecho_commerce.retail_receipts_v1 WHERE(tenant_id,principal_id,region,authority_id,event_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.authority_id,NEW.event_id);
 IF receipt.creation_xid<>pg_current_xact_id()OR receipt.actor_principal_id IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'')OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_orders_v1 o WHERE(o.tenant_id,o.principal_id,o.region,o.order_id)=(receipt.tenant_id,receipt.principal_id,receipt.region,receipt.order_id)AND o.binding_json#>>'{product,kind}'='credit_topup'AND(o.binding_json#>>'{product,creditUnits}')::numeric=NEW.nominal_units)THEN RAISE EXCEPTION 'Exact same-UOW real credit purchase receipt required' USING ERRCODE='23514';END IF;
 IF(receipt.event_kind='invoice_paid'AND(NEW.wallet_delta<0 OR NEW.debt_delta>0 OR NEW.wallet_delta-NEW.debt_delta<>NEW.nominal_units))OR(receipt.event_kind IN('refund','revoked')AND(NEW.wallet_delta>0 OR NEW.debt_delta<0 OR-NEW.wallet_delta+NEW.debt_delta<>NEW.nominal_units))OR receipt.event_kind NOT IN('invoice_paid','refund','revoked')THEN RAISE EXCEPTION 'Full original credit fulfilment/reversal is exact' USING ERRCODE='23514';END IF;

 PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'reconcile');
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.funding.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(NEW.tenant_id,NEW.principal_id,NEW.region),0));
 user_id=dreamecho_commerce.retail_existing_wallet_id_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'user');clearing_id=dreamecho_commerce.retail_existing_wallet_id_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'clearing');
 PERFORM 1 FROM dreamecho_commerce.accounts WHERE(tenant_id,principal_id,region)=(NEW.tenant_id,NEW.principal_id,NEW.region)AND account_id IN(user_id,clearing_id)ORDER BY account_id FOR UPDATE;
 SELECT coalesce(sum(units),0)INTO balance FROM dreamecho_commerce.ledger_entries WHERE(tenant_id,principal_id,region,account_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,user_id);
 SELECT coalesce(sum(held_units),0)INTO held FROM dreamecho_commerce.account_holds WHERE(tenant_id,principal_id,region,account_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,user_id);
 debt=dreamecho_commerce.retail_credit_debt_v1(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF receipt.event_kind='invoice_paid'THEN expected_debt=-least(debt,NEW.nominal_units);expected_wallet=NEW.nominal_units+expected_debt;ELSE expected_wallet=-least(NEW.nominal_units,greatest(0,balance-held));expected_debt=NEW.nominal_units+expected_wallet;END IF;
 IF expected_wallet<>0 THEN expected_ledger=dreamecho_commerce.retail_id_v1('ledger',receipt.tenant_id||':'||receipt.principal_id||':'||receipt.authority_id||':'||receipt.event_id);END IF;
 IF(NEW.wallet_delta,NEW.debt_delta,NEW.ledger_id)IS DISTINCT FROM(expected_wallet,expected_debt,expected_ledger)THEN RAISE EXCEPTION 'Exact current sole-wallet balance/holds/debt repayment and original receipt ledger required' USING ERRCODE='23514';END IF;
 debt=debt+NEW.debt_delta;IF debt<0 OR debt>999999999999999999 THEN RAISE EXCEPTION 'Bounded real credit debt required' USING ERRCODE='23514';END IF;NEW.creation_xid=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER retail_credit_effect_guard_v1 BEFORE INSERT ON dreamecho_commerce.retail_credit_effects_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_credit_effect_guard_v1();
CREATE FUNCTION dreamecho_commerce.retail_credit_effect_closed_v1()RETURNS trigger LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE delta numeric;entries integer;BEGIN
 IF NEW.wallet_delta<>0 THEN
  SELECT count(*),coalesce(sum(CASE WHEN account_id=dreamecho_commerce.retail_existing_wallet_id_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'user')THEN units ELSE 0 END),0)INTO entries,delta FROM dreamecho_commerce.ledger_entries WHERE(tenant_id,principal_id,region,transaction_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.ledger_id);
  IF entries<>2 OR delta<>NEW.wallet_delta OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.ledger_entries entry WHERE(entry.tenant_id,entry.principal_id,entry.region,entry.transaction_id,entry.account_id,entry.currency,entry.units)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.ledger_id,dreamecho_commerce.retail_existing_wallet_id_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'clearing'),'CREDIT',-NEW.wallet_delta))OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.ledger_transactions h WHERE(h.tenant_id,h.principal_id,h.region,h.transaction_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.ledger_id)AND h.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Actual sole-wallet balanced same-UOW ledger required' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER retail_credit_effect_closed_v1 AFTER INSERT ON dreamecho_commerce.retail_credit_effects_v1 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_credit_effect_closed_v1();
CREATE FUNCTION dreamecho_commerce.retail_credit_receipt_closed_v1()RETURNS trigger LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.event_kind IN('invoice_paid','refund','revoked')AND NEW.envelope_json::jsonb#>>'{payload,binding,product,kind}'='credit_topup'AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_credit_effects_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.authority_id,x.event_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.authority_id,NEW.event_id)AND x.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Credit receipt closes with its real ledger/debt effect' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER retail_credit_receipt_closed_v1 AFTER INSERT ON dreamecho_commerce.retail_receipts_v1 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_credit_receipt_closed_v1();
CREATE FUNCTION dreamecho_commerce.retail_debt_blocks_new_spend_v1()RETURNS trigger LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.held_units>0 AND(TG_OP='INSERT'OR NEW.held_units>OLD.held_units)THEN
  PERFORM 1 FROM dreamecho_commerce.accounts WHERE(tenant_id,principal_id,region,account_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.account_id)FOR UPDATE;
  IF dreamecho_commerce.retail_credit_debt_v1(NEW.tenant_id,NEW.principal_id,NEW.region)>0 THEN RAISE EXCEPTION 'Outstanding real refund debt blocks new spending; original held/unknown funds remain untouched' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER aaa_retail_debt_guard_v1 BEFORE INSERT OR UPDATE ON dreamecho_commerce.reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_debt_blocks_new_spend_v1();
CREATE TRIGGER aaa_retail_debt_guard_v1 BEFORE INSERT OR UPDATE ON dreamecho_commerce.account_money_reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_debt_blocks_new_spend_v1();

-- Verified out-of-order refund/revocation is durable pending evidence, never a
-- fabricated paid invoice. A later actual paid invoice closes its dependency.
CREATE TABLE dreamecho_commerce.retail_deferred_receipts_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,order_id dreamecho_identity.opaque_id NOT NULL,evidence_hash dreamecho_identity.digest NOT NULL,original_invoice_id text NOT NULL,envelope_json text NOT NULL,actor_principal_id dreamecho_identity.opaque_id NOT NULL,observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),resolved_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,order_id,evidence_hash),FOREIGN KEY(tenant_id,principal_id,region,order_id)REFERENCES dreamecho_commerce.retail_orders_v1,
 CHECK(evidence_hash=dreamecho_commerce.performance_account_raw_hash(envelope_json)AND octet_length(envelope_json)<=131072 AND envelope_json::jsonb#>>'{payload,kind}'IN('refund','revoked')AND envelope_json::jsonb#>>'{payload,originalInvoiceId}'=original_invoice_id)
);
ALTER TABLE dreamecho_commerce.retail_deferred_receipts_v1 ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_commerce.retail_deferred_receipts_v1 FORCE ROW LEVEL SECURITY;
CREATE POLICY retail_deferred_read_v1 ON dreamecho_commerce.retail_deferred_receipts_v1 FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'read'));
CREATE POLICY retail_deferred_write_v1 ON dreamecho_commerce.retail_deferred_receipts_v1 FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile'));
CREATE POLICY retail_deferred_resolve_v1 ON dreamecho_commerce.retail_deferred_receipts_v1 FOR UPDATE TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile'))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR dreamecho_commerce.retail_finance_allowed_v1(tenant_id,principal_id,region,'reconcile'));
GRANT SELECT,INSERT ON dreamecho_commerce.retail_deferred_receipts_v1 TO dreamecho_core;GRANT UPDATE(resolved_at)ON dreamecho_commerce.retail_deferred_receipts_v1 TO dreamecho_core;
CREATE FUNCTION dreamecho_commerce.retail_deferred_guard_v1()RETURNS trigger LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE o dreamecho_commerce.retail_orders_v1%ROWTYPE;payload jsonb;BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Verified deferred payment audit is immutable' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'reconcile');SELECT *INTO STRICT o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region,order_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id)FOR UPDATE;payload=NEW.envelope_json::jsonb->'payload';
 IF TG_OP='INSERT'THEN
  IF NEW.resolved_at IS NOT NULL OR NEW.actor_principal_id IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'')OR payload->'binding'IS DISTINCT FROM o.binding_json OR dreamecho_commerce.retail_authority_v1(NEW.tenant_id,NEW.region,o.binding_json#>>'{authority,authorityId}')IS DISTINCT FROM o.binding_json->'authority'OR(SELECT count(*)FROM(SELECT 1 FROM dreamecho_commerce.retail_deferred_receipts_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.order_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id)AND d.resolved_at IS NULL LIMIT 9)x)>=8 THEN RAISE EXCEPTION 'Bounded exact current original deferred financial evidence required' USING ERRCODE='23514';END IF;NEW.creation_xid=pg_current_xact_id();NEW.observed_at=clock_timestamp();
 ELSE
  IF OLD.resolved_at IS NOT NULL OR NEW.resolved_at IS NULL OR(to_jsonb(NEW)-'resolved_at')IS DISTINCT FROM(to_jsonb(OLD)-'resolved_at')OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 receipt WHERE(receipt.tenant_id,receipt.principal_id,receipt.region,receipt.order_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id)AND(receipt.envelope_json::jsonb->'payload')-ARRAY['issuedAt','expiresAt','eventId','commandId']IS NOT DISTINCT FROM payload-ARRAY['issuedAt','expiresAt','eventId','commandId'])THEN RAISE EXCEPTION 'Only actual immutable original fulfilment resolves deferred evidence' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER retail_deferred_guard_v1 BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.retail_deferred_receipts_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_deferred_guard_v1();

-- Current read/display authority is separate from all immutable order/receipts.
CREATE FUNCTION dreamecho_commerce.retail_finance_read_deadline_v1(t text,p text,r text)RETURNS timestamptz LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT max(g.valid_until)FROM dreamecho_commerce.retail_finance_grants_v1 g WHERE(g.tenant_id,g.owner_principal_id,g.region,g.permission,g.service_login)=(t,p,r,'read',session_user)AND dreamecho_operations.context_matches(t,g.finance_principal_id,r)AND g.revoked_at IS NULL AND g.valid_until>clock_timestamp()AND dreamecho_commerce.performance_account_has_role(t,r,'OPERATOR');
$$;
CREATE FUNCTION dreamecho_commerce.retail_display_lease_v1(t text,p text,r text,subject_until timestamptz,order_ids text[])RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE actor text=nullif(current_setting('dreamecho.principal_id',true),'');issued timestamptz;expiry timestamptz;member_until timestamptz;proof_until timestamptz;grant_until timestamptz;checkouts jsonb;role_name text;
BEGIN
 PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,'read');issued=clock_timestamp();role_name=CASE WHEN actor=p THEN'PLAYER'ELSE'OPERATOR'END;
 IF coalesce(cardinality(order_ids),0)>64 OR EXISTS(SELECT 1 FROM unnest(order_ids)id WHERE id IS NULL OR id!~'^de_purchase_[0-9a-hjkmnp-tv-z]{26}$')OR(SELECT count(DISTINCT id)FROM unnest(order_ids)id)<>coalesce(cardinality(order_ids),0)THEN RAISE EXCEPTION 'Bounded exact original order display identities required' USING ERRCODE='23514';END IF;
 SELECT max(m.valid_until)INTO member_until FROM dreamecho_identity.memberships m JOIN dreamecho_identity.session_controls c USING(tenant_id,principal_id,region)WHERE(m.tenant_id,m.principal_id,m.region,m.role_name)=(t,actor,r,role_name)AND c.active AND m.authorization_version=c.authorization_version AND m.valid_until>issued;
 SELECT a.proof_expires_at INTO proof_until FROM dreamecho_operations.authority_continuity a WHERE(a.tenant_id,a.principal_id,a.region)=(t,actor,r)ORDER BY generation DESC LIMIT 1;
 expiry=least(issued+interval '15 seconds',subject_until,member_until,proof_until);IF actor<>p THEN grant_until=dreamecho_commerce.retail_finance_read_deadline_v1(t,p,r);IF grant_until IS NULL THEN RAISE EXCEPTION 'Current scoped retail read grant required' USING ERRCODE='42501';END IF;expiry=least(expiry,grant_until);END IF;
 IF subject_until IS NULL OR member_until IS NULL OR proof_until IS NULL OR expiry<=clock_timestamp()OR floor(extract(epoch FROM(expiry-issued))*1000)<1 THEN RAISE EXCEPTION 'Current finite subject/member/writer display authority required' USING ERRCODE='42501';END IF;
 IF(SELECT count(*)FROM dreamecho_commerce.retail_orders_v1 o WHERE(o.tenant_id,o.principal_id,o.region)=(t,p,r)AND o.order_id=ANY(order_ids))<>coalesce(cardinality(order_ids),0)THEN RAISE EXCEPTION 'Only actually read original orders receive display deadlines' USING ERRCODE='42501';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('orderId',o.order_id,'expiresAt',o.checkout_expires_at,'available',coalesce(o.state='OPEN'AND o.cancellation<>'cancelled'AND o.checkout_url<>''AND o.checkout_expires_at>issued,false))ORDER BY wanted.n),'[]'::jsonb)INTO checkouts FROM unnest(order_ids)WITH ORDINALITY wanted(id,n)JOIN dreamecho_commerce.retail_orders_v1 o ON(o.tenant_id,o.principal_id,o.region,o.order_id)=(t,p,r,wanted.id);
 RETURN jsonb_build_object('schemaVersion','1','tenantId',t,'ownerPrincipalId',p,'region',r,'ownerScopeHash',dreamecho_commerce.performance_owner_scope_hash(t,p,r),'issuedAt',issued,'expiresAt',expiry,'maxAgeMs',floor(extract(epoch FROM(expiry-issued))*1000),'checkouts',checkouts);
END $$;

CREATE FUNCTION dreamecho_commerce.retail_id_v1(kind text,seed text)RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$ SELECT 'de_'||kind||'_'||substr(encode(sha256(convert_to('dreamecho.retail.identity.v1:'||seed,'UTF8')),'hex'),1,26) $$;
CREATE FUNCTION dreamecho_commerce.retail_order_view_v1(o dreamecho_commerce.retail_orders_v1)RETURNS jsonb LANGUAGE sql STABLE SET search_path=pg_catalog AS $$ SELECT jsonb_build_object('schemaVersion','1','kind','retail_order','binding',o.binding_json,'state',o.state,'revision',o.revision,'checkoutUrl',o.checkout_url,'cancellation',o.cancellation,'lastEvidenceHash',o.last_evidence_hash,'creditDebt',dreamecho_commerce.retail_credit_debt_v1(o.tenant_id,o.principal_id,o.region)::text,'pendingAction',o.pending_action,'createdAt',o.created_at) $$;
CREATE FUNCTION dreamecho_commerce.retail_catalog_v1(t text,p text,r text,aid text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE authority jsonb;result jsonb;BEGIN
 PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,'read');authority=dreamecho_commerce.retail_authority_v1(t,r,aid);IF authority IS NULL THEN RAISE EXCEPTION 'Retail payments disabled' USING ERRCODE='42501';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('schemaVersion','1','kind','subscription','productKey',sub->>'key','policyTag',v.etag,'benefits',benefits,'benefitsHash',dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(benefits)),'currency',sub#>>'{price,currency}','amountMinor',sub#>>'{price,minorUnits}','creditUnits','0')ORDER BY sub->>'key'),'[]'::jsonb)INTO result
 FROM dreamecho_operations.performance_policy_heads h JOIN dreamecho_operations.performance_policy_revisions v USING(tenant_id,region,policy_id,revision,operation_id)JOIN dreamecho_operations.performance_policy_bodies body USING(tenant_id,region,content_hash)
 CROSS JOIN LATERAL jsonb_array_elements(body.definition_json::jsonb->'subscriptions')sub
 CROSS JOIN LATERAL(SELECT jsonb_build_object('schemaVersion','1','sourcePolicy',jsonb_build_object('policyId',v.policy_id,'revision',v.revision,'contentHash',v.content_hash),'subscription',sub,'quotaPolicies',coalesce((SELECT jsonb_agg(rule ORDER BY wanted.n)FROM jsonb_array_elements_text(sub->'quotaPolicyKeys')WITH ORDINALITY wanted(key,n)JOIN LATERAL(SELECT value rule FROM jsonb_array_elements(body.definition_json::jsonb->'quotaPolicies')WHERE value->>'key'=wanted.key)q ON true),'[]'::jsonb))benefits)b
 WHERE h.tenant_id=t AND h.region=r AND sub->'enabled'='true'::jsonb AND sub#>>'{price,currency}'=authority->>'currency'AND(sub#>>'{price,minorUnits}')::numeric>0;
 RETURN result||dreamecho_commerce.retail_credit_products_v1(t,p,r,authority->>'currency');
END $$;
CREATE FUNCTION dreamecho_commerce.retail_begin_v1(t text,p text,r text,aid text,key text,request jsonb)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE o dreamecho_commerce.retail_orders_v1%ROWTYPE;product jsonb;authority jsonb;binding jsonb;oid text;
BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r)OR key!~'^[A-Za-z0-9_-]{16,128}$'OR NOT dreamecho_commerce.performance_account_closed(request,ARRAY['schemaVersion','productKey','policyTag','benefitsHash'])OR request->>'schemaVersion'<>'1'THEN RAISE EXCEPTION 'Exact original account purchase required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,'checkout');
 SELECT *INTO o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region,original_key)=(t,p,r,key)FOR UPDATE;
 IF FOUND THEN IF o.request_json IS DISTINCT FROM request THEN RAISE EXCEPTION 'Original purchase key conflict' USING ERRCODE='23505';END IF;RETURN jsonb_build_object('fresh',false,'order',dreamecho_commerce.retail_order_view_v1(o));END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_commerce.retail_orders_v1 old WHERE(old.tenant_id,old.principal_id,old.region)=(t,p,r)AND old.binding_json#>>'{product,productKey}'=request->>'productKey'AND(old.state IN('CREATED','CONSUMED','OPEN','UNKNOWN')OR(old.state IN('PAID','REFUNDED','REVOKED')AND old.binding_json#>>'{product,kind}'='subscription'AND(old.cancellation<>'cancelled'OR EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 paid WHERE(paid.tenant_id,paid.principal_id,paid.region,paid.order_id,paid.event_kind)=(t,p,r,old.order_id,'invoice_paid')AND(paid.envelope_json::jsonb#>>'{payload,periodEnd}')::timestamptz>clock_timestamp())))))THEN RAISE EXCEPTION 'Read the existing unresolved/original subscription instead of buying again' USING ERRCODE='23514';END IF;
 IF(SELECT count(*)FROM(SELECT 1 FROM dreamecho_commerce.retail_orders_v1 old WHERE(old.tenant_id,old.principal_id,old.region)=(t,p,r)AND(old.state IN('CREATED','CONSUMED','OPEN','UNKNOWN')OR(old.state='PAID'AND old.binding_json#>>'{product,kind}'='subscription'AND old.cancellation<>'cancelled'))LIMIT 65)x)>=64 THEN RAISE EXCEPTION 'Current purchase capacity exceeded; preserve originals' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_commerce.retail_dispatches_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.original_key)=(t,p,r,key))THEN RAISE EXCEPTION 'Original key already belongs to another financial command' USING ERRCODE='23505';END IF;
 SELECT value INTO product FROM jsonb_array_elements(dreamecho_commerce.retail_catalog_v1(t,p,r,aid))WHERE(value->>'productKey',value->>'policyTag',value->>'benefitsHash')=(request->>'productKey',request->>'policyTag',request->>'benefitsHash');IF product IS NULL THEN RAISE EXCEPTION 'Exact current retail price and frozen benefits required' USING ERRCODE='23514';END IF;
 authority=dreamecho_commerce.retail_authority_v1(t,r,aid);oid=dreamecho_commerce.retail_id_v1('purchase',t||':'||p||':'||r||':'||key);
 binding=jsonb_build_object('schemaVersion','1','audience','dreamecho.core.retail_payment.v1','tenantId',t,'ownerPrincipalId',p,'ownerScopeHash',dreamecho_commerce.performance_owner_scope_hash(t,p,r),'region',r,'orderId',oid,'originalKey',key,'providerKey','retail:'||oid,'fence',1,'authority',authority,'product',product);
 INSERT INTO dreamecho_commerce.retail_orders_v1(tenant_id,principal_id,region,order_id,original_key,request_json,request_hash,binding_json,binding_hash,state,revision)VALUES(t,p,r,oid,key,request,dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(request)),binding,dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(binding)),'CREATED',1)RETURNING *INTO o;RETURN jsonb_build_object('fresh',true,'order',dreamecho_commerce.retail_order_view_v1(o));
END $$;
CREATE FUNCTION dreamecho_commerce.retail_consume_v1(t text,p text,r text,oid text,d jsonb)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE o dreamecho_commerce.retail_orders_v1%ROWTYPE;old dreamecho_commerce.retail_dispatches_v1%ROWTYPE;k text=d->>'kind';key text=d->>'originalKey';
BEGIN
 IF k NOT IN('checkout','cancel','refund')OR key!~'^[A-Za-z0-9_-]{16,128}$'THEN RAISE EXCEPTION 'Closed retail action required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,k);
 SELECT *INTO STRICT o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid)FOR UPDATE;
 IF d->'binding'IS DISTINCT FROM o.binding_json OR dreamecho_commerce.retail_authority_v1(t,r,o.binding_json#>>'{authority,authorityId}')IS DISTINCT FROM o.binding_json->'authority'THEN RAISE EXCEPTION 'Current original merchant authority required' USING ERRCODE='42501';END IF;
 SELECT *INTO old FROM dreamecho_commerce.retail_dispatches_v1 WHERE(tenant_id,principal_id,region,order_id,command_kind,original_key)=(t,p,r,oid,k,key);
 IF FOUND THEN IF old.payload_json-ARRAY['commandId','payloadHash']IS DISTINCT FROM d-ARRAY['commandId','payloadHash']THEN RAISE EXCEPTION 'Original financial command conflict' USING ERRCODE='23505';END IF;RETURN jsonb_build_object('fresh',false,'dispatch',old.payload_json);END IF;
 IF(k='checkout'AND o.state<>'CREATED')OR(k='cancel'AND(o.state NOT IN('PAID','REFUNDED','REVOKED')OR o.cancellation<>'none'))OR(k='refund'AND(o.state NOT IN('PAID','REFUNDED','REVOKED')OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 WHERE(tenant_id,principal_id,region,order_id,event_kind,invoice_id)=(t,p,r,oid,'invoice_paid',d->>'invoiceId'))))OR o.pending_action<>''THEN RAISE EXCEPTION 'Financial operation is pending or unavailable; read original only' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_commerce.retail_orders_v1 other WHERE(other.tenant_id,other.principal_id,other.region,other.original_key)=(t,p,r,key)AND other.order_id<>oid)THEN RAISE EXCEPTION 'Original key belongs to another purchase' USING ERRCODE='23505';END IF;
 IF k='refund'AND EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 original WHERE(original.tenant_id,original.principal_id,original.region,original.order_id,original.original_invoice_id)=(t,p,r,oid,d->>'invoiceId')AND original.event_kind IN('refund','revoked'))THEN RAISE EXCEPTION 'A financially reversed original invoice cannot dispatch another refund' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_commerce.retail_dispatches_v1(tenant_id,principal_id,region,order_id,command_id,command_kind,original_key,payload_json,payload_hash,actor_principal_id)VALUES(t,p,r,oid,d->>'commandId',k,key,d,d->>'payloadHash',nullif(current_setting('dreamecho.principal_id',true),''));
 UPDATE dreamecho_commerce.retail_orders_v1 SET state=CASE WHEN k='checkout'THEN'CONSUMED'ELSE state END,cancellation=CASE WHEN k='cancel'THEN'requested'ELSE cancellation END,pending_action=k,revision=revision+1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid);
 RETURN jsonb_build_object('fresh',true,'dispatch',d);
END $$;
CREATE FUNCTION dreamecho_commerce.retail_write_guard_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o dreamecho_commerce.retail_orders_v1%ROWTYPE;body jsonb;kind text;permission_name text;actual_hash text;
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Retail history is immutable' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME='retail_orders_v1'THEN
  PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,CASE WHEN TG_OP='INSERT'THEN'checkout'WHEN NEW.pending_action='refund'THEN'refund'ELSE'reconcile'END);
  IF TG_OP='INSERT'THEN
   IF dreamecho_commerce.performance_account_closed(NEW.binding_json,ARRAY['schemaVersion','audience','tenantId','ownerPrincipalId','ownerScopeHash','region','orderId','originalKey','providerKey','fence','authority','product'])IS NOT TRUE OR NEW.binding_json->>'schemaVersion'IS DISTINCT FROM'1'OR NEW.binding_json->>'providerKey'IS DISTINCT FROM'retail:'||NEW.order_id OR NEW.order_id IS DISTINCT FROM dreamecho_commerce.retail_id_v1('purchase',NEW.tenant_id||':'||NEW.principal_id||':'||NEW.region||':'||NEW.original_key)OR dreamecho_commerce.performance_account_closed(NEW.request_json,ARRAY['schemaVersion','productKey','policyTag','benefitsHash'])IS NOT TRUE OR NEW.request_json->>'schemaVersion'IS DISTINCT FROM'1'OR(NEW.request_json->>'productKey',NEW.request_json->>'policyTag',NEW.request_json->>'benefitsHash')IS DISTINCT FROM(NEW.binding_json#>>'{product,productKey}',NEW.binding_json#>>'{product,policyTag}',NEW.binding_json#>>'{product,benefitsHash}')OR NEW.request_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(NEW.request_json))OR NEW.binding_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(NEW.binding_json))THEN RAISE EXCEPTION 'Closed original purchase identity and actual frozen request hashes required' USING ERRCODE='23514';END IF;
   IF NEW.state<>'CREATED'OR NEW.revision<>1 OR NEW.checkout_url<>''OR NEW.checkout_expires_at IS NOT NULL OR NEW.pending_action<>''OR NEW.cancellation<>'none'OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(dreamecho_commerce.retail_catalog_v1(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.binding_json#>>'{authority,authorityId}'))product WHERE product=NEW.binding_json->'product')OR NEW.binding_json->'authority'IS DISTINCT FROM dreamecho_commerce.retail_authority_v1(NEW.tenant_id,NEW.region,NEW.binding_json#>>'{authority,authorityId}')THEN RAISE EXCEPTION 'Exact current catalog purchase snapshot required' USING ERRCODE='23514';END IF;
  ELSIF(to_jsonb(NEW)-ARRAY['state','revision','checkout_url','checkout_expires_at','cancellation','last_evidence_hash','pending_action'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['state','revision','checkout_url','checkout_expires_at','cancellation','last_evidence_hash','pending_action'])OR NEW.revision<>OLD.revision+1 THEN RAISE EXCEPTION 'Original order identity is immutable' USING ERRCODE='23514';END IF;
  IF TG_OP='UPDATE'THEN
   IF NEW.state='CREATED'AND OLD.state<>'CREATED'THEN RAISE EXCEPTION 'Consumed original checkout cannot become fresh' USING ERRCODE='23514';END IF;
   IF NOT(NEW.state='UNKNOWN'AND OLD.state='CONSUMED'AND NEW.pending_action='checkout')AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.order_id,x.evidence_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,NEW.last_evidence_hash)AND x.creation_xid=pg_current_xact_id())AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_dispatches_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.order_id,d.command_kind)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,NEW.pending_action)AND d.creation_xid=pg_current_xact_id())AND NOT(NEW.pending_action='reconciliation_required'AND EXISTS(SELECT 1 FROM dreamecho_commerce.retail_conflicts_v1 c WHERE(c.tenant_id,c.principal_id,c.region,c.order_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id)AND c.creation_xid=pg_current_xact_id()))AND NOT(NEW.pending_action='reconciliation_required'AND EXISTS(SELECT 1 FROM dreamecho_commerce.retail_deferred_receipts_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.order_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id)AND d.creation_xid=pg_current_xact_id()))THEN RAISE EXCEPTION 'Every order transition has its exact same-UOW financial cause' USING ERRCODE='23514';END IF;
   IF NEW.state IN('PAID','REFUNDED','REVOKED','OPEN','UNPAID')AND NEW.state<>OLD.state AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.order_id,x.evidence_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,NEW.last_evidence_hash)AND x.event_kind=CASE NEW.state WHEN'PAID'THEN'invoice_paid'WHEN'REFUNDED'THEN'refund'WHEN'REVOKED'THEN'revoked'WHEN'OPEN'THEN'checkout'ELSE'unpaid'END AND x.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Order state must match actual signed observation kind' USING ERRCODE='23514';END IF;
  END IF;
  IF TG_OP='UPDATE'AND(NEW.checkout_url,NEW.checkout_expires_at)IS DISTINCT FROM(OLD.checkout_url,OLD.checkout_expires_at)AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 receipt WHERE(receipt.tenant_id,receipt.principal_id,receipt.region,receipt.order_id,receipt.event_kind)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,'checkout')AND receipt.creation_xid=pg_current_xact_id()AND receipt.envelope_json::jsonb#>>'{payload,checkoutUrl}'=NEW.checkout_url AND(receipt.envelope_json::jsonb#>>'{payload,checkoutExpiresAt}')::timestamptz=NEW.checkout_expires_at)THEN RAISE EXCEPTION 'Actual independent merchant checkout URL expiry required' USING ERRCODE='23514';END IF;
  IF TG_OP='UPDATE'AND NEW.state IN('PAID','REFUNDED','REVOKED','UNPAID','OPEN')AND(NEW.state,NEW.last_evidence_hash)IS DISTINCT FROM(OLD.state,OLD.last_evidence_hash)AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.order_id,x.evidence_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,NEW.last_evidence_hash)AND x.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Actual same-transaction signed retail observation required' USING ERRCODE='23514';END IF;
  IF TG_OP='UPDATE'AND NEW.state='CONSUMED'AND OLD.state<>'CONSUMED'AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_dispatches_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.order_id,d.command_kind)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,'checkout')AND d.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Checkout consumption precedes external call' USING ERRCODE='23514';END IF;
  RETURN NEW;
 END IF;
 SELECT *INTO STRICT o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region,order_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id)FOR UPDATE;
 IF TG_TABLE_NAME='retail_dispatches_v1'THEN
  permission_name=NEW.command_kind;PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,permission_name);
  body=NEW.payload_json;IF NOT dreamecho_commerce.performance_account_closed(body,ARRAY['schemaVersion','kind','commandId','originalKey','binding','invoiceId','reason','payloadHash'])OR body->'binding'IS DISTINCT FROM o.binding_json OR NEW.actor_principal_id IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'')OR NEW.payload_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_set(body,'{payloadHash}','""'::jsonb)))THEN RAISE EXCEPTION 'Exact once-only original financial command required' USING ERRCODE='23514';END IF;
 ELSE
  PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'reconcile');body=NEW.envelope_json::jsonb->'payload';
  IF body->'binding'IS DISTINCT FROM o.binding_json OR NEW.actor_principal_id IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'')OR NEW.authority_id IS DISTINCT FROM o.binding_json#>>'{authority,authorityId}'OR NEW.event_id IS DISTINCT FROM body->>'eventId'OR NEW.event_kind IS DISTINCT FROM body->>'kind'OR NEW.invoice_id IS DISTINCT FROM body->>'invoiceId'OR NEW.original_invoice_id IS DISTINCT FROM body->>'originalInvoiceId'OR NEW.refund_id IS DISTINCT FROM body->>'refundId'OR body->>'amountMinor'IS DISTINCT FROM o.binding_json#>>'{product,amountMinor}'OR dreamecho_commerce.retail_authority_v1(NEW.tenant_id,NEW.region,NEW.authority_id)IS DISTINCT FROM o.binding_json->'authority'OR octet_length(NEW.envelope_json)>131072 OR body->>'issuer'IS DISTINCT FROM o.binding_json#>>'{authority,issuer}'OR body->>'keyId'IS DISTINCT FROM o.binding_json#>>'{authority,keyId}'THEN RAISE EXCEPTION 'Exact current merchant account/order/amount/evidence binding required' USING ERRCODE='23514';END IF;
  IF NEW.event_kind='checkout'AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_dispatches_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.order_id,d.command_id,d.command_kind)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,body->>'commandId','checkout'))THEN RAISE EXCEPTION 'Checkout receipt identifies its actual once-only command' USING ERRCODE='23514';END IF;
  IF NEW.event_kind<>'unpaid'AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_dispatches_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.order_id,d.command_kind)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,'checkout'))THEN RAISE EXCEPTION 'No receipt before real checkout consumption' USING ERRCODE='23514';END IF;
  IF NEW.existing_revocation_operation_id IS NOT NULL AND(NEW.entitlement_operation_id IS NOT NULL OR NEW.event_kind NOT IN('refund','revoked')OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 paid JOIN dreamecho_commerce.performance_entitlement_events revoked ON(revoked.tenant_id,revoked.principal_id,revoked.region,revoked.revoked_grant_operation_id)=(paid.tenant_id,paid.principal_id,paid.region,paid.entitlement_operation_id)WHERE(paid.tenant_id,paid.principal_id,paid.region,paid.order_id,paid.event_kind,paid.invoice_id,revoked.operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.order_id,'invoice_paid',NEW.original_invoice_id,NEW.existing_revocation_operation_id)))THEN RAISE EXCEPTION 'Existing real support/payment revocation must prove a no-op entitlement refund' USING ERRCODE='23514';END IF;
 END IF;
 NEW.creation_xid=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER retail_order_guard_v1 BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.retail_orders_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_write_guard_v1();
CREATE TRIGGER retail_dispatch_guard_v1 BEFORE INSERT ON dreamecho_commerce.retail_dispatches_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_write_guard_v1();
CREATE TRIGGER retail_receipt_guard_v1 BEFORE INSERT ON dreamecho_commerce.retail_receipts_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.retail_write_guard_v1();
-- Only the independently evidenced paid branch bypasses the operational command
-- FK. Operational/fixture writes still require their original 0034 command.
ALTER TABLE dreamecho_commerce.performance_entitlement_events ADD COLUMN retail_authority_id dreamecho_identity.opaque_id,ADD COLUMN retail_event_id text,
 ADD COLUMN operational_command_id dreamecho_identity.opaque_id GENERATED ALWAYS AS(CASE WHEN retail_event_id IS NULL THEN operation_id ELSE NULL END)STORED,
 ADD CHECK((retail_event_id IS NULL)=(retail_authority_id IS NULL)),
 ADD FOREIGN KEY(tenant_id,region,retail_authority_id,retail_event_id)REFERENCES dreamecho_commerce.retail_receipts_v1(tenant_id,region,authority_id,event_id)DEFERRABLE INITIALLY DEFERRED;
DO $paid_fk$DECLARE item record;BEGIN
 FOR item IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_commerce.performance_entitlement_events'::regclass AND confrelid='dreamecho_commerce.performance_account_commands'::regclass LOOP EXECUTE format('ALTER TABLE dreamecho_commerce.performance_entitlement_events DROP CONSTRAINT %I',item.conname);END LOOP;
 ALTER TABLE dreamecho_commerce.performance_entitlement_events ADD FOREIGN KEY(tenant_id,region,issuer_principal_id,operational_command_id)REFERENCES dreamecho_commerce.performance_account_commands(tenant_id,region,issuer_principal_id,operation_id)DEFERRABLE INITIALLY DEFERRED;
 FOR item IN SELECT conname,pg_get_constraintdef(oid)definition FROM pg_constraint WHERE conrelid='dreamecho_commerce.performance_entitlement_events'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE'%operations_grant%'LOOP
  EXECUTE format('ALTER TABLE dreamecho_commerce.performance_entitlement_events DROP CONSTRAINT %I',item.conname);
  EXECUTE 'ALTER TABLE dreamecho_commerce.performance_entitlement_events ADD CONSTRAINT retail_paid_origin_bounds_v1 '||replace(item.definition,'''operations_grant''::text, ''development_fixture''::text','''operations_grant''::text, ''development_fixture''::text, ''verified_payment''::text');
 END LOOP;
END $paid_fk$;
ALTER TABLE dreamecho_commerce.performance_entitlement_events ADD CHECK((grant_origin='verified_payment')IS NOT TRUE OR retail_event_id IS NOT NULL);
ALTER TABLE dreamecho_commerce.retail_receipts_v1 ADD FOREIGN KEY(tenant_id,principal_id,region,entitlement_operation_id)REFERENCES dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,operation_id)DEFERRABLE INITIALLY DEFERRED;
CREATE FUNCTION dreamecho_commerce.retail_paid_event_valid_v1(ev dreamecho_commerce.performance_entitlement_events)RETURNS boolean LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE receipt dreamecho_commerce.retail_receipts_v1%ROWTYPE;o dreamecho_commerce.retail_orders_v1%ROWTYPE;original dreamecho_commerce.performance_entitlement_events%ROWTYPE;payload jsonb;j jsonb=ev.event_json::jsonb;proof jsonb;
BEGIN
 SELECT *INTO receipt FROM dreamecho_commerce.retail_receipts_v1 WHERE(tenant_id,principal_id,region,authority_id,event_id,entitlement_operation_id)=(ev.tenant_id,ev.principal_id,ev.region,ev.retail_authority_id,ev.retail_event_id,ev.operation_id);
 IF NOT FOUND OR receipt.creation_xid<>pg_current_xact_id()OR receipt.actor_principal_id IS DISTINCT FROM ev.issuer_principal_id OR ev.issuer_principal_id IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'')THEN RETURN false;END IF;
 payload=receipt.envelope_json::jsonb->'payload';SELECT *INTO STRICT o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region,order_id)=(ev.tenant_id,ev.principal_id,ev.region,receipt.order_id);
 proof=jsonb_build_object('authorityId',receipt.authority_id,'orderId',receipt.order_id,'invoiceId',CASE WHEN ev.event_kind='grant'THEN receipt.invoice_id ELSE receipt.original_invoice_id END,'evidenceHash',receipt.evidence_hash);
 IF j->'payment'IS DISTINCT FROM proof OR j->>'kind'IS DISTINCT FROM ev.event_kind OR j->>'targetPrincipalId'IS DISTINCT FROM ev.principal_id OR j->>'recordedByPrincipalId'IS DISTINCT FROM ev.issuer_principal_id OR j->>'ownerScopeHash'IS DISTINCT FROM ev.owner_scope_hash OR j->>'recordedByScopeHash'IS DISTINCT FROM ev.issuer_scope_hash OR(j->>'recordedAt')::timestamptz IS DISTINCT FROM receipt.recorded_at OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_account_controls c WHERE(c.tenant_id,c.principal_id,c.region)=(ev.tenant_id,ev.principal_id,ev.region)AND c.entitlement_revision>=ev.entitlement_revision-1)THEN RETURN false;END IF;
 IF ev.event_kind='grant'THEN
  RETURN receipt.event_kind='invoice_paid'AND ev.grant_origin='verified_payment'AND ev.grant_period_id=j->>'periodId'AND j->>'origin'='verified_payment'AND ev.revoked_grant_operation_id IS NULL AND ev.effective_at IS NULL AND j->>'validFrom'=payload->>'periodStart'AND j->>'validUntil'=payload->>'periodEnd'AND ev.valid_from=(payload->>'periodStart')::timestamptz AND ev.valid_until=(payload->>'periodEnd')::timestamptz AND ev.benefits_json::jsonb=o.binding_json#>'{product,benefits}'AND j->'benefits'=ev.benefits_json::jsonb AND ev.benefits_hash=o.binding_json#>>'{product,benefitsHash}'AND j->>'benefitsHash'=ev.benefits_hash AND(ev.source_policy_id,ev.source_policy_revision,ev.source_policy_hash)=(o.binding_json#>>'{product,benefits,sourcePolicy,policyId}',(o.binding_json#>>'{product,benefits,sourcePolicy,revision}')::bigint,o.binding_json#>>'{product,benefits,sourcePolicy,contentHash}')AND dreamecho_commerce.performance_account_closed(j,ARRAY['kind','periodId','targetPrincipalId','origin','validFrom','validUntil','benefits','benefitsHash','recordedByPrincipalId','recordedAt','recordedByScopeHash','ownerScopeHash','payment']);
 END IF;
 SELECT ev0.*INTO original FROM dreamecho_commerce.retail_receipts_v1 r0 JOIN dreamecho_commerce.performance_entitlement_events ev0 ON(ev0.tenant_id,ev0.principal_id,ev0.region,ev0.operation_id)=(r0.tenant_id,r0.principal_id,r0.region,r0.entitlement_operation_id)WHERE(r0.tenant_id,r0.principal_id,r0.region,r0.order_id,r0.event_kind,r0.invoice_id)=(ev.tenant_id,ev.principal_id,ev.region,receipt.order_id,'invoice_paid',receipt.original_invoice_id);
 RETURN FOUND AND receipt.event_kind IN('refund','revoked')AND ev.revoked_grant_operation_id=original.operation_id AND j->>'periodId'=original.grant_period_id AND ev.effective_at=receipt.recorded_at AND j->>'effectiveAt'=j->>'recordedAt'AND j->>'reason'=CASE receipt.event_kind WHEN'refund'THEN'payment_refund'ELSE'payment_revoked'END AND dreamecho_commerce.performance_account_closed(j,ARRAY['kind','periodId','targetPrincipalId','effectiveAt','reason','recordedByPrincipalId','recordedAt','recordedByScopeHash','ownerScopeHash','payment']);
END $$;
CREATE FUNCTION dreamecho_commerce.retail_observe_v1(t text,p text,r text,oid text,envelope text,expected_hash text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE o dreamecho_commerce.retail_orders_v1%ROWTYPE;previous dreamecho_commerce.retail_receipts_v1%ROWTYPE;receipt dreamecho_commerce.retail_receipts_v1%ROWTYPE;grant_event dreamecho_commerce.performance_entitlement_events%ROWTYPE;control dreamecho_commerce.performance_account_controls%ROWTYPE;
 payload jsonb=envelope::jsonb->'payload';kind text=payload->>'kind';authority text=payload#>>'{binding,authority,authorityId}';fingerprint text=dreamecho_commerce.performance_account_raw_hash(envelope);op text;event_body jsonb;benefits text;proof jsonb;actor text=nullif(current_setting('dreamecho.principal_id',true),'');retained text[];rev bigint;now_text text;conflict_reason text;existing_rev text;deferred record;deferred_result jsonb;
BEGIN
 PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,'reconcile');SELECT *INTO STRICT o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid)FOR UPDATE;
 IF fingerprint IS DISTINCT FROM expected_hash OR payload->'binding'IS DISTINCT FROM o.binding_json OR o.binding_json->'authority'IS DISTINCT FROM dreamecho_commerce.retail_authority_v1(t,r,authority)THEN RAISE EXCEPTION 'Verified original receipt binding required' USING ERRCODE='23514';END IF;
 SELECT *INTO previous FROM dreamecho_commerce.retail_receipts_v1 WHERE tenant_id=t AND region=r AND authority_id=authority AND(event_id=payload->>'eventId'OR(kind='invoice_paid'AND event_kind='invoice_paid'AND invoice_id=payload->>'invoiceId')OR(kind IN('refund','revoked')AND event_kind IN('refund','revoked')AND original_invoice_id=payload->>'originalInvoiceId'))ORDER BY recorded_at LIMIT 1;
 IF FOUND THEN
  IF(previous.envelope_json::jsonb->'payload')-ARRAY['issuedAt','expiresAt','eventId','commandId']IS NOT DISTINCT FROM payload-ARRAY['issuedAt','expiresAt','eventId','commandId']THEN RETURN dreamecho_commerce.retail_order_view_v1(o);END IF;conflict_reason='event_replay';
 END IF;
 IF conflict_reason IS NULL AND kind IN('refund','revoked')AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 WHERE(tenant_id,principal_id,region,order_id,event_kind,invoice_id)=(t,p,r,oid,'invoice_paid',payload->>'originalInvoiceId'))THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_deferred_receipts_v1 WHERE(tenant_id,principal_id,region,order_id,evidence_hash)=(t,p,r,oid,fingerprint))THEN
   INSERT INTO dreamecho_commerce.retail_deferred_receipts_v1(tenant_id,principal_id,region,order_id,evidence_hash,original_invoice_id,envelope_json,actor_principal_id)VALUES(t,p,r,oid,fingerprint,payload->>'originalInvoiceId',envelope,actor);
   UPDATE dreamecho_commerce.retail_orders_v1 SET pending_action='reconciliation_required',revision=revision+1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid)RETURNING *INTO o;
  END IF;RETURN dreamecho_commerce.retail_order_view_v1(o);
 END IF;
 IF conflict_reason IS NULL AND((kind IN('refund','revoked')AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 WHERE(tenant_id,principal_id,region,order_id,event_kind,invoice_id)=(t,p,r,oid,'invoice_paid',payload->>'originalInvoiceId')))OR(kind='checkout'AND o.state NOT IN('CONSUMED','UNKNOWN','OPEN','PAID','REFUNDED','REVOKED'))OR(kind='invoice_paid'AND o.cancellation='cancelled')OR(kind='unpaid'AND EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 paid WHERE(paid.tenant_id,paid.principal_id,paid.region,paid.order_id,paid.event_kind)=(t,p,r,oid,'invoice_paid'))))THEN conflict_reason='invalid_transition';END IF;
 IF conflict_reason IS NULL AND kind='invoice_paid'AND EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 old WHERE(old.tenant_id,old.principal_id,old.region,old.order_id,old.event_kind)=(t,p,r,oid,'invoice_paid')AND(o.binding_json#>>'{product,kind}'='credit_topup'OR old.envelope_json::jsonb#>>'{payload,subscriptionId}'IS DISTINCT FROM payload->>'subscriptionId'))THEN conflict_reason='invoice_replay';END IF;
 IF conflict_reason IS NULL AND kind='invoice_paid'AND o.binding_json#>>'{product,kind}'='subscription'AND EXISTS(SELECT 1 FROM dreamecho_commerce.retail_receipts_v1 existing WHERE(existing.tenant_id,existing.principal_id,existing.region,existing.order_id,existing.event_kind)=(t,p,r,oid,'invoice_paid')AND tstzrange((existing.envelope_json::jsonb#>>'{payload,periodStart}')::timestamptz,(existing.envelope_json::jsonb#>>'{payload,periodEnd}')::timestamptz,'[)')&&tstzrange((payload->>'periodStart')::timestamptz,(payload->>'periodEnd')::timestamptz,'[)'))THEN conflict_reason='invoice_replay';END IF;
 IF conflict_reason IS NOT NULL THEN
  INSERT INTO dreamecho_commerce.retail_conflicts_v1(tenant_id,principal_id,region,order_id,evidence_hash,original_evidence_hash,reason,envelope_json)VALUES(t,p,r,oid,fingerprint,coalesce(previous.evidence_hash::text,''),conflict_reason,envelope)ON CONFLICT DO NOTHING;
  UPDATE dreamecho_commerce.retail_orders_v1 SET pending_action='reconciliation_required',revision=revision+1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid)RETURNING *INTO o;RETURN dreamecho_commerce.retail_order_view_v1(o);
 END IF;
 IF kind IN('refund','revoked')AND o.binding_json#>>'{product,kind}'='subscription'THEN SELECT z.operation_id::text INTO existing_rev FROM dreamecho_commerce.retail_receipts_v1 paid JOIN dreamecho_commerce.performance_entitlement_events z ON(z.tenant_id,z.principal_id,z.region,z.revoked_grant_operation_id)=(paid.tenant_id,paid.principal_id,paid.region,paid.entitlement_operation_id)WHERE(paid.tenant_id,paid.principal_id,paid.region,paid.order_id,paid.event_kind,paid.invoice_id)=(t,p,r,oid,'invoice_paid',payload->>'originalInvoiceId');END IF;
 IF kind IN('invoice_paid','refund','revoked')AND o.binding_json#>>'{product,kind}'='subscription'THEN op=dreamecho_commerce.retail_id_v1('operation',t||':'||p||':'||r||':'||authority||':'||kind||':'||CASE WHEN kind='invoice_paid'THEN payload->>'invoiceId'ELSE payload->>'originalInvoiceId'END);END IF;IF existing_rev IS NOT NULL THEN op=NULL;END IF;
 INSERT INTO dreamecho_commerce.retail_receipts_v1(tenant_id,principal_id,region,order_id,authority_id,event_id,event_kind,invoice_id,original_invoice_id,refund_id,envelope_json,evidence_hash,actor_principal_id,entitlement_operation_id,existing_revocation_operation_id)
 VALUES(t,p,r,oid,authority,payload->>'eventId',kind,payload->>'invoiceId',payload->>'originalInvoiceId',payload->>'refundId',envelope,fingerprint,actor,op,existing_rev)ON CONFLICT DO NOTHING RETURNING *INTO receipt;
 IF NOT FOUND THEN INSERT INTO dreamecho_commerce.retail_conflicts_v1(tenant_id,principal_id,region,order_id,evidence_hash,original_evidence_hash,reason,envelope_json)VALUES(t,p,r,oid,fingerprint,'','event_replay',envelope)ON CONFLICT DO NOTHING;UPDATE dreamecho_commerce.retail_orders_v1 SET pending_action='reconciliation_required',revision=revision+1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid)RETURNING *INTO o;RETURN dreamecho_commerce.retail_order_view_v1(o);END IF;
 IF kind IN('invoice_paid','refund','revoked')AND o.binding_json#>>'{product,kind}'='credit_topup'THEN PERFORM dreamecho_commerce.retail_credit_apply_v1(receipt);END IF;
 IF op IS NOT NULL THEN
  INSERT INTO dreamecho_commerce.performance_account_controls(tenant_id,principal_id,region,owner_scope_hash,entitlement_revision,preference_revision,retained_period_operation_ids)VALUES(t,p,r,dreamecho_commerce.performance_owner_scope_hash(t,p,r),0,0,ARRAY[]::text[])ON CONFLICT DO NOTHING;
  SELECT *INTO STRICT control FROM dreamecho_commerce.performance_account_controls WHERE(tenant_id,principal_id,region)=(t,p,r)FOR UPDATE;rev=control.entitlement_revision+1;
  now_text=to_char(receipt.recorded_at AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"');proof=jsonb_build_object('authorityId',authority,'orderId',oid,'invoiceId',CASE WHEN kind='invoice_paid'THEN payload->>'invoiceId'ELSE payload->>'originalInvoiceId'END,'evidenceHash',fingerprint);
  IF kind='invoice_paid'THEN
   benefits=dreamecho_operations.routing_jcs_value(o.binding_json#>'{product,benefits}');event_body=jsonb_build_object('kind','grant','periodId',dreamecho_commerce.retail_id_v1('entitlement_period',op),'targetPrincipalId',p,'origin','verified_payment','validFrom',payload->>'periodStart','validUntil',payload->>'periodEnd','benefits',benefits::jsonb,'benefitsHash',o.binding_json#>>'{product,benefitsHash}','recordedByPrincipalId',actor,'recordedAt',now_text,'recordedByScopeHash',dreamecho_commerce.performance_owner_scope_hash(t,actor,r),'ownerScopeHash',dreamecho_commerce.performance_owner_scope_hash(t,p,r),'payment',proof);
   INSERT INTO dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,operation_id,issuer_principal_id,owner_scope_hash,issuer_scope_hash,entitlement_revision,event_kind,grant_period_id,grant_origin,valid_from,valid_until,event_json,event_hash,source_policy_id,source_policy_revision,source_policy_hash,benefits_json,benefits_hash,retail_authority_id,retail_event_id)
   VALUES(t,p,r,op,actor,dreamecho_commerce.performance_owner_scope_hash(t,p,r),dreamecho_commerce.performance_owner_scope_hash(t,actor,r),rev,'grant',event_body->>'periodId','verified_payment',(payload->>'periodStart')::timestamptz,(payload->>'periodEnd')::timestamptz,dreamecho_operations.routing_jcs_value(event_body),dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(event_body)),o.binding_json#>>'{product,benefits,sourcePolicy,policyId}',(o.binding_json#>>'{product,benefits,sourcePolicy,revision}')::bigint,o.binding_json#>>'{product,benefits,sourcePolicy,contentHash}',benefits,o.binding_json#>>'{product,benefitsHash}',authority,payload->>'eventId');
  ELSE
   SELECT e.*INTO STRICT grant_event FROM dreamecho_commerce.retail_receipts_v1 old JOIN dreamecho_commerce.performance_entitlement_events e ON(e.tenant_id,e.principal_id,e.region,e.operation_id)=(old.tenant_id,old.principal_id,old.region,old.entitlement_operation_id)WHERE(old.tenant_id,old.principal_id,old.region,old.order_id,old.event_kind,old.invoice_id)=(t,p,r,oid,'invoice_paid',payload->>'originalInvoiceId');
   event_body=jsonb_build_object('kind','revoke','periodId',grant_event.grant_period_id,'targetPrincipalId',p,'effectiveAt',now_text,'reason',CASE kind WHEN'refund'THEN'payment_refund'ELSE'payment_revoked'END,'recordedByPrincipalId',actor,'recordedAt',now_text,'recordedByScopeHash',dreamecho_commerce.performance_owner_scope_hash(t,actor,r),'ownerScopeHash',dreamecho_commerce.performance_owner_scope_hash(t,p,r),'payment',proof);
   INSERT INTO dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,operation_id,issuer_principal_id,owner_scope_hash,issuer_scope_hash,entitlement_revision,event_kind,revoked_grant_operation_id,effective_at,event_json,event_hash,retail_authority_id,retail_event_id)
   VALUES(t,p,r,op,actor,dreamecho_commerce.performance_owner_scope_hash(t,p,r),dreamecho_commerce.performance_owner_scope_hash(t,actor,r),rev,'revoke',grant_event.operation_id,receipt.recorded_at,dreamecho_operations.routing_jcs_value(event_body),dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(event_body)),authority,payload->>'eventId');
  END IF;
  SELECT coalesce(array_agg(e.operation_id::text ORDER BY e.operation_id),ARRAY[]::text[])INTO retained FROM dreamecho_commerce.performance_entitlement_events e WHERE(e.tenant_id,e.principal_id,e.region,e.event_kind)=(t,p,r,'grant')AND(e.operation_id=ANY(control.retained_period_operation_ids)OR e.operation_id=op)AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validUntil')>extract(epoch FROM clock_timestamp())*1000000000 AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z WHERE(z.tenant_id,z.principal_id,z.region,z.revoked_grant_operation_id)=(t,p,r,e.operation_id));
  IF cardinality(retained)>128 THEN RAISE EXCEPTION 'Current entitlement retained capacity exceeded' USING ERRCODE='23514';END IF;
  UPDATE dreamecho_commerce.performance_account_controls SET entitlement_revision=rev,entitlement_event_operation_id=op,retained_period_operation_ids=retained WHERE(tenant_id,principal_id,region)=(t,p,r);
 END IF;
 UPDATE dreamecho_commerce.retail_orders_v1 SET state=CASE kind WHEN'checkout'THEN CASE WHEN state IN('CONSUMED','UNKNOWN')THEN'OPEN'ELSE state END WHEN'invoice_paid'THEN'PAID'WHEN'refund'THEN'REFUNDED'WHEN'revoked'THEN'REVOKED'WHEN'unpaid'THEN CASE WHEN state='PAID'THEN state ELSE'UNPAID'END ELSE state END,checkout_url=CASE kind WHEN'checkout'THEN payload->>'checkoutUrl'ELSE checkout_url END,checkout_expires_at=CASE kind WHEN'checkout'THEN(payload->>'checkoutExpiresAt')::timestamptz ELSE checkout_expires_at END,cancellation=CASE kind WHEN'cancelled'THEN'cancelled'ELSE cancellation END,pending_action=CASE WHEN kind='invoice_paid'AND pending_action IN('refund','cancel')THEN pending_action ELSE''END,last_evidence_hash=fingerprint,revision=revision+1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid)RETURNING *INTO o;
 IF kind='invoice_paid'THEN
  FOR deferred IN SELECT *FROM dreamecho_commerce.retail_deferred_receipts_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.order_id,d.original_invoice_id)=(t,p,r,oid,payload->>'invoiceId')AND d.resolved_at IS NULL ORDER BY d.observed_at,d.evidence_hash LIMIT 8 LOOP
   deferred_result=dreamecho_commerce.retail_observe_v1(t,p,r,oid,deferred.envelope_json,deferred.evidence_hash);
   UPDATE dreamecho_commerce.retail_deferred_receipts_v1 SET resolved_at=clock_timestamp()WHERE(tenant_id,principal_id,region,order_id,evidence_hash)=(t,p,r,oid,deferred.evidence_hash);
  END LOOP;SELECT *INTO STRICT o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid);
 END IF;
 RETURN dreamecho_commerce.retail_order_view_v1(o);
END $$;
CREATE FUNCTION dreamecho_commerce.retail_read_v1(t text,p text,r text,id text,by_original boolean DEFAULT false)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE o dreamecho_commerce.retail_orders_v1%ROWTYPE;BEGIN
 PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,'read');SELECT *INTO o FROM dreamecho_commerce.retail_orders_v1 WHERE(tenant_id,principal_id,region)=(t,p,r)AND((by_original AND(original_key=id OR EXISTS(SELECT 1 FROM dreamecho_commerce.retail_dispatches_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.order_id,d.original_key)=(t,p,r,retail_orders_v1.order_id,id))))OR(NOT by_original AND order_id=id));
 IF NOT FOUND THEN RETURN NULL;END IF;RETURN dreamecho_commerce.retail_order_view_v1(o);
END $$;
CREATE FUNCTION dreamecho_commerce.retail_mark_unknown_v1(t text,p text,r text,oid text,command text)RETURNS void LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE k text;BEGIN
 SELECT command_kind INTO STRICT k FROM dreamecho_commerce.retail_dispatches_v1 WHERE(tenant_id,principal_id,region,order_id,command_id)=(t,p,r,oid,command);PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,k);
 UPDATE dreamecho_commerce.retail_orders_v1 SET state=CASE WHEN state='CONSUMED'AND k='checkout'THEN'UNKNOWN'ELSE state END,revision=revision+1 WHERE(tenant_id,principal_id,region,order_id)=(t,p,r,oid)AND pending_action=k AND state='CONSUMED'AND k='checkout';
END $$;
ALTER TABLE dreamecho_commerce.retail_receipts_v1 ADD CHECK((event_kind IN('invoice_paid','refund','revoked')AND envelope_json::jsonb#>>'{payload,binding,product,kind}'='subscription')=(entitlement_operation_id IS NOT NULL OR existing_revocation_operation_id IS NOT NULL));
-- No Runtime/discovery payment authority or registry/table write access.
REVOKE ALL ON dreamecho_commerce.retail_payment_authorities_v1,dreamecho_commerce.retail_finance_grants_v1 FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;

CREATE FUNCTION dreamecho_commerce.retail_list_v1(t text,p text,r text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE result jsonb;BEGIN
 PERFORM dreamecho_commerce.retail_account_lock_v1(t,p,r,'read');
 WITH chosen AS(SELECT x.order_id,CASE WHEN pending_action<>''OR state IN('CREATED','CONSUMED','OPEN','UNKNOWN')THEN 0 WHEN state='PAID'AND cancellation<>'cancelled'THEN 1 ELSE 2 END priority FROM dreamecho_commerce.retail_orders_v1 x WHERE(tenant_id,principal_id,region)=(t,p,r)ORDER BY priority,created_at DESC LIMIT 64)
 SELECT coalesce(jsonb_agg(dreamecho_commerce.retail_order_view_v1(o)ORDER BY chosen.priority,o.created_at DESC),'[]'::jsonb)INTO result FROM chosen JOIN dreamecho_commerce.retail_orders_v1 o ON(o.tenant_id,o.principal_id,o.region,o.order_id)=(t,p,r,chosen.order_id);RETURN result;
END $$;



-- Exact original function bodies with narrowly additive paid branches.
CREATE OR REPLACE FUNCTION dreamecho_commerce.guard_performance_account_control()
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
  AND (NEW.preference_revision,NEW.preference_operation_id) IS NOT DISTINCT FROM (OLD.preference_revision,OLD.preference_operation_id) THEN k:=CASE WHEN NEW.principal_id=nullif(current_setting('dreamecho.principal_id',true),'')AND EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events x WHERE(x.tenant_id,x.principal_id,x.region,x.operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.entitlement_event_operation_id)AND x.retail_event_id IS NOT NULL)THEN'PLAYER'ELSE'OPERATOR'END;
  ELSIF NEW.preference_revision=OLD.preference_revision+1 AND NEW.preference_operation_id IS DISTINCT FROM OLD.preference_operation_id
  AND (NEW.entitlement_revision,NEW.entitlement_event_operation_id,NEW.retained_period_operation_ids) IS NOT DISTINCT FROM (OLD.entitlement_revision,OLD.entitlement_event_operation_id,OLD.retained_period_operation_ids) THEN k:='PLAYER';
  ELSE RAISE EXCEPTION 'Exactly one account stream advances by one' USING ERRCODE='23514'; END IF;
 END IF;
 PERFORM dreamecho_commerce.lock_performance_account(NEW.tenant_id,NEW.principal_id,NEW.region,k,NULL,NULL,true);
 now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 IF NEW.retained_period_operation_ids IS DISTINCT FROM coalesce((SELECT array_agg(DISTINCT x ORDER BY x) FROM unnest(NEW.retained_period_operation_ids)x),ARRAY[]::text[]) THEN
  RAISE EXCEPTION 'Bounded period references require unique sorted identities' USING ERRCODE='23514';
 END IF;
 IF TG_OP='UPDATE' AND NEW.entitlement_revision<>OLD.entitlement_revision THEN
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

CREATE OR REPLACE FUNCTION dreamecho_commerce.guard_performance_entitlement_event()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_controls%ROWTYPE; g dreamecho_commerce.performance_entitlement_events%ROWTYPE; j jsonb; now_ns numeric;
BEGIN
 IF TG_OP='INSERT'AND NEW.retail_event_id IS NOT NULL THEN
  PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'reconcile');
  IF dreamecho_commerce.retail_paid_event_valid_v1(NEW)IS NOT TRUE THEN RAISE EXCEPTION 'Exact signed retail payment and account predecessor required' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_account_controls c WHERE(c.tenant_id,c.principal_id,c.region)=(NEW.tenant_id,NEW.principal_id,NEW.region)AND c.entitlement_revision=NEW.entitlement_revision-1)THEN RAISE EXCEPTION 'Exact paid entitlement predecessor required' USING ERRCODE='23514';END IF;RETURN NEW;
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

CREATE OR REPLACE FUNCTION dreamecho_commerce.performance_account_active_modes(t text,p text,r text,f boolean)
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
 AND (g.grant_origin IN('operations_grant','verified_payment') OR (g.grant_origin='development_fixture' AND f))
 AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.revoked_grant_operation_id=g.operation_id);
$$;

CREATE OR REPLACE FUNCTION dreamecho_commerce.close_performance_entitlement_event()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_account_commands%ROWTYPE; j jsonb; req jsonb; response jsonb; receipt jsonb; metadata jsonb; source jsonb; sub jsonb; expected_quotas jsonb; old_grant dreamecho_commerce.performance_entitlement_events%ROWTYPE; policy_tag text;
BEGIN
 IF NEW.retail_event_id IS NOT NULL THEN
  PERFORM dreamecho_commerce.retail_account_lock_v1(NEW.tenant_id,NEW.principal_id,NEW.region,'reconcile');
  IF dreamecho_commerce.retail_paid_event_valid_v1(NEW)IS NOT TRUE OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_account_controls c WHERE(c.tenant_id,c.principal_id,c.region)=(NEW.tenant_id,NEW.principal_id,NEW.region)AND c.entitlement_revision>=NEW.entitlement_revision)THEN RAISE EXCEPTION 'Same-UOW signed payment/period/control closure required' USING ERRCODE='23514';END IF;RETURN NEW;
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

CREATE OR REPLACE FUNCTION dreamecho_commerce.check_performance_quote_quota(q dreamecho_commerce.performance_retail_quotes,policy jsonb,offer jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE pri jsonb;plan jsonb;us jsonb;terms jsonb;selection jsonb;rule jsonb;src jsonb;g jsonb;wanted jsonb;u jsonb;found_rule jsonb;
 expected jsonb;actual jsonb;free_rule jsonb;free_period text:='';free_op text:='';basis jsonb;
 now_ns numeric;issued_day date;issued_month date;start_day date;end_day date;kind text;key text;n bigint;cnt bigint;
 hu bigint;hr bigint;fu bigint;fr bigint;limit_value bigint;hard_left bigint[]:=ARRAY[NULL,NULL]::bigint[];free_left bigint[]:=ARRAY[NULL,NULL]::bigint[];
 remaining bigint;free_ok boolean:=true;expected_kind text;actual_kind text;amount numeric;
BEGIN
 pri:=q.private_json::jsonb;plan:=pri->'plan';us:=pri->'usage';terms:=q.terms_json::jsonb;selection:=terms->'task'->'selection';now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 IF dreamecho_commerce.performance_account_closed(plan,ARRAY['rules','sources','windows','freeBasis','validUntil','variantCount']) IS NOT TRUE
 OR jsonb_typeof(plan->'rules') IS DISTINCT FROM 'array' OR jsonb_typeof(plan->'sources') IS DISTINCT FROM 'array'
 OR jsonb_typeof(plan->'windows') IS DISTINCT FROM 'array' OR jsonb_typeof(us) IS DISTINCT FROM 'array'
 OR jsonb_array_length(plan->'rules')>4112 OR jsonb_array_length(plan->'sources')<>jsonb_array_length(plan->'rules')
 OR (plan->>'variantCount')::bigint IS NULL OR (plan->>'variantCount')::bigint<jsonb_array_length(plan->'rules') OR (plan->>'variantCount')::bigint>4112
 OR jsonb_array_length(plan->'windows')>512 OR jsonb_array_length(us)<>jsonb_array_length(plan->'windows') THEN
  RAISE EXCEPTION 'Complete bounded quota plan required' USING ERRCODE='23514';
 END IF;
 -- Exact applicable source multiset: explicit current-offer references and
 -- each retained, active, unrevoked, origin-allowed immutable period only.
 WITH expected_rows AS(
  SELECT jsonb_build_object('rule',v,'kind','current_offer','periodId','','grantOperationId','') AS item
  FROM jsonb_array_elements(policy->'quotaPolicies') v
  WHERE offer->'quotaPolicyKeys' ? (v->>'key') AND dreamecho_commerce.performance_quote_rule_applies(v,selection)
  UNION ALL
  SELECT jsonb_build_object('rule',v,'kind','period','periodId',e.grant_period_id,'grantOperationId',e.operation_id)
  FROM dreamecho_commerce.performance_account_controls c
  JOIN dreamecho_commerce.performance_entitlement_events e ON e.tenant_id=c.tenant_id AND e.principal_id=c.principal_id AND e.region=c.region AND e.operation_id=ANY(c.retained_period_operation_ids) AND e.event_kind='grant'
  CROSS JOIN LATERAL jsonb_array_elements(e.benefits_json::jsonb->'quotaPolicies')v
  WHERE c.tenant_id=q.tenant_id AND c.principal_id=q.principal_id AND c.region=q.region
  AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validFrom')<=now_ns AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validUntil')>now_ns
  AND (e.grant_origin IN('operations_grant','verified_payment') OR q.allow_development_fixture_benefits)
  AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z WHERE z.tenant_id=e.tenant_id AND z.principal_id=e.principal_id AND z.region=e.region AND z.revoked_grant_operation_id=e.operation_id)
  AND dreamecho_commerce.performance_quote_rule_applies(v,selection)
 ) SELECT coalesce(jsonb_agg(item),'[]'::jsonb) INTO expected FROM expected_rows;
 actual:='[]'::jsonb;
 FOR rule,n IN SELECT value,ordinality FROM jsonb_array_elements(plan->'rules')WITH ORDINALITY LOOP
  src:=plan->'sources'->(n::integer-1);
  IF (src->>'ruleIndex')::bigint IS DISTINCT FROM n-1 OR dreamecho_commerce.performance_quote_rule_applies(rule,selection) IS NOT TRUE THEN
   RAISE EXCEPTION 'Exact quota source index and applicability required' USING ERRCODE='23514';
  END IF;
  actual:=actual||jsonb_build_array(jsonb_build_object('rule',rule,'kind',src->>'kind','periodId',coalesce(src->>'periodId',''),'grantOperationId',coalesce(src->>'grantOperationId','')));
  IF src->>'kind'='period' THEN
   SELECT e.event_json::jsonb INTO g FROM dreamecho_commerce.performance_entitlement_events e WHERE e.tenant_id=q.tenant_id AND e.principal_id=q.principal_id AND e.region=q.region AND e.operation_id=src->>'grantOperationId' AND e.grant_period_id=src->>'periodId';
   IF NOT FOUND OR src->'sourcePolicy' IS DISTINCT FROM g->'benefits'->'sourcePolicy' THEN RAISE EXCEPTION 'Quota freezes exact original benefit source' USING ERRCODE='23514'; END IF;
  ELSIF src->>'kind' IS DISTINCT FROM 'current_offer' OR src->'sourcePolicy' IS DISTINCT FROM 'null'::jsonb THEN
   RAISE EXCEPTION 'Unknown current quota source' USING ERRCODE='23514';
  END IF;
 END LOOP;
 IF EXISTS((SELECT value FROM jsonb_array_elements(expected) EXCEPT ALL SELECT value FROM jsonb_array_elements(actual)) UNION ALL (SELECT value FROM jsonb_array_elements(actual) EXCEPT ALL SELECT value FROM jsonb_array_elements(expected))) THEN
  RAISE EXCEPTION 'No applicable hard quota source can be dropped or invented' USING ERRCODE='23514';
 END IF;
 SELECT count(DISTINCT value->>'key') INTO cnt FROM jsonb_array_elements(plan->'rules');
 IF cnt>256 OR jsonb_array_length(plan->'windows')<>cnt*2 THEN RAISE EXCEPTION 'Exactly two UTC windows per logical quota key required' USING ERRCODE='23514'; END IF;
 issued_day:=substr(q.issued_at_text,1,10)::date;issued_month:=date_trunc('month',issued_day::timestamp)::date;
 FOR wanted,n IN SELECT value,ordinality FROM jsonb_array_elements(plan->'windows')WITH ORDINALITY LOOP
  key:=wanted->>'logicalKey';kind:=wanted->>'kind';u:=us->(n::integer-1);
  IF coalesce(key,'') !~ '^[a-z][a-z0-9_]{0,63}$' OR (kind IN ('day','month')) IS NOT TRUE
  OR u->'window' IS DISTINCT FROM wanted OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(plan->'rules')v WHERE v->>'key'=key)
  OR (SELECT count(*) FROM jsonb_array_elements(plan->'windows')v WHERE v->>'logicalKey'=key AND v->>'kind'=kind)<>1 THEN
   RAISE EXCEPTION 'Complete unique quota window usage required' USING ERRCODE='23514';
  END IF;
  start_day:=CASE kind WHEN 'day' THEN issued_day ELSE issued_month END;end_day:=CASE kind WHEN 'day' THEN start_day+1 ELSE (start_day+interval '1 month')::date END;
  IF dreamecho_commerce.performance_account_timestamp_ns(wanted->>'startsAt') IS DISTINCT FROM extract(epoch FROM start_day::timestamp AT TIME ZONE 'UTC')*1000000000
  OR dreamecho_commerce.performance_account_timestamp_ns(wanted->>'endsAt') IS DISTINCT FROM extract(epoch FROM end_day::timestamp AT TIME ZONE 'UTC')*1000000000
  OR q.expires_at_ns>extract(epoch FROM end_day::timestamp AT TIME ZONE 'UTC')*1000000000 THEN
   RAISE EXCEPTION 'Exact original UTC calendar windows required' USING ERRCODE='23514';
  END IF;
  SELECT hard_used,hard_reserved,free_used,free_reserved INTO hu,hr,fu,fr FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region AND logical_quota_key=key AND calendar_kind=kind AND window_start=start_day;
  hu:=coalesce(hu,0);hr:=coalesce(hr,0);fu:=coalesce(fu,0);fr:=coalesce(fr,0);
  IF (u->>'hardUsed')::bigint IS DISTINCT FROM hu OR (u->>'hardReserved')::bigint IS DISTINCT FROM hr OR (u->>'freeUsed')::bigint IS DISTINCT FROM fu OR (u->>'freeReserved')::bigint IS DISTINCT FROM fr
  OR hu+hr>9007199254740991 OR fu+fr>9007199254740991 OR fu>hu OR fr>hr THEN
   RAISE EXCEPTION 'Quote reads actual installed counter namespace' USING ERRCODE='23514';
  END IF;
 END LOOP;
 -- Free precedence is temporal period ASC tie, then its declared list order;
 -- current offer order is a fallback only when no period declares free.
 SELECT v,e.grant_period_id,e.operation_id INTO free_rule,free_period,free_op
 FROM dreamecho_commerce.performance_account_controls c JOIN dreamecho_commerce.performance_entitlement_events e ON e.tenant_id=c.tenant_id AND e.principal_id=c.principal_id AND e.region=c.region AND e.operation_id=ANY(c.retained_period_operation_ids) AND e.event_kind='grant'
 CROSS JOIN LATERAL jsonb_array_elements(e.benefits_json::jsonb->'quotaPolicies')WITH ORDINALITY a(v,ord)
 WHERE c.tenant_id=q.tenant_id AND c.principal_id=q.principal_id AND c.region=q.region
 AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validFrom')<=now_ns AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validUntil')>now_ns
 AND (e.grant_origin IN('operations_grant','verified_payment') OR q.allow_development_fixture_benefits)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z WHERE z.tenant_id=e.tenant_id AND z.principal_id=e.principal_id AND z.region=e.region AND z.revoked_grant_operation_id=e.operation_id)
 AND dreamecho_commerce.performance_quote_rule_applies(v,selection) AND (v->'dailyFreeLimit'<>'null'::jsonb OR v->'monthlyFreeLimit'<>'null'::jsonb)
 ORDER BY dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validFrom') DESC,e.grant_period_id,a.ord LIMIT 1;
 IF free_rule IS NULL THEN
  free_period:='';free_op:='';
  SELECT v INTO free_rule FROM jsonb_array_elements_text(offer->'quotaPolicyKeys')WITH ORDINALITY a(key,ord)
  JOIN LATERAL (SELECT value v FROM jsonb_array_elements(policy->'quotaPolicies') WHERE value->>'key'=a.key)x ON true
  WHERE dreamecho_commerce.performance_quote_rule_applies(v,selection) AND (v->'dailyFreeLimit'<>'null'::jsonb OR v->'monthlyFreeLimit'<>'null'::jsonb) ORDER BY a.ord LIMIT 1;
 END IF;
 basis:=CASE WHEN free_rule IS NULL THEN 'null'::jsonb ELSE jsonb_build_object('periodId',free_period,'grantOperationId',free_op,'rule',free_rule) END;
 IF plan->'freeBasis' IS DISTINCT FROM basis THEN RAISE EXCEPTION 'Exactly one declared whole free candidate required' USING ERRCODE='23514'; END IF;
 FOR rule IN SELECT value FROM jsonb_array_elements(plan->'rules') LOOP
  FOR n IN 1..2 LOOP
   kind:=CASE n WHEN 1 THEN 'day' ELSE 'month' END;SELECT value INTO u FROM jsonb_array_elements(us) WHERE value->'window'->>'logicalKey'=rule->>'key' AND value->'window'->>'kind'=kind;
   limit_value:=(rule->>CASE n WHEN 1 THEN 'dailyHardLimit' ELSE 'monthlyHardLimit' END)::bigint;
   IF limit_value IS NOT NULL THEN remaining:=greatest(limit_value-(u->>'hardUsed')::bigint-(u->>'hardReserved')::bigint,0);IF remaining=0 THEN RAISE EXCEPTION 'Current hard quota exhausted' USING ERRCODE='23514'; END IF;hard_left[n]:=CASE WHEN hard_left[n] IS NULL THEN remaining ELSE least(hard_left[n],remaining) END;END IF;
  END LOOP;
 END LOOP;
 amount:=(offer->>'fixedDiamondUnits')::numeric;expected_kind:=CASE WHEN amount=0 THEN 'retail_zero' ELSE 'diamonds' END;
 IF amount>0 AND free_rule IS NOT NULL THEN
  FOR n IN 1..2 LOOP
   kind:=CASE n WHEN 1 THEN 'day' ELSE 'month' END;SELECT value INTO u FROM jsonb_array_elements(us) WHERE value->'window'->>'logicalKey'=free_rule->>'key' AND value->'window'->>'kind'=kind;
   limit_value:=(free_rule->>CASE n WHEN 1 THEN 'dailyFreeLimit' ELSE 'monthlyFreeLimit' END)::bigint;
   IF limit_value IS NOT NULL THEN free_left[n]:=greatest(limit_value-(u->>'freeUsed')::bigint-(u->>'freeReserved')::bigint,0);IF free_left[n]=0 THEN free_ok:=false;END IF;END IF;
  END LOOP;
  IF free_ok THEN expected_kind:='free_allowance';END IF;
 END IF;
 IF terms->'price'->>'chargeKind' IS DISTINCT FROM expected_kind OR jsonb_array_length(terms->'quota'->'windows')<>2
 OR terms->'quota'->'freeBasisVersion' IS DISTINCT FROM (CASE WHEN amount>0 AND free_rule IS NOT NULL THEN to_jsonb(dreamecho_commerce.performance_quote_free_basis_hash(basis)) ELSE 'null'::jsonb END)
 OR dreamecho_commerce.performance_account_timestamp_ns(terms->'quota'->>'evaluatedAt') IS DISTINCT FROM q.issued_at_ns THEN
  RAISE EXCEPTION 'Quote cannot change free/paid retail decision or evaluation instant' USING ERRCODE='23514';
 END IF;
 FOR n IN 1..2 LOOP
  u:=terms->'quota'->'windows'->(n::integer-1);
  start_day:=CASE n WHEN 1 THEN issued_day ELSE issued_month END;
  end_day:=CASE n WHEN 1 THEN start_day+1 ELSE (start_day+interval '1 month')::date END;
  IF u->>'kind' IS DISTINCT FROM (CASE n WHEN 1 THEN 'day' ELSE 'month' END)
  OR dreamecho_commerce.performance_account_timestamp_ns(u->>'startsAt') IS DISTINCT FROM extract(epoch FROM start_day::timestamp AT TIME ZONE 'UTC')*1000000000
  OR dreamecho_commerce.performance_account_timestamp_ns(u->>'endsAt') IS DISTINCT FROM extract(epoch FROM end_day::timestamp AT TIME ZONE 'UTC')*1000000000
  OR u->'hardRemaining' IS DISTINCT FROM coalesce(to_jsonb(hard_left[n]),'null'::jsonb)
  OR u->'freeRemaining' IS DISTINCT FROM coalesce(to_jsonb(free_left[n]),'null'::jsonb) THEN RAISE EXCEPTION 'Exact public quota remaining projection required' USING ERRCODE='23514';END IF;
 END LOOP;
END $$;

REVOKE ALL ON FUNCTION dreamecho_commerce.retail_registry_guard_v1(),dreamecho_commerce.retail_finance_allowed_v1(text,text,text,text),dreamecho_commerce.retail_authority_v1(text,text,text),dreamecho_commerce.retail_account_lock_v1(text,text,text,text),dreamecho_commerce.retail_existing_wallet_id_v1(text,text,text,text),dreamecho_commerce.retail_credit_debt_v1(text,text,text),dreamecho_commerce.retail_credit_products_v1(text,text,text,text),dreamecho_commerce.retail_credit_apply_v1(dreamecho_commerce.retail_receipts_v1),dreamecho_commerce.retail_credit_effect_guard_v1(),dreamecho_commerce.retail_credit_effect_closed_v1(),dreamecho_commerce.retail_credit_receipt_closed_v1(),dreamecho_commerce.retail_debt_blocks_new_spend_v1(),dreamecho_commerce.retail_deferred_guard_v1(),dreamecho_commerce.retail_finance_read_deadline_v1(text,text,text),dreamecho_commerce.retail_display_lease_v1(text,text,text,timestamptz,text[]),dreamecho_commerce.retail_id_v1(text,text),dreamecho_commerce.retail_order_view_v1(dreamecho_commerce.retail_orders_v1),dreamecho_commerce.retail_catalog_v1(text,text,text,text),dreamecho_commerce.retail_begin_v1(text,text,text,text,text,jsonb),dreamecho_commerce.retail_consume_v1(text,text,text,text,jsonb),dreamecho_commerce.retail_write_guard_v1(),dreamecho_commerce.retail_paid_event_valid_v1(dreamecho_commerce.performance_entitlement_events),dreamecho_commerce.retail_observe_v1(text,text,text,text,text,text),dreamecho_commerce.retail_read_v1(text,text,text,text,boolean),dreamecho_commerce.retail_mark_unknown_v1(text,text,text,text,text),dreamecho_commerce.retail_list_v1(text,text,text),dreamecho_commerce.guard_performance_account_control(),dreamecho_commerce.guard_performance_entitlement_event(),dreamecho_commerce.performance_account_active_modes(text,text,text,boolean),dreamecho_commerce.close_performance_entitlement_event(),dreamecho_commerce.check_performance_quote_quota(dreamecho_commerce.performance_retail_quotes,jsonb,jsonb) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_commerce.retail_registry_guard_v1(),dreamecho_commerce.retail_finance_allowed_v1(text,text,text,text),dreamecho_commerce.retail_authority_v1(text,text,text),dreamecho_commerce.retail_account_lock_v1(text,text,text,text),dreamecho_commerce.retail_existing_wallet_id_v1(text,text,text,text),dreamecho_commerce.retail_credit_debt_v1(text,text,text),dreamecho_commerce.retail_credit_products_v1(text,text,text,text),dreamecho_commerce.retail_credit_apply_v1(dreamecho_commerce.retail_receipts_v1),dreamecho_commerce.retail_credit_effect_guard_v1(),dreamecho_commerce.retail_credit_effect_closed_v1(),dreamecho_commerce.retail_credit_receipt_closed_v1(),dreamecho_commerce.retail_debt_blocks_new_spend_v1(),dreamecho_commerce.retail_deferred_guard_v1(),dreamecho_commerce.retail_finance_read_deadline_v1(text,text,text),dreamecho_commerce.retail_display_lease_v1(text,text,text,timestamptz,text[]),dreamecho_commerce.retail_id_v1(text,text),dreamecho_commerce.retail_order_view_v1(dreamecho_commerce.retail_orders_v1),dreamecho_commerce.retail_catalog_v1(text,text,text,text),dreamecho_commerce.retail_begin_v1(text,text,text,text,text,jsonb),dreamecho_commerce.retail_consume_v1(text,text,text,text,jsonb),dreamecho_commerce.retail_write_guard_v1(),dreamecho_commerce.retail_paid_event_valid_v1(dreamecho_commerce.performance_entitlement_events),dreamecho_commerce.retail_observe_v1(text,text,text,text,text,text),dreamecho_commerce.retail_read_v1(text,text,text,text,boolean),dreamecho_commerce.retail_mark_unknown_v1(text,text,text,text,text),dreamecho_commerce.retail_list_v1(text,text,text),dreamecho_commerce.guard_performance_account_control(),dreamecho_commerce.guard_performance_entitlement_event(),dreamecho_commerce.performance_account_active_modes(text,text,text,boolean),dreamecho_commerce.close_performance_entitlement_event(),dreamecho_commerce.check_performance_quote_quota(dreamecho_commerce.performance_retail_quotes,jsonb,jsonb) TO dreamecho_core;
RESET ROLE;
