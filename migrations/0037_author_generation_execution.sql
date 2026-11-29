-- Development-only pure local AUTHOR execution. No external dispatch authority
-- is created, and all existing 0036 financial/control identities remain intact.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_operations.author_execution_services (
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 service_key text NOT NULL CHECK(service_key ~ '^[a-z][a-z0-9_]{0,63}$'),
 service_version dreamecho_identity.safe_counter NOT NULL CHECK(service_version>0),
 authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(authorization_version>0),
 execution_login name NOT NULL,discovery_login name NOT NULL,
 worker_id dreamecho_identity.opaque_id NOT NULL CHECK(worker_id ~ '^de_worker_'),
 writer_id dreamecho_identity.opaque_id NOT NULL CHECK(writer_id ~ '^de_writer_'),
 authority_identity_hash dreamecho_identity.digest NOT NULL,
 active boolean NOT NULL,is_current boolean NOT NULL,
 execution_kind text NOT NULL CHECK(execution_kind='synthetic_fixture'),
 handler_key text NOT NULL CHECK(handler_key ~ '^[a-z][a-z0-9_]{0,63}$'),
 handler_version dreamecho_identity.digest NOT NULL,recipe_version dreamecho_identity.digest NOT NULL,
 configuration_hash dreamecho_identity.digest NOT NULL,
 configuration_json text NOT NULL CHECK(octet_length(configuration_json) BETWEEN 2 AND 262144 AND jsonb_typeof(configuration_json::jsonb)='object'),
 capabilities text[] NOT NULL CHECK(cardinality(capabilities) BETWEEN 1 AND 2 AND capabilities <@ ARRAY['ugc_text','ugc_tags']::text[]),
 offer_keys text[] NOT NULL CHECK(cardinality(offer_keys)<=128),
 PRIMARY KEY(region,service_key,service_version),
 CHECK(execution_login<>discovery_login),
 CHECK(configuration_hash=dreamecho_commerce.performance_account_raw_hash(configuration_json)),
 CHECK(configuration_json::jsonb->>'schemaVersion'='1' AND configuration_json::jsonb->>'kind'='dreamecho.author.execution.local_configuration.v1'
 AND jsonb_typeof(configuration_json::jsonb->'sourcePolicy')='object' AND jsonb_typeof(configuration_json::jsonb->'handler')='object' AND jsonb_typeof(configuration_json::jsonb->'offers')='array'
 AND configuration_json::jsonb-ARRAY['schemaVersion','kind','sourcePolicy','handler','offers']='{}'::jsonb)
);
CREATE UNIQUE INDEX author_execution_current_service ON dreamecho_operations.author_execution_services(region,service_key) WHERE is_current;

CREATE TABLE dreamecho_operations.author_execution_tasks (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 task_id dreamecho_identity.opaque_id NOT NULL CHECK(task_id ~ '^de_job_'),operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_perfop_'),
 admission_hash dreamecho_identity.digest NOT NULL,admission_request_fingerprint dreamecho_identity.digest NOT NULL,task_hash dreamecho_identity.digest NOT NULL,
 context_hash dreamecho_identity.digest NOT NULL,context_canonical_bytes integer NOT NULL CHECK(context_canonical_bytes BETWEEN 1 AND 1048576),
 service_key text NOT NULL,service_version dreamecho_identity.safe_counter NOT NULL,
 configuration_hash dreamecho_identity.digest NOT NULL,handler_version dreamecho_identity.digest NOT NULL,recipe_version dreamecho_identity.digest NOT NULL,
 context_recipe_json text NOT NULL CHECK(octet_length(context_recipe_json) BETWEEN 2 AND 16384 AND jsonb_typeof(context_recipe_json::jsonb)='object'),
 configuration_json text NOT NULL CHECK(octet_length(configuration_json) BETWEEN 2 AND 262144 AND jsonb_typeof(configuration_json::jsonb)='object'),
 worker_id dreamecho_identity.opaque_id NOT NULL,assignment_id dreamecho_identity.opaque_id NOT NULL,writer_id dreamecho_identity.opaque_id NOT NULL,
 assigned_service_login name NOT NULL,writer_evidence_hash dreamecho_identity.digest NOT NULL,
 authority_generation dreamecho_identity.safe_counter NOT NULL CHECK(authority_generation>0),authority_identity_hash dreamecho_identity.digest NOT NULL,
 state text NOT NULL CHECK(state IN('PENDING','LEASED','RECONCILING','DONE')),
 task_version dreamecho_identity.safe_counter NOT NULL CHECK(task_version>0),
 runner_id dreamecho_identity.opaque_id,claim_id dreamecho_identity.opaque_id,
 lease_epoch dreamecho_identity.safe_counter NOT NULL,lease_service_authorization_version dreamecho_identity.safe_counter NOT NULL,
 lease_until timestamptz,available_at timestamptz NOT NULL,deadline_at timestamptz NOT NULL,
 local_authorization_hash dreamecho_identity.digest,local_completion_hash dreamecho_identity.digest,terminal_hash dreamecho_identity.digest,
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,task_id),UNIQUE(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_admissions,
 FOREIGN KEY(region,service_key,service_version) REFERENCES dreamecho_operations.author_execution_services,
 CHECK(deadline_at>available_at),
 CHECK((lease_epoch=0 AND runner_id IS NULL AND claim_id IS NULL AND lease_until IS NULL AND lease_service_authorization_version=0) OR
       (lease_epoch>0 AND runner_id ~ '^de_worker_' AND claim_id ~ '^de_claim_' AND lease_until IS NOT NULL AND lease_service_authorization_version>0)),
 CHECK(lease_until IS NULL OR lease_until<=deadline_at),
 CHECK(configuration_hash=dreamecho_commerce.performance_account_raw_hash(configuration_json)),
 CHECK(context_recipe_json::jsonb-ARRAY['schemaVersion','capability','offerKey','locale','parameters','projectionKind','recipeKey','recipeVersion','handlerVersion','configurationHash']='{}'::jsonb),
 CHECK((state='DONE')=(terminal_hash IS NOT NULL)),
 CHECK((local_authorization_hash IS NULL)=(local_completion_hash IS NULL))
);
CREATE INDEX author_execution_due ON dreamecho_operations.author_execution_tasks(region,service_key,service_version,available_at,task_id)
 WHERE state IN('PENDING','LEASED');

CREATE TABLE dreamecho_operations.author_execution_events (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 task_id dreamecho_identity.opaque_id NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,event_id dreamecho_identity.opaque_id NOT NULL,
 event_kind text NOT NULL CHECK(event_kind IN('LOCAL_AUTHORIZED','LOCAL_COMPLETED')),
 binding_hash dreamecho_identity.digest NOT NULL,context_hash dreamecho_identity.digest NOT NULL,
 context_canonical_bytes integer NOT NULL CHECK(context_canonical_bytes BETWEEN 1 AND 1048576),
 claim_id dreamecho_identity.opaque_id NOT NULL,lease_epoch dreamecho_identity.safe_counter NOT NULL,
 result_hash dreamecho_identity.digest,terminal_hash dreamecho_identity.digest,
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,event_id),UNIQUE(tenant_id,principal_id,region,task_id,event_kind),
 FOREIGN KEY(tenant_id,principal_id,region,task_id) REFERENCES dreamecho_operations.author_execution_tasks,
 CHECK((event_kind='LOCAL_AUTHORIZED' AND result_hash IS NULL AND terminal_hash IS NULL) OR(event_kind='LOCAL_COMPLETED' AND result_hash IS NOT NULL AND terminal_hash IS NOT NULL))
);
CREATE TABLE dreamecho_operations.author_execution_exclusions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 task_id dreamecho_identity.opaque_id NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,exclusion_id dreamecho_identity.opaque_id NOT NULL,
 exclusion_kind text NOT NULL CHECK(exclusion_kind IN('CLAIM_HANDOFF','TERMINAL_NEGATIVE')),
 reason text NOT NULL CHECK(reason IN('lease_expired','user_cancelled','failed_before_dispatch','source_unavailable','budget_exhausted')),
 next_claim_id dreamecho_identity.opaque_id,next_runner_id dreamecho_identity.opaque_id,next_lease_epoch dreamecho_identity.safe_counter,
 task_version dreamecho_identity.safe_counter NOT NULL,lease_epoch dreamecho_identity.safe_counter NOT NULL,
 evidence_json text NOT NULL CHECK(octet_length(evidence_json) BETWEEN 2 AND 16384 AND jsonb_typeof(evidence_json::jsonb)='object'),
 evidence_hash dreamecho_identity.digest NOT NULL,occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,exclusion_id),
 FOREIGN KEY(tenant_id,principal_id,region,task_id) REFERENCES dreamecho_operations.author_execution_tasks,
 CHECK(evidence_hash=dreamecho_commerce.performance_account_raw_hash(evidence_json)),
 CHECK((exclusion_kind='CLAIM_HANDOFF' AND reason='lease_expired' AND next_claim_id IS NOT NULL AND next_runner_id IS NOT NULL AND next_lease_epoch=lease_epoch+1)OR(exclusion_kind='TERMINAL_NEGATIVE' AND reason<>'lease_expired' AND next_claim_id IS NULL AND next_runner_id IS NULL AND next_lease_epoch IS NULL))
);
CREATE UNIQUE INDEX author_execution_one_negative ON dreamecho_operations.author_execution_exclusions(tenant_id,principal_id,region,task_id)WHERE exclusion_kind='TERMINAL_NEGATIVE';
CREATE UNIQUE INDEX author_execution_handoff_epoch ON dreamecho_operations.author_execution_exclusions(tenant_id,principal_id,region,task_id,next_lease_epoch)WHERE exclusion_kind='CLAIM_HANDOFF';

CREATE FUNCTION dreamecho_operations.author_execution_login_safe(login_name name,discovery boolean)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=login_name AND rolcanlogin AND NOT rolsuper AND NOT rolbypassrls AND NOT rolcreatedb AND NOT rolcreaterole AND NOT rolreplication)
 AND NOT EXISTS(SELECT 1 FROM pg_roles WHERE (rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication) AND pg_has_role(login_name,oid,'MEMBER'))
 AND NOT pg_has_role(login_name,'dreamecho_migration_owner','MEMBER') AND NOT pg_has_role(login_name,'dreamecho_runtime','MEMBER')
 AND CASE WHEN discovery THEN pg_has_role(login_name,'dreamecho_job_discovery','MEMBER') AND NOT pg_has_role(login_name,'dreamecho_core','MEMBER')
 ELSE pg_has_role(login_name,'dreamecho_core','MEMBER') AND NOT pg_has_role(login_name,'dreamecho_job_discovery','MEMBER') END
$$;
CREATE FUNCTION dreamecho_operations.guard_author_execution_service() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Service history immutable' USING ERRCODE='23514';END IF;
 IF NEW.execution_login::text IS DISTINCT FROM session_user::text OR NOT dreamecho_operations.author_execution_login_safe(NEW.execution_login,false) OR NOT dreamecho_operations.author_execution_login_safe(NEW.discovery_login,true) THEN RAISE EXCEPTION 'Distinct actual safe execution/discovery logins required' USING ERRCODE='42501';END IF;
 IF cardinality(NEW.capabilities)<>(SELECT count(DISTINCT x)FROM unnest(NEW.capabilities)x) OR cardinality(NEW.offer_keys)<>(SELECT count(DISTINCT x)FROM unnest(NEW.offer_keys)x) OR EXISTS(SELECT 1 FROM unnest(NEW.offer_keys)x WHERE x!~'^[a-z][a-z0-9_]{0,63}$') THEN RAISE EXCEPTION 'Unique closed capability/offer keys required' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE' AND((to_jsonb(NEW)-ARRAY['authorization_version','active','is_current'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['authorization_version','active','is_current']) OR NEW.authorization_version<OLD.authorization_version OR(NEW.active IS DISTINCT FROM OLD.active AND NEW.authorization_version<=OLD.authorization_version))THEN RAISE EXCEPTION 'Immutable versioned service configuration and monotonic revocation required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER author_execution_service_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.author_execution_services FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_execution_service();

CREATE FUNCTION dreamecho_operations.require_author_execution_identity(t text,p text,r text,o text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;s dreamecho_operations.author_execution_services%ROWTYPE;a dreamecho_operations.authority_continuity%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL THEN RAISE EXCEPTION 'Owner-only execution scope required' USING ERRCODE='42501';END IF;
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO s FROM dreamecho_operations.author_execution_services WHERE region=r AND service_key=j.service_key AND service_version=j.service_version;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO a FROM dreamecho_operations.authority_continuity WHERE tenant_id=t AND principal_id=p AND region=r ORDER BY generation DESC LIMIT 1;
 IF j.task_id IS NULL OR s.execution_login::text IS DISTINCT FROM session_user::text OR j.assigned_service_login::text IS DISTINCT FROM session_user::text OR NOT dreamecho_operations.author_execution_login_safe(s.execution_login,false)
 OR(j.worker_id,j.assignment_id,j.writer_id,j.writer_evidence_hash,j.authority_generation)IS DISTINCT FROM(c.worker_id,c.assignment_id,c.writer_id,c.writer_evidence_hash,c.authority_generation)
 OR s.worker_id IS DISTINCT FROM j.worker_id OR s.writer_id IS DISTINCT FROM j.writer_id OR s.authority_identity_hash IS DISTINCT FROM j.authority_identity_hash
 OR a.generation IS DISTINCT FROM j.authority_generation OR a.ready IS NOT TRUE OR a.old_writer_fenced IS NOT TRUE OR a.proof_expires_at IS NULL OR a.proof_expires_at<=clock_timestamp()
 OR a.proof_hash IS DISTINCT FROM j.authority_identity_hash OR a.history_scope_hash IS DISTINCT FROM j.authority_identity_hash OR a.dispatch_budget_scope_hash IS DISTINCT FROM j.authority_identity_hash THEN RAISE EXCEPTION 'Actual registered service and independently verified same-writer identity required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_operations.require_author_execution_claim(t text,p text,r text,o text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;s dreamecho_operations.author_execution_services%ROWTYPE;b jsonb;
BEGIN
 PERFORM dreamecho_operations.require_author_execution_identity(t,p,r,o);
 b:=nullif(current_setting('dreamecho.author_execution.claim',true),'')::jsonb;
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO s FROM dreamecho_operations.author_execution_services WHERE region=r AND service_key=j.service_key AND service_version=j.service_version;
 IF b IS NULL OR s.active IS NOT TRUE OR j.state<>'LEASED' OR j.lease_until<=clock_timestamp() OR j.deadline_at<=clock_timestamp() OR j.lease_service_authorization_version<>s.authorization_version
 OR b->>'taskId' IS DISTINCT FROM j.task_id OR b->>'operationId' IS DISTINCT FROM o OR b->>'serviceKey' IS DISTINCT FROM j.service_key OR(b->>'serviceVersion')::bigint IS DISTINCT FROM j.service_version
 OR(b->>'serviceAuthorizationVersion')::bigint IS DISTINCT FROM s.authorization_version OR b->>'runnerId' IS DISTINCT FROM j.runner_id OR b->>'claimId' IS DISTINCT FROM j.claim_id OR(b->>'leaseEpoch')::bigint IS DISTINCT FROM j.lease_epoch OR(b->>'taskVersion')::bigint IS DISTINCT FROM j.task_version
 OR(b->>'leaseUntil')::timestamptz IS DISTINCT FROM j.lease_until OR(b->>'authorityGeneration')::bigint IS DISTINCT FROM j.authority_generation OR b->>'authorityIdentityHash' IS DISTINCT FROM j.authority_identity_hash
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o AND exclusion_kind='TERMINAL_NEGATIVE')THEN RAISE EXCEPTION 'Exact current local task claim required' USING ERRCODE='42501';END IF;
END $$;

CREATE FUNCTION dreamecho_operations.guard_author_execution_task() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;s dreamecho_operations.author_execution_services%ROWTYPE;a dreamecho_operations.authority_continuity%ROWTYPE;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Original task cannot be deleted' USING ERRCODE='23514';END IF;
 IF nullif(current_setting('dreamecho.author_execution.operation_id',true),'')IS DISTINCT FROM NEW.operation_id THEN RAISE EXCEPTION 'Exact statement-level operation barrier required' USING ERRCODE='42501';END IF;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO s FROM dreamecho_operations.author_execution_services WHERE region=NEW.region AND service_key=NEW.service_key AND service_version=NEW.service_version;
 IF TG_OP='INSERT' THEN
  SELECT * INTO a FROM dreamecho_operations.authority_continuity WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region ORDER BY generation DESC LIMIT 1;
  IF ad.creation_xid IS DISTINCT FROM pg_current_xact_id() OR NEW.state<>'PENDING' OR NEW.task_version<>1 OR NEW.lease_epoch<>0 OR NEW.local_authorization_hash IS NOT NULL OR c.business_outcome<>'OPEN' OR s.active IS NOT TRUE OR s.is_current IS NOT TRUE OR s.execution_login::text IS DISTINCT FROM session_user::text
  OR(NEW.admission_hash,NEW.admission_request_fingerprint,NEW.task_hash)IS DISTINCT FROM(ad.content_hash,ad.request_fingerprint,ad.task_hash)
  OR(NEW.worker_id,NEW.assignment_id,NEW.writer_id,NEW.assigned_service_login,NEW.writer_evidence_hash,NEW.authority_generation)IS DISTINCT FROM(c.worker_id,c.assignment_id,c.writer_id,c.assigned_service_login,c.writer_evidence_hash,c.authority_generation)
  OR(NEW.configuration_hash,NEW.configuration_json,NEW.handler_version,NEW.recipe_version,NEW.worker_id,NEW.writer_id,NEW.authority_identity_hash)IS DISTINCT FROM(s.configuration_hash,s.configuration_json,s.handler_version,s.recipe_version,s.worker_id,s.writer_id,s.authority_identity_hash)
  OR a.proof_hash IS DISTINCT FROM NEW.authority_identity_hash OR a.history_scope_hash IS DISTINCT FROM NEW.authority_identity_hash OR a.dispatch_budget_scope_hash IS DISTINCT FROM NEW.authority_identity_hash OR a.generation IS DISTINCT FROM NEW.authority_generation OR a.ready IS NOT TRUE OR a.old_writer_fenced IS NOT TRUE OR a.proof_expires_at<=clock_timestamp()
  OR NEW.deadline_at IS DISTINCT FROM c.deadline_text::timestamptz THEN RAISE EXCEPTION 'Fresh actual admission/configuration/writer task binding required' USING ERRCODE='23514';END IF;
 ELSE
  PERFORM dreamecho_operations.require_author_execution_identity(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
  IF(to_jsonb(NEW)-ARRAY['state','task_version','runner_id','claim_id','lease_epoch','lease_service_authorization_version','lease_until','local_authorization_hash','local_completion_hash','terminal_hash'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['state','task_version','runner_id','claim_id','lease_epoch','lease_service_authorization_version','lease_until','local_authorization_hash','local_completion_hash','terminal_hash']) OR OLD.state='DONE' OR NEW.task_version<>OLD.task_version+1 THEN RAISE EXCEPTION 'Immutable task metadata/monotonic version required' USING ERRCODE='23514';END IF;
  IF NEW.lease_epoch>OLD.lease_epoch THEN
   IF s.active IS NOT TRUE OR NEW.lease_epoch<>OLD.lease_epoch+1 OR NEW.state<>'LEASED' OR NEW.runner_id IS NULL OR NEW.claim_id IS NULL OR NEW.lease_until<=clock_timestamp() OR NEW.lease_until>clock_timestamp()+interval '90 seconds' OR NEW.lease_service_authorization_version<>s.authorization_version OR NEW.available_at>clock_timestamp() OR NEW.deadline_at<=clock_timestamp() OR(OLD.state<>'PENDING' AND(OLD.state<>'LEASED' OR OLD.lease_until>clock_timestamp())) OR c.business_outcome<>'OPEN' OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL OR EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND task_id=NEW.task_id AND exclusion_kind='TERMINAL_NEGATIVE') THEN RAISE EXCEPTION 'Only expired reversible local task may transfer' USING ERRCODE='23514';END IF;
   IF OLD.lease_epoch>0 AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND task_id=NEW.task_id AND exclusion_kind='CLAIM_HANDOFF' AND task_version=OLD.task_version AND lease_epoch=OLD.lease_epoch AND next_lease_epoch=NEW.lease_epoch AND next_claim_id=NEW.claim_id AND next_runner_id=NEW.runner_id AND creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Expired claim transfer requires atomic exact exclusion' USING ERRCODE='23514';END IF;
  ELSE
   IF(NEW.runner_id,NEW.claim_id,NEW.lease_epoch,NEW.lease_service_authorization_version)IS DISTINCT FROM(OLD.runner_id,OLD.claim_id,OLD.lease_epoch,OLD.lease_service_authorization_version)THEN RAISE EXCEPTION 'Claim identity changes only on transfer' USING ERRCODE='23514';END IF;
   IF NEW.lease_until IS DISTINCT FROM OLD.lease_until AND(OLD.state<>'LEASED' OR OLD.lease_until<=clock_timestamp() OR NEW.lease_until<=OLD.lease_until OR NEW.lease_until>clock_timestamp()+interval '90 seconds')THEN RAISE EXCEPTION 'Only current bounded lease renews' USING ERRCODE='23514';END IF;
   IF NEW.state='PENDING' OR(OLD.state='RECONCILING' AND NEW.state<>'DONE')THEN RAISE EXCEPTION 'Task cannot reset execution knowledge' USING ERRCODE='23514';END IF;
  END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER author_execution_task_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.author_execution_tasks FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_execution_task();
CREATE FUNCTION dreamecho_operations.gate_author_execution_task_write()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE t text:=nullif(current_setting('dreamecho.tenant_id',true),'');p text:=nullif(current_setting('dreamecho.principal_id',true),'');r text:=nullif(current_setting('dreamecho.region',true),'');o text:=nullif(current_setting('dreamecho.author_execution.operation_id',true),'');
BEGIN
 IF t IS NULL OR p IS NULL OR r IS NULL OR o IS NULL OR o!~'^de_perfop_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Exact operation writer scope before any queue row lock required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.lock_performance_operation_funding(t,p,r,o);RETURN NULL;
END $$;
CREATE TRIGGER author_execution_task_prefix BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.author_execution_tasks FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_operations.gate_author_execution_task_write();

-- A completed task is readable only inside the exact transaction that also
-- wrote its completion and financial terminal. This is for deferred closure,
-- never a capability to reopen a historical task or execute again.
CREATE FUNCTION dreamecho_operations.require_author_execution_claim_or_closure(t text,p text,r text,o text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;b jsonb;
BEGIN
 PERFORM dreamecho_operations.require_author_execution_identity(t,p,r,o);
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF j.state<>'DONE'THEN PERFORM dreamecho_operations.require_author_execution_claim(t,p,r,o);RETURN;END IF;
 b:=nullif(current_setting('dreamecho.author_execution.claim',true),'')::jsonb;
 IF j.local_completion_hash IS NULL OR b IS NULL OR j.lease_until<=clock_timestamp() OR j.deadline_at<=clock_timestamp()
 OR b->>'taskId'IS DISTINCT FROM j.task_id OR b->>'claimId'IS DISTINCT FROM j.claim_id OR b->>'runnerId'IS DISTINCT FROM j.runner_id OR(b->>'leaseEpoch')::bigint IS DISTINCT FROM j.lease_epoch OR(b->>'taskVersion')::bigint+1 IS DISTINCT FROM j.task_version
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_services s WHERE s.region=r AND s.service_key=j.service_key AND s.service_version=j.service_version AND s.active AND s.authorization_version=j.lease_service_authorization_version)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events e JOIN dreamecho_commerce.performance_terminal_receipts z USING(tenant_id,principal_id,region,operation_id)WHERE e.tenant_id=t AND e.principal_id=p AND e.region=r AND e.task_id=j.task_id AND e.event_kind='LOCAL_COMPLETED'AND e.binding_hash=j.local_completion_hash AND e.terminal_hash=j.terminal_hash AND z.content_hash=j.terminal_hash AND e.creation_xid=pg_current_xact_id()AND z.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Only exact same-UOW completed local closure may read frozen source' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_operations.author_execution_source_read_allowed(t text,p text,r text)
RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE actor jsonb;op text;
BEGIN
 actor:=nullif(current_setting('dreamecho.generation.actor',true),'')::jsonb;
 IF actor->>'purpose'NOT IN('result_prepare','worker_input','worker_result','worker_reference')OR actor IS NULL THEN RETURN true;END IF;
 op:=actor->'worker'->>'operationId';
 IF EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=op)THEN PERFORM dreamecho_operations.require_author_execution_claim_or_closure(t,p,r,op);END IF;
 RETURN true;
END $$;
CREATE POLICY author_execution_current_claim_read ON dreamecho_content.generation_sources AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(dreamecho_operations.author_execution_source_read_allowed(tenant_id,principal_id,region));

CREATE FUNCTION dreamecho_operations.guard_author_execution_event() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Local event immutable' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.require_author_execution_claim(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND task_id=NEW.task_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF(NEW.operation_id,NEW.claim_id,NEW.lease_epoch,NEW.context_hash,NEW.context_canonical_bytes)IS DISTINCT FROM(j.operation_id,j.claim_id,j.lease_epoch,j.context_hash,j.context_canonical_bytes) OR(NEW.event_kind='LOCAL_AUTHORIZED' AND(c.business_outcome<>'OPEN' OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL)) OR(NEW.event_kind='LOCAL_COMPLETED' AND(c.business_outcome<>'COMMITTED' OR c.terminal_hash IS DISTINCT FROM NEW.terminal_hash OR c.prepared_source_hash IS DISTINCT FROM NEW.result_hash))THEN RAISE EXCEPTION 'Local event must bind exact original and actual atomic result' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER author_execution_event_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.author_execution_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_execution_event();

CREATE FUNCTION dreamecho_operations.guard_author_execution_exclusion() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Original exclusion immutable' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.require_author_execution_identity(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 PERFORM dreamecho_commerce.lock_performance_operation_funding(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND task_id=NEW.task_id FOR UPDATE;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF j.operation_id IS DISTINCT FROM NEW.operation_id OR j.task_version<>NEW.task_version OR j.lease_epoch<>NEW.lease_epoch OR j.state='DONE' OR c.business_outcome<>'OPEN' OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL OR EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND task_id=NEW.task_id)THEN RAISE EXCEPTION 'Only proven undispatched reversible operation may exclude' USING ERRCODE='23514';END IF;
 IF NEW.exclusion_kind='CLAIM_HANDOFF' AND(j.state<>'LEASED' OR j.lease_until>clock_timestamp() OR NEW.next_lease_epoch<>j.lease_epoch+1)THEN RAISE EXCEPTION 'Live local claim cannot transfer' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER author_execution_exclusion_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.author_execution_exclusions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_execution_exclusion();

-- Supplemental gates apply only to new D1E tasks. Existing accepted D1
-- originals and 0036 worker controls/receipts are not rewritten or widened.
CREATE FUNCTION dreamecho_operations.guard_author_execution_effect() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o text:=NEW.operation_id;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=o)THEN RETURN NEW;END IF;
 IF TG_TABLE_SCHEMA='dreamecho_content' THEN
  IF NEW.source_kind<>'RESULT' OR TG_OP<>'INSERT'THEN RETURN NEW;END IF;
 ELSIF TG_TABLE_NAME='performance_operation_controls' THEN
  IF NEW.business_outcome='OPEN' AND NEW.status<>'prepared'THEN RETURN NEW;END IF;
 END IF;
 IF (to_jsonb(NEW)->>'terminal_kind')='aborted' OR (to_jsonb(NEW)->>'business_outcome')='ABORTED' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=o AND exclusion_kind='TERMINAL_NEGATIVE' AND creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Current transaction actual local exclusion required' USING ERRCODE='42501';END IF;
 ELSE
  PERFORM dreamecho_operations.require_author_execution_claim(NEW.tenant_id,NEW.principal_id,NEW.region,o);
  IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=o AND event_kind='LOCAL_AUTHORIZED' AND creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Single-UOW local authorization required' USING ERRCODE='42501';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER author_execution_result_claim BEFORE INSERT ON dreamecho_content.generation_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_execution_effect();
CREATE TRIGGER author_execution_control_claim BEFORE UPDATE ON dreamecho_commerce.performance_operation_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_execution_effect();
CREATE TRIGGER author_execution_terminal_claim BEFORE INSERT ON dreamecho_commerce.performance_terminal_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_execution_effect();

CREATE FUNCTION dreamecho_operations.close_author_execution() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;au dreamecho_operations.author_execution_events%ROWTYPE;co dreamecho_operations.author_execution_events%ROWTYPE;ex dreamecho_operations.author_execution_exclusions%ROWTYPE;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF j.task_id IS NULL THEN RETURN NULL;END IF;
 PERFORM dreamecho_operations.require_author_execution_identity(j.tenant_id,j.principal_id,j.region,j.operation_id);
 IF j.state='LEASED' AND TG_TABLE_NAME='author_execution_tasks' AND(j.lease_until<=clock_timestamp() OR j.deadline_at<=clock_timestamp() OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_services s WHERE s.region=j.region AND s.service_key=j.service_key AND s.service_version=j.service_version AND s.active AND s.authorization_version=j.lease_service_authorization_version))THEN RAISE EXCEPTION 'Current active bounded claim authorization required at commit tail' USING ERRCODE='42501';END IF;
 IF j.state='PENDING' AND j.creation_xid=pg_current_xact_id()AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_services s WHERE s.region=j.region AND s.service_key=j.service_key AND s.service_version=j.service_version AND s.active AND s.is_current)THEN RAISE EXCEPTION 'Fresh task configuration must still be current at commit' USING ERRCODE='42501';END IF;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND operation_id=j.operation_id;
 SELECT * INTO au FROM dreamecho_operations.author_execution_events WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND task_id=j.task_id AND event_kind='LOCAL_AUTHORIZED';
 SELECT * INTO co FROM dreamecho_operations.author_execution_events WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND task_id=j.task_id AND event_kind='LOCAL_COMPLETED';
 SELECT * INTO ex FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND task_id=j.task_id AND exclusion_kind='TERMINAL_NEGATIVE';
 IF TG_TABLE_NAME='author_execution_exclusions' THEN
  IF NEW.exclusion_kind='CLAIM_HANDOFF' AND(j.lease_epoch<>NEW.next_lease_epoch OR j.claim_id IS DISTINCT FROM NEW.next_claim_id OR j.runner_id IS DISTINCT FROM NEW.next_runner_id OR j.task_version<>NEW.task_version+1 OR j.state<>'LEASED' OR c.business_outcome<>'OPEN')THEN RAISE EXCEPTION 'Handoff exclusion and next claim must commit together' USING ERRCODE='23514';END IF;
 END IF;
 IF(c.business_outcome='OPEN')IS DISTINCT FROM(j.state<>'DONE') OR(j.state='DONE' AND j.terminal_hash IS DISTINCT FROM c.terminal_hash)THEN RAISE EXCEPTION 'Task and financial terminal must close together' USING ERRCODE='23514';END IF;
 IF au.event_id IS NOT NULL AND(j.state<>'DONE' OR c.business_outcome<>'COMMITTED' OR co.event_id IS NULL OR au.creation_xid<>pg_current_xact_id() OR co.creation_xid<>au.creation_xid OR j.local_authorization_hash IS DISTINCT FROM au.binding_hash OR j.local_completion_hash IS DISTINCT FROM co.binding_hash OR co.terminal_hash IS DISTINCT FROM c.terminal_hash OR ex.exclusion_id IS NOT NULL)THEN RAISE EXCEPTION 'Local consume/result/funds/job completion are one transaction' USING ERRCODE='23514';END IF;
 IF au.event_id IS NOT NULL THEN PERFORM dreamecho_operations.require_author_execution_claim_or_closure(j.tenant_id,j.principal_id,j.region,j.operation_id);END IF;
 IF c.business_outcome='COMMITTED' AND au.event_id IS NULL OR co.event_id IS NOT NULL AND au.event_id IS NULL OR ex.exclusion_id IS NOT NULL AND(j.state<>'DONE' OR c.business_outcome<>'ABORTED' OR ex.creation_xid<>pg_current_xact_id() OR j.local_authorization_hash IS NOT NULL)THEN RAISE EXCEPTION 'Exact local positive or excluded negative closure required' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER author_execution_task_closed AFTER INSERT OR UPDATE ON dreamecho_operations.author_execution_tasks DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_author_execution();
CREATE CONSTRAINT TRIGGER author_execution_event_closed AFTER INSERT ON dreamecho_operations.author_execution_events DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_author_execution();
CREATE CONSTRAINT TRIGGER author_execution_exclusion_closed AFTER INSERT ON dreamecho_operations.author_execution_exclusions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_author_execution();
CREATE CONSTRAINT TRIGGER author_execution_control_closed AFTER UPDATE ON dreamecho_commerce.performance_operation_controls DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_author_execution();

ALTER TABLE dreamecho_operations.author_execution_services ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.author_execution_services FORCE ROW LEVEL SECURITY;
CREATE POLICY author_service_core ON dreamecho_operations.author_execution_services TO dreamecho_core USING(true) WITH CHECK(execution_login::text=session_user::text);
CREATE POLICY author_service_discovery ON dreamecho_operations.author_execution_services FOR SELECT TO dreamecho_job_discovery USING(discovery_login::text=session_user::text);
DO $$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['author_execution_tasks','author_execution_events','author_execution_exclusions']LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY author_execution_owner ON dreamecho_operations.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 END LOOP;
END $$;
CREATE POLICY author_task_discovery ON dreamecho_operations.author_execution_tasks FOR SELECT TO dreamecho_job_discovery USING(EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_services s WHERE s.region=author_execution_tasks.region AND s.service_key=author_execution_tasks.service_key AND s.service_version=author_execution_tasks.service_version AND s.discovery_login::text=session_user::text));
REVOKE ALL ON dreamecho_operations.author_execution_services,dreamecho_operations.author_execution_tasks,dreamecho_operations.author_execution_events,dreamecho_operations.author_execution_exclusions FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT SELECT,INSERT,UPDATE ON dreamecho_operations.author_execution_services,dreamecho_operations.author_execution_tasks TO dreamecho_core;
GRANT SELECT,INSERT ON dreamecho_operations.author_execution_events,dreamecho_operations.author_execution_exclusions TO dreamecho_core;
GRANT SELECT(region,service_key,service_version,authorization_version,execution_login,discovery_login,active,is_current)ON dreamecho_operations.author_execution_services TO dreamecho_job_discovery;
GRANT SELECT(tenant_id,principal_id,region,task_id,operation_id,service_key,service_version,state,available_at,lease_until,deadline_at)ON dreamecho_operations.author_execution_tasks TO dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_operations.author_execution_login_safe(name,boolean),dreamecho_operations.guard_author_execution_service(),dreamecho_operations.require_author_execution_identity(text,text,text,text),dreamecho_operations.require_author_execution_claim(text,text,text,text),dreamecho_operations.guard_author_execution_task(),dreamecho_operations.guard_author_execution_event(),dreamecho_operations.guard_author_execution_exclusion(),dreamecho_operations.guard_author_execution_effect(),dreamecho_operations.close_author_execution()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.author_execution_login_safe(name,boolean),dreamecho_operations.guard_author_execution_service(),dreamecho_operations.require_author_execution_identity(text,text,text,text),dreamecho_operations.require_author_execution_claim(text,text,text,text),dreamecho_operations.guard_author_execution_task(),dreamecho_operations.guard_author_execution_event(),dreamecho_operations.guard_author_execution_exclusion(),dreamecho_operations.guard_author_execution_effect(),dreamecho_operations.close_author_execution()TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.require_author_execution_claim_or_closure(text,text,text,text),dreamecho_operations.author_execution_source_read_allowed(text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.require_author_execution_claim_or_closure(text,text,text,text),dreamecho_operations.author_execution_source_read_allowed(text,text,text)TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.gate_author_execution_task_write()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.gate_author_execution_task_write()TO dreamecho_core;
RESET ROLE;
