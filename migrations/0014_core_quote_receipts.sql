SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_commerce.quote_creation_receipts(
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 operation_type text NOT NULL DEFAULT 'quote.create' CHECK(operation_type='quote.create'),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 quote_id dreamecho_identity.opaque_id NOT NULL CHECK(quote_id ~ '^de_quote_'),
 PRIMARY KEY(tenant_id,principal_id,operation_type,idempotency_key),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,quote_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,quote_id) REFERENCES dreamecho_commerce.action_quotes(tenant_id,principal_id,region,instance_id,branch_id,quote_id) DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_commerce.quote_creation_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_commerce.quote_creation_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY owner_receipt ON dreamecho_commerce.quote_creation_receipts TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_commerce.quote_creation_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
REVOKE ALL ON dreamecho_commerce.quote_creation_receipts FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_commerce.quote_creation_receipts TO dreamecho_core;

-- This projection's revision changes with actual ledger and hold mutations. It
-- starts at zero for accounts created before this protocol was introduced.
CREATE TABLE dreamecho_commerce.wallet_clocks(
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 account_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 PRIMARY KEY(tenant_id,principal_id,region,account_id),
 FOREIGN KEY(tenant_id,principal_id,region,account_id) REFERENCES dreamecho_commerce.accounts(tenant_id,principal_id,region,account_id)
);
ALTER TABLE dreamecho_commerce.wallet_clocks ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_commerce.wallet_clocks FORCE ROW LEVEL SECURITY;
CREATE POLICY owner_clock ON dreamecho_commerce.wallet_clocks TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE FUNCTION dreamecho_commerce.guard_wallet_clock() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF pg_trigger_depth()<2 OR (TG_OP='UPDATE' AND ((to_jsonb(OLD)-'revision') IS DISTINCT FROM (to_jsonb(NEW)-'revision') OR NEW.revision<>OLD.revision+1)) OR (TG_OP='INSERT' AND NEW.revision<>1) THEN
  RAISE EXCEPTION 'Wallet revisions follow actual ledger and hold triggers only' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER wallet_clock_guard BEFORE INSERT OR UPDATE ON dreamecho_commerce.wallet_clocks FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_wallet_clock();
CREATE FUNCTION dreamecho_commerce.advance_wallet_clock() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_TABLE_NAME='account_holds' THEN
  IF TG_OP='UPDATE' THEN
   IF NEW.held_units=OLD.held_units THEN RETURN NULL; END IF;
  END IF;
 END IF;
 INSERT INTO dreamecho_commerce.wallet_clocks(tenant_id,principal_id,region,account_id,revision) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.account_id,1)
 ON CONFLICT(tenant_id,principal_id,region,account_id) DO UPDATE SET revision=dreamecho_commerce.wallet_clocks.revision+1;
 RETURN NULL;
END $$;
CREATE TRIGGER ledger_wallet_revision AFTER INSERT ON dreamecho_commerce.ledger_entries FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.advance_wallet_clock();
CREATE TRIGGER hold_wallet_revision AFTER INSERT OR UPDATE ON dreamecho_commerce.account_holds FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.advance_wallet_clock();
REVOKE ALL ON dreamecho_commerce.wallet_clocks FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT,UPDATE ON dreamecho_commerce.wallet_clocks TO dreamecho_core;
RESET ROLE;
