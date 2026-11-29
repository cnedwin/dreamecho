-- Restore the asset-authority conjunct while preserving existing function ownership and ACL.

SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id)AS(SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 external_ancestors(id)AS(SELECT $6 UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e JOIN external_ancestors a ON e.child_id=a.id)
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT dreamecho_memory.playtest_source_retired($1,$2,$3,$4,$5,$6)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection'AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp()AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources src ON(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id)=($1,$2,$3,$4,$5,a.id)WHERE src.source_kind='content_approved_experiment_projection'AND NOT dreamecho_memory.approved_experiment_source_current($1,$2,$3,$4,$5,a.id))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.branch_fork_copy_current($1,$2,$3,$4,$5,a.id))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.authoring_asset_use_current_v2($1,$2,$3,$4,$5,a.id))
$$;

CREATE OR REPLACE FUNCTION dreamecho_memory.player_memory_sources_view_lease(t text,p text,r text,i text,b text,source_ids text[])
RETURNS TABLE(issued_at timestamptz,expires_at timestamptz)LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE started timestamptz=clock_timestamp();expiry timestamptz;parent_expiry timestamptz;scope_group record;ids text[];state jsonb;binding text;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 PERFORM dreamecho_memory.lock_branch_fork_instance(t,p,r,i,b);
 SELECT l.expires_at INTO expiry FROM dreamecho_memory.player_memory_sources_view_lease_local_v1(t,p,r,i,b,source_ids)l;
 IF expiry IS NULL THEN RETURN;END IF;
 IF EXISTS(SELECT 1 FROM unnest(source_ids)s WHERE NOT dreamecho_memory.source_readable(t,p,r,i,b,s))THEN RETURN;END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT unnest(source_ids)UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph(t,p,r,i,b)e JOIN ancestors a ON e.child_id=a.id)SELECT array_agg(id ORDER BY id)INTO ids FROM ancestors;
 -- Stable actual source-scope ordering, with one bounded union lease per parent
 -- scope rather than extending the expiry for each individual source/roundtrip.
 FOR scope_group IN SELECT x.parent_branch_id,array_agg(x.source_id::text ORDER BY x.source_id)AS sources FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids)GROUP BY x.parent_branch_id ORDER BY x.parent_branch_id LOOP
  PERFORM set_config('dreamecho.branch_id',scope_group.parent_branch_id,true);
  SELECT l.expires_at INTO parent_expiry FROM dreamecho_memory.player_memory_sources_view_lease(t,p,r,i,scope_group.parent_branch_id,scope_group.sources)l;
  PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
  IF parent_expiry IS NULL THEN RETURN;END IF;expiry=least(expiry,parent_expiry);
 END LOOP;
 -- Each material binding in the complete current lineage bounds this lease.
 FOR binding IN SELECT DISTINCT u.binding_id::text FROM dreamecho_memory.authoring_asset_use_origins u WHERE(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id)=(t,p,r,i,b)AND u.source_id=ANY(ids)ORDER BY 1 LOOP
  state=dreamecho_asset.authoring_asset_use_state_v2(t,p,r,i,b,binding);IF state IS NULL THEN RETURN;END IF;expiry=least(expiry,(state->>'validUntil')::timestamptz);
 END LOOP;
 expiry=least(expiry,started+interval '30 seconds',dreamecho_memory.approved_experiment_sources_until(t,p,r,i,b,source_ids));
 IF expiry<=clock_timestamp()THEN RETURN;END IF;
 RETURN QUERY SELECT started,expiry;
END $$;

RESET ROLE;
