-- D1 price acceptance: authoritative immutable terms, scoped to one object and
-- accepted by at most one original turn/run. Quotes never hold funds themselves.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_commerce.action_quotes (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 quote_id dreamecho_identity.opaque_id NOT NULL CHECK(quote_id ~ '^de_quote_'),
 action_type text NOT NULL CHECK(action_type ~ '^[A-Z][A-Z0-9_]{0,63}$'),
 target_id dreamecho_identity.opaque_id NOT NULL,
 action_fingerprint dreamecho_identity.digest NOT NULL,
 currency text NOT NULL CHECK(currency ~ '^[A-Z][A-Z0-9_]{1,15}$'),
 price_version dreamecho_identity.digest NOT NULL,
 credit_units dreamecho_commerce.credit_units NOT NULL,
 issued_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL CHECK(expires_at>issued_at),
 binding_hash dreamecho_identity.digest NOT NULL,
 accepted_turn_id dreamecho_identity.opaque_id,
 accepted_run_id dreamecho_identity.opaque_id,
 CHECK((accepted_turn_id IS NULL)=(accepted_run_id IS NULL)),
 CHECK(binding_hash='sha256:'||encode(sha256(convert_to(tenant_id::text||E'\n'||principal_id::text||E'\n'||region||E'\n'||instance_id::text||E'\n'||branch_id::text||E'\n'||action_type||E'\n'||target_id::text||E'\n'||action_fingerprint::text||E'\n'||currency||E'\n'||price_version::text||E'\n'||credit_units::text,'UTF8')),'hex')),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,quote_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,accepted_turn_id,accepted_run_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,quote_id,accepted_turn_id,accepted_run_id,currency,credit_units),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,accepted_turn_id,accepted_run_id) REFERENCES dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
);
ALTER TABLE dreamecho_commerce.action_quotes ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_commerce.action_quotes FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_commerce.action_quotes TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE FUNCTION dreamecho_commerce.guard_action_quote() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.accepted_turn_id IS NOT NULL THEN RAISE EXCEPTION 'Quote starts unaccepted' USING ERRCODE='23514'; END IF;
 ELSE
  IF OLD.accepted_turn_id IS NOT NULL AND (NEW.accepted_turn_id IS DISTINCT FROM OLD.accepted_turn_id OR NEW.accepted_run_id IS DISTINCT FROM OLD.accepted_run_id) THEN
   RAISE EXCEPTION 'Quote already accepted by an original operation' USING ERRCODE='23514';
  END IF;
  IF OLD.accepted_turn_id IS NULL AND NEW.accepted_turn_id IS NOT NULL AND (clock_timestamp()<NEW.issued_at OR clock_timestamp()>=NEW.expires_at) THEN
   RAISE EXCEPTION 'Quote is outside its acceptance window' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER action_quote_acceptance BEFORE INSERT OR UPDATE ON dreamecho_commerce.action_quotes FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_action_quote();
CREATE TRIGGER action_quote_identity BEFORE UPDATE OR DELETE ON dreamecho_commerce.action_quotes FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('accepted_turn_id','accepted_run_id');
ALTER TABLE dreamecho_commerce.reservations ADD CONSTRAINT reservation_exact_quote FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,quote_id,turn_id,run_id,currency,reserved_units) REFERENCES dreamecho_commerce.action_quotes(tenant_id,principal_id,region,instance_id,branch_id,quote_id,accepted_turn_id,accepted_run_id,currency,credit_units);
REVOKE ALL ON dreamecho_commerce.action_quotes FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT,UPDATE ON dreamecho_commerce.action_quotes TO dreamecho_core;
REVOKE EXECUTE ON FUNCTION dreamecho_commerce.guard_action_quote() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_commerce.guard_action_quote() TO dreamecho_core;
RESET ROLE;
