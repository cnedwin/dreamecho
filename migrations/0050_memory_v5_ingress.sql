-- V5 full catalog membership is not initial-world knowledge. Only actors
-- actually present in the saved entry scene receive INITIAL acquisitions.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_memory.content_ingress_actor_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision=1),
 observer_id dreamecho_identity.opaque_id NOT NULL CHECK(observer_id ~ '^de_character_[0-9a-hjkmnp-tv-z]{26}$'),
 initial_scene_id dreamecho_identity.opaque_id CHECK(initial_scene_id ~ '^de_scene_[0-9a-hjkmnp-tv-z]{26}$'),
 observation_id dreamecho_identity.opaque_id CHECK(observation_id ~ '^de_observation_[0-9a-hjkmnp-tv-z]{26}$'),
 imported_at timestamptz NOT NULL,
 CHECK((initial_scene_id IS NULL)=(observation_id IS NULL)),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id) REFERENCES dreamecho_memory.content_ingress_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,observer_id) REFERENCES dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE UNIQUE INDEX content_ingress_actor_observation ON dreamecho_memory.content_ingress_actor_bindings(tenant_id,principal_id,region,instance_id,branch_id,observation_id) WHERE observation_id IS NOT NULL;
ALTER TABLE dreamecho_memory.content_ingress_actor_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.content_ingress_actor_bindings FORCE ROW LEVEL SECURITY;
CREATE POLICY actor_binding_read ON dreamecho_memory.content_ingress_actor_bindings FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
CREATE POLICY actor_binding_owner_metadata ON dreamecho_memory.content_ingress_actor_bindings FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY v5_origin_owner_metadata ON dreamecho_memory.content_ingress_origins FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_memory.content_ingress_actor_bindings FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_memory.content_ingress_actor_bindings TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.content_ingress_actor_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

-- A boolean metadata predicate cannot grant body access or create an actor.
CREATE FUNCTION dreamecho_memory.v5_cast_contains(t text,p text,r text,i text,b text,s text,a text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o JOIN dreamecho_memory.source_bodies body ON body.tenant_id=o.tenant_id AND body.principal_id=o.principal_id AND body.region=o.region AND body.instance_id=o.instance_id AND body.branch_id=o.branch_id AND body.source_id=o.source_id AND body.source_revision=1
 WHERE o.tenant_id=$1 AND o.principal_id=$2 AND o.region=$3 AND o.instance_id=$4 AND o.branch_id=$5 AND o.source_id=$6
 AND o.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5'
 AND body.body::jsonb->>'schemaVersion'='5' AND body.body::jsonb->>'compilerPolicy'='dreamecho.private_playtest.public_projection.v5'
 AND EXISTS(SELECT 1 FROM jsonb_array_elements(body.body::jsonb->'characters') c WHERE c->>'characterId'=$7))
$$;
CREATE POLICY actor_binding_insert ON dreamecho_memory.content_ingress_actor_bindings FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_memory.v5_cast_contains(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id));

-- Public catalog membership may be checked as metadata for the complete public
-- audience. The returned rows contain no character-private source or body.
CREATE FUNCTION dreamecho_memory.v5_ingress_bindings(t text,p text,r text,i text,b text,s text)
RETURNS TABLE(observer_id text,initial_scene_id text,observation_id text,imported_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT x.observer_id::text,x.initial_scene_id::text,x.observation_id::text,x.imported_at FROM dreamecho_memory.content_ingress_actor_bindings x
 WHERE coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false)
 AND x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.instance_id=$4 AND x.branch_id=$5 AND x.source_id=$6
 ORDER BY x.observer_id COLLATE "C"
$$;
CREATE FUNCTION dreamecho_memory.v5_context_scene_current(t text,p text,r text,i text,b text,s text,sc text,rev bigint,actors text[]) RETURNS boolean
LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false)
 AND $9 IS NOT NULL AND $7 IS NOT NULL AND $8>=0 AND cardinality($9) BETWEEN 1 AND 32 AND cardinality($9)=(SELECT count(DISTINCT a)FROM unnest($9)a)
 AND EXISTS(SELECT 1 FROM dreamecho_world.branches branch JOIN dreamecho_world.runtime_scenes scene USING(tenant_id,principal_id,region,instance_id,branch_id) WHERE branch.tenant_id=$1 AND branch.principal_id=$2 AND branch.region=$3 AND branch.instance_id=$4 AND branch.branch_id=$5 AND branch.revision=$8 AND scene.scene_id=$7)
 AND (SELECT array_agg(a ORDER BY a COLLATE "C")FROM unnest($9)a) IS NOT DISTINCT FROM (SELECT array_agg(character_id::text ORDER BY character_id COLLATE "C")FROM dreamecho_world.runtime_characters WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND present)
 AND NOT EXISTS(SELECT 1 FROM unnest($9)a WHERE NOT dreamecho_memory.v5_cast_contains($1,$2,$3,$4,$5,$6,a))
$$;

CREATE FUNCTION dreamecho_memory.guard_v5_actor_binding() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.content_ingress_origins%ROWTYPE; body jsonb; initially_present boolean;
BEGIN
 SELECT * INTO o FROM dreamecho_memory.content_ingress_origins WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
 SELECT b.body::jsonb INTO body FROM dreamecho_memory.source_bodies b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id AND b.source_id=NEW.source_id AND b.source_revision=1;
 IF o.source_id IS NULL OR o.origin_json#>>'{version,compilerPolicy}' IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v5' OR body->>'schemaVersion' IS DISTINCT FROM '5' OR NOT dreamecho_memory.v5_cast_contains(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.observer_id) OR NEW.imported_at IS DISTINCT FROM o.imported_at THEN RAISE EXCEPTION 'V5 binding requires actual saved ingress cast' USING ERRCODE='23514';END IF;
 initially_present=EXISTS(SELECT 1 FROM jsonb_array_elements_text(body#>'{scene,characterIds}') a WHERE a=NEW.observer_id);
 IF initially_present THEN
  IF NEW.initial_scene_id IS DISTINCT FROM o.scene_id OR NEW.observation_id IS NULL THEN RAISE EXCEPTION 'Present actor requires its real initial scene observation' USING ERRCODE='23514';END IF;
 ELSE
  IF NEW.initial_scene_id IS NOT NULL OR NEW.observation_id IS NOT NULL THEN RAISE EXCEPTION 'Catalog membership cannot fabricate initial-world knowledge' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER v5_actor_binding_guard BEFORE INSERT ON dreamecho_memory.content_ingress_actor_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_v5_actor_binding();

CREATE FUNCTION dreamecho_memory.check_v5_ingress_closed(t text,p text,r text,i text,b text,s text) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.content_ingress_origins%ROWTYPE; bind dreamecho_world.instance_entry_bindings%ROWTYPE; g dreamecho_content.private_playtest_grants%ROWTYPE; raw text; body jsonb; a record; purpose_name text; permission_name text; cast_ids text[]; bound_ids text[]; initial_ids text[];
BEGIN
 SELECT * INTO o FROM dreamecho_memory.content_ingress_origins WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=s;
 SELECT * INTO bind FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=t AND principal_id=o.grant_author_principal_id AND region=r AND grant_id=o.grant_id;
 SELECT x.body INTO raw FROM dreamecho_memory.source_bodies x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.source_id=s AND x.source_revision=1;
 IF o.source_id IS NULL OR bind.entry_kind IS DISTINCT FROM 'private_playtest' OR bind.ingress_source_id IS DISTINCT FROM s OR bind.creation_operation_id IS DISTINCT FROM o.creation_operation_id OR bind.origin_json IS DISTINCT FROM o.origin_json OR bind.projection_hash IS DISTINCT FROM o.projection_hash OR o.origin_json->'version' IS DISTINCT FROM dreamecho_content.private_playtest_version_json(g) OR o.expires_at IS DISTINCT FROM g.expires_at OR NOT dreamecho_content.private_playtest_active(t,o.grant_author_principal_id,r,o.grant_id,p) THEN RAISE EXCEPTION 'V5 ingress requires the actual adopted grant and original' USING ERRCODE='23514';END IF;
 IF raw IS NULL OR octet_length(raw)>262144 OR 'sha256:'||encode(sha256(convert_to(raw,'UTF8')),'hex')<>o.projection_hash THEN RAISE EXCEPTION 'V5 ingress requires original full public bytes' USING ERRCODE='23514';END IF;
 body=raw::jsonb;
 IF jsonb_typeof(body->'schemaVersion') IS DISTINCT FROM 'string' OR body->>'schemaVersion' IS DISTINCT FROM '5' OR jsonb_typeof(body->'compilerPolicy') IS DISTINCT FROM 'string' OR body->>'compilerPolicy' IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v5' OR jsonb_typeof(body->'scene') IS DISTINCT FROM 'object' OR jsonb_typeof(body#>'{scene,sceneId}') IS DISTINCT FROM 'string' OR body#>>'{scene,sceneId}' IS DISTINCT FROM o.scene_id OR jsonb_typeof(body->'characters') IS DISTINCT FROM 'array' OR jsonb_typeof(body#>'{scene,characterIds}') IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'V5 ingress schema or entry mismatch' USING ERRCODE='23514';END IF;
 IF jsonb_array_length(body->'characters') NOT BETWEEN 2 AND 64 OR jsonb_array_length(body#>'{scene,characterIds}') NOT BETWEEN 1 AND 32 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'characters')x WHERE jsonb_typeof(x) IS DISTINCT FROM 'object' OR jsonb_typeof(x->'characterId') IS DISTINCT FROM 'string' OR x->>'characterId' !~ '^de_character_[0-9a-hjkmnp-tv-z]{26}$') OR EXISTS(SELECT 1 FROM jsonb_array_elements(body#>'{scene,characterIds}')x WHERE jsonb_typeof(x) IS DISTINCT FROM 'string' OR x#>>'{}' !~ '^de_character_[0-9a-hjkmnp-tv-z]{26}$') THEN RAISE EXCEPTION 'V5 actor IDs require exact typed arrays' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.source_id=s AND x.source_kind='content_playtest_projection' AND x.observer_id IS NULL AND x.revision=1 AND x.content_hash=o.projection_hash) THEN RAISE EXCEPTION 'V5 requires actual public source identity' USING ERRCODE='23514';END IF;
 SELECT array_agg(x->>'characterId' ORDER BY x->>'characterId' COLLATE "C") INTO cast_ids FROM jsonb_array_elements(body->'characters')x;
 SELECT array_agg(x.observer_id ORDER BY x.observer_id COLLATE "C") INTO bound_ids FROM dreamecho_memory.v5_ingress_bindings(t,p,r,i,b,s)x;
 IF cardinality(cast_ids)<>(SELECT count(DISTINCT x)FROM unnest(cast_ids)x) OR cast_ids IS DISTINCT FROM bound_ids OR o.first_character_id::text IS DISTINCT FROM cast_ids[1] OR o.second_character_id::text IS DISTINCT FROM cast_ids[2] THEN RAISE EXCEPTION 'V5 full cast must close every actual binding; legacy indexes are insufficient' USING ERRCODE='23514';END IF;
 SELECT array_agg(x ORDER BY x COLLATE "C") INTO initial_ids FROM jsonb_array_elements_text(body#>'{scene,characterIds}')x;
 IF NOT dreamecho_memory.v5_context_scene_current(t,p,r,i,b,s,o.scene_id,0,initial_ids) THEN RAISE EXCEPTION 'V5 initial roster must be actual World entry state' USING ERRCODE='23514';END IF;
 FOR a IN SELECT * FROM dreamecho_memory.v5_ingress_bindings(t,p,r,i,b,s) LOOP
  FOREACH purpose_name IN ARRAY ARRAY['story_generation','character_response'] LOOP
   IF a.initial_scene_id IS NOT NULL THEN
    IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.source_id=s AND x.source_revision=1 AND x.observer_id=a.observer_id AND x.purpose=purpose_name AND x.acquisition_kind='INITIAL' AND x.acquired_at=o.imported_at AND x.event_sequence=0 AND x.observation_id=a.observation_id) THEN RAISE EXCEPTION 'V5 initial actor requires exact persisted acquisition' USING ERRCODE='23514';END IF;
   ELSIF EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.source_id=s AND x.observer_id=a.observer_id AND x.acquisition_kind='INITIAL') THEN RAISE EXCEPTION 'Absent actor cannot borrow initial story knowledge' USING ERRCODE='23514';END IF;
   FOREACH permission_name IN ARRAY ARRAY['metadata.read','generation.use'] LOOP
    IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.source_id=s AND x.source_revision=1 AND x.observer_id=a.observer_id AND x.purpose=purpose_name AND x.permission=permission_name AND x.valid_until=o.expires_at) THEN RAISE EXCEPTION 'V5 requires separate real metadata and generation grants' USING ERRCODE='23514';END IF;
   END LOOP;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.source_id=s AND x.source_revision=1 AND x.observer_id=a.observer_id AND x.purpose=purpose_name AND x.audience_kind='PUBLIC' AND x.audience_id IS NULL AND x.valid_until=o.expires_at) THEN RAISE EXCEPTION 'V5 public setting requires actual disclosure' USING ERRCODE='23514';END IF;
  END LOOP;
 END LOOP;
END $$;
CREATE FUNCTION dreamecho_memory.close_v5_actor_binding() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN PERFORM dreamecho_memory.check_v5_ingress_closed(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id);RETURN NEW;END $$;
CREATE CONSTRAINT TRIGGER v5_actor_binding_closed AFTER INSERT ON dreamecho_memory.content_ingress_actor_bindings DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_v5_actor_binding();

-- The legacy observer/closure functions below preserve their complete original
-- V1..4 body and add a distinct V5 branch. They are generated mechanically from
-- 0030 in the implementation workspace, never by changing that frozen file.
CREATE OR REPLACE FUNCTION dreamecho_memory.ingress_public_observer(t text,p text,r text,i text,b text,s text,o text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins x WHERE x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.instance_id=$4 AND x.branch_id=$5 AND x.source_id=$6 AND ($7 IN(x.first_character_id,x.second_character_id) OR (x.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5' AND EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_actor_bindings v WHERE v.tenant_id=x.tenant_id AND v.principal_id=x.principal_id AND v.region=x.region AND v.instance_id=x.instance_id AND v.branch_id=x.branch_id AND v.source_id=x.source_id AND v.observer_id=$7))))
$$;

CREATE OR REPLACE FUNCTION dreamecho_memory.guard_ingress_permission() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.content_ingress_origins%ROWTYPE; kind text; v5 record;
BEGIN
 SELECT source_kind INTO kind FROM dreamecho_memory.sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
 IF kind IS DISTINCT FROM 'content_playtest_projection' THEN RETURN NEW;END IF;
 SELECT * INTO o FROM dreamecho_memory.content_ingress_origins WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
 IF o.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5' THEN
  SELECT * INTO v5 FROM dreamecho_memory.v5_ingress_bindings(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id)x WHERE x.observer_id=NEW.observer_id;
  IF NOT FOUND OR NEW.source_revision<>1 OR NEW.purpose NOT IN('story_generation','character_response') THEN RAISE EXCEPTION 'V5 permission requires the complete actual cast binding' USING ERRCODE='23514';END IF;
  IF TG_TABLE_NAME='acquisitions' THEN
   IF v5.initial_scene_id IS NULL OR v5.observation_id IS NULL OR NEW.acquisition_kind<>'INITIAL' OR NEW.event_sequence<>0 OR NEW.acquired_at IS DISTINCT FROM o.imported_at OR NEW.observation_id IS DISTINCT FROM v5.observation_id THEN RAISE EXCEPTION 'Only actually initially present actors acquire the initial public source' USING ERRCODE='23514';END IF;
  ELSE
   IF NEW.valid_until>o.expires_at THEN RAISE EXCEPTION 'V5 permission cannot extend the real grant' USING ERRCODE='23514';END IF;
   IF TG_TABLE_NAME='source_grants' THEN
    IF NEW.permission NOT IN('metadata.read','generation.use') THEN RAISE EXCEPTION 'Public V5 configuration is not a private body grant' USING ERRCODE='23514';END IF;
   ELSIF NEW.audience_kind<>'PUBLIC' OR NEW.audience_id IS NOT NULL THEN RAISE EXCEPTION 'V5 public disclosure requires public audience' USING ERRCODE='23514';END IF;
  END IF;
  RETURN NEW;
 END IF;
 IF o.source_id IS NULL OR NEW.source_revision<>1 OR NEW.observer_id NOT IN(o.first_character_id,o.second_character_id) OR NEW.purpose NOT IN('story_generation','character_response') THEN RAISE EXCEPTION 'Ingress observer must be an actual public cast member' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME='acquisitions' THEN
  IF NEW.acquisition_kind<>'INITIAL' OR NEW.event_sequence<>0 OR NEW.acquired_at IS DISTINCT FROM o.imported_at OR NEW.observation_id IS DISTINCT FROM (CASE WHEN NEW.observer_id=o.first_character_id THEN o.first_observation_id ELSE o.second_observation_id END) THEN RAISE EXCEPTION 'Initial acquisition must name the real ingress observation' USING ERRCODE='23514';END IF;
 ELSE
  IF NEW.valid_until>o.expires_at THEN RAISE EXCEPTION 'Ingress permission cannot outlive its Content grant' USING ERRCODE='23514';END IF;
  IF TG_TABLE_NAME='source_grants' THEN
   IF NEW.permission NOT IN('metadata.read','generation.use') THEN RAISE EXCEPTION 'Ingress grants only public generation and metadata' USING ERRCODE='23514';END IF;
  ELSIF NEW.audience_kind<>'PUBLIC' OR NEW.audience_id IS NOT NULL THEN RAISE EXCEPTION 'Ingress disclosure must name the public scene' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_memory.close_content_ingress() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.content_ingress_origins%ROWTYPE; bind dreamecho_world.instance_entry_bindings%ROWTYPE; g dreamecho_content.private_playtest_grants%ROWTYPE; body text; actor text; purpose_name text; permission_name text;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.source_id=NEW.source_id AND x.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5') THEN
  PERFORM dreamecho_memory.check_v5_ingress_closed(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id);RETURN NEW;
 END IF;
 SELECT * INTO o FROM dreamecho_memory.content_ingress_origins WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
 IF TG_TABLE_NAME='sources' THEN
  IF NEW.source_kind<>'content_playtest_projection' THEN RETURN NEW;END IF;
 END IF;
 IF o.source_id IS NULL THEN RAISE EXCEPTION 'Content projection source requires a real ingress origin' USING ERRCODE='23514';END IF;
 SELECT * INTO bind FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=o.tenant_id AND principal_id=o.principal_id AND region=o.region AND instance_id=o.instance_id AND branch_id=o.branch_id;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=o.tenant_id AND principal_id=o.grant_author_principal_id AND region=o.region AND grant_id=o.grant_id;
 IF bind.entry_kind IS DISTINCT FROM 'private_playtest' OR bind.ingress_source_id IS DISTINCT FROM o.source_id OR bind.creation_operation_id IS DISTINCT FROM o.creation_operation_id OR bind.origin_json IS DISTINCT FROM o.origin_json OR bind.projection_hash IS DISTINCT FROM o.projection_hash OR o.origin_json->'version' IS DISTINCT FROM dreamecho_content.private_playtest_version_json(g) OR o.expires_at IS DISTINCT FROM g.expires_at OR NOT dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id) THEN RAISE EXCEPTION 'Ingress must close its exact currently adopted Content grant' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=o.tenant_id AND s.principal_id=o.principal_id AND s.region=o.region AND s.instance_id=o.instance_id AND s.branch_id=o.branch_id AND s.source_id=o.source_id AND s.source_kind='content_playtest_projection' AND s.observer_id IS NULL AND s.revision=1 AND s.content_hash=o.projection_hash) THEN RAISE EXCEPTION 'Ingress source identity is not real public bytes' USING ERRCODE='23514';END IF;
 SELECT b.body INTO body FROM dreamecho_memory.source_bodies b WHERE b.tenant_id=o.tenant_id AND b.principal_id=o.principal_id AND b.region=o.region AND b.instance_id=o.instance_id AND b.branch_id=o.branch_id AND b.source_id=o.source_id AND b.source_revision=1;
 IF body IS NULL OR octet_length(body)>65536 OR 'sha256:'||encode(sha256(convert_to(body,'UTF8')),'hex')<>o.projection_hash OR (body::jsonb)#>>'{scene,sceneId}' IS DISTINCT FROM o.scene_id OR (body::jsonb)#>>'{characters,0,characterId}' IS DISTINCT FROM o.first_character_id OR (body::jsonb)#>>'{characters,1,characterId}' IS DISTINCT FROM o.second_character_id OR jsonb_array_length((body::jsonb)->'characters')<>2 THEN RAISE EXCEPTION 'Ingress body must be the complete canonical public projection' USING ERRCODE='23514';END IF;
 FOREACH actor IN ARRAY ARRAY[o.first_character_id::text,o.second_character_id::text] LOOP
  FOREACH purpose_name IN ARRAY ARRAY['story_generation','character_response'] LOOP
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE a.tenant_id=o.tenant_id AND a.principal_id=o.principal_id AND a.region=o.region AND a.instance_id=o.instance_id AND a.branch_id=o.branch_id AND a.source_id=o.source_id AND a.source_revision=1 AND a.observer_id=actor AND a.purpose=purpose_name AND a.acquisition_kind='INITIAL' AND a.acquired_at=o.imported_at AND a.event_sequence=0 AND a.observation_id=CASE WHEN actor=o.first_character_id THEN o.first_observation_id ELSE o.second_observation_id END) THEN RAISE EXCEPTION 'Ingress requires every actual initial acquisition' USING ERRCODE='23514';END IF;
   FOREACH permission_name IN ARRAY ARRAY['metadata.read','generation.use'] LOOP
    IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants a WHERE a.tenant_id=o.tenant_id AND a.principal_id=o.principal_id AND a.region=o.region AND a.instance_id=o.instance_id AND a.branch_id=o.branch_id AND a.source_id=o.source_id AND a.source_revision=1 AND a.observer_id=actor AND a.purpose=purpose_name AND a.permission=permission_name AND a.valid_until=o.expires_at) THEN RAISE EXCEPTION 'Ingress requires separate exact read/generation grants' USING ERRCODE='23514';END IF;
   END LOOP;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants a WHERE a.tenant_id=o.tenant_id AND a.principal_id=o.principal_id AND a.region=o.region AND a.instance_id=o.instance_id AND a.branch_id=o.branch_id AND a.source_id=o.source_id AND a.source_revision=1 AND a.observer_id=actor AND a.purpose=purpose_name AND a.audience_kind='PUBLIC' AND a.audience_id IS NULL AND a.valid_until=o.expires_at) THEN RAISE EXCEPTION 'Ingress requires separate actual public disclosure' USING ERRCODE='23514';END IF;
  END LOOP;
 END LOOP;
 RETURN NEW;
END $$;

REVOKE ALL ON FUNCTION dreamecho_memory.v5_cast_contains(text,text,text,text,text,text,text),dreamecho_memory.v5_ingress_bindings(text,text,text,text,text,text),dreamecho_memory.v5_context_scene_current(text,text,text,text,text,text,text,bigint,text[]) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.v5_cast_contains(text,text,text,text,text,text,text),dreamecho_memory.v5_ingress_bindings(text,text,text,text,text,text),dreamecho_memory.v5_context_scene_current(text,text,text,text,text,text,text,bigint,text[]) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.guard_v5_actor_binding(),dreamecho_memory.check_v5_ingress_closed(text,text,text,text,text,text),dreamecho_memory.close_v5_actor_binding() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.check_v5_ingress_closed(text,text,text,text,text,text) TO dreamecho_core;
-- Actor-owned configuration is persisted separately from evidence/knowledge.
CREATE TABLE dreamecho_memory.character_bootstrap_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 observer_id dreamecho_identity.opaque_id NOT NULL CHECK(observer_id ~ '^de_character_[0-9a-hjkmnp-tv-z]{26}$'),
 ingress_source_id dreamecho_identity.opaque_id NOT NULL,
 configuration_source_id dreamecho_identity.opaque_id NOT NULL CHECK(configuration_source_id ~ '^de_source_[0-9a-hjkmnp-tv-z]{26}$'),
 source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision=1),
 content_hash dreamecho_identity.digest NOT NULL,
 initial_knowledge_sources jsonb NOT NULL CHECK(jsonb_typeof(initial_knowledge_sources)='array' AND jsonb_array_length(initial_knowledge_sources)<=64),
 expires_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,observer_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,configuration_source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id,observer_id) REFERENCES dreamecho_memory.content_ingress_actor_bindings(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,configuration_source_id,source_revision) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision) DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_memory.character_bootstrap_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.character_bootstrap_bindings FORCE ROW LEVEL SECURITY;
CREATE POLICY own_actor_bootstrap ON dreamecho_memory.character_bootstrap_bindings TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
CREATE POLICY bootstrap_owner_classification ON dreamecho_memory.character_bootstrap_bindings FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_memory.character_bootstrap_bindings FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_memory.character_bootstrap_bindings TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.character_bootstrap_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_memory.is_character_bootstrap_source(t text,p text,r text,i text,b text,s text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.character_bootstrap_bindings x WHERE x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.instance_id=$4 AND x.branch_id=$5 AND x.configuration_source_id=$6)
$$;
REVOKE ALL ON FUNCTION dreamecho_memory.is_character_bootstrap_source(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.is_character_bootstrap_source(text,text,text,text,text,text) TO dreamecho_core;

CREATE FUNCTION dreamecho_memory.bootstrap_no_author_notes(j jsonb) RETURNS boolean
LANGUAGE plpgsql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
DECLARE child jsonb; key_name text;
BEGIN
 IF jsonb_typeof(j)='object' THEN
  FOR key_name,child IN SELECT * FROM jsonb_each(j) LOOP
   IF key_name IN('authorNotes','characterNotes','knowledge','knownFactsDeclaration') OR NOT dreamecho_memory.bootstrap_no_author_notes(child) THEN RETURN false;END IF;
  END LOOP;
 ELSIF jsonb_typeof(j)='array' THEN
  FOR child IN SELECT * FROM jsonb_array_elements(j) LOOP IF NOT dreamecho_memory.bootstrap_no_author_notes(child) THEN RETURN false;END IF;END LOOP;
 END IF;
 RETURN true;
END $$;
CREATE FUNCTION dreamecho_memory.bootstrap_behavior_keys(j jsonb) RETURNS boolean
LANGUAGE plpgsql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
BEGIN
 IF jsonb_typeof(j) IS DISTINCT FROM 'object' OR dreamecho_memory.bootstrap_no_author_notes(j) IS DISTINCT FROM true OR NOT j ?& ARRAY['profile','portrayal','casting'] OR (j-ARRAY['profile','portrayal','casting'])<>'{}'::jsonb THEN RETURN false;END IF;
 IF j->'profile'<>'null'::jsonb AND (jsonb_typeof(j->'profile') IS DISTINCT FROM 'object' OR ((j->'profile')-ARRAY['gender','age','occupation','city','headline','genreTags','personalityTags','apparentAge','isHuman','occupationEnglish'])<>'{}'::jsonb) THEN RETURN false;END IF;
 IF j->'portrayal'<>'null'::jsonb AND (jsonb_typeof(j->'portrayal') IS DISTINCT FROM 'object' OR ((j->'portrayal')-ARRAY['backgroundStory','openingBackground','speakingStyle','boundaries','relationshipSetting','dialogueExamples','expressionPreferences','intimacyLevel','relationshipMode','narrativeMode'])<>'{}'::jsonb) THEN RETURN false;END IF;
 IF j->'casting'<>'null'::jsonb AND (jsonb_typeof(j->'casting') IS DISTINCT FROM 'object' OR ((j->'casting')-ARRAY['schemaVersion','displayColor','identity','motivation','relationships','secret','initialRelationship'])<>'{}'::jsonb) THEN RETURN false;END IF;
 RETURN true;
END $$;
CREATE FUNCTION dreamecho_memory.close_character_bootstrap() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE prior text; o dreamecho_memory.content_ingress_origins%ROWTYPE; source_row dreamecho_memory.sources%ROWTYPE; raw text; item jsonb; source_name text; permission_name text;
BEGIN
 prior=coalesce(current_setting('dreamecho.observer_id',true),'');
 IF prior<>'' AND prior<>NEW.observer_id THEN RAISE EXCEPTION 'Bootstrap validation cannot switch actor authority' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.observer_id',NEW.observer_id,true);
 BEGIN
  SELECT * INTO o FROM dreamecho_memory.content_ingress_origins WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.ingress_source_id;
  SELECT * INTO source_row FROM dreamecho_memory.sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.configuration_source_id;
  SELECT b.body INTO raw FROM dreamecho_memory.source_bodies b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id AND b.source_id=NEW.configuration_source_id AND b.source_revision=1;
  IF o.source_id IS NULL OR o.origin_json#>>'{version,compilerPolicy}' IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v5' OR NEW.expires_at IS DISTINCT FROM o.expires_at OR source_row.source_kind IS DISTINCT FROM 'profile' OR source_row.observer_id IS DISTINCT FROM NEW.observer_id OR source_row.revision IS DISTINCT FROM 1 OR source_row.content_hash IS DISTINCT FROM NEW.content_hash OR raw IS NULL OR octet_length(raw)>122880 OR 'sha256:'||encode(sha256(convert_to(raw,'UTF8')),'hex')<>NEW.content_hash OR dreamecho_memory.bootstrap_behavior_keys(raw::jsonb) IS DISTINCT FROM true THEN RAISE EXCEPTION 'Bootstrap must bind actual own-actor behavior bytes and V5 ingress' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.instance_id=NEW.instance_id AND d.branch_id=NEW.branch_id AND d.child_source_id=NEW.configuration_source_id AND d.parent_source_id=NEW.ingress_source_id) OR (SELECT count(*)FROM dreamecho_memory.dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.instance_id=NEW.instance_id AND d.branch_id=NEW.branch_id AND d.child_source_id=NEW.configuration_source_id)<>1 THEN RAISE EXCEPTION 'Bootstrap requires its exact actual ingress dependency' USING ERRCODE='23514';END IF;
  IF EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE a.tenant_id=NEW.tenant_id AND a.principal_id=NEW.principal_id AND a.region=NEW.region AND a.instance_id=NEW.instance_id AND a.branch_id=NEW.branch_id AND a.source_id=NEW.configuration_source_id) THEN RAISE EXCEPTION 'Behavior configuration cannot become acquired world knowledge' USING ERRCODE='23514';END IF;
  FOREACH permission_name IN ARRAY ARRAY['metadata.read','generation.use','private_body.read'] LOOP
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.source_id=NEW.configuration_source_id AND x.source_revision=1 AND x.observer_id=NEW.observer_id AND x.purpose='character_response' AND x.permission=permission_name AND x.valid_until=NEW.expires_at) THEN RAISE EXCEPTION 'Bootstrap requires separate actual own-actor permissions' USING ERRCODE='23514';END IF;
  END LOOP;
  IF EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.source_id=NEW.configuration_source_id) THEN RAISE EXCEPTION 'Private bootstrap cannot be publicly disclosed' USING ERRCODE='23514';END IF;
  FOR item IN SELECT * FROM jsonb_array_elements(NEW.initial_knowledge_sources) LOOP
   IF jsonb_typeof(item) IS DISTINCT FROM 'object' OR NOT item ?& ARRAY['sourceId','sourceRevision','contentHash','governanceRevision'] OR jsonb_typeof(item->'sourceId') IS DISTINCT FROM 'string' OR jsonb_typeof(item->'sourceRevision') IS DISTINCT FROM 'number' OR jsonb_typeof(item->'contentHash') IS DISTINCT FROM 'string' OR jsonb_typeof(item->'governanceRevision') IS DISTINCT FROM 'object' OR (item-ARRAY['sourceId','sourceRevision','contentHash','governanceRevision'])<>'{}'::jsonb THEN RAISE EXCEPTION 'Initial knowledge must name exact typed actual source refs' USING ERRCODE='23514';END IF;
   source_name=item->>'sourceId';
   IF dreamecho_memory.is_character_bootstrap_source(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,source_name) THEN RAISE EXCEPTION 'Behavior source is not acquired initial knowledge' USING ERRCODE='23514';END IF;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.source_id=source_name AND x.revision=(item->>'sourceRevision')::bigint AND x.content_hash=item->>'contentHash' AND x.source_kind<>'content_playtest_projection' AND dreamecho_memory.source_readable(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE a.tenant_id=NEW.tenant_id AND a.principal_id=NEW.principal_id AND a.region=NEW.region AND a.instance_id=NEW.instance_id AND a.branch_id=NEW.branch_id AND a.source_id=source_name AND a.source_revision=(item->>'sourceRevision')::bigint AND a.observer_id=NEW.observer_id AND a.purpose='character_response' AND a.acquisition_kind='INITIAL' AND a.observation_id IS NOT NULL) THEN RAISE EXCEPTION 'Knowledge declaration cannot replace real initial acquisition' USING ERRCODE='23514';END IF;
   FOREACH permission_name IN ARRAY ARRAY['metadata.read','generation.use','private_body.read'] LOOP
    IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.source_id=source_name AND x.source_revision=(item->>'sourceRevision')::bigint AND x.observer_id=NEW.observer_id AND x.purpose='character_response' AND x.permission=permission_name AND x.valid_until>clock_timestamp()) THEN RAISE EXCEPTION 'Initial knowledge lacks current actual permission' USING ERRCODE='23514';END IF;
   END LOOP;
  END LOOP;
 EXCEPTION WHEN OTHERS THEN PERFORM set_config('dreamecho.observer_id',prior,true);RAISE;
 END;
 PERFORM set_config('dreamecho.observer_id',prior,true);RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER character_bootstrap_closed AFTER INSERT ON dreamecho_memory.character_bootstrap_bindings DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_character_bootstrap();
CREATE FUNCTION dreamecho_memory.no_bootstrap_acquisition() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_memory.is_character_bootstrap_source(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id) THEN RAISE EXCEPTION 'Behavior is configuration, not acquisition' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER no_bootstrap_acquisition AFTER INSERT ON dreamecho_memory.acquisitions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.no_bootstrap_acquisition();
REVOKE ALL ON FUNCTION dreamecho_memory.bootstrap_no_author_notes(jsonb),dreamecho_memory.bootstrap_behavior_keys(jsonb),dreamecho_memory.close_character_bootstrap(),dreamecho_memory.no_bootstrap_acquisition() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.bootstrap_no_author_notes(jsonb),dreamecho_memory.bootstrap_behavior_keys(jsonb) TO dreamecho_core;
CREATE OR REPLACE FUNCTION dreamecho_memory.guard_ingress_body() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s dreamecho_memory.sources%ROWTYPE;
BEGIN
 SELECT * INTO s FROM dreamecho_memory.sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
 IF s.source_kind='content_playtest_projection' AND jsonb_typeof(NEW.body::jsonb->'schemaVersion')='string' AND NEW.body::jsonb->>'schemaVersion'='5' AND jsonb_typeof(NEW.body::jsonb->'compilerPolicy')='string' AND NEW.body::jsonb->>'compilerPolicy'='dreamecho.private_playtest.public_projection.v5' THEN
  IF NEW.observer_id IS NOT NULL OR NEW.source_revision<>1 OR octet_length(NEW.body)>262144 OR 'sha256:'||encode(sha256(convert_to(NEW.body,'UTF8')),'hex')<>s.content_hash THEN RAISE EXCEPTION 'V5 full source bytes cannot change identity' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 IF s.source_kind='content_playtest_projection' AND (NEW.observer_id IS NOT NULL OR NEW.source_revision<>1 OR octet_length(NEW.body)>65536 OR 'sha256:'||encode(sha256(convert_to(NEW.body,'UTF8')),'hex')<>s.content_hash) THEN RAISE EXCEPTION 'Content ingress bytes cannot change identity' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
RESET ROLE;
