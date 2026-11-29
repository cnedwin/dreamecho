-- Owner-scoped character assets. No story scope, Runtime grant or source fiction.
SET ROLE dreamecho_migration_owner;

CREATE FUNCTION dreamecho_content.character_entity_tag(i text,n bigint,h text,s text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT '"de-character-'||translate(rtrim(encode(sha256(convert_to('{"characterAssetId":'||to_json(i)::text||',"contentHash":'||to_json(h)::text||',"kind":"dreamecho.content.character_asset_etag.v1","revision":'||n::text||',"status":'||to_json(s)::text||'}','UTF8')),'base64'),'='),'+/','-_')||'"';
$$;
CREATE FUNCTION dreamecho_content.character_fingerprint(k text,i text,t text,b text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT 'sha256:'||encode(sha256(convert_to(
  CASE WHEN k='character.create' THEN '{"kind":"dreamecho.content.character_asset.create.v1","request":{"definition":'||b||'}}'
   WHEN k='character.update' THEN '{"characterAssetId":'||to_json(i)::text||',"ifMatch":'||to_json(t)::text||',"kind":"dreamecho.content.character_asset.update.v1","request":{"definition":'||b||'}}'
   WHEN k='character.archive' THEN '{"characterAssetId":'||to_json(i)::text||',"ifMatch":'||to_json(t)::text||',"kind":"dreamecho.content.character_asset.archive.v1","request":{"reason":"owner_requested"}}'
   ELSE NULL END,'UTF8')),'hex');
$$;
CREATE TABLE dreamecho_content.character_catalogs (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 sequence dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 PRIMARY KEY(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region)
);
CREATE TABLE dreamecho_content.character_definition_bodies (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 content_hash dreamecho_identity.digest NOT NULL,
 definition_json text,
 body_state text NOT NULL CHECK(body_state IN ('ACTIVE','ERASED')),
 erased_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,content_hash),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 CHECK((body_state='ACTIVE' AND definition_json IS NOT NULL AND erased_at IS NULL AND octet_length(definition_json)<=122880 AND jsonb_typeof(definition_json::jsonb)='object' AND content_hash='sha256:'||encode(sha256(convert_to(definition_json,'UTF8')),'hex')) OR (body_state='ERASED' AND definition_json IS NULL AND erased_at IS NOT NULL))
);
CREATE TABLE dreamecho_content.character_revisions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 character_asset_id dreamecho_identity.opaque_id NOT NULL CHECK(character_asset_id ~ '^de_characterasset_[0-9a-hjkmnp-tv-z]{26}$'),
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 content_hash dreamecho_identity.digest NOT NULL,
 status text NOT NULL CHECK(status IN ('active','archived')),
 etag text NOT NULL,
 catalog_sequence dreamecho_identity.safe_counter NOT NULL CHECK(catalog_sequence>0),
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE CHECK(operation_id ~ '^de_operation_'),
 operation_kind text NOT NULL CHECK(operation_kind IN ('character.create','character.update','character.archive')),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,character_asset_id,revision),
 UNIQUE(tenant_id,principal_id,region,catalog_sequence),
 UNIQUE(tenant_id,principal_id,region,character_asset_id,revision,operation_id),
 UNIQUE(tenant_id,principal_id,region,character_asset_id,revision,operation_id,operation_kind,catalog_sequence,created_at),
 CHECK(etag=dreamecho_content.character_entity_tag(character_asset_id,revision,content_hash,status)),
 CHECK((revision=1 AND operation_kind='character.create' AND status='active') OR (revision>1 AND operation_kind='character.update' AND status='active') OR (revision>1 AND operation_kind='character.archive' AND status='archived')),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_content.character_catalogs(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region,content_hash) REFERENCES dreamecho_content.character_definition_bodies(tenant_id,principal_id,region,content_hash)
);
CREATE INDEX character_revision_at_watermark ON dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,catalog_sequence DESC);
CREATE INDEX character_revision_body ON dreamecho_content.character_revisions(tenant_id,principal_id,region,content_hash);
CREATE TABLE dreamecho_content.character_heads (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 character_asset_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 operation_id dreamecho_identity.opaque_id NOT NULL,
 created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,character_asset_id),
 FOREIGN KEY(tenant_id,principal_id,region,character_asset_id,revision,operation_id) REFERENCES dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,revision,operation_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX character_catalog_keyset ON dreamecho_content.character_heads(tenant_id,principal_id,region,created_at,character_asset_id);
CREATE TABLE dreamecho_content.character_commands (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 operation_kind text NOT NULL CHECK(operation_kind IN ('character.create','character.update','character.archive')),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 character_asset_id dreamecho_identity.opaque_id NOT NULL,
 previous_revision dreamecho_identity.safe_counter,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 catalog_sequence dreamecho_identity.safe_counter NOT NULL CHECK(catalog_sequence>0),
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL,
 accepted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(accepted_authorization_version>0),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 UNIQUE(tenant_id,principal_id,region,idempotency_key),
 CHECK((operation_kind='character.create' AND revision=1 AND previous_revision IS NULL) OR (operation_kind IN ('character.update','character.archive') AND previous_revision IS NOT NULL AND previous_revision>0 AND revision=previous_revision+1)),
 FOREIGN KEY(tenant_id,principal_id,region,character_asset_id,previous_revision) REFERENCES dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,character_asset_id,revision,operation_id,operation_kind,catalog_sequence,created_at) REFERENCES dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,revision,operation_id,operation_kind,catalog_sequence,created_at) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE dreamecho_content.character_suppressions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 content_hash dreamecho_identity.digest NOT NULL,
 erasure_id dreamecho_identity.opaque_id NOT NULL CHECK(erasure_id ~ '^de_erasure_'),
 erased_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,content_hash),
 FOREIGN KEY(tenant_id,principal_id,region,content_hash) REFERENCES dreamecho_content.character_definition_bodies(tenant_id,principal_id,region,content_hash)
);

CREATE FUNCTION dreamecho_content.guard_character_catalog() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Character catalog is not removable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.sequence<>0 THEN RAISE EXCEPTION 'Character catalog starts at zero' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-'sequence') IS DISTINCT FROM (to_jsonb(OLD)-'sequence') OR NEW.sequence<>OLD.sequence+1 THEN RAISE EXCEPTION 'Character catalog advances exactly once' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER character_catalog_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.character_catalogs FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_character_catalog();
CREATE FUNCTION dreamecho_content.guard_character_body() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Character body identity is retained' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.body_state<>'ACTIVE' OR EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash) THEN RAISE EXCEPTION 'New character body must be unsuppressed' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-ARRAY['definition_json','body_state','erased_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['definition_json','body_state','erased_at']) OR OLD.body_state<>'ACTIVE' OR NEW.body_state<>'ERASED' OR NEW.definition_json IS NOT NULL OR NEW.erased_at IS NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND erased_at=NEW.erased_at) THEN
  RAISE EXCEPTION 'Only irreversible suppressed character redaction is allowed' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER character_body_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.character_definition_bodies FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_character_body();
CREATE FUNCTION dreamecho_content.guard_character_revision() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE p dreamecho_content.character_revisions%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Character revisions are immutable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.character_catalogs WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND sequence=NEW.catalog_sequence) OR NOT EXISTS(SELECT 1 FROM dreamecho_content.character_definition_bodies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND body_state='ACTIVE') OR EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash) THEN RAISE EXCEPTION 'Character revision requires current sequence and usable body' USING ERRCODE='23514'; END IF;
 IF NEW.revision>1 THEN
  SELECT r.* INTO p FROM dreamecho_content.character_heads h JOIN dreamecho_content.character_revisions r USING(tenant_id,principal_id,region,character_asset_id,revision,operation_id) WHERE h.tenant_id=NEW.tenant_id AND h.principal_id=NEW.principal_id AND h.region=NEW.region AND h.character_asset_id=NEW.character_asset_id;
  IF NOT FOUND OR p.revision<>NEW.revision-1 OR p.status<>'active' OR (NEW.operation_kind='character.archive' AND p.content_hash<>NEW.content_hash) THEN RAISE EXCEPTION 'Character revision requires its active exact predecessor' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER character_revision_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.character_revisions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_character_revision();
CREATE FUNCTION dreamecho_content.guard_character_head() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Character head identity is retained' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.revision<>1 THEN RAISE EXCEPTION 'Character head starts at one' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-ARRAY['revision','operation_id']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['revision','operation_id']) OR NEW.revision<>OLD.revision+1 OR NEW.operation_id=OLD.operation_id THEN RAISE EXCEPTION 'Character head advances exactly one immutable version' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER character_head_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.character_heads FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_character_head();
CREATE TRIGGER character_command_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.character_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE TRIGGER character_suppression_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.character_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();

CREATE FUNCTION dreamecho_content.close_character_revision() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE p dreamecho_content.character_revisions%ROWTYPE; r dreamecho_content.character_commands%ROWTYPE; b text;
BEGIN
 SELECT * INTO r FROM dreamecho_content.character_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND operation_kind=NEW.operation_kind AND character_asset_id=NEW.character_asset_id AND revision=NEW.revision AND catalog_sequence=NEW.catalog_sequence AND created_at=NEW.created_at;
 IF NOT FOUND OR NOT EXISTS(SELECT 1 FROM dreamecho_content.character_heads WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND character_asset_id=NEW.character_asset_id AND revision>=NEW.revision) THEN RAISE EXCEPTION 'Character revision requires its exact command and head' USING ERRCODE='23514'; END IF;
 SELECT definition_json INTO b FROM dreamecho_content.character_definition_bodies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash;
 IF NEW.revision>1 THEN SELECT * INTO p FROM dreamecho_content.character_revisions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND character_asset_id=NEW.character_asset_id AND revision=NEW.revision-1; END IF;
 IF b IS NULL OR r.request_fingerprint IS DISTINCT FROM dreamecho_content.character_fingerprint(r.operation_kind,NEW.character_asset_id,p.etag,b) THEN RAISE EXCEPTION 'Character command must preserve its exact original request fingerprint' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER character_revision_closed AFTER INSERT ON dreamecho_content.character_revisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_character_revision();
CREATE FUNCTION dreamecho_content.close_character_catalog() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.sequence>0 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.character_revisions r WHERE r.tenant_id=NEW.tenant_id AND r.principal_id=NEW.principal_id AND r.region=NEW.region AND r.catalog_sequence=NEW.sequence)) OR NOT EXISTS(SELECT 1 FROM dreamecho_content.character_catalogs c WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.sequence=(SELECT coalesce(max(r.catalog_sequence),0) FROM dreamecho_content.character_revisions r WHERE r.tenant_id=NEW.tenant_id AND r.principal_id=NEW.principal_id AND r.region=NEW.region)) THEN RAISE EXCEPTION 'Character catalog sequence requires exact committed revisions' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER character_catalog_closed AFTER INSERT OR UPDATE ON dreamecho_content.character_catalogs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_character_catalog();
CREATE FUNCTION dreamecho_content.close_character_suppression() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.character_definition_bodies b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.content_hash=NEW.content_hash AND b.body_state='ERASED' AND b.definition_json IS NULL AND b.erased_at=NEW.erased_at) THEN RAISE EXCEPTION 'Character suppression must redact its unique body in the same transaction' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER character_suppression_closed AFTER INSERT ON dreamecho_content.character_suppressions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_character_suppression();
CREATE FUNCTION dreamecho_content.close_character_body() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.character_revisions r WHERE r.tenant_id=NEW.tenant_id AND r.principal_id=NEW.principal_id AND r.region=NEW.region AND r.content_hash=NEW.content_hash) THEN RAISE EXCEPTION 'New character body requires an immutable committed revision' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER character_body_closed AFTER INSERT ON dreamecho_content.character_definition_bodies DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_character_body();

DO $character_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['character_catalogs','character_definition_bodies','character_revisions','character_heads','character_commands','character_suppressions'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY character_owner ON dreamecho_content.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_core',n);
 END LOOP;
END $character_rls$;
GRANT UPDATE(sequence) ON dreamecho_content.character_catalogs TO dreamecho_core;
GRANT UPDATE(revision,operation_id) ON dreamecho_content.character_heads TO dreamecho_core;
GRANT UPDATE(definition_json,body_state,erased_at) ON dreamecho_content.character_definition_bodies TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_content.character_entity_tag(text,bigint,text,text),dreamecho_content.character_fingerprint(text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.character_entity_tag(text,bigint,text,text),dreamecho_content.character_fingerprint(text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_content.guard_character_catalog(),dreamecho_content.guard_character_body(),dreamecho_content.guard_character_revision(),dreamecho_content.guard_character_head(),dreamecho_content.close_character_revision(),dreamecho_content.close_character_catalog(),dreamecho_content.close_character_suppression(),dreamecho_content.close_character_body() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;
