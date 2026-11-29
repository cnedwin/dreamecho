-- Avoid repeated job-table queries when no cleanup lease is asserted.
-- Every nonempty claim still executes the original live lease/role/scope predicate.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_operations.cleanup_current_job() RETURNS dreamecho_operations.playtest_cleanup_jobs
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE current_job dreamecho_operations.playtest_cleanup_jobs%ROWTYPE;
BEGIN
 IF nullif(current_setting('dreamecho.cleanup_job_id',true),'') IS NULL
 OR nullif(current_setting('dreamecho.cleanup_lease_id',true),'') IS NULL
 OR nullif(current_setting('dreamecho.cleanup_fence',true),'') IS NULL THEN RETURN NULL;END IF;
 SELECT j.* INTO current_job FROM dreamecho_operations.playtest_cleanup_jobs j WHERE j.job_id=nullif(current_setting('dreamecho.cleanup_job_id',true),'')
 AND j.service_login=session_user AND j.state='LEASED' AND j.lease_id=nullif(current_setting('dreamecho.cleanup_lease_id',true),'')
 AND j.fence::text=nullif(current_setting('dreamecho.cleanup_fence',true),'') AND j.lease_until>clock_timestamp()
 AND dreamecho_operations.context_matches(j.tenant_id,j.viewer_principal_id,j.region)
 AND (j.instance_id IS NULL OR dreamecho_operations.object_matches(j.instance_id,j.branch_id));
 IF NOT FOUND THEN RETURN NULL;END IF;
 RETURN current_job;
END $$;
RESET ROLE;
