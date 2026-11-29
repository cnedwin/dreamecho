-- DreamEcho approved descendants reuse the original live Content admission.
-- Only branch metadata is readable here; no new grant, observation or body is copied.
SET ROLE dreamecho_migration_owner;
GRANT SELECT ON dreamecho_world.branch_fork_commands TO dreamecho_publication_gate;
CREATE POLICY approved_grant_fork_chain ON dreamecho_world.branch_fork_commands FOR SELECT TO dreamecho_publication_gate
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND instance_id=nullif(current_setting('dreamecho.instance_id',true),''));

CREATE FUNCTION dreamecho_content.read_approved_experiment_grant_direct_v1(t text,p text,r text,i text,b text,id text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.approved_experiment_access_grants%ROWTYPE;BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RAISE EXCEPTION 'Actual player scope required' USING ERRCODE='42501';END IF;
 SELECT * INTO g FROM dreamecho_content.approved_experiment_access_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.grant_id)=(t,p,r,i,b,id)FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Actual Content grant missing' USING ERRCODE='P6304';END IF;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,g.author_principal_id,r)::text,0));
 PERFORM 1 FROM dreamecho_content.publication_ugc_policies policy JOIN dreamecho_content.publication_ugc_submissions s ON(s.tenant_id,s.region,s.binding_hash)=(policy.tenant_id,policy.region,g.publication_binding_hash)AND s.principal_id=g.author_principal_id AND s.binding_json->>'policyHash'=policy.policy_hash WHERE policy.tenant_id=t AND policy.region=r FOR SHARE OF policy;
 PERFORM 1 FROM dreamecho_content.publication_ugc_reviewer_authorizations a JOIN dreamecho_content.publication_ugc_reviews q ON(q.tenant_id,q.principal_id,q.region,q.reviewer_authorization_id)=(a.tenant_id,a.principal_id,a.region,a.authorization_id)JOIN dreamecho_content.publication_ugc_publications pub ON(pub.tenant_id,pub.principal_id,pub.region,pub.submission_id)=(q.tenant_id,q.principal_id,q.region,q.submission_id)WHERE(pub.tenant_id,pub.principal_id,pub.region,pub.publication_id)=(t,g.author_principal_id,r,g.publication_id)FOR SHARE OF a;
 PERFORM 1 FROM dreamecho_content.publication_ugc_validator_authorizations a JOIN dreamecho_content.publication_ugc_validation_reports v ON(v.tenant_id,v.region,v.validator_authorization_id)=(a.tenant_id,a.region,a.authorization_id)WHERE(v.tenant_id,v.principal_id,v.region,v.binding_hash)=(t,g.author_principal_id,r,g.publication_binding_hash)FOR SHARE OF a;
 IF dreamecho_content.approved_experiment_grant_active(t,p,r,i,b,id)IS NOT TRUE THEN RAISE EXCEPTION 'Actual Content grant no longer active' USING ERRCODE='P6301';END IF;
 RETURN jsonb_build_object('grant',g.grant_json,'projection',g.projection_json::jsonb,'databaseNow',dreamecho_content.playtest_timestamp(clock_timestamp()));
END $$;

CREATE OR REPLACE FUNCTION dreamecho_content.read_approved_experiment_grant(t text,p text,r text,i text,b text,id text) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE root_branch text;invalid_chain boolean;result jsonb;prior_observer text=coalesce(current_setting('dreamecho.observer_id',true),'');
BEGIN
 IF dreamecho_operations.context_matches(t,p,r) IS NOT TRUE OR dreamecho_operations.object_matches(i,b) IS NOT TRUE THEN RAISE EXCEPTION 'Actual player scope required' USING ERRCODE='42501';END IF;
 -- An existing direct grant always wins, including its revoked/expired denial.
 SELECT q.branch_id INTO root_branch FROM dreamecho_content.approved_experiment_access_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.grant_id)=(t,p,r,i,b,id);
 IF NOT FOUND THEN
  WITH RECURSIVE path(branch_id,depth,visited,cycle) AS(
   SELECT b,0,ARRAY[b]::text[],false UNION ALL
   SELECT c.parent_branch_id::text,a.depth+1,a.visited||c.parent_branch_id::text,c.parent_branch_id::text=ANY(a.visited)
   FROM path a JOIN dreamecho_world.branch_fork_commands c ON c.branch_id=a.branch_id
   WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id)=(t,p,r,i) AND a.depth<16 AND NOT a.cycle
  )
  SELECT EXISTS(SELECT 1 FROM path WHERE cycle) OR EXISTS(SELECT 1 FROM path a JOIN dreamecho_world.branch_fork_commands c ON c.branch_id=a.branch_id WHERE a.depth=16 AND(c.tenant_id,c.principal_id,c.region,c.instance_id)=(t,p,r,i)),
   (SELECT q.branch_id FROM path a JOIN dreamecho_content.approved_experiment_access_grants q ON q.branch_id=a.branch_id WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.grant_id)=(t,p,r,i,id) ORDER BY a.depth LIMIT 1)
   INTO invalid_chain,root_branch;
  IF invalid_chain THEN RAISE EXCEPTION 'Approved grant fork ancestry invalid' USING ERRCODE='23514';END IF;
 END IF;
 IF root_branch IS NULL THEN RAISE EXCEPTION 'Actual Content grant missing' USING ERRCODE='P6304';END IF;
 PERFORM set_config('dreamecho.branch_id',root_branch,true);
 BEGIN
  result=dreamecho_content.read_approved_experiment_grant_direct_v1(t,p,r,i,root_branch,id);
  IF dreamecho_operations.context_matches(t,p,r) IS NOT TRUE OR dreamecho_operations.object_matches(i,root_branch) IS NOT TRUE OR coalesce(current_setting('dreamecho.observer_id',true),'')<>prior_observer THEN RAISE EXCEPTION 'Approved origin read changed scope' USING ERRCODE='42501';END IF;
 EXCEPTION WHEN OTHERS THEN
  PERFORM set_config('dreamecho.branch_id',b,true),set_config('dreamecho.observer_id',prior_observer,true);RAISE;
 END;
 PERFORM set_config('dreamecho.branch_id',b,true),set_config('dreamecho.observer_id',prior_observer,true);
 RETURN result;
END $$;

REVOKE ALL ON FUNCTION dreamecho_content.read_approved_experiment_grant_direct_v1(text,text,text,text,text,text) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
GRANT CREATE ON SCHEMA dreamecho_content TO dreamecho_publication_gate;
ALTER FUNCTION dreamecho_content.read_approved_experiment_grant_direct_v1(text,text,text,text,text,text) OWNER TO dreamecho_publication_gate;
REVOKE CREATE ON SCHEMA dreamecho_content FROM dreamecho_publication_gate;
RESET ROLE;
