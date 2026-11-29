-- Preserve original revision-one snapshots; editing advances a separate head.
SET ROLE dreamecho_migration_owner;
-- Valid metadata values are ASCII. This explicit lexicographic JSON field order
-- is the same RFC8785 input used by Go/TypeScript, with no jsonb ordering assumption.
CREATE FUNCTION dreamecho_content.revision_entity_tag(p text,d text,n bigint,h text,l text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT '"de-draft-'||translate(rtrim(encode(sha256(convert_to('{"contentHash":'||to_json(h)::text||',"draftId":'||to_json(d)::text||',"kind":"dreamecho.content.draft_etag.v1","locale":'||to_json(l)::text||',"packageId":'||to_json(p)::text||',"revision":'||n::text||'}','UTF8')),'base64'),'='),'+/','-_')||'"';
$$;
CREATE TABLE dreamecho_content.draft_revisions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 package_id dreamecho_identity.opaque_id NOT NULL,
 draft_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 operation_kind text NOT NULL CHECK((revision=1 AND operation_kind='package.create') OR (revision>1 AND operation_kind='package.update')),
 content_hash dreamecho_identity.digest NOT NULL,
 etag text NOT NULL CHECK(etag ~ '^"de-draft-[A-Za-z0-9_-]{43}"$'),
 locale text NOT NULL CHECK(length(locale)<=35 AND locale ~ '^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$'),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,package_id,revision),
 CHECK(package_id ~ '^de_package_' AND draft_id ~ '^de_draft_' AND operation_id ~ '^de_operation_'),
 CHECK(etag=dreamecho_content.revision_entity_tag(package_id,draft_id,revision,content_hash,locale)),
 UNIQUE(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id),
 UNIQUE(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale),
 UNIQUE(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,package_id) REFERENCES dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id),
 FOREIGN KEY(tenant_id,principal_id,region,content_hash) REFERENCES dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash)
);
CREATE INDEX draft_revision_body ON dreamecho_content.draft_revisions(tenant_id,principal_id,region,content_hash);
CREATE TABLE dreamecho_content.draft_heads (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL,
 draft_id dreamecho_identity.opaque_id NOT NULL,
 head_revision dreamecho_identity.safe_counter NOT NULL CHECK(head_revision>0),
 head_operation_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,package_id),
 CONSTRAINT draft_head_revision_reference FOREIGN KEY(tenant_id,principal_id,region,package_id,draft_id,head_revision,head_operation_id) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE dreamecho_content.draft_update_receipts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 operation_kind text NOT NULL CHECK(operation_kind='package.update'),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL,
 draft_id dreamecho_identity.opaque_id NOT NULL,
 previous_revision dreamecho_identity.safe_counter NOT NULL CHECK(previous_revision>0),
 previous_content_hash dreamecho_identity.digest NOT NULL,
 previous_etag text NOT NULL,
 previous_locale text NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision=previous_revision+1),
 content_hash dreamecho_identity.digest NOT NULL,
 etag text NOT NULL,
 locale text NOT NULL,
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL,
 accepted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(accepted_authorization_version>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 UNIQUE(tenant_id,principal_id,region,operation_kind,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,draft_id,previous_revision,previous_content_hash,previous_etag,previous_locale) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale,operation_id) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale,operation_id)
);
-- Temporary SELECT-only owner policies permit exact metadata backfill under
-- FORCE RLS without granting a migration role to an application login.
CREATE POLICY revision_catalog_migration ON dreamecho_content.private_draft_snapshots FOR SELECT TO dreamecho_migration_owner USING(true);
INSERT INTO dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id,operation_kind,content_hash,etag,locale,created_at)
 SELECT tenant_id,principal_id,region,package_id,draft_id,revision,operation_id,'package.create',content_hash,etag,locale,created_at FROM dreamecho_content.private_draft_snapshots;
INSERT INTO dreamecho_content.draft_heads(tenant_id,principal_id,region,package_id,draft_id,head_revision,head_operation_id)
 SELECT tenant_id,principal_id,region,package_id,draft_id,revision,operation_id FROM dreamecho_content.private_draft_snapshots;
-- Drain only this backfill FK before subsequent ALTER TABLE/FORCE RLS. New
-- business transactions retain its original deferred closure semantics.
SET CONSTRAINTS dreamecho_content.draft_head_revision_reference IMMEDIATE;
SET CONSTRAINTS dreamecho_content.draft_head_revision_reference DEFERRED;
DROP POLICY revision_catalog_migration ON dreamecho_content.private_draft_snapshots;
CREATE FUNCTION dreamecho_content.register_original_revision() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id,operation_kind,content_hash,etag,locale,created_at) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.package_id,NEW.draft_id,1,NEW.operation_id,'package.create',NEW.content_hash,NEW.etag,NEW.locale,NEW.created_at);
 INSERT INTO dreamecho_content.draft_heads(tenant_id,principal_id,region,package_id,draft_id,head_revision,head_operation_id) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.package_id,NEW.draft_id,1,NEW.operation_id);
 RETURN NEW;
END $$;
CREATE TRIGGER private_snapshot_revision AFTER INSERT ON dreamecho_content.private_draft_snapshots FOR EACH ROW EXECUTE FUNCTION dreamecho_content.register_original_revision();
CREATE FUNCTION dreamecho_content.guard_draft_revision() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Content revision metadata is immutable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF NEW.revision=1 THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_content.private_draft_snapshots s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.package_id=NEW.package_id AND s.draft_id=NEW.draft_id AND s.operation_id=NEW.operation_id AND s.content_hash=NEW.content_hash AND s.etag=NEW.etag AND s.locale=NEW.locale) THEN RAISE EXCEPTION 'Original revision must match the original snapshot' USING ERRCODE='23514'; END IF;
 ELSIF NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_heads h WHERE h.tenant_id=NEW.tenant_id AND h.principal_id=NEW.principal_id AND h.region=NEW.region AND h.package_id=NEW.package_id AND h.draft_id=NEW.draft_id AND h.head_revision=NEW.revision-1) OR NOT EXISTS(SELECT 1 FROM dreamecho_content.private_definition_bodies b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.content_hash=NEW.content_hash AND b.body_state='ACTIVE') OR EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions t WHERE t.tenant_id=NEW.tenant_id AND t.principal_id=NEW.principal_id AND t.region=NEW.region AND t.content_hash=NEW.content_hash) THEN
  RAISE EXCEPTION 'Revision requires the current predecessor and unsuppressed body' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER draft_revision_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.draft_revisions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_draft_revision();
CREATE FUNCTION dreamecho_content.guard_draft_head() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Draft head identity cannot be removed' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.head_revision<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_content.private_draft_snapshots s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.package_id=NEW.package_id AND s.draft_id=NEW.draft_id AND s.operation_id=NEW.head_operation_id) THEN RAISE EXCEPTION 'New head must preserve original revision one' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-ARRAY['head_revision','head_operation_id']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['head_revision','head_operation_id']) OR NEW.head_revision<>OLD.head_revision+1 OR NEW.head_operation_id=OLD.head_operation_id THEN
  RAISE EXCEPTION 'Draft head advances exactly one revision with a new original operation' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER draft_head_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.draft_heads FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_draft_head();
CREATE TRIGGER draft_update_receipt_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.draft_update_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE FUNCTION dreamecho_content.close_draft_revision() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.revision=1 THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_content.package_creation_receipts c WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.operation_id=NEW.operation_id AND c.package_id=NEW.package_id AND c.draft_id=NEW.draft_id AND c.revision=1 AND c.content_hash=NEW.content_hash AND c.etag=NEW.etag AND c.locale=NEW.locale) THEN RAISE EXCEPTION 'Original content revision requires its exact creation receipt' USING ERRCODE='23514'; END IF;
 ELSIF NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_update_receipts u WHERE u.tenant_id=NEW.tenant_id AND u.principal_id=NEW.principal_id AND u.region=NEW.region AND u.operation_id=NEW.operation_id AND u.package_id=NEW.package_id AND u.draft_id=NEW.draft_id AND u.revision=NEW.revision AND u.content_hash=NEW.content_hash AND u.etag=NEW.etag AND u.locale=NEW.locale) THEN
  RAISE EXCEPTION 'Content revision requires its exact immutable update receipt' USING ERRCODE='23514';
 END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_heads h WHERE h.tenant_id=NEW.tenant_id AND h.principal_id=NEW.principal_id AND h.region=NEW.region AND h.package_id=NEW.package_id AND h.draft_id=NEW.draft_id AND h.head_revision>=NEW.revision) THEN RAISE EXCEPTION 'Committed revision must be on the current head chain' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER draft_revision_closed AFTER INSERT ON dreamecho_content.draft_revisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_draft_revision();
DO $revision_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['draft_revisions','draft_heads','draft_update_receipts'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY revision_owner ON dreamecho_content.%I TO dreamecho_core USING (dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK (dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_runtime',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_core',n);
 END LOOP;
END $revision_rls$;
GRANT UPDATE(head_revision,head_operation_id) ON dreamecho_content.draft_heads TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_content.revision_entity_tag(text,text,bigint,text,text) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_content.revision_entity_tag(text,text,bigint,text,text) TO dreamecho_core;
RESET ROLE;
