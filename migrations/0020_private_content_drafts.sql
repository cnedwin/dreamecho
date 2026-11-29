-- Content-addressed private bodies make tombstoned erasure independent of copy count.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_content.private_definition_bodies (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 content_hash dreamecho_identity.digest NOT NULL,
 definition_json text,
 body_state text NOT NULL DEFAULT 'ACTIVE' CHECK(body_state IN ('ACTIVE','ERASED')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 erased_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,content_hash),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 CHECK((body_state='ACTIVE' AND definition_json IS NOT NULL AND erased_at IS NULL AND octet_length(definition_json) BETWEEN 2 AND 983040 AND jsonb_typeof(definition_json::jsonb)='object' AND definition_json::jsonb->>'schemaVersion'='1' AND content_hash='sha256:'||encode(sha256(convert_to(definition_json,'UTF8')),'hex')) OR (body_state='ERASED' AND definition_json IS NULL AND erased_at IS NOT NULL))
);
CREATE TABLE dreamecho_content.private_draft_snapshots (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 package_id dreamecho_identity.opaque_id NOT NULL,
 draft_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision=1),
 content_hash dreamecho_identity.digest NOT NULL,
 etag text NOT NULL CHECK(etag ~ '^"de-draft-[A-Za-z0-9_-]{43}"$'),
 locale text NOT NULL CHECK(length(locale)<=35 AND locale ~ '^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$'),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,package_id),
 UNIQUE(tenant_id,principal_id,region,draft_id),
 UNIQUE(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,package_id) REFERENCES dreamecho_content.packages(tenant_id,principal_id,region,package_id),
 FOREIGN KEY(tenant_id,principal_id,region,content_hash) REFERENCES dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash)
);
CREATE INDEX private_snapshot_body ON dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,content_hash);
CREATE TABLE dreamecho_content.package_creation_receipts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 operation_kind text NOT NULL CHECK(operation_kind='package.create'),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL,
 draft_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision=1),
 content_hash dreamecho_identity.digest NOT NULL,
 etag text NOT NULL,
 locale text NOT NULL,
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL,
 accepted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(accepted_authorization_version>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 UNIQUE(tenant_id,principal_id,region,operation_kind,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale,operation_id) REFERENCES dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale,operation_id)
);
ALTER TABLE dreamecho_content.private_draft_snapshots ADD CONSTRAINT private_snapshot_original_receipt FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_content.package_creation_receipts(tenant_id,principal_id,region,operation_id) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE dreamecho_content.draft_suppressions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 content_hash dreamecho_identity.digest NOT NULL,
 erasure_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 erased_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,content_hash),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region)
);
CREATE FUNCTION dreamecho_content.lock_private_draft_owner(t text,p text,r text) RETURNS void LANGUAGE sql SET search_path=pg_catalog AS $$
 SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,p,r)::text,0));
$$;
CREATE FUNCTION dreamecho_content.guard_private_body() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Private content metadata cannot be removed' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.body_state<>'ACTIVE' OR EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash) THEN RAISE EXCEPTION 'Suppressed private content cannot be recreated' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-ARRAY['definition_json','body_state','erased_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['definition_json','body_state','erased_at']) OR OLD.body_state<>'ACTIVE' OR NEW.body_state<>'ERASED' OR NEW.definition_json IS NOT NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND erased_at=NEW.erased_at) THEN
  RAISE EXCEPTION 'Private content body permits only tombstoned irreversible erasure' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER private_body_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.private_definition_bodies FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_private_body();
CREATE FUNCTION dreamecho_content.lock_private_suppression() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 RETURN NEW;
END $$;
CREATE TRIGGER private_suppression_lock BEFORE INSERT ON dreamecho_content.draft_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.lock_private_suppression();
CREATE FUNCTION dreamecho_content.suppress_private_draft() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 UPDATE dreamecho_content.private_definition_bodies SET body_state='ERASED',definition_json=NULL,erased_at=NEW.erased_at WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND body_state='ACTIVE';
 RETURN NEW;
END $$;
CREATE TRIGGER private_draft_redact AFTER INSERT ON dreamecho_content.draft_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.suppress_private_draft();
CREATE TRIGGER private_snapshot_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.private_draft_snapshots FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE TRIGGER private_receipt_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.package_creation_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE TRIGGER private_suppression_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.draft_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE FUNCTION dreamecho_content.check_private_package() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_content.private_draft_snapshots s JOIN dreamecho_content.packages p USING(tenant_id,principal_id,region,package_id) WHERE p.tenant_id=NEW.tenant_id AND p.principal_id=NEW.principal_id AND p.region=NEW.region AND p.package_id=NEW.package_id AND (p.revision<>s.revision OR p.content_hash<>s.content_hash)) THEN RAISE EXCEPTION 'Private draft package must preserve the original snapshot metadata' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER private_package_closed AFTER INSERT OR UPDATE ON dreamecho_content.packages DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.check_private_package();
CREATE CONSTRAINT TRIGGER private_snapshot_closed AFTER INSERT ON dreamecho_content.private_draft_snapshots DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.check_private_package();
DO $content_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['private_definition_bodies','private_draft_snapshots','package_creation_receipts','draft_suppressions'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY private_owner ON dreamecho_content.%I TO dreamecho_core USING (dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK (dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_runtime',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_core',n);
 END LOOP;
END $content_rls$;
GRANT UPDATE(definition_json,body_state,erased_at) ON dreamecho_content.private_definition_bodies TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_content.lock_private_draft_owner(text,text,text) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_content.lock_private_draft_owner(text,text,text) TO dreamecho_core;
RESET ROLE;
