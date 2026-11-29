-- Read-only financial metadata. Ordinary OPERATOR membership is insufficient.
-- No balance, entitlement, original receipt or supplier-cost write is granted.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.finance_reader_grants(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),enabled boolean NOT NULL DEFAULT false,
 valid_from timestamptz NOT NULL,valid_until timestamptz NOT NULL,
 authorization_evidence_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals,
 CHECK(valid_from<valid_until AND valid_until-valid_from<=interval '720 hours')
);
CREATE TABLE dreamecho_operations.finance_reader_grant_audit(
 audit_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id text NOT NULL,principal_id text NOT NULL,region text NOT NULL,
 revision bigint NOT NULL,enabled boolean NOT NULL,valid_from timestamptz NOT NULL,valid_until timestamptz NOT NULL,
 authorization_evidence_hash dreamecho_identity.digest NOT NULL,configured_by name NOT NULL,recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE dreamecho_operations.finance_report_audit(
 report_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id text NOT NULL,operator_id text NOT NULL,region text NOT NULL,
 session_epoch bigint NOT NULL,authorization_version bigint NOT NULL,finance_grant_revision bigint NOT NULL,
 purpose text NOT NULL CHECK(purpose='financial_reporting'),recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 account_rows integer NOT NULL CHECK(account_rows BETWEEN 0 AND 25000),ledger_rows integer NOT NULL CHECK(ledger_rows BETWEEN 0 AND 25000),hold_rows integer NOT NULL CHECK(hold_rows BETWEEN 0 AND 25000),cost_rows integer NOT NULL CHECK(cost_rows BETWEEN 0 AND 25000)
);
ALTER TABLE dreamecho_operations.finance_reader_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.finance_reader_grants FORCE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.finance_reader_grant_audit ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.finance_reader_grant_audit FORCE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.finance_report_audit ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.finance_report_audit FORCE ROW LEVEL SECURITY;
CREATE POLICY configure_finance_reader ON dreamecho_operations.finance_reader_grants TO dreamecho_migration_owner USING(true)WITH CHECK(true);
CREATE POLICY configure_finance_reader_audit ON dreamecho_operations.finance_reader_grant_audit TO dreamecho_migration_owner USING(true)WITH CHECK(true);
CREATE POLICY inspect_own_finance_grant ON dreamecho_operations.finance_reader_grants FOR SELECT TO dreamecho_interaction_inspector USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND principal_id=nullif(current_setting('dreamecho.principal_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY insert_own_finance_audit ON dreamecho_operations.finance_report_audit FOR INSERT TO dreamecho_interaction_inspector WITH CHECK(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND operator_id=nullif(current_setting('dreamecho.principal_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
GRANT SELECT ON dreamecho_operations.finance_reader_grants TO dreamecho_interaction_inspector;
GRANT INSERT ON dreamecho_operations.finance_report_audit TO dreamecho_interaction_inspector;
REVOKE ALL ON dreamecho_operations.finance_reader_grants,dreamecho_operations.finance_reader_grant_audit,dreamecho_operations.finance_report_audit FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
CREATE FUNCTION dreamecho_operations.guard_finance_reader_configuration()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Disable with a new audited revision; do not delete authorization history' USING ERRCODE='23514';END IF;
 IF(TG_OP='INSERT'AND NEW.revision<>1)OR(TG_OP='UPDATE'AND((NEW.tenant_id,NEW.principal_id,NEW.region)IS DISTINCT FROM(OLD.tenant_id,OLD.principal_id,OLD.region)OR NEW.revision<>OLD.revision+1))THEN RAISE EXCEPTION 'Exact finance grant revision required' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_operations.finance_reader_grant_audit(tenant_id,principal_id,region,revision,enabled,valid_from,valid_until,authorization_evidence_hash,configured_by)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.revision,NEW.enabled,NEW.valid_from,NEW.valid_until,NEW.authorization_evidence_hash,session_user);
 RETURN NEW;
END $$;
CREATE TRIGGER finance_reader_configuration BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.finance_reader_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_finance_reader_configuration();
CREATE TRIGGER immutable_configuration_audit BEFORE UPDATE OR DELETE ON dreamecho_operations.finance_reader_grant_audit FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER immutable_finance_read_audit BEFORE UPDATE OR DELETE ON dreamecho_operations.finance_report_audit FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
REVOKE ALL ON FUNCTION dreamecho_operations.guard_finance_reader_configuration()FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;

-- This predicate is invoked under the NOLOGIN inspector, including by RLS on
-- each metadata table. It adds no principal or private-body read permission.
CREATE FUNCTION dreamecho_operations.finance_report_scope(t text,r text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT t=nullif(current_setting('dreamecho.tenant_id',true),'')AND r=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.finance_reader_grants g WHERE g.tenant_id=t AND g.region=r AND g.principal_id=nullif(current_setting('dreamecho.principal_id',true),'')AND g.enabled AND g.valid_from<=clock_timestamp()AND g.valid_until>clock_timestamp())
$$;
REVOKE ALL ON FUNCTION dreamecho_operations.finance_report_scope(text,text)FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.finance_report_scope(text,text)TO dreamecho_interaction_inspector;
GRANT USAGE ON SCHEMA dreamecho_commerce TO dreamecho_interaction_inspector;
GRANT SELECT(tenant_id,principal_id,region,account_id,currency,allow_negative)ON dreamecho_commerce.accounts TO dreamecho_interaction_inspector;
GRANT SELECT(tenant_id,principal_id,region,account_id,currency,units)ON dreamecho_commerce.ledger_entries TO dreamecho_interaction_inspector;
GRANT SELECT(tenant_id,principal_id,region,account_id,currency,held_units)ON dreamecho_commerce.account_holds TO dreamecho_interaction_inspector;
GRANT SELECT(tenant_id,region,currency,cost_state,amount_units)ON dreamecho_commerce.provider_usage_receipts TO dreamecho_interaction_inspector;
CREATE POLICY finance_metadata ON dreamecho_commerce.accounts FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.finance_report_scope(tenant_id,region));
CREATE POLICY finance_metadata ON dreamecho_commerce.ledger_entries FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.finance_report_scope(tenant_id,region));
CREATE POLICY finance_metadata ON dreamecho_commerce.account_holds FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.finance_report_scope(tenant_id,region));
CREATE POLICY finance_metadata ON dreamecho_commerce.provider_usage_receipts FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.finance_report_scope(tenant_id,region));

CREATE FUNCTION dreamecho_operations.inspect_finance_report(epoch bigint,authorization_version_arg bigint)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE started timestamptz:=clock_timestamp();g dreamecho_operations.finance_reader_grants;next_grant dreamecho_operations.finance_reader_grants;ac integer;lc integer;hc integer;pc integer;wallets jsonb;costs jsonb;invalid_wallet boolean;
BEGIN
 PERFORM dreamecho_operations.inspection_operator(epoch,authorization_version_arg);
 SELECT * INTO g FROM dreamecho_operations.finance_reader_grants WHERE tenant_id=current_setting('dreamecho.tenant_id')AND principal_id=current_setting('dreamecho.principal_id')AND region=current_setting('dreamecho.region')AND enabled AND valid_from<=started AND valid_until>started;
 IF g.revision IS NULL THEN RAISE EXCEPTION 'Independent current finance read grant required' USING ERRCODE='42501';END IF;
 -- All balances, holds and costs are materialized in one statement snapshot.
 -- Any oversized input rejects the entire report, never a plausible subtotal.
 WITH a AS MATERIALIZED(SELECT tenant_id,principal_id,region,account_id,currency FROM dreamecho_commerce.accounts WHERE tenant_id=g.tenant_id AND region=g.region AND NOT allow_negative LIMIT 25001),
 l AS MATERIALIZED(SELECT e.tenant_id,e.principal_id,e.region,e.account_id,e.currency,e.units FROM dreamecho_commerce.ledger_entries e JOIN a USING(tenant_id,principal_id,region,account_id,currency)LIMIT 25001),
 h AS MATERIALIZED(SELECT e.tenant_id,e.principal_id,e.region,e.account_id,e.currency,e.held_units FROM dreamecho_commerce.account_holds e JOIN a USING(tenant_id,principal_id,region,account_id,currency)LIMIT 25001),
 p AS MATERIALIZED(SELECT currency,amount_basis,minor_exponent,cost_state,amount_units FROM dreamecho_commerce.inspect_provider_cost_rows(g.tenant_id,g.region) LIMIT 25001),
 wb AS MATERIALIZED(SELECT a.currency,a.account_id,a.principal_id,coalesce(b.balance,0)balance,coalesce(d.held,0)held FROM a LEFT JOIN(SELECT tenant_id,principal_id,region,account_id,currency,sum(units)balance FROM l GROUP BY tenant_id,principal_id,region,account_id,currency)b USING(tenant_id,principal_id,region,account_id,currency)LEFT JOIN(SELECT tenant_id,principal_id,region,account_id,currency,sum(held_units)held FROM h GROUP BY tenant_id,principal_id,region,account_id,currency)d USING(tenant_id,principal_id,region,account_id,currency))
 SELECT(SELECT count(*)FROM a),(SELECT count(*)FROM l),(SELECT count(*)FROM h),(SELECT count(*)FROM p),
 (SELECT coalesce(bool_or(balance<0 OR held<0 OR held>balance),false)FROM wb),
 (SELECT coalesce(jsonb_agg(jsonb_build_object('currency',x.currency,'accounts',x.accounts,'balanceUnits',x.balance::text,'heldUnits',x.held::text,'availableUnits',(x.balance-x.held)::text)ORDER BY x.currency),'[]'::jsonb)FROM(SELECT currency,count(*)accounts,sum(balance)balance,sum(held)held FROM wb GROUP BY currency)x),
 (SELECT coalesce(jsonb_agg(jsonb_build_object('currency',x.currency,'amountBasis',x.amount_basis,'minorExponent',x.minor_exponent,'knownReceipts',x.known,'unknown',x.unknown,'reconciling',x.reconciling,'disputed',x.disputed,'knownCostUnits',x.amount::text)ORDER BY x.currency,x.amount_basis,x.minor_exponent NULLS FIRST),'[]'::jsonb)FROM(SELECT currency,amount_basis,minor_exponent,count(*)FILTER(WHERE cost_state='KNOWN')known,count(*)FILTER(WHERE cost_state='UNKNOWN')unknown,count(*)FILTER(WHERE cost_state='RECONCILING')reconciling,count(*)FILTER(WHERE cost_state='DISPUTED')disputed,coalesce(sum(amount_units)FILTER(WHERE cost_state='KNOWN'),0)amount FROM p GROUP BY currency,amount_basis,minor_exponent)x)
 INTO ac,lc,hc,pc,invalid_wallet,wallets,costs;
 IF greatest(ac,lc,hc,pc)>25000 OR jsonb_array_length(wallets)>16 OR jsonb_array_length(costs)>64 OR(SELECT count(DISTINCT x->>'currency')FROM jsonb_array_elements(costs)x)>16 THEN RAISE EXCEPTION 'Financial snapshot row/currency budget exceeded' USING ERRCODE='54000';END IF;
 IF invalid_wallet THEN RAISE EXCEPTION 'Authoritative wallet/hold aggregate is inconsistent' USING ERRCODE='23514';END IF;
 SELECT * INTO next_grant FROM dreamecho_operations.finance_reader_grants WHERE tenant_id=g.tenant_id AND principal_id=g.principal_id AND region=g.region;
 IF next_grant IS DISTINCT FROM g OR NOT dreamecho_operations.finance_report_scope(g.tenant_id,g.region)THEN RAISE EXCEPTION 'Finance grant changed or expired during report' USING ERRCODE='42501';END IF;
 INSERT INTO dreamecho_operations.finance_report_audit(tenant_id,operator_id,region,session_epoch,authorization_version,finance_grant_revision,purpose,account_rows,ledger_rows,hold_rows,cost_rows)VALUES(g.tenant_id,g.principal_id,g.region,epoch,authorization_version_arg,g.revision,'financial_reporting',ac,lc,hc,pc);
 PERFORM dreamecho_operations.inspection_operator(epoch,authorization_version_arg);
 RETURN jsonb_build_object('schemaVersion','1','purpose','financial_reporting','basis','current_bounded_authoritative_snapshot','issuedAt',started,'expiresAt',least(started+interval '30 seconds',g.valid_until),'wallets',wallets,'providerCosts',costs,'coverage',jsonb_build_array(jsonb_build_object('family','world_provider_receipts','state','known_receipts_and_pending_calls'),jsonb_build_object('family','author_generation_cost','state','known_receipts_and_pending_calls'),jsonb_build_object('family','player_media_cost','state','known_receipts_and_pending_calls')));
END $$;
GRANT CREATE ON SCHEMA dreamecho_operations TO dreamecho_interaction_inspector;
ALTER FUNCTION dreamecho_operations.inspect_finance_report(bigint,bigint)OWNER TO dreamecho_interaction_inspector;
REVOKE CREATE ON SCHEMA dreamecho_operations FROM dreamecho_interaction_inspector;
REVOKE ALL ON FUNCTION dreamecho_operations.inspect_finance_report(bigint,bigint)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.inspect_finance_report(bigint,bigint)TO dreamecho_core;
RESET ROLE;
