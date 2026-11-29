-- Strict total-order keyset scans stay within the assigned service and region.
-- No queue state, deadline, authorization or RLS policy changes are introduced.
SET ROLE dreamecho_migration_owner;
CREATE INDEX worker_jobs_fair_scan ON dreamecho_operations.jobs(worker_service_login,region,available_at,job_id,turn_id)
 WHERE job_kind='TURN_EXECUTION' AND state IN ('PENDING','LEASED');
RESET ROLE;
