-- Owner-governed original import documents, independent of public story bodies.
-- No Runtime reads, external requests, source execution or inferred asset rights.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_content.require_world_source_author(t text,p text,r text) RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_operations.context_matches(t,p,r) IS NOT TRUE OR NOT EXISTS(
  SELECT 1 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)
  WHERE c.tenant_id=t AND c.principal_id=p AND c.region=r AND c.active AND m.role_name='AUTHOR'
   AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp()) THEN
  RAISE EXCEPTION 'Current source archive owner authority required' USING ERRCODE='42501';
 END IF;
END $$;
-- json, rather than jsonb, retains original decimal tokens and key order.
CREATE FUNCTION dreamecho_content.check_world_source_json(v json,d integer DEFAULT 0) RETURNS bigint LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE n bigint:=1;k text;item json;seen text[]:=ARRAY[]::text[];count_items integer:=0;
BEGIN
 IF json_typeof(v) IN ('object','array') AND d>=64 THEN RAISE EXCEPTION 'Source JSON nesting budget exceeded' USING ERRCODE='23514';END IF;
 IF json_typeof(v)='object' THEN
  IF EXISTS(SELECT key FROM json_each(v)GROUP BY key HAVING count(*)>1)THEN RAISE EXCEPTION 'Duplicate source key' USING ERRCODE='23514';END IF;
  FOR k,item IN SELECT key,value FROM json_each(v) LOOP
   IF char_length(k)>1024 THEN RAISE EXCEPTION 'Source JSON duplicate or oversized key' USING ERRCODE='23514';END IF;
   n:=n+dreamecho_content.check_world_source_json(item,d+1);
   IF n>200000 THEN RAISE EXCEPTION 'Source JSON value budget exceeded' USING ERRCODE='23514';END IF;
  END LOOP;
 ELSIF json_typeof(v)='array' THEN
  FOR item IN SELECT value FROM json_array_elements(v) LOOP
   count_items:=count_items+1;IF count_items>4096 THEN RAISE EXCEPTION 'Source JSON array budget exceeded' USING ERRCODE='23514';END IF;
   n:=n+dreamecho_content.check_world_source_json(item,d+1);
   IF n>200000 THEN RAISE EXCEPTION 'Source JSON value budget exceeded' USING ERRCODE='23514';END IF;
  END LOOP;
 ELSIF json_typeof(v)='string' THEN PERFORM v#>>'{}';
 END IF;
 RETURN n;
END $$;
ALTER TABLE dreamecho_content.draft_revisions ADD COLUMN world_source_creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id();
ALTER TABLE dreamecho_content.draft_revisions ADD CONSTRAINT world_source_revision_xid UNIQUE(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id,world_source_creation_xid);
CREATE FUNCTION dreamecho_content.stamp_world_source_revision() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN NEW.world_source_creation_xid:=pg_current_xact_id();RETURN NEW;END $$;
CREATE TRIGGER aa_world_source_revision_xid BEFORE INSERT ON dreamecho_content.draft_revisions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.stamp_world_source_revision();
CREATE TABLE dreamecho_content.world_source_archives(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 archive_id text NOT NULL CHECK(archive_id~'^de_worldsource_[0-9a-hjkmnp-tv-z]{26}$'),
 format text NOT NULL CHECK(format='jtgo.theater_definition.v1'),purpose text NOT NULL DEFAULT 'world_import_export' CHECK(purpose='world_import_export'),
 payload_sha256 dreamecho_identity.digest NOT NULL,payload_utf8_bytes integer NOT NULL CHECK(payload_utf8_bytes BETWEEN 2 AND 4194304),
 payload_json text,source_id text,source_revision text,body_state text NOT NULL DEFAULT 'ACTIVE' CHECK(body_state IN('ACTIVE','ERASED')),
 package_id dreamecho_identity.opaque_id NOT NULL,draft_id dreamecho_identity.opaque_id NOT NULL,revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 operation_id dreamecho_identity.opaque_id NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),erased_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,archive_id),UNIQUE(tenant_id,principal_id,region,archive_id,payload_sha256),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id,creation_xid) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id,world_source_creation_xid) DEFERRABLE INITIALLY DEFERRED,
 CHECK(source_id IS NULL OR char_length(source_id) BETWEEN 1 AND 256),CHECK(source_revision IS NULL OR char_length(source_revision) BETWEEN 1 AND 256),
 CHECK((body_state='ACTIVE' AND payload_json IS NOT NULL AND erased_at IS NULL AND octet_length(payload_json)=payload_utf8_bytes AND payload_sha256='sha256:'||encode(sha256(convert_to(payload_json,'UTF8')),'hex')) OR(body_state='ERASED' AND payload_json IS NULL AND erased_at IS NOT NULL))
);
CREATE TABLE dreamecho_content.world_source_revision_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL,draft_id dreamecho_identity.opaque_id NOT NULL,revision dreamecho_identity.safe_counter NOT NULL,
 content_hash dreamecho_identity.digest NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 archive_id text NOT NULL,payload_sha256 dreamecho_identity.digest NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,package_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,archive_id,payload_sha256) REFERENCES dreamecho_content.world_source_archives(tenant_id,principal_id,region,archive_id,payload_sha256),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id)
);
CREATE INDEX world_source_archive_revisions ON dreamecho_content.world_source_revision_bindings(tenant_id,principal_id,region,archive_id);
CREATE TABLE dreamecho_content.world_source_erasures(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 archive_id text NOT NULL,payload_sha256 dreamecho_identity.digest NOT NULL,erasure_id dreamecho_identity.opaque_id NOT NULL CHECK(erasure_id~'^de_erasure_'),erased_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,archive_id),UNIQUE(tenant_id,principal_id,region,erasure_id),
 FOREIGN KEY(tenant_id,principal_id,region,archive_id,payload_sha256) REFERENCES dreamecho_content.world_source_archives(tenant_id,principal_id,region,archive_id,payload_sha256)
);
CREATE FUNCTION dreamecho_content.guard_world_source_archive() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Source archive metadata is immutable' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_content.require_world_source_author(NEW.tenant_id,NEW.principal_id,NEW.region);
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.body_state<>'ACTIVE' OR NEW.payload_json IS NULL OR json_typeof(NEW.payload_json::json)<>'object' THEN RAISE EXCEPTION 'New source archive must retain its original object' USING ERRCODE='23514';END IF;
  PERFORM dreamecho_content.check_world_source_json(NEW.payload_json::json);NEW.creation_xid:=pg_current_xact_id();NEW.created_at:=clock_timestamp();
 ELSIF (to_jsonb(NEW)-ARRAY['payload_json','body_state','erased_at']) IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['payload_json','body_state','erased_at']) OR OLD.body_state<>'ACTIVE' OR NEW.body_state<>'ERASED' OR NEW.payload_json IS NOT NULL OR NOT EXISTS(
  SELECT 1 FROM dreamecho_content.world_source_erasures e WHERE e.tenant_id=NEW.tenant_id AND e.principal_id=NEW.principal_id AND e.region=NEW.region AND e.archive_id=NEW.archive_id AND e.payload_sha256=NEW.payload_sha256 AND e.erased_at=NEW.erased_at) THEN
  RAISE EXCEPTION 'Source permits only irreversible tombstoned erasure' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER world_source_archive_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.world_source_archives FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_world_source_archive();
CREATE FUNCTION dreamecho_content.bind_world_source_revision() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE declaration jsonb;prior dreamecho_content.world_source_revision_bindings%ROWTYPE;a dreamecho_content.world_source_archives%ROWTYPE;aid text;h text;
BEGIN
 IF dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) IS NOT TRUE THEN RAISE EXCEPTION 'Actual revision owner required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 SELECT b.definition_json::jsonb#>'{worldAuthoring,source}' INTO declaration FROM dreamecho_content.private_definition_bodies b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.content_hash=NEW.content_hash AND b.body_state='ACTIVE';
 IF NEW.revision>1 THEN SELECT * INTO prior FROM dreamecho_content.world_source_revision_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.package_id=NEW.package_id AND b.revision=NEW.revision-1;END IF;
 IF declaration IS NULL OR declaration='null'::jsonb THEN
  IF prior.archive_id IS NULL THEN RETURN NEW;END IF;aid:=prior.archive_id;h:=prior.payload_sha256;
 ELSE
  aid:=declaration->>'archiveId';h:=declaration->>'sourceSha256';
  IF jsonb_typeof(declaration)<>'object' OR jsonb_typeof(declaration->'archiveId')<>'string' OR jsonb_typeof(declaration->'sourceSha256')<>'string' OR jsonb_typeof(declaration->'sourceUtf8Bytes')<>'number' THEN RAISE EXCEPTION 'Closed source reference required' USING ERRCODE='23514';END IF;
  IF prior.archive_id IS NOT NULL AND (prior.archive_id<>aid OR prior.payload_sha256<>h) THEN RAISE EXCEPTION 'Editing cannot replace original source lineage' USING ERRCODE='23514';END IF;
 END IF;
 PERFORM dreamecho_content.require_world_source_author(NEW.tenant_id,NEW.principal_id,NEW.region);
 SELECT * INTO STRICT a FROM dreamecho_content.world_source_archives WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND archive_id=aid AND payload_sha256=h;
 IF a.body_state<>'ACTIVE' OR EXISTS(SELECT 1 FROM dreamecho_content.world_source_erasures e WHERE e.tenant_id=a.tenant_id AND e.principal_id=a.principal_id AND e.region=a.region AND e.archive_id=a.archive_id) OR(declaration IS NOT NULL AND declaration<>'null'::jsonb AND declaration->'sourceUtf8Bytes'<>to_jsonb(a.payload_utf8_bytes)) THEN RAISE EXCEPTION 'Unavailable original source cannot be adopted' USING ERRCODE='23514';END IF;
 IF (SELECT count(*) FROM dreamecho_content.world_source_revision_bindings b WHERE b.tenant_id=a.tenant_id AND b.principal_id=a.principal_id AND b.region=a.region AND b.archive_id=a.archive_id)>=4096 THEN RAISE EXCEPTION 'Source revision fanout budget exceeded' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_content.world_source_revision_bindings(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,operation_id,archive_id,payload_sha256) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.package_id,NEW.draft_id,NEW.revision,NEW.content_hash,NEW.operation_id,aid,h);
 RETURN NEW;
END $$;
CREATE TRIGGER world_source_revision_binding AFTER INSERT ON dreamecho_content.draft_revisions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.bind_world_source_revision();
CREATE FUNCTION dreamecho_content.guard_world_source_binding() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT' OR pg_trigger_depth()<2 OR dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) IS NOT TRUE THEN RAISE EXCEPTION 'Actual saved revision binding required' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE TRIGGER world_source_binding_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.world_source_revision_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_world_source_binding();
CREATE FUNCTION dreamecho_content.close_world_source_archive() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) IS NOT TRUE OR NOT EXISTS(SELECT 1 FROM dreamecho_content.world_source_revision_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.archive_id=NEW.archive_id AND b.payload_sha256=NEW.payload_sha256 AND b.package_id=NEW.package_id AND b.draft_id=NEW.draft_id AND b.revision=NEW.revision AND b.operation_id=NEW.operation_id) THEN RAISE EXCEPTION 'Original archive requires its exact same-transaction revision' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER world_source_archive_closed AFTER INSERT ON dreamecho_content.world_source_archives DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_world_source_archive();
CREATE FUNCTION dreamecho_content.erase_world_source_archive() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Source tombstone is immutable' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_content.require_world_source_author(NEW.tenant_id,NEW.principal_id,NEW.region);PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);NEW.erased_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER world_source_erasure_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.world_source_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_content.erase_world_source_archive();
CREATE FUNCTION dreamecho_content.redact_world_source_archive() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN UPDATE dreamecho_content.world_source_archives SET body_state='ERASED',payload_json=NULL,erased_at=NEW.erased_at WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND archive_id=NEW.archive_id AND body_state='ACTIVE';RETURN NEW;END $$;
CREATE TRIGGER world_source_archive_redact AFTER INSERT ON dreamecho_content.world_source_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_content.redact_world_source_archive();
CREATE FUNCTION dreamecho_content.world_source_revision_erased_at(t text,p text,r text,pkg text,n bigint) RETURNS timestamptz LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT e.erased_at FROM dreamecho_content.world_source_revision_bindings b JOIN dreamecho_content.world_source_erasures e USING(tenant_id,principal_id,region,archive_id,payload_sha256) WHERE dreamecho_operations.context_matches(t,p,r) AND b.tenant_id=t AND b.principal_id=p AND b.region=r AND b.package_id=pkg AND b.revision=n;
$$;
DO $source_rls$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['world_source_archives','world_source_revision_bindings','world_source_erasures'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY world_source_owner ON dreamecho_content.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_runtime',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_core',n);
 END LOOP;
END $source_rls$;
GRANT UPDATE(payload_json,body_state,erased_at) ON dreamecho_content.world_source_archives TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_content.require_world_source_author(text,text,text),dreamecho_content.check_world_source_json(json,integer),dreamecho_content.world_source_revision_erased_at(text,text,text,text,bigint) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_content.require_world_source_author(text,text,text),dreamecho_content.check_world_source_json(json,integer),dreamecho_content.world_source_revision_erased_at(text,text,text,text,bigint) TO dreamecho_core;

-- Exact latest 0043 guard, extended only with actual archive-revision erasure.
CREATE OR REPLACE FUNCTION dreamecho_content.guard_private_playtest_revocation() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.private_playtest_grants%ROWTYPE;j dreamecho_operations.playtest_cleanup_jobs%ROWTYPE;k text;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Playtest terminal causes are immutable' USING ERRCODE='23514';END IF;
 IF dreamecho_operations.cleanup_grant_matches(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.grant_id) THEN
  j=dreamecho_operations.cleanup_current_job();k=dreamecho_operations.cleanup_terminal(j);
  IF k IN('expired_cleanup','issuer_invalidated') AND NEW.kind=k AND NEW.cause_scope=(CASE WHEN k='expired_cleanup' THEN 'expiry' ELSE 'issuer_witness' END) AND NEW.cause_id=dreamecho_operations.cleanup_cause_id(j,k) THEN RETURN NEW;END IF;
  RAISE EXCEPTION 'Cleanup terminal cause differs from the real DB event' USING ERRCODE='23514';
 END IF;
 SELECT * INTO STRICT g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=NEW.grant_id FOR UPDATE;
 IF NEW.kind='explicit_revocation' AND NEW.public_etag<>dreamecho_content.private_playtest_etag(g,2) THEN RAISE EXCEPTION 'Explicit revoke seal mismatch' USING ERRCODE='23514';END IF;
 IF NEW.kind='source_erasure' AND NOT((NEW.cause_scope='world_owner_hash' AND NEW.cause_hash=g.content_hash AND EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.content_hash=g.content_hash AND z.erasure_id=NEW.cause_id)) OR(NEW.cause_scope='logical_revision' AND (EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.package_id=g.package_id AND z.revision=g.revision AND z.erasure_id=NEW.cause_id)OR EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.target_kind='world_draft_revision'AND z.target_id=g.package_id AND z.target_revision=g.revision AND z.content_hash=g.content_hash AND z.erasure_id=NEW.cause_id))) OR(NEW.cause_scope='logical_revision' AND NEW.cause_hash=g.content_hash AND EXISTS(SELECT 1 FROM dreamecho_content.world_source_revision_bindings b JOIN dreamecho_content.world_source_erasures e USING(tenant_id,principal_id,region,archive_id,payload_sha256) WHERE b.tenant_id=g.tenant_id AND b.principal_id=g.principal_id AND b.region=g.region AND b.package_id=g.package_id AND b.draft_id=g.draft_id AND b.revision=g.revision AND b.content_hash=g.content_hash AND e.erasure_id=NEW.cause_id)) OR(NEW.cause_scope='character_owner_hash' AND EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z JOIN dreamecho_content.draft_character_dependencies d ON d.tenant_id=z.tenant_id AND d.principal_id=z.principal_id AND d.region=z.region AND d.character_content_hash=z.content_hash WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.content_hash=NEW.cause_hash AND z.erasure_id=NEW.cause_id AND d.package_id=g.package_id AND d.revision=g.revision))) THEN RAISE EXCEPTION 'Source cause lacks exact logical provenance' USING ERRCODE='23514';END IF;
 IF NEW.kind='issuer_invalidated' AND dreamecho_content.private_playtest_witness_matches(g) THEN RAISE EXCEPTION 'Issuer is still valid' USING ERRCODE='23514';END IF;
 IF NEW.kind='expired_cleanup' AND g.expires_at>clock_timestamp() THEN RAISE EXCEPTION 'Grant is not expired' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION dreamecho_content.invalidate_world_source_playtests()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ids text[];i text;g dreamecho_content.private_playtest_grants%ROWTYPE;
BEGIN
 SELECT array_agg(grant_id ORDER BY grant_id)INTO ids FROM(SELECT DISTINCT g.grant_id FROM dreamecho_content.private_playtest_grants g JOIN dreamecho_content.world_source_revision_bindings b ON b.tenant_id=g.tenant_id AND b.principal_id=g.principal_id AND b.region=g.region AND b.package_id=g.package_id AND b.draft_id=g.draft_id AND b.revision=g.revision AND b.content_hash=g.content_hash WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.archive_id=NEW.archive_id AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id)LIMIT 33)q;
 IF coalesce(array_length(ids,1),0)>32 THEN RAISE EXCEPTION 'Source erasure grant fanout exceeds hard bound' USING ERRCODE='23514';END IF;
 FOREACH i IN ARRAY coalesce(ids,ARRAY[]::text[])LOOP
  SELECT * INTO STRICT g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=i;
  INSERT INTO dreamecho_content.private_playtest_revocations(tenant_id,principal_id,region,grant_id,kind,cause_scope,cause_id,cause_hash,created_at)VALUES(g.tenant_id,g.principal_id,g.region,g.grant_id,'source_erasure','logical_revision',NEW.erasure_id,g.content_hash,clock_timestamp())ON CONFLICT DO NOTHING;
 END LOOP;RETURN NEW;
END $$;
CREATE TRIGGER world_source_playtest_erasure AFTER INSERT ON dreamecho_content.world_source_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_content.invalidate_world_source_playtests();
REVOKE ALL ON FUNCTION dreamecho_content.invalidate_world_source_playtests()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.invalidate_world_source_playtests()TO dreamecho_core;


ALTER TABLE dreamecho_content.private_playtest_grants DROP CONSTRAINT private_playtest_grants_compiler_policy_check;
ALTER TABLE dreamecho_content.private_playtest_grants ADD CONSTRAINT private_playtest_grants_compiler_policy_check CHECK(compiler_policy IN('dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4','dreamecho.private_playtest.public_projection.v5'));
ALTER TABLE dreamecho_content.private_playtest_grants DROP CONSTRAINT private_playtest_grants_projection_json_check;
ALTER TABLE dreamecho_content.private_playtest_grants ADD CONSTRAINT private_playtest_grants_projection_json_check CHECK(projection_json IS NULL OR octet_length(projection_json)BETWEEN 2 AND CASE WHEN compiler_policy='dreamecho.private_playtest.public_projection.v5'THEN 262144 ELSE 65536 END);

-- Explicit V5 source projection. All existing compiler lanes retain their body.
CREATE FUNCTION dreamecho_content.private_story_projection_v5_base(b jsonb)RETURNS jsonb LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE a jsonb;s jsonb;c jsonb;o jsonb;t jsonb;entry text;catalog jsonb:='[]';projected jsonb;cast_ids jsonb;scenes text[]:=ARRAY[]::text[];decisions text[]:=ARRAY[]::text[];options text[]:=ARRAY[]::text[];with_choice boolean:=false;id text;n integer;i integer;
BEGIN
 IF jsonb_typeof(b)IS DISTINCT FROM 'object' OR b->'schemaVersion'IS DISTINCT FROM '"1"'::jsonb OR jsonb_typeof(b->'characters')IS DISTINCT FROM 'array' OR jsonb_typeof(b->'scenes')IS DISTINCT FROM 'array' OR jsonb_typeof(b->'worldAuthoring')IS DISTINCT FROM 'object' THEN RETURN NULL;END IF;
 IF jsonb_array_length(b->'characters')NOT BETWEEN 2 AND 10 OR jsonb_array_length(b->'scenes')NOT BETWEEN 1 AND 50 OR jsonb_typeof(b->'title')IS DISTINCT FROM 'string' OR char_length(b->>'title')NOT BETWEEN 1 AND 256 OR jsonb_typeof(b->'synopsis')IS DISTINCT FROM 'string' OR char_length(b->>'synopsis')NOT BETWEEN 1 AND 8192 THEN RETURN NULL;END IF;
 a=b->'worldAuthoring';IF a->'schemaVersion'IS DISTINCT FROM '"1"'::jsonb OR jsonb_typeof(a->'background')IS DISTINCT FROM 'string' OR char_length(a->>'background')>30000 OR jsonb_typeof(a->'playerIdentity')IS DISTINCT FROM 'string' OR char_length(a->>'playerIdentity')>4000 OR jsonb_typeof(a->'rules')IS DISTINCT FROM 'string' OR char_length(a->>'rules')>20000 OR jsonb_typeof(a->'opening')IS DISTINCT FROM 'object' OR jsonb_typeof(a->'statusItems')IS DISTINCT FROM 'array' OR jsonb_typeof(a->'locationDetails')IS DISTINCT FROM 'array' THEN RETURN NULL;END IF;
 FOR c IN SELECT x FROM jsonb_array_elements(b->'characters')x LOOP
  IF jsonb_typeof(c->'characterId')IS DISTINCT FROM 'string' OR c->>'characterId'!~'^de_character_[0-9a-hjkmnp-tv-z]{26}$' OR jsonb_typeof(c->'displayName')IS DISTINCT FROM 'string' OR char_length(c->>'displayName')NOT BETWEEN 1 AND 128 OR jsonb_typeof(c->'publicDescription')IS DISTINCT FROM 'string' OR char_length(c->>'publicDescription')NOT BETWEEN 1 AND 4096 OR c?'avatarAsset' OR c->'initialKnowledgeSources'IS DISTINCT FROM '[]'::jsonb THEN RETURN NULL;END IF;
 END LOOP;
 IF(SELECT count(DISTINCT c->>'characterId')FROM jsonb_array_elements(b->'characters')c)<>jsonb_array_length(b->'characters')THEN RETURN NULL;END IF;
 SELECT jsonb_agg(c->'characterId'ORDER BY c->>'characterId')INTO cast_ids FROM jsonb_array_elements(b->'characters')c;
 FOR s IN SELECT x FROM jsonb_array_elements(b->'scenes')x LOOP
  IF jsonb_typeof(s->'sceneId')IS DISTINCT FROM 'string' OR s->>'sceneId'!~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$' OR s->>'sceneId'=ANY(scenes) OR jsonb_typeof(s->'title')IS DISTINCT FROM 'string' OR char_length(s->>'title')NOT BETWEEN 1 AND 256 OR jsonb_typeof(s->'characterIds')IS DISTINCT FROM 'array' OR s?'background' OR s->'decisionPoints'IS DISTINCT FROM '[]'::jsonb THEN RETURN NULL;END IF;
  IF jsonb_array_length(s->'characterIds')NOT BETWEEN 1 AND 32 OR EXISTS(SELECT 1 FROM jsonb_array_elements(s->'characterIds')x WHERE jsonb_typeof(x)IS DISTINCT FROM 'string' OR NOT(cast_ids@>jsonb_build_array(x)))OR(SELECT count(DISTINCT x)FROM jsonb_array_elements(s->'characterIds')x)<>jsonb_array_length(s->'characterIds')THEN RETURN NULL;END IF;
  scenes=array_append(scenes,s->>'sceneId');
 END LOOP;
 entry=CASE WHEN b?'entrySceneId'THEN b->>'entrySceneId'ELSE b->'scenes'->0->>'sceneId'END;IF NOT(entry=ANY(scenes))THEN RETURN NULL;END IF;
 FOR s IN SELECT x FROM jsonb_array_elements(b->'scenes')x LOOP
  IF s?'authoredChoices'AND(jsonb_typeof(s->'authoredChoices')IS DISTINCT FROM 'array'OR jsonb_array_length(s->'authoredChoices')>1)THEN RETURN NULL;END IF;
  IF jsonb_array_length(coalesce(s->'authoredChoices','[]'))=1 THEN
   IF dreamecho_content.private_choice_template_valid(s->'authoredChoices')IS DISTINCT FROM true THEN RETURN NULL;END IF;c=s->'authoredChoices'->0;id=c->>'decisionPointId';IF id=ANY(decisions)THEN RETURN NULL;END IF;decisions=array_append(decisions,id);with_choice=true;
   FOR o IN SELECT x FROM jsonb_array_elements(c->'options')x LOOP id=o->>'optionId';IF id=ANY(options)THEN RETURN NULL;END IF;options=array_append(options,id);END LOOP;
  END IF;
  IF s?'authoredChoiceConsequences'AND(jsonb_typeof(s->'authoredChoiceConsequences')IS DISTINCT FROM 'array'OR jsonb_array_length(s->'authoredChoiceConsequences')>1)THEN RETURN NULL;END IF;
  IF jsonb_array_length(coalesce(s->'authoredChoiceConsequences','[]'))>0 AND dreamecho_content.private_public_consequence_valid(s)IS DISTINCT FROM true THEN RETURN NULL;END IF;
  IF s?'authoredSceneTransitions'THEN
   IF jsonb_typeof(s->'authoredSceneTransitions')IS DISTINCT FROM 'array'OR jsonb_array_length(s->'authoredSceneTransitions')>1 THEN RETURN NULL;END IF;
   IF jsonb_array_length(s->'authoredSceneTransitions')=1 THEN
    t=s->'authoredSceneTransitions'->0;c=s->'authoredChoices'->0;
    IF c IS NULL OR jsonb_typeof(t)IS DISTINCT FROM 'object' OR t-ARRAY['schemaVersion','decisionPointId','optionTargets']<>'{}' OR t->'schemaVersion'IS DISTINCT FROM '"1"'::jsonb OR t->'decisionPointId'IS DISTINCT FROM c->'decisionPointId' OR jsonb_typeof(t->'optionTargets')IS DISTINCT FROM 'array' THEN RETURN NULL;END IF;
    n=jsonb_array_length(c->'options');IF jsonb_array_length(t->'optionTargets')<>n THEN RETURN NULL;END IF;FOR i IN 0..n-1 LOOP o=t->'optionTargets'->i;IF jsonb_typeof(o)IS DISTINCT FROM 'object' OR o-ARRAY['optionId','targetSceneId']<>'{}' OR o->'optionId'IS DISTINCT FROM c->'options'->i->'optionId' OR jsonb_typeof(o->'targetSceneId')IS DISTINCT FROM 'string' OR NOT(o->>'targetSceneId'=ANY(scenes))THEN RETURN NULL;END IF;END LOOP;
   END IF;
  END IF;
  projected=jsonb_build_object('sceneId',s->'sceneId','title',s->'title','description',coalesce((SELECT l->'description'FROM jsonb_array_elements(a->'locationDetails')l WHERE l->'sceneId'=s->'sceneId'),'""'::jsonb),'characterIds',(SELECT jsonb_agg(x ORDER BY x#>>'{}')FROM jsonb_array_elements(s->'characterIds')x),'authoredChoices',coalesce(s->'authoredChoices','[]'),'authoredChoiceConsequences',coalesce(s->'authoredChoiceConsequences','[]'),'authoredSceneTransitions',coalesce(s->'authoredSceneTransitions','[]'));
  catalog=catalog||jsonb_build_array(projected);
 END LOOP;
 IF b->'compatibilityRequirements'->>'approvedFallbackSemanticIdentity'IS DISTINCT FROM 'sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb' OR NOT(b->'compatibilityRequirements'->'requiredCueKinds'@>'["scene","dialogue"]')OR(with_choice AND NOT(b->'compatibilityRequirements'->'requiredCueKinds'@>'["interaction"]'))OR EXISTS(SELECT 1 FROM jsonb_array_elements(b->'compatibilityRequirements'->'requiredCueKinds')x WHERE x#>>'{}'NOT IN('scene','dialogue','expression','gesture','interaction'))THEN RETURN NULL;END IF;
 IF jsonb_typeof(a->'opening'->'narration')IS DISTINCT FROM 'string' OR jsonb_typeof(a->'opening'->'lines')IS DISTINCT FROM 'array' OR jsonb_typeof(a->'opening'->'suggestions')IS DISTINCT FROM 'array' THEN RETURN NULL;END IF;
 RETURN jsonb_build_object('schemaVersion','5','compilerPolicy','dreamecho.private_playtest.public_projection.v5','title',b->'title','synopsis',b->'synopsis','scene',(SELECT x FROM jsonb_array_elements(catalog)x WHERE x->>'sceneId'=entry),'scenes',catalog,'characters',(SELECT jsonb_agg(jsonb_build_object('characterId',c->'characterId','displayName',c->'displayName','publicDescription',c->'publicDescription')ORDER BY c->>'characterId')FROM jsonb_array_elements(b->'characters')c),'worldStory',jsonb_build_object('background',a->'background','playerIdentity',a->'playerIdentity','rules',a->'rules','opening',jsonb_build_object('narration',a->'opening'->'narration','lines',(SELECT coalesce(jsonb_agg(jsonb_build_object('characterId',l->'characterId','action',l->'action','dialogue',l->'dialogue')ORDER BY ord),'[]')FROM jsonb_array_elements(a->'opening'->'lines')WITH ORDINALITY q(l,ord)),'suggestions',a->'opening'->'suggestions'),'statusDefinitions',a->'statusItems'),'compatibilityRequirements',jsonb_build_object('minReaderProtocol','1','presentationSchemaVersion','1','requiredCueKinds',CASE WHEN with_choice THEN '["scene","dialogue","expression","gesture","interaction"]'::jsonb ELSE '["scene","dialogue","expression","gesture"]'::jsonb END,'decisionSemantics','core_validated_idempotent_v1','approvedFallbackSemanticIdentity',b->'compatibilityRequirements'->'approvedFallbackSemanticIdentity'));
END $$;

CREATE FUNCTION dreamecho_content.world_gameplay_source_valid(b jsonb)RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE g jsonb;i jsonb;h jsonb;r jsonb;s jsonb;ids text[]:=ARRAY[]::text[];rule_ids text[]:=ARRAY[]::text[];n integer;
BEGIN
 IF NOT(b->'worldAuthoring'?'gameplay')THEN RETURN true;END IF;g=b->'worldAuthoring'->'gameplay';
 IF jsonb_typeof(g)IS DISTINCT FROM 'object' OR NOT(g?&ARRAY['items','hotspots','relationshipRules'])OR g-ARRAY['items','hotspots','relationshipRules']<>'{}'THEN RETURN false;END IF;
 IF jsonb_typeof(g->'items')IS DISTINCT FROM 'array'OR jsonb_typeof(g->'hotspots')IS DISTINCT FROM 'array'OR jsonb_typeof(g->'relationshipRules')IS DISTINCT FROM 'array'THEN RETURN false;END IF;
 IF jsonb_array_length(g->'items')>64 OR jsonb_array_length(g->'hotspots')>64 OR jsonb_array_length(g->'relationshipRules')>64 THEN RETURN false;END IF;
 SELECT count(*)INTO n FROM jsonb_array_elements(b->'scenes')s CROSS JOIN LATERAL jsonb_array_elements(coalesce(s->'authoredChoiceConsequences','[]'))c CROSS JOIN LATERAL jsonb_array_elements(c->'optionEffects')o;IF n+jsonb_array_length(g->'relationshipRules')>128 THEN RETURN false;END IF;
 FOR i IN SELECT x FROM jsonb_array_elements(g->'items')x LOOP
  IF jsonb_typeof(i)IS DISTINCT FROM 'object'OR NOT(i?&ARRAY['itemId','displayName','description','initialQuantity'])OR i-ARRAY['itemId','displayName','description','initialQuantity']<>'{}'OR jsonb_typeof(i->'itemId')IS DISTINCT FROM 'string'OR i->>'itemId'!~'^de_item_[0-9a-hjkmnp-tv-z]{26}$'OR i->>'itemId'=ANY(ids)OR jsonb_typeof(i->'displayName')IS DISTINCT FROM 'string'OR char_length(i->>'displayName')NOT BETWEEN 1 AND 128 OR btrim(i->>'displayName')=''OR jsonb_typeof(i->'description')IS DISTINCT FROM 'string'OR char_length(i->>'description')>2000 OR jsonb_typeof(i->'initialQuantity')IS DISTINCT FROM 'number'OR i->>'initialQuantity'!~'^(0|[1-9][0-9]*)$'THEN RETURN false;END IF;
  IF(i->>'initialQuantity')::numeric NOT BETWEEN 0 AND 999 THEN RETURN false;END IF;ids=array_append(ids,i->>'itemId');
 END LOOP;
 FOR h IN SELECT x FROM jsonb_array_elements(g->'hotspots')x LOOP
  IF jsonb_typeof(h)IS DISTINCT FROM 'object'OR NOT(h?&ARRAY['hotspotId','sceneId','title','description','visible'])OR h-ARRAY['hotspotId','sceneId','title','description','visible']<>'{}'OR jsonb_typeof(h->'hotspotId')IS DISTINCT FROM 'string'OR h->>'hotspotId'!~'^de_item_[0-9a-hjkmnp-tv-z]{26}$'OR h->>'hotspotId'=ANY(ids)OR jsonb_typeof(h->'sceneId')IS DISTINCT FROM 'string'OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(b->'scenes')s WHERE s->'sceneId'=h->'sceneId')OR jsonb_typeof(h->'title')IS DISTINCT FROM 'string'OR char_length(h->>'title')NOT BETWEEN 1 AND 128 OR btrim(h->>'title')=''OR jsonb_typeof(h->'description')IS DISTINCT FROM 'string'OR char_length(h->>'description')>2000 OR jsonb_typeof(h->'visible')IS DISTINCT FROM 'boolean'THEN RETURN false;END IF;ids=array_append(ids,h->>'hotspotId');
 END LOOP;
 FOR r IN SELECT x FROM jsonb_array_elements(g->'relationshipRules')x LOOP
  IF jsonb_typeof(r)IS DISTINCT FROM 'object'OR NOT(r?&ARRAY['ruleId','trigger','objectId','characterId','metric','delta','minimum','maximum','initialValue'])OR r-ARRAY['ruleId','trigger','objectId','characterId','metric','delta','minimum','maximum','initialValue']<>'{}'OR jsonb_typeof(r->'ruleId')IS DISTINCT FROM 'string'OR r->>'ruleId'!~'^de_rule_[0-9a-hjkmnp-tv-z]{26}$'OR r->>'ruleId'=ANY(rule_ids)OR jsonb_typeof(r->'trigger')IS DISTINCT FROM 'string'OR r->>'trigger'NOT IN('choose','use_item','explore')OR jsonb_typeof(r->'objectId')IS DISTINCT FROM 'string'OR jsonb_typeof(r->'characterId')IS DISTINCT FROM 'string'OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(b->'characters')c WHERE c->'characterId'=r->'characterId')OR jsonb_typeof(r->'metric')IS DISTINCT FROM 'string'OR r->>'metric'NOT IN('trust','affinity','tension')OR jsonb_typeof(r->'delta')IS DISTINCT FROM 'number'OR r->>'delta'!~'^-?(0|[1-9][0-9]*)$'OR r->'minimum'IS DISTINCT FROM '0'::jsonb OR r->'maximum'IS DISTINCT FROM '100'::jsonb OR r->'initialValue'IS DISTINCT FROM '50'::jsonb THEN RETURN false;END IF;
  IF(r->>'delta')::numeric NOT BETWEEN -10 AND 10 THEN RETURN false;END IF;rule_ids=array_append(rule_ids,r->>'ruleId');
  IF r->>'trigger'='use_item'THEN IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(g->'items')i WHERE i->'itemId'=r->'objectId')THEN RETURN false;END IF;
  ELSIF r->>'trigger'='explore'THEN IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(g->'hotspots')h JOIN LATERAL jsonb_array_elements(b->'scenes')s ON s->'sceneId'=h->'sceneId'WHERE h->'hotspotId'=r->'objectId'AND s->'characterIds'@>jsonb_build_array(r->'characterId'))THEN RETURN false;END IF;
  ELSE IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(b->'scenes')s CROSS JOIN LATERAL jsonb_array_elements(coalesce(s->'authoredChoices','[]'))c CROSS JOIN LATERAL jsonb_array_elements(c->'options')o WHERE o->'optionId'=r->'objectId'AND s->'characterIds'@>jsonb_build_array(r->'characterId'))THEN RETURN false;END IF;
  END IF;
 END LOOP;RETURN true;
END $$;



CREATE FUNCTION dreamecho_content.private_story_projection_v5(b jsonb)RETURNS jsonb LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE p jsonb;
BEGIN
 IF dreamecho_content.world_gameplay_source_valid(b)IS NOT TRUE THEN RETURN NULL;END IF;p=dreamecho_content.private_story_projection_v5_base(b);IF p IS NULL THEN RETURN NULL;END IF;
 IF b->'worldAuthoring'?'gameplay'THEN p=jsonb_set(p,'{worldStory,gameplay}',b->'worldAuthoring'->'gameplay');END IF;RETURN p;
END $$;
REVOKE ALL ON FUNCTION dreamecho_content.world_gameplay_source_valid(jsonb),dreamecho_content.private_story_projection_v5_base(jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.world_gameplay_source_valid(jsonb),dreamecho_content.private_story_projection_v5_base(jsonb)TO dreamecho_core;

CREATE OR REPLACE FUNCTION dreamecho_content.private_playtest_etag(g dreamecho_content.private_playtest_grants,n bigint) RETURNS text LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT '"de-playtest-'||translate(rtrim(encode(sha256(convert_to(dreamecho_content.playtest_canonical_json(jsonb_build_object('kind','dreamecho.private_playtest.grant_etag.v1','grantRevision',n,'grant',jsonb_build_object('grantId',g.grant_id,'version',dreamecho_content.private_playtest_version_json(g),'viewerBindingHash',g.viewer_binding_hash,'createdAt',dreamecho_content.playtest_timestamp(g.created_at),'expiresAt',dreamecho_content.playtest_timestamp(g.expires_at),'limits',jsonb_build_object('grantDurationSeconds',600,'maxWorldInstances',1,'maxRootBranches',1,'maxAcceptedTurns',16,'maxProjectionBytes',CASE WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v5'THEN 262144 ELSE 65536 END,'maxActors',CASE WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v5'THEN 10 ELSE 2 END,'maxScenes',CASE WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v5'THEN 50 WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v4' THEN 2 ELSE 1 END)))),'UTF8')),'base64'),'='),'+/','-_')||'"'
$$;

CREATE OR REPLACE FUNCTION dreamecho_content.guard_private_playtest_grant() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE body jsonb; projected jsonb; expected jsonb; pairing jsonb; n integer; dep record;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Private playtest metadata is immutable' USING ERRCODE='23514'; END IF;
 IF TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'projection_json') IS DISTINCT FROM (to_jsonb(OLD)-'projection_json') OR OLD.projection_json IS NULL OR NEW.projection_json IS NOT NULL
   OR NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_revocations z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.grant_id=NEW.grant_id) THEN
   RAISE EXCEPTION 'Only a real terminal cause may NULL this exact grant copy' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 PERFORM dreamecho_identity.lock_playtest_read_scope(NEW.tenant_id,NEW.principal_id,NEW.region);
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF NOT dreamecho_content.private_playtest_witness_matches(NEW) OR NEW.created_at>clock_timestamp() OR NEW.created_at<clock_timestamp()-interval '5 seconds' OR NEW.expires_at<=clock_timestamp() THEN
  RAISE EXCEPTION 'Actual pair/witness or database lifetime mismatch' USING ERRCODE='23514',CONSTRAINT='private_playtest_unavailable'; END IF;
 SELECT b.definition_json::jsonb INTO body FROM dreamecho_content.private_definition_bodies b
 WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.content_hash=NEW.content_hash AND b.body_state='ACTIVE'
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions s WHERE s.tenant_id=b.tenant_id AND s.principal_id=b.principal_id AND s.region=b.region AND s.content_hash=b.content_hash)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions s WHERE s.tenant_id=b.tenant_id AND s.principal_id=b.principal_id AND s.region=b.region AND s.package_id=NEW.package_id AND s.revision=NEW.revision);
 IF dreamecho_content.generation_revision_erased_at(NEW.tenant_id,NEW.principal_id,NEW.region,'world_draft_revision',NEW.package_id,NEW.revision)IS NOT NULL OR dreamecho_content.world_source_revision_erased_at(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.package_id,NEW.revision)IS NOT NULL THEN RAISE EXCEPTION 'Unavailable logical world source' USING ERRCODE='23514',CONSTRAINT='private_playtest_unavailable';END IF;
 IF body?'worldAuthoring'AND NEW.compiler_policy<>'dreamecho.private_playtest.public_projection.v5'THEN RAISE EXCEPTION 'World authoring requires explicit V5 compiler' USING ERRCODE='23514';END IF;
 IF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v5' THEN
  expected=dreamecho_content.private_story_projection_v5(body);
  IF expected IS NULL OR NEW.projection_json IS NULL OR octet_length(NEW.projection_json)>262144 OR NEW.projection_json IS DISTINCT FROM dreamecho_content.playtest_canonical_json(expected) OR NEW.projection_hash IS DISTINCT FROM dreamecho_content.playtest_digest(expected)THEN RAISE EXCEPTION 'V5 requires exact saved source projection' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
  projected=NEW.projection_json::jsonb;
 ELSIF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v4' THEN
  IF body IS NULL OR NEW.projection_json IS NULL OR octet_length(NEW.projection_json)>65536 OR 'sha256:'||encode(sha256(convert_to(NEW.projection_json,'UTF8')),'hex')IS DISTINCT FROM NEW.projection_hash OR dreamecho_content.private_two_scene_valid(body)IS DISTINCT FROM true THEN RAISE EXCEPTION 'V4 requires exact saved two-public-scene source' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
  projected=NEW.projection_json::jsonb;expected=dreamecho_content.private_two_scene_projection(body);
  IF NEW.projection_json IS DISTINCT FROM dreamecho_content.playtest_canonical_json(projected) THEN RAISE EXCEPTION 'V4 canonical bytes required' USING ERRCODE='23514';END IF;
 ELSE
 IF body IS NULL OR NEW.projection_json IS NULL OR 'sha256:'||encode(sha256(convert_to(NEW.projection_json,'UTF8')),'hex')<>NEW.projection_hash
 OR jsonb_array_length(body->'characters')<>2 OR jsonb_array_length(body->'scenes')<>1
 OR jsonb_array_length(body->'scenes'->0->'characterIds')<>2
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'characters') c WHERE c ? 'casting' OR c ? 'avatarAsset' OR jsonb_array_length(c->'initialKnowledgeSources')<>0)
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'scenes') s WHERE s ? 'background' OR jsonb_array_length(coalesce(s->'decisionPoints','[]'::jsonb))<>0) THEN
  RAISE EXCEPTION 'Unsupported or unavailable exact public projection' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
  projected=NEW.projection_json::jsonb;
 -- V1/V2/V3 must never silently discard recognized V4 source gameplay.
 -- Omission and explicit [] remain compatible; JSON null/scalar/object cannot
 -- exploit SQL's three-valued logic or jsonb text coercion as an empty rule.
 IF body?'entrySceneId' OR EXISTS(
  SELECT 1 FROM jsonb_array_elements(body->'scenes') legacy_scene
  WHERE legacy_scene?'authoredSceneTransitions' AND
   CASE WHEN jsonb_typeof(legacy_scene->'authoredSceneTransitions')='array'
    THEN jsonb_array_length(legacy_scene->'authoredSceneTransitions')<>0
    ELSE true END
 ) THEN RAISE EXCEPTION 'Scene transitions require explicit V4 policy' USING ERRCODE='23514';END IF;
 IF NEW.compiler_policy<>'dreamecho.private_playtest.public_projection.v3' AND body->'scenes'->0?'authoredChoiceConsequences' AND (jsonb_typeof(body->'scenes'->0->'authoredChoiceConsequences') IS DISTINCT FROM 'array' OR jsonb_array_length(body->'scenes'->0->'authoredChoiceConsequences')<>0) THEN RAISE EXCEPTION 'Public consequences require explicit V3 policy' USING ERRCODE='23514';END IF;
 IF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v1' THEN
  IF body->'scenes'->0 ? 'authoredChoices' AND (jsonb_typeof(body->'scenes'->0->'authoredChoices') IS DISTINCT FROM 'array' OR jsonb_array_length(body->'scenes'->0->'authoredChoices')<>0) THEN
   RAISE EXCEPTION 'V1 cannot activate authored choices' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
 SELECT jsonb_build_object('schemaVersion','1','compilerPolicy',NEW.compiler_policy,'title',body->'title','synopsis',body->'synopsis',
 'scene',jsonb_build_object('sceneId',body->'scenes'->0->'sceneId','title',body->'scenes'->0->'title'),
 'characters',(SELECT jsonb_agg(jsonb_build_object('characterId',c->'characterId','displayName',c->'displayName','publicDescription',c->'publicDescription') ORDER BY c->>'characterId') FROM jsonb_array_elements(body->'characters') c),
 'compatibilityRequirements',jsonb_build_object('minReaderProtocol','1','presentationSchemaVersion','1','requiredCueKinds',jsonb_build_array('scene','dialogue','expression','gesture'),'decisionSemantics','core_validated_idempotent_v1','approvedFallbackSemanticIdentity',body->'compatibilityRequirements'->'approvedFallbackSemanticIdentity')) INTO expected;
 ELSIF NEW.compiler_policy IN('dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3') THEN
  IF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v3' AND dreamecho_content.private_public_consequence_valid(body->'scenes'->0) IS DISTINCT FROM true THEN RAISE EXCEPTION 'V3 requires one exact public consequence' USING ERRCODE='23514';END IF;
  IF NEW.projection_json IS DISTINCT FROM dreamecho_content.playtest_canonical_json(projected)
   OR jsonb_typeof(body->'schemaVersion') IS DISTINCT FROM 'string' OR body->>'schemaVersion' IS DISTINCT FROM '1'
   OR dreamecho_content.private_choice_template_valid(body->'scenes'->0->'authoredChoices') IS DISTINCT FROM true
   OR dreamecho_content.private_choice_source_requirements_valid(body->'compatibilityRequirements') IS DISTINCT FROM true
   OR (SELECT count(DISTINCT c->>'characterId') FROM jsonb_array_elements(body->'characters')c)<>2
   OR (SELECT jsonb_agg(c->'characterId' ORDER BY c->>'characterId') FROM jsonb_array_elements(body->'characters')c) IS DISTINCT FROM (SELECT jsonb_agg(c ORDER BY c#>>'{}') FROM jsonb_array_elements(body->'scenes'->0->'characterIds')c)
  THEN RAISE EXCEPTION 'V2 requires one closed real authored choice and exact public roster' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
  SELECT jsonb_build_object('schemaVersion',CASE WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN '3' ELSE '2' END,'compilerPolicy',NEW.compiler_policy,'title',body->'title','synopsis',body->'synopsis',
   'scene',jsonb_build_object('sceneId',body->'scenes'->0->'sceneId','title',body->'scenes'->0->'title','authoredChoices',body->'scenes'->0->'authoredChoices')||CASE WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN jsonb_build_object('authoredChoiceConsequences',body->'scenes'->0->'authoredChoiceConsequences') ELSE '{}'::jsonb END,
   'characters',(SELECT jsonb_agg(jsonb_build_object('characterId',c->'characterId','displayName',c->'displayName','publicDescription',c->'publicDescription')ORDER BY c->>'characterId')FROM jsonb_array_elements(body->'characters')c),
   'compatibilityRequirements',jsonb_build_object('minReaderProtocol','1','presentationSchemaVersion','1','requiredCueKinds',jsonb_build_array('scene','dialogue','expression','gesture','interaction'),'decisionSemantics','core_validated_idempotent_v1','approvedFallbackSemanticIdentity',body->'compatibilityRequirements'->'approvedFallbackSemanticIdentity'))INTO expected;
 ELSE RAISE EXCEPTION 'Unsupported private compiler policy' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
 END IF;
 IF projected IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Projection is not the exact public source fields' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 IF NEW.cast_hash<>dreamecho_content.playtest_digest(projected->'characters') OR NEW.capability_hash<>dreamecho_content.playtest_digest(projected->'compatibilityRequirements')
 OR NEW.content_version<>dreamecho_content.playtest_digest((dreamecho_content.private_playtest_version_json(NEW)-'contentVersion')||jsonb_build_object('kind','dreamecho.private_playtest.content_version.v1','contentOwner',jsonb_build_object('tenantId',NEW.tenant_id,'principalId',NEW.principal_id,'region',NEW.region))) THEN
  RAISE EXCEPTION 'Exact public version seals mismatch' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 pairing=jsonb_build_object('kind','dreamecho.private_playtest.pairing_binding.v1','tenantId',NEW.tenant_id,'region',NEW.region,'issuerPrincipalId',NEW.principal_id,'viewerPrincipalId',NEW.viewer_principal_id,'pairingConfigurationHash',NEW.pairing_configuration_hash,'coreLogin',NEW.core_login,'issuerMembershipId',NEW.issuer_membership_id,'viewerMembershipId',NEW.viewer_membership_id);
 IF NEW.viewer_binding_hash<>dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.private_playtest.viewer_binding.v1','pairing',pairing,'issuerControlRevision',NEW.issuer_control_revision,'viewerControlRevision',NEW.viewer_control_revision,'issuerSessionEpoch',NEW.issuer_session_epoch,'viewerSessionEpoch',NEW.viewer_session_epoch,'issuerAuthorizationVersion',NEW.issuer_authorization_version,'viewerAuthorizationVersion',NEW.viewer_authorization_version,'issuerAuthorityGeneration',NEW.issuer_authority_generation,'viewerAuthorityGeneration',NEW.viewer_authority_generation)) OR NEW.grant_etag<>dreamecho_content.private_playtest_etag(NEW,1) THEN
  RAISE EXCEPTION 'Exact private viewer/grant seals mismatch' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 expected=jsonb_build_object('GrantID',NEW.grant_id,'ViewerBindingHash',NEW.viewer_binding_hash,'CreatedAt',dreamecho_content.playtest_timestamp(NEW.created_at),'ExpiresAt',dreamecho_content.playtest_timestamp(NEW.expires_at),
 'Version',jsonb_build_object('WorldVersionID',NEW.world_version_id,'ContentRevision',jsonb_build_object('PackageID',NEW.package_id,'DraftID',NEW.draft_id,'Revision',NEW.revision,'ContentHash',NEW.content_hash,'ETag',NEW.source_etag,'Locale',NEW.locale),'CompilerPolicy',NEW.compiler_policy,'ProjectionHash',NEW.projection_hash,'CastHash',NEW.cast_hash,'CapabilityHash',NEW.capability_hash,'ContentVersion',NEW.content_version),
 'Limits',jsonb_build_object('GrantDurationSeconds',600,'MaxWorldInstances',1,'MaxRootBranches',1,'MaxAcceptedTurns',16,'MaxProjectionBytes',CASE WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v5'THEN 262144 ELSE 65536 END,'MaxActors',CASE WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v5'THEN 10 ELSE 2 END,'MaxScenes',CASE WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v5'THEN 50 WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v4' THEN 2 ELSE 1 END));
 IF NEW.grant_metadata IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Grant metadata differs from exact authoritative columns' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 -- Include the logical world root in the imported ancestor budget.
 SELECT count(*) INTO n FROM (SELECT DISTINCT character_asset_id,character_revision,character_content_hash FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision LIMIT 17) q;
 IF n+1>16 THEN RAISE EXCEPTION 'Complete ancestor budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_budget'; END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('CharacterAssetID',d.character_asset_id,'Revision',d.character_revision,'ContentHash',d.character_content_hash) ORDER BY d.character_asset_id,d.character_revision),'[]'::jsonb) INTO NEW.character_ancestors FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision;
 SELECT count(*) INTO n FROM (SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND g.package_id=NEW.package_id AND g.revision=NEW.revision AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id) LIMIT 9) q;
 IF n>=8 THEN RAISE EXCEPTION 'Revision grant budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_budget'; END IF;
 SELECT count(*) INTO n FROM (SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND g.content_hash=NEW.content_hash AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id) LIMIT 33) q;
 IF n>=32 THEN RAISE EXCEPTION 'World owner/body grant budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_budget'; END IF;
 FOR dep IN SELECT DISTINCT character_content_hash FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision LOOP
  IF EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.content_hash=dep.character_content_hash) THEN RAISE EXCEPTION 'Suppressed complete ancestor' USING ERRCODE='23514',CONSTRAINT='private_playtest_unavailable'; END IF;
  SELECT count(*) INTO n FROM (SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id) AND EXISTS(SELECT 1 FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=g.tenant_id AND d.principal_id=g.principal_id AND d.region=g.region AND d.package_id=g.package_id AND d.revision=g.revision AND d.character_content_hash=dep.character_content_hash) LIMIT 33) q;
  IF n>=32 THEN RAISE EXCEPTION 'Character owner/body grant budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_budget'; END IF;
 END LOOP;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_world.private_choice_caps_valid(c jsonb)RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
BEGIN
 IF jsonb_typeof(c) IS DISTINCT FROM 'object' OR NOT(c?&ARRAY['protocolVersion','clientKind','appVersion','presentationSchemaVersions','renderers','audio','inputModes','maxAssetBytes','reducedMotion','locale','supportedCueKinds','supportedDecisionSemantics','supportedFallbackSemanticIdentities','supportedPrivatePlaytestPolicies'])
  OR c-ARRAY['protocolVersion','clientKind','appVersion','presentationSchemaVersions','renderers','audio','inputModes','maxAssetBytes','reducedMotion','locale','supportedCueKinds','supportedDecisionSemantics','supportedFallbackSemanticIdentities','supportedPrivatePlaytestPolicies']<>'{}'::jsonb THEN RETURN false;END IF;
 IF jsonb_typeof(c->'protocolVersion') IS DISTINCT FROM 'string' OR c->>'protocolVersion' IS DISTINCT FROM '1' OR c->>'clientKind'NOT IN('web','native') OR jsonb_typeof(c->'clientKind') IS DISTINCT FROM 'string'
  OR jsonb_typeof(c->'appVersion') IS DISTINCT FROM 'string' OR char_length(c->>'appVersion')NOT BETWEEN 1 AND 64
  OR c->>'audio'NOT IN('none','playback','playback_lipsync') OR jsonb_typeof(c->'audio') IS DISTINCT FROM 'string'
  OR jsonb_typeof(c->'maxAssetBytes') IS DISTINCT FROM 'number' OR c->>'maxAssetBytes'!~'^(0|[1-9][0-9]*)$' OR(c->>'maxAssetBytes')::numeric>9007199254740991
  OR jsonb_typeof(c->'reducedMotion') IS DISTINCT FROM 'boolean' OR jsonb_typeof(c->'locale') IS DISTINCT FROM 'string' OR char_length(c->>'locale')>35 OR c->>'locale'!~'^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$' THEN RETURN false;END IF;
 IF NOT dreamecho_content.private_choice_array_valid(c->'presentationSchemaVersions',1,1,ARRAY['1'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'renderers',1,4,ARRAY['static_2d','live2d','lightweight_2d'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'inputModes',1,4,ARRAY['text','choice','touch','voice'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedCueKinds',1,11,ARRAY['scene','background','dialogue','expression','gesture','voice','sound','transition','camera','interaction','checkpoint'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedDecisionSemantics',1,1,ARRAY['core_validated_idempotent_v1'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedPrivatePlaytestPolicies',1,5,ARRAY['dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4','dreamecho.private_playtest.public_projection.v5']) THEN RETURN false;END IF;
 IF jsonb_typeof(c->'supportedFallbackSemanticIdentities') IS DISTINCT FROM 'array' OR jsonb_array_length(c->'supportedFallbackSemanticIdentities')NOT BETWEEN 1 AND 16
  OR EXISTS(SELECT 1 FROM jsonb_array_elements(c->'supportedFallbackSemanticIdentities')x WHERE jsonb_typeof(x) IS DISTINCT FROM 'string' OR x#>>'{}'!~'^sha256:[a-f0-9]{64}$') THEN RETURN false;END IF;
 RETURN c->'inputModes'@>'["choice"]'::jsonb AND c->'supportedCueKinds'@>'["interaction"]'::jsonb
  AND c->'supportedFallbackSemanticIdentities'@>'["sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb"]'::jsonb
  AND(c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v2"]'::jsonb OR c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v3"]'::jsonb OR c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v4"]'::jsonb OR c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v5"]'::jsonb)
  AND(SELECT count(DISTINCT x)FROM jsonb_array_elements(c->'supportedPrivatePlaytestPolicies')x)=jsonb_array_length(c->'supportedPrivatePlaytestPolicies');
END $$;

CREATE FUNCTION dreamecho_world.private_story_caps_valid(c jsonb)RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
BEGIN
 IF jsonb_typeof(c) IS DISTINCT FROM 'object' OR NOT(c?&ARRAY['protocolVersion','clientKind','appVersion','presentationSchemaVersions','renderers','audio','inputModes','maxAssetBytes','reducedMotion','locale','supportedCueKinds','supportedDecisionSemantics','supportedFallbackSemanticIdentities','supportedPrivatePlaytestPolicies'])
  OR c-ARRAY['protocolVersion','clientKind','appVersion','presentationSchemaVersions','renderers','audio','inputModes','maxAssetBytes','reducedMotion','locale','supportedCueKinds','supportedDecisionSemantics','supportedFallbackSemanticIdentities','supportedPrivatePlaytestPolicies']<>'{}'::jsonb THEN RETURN false;END IF;
 IF jsonb_typeof(c->'protocolVersion') IS DISTINCT FROM 'string' OR c->>'protocolVersion' IS DISTINCT FROM '1' OR c->>'clientKind'NOT IN('web','native') OR jsonb_typeof(c->'clientKind') IS DISTINCT FROM 'string'
  OR jsonb_typeof(c->'appVersion') IS DISTINCT FROM 'string' OR char_length(c->>'appVersion')NOT BETWEEN 1 AND 64
  OR c->>'audio'NOT IN('none','playback','playback_lipsync') OR jsonb_typeof(c->'audio') IS DISTINCT FROM 'string'
  OR jsonb_typeof(c->'maxAssetBytes') IS DISTINCT FROM 'number' OR c->>'maxAssetBytes'!~'^(0|[1-9][0-9]*)$' OR(c->>'maxAssetBytes')::numeric>9007199254740991
  OR jsonb_typeof(c->'reducedMotion') IS DISTINCT FROM 'boolean' OR jsonb_typeof(c->'locale') IS DISTINCT FROM 'string' OR char_length(c->>'locale')>35 OR c->>'locale'!~'^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$' THEN RETURN false;END IF;
 IF NOT dreamecho_content.private_choice_array_valid(c->'presentationSchemaVersions',1,1,ARRAY['1'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'renderers',1,4,ARRAY['static_2d','live2d','lightweight_2d'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'inputModes',1,4,ARRAY['text','choice','touch','voice'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedCueKinds',1,11,ARRAY['scene','background','dialogue','expression','gesture','voice','sound','transition','camera','interaction','checkpoint'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedDecisionSemantics',1,1,ARRAY['core_validated_idempotent_v1'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedPrivatePlaytestPolicies',1,5,ARRAY['dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4','dreamecho.private_playtest.public_projection.v5']) THEN RETURN false;END IF;
 IF jsonb_typeof(c->'supportedFallbackSemanticIdentities') IS DISTINCT FROM 'array' OR jsonb_array_length(c->'supportedFallbackSemanticIdentities')NOT BETWEEN 1 AND 16
  OR EXISTS(SELECT 1 FROM jsonb_array_elements(c->'supportedFallbackSemanticIdentities')x WHERE jsonb_typeof(x) IS DISTINCT FROM 'string' OR x#>>'{}'!~'^sha256:[a-f0-9]{64}$') THEN RETURN false;END IF;
 RETURN c->'supportedCueKinds'@>'["scene","dialogue","expression","gesture"]'::jsonb AND c->'supportedFallbackSemanticIdentities'@>'["sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb"]'::jsonb AND c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v5"]'::jsonb AND(SELECT count(DISTINCT x)FROM jsonb_array_elements(c->'supportedPrivatePlaytestPolicies')x)=jsonb_array_length(c->'supportedPrivatePlaytestPolicies');
END $$;

CREATE OR REPLACE FUNCTION dreamecho_world.close_private_playtest_choice()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE b dreamecho_world.instance_entry_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;r dreamecho_world.creation_receipts%ROWTYPE;
 c jsonb;p jsonb;ch jsonb;cb dreamecho_world.private_playtest_choice_bindings%ROWTYPE;n integer;req jsonb;actual_options jsonb;expected_options jsonb;
BEGIN
 SELECT * INTO b FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO r FROM dreamecho_world.creation_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO cb FROM dreamecho_world.private_playtest_choice_bindings WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 IF b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5'THEN PERFORM dreamecho_world.assert_story_state_v5(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,true);RETURN NEW;END IF;
 IF b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v4' THEN PERFORM dreamecho_world.assert_two_scene_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,true);RETURN NEW;END IF;
 IF b.entry_kind IS DISTINCT FROM 'private_playtest' THEN
  IF cb.decision_id IS NOT NULL OR r.client_capabilities_json IS NOT NULL THEN RAISE EXCEPTION 'Choice requires actual private V2 entry' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=b.tenant_id AND principal_id=b.grant_author_principal_id AND region=b.region AND grant_id=b.grant_id;
 IF g.compiler_policy='dreamecho.private_playtest.public_projection.v1' THEN
  IF cb.decision_id IS NOT NULL OR r.client_capabilities_json IS NOT NULL THEN RAISE EXCEPTION 'V1 cannot acquire V2 choice metadata' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 IF g.compiler_policy NOT IN('dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3') OR r.operation_type IS DISTINCT FROM 'playtest.world.create' OR r.client_capabilities_json IS NULL OR NOT dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id) THEN RAISE EXCEPTION 'Actual active V2 grant and captured capabilities required' USING ERRCODE='23514';END IF;
 c=convert_from(r.client_capabilities_json,'UTF8')::jsonb;
 IF NOT(c->'supportedPrivatePlaytestPolicies'@>jsonb_build_array(g.compiler_policy)) OR dreamecho_world.private_choice_caps_valid(c) IS DISTINCT FROM true OR convert_from(r.client_capabilities_json,'UTF8')<>dreamecho_world.entry_canonical_json(c) OR c->>'locale'IS DISTINCT FROM r.locale THEN RAISE EXCEPTION 'Exact captured V2 capabilities required' USING ERRCODE='23514';END IF;
 req=jsonb_build_object('kind','dreamecho.private_playtest.world.create.v1','targetId',r.target_grant_id,'request',jsonb_build_object('locale',r.locale,'clientCapabilities',c));
 IF r.request_fingerprint<>'sha256:'||encode(sha256(convert_to(dreamecho_world.entry_canonical_json(req),'UTF8')),'hex') THEN RAISE EXCEPTION 'Captured capabilities differ from original request fingerprint' USING ERRCODE='23514';END IF;
 SELECT body::jsonb INTO p FROM dreamecho_memory.source_bodies WHERE tenant_id=b.tenant_id AND principal_id=b.principal_id AND region=b.region AND instance_id=b.instance_id AND branch_id=b.branch_id AND source_id=b.ingress_source_id AND source_revision=1;
 IF p IS NULL OR jsonb_typeof(p->'schemaVersion') IS DISTINCT FROM 'string' OR p->>'schemaVersion'IS DISTINCT FROM (CASE WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN '3' ELSE '2' END) OR p->>'compilerPolicy'IS DISTINCT FROM g.compiler_policy OR dreamecho_content.private_choice_template_valid(p->'scene'->'authoredChoices') IS DISTINCT FROM true THEN RAISE EXCEPTION 'Actual governed V2 source template required' USING ERRCODE='23514';END IF;
 ch=p->'scene'->'authoredChoices'->0;
 IF cb.decision_id IS NULL OR cb.decision_id IS DISTINCT FROM ch->>'decisionPointId' OR cb.scene_id IS DISTINCT FROM p->'scene'->>'sceneId'
  OR NOT EXISTS(SELECT 1 FROM dreamecho_world.branches x WHERE x.tenant_id=b.tenant_id AND x.principal_id=b.principal_id AND x.region=b.region AND x.instance_id=b.instance_id AND x.branch_id=b.branch_id AND x.revision=0 AND x.active_turn_id IS NULL)
 THEN RAISE EXCEPTION 'V2 choice must initialize once in its original scene/world creation' USING ERRCODE='23514';END IF;
 SELECT count(*)INTO n FROM dreamecho_world.runtime_decisions WHERE tenant_id=b.tenant_id AND principal_id=b.principal_id AND region=b.region AND instance_id=b.instance_id AND branch_id=b.branch_id;
 IF n<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions d WHERE d.tenant_id=b.tenant_id AND d.principal_id=b.principal_id AND d.region=b.region AND d.instance_id=b.instance_id AND d.branch_id=b.branch_id AND d.decision_id=cb.decision_id AND NOT d.resolved)THEN RAISE EXCEPTION 'V2 creation needs exactly one unresolved decision' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(jsonb_build_object('optionId',o.option_id,'available',o.available,'requiredItemId',o.required_item_id,'decisionId',o.decision_id)ORDER BY o.option_id)INTO actual_options FROM dreamecho_world.runtime_options o WHERE o.tenant_id=b.tenant_id AND o.principal_id=b.principal_id AND o.region=b.region AND o.instance_id=b.instance_id AND o.branch_id=b.branch_id;
 SELECT jsonb_agg(jsonb_build_object('optionId',o->>'optionId','available',true,'requiredItemId',NULL,'decisionId',cb.decision_id)ORDER BY o->>'optionId')INTO expected_options FROM jsonb_array_elements(ch->'options')o;
 IF actual_options IS DISTINCT FROM expected_options THEN RAISE EXCEPTION 'V2 options must close exact source IDs with no conditions' USING ERRCODE='23514';END IF;
 IF g.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN PERFORM dreamecho_world.assert_public_choice_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,true);END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.assert_story_metrics_v5(t text,pid text,rg text,inst text,br text,p jsonb)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE actual jsonb;expected jsonb;pair record;wanted bigint;prior bigint;metric_rev bigint;last_event text;actual_metric dreamecho_world.runtime_relationship_metrics%ROWTYPE;call record;n integer;expected_count integer:=0;game jsonb:=coalesce(p->'worldStory'->'gameplay','{"items":[],"hotspots":[],"relationshipRules":[]}');
BEGIN
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',r.rule_id,'ordinal',r.rule_ordinal,'trigger',r.trigger_kind,'option',r.trigger_option_id,'item',r.trigger_item_id,'hotspot',r.trigger_hotspot_id,'character',r.character_id,'metric',r.metric,'delta',r.delta,'minimum',r.minimum,'maximum',r.maximum)ORDER BY r.rule_ordinal),'[]')INTO actual FROM dreamecho_world.runtime_rules r WHERE r.tenant_id=t AND r.principal_id=pid AND r.region=rg AND r.instance_id=inst AND r.branch_id=br;
 WITH source_consequences AS(SELECT consequence,effect,row_number()OVER(ORDER BY scene_ord,effect_ord)-1 ordinal FROM jsonb_array_elements(p->'scenes')WITH ORDINALITY q(scene,scene_ord)CROSS JOIN LATERAL jsonb_array_elements(scene->'authoredChoiceConsequences')consequence CROSS JOIN LATERAL jsonb_array_elements(consequence->'optionEffects')WITH ORDINALITY z(effect,effect_ord)),source_rules AS(
 SELECT jsonb_build_object('id',dreamecho_world.public_choice_rule_id(dreamecho_content.playtest_digest(p),effect->>'optionId'),'ordinal',ordinal,'trigger','chose','option',effect->>'optionId','item',NULL,'hotspot',NULL,'character',consequence->>'characterId','metric','trust','delta',(effect->>'delta')::bigint,'minimum',0,'maximum',100)rule,ordinal FROM source_consequences
 UNION ALL
 SELECT jsonb_build_object('id',r->'ruleId','ordinal',(SELECT count(*)FROM source_consequences)+ord-1,'trigger',CASE r->>'trigger'WHEN 'choose'THEN 'chose'WHEN 'use_item'THEN 'used_item'ELSE 'observed'END,'option',CASE WHEN r->>'trigger'='choose'THEN r->'objectId'ELSE 'null'::jsonb END,'item',CASE WHEN r->>'trigger'='use_item'THEN r->'objectId'ELSE 'null'::jsonb END,'hotspot',CASE WHEN r->>'trigger'='explore'THEN r->'objectId'ELSE 'null'::jsonb END,'character',r->'characterId','metric',r->'metric','delta',r->'delta','minimum',r->'minimum','maximum',r->'maximum'),(SELECT count(*)FROM source_consequences)+ord-1 FROM jsonb_array_elements(game->'relationshipRules')WITH ORDINALITY q(r,ord))SELECT coalesce(jsonb_agg(rule ORDER BY ordinal),'[]')INTO expected FROM source_rules;
 IF actual IS DISTINCT FROM expected OR jsonb_array_length(expected)>128 THEN RAISE EXCEPTION 'Only exact frozen source rules/order are permitted' USING ERRCODE='23514';END IF;
 SELECT count(*)INTO n FROM dreamecho_world.runtime_relationship_metrics x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;IF n<>(SELECT count(*)FROM(SELECT DISTINCT character_id,metric FROM dreamecho_world.runtime_rules x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br)q)THEN RAISE EXCEPTION 'Only declared measures may initialize' USING ERRCODE='23514';END IF;
 FOR pair IN SELECT DISTINCT character_id,metric FROM dreamecho_world.runtime_rules x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br LOOP
  wanted=50;metric_rev=0;last_event=NULL;
  FOR call IN SELECT e.*,r.rule_id,r.delta FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)JOIN dreamecho_world.runtime_rules r ON r.tenant_id=a.tenant_id AND r.principal_id=a.principal_id AND r.region=a.region AND r.instance_id=a.instance_id AND r.branch_id=a.branch_id AND r.trigger_kind=a.action_kind AND coalesce(r.trigger_option_id,r.trigger_item_id,r.trigger_hotspot_id)=a.object_id AND r.character_id=pair.character_id AND r.metric=pair.metric AND(a.action_kind<>'used_item'OR a.character_id=r.character_id)WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br ORDER BY e.world_revision,r.rule_ordinal LOOP
   prior=wanted;wanted=greatest(0,least(100,wanted+call.delta));IF wanted<>prior THEN metric_rev=metric_rev+1;last_event=call.event_id;expected_count=expected_count+1;
    IF NOT EXISTS(SELECT 1 FROM dreamecho_world.relationship_effects x JOIN dreamecho_interaction.commit_receipts cr ON cr.tenant_id=x.tenant_id AND cr.principal_id=x.principal_id AND cr.region=x.region AND cr.instance_id=x.instance_id AND cr.branch_id=x.branch_id AND cr.turn_id=call.turn_id AND cr.run_id=call.run_id WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.event_id=call.event_id AND x.rule_id=call.rule_id AND x.character_id=pair.character_id AND x.metric=pair.metric AND x.before_value=prior AND x.after_value=wanted AND x.delta=wanted-prior AND x.metric_revision=metric_rev AND cr.world_revision_after=call.world_revision AND(x.xmin<>pg_current_xact_id()::text::xid OR cr.xmin=pg_current_xact_id()::text::xid))THEN RAISE EXCEPTION 'Declared effect needs its exact action and committed receipt' USING ERRCODE='23514';END IF;
   END IF;
  END LOOP;
  SELECT *INTO STRICT actual_metric FROM dreamecho_world.runtime_relationship_metrics x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.character_id=pair.character_id AND x.metric=pair.metric;
  IF actual_metric.value IS DISTINCT FROM wanted OR actual_metric.revision IS DISTINCT FROM metric_rev OR actual_metric.rule_event_id IS DISTINCT FROM last_event THEN RAISE EXCEPTION 'Measure must follow the exact registered action sequence' USING ERRCODE='23514';END IF;
 END LOOP;
 SELECT count(*)INTO n FROM dreamecho_world.relationship_effects x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;IF n<>expected_count THEN RAISE EXCEPTION 'Unexpected relationship effect' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',x.item_id,'quantity',x.quantity)ORDER BY x.item_id),'[]')INTO actual FROM dreamecho_world.runtime_inventory x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',i->'itemId','quantity',(i->>'initialQuantity')::bigint-(SELECT count(*)FROM dreamecho_world.event_actions a WHERE a.tenant_id=t AND a.principal_id=pid AND a.region=rg AND a.instance_id=inst AND a.branch_id=br AND a.action_kind='used_item'AND a.object_id=i->>'itemId'))ORDER BY i->>'itemId'),'[]')INTO expected FROM jsonb_array_elements(game->'items')i;IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Inventory follows only actual one-unit uses of declared items' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',x.hotspot_id,'sceneId',x.scene_id,'visible',x.visible)ORDER BY x.hotspot_id),'[]')INTO actual FROM dreamecho_world.runtime_hotspots x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',h->'hotspotId','sceneId',h->'sceneId','visible',h->'visible')ORDER BY h->>'hotspotId'),'[]')INTO expected FROM jsonb_array_elements(game->'hotspots')h;IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Hotspots must match the declared scene and visibility' USING ERRCODE='23514';END IF;
END $$;
REVOKE ALL ON FUNCTION dreamecho_world.assert_story_metrics_v5(text,text,text,text,text,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_world.assert_story_metrics_v5(text,text,text,text,text,jsonb)TO dreamecho_core;

CREATE TABLE dreamecho_world.story_scene_catalog(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 scene_id dreamecho_identity.opaque_id NOT NULL CHECK(scene_id~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$'),scene_ordinal integer NOT NULL CHECK(scene_ordinal BETWEEN 0 AND 49),character_ids text[]NOT NULL CHECK(cardinality(character_ids)BETWEEN 1 AND 32),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,scene_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,scene_ordinal),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.instance_entry_bindings(tenant_id,principal_id,region,instance_id,branch_id)DEFERRABLE INITIALLY DEFERRED);
CREATE TABLE dreamecho_world.story_decision_scenes(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 decision_id dreamecho_identity.opaque_id NOT NULL,scene_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,decision_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,scene_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,scene_id)REFERENCES dreamecho_world.story_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,decision_id)REFERENCES dreamecho_world.runtime_decisions(tenant_id,principal_id,region,instance_id,branch_id,decision_id));
CREATE TABLE dreamecho_world.story_transition_rules(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 decision_id dreamecho_identity.opaque_id NOT NULL,option_id dreamecho_identity.opaque_id NOT NULL,from_scene_id dreamecho_identity.opaque_id NOT NULL,to_scene_id dreamecho_identity.opaque_id NOT NULL,rule_ordinal integer NOT NULL CHECK(rule_ordinal BETWEEN 0 AND 199),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,option_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,rule_ordinal),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,decision_id,option_id,from_scene_id,to_scene_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,decision_id)REFERENCES dreamecho_world.story_decision_scenes(tenant_id,principal_id,region,instance_id,branch_id,decision_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,option_id)REFERENCES dreamecho_world.runtime_options(tenant_id,principal_id,region,instance_id,branch_id,option_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,from_scene_id)REFERENCES dreamecho_world.story_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,to_scene_id)REFERENCES dreamecho_world.story_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id));
CREATE TABLE dreamecho_world.story_scene_transitions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 event_id dreamecho_identity.opaque_id NOT NULL,decision_id dreamecho_identity.opaque_id NOT NULL,option_id dreamecho_identity.opaque_id NOT NULL,from_scene_id dreamecho_identity.opaque_id NOT NULL,to_scene_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,event_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,decision_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,event_id)REFERENCES dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,decision_id,option_id,from_scene_id,to_scene_id)REFERENCES dreamecho_world.story_transition_rules(tenant_id,principal_id,region,instance_id,branch_id,decision_id,option_id,from_scene_id,to_scene_id));
DO $story_rls$DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['story_scene_catalog','story_decision_scenes','story_transition_rules','story_scene_transitions']LOOP
  EXECUTE format('ALTER TABLE dreamecho_world.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_world.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY core_story_scope ON dreamecho_world.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_world.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_world.%I TO dreamecho_core',n);
  EXECUTE format('CREATE TRIGGER immutable_story_row BEFORE UPDATE OR DELETE ON dreamecho_world.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;
END $story_rls$;

CREATE FUNCTION dreamecho_world.assert_story_state_v5(t text,pid text,rg text,inst text,br text,initial boolean)RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE b dreamecho_world.instance_entry_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;r dreamecho_world.creation_receipts%ROWTYPE;p jsonb;c jsonb;actual jsonb;expected jsonb;s jsonb;decl jsonb;opt jsonb;d record;ev record;tr record;rev bigint;current_scene text;display_scene text;wanted_scene text;wanted_display text;n integer;creation_xid xid;
BEGIN
 IF dreamecho_operations.context_matches(t,pid,rg)IS NOT TRUE OR dreamecho_operations.object_matches(inst,br)IS NOT TRUE THEN RAISE EXCEPTION 'Actual story owner and object scope required' USING ERRCODE='42501';END IF;
 SELECT *INTO b FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=t AND principal_id=pid AND region=rg AND instance_id=inst AND branch_id=br;
 IF b.instance_id IS NULL THEN IF EXISTS(SELECT 1 FROM dreamecho_world.story_scene_catalog x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br)THEN RAISE EXCEPTION 'Story closure requires actual entry' USING ERRCODE='23514';END IF;RETURN;END IF;
 IF b.origin_json#>>'{version,compilerPolicy}'IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v5'THEN RETURN;END IF;
 SELECT *INTO STRICT g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=t AND principal_id=b.grant_author_principal_id AND region=rg AND grant_id=b.grant_id;
 IF g.projection_json IS NULL OR g.compiler_policy<>'dreamecho.private_playtest.public_projection.v5'OR NOT dreamecho_content.private_playtest_active(t,g.principal_id,rg,g.grant_id,pid)THEN RAISE EXCEPTION 'Actual current V5 source required' USING ERRCODE='42501';END IF;p=g.projection_json::jsonb;
 SELECT *INTO STRICT r FROM dreamecho_world.creation_receipts WHERE tenant_id=t AND principal_id=pid AND region=rg AND instance_id=inst AND branch_id=br;
 SELECT x.scene_id,x.last_presentation_scene_id,y.revision INTO STRICT current_scene,display_scene,rev FROM dreamecho_world.runtime_scenes x JOIN dreamecho_world.branches y USING(tenant_id,principal_id,region,instance_id,branch_id)WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT x.xmin INTO creation_xid FROM dreamecho_world.creation_receipts x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 IF initial THEN
  IF rev<>0 OR creation_xid<>pg_current_xact_id()::text::xid OR r.operation_type<>'playtest.world.create'OR r.target_grant_id<>g.grant_id OR r.client_capabilities_json IS NULL THEN RAISE EXCEPTION 'V5 setup must share the actual creation transaction' USING ERRCODE='23514';END IF;
  c=convert_from(r.client_capabilities_json,'UTF8')::jsonb;IF dreamecho_world.private_story_caps_valid(c)IS NOT TRUE OR convert_from(r.client_capabilities_json,'UTF8')IS DISTINCT FROM dreamecho_world.entry_canonical_json(c)OR c->>'locale'IS DISTINCT FROM r.locale THEN RAISE EXCEPTION 'Captured explicit V5 reader required' USING ERRCODE='23514';END IF;
  expected=jsonb_build_object('kind','dreamecho.private_playtest.world.create.v1','targetId',g.grant_id,'request',jsonb_build_object('locale',r.locale,'clientCapabilities',c));IF r.request_fingerprint IS DISTINCT FROM 'sha256:'||encode(sha256(convert_to(dreamecho_world.entry_canonical_json(expected),'UTF8')),'hex')THEN RAISE EXCEPTION 'Actual original capabilities fingerprint required' USING ERRCODE='23514';END IF;
 END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('sceneId',x.scene_id,'characterIds',to_jsonb(x.character_ids))ORDER BY x.scene_ordinal),'[]')INTO actual FROM dreamecho_world.story_scene_catalog x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT jsonb_agg(jsonb_build_object('sceneId',s->'sceneId','characterIds',s->'characterIds')ORDER BY ord)INTO expected FROM jsonb_array_elements(p->'scenes')WITH ORDINALITY q(s,ord);IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Complete immutable source scene catalog required' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(x.character_id ORDER BY x.character_id),'[]')INTO actual FROM dreamecho_world.runtime_characters x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT jsonb_agg(x->'characterId'ORDER BY x->>'characterId')INTO expected FROM jsonb_array_elements(p->'characters')x;IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Full source cast must exist independently of present/speakers' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('decisionId',x.decision_id,'sceneId',x.scene_id)ORDER BY x.decision_id),'[]')INTO actual FROM dreamecho_world.story_decision_scenes x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT coalesce(jsonb_agg(jsonb_build_object('decisionId',c->'decisionPointId','sceneId',s->'sceneId')ORDER BY c->>'decisionPointId'),'[]')INTO expected FROM jsonb_array_elements(p->'scenes')s CROSS JOIN LATERAL jsonb_array_elements(s->'authoredChoices')c;IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Every runtime decision needs its exact source scene' USING ERRCODE='23514';END IF;
 SELECT count(*)INTO n FROM dreamecho_world.runtime_decisions x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;IF n<>jsonb_array_length(expected)THEN RAISE EXCEPTION 'Unexpected runtime decisions' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('decisionId',x.decision_id,'optionId',x.option_id,'available',x.available,'requiredItemId',x.required_item_id)ORDER BY x.option_id),'[]')INTO actual FROM dreamecho_world.runtime_options x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT coalesce(jsonb_agg(jsonb_build_object('decisionId',c->'decisionPointId','optionId',o->'optionId','available',true,'requiredItemId',NULL)ORDER BY o->>'optionId'),'[]')INTO expected FROM jsonb_array_elements(p->'scenes')s CROSS JOIN LATERAL jsonb_array_elements(s->'authoredChoices')c CROSS JOIN LATERAL jsonb_array_elements(c->'options')o;IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Exact source options required' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('decisionId',x.decision_id,'optionId',x.option_id,'from',x.from_scene_id,'to',x.to_scene_id)ORDER BY x.option_id),'[]')INTO actual FROM dreamecho_world.story_transition_rules x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT coalesce(jsonb_agg(jsonb_build_object('decisionId',c->'decisionPointId','optionId',o->'optionId','from',s->'sceneId','to',o->'targetSceneId')ORDER BY o->>'optionId'),'[]')INTO expected FROM jsonb_array_elements(p->'scenes')s CROSS JOIN LATERAL jsonb_array_elements(s->'authoredSceneTransitions')c CROSS JOIN LATERAL jsonb_array_elements(c->'optionTargets')o;IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Exact source transition rules required' USING ERRCODE='23514';END IF;

 IF EXISTS(SELECT 1 FROM dreamecho_world.events e LEFT JOIN dreamecho_interaction.commit_receipts cr ON cr.tenant_id=e.tenant_id AND cr.principal_id=e.principal_id AND cr.region=e.region AND cr.instance_id=e.instance_id AND cr.branch_id=e.branch_id AND cr.turn_id=e.turn_id AND cr.run_id=e.run_id AND cr.world_revision_after=e.world_revision WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND(cr.turn_id IS NULL OR(e.xmin=pg_current_xact_id()::text::xid AND cr.xmin<>pg_current_xact_id()::text::xid)))THEN RAISE EXCEPTION 'Every actual story action needs its same-transaction committed receipt' USING ERRCODE='23514';END IF;
 FOR ev IN SELECT e.*,a.object_id,a.character_id,a.action_kind FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND a.action_kind IN('used_item','observed')LOOP
  SELECT coalesce((SELECT x.to_scene_id FROM dreamecho_world.story_scene_transitions x JOIN dreamecho_world.events y USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND y.world_revision<ev.world_revision ORDER BY y.world_revision DESC LIMIT 1),p->'scene'->>'sceneId')INTO wanted_scene;
  IF ev.action_kind='used_item'THEN
   IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(coalesce(p->'worldStory'->'gameplay'->'items','[]'))i WHERE i->>'itemId'=ev.object_id)OR(ev.character_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(p->'scenes')s WHERE s->>'sceneId'=wanted_scene AND s->'characterIds'@>jsonb_build_array(ev.character_id)))THEN RAISE EXCEPTION 'Use requires an actual declared item and current target' USING ERRCODE='23514';END IF;
  ELSE
   IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(coalesce(p->'worldStory'->'gameplay'->'hotspots','[]'))h WHERE h->>'hotspotId'=ev.object_id AND h->>'sceneId'=wanted_scene AND h->'visible'='true'::jsonb)THEN RAISE EXCEPTION 'Explore requires a visible point in the actual scene' USING ERRCODE='23514';END IF;
  END IF;
 END LOOP;
 FOR d IN SELECT x.* FROM dreamecho_world.runtime_decisions x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br LOOP
  SELECT count(*)INTO n FROM dreamecho_world.event_actions a JOIN dreamecho_world.runtime_options o ON o.tenant_id=a.tenant_id AND o.principal_id=a.principal_id AND o.region=a.region AND o.instance_id=a.instance_id AND o.branch_id=a.branch_id AND o.option_id=a.object_id WHERE a.tenant_id=t AND a.principal_id=pid AND a.region=rg AND a.instance_id=inst AND a.branch_id=br AND a.action_kind='chose'AND o.decision_id=d.decision_id;
  IF n>1 OR d.resolved IS DISTINCT FROM(n=1)THEN RAISE EXCEPTION 'Source decisions consume once without resurrection' USING ERRCODE='23514';END IF;
 END LOOP;
 FOR tr IN SELECT x.*,x.xmin AS fact_xid,e.turn_id,e.run_id,e.world_revision FROM dreamecho_world.story_scene_transitions x JOIN dreamecho_world.events e USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br LOOP
  IF NOT EXISTS(SELECT 1 FROM dreamecho_world.event_actions a JOIN dreamecho_interaction.commit_receipts cr ON cr.tenant_id=a.tenant_id AND cr.principal_id=a.principal_id AND cr.region=a.region AND cr.instance_id=a.instance_id AND cr.branch_id=a.branch_id AND cr.turn_id=tr.turn_id AND cr.run_id=tr.run_id WHERE a.tenant_id=t AND a.principal_id=pid AND a.region=rg AND a.instance_id=inst AND a.branch_id=br AND a.event_id=tr.event_id AND a.action_kind='chose'AND a.object_id=tr.option_id AND cr.world_revision_after=tr.world_revision)THEN RAISE EXCEPTION 'Transition requires its actual chose event and committed receipt' USING ERRCODE='23514';END IF;
  IF tr.fact_xid=pg_current_xact_id()::text::xid AND NOT EXISTS(SELECT 1 FROM dreamecho_world.events e JOIN dreamecho_interaction.commit_receipts cr USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND e.event_id=tr.event_id AND e.xmin=pg_current_xact_id()::text::xid AND cr.xmin=pg_current_xact_id()::text::xid AND cr.world_revision_after=e.world_revision)THEN RAISE EXCEPTION 'New transition cannot borrow an old receipt' USING ERRCODE='23514';END IF;
 END LOOP;
 FOR ev IN SELECT e.*,a.object_id FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND a.action_kind='chose'LOOP
  SELECT coalesce((SELECT x.to_scene_id FROM dreamecho_world.story_scene_transitions x JOIN dreamecho_world.events y USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND y.world_revision<ev.world_revision ORDER BY y.world_revision DESC LIMIT 1),p->'scene'->>'sceneId')INTO wanted_scene;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_world.story_decision_scenes ds JOIN dreamecho_world.runtime_options o USING(tenant_id,principal_id,region,instance_id,branch_id,decision_id)WHERE ds.tenant_id=t AND ds.principal_id=pid AND ds.region=rg AND ds.instance_id=inst AND ds.branch_id=br AND ds.scene_id=wanted_scene AND o.option_id=ev.object_id)THEN RAISE EXCEPTION 'Choose must belong to the actual pre-turn scene' USING ERRCODE='23514';END IF;
  IF EXISTS(SELECT 1 FROM dreamecho_world.story_transition_rules x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.option_id=ev.object_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_world.story_scene_transitions x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.event_id=ev.event_id AND x.option_id=ev.object_id)THEN RAISE EXCEPTION 'Declared transition cannot be silently skipped' USING ERRCODE='23514';END IF;
 END LOOP;
 SELECT coalesce((SELECT x.to_scene_id FROM dreamecho_world.story_scene_transitions x JOIN dreamecho_world.events y USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br ORDER BY y.world_revision DESC LIMIT 1),p->'scene'->>'sceneId')INTO wanted_scene;
 SELECT coalesce((SELECT x.to_scene_id FROM dreamecho_world.story_scene_transitions x JOIN dreamecho_world.events y USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND y.world_revision<rev ORDER BY y.world_revision DESC LIMIT 1),p->'scene'->>'sceneId')INTO wanted_display;
 IF current_scene IS DISTINCT FROM wanted_scene OR display_scene IS DISTINCT FROM wanted_display THEN RAISE EXCEPTION 'Current and historical scene must follow actual committed transitions' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(x.character_id ORDER BY x.character_id),'[]')INTO actual FROM dreamecho_world.runtime_characters x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.present;
 SELECT s->'characterIds'INTO expected FROM jsonb_array_elements(p->'scenes')s WHERE s->>'sceneId'=current_scene;IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Present roster must match the current source-bound scene' USING ERRCODE='23514';END IF;
 IF rev>0 AND(EXISTS(SELECT 1 FROM dreamecho_world.runtime_scenes x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.xmin=pg_current_xact_id()::text::xid)OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_characters x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.xmin=pg_current_xact_id()::text::xid))AND NOT EXISTS(SELECT 1 FROM dreamecho_world.events e JOIN dreamecho_interaction.commit_receipts cr USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND e.world_revision=rev AND cr.world_revision_after=rev AND e.xmin=pg_current_xact_id()::text::xid AND cr.xmin=pg_current_xact_id()::text::xid)THEN RAISE EXCEPTION 'Story state mutation needs its same-TxB receipt' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_world.assert_story_metrics_v5(t,pid,rg,inst,br,p);
END $$;

CREATE FUNCTION dreamecho_world.close_story_state_v5()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN PERFORM dreamecho_world.assert_story_state_v5(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,false);RETURN NEW;END $$;
CREATE FUNCTION dreamecho_world.guard_story_fact_v5()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE rowdata jsonb;v5 boolean;original_xid xid;
BEGIN
 rowdata=CASE WHEN TG_OP='DELETE'THEN to_jsonb(OLD)ELSE to_jsonb(NEW)END;
 IF dreamecho_operations.context_matches(rowdata->>'tenant_id',rowdata->>'principal_id',rowdata->>'region')IS NOT TRUE OR dreamecho_operations.object_matches(rowdata->>'instance_id',rowdata->>'branch_id')IS NOT TRUE THEN RAISE EXCEPTION 'Actual source fact scope required' USING ERRCODE='42501';END IF;
 SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=rowdata->>'tenant_id'AND b.principal_id=rowdata->>'principal_id'AND b.region=rowdata->>'region'AND b.instance_id=rowdata->>'instance_id'AND b.branch_id=rowdata->>'branch_id'AND b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5')INTO v5;
 IF TG_TABLE_NAME IN('story_scene_catalog','story_decision_scenes','story_transition_rules','story_scene_transitions')AND NOT v5 THEN RAISE EXCEPTION 'New story facts require actual V5 entry' USING ERRCODE='23514';END IF;
 IF NOT v5 THEN IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;END IF;
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Source-bound story facts cannot be deleted' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE'THEN
  IF TG_TABLE_NAME='runtime_options'OR TG_TABLE_NAME='runtime_rules'OR TG_TABLE_NAME LIKE 'story_%'THEN RAISE EXCEPTION 'Immutable source story metadata' USING ERRCODE='23514';END IF;
  IF TG_TABLE_NAME='runtime_decisions'AND((to_jsonb(NEW)-'resolved')IS DISTINCT FROM(to_jsonb(OLD)-'resolved')OR OLD.resolved AND NOT NEW.resolved)THEN RAISE EXCEPTION 'Runtime source decision cannot revive' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='INSERT'AND TG_TABLE_NAME IN('story_scene_catalog','story_decision_scenes','story_transition_rules','runtime_decisions','runtime_options','runtime_rules','runtime_characters')THEN
  SELECT r.xmin INTO original_xid FROM dreamecho_world.creation_receipts r WHERE r.tenant_id=rowdata->>'tenant_id'AND r.principal_id=rowdata->>'principal_id'AND r.region=rowdata->>'region'AND r.instance_id=rowdata->>'instance_id'AND r.branch_id=rowdata->>'branch_id';IF original_xid IS DISTINCT FROM pg_current_xact_id()::text::xid THEN RAISE EXCEPTION 'Static story facts install once with the original entry' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
DO $story_triggers$DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['story_scene_catalog','story_decision_scenes','story_transition_rules','story_scene_transitions','runtime_scenes','runtime_characters','runtime_decisions','runtime_options','runtime_rules','runtime_relationship_metrics','relationship_effects','runtime_inventory','runtime_hotspots','event_actions']LOOP
  EXECUTE format('CREATE TRIGGER guard_v5 BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_world.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_story_fact_v5()',n);
  EXECUTE format('CREATE CONSTRAINT TRIGGER close_v5 AFTER INSERT OR UPDATE ON dreamecho_world.%I DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_story_state_v5()',n);
 END LOOP;
END $story_triggers$;
REVOKE ALL ON FUNCTION dreamecho_world.assert_story_state_v5(text,text,text,text,text,boolean),dreamecho_world.close_story_state_v5(),dreamecho_world.guard_story_fact_v5(),dreamecho_content.private_story_projection_v5(jsonb),dreamecho_world.private_story_caps_valid(jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_world.assert_story_state_v5(text,text,text,text,text,boolean),dreamecho_content.private_story_projection_v5(jsonb),dreamecho_world.private_story_caps_valid(jsonb)TO dreamecho_core;

-- Private configuration copies are distinct from public projection and knowledge.
-- This lane reads actual saved role versions only while the author creates a
-- V5 grant; the later PLAYER launch never reads an author definition body.
CREATE TABLE dreamecho_content.private_playtest_character_bootstraps(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,
 character_id dreamecho_identity.opaque_id NOT NULL CHECK(character_id~'^de_character_[0-9a-hjkmnp-tv-z]{26}$'),behavior_json text,behavior_hash dreamecho_identity.digest NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),erased_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,grant_id,character_id),
 FOREIGN KEY(tenant_id,principal_id,region,grant_id)REFERENCES dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id),
 CHECK((behavior_json IS NOT NULL AND erased_at IS NULL AND octet_length(behavior_json)BETWEEN 2 AND 122880 AND behavior_hash='sha256:'||encode(sha256(convert_to(behavior_json,'UTF8')),'hex'))OR(behavior_json IS NULL AND erased_at IS NOT NULL)));
ALTER TABLE dreamecho_content.private_playtest_character_bootstraps ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_content.private_playtest_character_bootstraps FORCE ROW LEVEL SECURITY;
CREATE POLICY private_bootstrap_owner ON dreamecho_content.private_playtest_character_bootstraps TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY private_bootstrap_admitted_viewer ON dreamecho_content.private_playtest_character_bootstraps FOR SELECT TO dreamecho_core USING(behavior_json IS NOT NULL AND EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=private_playtest_character_bootstraps.tenant_id AND g.principal_id=private_playtest_character_bootstraps.principal_id AND g.region=private_playtest_character_bootstraps.region AND g.grant_id=private_playtest_character_bootstraps.grant_id AND dreamecho_operations.context_matches(g.tenant_id,g.viewer_principal_id,g.region)AND g.core_login=session_user AND dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)));
REVOKE ALL ON dreamecho_content.private_playtest_character_bootstraps FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT SELECT,INSERT ON dreamecho_content.private_playtest_character_bootstraps TO dreamecho_core;
GRANT UPDATE(behavior_json,erased_at)ON dreamecho_content.private_playtest_character_bootstraps TO dreamecho_core;
CREATE FUNCTION dreamecho_content.world_character_behavior_v5(role_body jsonb,casting jsonb)RETURNS jsonb LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('profile',CASE WHEN jsonb_typeof(role_body->'profile')='object'THEN jsonb_build_object('gender',coalesce(role_body->'profile'->'gender','null'),'age',coalesce(role_body->'profile'->'age','null'),'occupation',coalesce(role_body->'profile'->'occupation','null'),'city',coalesce(role_body->'profile'->'city','null'),'headline',coalesce(role_body->'profile'->'headline','null'),'genreTags',coalesce(role_body->'profile'->'genreTags','null'),'personalityTags',coalesce(role_body->'profile'->'personalityTags','null'),'apparentAge',coalesce(role_body->'profile'->'apparentAge','null'),'isHuman',coalesce(role_body->'profile'->'isHuman','null'),'occupationEnglish',coalesce(role_body->'profile'->'occupationEnglish','null'))ELSE 'null'::jsonb END,
 'portrayal',CASE WHEN jsonb_typeof(role_body->'portrayal')='object'THEN jsonb_build_object('backgroundStory',coalesce(role_body->'portrayal'->'backgroundStory','""'),'openingBackground',coalesce(role_body->'portrayal'->'openingBackground','""'),'speakingStyle',coalesce(role_body->'portrayal'->'speakingStyle','""'),'boundaries',coalesce(role_body->'portrayal'->'boundaries','""'),'relationshipSetting',coalesce(role_body->'portrayal'->'relationshipSetting','""'),'dialogueExamples',coalesce(role_body->'portrayal'->'dialogueExamples','[]'),'expressionPreferences',coalesce(role_body->'portrayal'->'expressionPreferences','[]'),'intimacyLevel',coalesce(role_body->'portrayal'->'intimacyLevel','null'),'relationshipMode',coalesce(role_body->'portrayal'->'relationshipMode','null'),'narrativeMode',coalesce(role_body->'portrayal'->'narrativeMode','null'))ELSE 'null'::jsonb END,
 'casting',CASE WHEN jsonb_typeof(casting)='object'THEN casting-'knownFactsDeclaration'ELSE 'null'::jsonb END);
$$;
CREATE FUNCTION dreamecho_content.capture_world_character_bootstraps()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE body jsonb;c jsonb;ref jsonb;role_body jsonb;behavior text;
BEGIN
 IF NEW.compiler_policy<>'dreamecho.private_playtest.public_projection.v5'THEN RETURN NEW;END IF;
 SELECT b.definition_json::jsonb INTO STRICT body FROM dreamecho_content.private_definition_bodies b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.content_hash=NEW.content_hash AND b.body_state='ACTIVE';
 FOR c IN SELECT x FROM jsonb_array_elements(body->'characters')x LOOP
  role_body=NULL;SELECT x INTO ref FROM jsonb_array_elements(coalesce(body->'characterReferences','[]'))x WHERE x->'characterId'=c->'characterId';
  IF ref IS NOT NULL THEN
   SELECT b.definition_json::jsonb INTO STRICT role_body FROM dreamecho_content.character_revisions r JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash)WHERE r.tenant_id=NEW.tenant_id AND r.principal_id=NEW.principal_id AND r.region=NEW.region AND r.character_asset_id=ref->>'characterAssetId'AND r.revision=(ref->>'revision')::bigint AND r.content_hash=ref->>'contentHash'AND b.body_state='ACTIVE'AND NOT EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z WHERE z.tenant_id=r.tenant_id AND z.principal_id=r.principal_id AND z.region=r.region AND z.content_hash=r.content_hash)AND dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'character_revision',r.character_asset_id,r.revision)IS NULL;
  END IF;
  behavior=dreamecho_content.playtest_canonical_json(dreamecho_content.world_character_behavior_v5(role_body,c->'casting'));
  INSERT INTO dreamecho_content.private_playtest_character_bootstraps(tenant_id,principal_id,region,grant_id,character_id,behavior_json,behavior_hash)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.grant_id,c->>'characterId',behavior,'sha256:'||encode(sha256(convert_to(behavior,'UTF8')),'hex'));
 END LOOP;RETURN NEW;
END $$;
CREATE TRIGGER world_character_bootstrap_capture AFTER INSERT ON dreamecho_content.private_playtest_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_content.capture_world_character_bootstraps();
CREATE FUNCTION dreamecho_content.guard_world_character_bootstrap()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.private_playtest_grants%ROWTYPE;
BEGIN
 IF TG_OP='DELETE'OR pg_trigger_depth()<2 THEN RAISE EXCEPTION 'Private bootstrap is source-trigger-owned' USING ERRCODE='42501';END IF;
 SELECT *INTO STRICT g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=NEW.grant_id;
 IF TG_OP='INSERT'THEN
  IF dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)IS NOT TRUE OR g.compiler_policy<>'dreamecho.private_playtest.public_projection.v5'OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(g.projection_json::jsonb->'characters')c WHERE c->>'characterId'=NEW.character_id)THEN RAISE EXCEPTION 'Actual author-owned V5 source character required' USING ERRCODE='42501';END IF;
 ELSE
  IF(to_jsonb(NEW)-ARRAY['behavior_json','erased_at'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['behavior_json','erased_at'])OR OLD.behavior_json IS NULL OR NEW.behavior_json IS NOT NULL OR NEW.erased_at IS NULL OR g.projection_json IS NOT NULL THEN RAISE EXCEPTION 'Private bootstrap permits only source terminal redaction' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER world_character_bootstrap_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.private_playtest_character_bootstraps FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_world_character_bootstrap();
CREATE FUNCTION dreamecho_content.redact_world_character_bootstraps()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF OLD.projection_json IS NOT NULL AND NEW.projection_json IS NULL THEN UPDATE dreamecho_content.private_playtest_character_bootstraps SET behavior_json=NULL,erased_at=clock_timestamp()WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=NEW.grant_id AND behavior_json IS NOT NULL;END IF;RETURN NEW;
END $$;
CREATE TRIGGER world_character_bootstrap_redact AFTER UPDATE OF projection_json ON dreamecho_content.private_playtest_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_content.redact_world_character_bootstraps();
REVOKE ALL ON FUNCTION dreamecho_content.world_character_behavior_v5(jsonb,jsonb),dreamecho_content.capture_world_character_bootstraps(),dreamecho_content.guard_world_character_bootstrap(),dreamecho_content.redact_world_character_bootstraps()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.world_character_behavior_v5(jsonb,jsonb)TO dreamecho_core;


CREATE OR REPLACE FUNCTION dreamecho_content.generation_revision_erased_at(t text,p text,r text,k text,i text,v bigint)RETURNS timestamptz LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$ SELECT coalesce((SELECT z.erased_at FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.target_kind=k AND z.target_id=i AND z.target_revision=v),(CASE WHEN k='world_draft_revision' THEN dreamecho_content.world_source_revision_erased_at(t,p,r,i,v) END)) $$;

CREATE OR REPLACE FUNCTION dreamecho_content.all_generation_body_references_erased(t text,p text,r text,k text,h text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT CASE k WHEN 'character_revision'THEN
 EXISTS(SELECT 1 FROM dreamecho_content.character_revisions q WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.content_hash=h)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.character_revisions q WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.content_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.target_kind=k AND z.target_id=q.character_asset_id AND z.target_revision=q.revision AND z.content_hash=q.content_hash))
 WHEN 'world_draft_revision'THEN
 EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions q WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.content_hash=h)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions q WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.content_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.target_kind=k AND z.target_id=q.package_id AND z.target_revision=q.revision AND z.content_hash=q.content_hash)AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.package_id=q.package_id AND z.revision=q.revision)AND dreamecho_content.world_source_revision_erased_at(t,p,r,q.package_id,q.revision) IS NULL)
 ELSE false END
$$;

CREATE OR REPLACE FUNCTION dreamecho_content.visit_generation_source(t text,p text,r text,k text,trail text[],memo jsonb,nodes integer,edges integer DEFAULT 0)
RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE kind text:=split_part(k,'|',1);i text:=split_part(k,'|',2);j text:=split_part(k,'|',3);v bigint:=split_part(k,'|',4)::bigint;h text:='sha256:'||split_part(k,'|',5);
 state text;erased boolean:=false;depth integer:=0;child text;result jsonb;entry jsonb;count_nodes integer:=nodes;count_edges integer:=edges;parent_keys text[];available text;
BEGIN
 IF k=ANY(trail) THEN RAISE EXCEPTION 'Generation dependency cycle' USING ERRCODE='23514'; END IF;
 IF memo ? k THEN RETURN jsonb_build_object('memo',memo,'depth',(memo->k->>'depth')::integer,'erased',(memo->k->>'erased')::boolean,'nodes',nodes,'edges',edges); END IF;
 IF cardinality(trail)>64 OR nodes>=4096 THEN RAISE EXCEPTION 'Complete generation DAG budget exceeded' USING ERRCODE='54000'; END IF;
 count_nodes:=count_nodes+1;
 IF kind='generation_source' THEN
  SELECT g.body_state INTO state FROM dreamecho_content.generation_sources g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.source_id=i AND g.source_revision=v AND g.content_hash=h;
  IF NOT FOUND THEN RAISE EXCEPTION 'Exact generation dependency missing' USING ERRCODE='23514'; END IF;
  erased:=state='ERASED' OR EXISTS(SELECT 1 FROM dreamecho_content.generation_source_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.source_id=i AND x.source_revision=v);
 ELSIF kind='character_revision' THEN
  erased:=EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.content_hash=h)OR EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.target_kind='character_revision'AND x.target_id=i AND x.target_revision=v AND x.content_hash=h);
  IF NOT erased THEN
   SELECT b.body_state INTO available FROM dreamecho_content.character_revisions q JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.character_asset_id=i AND q.revision=v AND q.content_hash=h;
   IF NOT FOUND THEN RAISE EXCEPTION 'Exact frozen character dependency missing' USING ERRCODE='23514'; END IF;
   erased:=available<>'ACTIVE';
  END IF;
 ELSIF kind='world_draft_revision' THEN
  erased:=EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.content_hash=h) OR EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.package_id=i AND x.revision=v)OR EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.target_kind='world_draft_revision'AND x.target_id=i AND x.target_revision=v AND x.content_hash=h);
  IF NOT erased THEN
   SELECT b.body_state INTO available FROM dreamecho_content.draft_revisions q JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.package_id=i AND q.draft_id=j AND q.revision=v AND q.content_hash=h;
   IF NOT FOUND THEN RAISE EXCEPTION 'Exact frozen saved world dependency missing' USING ERRCODE='23514'; END IF;
   erased:=available<>'ACTIVE';
  END IF;
  erased:=erased OR dreamecho_content.world_source_revision_erased_at(t,p,r,i,v) IS NOT NULL;
 ELSE RAISE EXCEPTION 'Closed generation dependency kind required' USING ERRCODE='23514';END IF;
 parent_keys:=dreamecho_content.generation_parent_keys(t,p,r,k);count_edges:=count_edges+cardinality(parent_keys);
 IF count_edges>65536 THEN RAISE EXCEPTION 'Complete generation edge budget exceeded' USING ERRCODE='54000';END IF;
 FOREACH child IN ARRAY parent_keys LOOP
  result:=dreamecho_content.visit_generation_source(t,p,r,child,trail||k,memo,count_nodes,count_edges);
  memo:=result->'memo';count_nodes:=(result->>'nodes')::integer;count_edges:=(result->>'edges')::integer;depth:=greatest(depth,1+(result->>'depth')::integer);erased:=erased OR (result->>'erased')::boolean;
  IF depth>64 THEN RAISE EXCEPTION 'Generation DAG depth exceeded' USING ERRCODE='54000';END IF;
 END LOOP;
 entry:=jsonb_build_object('depth',depth,'erased',erased,'parents',to_jsonb(parent_keys));memo:=jsonb_set(memo,ARRAY[k],entry,true);
 IF octet_length(memo::text)>16777216 THEN RAISE EXCEPTION 'Complete generation closure byte budget exceeded' USING ERRCODE='54000';END IF;
  RETURN jsonb_build_object('memo',memo,'depth',depth,'erased',erased,'nodes',count_nodes,'edges',count_edges);
END $$;

CREATE OR REPLACE FUNCTION dreamecho_content.guard_private_body() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Private content metadata cannot be removed' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.body_state<>'ACTIVE' OR EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash) THEN RAISE EXCEPTION 'Suppressed private content cannot be recreated' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-ARRAY['definition_json','body_state','erased_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['definition_json','body_state','erased_at']) OR OLD.body_state<>'ACTIVE' OR NEW.body_state<>'ERASED' OR NEW.definition_json IS NOT NULL OR NOT(EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND erased_at=NEW.erased_at)OR(dreamecho_content.all_generation_body_references_erased(NEW.tenant_id,NEW.principal_id,NEW.region,'world_draft_revision',NEW.content_hash)AND EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.target_kind='world_draft_revision'AND z.content_hash=NEW.content_hash AND z.erased_at=NEW.erased_at))OR(dreamecho_content.all_generation_body_references_erased(NEW.tenant_id,NEW.principal_id,NEW.region,'world_draft_revision',NEW.content_hash)AND EXISTS(SELECT 1 FROM dreamecho_content.world_source_revision_bindings q JOIN dreamecho_content.world_source_erasures e USING(tenant_id,principal_id,region,archive_id,payload_sha256)WHERE q.tenant_id=NEW.tenant_id AND q.principal_id=NEW.principal_id AND q.region=NEW.region AND q.content_hash=NEW.content_hash AND e.erased_at=NEW.erased_at))) THEN
  RAISE EXCEPTION 'Private content body permits only tombstoned irreversible erasure' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;

-- A source erasure participates in the existing logical dependency closure.
-- Shared definition bytes survive while any independently readable revision lives.
CREATE TRIGGER world_archive_adoption_erasure AFTER INSERT ON dreamecho_content.world_source_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_content.propagate_adoption_erasure();
CREATE FUNCTION dreamecho_content.redact_world_source_definition_bodies()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 UPDATE dreamecho_content.private_definition_bodies q SET body_state='ERASED',definition_json=NULL,erased_at=NEW.erased_at
 WHERE q.tenant_id=NEW.tenant_id AND q.principal_id=NEW.principal_id AND q.region=NEW.region AND q.body_state='ACTIVE'
 AND q.content_hash IN(SELECT b.content_hash FROM dreamecho_content.world_source_revision_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.archive_id=NEW.archive_id)
 AND dreamecho_content.all_generation_body_references_erased(q.tenant_id,q.principal_id,q.region,'world_draft_revision',q.content_hash);RETURN NEW;
END $$;
CREATE TRIGGER world_source_definition_redact AFTER INSERT ON dreamecho_content.world_source_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_content.redact_world_source_definition_bodies();
CREATE FUNCTION dreamecho_content.erase_unreferenced_world_source_archives()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a record;eid text;counted integer:=0;
BEGIN
 IF dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)IS NOT TRUE THEN RAISE EXCEPTION 'Actual source owner required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 FOR a IN SELECT s.archive_id,s.payload_sha256 FROM dreamecho_content.world_source_archives s
 WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.body_state='ACTIVE'
 AND EXISTS(SELECT 1 FROM dreamecho_content.world_source_revision_bindings b WHERE b.tenant_id=s.tenant_id AND b.principal_id=s.principal_id AND b.region=s.region AND b.archive_id=s.archive_id AND((TG_TABLE_NAME='draft_suppressions'AND b.content_hash=NEW.content_hash)OR(TG_TABLE_NAME='draft_revision_suppressions'AND b.package_id=to_jsonb(NEW)->>'package_id'AND b.revision=(to_jsonb(NEW)->>'revision')::bigint)OR(TG_TABLE_NAME='generation_revision_suppressions'AND to_jsonb(NEW)->>'target_kind'='world_draft_revision'AND b.package_id=to_jsonb(NEW)->>'target_id'AND b.revision=(to_jsonb(NEW)->>'target_revision')::bigint)))
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.world_source_revision_bindings b
 WHERE b.tenant_id=s.tenant_id AND b.principal_id=s.principal_id AND b.region=s.region AND b.archive_id=s.archive_id
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions z WHERE z.tenant_id=b.tenant_id AND z.principal_id=b.principal_id AND z.region=b.region AND z.content_hash=b.content_hash)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions z WHERE z.tenant_id=b.tenant_id AND z.principal_id=b.principal_id AND z.region=b.region AND z.package_id=b.package_id AND z.revision=b.revision)
 AND dreamecho_content.generation_revision_erased_at(b.tenant_id,b.principal_id,b.region,'world_draft_revision',b.package_id,b.revision)IS NULL)
 ORDER BY s.archive_id LIMIT 33 LOOP
  counted:=counted+1;IF counted>32 THEN RAISE EXCEPTION 'Source archive erasure fanout budget exceeded' USING ERRCODE='54000';END IF;
  eid:='de_erasure_'||substr(encode(sha256(convert_to(NEW.erasure_id::text||':'||a.archive_id,'UTF8')),'hex'),1,26);
  INSERT INTO dreamecho_content.world_source_erasures(tenant_id,principal_id,region,archive_id,payload_sha256,erasure_id)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,a.archive_id,a.payload_sha256,eid)ON CONFLICT DO NOTHING;
 END LOOP;RETURN NEW;
END $$;
CREATE TRIGGER world_source_owner_erasure AFTER INSERT ON dreamecho_content.draft_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.erase_unreferenced_world_source_archives();
CREATE TRIGGER world_source_revision_erasure AFTER INSERT ON dreamecho_content.draft_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.erase_unreferenced_world_source_archives();
CREATE TRIGGER world_source_generation_erasure AFTER INSERT ON dreamecho_content.generation_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.erase_unreferenced_world_source_archives();
-- Real maintenance cleanup may redact the private grant copy; it never grants a body read.
CREATE POLICY private_bootstrap_cleanup ON dreamecho_content.private_playtest_character_bootstraps FOR UPDATE TO dreamecho_core
 USING(dreamecho_operations.cleanup_grant_matches(tenant_id,principal_id,region,grant_id))WITH CHECK(dreamecho_operations.cleanup_grant_matches(tenant_id,principal_id,region,grant_id)AND behavior_json IS NULL AND erased_at IS NOT NULL);
REVOKE ALL ON FUNCTION dreamecho_content.redact_world_source_definition_bodies(),dreamecho_content.erase_unreferenced_world_source_archives()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.redact_world_source_definition_bodies(),dreamecho_content.erase_unreferenced_world_source_archives()TO dreamecho_core;
RESET ROLE;
