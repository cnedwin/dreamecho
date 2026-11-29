-- Exact, durable topology reservations; generated artifacts remain real sources.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_memory.lineage_plans (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 commit_key dreamecho_identity.opaque_id NOT NULL,
 fence dreamecho_identity.safe_counter NOT NULL CHECK(fence>0),
 authority_generation dreamecho_identity.safe_counter NOT NULL CHECK(authority_generation>0),
 plan_revision dreamecho_identity.safe_counter NOT NULL CHECK(plan_revision=1),
 candidate_source_id dreamecho_identity.opaque_id NOT NULL CHECK(candidate_source_id ~ '^de_source_'),
 delivery_source_id dreamecho_identity.opaque_id NOT NULL CHECK(delivery_source_id ~ '^de_source_'),
 context_binding_hash dreamecho_identity.digest NOT NULL,
 plan_hash dreamecho_identity.digest NOT NULL,
 sources jsonb NOT NULL CHECK(jsonb_typeof(sources)='array' AND jsonb_array_length(sources) BETWEEN 1 AND 256),
 state text NOT NULL DEFAULT 'ACTIVE' CHECK(state IN ('ACTIVE','COMMITTED','ABORTED')),
 admitted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 closed_at timestamptz,
 CHECK(candidate_source_id<>delivery_source_id),
 CHECK((state='ACTIVE')=(closed_at IS NULL)),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key)
 REFERENCES dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key)
);
CREATE INDEX lineage_active_scope ON dreamecho_memory.lineage_plans(tenant_id,principal_id,region,instance_id,branch_id) WHERE state='ACTIVE';
ALTER TABLE dreamecho_memory.lineage_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.lineage_plans FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_memory.lineage_plans TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_memory.lineage_plans FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT,UPDATE ON dreamecho_memory.lineage_plans TO dreamecho_core;

-- All topology writers acquire this before locking source rows. A transaction
-- retains the branch lock until its reservation/materialization commit is known.
CREATE FUNCTION dreamecho_memory.lock_lineage_scope(t text,p text,r text,i text,b text) RETURNS void
 LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
  RAISE EXCEPTION 'Lineage requires READ COMMITTED post-lock validation' USING ERRCODE='23514';
 END IF;
 PERFORM 1 FROM dreamecho_world.branches WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Lineage scope unavailable' USING ERRCODE='42501'; END IF;
END $$;

-- erase_source is an existing SECURITY DEFINER owned by this NOLOGIN role.
-- Its scoped writes need the same branch mutex without weakening runtime RLS.
CREATE POLICY lineage_owner_lock_scope ON dreamecho_world.branches TO dreamecho_migration_owner
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE FUNCTION dreamecho_memory.gate_scoped_memory_write() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE t text; p text; r text; i text; b text;
BEGIN
 t=nullif(current_setting('dreamecho.tenant_id',true),'');
 p=nullif(current_setting('dreamecho.principal_id',true),'');
 r=nullif(current_setting('dreamecho.region',true),'');
 i=nullif(current_setting('dreamecho.instance_id',true),'');
 b=nullif(current_setting('dreamecho.branch_id',true),'');
 IF t IS NULL OR p IS NULL OR r IS NULL OR i IS NULL OR b IS NULL THEN RAISE EXCEPTION 'Scoped memory writer context required' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b FOR SHARE;
 PERFORM dreamecho_memory.lock_lineage_scope(t,p,r,i,b);
 RETURN NULL;
END $$;
-- BEFORE STATEMENT runs before row/permission locks, including UPDATE/DELETE
-- paths whose unchanged foreign keys do not acquire the branch lock again.
DO $memory_write_order$
DECLARE name text;
BEGIN
 FOREACH name IN ARRAY ARRAY['sources','source_grants','disclosure_grants','acquisitions','records','profile_facts','evidence_groups','evidence_group_sources','dependencies','source_changes','projection_clocks','lineage_plans'] LOOP
  EXECUTE format('CREATE TRIGGER scoped_write_order BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.%I FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_memory.gate_scoped_memory_write()',name);
 END LOOP;
END $memory_write_order$;

-- The plan shape is fixed and complete; no child-row insertion window can admit
-- half a reservation. UNION keeps a materialized edge counted exactly once.
CREATE FUNCTION dreamecho_memory.lineage_graph(t text,p text,r text,i text,b text,extra jsonb DEFAULT '[]')
 RETURNS TABLE(parent_id text,child_id text) LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 WITH plans AS MATERIALIZED(SELECT * FROM dreamecho_memory.lineage_plans WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND state='ACTIVE')
 SELECT parent_source_id::text,child_source_id::text FROM dreamecho_memory.dependencies WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b
 UNION SELECT source->>'sourceId',plans.candidate_source_id::text FROM plans CROSS JOIN LATERAL jsonb_array_elements(plans.sources) source
 UNION SELECT source->>'sourceId',plans.delivery_source_id::text FROM plans CROSS JOIN LATERAL jsonb_array_elements(plans.sources) source
 UNION SELECT plans.candidate_source_id::text,plans.delivery_source_id::text FROM plans
 UNION SELECT edge.parent_id,edge.child_id FROM jsonb_to_recordset(extra) AS edge(parent_id text,child_id text)
$$;
CREATE FUNCTION dreamecho_memory.check_lineage_budget(t text,p text,r text,i text,b text,extra jsonb DEFAULT '[]') RETURNS void
 LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE nodes bigint; edges bigint; fanout bigint; depth integer;
BEGIN
 WITH RECURSIVE graph AS MATERIALIZED(SELECT * FROM dreamecho_memory.lineage_graph(t,p,r,i,b,extra)),
 vertices AS(SELECT parent_id AS id FROM graph UNION SELECT child_id FROM graph),
 degrees AS(SELECT count(*) AS n FROM graph GROUP BY parent_id),
 walk(id,n) AS(SELECT child_id,1 FROM graph UNION SELECT g.child_id,w.n+1 FROM walk w JOIN graph g ON g.parent_id=w.id WHERE w.n<33)
 SELECT (SELECT count(*) FROM vertices),(SELECT count(*) FROM graph),(SELECT coalesce(max(n),0) FROM degrees),(SELECT coalesce(max(n),0) FROM walk) INTO nodes,edges,fanout,depth;
 IF nodes>256 OR edges>1024 OR fanout>32 OR depth>32 THEN
  RAISE EXCEPTION 'Complete lineage capacity exceeded (nodes %, edges %, fanout %, depth %)',nodes,edges,fanout,depth
   USING ERRCODE='23514',CONSTRAINT='dreamecho_lineage_capacity';
 END IF;
END $$;

CREATE FUNCTION dreamecho_memory.guard_lineage_plan() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE extra jsonb; actual_count bigint; source_count bigint;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Lineage plan identity is immutable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_memory.lock_lineage_scope(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id);
 IF TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'state'-'closed_at') IS DISTINCT FROM (to_jsonb(OLD)-'state'-'closed_at') THEN
   RAISE EXCEPTION 'Lineage plan identity is immutable' USING ERRCODE='23514';
  END IF;
  IF NEW.state=OLD.state THEN
   IF NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'Lineage close metadata is immutable' USING ERRCODE='23514'; END IF;
   RETURN OLD;
  END IF;
  IF OLD.state<>'ACTIVE' OR NEW.state NOT IN ('COMMITTED','ABORTED') THEN RAISE EXCEPTION 'Lineage plan cannot reopen or change terminal state' USING ERRCODE='23514'; END IF;
  IF NEW.state='COMMITTED' THEN
   IF NOT EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts cr JOIN dreamecho_interaction.turn_controls tc USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE cr.tenant_id=NEW.tenant_id AND cr.principal_id=NEW.principal_id AND cr.region=NEW.region AND cr.instance_id=NEW.instance_id AND cr.branch_id=NEW.branch_id AND cr.turn_id=NEW.turn_id AND cr.run_id=NEW.run_id AND cr.commit_key=NEW.commit_key AND cr.authority_generation=NEW.authority_generation AND cr.result_source_id=NEW.delivery_source_id AND tc.business_outcome='COMMITTED') THEN
    RAISE EXCEPTION 'Lineage closure requires original commit receipt' USING ERRCODE='23514';
   END IF;
   SELECT count(*) INTO actual_count FROM dreamecho_memory.dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.instance_id=NEW.instance_id AND d.branch_id=NEW.branch_id AND ((d.parent_source_id=NEW.candidate_source_id AND d.child_source_id=NEW.delivery_source_id) OR (d.child_source_id IN (NEW.candidate_source_id,NEW.delivery_source_id) AND EXISTS(SELECT 1 FROM jsonb_array_elements(NEW.sources) source WHERE source->>'sourceId'=d.parent_source_id)));
   IF actual_count<>2*jsonb_array_length(NEW.sources)+1 THEN RAISE EXCEPTION 'Committed lineage must be completely materialized' USING ERRCODE='23514'; END IF;
  ELSIF NOT EXISTS(SELECT 1 FROM dreamecho_interaction.abort_decision_receipts ar JOIN dreamecho_interaction.turn_controls tc USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE ar.tenant_id=NEW.tenant_id AND ar.principal_id=NEW.principal_id AND ar.region=NEW.region AND ar.instance_id=NEW.instance_id AND ar.branch_id=NEW.branch_id AND ar.turn_id=NEW.turn_id AND ar.run_id=NEW.run_id AND ar.commit_key=NEW.commit_key AND ar.closed_fence>=NEW.fence AND tc.business_outcome='ABORTED') THEN
   RAISE EXCEPTION 'Lineage closure requires original abort receipt' USING ERRCODE='23514';
  END IF;
  NEW.closed_at=clock_timestamp();
  RETURN NEW;
 END IF;
 IF NEW.state<>'ACTIVE' OR NEW.closed_at IS NOT NULL THEN RAISE EXCEPTION 'New lineage plan must be active' USING ERRCODE='23514'; END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_interaction.turn_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id AND execution_fence=NEW.fence AND authority_generation=NEW.authority_generation AND business_outcome='OPEN' AND active_commit_attempt_id IS NULL AND normal_calls_used=0 AND extra_calls_used=0) THEN
  RAISE EXCEPTION 'Lineage must reserve the original execution before dispatch' USING ERRCODE='23514';
 END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_memory.sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND source_id IN (NEW.candidate_source_id,NEW.delivery_source_id)) OR EXISTS(SELECT 1 FROM dreamecho_memory.lineage_plans WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND (candidate_source_id IN (NEW.candidate_source_id,NEW.delivery_source_id) OR delivery_source_id IN (NEW.candidate_source_id,NEW.delivery_source_id))) THEN
  RAISE EXCEPTION 'Reserved artifacts require fresh identities' USING ERRCODE='23514';
 END IF;
 SELECT count(DISTINCT source->>'sourceId') INTO source_count FROM jsonb_array_elements(NEW.sources) source;
 IF source_count<>jsonb_array_length(NEW.sources) OR EXISTS(SELECT 1 FROM jsonb_array_elements(NEW.sources) source WHERE source->>'sourceId' IN (NEW.candidate_source_id,NEW.delivery_source_id)) THEN RAISE EXCEPTION 'Lineage roots must be distinct real sources' USING ERRCODE='23514'; END IF;
 -- Direct SQL takes the same complete ancestor locks as the Go adapter.
 PERFORM s.source_id FROM dreamecho_memory.sources s JOIN (WITH RECURSIVE ancestors(id) AS(SELECT source->>'sourceId' FROM jsonb_array_elements(NEW.sources) source UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.instance_id=NEW.instance_id AND d.branch_id=NEW.branch_id) SELECT id FROM ancestors) a ON s.source_id=a.id WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id ORDER BY s.source_id FOR SHARE OF s;
 SELECT count(*) INTO actual_count FROM jsonb_array_elements(NEW.sources) source JOIN dreamecho_memory.sources s ON s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id AND s.source_id=source->>'sourceId' AND s.revision=(source->>'sourceRevision')::bigint AND s.content_hash=source->>'contentHash' AND s.lifecycle='ACTIVE' AND dreamecho_memory.source_readable(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id);
 IF actual_count<>source_count THEN RAISE EXCEPTION 'Lineage roots unavailable' USING ERRCODE='23514'; END IF;
 SELECT jsonb_agg(edge) INTO extra FROM(SELECT source->>'sourceId' AS parent_id,NEW.candidate_source_id::text AS child_id FROM jsonb_array_elements(NEW.sources) source UNION SELECT source->>'sourceId',NEW.delivery_source_id::text FROM jsonb_array_elements(NEW.sources) source UNION SELECT NEW.candidate_source_id::text,NEW.delivery_source_id::text) edge;
 PERFORM dreamecho_memory.check_lineage_budget(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,extra);
 RETURN NEW;
END $$;
CREATE TRIGGER lineage_plan_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.lineage_plans FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_lineage_plan();

CREATE OR REPLACE FUNCTION dreamecho_memory.guard_dependency() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_memory.lock_lineage_scope(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id);
 PERFORM dreamecho_memory.check_lineage_budget(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,jsonb_build_array(jsonb_build_object('parent_id',NEW.parent_source_id,'child_id',NEW.child_source_id)));
 RETURN NEW;
END $$;
-- A Core bug cannot commit a terminal turn while leaving its plan active. The
-- deferred check observes the final receipt/settlement/plan state of one TxC.
CREATE FUNCTION dreamecho_memory.check_lineage_turn_closure() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE outcome text; plan_state text;
BEGIN
 SELECT business_outcome INTO outcome FROM dreamecho_interaction.turn_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id;
 SELECT state INTO plan_state FROM dreamecho_memory.lineage_plans WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id;
 IF plan_state IS NOT NULL AND ((outcome='OPEN' AND plan_state<>'ACTIVE') OR (outcome<>'OPEN' AND plan_state<>outcome)) THEN
  RAISE EXCEPTION 'Original terminal outcome and lineage closure must be atomic' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER lineage_turn_closure AFTER INSERT OR UPDATE ON dreamecho_interaction.turn_controls DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.check_lineage_turn_closure();
REVOKE EXECUTE ON FUNCTION dreamecho_memory.lock_lineage_scope(text,text,text,text,text),dreamecho_memory.lineage_graph(text,text,text,text,text,jsonb),dreamecho_memory.check_lineage_budget(text,text,text,text,text,jsonb),dreamecho_memory.guard_lineage_plan() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.lock_lineage_scope(text,text,text,text,text),dreamecho_memory.lineage_graph(text,text,text,text,text,jsonb),dreamecho_memory.check_lineage_budget(text,text,text,text,text,jsonb),dreamecho_memory.guard_lineage_plan() TO dreamecho_core;
REVOKE EXECUTE ON FUNCTION dreamecho_memory.check_lineage_turn_closure() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.check_lineage_turn_closure() TO dreamecho_core;
REVOKE EXECUTE ON FUNCTION dreamecho_memory.gate_scoped_memory_write() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.gate_scoped_memory_write() TO dreamecho_core;
RESET ROLE;
