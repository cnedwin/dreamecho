-- Authorize one inherited whole evidence group inside the existing optional-query budget.
-- Metadata discovery does not authorize bodies; every selected source is checked live.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_memory.read_branch_fork_group(t text,p text,r text,i text,b text,purpose_name text,projection text,o text,gid text)
RETURNS SETOF dreamecho_memory.evidence_groups
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE
 link dreamecho_memory.branch_fork_groups%ROWTYPE;
 g dreamecho_memory.evidence_groups%ROWTYPE;
 old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)
   AND dreamecho_operations.object_matches(i,b),false)
   OR purpose_name IS NULL OR purpose_name NOT IN('story_generation','character_response')
   OR projection IS NULL OR projection NOT IN('public','private')
   OR(projection='private' AND NOT coalesce(dreamecho_operations.observer_matches(o),false))
 THEN RAISE EXCEPTION 'Inherited evidence audience denied' USING ERRCODE='42501';END IF;
 SELECT x.* INTO link FROM dreamecho_memory.branch_fork_groups x
 WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.group_id,x.purpose)
   =(t,p,r,i,b,gid,purpose_name)
   AND(x.public OR(projection='private' AND x.observer_id=o));
 IF NOT FOUND THEN RETURN;END IF;
 IF EXISTS(SELECT 1 FROM unnest(link.source_ids)s
   WHERE dreamecho_memory.source_readable(t,p,r,i,b,s) IS NOT TRUE)
 THEN RETURN;END IF;
 PERFORM set_config('dreamecho.branch_id',link.origin_branch_id,true);
 SELECT x.* INTO g FROM dreamecho_memory.evidence_groups x
 WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.group_id,x.purpose)
   =(t,p,r,i,link.origin_branch_id,link.group_id,purpose_name)
   AND x.valid_from<=clock_timestamp()
   AND(x.valid_until IS NULL OR x.valid_until>clock_timestamp())
   AND(x.public OR(projection='private' AND x.observer_id=o))
   AND 'sha256:'||encode(sha256(convert_to(x.components::text,'UTF8')),'hex')=link.components_hash;
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
 IF g.group_id IS NOT NULL THEN RETURN NEXT g;END IF;
EXCEPTION WHEN OTHERS THEN
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
 RAISE;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.read_branch_fork_group(text,text,text,text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.read_branch_fork_group(text,text,text,text,text,text,text,text,text) TO dreamecho_core;
RESET ROLE;
