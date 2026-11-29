-- World owns exact immutable entry identities and their original launch receipt.
-- Development fixtures have their own persisted kind and no Content origin.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_world.creation_receipts DROP CONSTRAINT creation_receipts_operation_type_check;
ALTER TABLE dreamecho_world.creation_receipts ADD CONSTRAINT creation_receipts_operation_type_check CHECK(operation_type IN('world.create','playtest.world.create'));
ALTER TABLE dreamecho_world.creation_receipts ADD COLUMN operation_id dreamecho_identity.opaque_id CHECK(operation_id ~ '^de_operation_');
ALTER TABLE dreamecho_world.creation_receipts ADD COLUMN target_grant_id dreamecho_identity.opaque_id CHECK(target_grant_id ~ '^de_playtestgrant_');
ALTER TABLE dreamecho_world.creation_receipts ADD COLUMN private_receipt_json bytea;
ALTER TABLE dreamecho_world.creation_receipts ADD CONSTRAINT private_creation_identity CHECK(
 (operation_type='world.create' AND operation_id IS NULL AND target_grant_id IS NULL AND private_receipt_json IS NULL) OR
 (operation_type='playtest.world.create' AND operation_id IS NOT NULL AND target_grant_id IS NOT NULL AND private_receipt_json IS NOT NULL AND octet_length(private_receipt_json) BETWEEN 2 AND 65536));
CREATE UNIQUE INDEX private_world_operation_identity ON dreamecho_world.creation_receipts(tenant_id,principal_id,operation_id) WHERE operation_id IS NOT NULL;
CREATE UNIQUE INDEX world_creation_original_key ON dreamecho_world.creation_receipts(tenant_id,principal_id,region,idempotency_key);

-- Only metadata with fixed ASCII field names and safe integer counters is used
-- here. This is not a ContentDefinition numeric/Unicode canonicalizer.
CREATE FUNCTION dreamecho_world.entry_canonical_json(j jsonb) RETURNS text
LANGUAGE plpgsql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
DECLARE answer text; n numeric;
BEGIN
 CASE jsonb_typeof(j)
 WHEN 'object' THEN
  IF EXISTS(SELECT 1 FROM jsonb_object_keys(j) k WHERE k !~ '^[A-Za-z][A-Za-z0-9]*$') THEN RAISE EXCEPTION 'Entry metadata keys must be canonical ASCII' USING ERRCODE='23514'; END IF;
  SELECT '{'||coalesce(string_agg(to_jsonb(k)::text||':'||dreamecho_world.entry_canonical_json(v),',' ORDER BY k COLLATE "C"),'')||'}' INTO answer FROM jsonb_each(j) e(k,v);
 WHEN 'array' THEN SELECT '['||coalesce(string_agg(dreamecho_world.entry_canonical_json(v),',' ORDER BY ordinal),'')||']' INTO answer FROM jsonb_array_elements(j) WITH ORDINALITY e(v,ordinal);
 WHEN 'number' THEN n=(j::text)::numeric;IF n<>trunc(n) OR abs(n)>9007199254740991 THEN RAISE EXCEPTION 'Entry metadata requires safe integers' USING ERRCODE='23514';END IF;answer=(n::bigint)::text;
 ELSE answer=j::text;
 END CASE;
 RETURN answer;
END $$;
REVOKE ALL ON FUNCTION dreamecho_world.entry_canonical_json(jsonb) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_world.entry_canonical_json(jsonb) TO dreamecho_core;

CREATE TABLE dreamecho_world.instance_entry_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 entry_kind text NOT NULL CHECK(entry_kind IN('development_fixture','private_playtest')),
 content_version dreamecho_identity.digest NOT NULL,
 binding_hash dreamecho_identity.digest,
 grant_author_principal_id dreamecho_identity.opaque_id,
 grant_id dreamecho_identity.opaque_id,
 world_version_id dreamecho_identity.opaque_id,
 projection_hash dreamecho_identity.digest,
 ingress_source_id dreamecho_identity.opaque_id,
 creation_operation_id dreamecho_identity.opaque_id,
 origin_json jsonb,
 binding_json bytea,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id),
 CONSTRAINT private_playtest_grant_adopted_once UNIQUE(tenant_id,grant_author_principal_id,region,grant_id),
 CHECK((entry_kind='development_fixture' AND binding_hash IS NULL AND grant_author_principal_id IS NULL AND grant_id IS NULL AND world_version_id IS NULL AND projection_hash IS NULL AND ingress_source_id IS NULL AND creation_operation_id IS NULL AND origin_json IS NULL AND binding_json IS NULL) OR
 (entry_kind='private_playtest' AND binding_hash IS NOT NULL AND grant_author_principal_id IS NOT NULL AND grant_id IS NOT NULL AND world_version_id IS NOT NULL AND projection_hash IS NOT NULL AND ingress_source_id IS NOT NULL AND creation_operation_id IS NOT NULL AND origin_json IS NOT NULL AND binding_json IS NOT NULL AND octet_length(binding_json) BETWEEN 2 AND 32768)),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.creation_receipts(tenant_id,principal_id,region,instance_id,branch_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.instance_catalog(tenant_id,principal_id,region,instance_id,branch_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,grant_author_principal_id,region,grant_id,principal_id,world_version_id,projection_hash,content_version) REFERENCES dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id,viewer_principal_id,world_version_id,projection_hash,content_version) DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_world.instance_entry_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_world.instance_entry_bindings FORCE ROW LEVEL SECURITY;
CREATE POLICY player_entry ON dreamecho_world.instance_entry_bindings TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_world.instance_entry_bindings FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_world.instance_entry_bindings TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.instance_entry_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_world.guard_entry_binding() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE receipt dreamecho_world.creation_receipts%ROWTYPE; catalog dreamecho_world.instance_catalog%ROWTYPE; g dreamecho_content.private_playtest_grants%ROWTYPE; expected jsonb; body jsonb; hash_input jsonb;
BEGIN
 SELECT * INTO receipt FROM dreamecho_world.creation_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO catalog FROM dreamecho_world.instance_catalog WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 IF receipt.instance_id IS NULL OR catalog.instance_id IS NULL OR NEW.content_version<>receipt.content_version OR NEW.content_version<>catalog.content_version THEN RAISE EXCEPTION 'Entry must bind its exact original and catalog' USING ERRCODE='23514';END IF;
 IF NEW.entry_kind='development_fixture' THEN
  IF receipt.operation_type<>'world.create' THEN RAISE EXCEPTION 'Private launch cannot borrow fixture entry' USING ERRCODE='23514';END IF;
 ELSE
  SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.grant_author_principal_id AND region=NEW.region AND grant_id=NEW.grant_id;
  IF g.grant_id IS NULL OR NEW.origin_json->'version' IS DISTINCT FROM dreamecho_content.private_playtest_version_json(g) THEN RAISE EXCEPTION 'Entry version must be the exact immutable grant version' USING ERRCODE='23514';END IF;
  expected=jsonb_build_object('kind','private_playtest_content','contentOwner',jsonb_build_object('tenantId',NEW.tenant_id,'principalId',NEW.grant_author_principal_id,'region',NEW.region),'grantId',NEW.grant_id,'issuedGrantRevision',1,'version',dreamecho_content.private_playtest_version_json(g));
  IF NEW.origin_json IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Entry requires the complete exact external Content origin' USING ERRCODE='23514';END IF;
  IF receipt.operation_type<>'playtest.world.create' OR NEW.creation_operation_id<>receipt.operation_id OR NEW.grant_id<>receipt.target_grant_id OR NEW.origin_json->>'kind'<>'private_playtest_content' OR NEW.origin_json->>'issuedGrantRevision'<>'1' OR NEW.origin_json#>>'{contentOwner,tenantId}'<>NEW.tenant_id OR NEW.origin_json#>>'{contentOwner,principalId}'<>NEW.grant_author_principal_id OR NEW.origin_json#>>'{contentOwner,region}'<>NEW.region OR NEW.origin_json->>'grantId'<>NEW.grant_id OR NEW.origin_json#>>'{version,worldVersionId}'<>NEW.world_version_id OR NEW.origin_json#>>'{version,projectionHash}'<>NEW.projection_hash OR NEW.origin_json#>>'{version,contentVersion}'<>NEW.content_version THEN RAISE EXCEPTION 'Entry origin differs from exact grant identity' USING ERRCODE='23514';END IF;
  expected=jsonb_build_object('kind','private_playtest','bindingHash',NEW.binding_hash,'scope',jsonb_build_object('tenantId',NEW.tenant_id,'instanceId',NEW.instance_id,'branchId',NEW.branch_id),'principalId',NEW.principal_id,'origin',NEW.origin_json,'contentVersion',NEW.content_version,'ingress',jsonb_build_object('sourceId',NEW.ingress_source_id,'sourceRevision',1,'contentHash',NEW.projection_hash));
  body=convert_from(NEW.binding_json,'UTF8')::jsonb;
  hash_input=(expected-'bindingHash')||jsonb_build_object('kind','dreamecho.private_playtest.entry_binding.v1');
  IF body IS DISTINCT FROM expected OR NEW.binding_hash<>'sha256:'||encode(sha256(convert_to(dreamecho_world.entry_canonical_json(hash_input),'UTF8')),'hex') THEN RAISE EXCEPTION 'Entry binding hash is not canonical exact metadata' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id AND s.source_id=NEW.ingress_source_id AND s.source_kind='content_playtest_projection' AND s.observer_id IS NULL AND s.revision=1 AND s.content_hash=NEW.projection_hash) THEN RAISE EXCEPTION 'Entry lacks its exact actual public ingress' USING ERRCODE='23514';END IF;
  expected=jsonb_build_object('operationId',receipt.operation_id,'operationType','playtest.world.create','targetId',receipt.target_grant_id,'idempotencyKey',receipt.idempotency_key,'requestFingerprint',receipt.request_fingerprint,'instance',jsonb_build_object('instanceId',receipt.instance_id,'rootBranchId',receipt.branch_id,'contentVersion',receipt.content_version,'revision',0,'createdAt',to_char(receipt.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')),'entryBinding',body,'createdAt',to_char(receipt.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'));
  -- Timestamps are compared as instants to allow the canonical formatter's
  -- optional fractional zeros without accepting a different original time.
  body=convert_from(receipt.private_receipt_json,'UTF8')::jsonb;
  IF (body-'createdAt'-'instance') IS DISTINCT FROM (expected-'createdAt'-'instance') OR ((body->'instance')-'createdAt') IS DISTINCT FROM ((expected->'instance')-'createdAt') OR (body->>'createdAt')::timestamptz IS DISTINCT FROM receipt.created_at OR (body#>>'{instance,createdAt}')::timestamptz IS DISTINCT FROM receipt.created_at THEN RAISE EXCEPTION 'Private original receipt must close the exact binding' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER entry_binding_closed AFTER INSERT ON dreamecho_world.instance_entry_bindings DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_entry_binding();
CREATE FUNCTION dreamecho_world.initialize_fixture_entry() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_world.instance_entry_bindings(tenant_id,principal_id,region,instance_id,branch_id,entry_kind,content_version)
 SELECT NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,'development_fixture',NEW.content_version WHERE EXISTS(SELECT 1 FROM dreamecho_world.creation_receipts c WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.instance_id=NEW.instance_id AND c.branch_id=NEW.branch_id AND c.operation_type='world.create');
 RETURN NEW;
END $$;
CREATE TRIGGER fixture_entry AFTER INSERT ON dreamecho_world.instance_catalog FOR EACH ROW EXECUTE FUNCTION dreamecho_world.initialize_fixture_entry();
CREATE FUNCTION dreamecho_world.close_private_creation() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.operation_type='playtest.world.create' AND NOT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id AND b.entry_kind='private_playtest' AND b.creation_operation_id=NEW.operation_id AND b.grant_id=NEW.target_grant_id) THEN RAISE EXCEPTION 'Private world creation requires an exact entry binding' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER private_creation_closed AFTER INSERT ON dreamecho_world.creation_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_private_creation();
REVOKE ALL ON FUNCTION dreamecho_world.guard_entry_binding(),dreamecho_world.initialize_fixture_entry(),dreamecho_world.close_private_creation() FROM PUBLIC,dreamecho_runtime,dreamecho_core;

-- Upgrade only independently consistent, real fixture originals. No starter
-- origin or global configured hash is manufactured for unbound lower-level rows.
CREATE POLICY migration_fixture_upgrade ON dreamecho_world.instance_entry_bindings TO dreamecho_migration_owner USING(true) WITH CHECK(true);
CREATE POLICY migration_fixture_upgrade ON dreamecho_world.creation_receipts FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY migration_fixture_upgrade ON dreamecho_world.instance_catalog FOR SELECT TO dreamecho_migration_owner USING(true);
INSERT INTO dreamecho_world.instance_entry_bindings(tenant_id,principal_id,region,instance_id,branch_id,entry_kind,content_version)
 SELECT c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,'development_fixture',c.content_version FROM dreamecho_world.creation_receipts c JOIN dreamecho_world.instance_catalog x USING(tenant_id,principal_id,region,instance_id,branch_id,content_version) WHERE c.operation_type='world.create';
-- Run the deferred upgrade closure while its read-only upgrade policies exist.
SET CONSTRAINTS dreamecho_world.entry_binding_closed IMMEDIATE;
SET CONSTRAINTS dreamecho_world.entry_binding_closed DEFERRED;
DROP POLICY migration_fixture_upgrade ON dreamecho_world.instance_entry_bindings;
DROP POLICY migration_fixture_upgrade ON dreamecho_world.creation_receipts;
DROP POLICY migration_fixture_upgrade ON dreamecho_world.instance_catalog;
RESET ROLE;
