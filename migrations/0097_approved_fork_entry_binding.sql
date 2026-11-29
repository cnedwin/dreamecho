-- A fork resolves its original private OR approved entry without creating an adoption.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_world.branch_fork_entry_binding(t text,p text,r text,i text,b text) RETURNS jsonb
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE root_branch text;invalid_chain boolean;result jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false) THEN RETURN NULL;END IF;
 WITH RECURSIVE path(branch_id,depth,visited,cycle)AS(
  SELECT b,0,ARRAY[b]::text[],false UNION ALL
  SELECT x.parent_branch_id::text,a.depth+1,a.visited||x.parent_branch_id::text,x.parent_branch_id::text=ANY(a.visited)
  FROM dreamecho_world.branch_fork_commands x JOIN path a ON x.branch_id=a.branch_id
  WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id)=(t,p,r,i) AND a.depth<16 AND NOT a.cycle
 ), entries AS(
  SELECT e.branch_id FROM dreamecho_world.instance_entry_bindings e WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id)=(t,p,r,i)
  UNION SELECT e.branch_id FROM dreamecho_world.approved_experiment_entries e WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id)=(t,p,r,i)
 )
 SELECT EXISTS(SELECT 1 FROM path WHERE cycle) OR EXISTS(SELECT 1 FROM path a JOIN dreamecho_world.branch_fork_commands x ON x.branch_id=a.branch_id WHERE a.depth=16 AND(x.tenant_id,x.principal_id,x.region,x.instance_id)=(t,p,r,i)),
 (SELECT e.branch_id FROM path a JOIN entries e USING(branch_id) ORDER BY a.depth LIMIT 1) INTO invalid_chain,root_branch;
 IF invalid_chain THEN RAISE EXCEPTION 'Fork entry ancestry invalid' USING ERRCODE='23514';END IF;
 IF root_branch IS NULL THEN RETURN NULL;END IF;
 SELECT jsonb_build_object('Kind','approved_experiment','ContentVersion',e.content_version,'BindingHash',e.binding_hash,'OriginJSON',encode(convert_to(e.origin_json::text,'UTF8'),'base64'),'JSON',encode(e.binding_json,'base64'),'IngressSourceID',e.ingress_source_id,'IngressContentHash',e.projection_hash)
 INTO result FROM dreamecho_world.approved_experiment_entries e WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,root_branch);
 IF FOUND THEN RETURN result;END IF;
 SELECT jsonb_build_object('Kind',e.entry_kind,'ContentVersion',e.content_version,'BindingHash',coalesce(e.binding_hash,''),'OriginJSON',encode(convert_to(coalesce(e.origin_json::text,''),'UTF8'),'base64'),'JSON',encode(coalesce(e.binding_json,''::bytea),'base64'),'IngressSourceID',coalesce(e.ingress_source_id,''),'IngressContentHash',coalesce(e.projection_hash,''))
 INTO result FROM dreamecho_world.instance_entry_bindings e WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,root_branch);
 RETURN result;
END $$;
RESET ROLE;
