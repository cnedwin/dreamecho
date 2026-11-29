-- World-owned admission receipts and owner discovery contain no generated prose.
-- A key is unique across regions for its principal; RLS never reveals another
-- region's receipt. A conflict there remains a conflict, not a second creation.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_world.creation_receipts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 operation_type text NOT NULL DEFAULT 'world.create' CHECK(operation_type='world.create'),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL CHECK(instance_id ~ '^de_instance_'),
 branch_id dreamecho_identity.opaque_id NOT NULL CHECK(branch_id ~ '^de_branch_'),
 content_version dreamecho_identity.digest NOT NULL,
 locale text NOT NULL CHECK(length(locale) BETWEEN 2 AND 35),
 initial_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 0 CHECK(initial_revision=0),
 created_at timestamptz NOT NULL DEFAULT transaction_timestamp(),
 compatibility_json bytea NOT NULL CHECK(octet_length(compatibility_json) BETWEEN 2 AND 65536),
 PRIMARY KEY(tenant_id,principal_id,operation_type,idempotency_key),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE dreamecho_world.instance_catalog (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL CHECK(instance_id ~ '^de_instance_'),
 branch_id dreamecho_identity.opaque_id NOT NULL CHECK(branch_id ~ '^de_branch_'),
 content_version dreamecho_identity.digest NOT NULL,
 current_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL,
 updated_at timestamptz NOT NULL CHECK(updated_at>=created_at),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.creation_receipts(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id)
);
CREATE TABLE dreamecho_world.branch_locators (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL CHECK(instance_id ~ '^de_instance_'),
 branch_id dreamecho_identity.opaque_id NOT NULL CHECK(branch_id ~ '^de_branch_'),
 PRIMARY KEY(tenant_id,principal_id,region,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.instance_catalog(tenant_id,principal_id,region,instance_id,branch_id)
);
COMMENT ON TABLE dreamecho_world.instance_catalog IS 'Owner discovery projection; revision and updated_at advance only in the same transaction as root branch world commit. Not a second authority.';
DO $rls$
DECLARE relation_name text;
BEGIN
 FOREACH relation_name IN ARRAY ARRAY['creation_receipts','instance_catalog','branch_locators'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_world.%I ENABLE ROW LEVEL SECURITY',relation_name);
  EXECUTE format('ALTER TABLE dreamecho_world.%I FORCE ROW LEVEL SECURITY',relation_name);
  EXECUTE format('CREATE POLICY owner_discovery ON dreamecho_world.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))',relation_name);
  EXECUTE format('REVOKE ALL ON dreamecho_world.%I FROM PUBLIC,dreamecho_runtime',relation_name);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_world.%I TO dreamecho_core',relation_name);
 END LOOP;
END $rls$;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.creation_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.branch_locators FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER stable_catalog BEFORE UPDATE OR DELETE ON dreamecho_world.instance_catalog FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('current_revision','updated_at');
CREATE FUNCTION dreamecho_world.guard_catalog_revision() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE branch_revision bigint;
BEGIN
 SELECT revision INTO branch_revision FROM dreamecho_world.branches WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 IF NOT FOUND OR NEW.current_revision IS DISTINCT FROM branch_revision OR (TG_OP='UPDATE' AND (NEW.current_revision<OLD.current_revision OR NEW.updated_at<OLD.updated_at)) THEN
  RAISE EXCEPTION 'World catalog must follow the authoritative root branch monotonically' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER catalog_revision BEFORE INSERT OR UPDATE ON dreamecho_world.instance_catalog FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_catalog_revision();
GRANT UPDATE(current_revision,updated_at) ON dreamecho_world.instance_catalog TO dreamecho_core;
RESET ROLE;
