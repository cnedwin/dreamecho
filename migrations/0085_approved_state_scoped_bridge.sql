-- The Core choice closure may only assert its exact caller World scope.
-- Keep protected grant reads inside the existing NOLOGIN publication gate.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_world.assert_approved_experiment_state(t text,p text,r text,i text,b text,initial boolean)RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE e dreamecho_world.approved_experiment_entries%ROWTYPE;g dreamecho_content.approved_experiment_access_grants%ROWTYPE;body jsonb;actual jsonb;expected jsonb;rev bigint;scene text;BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RAISE EXCEPTION 'Actual approved World scope required' USING ERRCODE='42501';END IF;
 SELECT * INTO e FROM dreamecho_world.approved_experiment_entries q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b);IF NOT FOUND THEN RETURN;END IF;
 SELECT * INTO g FROM dreamecho_content.approved_experiment_access_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.grant_id,q.instance_id,q.branch_id)=(t,p,r,e.grant_id,i,b);IF NOT FOUND OR g.projection_json IS NULL THEN RAISE EXCEPTION 'Actual approved public source required' USING ERRCODE='23514';END IF;body:=g.projection_json::jsonb;IF g.compiler_policy='dreamecho.approved_experiment.public_projection.v2'THEN PERFORM dreamecho_world.assert_approved_story_v2(t,p,r,i,b,initial);RETURN;END IF;
 SELECT q.revision,s.scene_id INTO rev,scene FROM dreamecho_world.branches q JOIN dreamecho_world.runtime_scenes s USING(tenant_id,principal_id,region,instance_id,branch_id)WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b);
 IF rev IS NULL OR(initial AND rev<>0)OR scene IS DISTINCT FROM body#>>'{scene,sceneId}'THEN RAISE EXCEPTION 'Starter cannot invent scenes or initial revision' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(q.character_id ORDER BY q.character_id)INTO actual FROM dreamecho_world.runtime_characters q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b)AND q.present;SELECT jsonb_agg(q->'characterId'ORDER BY q->>'characterId')INTO expected FROM jsonb_array_elements(body->'characters')q;
 IF actual IS DISTINCT FROM expected OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_characters q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b)AND NOT q.present)OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_inventory q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b))OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b))THEN RAISE EXCEPTION 'Starter permits only its actual public roster and no unapproved gameplay' USING ERRCODE='23514';END IF;
END $$;
GRANT EXECUTE ON FUNCTION dreamecho_world.assert_approved_experiment_state(text,text,text,text,text,boolean) TO dreamecho_core;
RESET ROLE;
