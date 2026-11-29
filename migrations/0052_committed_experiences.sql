-- Committed public experiences are witnessed events, never configuration or
-- inferred real-account facts. All metadata is branch/observer scoped.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_world.committed_experience_snapshots(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 world_revision dreamecho_identity.safe_counter NOT NULL CHECK(world_revision>0),
 scene_id dreamecho_identity.opaque_id NOT NULL CHECK(scene_id ~ '^de_scene_[0-9a-hjkmnp-tv-z]{26}$'),
 present_character_ids text[] NOT NULL CHECK(cardinality(present_character_ids) BETWEEN 1 AND 32),
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,world_revision),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches
);
ALTER TABLE dreamecho_world.committed_experience_snapshots ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_world.committed_experience_snapshots FORCE ROW LEVEL SECURITY;
CREATE POLICY snapshot_read ON dreamecho_world.committed_experience_snapshots FOR SELECT TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY snapshot_trigger_write ON dreamecho_world.committed_experience_snapshots FOR INSERT TO dreamecho_migration_owner WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY experience_scene_owner_metadata ON dreamecho_world.runtime_scenes FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY experience_roster_owner_metadata ON dreamecho_world.runtime_characters FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
GRANT SELECT ON dreamecho_world.committed_experience_snapshots TO dreamecho_core;
REVOKE ALL ON dreamecho_world.committed_experience_snapshots FROM PUBLIC,dreamecho_runtime;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.committed_experience_snapshots FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

-- This trigger runs before Commit changes runtime_scenes/characters. A caller
-- cannot supply the historical audience or widen it to a future scene/catalog.
CREATE FUNCTION dreamecho_world.capture_experience_before_state() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE sc text; actors text[];
BEGIN
 IF NEW.revision=OLD.revision THEN RETURN NEW;END IF;
 IF NEW.revision<>OLD.revision+1 OR NOT coalesce(dreamecho_operations.context_matches(OLD.tenant_id,OLD.principal_id,OLD.region) AND dreamecho_operations.object_matches(OLD.instance_id,OLD.branch_id),false) THEN RETURN NEW;END IF;
 SELECT scene_id INTO sc FROM dreamecho_world.runtime_scenes WHERE tenant_id=OLD.tenant_id AND principal_id=OLD.principal_id AND region=OLD.region AND instance_id=OLD.instance_id AND branch_id=OLD.branch_id;
 SELECT array_agg(character_id::text ORDER BY character_id COLLATE "C") INTO actors FROM dreamecho_world.runtime_characters WHERE tenant_id=OLD.tenant_id AND principal_id=OLD.principal_id AND region=OLD.region AND instance_id=OLD.instance_id AND branch_id=OLD.branch_id AND present;
 IF sc IS NULL OR coalesce(cardinality(actors),0) NOT BETWEEN 1 AND 32 THEN RETURN NEW;END IF;
 INSERT INTO dreamecho_world.committed_experience_snapshots(tenant_id,principal_id,region,instance_id,branch_id,world_revision,scene_id,present_character_ids) VALUES(OLD.tenant_id,OLD.principal_id,OLD.region,OLD.instance_id,OLD.branch_id,NEW.revision,sc,actors) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION dreamecho_world.capture_experience_before_state() FROM PUBLIC,dreamecho_core,dreamecho_runtime;
CREATE TRIGGER capture_experience_before_state BEFORE UPDATE OF revision ON dreamecho_world.branches FOR EACH ROW EXECUTE FUNCTION dreamecho_world.capture_experience_before_state();

-- Memory owns the attachment of an already admitted input to its real run.
-- This does not create World observations or accept caller-supplied origins.
CREATE FUNCTION dreamecho_memory.bind_committed_experience_origin(t text,p text,r text,i text,b text,turn_key text,run_key text,source_key text) RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE kind text;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false) THEN RAISE EXCEPTION 'Experience origin scope mismatch' USING ERRCODE='42501';END IF;
 SELECT source_kind INTO kind FROM dreamecho_memory.sources WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=source_key AND observer_id IS NULL AND dreamecho_memory.source_readable(t,p,r,i,b,source_key);
 IF kind='message' AND EXISTS(SELECT 1 FROM dreamecho_interaction.turn_admissions a WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.instance_id=i AND a.branch_id=b AND a.turn_id=turn_key AND a.run_id=run_key AND a.input_source_id=source_key) THEN
  INSERT INTO dreamecho_memory.source_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,turn_id,run_id) VALUES(t,p,r,i,b,source_key,NULL,turn_key,run_key) ON CONFLICT DO NOTHING;
 ELSIF kind IS DISTINCT FROM 'delivery' THEN RAISE EXCEPTION 'Experience origin requires the exact accepted input or approved delivery' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_origins o WHERE o.tenant_id=t AND o.principal_id=p AND o.region=r AND o.instance_id=i AND o.branch_id=b AND o.source_id=source_key AND o.observer_id IS NULL AND o.turn_id=turn_key AND o.run_id=run_key) THEN RAISE EXCEPTION 'Existing experience origin does not match the actual run' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_memory.source_commitments(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,turn_id,run_id) VALUES(t,p,r,i,b,source_key,NULL,turn_key,run_key) ON CONFLICT DO NOTHING;
END $$;
GRANT EXECUTE ON FUNCTION dreamecho_memory.bind_committed_experience_origin(text,text,text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.bind_committed_experience_origin(text,text,text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime;

ALTER TABLE dreamecho_world.observations ADD UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,observation_id,event_id,observer_id,source_id,source_revision);
CREATE TABLE dreamecho_world.committed_experience_observations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 observation_id dreamecho_identity.opaque_id NOT NULL CHECK(observation_id ~ '^de_observation_[0-9a-hjkmnp-tv-z]{26}$'),
 observer_id dreamecho_identity.opaque_id NOT NULL CHECK(observer_id ~ '^de_character_[0-9a-hjkmnp-tv-z]{26}$'),
 event_id dreamecho_identity.opaque_id NOT NULL CHECK(event_id ~ '^de_event_[0-9a-hjkmnp-tv-z]{26}$'),
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 scene_id dreamecho_identity.opaque_id NOT NULL,source_id dreamecho_identity.opaque_id NOT NULL,
 source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision>0),content_hash dreamecho_identity.digest NOT NULL,
 experience_kind text NOT NULL CHECK(experience_kind IN('player_input','approved_delivery')),
 world_revision dreamecho_identity.safe_counter NOT NULL CHECK(world_revision>0),event_sequence dreamecho_identity.safe_counter NOT NULL CHECK(event_sequence>0),
 occurred_at timestamptz NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,event_id,observer_id,experience_kind),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,world_revision) REFERENCES dreamecho_world.committed_experience_snapshots,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id,event_id,observer_id,source_id,source_revision) REFERENCES dreamecho_world.observations(tenant_id,principal_id,region,instance_id,branch_id,observation_id,event_id,observer_id,source_id,source_revision),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id) REFERENCES dreamecho_memory.source_commitments(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.commit_receipts DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_world.committed_experience_observations ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_world.committed_experience_observations FORCE ROW LEVEL SECURITY;
CREATE POLICY experience_scope ON dreamecho_world.committed_experience_observations TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
GRANT SELECT,INSERT ON dreamecho_world.committed_experience_observations TO dreamecho_core;
REVOKE ALL ON dreamecho_world.committed_experience_observations FROM PUBLIC,dreamecho_runtime;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.committed_experience_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_world.guard_committed_experience() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE snap dreamecho_world.committed_experience_snapshots%ROWTYPE; ev dreamecho_world.events%ROWTYPE; src dreamecho_memory.sources%ROWTYPE;
BEGIN
 SELECT * INTO snap FROM dreamecho_world.committed_experience_snapshots WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND world_revision=NEW.world_revision;
 SELECT * INTO ev FROM dreamecho_world.events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND event_id=NEW.event_id;
 SELECT * INTO src FROM dreamecho_memory.sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id;
 IF snap.creation_xid IS DISTINCT FROM pg_current_xact_id() OR NEW.creation_xid IS DISTINCT FROM pg_current_xact_id() OR snap.scene_id IS DISTINCT FROM NEW.scene_id OR NOT coalesce(NEW.observer_id=ANY(snap.present_character_ids),false)
 OR ev.event_kind IS DISTINCT FROM 'TURN_COMMITTED' OR ev.turn_id IS DISTINCT FROM NEW.turn_id OR ev.run_id IS DISTINCT FROM NEW.run_id OR ev.world_revision IS DISTINCT FROM NEW.world_revision OR ev.event_sequence IS DISTINCT FROM NEW.event_sequence OR ev.occurred_at IS DISTINCT FROM NEW.occurred_at
 OR src.observer_id IS NOT NULL OR src.revision IS DISTINCT FROM NEW.source_revision OR src.content_hash IS DISTINCT FROM NEW.content_hash OR src.source_kind IS DISTINCT FROM (CASE NEW.experience_kind WHEN 'player_input' THEN 'message' ELSE 'delivery' END)
 OR NOT dreamecho_memory.source_readable(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id) THEN RAISE EXCEPTION 'Experience requires the actual committed event, governed source and historical audience' USING ERRCODE='23514';END IF;
 IF NEW.experience_kind='player_input' AND NOT EXISTS(SELECT 1 FROM dreamecho_interaction.turn_admissions a WHERE a.tenant_id=NEW.tenant_id AND a.principal_id=NEW.principal_id AND a.region=NEW.region AND a.instance_id=NEW.instance_id AND a.branch_id=NEW.branch_id AND a.turn_id=NEW.turn_id AND a.run_id=NEW.run_id AND a.input_source_id=NEW.source_id AND a.expected_revision+1=NEW.world_revision) THEN RAISE EXCEPTION 'Input experience requires the exact accepted source' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER experience_guard BEFORE INSERT ON dreamecho_world.committed_experience_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_committed_experience();

CREATE FUNCTION dreamecho_world.close_committed_experience() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE cr dreamecho_interaction.commit_receipts%ROWTYPE; snap dreamecho_world.committed_experience_snapshots%ROWTYPE; plan jsonb; audience jsonb; actors text[];
BEGIN
 SELECT * INTO cr FROM dreamecho_interaction.commit_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id;
 SELECT * INTO snap FROM dreamecho_world.committed_experience_snapshots WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND world_revision=NEW.world_revision;
 SELECT body::jsonb INTO plan FROM dreamecho_memory.source_bodies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=cr.result_source_id AND source_revision=1;
 audience=plan->'audience';
 IF jsonb_typeof(audience->'participantCharacterIds') IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'Experience has no public approved audience' USING ERRCODE='23514';END IF;
 SELECT array_agg(x#>>'{}' ORDER BY x#>>'{}' COLLATE "C") INTO actors FROM jsonb_array_elements(audience->'participantCharacterIds')x WHERE jsonb_typeof(x)='string';
 IF cr.world_revision_after IS DISTINCT FROM NEW.world_revision OR (NEW.experience_kind='approved_delivery' AND cr.result_source_id IS DISTINCT FROM NEW.source_id)
 OR plan->>'turnId' IS DISTINCT FROM NEW.turn_id OR plan->>'runId' IS DISTINCT FROM NEW.run_id OR jsonb_typeof(plan->'worldRevision') IS DISTINCT FROM 'number' OR plan->'worldRevision' IS DISTINCT FROM to_jsonb(NEW.world_revision)
 OR audience->>'kind' IS DISTINCT FROM 'public_scene' OR audience->'scope' IS DISTINCT FROM jsonb_build_object('tenantId',NEW.tenant_id,'instanceId',NEW.instance_id,'branchId',NEW.branch_id) OR audience->>'sceneId' IS DISTINCT FROM NEW.scene_id OR audience->'audienceRevision' IS DISTINCT FROM to_jsonb(NEW.world_revision-1)
 OR actors IS DISTINCT FROM snap.present_character_ids OR cardinality(actors) IS DISTINCT FROM jsonb_array_length(audience->'participantCharacterIds') OR jsonb_typeof(plan->'orderedCues') IS DISTINCT FROM 'array'
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(plan->'orderedCues')q WHERE q->>'type'='dialogue' AND q->'audience' IS DISTINCT FROM audience)
 THEN RAISE EXCEPTION 'Experience must close the actual public presentation and original receipt' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER experience_closed AFTER INSERT ON dreamecho_world.committed_experience_observations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_committed_experience();

CREATE TABLE dreamecho_memory.committed_experience_memories(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 observation_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,
 purpose text NOT NULL CHECK(purpose IN('story_generation','character_response')),
 policy text NOT NULL CHECK(policy='committed_public_experience.v1'),
 group_id dreamecho_identity.opaque_id NOT NULL,memory_id dreamecho_identity.opaque_id NOT NULL,acquisition_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id,purpose,policy),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,memory_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id) REFERENCES dreamecho_world.committed_experience_observations,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,group_id) REFERENCES dreamecho_memory.evidence_groups,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,memory_id,source_id) REFERENCES dreamecho_memory.records(tenant_id,principal_id,region,instance_id,branch_id,memory_id,source_id)
);
ALTER TABLE dreamecho_memory.committed_experience_memories ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.committed_experience_memories FORCE ROW LEVEL SECURITY;
CREATE POLICY experience_memory_scope ON dreamecho_memory.committed_experience_memories TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
GRANT SELECT,INSERT ON dreamecho_memory.committed_experience_memories TO dreamecho_core;
REVOKE ALL ON dreamecho_memory.committed_experience_memories FROM PUBLIC,dreamecho_runtime;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.committed_experience_memories FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_memory.close_experience_memory() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ob dreamecho_world.committed_experience_observations%ROWTYPE; grp dreamecho_memory.evidence_groups%ROWTYPE; mem dreamecho_memory.records%ROWTYPE; previous_observer text; raw text; summary_prefix text;
BEGIN
 previous_observer=coalesce(current_setting('dreamecho.observer_id',true),'');
 IF previous_observer<>'' AND previous_observer<>NEW.observer_id THEN RAISE EXCEPTION 'Deferred experience closure cannot switch a specific observer' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.observer_id',NEW.observer_id,true);
 SELECT * INTO ob FROM dreamecho_world.committed_experience_observations WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND observation_id=NEW.observation_id;
 SELECT * INTO grp FROM dreamecho_memory.evidence_groups WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND group_id=NEW.group_id;
 SELECT * INTO mem FROM dreamecho_memory.records WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND memory_id=NEW.memory_id;
 SELECT body INTO raw FROM dreamecho_memory.source_bodies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id=NEW.source_id AND source_revision=NEW.source_revision;
 summary_prefix=CASE ob.experience_kind WHEN 'player_input' THEN E'Observed player input (roleplay statement, not verified account fact):\n' ELSE E'Observed approved presentation (not independent confirmation of its claims):\n' END;
 IF ob.observer_id IS DISTINCT FROM NEW.observer_id OR ob.source_id IS DISTINCT FROM NEW.source_id OR ob.source_revision IS DISTINCT FROM NEW.source_revision OR grp.observer_id IS NOT NULL OR grp.public IS DISTINCT FROM true OR grp.scene_id IS DISTINCT FROM ob.scene_id OR grp.purpose IS DISTINCT FROM NEW.purpose
 OR mem.layer IS DISTINCT FROM 'L3' OR mem.observer_id IS DISTINCT FROM NEW.observer_id OR mem.source_revision IS DISTINCT FROM NEW.source_revision OR mem.projection#>>'{body,schemaVersion}' IS DISTINCT FROM '2' OR mem.projection#>'{body,evidenceGroups}' IS DISTINCT FROM jsonb_build_array(NEW.group_id)
 OR mem.projection#>>'{body,observationId}' IS DISTINCT FROM NEW.observation_id OR mem.projection#>>'{body,acquisitionId}' IS DISTINCT FROM NEW.acquisition_id
 OR raw IS NULL OR grp.components#>>'{claim,text}' IS DISTINCT FROM raw OR grp.components#>>'{claim,role}' IS DISTINCT FROM 'claim'
 OR grp.components#>>'{claim,source,sourceId}' IS DISTINCT FROM NEW.source_id OR grp.components#>'{claim,source,sourceRevision}' IS DISTINCT FROM to_jsonb(NEW.source_revision) OR grp.components#>>'{claim,source,contentHash}' IS DISTINCT FROM ob.content_hash
 OR grp.components#>'{claim,eventSequence}' IS DISTINCT FROM to_jsonb(ob.event_sequence)
 OR mem.subject_kind IS DISTINCT FROM 'CHARACTER' OR mem.subject_id IS DISTINCT FROM NEW.observer_id OR mem.evidence_status IS DISTINCT FROM 'claimed' OR mem.projection#>>'{body,eventSummary}' IS DISTINCT FROM summary_prefix||raw
 OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE a.tenant_id=NEW.tenant_id AND a.principal_id=NEW.principal_id AND a.region=NEW.region AND a.instance_id=NEW.instance_id AND a.branch_id=NEW.branch_id AND a.record_id=NEW.acquisition_id AND a.observer_id=NEW.observer_id AND a.source_id=NEW.source_id AND a.source_revision=NEW.source_revision AND a.observation_id=NEW.observation_id AND a.purpose=NEW.purpose AND a.acquisition_kind='OBSERVED' AND a.event_sequence=ob.event_sequence AND a.acquired_at=ob.occurred_at)
 THEN RAISE EXCEPTION 'Episodic memory requires its whole evidence group and exact witnessed acquisition' USING ERRCODE='23514';END IF;
 PERFORM set_config('dreamecho.observer_id',previous_observer,true);
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER experience_memory_closed AFTER INSERT ON dreamecho_memory.committed_experience_memories DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_experience_memory();
GRANT EXECUTE ON FUNCTION dreamecho_world.guard_committed_experience(),dreamecho_world.close_committed_experience(),dreamecho_memory.close_experience_memory() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_world.guard_committed_experience(),dreamecho_world.close_committed_experience(),dreamecho_memory.close_experience_memory() FROM PUBLIC,dreamecho_runtime;
RESET ROLE;
