-- Player commands annotate governed memory, never World history or money.
SET ROLE dreamecho_migration_owner;

-- Published World metadata port. Memory does not SELECT World's private table.
CREATE FUNCTION dreamecho_world.read_committed_experience_certificate(t text,p text,r text,i text,b text,ob text,actor text)
RETURNS TABLE(observation_id text,observer_id text,scene_id text,turn_id text,run_id text,event_id text,experience_kind text,source_id text,source_revision bigint,content_hash text,event_sequence bigint,world_revision bigint,occurred_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT x.observation_id::text,x.observer_id::text,x.scene_id::text,x.turn_id::text,x.run_id::text,x.event_id::text,x.experience_kind,x.source_id::text,x.source_revision::bigint,x.content_hash::text,x.event_sequence::bigint,x.world_revision::bigint,x.occurred_at
 FROM dreamecho_world.committed_experience_observations x
 WHERE coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b) AND dreamecho_operations.observer_matches(actor),false)
 AND x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.observation_id=ob AND x.observer_id=actor
$$;
CREATE POLICY published_certificate_owner ON dreamecho_world.committed_experience_observations FOR SELECT TO dreamecho_migration_owner
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
GRANT EXECUTE ON FUNCTION dreamecho_world.read_committed_experience_certificate(text,text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_world.read_committed_experience_certificate(text,text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime;

-- One bounded union traversal for the entire displayed manifest. Unknown nodes,
-- retired/erased ancestry, a hidden ingress, or an over-budget graph yield no lease.
-- The actual DB-issued time lets the client use a request-start monotonic bound.
CREATE FUNCTION dreamecho_memory.player_memory_sources_view_lease(t text,p text,r text,i text,b text,source_ids text[])
RETURNS TABLE(issued_at timestamptz,expires_at timestamptz) LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE started timestamptz:=clock_timestamp();ids text[];frontier text[];next_ids text[];edges jsonb;edge_count integer;depth integer:=0;expiry timestamptz;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false)
 OR cardinality(source_ids) NOT BETWEEN 1 AND 256 OR array_ndims(source_ids) IS DISTINCT FROM 1
 OR EXISTS(SELECT 1 FROM unnest(source_ids)s WHERE s IS NULL OR s !~ '^de_source_[0-9a-hjkmnp-tv-z]{26}$')
 OR (SELECT count(DISTINCT s) FROM unnest(source_ids)s) IS DISTINCT FROM cardinality(source_ids)::bigint THEN RETURN;END IF;
 ids=source_ids;frontier=source_ids;
 SELECT coalesce(jsonb_agg(jsonb_build_object('parent_id',g.parent_id,'child_id',g.child_id)),'[]'::jsonb),count(*) INTO edges,edge_count FROM (SELECT * FROM dreamecho_memory.lineage_graph(t,p,r,i,b) LIMIT 16385)g;
 IF edge_count>16384 THEN RETURN;END IF;
 LOOP
  SELECT array_agg(DISTINCT e.parent_id) INTO next_ids FROM jsonb_to_recordset(edges)e(parent_id text,child_id text) WHERE e.child_id=ANY(frontier) AND NOT e.parent_id=ANY(ids);
  EXIT WHEN next_ids IS NULL;
  depth=depth+1;IF depth>64 OR cardinality(ids)+cardinality(next_ids)>4096 THEN RETURN;END IF;
  ids=ids||next_ids;frontier=next_ids;
 END LOOP;
 -- Depth is checked independently of shortest-path BFS: a shortcut must not
 -- conceal a path deeper than 64, and a cycle never obtains a display lease.
 IF EXISTS(WITH RECURSIVE walk(id,n) AS(SELECT s,0 FROM unnest(source_ids)s UNION SELECT e.parent_id,w.n+1 FROM walk w JOIN jsonb_to_recordset(edges)e(parent_id text,child_id text) ON e.child_id=w.id WHERE w.n<65) SELECT 1 FROM walk WHERE n=65) THEN RETURN;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.instance_id=i AND g.branch_id=b AND g.read_ready)
 OR EXISTS(SELECT 1 FROM unnest(ids)a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=t AND s.principal_id=p AND s.region=r AND s.instance_id=i AND s.branch_id=b AND s.source_id=a AND s.lifecycle='ACTIVE') OR dreamecho_memory.playtest_source_retired(t,p,r,i,b,a)) THEN RETURN;END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=t AND s.principal_id=p AND s.region=r AND s.instance_id=i AND s.branch_id=b AND s.source_id=ANY(ids) AND s.source_kind='content_playtest_projection' AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=t AND o.principal_id=p AND o.region=r AND o.instance_id=i AND o.branch_id=b AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp() AND dreamecho_content.private_playtest_active(t,o.grant_author_principal_id,r,o.grant_id,p))) THEN RETURN;END IF;
 SELECT least(started+interval '30 seconds',
  (SELECT min(o.expires_at) FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=t AND o.principal_id=p AND o.region=r AND o.instance_id=i AND o.branch_id=b AND o.source_id=ANY(ids)),
  (SELECT min(g.valid_until) FROM dreamecho_memory.source_grants g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.instance_id=i AND g.branch_id=b AND g.source_id=ANY(ids) AND g.valid_until>started AND dreamecho_operations.observer_matches(g.observer_id)),
  (SELECT min(g.valid_until) FROM dreamecho_memory.disclosure_grants g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.instance_id=i AND g.branch_id=b AND g.source_id=ANY(ids) AND g.valid_until>started AND dreamecho_operations.observer_matches(g.observer_id))) INTO expiry;
 IF expiry<=clock_timestamp() THEN RETURN;END IF;
 RETURN QUERY SELECT started,expiry;
END $$;
CREATE FUNCTION dreamecho_memory.player_memory_sources_view_expiry(t text,p text,r text,i text,b text,source_ids text[]) RETURNS timestamptz LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT l.expires_at FROM dreamecho_memory.player_memory_sources_view_lease(t,p,r,i,b,source_ids)l
$$;
CREATE FUNCTION dreamecho_memory.player_memory_source_view_expiry(t text,p text,r text,i text,b text,s text) RETURNS timestamptz LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT dreamecho_memory.player_memory_sources_view_expiry(t,p,r,i,b,ARRAY[s])
$$;
GRANT EXECUTE ON FUNCTION dreamecho_memory.player_memory_sources_view_lease(text,text,text,text,text,text[]),dreamecho_memory.player_memory_sources_view_expiry(text,text,text,text,text,text[]),dreamecho_memory.player_memory_source_view_expiry(text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.player_memory_sources_view_lease(text,text,text,text,text,text[]),dreamecho_memory.player_memory_sources_view_expiry(text,text,text,text,text,text[]),dreamecho_memory.player_memory_source_view_expiry(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime;

CREATE TABLE dreamecho_memory.player_memory_heads(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 memory_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),current_memory_id dreamecho_identity.opaque_id NOT NULL,current_operation_id dreamecho_identity.opaque_id,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,memory_id,observer_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,memory_id) REFERENCES dreamecho_memory.records,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,current_memory_id) REFERENCES dreamecho_memory.records
);
CREATE TABLE dreamecho_memory.player_memory_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_'),memory_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 command_kind text NOT NULL CHECK(command_kind IN('correct','forget')),purpose text NOT NULL CHECK(purpose IN('story_generation','character_response')),
 previous_revision dreamecho_identity.safe_counter NOT NULL CHECK(previous_revision>0),revision dreamecho_identity.safe_counter NOT NULL CHECK(revision=previous_revision+1),previous_group_count integer NOT NULL DEFAULT 0 CHECK(previous_group_count BETWEEN 0 AND 32),conclusion_only boolean NOT NULL DEFAULT false,
 previous_memory_id dreamecho_identity.opaque_id NOT NULL,replacement_memory_id dreamecho_identity.opaque_id,
 primary_source_id dreamecho_identity.opaque_id NOT NULL,primary_source_revision dreamecho_identity.safe_counter NOT NULL,
 correction_source_id dreamecho_identity.opaque_id,correction_hash dreamecho_identity.digest,erased_source_id dreamecho_identity.opaque_id,
 origin_turn_id dreamecho_identity.opaque_id NOT NULL,origin_run_id dreamecho_identity.opaque_id NOT NULL,
 session_epoch dreamecho_identity.safe_counter NOT NULL,authorization_version dreamecho_identity.safe_counter NOT NULL,subject_expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 CHECK((command_kind='correct' AND replacement_memory_id IS NOT NULL AND correction_source_id IS NOT NULL AND correction_hash IS NOT NULL AND erased_source_id IS NULL) OR(command_kind='forget' AND replacement_memory_id IS NULL AND correction_source_id IS NULL AND correction_hash IS NULL AND erased_source_id=primary_source_id)),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,operation_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,memory_id,observer_id,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,previous_memory_id) REFERENCES dreamecho_memory.committed_memory_provenance(tenant_id,principal_id,region,instance_id,branch_id,memory_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,replacement_memory_id) REFERENCES dreamecho_memory.records DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,correction_source_id) REFERENCES dreamecho_memory.sources
);
ALTER TABLE dreamecho_memory.player_memory_heads ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,current_operation_id) REFERENCES dreamecho_memory.player_memory_commands DEFERRABLE INITIALLY DEFERRED;
-- A forgotten conclusion must not be rebuilt from retained conversations. The
-- evidence/facet intersection leaves other facets and new independent evidence
-- eligible; it never makes a story inference a real-account preference.
CREATE TABLE dreamecho_memory.profile_conclusion_suppressions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,
 layer text NOT NULL CHECK(layer IN('L4','L5')),view_kind text NOT NULL CHECK(view_kind IN('STORY_PERSONA','CHARACTER_PERSPECTIVE')),
 facet text NOT NULL CHECK(length(facet) BETWEEN 1 AND 128),purpose text NOT NULL CHECK(purpose IN('story_generation','character_response')),
 evidence_source_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,operation_id,evidence_source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,operation_id) REFERENCES dreamecho_memory.player_memory_commands,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,evidence_source_id) REFERENCES dreamecho_memory.sources
);
ALTER TABLE dreamecho_memory.profile_conclusion_suppressions ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.profile_conclusion_suppressions FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_memory.profile_conclusion_suppressions TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
GRANT SELECT,INSERT ON dreamecho_memory.profile_conclusion_suppressions TO dreamecho_core;
CREATE INDEX conclusion_evidence_lookup ON dreamecho_memory.profile_conclusion_suppressions(tenant_id,principal_id,region,instance_id,branch_id,observer_id,layer,view_kind,facet,purpose,evidence_source_id);
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.profile_conclusion_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_memory.guard_conclusion_suppression() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_memory.player_memory_commands%ROWTYPE;m dreamecho_memory.records%ROWTYPE;
BEGIN
 SELECT * INTO c FROM dreamecho_memory.player_memory_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND operation_id=NEW.operation_id AND observer_id=NEW.observer_id;
 SELECT * INTO m FROM dreamecho_memory.records WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND memory_id=c.previous_memory_id AND observer_id=NEW.observer_id;
 IF c.creation_xid IS DISTINCT FROM pg_current_xact_id() OR c.command_kind IS DISTINCT FROM 'forget' OR NOT c.conclusion_only OR m.layer IS DISTINCT FROM NEW.layer OR m.source_id=NEW.evidence_source_id OR c.purpose IS DISTINCT FROM NEW.purpose
 OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.learning_receipts l WHERE l.tenant_id=NEW.tenant_id AND l.principal_id=NEW.principal_id AND l.region=NEW.region AND l.instance_id=NEW.instance_id AND l.branch_id=NEW.branch_id AND l.memory_id=m.memory_id AND l.observer_id=NEW.observer_id AND l.disposition='accepted' AND l.layer=NEW.layer AND l.view_kind=NEW.view_kind AND l.facet=NEW.facet AND l.purpose=NEW.purpose AND l.turn_id=c.origin_turn_id AND l.run_id=c.origin_run_id)
 OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(m.projection#>'{body,sourceManifest,sources}')x WHERE x->>'sourceId'=NEW.evidence_source_id)
 THEN RAISE EXCEPTION 'Conclusion suppression requires its real command and exact original evidence/facet' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER conclusion_suppression_guard BEFORE INSERT ON dreamecho_memory.profile_conclusion_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_conclusion_suppression();
REVOKE ALL ON FUNCTION dreamecho_memory.guard_conclusion_suppression() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.guard_conclusion_suppression() TO dreamecho_core;
CREATE TABLE dreamecho_memory.player_memory_command_observations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 observation_id dreamecho_identity.opaque_id NOT NULL CHECK(observation_id ~ '^de_observation_'),observer_id dreamecho_identity.opaque_id NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision=1),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,observation_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,operation_id) REFERENCES dreamecho_memory.player_memory_commands,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision)
);
CREATE TABLE dreamecho_memory.player_memory_correction_groups(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,previous_group_id dreamecho_identity.opaque_id NOT NULL,group_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,operation_id,previous_group_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,operation_id) REFERENCES dreamecho_memory.player_memory_commands,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,previous_group_id) REFERENCES dreamecho_memory.evidence_groups,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,group_id) REFERENCES dreamecho_memory.evidence_groups
);
DO $scope$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['player_memory_heads','player_memory_commands','player_memory_command_observations','player_memory_correction_groups'] LOOP
 EXECUTE format('ALTER TABLE dreamecho_memory.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_memory.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY player_scope ON dreamecho_memory.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id))',n);
 EXECUTE format('REVOKE ALL ON dreamecho_memory.%I FROM PUBLIC,dreamecho_runtime',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_memory.%I TO dreamecho_core',n);
 END LOOP;
END $scope$;
GRANT UPDATE ON dreamecho_memory.player_memory_heads TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.player_memory_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.player_memory_command_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.player_memory_correction_groups FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_memory.guard_player_memory_command() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE h dreamecho_memory.player_memory_heads%ROWTYPE;m dreamecho_memory.records%ROWTYPE;pr dreamecho_memory.committed_memory_provenance%ROWTYPE;body text;request jsonb;fp text;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id) AND dreamecho_operations.observer_matches(NEW.observer_id),false) OR NEW.creation_xid IS DISTINCT FROM pg_current_xact_id() THEN RAISE EXCEPTION 'Actual scoped player command required' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region) WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.active AND c.session_epoch=NEW.session_epoch AND c.authorization_version=NEW.authorization_version AND m.role_name='PLAYER' AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp()) OR NEW.subject_expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'Current actual PLAYER required' USING ERRCODE='42501';END IF;
 SELECT * INTO h FROM dreamecho_memory.player_memory_heads WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND memory_id=NEW.memory_id AND observer_id=NEW.observer_id;
 SELECT * INTO m FROM dreamecho_memory.records WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND memory_id=NEW.previous_memory_id AND observer_id=NEW.observer_id;
 SELECT * INTO pr FROM dreamecho_memory.committed_memory_provenance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND memory_id=NEW.previous_memory_id AND observer_id=NEW.observer_id;
 IF h.revision IS DISTINCT FROM NEW.previous_revision OR h.current_memory_id IS DISTINCT FROM NEW.previous_memory_id OR m.memory_id IS NULL OR (NEW.command_kind='correct' AND m.layer<>'L3') OR (NEW.command_kind='forget' AND m.layer NOT IN('L3','L4','L5')) OR m.source_id IS DISTINCT FROM NEW.primary_source_id OR m.source_revision IS DISTINCT FROM NEW.primary_source_revision OR pr.turn_id IS DISTINCT FROM NEW.origin_turn_id OR pr.run_id IS DISTINCT FROM NEW.origin_run_id THEN RAISE EXCEPTION 'Exact current committed memory and revision required' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(m.projection#>'{body,sourceManifest,sources}')x WHERE x->>'sourceId'=NEW.primary_source_id AND x->'sourceRevision'=to_jsonb(NEW.primary_source_revision)) OR EXISTS(SELECT 1 FROM jsonb_array_elements(m.projection#>'{body,sourceManifest,sources}')x WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id AND s.source_id=x->>'sourceId' AND s.revision=(x->>'sourceRevision')::bigint AND s.content_hash=x->>'contentHash' AND dreamecho_memory.source_readable(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id))) THEN RAISE EXCEPTION 'Entire current source manifest and actual primary required' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id AND s.source_id=NEW.primary_source_id AND s.revision=NEW.primary_source_revision AND ((s.observer_id IS NULL AND s.source_kind IN('message','delivery')) OR (s.source_kind='memory' AND (s.observer_id IS NULL OR s.observer_id=NEW.observer_id))) AND dreamecho_memory.source_readable(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)) THEN RAISE EXCEPTION 'Player controls cannot target hidden context, candidates or bootstrap' USING ERRCODE='23514';END IF;
 NEW.conclusion_only=(m.layer IN('L4','L5'));
 IF NEW.conclusion_only THEN
  IF NEW.command_kind<>'forget' OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id AND s.source_id=NEW.primary_source_id AND s.source_kind='memory' AND s.observer_id=NEW.observer_id)
  OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.learning_receipts l WHERE l.tenant_id=NEW.tenant_id AND l.principal_id=NEW.principal_id AND l.region=NEW.region AND l.instance_id=NEW.instance_id AND l.branch_id=NEW.branch_id AND l.memory_id=m.memory_id AND l.observer_id=NEW.observer_id AND l.disposition='accepted' AND l.layer=m.layer AND l.purpose=NEW.purpose AND l.turn_id=NEW.origin_turn_id AND l.run_id=NEW.origin_run_id) THEN RAISE EXCEPTION 'Only an actual learned derived conclusion can retain its observations' USING ERRCODE='23514';END IF;
  SELECT count(DISTINCT x->>'sourceId') INTO NEW.previous_group_count FROM jsonb_array_elements(m.projection#>'{body,sourceManifest,sources}')x WHERE x->>'sourceId'<>NEW.primary_source_id;
  IF NEW.previous_group_count NOT BETWEEN 1 AND 32 THEN RAISE EXCEPTION 'Complete conclusion evidence budget required' USING ERRCODE='23514';END IF;
 END IF;
 IF NEW.command_kind='correct' THEN
  IF jsonb_typeof(m.projection#>'{body,evidenceGroups}') IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'Correction requires a complete existing group set' USING ERRCODE='23514';END IF;NEW.previous_group_count=jsonb_array_length(m.projection#>'{body,evidenceGroups}');
  IF NEW.previous_group_count NOT BETWEEN 1 AND 32 THEN RAISE EXCEPTION 'Correction group budget exceeded' USING ERRCODE='23514';END IF;
  SELECT b.body INTO body FROM dreamecho_memory.sources s JOIN dreamecho_memory.source_bodies b ON b.tenant_id=s.tenant_id AND b.principal_id=s.principal_id AND b.region=s.region AND b.instance_id=s.instance_id AND b.branch_id=s.branch_id AND b.source_id=s.source_id AND b.source_revision=s.revision WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id AND s.source_id=NEW.correction_source_id AND s.source_kind='memory' AND s.observer_id=NEW.observer_id AND s.revision=1 AND s.content_hash=NEW.correction_hash;
  IF body IS NULL OR 'sha256:'||encode(sha256(convert_to(body,'UTF8')),'hex') IS DISTINCT FROM NEW.correction_hash THEN RAISE EXCEPTION 'Real governed correction command source required' USING ERRCODE='23514';END IF;request=body::jsonb;
  IF body IS DISTINCT FROM dreamecho_operations.routing_jcs_value(request) OR request->'schemaVersion' IS DISTINCT FROM '"1"'::jsonb OR jsonb_typeof(request#>'{correction,reason}') IS DISTINCT FROM 'string' THEN RAISE EXCEPTION 'Canonical typed correction source required' USING ERRCODE='23514';END IF;
  IF request->>'schemaVersion' IS DISTINCT FROM '1' OR request->>'kind' IS DISTINCT FROM 'correct' OR request->>'observerCharacterId' IS DISTINCT FROM NEW.observer_id OR request->>'purpose' IS DISTINCT FROM NEW.purpose OR request#>>'{correction,memoryId}' IS DISTINCT FROM NEW.memory_id OR request#>'{correction,expectedRevision}' IS DISTINCT FROM to_jsonb(NEW.previous_revision) OR jsonb_typeof(request#>'{correction,correction}') IS DISTINCT FROM 'string' OR char_length(request#>>'{correction,correction}') NOT BETWEEN 1 AND 4096 OR NOT coalesce(request#>>'{correction,reason}' IN('inaccurate','outdated','wrong_subject','wrong_scope'),false) OR request-ARRAY['schemaVersion','kind','observerCharacterId','purpose','correction']<>'{}'::jsonb OR (request->'correction')-ARRAY['memoryId','expectedRevision','correction','reason']<>'{}'::jsonb THEN RAISE EXCEPTION 'Closed exact correction request required' USING ERRCODE='23514';END IF;
 ELSE
  request=jsonb_build_object('schemaVersion','1','kind','forget','observerCharacterId',NEW.observer_id,'purpose',NEW.purpose,'expectedRevision',NEW.previous_revision,'erasure',jsonb_build_object('selection',jsonb_build_object('kind','sources','sourceIds',jsonb_build_array(NEW.primary_source_id)),'includeDerivedAssets',true));
 END IF;
 fp='sha256:'||encode(sha256(convert_to(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.player.memory_control.v1','target',jsonb_build_object('instanceId',NEW.instance_id,'branchId',NEW.branch_id,'memoryId',NEW.memory_id),'request',request)),'UTF8')),'hex');
 IF fp IS DISTINCT FROM NEW.request_fingerprint THEN RAISE EXCEPTION 'Exact complete memory command fingerprint required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER player_command_guard BEFORE INSERT ON dreamecho_memory.player_memory_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_player_memory_command();
CREATE FUNCTION dreamecho_memory.guard_player_memory_head() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.current_operation_id IS NOT NULL OR NEW.current_memory_id IS DISTINCT FROM NEW.memory_id OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.records m WHERE m.tenant_id=NEW.tenant_id AND m.principal_id=NEW.principal_id AND m.region=NEW.region AND m.instance_id=NEW.instance_id AND m.branch_id=NEW.branch_id AND m.memory_id=NEW.memory_id AND m.observer_id=NEW.observer_id AND m.revision=NEW.revision) THEN RAISE EXCEPTION 'Memory head starts from its actual record' USING ERRCODE='23514';END IF;
 ELSE
  IF (to_jsonb(NEW)-ARRAY['revision','current_memory_id','current_operation_id']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['revision','current_memory_id','current_operation_id']) OR NEW.revision IS DISTINCT FROM OLD.revision+1 OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.player_memory_commands c WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.instance_id=NEW.instance_id AND c.branch_id=NEW.branch_id AND c.operation_id=NEW.current_operation_id AND c.memory_id=NEW.memory_id AND c.observer_id=NEW.observer_id AND c.previous_revision=OLD.revision AND c.revision=NEW.revision AND c.creation_xid=pg_current_xact_id()) THEN RAISE EXCEPTION 'Memory head advances once with the actual command' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_head_guard BEFORE INSERT OR UPDATE ON dreamecho_memory.player_memory_heads FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_player_memory_head();

CREATE FUNCTION dreamecho_memory.guard_player_correction_group() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_memory.player_memory_commands%ROWTYPE;oldg dreamecho_memory.evidence_groups%ROWTYPE;newg dreamecho_memory.evidence_groups%ROWTYPE;k text;oldc jsonb;newc jsonb;n integer;
BEGIN
 SELECT * INTO c FROM dreamecho_memory.player_memory_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND operation_id=NEW.operation_id AND observer_id=NEW.observer_id;
 SELECT * INTO oldg FROM dreamecho_memory.evidence_groups WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND group_id=NEW.previous_group_id;
 SELECT * INTO newg FROM dreamecho_memory.evidence_groups WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND group_id=NEW.group_id;
 IF c.creation_xid IS DISTINCT FROM pg_current_xact_id() OR c.command_kind IS DISTINCT FROM 'correct' OR newg.observer_id IS DISTINCT FROM NEW.observer_id OR newg.public IS DISTINCT FROM false OR oldg.purpose IS DISTINCT FROM c.purpose OR newg.purpose IS DISTINCT FROM oldg.purpose OR newg.scene_id IS DISTINCT FROM oldg.scene_id OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.records m WHERE m.tenant_id=NEW.tenant_id AND m.principal_id=NEW.principal_id AND m.region=NEW.region AND m.instance_id=NEW.instance_id AND m.branch_id=NEW.branch_id AND m.memory_id=c.previous_memory_id AND m.projection#>'{body,evidenceGroups}' @> jsonb_build_array(NEW.previous_group_id)) THEN RAISE EXCEPTION 'Exact previous memory group required' USING ERRCODE='23514';END IF;
 FOREACH k IN ARRAY ARRAY['claim','subjectBinding'] LOOP
  oldc=oldg.components->k;newc=newg.components->k;
  IF (oldc-'source') IS DISTINCT FROM(newc-'source') OR ((oldc->'source')-'governanceRevision') IS DISTINCT FROM((newc->'source')-'governanceRevision') THEN RAISE EXCEPTION 'Correction cannot replace the original claim or subject' USING ERRCODE='23514';END IF;
 END LOOP;
 FOREACH k IN ARRAY ARRAY['corrections','negations','conditions','counterEvidence','temporalLimits'] LOOP
  IF jsonb_typeof(newg.components->k) IS DISTINCT FROM 'array' OR jsonb_array_length(newg.components->k)<jsonb_array_length(oldg.components->k) THEN RAISE EXCEPTION 'Correction cannot discard qualifiers' USING ERRCODE='23514';END IF;
  IF jsonb_array_length(oldg.components->k)>0 THEN FOR n IN 0..jsonb_array_length(oldg.components->k)-1 LOOP
   oldc=oldg.components->k->n;newc=newg.components->k->n;
   IF (oldc-'source') IS DISTINCT FROM(newc-'source') OR ((oldc->'source')-'governanceRevision') IS DISTINCT FROM((newc->'source')-'governanceRevision') THEN RAISE EXCEPTION 'Earlier evidence remains byte-semantic complete' USING ERRCODE='23514';END IF;
  END LOOP;END IF;
 END LOOP;RETURN NEW;
END $$;
CREATE TRIGGER correction_group_guard BEFORE INSERT ON dreamecho_memory.player_memory_correction_groups FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_player_correction_group();

CREATE FUNCTION dreamecho_memory.guard_player_command_observation() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.player_memory_commands c WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.instance_id=NEW.instance_id AND c.branch_id=NEW.branch_id AND c.operation_id=NEW.operation_id AND c.observer_id=NEW.observer_id AND c.command_kind='correct' AND c.correction_source_id=NEW.source_id AND c.creation_xid=pg_current_xact_id()) THEN RAISE EXCEPTION 'TOLD certificate requires the actual same-UOW player correction' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER command_observation_guard BEFORE INSERT ON dreamecho_memory.player_memory_command_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_player_command_observation();
CREATE FUNCTION dreamecho_memory.guard_player_told_acquisition() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_memory.player_memory_commands%ROWTYPE;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.player_memory_command_observations x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.observation_id=NEW.observation_id) THEN RETURN NEW;END IF;
 SELECT c1.* INTO c FROM dreamecho_memory.player_memory_commands c1 JOIN dreamecho_memory.player_memory_command_observations x USING(tenant_id,principal_id,region,instance_id,branch_id,operation_id) WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.observation_id=NEW.observation_id AND x.observer_id=NEW.observer_id AND x.source_id=NEW.source_id AND x.source_revision=NEW.source_revision;
 IF c.operation_id IS NULL OR c.creation_xid IS DISTINCT FROM pg_current_xact_id() OR NEW.acquisition_kind IS DISTINCT FROM 'TOLD' OR NEW.acquired_at IS DISTINCT FROM c.created_at THEN RAISE EXCEPTION 'Explicit correction acquisition is an actual player command, not a fabricated World observation' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_told_guard BEFORE INSERT ON dreamecho_memory.acquisitions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_player_told_acquisition();

CREATE FUNCTION dreamecho_memory.close_player_memory_command() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE prev text;h dreamecho_memory.player_memory_heads%ROWTYPE;m dreamecho_memory.records%ROWTYPE;gids jsonb;
BEGIN
 prev=coalesce(current_setting('dreamecho.observer_id',true),'');IF prev<>'' AND prev<>NEW.observer_id THEN RAISE EXCEPTION 'Cannot switch a specific observer' USING ERRCODE='42501';END IF;PERFORM set_config('dreamecho.observer_id',NEW.observer_id,true);
 SELECT * INTO h FROM dreamecho_memory.player_memory_heads WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND memory_id=NEW.memory_id AND observer_id=NEW.observer_id;
 IF h.revision IS DISTINCT FROM NEW.revision OR h.current_operation_id IS DISTINCT FROM NEW.operation_id OR NEW.subject_expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'Memory head and original command must close atomically' USING ERRCODE='23514';END IF;
 IF NEW.command_kind='forget' THEN
  IF NEW.conclusion_only AND (SELECT count(*) FROM dreamecho_memory.profile_conclusion_suppressions x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.operation_id=NEW.operation_id AND x.observer_id=NEW.observer_id) IS DISTINCT FROM NEW.previous_group_count::bigint THEN RAISE EXCEPTION 'Every retained evidence source needs its immutable conclusion barrier' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.tombstones t WHERE t.tenant_id=NEW.tenant_id AND t.principal_id=NEW.principal_id AND t.region=NEW.region AND t.instance_id=NEW.instance_id AND t.branch_id=NEW.branch_id AND t.source_id=NEW.erased_source_id) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.suppression_id=NEW.operation_id AND x.observer_id=NEW.observer_id AND x.source_id=NEW.erased_source_id AND x.active) THEN RAISE EXCEPTION 'Forget requires real DAG erasure and suppression' USING ERRCODE='23514';END IF;
  IF EXISTS(WITH RECURSIVE affected(id) AS(SELECT NEW.primary_source_id::text UNION SELECT g.child_id FROM affected a JOIN dreamecho_memory.lineage_graph(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)g ON g.parent_id=a.id) SELECT 1 FROM affected a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.tombstones t WHERE t.tenant_id=NEW.tenant_id AND t.principal_id=NEW.principal_id AND t.region=NEW.region AND t.instance_id=NEW.instance_id AND t.branch_id=NEW.branch_id AND t.source_id=a.id AND t.intake_cutoff=NEW.created_at) OR EXISTS(SELECT 1 FROM unnest(ARRAY['story_generation','character_response'])purpose_name WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.source_id=a.id AND x.observer_id=NEW.observer_id AND x.purpose=purpose_name AND x.active))) THEN RAISE EXCEPTION 'Every complete DAG node needs its actual tombstone and both purpose suppressions' USING ERRCODE='23514';END IF;
 ELSE
  SELECT * INTO m FROM dreamecho_memory.records WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND memory_id=NEW.replacement_memory_id AND observer_id=NEW.observer_id;
  gids=m.projection#>'{body,evidenceGroups}';
  IF h.current_memory_id IS DISTINCT FROM NEW.replacement_memory_id OR m.layer IS DISTINCT FROM 'L3' OR m.source_id IS DISTINCT FROM NEW.primary_source_id OR m.projection#>>'{body,schemaVersion}' IS DISTINCT FROM '2' OR m.revision IS DISTINCT FROM NEW.revision OR jsonb_typeof(gids) IS DISTINCT FROM 'array' OR jsonb_array_length(gids)<1 OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.committed_memory_provenance pr WHERE pr.tenant_id=NEW.tenant_id AND pr.principal_id=NEW.principal_id AND pr.region=NEW.region AND pr.instance_id=NEW.instance_id AND pr.branch_id=NEW.branch_id AND pr.memory_id=m.memory_id AND pr.source_id=NEW.primary_source_id AND pr.turn_id=NEW.origin_turn_id AND pr.run_id=NEW.origin_run_id) THEN RAISE EXCEPTION 'Correction requires real original provenance and complete corrected evidence groups' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.player_memory_command_observations x JOIN dreamecho_memory.acquisitions a USING(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,source_id,source_revision) WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.operation_id=NEW.operation_id AND x.observer_id=NEW.observer_id AND x.source_id=NEW.correction_source_id AND a.acquisition_kind='TOLD' AND a.purpose=NEW.purpose AND a.acquired_at=NEW.created_at) OR EXISTS(SELECT required.permission_name FROM unnest(ARRAY['metadata.read','private_body.read','generation.use']) AS required(permission_name) WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND g.instance_id=NEW.instance_id AND g.branch_id=NEW.branch_id AND g.source_id=NEW.correction_source_id AND g.source_revision=1 AND g.observer_id=NEW.observer_id AND g.purpose=NEW.purpose AND g.permission=required.permission_name AND g.valid_until>clock_timestamp())) THEN RAISE EXCEPTION 'Correction must establish the real command TOLD certificate and exact observer permissions' USING ERRCODE='23514';END IF;
  IF jsonb_array_length(gids) IS DISTINCT FROM NEW.previous_group_count OR (SELECT count(*) FROM dreamecho_memory.player_memory_correction_groups x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.operation_id=NEW.operation_id) IS DISTINCT FROM NEW.previous_group_count::bigint OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(gids)id WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_groups g JOIN dreamecho_memory.player_memory_correction_groups x USING(tenant_id,principal_id,region,instance_id,branch_id,group_id) WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND g.instance_id=NEW.instance_id AND g.branch_id=NEW.branch_id AND g.group_id=id AND x.operation_id=NEW.operation_id AND g.observer_id=NEW.observer_id AND NOT g.public AND EXISTS(SELECT 1 FROM jsonb_array_elements(g.components->'corrections')x WHERE x#>>'{source,sourceId}'=NEW.correction_source_id))) THEN RAISE EXCEPTION 'Every corrected group retains the explicit command source and complete predecessor' USING ERRCODE='23514';END IF;
 END IF;
 PERFORM set_config('dreamecho.observer_id',prev,true);RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER player_memory_command_closed AFTER INSERT ON dreamecho_memory.player_memory_commands DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_player_memory_command();
CREATE FUNCTION dreamecho_memory.keep_controlled_memory_blocked() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF OLD.lifecycle<>'ACTIVE' AND NEW.lifecycle='ACTIVE' AND (EXISTS(SELECT 1 FROM dreamecho_memory.player_memory_commands c WHERE c.tenant_id=OLD.tenant_id AND c.principal_id=OLD.principal_id AND c.region=OLD.region AND c.instance_id=OLD.instance_id AND c.branch_id=OLD.branch_id AND c.previous_memory_id=OLD.memory_id) OR EXISTS(SELECT 1 FROM dreamecho_memory.tombstones t WHERE t.tenant_id=OLD.tenant_id AND t.principal_id=OLD.principal_id AND t.region=OLD.region AND t.instance_id=OLD.instance_id AND t.branch_id=OLD.branch_id AND t.source_id=OLD.source_id)) THEN RAISE EXCEPTION 'A corrected or forgotten record cannot be restored active' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER controlled_memory_no_resurrection BEFORE UPDATE ON dreamecho_memory.records FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.keep_controlled_memory_blocked();
GRANT EXECUTE ON FUNCTION dreamecho_memory.guard_player_memory_command(),dreamecho_memory.guard_player_command_observation(),dreamecho_memory.guard_player_told_acquisition(),dreamecho_memory.close_player_memory_command(),dreamecho_memory.keep_controlled_memory_blocked() TO dreamecho_core;
-- Memory consumes only the published World certificate interface.
CREATE OR REPLACE FUNCTION dreamecho_memory.close_experience_memory() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ob record; grp dreamecho_memory.evidence_groups%ROWTYPE; mem dreamecho_memory.records%ROWTYPE; previous_observer text; raw text; summary_prefix text;
BEGIN
 previous_observer=coalesce(current_setting('dreamecho.observer_id',true),'');
 IF previous_observer<>'' AND previous_observer<>NEW.observer_id THEN RAISE EXCEPTION 'Deferred experience closure cannot switch a specific observer' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.observer_id',NEW.observer_id,true);
 SELECT * INTO ob FROM dreamecho_world.read_committed_experience_certificate(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.observation_id,NEW.observer_id);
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
RESET ROLE;
