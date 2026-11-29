-- Validate overlapping lineage roots through one complete current-authority union.
-- No permission cache: expiry/revocation/dispatch boundaries remain live and unchanged.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_memory.sources_readable(t text,p text,r text,i text,b text,ids text[]) RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE roots(id) AS MATERIALIZED (SELECT DISTINCT unnest($6)),
 ancestors(id) AS (SELECT id FROM roots UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 external_ancestors(id) AS (SELECT id FROM roots UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e JOIN external_ancestors a ON e.child_id=a.id)
 SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false)
 AND $6 IS NOT NULL AND array_ndims($6)=1 AND cardinality($6) BETWEEN 1 AND 256 AND NOT EXISTS(SELECT 1 FROM roots WHERE id IS NULL)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT EXISTS(SELECT 1 FROM roots x WHERE dreamecho_memory.playtest_source_retired($1,$2,$3,$4,$5,x.id) IS NOT FALSE)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection' AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp() AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources src ON(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id)=($1,$2,$3,$4,$5,a.id) WHERE src.source_kind='content_approved_experiment_projection' AND NOT dreamecho_memory.approved_experiment_source_current($1,$2,$3,$4,$5,a.id))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.branch_fork_copy_current($1,$2,$3,$4,$5,a.id))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.authoring_asset_use_current_v2($1,$2,$3,$4,$5,a.id))
 $$;
 REVOKE ALL ON FUNCTION dreamecho_memory.sources_readable(text,text,text,text,text,text[]) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
 GRANT EXECUTE ON FUNCTION dreamecho_memory.sources_readable(text,text,text,text,text,text[]) TO dreamecho_core;

CREATE OR REPLACE FUNCTION dreamecho_memory.guard_lineage_plan() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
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
 SELECT count(*) INTO actual_count FROM jsonb_array_elements(NEW.sources) source JOIN dreamecho_memory.sources s ON s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.instance_id=NEW.instance_id AND s.branch_id=NEW.branch_id AND s.source_id=source->>'sourceId' AND s.revision=(source->>'sourceRevision')::bigint AND s.content_hash=source->>'contentHash' AND s.lifecycle='ACTIVE';
 IF actual_count<>source_count OR dreamecho_memory.sources_readable(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,ARRAY(SELECT source->>'sourceId' FROM jsonb_array_elements(NEW.sources) source)) IS NOT TRUE THEN RAISE EXCEPTION 'Lineage roots unavailable' USING ERRCODE='23514'; END IF;
 SELECT jsonb_agg(edge) INTO extra FROM(SELECT source->>'sourceId' AS parent_id,NEW.candidate_source_id::text AS child_id FROM jsonb_array_elements(NEW.sources) source UNION SELECT source->>'sourceId',NEW.delivery_source_id::text FROM jsonb_array_elements(NEW.sources) source UNION SELECT NEW.candidate_source_id::text,NEW.delivery_source_id::text) edge;
 PERFORM dreamecho_memory.check_lineage_budget(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,extra);
 RETURN NEW;
END $$;

RESET ROLE;
