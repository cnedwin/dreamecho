-- Reuse the live plan edges within one source-read evaluation.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id)AS(SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 active_edges AS MATERIALIZED (
  SELECT e.parent_id,e.child_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e
  WHERE EXISTS(SELECT 1 FROM dreamecho_memory.lineage_plans lp WHERE
    (lp.tenant_id,lp.principal_id,lp.region,lp.instance_id,lp.branch_id)=($1,$2,$3,$4,$5) AND lp.state='ACTIVE')
 ),
 external_ancestors(id) AS (
  SELECT id FROM ancestors UNION
  SELECT e.parent_id FROM active_edges e JOIN external_ancestors a ON e.child_id=a.id
 )
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT dreamecho_memory.playtest_source_retired($1,$2,$3,$4,$5,$6)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection'AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp()AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources src ON(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id)=($1,$2,$3,$4,$5,a.id)WHERE src.source_kind='content_approved_experiment_projection'AND NOT dreamecho_memory.approved_experiment_source_current($1,$2,$3,$4,$5,a.id))
 AND dreamecho_memory.branch_fork_copies_current($1,$2,$3,$4,$5,ARRAY(SELECT a.id FROM external_ancestors a ORDER BY a.id))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.authoring_asset_use_current_v2($1,$2,$3,$4,$5,a.id))
$$;

CREATE OR REPLACE FUNCTION dreamecho_memory.sources_readable(t text,p text,r text,i text,b text,ids text[]) RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE roots(id) AS MATERIALIZED (SELECT DISTINCT unnest($6)),
 ancestors(id) AS (SELECT id FROM roots UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 active_edges AS MATERIALIZED (
  SELECT e.parent_id,e.child_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e
  WHERE EXISTS(SELECT 1 FROM dreamecho_memory.lineage_plans lp WHERE
    (lp.tenant_id,lp.principal_id,lp.region,lp.instance_id,lp.branch_id)=($1,$2,$3,$4,$5) AND lp.state='ACTIVE')
 ),
 external_ancestors(id) AS (
  SELECT id FROM ancestors UNION
  SELECT e.parent_id FROM active_edges e JOIN external_ancestors a ON e.child_id=a.id
 )
 SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false)
 AND $6 IS NOT NULL AND array_ndims($6)=1 AND cardinality($6) BETWEEN 1 AND 256 AND NOT EXISTS(SELECT 1 FROM roots WHERE id IS NULL)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT EXISTS(SELECT 1 FROM roots x WHERE dreamecho_memory.playtest_source_retired($1,$2,$3,$4,$5,x.id) IS NOT FALSE)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection' AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp() AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources src ON(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id)=($1,$2,$3,$4,$5,a.id) WHERE src.source_kind='content_approved_experiment_projection' AND NOT dreamecho_memory.approved_experiment_source_current($1,$2,$3,$4,$5,a.id))
 AND dreamecho_memory.branch_fork_copies_current($1,$2,$3,$4,$5,ARRAY(SELECT a.id FROM external_ancestors a ORDER BY a.id))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.authoring_asset_use_current_v2($1,$2,$3,$4,$5,a.id))
 $$;

RESET ROLE;
