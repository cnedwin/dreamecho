-- Scheduling permission is separate from player sessions and model dispatch.
DO $roles$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='dreamecho_job_discovery') THEN
  CREATE ROLE dreamecho_job_discovery NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION;
 END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='dreamecho_job_discovery' AND (rolcanlogin OR rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication)) OR pg_has_role('dreamecho_job_discovery','dreamecho_core','MEMBER') OR pg_has_role('dreamecho_job_discovery','dreamecho_migration_owner','MEMBER') THEN
  RAISE EXCEPTION 'Unsafe queue discovery role';
 END IF;
END $roles$;
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.worker_services (
 service_login text PRIMARY KEY CHECK(service_login ~ '^[a-z][a-z0-9_]{2,62}$'),
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 active boolean NOT NULL DEFAULT true,
 authorization_version dreamecho_identity.safe_counter NOT NULL DEFAULT 1 CHECK(authorization_version>0)
);
CREATE FUNCTION dreamecho_operations.guard_worker_service_authorization() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.authorization_version<OLD.authorization_version THEN RAISE EXCEPTION 'Worker service authorization cannot regress' USING ERRCODE='23514'; END IF;
 IF (NEW.active,NEW.region) IS DISTINCT FROM (OLD.active,OLD.region) AND NEW.authorization_version=OLD.authorization_version THEN NEW.authorization_version=OLD.authorization_version+1; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER worker_service_authorization BEFORE UPDATE ON dreamecho_operations.worker_services FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_worker_service_authorization();
ALTER TABLE dreamecho_operations.worker_services ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.worker_services FORCE ROW LEVEL SECURITY;
CREATE POLICY core_registry ON dreamecho_operations.worker_services TO dreamecho_core USING(true) WITH CHECK(true);
CREATE POLICY own_registry ON dreamecho_operations.worker_services TO dreamecho_job_discovery USING(service_login=session_user AND active);
REVOKE ALL ON dreamecho_operations.worker_services FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT,UPDATE ON dreamecho_operations.worker_services TO dreamecho_core;
GRANT USAGE ON SCHEMA dreamecho_operations TO dreamecho_job_discovery;
GRANT SELECT(service_login,region,active) ON dreamecho_operations.worker_services TO dreamecho_job_discovery;

ALTER TABLE dreamecho_operations.jobs
 ADD COLUMN worker_service_login text REFERENCES dreamecho_operations.worker_services(service_login),
 ADD COLUMN accepted_authorization_version dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 ADD COLUMN lease_owner dreamecho_identity.opaque_id CHECK(lease_owner ~ '^de_worker_'),
 ADD COLUMN claim_id dreamecho_identity.opaque_id CHECK(claim_id ~ '^de_claim_'),
 ADD COLUMN lease_generation dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 ADD COLUMN lease_service_version dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 ADD COLUMN lease_until timestamptz,
 ADD COLUMN available_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 ADD COLUMN deadline_at timestamptz NOT NULL DEFAULT(clock_timestamp()+interval '5 minutes'),
 ADD COLUMN last_error_code text CHECK(last_error_code ~ '^[A-Z][A-Z0-9_]{0,63}$'),
 ADD CHECK(deadline_at>available_at),
 ADD CHECK((lease_generation=0 AND lease_service_version=0 AND lease_owner IS NULL AND claim_id IS NULL AND lease_until IS NULL) OR (lease_generation>0 AND lease_service_version>0 AND lease_owner IS NOT NULL AND claim_id IS NOT NULL AND lease_until IS NOT NULL)),
 ADD CHECK(state<>'LEASED' OR (lease_generation>0 AND worker_service_login IS NOT NULL)),
 ADD CHECK(lease_until IS NULL OR lease_until<=deadline_at),
 ADD CHECK(worker_service_login IS NULL OR accepted_authorization_version>0);
CREATE UNIQUE INDEX one_original_execution_job ON dreamecho_operations.jobs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) WHERE job_kind='TURN_EXECUTION';
CREATE INDEX worker_jobs_due ON dreamecho_operations.jobs(worker_service_login,available_at,job_id) WHERE state IN ('PENDING','LEASED');
CREATE POLICY assigned_job_metadata ON dreamecho_operations.jobs TO dreamecho_job_discovery USING(worker_service_login=session_user AND EXISTS(SELECT 1 FROM dreamecho_operations.worker_services s WHERE s.service_login=jobs.worker_service_login AND s.region=jobs.region AND s.active));
GRANT SELECT(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,job_id,job_kind,worker_service_login,state,available_at,lease_until) ON dreamecho_operations.jobs TO dreamecho_job_discovery;
CREATE POLICY assigned_locator_metadata ON dreamecho_operations.resource_locators TO dreamecho_job_discovery USING(EXISTS(SELECT 1 FROM dreamecho_operations.jobs j WHERE j.tenant_id=resource_locators.tenant_id AND j.principal_id=resource_locators.principal_id AND j.region=resource_locators.region AND j.instance_id=resource_locators.instance_id AND j.branch_id=resource_locators.branch_id AND j.turn_id=resource_locators.turn_id AND j.run_id=resource_locators.run_id AND j.worker_service_login=session_user));
GRANT SELECT(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,input_fingerprint,resource_kind) ON dreamecho_operations.resource_locators TO dreamecho_job_discovery;

-- BEFORE STATEMENT precedes a job row lock. Cancellation already takes the
-- same controls before FinishJobs; taking a job first would invert that order.
CREATE FUNCTION dreamecho_operations.gate_job_write() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE t text; p text; r text; i text; b text;
BEGIN
 t=nullif(current_setting('dreamecho.tenant_id',true),''); p=nullif(current_setting('dreamecho.principal_id',true),''); r=nullif(current_setting('dreamecho.region',true),''); i=nullif(current_setting('dreamecho.instance_id',true),''); b=nullif(current_setting('dreamecho.branch_id',true),'');
 IF t IS NULL OR p IS NULL OR r IS NULL OR i IS NULL OR b IS NULL THEN RAISE EXCEPTION 'Scoped job writer context required' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM dreamecho_operations.authority_continuity WHERE tenant_id=t AND principal_id=p AND region=r ORDER BY generation DESC FOR SHARE;
 PERFORM 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b FOR SHARE;
 PERFORM dreamecho_memory.lock_lineage_scope(t,p,r,i,b);
 PERFORM 1 FROM dreamecho_interaction.turn_controls WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b ORDER BY turn_id FOR UPDATE;
 RETURN NULL;
END $$;
CREATE TRIGGER scoped_job_write BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.jobs FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_operations.gate_job_write();

CREATE FUNCTION dreamecho_operations.guard_job_lease() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_interaction.turn_controls%ROWTYPE; blocked boolean; service_version bigint;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original jobs cannot be deleted' USING ERRCODE='23514'; END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.state<>'PENDING' OR NEW.lease_generation<>0 OR NEW.retry_count<>0 THEN RAISE EXCEPTION 'Original job starts pending and unclaimed' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF (to_jsonb(NEW)-ARRAY['worker_service_login','accepted_authorization_version','state','execution_fence','retry_count','lease_owner','claim_id','lease_generation','lease_service_version','lease_until','last_error_code']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['worker_service_login','accepted_authorization_version','state','execution_fence','retry_count','lease_owner','claim_id','lease_generation','lease_service_version','lease_until','last_error_code']) THEN RAISE EXCEPTION 'Original job metadata is immutable' USING ERRCODE='23514'; END IF;
 IF OLD.worker_service_login IS NOT NULL AND NEW.accepted_authorization_version<>OLD.accepted_authorization_version OR NEW.worker_service_login IS NOT DISTINCT FROM OLD.worker_service_login AND NEW.accepted_authorization_version<>OLD.accepted_authorization_version THEN RAISE EXCEPTION 'Accepted worker authorization is immutable' USING ERRCODE='23514'; END IF;
 IF OLD.worker_service_login IS NOT NULL AND NEW.worker_service_login IS DISTINCT FROM OLD.worker_service_login THEN RAISE EXCEPTION 'Worker routing is immutable' USING ERRCODE='23514'; END IF;
 IF NEW.worker_service_login IS DISTINCT FROM OLD.worker_service_login AND (OLD.state<>'PENDING' OR OLD.lease_generation<>0 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.worker_services s WHERE s.service_login=NEW.worker_service_login AND s.region=NEW.region AND s.active)) THEN RAISE EXCEPTION 'Active matching worker assignment required' USING ERRCODE='23514'; END IF;
 IF NEW.execution_fence<OLD.execution_fence OR NEW.lease_generation<OLD.lease_generation OR NEW.retry_count<OLD.retry_count THEN RAISE EXCEPTION 'Job fencing and attempts cannot regress' USING ERRCODE='23514'; END IF;
 IF OLD.state='DEAD_LETTER' AND NEW IS DISTINCT FROM OLD OR OLD.state='DONE' AND NEW.state NOT IN ('DONE','DEAD_LETTER') THEN RAISE EXCEPTION 'Terminal job cannot reopen' USING ERRCODE='23514'; END IF;
 IF OLD.state='RECONCILING' AND NEW.state NOT IN ('RECONCILING','DONE','DEAD_LETTER') THEN RAISE EXCEPTION 'Reconciling original cannot recover execution' USING ERRCODE='23514'; END IF;
 SELECT * INTO c FROM dreamecho_interaction.turn_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id;
 IF NEW.state='LEASED' THEN
  SELECT authorization_version INTO service_version FROM dreamecho_operations.worker_services s WHERE s.service_login=NEW.worker_service_login AND s.region=NEW.region AND s.active FOR SHARE;
  IF service_version IS NULL OR NEW.lease_service_version<>service_version THEN RAISE EXCEPTION 'Current worker service authorization differs from frozen lease' USING ERRCODE='23514'; END IF;
 END IF;
 IF NEW.lease_generation>OLD.lease_generation THEN
  IF NEW.state<>'LEASED' OR NEW.lease_generation<>OLD.lease_generation+1 OR NEW.available_at>clock_timestamp() OR NEW.deadline_at<=clock_timestamp() OR NEW.lease_until<=clock_timestamp() OR NEW.lease_until>clock_timestamp()+interval '90 seconds' OR NEW.worker_service_login IS NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.worker_services s WHERE s.service_login=NEW.worker_service_login AND s.region=NEW.region AND s.active) THEN RAISE EXCEPTION 'Invalid bounded job lease' USING ERRCODE='23514'; END IF;
  IF OLD.lease_generation=0 THEN
   IF OLD.state<>'PENDING' OR NEW.execution_fence<>OLD.execution_fence OR NEW.retry_count<>0 THEN RAISE EXCEPTION 'First claim retains original fence' USING ERRCODE='23514'; END IF;
  ELSIF OLD.state<>'LEASED' OR OLD.lease_until>clock_timestamp() OR NEW.execution_fence<>OLD.execution_fence+1 OR NEW.retry_count<>OLD.retry_count+1 THEN RAISE EXCEPTION 'Only an expired undispatched lease may transfer' USING ERRCODE='23514';
  END IF;
  SELECT EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_authorizations d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.instance_id=NEW.instance_id AND d.branch_id=NEW.branch_id AND d.turn_id=NEW.turn_id AND d.run_id=NEW.run_id AND (d.consumed_at IS NOT NULL OR d.status IN ('SENT','UNKNOWN'))) OR EXISTS(SELECT 1 FROM dreamecho_memory.lineage_plans l WHERE l.tenant_id=NEW.tenant_id AND l.principal_id=NEW.principal_id AND l.region=NEW.region AND l.instance_id=NEW.instance_id AND l.branch_id=NEW.branch_id AND l.turn_id=NEW.turn_id AND l.run_id=NEW.run_id AND l.state='ACTIVE') INTO blocked;
  IF c.business_outcome IS DISTINCT FROM 'OPEN' OR c.active_commit_attempt_id IS NOT NULL OR c.normal_calls_used<>0 OR c.extra_calls_used<>0 OR c.execution_fence<>NEW.execution_fence OR blocked OR EXISTS(SELECT 1 FROM dreamecho_interaction.runs x WHERE x.turn_id=NEW.turn_id AND x.run_id=NEW.run_id AND x.execution_status='RECONCILING') THEN RAISE EXCEPTION 'Consumed or prepared original cannot be reclaimed' USING ERRCODE='23514'; END IF;
 ELSE
  IF (NEW.lease_owner,NEW.claim_id,NEW.execution_fence,NEW.retry_count,NEW.lease_service_version) IS DISTINCT FROM (OLD.lease_owner,OLD.claim_id,OLD.execution_fence,OLD.retry_count,OLD.lease_service_version) THEN RAISE EXCEPTION 'Lease identity changes only on transfer' USING ERRCODE='23514'; END IF;
  IF NEW.lease_until IS DISTINCT FROM OLD.lease_until AND (NEW.state<>'LEASED' OR OLD.state<>'LEASED' OR OLD.lease_until<=clock_timestamp() OR NEW.lease_until<=OLD.lease_until OR NEW.lease_until>clock_timestamp()+interval '90 seconds') THEN RAISE EXCEPTION 'Expired lease cannot renew' USING ERRCODE='23514'; END IF;
 END IF;
 IF NEW.state='PENDING' AND OLD.state<>'PENDING' THEN RAISE EXCEPTION 'A claim cannot reset to pending' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER job_lease_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.jobs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_job_lease();

CREATE FUNCTION dreamecho_operations.check_job_terminal() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE outcome text; control_fence bigint; j record;
BEGIN
 SELECT business_outcome,execution_fence INTO outcome,control_fence FROM dreamecho_interaction.turn_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id;
 FOR j IN SELECT * FROM dreamecho_operations.jobs WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id LOOP
  IF outcome='OPEN' AND j.worker_service_login IS NOT NULL AND j.execution_fence<>control_fence THEN RAISE EXCEPTION 'Job and execution fence must transfer atomically' USING ERRCODE='23514'; END IF;
  IF (outcome='OPEN' AND j.state IN ('DONE','DEAD_LETTER')) OR (outcome<>'OPEN' AND j.state NOT IN ('DONE','DEAD_LETTER')) OR (j.state='DEAD_LETTER' AND (outcome<>'ABORTED' OR NOT EXISTS(SELECT 1 FROM dreamecho_interaction.abort_decision_receipts a WHERE a.turn_id=NEW.turn_id AND a.run_id=NEW.run_id) OR EXISTS(SELECT 1 FROM dreamecho_commerce.reservations x WHERE x.turn_id=NEW.turn_id AND x.run_id=NEW.run_id AND (x.held_units<>0 OR x.captured_units<>0)))) THEN RAISE EXCEPTION 'Job terminal and original accounting closure must be atomic' USING ERRCODE='23514'; END IF;
 END LOOP;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER job_terminal AFTER INSERT OR UPDATE ON dreamecho_operations.jobs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.check_job_terminal();
CREATE CONSTRAINT TRIGGER turn_job_terminal AFTER INSERT OR UPDATE ON dreamecho_interaction.turn_controls DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.check_job_terminal();
REVOKE EXECUTE ON FUNCTION dreamecho_operations.gate_job_write(),dreamecho_operations.guard_job_lease(),dreamecho_operations.check_job_terminal() FROM PUBLIC,dreamecho_runtime;
REVOKE EXECUTE ON FUNCTION dreamecho_operations.guard_worker_service_authorization() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_operations.guard_worker_service_authorization() TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_operations.gate_job_write(),dreamecho_operations.guard_job_lease(),dreamecho_operations.check_job_terminal() TO dreamecho_core;
RESET ROLE;
