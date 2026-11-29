-- V5 immediate recent-session continuity. Metadata only; no second chat store.
-- All source bodies and evidence components retain original Memory governance.
SET ROLE dreamecho_migration_owner;
-- World publishes only a current-transaction metadata predicate. Neither a GUC
-- nor a Memory intent can manufacture this proof; the underlying certificate,
-- historical roster and immutable V5 entry have their existing World guards.
CREATE FUNCTION dreamecho_world.committed_experience_is_current(t text,p text,r text,i text,b text,ob text,actor text,s text,rev bigint,h text)RETURNS boolean
LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)AND dreamecho_operations.observer_matches(actor),false)
 AND EXISTS(SELECT 1 FROM dreamecho_world.committed_experience_observations x JOIN dreamecho_world.committed_experience_snapshots snap USING(tenant_id,principal_id,region,instance_id,branch_id,world_revision)JOIN dreamecho_world.instance_entry_bindings entry USING(tenant_id,principal_id,region,instance_id,branch_id)
 WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.observation_id,x.observer_id,x.source_id,x.source_revision,x.content_hash)=(t,p,r,i,b,ob,actor,s,rev,h)
 AND x.creation_xid=pg_current_xact_id()AND snap.creation_xid=pg_current_xact_id()AND x.scene_id=snap.scene_id AND actor=ANY(snap.present_character_ids)
 AND entry.entry_kind='private_playtest'AND entry.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5')
$$;
REVOKE ALL ON FUNCTION dreamecho_world.committed_experience_is_current(text,text,text,text,text,text,text,text,bigint,text)FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_world.committed_experience_is_current(text,text,text,text,text,text,text,text,bigint,text)TO dreamecho_core;

-- Bodyless, permanent first-acquisition identity. It confers no permission.
-- Its deferred closure forbids an incomplete four-row authorization set;
-- its unique source/observer/purpose key survives grant expiry/deletion.
CREATE TABLE dreamecho_memory.recent_first_acquisitions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 observation_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,purpose text NOT NULL CHECK(purpose IN('story_generation','character_response')),
 source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision>0),content_hash dreamecho_identity.digest NOT NULL,
 event_sequence dreamecho_identity.safe_counter NOT NULL CHECK(event_sequence>0),occurred_at timestamptz NOT NULL,
 acquisition_id dreamecho_identity.opaque_id NOT NULL,metadata_grant_id dreamecho_identity.opaque_id NOT NULL,generation_grant_id dreamecho_identity.opaque_id NOT NULL,private_grant_id dreamecho_identity.opaque_id NOT NULL,disclosure_grant_id dreamecho_identity.opaque_id NOT NULL,
 permission_epoch dreamecho_identity.safe_counter NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,purpose),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,observer_id,purpose),
 CHECK(metadata_grant_id<>generation_grant_id AND metadata_grant_id<>private_grant_id AND generation_grant_id<>private_grant_id AND disclosure_grant_id<>metadata_grant_id AND disclosure_grant_id<>generation_grant_id AND disclosure_grant_id<>private_grant_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision)REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision)
);
ALTER TABLE dreamecho_memory.recent_first_acquisitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.recent_first_acquisitions FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_memory.recent_first_acquisitions TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND dreamecho_operations.observer_matches(observer_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND dreamecho_operations.observer_matches(observer_id));
GRANT SELECT,INSERT ON dreamecho_memory.recent_first_acquisitions TO dreamecho_core;
REVOKE ALL ON dreamecho_memory.recent_first_acquisitions FROM PUBLIC,dreamecho_runtime;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.recent_first_acquisitions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_memory.recent_first_acquisition_current(a dreamecho_memory.recent_first_acquisitions)RETURNS boolean
LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT a.creation_xid=pg_current_xact_id()
 AND dreamecho_world.committed_experience_is_current(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.observation_id,a.observer_id,a.source_id,a.source_revision,a.content_hash)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)AND g.read_ready AND g.generation_ready)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions p WHERE(p.tenant_id,p.principal_id,p.region,p.instance_id,p.branch_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)AND p.active AND(p.source_id=a.source_id OR p.facet='*'))
 AND EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id,s.revision,s.content_hash)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.source_revision,a.content_hash)AND s.observer_id IS NULL AND s.source_kind IN('message','delivery')AND dreamecho_memory.source_readable(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id))
 -- Includes deleted legacy permissions. A later observation cannot resurrect
 -- rights that were already revoked, even if every grant row was deleted.
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_changes c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.source_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)AND c.change_kind='PERMISSION')
$$;
CREATE FUNCTION dreamecho_memory.guard_recent_first_acquisition()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE cert record;
BEGIN
 PERFORM 1 FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)FOR SHARE;
 PERFORM 1 FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id)FOR UPDATE;
 IF dreamecho_memory.recent_first_acquisition_current(NEW::dreamecho_memory.recent_first_acquisitions)IS DISTINCT FROM true THEN RAISE EXCEPTION 'First acquisition requires an actual current World V5 certificate and current purpose gate' USING ERRCODE='23514';END IF;
 SELECT * INTO cert FROM dreamecho_world.read_committed_experience_certificate(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.observation_id,NEW.observer_id);
 IF NOT FOUND OR(cert.source_id,cert.source_revision,cert.content_hash,cert.event_sequence,cert.occurred_at)IS DISTINCT FROM(NEW.source_id,NEW.source_revision,NEW.content_hash,NEW.event_sequence,NEW.occurred_at)THEN RAISE EXCEPTION 'Exact actual first acquisition required' USING ERRCODE='23514';END IF;
 IF NEW.permission_epoch IS DISTINCT FROM(SELECT coalesce(max(c.sequence)FILTER(WHERE c.change_kind='PERMISSION'),0)FROM dreamecho_memory.source_changes c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id))THEN RAISE EXCEPTION 'First permission epoch must match current governed scope' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.source_revision,NEW.observer_id,NEW.purpose))
 OR EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.source_revision,NEW.observer_id,NEW.purpose))
 OR EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.source_revision,NEW.observer_id,NEW.purpose))
 THEN RAISE EXCEPTION 'First acquisition cannot replace existing or revoked permissions/acquisitions' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER first_actual BEFORE INSERT ON dreamecho_memory.recent_first_acquisitions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_recent_first_acquisition();

CREATE FUNCTION dreamecho_memory.recent_first_acquisition_complete(a dreamecho_memory.recent_first_acquisitions)RETURNS boolean
LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.record_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.observation_id,x.event_sequence,x.acquired_at)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.acquisition_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.observation_id,a.event_sequence,a.occurred_at)AND x.acquisition_kind='OBSERVED')
 AND(SELECT count(*)FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose,g.permission_epoch)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.permission_epoch)AND g.valid_until='infinity'::timestamptz AND((g.record_id=a.metadata_grant_id AND g.permission='metadata.read')OR(g.record_id=a.generation_grant_id AND g.permission='generation.use')OR(g.record_id=a.private_grant_id AND g.permission='private_body.read')))=3
 AND EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.record_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.disclosure_grant_id,a.source_id,a.source_revision,a.observer_id,a.purpose)AND g.audience_kind='PUBLIC'AND g.audience_id IS NULL AND g.valid_until='infinity'::timestamptz)
$$;
CREATE FUNCTION dreamecho_memory.close_recent_first_acquisition()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_memory.recent_first_acquisition_current(NEW::dreamecho_memory.recent_first_acquisitions)IS DISTINCT FROM true OR dreamecho_memory.recent_first_acquisition_complete(NEW::dreamecho_memory.recent_first_acquisitions)IS DISTINCT FROM true THEN RAISE EXCEPTION 'First acquisition requires its exact complete four permission rows and actual acquisition' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER first_acquisition_closed AFTER INSERT ON dreamecho_memory.recent_first_acquisitions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_recent_first_acquisition();

-- The first set may be inserted only once, in the real certificate's TxB. The
-- permanent marker makes a missing/expired row fail closed on every later try.
CREATE FUNCTION dreamecho_memory.guard_recent_permission_insert()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_memory.recent_first_acquisitions%ROWTYPE; exact boolean;
BEGIN
 SELECT * INTO a FROM dreamecho_memory.recent_first_acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.source_revision,NEW.observer_id,NEW.purpose);
 IF NOT FOUND THEN RETURN NEW;END IF;
 IF TG_OP='UPDATE'THEN
  IF NEW.valid_until>OLD.valid_until THEN RAISE EXCEPTION 'Recent permission expiry/revocation cannot be extended or restored' USING ERRCODE='23514';END IF;
  RETURN NEW;
 END IF;
 IF TG_TABLE_NAME='acquisitions'THEN
  exact=(NEW.record_id,NEW.observation_id,NEW.event_sequence,NEW.acquired_at,NEW.acquisition_kind)IS NOT DISTINCT FROM(a.acquisition_id,a.observation_id,a.event_sequence,a.occurred_at,'OBSERVED'::text);
 ELSIF TG_TABLE_NAME='source_grants'THEN
  exact=NEW.valid_until='infinity'::timestamptz AND NEW.permission_epoch=a.permission_epoch AND((NEW.record_id=a.metadata_grant_id AND NEW.permission='metadata.read')OR(NEW.record_id=a.generation_grant_id AND NEW.permission='generation.use')OR(NEW.record_id=a.private_grant_id AND NEW.permission='private_body.read'));
 ELSE exact=NEW.record_id=a.disclosure_grant_id AND NEW.valid_until='infinity'::timestamptz AND NEW.audience_kind='PUBLIC'AND NEW.audience_id IS NULL;
 END IF;
 IF NOT coalesce(exact,false)OR dreamecho_memory.recent_first_acquisition_current(a)IS DISTINCT FROM true THEN RAISE EXCEPTION 'Recent first permission/acquisition cannot be recreated or widened' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME<>'acquisitions'AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.record_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.observation_id,x.event_sequence,x.acquired_at)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.acquisition_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.observation_id,a.event_sequence,a.occurred_at)AND x.acquisition_kind='OBSERVED')THEN RAISE EXCEPTION 'Actual first acquisition required before permission INSERT' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER recent_first_permission BEFORE INSERT ON dreamecho_memory.source_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_recent_permission_insert();
CREATE TRIGGER recent_first_disclosure BEFORE INSERT ON dreamecho_memory.disclosure_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_recent_permission_insert();
CREATE TRIGGER recent_first_observation BEFORE INSERT ON dreamecho_memory.acquisitions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_recent_permission_insert();
CREATE TRIGGER recent_permission_narrowing BEFORE UPDATE ON dreamecho_memory.source_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_recent_permission_insert();
CREATE TRIGGER recent_disclosure_narrowing BEFORE UPDATE ON dreamecho_memory.disclosure_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_recent_permission_insert();

-- Preserve every original invalidation path. Only the exact first INSERTs
-- authorized above describe acquisition metadata instead of permission loss.
CREATE OR REPLACE FUNCTION dreamecho_memory.track_source_change()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE item record;kind text;observer_key text;a dreamecho_memory.recent_first_acquisitions%ROWTYPE;
BEGIN
 IF TG_OP='DELETE'THEN item=OLD;ELSE item=NEW;END IF;
 IF TG_TABLE_NAME='sources'THEN kind=item.lifecycle;observer_key=item.observer_id;
 ELSE
  CASE TG_TABLE_NAME WHEN 'acquisitions'THEN kind='ACQUISITION';WHEN 'records'THEN kind='MEMORY';WHEN 'evidence_group_sources'THEN kind='MEMORY';WHEN 'profile_facts'THEN kind='PROFILE';ELSE kind='PERMISSION';END CASE;
  IF TG_OP='INSERT'AND TG_TABLE_NAME IN('source_grants','disclosure_grants')THEN
   SELECT * INTO a FROM dreamecho_memory.recent_first_acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose)=(item.tenant_id,item.principal_id,item.region,item.instance_id,item.branch_id,item.source_id,item.source_revision,item.observer_id,item.purpose);
   IF FOUND AND dreamecho_memory.recent_first_acquisition_current(a)AND EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.record_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.observation_id,x.event_sequence,x.acquired_at)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.acquisition_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.observation_id,a.event_sequence,a.occurred_at)AND x.acquisition_kind='OBSERVED')THEN
    IF TG_TABLE_NAME='source_grants'THEN
     IF item.valid_until='infinity'::timestamptz AND item.permission_epoch=a.permission_epoch AND((item.record_id=a.metadata_grant_id AND item.permission='metadata.read')OR(item.record_id=a.generation_grant_id AND item.permission='generation.use')OR(item.record_id=a.private_grant_id AND item.permission='private_body.read'))THEN kind='ACQUISITION';END IF;
    ELSIF item.record_id=a.disclosure_grant_id AND item.valid_until='infinity'::timestamptz AND item.audience_kind='PUBLIC'AND item.audience_id IS NULL THEN kind='ACQUISITION';END IF;
   END IF;
  END IF;
  SELECT observer_id INTO observer_key FROM dreamecho_memory.sources s WHERE s.tenant_id=item.tenant_id AND s.principal_id=item.principal_id AND s.region=item.region AND s.instance_id=item.instance_id AND s.branch_id=item.branch_id AND s.source_id=item.source_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'Source is unavailable in the current scope' USING ERRCODE='42501';END IF;
 END IF;
 INSERT INTO dreamecho_memory.source_changes(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,change_kind)VALUES(item.tenant_id,item.principal_id,item.region,item.instance_id,item.branch_id,item.source_id,observer_key,kind);
 IF TG_OP='DELETE'THEN RETURN OLD;ELSE RETURN NEW;END IF;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.recent_first_acquisition_current(dreamecho_memory.recent_first_acquisitions),dreamecho_memory.recent_first_acquisition_complete(dreamecho_memory.recent_first_acquisitions),dreamecho_memory.guard_recent_first_acquisition(),dreamecho_memory.close_recent_first_acquisition(),dreamecho_memory.guard_recent_permission_insert()FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.recent_first_acquisition_current(dreamecho_memory.recent_first_acquisitions),dreamecho_memory.recent_first_acquisition_complete(dreamecho_memory.recent_first_acquisitions),dreamecho_memory.guard_recent_first_acquisition(),dreamecho_memory.close_recent_first_acquisition(),dreamecho_memory.guard_recent_permission_insert()TO dreamecho_core;

CREATE TABLE dreamecho_memory.recent_session_admissions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 observation_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,
 purpose text NOT NULL CHECK(purpose IN('story_generation','character_response')),
 policy text NOT NULL CHECK(policy='committed_recent_session.v1'),permission_policy text NOT NULL CHECK(permission_policy='committed_public_experience.v1'),
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,event_id dreamecho_identity.opaque_id NOT NULL,scene_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision>0),content_hash dreamecho_identity.digest NOT NULL,
 experience_kind text NOT NULL CHECK(experience_kind IN('player_input','approved_delivery')),event_sequence dreamecho_identity.safe_counter NOT NULL CHECK(event_sequence>0),world_revision dreamecho_identity.safe_counter NOT NULL CHECK(world_revision>0),occurred_at timestamptz NOT NULL,
 acquisition_id dreamecho_identity.opaque_id NOT NULL,metadata_grant_id dreamecho_identity.opaque_id NOT NULL,generation_grant_id dreamecho_identity.opaque_id NOT NULL,private_grant_id dreamecho_identity.opaque_id NOT NULL,disclosure_grant_id dreamecho_identity.opaque_id NOT NULL,
 state text NOT NULL CHECK(state IN('ADMITTED','WHOLE_GROUP_EXCLUDED')),group_id dreamecho_identity.opaque_id,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,purpose,policy),
 CHECK((state='ADMITTED')=(group_id IS NOT NULL)),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id)REFERENCES dreamecho_world.observations,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_interaction.commit_receipts DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision)REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,acquisition_id)REFERENCES dreamecho_memory.acquisitions,
 -- Grant IDs are historical metadata, not FK pins on deletable permissions.
 -- guard_recent_session_admission verifies all four rows at first insertion;
 -- later revocation/deletion must continue to succeed and invalidate reads.
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,group_id)REFERENCES dreamecho_memory.evidence_groups
);
CREATE INDEX recent_session_actor_time ON dreamecho_memory.recent_session_admissions(tenant_id,principal_id,region,instance_id,branch_id,observer_id,purpose,occurred_at DESC,observation_id)WHERE state='ADMITTED';
CREATE INDEX recent_session_group ON dreamecho_memory.recent_session_admissions(tenant_id,principal_id,region,instance_id,branch_id,group_id,observer_id,purpose);
ALTER TABLE dreamecho_memory.recent_session_admissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.recent_session_admissions FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_memory.recent_session_admissions TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND dreamecho_operations.observer_matches(observer_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND dreamecho_operations.observer_matches(observer_id));
GRANT SELECT,INSERT ON dreamecho_memory.recent_session_admissions TO dreamecho_core;
REVOKE ALL ON dreamecho_memory.recent_session_admissions FROM PUBLIC,dreamecho_runtime;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.recent_session_admissions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_memory.guard_recent_session_admission()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE cert record;
BEGIN
 SELECT * INTO cert FROM dreamecho_world.read_committed_experience_certificate(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.observation_id,NEW.observer_id);
 IF NOT FOUND OR(cert.observation_id,cert.observer_id,cert.scene_id,cert.turn_id,cert.run_id,cert.event_id,cert.experience_kind,cert.source_id,cert.source_revision,cert.content_hash,cert.event_sequence,cert.world_revision,cert.occurred_at)IS DISTINCT FROM(NEW.observation_id,NEW.observer_id,NEW.scene_id,NEW.turn_id,NEW.run_id,NEW.event_id,NEW.experience_kind,NEW.source_id,NEW.source_revision,NEW.content_hash,NEW.event_sequence,NEW.world_revision,NEW.occurred_at)THEN RAISE EXCEPTION 'Actual World observation certificate required' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.recent_first_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.observation_id,a.observer_id,a.purpose,a.source_id,a.source_revision,a.content_hash,a.acquisition_id,a.metadata_grant_id,a.generation_grant_id,a.private_grant_id,a.disclosure_grant_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.observation_id,NEW.observer_id,NEW.purpose,NEW.source_id,NEW.source_revision,NEW.content_hash,NEW.acquisition_id,NEW.metadata_grant_id,NEW.generation_grant_id,NEW.private_grant_id,NEW.disclosure_grant_id)AND dreamecho_memory.recent_first_acquisition_complete(a))THEN RAISE EXCEPTION 'Admission requires its complete certified first acquisition' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)AND g.read_ready AND g.generation_ready)OR EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions p WHERE(p.tenant_id,p.principal_id,p.region,p.instance_id,p.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)AND p.active AND(p.source_id=NEW.source_id OR p.facet='*'))THEN RAISE EXCEPTION 'Current recent-session purpose gate required' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id,s.revision,s.content_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.source_revision,NEW.content_hash)AND s.observer_id IS NULL AND s.source_kind=CASE WHEN NEW.experience_kind='player_input'THEN 'message'ELSE 'delivery'END AND dreamecho_memory.source_readable(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id))THEN RAISE EXCEPTION 'Current public original source required' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.record_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.observation_id,a.event_sequence,a.acquired_at)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.acquisition_id,NEW.source_id,NEW.source_revision,NEW.observer_id,NEW.purpose,NEW.observation_id,NEW.event_sequence,NEW.occurred_at)AND a.acquisition_kind='OBSERVED')THEN RAISE EXCEPTION 'Exact actual acquisition required' USING ERRCODE='23514';END IF;
 IF(SELECT count(*)FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.source_revision,NEW.observer_id,NEW.purpose)AND g.valid_until='infinity'::timestamptz AND((g.record_id=NEW.metadata_grant_id AND g.permission='metadata.read')OR(g.record_id=NEW.generation_grant_id AND g.permission='generation.use')OR(g.record_id=NEW.private_grant_id AND g.permission='private_body.read')))<>3 THEN RAISE EXCEPTION 'Exact versioned permission rows required' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.record_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.disclosure_grant_id,NEW.source_id,NEW.source_revision,NEW.observer_id,NEW.purpose)AND g.audience_kind='PUBLIC'AND g.audience_id IS NULL AND g.valid_until='infinity'::timestamptz)THEN RAISE EXCEPTION 'Exact public disclosure required' USING ERRCODE='23514';END IF;
 IF NEW.group_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_groups g JOIN dreamecho_memory.evidence_group_sources e USING(tenant_id,principal_id,region,instance_id,branch_id,group_id)WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.group_id,g.scene_id,g.purpose,g.valid_from)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.group_id,NEW.scene_id,NEW.purpose,NEW.occurred_at)AND g.public AND g.observer_id IS NULL AND 'sha256:'||encode(public.digest(g.components->'claim'->>'text','sha256'),'hex')=NEW.content_hash AND char_length(g.components->'claim'->>'text') BETWEEN 1 AND 16384 AND e.source_id=NEW.source_id AND e.source_revision=NEW.source_revision)THEN RAISE EXCEPTION 'Whole source-bound session group required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER recent_actual BEFORE INSERT ON dreamecho_memory.recent_session_admissions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_recent_session_admission();
REVOKE ALL ON FUNCTION dreamecho_memory.guard_recent_session_admission()FROM PUBLIC,dreamecho_runtime;

-- A per-certificate outcome ledger makes held/excluded sources observable even
-- when the queue advances to unrelated qualified certificates and candidates.
CREATE TABLE dreamecho_memory.recent_projection_dispositions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 observation_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,policy text NOT NULL CHECK(policy='committed_public_experience.v1'),
 source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision>0),content_hash dreamecho_identity.digest NOT NULL,
 disposition text NOT NULL CHECK(disposition IN('complete','whole_group_excluded','held')),reason text NOT NULL CHECK(reason IN('processed','statement_budget','current_source_unavailable')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,policy),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id)REFERENCES dreamecho_world.observations,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision)REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision)
);
ALTER TABLE dreamecho_memory.recent_projection_dispositions ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.recent_projection_dispositions FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_memory.recent_projection_dispositions TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND dreamecho_operations.observer_matches(observer_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND dreamecho_operations.observer_matches(observer_id));
GRANT SELECT,INSERT,UPDATE ON dreamecho_memory.recent_projection_dispositions TO dreamecho_core;
REVOKE ALL ON dreamecho_memory.recent_projection_dispositions FROM PUBLIC,dreamecho_runtime;
CREATE TRIGGER stable_identity BEFORE UPDATE OR DELETE ON dreamecho_memory.recent_projection_dispositions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('disposition','reason','recorded_at');
CREATE FUNCTION dreamecho_memory.guard_recent_projection_disposition()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE cert record;
BEGIN
 SELECT * INTO cert FROM dreamecho_world.read_committed_experience_certificate(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.observation_id,NEW.observer_id);
 IF NOT FOUND OR(cert.source_id,cert.source_revision,cert.content_hash)IS DISTINCT FROM(NEW.source_id,NEW.source_revision,NEW.content_hash)THEN RAISE EXCEPTION 'Original certificate required for projection outcome' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE'AND OLD.disposition='complete'AND NEW.disposition<>'complete'THEN RAISE EXCEPTION 'Completed projection cannot be rewritten by a later hold' USING ERRCODE='23514';END IF;
 IF NEW.disposition='complete'AND(SELECT count(*)FROM dreamecho_memory.committed_experience_memories m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.observation_id,m.observer_id,m.policy,m.source_id,m.source_revision)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.observation_id,NEW.observer_id,NEW.policy,NEW.source_id,NEW.source_revision))<>2 THEN RAISE EXCEPTION 'Complete requires both actual long-term purpose projections' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER actual_projection_outcome BEFORE INSERT OR UPDATE ON dreamecho_memory.recent_projection_dispositions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_recent_projection_disposition();
REVOKE ALL ON FUNCTION dreamecho_memory.guard_recent_projection_disposition()FROM PUBLIC,dreamecho_runtime;
RESET ROLE;
