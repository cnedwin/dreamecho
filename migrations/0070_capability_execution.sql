-- DreamEcho capability execution foundation, imported after isolated PostgreSQL validation.
-- 0001-0069 remain unchanged. Capability services stay default-off.
-- Source package comments below describe their preparation history, not enablement.
-- Source: work/full-code-wave/media-generation/package-01/0070_capability_execution.sql
-- SCRATCH 0070, NOT INSTALLED. Owner: media-generation. Root installs only after
-- canonical contracts/shared closure review. No old PK/FK or originals removed.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_operations.image_video_execution_backends(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 deployment_id dreamecho_identity.opaque_id NOT NULL,revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 capability text NOT NULL CHECK(capability IN('story_image','story_video','ugc_image','ugc_video')),
 logical_model_key text NOT NULL,provider_profile_key text NOT NULL,provider_model_key text NOT NULL,
 provider_identity text NOT NULL CHECK(provider_identity~'^http-media:[0-9a-f]{64}$'),
 physical_binding_hash dreamecho_identity.digest NOT NULL,configuration_hash dreamecho_identity.digest NOT NULL,
 execution_login name NOT NULL,worker_id dreamecho_identity.opaque_id NOT NULL,writer_id dreamecho_identity.opaque_id NOT NULL,
 authority_identity_hash dreamecho_identity.digest NOT NULL,
 backend_json text NOT NULL CHECK(octet_length(backend_json)BETWEEN 2 AND 32768),
 max_in_flight integer NOT NULL CHECK(max_in_flight BETWEEN 1 AND 128),max_calls_per_minute integer NOT NULL CHECK(max_calls_per_minute BETWEEN 1 AND 60000),
 active boolean NOT NULL,is_current boolean NOT NULL,valid_until timestamptz NOT NULL,
 approval_operation_id dreamecho_identity.opaque_id NOT NULL,approval_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,region,deployment_id,revision),
 FOREIGN KEY(tenant_id,region,physical_binding_hash)REFERENCES dreamecho_operations.provider_physical_roots
);
-- Model DTO uses lower camel case. Registry guards below verify the entire
-- scalar projection against the exact reviewed JSON, not self-asserted labels.
CREATE UNIQUE INDEX image_video_backend_current ON dreamecho_operations.image_video_execution_backends(tenant_id,region,capability,logical_model_key)WHERE is_current;
CREATE UNIQUE INDEX image_video_backend_physical_root ON dreamecho_operations.image_video_execution_backends(tenant_id,region,physical_binding_hash)WHERE revision=1;
CREATE FUNCTION dreamecho_operations.guard_image_video_backend()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb;m jsonb;root_hash text;latest bigint;
BEGIN
 IF TG_OP='DELETE' OR NOT dreamecho_operations.routing_infrastructure_admin() OR NOT dreamecho_operations.author_execution_login_safe(NEW.execution_login,false)THEN RAISE EXCEPTION 'Reviewed media infrastructure registration required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'AND(to_jsonb(NEW)-ARRAY['active','is_current'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['active','is_current'])THEN RAISE EXCEPTION 'Immutable backend revision' USING ERRCODE='23514';END IF;
 j:=NEW.backend_json::jsonb;m:=j->'Model';
 IF(m->>'deploymentId',m->>'configurationHash',m->>'physicalBindingHash',m->>'providerIdentity',m->>'providerProfileKey',m->>'providerModelKey',m->>'logicalModelKey')IS DISTINCT FROM(NEW.deployment_id::text,NEW.configuration_hash::text,NEW.physical_binding_hash::text,NEW.provider_identity,NEW.provider_profile_key,NEW.provider_model_key,NEW.logical_model_key)
 OR(m->>'deploymentRevision')::bigint IS DISTINCT FROM NEW.revision OR(j->>'AssignedServiceLogin',j->>'WorkerID',j->>'WriterID',j->>'AuthorityIdentityHash')IS DISTINCT FROM(NEW.execution_login::text,NEW.worker_id::text,NEW.writer_id::text,NEW.authority_identity_hash::text)
 OR(j->>'MaxCallsPerMinute')::integer IS DISTINCT FROM NEW.max_calls_per_minute OR(m->>'validUntil')::timestamptz IS DISTINCT FROM NEW.valid_until
 THEN RAISE EXCEPTION 'Exact registered media backend required' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT'AND NEW.revision>1 THEN
  SELECT physical_binding_hash INTO root_hash FROM dreamecho_operations.image_video_execution_backends WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND deployment_id=NEW.deployment_id AND revision=1 FOR UPDATE;
  SELECT max(revision)INTO latest FROM dreamecho_operations.image_video_execution_backends WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND deployment_id=NEW.deployment_id;
  IF root_hash IS DISTINCT FROM NEW.physical_binding_hash OR latest+1 IS DISTINCT FROM NEW.revision OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_backends WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND deployment_id=NEW.deployment_id AND revision=1 AND execution_login=NEW.execution_login)THEN RAISE EXCEPTION 'Contiguous same physical backend and worker history required' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER image_video_backend_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.image_video_execution_backends FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_image_video_backend();

CREATE TABLE dreamecho_operations.capability_execution_quotes(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 quote_id dreamecho_identity.opaque_id NOT NULL,plan_hash dreamecho_identity.digest NOT NULL,
 plan_json text NOT NULL CHECK(octet_length(plan_json)BETWEEN 2 AND 65536 AND plan_hash=dreamecho_commerce.performance_account_raw_hash(plan_json)),
 frozen_json text NOT NULL CHECK(octet_length(frozen_json)BETWEEN 2 AND 1048576),
 PRIMARY KEY(tenant_id,principal_id,region,quote_id),UNIQUE(tenant_id,principal_id,region,plan_hash),
 FOREIGN KEY(tenant_id,principal_id,region,quote_id)REFERENCES dreamecho_commerce.performance_retail_quotes
);
CREATE TRIGGER capability_quote_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.capability_execution_quotes FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_operations.guard_capability_quote()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;p jsonb;
BEGIN
 SELECT * INTO STRICT q FROM dreamecho_commerce.performance_retail_quotes WHERE(tenant_id,principal_id,region,quote_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id)FOR SHARE;
 p:=NEW.plan_json::jsonb;
 IF p->>'schemaVersion'IS DISTINCT FROM'2' OR(p->>'quoteId',p->>'ownerScopeHash',p->>'requiredRole',p->>'policyHash',p->>'inputHash',p->>'capability',p->>'userChargeUnits')IS DISTINCT FROM(q.quote_id::text,q.owner_scope_hash::text,q.required_role,q.source_policy_hash::text,q.terms_json::jsonb->'task'->>'inputHash',q.terms_json::jsonb->'task'->'selection'->>'capability',q.terms_json::jsonb->'price'->>'chargeUnits')
 OR NEW.frozen_json::jsonb->'Plan'IS DISTINCT FROM p OR NEW.frozen_json::jsonb->>'PlanHash'IS DISTINCT FROM NEW.plan_hash::text
 OR(p->'pool'->>'noAdditionalUserCharge')::boolean IS DISTINCT FROM true
 THEN RAISE EXCEPTION 'Actual quote and frozen procurement binding required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER capability_quote_guard BEFORE INSERT ON dreamecho_operations.capability_execution_quotes FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_capability_quote();

CREATE TABLE dreamecho_operations.image_video_execution_jobs(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,task_id dreamecho_identity.opaque_id NOT NULL UNIQUE,plan_hash dreamecho_identity.digest NOT NULL,
 required_role text NOT NULL CHECK(required_role IN('AUTHOR','PLAYER')),source_kind text NOT NULL CHECK(source_kind IN('author_creator','world_committed')),
 idempotency_key text NOT NULL CHECK(idempotency_key~'^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 task_json text NOT NULL CHECK(octet_length(task_json)BETWEEN 2 AND 2097152),
 task_hash dreamecho_identity.digest NOT NULL,admission_hash dreamecho_identity.digest NOT NULL,
 state text NOT NULL DEFAULT'PENDING'CHECK(state IN('PENDING','LEASED','RECONCILING','DONE')),
 task_version dreamecho_identity.safe_counter NOT NULL DEFAULT 1 CHECK(task_version>0),
 claim_id dreamecho_identity.opaque_id,lease_epoch dreamecho_identity.safe_counter NOT NULL DEFAULT 0,lease_until timestamptz,
 deadline_at timestamptz NOT NULL,terminal_hash dreamecho_identity.digest,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(tenant_id,principal_id,region,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_commerce.performance_admissions,
 FOREIGN KEY(tenant_id,principal_id,region,plan_hash)REFERENCES dreamecho_operations.capability_execution_quotes(tenant_id,principal_id,region,plan_hash),
 CHECK((required_role='AUTHOR'AND source_kind='author_creator')OR(required_role='PLAYER'AND source_kind='world_committed')),
 CHECK((lease_epoch=0 AND claim_id IS NULL AND lease_until IS NULL)OR(lease_epoch>0 AND claim_id IS NOT NULL AND lease_until IS NOT NULL AND lease_until<=deadline_at)),
 CHECK((state='DONE')=(terminal_hash IS NOT NULL))
);
CREATE FUNCTION dreamecho_operations.guard_image_video_job()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;p jsonb;j jsonb;
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Execution original is permanent' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)FOR UPDATE;
 IF TG_OP='UPDATE'THEN
  IF c.assigned_service_login::text IS DISTINCT FROM session_user::text OR(to_jsonb(NEW)-ARRAY['state','task_version','claim_id','lease_epoch','lease_until','terminal_hash'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['state','task_version','claim_id','lease_epoch','lease_until','terminal_hash'])OR NEW.task_version<>OLD.task_version+1 THEN RAISE EXCEPTION 'Current worker and immutable task binding required' USING ERRCODE='42501';END IF;
  IF OLD.claim_id IS NULL THEN
   IF OLD.state<>'PENDING'OR NEW.state<>'LEASED'OR NEW.claim_id IS NULL OR NEW.lease_epoch<>1 THEN RAISE EXCEPTION 'First actual visual claim required' USING ERRCODE='23514';END IF;
  ELSIF NEW.claim_id IS DISTINCT FROM OLD.claim_id OR NEW.lease_epoch<>OLD.lease_epoch THEN RAISE EXCEPTION 'Recovery preserves original claim and consumed execution epoch' USING ERRCODE='23514';END IF;
  IF NEW.state='DONE'AND NEW.terminal_hash IS DISTINCT FROM c.terminal_hash THEN RAISE EXCEPTION 'Actual financial terminal required' USING ERRCODE='23514';END IF;
  IF OLD.state='DONE'THEN RAISE EXCEPTION 'Terminal task cannot reopen' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 SELECT * INTO STRICT a FROM dreamecho_commerce.performance_admissions WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 SELECT plan_json::jsonb INTO STRICT p FROM dreamecho_operations.capability_execution_quotes WHERE(tenant_id,principal_id,region,plan_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.plan_hash);
 j:=NEW.task_json::jsonb;
 IF(a.content_hash,a.task_hash,a.quote_id::text,a.input_hash::text)IS DISTINCT FROM(NEW.admission_hash,NEW.task_hash,p->>'quoteId',p->>'inputHash') OR j->'Plan'IS DISTINCT FROM p
 OR(j->'Receipt'->>'operationId',j->'Receipt'->>'taskId',j->'Receipt'->>'admissionContentHash',j->>'AssignedServiceLogin',j->>'WorkerID',j->>'AssignmentID',j->>'WriterID')IS DISTINCT FROM(NEW.operation_id::text,NEW.task_id::text,NEW.admission_hash::text,c.assigned_service_login::text,c.worker_id,c.assignment_id,c.writer_id)
 OR NEW.required_role IS DISTINCT FROM p->>'requiredRole'OR NEW.source_kind IS DISTINCT FROM j->'Source'->>'kind'OR NEW.deadline_at>c.deadline_text::timestamptz OR c.business_outcome<>'OPEN'
 THEN RAISE EXCEPTION 'Existing admission, task and actual writer binding required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER image_video_job_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.image_video_execution_jobs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_image_video_job();

-- Shared public-editor projection dispatches by the persisted job, never a
-- caller-selected kind. The existing text claim protocol remains unchanged.
CREATE FUNCTION dreamecho_operations.require_author_editor_execution_claim(t text,p text,r text,o text,w jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.image_video_execution_jobs%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;a dreamecho_operations.authority_continuity%ROWTYPE;claim jsonb;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.image_video_execution_jobs WHERE(tenant_id,principal_id,region,operation_id)=(t,p,r,o)FOR SHARE;
 IF j.operation_id IS NULL THEN PERFORM dreamecho_operations.require_author_execution_claim(t,p,r,o);RETURN;END IF;
 PERFORM dreamecho_commerce.require_performance_operation_worker(t,p,r,w,true);
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(t,p,r,o);
 SELECT * INTO a FROM dreamecho_operations.authority_continuity WHERE(tenant_id,principal_id,region)=(t,p,r)ORDER BY generation DESC LIMIT 1;
 claim:=nullif(current_setting('dreamecho.visual_execution.claim',true),'')::jsonb;
 IF w->>'operationId' IS DISTINCT FROM o OR j.required_role<>'AUTHOR'OR j.source_kind<>'author_creator'
 OR nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL
 OR j.state<>'LEASED'OR j.claim_id IS NULL OR j.lease_epoch<1 OR j.lease_until<=clock_timestamp()OR j.deadline_at<=clock_timestamp()OR c.business_outcome<>'OPEN'
 OR claim IS NULL OR(claim->>'operationId',claim->>'taskId',claim->>'claimId')IS DISTINCT FROM(o,j.task_id::text,j.claim_id::text)
 OR(claim->>'leaseEpoch')::bigint IS DISTINCT FROM j.lease_epoch OR(claim->>'taskVersion')::bigint IS DISTINCT FROM j.task_version OR(claim->>'leaseUntil')::timestamptz IS DISTINCT FROM j.lease_until
 OR NOT dreamecho_operations.author_execution_login_safe(c.assigned_service_login,false)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_backends b WHERE b.tenant_id=t AND b.region=r AND b.active AND b.is_current AND b.valid_until>clock_timestamp()
 AND b.execution_login=c.assigned_service_login AND b.worker_id=c.worker_id AND b.writer_id=c.writer_id
 AND b.authority_identity_hash=a.proof_hash AND b.authority_identity_hash=a.history_scope_hash AND b.authority_identity_hash=a.dispatch_budget_scope_hash
 AND b.capability=j.task_json::jsonb->'Plan'->>'capability'
 AND EXISTS(SELECT 1 FROM jsonb_array_elements(j.task_json::jsonb->'Plan'->'models')m WHERE m=b.backend_json::jsonb->'Model')FOR SHARE OF b)
 THEN RAISE EXCEPTION 'Exact current registered visual editor claim required' USING ERRCODE='42501';END IF;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.require_author_editor_execution_claim(text,text,text,text,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.require_author_editor_execution_claim(text,text,text,text,jsonb)TO dreamecho_core;

CREATE TABLE dreamecho_operations.capability_execution_health(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,capability text NOT NULL,provider_profile_key text NOT NULL,deployment_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),health_json text NOT NULL CHECK(octet_length(health_json)BETWEEN 2 AND 16384),
 PRIMARY KEY(tenant_id,region,capability,provider_profile_key,deployment_id)
);
CREATE TABLE dreamecho_operations.capability_execution_dispatches(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,task_id dreamecho_identity.opaque_id NOT NULL,
 source_kind text NOT NULL CHECK(source_kind IN('author_creator','world_committed','author_text')),
 required_role text NOT NULL CHECK(required_role IN('AUTHOR','PLAYER')),
 image_task_id dreamecho_identity.opaque_id,author_task_id dreamecho_identity.opaque_id,
 action text NOT NULL CHECK(action IN('generate','poll')),attempt_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 dispatch_id dreamecho_identity.opaque_id NOT NULL UNIQUE,provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 plan_hash dreamecho_identity.digest NOT NULL,request_hash dreamecho_identity.digest NOT NULL,
 model_index integer NOT NULL CHECK(model_index BETWEEN 0 AND 2),attempt_number integer NOT NULL CHECK(attempt_number BETWEEN 1 AND 5),budget_kind text NOT NULL CHECK(budget_kind IN('normal','extra','poll')),
 provider_identity text NOT NULL,provider_profile_key text NOT NULL,provider_model_key text NOT NULL,provider_idempotency_key text NOT NULL UNIQUE,
 deployment_id dreamecho_identity.opaque_id NOT NULL,deployment_revision dreamecho_identity.safe_counter NOT NULL,physical_binding_hash dreamecho_identity.digest NOT NULL,
 supplier_currency text NOT NULL,supplier_upper_bound_minor dreamecho_identity.safe_counter NOT NULL CHECK(supplier_upper_bound_minor>0),
 original_provider_call_id dreamecho_identity.opaque_id,provider_job_id text,poll_sequence integer,
 request_json text NOT NULL CHECK(octet_length(request_json)BETWEEN 2 AND 1179648),
 claim_id dreamecho_identity.opaque_id NOT NULL,lease_epoch dreamecho_identity.safe_counter NOT NULL CHECK(lease_epoch>0),
 control_version dreamecho_identity.safe_counter NOT NULL,fence dreamecho_identity.safe_counter NOT NULL,authority_generation dreamecho_identity.safe_counter NOT NULL,
 consumed_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_commerce.performance_operation_controls,
 FOREIGN KEY(image_task_id)REFERENCES dreamecho_operations.image_video_execution_jobs(task_id),
 FOREIGN KEY(tenant_id,principal_id,region,author_task_id)REFERENCES dreamecho_operations.author_execution_tasks,
 FOREIGN KEY(tenant_id,principal_id,region,plan_hash)REFERENCES dreamecho_operations.capability_execution_quotes(tenant_id,principal_id,region,plan_hash),
 FOREIGN KEY(original_provider_call_id)REFERENCES dreamecho_operations.capability_execution_dispatches(provider_call_id),
 CHECK((source_kind='author_text'AND required_role='AUTHOR'AND author_task_id=task_id AND image_task_id IS NULL)OR(source_kind IN('author_creator','world_committed')AND image_task_id=task_id AND author_task_id IS NULL)),
 CHECK((action='generate'AND budget_kind IN('normal','extra')AND original_provider_call_id IS NULL AND provider_job_id IS NULL AND poll_sequence IS NULL)OR(action='poll'AND budget_kind='poll'AND original_provider_call_id IS NOT NULL AND provider_job_id IS NOT NULL AND poll_sequence BETWEEN 1 AND 32)),
 CHECK(expires_at>consumed_at)
);
CREATE UNIQUE INDEX capability_generation_sequence ON dreamecho_operations.capability_execution_dispatches(tenant_id,principal_id,region,operation_id,attempt_number)WHERE action='generate';
CREATE UNIQUE INDEX capability_poll_sequence ON dreamecho_operations.capability_execution_dispatches(original_provider_call_id,poll_sequence)WHERE action='poll';
CREATE TRIGGER capability_dispatch_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.capability_execution_dispatches FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TABLE dreamecho_operations.capability_execution_observations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 provider_call_id dreamecho_identity.opaque_id NOT NULL,outcome text NOT NULL CHECK(outcome IN('pending','proposed','unknown','excluded')),
 observation_json text NOT NULL CHECK(octet_length(observation_json)BETWEEN 2 AND 32768),observation_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_operations.capability_execution_dispatches,
 CHECK(observation_hash=dreamecho_commerce.performance_account_raw_hash(observation_json))
);
CREATE TRIGGER capability_observation_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.capability_execution_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TABLE dreamecho_operations.capability_execution_provider_jobs(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 original_provider_call_id dreamecho_identity.opaque_id NOT NULL,provider_job_id text NOT NULL CHECK(length(provider_job_id)BETWEEN 1 AND 128),
 job_json text NOT NULL CHECK(octet_length(job_json)BETWEEN 2 AND 16384),
 PRIMARY KEY(tenant_id,principal_id,region,original_provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region,original_provider_call_id)REFERENCES dreamecho_operations.capability_execution_observations
);
CREATE TRIGGER capability_provider_job_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.capability_execution_provider_jobs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TABLE dreamecho_operations.image_video_execution_stages(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,provider_call_id dreamecho_identity.opaque_id NOT NULL,
 intent_json text NOT NULL CHECK(octet_length(intent_json)BETWEEN 2 AND 32768),
 state text NOT NULL CHECK(state IN('pending','adopted','erasure_pending','erased')),
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.image_video_execution_jobs,
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_operations.capability_execution_observations
);

-- RLS is forced for the infrastructure registry and every owner metadata row.
ALTER TABLE dreamecho_operations.image_video_execution_backends ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.image_video_execution_backends FORCE ROW LEVEL SECURITY;
CREATE POLICY image_video_backend_core ON dreamecho_operations.image_video_execution_backends TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''))WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
CREATE POLICY image_video_backend_admin ON dreamecho_operations.image_video_execution_backends TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin())WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
ALTER TABLE dreamecho_operations.capability_execution_health ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.capability_execution_health FORCE ROW LEVEL SECURITY;
CREATE POLICY capability_health_core ON dreamecho_operations.capability_execution_health TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''))WITH CHECK(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
DO $rls$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['capability_execution_quotes','image_video_execution_jobs','capability_execution_dispatches','capability_execution_observations','capability_execution_provider_jobs','image_video_execution_stages']LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY capability_execution_owner ON dreamecho_operations.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
 END LOOP;
END $rls$;
GRANT SELECT,INSERT ON dreamecho_operations.capability_execution_quotes,dreamecho_operations.capability_execution_observations,dreamecho_operations.capability_execution_provider_jobs TO dreamecho_core;
-- PostgreSQL requires a column UPDATE privilege for FOR SHARE. Frozen quotes
-- remain protected by capability_quote_immutable; no payload mutation is granted.
GRANT UPDATE(quote_id) ON dreamecho_operations.capability_execution_quotes TO dreamecho_core;
GRANT SELECT ON dreamecho_operations.capability_execution_dispatches TO dreamecho_core;
GRANT SELECT,INSERT,UPDATE ON dreamecho_operations.image_video_execution_jobs,dreamecho_operations.image_video_execution_stages TO dreamecho_core;
GRANT SELECT,INSERT ON dreamecho_operations.capability_execution_health TO dreamecho_core;
-- Row locking requires a column UPDATE privilege. Core cannot mutate health;
-- only the scoped SECURITY DEFINER consumption/resolution procedures can.
GRANT UPDATE(revision) ON dreamecho_operations.capability_execution_health TO dreamecho_core;
CREATE POLICY capability_health_core_lock_only ON dreamecho_operations.capability_execution_health AS RESTRICTIVE FOR UPDATE TO dreamecho_core USING(true) WITH CHECK(false);

GRANT SELECT ON dreamecho_operations.image_video_execution_backends TO dreamecho_core;
-- Frozen quote validation locks the exact backend row. Column privilege permits
-- that lock; the restrictive policy still rejects every direct Core update.
GRANT UPDATE(active) ON dreamecho_operations.image_video_execution_backends TO dreamecho_core;
CREATE POLICY image_video_backend_core_lock_only ON dreamecho_operations.image_video_execution_backends AS RESTRICTIVE FOR UPDATE TO dreamecho_core USING(true) WITH CHECK(false);
CREATE POLICY capability_consume_registry ON dreamecho_operations.image_video_execution_backends FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text);
-- SECURITY DEFINER consume locks the registry under its owner role. Permit only
-- those scoped registered-login locks; ordinary execution cannot change rows.
CREATE POLICY capability_consume_registry_lock ON dreamecho_operations.image_video_execution_backends FOR UPDATE TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text)WITH CHECK(false);
CREATE POLICY capability_consume_health ON dreamecho_operations.capability_execution_health TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''))WITH CHECK(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
DO $consume_rls$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['capability_execution_quotes','image_video_execution_jobs','capability_execution_dispatches','capability_execution_observations','capability_execution_provider_jobs']LOOP
  EXECUTE format('CREATE POLICY capability_consume_owner ON dreamecho_operations.%I TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 END LOOP;
END $consume_rls$;
CREATE POLICY capability_consume_control ON dreamecho_commerce.performance_operation_controls FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND assigned_service_login::text=session_user::text);
CREATE POLICY capability_consume_control_lock ON dreamecho_commerce.performance_operation_controls FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND assigned_service_login::text=session_user::text)WITH CHECK(false);
CREATE FUNCTION dreamecho_operations.capability_execution_consume(raw_request text,next_health text)RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE q jsonb;a jsonb;p jsonb;m jsonb;j dreamecho_operations.image_video_execution_jobs%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;
 b dreamecho_operations.image_video_execution_backends%ROWTYPE;h dreamecho_operations.capability_execution_health%ROWTYPE;
 t text:=nullif(current_setting('dreamecho.tenant_id',true),'');u text:=nullif(current_setting('dreamecho.principal_id',true),'');r text:=nullif(current_setting('dreamecho.region',true),'');
 now_at timestamptz:=clock_timestamp();used numeric;uncertain numeric;normal_count integer;extra_count integer;poll_count integer;generation_count integer;occupied bigint;root_capacity integer;job jsonb;previous jsonb;nh jsonb;
BEGIN
 IF octet_length(raw_request)>524288 OR octet_length(next_health)>16384 OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'Actual bounded media worker request required' USING ERRCODE='42501';END IF;
 q:=raw_request::jsonb;a:=q->'authorization';nh:=next_health::jsonb;
 IF dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','task','originalInput','provenance','procurementPlan','input','authorization'])IS NOT TRUE OR q->>'schemaVersion'IS DISTINCT FROM'2'
 OR(a->>'kind',a->>'audience',a->>'adapterKey',a->>'region')IS DISTINCT FROM('dreamecho.image_video.consumption.v2','dreamecho-image-video-runtime','dreamecho_image_video_v2',r)
 OR a->>'requestHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_set(q,'{authorization}',a-ARRAY['proof','requestHash'])))
 THEN RAISE EXCEPTION 'Closed independently signed protocol binding required' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT j FROM dreamecho_operations.image_video_execution_jobs WHERE(tenant_id,principal_id,region,operation_id)=(t,u,r,a->>'operationId')FOR UPDATE;
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(t,u,r,j.operation_id)FOR UPDATE;
 SELECT plan_json::jsonb INTO STRICT p FROM dreamecho_operations.capability_execution_quotes WHERE(tenant_id,principal_id,region,plan_hash)=(t,u,r,j.plan_hash);
 IF j.state<>'LEASED'OR c.business_outcome<>'OPEN'OR c.status NOT IN('accepted','running')OR c.assigned_service_login::text IS DISTINCT FROM session_user::text
 OR(a->>'taskId',a->>'taskHash',a->>'admissionContentHash',a->>'planHash',a->>'requiredRole',a->>'ownerScopeHash',a->>'originalInputHash')IS DISTINCT FROM(j.task_id::text,j.task_hash::text,j.admission_hash::text,j.plan_hash::text,j.required_role,p->>'ownerScopeHash',p->>'inputHash')
 OR(a->>'workerId',a->>'assignmentId',a->>'writerId',a->>'writerEvidenceHash',a->>'claimId')IS DISTINCT FROM(c.worker_id,c.assignment_id,c.writer_id,c.writer_evidence_hash::text,j.claim_id::text)
 OR(a->>'controlVersion')::bigint<>c.control_version OR(a->>'executionFence')::bigint<>c.fence OR(a->>'authorityGeneration')::bigint<>c.authority_generation OR(a->>'leaseEpoch')::bigint<>j.lease_epoch
 OR q->'procurementPlan'IS DISTINCT FROM p OR a->>'taskHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'task'))
 OR a->>'inputHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'input'))
 OR a->>'originalInputHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'originalInput'))
 OR a->>'sourceHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'provenance'))
 OR a->>'outputAudienceHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'provenance'->'outputAudience'))
 OR a->>'outputRightsHash'IS DISTINCT FROM q->'provenance'->>'outputRightsHash'
 OR(a->>'expiresAt')::timestamptz>least(j.lease_until,j.deadline_at,c.deadline_text::timestamptz,(p->>'deadlineAt')::timestamptz)
 OR(a->>'issuedAt')::timestamptz>now_at OR(a->>'expiresAt')::timestamptz<=now_at OR(a->>'expiresAt')::timestamptz>(a->>'issuedAt')::timestamptz+interval'120 seconds'
 THEN RAISE EXCEPTION 'Current task lease, source hashes, quote and sole operation control required' USING ERRCODE='42501';END IF;
 -- Never issue a fresh permit from an existing original, even if all bytes match.
 IF EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches WHERE provider_call_id=a->>'providerCallId'OR dispatch_id=a->>'dispatchId'OR provider_idempotency_key=a->>'providerIdempotencyKey')THEN RETURN false;END IF;
 m:=p->'models'->((a->>'modelIndex')::integer);
 SELECT * INTO STRICT b FROM dreamecho_operations.image_video_execution_backends WHERE(tenant_id,region,deployment_id,revision)=(t,r,a->>'deploymentId',(a->>'deploymentRevision')::bigint)FOR SHARE;
 -- Every revision shares the root lock. Unknown calls continue to occupy it.
 SELECT max_in_flight INTO STRICT root_capacity FROM dreamecho_operations.provider_physical_roots WHERE tenant_id=t AND region=r AND physical_binding_hash=b.physical_binding_hash FOR UPDATE;
 IF NOT b.active OR NOT b.is_current OR b.execution_login::text IS DISTINCT FROM session_user::text OR b.valid_until<=now_at
 OR(a->>'capability',a->>'providerIdentity',a->>'providerProfileKey',a->>'providerModelKey',a->>'configurationHash',a->>'physicalBindingHash')IS DISTINCT FROM(b.capability,b.provider_identity,b.provider_profile_key,b.provider_model_key,b.configuration_hash::text,b.physical_binding_hash::text)
 OR m IS DISTINCT FROM b.backend_json::jsonb->'Model'OR p->>'capability'IS DISTINCT FROM b.capability
 THEN RAISE EXCEPTION 'Exact active physical provider registration required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT h FROM dreamecho_operations.capability_execution_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(t,r,b.capability,b.provider_profile_key,b.deployment_id)FOR UPDATE;
 previous:=h.health_json::jsonb;
 IF nh->'identity'IS DISTINCT FROM previous->'identity'OR(nh->>'revision')::bigint<>h.revision+1 OR(nh->>'generation')::bigint<>(previous->>'generation')::bigint
 OR previous->>'state'IN('half_open','probe_resolution_pending')OR(previous->>'state'='open'AND(previous->>'cooldownUntil')::timestamptz>now_at)
 OR(nh->>'rateCalls')::integer NOT BETWEEN 1 AND b.max_calls_per_minute
 OR(previous->>'state'='open'AND(nh->>'state',nh->>'probeCallId')IS DISTINCT FROM('half_open',a->>'providerCallId'))
 OR(previous->>'state'='closed'AND nh->>'state'IS DISTINCT FROM'closed')
 OR((previous->>'rateWindowStartedAt')::timestamptz+interval'1 minute'>now_at AND((nh->>'rateCalls')::integer<>(previous->>'rateCalls')::integer+1 OR nh->>'rateWindowStartedAt'IS DISTINCT FROM previous->>'rateWindowStartedAt'))
 THEN RAISE EXCEPTION 'Durable rate and single unresolved half-open probe required' USING ERRCODE='55000';END IF;
 occupied:=dreamecho_operations.player_text_physical_in_flight(t,r,b.physical_binding_hash);
 IF occupied IS NULL OR occupied>=least(root_capacity,b.max_in_flight) THEN RAISE EXCEPTION 'Physical provider capacity retained by unresolved calls' USING ERRCODE='55000';END IF;
 SELECT coalesce(sum(d.supplier_upper_bound_minor),0),coalesce(sum(CASE WHEN o.provider_call_id IS NULL OR o.outcome IN('unknown','pending')THEN d.supplier_upper_bound_minor ELSE 0 END),0),count(*)FILTER(WHERE d.budget_kind='normal'),count(*)FILTER(WHERE d.budget_kind='extra'),count(*)FILTER(WHERE d.action='poll'),count(*)FILTER(WHERE d.action='generate')
 INTO used,uncertain,normal_count,extra_count,poll_count,generation_count FROM dreamecho_operations.capability_execution_dispatches d LEFT JOIN dreamecho_operations.capability_execution_observations o USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(t,u,r,j.operation_id);
 IF a->>'action'='generate'THEN
  IF(a->>'attemptNumber')::integer<>generation_count+1 OR a->>'budgetKind'NOT IN('normal','extra')OR(a->>'permission',q->'input'->>'kind')IS DISTINCT FROM('media.generate','generate')
  OR q->'input'->'parameters'IS DISTINCT FROM q->'task'->'parameters'
  OR(generation_count>0 AND(p->'pool'->>'explicitBackupConsent')::boolean IS DISTINCT FROM true)
  OR(a->>'budgetKind'='normal'AND(normal_count>=(p->'pool'->>'normalCallLimit')::integer OR uncertain>0))
  OR(a->>'budgetKind'='extra'AND(extra_count>=(p->'pool'->>'extraCallLimit')::integer OR uncertain=0))
  OR EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o JOIN dreamecho_operations.capability_execution_dispatches d USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(t,u,r,j.operation_id)AND o.outcome IN('pending','proposed'))
  THEN RAISE EXCEPTION 'Frozen independent generation procurement lane required' USING ERRCODE='55000';END IF;
  used:=used+(m->>'upperBoundMinor')::numeric;uncertain:=uncertain+(m->>'upperBoundMinor')::numeric;
 ELSE
  SELECT job_json::jsonb INTO STRICT job FROM dreamecho_operations.capability_execution_provider_jobs WHERE(tenant_id,principal_id,region,original_provider_call_id)=(t,u,r,a->>'originalProviderCallId')FOR SHARE;
  IF(a->>'permission',q->'input'->>'kind',a->>'budgetKind')IS DISTINCT FROM('media.job.read','poll','poll')
  OR(a->>'providerJobId',q->'input'->>'jobId',a->>'originalRequestHash',a->>'modelIndex')IS DISTINCT FROM(job->>'providerJobId',job->>'providerJobId',job->>'originalRequestHash',job->>'modelIndex')
  OR q->'input'->>'originalProviderCallId'IS DISTINCT FROM a->>'originalProviderCallId'OR q->'input'->>'originalRequestHash'IS DISTINCT FROM a->>'originalRequestHash'
  OR poll_count>=(p->'pool'->>'readOnlyPollCallLimit')::integer OR(job->>'terminal')::boolean
  OR EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=a->>'originalProviderCallId'AND po.outcome='proposed')
  OR(a->>'pollSequence')::integer<>1+(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches WHERE original_provider_call_id=a->>'originalProviderCallId')
  OR now_at<coalesce((SELECT max(consumed_at)FROM dreamecho_operations.capability_execution_dispatches WHERE original_provider_call_id=a->>'originalProviderCallId'),(job->>'recordedAt')::timestamptz)+(job->>'minIntervalMs')::bigint*interval'1 millisecond'
  THEN RAISE EXCEPTION 'Actual original provider job and bounded paid poll required' USING ERRCODE='55000';END IF;
  used:=used+(p->'pool'->>'readOnlyPollUpperBoundMinor')::numeric;uncertain:=uncertain+(p->'pool'->>'readOnlyPollUpperBoundMinor')::numeric;
 END IF;
 IF used>(p->'pool'->>'upperBoundMinor')::numeric OR uncertain>(p->'pool'->>'maxUnknownLiabilityMinor')::numeric THEN RAISE EXCEPTION 'Frozen supplier pool exhausted' USING ERRCODE='55000';END IF;
 INSERT INTO dreamecho_operations.capability_execution_dispatches(tenant_id,principal_id,region,operation_id,task_id,source_kind,required_role,image_task_id,action,attempt_id,dispatch_id,provider_call_id,plan_hash,request_hash,model_index,attempt_number,budget_kind,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,deployment_id,deployment_revision,physical_binding_hash,supplier_currency,supplier_upper_bound_minor,original_provider_call_id,provider_job_id,poll_sequence,request_json,claim_id,lease_epoch,control_version,fence,authority_generation,consumed_at,expires_at)
 VALUES(t,u,r,j.operation_id,j.task_id,j.source_kind,j.required_role,j.task_id,a->>'action',a->>'routingAttemptId',a->>'dispatchId',a->>'providerCallId',j.plan_hash,a->>'requestHash',(a->>'modelIndex')::integer,(a->>'attemptNumber')::integer,a->>'budgetKind',b.provider_identity,b.provider_profile_key,b.provider_model_key,a->>'providerIdempotencyKey',b.deployment_id,b.revision,b.physical_binding_hash,m->>'supplierCurrency',CASE WHEN a->>'action'='poll'THEN(p->'pool'->>'readOnlyPollUpperBoundMinor')::bigint ELSE(m->>'upperBoundMinor')::bigint END,a->>'originalProviderCallId',a->>'providerJobId',(a->>'pollSequence')::integer,raw_request,j.claim_id,j.lease_epoch,c.control_version,c.fence,c.authority_generation,now_at,(a->>'expiresAt')::timestamptz);
 UPDATE dreamecho_operations.capability_execution_health SET revision=h.revision+1,health_json=next_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(t,r,b.capability,b.provider_profile_key,b.deployment_id);
 RETURN true;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.capability_execution_consume(text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.capability_execution_consume(text,text)TO dreamecho_core;
-- The fourth origin has a direct FK to its actual consumed dispatch. The three
-- original generated FK columns and every existing row remain byte-identical.
ALTER TABLE dreamecho_commerce.provider_billable_calls DROP CONSTRAINT provider_billable_calls_call_origin_check,
 ADD CONSTRAINT provider_billable_calls_call_origin_check CHECK(call_origin IN('world','author','player_media','capability_execution')),
 ADD COLUMN capability_provider_call_id dreamecho_identity.opaque_id GENERATED ALWAYS AS(CASE WHEN call_origin='capability_execution'THEN provider_call_id END)STORED,
 ADD FOREIGN KEY(capability_provider_call_id)REFERENCES dreamecho_operations.capability_execution_dispatches(provider_call_id);
CREATE FUNCTION dreamecho_commerce.capture_capability_billable_call()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_TABLE_SCHEMA<>'dreamecho_operations'OR TG_TABLE_NAME<>'capability_execution_dispatches'OR TG_OP<>'INSERT'THEN RAISE EXCEPTION 'Actual capability consumption trigger required' USING ERRCODE='42501';END IF;
 INSERT INTO dreamecho_commerce.provider_billable_calls(tenant_id,principal_id,region,call_origin,operation_id,provider_call_id,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,request_hash,supplier_currency,supplier_upper_bound_minor,consumed_at)
 VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,'capability_execution',NEW.operation_id,NEW.provider_call_id,NEW.provider_identity,NEW.provider_profile_key,NEW.provider_model_key,NEW.provider_idempotency_key,NEW.request_hash,NEW.supplier_currency,NEW.supplier_upper_bound_minor,NEW.consumed_at);
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION dreamecho_commerce.capture_capability_billable_call()FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
CREATE CONSTRAINT TRIGGER capability_billable_capture AFTER INSERT ON dreamecho_operations.capability_execution_dispatches DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.capture_capability_billable_call();
-- Preserve old capture behavior with the new additive generated discriminator.
CREATE OR REPLACE FUNCTION dreamecho_commerce.capture_provider_billable_call()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.provider_billable_call_source%ROWTYPE;old dreamecho_commerce.provider_billable_calls%ROWTYPE;matches integer;
BEGIN
 SELECT count(*)INTO matches FROM dreamecho_commerce.provider_billable_call_source x WHERE x.provider_call_id=NEW.provider_call_id;
 IF matches<>1 THEN RAISE EXCEPTION 'Exactly one real committed supplier dispatch required' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.provider_billable_call_source x WHERE x.provider_call_id=NEW.provider_call_id;
 SELECT * INTO old FROM dreamecho_commerce.provider_billable_calls x WHERE x.provider_call_id=NEW.provider_call_id;
 IF old.provider_call_id IS NOT NULL THEN
  IF(to_jsonb(old)-ARRAY['world_provider_call_id','author_provider_call_id','media_provider_call_id','capability_provider_call_id'])IS DISTINCT FROM to_jsonb(c)THEN RAISE EXCEPTION 'Original billable call metadata cannot change' USING ERRCODE='23514';END IF;RETURN NULL;
 END IF;
 INSERT INTO dreamecho_commerce.provider_billable_calls(tenant_id,principal_id,region,call_origin,operation_id,instance_id,branch_id,turn_id,run_id,provider_call_id,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,request_hash,supplier_currency,supplier_upper_bound_minor,consumed_at)VALUES(c.tenant_id,c.principal_id,c.region,c.call_origin,c.operation_id,c.instance_id,c.branch_id,c.turn_id,c.run_id,c.provider_call_id,c.provider_identity,c.provider_profile_key,c.provider_model_key,c.provider_idempotency_key,c.request_hash,c.supplier_currency,c.supplier_upper_bound_minor,c.consumed_at);
 RETURN NULL;
END $$;

CREATE POLICY capability_capacity_metadata ON dreamecho_operations.capability_execution_dispatches FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_backends b WHERE b.tenant_id=capability_execution_dispatches.tenant_id AND b.region=capability_execution_dispatches.region AND b.physical_binding_hash=capability_execution_dispatches.physical_binding_hash AND b.execution_login::text=session_user::text));
CREATE POLICY capability_capacity_observation ON dreamecho_operations.capability_execution_observations FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.provider_call_id)=(capability_execution_observations.tenant_id,capability_execution_observations.principal_id,capability_execution_observations.region,capability_execution_observations.provider_call_id)));
CREATE FUNCTION dreamecho_operations.guard_capability_health_seed()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb:=NEW.health_json::jsonb;
BEGIN
 IF NEW.revision<>1 OR j->>'state'IS DISTINCT FROM'closed'OR(j->>'revision')::bigint<>1 OR(j->>'generation')::bigint<>1 OR j->>'probeCallId'IS DISTINCT FROM''OR(j->>'rateCalls')::bigint<>0 OR j->'failureTimes'IS DISTINCT FROM'[]'::jsonb
 OR j->'identity'IS DISTINCT FROM jsonb_build_object('tenantId',NEW.tenant_id,'region',NEW.region,'capability',NEW.capability,'providerProfileKey',NEW.provider_profile_key,'deploymentId',NEW.deployment_id)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_backends b WHERE(b.tenant_id,b.region,b.capability,b.provider_profile_key,b.deployment_id)=(NEW.tenant_id,NEW.region,NEW.capability,NEW.provider_profile_key,NEW.deployment_id)AND b.active AND b.is_current AND b.execution_login::text=session_user::text)
 THEN RAISE EXCEPTION 'Actual registered worker may initialize health once' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE TRIGGER capability_health_seed BEFORE INSERT ON dreamecho_operations.capability_execution_health FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_capability_health_seed();
CREATE FUNCTION dreamecho_operations.guard_capability_observation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.capability_execution_dispatches%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;j dreamecho_operations.image_video_execution_jobs%ROWTYPE;o jsonb:=NEW.observation_json::jsonb;
BEGIN
 SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id);
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(d.tenant_id,d.principal_id,d.region,d.operation_id)FOR UPDATE;
 SELECT * INTO STRICT j FROM dreamecho_operations.image_video_execution_jobs WHERE(tenant_id,principal_id,region,operation_id)=(d.tenant_id,d.principal_id,d.region,d.operation_id)FOR UPDATE;
 IF c.assigned_service_login::text IS DISTINCT FROM session_user::text OR c.business_outcome<>'OPEN'OR j.state<>'LEASED'OR j.lease_until<=clock_timestamp()OR(j.claim_id,j.lease_epoch,c.control_version,c.fence,c.authority_generation)IS DISTINCT FROM(d.claim_id,d.lease_epoch,d.control_version,d.fence,d.authority_generation)
 OR(o->>'providerCallId',o->>'requestHash',o->>'outcome')IS DISTINCT FROM(d.provider_call_id::text,d.request_hash::text,NEW.outcome)
 OR(o->>'recordedAt')::timestamptz<d.consumed_at OR(o->>'recordedAt')::timestamptz>clock_timestamp()
 OR NEW.outcome='excluded' -- independent no-send/rejected proof lane is not installed by this observer
 OR(NEW.outcome IN('pending','proposed')AND o->'transport'->>'kind'IS DISTINCT FROM'observed')
 OR(NEW.outcome='pending'AND(o->>'providerJobId')!~'^[A-Za-z0-9_-]{16,128}$')
 OR(NEW.outcome='proposed'AND((o->>'contentHash')!~'^sha256:[0-9a-f]{64}$'OR(o->>'byteSize')::bigint NOT BETWEEN 1 AND 16777216 OR o->>'mimeType'NOT IN('image/png','image/jpeg','video/mp4','video/webm')))
 OR(d.action='poll'AND NEW.outcome IN('pending','proposed')AND o->>'providerJobId'IS DISTINCT FROM d.provider_job_id)
 THEN RAISE EXCEPTION 'Current actual dispatch observation required' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE TRIGGER capability_observation_guard BEFORE INSERT ON dreamecho_operations.capability_execution_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_capability_observation();
CREATE FUNCTION dreamecho_operations.guard_capability_provider_job()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.capability_execution_dispatches%ROWTYPE;o dreamecho_operations.capability_execution_observations%ROWTYPE;j jsonb:=NEW.job_json::jsonb;b jsonb;
BEGIN
 SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.original_provider_call_id);
 SELECT * INTO STRICT o FROM dreamecho_operations.capability_execution_observations WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.original_provider_call_id);
 SELECT backend_json::jsonb INTO STRICT b FROM dreamecho_operations.image_video_execution_backends WHERE(tenant_id,region,deployment_id,revision)=(d.tenant_id,d.region,d.deployment_id,d.deployment_revision);
 IF d.action<>'generate'OR o.outcome<>'pending'OR NEW.provider_job_id IS DISTINCT FROM o.observation_json::jsonb->>'providerJobId'
 OR(j->>'operationId',j->>'planHash',j->>'originalProviderCallId',j->>'originalRequestHash',j->>'observationHash',j->>'providerJobId')IS DISTINCT FROM(d.operation_id::text,d.plan_hash::text,d.provider_call_id::text,d.request_hash::text,o.observation_hash::text,NEW.provider_job_id)
 OR(j->>'modelIndex')::integer<>d.model_index OR(j->>'terminal')::boolean IS DISTINCT FROM false OR j->>'recordedAt'IS DISTINCT FROM o.observation_json::jsonb->>'recordedAt'
 OR(j->>'minIntervalMs')::bigint IS DISTINCT FROM(b->>'ReadOnlyPollMinIntervalMs')::bigint OR(j->>'minIntervalMs')::bigint NOT BETWEEN 250 AND 60000
 THEN RAISE EXCEPTION 'Exact observed original create job required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER capability_provider_job_guard BEFORE INSERT ON dreamecho_operations.capability_execution_provider_jobs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_capability_provider_job();
CREATE FUNCTION dreamecho_operations.guard_image_video_stage()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.capability_execution_dispatches%ROWTYPE;o jsonb;a jsonb;i jsonb:=NEW.intent_json::jsonb;
BEGIN
 IF TG_OP<>'INSERT'THEN RAISE EXCEPTION 'Stage adoption/erasure requires installed physical acknowledgement protocol' USING ERRCODE='55000';END IF;
 SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id);
 SELECT observation_json::jsonb INTO STRICT o FROM dreamecho_operations.capability_execution_observations WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id)AND outcome='proposed';a:=d.request_json::jsonb->'authorization';
 IF NEW.operation_id<>d.operation_id OR NEW.state<>'pending'OR(i->>'state',i->>'providerCallId',i->>'mimeType',i->>'contentHash',i->>'byteSize')IS DISTINCT FROM('pending',d.provider_call_id::text,o->>'mimeType',o->>'contentHash',o->>'byteSize')
 OR i->'identity'IS DISTINCT FROM jsonb_build_object('schemaVersion','2','ownerScopeHash',a->>'ownerScopeHash','operationId',d.operation_id,'providerCallId',d.provider_call_id,'requestHash',d.request_hash,'configurationHash',a->>'configurationHash','inputHash',a->>'originalInputHash','sourceHash',a->>'sourceHash','outputRightsHash',a->>'outputRightsHash')
 THEN RAISE EXCEPTION 'Immutable actual call-bound physical stage intent required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER image_video_stage_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.image_video_execution_stages FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_image_video_stage();

CREATE TABLE dreamecho_operations.capability_execution_health_events(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 provider_call_id dreamecho_identity.opaque_id NOT NULL,health_revision dreamecho_identity.safe_counter NOT NULL,
 observation_hash dreamecho_identity.digest NOT NULL,health_json text NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_operations.capability_execution_observations
);
ALTER TABLE dreamecho_operations.capability_execution_health_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.capability_execution_health_events FORCE ROW LEVEL SECURITY;
CREATE POLICY capability_health_event_owner ON dreamecho_operations.capability_execution_health_events TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE TRIGGER capability_health_event_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.capability_execution_health_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
REVOKE ALL ON dreamecho_operations.capability_execution_health_events FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
CREATE FUNCTION dreamecho_operations.capability_execution_resolve_health(call_id text,next_health text)RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE t text:=nullif(current_setting('dreamecho.tenant_id',true),'');u text:=nullif(current_setting('dreamecho.principal_id',true),'');r text:=nullif(current_setting('dreamecho.region',true),'');
 d dreamecho_operations.capability_execution_dispatches%ROWTYPE;o dreamecho_operations.capability_execution_observations%ROWTYPE;h dreamecho_operations.capability_execution_health%ROWTYPE;
 old jsonb;n jsonb;route jsonb;samples jsonb;at_time timestamptz;probe boolean;next_state text;next_generation bigint;
BEGIN
 IF octet_length(next_health)>16384 OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'Actual worker health observer required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE(tenant_id,principal_id,region,provider_call_id)=(t,u,r,call_id);
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_operation_controls c WHERE(c.tenant_id,c.principal_id,c.region,c.operation_id)=(t,u,r,d.operation_id)AND c.assigned_service_login::text=session_user::text AND c.business_outcome='OPEN')THEN RAISE EXCEPTION 'Actual operation worker required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT o FROM dreamecho_operations.capability_execution_observations WHERE(tenant_id,principal_id,region,provider_call_id)=(t,u,r,call_id);
 SELECT * INTO STRICT h FROM dreamecho_operations.capability_execution_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(t,r,d.request_json::jsonb->'authorization'->>'capability',d.provider_profile_key,d.deployment_id)FOR UPDATE;
 old:=h.health_json::jsonb;n:=next_health::jsonb;route:=d.request_json::jsonb->'procurementPlan'->'circuitPolicy';at_time:=(o.observation_json::jsonb->>'recordedAt')::timestamptz;probe:=old->>'probeCallId'=call_id;next_state:=old->>'state';next_generation:=(old->>'generation')::bigint;samples:=old->'failureTimes';
 IF old->>'probeCallId'<>''AND NOT probe THEN RAISE EXCEPTION 'Only original probe can resolve half-open state' USING ERRCODE='55000';END IF;
 IF o.outcome='unknown'AND probe THEN next_state:='probe_resolution_pending';
 ELSIF o.outcome IN('pending','proposed')THEN IF probe THEN next_state:='closed';next_generation:=next_generation+1;samples:='null'::jsonb;END IF;
 ELSE
  SELECT coalesce(jsonb_agg(value),'[]'::jsonb)INTO samples FROM jsonb_array_elements(coalesce(nullif(samples,'null'::jsonb),'[]'::jsonb))WHERE(value#>>'{}')::timestamptz>=at_time-(route->>'failureWindowSeconds')::bigint*interval'1 second';
  samples:=samples||jsonb_build_array(o.observation_json::jsonb->'recordedAt');
  IF jsonb_array_length(samples)>10 THEN samples:=samples-0;END IF;
  IF probe OR jsonb_array_length(samples)>=(route->>'failureThreshold')::integer THEN next_state:='open';next_generation:=next_generation+1;END IF;
 END IF;
 IF n->'identity'IS DISTINCT FROM old->'identity'OR(n->>'revision')::bigint<>h.revision+1 OR n->>'state'IS DISTINCT FROM next_state OR(n->>'generation')::bigint<>next_generation OR n->'failureTimes'IS DISTINCT FROM samples
 OR(n->>'rateWindowStartedAt',n->>'rateCalls')IS DISTINCT FROM(old->>'rateWindowStartedAt',old->>'rateCalls')
 OR(next_state='probe_resolution_pending'AND(n->>'probeCallId',n->>'probeLeaseUntil')IS DISTINCT FROM(old->>'probeCallId',old->>'probeLeaseUntil'))
 OR(next_state IN('open','closed')AND n->>'probeCallId'IS DISTINCT FROM'')
 OR(next_state='open'AND next_generation>(old->>'generation')::bigint AND(n->>'cooldownUntil')::timestamptz IS DISTINCT FROM at_time+(route->>'cooldownSeconds')::bigint*interval'1 second')
 THEN RAISE EXCEPTION 'Exact evidence-bound circuit transition required' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_operations.capability_execution_health_events VALUES(t,u,r,call_id,h.revision+1,o.observation_hash,next_health);
 UPDATE dreamecho_operations.capability_execution_health SET revision=h.revision+1,health_json=next_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(h.tenant_id,h.region,h.capability,h.provider_profile_key,h.deployment_id);
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.capability_execution_resolve_health(text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.capability_execution_resolve_health(text,text)TO dreamecho_core;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-01/0070_visual_result.sql
-- 0070 continuation, install after 0070_capability_execution.sql in the same migration.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.image_video_execution_assets(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,asset_id dreamecho_identity.opaque_id NOT NULL,
 provider_call_id dreamecho_identity.opaque_id NOT NULL,asset_json text NOT NULL CHECK(octet_length(asset_json)BETWEEN 2 AND 1048576),
 lifecycle text NOT NULL CHECK(lifecycle IN('prepared','active','erasure_pending','erased')),terminal_hash dreamecho_identity.digest,
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,asset_id),UNIQUE(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_operations.image_video_execution_stages,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.image_video_execution_jobs,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,terminal_hash)REFERENCES dreamecho_commerce.performance_terminal_receipts(tenant_id,principal_id,region,operation_id,content_hash)DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_operations.image_video_execution_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.image_video_execution_assets FORCE ROW LEVEL SECURITY;
CREATE POLICY visual_asset_owner ON dreamecho_operations.image_video_execution_assets TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT,INSERT,UPDATE ON dreamecho_operations.image_video_execution_assets TO dreamecho_core;

CREATE FUNCTION dreamecho_operations.guard_visual_asset()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;j dreamecho_operations.image_video_execution_jobs%ROWTYPE;s dreamecho_operations.image_video_execution_stages%ROWTYPE;v jsonb:=NEW.asset_json::jsonb;p jsonb;probe jsonb;identity jsonb;
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Visual origin and tombstone are permanent' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)FOR UPDATE;
 IF c.assigned_service_login::text IS DISTINCT FROM session_user::text THEN RAISE EXCEPTION 'Actual assigned visual worker required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'THEN
  IF(to_jsonb(NEW)-ARRAY['asset_json','lifecycle','terminal_hash'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['asset_json','lifecycle','terminal_hash'])OR(v-ARRAY['ResultSourceJSON','TerminalHash','FundingJSON'])IS DISTINCT FROM(OLD.asset_json::jsonb-ARRAY['ResultSourceJSON','TerminalHash','FundingJSON'])THEN RAISE EXCEPTION 'Visual identity and probed payload are immutable' USING ERRCODE='23514';END IF;
  IF OLD.lifecycle='prepared'AND NEW.lifecycle='active'AND c.business_outcome='COMMITTED'AND NEW.terminal_hash=c.terminal_hash AND v->>'TerminalHash'=c.terminal_hash AND v->'ResultSourceJSON'->>'sourceId'=c.prepared_source_id AND(v->'ResultSourceJSON'->>'sourceRevision')::bigint=c.prepared_source_revision AND v->'ResultSourceJSON'->>'contentHash'=c.prepared_source_hash THEN RETURN NEW;END IF;
  IF OLD.lifecycle IN('active','prepared')AND NEW.lifecycle='erasure_pending'AND NEW.asset_json=OLD.asset_json AND NEW.terminal_hash IS NOT DISTINCT FROM OLD.terminal_hash THEN RETURN NEW;END IF;
  IF OLD.lifecycle='erasure_pending'AND NEW.lifecycle='erased'AND NEW.asset_json=OLD.asset_json AND EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_stages st WHERE(st.tenant_id,st.principal_id,st.region,st.provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id)AND st.state='erased')THEN RETURN NEW;END IF;
  RAISE EXCEPTION 'Visual lifecycle requires actual terminal or physical acknowledgement' USING ERRCODE='23514';
 END IF;
 SELECT * INTO STRICT j FROM dreamecho_operations.image_video_execution_jobs WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)FOR UPDATE;
 SELECT * INTO STRICT s FROM dreamecho_operations.image_video_execution_stages WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id)FOR UPDATE;
 p:=v->'CanonicalPayloadJSON';probe:=v->'ProbeJSON';identity:=s.intent_json::jsonb->'identity';
 IF NEW.lifecycle<>'prepared'OR NEW.terminal_hash IS NOT NULL OR NEW.creation_xid<>pg_current_xact_id()OR c.business_outcome<>'OPEN'OR j.state<>'LEASED'OR j.lease_until<=clock_timestamp()OR j.deadline_at<=clock_timestamp()OR s.state<>'pending'OR s.operation_id<>NEW.operation_id
 OR v->>'ProviderCallID'IS DISTINCT FROM NEW.provider_call_id OR v->'Reference'IS DISTINCT FROM p->'asset'OR p->'asset'->>'kind'IS DISTINCT FROM'generated_visual'OR p->'asset'->>'assetId'IS DISTINCT FROM NEW.asset_id OR p->'asset'->'assetVersion'IS DISTINCT FROM to_jsonb(1)OR p->'asset'->>'ownerScopeHash'IS DISTINCT FROM identity->>'ownerScopeHash'OR p->'asset'->>'contentHash'IS DISTINCT FROM probe->>'contentHash'
 OR v->'StageJSON'->'identity'IS DISTINCT FROM identity OR probe->>'contentHash'IS DISTINCT FROM s.intent_json::jsonb->>'contentHash'OR probe->>'mimeType'IS DISTINCT FROM s.intent_json::jsonb->>'mimeType'OR probe->>'byteSize'IS DISTINCT FROM s.intent_json::jsonb->>'byteSize'
 OR p->>'providerCallId'IS DISTINCT FROM NEW.provider_call_id OR p->>'requestHash'IS DISTINCT FROM identity->>'requestHash'OR p->>'mimeType'IS DISTINCT FROM probe->>'mimeType'OR p->>'byteSize'IS DISTINCT FROM probe->>'byteSize'OR p->>'width'IS DISTINCT FROM probe->>'width'OR p->>'height'IS DISTINCT FROM probe->>'height'OR p->>'frameCount'IS DISTINCT FROM probe->>'frames'OR p->>'durationMs'IS DISTINCT FROM probe->>'durationMs'
 OR p->'provenance'->>'kind'IS DISTINCT FROM j.source_kind OR p->'provenance'->>'outputRightsHash'IS DISTINCT FROM identity->>'outputRightsHash'OR p->'provenance'->'outputAudience'IS DISTINCT FROM j.task_json::jsonb->'Source'->'outputAudience'
 OR(p->>'width')::integer IS DISTINCT FROM(j.task_json::jsonb->'CanonicalTaskJSON'->'parameters'->>'width')::integer OR(p->>'height')::integer IS DISTINCT FROM(j.task_json::jsonb->'CanonicalTaskJSON'->'parameters'->>'height')::integer
 THEN RAISE EXCEPTION 'Actual current call, stage, decoded bytes and accepted dimensions required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER visual_asset_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.image_video_execution_assets FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_visual_asset();
CREATE FUNCTION dreamecho_operations.require_visual_asset_commit()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_operations.image_video_execution_assets%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 SELECT * INTO STRICT a FROM dreamecho_operations.image_video_execution_assets WHERE(tenant_id,principal_id,region,asset_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id);
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id);
 IF a.lifecycle='prepared'OR c.business_outcome<>'COMMITTED'OR a.terminal_hash IS DISTINCT FROM c.terminal_hash THEN RAISE EXCEPTION 'No orphan visual result: actual financial positive in same transaction required' USING ERRCODE='23514';END IF;RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER visual_asset_atomic AFTER INSERT OR UPDATE ON dreamecho_operations.image_video_execution_assets DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.require_visual_asset_commit();

-- Exact durable physical acknowledgements are emitted only after the local
-- store has fsynced its permanent tombstone and checked byte/journal absence.
CREATE TABLE dreamecho_operations.image_video_execution_erasure_acks(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,provider_call_id dreamecho_identity.opaque_id NOT NULL,
 identity_hash dreamecho_identity.digest NOT NULL,ack_json text NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_operations.image_video_execution_stages
);
ALTER TABLE dreamecho_operations.image_video_execution_erasure_acks ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.image_video_execution_erasure_acks FORCE ROW LEVEL SECURITY;
CREATE POLICY visual_erase_ack_owner ON dreamecho_operations.image_video_execution_erasure_acks TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT,INSERT ON dreamecho_operations.image_video_execution_erasure_acks TO dreamecho_core;
CREATE TRIGGER visual_erase_ack_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.image_video_execution_erasure_acks FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_operations.guard_visual_erase_ack()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s dreamecho_operations.image_video_execution_stages%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;a jsonb:=NEW.ack_json::jsonb;
BEGIN
 SELECT * INTO STRICT s FROM dreamecho_operations.image_video_execution_stages WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id)FOR UPDATE;
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(s.tenant_id,s.principal_id,s.region,s.operation_id)FOR UPDATE;
 IF c.assigned_service_login::text IS DISTINCT FROM session_user::text OR s.state<>'erasure_pending'OR a IS DISTINCT FROM jsonb_build_object('schemaVersion','2','kind','physical_visual_erasure','identity',s.intent_json::jsonb->'identity','identityHash',NEW.identity_hash,'permanentTombstone',true,'objectAbsent',true,'journalAbsent',true)OR NEW.identity_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(a->'identity'))THEN RAISE EXCEPTION 'Actual assigned storage worker and exact pending physical acknowledgement required' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE TRIGGER visual_erase_ack_guard BEFORE INSERT ON dreamecho_operations.image_video_execution_erasure_acks FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_visual_erase_ack();

CREATE OR REPLACE FUNCTION dreamecho_operations.guard_image_video_stage()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.capability_execution_dispatches%ROWTYPE;o jsonb;a jsonb;i jsonb:=NEW.intent_json::jsonb;c dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Permanent stage intent required' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)FOR UPDATE;
 IF c.assigned_service_login::text IS DISTINCT FROM session_user::text THEN RAISE EXCEPTION 'Actual assigned physical worker required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'THEN
  IF(to_jsonb(NEW)-'state')IS DISTINCT FROM(to_jsonb(OLD)-'state')THEN RAISE EXCEPTION 'Stage identity is immutable' USING ERRCODE='23514';END IF;
  IF OLD.state='pending'AND NEW.state='adopted'AND c.business_outcome='COMMITTED'AND EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_assets v WHERE(v.tenant_id,v.principal_id,v.region,v.provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id)AND v.lifecycle='active'AND v.terminal_hash=c.terminal_hash)THEN RETURN NEW;END IF;
  IF OLD.state IN('pending','adopted')AND NEW.state='erasure_pending'THEN RETURN NEW;END IF;
  IF OLD.state='erasure_pending'AND NEW.state='erased'AND EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_erasure_acks x WHERE(x.tenant_id,x.principal_id,x.region,x.provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id)AND x.ack_json::jsonb->'identity'=i->'identity')THEN RETURN NEW;END IF;
  RAISE EXCEPTION 'Forward-only stage lifecycle and actual erase acknowledgement required' USING ERRCODE='23514';
 END IF;
 SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id);
 SELECT observation_json::jsonb INTO STRICT o FROM dreamecho_operations.capability_execution_observations WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id)AND outcome='proposed';a:=d.request_json::jsonb->'authorization';
 IF NEW.operation_id<>d.operation_id OR NEW.state<>'pending'OR(i->>'state',i->>'providerCallId',i->>'mimeType',i->>'contentHash',i->>'byteSize')IS DISTINCT FROM('pending',d.provider_call_id::text,o->>'mimeType',o->>'contentHash',o->>'byteSize')
 OR i->'identity'IS DISTINCT FROM jsonb_build_object('schemaVersion','2','ownerScopeHash',a->>'ownerScopeHash','operationId',d.operation_id,'providerCallId',d.provider_call_id,'requestHash',d.request_hash,'configurationHash',a->>'configurationHash','inputHash',a->>'originalInputHash','sourceHash',a->>'sourceHash','outputRightsHash',a->>'outputRightsHash')THEN RAISE EXCEPTION 'Immutable actual call-bound physical stage intent required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;

CREATE FUNCTION dreamecho_operations.queue_visual_source_erasures(t text,p text,r text,lim integer)RETURNS integer LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE item record;changed integer:=0;
BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r)OR lim NOT BETWEEN 1 AND 64 THEN RAISE EXCEPTION 'Actual bounded owner erasure scope required' USING ERRCODE='42501';END IF;
 FOR item IN SELECT s.provider_call_id,s.operation_id FROM dreamecho_operations.image_video_execution_stages s JOIN dreamecho_operations.image_video_execution_jobs j USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id)
 WHERE s.tenant_id=t AND s.principal_id=p AND s.region=r AND s.state IN('pending','adopted')AND c.assigned_service_login::text=session_user::text
 AND(c.business_outcome='ABORTED'OR dreamecho_content.generation_source_resolved_state(t,p,r,j.task_json::jsonb->'Source'->'generationInputSource'->>'sourceId',(j.task_json::jsonb->'Source'->'generationInputSource'->>'sourceRevision')::bigint)<>'AVAILABLE')ORDER BY s.provider_call_id LIMIT lim FOR UPDATE OF s,c LOOP
  UPDATE dreamecho_operations.image_video_execution_assets SET lifecycle='erasure_pending'WHERE tenant_id=t AND principal_id=p AND region=r AND provider_call_id=item.provider_call_id AND lifecycle='active';
  UPDATE dreamecho_operations.image_video_execution_stages SET state='erasure_pending'WHERE tenant_id=t AND principal_id=p AND region=r AND provider_call_id=item.provider_call_id;changed:=changed+1;
 END LOOP;RETURN changed;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.queue_visual_source_erasures(text,text,text,integer)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.queue_visual_source_erasures(text,text,text,integer)TO dreamecho_core;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-01/0070_visual_financial.sql
-- Install after 0070 visual result tables. Existing funding reducer only.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_commerce.lock_performance_admission_purpose(t text,p text,r text,qid text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;task jsonb;editor jsonb;
BEGIN
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=t AND principal_id=p AND region=r AND quote_id=qid;
 IF FOUND AND q.required_role='PLAYER'AND q.purpose_kind='world_derivative'AND q.terms_json::jsonb->'task'->'selection'->>'capability'IN('chat_tts','story_image','story_video')THEN
  PERFORM dreamecho_commerce.performance_quote_source_rows(t,p,r,'PLAYER',q.instance_id,q.branch_id,q.terms_json::jsonb->'task');
  PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));RETURN;END IF;
 IF NOT FOUND OR q.required_role<>'AUTHOR' OR q.purpose_kind<>'account_generation' THEN RAISE EXCEPTION 'Actual AUTHOR saved purpose quote required' USING ERRCODE='23514';END IF;
 task:=q.terms_json::jsonb->'task';editor:=task->'purpose'->'editor';
 IF task->'selection'->>'capability' NOT IN('ugc_text','ugc_tags','ugc_image','ugc_video') OR editor->>'kind' NOT IN('character_asset','world_draft') OR editor->>'kind' IS NULL THEN RAISE EXCEPTION 'Only real saved AUTHOR text, tags or visual admission is installed' USING ERRCODE='55000';END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(t,p,r);
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 PERFORM dreamecho_commerce.performance_quote_source_rows(t,p,r,'AUTHOR',NULL,NULL,task);
END $$;

CREATE OR REPLACE FUNCTION dreamecho_commerce.check_performance_admission_source(ad dreamecho_commerce.performance_admissions)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;pri jsonb:=ad.private_json::jsonb;a jsonb:=ad.admission_json::jsonb;policy jsonb;offer jsonb;modes text[];er bigint;pr bigint;tag text;h text;now_ns numeric:=extract(epoch FROM clock_timestamp())*1000000000;
BEGIN
 IF ad.operation_type='player_media_operation.create'THEN PERFORM dreamecho_commerce.require_player_media_actor(ad.tenant_id,ad.principal_id,ad.region,pri->'actor'->>'instanceId',pri->'actor'->>'branchId',ad.accepted_session_epoch,ad.accepted_authorization_version,ad.accepted_subject_expires_at);ELSE PERFORM dreamecho_commerce.require_performance_operation_actor(ad.tenant_id,ad.principal_id,ad.region,ad.accepted_session_epoch,ad.accepted_authorization_version,ad.accepted_subject_expires_at);END IF;
 PERFORM dreamecho_commerce.require_performance_writer_continuity(ad.tenant_id,ad.principal_id,ad.region,(pri->'approved'->'control'->>'authorityGeneration')::bigint);
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND quote_id=ad.quote_id;
 IF NOT FOUND OR NOT((q.required_role='AUTHOR'AND q.purpose_kind='account_generation'AND ad.operation_type='authoring_performance_operation.create')OR(q.required_role='PLAYER'AND q.purpose_kind='world_derivative'AND ad.operation_type='player_media_operation.create'AND q.instance_id=pri->'actor'->>'instanceId'AND q.branch_id=pri->'actor'->>'branchId'AND a->'binding'->'task'->'selection'->>'capability'IN('chat_tts','story_image','story_video'))) OR q.expires_at_ns<=now_ns OR q.terms_hash IS DISTINCT FROM ad.quote_hash OR q.etag IS DISTINCT FROM ad.quote_tag
 OR pri->'approved'->>'quotePrivateHash' IS DISTINCT FROM q.private_hash OR a->'binding'->'task' IS DISTINCT FROM q.terms_json::jsonb->'task'
 OR a->'quote'->'terms' IS DISTINCT FROM q.terms_json::jsonb OR a->'quote'->'metadata'->>'quoteId' IS DISTINCT FROM q.quote_id
 OR a->'binding'->'acceptance'->>'priceVersion' IS DISTINCT FROM q.terms_json::jsonb->'price'->>'priceVersion'
 OR pri->'approved'->'source'->'sourcePolicy' IS DISTINCT FROM q.private_json::jsonb->'approval'->'sourcePolicy'
 OR pri->'approved'->'source'->>'policyETag' IS DISTINCT FROM q.source_policy_etag
 OR pri->'approved'->'source'->'allowDevelopmentFixtureBenefits' IS DISTINCT FROM to_jsonb(q.allow_development_fixture_benefits)
 OR q.allow_development_fixture_benefits IS DISTINCT FROM(coalesce(current_setting('dreamecho.performance_fixture_origin_enabled',true),'off')='on')THEN RAISE EXCEPTION 'Exact unexpired accepted quote/private source required' USING ERRCODE='23514';END IF;
 SELECT b.definition_json::jsonb INTO policy FROM dreamecho_operations.performance_policy_heads h JOIN dreamecho_operations.performance_policy_revisions v USING(tenant_id,region,policy_id,revision,operation_id)JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash)WHERE h.tenant_id=ad.tenant_id AND h.region=ad.region AND v.policy_id=q.source_policy_id AND v.revision=q.source_policy_revision AND v.content_hash=q.source_policy_hash;
 IF NOT FOUND THEN RAISE EXCEPTION 'Pending acceptance pins full current private policy' USING ERRCODE='23514';END IF;
 SELECT entitlement_revision,preference_revision INTO er,pr FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region;
 IF coalesce(er,0)IS DISTINCT FROM q.entitlement_revision OR coalesce(pr,0)IS DISTINCT FROM q.preference_revision THEN RAISE EXCEPTION 'Pending acceptance pins current account revisions' USING ERRCODE='23514';END IF;
 IF coalesce(pr,0)=0 THEN h:=dreamecho_commerce.performance_account_raw_hash('{"offerSelections":[],"schemaVersion":"1","selectedModeKey":null}');tag:=dreamecho_commerce.performance_preference_etag(ad.principal_id,ad.owner_scope_hash,0,h);
 ELSE SELECT etag INTO tag FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND revision=pr;END IF;
 IF tag IS DISTINCT FROM q.preference_tag THEN RAISE EXCEPTION 'Pending acceptance preference CAS required' USING ERRCODE='23514';END IF;
 SELECT value INTO offer FROM jsonb_array_elements(policy->'offers')WHERE value->>'key'=a->'binding'->'task'->'selection'->>'offerKey' AND value->>'capability'=a->'binding'->'task'->'selection'->>'capability' AND value->'enabled'='true'::jsonb AND value->'userSelectable'='true'::jsonb;
 IF offer IS NULL OR offer->>'fixedDiamondUnits' IS DISTINCT FROM q.terms_json::jsonb->'price'->>'retailBaseUnits'THEN RAISE EXCEPTION 'Current exact fixed offer required' USING ERRCODE='23514';END IF;
 modes:=dreamecho_commerce.performance_account_active_modes(ad.tenant_id,ad.principal_id,ad.region,q.allow_development_fixture_benefits);
 SELECT coalesce(array_agg(m->>'key'),ARRAY[]::text[])INTO modes FROM jsonb_array_elements(policy->'modes')m WHERE m->'enabled'='true'::jsonb AND m->>'key'=ANY(modes);
 IF EXISTS(SELECT 1 FROM jsonb_array_elements_text(q.terms_json::jsonb->'entitlement'->'requiredModeKeys')x WHERE NOT(x=ANY(modes)))OR(jsonb_array_length(offer->'requiredModeKeys')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(offer->'requiredModeKeys')x WHERE x=ANY(modes)))THEN RAISE EXCEPTION 'Current enabled entitlement witness required' USING ERRCODE='23514';END IF;
 IF dreamecho_commerce.performance_account_timestamp_ns(pri->'approved'->>'admissionValidUntil')<=now_ns OR dreamecho_commerce.performance_account_timestamp_ns(pri->'approved'->'readiness'->>'validUntil')<=now_ns THEN RAISE EXCEPTION 'Actual fresh admission and installed readiness expired' USING ERRCODE='23514';END IF;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_content.check_generation_result_business(ad jsonb,b jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE capability text:=ad->'binding'->'task'->'selection'->>'capability';max_tags integer;
BEGIN
 IF capability='ugc_text'THEN
  IF dreamecho_commerce.performance_account_closed(b,ARRAY['kind','text'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'text'OR jsonb_typeof(b->'text')IS DISTINCT FROM'string'OR length(b->>'text')<1 THEN RAISE EXCEPTION 'Actual accepted text result shape required' USING ERRCODE='23514';END IF;
 ELSIF capability='ugc_tags'THEN
  max_tags:=(ad->'binding'->'task'->'parameters'->>'maxTags')::integer;
  IF max_tags IS NULL OR max_tags NOT BETWEEN 1 AND 16 OR dreamecho_commerce.performance_account_closed(b,ARRAY['kind','tags'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'tags'OR jsonb_typeof(b->'tags')IS DISTINCT FROM'array'THEN RAISE EXCEPTION 'Actual accepted bounded tags result required' USING ERRCODE='23514';END IF;
  IF jsonb_array_length(b->'tags')NOT BETWEEN 0 AND max_tags OR EXISTS(SELECT 1 FROM jsonb_array_elements(b->'tags')v WHERE jsonb_typeof(v)IS DISTINCT FROM'string'OR length(v#>>'{}')NOT BETWEEN 1 AND 40)OR(SELECT count(*)FROM jsonb_array_elements(b->'tags'))<>(SELECT count(DISTINCT value)FROM jsonb_array_elements(b->'tags'))THEN RAISE EXCEPTION 'Result tags cannot exceed frozen maxTags or global bounds' USING ERRCODE='23514';END IF;
 ELSIF capability='chat_tts'AND ad->'binding'->>'operationType'='player_media_operation.create'THEN
  IF dreamecho_commerce.performance_account_closed(b,ARRAY['kind','asset','sourceManifest','licenseProvenanceHash','mimeType','durationMs','byteSize','providerCallId','requestHash','voiceGrantId','textHash'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'media'OR b->>'mimeType'IS DISTINCT FROM ad->'binding'->'task'->'parameters'->>'mimeType'OR(b->>'durationMs')::bigint NOT BETWEEN 1 AND(ad->'binding'->'task'->'parameters'->>'maxDurationMs')::bigint OR(b->>'byteSize')::bigint NOT BETWEEN 1 AND 16777216 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_asset_origins x JOIN dreamecho_asset.media_versions v ON(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version)=(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)WHERE x.operation_id=ad->>'operationId'AND dreamecho_operations.context_matches(x.tenant_id,x.principal_id,x.region)AND v.reference_json=b->'asset'AND x.provenance_hash=b->>'licenseProvenanceHash'AND x.voice_grant_id=b->>'voiceGrantId'AND v.content_type=b->>'mimeType'AND v.byte_count=(b->>'byteSize')::bigint AND v.lifecycle='ACTIVE')THEN RAISE EXCEPTION 'Exact governed produced TTS asset and original licensed provenance required' USING ERRCODE='23514';END IF;
 ELSIF capability IN('ugc_image','ugc_video','story_image','story_video')THEN
  IF dreamecho_commerce.performance_account_closed(b,ARRAY['kind','asset','provenance','mimeType','width','height','frameCount','durationMs','byteSize','providerCallId','requestHash'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'media'
  OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_assets v JOIN dreamecho_operations.image_video_execution_jobs j USING(tenant_id,principal_id,region,operation_id)
   WHERE v.operation_id=ad->>'operationId'AND dreamecho_operations.context_matches(v.tenant_id,v.principal_id,v.region)AND v.lifecycle IN('prepared','active')AND v.asset_json::jsonb->'CanonicalPayloadJSON'=b AND v.asset_json::jsonb->'Reference'=b->'asset'
   AND j.task_json::jsonb->'CanonicalTaskJSON'=ad->'binding'->'task'AND((j.required_role='AUTHOR'AND capability IN('ugc_image','ugc_video')AND b->'provenance'->>'kind'='author_creator')OR(j.required_role='PLAYER'AND capability IN('story_image','story_video')AND b->'provenance'->>'kind'='world_committed')))
  THEN RAISE EXCEPTION 'Exact real decoded governed visual asset origin and accepted task required' USING ERRCODE='23514';END IF;
 ELSE RAISE EXCEPTION 'Unsupported accepted generation result' USING ERRCODE='23514';END IF;
END $$;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-01/0070_visual_negative.sql
-- Business-result exclusion is distinct from supplier-call exclusion. Closing
-- the user operation does not reset a sent/unknown call or its physical slot.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.image_video_result_exclusions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 claim_id dreamecho_identity.opaque_id NOT NULL,lease_epoch bigint NOT NULL,control_version bigint NOT NULL,fence bigint NOT NULL,authority_generation bigint NOT NULL,
 reason text NOT NULL CHECK(reason IN('user_cancelled','failed_before_dispatch','failed_known_negative','source_unavailable','budget_exhausted')),
 evidence_json text NOT NULL,evidence_hash dreamecho_identity.digest NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.image_video_execution_jobs
);
ALTER TABLE dreamecho_operations.image_video_result_exclusions ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.image_video_result_exclusions FORCE ROW LEVEL SECURITY;
CREATE POLICY visual_exclusion_owner ON dreamecho_operations.image_video_result_exclusions TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT ON dreamecho_operations.image_video_result_exclusions TO dreamecho_core;
CREATE TRIGGER visual_exclusion_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.image_video_result_exclusions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_operations.exclude_visual_business_result(t text,p text,r text,o text,claim text,epoch bigint,reason_key text)RETURNS TABLE(evidence_hash text,control_version bigint,fence bigint,authority_generation bigint,reason text)LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.image_video_execution_jobs%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;proof text;
BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r)THEN RAISE EXCEPTION 'Actual owner namespace required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
 SELECT * INTO STRICT j FROM dreamecho_operations.image_video_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
 IF c.assigned_service_login::text IS DISTINCT FROM session_user::text OR j.claim_id IS DISTINCT FROM claim OR j.lease_epoch<>epoch OR j.state NOT IN('LEASED','RECONCILING')OR c.business_outcome<>'OPEN'OR c.status NOT IN('accepted','running','reconciling')OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL
 OR EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts x WHERE(x.tenant_id,x.principal_id,x.region,x.operation_id)=(t,p,r,o))OR EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_assets x WHERE(x.tenant_id,x.principal_id,x.region,x.operation_id)=(t,p,r,o))
 OR EXISTS(SELECT 1 FROM dreamecho_content.generation_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.operation_id)=(t,p,r,o)AND x.source_kind='RESULT')THEN RAISE EXCEPTION 'Actual locked unresolved business fence has no result or terminal' USING ERRCODE='42501';END IF;
 IF reason_key='failed_before_dispatch'AND EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(t,p,r,o))THEN RAISE EXCEPTION 'Before-dispatch reason cannot relabel consumed calls' USING ERRCODE='23514';END IF;
 proof:=dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.visual.business_result_exclusion.v2','operationId',o,'claimId',claim,'leaseEpoch',epoch,'controlVersion',c.control_version,'closedFence',c.fence,'nextFence',c.fence+1,'authorityGeneration',c.authority_generation,'reason',reason_key,'supplierLiabilityUnchanged',true,'dispatchesRemainConsumed',true));
 INSERT INTO dreamecho_operations.image_video_result_exclusions(tenant_id,principal_id,region,operation_id,claim_id,lease_epoch,control_version,fence,authority_generation,reason,evidence_json,evidence_hash)VALUES(t,p,r,o,claim,epoch,c.control_version,c.fence,c.authority_generation,reason_key,proof,dreamecho_commerce.performance_account_raw_hash(proof));
 RETURN QUERY SELECT dreamecho_commerce.performance_account_raw_hash(proof),c.control_version::bigint,c.fence::bigint,c.authority_generation::bigint,reason_key;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.exclude_visual_business_result(text,text,text,text,text,bigint,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.exclude_visual_business_result(text,text,text,text,text,bigint,text)TO dreamecho_core;

CREATE FUNCTION dreamecho_operations.guard_visual_effect()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.image_video_execution_jobs%ROWTYPE;x dreamecho_operations.image_video_result_exclusions%ROWTYPE;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.image_video_execution_jobs WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 IF NOT FOUND THEN RETURN NEW;END IF;
 IF TG_TABLE_SCHEMA='dreamecho_content'AND to_jsonb(NEW)->>'source_kind'<>'RESULT'THEN RETURN NEW;END IF;
 IF TG_TABLE_NAME='performance_operation_controls'AND to_jsonb(NEW)->>'business_outcome'='OPEN'AND to_jsonb(NEW)->>'status'<>'prepared'THEN RETURN NEW;END IF;
 IF to_jsonb(NEW)->>'terminal_kind'='aborted'OR to_jsonb(NEW)->>'business_outcome'='ABORTED'THEN
  SELECT * INTO STRICT x FROM dreamecho_operations.image_video_result_exclusions WHERE(tenant_id,principal_id,region,operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id);
  IF x.creation_xid<>pg_current_xact_id()THEN RAISE EXCEPTION 'Same-transaction business exclusion required' USING ERRCODE='23514';END IF;
  IF TG_TABLE_NAME='performance_terminal_receipts'AND (to_jsonb(NEW)->>'evidence_json')::jsonb->'negative'->>'exclusionHash'IS DISTINCT FROM x.evidence_hash THEN RAISE EXCEPTION 'Exact business exclusion hash required' USING ERRCODE='23514';END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM dreamecho_operations.image_video_result_exclusions e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id))OR j.state<>'LEASED'OR j.lease_until<=clock_timestamp()OR j.deadline_at<=clock_timestamp()OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_assets v WHERE(v.tenant_id,v.principal_id,v.region,v.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)AND v.lifecycle IN('prepared','active'))THEN RAISE EXCEPTION 'Late or excluded visual result cannot commit' USING ERRCODE='42501';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER visual_result_claim BEFORE INSERT ON dreamecho_content.generation_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_visual_effect();
CREATE TRIGGER visual_control_claim BEFORE UPDATE ON dreamecho_commerce.performance_operation_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_visual_effect();
CREATE TRIGGER visual_terminal_claim BEFORE INSERT ON dreamecho_commerce.performance_terminal_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_visual_effect();
CREATE FUNCTION dreamecho_operations.close_visual_exclusion()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_operation_controls c JOIN dreamecho_commerce.performance_terminal_receipts z USING(tenant_id,principal_id,region,operation_id)WHERE(c.tenant_id,c.principal_id,c.region,c.operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)AND c.business_outcome='ABORTED'AND c.terminal_hash=z.content_hash AND z.terminal_kind='aborted'AND z.creation_xid=NEW.creation_xid AND z.evidence_json::jsonb->'negative'->>'exclusionHash'=NEW.evidence_hash)THEN RAISE EXCEPTION 'Exclusion and sole user reservation release must commit atomically' USING ERRCODE='23514';END IF;RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER visual_exclusion_closed AFTER INSERT ON dreamecho_operations.image_video_result_exclusions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_visual_exclusion();
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-01/0070_physical_capacity.sql
-- Append to 0070. Every lane uses the already installed shared physical root.
SET ROLE dreamecho_migration_owner;
CREATE POLICY capability_physical_select ON dreamecho_operations.provider_physical_roots FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_backends b WHERE(b.tenant_id,b.region,b.physical_binding_hash)=(provider_physical_roots.tenant_id,provider_physical_roots.region,provider_physical_roots.physical_binding_hash)AND b.execution_login::text=session_user::text));
CREATE POLICY capability_physical_lock ON dreamecho_operations.provider_physical_roots FOR UPDATE TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_backends b WHERE(b.tenant_id,b.region,b.physical_binding_hash)=(provider_physical_roots.tenant_id,provider_physical_roots.region,provider_physical_roots.physical_binding_hash)AND b.execution_login::text=session_user::text))WITH CHECK(false);
CREATE OR REPLACE FUNCTION dreamecho_operations.player_text_physical_in_flight(t text,r text,h text)RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN NULL ELSE
 (SELECT count(*)FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)WHERE a.tenant_id=t AND a.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id,e.attempt_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id,a.attempt_id)AND e.trusted_terminal))
 +(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings b WHERE b.tenant_id=t AND b.region=r AND b.physical_binding_hash=h)
 +(SELECT count(*)FROM dreamecho_operations.player_media_dispatches m WHERE m.tenant_id=t AND m.region=r AND m.physical_binding_hash=h AND m.resolved_at IS NULL)
 +(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches d WHERE d.tenant_id=t AND d.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o WHERE(o.tenant_id,o.principal_id,o.region,o.provider_call_id)=(d.tenant_id,d.principal_id,d.region,d.provider_call_id)AND(o.outcome IN('proposed','excluded')OR(d.action='poll'AND o.outcome='pending')))AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=d.provider_call_id AND po.outcome='proposed'))END;
$$;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-01/0070_visual_worker.sql
SET ROLE dreamecho_migration_owner;
CREATE POLICY visual_discovery_jobs ON dreamecho_operations.image_video_execution_jobs FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND task_json::jsonb->>'AssignedServiceLogin'=session_user::text AND dreamecho_operations.author_execution_login_safe(session_user,false));
CREATE FUNCTION dreamecho_operations.discover_image_video(worker text,lim integer)RETURNS TABLE(tenant_id text,principal_id text,region text,instance_id text,branch_id text,operation_id text,task_id text,task_version bigint)LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT j.tenant_id::text,j.principal_id::text,j.region,coalesce(j.task_json::jsonb->'Scope'->>'InstanceID',''),coalesce(j.task_json::jsonb->'Scope'->>'BranchID',''),j.operation_id::text,j.task_id::text,j.task_version::bigint FROM dreamecho_operations.image_video_execution_jobs j
 WHERE lim BETWEEN 1 AND 32 AND j.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND j.region=nullif(current_setting('dreamecho.region',true),'')AND j.task_json::jsonb->>'WorkerID'=worker AND j.task_json::jsonb->>'AssignedServiceLogin'=session_user::text AND dreamecho_operations.author_execution_login_safe(session_user,false)AND j.state IN('PENDING','LEASED','RECONCILING')AND(j.lease_until IS NULL OR j.lease_until<=clock_timestamp())ORDER BY j.deadline_at,j.operation_id LIMIT lim;
$$;
REVOKE ALL ON FUNCTION dreamecho_operations.discover_image_video(text,integer)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.discover_image_video(text,integer)TO dreamecho_core;
-- Bodyless rotating owner discovery includes DONE operations. Actual scoped
-- source resolution and physical deletion still occur in the worker UoW.
CREATE FUNCTION dreamecho_operations.discover_visual_erasure_scopes(worker text,after_owner text,lim integer)RETURNS TABLE(tenant_id text,principal_id text,region text)LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT DISTINCT j.tenant_id::text,j.principal_id::text,j.region FROM dreamecho_operations.image_video_execution_jobs j
 WHERE lim BETWEEN 1 AND 32 AND j.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND j.region=nullif(current_setting('dreamecho.region',true),'')AND j.task_json::jsonb->>'WorkerID'=worker AND j.task_json::jsonb->>'AssignedServiceLogin'=session_user::text AND dreamecho_operations.author_execution_login_safe(session_user,false)AND j.principal_id::text>after_owner
 ORDER BY j.principal_id::text LIMIT lim;
$$;
REVOKE ALL ON FUNCTION dreamecho_operations.discover_visual_erasure_scopes(text,text,integer)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.discover_visual_erasure_scopes(text,text,integer)TO dreamecho_core;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-01/0070_visual_adoption.sql
SET ROLE dreamecho_migration_owner;
-- Binding revisions belong to Content and bind one exact saved revision/slot.
-- The immutable saved predecessor is never changed to depend on its own result.
CREATE TABLE dreamecho_content.image_video_adoptions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 binding_id dreamecho_identity.opaque_id NOT NULL,slot_key dreamecho_identity.digest NOT NULL,binding_version bigint NOT NULL CHECK(binding_version>0),
 idempotency_key text NOT NULL CHECK(idempotency_key~'^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,asset_id dreamecho_identity.opaque_id NOT NULL,result_source_id dreamecho_identity.opaque_id NOT NULL,result_source_revision bigint NOT NULL,
 request_json text NOT NULL,receipt_json text NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,binding_id),UNIQUE(tenant_id,principal_id,region,idempotency_key),UNIQUE(tenant_id,principal_id,region,slot_key,binding_version),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id)REFERENCES dreamecho_operations.image_video_execution_assets,
 FOREIGN KEY(tenant_id,principal_id,region,result_source_id,result_source_revision)REFERENCES dreamecho_content.generation_sources
);
CREATE TABLE dreamecho_content.image_video_adoption_heads(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,slot_key dreamecho_identity.digest NOT NULL,binding_version bigint NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,slot_key),FOREIGN KEY(tenant_id,principal_id,region,slot_key,binding_version)REFERENCES dreamecho_content.image_video_adoptions(tenant_id,principal_id,region,slot_key,binding_version)
);
ALTER TABLE dreamecho_content.image_video_adoptions ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_content.image_video_adoptions FORCE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_content.image_video_adoption_heads ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_content.image_video_adoption_heads FORCE ROW LEVEL SECURITY;
CREATE POLICY visual_adoption_owner ON dreamecho_content.image_video_adoptions TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY visual_adoption_head_owner ON dreamecho_content.image_video_adoption_heads TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT ON dreamecho_content.image_video_adoptions,dreamecho_content.image_video_adoption_heads TO dreamecho_core;
-- Adoption's definer must lock the same saved heads as normal editor writes.
-- Owner-only lock policies do not authorize writes to those editor heads.
CREATE POLICY visual_adoption_character_head_lock ON dreamecho_content.character_heads FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
CREATE POLICY visual_adoption_world_head_lock ON dreamecho_content.draft_heads FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
CREATE TRIGGER visual_adoption_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.image_video_adoptions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_content.adopt_generated_visual(t text,p text,r text,actor jsonb,idem text,binding text,request_raw text)RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE req jsonb:=request_raw::jsonb;target jsonb:=req->'target';fingerprint text;slot_hash text;old dreamecho_content.image_video_adoptions%ROWTYPE;asset dreamecho_operations.image_video_execution_assets%ROWTYPE;job dreamecho_operations.image_video_execution_jobs%ROWTYPE;head_version bigint;current_revision bigint;source jsonb;receipt text;
BEGIN
 PERFORM dreamecho_content.require_generation_actor(t,p,r,actor,false);
 IF actor->>'purpose'IS DISTINCT FROM'author_result_read'OR actor ? 'requiredRole'OR req->>'schemaVersion'IS DISTINCT FROM'2'OR req->>'slot'NOT IN('portrait','background','motion')OR binding!~'^de_assetbinding_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Explicit AUTHOR saved visual adoption required' USING ERRCODE='42501';END IF;
 fingerprint:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.visual.adopt.v2','request',req)));
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.visual.adopt.v2:'||t||':'||p||':'||r||':'||idem,0));
 SELECT * INTO old FROM dreamecho_content.image_video_adoptions WHERE tenant_id=t AND principal_id=p AND region=r AND idempotency_key=idem;
 IF FOUND THEN IF old.request_fingerprint<>fingerprint THEN RAISE EXCEPTION 'Visual adoption key conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(t,p,r);
 SELECT * INTO STRICT asset FROM dreamecho_operations.image_video_execution_assets WHERE tenant_id=t AND principal_id=p AND region=r AND asset_id=req->'asset'->>'assetId'AND lifecycle='active'FOR SHARE;
 SELECT * INTO STRICT job FROM dreamecho_operations.image_video_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=asset.operation_id;
 IF job.required_role<>'AUTHOR'OR job.state<>'DONE'OR req->>'operationId'IS DISTINCT FROM asset.operation_id OR req->'asset'IS DISTINCT FROM asset.asset_json::jsonb->'Reference'OR target IS DISTINCT FROM job.task_json::jsonb->'Source'->'selector'->'creator'->'target'OR req->>'slot'IS DISTINCT FROM job.task_json::jsonb->'Source'->'selector'->'creator'->>'slot'OR dreamecho_content.authoring_asset_target_current(t,p,r,target)IS NOT TRUE THEN RAISE EXCEPTION 'Exact owned committed visual and current saved target required' USING ERRCODE='42501';END IF;
 IF target->>'kind'='character'THEN SELECT revision INTO STRICT current_revision FROM dreamecho_content.character_heads WHERE tenant_id=t AND principal_id=p AND region=r AND character_asset_id=target->>'id'FOR UPDATE;
 ELSIF target->>'kind'='world'THEN SELECT head_revision INTO STRICT current_revision FROM dreamecho_content.draft_heads WHERE tenant_id=t AND principal_id=p AND region=r AND package_id=target->>'id'FOR UPDATE;
 ELSE RAISE EXCEPTION 'Closed real target kind required' USING ERRCODE='23514';END IF;
 IF current_revision IS DISTINCT FROM(target->>'revision')::bigint THEN RAISE EXCEPTION 'Saved creator body CAS changed' USING ERRCODE='40001';END IF;
 source:=asset.asset_json::jsonb->'ResultSourceJSON';IF dreamecho_content.generation_source_resolved_state(t,p,r,source->>'sourceId',(source->>'sourceRevision')::bigint)<>'AVAILABLE'THEN RAISE EXCEPTION 'Current complete result DAG required' USING ERRCODE='42501';END IF;
 slot_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('target',target,'slot',req->>'slot')));
 SELECT binding_version INTO head_version FROM dreamecho_content.image_video_adoption_heads WHERE tenant_id=t AND principal_id=p AND region=r AND slot_key=slot_hash FOR UPDATE;head_version:=coalesce(head_version,0);
 IF head_version IS DISTINCT FROM(req->>'expectedBindingVersion')::bigint THEN RAISE EXCEPTION 'Visual slot CAS changed' USING ERRCODE='40001';END IF;
 receipt:=dreamecho_operations.routing_jcs_value(jsonb_build_object('schemaVersion','2','idempotencyKey',idem,'requestFingerprint',fingerprint,'bindingId',binding,'bindingVersion',head_version+1,'request',req,'resultSource',source,'createdAt',dreamecho_operations.routing_ns_timestamp(extract(epoch FROM clock_timestamp())*1000000000)));
 INSERT INTO dreamecho_content.image_video_adoptions VALUES(t,p,r,binding,slot_hash,head_version+1,idem,fingerprint,asset.operation_id,asset.asset_id,source->>'sourceId',(source->>'sourceRevision')::bigint,request_raw,receipt);
 INSERT INTO dreamecho_content.image_video_adoption_heads VALUES(t,p,r,slot_hash,head_version+1)ON CONFLICT(tenant_id,principal_id,region,slot_key)DO UPDATE SET binding_version=EXCLUDED.binding_version;
 RETURN receipt;
END $$;
REVOKE ALL ON FUNCTION dreamecho_content.adopt_generated_visual(text,text,text,jsonb,text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.adopt_generated_visual(text,text,text,jsonb,text,text,text)TO dreamecho_core;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-01/0070_capability_billing.sql
-- Extend the existing supplier receipt authority and same signed reconciliation
-- service. No amount is inferred from a successful generation or paid poll.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_commerce.provider_usage_receipts DROP CONSTRAINT provider_usage_receipts_call_origin_check,ADD CONSTRAINT provider_usage_receipts_call_origin_check CHECK(call_origin IN('world','author','player_media','capability_execution'));
DO $closed_receipt$DECLARE c record;n integer:=0;BEGIN
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_commerce.provider_usage_receipts'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%call_origin%'AND pg_get_constraintdef(oid)LIKE '%amount_basis%'LOOP EXECUTE format('ALTER TABLE dreamecho_commerce.provider_usage_receipts DROP CONSTRAINT %I',c.conname);n:=n+1;END LOOP;
 IF n<>1 THEN RAISE EXCEPTION 'Expected exactly one original receipt origin shape constraint';END IF;
END $closed_receipt$;
ALTER TABLE dreamecho_commerce.provider_usage_receipts ADD CONSTRAINT provider_receipt_closed_origin CHECK((call_origin='world'AND instance_id IS NOT NULL AND branch_id IS NOT NULL AND turn_id IS NOT NULL AND run_id IS NOT NULL AND operation_id IS NULL)OR(call_origin IN('author','player_media','capability_execution')AND instance_id IS NULL AND branch_id IS NULL AND turn_id IS NULL AND run_id IS NULL AND operation_id IS NOT NULL AND amount_basis='currency_minor'));
ALTER TABLE dreamecho_commerce.provider_billing_authorities DROP CONSTRAINT provider_billing_authorities_provider_identity_check,DROP CONSTRAINT provider_billing_authorities_origins_check,
 ADD CONSTRAINT provider_billing_authorities_provider_identity_check CHECK(provider_identity~'^http-(text|speech|media):[0-9a-f]{64}$'),
 ADD CONSTRAINT provider_billing_authorities_origins_check CHECK(cardinality(origins)BETWEEN 1 AND 4 AND origins<@ARRAY['world','author','player_media','capability_execution']);
CREATE POLICY capability_billing_metadata ON dreamecho_operations.capability_execution_dispatches FOR SELECT TO dreamecho_migration_owner USING(dreamecho_commerce.billing_namespace_enabled(tenant_id,region,'capability_execution'));

CREATE OR REPLACE FUNCTION dreamecho_commerce.billing_call_json(c dreamecho_commerce.provider_billable_call_catalog)RETURNS jsonb LANGUAGE plpgsql STABLE SET search_path=pg_catalog AS $$
DECLARE value jsonb;source jsonb;d dreamecho_operations.capability_execution_dispatches%ROWTYPE;j jsonb;
BEGIN
 value:=jsonb_strip_nulls(jsonb_build_object('schemaVersion','1','tenantId',c.tenant_id,'principalId',c.principal_id,'region',c.region,'origin',c.call_origin,'operationId',c.operation_id,'instanceId',c.instance_id,'branchId',c.branch_id,'turnId',c.turn_id,'runId',c.run_id,'providerCallId',c.provider_call_id,'providerIdentity',c.provider_identity,'providerProfileKey',c.provider_profile_key,'providerModelKey',c.provider_model_key,'providerIdempotencyKey',c.provider_idempotency_key,'requestHash',c.request_hash,'supplierCurrency',c.supplier_currency,'supplierUpperBoundMinor',c.supplier_upper_bound_minor::text,'consumedAt',dreamecho_operations.routing_ns_timestamp(extract(epoch FROM c.consumed_at)*1000000000)));
 IF c.call_origin='capability_execution'THEN
  SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE(tenant_id,principal_id,region,provider_call_id)=(c.tenant_id,c.principal_id,c.region,c.provider_call_id);
  source:=jsonb_build_object('kind',d.source_kind,'requiredRole',d.required_role,'taskId',d.task_id,'dispatchId',d.dispatch_id,'action',d.action);
  IF d.source_kind='world_committed'THEN
   SELECT task_json::jsonb INTO STRICT j FROM dreamecho_operations.image_video_execution_jobs WHERE(tenant_id,principal_id,region,task_id)=(d.tenant_id,d.principal_id,d.region,d.image_task_id);
   source:=source||jsonb_build_object('instanceId',j->'Scope'->>'InstanceID','branchId',j->'Scope'->>'BranchID','sourceRunId',j->'Source'->'selector'->'world'->>'sourceRunId');
  ELSIF d.source_kind NOT IN('author_creator','author_text')OR d.required_role<>'AUTHOR'THEN RAISE EXCEPTION 'Unknown real capability billing source' USING ERRCODE='23514';END IF;
  IF d.action='poll'THEN source:=source||jsonb_build_object('originalProviderCallId',d.original_provider_call_id,'providerJobId',d.provider_job_id);END IF;
  value:=value||jsonb_build_object('capabilityExecution',source);
 END IF;RETURN value;
END $$;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-02/0070_execution_resolution.sql
-- Append after package 01. Independent execution facts; no money ledger writes.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.capability_resolution_authorities(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,authority_id text NOT NULL,revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 provider_identity text NOT NULL,configuration_hash dreamecho_identity.digest NOT NULL,endpoint_binding_hash dreamecho_identity.digest NOT NULL,
 issuer text NOT NULL,key_id text NOT NULL,public_key bytea NOT NULL CHECK(octet_length(public_key)=32),public_key_hash dreamecho_identity.digest NOT NULL,
 active boolean NOT NULL,is_current boolean NOT NULL,valid_from timestamptz NOT NULL,valid_until timestamptz NOT NULL CHECK(valid_until>valid_from),
 PRIMARY KEY(tenant_id,region,authority_id,revision),CHECK(public_key_hash='sha256:'||encode(sha256(public_key),'hex'))
);
CREATE UNIQUE INDEX capability_resolution_current ON dreamecho_operations.capability_resolution_authorities(tenant_id,region,provider_identity)WHERE is_current;
ALTER TABLE dreamecho_operations.capability_resolution_authorities ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.capability_resolution_authorities FORCE ROW LEVEL SECURITY;
CREATE POLICY capability_resolution_authority_read ON dreamecho_operations.capability_resolution_authorities TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY capability_resolution_authority_admin ON dreamecho_operations.capability_resolution_authorities TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin())WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
CREATE FUNCTION dreamecho_operations.guard_capability_resolution_authority()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()THEN RAISE EXCEPTION 'Reviewed independent execution authority required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'AND(to_jsonb(NEW)-ARRAY['active','is_current'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['active','is_current'])THEN RAISE EXCEPTION 'Execution authority history is immutable' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER capability_resolution_authority_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.capability_resolution_authorities FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_capability_resolution_authority();
CREATE VIEW dreamecho_operations.capability_resolution_calls WITH(security_invoker=true)AS
 SELECT d.tenant_id,d.principal_id,d.region,d.operation_id,d.provider_call_id,d.dispatch_id,d.request_hash,d.provider_identity,d.provider_idempotency_key,d.deployment_id,d.deployment_revision,d.physical_binding_hash,d.consumed_at,d.request_json,d.source_kind FROM dreamecho_operations.capability_execution_dispatches d
 UNION ALL
 SELECT d.tenant_id,d.principal_id,d.region,d.operation_id,d.provider_call_id,d.dispatch_id,d.request_hash,d.authorization_json::jsonb->>'providerIdentity',a.provider_idempotency_key,a.deployment_id,a.deployment_revision,p.physical_binding_hash,d.authorized_at,
 dreamecho_operations.routing_jcs_value(jsonb_build_object('authorization',(d.authorization_json::jsonb)||jsonb_build_object('ownerScopeHash',d.authorization_json::jsonb->'anchor'->>'ownerScopeHash'))),'author_text_first' FROM dreamecho_operations.author_runtime_dispatches d JOIN dreamecho_operations.performance_route_attempts a USING(tenant_id,principal_id,region,operation_id,attempt_id)JOIN dreamecho_operations.performance_provider_deployments p ON(p.tenant_id,p.region,p.deployment_id,p.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision);
GRANT SELECT ON dreamecho_operations.capability_resolution_calls TO dreamecho_core;
CREATE TABLE dreamecho_operations.capability_execution_resolutions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 call_origin text NOT NULL DEFAULT 'capability_execution' CHECK(call_origin IN('capability_execution','author_first')),
 capability_provider_call_id dreamecho_identity.opaque_id GENERATED ALWAYS AS(CASE WHEN call_origin='capability_execution'THEN provider_call_id END)STORED,
 first_author_provider_call_id dreamecho_identity.opaque_id GENERATED ALWAYS AS(CASE WHEN call_origin='author_first'THEN provider_call_id END)STORED,
 authority_id text NOT NULL,authority_revision dreamecho_identity.safe_counter NOT NULL,configuration_hash dreamecho_identity.digest NOT NULL,evidence_hash dreamecho_identity.digest NOT NULL,
 envelope_json text NOT NULL CHECK(octet_length(envelope_json)BETWEEN 2 AND 16384),outcome text NOT NULL CHECK(outcome IN('not_sent','rejected_not_executed')),verified_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),
 FOREIGN KEY(capability_provider_call_id)REFERENCES dreamecho_operations.capability_execution_dispatches(provider_call_id),
 FOREIGN KEY(first_author_provider_call_id)REFERENCES dreamecho_operations.author_runtime_dispatches(provider_call_id),
 FOREIGN KEY(tenant_id,region,authority_id,authority_revision)REFERENCES dreamecho_operations.capability_resolution_authorities,
 CHECK(evidence_hash=dreamecho_commerce.performance_account_raw_hash(envelope_json))
);
ALTER TABLE dreamecho_operations.capability_execution_resolutions ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.capability_execution_resolutions FORCE ROW LEVEL SECURITY;
CREATE POLICY capability_resolution_owner ON dreamecho_operations.capability_execution_resolutions TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY capability_resolution_capacity ON dreamecho_operations.capability_execution_resolutions FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND dreamecho_operations.author_execution_login_safe(session_user,false));
CREATE TRIGGER capability_resolution_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.capability_execution_resolutions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_operations.guard_capability_execution_resolution()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_operations.capability_resolution_authorities%ROWTYPE;d dreamecho_operations.capability_resolution_calls%ROWTYPE;e jsonb:=NEW.envelope_json::jsonb->'evidence';b jsonb:=e->'binding';now_at timestamptz:=clock_timestamp();
BEGIN
 SELECT * INTO STRICT d FROM dreamecho_operations.capability_resolution_calls WHERE(tenant_id,principal_id,region,provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_call_id);
 PERFORM 1 FROM dreamecho_commerce.performance_operation_controls c WHERE(c.tenant_id,c.principal_id,c.region,c.operation_id)=(d.tenant_id,d.principal_id,d.region,d.operation_id)AND c.assigned_service_login::text=session_user::text FOR UPDATE;
 IF NOT FOUND OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'Actual assigned execution resolver required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT a FROM dreamecho_operations.capability_resolution_authorities WHERE(tenant_id,region,authority_id,revision)=(NEW.tenant_id,NEW.region,NEW.authority_id,NEW.authority_revision)FOR SHARE;
 IF NEW.call_origin IS DISTINCT FROM(CASE WHEN d.source_kind='author_text_first'THEN'author_first'ELSE'capability_execution'END)OR NOT a.active OR NOT a.is_current OR a.configuration_hash<>NEW.configuration_hash OR a.provider_identity<>d.provider_identity OR now_at<a.valid_from OR now_at>=a.valid_until
 OR dreamecho_commerce.performance_account_closed(NEW.envelope_json::jsonb,ARRAY['schemaVersion','evidence','signature'])IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(e,ARRAY['schemaVersion','kind','audience','issuer','keyId','binding','outcome','noExecution','noOutput','issuedAt','expiresAt'])IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(b,ARRAY['ownerScopeHash','providerCallId','dispatchId','requestHash','providerIdentity','providerIdempotencyKey','deploymentId','deploymentRevision','physicalBindingHash','consumedAt'])IS NOT TRUE
 OR(NEW.envelope_json::jsonb->>'schemaVersion',e->>'schemaVersion',e->>'kind',e->>'audience',e->>'issuer',e->>'keyId',e->>'outcome')IS DISTINCT FROM('2','2','dreamecho.capability.execution_exclusion.v2','dreamecho.core.execution_resolution.v2',a.issuer,a.key_id,NEW.outcome)
 OR(e->>'noExecution')::boolean IS DISTINCT FROM true OR(e->>'noOutput')::boolean IS DISTINCT FROM true
 OR(b->>'ownerScopeHash',b->>'providerCallId',b->>'dispatchId',b->>'requestHash',b->>'providerIdentity',b->>'providerIdempotencyKey',b->>'deploymentId',b->>'physicalBindingHash')IS DISTINCT FROM(d.request_json::jsonb->'authorization'->>'ownerScopeHash',d.provider_call_id::text,d.dispatch_id::text,d.request_hash::text,d.provider_identity,d.provider_idempotency_key,d.deployment_id::text,d.physical_binding_hash::text)
 OR(b->>'deploymentRevision')::bigint<>d.deployment_revision OR(b->>'consumedAt')::timestamptz<>d.consumed_at
 OR(e->>'issuedAt')::timestamptz<greatest(d.consumed_at,a.valid_from)OR(e->>'issuedAt')::timestamptz>now_at OR(e->>'expiresAt')::timestamptz<=now_at OR(e->>'expiresAt')::timestamptz>least(a.valid_until,(e->>'issuedAt')::timestamptz+interval'5 minutes')
 OR EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o WHERE o.provider_call_id=d.provider_call_id AND o.outcome IN('pending','proposed'))
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_observations o WHERE(o.tenant_id,o.principal_id,o.region,o.operation_id)=(d.tenant_id,d.principal_id,d.region,d.operation_id)AND d.source_kind='author_text_first'AND o.outcome='proposed')
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_observations o WHERE o.provider_call_id=d.provider_call_id AND o.outcome='proposed')
 THEN RAISE EXCEPTION 'Current independent exact-call exclusion required; output and timeout are not proof' USING ERRCODE='23514';END IF;
 NEW.verified_at:=now_at;RETURN NEW;
END $$;
CREATE TRIGGER capability_resolution_guard BEFORE INSERT ON dreamecho_operations.capability_execution_resolutions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_capability_execution_resolution();
-- A proven never-executed half-open call can leave the unresolved state. No
-- unrelated success, elapsed lease, result erasure or invoice does this.
CREATE TABLE dreamecho_operations.capability_resolution_health_events(
 provider_call_id dreamecho_identity.opaque_id PRIMARY KEY REFERENCES dreamecho_operations.capability_execution_resolutions(provider_call_id),health_revision dreamecho_identity.safe_counter NOT NULL,health_json text NOT NULL
);
ALTER TABLE dreamecho_operations.capability_resolution_health_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.capability_resolution_health_events FORCE ROW LEVEL SECURITY;
CREATE POLICY resolution_health_owner ON dreamecho_operations.capability_resolution_health_events TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=capability_resolution_health_events.provider_call_id AND dreamecho_operations.context_matches(x.tenant_id,x.principal_id,x.region)))WITH CHECK(EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=capability_resolution_health_events.provider_call_id AND dreamecho_operations.context_matches(x.tenant_id,x.principal_id,x.region)));
CREATE TRIGGER capability_resolution_health_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.capability_resolution_health_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_operations.resolve_capability_probe_exclusion()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.capability_execution_dispatches%ROWTYPE;h dreamecho_operations.capability_execution_health%ROWTYPE;n jsonb;route jsonb;samples jsonb;
BEGIN
 IF NEW.call_origin='author_first'THEN RETURN NULL;END IF;
 SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE provider_call_id=NEW.provider_call_id;
 SELECT * INTO h FROM dreamecho_operations.capability_execution_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(d.tenant_id,d.region,d.request_json::jsonb->'authorization'->>'capability',d.provider_profile_key,d.deployment_id)FOR UPDATE;
 IF NOT FOUND OR h.health_json::jsonb->>'probeCallId'IS DISTINCT FROM d.provider_call_id::text THEN RETURN NULL;END IF;
 n:=h.health_json::jsonb;route:=d.request_json::jsonb->'procurementPlan'->'circuitPolicy';
 SELECT coalesce(jsonb_agg(value),'[]'::jsonb)INTO samples FROM jsonb_array_elements(coalesce(nullif(n->'failureTimes','null'::jsonb),'[]'::jsonb))WHERE(value#>>'{}')::timestamptz>=NEW.verified_at-(route->>'failureWindowSeconds')::bigint*interval'1 second';
 samples:=samples||jsonb_build_array(to_char(NEW.verified_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'));IF jsonb_array_length(samples)>10 THEN samples:=samples-0;END IF;
 n:=n||jsonb_build_object('revision',h.revision+1,'generation',(n->>'generation')::bigint+1,'state','open','probeCallId','','probeLeaseUntil','0001-01-01T00:00:00Z','failureTimes',samples,'cooldownUntil',to_char((NEW.verified_at+(route->>'cooldownSeconds')::bigint*interval'1 second')AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'));
 INSERT INTO dreamecho_operations.capability_resolution_health_events VALUES(NEW.provider_call_id,h.revision+1,dreamecho_operations.routing_jcs_value(n));
 UPDATE dreamecho_operations.capability_execution_health SET revision=h.revision+1,health_json=dreamecho_operations.routing_jcs_value(n)WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(h.tenant_id,h.region,h.capability,h.provider_profile_key,h.deployment_id);
 RETURN NULL;
END $$;
CREATE TRIGGER capability_probe_resolution AFTER INSERT ON dreamecho_operations.capability_execution_resolutions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.resolve_capability_probe_exclusion();
REVOKE ALL ON dreamecho_operations.capability_resolution_authorities,dreamecho_operations.capability_execution_resolutions,dreamecho_operations.capability_resolution_health_events FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT SELECT ON dreamecho_operations.capability_resolution_authorities TO dreamecho_core;
GRANT SELECT,INSERT ON dreamecho_operations.capability_execution_resolutions TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.resolve_capability_probe_exclusion()FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-02/0070_resolution_consumption.sql
-- Apply after 0070_execution_resolution.sql. Existing package01 remains immutable.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_operations.capability_execution_consume(raw_request text,next_health text)RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE q jsonb;a jsonb;p jsonb;m jsonb;j dreamecho_operations.image_video_execution_jobs%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;
 b dreamecho_operations.image_video_execution_backends%ROWTYPE;h dreamecho_operations.capability_execution_health%ROWTYPE;
 t text:=nullif(current_setting('dreamecho.tenant_id',true),'');u text:=nullif(current_setting('dreamecho.principal_id',true),'');r text:=nullif(current_setting('dreamecho.region',true),'');
 now_at timestamptz:=clock_timestamp();used numeric;uncertain numeric;normal_count integer;extra_count integer;poll_count integer;generation_count integer;occupied bigint;root_capacity integer;job jsonb;previous jsonb;nh jsonb;
BEGIN
 IF octet_length(raw_request)>524288 OR octet_length(next_health)>16384 OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'Actual bounded media worker request required' USING ERRCODE='42501';END IF;
 q:=raw_request::jsonb;a:=q->'authorization';nh:=next_health::jsonb;
 IF dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','task','originalInput','provenance','procurementPlan','input','authorization'])IS NOT TRUE OR q->>'schemaVersion'IS DISTINCT FROM'2'
 OR(a->>'kind',a->>'audience',a->>'adapterKey',a->>'region')IS DISTINCT FROM('dreamecho.image_video.consumption.v2','dreamecho-image-video-runtime','dreamecho_image_video_v2',r)
 OR a->>'requestHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_set(q,'{authorization}',a-ARRAY['proof','requestHash'])))
 THEN RAISE EXCEPTION 'Closed independently signed protocol binding required' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT j FROM dreamecho_operations.image_video_execution_jobs WHERE(tenant_id,principal_id,region,operation_id)=(t,u,r,a->>'operationId')FOR UPDATE;
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(t,u,r,j.operation_id)FOR UPDATE;
 SELECT plan_json::jsonb INTO STRICT p FROM dreamecho_operations.capability_execution_quotes WHERE(tenant_id,principal_id,region,plan_hash)=(t,u,r,j.plan_hash);
 IF j.state<>'LEASED'OR c.business_outcome<>'OPEN'OR c.status NOT IN('accepted','running')OR c.assigned_service_login::text IS DISTINCT FROM session_user::text
 OR(a->>'taskId',a->>'taskHash',a->>'admissionContentHash',a->>'planHash',a->>'requiredRole',a->>'ownerScopeHash',a->>'originalInputHash')IS DISTINCT FROM(j.task_id::text,j.task_hash::text,j.admission_hash::text,j.plan_hash::text,j.required_role,p->>'ownerScopeHash',p->>'inputHash')
 OR(a->>'workerId',a->>'assignmentId',a->>'writerId',a->>'writerEvidenceHash',a->>'claimId')IS DISTINCT FROM(c.worker_id,c.assignment_id,c.writer_id,c.writer_evidence_hash::text,j.claim_id::text)
 OR(a->>'controlVersion')::bigint<>c.control_version OR(a->>'executionFence')::bigint<>c.fence OR(a->>'authorityGeneration')::bigint<>c.authority_generation OR(a->>'leaseEpoch')::bigint<>j.lease_epoch
 OR q->'procurementPlan'IS DISTINCT FROM p OR a->>'taskHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'task'))
 OR a->>'inputHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'input'))
 OR a->>'originalInputHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'originalInput'))
 OR a->>'sourceHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'provenance'))
 OR a->>'outputAudienceHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(q->'provenance'->'outputAudience'))
 OR a->>'outputRightsHash'IS DISTINCT FROM q->'provenance'->>'outputRightsHash'
 OR(a->>'expiresAt')::timestamptz>least(j.lease_until,j.deadline_at,c.deadline_text::timestamptz,(p->>'deadlineAt')::timestamptz)
 OR(a->>'issuedAt')::timestamptz>now_at OR(a->>'expiresAt')::timestamptz<=now_at OR(a->>'expiresAt')::timestamptz>(a->>'issuedAt')::timestamptz+interval'120 seconds'
 THEN RAISE EXCEPTION 'Current task lease, source hashes, quote and sole operation control required' USING ERRCODE='42501';END IF;
 -- Never issue a fresh permit from an existing original, even if all bytes match.
 IF EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches WHERE provider_call_id=a->>'providerCallId'OR dispatch_id=a->>'dispatchId'OR provider_idempotency_key=a->>'providerIdempotencyKey')THEN RETURN false;END IF;
 m:=p->'models'->((a->>'modelIndex')::integer);
 SELECT * INTO STRICT b FROM dreamecho_operations.image_video_execution_backends WHERE(tenant_id,region,deployment_id,revision)=(t,r,a->>'deploymentId',(a->>'deploymentRevision')::bigint)FOR UPDATE;
 -- Every revision shares the root lock. Unknown calls continue to occupy it.
 SELECT max_in_flight INTO STRICT root_capacity FROM dreamecho_operations.provider_physical_roots WHERE tenant_id=t AND region=r AND physical_binding_hash=b.physical_binding_hash FOR UPDATE;
 IF NOT b.active OR NOT b.is_current OR b.execution_login::text IS DISTINCT FROM session_user::text OR b.valid_until<=now_at
 OR(a->>'capability',a->>'providerIdentity',a->>'providerProfileKey',a->>'providerModelKey',a->>'configurationHash',a->>'physicalBindingHash')IS DISTINCT FROM(b.capability,b.provider_identity,b.provider_profile_key,b.provider_model_key,b.configuration_hash::text,b.physical_binding_hash::text)
 OR m IS DISTINCT FROM b.backend_json::jsonb->'Model'OR p->>'capability'IS DISTINCT FROM b.capability
 THEN RAISE EXCEPTION 'Exact active physical provider registration required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT h FROM dreamecho_operations.capability_execution_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(t,r,b.capability,b.provider_profile_key,b.deployment_id)FOR UPDATE;
 previous:=h.health_json::jsonb;
 IF (nh-ARRAY['revision','state','probeCallId','probeLeaseUntil','rateWindowStartedAt','rateCalls'])IS DISTINCT FROM(previous-ARRAY['revision','state','probeCallId','probeLeaseUntil','rateWindowStartedAt','rateCalls'])
 OR(previous->>'rateWindowStartedAt')::timestamptz>(a->>'issuedAt')::timestamptz
 OR((previous->>'rateWindowStartedAt')::timestamptz+interval'1 minute'<=(a->>'issuedAt')::timestamptz AND((nh->>'rateCalls')::integer<>1 OR(nh->>'rateWindowStartedAt')::timestamptz IS DISTINCT FROM(a->>'issuedAt')::timestamptz))
 OR(previous->>'state'='closed'AND(nh->'probeCallId',nh->'probeLeaseUntil')IS DISTINCT FROM(previous->'probeCallId',previous->'probeLeaseUntil'))
 OR(previous->>'state'='open'AND(nh->>'probeLeaseUntil')::timestamptz IS DISTINCT FROM((a->>'issuedAt')::timestamptz+(p->'circuitPolicy'->>'halfOpenLeaseSeconds')::bigint*interval'1 second'))
 OR nh->'identity'IS DISTINCT FROM previous->'identity'OR(nh->>'revision')::bigint<>h.revision+1 OR(nh->>'generation')::bigint<>(previous->>'generation')::bigint
 OR previous->>'state'IN('half_open','probe_resolution_pending')OR(previous->>'state'='open'AND(previous->>'cooldownUntil')::timestamptz>now_at)
 OR(nh->>'rateCalls')::integer NOT BETWEEN 1 AND b.max_calls_per_minute
 OR(previous->>'state'='open'AND(nh->>'state',nh->>'probeCallId')IS DISTINCT FROM('half_open',a->>'providerCallId'))
 OR(previous->>'state'='closed'AND nh->>'state'IS DISTINCT FROM'closed')
 OR((previous->>'rateWindowStartedAt')::timestamptz+interval'1 minute'>(a->>'issuedAt')::timestamptz AND((nh->>'rateCalls')::integer<>(previous->>'rateCalls')::integer+1 OR nh->>'rateWindowStartedAt'IS DISTINCT FROM previous->>'rateWindowStartedAt'))
 THEN RAISE EXCEPTION 'Durable rate and single unresolved half-open probe required' USING ERRCODE='55000';END IF;
 occupied:=dreamecho_operations.player_text_physical_in_flight(t,r,b.physical_binding_hash);
 IF occupied IS NULL OR occupied>=least(root_capacity,b.max_in_flight) THEN RAISE EXCEPTION 'Physical provider capacity retained by unresolved calls' USING ERRCODE='55000';END IF;
 SELECT coalesce(sum(d.supplier_upper_bound_minor),0),coalesce(sum(CASE WHEN x.provider_call_id IS NULL AND(o.provider_call_id IS NULL OR o.outcome IN('unknown','pending'))THEN d.supplier_upper_bound_minor ELSE 0 END),0),count(*)FILTER(WHERE d.budget_kind='normal'),count(*)FILTER(WHERE d.budget_kind='extra'),count(*)FILTER(WHERE d.action='poll'),count(*)FILTER(WHERE d.action='generate')
 INTO used,uncertain,normal_count,extra_count,poll_count,generation_count FROM dreamecho_operations.capability_execution_dispatches d LEFT JOIN dreamecho_operations.capability_execution_observations o USING(tenant_id,principal_id,region,provider_call_id)LEFT JOIN dreamecho_operations.capability_execution_resolutions x USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(t,u,r,j.operation_id);
 IF a->>'action'='generate'THEN
  IF(a->>'attemptNumber')::integer<>generation_count+1 OR a->>'budgetKind'NOT IN('normal','extra')OR(a->>'permission',q->'input'->>'kind')IS DISTINCT FROM('media.generate','generate')
  OR q->'input'->'parameters'IS DISTINCT FROM q->'task'->'parameters'
  OR(generation_count>0 AND(p->'pool'->>'explicitBackupConsent')::boolean IS DISTINCT FROM true)
  OR(a->>'budgetKind'='normal'AND(normal_count>=(p->'pool'->>'normalCallLimit')::integer OR uncertain>0))
  OR(a->>'budgetKind'='extra'AND(extra_count>=(p->'pool'->>'extraCallLimit')::integer OR uncertain=0))
  OR EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o JOIN dreamecho_operations.capability_execution_dispatches d USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(t,u,r,j.operation_id)AND o.outcome IN('pending','proposed'))
  OR(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id,d.model_index)=(t,u,r,j.operation_id,(a->>'modelIndex')::integer)AND d.action='generate')>=(p->>'knownFailureMaxAttempts')::integer
  OR(a->>'budgetKind'='extra'AND EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id,d.model_index)=(t,u,r,j.operation_id,(a->>'modelIndex')::integer)AND d.action='generate'))
  OR EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d LEFT JOIN dreamecho_operations.capability_execution_resolutions x USING(tenant_id,principal_id,region,provider_call_id)LEFT JOIN dreamecho_operations.capability_execution_observations ob USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(t,u,r,j.operation_id)AND d.action='generate'AND now_at<coalesce(x.verified_at,(ob.observation_json::jsonb->>'recordedAt')::timestamptz,d.consumed_at)+(p->>'retryBackoffMs')::bigint*interval'1 millisecond')
  THEN RAISE EXCEPTION 'Frozen independent generation procurement lane required' USING ERRCODE='55000';END IF;
  used:=used+(m->>'upperBoundMinor')::numeric;uncertain:=uncertain+(m->>'upperBoundMinor')::numeric;
 ELSE
  SELECT job_json::jsonb INTO STRICT job FROM dreamecho_operations.capability_execution_provider_jobs WHERE(tenant_id,principal_id,region,original_provider_call_id)=(t,u,r,a->>'originalProviderCallId')FOR SHARE;
  IF(a->>'permission',q->'input'->>'kind',a->>'budgetKind')IS DISTINCT FROM('media.job.read','poll','poll')
  OR(a->>'providerJobId',q->'input'->>'jobId',a->>'originalRequestHash',a->>'modelIndex')IS DISTINCT FROM(job->>'providerJobId',job->>'providerJobId',job->>'originalRequestHash',job->>'modelIndex')
  OR q->'input'->>'originalProviderCallId'IS DISTINCT FROM a->>'originalProviderCallId'OR q->'input'->>'originalRequestHash'IS DISTINCT FROM a->>'originalRequestHash'
  OR poll_count>=(p->'pool'->>'readOnlyPollCallLimit')::integer OR(job->>'terminal')::boolean
  OR EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=a->>'originalProviderCallId'AND po.outcome='proposed')
  OR(a->>'pollSequence')::integer<>1+(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches WHERE original_provider_call_id=a->>'originalProviderCallId')
  OR now_at<coalesce((SELECT max(consumed_at)FROM dreamecho_operations.capability_execution_dispatches WHERE original_provider_call_id=a->>'originalProviderCallId'),(job->>'recordedAt')::timestamptz)+(job->>'minIntervalMs')::bigint*interval'1 millisecond'
  THEN RAISE EXCEPTION 'Actual original provider job and bounded paid poll required' USING ERRCODE='55000';END IF;
  used:=used+(p->'pool'->>'readOnlyPollUpperBoundMinor')::numeric;uncertain:=uncertain+(p->'pool'->>'readOnlyPollUpperBoundMinor')::numeric;
 END IF;
 IF used>(p->'pool'->>'upperBoundMinor')::numeric OR uncertain>(p->'pool'->>'maxUnknownLiabilityMinor')::numeric THEN RAISE EXCEPTION 'Frozen supplier pool exhausted' USING ERRCODE='55000';END IF;
 INSERT INTO dreamecho_operations.capability_execution_dispatches(tenant_id,principal_id,region,operation_id,task_id,source_kind,required_role,image_task_id,action,attempt_id,dispatch_id,provider_call_id,plan_hash,request_hash,model_index,attempt_number,budget_kind,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,deployment_id,deployment_revision,physical_binding_hash,supplier_currency,supplier_upper_bound_minor,original_provider_call_id,provider_job_id,poll_sequence,request_json,claim_id,lease_epoch,control_version,fence,authority_generation,consumed_at,expires_at)
 VALUES(t,u,r,j.operation_id,j.task_id,j.source_kind,j.required_role,j.task_id,a->>'action',a->>'routingAttemptId',a->>'dispatchId',a->>'providerCallId',j.plan_hash,a->>'requestHash',(a->>'modelIndex')::integer,(a->>'attemptNumber')::integer,a->>'budgetKind',b.provider_identity,b.provider_profile_key,b.provider_model_key,a->>'providerIdempotencyKey',b.deployment_id,b.revision,b.physical_binding_hash,m->>'supplierCurrency',CASE WHEN a->>'action'='poll'THEN(p->'pool'->>'readOnlyPollUpperBoundMinor')::bigint ELSE(m->>'upperBoundMinor')::bigint END,a->>'originalProviderCallId',a->>'providerJobId',(a->>'pollSequence')::integer,dreamecho_operations.routing_jcs_value(jsonb_build_object('authorization',a,'procurementPlan',p)),j.claim_id,j.lease_epoch,c.control_version,c.fence,c.authority_generation,now_at,(a->>'expiresAt')::timestamptz);
 UPDATE dreamecho_operations.capability_execution_health SET revision=h.revision+1,health_json=next_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(t,r,b.capability,b.provider_profile_key,b.deployment_id);
 RETURN true;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_operations.player_text_physical_in_flight(t text,r text,h text)RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN NULL ELSE
 (SELECT count(*)FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)WHERE a.tenant_id=t AND a.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches fd JOIN dreamecho_operations.author_runtime_observations fo USING(tenant_id,principal_id,region,operation_id)WHERE fd.provider_call_id=a.provider_call_id AND fo.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=a.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id,e.attempt_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id,a.attempt_id)AND e.trusted_terminal))
 +(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings b WHERE b.tenant_id=t AND b.region=r AND b.physical_binding_hash=h)
 +(SELECT count(*)FROM dreamecho_operations.player_media_dispatches m WHERE m.tenant_id=t AND m.region=r AND m.physical_binding_hash=h AND m.resolved_at IS NULL)
 +(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches d WHERE d.tenant_id=t AND d.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=d.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o WHERE(o.tenant_id,o.principal_id,o.region,o.provider_call_id)=(d.tenant_id,d.principal_id,d.region,d.provider_call_id)AND(o.outcome IN('proposed','excluded')OR(d.action='poll'AND o.outcome='pending')))AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=d.provider_call_id AND po.outcome='proposed'))END;
$$;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-02/0070_world_actor_capability.sql
-- After package01 and resolution consumption; no 71 forward reference is installed here.
-- The 71 owner adds exact dispatch/cast/route FKs and its constrained capture.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_operations.capability_execution_dispatches
 ALTER COLUMN operation_id DROP NOT NULL,ALTER COLUMN task_id DROP NOT NULL,
 ALTER COLUMN control_version DROP NOT NULL,ALTER COLUMN deployment_id DROP NOT NULL,ALTER COLUMN deployment_revision DROP NOT NULL,
 ADD COLUMN world_actor_dispatch_id dreamecho_identity.opaque_id,
 ADD COLUMN instance_id dreamecho_identity.opaque_id,ADD COLUMN branch_id dreamecho_identity.opaque_id,ADD COLUMN turn_id dreamecho_identity.opaque_id,ADD COLUMN run_id dreamecho_identity.opaque_id,
 ADD COLUMN world_actor_stage text,ADD COLUMN actor_character_id dreamecho_identity.opaque_id,ADD COLUMN world_cast_quote_id dreamecho_identity.opaque_id,
 ADD COLUMN world_runtime_authorization_id dreamecho_identity.opaque_id,ADD COLUMN world_runtime_authorization_revision dreamecho_identity.safe_counter,
 ADD COLUMN performance_plan_hash dreamecho_identity.digest GENERATED ALWAYS AS(CASE WHEN source_kind<>'world_actor_stage'THEN plan_hash END)STORED,
 ADD FOREIGN KEY(tenant_id,region,world_runtime_authorization_id,world_runtime_authorization_revision)REFERENCES dreamecho_operations.player_text_runtime_authorizations(tenant_id,region,authorization_id,revision);
DO $original_constraints$DECLARE c record;n integer:=0;BEGIN
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_operations.capability_execution_dispatches'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%source_kind%'LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.capability_execution_dispatches DROP CONSTRAINT %I',c.conname);n:=n+1;
 END LOOP;
 IF n<>2 THEN RAISE EXCEPTION 'Expected the two original capability source checks';END IF;
 n:=0;
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_operations.capability_execution_dispatches'::regclass AND confrelid='dreamecho_operations.capability_execution_quotes'::regclass LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.capability_execution_dispatches DROP CONSTRAINT %I',c.conname);n:=n+1;
 END LOOP;
 IF n<>1 THEN RAISE EXCEPTION 'Expected original capability quote FK';END IF;
END $original_constraints$;
ALTER TABLE dreamecho_operations.capability_execution_dispatches
 ADD FOREIGN KEY(tenant_id,principal_id,region,performance_plan_hash)REFERENCES dreamecho_operations.capability_execution_quotes(tenant_id,principal_id,region,plan_hash),
 ADD CONSTRAINT capability_dispatch_closed_source CHECK(
 (source_kind='world_actor_stage'AND required_role='PLAYER'AND operation_id IS NULL AND task_id IS NULL AND control_version IS NULL AND image_task_id IS NULL AND author_task_id IS NULL
  AND world_actor_dispatch_id=dispatch_id AND world_actor_dispatch_id IS NOT NULL AND instance_id IS NOT NULL AND branch_id IS NOT NULL AND turn_id IS NOT NULL AND run_id IS NOT NULL
  AND world_actor_stage IN('private_planner','public_realizer')AND world_actor_stage IS NOT NULL AND actor_character_id IS NOT NULL AND world_cast_quote_id IS NOT NULL
  AND world_runtime_authorization_id IS NOT NULL AND world_runtime_authorization_revision>0 AND world_runtime_authorization_revision IS NOT NULL
  AND deployment_id IS NULL AND deployment_revision IS NULL AND action='generate')
 OR(source_kind IN('author_creator','world_committed','author_text')AND operation_id IS NOT NULL AND task_id IS NOT NULL AND control_version IS NOT NULL AND deployment_id IS NOT NULL AND deployment_revision IS NOT NULL
  AND world_actor_dispatch_id IS NULL AND instance_id IS NULL AND branch_id IS NULL AND turn_id IS NULL AND run_id IS NULL AND world_actor_stage IS NULL AND actor_character_id IS NULL AND world_cast_quote_id IS NULL AND world_runtime_authorization_id IS NULL AND world_runtime_authorization_revision IS NULL
  AND((source_kind='author_text'AND required_role='AUTHOR'AND author_task_id=task_id AND author_task_id IS NOT NULL AND image_task_id IS NULL)
   OR(source_kind='author_creator'AND required_role='AUTHOR'AND image_task_id=task_id AND image_task_id IS NOT NULL AND author_task_id IS NULL)
   OR(source_kind='world_committed'AND required_role='PLAYER'AND image_task_id=task_id AND image_task_id IS NOT NULL AND author_task_id IS NULL))));
-- Only the existing fourth origin is extended. The legacy generated World FK is
-- unchanged; the unique provider_call_id prevents a second charge provenance.
DO $billing_shape$DECLARE c record;n integer:=0;BEGIN
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_commerce.provider_billable_calls'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%call_origin%'AND pg_get_constraintdef(oid)LIKE '%operation_id%'LOOP
  EXECUTE format('ALTER TABLE dreamecho_commerce.provider_billable_calls DROP CONSTRAINT %I',c.conname);n:=n+1;
 END LOOP;
 IF n<>1 THEN RAISE EXCEPTION 'Expected original billable-call source shape';END IF;
END $billing_shape$;
ALTER TABLE dreamecho_commerce.provider_billable_calls ADD CONSTRAINT provider_call_closed_source CHECK(
 (call_origin IN('world','capability_execution')AND operation_id IS NULL AND instance_id IS NOT NULL AND branch_id IS NOT NULL AND turn_id IS NOT NULL AND run_id IS NOT NULL)
 OR(call_origin IN('author','player_media','capability_execution')AND operation_id IS NOT NULL AND instance_id IS NULL AND branch_id IS NULL AND turn_id IS NULL AND run_id IS NULL));
ALTER TABLE dreamecho_commerce.provider_usage_receipts DROP CONSTRAINT provider_receipt_closed_origin,
 ADD CONSTRAINT provider_receipt_closed_origin CHECK(
 (call_origin='world'AND operation_id IS NULL AND instance_id IS NOT NULL AND branch_id IS NOT NULL AND turn_id IS NOT NULL AND run_id IS NOT NULL)
 OR(call_origin='capability_execution'AND operation_id IS NULL AND instance_id IS NOT NULL AND branch_id IS NOT NULL AND turn_id IS NOT NULL AND run_id IS NOT NULL AND amount_basis='currency_minor')
 OR(call_origin IN('author','player_media','capability_execution')AND operation_id IS NOT NULL AND instance_id IS NULL AND branch_id IS NULL AND turn_id IS NULL AND run_id IS NULL AND amount_basis='currency_minor'));
CREATE OR REPLACE FUNCTION dreamecho_commerce.capture_capability_billable_call()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_TABLE_SCHEMA<>'dreamecho_operations'OR TG_TABLE_NAME<>'capability_execution_dispatches'OR TG_OP<>'INSERT'THEN RAISE EXCEPTION 'Actual capability consumption trigger required' USING ERRCODE='42501';END IF;
 IF NEW.source_kind='world_actor_stage'AND EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_authorizations b WHERE b.provider_call_id=NEW.provider_call_id)THEN RAISE EXCEPTION 'World stage cannot reuse legacy supplier capture' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_commerce.provider_billable_calls(tenant_id,principal_id,region,call_origin,operation_id,instance_id,branch_id,turn_id,run_id,provider_call_id,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,request_hash,supplier_currency,supplier_upper_bound_minor,consumed_at)
 VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,'capability_execution',NEW.operation_id,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.provider_call_id,NEW.provider_identity,NEW.provider_profile_key,NEW.provider_model_key,NEW.provider_idempotency_key,NEW.request_hash,NEW.supplier_currency,NEW.supplier_upper_bound_minor,NEW.consumed_at);
 RETURN NULL;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_commerce.billing_call_json(c dreamecho_commerce.provider_billable_call_catalog)RETURNS jsonb LANGUAGE plpgsql STABLE SET search_path=pg_catalog AS $$
DECLARE value jsonb;source jsonb;d dreamecho_operations.capability_execution_dispatches%ROWTYPE;j jsonb;
BEGIN
 value:=jsonb_strip_nulls(jsonb_build_object('schemaVersion','1','tenantId',c.tenant_id,'principalId',c.principal_id,'region',c.region,'origin',c.call_origin,'operationId',c.operation_id,'instanceId',c.instance_id,'branchId',c.branch_id,'turnId',c.turn_id,'runId',c.run_id,'providerCallId',c.provider_call_id,'providerIdentity',c.provider_identity,'providerProfileKey',c.provider_profile_key,'providerModelKey',c.provider_model_key,'providerIdempotencyKey',c.provider_idempotency_key,'requestHash',c.request_hash,'supplierCurrency',c.supplier_currency,'supplierUpperBoundMinor',c.supplier_upper_bound_minor::text,'consumedAt',dreamecho_operations.routing_ns_timestamp(extract(epoch FROM c.consumed_at)*1000000000)));
 IF c.call_origin='capability_execution'THEN
  SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE(tenant_id,principal_id,region,provider_call_id)=(c.tenant_id,c.principal_id,c.region,c.provider_call_id);
  source:=jsonb_strip_nulls(jsonb_build_object('kind',d.source_kind,'requiredRole',d.required_role,'taskId',d.task_id,'dispatchId',d.dispatch_id,'action',d.action));
  IF d.source_kind='world_actor_stage'THEN
   source:=source||jsonb_build_object('stage',d.world_actor_stage,'actorCharacterId',d.actor_character_id);
   IF d.required_role<>'PLAYER'OR c.operation_id IS NOT NULL OR(c.instance_id,c.branch_id,c.turn_id,c.run_id)IS DISTINCT FROM(d.instance_id::text,d.branch_id::text,d.turn_id::text,d.run_id::text)THEN RAISE EXCEPTION 'Exact World actor source metadata required' USING ERRCODE='23514';END IF;
  ELSIF d.source_kind='world_committed'THEN
   SELECT task_json::jsonb INTO STRICT j FROM dreamecho_operations.image_video_execution_jobs WHERE(tenant_id,principal_id,region,task_id)=(d.tenant_id,d.principal_id,d.region,d.image_task_id);
   source:=source||jsonb_build_object('instanceId',j->'Scope'->>'InstanceID','branchId',j->'Scope'->>'BranchID','sourceRunId',j->'Source'->'selector'->'world'->>'sourceRunId');
  ELSIF d.source_kind NOT IN('author_creator','author_text')OR d.required_role<>'AUTHOR'THEN RAISE EXCEPTION 'Unknown real capability billing source' USING ERRCODE='23514';END IF;
  IF d.action='poll'THEN source:=source||jsonb_build_object('originalProviderCallId',d.original_provider_call_id,'providerJobId',d.provider_job_id);END IF;
  value:=value||jsonb_build_object('capabilityExecution',source);
 END IF;RETURN value;
END $$;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-02/0070_author_capability.sql
-- Additive follow-on AUTHOR actual calls. Old first-dispatch/observation/completion
-- PKs and FKs remain intact; initial calls are never recaptured or billed again.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.author_capability_backends(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,capability text NOT NULL CHECK(capability IN('ugc_text','ugc_tags')),
 deployment_id dreamecho_identity.opaque_id NOT NULL,deployment_revision dreamecho_identity.safe_counter NOT NULL,
 logical_model_key text NOT NULL,provider_profile_key text NOT NULL,provider_model_key text NOT NULL,provider_identity text NOT NULL CHECK(provider_identity~'^http-text:[0-9a-f]{64}$'),
 backend_json text NOT NULL CHECK(octet_length(backend_json)BETWEEN 2 AND 32768),active boolean NOT NULL,is_current boolean NOT NULL,valid_until timestamptz NOT NULL,
 approval_operation_id dreamecho_identity.opaque_id NOT NULL,approval_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,region,capability,deployment_id,deployment_revision),
 FOREIGN KEY(tenant_id,region,deployment_id,deployment_revision)REFERENCES dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id,revision)
);
CREATE UNIQUE INDEX author_capability_current ON dreamecho_operations.author_capability_backends(tenant_id,region,capability,logical_model_key)WHERE is_current;
ALTER TABLE dreamecho_operations.author_capability_backends ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.author_capability_backends FORCE ROW LEVEL SECURITY;
CREATE POLICY author_capability_backend_read ON dreamecho_operations.author_capability_backends TO dreamecho_core,dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''))WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
GRANT SELECT ON dreamecho_operations.author_capability_backends TO dreamecho_core;
-- Permit the production registration guard to retain its backend row lock.
-- The existing RLS WITH CHECK and admin-only trigger still reject Core updates.
GRANT UPDATE(active) ON dreamecho_operations.author_capability_backends TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.guard_author_capability_backend()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.performance_provider_deployments%ROWTYPE;m jsonb:=NEW.backend_json::jsonb->'model';
BEGIN
 IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()THEN RAISE EXCEPTION 'Reviewed explicit follow-on Runtime registration required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'AND(to_jsonb(NEW)-ARRAY['active','is_current'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['active','is_current'])THEN RAISE EXCEPTION 'Immutable AUTHOR capability registration' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT d FROM dreamecho_operations.performance_provider_deployments WHERE(tenant_id,region,deployment_id,revision)=(NEW.tenant_id,NEW.region,NEW.deployment_id,NEW.deployment_revision)FOR SHARE;
 IF d.deployment_kind<>'provider'OR NOT d.active OR NOT d.is_current OR NOT NEW.capability=ANY(d.capabilities)
 OR(m->>'deploymentId',(m->>'deploymentRevision')::bigint,m->>'configurationHash',m->>'physicalBindingHash',m->>'logicalModelKey',m->>'providerProfileKey',m->>'providerModelKey',m->>'providerIdentity')IS DISTINCT FROM(NEW.deployment_id::text,NEW.deployment_revision,d.configuration_hash::text,d.physical_binding_hash::text,NEW.logical_model_key,NEW.provider_profile_key,NEW.provider_model_key,NEW.provider_identity)
 OR(m->>'validUntil')::timestamptz IS DISTINCT FROM NEW.valid_until OR NEW.backend_json::jsonb->>'endpointBindingHash'!~'^sha256:[0-9a-f]{64}$'
 OR(NEW.backend_json::jsonb->>'maxCallsPerMinute')::integer NOT BETWEEN 1 AND 60000 OR(NEW.backend_json::jsonb->>'maxOutputTokens')::integer NOT BETWEEN 1 AND 65536
 THEN RAISE EXCEPTION 'Exact physical/model/configuration AUTHOR registration required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER author_capability_backend_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.author_capability_backends FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_backend();

CREATE TABLE dreamecho_operations.author_capability_attempt_lineage(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,first_provider_call_id dreamecho_identity.opaque_id NOT NULL,first_dispatch_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),
 FOREIGN KEY(provider_call_id)REFERENCES dreamecho_operations.capability_execution_dispatches(provider_call_id),
 FOREIGN KEY(first_provider_call_id)REFERENCES dreamecho_operations.author_runtime_dispatches(provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.author_runtime_dispatches
);
CREATE TABLE dreamecho_operations.author_capability_observations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,outcome text NOT NULL CHECK(outcome IN('proposed','not_sent','unknown')),
 observation_json text NOT NULL CHECK(octet_length(observation_json)BETWEEN 2 AND 16384),observation_hash dreamecho_identity.digest NOT NULL,
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_operations.author_capability_attempt_lineage,
 CHECK(observation_hash=dreamecho_commerce.performance_account_raw_hash(observation_json))
);
CREATE TABLE dreamecho_operations.author_capability_completions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,request_hash dreamecho_identity.digest NOT NULL,candidate_hash dreamecho_identity.digest NOT NULL,
 result_source_id dreamecho_identity.opaque_id NOT NULL,terminal_hash dreamecho_identity.digest NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),completed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_operations.author_capability_observations,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,terminal_hash)REFERENCES dreamecho_commerce.performance_terminal_receipts(tenant_id,principal_id,region,operation_id,content_hash)DEFERRABLE INITIALLY DEFERRED
);
DO $author_capability_rls$DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['author_capability_attempt_lineage','author_capability_observations','author_capability_completions']LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY author_capability_owner ON dreamecho_operations.%I TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
  EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
 END LOOP;
END $author_capability_rls$;
GRANT SELECT ON dreamecho_operations.author_capability_attempt_lineage TO dreamecho_core;
GRANT SELECT,INSERT ON dreamecho_operations.author_capability_observations,dreamecho_operations.author_capability_completions TO dreamecho_core;

-- Narrow read projections required by the definer consumption verifier. The
-- login remains the actual separately registered worker; owner GUCs alone do
-- not grant access to another worker's original task or private source.
CREATE POLICY author_capability_service_verify ON dreamecho_operations.author_execution_services FOR SELECT TO dreamecho_migration_owner USING(region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text);
CREATE POLICY author_capability_task_verify ON dreamecho_operations.author_execution_tasks FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND assigned_service_login::text=session_user::text);
CREATE POLICY author_capability_task_lock ON dreamecho_operations.author_execution_tasks FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND assigned_service_login::text=session_user::text)WITH CHECK(false);
CREATE POLICY author_capability_deployment_lock ON dreamecho_operations.performance_provider_deployments FOR UPDATE TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text)WITH CHECK(false);
CREATE POLICY author_capability_physical_read ON dreamecho_operations.provider_physical_roots FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_backends b JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(b.tenant_id,b.region,b.deployment_id,b.deployment_revision)WHERE(b.tenant_id,b.region,d.physical_binding_hash)=(provider_physical_roots.tenant_id,provider_physical_roots.region,provider_physical_roots.physical_binding_hash)AND b.active AND b.is_current AND d.active AND d.is_current AND d.execution_login::text=session_user::text));
CREATE POLICY author_capability_physical_lock ON dreamecho_operations.provider_physical_roots FOR UPDATE TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_backends b JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(b.tenant_id,b.region,b.deployment_id,b.deployment_revision)WHERE(b.tenant_id,b.region,d.physical_binding_hash)=(provider_physical_roots.tenant_id,provider_physical_roots.region,provider_physical_roots.physical_binding_hash)AND b.active AND b.is_current AND d.active AND d.is_current AND d.execution_login::text=session_user::text))WITH CHECK(false);

CREATE POLICY author_capability_authority_verify ON dreamecho_operations.authority_continuity FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.author_execution_login_safe(session_user,false));
CREATE POLICY author_capability_admission_verify ON dreamecho_commerce.performance_admissions FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_tasks j WHERE(j.tenant_id,j.principal_id,j.region,j.operation_id)=(performance_admissions.tenant_id,performance_admissions.principal_id,performance_admissions.region,performance_admissions.operation_id)AND j.assigned_service_login::text=session_user::text));
CREATE POLICY author_capability_input_verify ON dreamecho_content.generation_sources FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND source_kind='INPUT'AND EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_tasks j WHERE(j.tenant_id,j.principal_id,j.region,j.operation_id)=(generation_sources.tenant_id,generation_sources.principal_id,generation_sources.region,generation_sources.operation_id)AND j.assigned_service_login::text=session_user::text));
CREATE POLICY author_capability_first_verify ON dreamecho_operations.author_runtime_dispatches FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND dreamecho_operations.author_execution_login_safe(session_user,false)AND EXISTS(SELECT 1 FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)WHERE a.provider_call_id=author_runtime_dispatches.provider_call_id AND d.execution_login::text=session_user::text));
CREATE POLICY author_capability_first_observation_verify ON dreamecho_operations.author_runtime_observations FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(author_runtime_observations.tenant_id,author_runtime_observations.principal_id,author_runtime_observations.region,author_runtime_observations.operation_id)));

CREATE FUNCTION dreamecho_operations.consume_author_capability(raw_request text,next_health text,claim text,epoch bigint)RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE t text:=nullif(current_setting('dreamecho.tenant_id',true),'');u text:=nullif(current_setting('dreamecho.principal_id',true),'');r text:=nullif(current_setting('dreamecho.region',true),'');
 q jsonb:=raw_request::jsonb;a jsonb:=q->'authorization';p jsonb:=q->'procurementPlan';first jsonb:=q->'firstDispatch';m jsonb;task jsonb:=q->'task';ctx jsonb:=q->'context';nh jsonb:=next_health::jsonb;old_health jsonb;
 j dreamecho_operations.author_execution_tasks%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;f dreamecho_operations.capability_execution_quotes%ROWTYPE;
 d0 dreamecho_operations.author_runtime_dispatches%ROWTYPE;r0 dreamecho_operations.performance_route_attempts%ROWTYPE;backend dreamecho_operations.author_capability_backends%ROWTYPE;dep dreamecho_operations.performance_provider_deployments%ROWTYPE;h dreamecho_operations.capability_execution_health%ROWTYPE;
 now_at timestamptz:=clock_timestamp();used numeric;uncertain numeric;normals integer;extras integer;calls integer;root_capacity integer;occupied bigint;request_hash text;at0 timestamptz;
BEGIN
 IF NOT dreamecho_operations.context_matches(t,u,r)OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'Actual assigned AUTHOR worker required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.author_runtime_canonical_request(raw_request);
 PERFORM dreamecho_operations.require_author_execution_claim(t,u,r,a->'anchor'->>'operationId');
 SELECT * INTO STRICT j FROM dreamecho_operations.author_execution_tasks WHERE(tenant_id,principal_id,region,operation_id)=(t,u,r,a->'anchor'->>'operationId')FOR UPDATE;
 SELECT * INTO STRICT c FROM dreamecho_commerce.performance_operation_controls WHERE(tenant_id,principal_id,region,operation_id)=(t,u,r,j.operation_id)FOR UPDATE;
 SELECT * INTO STRICT ad FROM dreamecho_commerce.performance_admissions WHERE(tenant_id,principal_id,region,operation_id)=(t,u,r,j.operation_id);
 SELECT * INTO STRICT f FROM dreamecho_operations.capability_execution_quotes WHERE(tenant_id,principal_id,region,quote_id)=(t,u,r,ad.quote_id)FOR SHARE;
 SELECT * INTO STRICT d0 FROM dreamecho_operations.author_runtime_dispatches WHERE(tenant_id,principal_id,region,operation_id)=(t,u,r,j.operation_id);
 SELECT * INTO STRICT r0 FROM dreamecho_operations.performance_route_attempts WHERE(tenant_id,principal_id,region,operation_id,attempt_id)=(t,u,r,j.operation_id,d0.attempt_id);
 m:=p->'models'->((a->>'modelIndex')::integer);
 request_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_set(q,'{authorization}',a-ARRAY['requestHash','proof'])));
 IF dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','task','context','authorization','procurementPlan','firstDispatch'])IS NOT TRUE OR(q->>'schemaVersion',a->>'schemaVersion',a->>'kind',a->>'audience',a->>'permission',a->>'adapterKey',a->>'adapterVersion')IS DISTINCT FROM('2','2','dreamecho.author_capability.text_consumption.v2','dreamecho-author-capability-runtime','authoring.text.generate','dreamecho_author_capability_text_v2','2')
 OR p IS DISTINCT FROM f.plan_json::jsonb OR p->>'requiredRole'<>'AUTHOR'OR p->>'capability'NOT IN('ugc_text','ugc_tags')OR(p->'pool'->>'readOnlyPollCallLimit')::integer<>0
 OR a->>'planHash'IS DISTINCT FROM f.plan_hash::text OR a->>'budgetVersion'IS DISTINCT FROM f.plan_hash::text OR a->>'requestHash'IS DISTINCT FROM request_hash
 OR(a->>'firstDispatchHash')IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(first))
 OR(first->>'operationId',first->>'taskId',first->>'attemptId',first->>'dispatchId',first->>'providerCallId',first->>'requestHash',first->>'providerIdentity',first->>'providerIdempotencyKey')IS DISTINCT FROM(j.operation_id::text,j.task_id::text,d0.attempt_id::text,d0.dispatch_id::text,d0.provider_call_id::text,d0.request_hash::text,d0.authorization_json::jsonb->>'providerIdentity',r0.provider_idempotency_key)
 OR(first->>'authorizedAt')::timestamptz IS DISTINCT FROM d0.authorized_at
 OR(p->'models'->0->>'deploymentId',(p->'models'->0->>'deploymentRevision')::bigint,p->'models'->0->>'providerIdentity',(p->'models'->0->>'upperBoundMinor')::bigint,p->'models'->0->>'supplierCurrency')IS DISTINCT FROM(r0.deployment_id::text,r0.deployment_revision,d0.authorization_json::jsonb->>'providerIdentity',d0.supplier_upper_bound_minor,d0.supplier_currency)
 OR j.state<>'LEASED'OR j.assigned_service_login::text<>session_user::text OR(j.claim_id,j.lease_epoch)IS DISTINCT FROM(claim,epoch)OR j.lease_until<=now_at OR j.deadline_at<=now_at OR c.business_outcome<>'OPEN'OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL
 OR(a->>'claimId',(a->>'leaseEpoch')::bigint)IS DISTINCT FROM(claim,epoch)OR a->'anchor'IS DISTINCT FROM d0.authorization_json::jsonb->'anchor'
 OR(a->>'taskId',a->>'taskHash',a->>'contextHash',a->>'configurationHash',a->>'dependencyManifestHash',a->>'targetField',a->>'workerId',a->>'assignmentId',a->>'writerId')IS DISTINCT FROM(j.task_id::text,j.task_hash::text,j.context_hash::text,j.configuration_hash::text,d0.authorization_json::jsonb->>'dependencyManifestHash',d0.authorization_json::jsonb->>'targetField',j.worker_id,j.assignment_id,j.writer_id)
 OR((a->>'contextCanonicalBytes')::bigint,(a->>'controlVersion')::bigint,(a->>'executionFence')::bigint,(a->>'authorityGeneration')::bigint)IS DISTINCT FROM(j.context_canonical_bytes,c.control_version,c.fence,c.authority_generation)
 OR task IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'OR dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(ctx))IS DISTINCT FROM j.context_hash::text OR octet_length(dreamecho_operations.routing_jcs_value(ctx))<>j.context_canonical_bytes
 OR(a->>'issuedAt')::timestamptz>now_at OR(a->>'expiresAt')::timestamptz<=now_at OR(a->>'expiresAt')::timestamptz>least(j.lease_until,j.deadline_at,(p->>'deadlineAt')::timestamptz,(p->>'validUntil')::timestamptz,(m->>'validUntil')::timestamptz,(a->>'issuedAt')::timestamptz+interval'120 seconds')
 OR NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_sources s WHERE(s.tenant_id,s.principal_id,s.region,s.source_id,s.source_revision,s.content_hash)=(t,u,r,ad.input_source_id,ad.input_source_revision,ad.input_hash)AND s.body_state='AVAILABLE'AND s.body_json::jsonb=ctx->'input'AND s.dependency_manifest_hash=a->>'dependencyManifestHash')
 THEN RAISE EXCEPTION 'Exact original AUTHOR lineage and bounded live source/claim required' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT backend FROM dreamecho_operations.author_capability_backends WHERE(tenant_id,region,capability,deployment_id,deployment_revision)=(t,r,p->>'capability',m->>'deploymentId',(m->>'deploymentRevision')::bigint)FOR SHARE;
 SELECT * INTO STRICT dep FROM dreamecho_operations.performance_provider_deployments WHERE(tenant_id,region,deployment_id,revision)=(t,r,backend.deployment_id,backend.deployment_revision)FOR SHARE;
 IF NOT backend.active OR NOT backend.is_current OR backend.valid_until<=now_at OR NOT dep.active OR NOT dep.is_current OR dep.execution_login::text<>session_user::text OR m IS DISTINCT FROM backend.backend_json::jsonb->'model'
 OR(a->>'providerIdentity',a->>'providerProfileKey',a->>'providerModelKey',a->>'providerConfigurationHash',a->>'deploymentId',(a->>'deploymentRevision')::bigint,a->>'physicalBindingHash')IS DISTINCT FROM(backend.provider_identity,backend.provider_profile_key,backend.provider_model_key,dep.configuration_hash::text,dep.deployment_id::text,dep.revision,dep.physical_binding_hash::text)
 OR(task->'parameters'->>'maxOutputTokens')::bigint NOT BETWEEN 1 AND(backend.backend_json::jsonb->>'maxOutputTokens')::bigint THEN RAISE EXCEPTION 'Current exact AUTHOR follow-on backend required' USING ERRCODE='42501';END IF;
 SELECT max_in_flight INTO STRICT root_capacity FROM dreamecho_operations.provider_physical_roots WHERE(tenant_id,region,physical_binding_hash)=(t,r,dep.physical_binding_hash)FOR UPDATE;
 occupied:=dreamecho_operations.player_text_physical_in_flight(t,r,dep.physical_binding_hash);
 IF occupied IS NULL OR occupied>=least(root_capacity,dep.max_in_flight)THEN RAISE EXCEPTION 'Unresolved physical occupancy remains held' USING ERRCODE='55000';END IF;
 SELECT * INTO STRICT h FROM dreamecho_operations.capability_execution_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(t,r,p->>'capability',backend.provider_profile_key,backend.deployment_id)FOR UPDATE;old_health:=h.health_json::jsonb;
 IF (nh-ARRAY['revision','state','probeCallId','probeLeaseUntil','rateWindowStartedAt','rateCalls'])IS DISTINCT FROM(old_health-ARRAY['revision','state','probeCallId','probeLeaseUntil','rateWindowStartedAt','rateCalls'])
 OR(old_health->>'rateWindowStartedAt')::timestamptz>(a->>'issuedAt')::timestamptz
 OR((old_health->>'rateWindowStartedAt')::timestamptz+interval'1 minute'<=(a->>'issuedAt')::timestamptz AND((nh->>'rateCalls')::integer<>1 OR(nh->>'rateWindowStartedAt')::timestamptz IS DISTINCT FROM(a->>'issuedAt')::timestamptz))
 OR(old_health->>'state'='closed'AND(nh->'probeCallId',nh->'probeLeaseUntil')IS DISTINCT FROM(old_health->'probeCallId',old_health->'probeLeaseUntil'))
 OR(old_health->>'state'='open'AND(nh->>'probeLeaseUntil')::timestamptz IS DISTINCT FROM((a->>'issuedAt')::timestamptz+(p->'circuitPolicy'->>'halfOpenLeaseSeconds')::bigint*interval'1 second'))
 OR nh->'identity'IS DISTINCT FROM old_health->'identity'OR(nh->>'revision')::bigint<>h.revision+1 OR(nh->>'generation')::bigint<>(old_health->>'generation')::bigint OR old_health->>'state'IN('half_open','probe_resolution_pending')OR(old_health->>'state'='open'AND(old_health->>'cooldownUntil')::timestamptz>now_at)
 OR(nh->>'rateCalls')::integer NOT BETWEEN 1 AND(backend.backend_json::jsonb->>'maxCallsPerMinute')::integer
 OR(old_health->>'state'='open'AND(nh->>'state',nh->>'probeCallId')IS DISTINCT FROM('half_open',a->>'providerCallId'))OR(old_health->>'state'='closed'AND nh->>'state'IS DISTINCT FROM'closed')
 OR((old_health->>'rateWindowStartedAt')::timestamptz+interval'1 minute'>(a->>'issuedAt')::timestamptz AND((nh->>'rateCalls')::integer<>(old_health->>'rateCalls')::integer+1 OR nh->>'rateWindowStartedAt'IS DISTINCT FROM old_health->>'rateWindowStartedAt'))THEN RAISE EXCEPTION 'Locked persistent AUTHOR health/rate witness required' USING ERRCODE='55000';END IF;
 SELECT coalesce(sum(d.supplier_upper_bound_minor),0),coalesce(sum(CASE WHEN x.provider_call_id IS NULL AND coalesce(ob.outcome,'unknown')<>'proposed'THEN d.supplier_upper_bound_minor ELSE 0 END),0),count(*)FILTER(WHERE d.budget_kind='normal'),count(*)FILTER(WHERE d.budget_kind='extra'),count(*)INTO used,uncertain,normals,extras,calls FROM dreamecho_operations.capability_execution_dispatches d LEFT JOIN dreamecho_operations.capability_execution_resolutions x USING(tenant_id,principal_id,region,provider_call_id)LEFT JOIN dreamecho_operations.author_capability_observations ob USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(t,u,r,j.operation_id)AND d.source_kind='author_text';
 used:=used+d0.supplier_upper_bound_minor;normals:=normals+1;calls:=calls+1;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=d0.provider_call_id)THEN uncertain:=uncertain+d0.supplier_upper_bound_minor;END IF;
 SELECT greatest(d0.authorized_at,coalesce((SELECT verified_at FROM dreamecho_operations.capability_execution_resolutions WHERE provider_call_id=d0.provider_call_id),d0.authorized_at),coalesce((SELECT max(greatest(d.consumed_at,coalesce(x.verified_at,d.consumed_at),coalesce(ob.observed_at,d.consumed_at)))FROM dreamecho_operations.capability_execution_dispatches d LEFT JOIN dreamecho_operations.capability_execution_resolutions x USING(tenant_id,principal_id,region,provider_call_id)LEFT JOIN dreamecho_operations.author_capability_observations ob USING(tenant_id,principal_id,region,provider_call_id)WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id)=(t,u,r,j.operation_id)),d0.authorized_at))INTO at0;
 IF(p->'pool'->>'explicitBackupConsent')::boolean IS DISTINCT FROM true OR(a->>'attemptNumber')::integer<>calls+1 OR now_at<at0+(p->>'retryBackoffMs')::bigint*interval'1 millisecond'
 OR(a->>'budgetKind'='normal'AND(uncertain>0 OR normals>=(p->'pool'->>'normalCallLimit')::integer))OR(a->>'budgetKind'='extra'AND(uncertain=0 OR extras>=(p->'pool'->>'extraCallLimit')::integer))OR a->>'budgetKind'NOT IN('normal','extra')
 OR used+(m->>'upperBoundMinor')::numeric>(p->'pool'->>'upperBoundMinor')::numeric OR uncertain+(m->>'upperBoundMinor')::numeric>(p->'pool'->>'maxUnknownLiabilityMinor')::numeric
 OR(a->>'budgetKind'='extra'AND((a->>'modelIndex')::integer=0 OR EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id,d.model_index)=(t,u,r,j.operation_id,(a->>'modelIndex')::integer))))
 OR(CASE WHEN(a->>'modelIndex')::integer=0 THEN 1 ELSE 0 END)+(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id,d.model_index)=(t,u,r,j.operation_id,(a->>'modelIndex')::integer))>=(p->>'knownFailureMaxAttempts')::integer
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_observations ob WHERE(ob.tenant_id,ob.principal_id,ob.region,ob.operation_id)=(t,u,r,j.operation_id)AND ob.outcome='proposed')OR EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_observations ob WHERE(ob.tenant_id,ob.principal_id,ob.region,ob.operation_id)=(t,u,r,j.operation_id)AND ob.outcome='proposed')
 THEN RAISE EXCEPTION 'Finite quote pool and independent exact-call exclusion required' USING ERRCODE='55000';END IF;
 INSERT INTO dreamecho_operations.capability_execution_dispatches(tenant_id,principal_id,region,operation_id,task_id,source_kind,required_role,author_task_id,action,attempt_id,dispatch_id,provider_call_id,plan_hash,request_hash,model_index,attempt_number,budget_kind,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,deployment_id,deployment_revision,physical_binding_hash,supplier_currency,supplier_upper_bound_minor,request_json,claim_id,lease_epoch,control_version,fence,authority_generation,consumed_at,expires_at)
 VALUES(t,u,r,j.operation_id,j.task_id,'author_text','AUTHOR',j.task_id,'generate',a->>'routingAttemptId',a->>'dispatchAuthorizationId',a->>'providerCallId',f.plan_hash,request_hash,(a->>'modelIndex')::integer,(a->>'attemptNumber')::integer,a->>'budgetKind',backend.provider_identity,backend.provider_profile_key,backend.provider_model_key,a->>'providerIdempotencyKey',dep.deployment_id,dep.revision,dep.physical_binding_hash,m->>'supplierCurrency',(m->>'upperBoundMinor')::bigint,dreamecho_operations.routing_jcs_value(jsonb_build_object('authorization',a||jsonb_build_object('ownerScopeHash',p->>'ownerScopeHash','capability',p->>'capability'),'procurementPlan',p,'firstDispatch',first)),claim,epoch,c.control_version,c.fence,c.authority_generation,now_at,(a->>'expiresAt')::timestamptz);
 INSERT INTO dreamecho_operations.author_capability_attempt_lineage VALUES(t,u,r,j.operation_id,a->>'providerCallId',d0.provider_call_id,a->>'firstDispatchHash');
 UPDATE dreamecho_operations.capability_execution_health SET revision=h.revision+1,health_json=next_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(t,r,p->>'capability',backend.provider_profile_key,backend.deployment_id);
 RETURN true;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.consume_author_capability(text,text,text,bigint)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.consume_author_capability(text,text,text,bigint)TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.close_author_capability_lineage()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.source_kind<>'author_text'THEN RETURN NULL;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_attempt_lineage x JOIN dreamecho_operations.author_runtime_dispatches d ON d.provider_call_id=x.first_provider_call_id WHERE(x.tenant_id,x.principal_id,x.region,x.operation_id,x.provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,NEW.provider_call_id)AND(d.tenant_id,d.principal_id,d.region,d.operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)AND x.first_dispatch_hash=NEW.request_json::jsonb->'authorization'->>'firstDispatchHash')THEN RAISE EXCEPTION 'Every follow-on call must retain its real first-call lineage' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER author_capability_lineage_closed AFTER INSERT ON dreamecho_operations.capability_execution_dispatches DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_author_capability_lineage();
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-02/0070_author_capability_completion.sql
-- Append after 0070_author_capability.sql. Original first-only tables unchanged.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.guard_author_capability_observation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb;d dreamecho_operations.capability_execution_dispatches%ROWTYPE;
BEGIN
 PERFORM dreamecho_operations.require_author_execution_claim(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 PERFORM dreamecho_operations.routing_canonical_json(NEW.observation_json,16384);j:=NEW.observation_json::jsonb;
 SELECT * INTO d FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND provider_call_id=NEW.provider_call_id AND source_kind='author_text';
 IF d.operation_id IS NULL OR dreamecho_commerce.performance_account_closed(j,ARRAY['schemaVersion','requestHash','status','candidateHash','resultHash','transport'])IS NOT TRUE OR j->'schemaVersion'IS DISTINCT FROM'"2"'::jsonb OR j->>'requestHash'IS DISTINCT FROM d.request_hash OR j->'status'IS DISTINCT FROM to_jsonb(NEW.outcome) OR NOT dreamecho_operations.routing_digest(j->'resultHash')
 OR(NEW.outcome='proposed'AND(NOT dreamecho_operations.routing_digest(j->'candidateHash')OR j->'transport'->'state'IS DISTINCT FROM'"response_received"'::jsonb OR j->'transport'->'outputState'IS DISTINCT FROM'"complete"'::jsonb))
 OR(NEW.outcome<>'proposed'AND j->'candidateHash'IS DISTINCT FROM'null'::jsonb)THEN RAISE EXCEPTION 'Exact consumed AUTHOR observation metadata only' USING ERRCODE='23514';END IF;
 NEW.observed_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER author_capability_observation_guard BEFORE INSERT ON dreamecho_operations.author_capability_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_observation();
CREATE FUNCTION dreamecho_operations.stage_author_capability_completion(t text,p text,r text,o text,request_hash text,candidate_hash text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.capability_execution_dispatches%ROWTYPE;j dreamecho_operations.author_execution_tasks%ROWTYPE;
BEGIN
 PERFORM dreamecho_operations.require_author_execution_claim(t,p,r,o);
 SELECT * INTO d FROM dreamecho_operations.capability_execution_dispatches z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o AND z.request_hash=stage_author_capability_completion.request_hash AND z.source_kind='author_text';
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o;
 IF d.operation_id IS NULL OR d.request_hash IS DISTINCT FROM request_hash OR(d.claim_id,d.lease_epoch)IS DISTINCT FROM(j.claim_id,j.lease_epoch)OR d.expires_at<=clock_timestamp()
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_observations z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o AND z.outcome='proposed'AND z.observation_json::jsonb->>'requestHash'=request_hash AND z.observation_json::jsonb->>'candidateHash'=candidate_hash)
 THEN RAISE EXCEPTION 'Actual consumed AUTHOR candidate and current claim required' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.author_runtime.completion',jsonb_build_object('operationId',o,'requestHash',request_hash,'candidateHash',candidate_hash)::text,true);
END $$;
CREATE FUNCTION dreamecho_operations.guard_author_capability_completion()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;g dreamecho_content.generation_sources%ROWTYPE;
BEGIN
 PERFORM dreamecho_operations.stage_author_capability_completion(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,NEW.request_hash,NEW.candidate_hash);
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id;
 SELECT * INTO g FROM dreamecho_content.generation_sources z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.source_id=NEW.result_source_id AND z.operation_id=NEW.operation_id AND z.source_kind='RESULT';
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.operation_id,d.provider_call_id,d.request_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,NEW.provider_call_id,NEW.request_hash)AND d.source_kind='author_text')OR c.business_outcome IS DISTINCT FROM'COMMITTED'OR c.terminal_hash IS DISTINCT FROM NEW.terminal_hash OR c.prepared_source_id IS DISTINCT FROM NEW.result_source_id OR c.prepared_source_hash IS DISTINCT FROM NEW.candidate_hash
 OR g.content_hash IS DISTINCT FROM NEW.candidate_hash OR g.creation_xid IS DISTINCT FROM pg_current_xact_id()OR g.body_state IS DISTINCT FROM'AVAILABLE'
 OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id AND z.content_hash=NEW.terminal_hash AND z.terminal_kind='committed'AND z.result_source_id=NEW.result_source_id AND z.result_source_hash=NEW.candidate_hash AND z.creation_xid=pg_current_xact_id())
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id)
 THEN RAISE EXCEPTION 'External RESULT/terminal and completion must be one actual transaction' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();NEW.completed_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER author_capability_completion_guard BEFORE INSERT ON dreamecho_operations.author_capability_completions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_completion();
CREATE FUNCTION dreamecho_operations.require_author_capability_completed_claim(t text,p text,r text,o text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;b jsonb;z dreamecho_operations.author_capability_completions%ROWTYPE;
BEGIN
 PERFORM dreamecho_operations.require_author_execution_identity(t,p,r,o);
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks a WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.operation_id=o;
 SELECT * INTO z FROM dreamecho_operations.author_capability_completions a WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.operation_id=o;
 b:=nullif(current_setting('dreamecho.author_execution.claim',true),'')::jsonb;
 IF j.state IS DISTINCT FROM'DONE'OR j.local_authorization_hash IS NOT NULL OR j.local_completion_hash IS NOT NULL OR z.creation_xid IS DISTINCT FROM pg_current_xact_id()OR z.terminal_hash IS DISTINCT FROM j.terminal_hash OR b IS NULL OR j.lease_until<=clock_timestamp()OR j.deadline_at<=clock_timestamp()
 OR b->>'taskId'IS DISTINCT FROM j.task_id OR b->>'operationId'IS DISTINCT FROM o OR b->>'serviceKey'IS DISTINCT FROM j.service_key OR(b->>'serviceVersion')::bigint IS DISTINCT FROM j.service_version OR(b->>'serviceAuthorizationVersion')::bigint IS DISTINCT FROM j.lease_service_authorization_version
 OR b->>'claimId'IS DISTINCT FROM j.claim_id OR b->>'runnerId'IS DISTINCT FROM j.runner_id OR(b->>'leaseEpoch')::bigint IS DISTINCT FROM j.lease_epoch OR(b->>'taskVersion')::bigint+1 IS DISTINCT FROM j.task_version OR(b->>'leaseUntil')::timestamptz IS DISTINCT FROM j.lease_until OR(b->>'authorityGeneration')::bigint IS DISTINCT FROM j.authority_generation OR b->>'authorityIdentityHash'IS DISTINCT FROM j.authority_identity_hash
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_services s WHERE s.region=r AND s.service_key=j.service_key AND s.service_version=j.service_version AND s.active AND s.authorization_version=j.lease_service_authorization_version)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts a WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.operation_id=o AND a.content_hash=z.terminal_hash AND a.terminal_kind='committed'AND a.result_source_id=z.result_source_id AND a.result_source_hash=z.candidate_hash AND a.creation_xid=pg_current_xact_id())
 THEN RAISE EXCEPTION 'Exact same-UOW external terminal/DONE closure required' USING ERRCODE='42501';END IF;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_operations.stage_author_runtime_completion(t text,p text,r text,o text,request_hash text,candidate_hash text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.author_runtime_dispatches%ROWTYPE;j dreamecho_operations.author_execution_tasks%ROWTYPE;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches z WHERE(z.tenant_id,z.principal_id,z.region,z.operation_id,z.request_hash)=(t,p,r,o,stage_author_runtime_completion.request_hash)AND z.source_kind='author_text')THEN PERFORM dreamecho_operations.stage_author_capability_completion(t,p,r,o,request_hash,candidate_hash);RETURN;END IF;
 PERFORM dreamecho_operations.require_author_execution_claim(t,p,r,o);
 SELECT * INTO d FROM dreamecho_operations.author_runtime_dispatches z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o;
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o;
 IF d.operation_id IS NULL OR d.request_hash IS DISTINCT FROM request_hash OR(d.claim_id,d.lease_epoch)IS DISTINCT FROM(j.claim_id,j.lease_epoch)OR d.expires_at<=clock_timestamp()
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_observations z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o AND z.outcome='proposed'AND z.observation_json::jsonb->>'requestHash'=request_hash AND z.observation_json::jsonb->>'candidateHash'=candidate_hash)
 THEN RAISE EXCEPTION 'Actual consumed AUTHOR candidate and current claim required' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.author_runtime.completion',jsonb_build_object('operationId',o,'requestHash',request_hash,'candidateHash',candidate_hash)::text,true);
END $$;
CREATE OR REPLACE FUNCTION dreamecho_operations.require_author_runtime_completed_claim(t text,p text,r text,o text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;b jsonb;z dreamecho_operations.author_runtime_completions%ROWTYPE;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_completions completed_capability WHERE(completed_capability.tenant_id,completed_capability.principal_id,completed_capability.region,completed_capability.operation_id)=(t,p,r,o))THEN PERFORM dreamecho_operations.require_author_capability_completed_claim(t,p,r,o);RETURN;END IF;
 PERFORM dreamecho_operations.require_author_execution_identity(t,p,r,o);
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks a WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.operation_id=o;
 SELECT * INTO z FROM dreamecho_operations.author_runtime_completions a WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.operation_id=o;
 b:=nullif(current_setting('dreamecho.author_execution.claim',true),'')::jsonb;
 IF j.state IS DISTINCT FROM'DONE'OR j.local_authorization_hash IS NOT NULL OR j.local_completion_hash IS NOT NULL OR z.creation_xid IS DISTINCT FROM pg_current_xact_id()OR z.terminal_hash IS DISTINCT FROM j.terminal_hash OR b IS NULL OR j.lease_until<=clock_timestamp()OR j.deadline_at<=clock_timestamp()
 OR b->>'taskId'IS DISTINCT FROM j.task_id OR b->>'operationId'IS DISTINCT FROM o OR b->>'serviceKey'IS DISTINCT FROM j.service_key OR(b->>'serviceVersion')::bigint IS DISTINCT FROM j.service_version OR(b->>'serviceAuthorizationVersion')::bigint IS DISTINCT FROM j.lease_service_authorization_version
 OR b->>'claimId'IS DISTINCT FROM j.claim_id OR b->>'runnerId'IS DISTINCT FROM j.runner_id OR(b->>'leaseEpoch')::bigint IS DISTINCT FROM j.lease_epoch OR(b->>'taskVersion')::bigint+1 IS DISTINCT FROM j.task_version OR(b->>'leaseUntil')::timestamptz IS DISTINCT FROM j.lease_until OR(b->>'authorityGeneration')::bigint IS DISTINCT FROM j.authority_generation OR b->>'authorityIdentityHash'IS DISTINCT FROM j.authority_identity_hash
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_services s WHERE s.region=r AND s.service_key=j.service_key AND s.service_version=j.service_version AND s.active AND s.authorization_version=j.lease_service_authorization_version)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts a WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.operation_id=o AND a.content_hash=z.terminal_hash AND a.terminal_kind='committed'AND a.result_source_id=z.result_source_id AND a.result_source_hash=z.candidate_hash AND a.creation_xid=pg_current_xact_id())
 THEN RAISE EXCEPTION 'Exact same-UOW external terminal/DONE closure required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_operations.close_author_capability_completion()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN PERFORM dreamecho_operations.require_author_capability_completed_claim(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);RETURN NULL;END $$;
CREATE CONSTRAINT TRIGGER author_capability_completion_closed AFTER INSERT ON dreamecho_operations.author_capability_completions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_author_capability_completion();
REVOKE ALL ON FUNCTION dreamecho_operations.stage_author_capability_completion(text,text,text,text,text,text),dreamecho_operations.require_author_capability_completed_claim(text,text,text,text),dreamecho_operations.close_author_capability_completion()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.stage_author_capability_completion(text,text,text,text,text,text),dreamecho_operations.require_author_capability_completed_claim(text,text,text,text)TO dreamecho_core;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-02/0070_author_capability_health.sql
-- After AUTHOR registry and dispatch tables, before the final quote binding.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_operations.guard_capability_health_seed()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb:=NEW.health_json::jsonb;
BEGIN
 IF NEW.revision<>1 OR j->>'state'IS DISTINCT FROM'closed'OR(j->>'revision')::bigint<>1 OR(j->>'generation')::bigint<>1 OR j->>'probeCallId'IS DISTINCT FROM''OR(j->>'rateCalls')::bigint<>0 OR j->'failureTimes'IS DISTINCT FROM'[]'::jsonb
 OR j->'identity'IS DISTINCT FROM jsonb_build_object('tenantId',NEW.tenant_id,'region',NEW.region,'capability',NEW.capability,'providerProfileKey',NEW.provider_profile_key,'deploymentId',NEW.deployment_id)
 OR NOT(EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_backends b WHERE(b.tenant_id,b.region,b.capability,b.provider_profile_key,b.deployment_id)=(NEW.tenant_id,NEW.region,NEW.capability,NEW.provider_profile_key,NEW.deployment_id)AND b.active AND b.is_current AND b.execution_login::text=session_user::text)
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_backends b JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(b.tenant_id,b.region,b.deployment_id,b.deployment_revision)WHERE(b.tenant_id,b.region,b.capability,b.provider_profile_key,b.deployment_id)=(NEW.tenant_id,NEW.region,NEW.capability,NEW.provider_profile_key,NEW.deployment_id)AND b.active AND b.is_current AND d.active AND d.is_current AND d.execution_login::text=session_user::text))
 THEN RAISE EXCEPTION 'Actual registered worker may initialize health once' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE POLICY author_capability_capacity ON dreamecho_operations.capability_execution_dispatches FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.performance_provider_deployments d WHERE(d.tenant_id,d.region,d.physical_binding_hash)=(capability_execution_dispatches.tenant_id,capability_execution_dispatches.region,capability_execution_dispatches.physical_binding_hash)AND d.execution_login::text=session_user::text));
CREATE POLICY author_capability_capacity_observation ON dreamecho_operations.author_capability_observations FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE d.provider_call_id=author_capability_observations.provider_call_id));
CREATE OR REPLACE FUNCTION dreamecho_operations.player_text_physical_in_flight(t text,r text,h text)RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN NULL ELSE
 (SELECT count(*)FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)WHERE a.tenant_id=t AND a.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches ad JOIN dreamecho_operations.author_runtime_observations ao USING(tenant_id,principal_id,region,operation_id)WHERE ad.provider_call_id=a.provider_call_id AND ao.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=a.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id,e.attempt_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id,a.attempt_id)AND e.trusted_terminal))
 +(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings b WHERE b.tenant_id=t AND b.region=r AND b.physical_binding_hash=h)
 +(SELECT count(*)FROM dreamecho_operations.player_media_dispatches m WHERE m.tenant_id=t AND m.region=r AND m.physical_binding_hash=h AND m.resolved_at IS NULL)
 +(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches d WHERE d.tenant_id=t AND d.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_observations ao WHERE ao.provider_call_id=d.provider_call_id AND ao.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=d.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o WHERE(o.tenant_id,o.principal_id,o.region,o.provider_call_id)=(d.tenant_id,d.principal_id,d.region,d.provider_call_id)AND(o.outcome IN('proposed','excluded')OR(d.action='poll'AND o.outcome='pending')))AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=d.provider_call_id AND po.outcome='proposed'))END;
$$;

CREATE TABLE dreamecho_operations.author_capability_health_events(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 health_revision dreamecho_identity.safe_counter NOT NULL,health_json text NOT NULL,PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),FOREIGN KEY(provider_call_id)REFERENCES dreamecho_operations.author_capability_observations(provider_call_id)
);
ALTER TABLE dreamecho_operations.author_capability_health_events ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.author_capability_health_events FORCE ROW LEVEL SECURITY;
CREATE POLICY author_capability_health_owner ON dreamecho_operations.author_capability_health_events TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE TRIGGER author_capability_health_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.author_capability_health_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_operations.resolve_author_capability_observation_health()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.capability_execution_dispatches%ROWTYPE;h dreamecho_operations.capability_execution_health%ROWTYPE;n jsonb;route jsonb;samples jsonb;probe boolean;
BEGIN
 SELECT * INTO STRICT d FROM dreamecho_operations.capability_execution_dispatches WHERE provider_call_id=NEW.provider_call_id;
 SELECT * INTO STRICT h FROM dreamecho_operations.capability_execution_health WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(d.tenant_id,d.region,d.request_json::jsonb->'authorization'->>'capability',d.provider_profile_key,d.deployment_id)FOR UPDATE;
 n:=h.health_json::jsonb;route:=d.request_json::jsonb->'procurementPlan'->'circuitPolicy';probe:=n->>'probeCallId'=d.provider_call_id::text;
 IF n->>'probeCallId'<>''AND NOT probe THEN RETURN NULL;END IF;
 n:=n||jsonb_build_object('revision',h.revision+1);
 IF NEW.outcome='proposed'THEN
  IF probe THEN n:=n||jsonb_build_object('state','closed','generation',(n->>'generation')::bigint+1,'probeCallId','','probeLeaseUntil','0001-01-01T00:00:00Z','cooldownUntil','0001-01-01T00:00:00Z','failureTimes',NULL);END IF;
 ELSIF probe THEN n:=n||jsonb_build_object('state','probe_resolution_pending');
 ELSE
  SELECT coalesce(jsonb_agg(value),'[]'::jsonb)INTO samples FROM jsonb_array_elements(coalesce(nullif(n->'failureTimes','null'::jsonb),'[]'::jsonb))WHERE(value#>>'{}')::timestamptz>=NEW.observed_at-(route->>'failureWindowSeconds')::bigint*interval'1 second';
  samples:=samples||jsonb_build_array(dreamecho_operations.routing_ns_timestamp(extract(epoch FROM NEW.observed_at)*1000000000));IF jsonb_array_length(samples)>10 THEN samples:=samples-0;END IF;n:=n||jsonb_build_object('failureTimes',samples);
  IF jsonb_array_length(samples)>=(route->>'failureThreshold')::integer THEN n:=n||jsonb_build_object('state','open','generation',(n->>'generation')::bigint+1,'cooldownUntil',dreamecho_operations.routing_ns_timestamp(extract(epoch FROM(NEW.observed_at+(route->>'cooldownSeconds')::bigint*interval'1 second'))*1000000000));END IF;
 END IF;
 INSERT INTO dreamecho_operations.author_capability_health_events VALUES(d.tenant_id,d.principal_id,d.region,d.provider_call_id,h.revision+1,dreamecho_operations.routing_jcs_value(n));
 UPDATE dreamecho_operations.capability_execution_health SET revision=h.revision+1,health_json=dreamecho_operations.routing_jcs_value(n)WHERE(tenant_id,region,capability,provider_profile_key,deployment_id)=(h.tenant_id,h.region,h.capability,h.provider_profile_key,h.deployment_id);RETURN NULL;
END $$;
CREATE TRIGGER author_capability_observation_health AFTER INSERT ON dreamecho_operations.author_capability_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.resolve_author_capability_observation_health();
REVOKE ALL ON FUNCTION dreamecho_operations.resolve_author_capability_observation_health()FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON dreamecho_operations.author_capability_health_events FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;


-- Root reviewed parent quote guard candidate
SET ROLE dreamecho_migration_owner;
-- Narrow, immutable schema fragment interpreter. Input schema and definitions
-- come from the frozen local contract, never from a user request.
CREATE FUNCTION dreamecho_commerce.quote_procurement_schema_check(v jsonb, s jsonb, defs jsonb, depth integer DEFAULT 0)
RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE k text; child jsonb; item jsonb; n integer; typ text; str text; num numeric; ref text; yr integer; mo integer; dy integer; maxday integer;
BEGIN
 IF depth>32 OR v IS NULL OR s IS NULL OR jsonb_typeof(s)<>'object' THEN RETURN false; END IF;
 IF s ? '$ref' THEN
  ref:=s->>'$ref'; IF left(ref,8)<>'#/$defs/' OR NOT defs ? substr(ref,9) THEN RETURN false; END IF;
  IF NOT dreamecho_commerce.quote_procurement_schema_check(v,defs->substr(ref,9),defs,depth+1) THEN RETURN false; END IF;
 END IF;
 IF s ? 'oneOf' THEN
  IF jsonb_typeof(s->'oneOf')<>'array' THEN RETURN false; END IF;
  n:=0; FOR child IN SELECT value FROM jsonb_array_elements(s->'oneOf') LOOP
   IF dreamecho_commerce.quote_procurement_schema_check(v,child,defs,depth+1) THEN n:=n+1; END IF;
  END LOOP; IF n<>1 THEN RETURN false; END IF;
 END IF;
 IF s ? 'const' AND v IS DISTINCT FROM s->'const' THEN RETURN false; END IF;
 IF s ? 'enum' AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(s->'enum') e WHERE e=v) THEN RETURN false; END IF;
 typ:=s->>'type';
 IF typ IS NOT NULL AND ((typ='integer' AND jsonb_typeof(v)<>'number') OR (typ<>'integer' AND jsonb_typeof(v)<>typ)) THEN RETURN false; END IF;
 IF typ='object' THEN
  IF s ? 'required' THEN FOR child IN SELECT value FROM jsonb_array_elements(s->'required') LOOP IF NOT v ? (child#>>'{}') THEN RETURN false; END IF; END LOOP; END IF;
  IF s->'additionalProperties'='false'::jsonb AND EXISTS(SELECT 1 FROM jsonb_object_keys(v) x WHERE NOT (s->'properties') ? x) THEN RETURN false; END IF;
  FOR k,child IN SELECT key,value FROM jsonb_each(s->'properties') LOOP IF v ? k AND NOT dreamecho_commerce.quote_procurement_schema_check(v->k,child,defs,depth+1) THEN RETURN false; END IF; END LOOP;
 ELSIF typ='array' THEN
  n:=jsonb_array_length(v); IF (s ? 'minItems' AND n<(s->>'minItems')::integer) OR (s ? 'maxItems' AND n>(s->>'maxItems')::integer) THEN RETURN false; END IF;
  IF s->'uniqueItems'='true'::jsonb AND (SELECT count(DISTINCT value) FROM jsonb_array_elements(v))<>n THEN RETURN false; END IF;
  FOR item IN SELECT value FROM jsonb_array_elements(v) LOOP IF NOT dreamecho_commerce.quote_procurement_schema_check(item,s->'items',defs,depth+1) THEN RETURN false; END IF; END LOOP;
 ELSIF typ='string' THEN
  str:=v#>>'{}'; IF (s ? 'minLength' AND char_length(str)<(s->>'minLength')::integer) OR (s ? 'maxLength' AND char_length(str)>(s->>'maxLength')::integer) OR (s ? 'pattern' AND str !~ (s->>'pattern')) THEN RETURN false; END IF;
  -- The only not-patterns in this frozen graph reject C0/DEL; PostgreSQL text cannot contain NUL.
  IF s ? 'not' AND str ~ E'[\\x01-\\x1f\\x7f]' THEN RETURN false; END IF;
  IF s->>'format'='date-time' THEN
   IF upper(str) !~ '^[0-9]{4}-(0[1-9]|1[0-2])-[0-9]{2}T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](\.[0-9]+)?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$' THEN RETURN false; END IF;
   yr:=substring(str from 1 for 4)::integer; mo:=substring(str from 6 for 2)::integer; dy:=substring(str from 9 for 2)::integer;
   IF yr=0 THEN RETURN false; END IF;
   maxday:=CASE WHEN mo=2 THEN CASE WHEN yr%4=0 AND (yr%100<>0 OR yr%400=0) THEN 29 ELSE 28 END WHEN mo IN (4,6,9,11) THEN 30 ELSE 31 END;
   IF dy<1 OR dy>maxday THEN RETURN false; END IF;
  END IF;
 ELSIF typ='integer' THEN
  num:=(v#>>'{}')::numeric; IF num<>trunc(num) OR (s ? 'minimum' AND num<(s->>'minimum')::numeric) OR (s ? 'maximum' AND num>(s->>'maximum')::numeric) THEN RETURN false; END IF;
 END IF;
 RETURN true;
EXCEPTION WHEN invalid_text_representation OR datetime_field_overflow OR invalid_datetime_format OR numeric_value_out_of_range OR invalid_regular_expression THEN RETURN false;
END $$;


CREATE FUNCTION dreamecho_commerce.valid_quote_procurement_v2(v jsonb) RETURNS boolean
LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $function$
 SELECT dreamecho_commerce.quote_procurement_schema_check(v, $defs${"ActorPrivateCastMemberV1":{"oneOf":[{"additionalProperties":false,"properties":{"actorCharacterId":{"pattern":"^de_character_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"mode":{"const":"private_then_public","type":"string"},"privatePlanningConsentHash":{"$ref":"#/$defs/Hash"},"privateReadConsentHash":{"$ref":"#/$defs/Hash"},"stages":{"items":{"$ref":"#/$defs/ActorPrivateStagePlanV1"},"maxItems":2,"minItems":2,"type":"array"}},"required":["actorCharacterId","mode","privateReadConsentHash","privatePlanningConsentHash","stages"],"type":"object"},{"additionalProperties":false,"properties":{"actorCharacterId":{"pattern":"^de_character_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"mode":{"const":"public_only","type":"string"},"privatePlanningConsentHash":{"const":"","type":"string"},"privateReadConsentHash":{"const":"","type":"string"},"stages":{"items":{"$ref":"#/$defs/ActorPrivateStagePlanV1"},"maxItems":1,"minItems":1,"type":"array"}},"required":["actorCharacterId","mode","privateReadConsentHash","privatePlanningConsentHash","stages"],"type":"object"}]},"ActorPrivateCastProcurementTermsV1":{"additionalProperties":false,"properties":{"actors":{"items":{"$ref":"#/$defs/ActorPrivateCastMemberV1"},"maxItems":16,"minItems":1,"type":"array"},"explicitPublicOnlyConsent":{"type":"boolean"},"extraCallLimit":{"maximum":1,"minimum":0,"type":"integer"},"extraSupplierPoolMinor":{"maximum":9007199254740991,"minimum":0,"type":"integer"},"kind":{"const":"world_actor_cast","type":"string"},"normalCallLimit":{"maximum":32,"minimum":1,"type":"integer"},"releaseHash":{"$ref":"#/$defs/Hash"},"schemaVersion":{"const":"1","type":"string"},"supplierCurrency":{"pattern":"^[A-Z]{3,8}$","type":"string"},"supplierPoolMinor":{"maximum":9007199254740991,"minimum":1,"type":"integer"}},"required":["kind","schemaVersion","releaseHash","supplierCurrency","supplierPoolMinor","normalCallLimit","extraCallLimit","extraSupplierPoolMinor","explicitPublicOnlyConsent","actors"],"type":"object"},"ActorPrivateStagePlanV1":{"additionalProperties":false,"properties":{"authorizationId":{"pattern":"^de_actorstageauth_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"dispatchId":{"pattern":"^de_dispatch_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"maxOutputTokens":{"maximum":131072,"minimum":1,"type":"integer"},"modelKey":{"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string"},"outputRightsHash":{"$ref":"#/$defs/Hash"},"providerCallId":{"pattern":"^de_providercall_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"routeHash":{"$ref":"#/$defs/Hash"},"stage":{"enum":["private_planner","public_realizer"],"type":"string"},"supplierUpperBoundMinor":{"maximum":9007199254740991,"minimum":1,"type":"integer"}},"required":["stage","dispatchId","providerCallId","modelKey","routeHash","authorizationId","outputRightsHash","supplierUpperBoundMinor","maxOutputTokens"],"type":"object"},"CapabilityDeploymentIdV2":{"pattern":"^de_deployment_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"CapabilityProcurementModelV2":{"additionalProperties":false,"properties":{"configurationHash":{"$ref":"#/$defs/Hash"},"deploymentId":{"$ref":"#/$defs/CapabilityDeploymentIdV2"},"deploymentRevision":{"maximum":9007199254740991,"minimum":1,"type":"integer"},"logicalModelKey":{"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string"},"minorExponent":{"maximum":9,"minimum":0,"type":"integer"},"outputRightsEvidenceHash":{"$ref":"#/$defs/Hash"},"physicalBindingHash":{"$ref":"#/$defs/Hash"},"providerIdentity":{"maxLength":256,"minLength":1,"type":"string"},"providerModelKey":{"maxLength":256,"minLength":1,"type":"string"},"providerProfileKey":{"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string"},"supplierCurrency":{"pattern":"^[A-Z]{3,8}$","type":"string"},"upperBoundMinor":{"maximum":9007199254740991,"minimum":1,"type":"integer"},"validUntil":{"format":"date-time","type":"string"}},"required":["logicalModelKey","providerIdentity","providerProfileKey","providerModelKey","deploymentId","deploymentRevision","configurationHash","physicalBindingHash","upperBoundMinor","supplierCurrency","minorExponent","outputRightsEvidenceHash","validUntil"],"type":"object"},"CapabilityProcurementPoolV2":{"additionalProperties":false,"properties":{"currency":{"pattern":"^[A-Z]{3,8}$","type":"string"},"explicitBackupConsent":{"type":"boolean"},"extraCallLimit":{"maximum":1,"minimum":0,"type":"integer"},"maxUnknownLiabilityMinor":{"maximum":9007199254740991,"minimum":0,"type":"integer"},"minorExponent":{"maximum":9,"minimum":0,"type":"integer"},"noAdditionalUserCharge":{"const":true,"type":"boolean"},"normalCallLimit":{"maximum":4,"minimum":1,"type":"integer"},"readOnlyPollCallLimit":{"maximum":32,"minimum":0,"type":"integer"},"readOnlyPollUpperBoundMinor":{"maximum":9007199254740991,"minimum":0,"type":"integer"},"upperBoundMinor":{"maximum":9007199254740991,"minimum":1,"type":"integer"}},"required":["currency","minorExponent","upperBoundMinor","maxUnknownLiabilityMinor","normalCallLimit","extraCallLimit","explicitBackupConsent","noAdditionalUserCharge","readOnlyPollCallLimit","readOnlyPollUpperBoundMinor"],"type":"object"},"CapabilityProcurementTermsV2":{"additionalProperties":false,"properties":{"capability":{"enum":["chat_text","chat_tts","story_image","story_video","ugc_text","ugc_tags","ugc_image","ugc_video"],"type":"string"},"circuitPolicy":{"$ref":"#/$defs/PerformanceRouteV1"},"deadlineAt":{"format":"date-time","type":"string"},"inputHash":{"$ref":"#/$defs/Hash"},"kind":{"const":"capability_execution","type":"string"},"knownFailureMaxAttempts":{"maximum":2,"minimum":1,"type":"integer"},"models":{"items":{"$ref":"#/$defs/CapabilityProcurementModelV2"},"maxItems":3,"minItems":1,"type":"array"},"ownerScopeHash":{"$ref":"#/$defs/Hash"},"policyHash":{"$ref":"#/$defs/Hash"},"pool":{"$ref":"#/$defs/CapabilityProcurementPoolV2"},"requiredRole":{"enum":["AUTHOR","PLAYER"],"type":"string"},"retryBackoffMs":{"maximum":30000,"minimum":0,"type":"integer"},"schemaVersion":{"const":"2","type":"string"},"validUntil":{"format":"date-time","type":"string"}},"required":["kind","schemaVersion","ownerScopeHash","inputHash","capability","requiredRole","policyHash","circuitPolicy","pool","models","knownFailureMaxAttempts","retryBackoffMs","deadlineAt","validUntil"],"type":"object","x-dreamecho-policy":{"notExecutionAuthority":true,"parentBinding":"Owner/input/role/capability and expiry are verified against the complete original quote. No quote ID or hash is included in this child."}},"Hash":{"pattern":"^sha256:[0-9a-f]{64}$","type":"string"},"PerformanceCapabilityKey":{"enum":["chat_text","chat_tts","story_image","story_video","ugc_text","ugc_tags","ugc_image","ugc_video","voice_clone","director_text","memory_extract","memory_consolidate","embedding","moderation"],"type":"string"},"PerformanceQuoteProcurementV2":{"oneOf":[{"$ref":"#/$defs/CapabilityProcurementTermsV2"},{"$ref":"#/$defs/ActorPrivateCastProcurementTermsV1"}]},"PerformanceRouteV1":{"additionalProperties":false,"properties":{"backupModelKeys":{"items":{"maxLength":64,"minLength":1,"not":{"pattern":"[\\u0000-\\u001f\\u007f]"},"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string","x-dreamecho-unicode":"Unicode scalar values only; invalid UTF8/unpaired surrogate rejected; no trim/NFC. Single line; no C0/DEL."},"maxItems":2,"minItems":0,"type":"array","uniqueItems":true},"capability":{"$ref":"#/$defs/PerformanceCapabilityKey"},"cooldownSeconds":{"maximum":3600,"minimum":1,"type":"integer"},"failureThreshold":{"maximum":10,"minimum":1,"type":"integer"},"failureWindowSeconds":{"maximum":3600,"minimum":1,"type":"integer"},"halfOpenLeaseSeconds":{"maximum":120,"minimum":1,"type":"integer"},"key":{"maxLength":64,"minLength":1,"not":{"pattern":"[\\u0000-\\u001f\\u007f]"},"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string","x-dreamecho-unicode":"Unicode scalar values only; invalid UTF8/unpaired surrogate rejected; no trim/NFC. Single line; no C0/DEL."},"knownFailureMaxAttempts":{"maximum":2,"minimum":1,"type":"integer"},"operationDeadlineMs":{"maximum":300000,"minimum":1000,"type":"integer"},"primaryModelKey":{"maxLength":64,"minLength":1,"not":{"pattern":"[\\u0000-\\u001f\\u007f]"},"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string","x-dreamecho-unicode":"Unicode scalar values only; invalid UTF8/unpaired surrogate rejected; no trim/NFC. Single line; no C0/DEL."},"retryBackoffMs":{"maximum":30000,"minimum":0,"type":"integer"}},"required":["key","capability","primaryModelKey","backupModelKeys","knownFailureMaxAttempts","failureThreshold","failureWindowSeconds","cooldownSeconds","halfOpenLeaseSeconds","retryBackoffMs","operationDeadlineMs"],"type":"object","x-dreamecho-policy":{"semanticChecks":["Primary model is absent from backupModelKeys; every model reference exists with this capability and one common providerCostCurrency.","Dispatch checks each selected model enabled flag, remaining deadline and the unchanged global call budget.","Only proven not_sent or rejected_not_executed with no partial output can authorize a new bounded fallback attempt. Unknown execution or local COMMIT requires original-operation reconciliation, never replay.","Breaker state influences future new dispatches only; half-open uses one Core lease and generation-fenced reports."]}}}$defs$::jsonb->'PerformanceQuoteProcurementV2', $defs${"ActorPrivateCastMemberV1":{"oneOf":[{"additionalProperties":false,"properties":{"actorCharacterId":{"pattern":"^de_character_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"mode":{"const":"private_then_public","type":"string"},"privatePlanningConsentHash":{"$ref":"#/$defs/Hash"},"privateReadConsentHash":{"$ref":"#/$defs/Hash"},"stages":{"items":{"$ref":"#/$defs/ActorPrivateStagePlanV1"},"maxItems":2,"minItems":2,"type":"array"}},"required":["actorCharacterId","mode","privateReadConsentHash","privatePlanningConsentHash","stages"],"type":"object"},{"additionalProperties":false,"properties":{"actorCharacterId":{"pattern":"^de_character_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"mode":{"const":"public_only","type":"string"},"privatePlanningConsentHash":{"const":"","type":"string"},"privateReadConsentHash":{"const":"","type":"string"},"stages":{"items":{"$ref":"#/$defs/ActorPrivateStagePlanV1"},"maxItems":1,"minItems":1,"type":"array"}},"required":["actorCharacterId","mode","privateReadConsentHash","privatePlanningConsentHash","stages"],"type":"object"}]},"ActorPrivateCastProcurementTermsV1":{"additionalProperties":false,"properties":{"actors":{"items":{"$ref":"#/$defs/ActorPrivateCastMemberV1"},"maxItems":16,"minItems":1,"type":"array"},"explicitPublicOnlyConsent":{"type":"boolean"},"extraCallLimit":{"maximum":1,"minimum":0,"type":"integer"},"extraSupplierPoolMinor":{"maximum":9007199254740991,"minimum":0,"type":"integer"},"kind":{"const":"world_actor_cast","type":"string"},"normalCallLimit":{"maximum":32,"minimum":1,"type":"integer"},"releaseHash":{"$ref":"#/$defs/Hash"},"schemaVersion":{"const":"1","type":"string"},"supplierCurrency":{"pattern":"^[A-Z]{3,8}$","type":"string"},"supplierPoolMinor":{"maximum":9007199254740991,"minimum":1,"type":"integer"}},"required":["kind","schemaVersion","releaseHash","supplierCurrency","supplierPoolMinor","normalCallLimit","extraCallLimit","extraSupplierPoolMinor","explicitPublicOnlyConsent","actors"],"type":"object"},"ActorPrivateStagePlanV1":{"additionalProperties":false,"properties":{"authorizationId":{"pattern":"^de_actorstageauth_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"dispatchId":{"pattern":"^de_dispatch_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"maxOutputTokens":{"maximum":131072,"minimum":1,"type":"integer"},"modelKey":{"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string"},"outputRightsHash":{"$ref":"#/$defs/Hash"},"providerCallId":{"pattern":"^de_providercall_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"routeHash":{"$ref":"#/$defs/Hash"},"stage":{"enum":["private_planner","public_realizer"],"type":"string"},"supplierUpperBoundMinor":{"maximum":9007199254740991,"minimum":1,"type":"integer"}},"required":["stage","dispatchId","providerCallId","modelKey","routeHash","authorizationId","outputRightsHash","supplierUpperBoundMinor","maxOutputTokens"],"type":"object"},"CapabilityDeploymentIdV2":{"pattern":"^de_deployment_[0-9a-hjkmnp-tv-z]{26}$","type":"string"},"CapabilityProcurementModelV2":{"additionalProperties":false,"properties":{"configurationHash":{"$ref":"#/$defs/Hash"},"deploymentId":{"$ref":"#/$defs/CapabilityDeploymentIdV2"},"deploymentRevision":{"maximum":9007199254740991,"minimum":1,"type":"integer"},"logicalModelKey":{"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string"},"minorExponent":{"maximum":9,"minimum":0,"type":"integer"},"outputRightsEvidenceHash":{"$ref":"#/$defs/Hash"},"physicalBindingHash":{"$ref":"#/$defs/Hash"},"providerIdentity":{"maxLength":256,"minLength":1,"type":"string"},"providerModelKey":{"maxLength":256,"minLength":1,"type":"string"},"providerProfileKey":{"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string"},"supplierCurrency":{"pattern":"^[A-Z]{3,8}$","type":"string"},"upperBoundMinor":{"maximum":9007199254740991,"minimum":1,"type":"integer"},"validUntil":{"format":"date-time","type":"string"}},"required":["logicalModelKey","providerIdentity","providerProfileKey","providerModelKey","deploymentId","deploymentRevision","configurationHash","physicalBindingHash","upperBoundMinor","supplierCurrency","minorExponent","outputRightsEvidenceHash","validUntil"],"type":"object"},"CapabilityProcurementPoolV2":{"additionalProperties":false,"properties":{"currency":{"pattern":"^[A-Z]{3,8}$","type":"string"},"explicitBackupConsent":{"type":"boolean"},"extraCallLimit":{"maximum":1,"minimum":0,"type":"integer"},"maxUnknownLiabilityMinor":{"maximum":9007199254740991,"minimum":0,"type":"integer"},"minorExponent":{"maximum":9,"minimum":0,"type":"integer"},"noAdditionalUserCharge":{"const":true,"type":"boolean"},"normalCallLimit":{"maximum":4,"minimum":1,"type":"integer"},"readOnlyPollCallLimit":{"maximum":32,"minimum":0,"type":"integer"},"readOnlyPollUpperBoundMinor":{"maximum":9007199254740991,"minimum":0,"type":"integer"},"upperBoundMinor":{"maximum":9007199254740991,"minimum":1,"type":"integer"}},"required":["currency","minorExponent","upperBoundMinor","maxUnknownLiabilityMinor","normalCallLimit","extraCallLimit","explicitBackupConsent","noAdditionalUserCharge","readOnlyPollCallLimit","readOnlyPollUpperBoundMinor"],"type":"object"},"CapabilityProcurementTermsV2":{"additionalProperties":false,"properties":{"capability":{"enum":["chat_text","chat_tts","story_image","story_video","ugc_text","ugc_tags","ugc_image","ugc_video"],"type":"string"},"circuitPolicy":{"$ref":"#/$defs/PerformanceRouteV1"},"deadlineAt":{"format":"date-time","type":"string"},"inputHash":{"$ref":"#/$defs/Hash"},"kind":{"const":"capability_execution","type":"string"},"knownFailureMaxAttempts":{"maximum":2,"minimum":1,"type":"integer"},"models":{"items":{"$ref":"#/$defs/CapabilityProcurementModelV2"},"maxItems":3,"minItems":1,"type":"array"},"ownerScopeHash":{"$ref":"#/$defs/Hash"},"policyHash":{"$ref":"#/$defs/Hash"},"pool":{"$ref":"#/$defs/CapabilityProcurementPoolV2"},"requiredRole":{"enum":["AUTHOR","PLAYER"],"type":"string"},"retryBackoffMs":{"maximum":30000,"minimum":0,"type":"integer"},"schemaVersion":{"const":"2","type":"string"},"validUntil":{"format":"date-time","type":"string"}},"required":["kind","schemaVersion","ownerScopeHash","inputHash","capability","requiredRole","policyHash","circuitPolicy","pool","models","knownFailureMaxAttempts","retryBackoffMs","deadlineAt","validUntil"],"type":"object","x-dreamecho-policy":{"notExecutionAuthority":true,"parentBinding":"Owner/input/role/capability and expiry are verified against the complete original quote. No quote ID or hash is included in this child."}},"Hash":{"pattern":"^sha256:[0-9a-f]{64}$","type":"string"},"PerformanceCapabilityKey":{"enum":["chat_text","chat_tts","story_image","story_video","ugc_text","ugc_tags","ugc_image","ugc_video","voice_clone","director_text","memory_extract","memory_consolidate","embedding","moderation"],"type":"string"},"PerformanceQuoteProcurementV2":{"oneOf":[{"$ref":"#/$defs/CapabilityProcurementTermsV2"},{"$ref":"#/$defs/ActorPrivateCastProcurementTermsV1"}]},"PerformanceRouteV1":{"additionalProperties":false,"properties":{"backupModelKeys":{"items":{"maxLength":64,"minLength":1,"not":{"pattern":"[\\u0000-\\u001f\\u007f]"},"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string","x-dreamecho-unicode":"Unicode scalar values only; invalid UTF8/unpaired surrogate rejected; no trim/NFC. Single line; no C0/DEL."},"maxItems":2,"minItems":0,"type":"array","uniqueItems":true},"capability":{"$ref":"#/$defs/PerformanceCapabilityKey"},"cooldownSeconds":{"maximum":3600,"minimum":1,"type":"integer"},"failureThreshold":{"maximum":10,"minimum":1,"type":"integer"},"failureWindowSeconds":{"maximum":3600,"minimum":1,"type":"integer"},"halfOpenLeaseSeconds":{"maximum":120,"minimum":1,"type":"integer"},"key":{"maxLength":64,"minLength":1,"not":{"pattern":"[\\u0000-\\u001f\\u007f]"},"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string","x-dreamecho-unicode":"Unicode scalar values only; invalid UTF8/unpaired surrogate rejected; no trim/NFC. Single line; no C0/DEL."},"knownFailureMaxAttempts":{"maximum":2,"minimum":1,"type":"integer"},"operationDeadlineMs":{"maximum":300000,"minimum":1000,"type":"integer"},"primaryModelKey":{"maxLength":64,"minLength":1,"not":{"pattern":"[\\u0000-\\u001f\\u007f]"},"pattern":"^[a-z][a-z0-9_]{0,63}$","type":"string","x-dreamecho-unicode":"Unicode scalar values only; invalid UTF8/unpaired surrogate rejected; no trim/NFC. Single line; no C0/DEL."},"retryBackoffMs":{"maximum":30000,"minimum":0,"type":"integer"}},"required":["key","capability","primaryModelKey","backupModelKeys","knownFailureMaxAttempts","failureThreshold","failureWindowSeconds","cooldownSeconds","halfOpenLeaseSeconds","retryBackoffMs","operationDeadlineMs"],"type":"object","x-dreamecho-policy":{"semanticChecks":["Primary model is absent from backupModelKeys; every model reference exists with this capability and one common providerCostCurrency.","Dispatch checks each selected model enabled flag, remaining deadline and the unchanged global call budget.","Only proven not_sent or rejected_not_executed with no partial output can authorize a new bounded fallback attempt. Unknown execution or local COMMIT requires original-operation reconciliation, never replay.","Breaker state influences future new dispatches only; half-open uses one Core lease and generation-fenced reports."]}}}$defs$::jsonb, 0)
$function$;
REVOKE ALL ON FUNCTION dreamecho_commerce.quote_procurement_schema_check(jsonb,jsonb,jsonb,integer),dreamecho_commerce.valid_quote_procurement_v2(jsonb) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_commerce.quote_procurement_schema_check(jsonb,jsonb,jsonb,integer),dreamecho_commerce.valid_quote_procurement_v2(jsonb) TO dreamecho_core;

CREATE OR REPLACE FUNCTION dreamecho_commerce.close_performance_quote()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE; c dreamecho_commerce.performance_retail_quote_commands%ROWTYPE;
 req jsonb; terms jsonb; pri jsonb; response jsonb; rec jsonb; meta jsonb; actual_policy jsonb; offer jsonb; modes text[];
 er bigint; pr bigint; ph text; pt text; now_ns numeric; deadline text; authority_generation bigint;
BEGIN
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND quote_id=NEW.quote_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_retail_quote_commands WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region AND quote_id=q.quote_id AND operation_id=q.operation_id;
 IF q.quote_id IS NULL OR NOT FOUND OR (CASE WHEN c.operation_type='performance_quote.create' THEN 'PLAYER' ELSE 'AUTHOR' END) IS DISTINCT FROM q.required_role THEN
  RAISE EXCEPTION 'Quote and exact original command must close atomically' USING ERRCODE='23514';
 END IF;
 PERFORM dreamecho_commerce.lock_performance_quote_identity(q.tenant_id,q.principal_id,q.region,q.required_role,q.accepted_session_epoch,q.accepted_authorization_version);
 -- These same immutable purpose IDs/rows were already locked before quote-owner.
 PERFORM dreamecho_commerce.performance_quote_source_rows(q.tenant_id,q.principal_id,q.region,q.required_role,q.instance_id,q.branch_id,q.terms_json::jsonb->'task');
 now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 IF q.expires_at_ns<=now_ns OR (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region AND expires_at_ns>now_ns)>64 THEN
  RAISE EXCEPTION 'Live quote expiry/capacity must hold at commit tail' USING ERRCODE='23514';
 END IF;
 req:=c.request_json::jsonb;terms:=q.terms_json::jsonb;pri:=q.private_json::jsonb;response:=c.response_json::jsonb;rec:=response->'receipt';meta:=response->'quote'->'metadata';
 IF dreamecho_commerce.performance_account_closed(req,ARRAY['ownerScopeHash','catalogTag','preferenceTag','entitlementRevision','task']) IS NOT TRUE
 OR (
   (NOT (terms ? 'schemaVersion') AND NOT (terms ? 'procurement') AND
    dreamecho_commerce.performance_account_closed(terms,ARRAY['ownerScopeHash','catalogTag','preferenceTag','task','entitlement','price','quota']) IS TRUE)
   OR
   (dreamecho_commerce.performance_account_closed(terms,ARRAY['ownerScopeHash','catalogTag','preferenceTag','task','entitlement','price','quota','schemaVersion','procurement']) IS TRUE
    AND jsonb_typeof(terms->'schemaVersion')='string' AND terms->>'schemaVersion'='2'
    AND terms->'procurement'->>'kind'='capability_execution'
    AND dreamecho_commerce.valid_quote_procurement_v2(terms->'procurement') IS TRUE
    AND terms->'procurement' IS NOT DISTINCT FROM pri->'approval'->'procurement')
  ) IS NOT TRUE
 OR req->>'ownerScopeHash' IS DISTINCT FROM q.owner_scope_hash OR terms->>'ownerScopeHash' IS DISTINCT FROM q.owner_scope_hash
 OR req->>'catalogTag' IS DISTINCT FROM q.catalog_tag OR terms->>'catalogTag' IS DISTINCT FROM q.catalog_tag
 OR req->>'preferenceTag' IS DISTINCT FROM q.preference_tag OR terms->>'preferenceTag' IS DISTINCT FROM q.preference_tag
 OR (req->>'entitlementRevision')::bigint IS DISTINCT FROM q.entitlement_revision OR (terms->'entitlement'->>'entitlementRevision')::bigint IS DISTINCT FROM q.entitlement_revision
 OR req->'task' IS DISTINCT FROM terms->'task' OR terms->'task'->'purpose'->>'kind' IS DISTINCT FROM q.purpose_kind
 OR terms->'task'->'quantity' IS DISTINCT FROM to_jsonb(1)
 OR dreamecho_commerce.performance_account_closed(pri,ARRAY['schemaVersion','actor','approval','plan','usage']) IS NOT TRUE OR pri->>'schemaVersion' IS DISTINCT FROM '1'
 OR pri->'actor' IS DISTINCT FROM jsonb_build_object('tenantId',q.tenant_id,'principalId',q.principal_id,'region',q.region,'requiredRole',q.required_role,'sessionEpoch',q.accepted_session_epoch,'authorizationVersion',q.accepted_authorization_version,'intent','quote_create','purposeKind',q.purpose_kind,'instanceId',coalesce(q.instance_id::text,''),'branchId',coalesce(q.branch_id::text,''))
 OR pri->'approval'->'sourcePolicy' IS DISTINCT FROM jsonb_build_object('policyId',q.source_policy_id,'revision',q.source_policy_revision,'contentHash',q.source_policy_hash)
 OR pri->'approval'->>'policyETag' IS DISTINCT FROM q.source_policy_etag OR pri->'approval'->>'ownerScopeHash' IS DISTINCT FROM q.owner_scope_hash
 OR pri->'approval'->>'catalogTag' IS DISTINCT FROM q.catalog_tag OR pri->'approval'->>'preferenceTag' IS DISTINCT FROM q.preference_tag
 OR (pri->'approval'->>'entitlementRevision')::bigint IS DISTINCT FROM q.entitlement_revision OR (pri->'approval'->>'preferenceRevision')::bigint IS DISTINCT FROM q.preference_revision
 OR pri->'approval'->'selection' IS DISTINCT FROM terms->'task'->'selection'
 OR pri->'approval'->'allowDevelopmentFixtureBenefits' IS DISTINCT FROM to_jsonb(q.allow_development_fixture_benefits)
 OR q.allow_development_fixture_benefits IS DISTINCT FROM (coalesce(current_setting('dreamecho.performance_fixture_origin_enabled',true),'off')='on') THEN
  RAISE EXCEPTION 'Exact current owner request/private/terms binding required' USING ERRCODE='23514';
 END IF;
 IF dreamecho_commerce.performance_account_closed(response,ARRAY['kind','receipt','quote']) IS NOT TRUE OR response->>'kind' IS DISTINCT FROM 'located'
 OR dreamecho_commerce.performance_account_closed(rec,ARRAY['operationType','targetId','operationId','idempotencyKey','requestFingerprint','ownerScopeHash','quoteId','quoteContentHash']) IS NOT TRUE
 OR rec->>'operationType' IS DISTINCT FROM c.operation_type OR rec->>'targetId' IS DISTINCT FROM c.target_id OR rec->>'operationId' IS DISTINCT FROM c.operation_id
 OR rec->>'idempotencyKey' IS DISTINCT FROM c.idempotency_key OR rec->>'requestFingerprint' IS DISTINCT FROM c.request_fingerprint
 OR rec->>'ownerScopeHash' IS DISTINCT FROM q.owner_scope_hash OR rec->>'quoteId' IS DISTINCT FROM q.quote_id OR rec->>'quoteContentHash' IS DISTINCT FROM q.terms_hash
 OR dreamecho_commerce.performance_account_closed(response->'quote',ARRAY['metadata','terms','reservesFunds','reservesQuota','authorizesExecution']) IS NOT TRUE
 OR response->'quote'->'reservesFunds' IS DISTINCT FROM 'false'::jsonb OR response->'quote'->'reservesQuota' IS DISTINCT FROM 'false'::jsonb OR response->'quote'->'authorizesExecution' IS DISTINCT FROM 'false'::jsonb
 OR response->'quote'->'terms' IS DISTINCT FROM terms OR dreamecho_commerce.performance_account_closed(meta,ARRAY['quoteId','issuedAt','expiresAt','contentHash','etag']) IS NOT TRUE
 OR meta->>'quoteId' IS DISTINCT FROM q.quote_id OR meta->>'issuedAt' IS DISTINCT FROM q.issued_at_text OR meta->>'expiresAt' IS DISTINCT FROM q.expires_at_text OR meta->>'contentHash' IS DISTINCT FROM q.terms_hash OR meta->>'etag' IS DISTINCT FROM q.etag THEN
  RAISE EXCEPTION 'Exact immutable response metadata and receipt required' USING ERRCODE='23514';
 END IF;
 SELECT b.definition_json::jsonb INTO actual_policy FROM dreamecho_operations.performance_policy_heads h
 JOIN dreamecho_operations.performance_policy_revisions v USING(tenant_id,region,policy_id,revision,operation_id)
 JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash)
 WHERE h.tenant_id=q.tenant_id AND h.region=q.region AND v.policy_id=q.source_policy_id AND v.revision=q.source_policy_revision AND v.content_hash=q.source_policy_hash;
 IF NOT FOUND THEN RAISE EXCEPTION 'Quote pins the actual current private policy' USING ERRCODE='23514'; END IF;
 SELECT value INTO offer FROM jsonb_array_elements(actual_policy->'offers') WHERE value->>'key'=terms->'task'->'selection'->>'offerKey'
 AND value->>'capability'=terms->'task'->'selection'->>'capability' AND value->'enabled'='true'::jsonb AND value->'userSelectable'='true'::jsonb;
 IF offer IS NULL OR offer->>'fixedDiamondUnits' IS DISTINCT FROM terms->'price'->>'retailBaseUnits'
 OR pri->'approval'->>'retailBaseUnits' IS DISTINCT FROM offer->>'fixedDiamondUnits'
 OR pri->'approval'->'offerQuotaPolicyKeys' IS DISTINCT FROM offer->'quotaPolicyKeys' THEN
  RAISE EXCEPTION 'Quote uses the actual selectable fixed retail offer' USING ERRCODE='23514';
 END IF;
 SELECT entitlement_revision,preference_revision INTO er,pr FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region;
 er:=coalesce(er,0);pr:=coalesce(pr,0);
 IF er IS DISTINCT FROM q.entitlement_revision OR pr IS DISTINCT FROM q.preference_revision THEN RAISE EXCEPTION 'Quote pins current account revisions' USING ERRCODE='23514'; END IF;
 IF pr=0 THEN ph:=dreamecho_commerce.performance_account_raw_hash('{"offerSelections":[],"schemaVersion":"1","selectedModeKey":null}');pt:=dreamecho_commerce.performance_preference_etag(q.principal_id,q.owner_scope_hash,0,ph);
 ELSE SELECT etag INTO pt FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region AND revision=pr; END IF;
 IF pt IS DISTINCT FROM q.preference_tag THEN RAISE EXCEPTION 'Current preference tag required' USING ERRCODE='23514'; END IF;
 modes:=dreamecho_commerce.performance_account_active_modes(q.tenant_id,q.principal_id,q.region,q.allow_development_fixture_benefits);
 SELECT coalesce(array_agg(m->>'key'),ARRAY[]::text[]) INTO modes FROM jsonb_array_elements(actual_policy->'modes') m
 WHERE m->'enabled'='true'::jsonb AND m->>'key'=ANY(modes);
 IF jsonb_array_length(offer->'requiredModeKeys')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(offer->'requiredModeKeys') x WHERE x=ANY(modes)) THEN RAISE EXCEPTION 'Current actual offer mode eligibility required' USING ERRCODE='23514'; END IF;
 IF jsonb_typeof(terms->'entitlement'->'requiredModeKeys') IS DISTINCT FROM 'array'
 OR jsonb_array_length(terms->'entitlement'->'requiredModeKeys')>2
 OR terms->'entitlement'->'requiredModeKeys' IS DISTINCT FROM pri->'approval'->'requiredModeKeys'
 OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(terms->'entitlement'->'requiredModeKeys') x WHERE NOT(x=ANY(modes)))
 OR (jsonb_array_length(offer->'requiredModeKeys')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(terms->'entitlement'->'requiredModeKeys') x WHERE offer->'requiredModeKeys' ? x))
 OR (terms->'task'->'selection'->'modeKey'<>'null'::jsonb AND NOT(terms->'entitlement'->'requiredModeKeys' ? (terms->'task'->'selection'->>'modeKey'))) THEN
  RAISE EXCEPTION 'Public/private mode witness must be currently enabled and granted' USING ERRCODE='23514';
 END IF;
 IF terms->'task'->'selection'->'modeKey'<>'null'::jsonb AND (NOT((terms->'task'->'selection'->>'modeKey')=ANY(modes)) OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(actual_policy->'modes') m WHERE m->>'key'=terms->'task'->'selection'->>'modeKey' AND m->'enabled'='true'::jsonb AND m->'textOfferKeys' ? (terms->'task'->'selection'->>'offerKey'))) THEN RAISE EXCEPTION 'Current explicit chat mode offer required' USING ERRCODE='23514'; END IF;
 SELECT generation INTO authority_generation FROM dreamecho_operations.authority_continuity WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region ORDER BY generation DESC LIMIT 1;
 IF (pri->'approval'->>'authorityGeneration')::bigint IS DISTINCT FROM authority_generation THEN RAISE EXCEPTION 'Original quote authority generation required' USING ERRCODE='23514'; END IF;
 FOREACH deadline IN ARRAY ARRAY[pri->'approval'->>'admissionValidUntil',pri->'plan'->>'validUntil',terms->'entitlement'->>'validUntil'] LOOP
  IF deadline IS NOT NULL AND q.expires_at_ns>dreamecho_commerce.performance_account_timestamp_ns(deadline) THEN RAISE EXCEPTION 'Quote cannot outlive admitted rights' USING ERRCODE='23514'; END IF;
 END LOOP;
 IF terms->'price'->>'creditUnit' IS DISTINCT FROM 'dreamecho_credit' OR terms->'price'->>'displayUnit' IS DISTINCT FROM 'diamond' OR terms->'price'->>'creditUnitsPerDisplayUnit' IS DISTINCT FROM '1'
 OR ((offer->>'fixedDiamondUnits')::numeric=0 AND (terms->'price'->>'chargeKind' IS DISTINCT FROM 'retail_zero' OR terms->'price'->>'chargeUnits' IS DISTINCT FROM '0'))
 OR ((offer->>'fixedDiamondUnits')::numeric>0 AND ((terms->'price'->>'chargeKind' IN ('diamonds','free_allowance')) IS NOT TRUE OR (terms->'price'->>'chargeKind'='diamonds' AND terms->'price'->>'chargeUnits' IS DISTINCT FROM offer->>'fixedDiamondUnits') OR (terms->'price'->>'chargeKind'='free_allowance' AND terms->'price'->>'chargeUnits' IS DISTINCT FROM '0'))) THEN
  RAISE EXCEPTION 'Exact CREDIT retail terms required' USING ERRCODE='23514';
 END IF;
 PERFORM dreamecho_commerce.check_performance_quote_quota(q,actual_policy,offer);
 RETURN NEW;
END $$;
RESET ROLE;

-- Source: work/full-code-wave/media-generation/package-02/0070_procurement_quote_binding.sql
-- Parent full terms are hashed before this execution-plan reference is frozen.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_operations.capability_execution_quotes ADD COLUMN creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id();
CREATE OR REPLACE FUNCTION dreamecho_operations.guard_capability_quote()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;p jsonb;m jsonb;b dreamecho_operations.image_video_execution_backends%ROWTYPE;ab dreamecho_operations.author_capability_backends%ROWTYPE;idx integer:=0;
BEGIN
 SELECT * INTO STRICT q FROM dreamecho_commerce.performance_retail_quotes WHERE(tenant_id,principal_id,region,quote_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id)FOR SHARE;
 p:=NEW.plan_json::jsonb;
 IF p->>'schemaVersion'IS DISTINCT FROM'2' OR(p->>'quoteId',p->>'ownerScopeHash',p->>'requiredRole',p->>'policyHash',p->>'inputHash',p->>'capability',p->>'userChargeUnits')IS DISTINCT FROM(q.quote_id::text,q.owner_scope_hash::text,q.required_role,q.source_policy_hash::text,q.terms_json::jsonb->'task'->>'inputHash',q.terms_json::jsonb->'task'->'selection'->>'capability',q.terms_json::jsonb->'price'->>'chargeUnits')
 OR p->>'quoteContentHash'IS DISTINCT FROM q.terms_hash::text
 OR q.terms_json::jsonb->>'schemaVersion'IS DISTINCT FROM'2'
 OR q.terms_json::jsonb->'procurement'IS DISTINCT FROM((p-ARRAY['quoteId','quoteContentHash','userChargeUnits'])||jsonb_build_object('kind','capability_execution'))
 OR NEW.frozen_json::jsonb->'Plan'IS DISTINCT FROM p OR NEW.frozen_json::jsonb->>'PlanHash'IS DISTINCT FROM NEW.plan_hash::text
 OR(p->'pool'->>'noAdditionalUserCharge')::boolean IS DISTINCT FROM true
 THEN RAISE EXCEPTION 'Actual quote and frozen procurement binding required' USING ERRCODE='23514';END IF;
 FOR m IN SELECT value FROM jsonb_array_elements(p->'models')LOOP
  IF p->>'capability'IN('ugc_text','ugc_tags')THEN
   SELECT * INTO STRICT ab FROM dreamecho_operations.author_capability_backends WHERE(tenant_id,region,capability,deployment_id,deployment_revision)=(NEW.tenant_id,NEW.region,p->>'capability',m->>'deploymentId',(m->>'deploymentRevision')::bigint)FOR SHARE;
   IF NOT ab.active OR NOT ab.is_current OR ab.valid_until<=clock_timestamp()OR ab.backend_json::jsonb->'model'IS DISTINCT FROM m OR NEW.frozen_json::jsonb->'Backends'->idx IS DISTINCT FROM ab.backend_json::jsonb THEN RAISE EXCEPTION 'Exact current frozen AUTHOR backend required' USING ERRCODE='23514';END IF;
  ELSE
  SELECT * INTO STRICT b FROM dreamecho_operations.image_video_execution_backends WHERE(tenant_id,region,deployment_id,revision)=(NEW.tenant_id,NEW.region,m->>'deploymentId',(m->>'deploymentRevision')::bigint)FOR SHARE;
  IF NOT b.active OR NOT b.is_current OR b.valid_until<=clock_timestamp()OR b.backend_json::jsonb->'Model'IS DISTINCT FROM m OR NEW.frozen_json::jsonb->'Backends'->idx IS DISTINCT FROM b.backend_json::jsonb OR b.capability IS DISTINCT FROM p->>'capability'THEN RAISE EXCEPTION 'Exact current frozen backend registration required' USING ERRCODE='23514';END IF;
  END IF;
  idx:=idx+1;
 END LOOP;
 IF idx NOT BETWEEN 1 AND 3 OR idx<>jsonb_array_length(NEW.frozen_json::jsonb->'Backends')THEN RAISE EXCEPTION 'Complete frozen backend list required' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;

CREATE FUNCTION dreamecho_commerce.close_capability_procurement_quote()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE p jsonb:=NEW.terms_json::jsonb->'procurement';f dreamecho_operations.capability_execution_quotes%ROWTYPE;
BEGIN
 IF p IS NULL OR p->>'kind'<>'capability_execution'THEN RETURN NULL;END IF;
 SELECT * INTO STRICT f FROM dreamecho_operations.capability_execution_quotes WHERE(tenant_id,principal_id,region,quote_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id);
 IF f.creation_xid<>pg_current_xact_id()OR f.plan_json::jsonb->>'quoteId'IS DISTINCT FROM NEW.quote_id::text OR f.plan_json::jsonb->>'quoteContentHash'IS DISTINCT FROM NEW.terms_hash::text OR p IS DISTINCT FROM((f.plan_json::jsonb-ARRAY['quoteId','quoteContentHash','userChargeUnits'])||jsonb_build_object('kind','capability_execution'))THEN RAISE EXCEPTION 'Full parent terms and exact frozen procurement must commit in one UOW' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER capability_procurement_quote_closed AFTER INSERT ON dreamecho_commerce.performance_retail_quotes DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_capability_procurement_quote();
REVOKE ALL ON FUNCTION dreamecho_commerce.close_capability_procurement_quote()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-03/0070_author_capability_production.sql
-- Append after package02. Explicit production service descriptor; the original
-- fixture lane retains its identity and never becomes an inference backend.
SET ROLE dreamecho_migration_owner;
DO $kind_check$DECLARE c record;n integer:=0;BEGIN
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_operations.author_execution_services'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%execution_kind%'LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.author_execution_services DROP CONSTRAINT %I',c.conname);n:=n+1;
 END LOOP;
 IF n<>1 THEN RAISE EXCEPTION 'Expected original synthetic service kind check';END IF;
END $kind_check$;
ALTER TABLE dreamecho_operations.author_execution_services ADD CONSTRAINT author_service_exact_kind CHECK(execution_kind='synthetic_fixture'OR(execution_kind='production'AND handler_key='author_capability_projection_v2'AND handler_version=dreamecho_commerce.performance_account_raw_hash('dreamecho.author.capability.projection-only.v2')AND recipe_version=dreamecho_commerce.performance_account_raw_hash('dreamecho.author.capability.complete-authorized-context.v2')));
DO $configuration_check$DECLARE c record;n integer:=0;BEGIN
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_operations.author_execution_services'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%dreamecho.author.execution.local_configuration.v1%'LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.author_execution_services DROP CONSTRAINT %I',c.conname);n:=n+1;
 END LOOP;IF n<>1 THEN RAISE EXCEPTION 'Expected original closed local configuration check';END IF;
END $configuration_check$;
ALTER TABLE dreamecho_operations.author_execution_services ADD CONSTRAINT author_service_exact_configuration CHECK(configuration_json::jsonb->>'schemaVersion'='1'
 AND((execution_kind='synthetic_fixture'AND configuration_json::jsonb->>'kind'='dreamecho.author.execution.local_configuration.v1')OR(execution_kind='production'AND configuration_json::jsonb->>'kind'='dreamecho.author.capability.projection_configuration.v2'))
 AND jsonb_typeof(configuration_json::jsonb->'sourcePolicy')='object'AND jsonb_typeof(configuration_json::jsonb->'handler')='object'AND jsonb_typeof(configuration_json::jsonb->'offers')='array'
 AND configuration_json::jsonb-ARRAY['schemaVersion','kind','sourcePolicy','handler','offers']='{}'::jsonb);
CREATE FUNCTION dreamecho_operations.guard_author_capability_service_registration()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE cfg jsonb:=NEW.configuration_json::jsonb;entry jsonb;m jsonb;b dreamecho_operations.author_capability_backends%ROWTYPE;d dreamecho_operations.performance_provider_deployments%ROWTYPE;t text:=nullif(current_setting('dreamecho.tenant_id',true),'');
BEGIN
 IF NEW.execution_kind<>'production'THEN RETURN NEW;END IF;
 IF cfg->>'kind'IS DISTINCT FROM'dreamecho.author.capability.projection_configuration.v2'OR cfg->'handler'IS DISTINCT FROM jsonb_build_object('handlerKey',NEW.handler_key,'handlerVersion',NEW.handler_version,'recipeVersion',NEW.recipe_version)OR jsonb_typeof(cfg->'offers')IS DISTINCT FROM'array'OR jsonb_array_length(cfg->'offers')=0 THEN RAISE EXCEPTION 'Complete projection-only production configuration required' USING ERRCODE='23514';END IF;
 FOR entry IN SELECT value FROM jsonb_array_elements(cfg->'offers')LOOP
  FOR m IN SELECT value FROM jsonb_array_elements(entry->'models')LOOP
   SELECT * INTO STRICT b FROM dreamecho_operations.author_capability_backends WHERE(tenant_id,region,capability,logical_model_key,provider_profile_key,provider_model_key)=(t,NEW.region,entry->'offer'->>'capability',m->>'key',m->>'providerProfileKey',m->>'providerModelKey')AND active AND is_current AND valid_until>clock_timestamp()FOR SHARE;
   SELECT * INTO STRICT d FROM dreamecho_operations.performance_provider_deployments WHERE(tenant_id,region,deployment_id,revision)=(b.tenant_id,b.region,b.deployment_id,b.deployment_revision)AND active AND is_current FOR SHARE;
   IF d.execution_login<>NEW.execution_login OR(d.registry_json::jsonb->>'workerId',d.registry_json::jsonb->>'writerId',d.registry_json::jsonb->>'authorityIdentityHash')IS DISTINCT FROM(NEW.worker_id::text,NEW.writer_id::text,NEW.authority_identity_hash::text)THEN RAISE EXCEPTION 'Actual matching registered production worker required' USING ERRCODE='42501';END IF;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_deployments a WHERE(a.tenant_id,a.region,a.deployment_id,a.deployment_revision,a.provider_identity,a.supplier_currency,a.supplier_upper_bound_minor)=(d.tenant_id,d.region,d.deployment_id,d.revision,b.provider_identity,b.backend_json::jsonb->'model'->>'supplierCurrency',(b.backend_json::jsonb->'model'->>'upperBoundMinor')::bigint))THEN RAISE EXCEPTION 'Actual first-call Runtime binding and frozen supplier cost required' USING ERRCODE='23514';END IF;
  END LOOP;
 END LOOP;RETURN NEW;
END $$;
CREATE TRIGGER author_capability_service_registration BEFORE INSERT OR UPDATE ON dreamecho_operations.author_execution_services FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_service_registration();

CREATE FUNCTION dreamecho_operations.guard_author_capability_first_dispatch()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;q dreamecho_commerce.performance_retail_quotes%ROWTYPE;f dreamecho_operations.capability_execution_quotes%ROWTYPE;a dreamecho_operations.performance_route_attempts%ROWTYPE;p jsonb;m jsonb;production boolean;
BEGIN
 SELECT * INTO STRICT ad FROM dreamecho_commerce.performance_admissions WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 SELECT * INTO STRICT q FROM dreamecho_commerce.performance_retail_quotes WHERE(tenant_id,principal_id,region,quote_id)=(ad.tenant_id,ad.principal_id,ad.region,ad.quote_id);
 SELECT s.execution_kind='production'INTO STRICT production FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_operations.author_execution_services s ON(s.region,s.service_key,s.service_version)=(j.region,j.service_key,j.service_version)WHERE(j.tenant_id,j.principal_id,j.region,j.operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 IF q.terms_json::jsonb->'procurement'->>'kind'IS DISTINCT FROM'capability_execution'THEN
  IF production THEN RAISE EXCEPTION 'Production AUTHOR requires actual frozen parent procurement' USING ERRCODE='23514';END IF;RETURN NULL;
 END IF;
 SELECT * INTO STRICT f FROM dreamecho_operations.capability_execution_quotes WHERE(tenant_id,principal_id,region,quote_id)=(q.tenant_id,q.principal_id,q.region,q.quote_id)FOR SHARE;p:=f.plan_json::jsonb;m:=p->'models'->0;
 SELECT * INTO STRICT a FROM dreamecho_operations.performance_route_attempts WHERE(tenant_id,principal_id,region,operation_id,attempt_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,NEW.attempt_id);
 IF NOT production OR p->>'quoteContentHash'IS DISTINCT FROM q.terms_hash::text OR(p->>'requiredRole',p->>'capability',p->>'ownerScopeHash',p->>'inputHash')IS DISTINCT FROM('AUTHOR',ad.admission_json::jsonb->'binding'->'task'->'selection'->>'capability',ad.owner_scope_hash::text,ad.input_hash::text)
 OR(a.deployment_id::text,a.deployment_revision,NEW.authorization_json::jsonb->>'providerIdentity',NEW.supplier_currency,NEW.supplier_upper_bound_minor)IS DISTINCT FROM(m->>'deploymentId',(m->>'deploymentRevision')::bigint,m->>'providerIdentity',m->>'supplierCurrency',(m->>'upperBoundMinor')::bigint)
 OR NEW.expires_at>least((p->>'validUntil')::timestamptz,(p->>'deadlineAt')::timestamptz,(m->>'validUntil')::timestamptz)
 OR a.attempt_number<>1 OR a.budget_kind<>'normal'OR a.probe_id IS NOT NULL OR NEW.authorized_at>=least((p->>'validUntil')::timestamptz,(p->>'deadlineAt')::timestamptz,(m->>'validUntil')::timestamptz)
 OR NEW.supplier_upper_bound_minor>(p->'pool'->>'upperBoundMinor')::bigint OR NEW.supplier_upper_bound_minor>(p->'pool'->>'maxUnknownLiabilityMinor')::bigint
 THEN RAISE EXCEPTION 'Real initial normal call must consume the same frozen primary procurement pool' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER author_capability_first_dispatch AFTER INSERT ON dreamecho_operations.author_runtime_dispatches FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_first_dispatch();

-- Production projection never authorizes the synthetic local lane. Even a
-- route-only uncertain COMMIT cannot transfer its claim or mint a new route.
CREATE FUNCTION dreamecho_operations.guard_author_capability_no_local()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_operations.author_execution_services s USING(region,service_key,service_version)WHERE(j.tenant_id,j.principal_id,j.region,j.operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)AND s.execution_kind='production')THEN
  IF TG_TABLE_NAME='author_execution_events'THEN RAISE EXCEPTION 'Production AUTHOR requires actual Runtime consumption' USING ERRCODE='23514';END IF;
  IF EXISTS(SELECT 1 FROM dreamecho_operations.performance_route_attempts a WHERE(a.tenant_id,a.principal_id,a.region,a.operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id))THEN
   IF TG_TABLE_NAME='author_execution_tasks'THEN IF(NEW.claim_id,NEW.runner_id,NEW.lease_epoch,NEW.local_authorization_hash)IS DISTINCT FROM(OLD.claim_id,OLD.runner_id,OLD.lease_epoch,OLD.local_authorization_hash)THEN RAISE EXCEPTION 'Original routing consume cannot be reclaimed' USING ERRCODE='23514';END IF;END IF;
   IF TG_TABLE_NAME='author_execution_exclusions'THEN IF NEW.exclusion_kind<>'TERMINAL_NEGATIVE'THEN RAISE EXCEPTION 'Only actual undispatched terminal closure may retire routing original' USING ERRCODE='23514';END IF;END IF;
  END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER author_capability_no_local BEFORE INSERT ON dreamecho_operations.author_execution_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_no_local();
CREATE TRIGGER author_capability_route_fence BEFORE UPDATE ON dreamecho_operations.author_execution_tasks FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_no_local();
CREATE TRIGGER author_capability_route_exclusion BEFORE INSERT ON dreamecho_operations.author_execution_exclusions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_no_local();
CREATE POLICY author_capability_zero_send_capacity ON dreamecho_operations.author_execution_exclusions FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND dreamecho_operations.author_execution_login_safe(session_user,false));
CREATE OR REPLACE FUNCTION dreamecho_operations.player_text_physical_in_flight(t text,r text,h text)RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN NULL ELSE
 (SELECT count(*)FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)WHERE a.tenant_id=t AND a.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions z WHERE(z.tenant_id,z.principal_id,z.region,z.operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id)AND z.exclusion_kind='TERMINAL_NEGATIVE'AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches ad WHERE(ad.tenant_id,ad.principal_id,ad.region,ad.operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id))) AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches ad JOIN dreamecho_operations.author_runtime_observations ao USING(tenant_id,principal_id,region,operation_id)WHERE ad.provider_call_id=a.provider_call_id AND ao.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=a.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id,e.attempt_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id,a.attempt_id)AND e.trusted_terminal))
 +(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings b WHERE b.tenant_id=t AND b.region=r AND b.physical_binding_hash=h)
 +(SELECT count(*)FROM dreamecho_operations.player_media_dispatches m WHERE m.tenant_id=t AND m.region=r AND m.physical_binding_hash=h AND m.resolved_at IS NULL)
 +(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches d WHERE d.tenant_id=t AND d.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_observations ao WHERE ao.provider_call_id=d.provider_call_id AND ao.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=d.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o WHERE(o.tenant_id,o.principal_id,o.region,o.provider_call_id)=(d.tenant_id,d.principal_id,d.region,d.provider_call_id)AND(o.outcome IN('proposed','excluded')OR(d.action='poll'AND o.outcome='pending')))AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=d.provider_call_id AND po.outcome='proposed'))END;
$$;
RESET ROLE;


-- Source: work/full-code-wave/media-generation/package-03/0070_author_capability_initial_routing.sql
-- Exact SQL41 function with one narrow production first-route predicate. No old migration edited.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.author_capability_initial_route_allowed(ad dreamecho_commerce.performance_admissions,f jsonb)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE p jsonb;m jsonb;candidate jsonb;i integer:=0;
BEGIN
 SELECT q.plan_json::jsonb INTO p FROM dreamecho_operations.capability_execution_quotes q JOIN dreamecho_operations.author_execution_tasks j USING(tenant_id,principal_id,region)JOIN dreamecho_operations.author_execution_services s USING(region,service_key,service_version)
 WHERE(q.tenant_id,q.principal_id,q.region,q.quote_id)=(ad.tenant_id,ad.principal_id,ad.region,ad.quote_id)AND j.operation_id=ad.operation_id AND s.execution_kind='production'AND q.plan_json::jsonb->>'quoteContentHash'=ad.quote_hash::text;
 IF p IS NULL OR p->>'requiredRole'<>'AUTHOR'OR p->>'inputHash'<>ad.input_hash::text OR p->>'ownerScopeHash'<>ad.owner_scope_hash::text OR p->>'capability'IS DISTINCT FROM f->>'capability'OR p->'circuitPolicy'IS DISTINCT FROM f->'route'OR p->>'policyHash'IS DISTINCT FROM f->'sourcePolicy'->>'contentHash'THEN RETURN false;END IF;
 FOR m IN SELECT value FROM jsonb_array_elements(p->'models')LOOP
  candidate:=f->'orderedModels'->i;i:=i+1;
  IF candidate IS NULL OR(candidate->'model'->>'key',candidate->'deployment'->'deployment'->'reference'->>'deploymentId',candidate->'deployment'->'deployment'->'reference'->>'revision',candidate->'deployment'->'deployment'->>'physicalBindingHash',candidate->'deployment'->'deployment'->'reference'->>'configurationHash')IS DISTINCT FROM(m->>'logicalModelKey',m->>'deploymentId',m->>'deploymentRevision',m->>'physicalBindingHash',m->>'configurationHash')THEN RETURN false;END IF;
 END LOOP;RETURN i BETWEEN 1 AND 3;
END $$;
-- Invoker-side initial-route guards need this read-only predicate.
REVOKE ALL ON FUNCTION dreamecho_operations.author_capability_initial_route_allowed(dreamecho_commerce.performance_admissions,jsonb) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.author_capability_initial_route_allowed(dreamecho_commerce.performance_admissions,jsonb) TO dreamecho_core;

CREATE OR REPLACE FUNCTION dreamecho_operations.routing_admit_attempt(raw_request text)
RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE req jsonb;f jsonb;s jsonb;a jsonb;aw jsonb;q jsonb;fp text;old text;ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;
 policy jsonb;offer jsonb;route jsonb;candidate jsonb;chosen jsonb;model jsonb;dep jsonb;reg dreamecho_operations.performance_provider_deployments%ROWTYPE;health dreamecho_operations.performance_circuit_controls%ROWTYPE;
 prior dreamecho_operations.performance_route_attempts%ROWTYPE;known jsonb;attempt_no integer;normal_used integer;extra_used integer;binding jsonb;body jsonb;original jsonb;content_hash text;selected_id text;clock_text text;now_ns numeric;deadline_ns numeric;started_ns numeric;retry_ns numeric;timeout_ms bigint;budget jsonb;probe_id text;probe_json jsonb;h jsonb;source_ref jsonb;current_identity dreamecho_operations.authority_continuity%ROWTYPE;position bigint;seen_ids text[]:=ARRAY[]::text[];expected_model text;clock_at timestamptz;
BEGIN
 PERFORM dreamecho_operations.routing_canonical_json(raw_request,294912);req:=raw_request::jsonb;s:=req->'scope';a:=req->'anchor';f:=req->'frozenSelection';aw:=req->'expectedAuthority';
 IF dreamecho_commerce.performance_account_closed(req,ARRAY['schemaVersion','scope','anchor','commandIdempotencyKey','frozenSelection','expectedAuthority','logicalStepId','attemptId','dispatchId','providerCallId','consumptionOperationId','providerIdempotencyKey','budgetKind','healthLocks','priorAttempt','priorExecutionEvidence'])IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(s,ARRAY['tenantId','principalId','region'])IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(a,ARRAY['kind','ownerScopeHash','operationId','admissionContentHash','admissionRequestFingerprint','inputSource'])IS NOT TRUE OR a->>'kind'IS DISTINCT FROM'author_performance_operation'OR req->>'schemaVersion'IS DISTINCT FROM'1'
 OR a->>'ownerScopeHash'IS DISTINCT FROM dreamecho_commerce.performance_owner_scope_hash(s->>'tenantId',s->>'principalId',s->>'region')THEN RAISE EXCEPTION 'Exact closed AUTHOR routing request required' USING ERRCODE='23514';END IF;
 IF jsonb_typeof(req->'schemaVersion')IS DISTINCT FROM'string'OR NOT dreamecho_operations.routing_id(req->'logicalStepId','step')OR NOT dreamecho_operations.routing_id(req->'attemptId','routeattempt')OR NOT dreamecho_operations.routing_id(req->'dispatchId','dispatch')OR NOT dreamecho_operations.routing_id(req->'providerCallId','providercall')OR NOT dreamecho_operations.routing_id(req->'consumptionOperationId','operation')OR NOT dreamecho_operations.routing_command_key(req->'commandIdempotencyKey')OR NOT dreamecho_operations.routing_command_key(req->'providerIdempotencyKey')THEN RAISE EXCEPTION 'Typed distinct routing IDs and command keys required' USING ERRCODE='23514';END IF;
 fp:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_attempt.admit.v1','request',req-'commandIdempotencyKey')));
 q:=jsonb_build_object('schemaVersion','1','ownerScopeHash',a->'ownerScopeHash','operationId',a->'operationId','commandIdempotencyKey',req->'commandIdempotencyKey','attemptId',req->'attemptId','requestFingerprint',fp);
 old:=dreamecho_operations.routing_attempt_original(s->>'tenantId',s->>'principalId',s->>'region',q);IF old IS NOT NULL THEN RETURN old;END IF;
 -- Original is checked again after the real operation barrier, before health.
 PERFORM dreamecho_operations.routing_require_worker(s->>'tenantId',s->>'principalId',s->>'region',a->>'operationId',aw);
 PERFORM dreamecho_commerce.lock_performance_operation_funding(s->>'tenantId',s->>'principalId',s->>'region',a->>'operationId');
 old:=dreamecho_operations.routing_attempt_original(s->>'tenantId',s->>'principalId',s->>'region',q);IF old IS NOT NULL THEN RETURN old;END IF;
 PERFORM dreamecho_operations.routing_lock_request(req);
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=s->>'tenantId'AND principal_id=s->>'principalId'AND region=s->>'region'AND operation_id=a->>'operationId';
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND operation_id=ad.operation_id;
 IF ad.content_hash IS DISTINCT FROM a->>'admissionContentHash'OR ad.request_fingerprint IS DISTINCT FROM a->>'admissionRequestFingerprint'
 OR a->'inputSource'IS DISTINCT FROM jsonb_build_object('ownerScopeHash',ad.owner_scope_hash,'sourceId',ad.input_source_id,'sourceRevision',ad.input_source_revision,'contentHash',ad.input_hash)
 OR c.business_outcome IS DISTINCT FROM'OPEN'OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL THEN RAISE EXCEPTION 'Exact actual unprepared accepted operation required' USING ERRCODE='23514';END IF;
 IF dreamecho_commerce.performance_account_closed(f,ARRAY['schemaVersion','sourcePolicy','capability','offerKey','modeKey','route','orderedModels','configurationHash','originalStartedAt','originalDeadlineAt','inputHash','contextHash','contextCanonicalBytes','manifestHash','governedExtraGrantHash'])IS NOT TRUE
 OR f->>'schemaVersion'IS DISTINCT FROM'1'OR f->'modeKey'IS DISTINCT FROM'null'::jsonb OR f->>'capability'NOT IN('ugc_text','ugc_tags')OR f->>'inputHash'IS DISTINCT FROM ad.input_hash
 OR f->>'originalStartedAt'IS DISTINCT FROM ad.accepted_at_text OR f->>'originalDeadlineAt'IS DISTINCT FROM c.deadline_text
 OR f->>'capability'IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'->'selection'->>'capability'OR f->>'offerKey'IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'->'selection'->>'offerKey'
 OR jsonb_typeof(f->'contextCanonicalBytes')IS DISTINCT FROM'number'OR(f->>'contextCanonicalBytes')::integer NOT BETWEEN 1 AND 1048576
 OR octet_length(dreamecho_operations.routing_jcs_value(f))>262144 THEN RAISE EXCEPTION 'Actual closed frozen selection and complete context budget required' USING ERRCODE='23514';END IF;
 IF jsonb_typeof(f->'schemaVersion')IS DISTINCT FROM'string'OR NOT dreamecho_operations.routing_digest(f->'contextHash')OR NOT dreamecho_operations.routing_digest(f->'configurationHash')OR NOT dreamecho_operations.routing_digest(f->'manifestHash')THEN RAISE EXCEPTION 'Exact typed configuration/context/manifest digests required' USING ERRCODE='23514';END IF;
 SELECT b.definition_json::jsonb INTO policy FROM dreamecho_commerce.performance_retail_quotes rq JOIN dreamecho_operations.performance_policy_revisions v ON v.tenant_id=rq.tenant_id AND v.region=rq.region AND v.policy_id=rq.source_policy_id AND v.revision=rq.source_policy_revision JOIN dreamecho_operations.performance_policy_bodies b ON b.tenant_id=v.tenant_id AND b.region=v.region AND b.content_hash=v.content_hash WHERE rq.tenant_id=ad.tenant_id AND rq.principal_id=ad.principal_id AND rq.region=ad.region AND rq.quote_id=ad.quote_id AND f->'sourcePolicy'=jsonb_build_object('policyId',v.policy_id,'revision',v.revision,'contentHash',v.content_hash);
 IF policy IS NULL THEN RAISE EXCEPTION 'Exact immutable accepted policy reference required' USING ERRCODE='23514';END IF;
 SELECT value INTO offer FROM jsonb_array_elements(policy->'offers')WHERE value->>'key'=f->>'offerKey';SELECT value INTO route FROM jsonb_array_elements(policy->'routes')WHERE value->>'key'=offer->>'routeKey';
 IF route IS DISTINCT FROM f->'route'OR jsonb_typeof(f->'orderedModels')IS DISTINCT FROM'array'OR jsonb_array_length(f->'orderedModels')<>1+jsonb_array_length(route->'backupModelKeys')OR jsonb_array_length(f->'orderedModels')NOT BETWEEN 1 AND 3 OR jsonb_array_length(req->'healthLocks')<>jsonb_array_length(f->'orderedModels')THEN RAISE EXCEPTION 'Exact primary and ordered backups required' USING ERRCODE='23514';END IF;
 SELECT * INTO current_identity FROM dreamecho_operations.authority_continuity WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region ORDER BY generation DESC LIMIT 1;
 -- Validate ALL declared candidates before choosing one. A valid primary must
 -- not hide malformed/foreign/aliased backup metadata after an early EXIT.
 FOR candidate,position IN SELECT value,ordinality FROM jsonb_array_elements(f->'orderedModels')WITH ORDINALITY LOOP
  model:=candidate->'model';dep:=candidate->'deployment'->'deployment';selected_id:=dep->'reference'->>'deploymentId';expected_model:=CASE WHEN position=1 THEN route->>'primaryModelKey'ELSE route->'backupModelKeys'->>((position-2)::integer)END;
  IF dreamecho_commerce.performance_account_closed(candidate,ARRAY['model','deployment'])IS NOT TRUE OR dreamecho_commerce.performance_account_closed(candidate->'deployment',ARRAY['identity','deployment','adapterKey','adapterVersion'])IS NOT TRUE
  OR NOT dreamecho_operations.routing_key(candidate->'deployment'->'adapterKey')OR NOT dreamecho_operations.routing_digest(candidate->'deployment'->'adapterVersion')
  OR model->>'key'IS DISTINCT FROM expected_model OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(policy->'models')v WHERE v=model)OR selected_id=ANY(seen_ids)
  OR candidate->'deployment'->'identity'IS DISTINCT FROM jsonb_build_object('tenantId',ad.tenant_id,'region',ad.region,'capability',f->'capability','deploymentId',selected_id)THEN RAISE EXCEPTION 'Whole exact declared physical model set required' USING ERRCODE='23514';END IF;
  SELECT * INTO reg FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=ad.tenant_id AND region=ad.region AND deployment_id=selected_id AND revision=(dep->'reference'->>'revision')::bigint FOR SHARE;
  IF reg.registry_json::jsonb IS DISTINCT FROM dep OR reg.active IS NOT TRUE OR reg.is_current IS NOT TRUE OR reg.execution_login::text IS DISTINCT FROM session_user::text OR NOT dreamecho_operations.routing_author_provider_allowed(reg.tenant_id,reg.region,reg.deployment_id,reg.revision,candidate->'deployment'->>'adapterKey',candidate->'deployment'->>'adapterVersion')
  OR dep->>'authorityIdentityHash'IS DISTINCT FROM current_identity.proof_hash OR dep->>'providerProfileKey'IS DISTINCT FROM model->>'providerProfileKey'OR dep->>'providerModelKey'IS DISTINCT FROM model->>'providerModelKey'
  OR dep->>'workerId'IS DISTINCT FROM c.worker_id OR dep->>'writerId'IS DISTINCT FROM c.writer_id THEN RAISE EXCEPTION 'Actual whole registered protocol fixture set required' USING ERRCODE='42501';END IF;seen_ids:=array_append(seen_ids,selected_id);
 END LOOP;
 SELECT count(*)FILTER(WHERE budget_kind='normal'),count(*)FILTER(WHERE budget_kind='extra')INTO normal_used,extra_used FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND operation_id=ad.operation_id;
 attempt_no:=normal_used+extra_used+1;
  IF EXISTS(SELECT 1 FROM jsonb_array_elements(f->'orderedModels')m WHERE m->'deployment'->'deployment'->>'deploymentKind'='provider')AND(attempt_no<>1 OR(jsonb_array_length(f->'orderedModels')<>1 AND NOT dreamecho_operations.author_capability_initial_route_allowed(ad,f)))THEN RAISE EXCEPTION 'AUTHOR Runtime has no fallback or probe verifier installed' USING ERRCODE='55000';END IF;
 IF attempt_no>2 OR attempt_no>(route->>'knownFailureMaxAttempts')::integer OR req->>'budgetKind'IS DISTINCT FROM'normal'OR normal_used>=4 OR extra_used>1 THEN RAISE EXCEPTION 'Original bounded attempts; extra has no installed grant verifier in D0' USING ERRCODE='23514';END IF;
 IF attempt_no=1 THEN
  IF req->'priorAttempt'IS DISTINCT FROM'null'::jsonb OR req->'priorExecutionEvidence'IS DISTINCT FROM'null'::jsonb THEN RAISE EXCEPTION 'First attempt has no predecessor' USING ERRCODE='23514';END IF;
 ELSE
  SELECT * INTO prior FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND operation_id=ad.operation_id ORDER BY attempt_number DESC LIMIT 1;
  IF req->'priorAttempt'IS DISTINCT FROM prior.original_json::jsonb OR prior.logical_step_id IS DISTINCT FROM req->>'logicalStepId'OR prior.frozen_selection_json::jsonb IS DISTINCT FROM f
  OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE e.tenant_id=ad.tenant_id AND e.principal_id=ad.principal_id AND e.region=ad.region AND e.operation_id=ad.operation_id AND e.attempt_id=prior.attempt_id AND e.evidence_json::jsonb=req->'priorExecutionEvidence'AND e.execution_knowledge IN('not_sent','rejected_not_executed')AND e.output_state='none')THEN RAISE EXCEPTION 'Exact verified prior no-execution required; no FAILED/UNKNOWN fallback' USING ERRCODE='23514';END IF;
 END IF;
 now_ns:=extract(epoch FROM clock_timestamp())*1000000000;started_ns:=dreamecho_commerce.performance_account_timestamp_ns(f->>'originalStartedAt');deadline_ns:=least(dreamecho_commerce.performance_account_timestamp_ns(f->>'originalDeadlineAt'),started_ns+(route->>'operationDeadlineMs')::numeric*1000000);
 retry_ns:=CASE WHEN attempt_no=1 THEN started_ns ELSE extract(epoch FROM prior.consumed_at)*1000000000+(route->>'retryBackoffMs')::numeric*1000000 END;
 IF now_ns<retry_ns THEN RAISE EXCEPTION 'Persisted retry-not-before has not elapsed' USING ERRCODE='55000';END IF;
 FOR candidate IN SELECT value FROM jsonb_array_elements(f->'orderedModels')LOOP
  model:=candidate->'model';dep:=candidate->'deployment'->'deployment';selected_id:=dep->'reference'->>'deploymentId';
  IF dreamecho_commerce.performance_account_closed(candidate,ARRAY['model','deployment'])IS NOT TRUE OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(policy->'models')v WHERE v=model)
  OR model->>'capability'IS DISTINCT FROM f->>'capability'OR candidate->'deployment'->'identity'IS DISTINCT FROM jsonb_build_object('tenantId',ad.tenant_id,'region',ad.region,'capability',f->'capability','deploymentId',selected_id)
  OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(req->'healthLocks')v WHERE v->'identity'=candidate->'deployment'->'identity')THEN RAISE EXCEPTION 'Actual exact candidate model and health binding required' USING ERRCODE='23514';END IF;
  SELECT * INTO reg FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=ad.tenant_id AND region=ad.region AND deployment_id=selected_id AND revision=(dep->'reference'->>'revision')::bigint FOR SHARE;
  IF reg.registry_json::jsonb IS DISTINCT FROM dep OR reg.active IS NOT TRUE OR reg.is_current IS NOT TRUE OR reg.execution_login::text IS DISTINCT FROM session_user::text OR NOT dreamecho_operations.routing_author_provider_allowed(reg.tenant_id,reg.region,reg.deployment_id,reg.revision,candidate->'deployment'->>'adapterKey',candidate->'deployment'->>'adapterVersion')
  OR dep->>'providerProfileKey'IS DISTINCT FROM model->>'providerProfileKey'OR dep->>'providerModelKey'IS DISTINCT FROM model->>'providerModelKey'
  OR dep->>'workerId'IS DISTINCT FROM c.worker_id OR dep->>'writerId'IS DISTINCT FROM c.writer_id THEN RAISE EXCEPTION 'Installed exact protocol-fixture registry required; D0 has no provider sender' USING ERRCODE='42501';END IF;
  SELECT * INTO health FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=ad.tenant_id AND region=ad.region AND capability=f->>'capability'AND deployment_id=selected_id;
  SELECT value INTO h FROM jsonb_array_elements(req->'healthLocks')WHERE value->'identity'=candidate->'deployment'->'identity';
  IF h->'expectedRevision'IS DISTINCT FROM to_jsonb(health.revision)OR h->'expectedCircuitGeneration'IS DISTINCT FROM to_jsonb(health.circuit_generation)THEN RAISE EXCEPTION 'Current health CAS required' USING ERRCODE='40001';END IF;
  IF attempt_no>1 AND(selected_id=prior.deployment_id OR model->>'key'=prior.selected_model_key)THEN CONTINUE;END IF;
  IF reg.deployment_kind='provider'AND health.state<>'closed'THEN CONTINUE;END IF;
  timeout_ms:=(model->>'requestTimeoutMs')::bigint;
  IF now_ns+timeout_ms*1000000>deadline_ns OR model->'enabled'IS DISTINCT FROM'true'::jsonb OR health.state NOT IN('closed','open')OR(health.state='open'AND(clock_timestamp()< (health.incident->>'cooldownUntil')::timestamptz))THEN CONTINUE;END IF;
  IF dreamecho_operations.routing_deployment_in_flight(ad.tenant_id,ad.region,selected_id)>=reg.max_in_flight THEN CONTINUE;END IF;
  chosen:=candidate;EXIT;
 END LOOP;
 IF chosen IS NULL THEN RAISE EXCEPTION 'No known eligible model capacity/probe/deadline; no phantom attempt consumed' USING ERRCODE='55000';END IF;
 clock_text:=to_char(clock_timestamp()AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"');
 budget:=jsonb_build_object('normalLimit',4,'extraLimit',1,'normalUsed',normal_used+1,'extraUsed',extra_used);
 budget:=budget||jsonb_build_object('budgetVersion',dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_budget.v1','anchor',a)||budget)));
 binding:=jsonb_build_object('schemaVersion','1','scope',s,'anchor',a,'commandIdempotencyKey',req->'commandIdempotencyKey','attemptId',req->'attemptId','logicalStepId',req->'logicalStepId','attemptNumber',attempt_no,'attemptFence',attempt_no,'dispatchId',req->'dispatchId','providerCallId',req->'providerCallId','consumptionOperationId',req->'consumptionOperationId','providerIdempotencyKey',req->'providerIdempotencyKey','selectedModelKey',chosen->'model'->'key','selectedDeployment',chosen->'deployment','frozenSelectionHash',dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(f)),'requestFingerprint',fp,'authority',aw,'budgetKind','normal','effectiveDeadlineAt',CASE WHEN deadline_ns=dreamecho_commerce.performance_account_timestamp_ns(f->>'originalDeadlineAt')THEN f->>'originalDeadlineAt'ELSE dreamecho_operations.routing_ns_timestamp(deadline_ns)END,'retryNotBeforeAt',CASE WHEN attempt_no=1 THEN f->>'originalStartedAt'ELSE dreamecho_operations.routing_ns_timestamp(retry_ns)END);
 probe_json:='null'::jsonb;
 IF health.state='open'THEN probe_id:='de_probe_'||substr(req->>'attemptId',17);probe_json:=jsonb_build_object('probeId',probe_id,'healthIdentity',chosen->'deployment'->'identity','circuitGeneration',health.circuit_generation,'probeFence',health.revision+1,'attemptId',req->'attemptId','claimedAt',clock_text,'leaseUntil',dreamecho_operations.routing_ns_timestamp(least(dreamecho_commerce.performance_account_timestamp_ns(binding->>'effectiveDeadlineAt'),dreamecho_commerce.performance_account_timestamp_ns(clock_text)+(route->>'halfOpenLeaseSeconds')::numeric*1000000000)));END IF;
 body:=jsonb_build_object('binding',binding,'budgetAfterConsume',budget,'probeLease',probe_json,'consumedAt',clock_text);content_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_attempt.original.v1','body',body)));original:=jsonb_build_object('body',body,'contentHash',content_hash);
 INSERT INTO dreamecho_operations.performance_route_attempts(tenant_id,principal_id,region,operation_id,attempt_id,logical_step_id,attempt_number,attempt_fence,command_idempotency_key,request_fingerprint,dispatch_id,provider_call_id,consumption_operation_id,provider_idempotency_key,capability,offer_key,selected_model_key,deployment_id,deployment_revision,deployment_authorization_version,circuit_generation,budget_kind,frozen_selection_json,frozen_selection_hash,request_json,original_json,content_hash,retry_not_before_at,effective_deadline_at,probe_id,consumed_at)
 VALUES(ad.tenant_id,ad.principal_id,ad.region,ad.operation_id,req->>'attemptId',req->>'logicalStepId',attempt_no,attempt_no,req->>'commandIdempotencyKey',fp,req->>'dispatchId',req->>'providerCallId',req->>'consumptionOperationId',req->>'providerIdempotencyKey',f->>'capability',f->>'offerKey',chosen->'model'->>'key',reg.deployment_id,reg.revision,reg.authorization_version,health.circuit_generation,'normal',dreamecho_operations.routing_jcs_value(f),binding->>'frozenSelectionHash',raw_request,dreamecho_operations.routing_jcs_value(original),content_hash,(binding->>'retryNotBeforeAt')::timestamptz,(binding->>'effectiveDeadlineAt')::timestamptz,probe_id,clock_text::timestamptz)RETURNING original_json,consumed_at INTO old,clock_at;
 original:=old::jsonb;probe_json:=original->'body'->'probeLease';clock_text:=to_char(clock_at AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"');
 INSERT INTO dreamecho_operations.performance_attempt_consumptions(tenant_id,principal_id,region,operation_id,attempt_id,consumption_operation_id,normal_used_after,extra_used_after,budget_version,consumed_at)VALUES(ad.tenant_id,ad.principal_id,ad.region,ad.operation_id,req->>'attemptId',req->>'consumptionOperationId',normal_used+1,extra_used,budget->>'budgetVersion',clock_text::timestamptz);
 IF probe_id IS NOT NULL THEN INSERT INTO dreamecho_operations.performance_circuit_probe_leases(tenant_id,region,capability,deployment_id,probe_id,principal_id,operation_id,attempt_id,circuit_generation,probe_fence,state,claimed_at,lease_until)VALUES(ad.tenant_id,ad.region,f->>'capability',reg.deployment_id,probe_id,ad.principal_id,ad.operation_id,req->>'attemptId',health.circuit_generation,health.revision+1,'consumed_pending',clock_text::timestamptz,(probe_json->>'leaseUntil')::timestamptz);END IF;
 RETURN dreamecho_operations.routing_jcs_value(original);
END $$;
CREATE FUNCTION dreamecho_operations.guard_author_capability_initial_route()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;f jsonb:=NEW.frozen_selection_json::jsonb;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_operations.author_execution_services s USING(region,service_key,service_version)WHERE(j.tenant_id,j.principal_id,j.region,j.operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)AND s.execution_kind='production')THEN RETURN NEW;END IF;
 SELECT * INTO STRICT ad FROM dreamecho_commerce.performance_admissions WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 IF NOT dreamecho_operations.author_capability_initial_route_allowed(ad,f)OR NEW.attempt_number<>1 OR NEW.budget_kind<>'normal'OR NEW.probe_id IS NOT NULL OR NEW.selected_model_key IS DISTINCT FROM f->'route'->>'primaryModelKey'THEN RAISE EXCEPTION 'Production first route must be the exact frozen normal primary; follow-ons use their separate consume gate' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER author_capability_initial_route BEFORE INSERT ON dreamecho_operations.performance_route_attempts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_capability_initial_route();

RESET ROLE;

