-- D1 memory-owned evidence admission, committed source change watermarks and
-- exact context receipts. No world/interaction bodies are copied here.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_memory.acquisitions ADD COLUMN observation_id dreamecho_identity.opaque_id;
ALTER TABLE dreamecho_memory.manifests ADD COLUMN actual_manifest jsonb CHECK(actual_manifest IS NULL OR (jsonb_typeof(actual_manifest)='object' AND octet_length(actual_manifest::text)<=262144));
CREATE TABLE dreamecho_memory.projection_clocks (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 head dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id)
);
CREATE TABLE dreamecho_memory.source_changes (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 sequence dreamecho_identity.safe_counter NOT NULL CHECK(sequence>0),
 source_id dreamecho_identity.opaque_id NOT NULL,
 observer_id dreamecho_identity.opaque_id,
 change_kind text NOT NULL CHECK(change_kind IN ('ACTIVE','BLOCKED','ERASED','PERMISSION','CORRECTION','ACQUISITION','MEMORY','PROFILE')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,sequence),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id)
);
CREATE FUNCTION dreamecho_memory.track_source_change() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE item record; kind text; observer_key text;
BEGIN
 IF TG_OP='DELETE' THEN item=OLD; ELSE item=NEW; END IF;
 IF TG_TABLE_NAME='sources' THEN kind=item.lifecycle; observer_key=item.observer_id;
 ELSE
  CASE TG_TABLE_NAME WHEN 'acquisitions' THEN kind='ACQUISITION'; WHEN 'records' THEN kind='MEMORY'; WHEN 'evidence_group_sources' THEN kind='MEMORY'; WHEN 'profile_facts' THEN kind='PROFILE'; ELSE kind='PERMISSION'; END CASE;
  SELECT observer_id INTO observer_key FROM dreamecho_memory.sources s WHERE s.tenant_id=item.tenant_id AND s.principal_id=item.principal_id AND s.region=item.region AND s.instance_id=item.instance_id AND s.branch_id=item.branch_id AND s.source_id=item.source_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'Source is unavailable in the current scope' USING ERRCODE='42501'; END IF;
 END IF;
 INSERT INTO dreamecho_memory.source_changes(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,change_kind) VALUES(item.tenant_id,item.principal_id,item.region,item.instance_id,item.branch_id,item.source_id,observer_key,kind);
 IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
END $$;
CREATE TRIGGER source_change AFTER INSERT OR UPDATE OF lifecycle ON dreamecho_memory.sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_source_change();
CREATE TRIGGER grant_change AFTER INSERT OR UPDATE OR DELETE ON dreamecho_memory.source_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_source_change();
CREATE TRIGGER disclosure_change AFTER INSERT OR UPDATE OR DELETE ON dreamecho_memory.disclosure_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_source_change();
CREATE TRIGGER acquisition_change AFTER INSERT ON dreamecho_memory.acquisitions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_source_change();
CREATE TRIGGER memory_record_change AFTER INSERT ON dreamecho_memory.records FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_source_change();
CREATE TRIGGER profile_fact_change AFTER INSERT ON dreamecho_memory.profile_facts FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_source_change();
CREATE FUNCTION dreamecho_memory.assign_projection_sequence() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.sequence IS NOT NULL THEN RAISE EXCEPTION 'Projection sequence is assigned by the scoped clock' USING ERRCODE='23514'; END IF;
 INSERT INTO dreamecho_memory.projection_clocks(tenant_id,principal_id,region,instance_id,branch_id) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id) ON CONFLICT DO NOTHING;
 UPDATE dreamecho_memory.projection_clocks SET head=head+1 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id RETURNING head INTO NEW.sequence;
 RETURN NEW;
END $$;
CREATE TRIGGER projection_sequence BEFORE INSERT ON dreamecho_memory.source_changes FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.assign_projection_sequence();
CREATE FUNCTION dreamecho_memory.lock_permission_source() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE item record;
BEGIN
 IF TG_OP='DELETE' THEN item=OLD; ELSE item=NEW; END IF;
 PERFORM 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=item.tenant_id AND s.principal_id=item.principal_id AND s.region=item.region AND s.instance_id=item.instance_id AND s.branch_id=item.branch_id AND s.source_id=item.source_id FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Governed source is unavailable' USING ERRCODE='42501'; END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; ELSE RETURN NEW; END IF;
END $$;
CREATE TRIGGER source_permission_lock BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.source_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.lock_permission_source();
CREATE TRIGGER source_disclosure_lock BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.disclosure_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.lock_permission_source();
CREATE TRIGGER source_grant_identity BEFORE UPDATE ON dreamecho_memory.source_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('valid_until');
CREATE TRIGGER disclosure_grant_identity BEFORE UPDATE ON dreamecho_memory.disclosure_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('valid_until');
CREATE TRIGGER acquisition_identity BEFORE UPDATE OR DELETE ON dreamecho_memory.acquisitions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_memory.track_dependency_change() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_memory.source_changes(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,change_kind) SELECT NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.child_source_id,s.observer_id,'CORRECTION' FROM dreamecho_memory.sources s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id AND s.source_id=NEW.child_source_id;
 RETURN NEW;
END $$;
CREATE TRIGGER dependency_change AFTER INSERT ON dreamecho_memory.dependencies FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_dependency_change();
CREATE TABLE dreamecho_memory.evidence_groups (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 group_id dreamecho_identity.opaque_id NOT NULL CHECK(group_id ~ '^de_evidencegroup_'),
 scene_id dreamecho_identity.opaque_id NOT NULL CHECK(scene_id ~ '^de_scene_'),
 observer_id dreamecho_identity.opaque_id,
 public boolean NOT NULL,
 purpose text NOT NULL CHECK(purpose IN ('story_generation','character_response')),
 components jsonb NOT NULL CHECK(jsonb_typeof(components)='object' AND octet_length(components::text)<=262144),
 valid_from timestamptz NOT NULL,
 valid_until timestamptz,
 CHECK((public AND observer_id IS NULL) OR (NOT public AND observer_id IS NOT NULL)),
 CHECK(valid_until IS NULL OR valid_until>valid_from),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,group_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_memory.governance_controls
);
CREATE TABLE dreamecho_memory.evidence_group_sources (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 group_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision>0),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,group_id,source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,group_id) REFERENCES dreamecho_memory.evidence_groups,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision)
);
CREATE TABLE dreamecho_memory.context_receipts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 context_id dreamecho_identity.opaque_id NOT NULL CHECK(context_id ~ '^de_context_'),
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 context_hash dreamecho_identity.digest NOT NULL,
 source_sequence dreamecho_identity.safe_counter NOT NULL,
 receipt jsonb NOT NULL CHECK(jsonb_typeof(receipt)='object' AND octet_length(receipt::text)<=262144),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,context_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
);
CREATE TRIGGER evidence_membership_change AFTER INSERT ON dreamecho_memory.evidence_group_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_source_change();
CREATE TABLE dreamecho_memory.committed_memory_provenance (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 memory_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 observer_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,memory_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,memory_id) REFERENCES dreamecho_memory.records,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.commit_receipts DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE dreamecho_memory.source_origins (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 observer_id dreamecho_identity.opaque_id,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id) REFERENCES dreamecho_memory.sources,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.runs DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE dreamecho_memory.source_commitments (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 observer_id dreamecho_identity.opaque_id,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id) REFERENCES dreamecho_memory.source_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.commit_receipts DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_memory.records ADD UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,memory_id,source_id);
ALTER TABLE dreamecho_memory.committed_memory_provenance ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,memory_id,source_id) REFERENCES dreamecho_memory.records(tenant_id,principal_id,region,instance_id,branch_id,memory_id,source_id);
ALTER TABLE dreamecho_memory.committed_memory_provenance ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id) REFERENCES dreamecho_memory.source_commitments(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id);
DO $policies$
DECLARE n text; predicate text;
BEGIN
 FOREACH n IN ARRAY ARRAY['projection_clocks','source_changes','evidence_groups','evidence_group_sources','context_receipts','committed_memory_provenance','source_origins','source_commitments'] LOOP
  predicate='dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id)';
  IF n IN ('evidence_groups','source_changes','committed_memory_provenance','source_origins','source_commitments') THEN predicate=predicate||' AND dreamecho_operations.observer_matches(observer_id)'; END IF;
  EXECUTE format('ALTER TABLE dreamecho_memory.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_memory.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY core_scope ON dreamecho_memory.%I TO dreamecho_core USING (%s) WITH CHECK (%s)',n,predicate,predicate);
  IF n NOT IN ('evidence_groups','projection_clocks') THEN EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n); END IF;
 END LOOP;
END $policies$;
CREATE FUNCTION dreamecho_memory.guard_projection_clock() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Projection clock cannot be removed' USING ERRCODE='23514'; END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.head<>0 THEN RAISE EXCEPTION 'Projection clock must start at zero' USING ERRCODE='23514'; END IF;
 ELSIF pg_trigger_depth()<2 OR NEW.head<>OLD.head+1 OR (to_jsonb(NEW)-'head') IS DISTINCT FROM (to_jsonb(OLD)-'head') THEN RAISE EXCEPTION 'Projection clock advances only through a source change' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER projection_clock_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.projection_clocks FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_projection_clock();
CREATE FUNCTION dreamecho_memory.guard_evidence_append() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE key text; at_index integer; old_count integer;
BEGIN
 IF TG_OP='DELETE' OR (to_jsonb(NEW)-'components') IS DISTINCT FROM (to_jsonb(OLD)-'components') OR NEW.components->'claim' IS DISTINCT FROM OLD.components->'claim' OR NEW.components->'subjectBinding' IS DISTINCT FROM OLD.components->'subjectBinding' THEN RAISE EXCEPTION 'Evidence identity, claim and subject binding are immutable' USING ERRCODE='23514'; END IF;
 FOREACH key IN ARRAY ARRAY['corrections','negations','conditions','counterEvidence','temporalLimits'] LOOP
  old_count=jsonb_array_length(OLD.components->key);
  IF jsonb_array_length(NEW.components->key)<old_count THEN RAISE EXCEPTION 'Evidence qualifiers cannot be removed' USING ERRCODE='23514'; END IF;
  IF old_count>0 THEN FOR at_index IN 0..old_count-1 LOOP
   IF NEW.components->key->at_index IS DISTINCT FROM OLD.components->key->at_index THEN RAISE EXCEPTION 'Evidence qualifiers cannot be rewritten' USING ERRCODE='23514'; END IF;
  END LOOP; END IF;
 END LOOP;
 RETURN NEW;
END $$;
CREATE TRIGGER evidence_append_only BEFORE UPDATE OR DELETE ON dreamecho_memory.evidence_groups FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_evidence_append();
CREATE FUNCTION dreamecho_memory.track_evidence_correction() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_memory.source_changes(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,change_kind) SELECT m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.source_id,s.observer_id,'CORRECTION' FROM dreamecho_memory.evidence_group_sources m JOIN dreamecho_memory.sources s ON s.tenant_id=m.tenant_id AND s.principal_id=m.principal_id AND s.region=m.region AND s.instance_id=m.instance_id AND s.branch_id=m.branch_id AND s.source_id=m.source_id WHERE m.tenant_id=NEW.tenant_id AND m.principal_id=NEW.principal_id AND m.region=NEW.region AND m.instance_id=NEW.instance_id AND m.branch_id=NEW.branch_id AND m.group_id=NEW.group_id ORDER BY m.source_id;
 RETURN NEW;
END $$;
CREATE TRIGGER evidence_correction AFTER UPDATE ON dreamecho_memory.evidence_groups FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.track_evidence_correction();
CREATE POLICY group_current ON dreamecho_memory.evidence_groups AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE g.tenant_id=evidence_groups.tenant_id AND g.principal_id=evidence_groups.principal_id AND g.region=evidence_groups.region AND g.instance_id=evidence_groups.instance_id AND g.branch_id=evidence_groups.branch_id AND g.read_ready) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources s WHERE s.tenant_id=evidence_groups.tenant_id AND s.principal_id=evidence_groups.principal_id AND s.region=evidence_groups.region AND s.instance_id=evidence_groups.instance_id AND s.branch_id=evidence_groups.branch_id AND s.group_id=evidence_groups.group_id AND NOT dreamecho_memory.source_readable(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)));
-- Director/public actor admission may check each participant's metadata for
-- public sources. This never opens private observer sources or their bodies.
DO $public_checks$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['acquisitions','source_grants','disclosure_grants'] LOOP
  EXECUTE format('CREATE POLICY public_source_checks ON dreamecho_memory.%I FOR SELECT TO dreamecho_core USING (dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=%I.tenant_id AND s.principal_id=%I.principal_id AND s.region=%I.region AND s.instance_id=%I.instance_id AND s.branch_id=%I.branch_id AND s.source_id=%I.source_id AND s.observer_id IS NULL) AND EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE g.tenant_id=%I.tenant_id AND g.principal_id=%I.principal_id AND g.region=%I.region AND g.instance_id=%I.instance_id AND g.branch_id=%I.branch_id AND g.read_ready))',n,n,n,n,n,n,n,n,n,n,n,n);
 END LOOP;
END $public_checks$;
GRANT SELECT,INSERT,UPDATE,DELETE ON dreamecho_memory.projection_clocks,dreamecho_memory.source_changes,dreamecho_memory.evidence_groups,dreamecho_memory.evidence_group_sources,dreamecho_memory.context_receipts,dreamecho_memory.committed_memory_provenance,dreamecho_memory.source_origins,dreamecho_memory.source_commitments TO dreamecho_core;
REVOKE EXECUTE ON FUNCTION dreamecho_memory.track_source_change() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.track_source_change() TO dreamecho_core;
REVOKE EXECUTE ON FUNCTION dreamecho_memory.guard_evidence_append(),dreamecho_memory.track_evidence_correction() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.guard_evidence_append(),dreamecho_memory.track_evidence_correction() TO dreamecho_core;
REVOKE EXECUTE ON FUNCTION dreamecho_memory.lock_permission_source(),dreamecho_memory.track_dependency_change() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.lock_permission_source(),dreamecho_memory.track_dependency_change() TO dreamecho_core;
REVOKE EXECUTE ON FUNCTION dreamecho_memory.assign_projection_sequence(),dreamecho_memory.guard_projection_clock() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.assign_projection_sequence(),dreamecho_memory.guard_projection_clock() TO dreamecho_core;
-- A narrow owner function handles a row becoming invisible to Core SELECT RLS.
-- FORCE RLS stays enabled: the owner's policies retain the exact caller scope.
CREATE POLICY owner_erasure ON dreamecho_memory.sources TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
CREATE POLICY owner_erasure ON dreamecho_memory.source_bodies TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
CREATE POLICY owner_erasure ON dreamecho_memory.source_changes TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
CREATE POLICY owner_erasure ON dreamecho_memory.projection_clocks TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE FUNCTION dreamecho_memory.erase_source(t text,p text,r text,i text,b text,id text) RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE affected integer;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false) THEN RETURN false; END IF;
 UPDATE dreamecho_memory.sources SET lifecycle='ERASED',deletion_epoch=deletion_epoch+1 WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=id AND lifecycle<>'ERASED';
 GET DIAGNOSTICS affected=ROW_COUNT;
 IF affected<>1 THEN RETURN false; END IF;
 DELETE FROM dreamecho_memory.source_bodies WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=id;
 RETURN true;
END $$;
REVOKE EXECUTE ON FUNCTION dreamecho_memory.erase_source(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.erase_source(text,text,text,text,text,text) TO dreamecho_core;
RESET ROLE;
