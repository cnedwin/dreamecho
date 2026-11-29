-- Validate parent certificate unions while retaining original parent governance/source SHARE locks.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_memory.branch_fork_copies_current(t text,p text,r text,i text,b text,ids text[]) RETURNS boolean
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE parent_group record; old_b text=current_setting('dreamecho.branch_id',true); actual_count bigint; all_match boolean; observer_key text=coalesce(current_setting('dreamecho.observer_id',true),'');
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false) OR ids IS NULL OR cardinality(ids)>256 OR (cardinality(ids)>0 AND array_ndims(ids) IS DISTINCT FROM 1) THEN RETURN false;END IF;
 IF array_position(ids,NULL) IS NOT NULL THEN RETURN false;END IF;
 FOR parent_group IN SELECT x.parent_branch_id,array_agg(x.source_id::text ORDER BY x.source_id) AS sources,jsonb_object_agg(x.source_id::text,x.parent_certificates->>observer_key) AS expected FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b) AND x.source_id=ANY(ids) GROUP BY x.parent_branch_id ORDER BY x.parent_branch_id LOOP
  IF parent_group.parent_branch_id=b OR NOT EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.parent_branch_id)=(t,p,r,i,b,parent_group.parent_branch_id)) THEN RETURN false;END IF;
  PERFORM set_config('dreamecho.branch_id',parent_group.parent_branch_id,true);
  PERFORM 1 FROM dreamecho_memory.governance_controls x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,parent_group.parent_branch_id)AND x.read_ready FOR SHARE;
  IF NOT FOUND THEN PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN false;END IF;
  PERFORM x.source_id FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,parent_group.parent_branch_id)AND x.source_id=ANY(parent_group.sources) ORDER BY x.source_id FOR SHARE;
  SELECT count(*),coalesce(bool_and(coalesce(c.certificate IS NOT NULL AND c.certificate=parent_group.expected->>c.source_id,false)),false) INTO actual_count,all_match FROM dreamecho_memory.branch_fork_certificates(t,p,r,i,parent_group.parent_branch_id,parent_group.sources)c;
  PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
  IF actual_count<>cardinality(parent_group.sources) OR NOT all_match THEN RETURN false;END IF;
 END LOOP;
 RETURN true;
EXCEPTION WHEN insufficient_privilege THEN
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN false;
WHEN OTHERS THEN
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RAISE;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.branch_fork_copies_current(text,text,text,text,text,text[]) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.branch_fork_copies_current(text,text,text,text,text,text[]) TO dreamecho_core;

CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id)AS(SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 external_ancestors(id)AS(SELECT $6 UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e JOIN external_ancestors a ON e.child_id=a.id)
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
 external_ancestors(id) AS (SELECT id FROM roots UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e JOIN external_ancestors a ON e.child_id=a.id)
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
