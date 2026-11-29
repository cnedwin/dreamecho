-- Real PLAYER-owned source ingress. External Content origin is not a borrowed
-- AUTHOR Memory certificate. No non-turn launch is disguised as a run or event.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_memory.sources DROP CONSTRAINT sources_source_kind_check;
ALTER TABLE dreamecho_memory.sources ADD CONSTRAINT sources_source_kind_check CHECK(source_kind IN('message','event','memory','delivery','stream','checkpoint','translation','tts','image','export','context','profile','asset','content_playtest_projection'));
CREATE TABLE dreamecho_memory.content_ingress_origins(
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 source_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 1 CHECK(source_revision=1),
 grant_author_principal_id dreamecho_identity.opaque_id NOT NULL,
 grant_id dreamecho_identity.opaque_id NOT NULL,
 world_version_id dreamecho_identity.opaque_id NOT NULL,
 projection_hash dreamecho_identity.digest NOT NULL,
 content_version dreamecho_identity.digest NOT NULL,
 creation_operation_id dreamecho_identity.opaque_id NOT NULL,
 origin_json jsonb NOT NULL,
 scene_id dreamecho_identity.opaque_id NOT NULL CHECK(scene_id ~ '^de_scene_'),
 first_character_id dreamecho_identity.opaque_id NOT NULL CHECK(first_character_id ~ '^de_character_'),
 second_character_id dreamecho_identity.opaque_id NOT NULL CHECK(second_character_id ~ '^de_character_' AND second_character_id>first_character_id),
 first_observation_id dreamecho_identity.opaque_id NOT NULL CHECK(first_observation_id ~ '^de_observation_'),
 second_observation_id dreamecho_identity.opaque_id NOT NULL CHECK(second_observation_id ~ '^de_observation_' AND second_observation_id<>first_observation_id),
 imported_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz NOT NULL CHECK(expires_at>imported_at),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id) REFERENCES dreamecho_world.instance_entry_bindings(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,grant_author_principal_id,region,grant_id,principal_id,world_version_id,projection_hash,content_version) REFERENCES dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id,viewer_principal_id,world_version_id,projection_hash,content_version) DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_memory.content_ingress_origins ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.content_ingress_origins FORCE ROW LEVEL SECURITY;
CREATE POLICY actual_player_origin ON dreamecho_memory.content_ingress_origins TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_memory.content_ingress_origins FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_memory.content_ingress_origins TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.content_ingress_origins FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

-- Do not acquire grant locks from inside Memory/RLS. Operations acquires the
-- authority/pair/grant locks first; this MVCC gate also denies cleanup-paused DAGs.
CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text) RETURNS boolean
LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id) AS (SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5)
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection' AND NOT EXISTS(
 SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp() AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
$$;

CREATE FUNCTION dreamecho_memory.ingress_public_observer(t text,p text,r text,i text,b text,s text,o text) RETURNS boolean
LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins x WHERE x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.instance_id=$4 AND x.branch_id=$5 AND x.source_id=$6 AND $7 IN(x.first_character_id,x.second_character_id))
$$;
REVOKE ALL ON FUNCTION dreamecho_memory.ingress_public_observer(text,text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.ingress_public_observer(text,text,text,text,text,text,text) TO dreamecho_core;
-- Only this exact public ingress may install its two real initial observers in
-- the launch transaction. No generic observer or principal switching is added.
DO $narrow_initial$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['acquisitions','source_grants','disclosure_grants'] LOOP
  EXECUTE format('CREATE POLICY ingress_initial_observers ON dreamecho_memory.%I FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_memory.ingress_public_observer(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id))',n);
 END LOOP;
END $narrow_initial$;

CREATE FUNCTION dreamecho_memory.guard_ingress_permission() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.content_ingress_origins%ROWTYPE; kind text;
BEGIN
 SELECT source_kind INTO kind FROM dreamecho_memory.sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
 IF kind IS DISTINCT FROM 'content_playtest_projection' THEN RETURN NEW;END IF;
 SELECT * INTO o FROM dreamecho_memory.content_ingress_origins WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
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
CREATE TRIGGER content_ingress_permission BEFORE INSERT OR UPDATE ON dreamecho_memory.source_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_ingress_permission();
CREATE TRIGGER content_ingress_disclosure BEFORE INSERT OR UPDATE ON dreamecho_memory.disclosure_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_ingress_permission();
CREATE TRIGGER content_ingress_acquisition BEFORE INSERT ON dreamecho_memory.acquisitions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_ingress_permission();

CREATE FUNCTION dreamecho_memory.close_content_ingress() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.content_ingress_origins%ROWTYPE; bind dreamecho_world.instance_entry_bindings%ROWTYPE; g dreamecho_content.private_playtest_grants%ROWTYPE; body text; actor text; purpose_name text; permission_name text;
BEGIN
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
CREATE CONSTRAINT TRIGGER content_ingress_closed AFTER INSERT ON dreamecho_memory.content_ingress_origins DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_content_ingress();
CREATE CONSTRAINT TRIGGER projection_origin_required AFTER INSERT ON dreamecho_memory.sources DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_content_ingress();
CREATE FUNCTION dreamecho_memory.guard_ingress_root() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=NEW.tenant_id AND o.principal_id=NEW.principal_id AND o.region=NEW.region AND o.instance_id=NEW.instance_id AND o.branch_id=NEW.branch_id AND o.source_id=NEW.child_source_id) THEN RAISE EXCEPTION 'An external ingress cannot borrow a Memory parent' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER content_ingress_root BEFORE INSERT ON dreamecho_memory.dependencies FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_ingress_root();
CREATE FUNCTION dreamecho_memory.guard_ingress_body() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s dreamecho_memory.sources%ROWTYPE;
BEGIN
 SELECT * INTO s FROM dreamecho_memory.sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
 IF s.source_kind='content_playtest_projection' AND (NEW.observer_id IS NOT NULL OR NEW.source_revision<>1 OR octet_length(NEW.body)>65536 OR 'sha256:'||encode(sha256(convert_to(NEW.body,'UTF8')),'hex')<>s.content_hash) THEN RAISE EXCEPTION 'Content ingress bytes cannot change identity' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER content_ingress_body BEFORE INSERT OR UPDATE ON dreamecho_memory.source_bodies FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_ingress_body();
REVOKE ALL ON FUNCTION dreamecho_memory.guard_ingress_permission(),dreamecho_memory.close_content_ingress(),dreamecho_memory.guard_ingress_root(),dreamecho_memory.guard_ingress_body() FROM PUBLIC,dreamecho_runtime,dreamecho_core;
RESET ROLE;
