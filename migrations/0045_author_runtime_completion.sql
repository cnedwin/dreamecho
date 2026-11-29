-- Private AUTHOR completion. No LOCAL events or provider cost/finality proof.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.author_runtime_completions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 request_hash dreamecho_identity.digest NOT NULL,candidate_hash dreamecho_identity.digest NOT NULL,result_source_id dreamecho_identity.opaque_id NOT NULL CHECK(result_source_id~'^de_gensource_[0-9a-hjkmnp-tv-z]{26}$'),terminal_hash dreamecho_identity.digest NOT NULL,
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),completed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.author_runtime_dispatches,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,terminal_hash)REFERENCES dreamecho_commerce.performance_terminal_receipts(tenant_id,principal_id,region,operation_id,content_hash)DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_operations.author_runtime_completions ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.author_runtime_completions FORCE ROW LEVEL SECURITY;
CREATE POLICY author_runtime_completion_owner ON dreamecho_operations.author_runtime_completions TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_commerce.performance_operation_controls c WHERE c.tenant_id=author_runtime_completions.tenant_id AND c.principal_id=author_runtime_completions.principal_id AND c.region=author_runtime_completions.region AND c.operation_id=author_runtime_completions.operation_id AND c.assigned_service_login::text=session_user::text))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT,INSERT ON dreamecho_operations.author_runtime_completions TO dreamecho_core;
CREATE TRIGGER author_runtime_completion_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.author_runtime_completions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.routing_immutable_row();

CREATE FUNCTION dreamecho_operations.stage_author_runtime_completion(t text,p text,r text,o text,request_hash text,candidate_hash text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.author_runtime_dispatches%ROWTYPE;j dreamecho_operations.author_execution_tasks%ROWTYPE;
BEGIN
 PERFORM dreamecho_operations.require_author_execution_claim(t,p,r,o);
 SELECT * INTO d FROM dreamecho_operations.author_runtime_dispatches z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o;
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o;
 IF d.operation_id IS NULL OR d.request_hash IS DISTINCT FROM request_hash OR(d.claim_id,d.lease_epoch)IS DISTINCT FROM(j.claim_id,j.lease_epoch)OR d.expires_at<=clock_timestamp()
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_observations z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o AND z.outcome='proposed'AND z.observation_json::jsonb->>'requestHash'=request_hash AND z.observation_json::jsonb->>'candidateHash'=candidate_hash)
 THEN RAISE EXCEPTION 'Actual consumed AUTHOR candidate and current claim required' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.author_runtime.completion',jsonb_build_object('operationId',o,'requestHash',request_hash,'candidateHash',candidate_hash)::text,true);
END $$;

CREATE FUNCTION dreamecho_operations.guard_author_runtime_completion()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;g dreamecho_content.generation_sources%ROWTYPE;
BEGIN
 PERFORM dreamecho_operations.stage_author_runtime_completion(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,NEW.request_hash,NEW.candidate_hash);
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id;
 SELECT * INTO g FROM dreamecho_content.generation_sources z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.source_id=NEW.result_source_id AND z.operation_id=NEW.operation_id AND z.source_kind='RESULT';
 IF c.business_outcome IS DISTINCT FROM'COMMITTED'OR c.terminal_hash IS DISTINCT FROM NEW.terminal_hash OR c.prepared_source_id IS DISTINCT FROM NEW.result_source_id OR c.prepared_source_hash IS DISTINCT FROM NEW.candidate_hash
 OR g.content_hash IS DISTINCT FROM NEW.candidate_hash OR g.creation_xid IS DISTINCT FROM pg_current_xact_id()OR g.body_state IS DISTINCT FROM'AVAILABLE'
 OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id AND z.content_hash=NEW.terminal_hash AND z.terminal_kind='committed'AND z.result_source_id=NEW.result_source_id AND z.result_source_hash=NEW.candidate_hash AND z.creation_xid=pg_current_xact_id())
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id)
 THEN RAISE EXCEPTION 'External RESULT/terminal and completion must be one actual transaction' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();NEW.completed_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER author_runtime_completion_guard BEFORE INSERT ON dreamecho_operations.author_runtime_completions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_runtime_completion();

CREATE FUNCTION dreamecho_operations.require_author_runtime_completed_claim(t text,p text,r text,o text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;b jsonb;z dreamecho_operations.author_runtime_completions%ROWTYPE;
BEGIN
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

CREATE OR REPLACE FUNCTION dreamecho_operations.guard_author_execution_effect() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o text:=NEW.operation_id;b jsonb;h text;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=o)THEN RETURN NEW;END IF;
 IF TG_TABLE_SCHEMA='dreamecho_content' THEN
  IF NEW.source_kind<>'RESULT' OR TG_OP<>'INSERT'THEN RETURN NEW;END IF;
 ELSIF TG_TABLE_NAME='performance_operation_controls' THEN
  IF NEW.business_outcome='OPEN' AND NEW.status<>'prepared'THEN RETURN NEW;END IF;
 END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.operation_id=o)THEN
  IF(to_jsonb(NEW)->>'terminal_kind')='aborted'OR(to_jsonb(NEW)->>'business_outcome')='ABORTED'THEN RAISE EXCEPTION 'No external negative verifier installed' USING ERRCODE='42501';END IF;
  b:=nullif(current_setting('dreamecho.author_runtime.completion',true),'')::jsonb;
  IF b IS NULL OR dreamecho_commerce.performance_account_closed(b,ARRAY['operationId','requestHash','candidateHash'])IS NOT TRUE OR b->>'operationId'IS DISTINCT FROM o THEN RAISE EXCEPTION 'Actual external completion stage required' USING ERRCODE='42501';END IF;
  PERFORM dreamecho_operations.stage_author_runtime_completion(NEW.tenant_id,NEW.principal_id,NEW.region,o,b->>'requestHash',b->>'candidateHash');
  IF TG_TABLE_SCHEMA='dreamecho_content'THEN h:=to_jsonb(NEW)->>'content_hash';
  ELSIF TG_TABLE_NAME='performance_operation_controls'THEN h:=to_jsonb(NEW)->>'prepared_source_hash';
  ELSE h:=to_jsonb(NEW)->>'result_source_hash';END IF;
  IF h IS DISTINCT FROM b->>'candidateHash'THEN RAISE EXCEPTION 'Actual external candidate payload hash required' USING ERRCODE='23514';END IF;
  RETURN NEW;
 END IF;
 IF (to_jsonb(NEW)->>'terminal_kind')='aborted' OR (to_jsonb(NEW)->>'business_outcome')='ABORTED' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=o AND exclusion_kind='TERMINAL_NEGATIVE' AND creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Current transaction actual local exclusion required' USING ERRCODE='42501';END IF;
 ELSE
  PERFORM dreamecho_operations.require_author_execution_claim(NEW.tenant_id,NEW.principal_id,NEW.region,o);
  IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=o AND event_kind='LOCAL_AUTHORIZED' AND creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Single-UOW local authorization required' USING ERRCODE='42501';END IF;
 END IF;RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_operations.require_author_execution_claim_or_closure(t text,p text,r text,o text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;b jsonb;
BEGIN
 PERFORM dreamecho_operations.require_author_execution_identity(t,p,r,o);
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF j.state='DONE'AND EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.operation_id=o)THEN PERFORM dreamecho_operations.require_author_runtime_completed_claim(t,p,r,o);RETURN;END IF;
 IF j.state<>'DONE'THEN PERFORM dreamecho_operations.require_author_execution_claim(t,p,r,o);RETURN;END IF;
 b:=nullif(current_setting('dreamecho.author_execution.claim',true),'')::jsonb;
 IF j.local_completion_hash IS NULL OR b IS NULL OR j.lease_until<=clock_timestamp() OR j.deadline_at<=clock_timestamp()
 OR b->>'taskId'IS DISTINCT FROM j.task_id OR b->>'claimId'IS DISTINCT FROM j.claim_id OR b->>'runnerId'IS DISTINCT FROM j.runner_id OR(b->>'leaseEpoch')::bigint IS DISTINCT FROM j.lease_epoch OR(b->>'taskVersion')::bigint+1 IS DISTINCT FROM j.task_version
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_services s WHERE s.region=r AND s.service_key=j.service_key AND s.service_version=j.service_version AND s.active AND s.authorization_version=j.lease_service_authorization_version)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events e JOIN dreamecho_commerce.performance_terminal_receipts z USING(tenant_id,principal_id,region,operation_id)WHERE e.tenant_id=t AND e.principal_id=p AND e.region=r AND e.task_id=j.task_id AND e.event_kind='LOCAL_COMPLETED'AND e.binding_hash=j.local_completion_hash AND e.terminal_hash=j.terminal_hash AND z.content_hash=j.terminal_hash AND e.creation_xid=pg_current_xact_id()AND z.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Only exact same-UOW completed local closure may read frozen source' USING ERRCODE='42501';END IF;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_operations.close_author_execution() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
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
 IF c.business_outcome='COMMITTED'AND EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=j.tenant_id AND d.principal_id=j.principal_id AND d.region=j.region AND d.operation_id=j.operation_id)THEN
  IF au.event_id IS NOT NULL OR co.event_id IS NOT NULL OR ex.exclusion_id IS NOT NULL THEN RAISE EXCEPTION 'External closure cannot claim LOCAL/exclusion evidence' USING ERRCODE='23514';END IF;
  PERFORM dreamecho_operations.require_author_runtime_completed_claim(j.tenant_id,j.principal_id,j.region,j.operation_id);RETURN NULL;
 END IF;
 IF au.event_id IS NOT NULL AND(j.state<>'DONE' OR c.business_outcome<>'COMMITTED' OR co.event_id IS NULL OR au.creation_xid<>pg_current_xact_id() OR co.creation_xid<>au.creation_xid OR j.local_authorization_hash IS DISTINCT FROM au.binding_hash OR j.local_completion_hash IS DISTINCT FROM co.binding_hash OR co.terminal_hash IS DISTINCT FROM c.terminal_hash OR ex.exclusion_id IS NOT NULL)THEN RAISE EXCEPTION 'Local consume/result/funds/job completion are one transaction' USING ERRCODE='23514';END IF;
 IF au.event_id IS NOT NULL THEN PERFORM dreamecho_operations.require_author_execution_claim_or_closure(j.tenant_id,j.principal_id,j.region,j.operation_id);END IF;
 IF c.business_outcome='COMMITTED' AND au.event_id IS NULL OR co.event_id IS NOT NULL AND au.event_id IS NULL OR ex.exclusion_id IS NOT NULL AND(j.state<>'DONE' OR c.business_outcome<>'ABORTED' OR ex.creation_xid<>pg_current_xact_id() OR j.local_authorization_hash IS NOT NULL)THEN RAISE EXCEPTION 'Exact local positive or excluded negative closure required' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;

CREATE FUNCTION dreamecho_operations.close_author_runtime_completion()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN PERFORM dreamecho_operations.require_author_runtime_completed_claim(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);RETURN NULL;END $$;
CREATE CONSTRAINT TRIGGER author_runtime_completion_closed AFTER INSERT ON dreamecho_operations.author_runtime_completions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_author_runtime_completion();
REVOKE ALL ON FUNCTION dreamecho_operations.stage_author_runtime_completion(text,text,text,text,text,text),dreamecho_operations.guard_author_runtime_completion(),dreamecho_operations.require_author_runtime_completed_claim(text,text,text,text),dreamecho_operations.close_author_runtime_completion()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.stage_author_runtime_completion(text,text,text,text,text,text),dreamecho_operations.guard_author_runtime_completion(),dreamecho_operations.require_author_runtime_completed_claim(text,text,text,text),dreamecho_operations.close_author_runtime_completion()TO dreamecho_core;
RESET ROLE;
