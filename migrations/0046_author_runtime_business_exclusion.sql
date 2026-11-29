-- Private AUTHOR business exclusion is not supplier execution finality.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_operations.author_runtime_dispatches ADD CONSTRAINT author_runtime_dispatch_business_identity UNIQUE(tenant_id,principal_id,region,operation_id,task_id,dispatch_id);
CREATE TABLE dreamecho_operations.author_runtime_business_exclusions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 task_id dreamecho_identity.opaque_id NOT NULL,dispatch_id dreamecho_identity.opaque_id NOT NULL,exclusion_id dreamecho_identity.opaque_id NOT NULL CHECK(exclusion_id~'^de_decision_[0-9a-hjkmnp-tv-z]{26}$'),
 body_json text NOT NULL CHECK(octet_length(body_json)BETWEEN 2 AND 16384),content_hash dreamecho_identity.digest NOT NULL,terminal_hash dreamecho_identity.digest,
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(exclusion_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,task_id,dispatch_id)REFERENCES dreamecho_operations.author_runtime_dispatches(tenant_id,principal_id,region,operation_id,task_id,dispatch_id),
 FOREIGN KEY(tenant_id,principal_id,region,task_id)REFERENCES dreamecho_operations.author_execution_tasks,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,terminal_hash)REFERENCES dreamecho_commerce.performance_terminal_receipts(tenant_id,principal_id,region,operation_id,content_hash)DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_operations.author_runtime_business_exclusions ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.author_runtime_business_exclusions FORCE ROW LEVEL SECURITY;
CREATE POLICY author_business_exclusion_owner ON dreamecho_operations.author_runtime_business_exclusions TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_tasks j WHERE j.tenant_id=author_runtime_business_exclusions.tenant_id AND j.principal_id=author_runtime_business_exclusions.principal_id AND j.region=author_runtime_business_exclusions.region AND j.operation_id=author_runtime_business_exclusions.operation_id AND j.task_id=author_runtime_business_exclusions.task_id AND j.assigned_service_login::text=session_user::text))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT,INSERT,UPDATE ON dreamecho_operations.author_runtime_business_exclusions TO dreamecho_core;

-- Same EXCLUSIVE metadata governance prefix as the positive path. No source
-- body, positive claim, old caller controlVersion, or LOCAL proof is granted.
CREATE FUNCTION dreamecho_operations.lock_author_runtime_business_prefix(t text,p text,r text,o text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_operations.require_author_execution_identity(t,p,r,o);
 PERFORM dreamecho_content.lock_private_draft_owner(t,p,r);
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 PERFORM 1 FROM dreamecho_content.generation_governance WHERE tenant_id=t AND principal_id=p AND region=r FOR UPDATE;
 PERFORM dreamecho_commerce.lock_performance_operation_funding(t,p,r,o);
 PERFORM 1 FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
END $$;

CREATE FUNCTION dreamecho_operations.guard_author_runtime_business_exclusion()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.author_execution_tasks%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;d dreamecho_operations.author_runtime_dispatches%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;term dreamecho_commerce.performance_terminal_receipts%ROWTYPE;
 request jsonb:=NEW.body_json::jsonb;cause jsonb;b jsonb;at_time timestamptz;at_text text;rev bigint;fp text;ref jsonb;
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Business originals immutable' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE'THEN
  IF OLD.creation_xid IS DISTINCT FROM pg_current_xact_id()OR OLD.terminal_hash IS NOT NULL OR NEW.terminal_hash IS NULL OR(to_jsonb(NEW)-'terminal_hash')IS DISTINCT FROM(to_jsonb(OLD)-'terminal_hash')THEN RAISE EXCEPTION 'Only initial same-XID terminal binding may close exclusion' USING ERRCODE='23514';END IF;
  SELECT * INTO term FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND content_hash=NEW.terminal_hash;
  IF term.creation_xid IS DISTINCT FROM pg_current_xact_id()OR term.terminal_kind IS DISTINCT FROM'aborted'OR term.evidence_json::jsonb->'negative'->>'exclusionHash'IS DISTINCT FROM NEW.content_hash THEN RAISE EXCEPTION 'Actual same-XID negative terminal required' USING ERRCODE='23514';END IF;
  RETURN NEW;
 END IF;
 IF NEW.terminal_hash IS NOT NULL THEN RAISE EXCEPTION 'Terminal cannot be caller supplied at stage' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(NEW.body_json,4096);
 PERFORM dreamecho_operations.lock_author_runtime_business_prefix(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO d FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF j.task_id IS DISTINCT FROM NEW.task_id OR d.task_id IS DISTINCT FROM j.task_id OR d.operation_id IS NULL OR ad.operation_id IS NULL OR c.business_outcome IS DISTINCT FROM'OPEN'OR c.status NOT IN('accepted','running','prepared','reconciling')OR j.state='DONE'OR j.terminal_hash IS NOT NULL OR j.local_authorization_hash IS NOT NULL OR j.local_completion_hash IS NOT NULL
 OR j.admission_hash IS DISTINCT FROM ad.content_hash OR j.admission_request_fingerprint IS DISTINCT FROM ad.request_fingerprint
 OR j.task_version>=9007199254740991 OR c.control_version>=9007199254740991 OR c.fence>=9007199254740991
 OR EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id)
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id)
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id AND z.exclusion_kind='TERMINAL_NEGATIVE')
 THEN RAISE EXCEPTION 'Actual OPEN external operation with no successful original required' USING ERRCODE='23514';END IF;
 at_time:=clock_timestamp();at_text:=to_char(at_time AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"');
 IF request->>'kind'='user_cancelled'THEN
  IF dreamecho_commerce.performance_account_closed(request,ARRAY['kind','cancellationCommandKey','cancellationRequestFingerprint','expectedControlVersion','authorizationVersion','sessionEpoch','subjectExpiresAt'])IS NOT TRUE OR request->'expectedControlVersion'IS DISTINCT FROM to_jsonb(c.control_version)OR c.status NOT IN('accepted','running')THEN RAISE EXCEPTION 'Exact authenticated cancellation CAS required' USING ERRCODE='23514';END IF;
  IF jsonb_typeof(request->'cancellationCommandKey')IS DISTINCT FROM'string'OR jsonb_typeof(request->'subjectExpiresAt')IS DISTINCT FROM'string'
  OR request->'sessionEpoch'IS DISTINCT FROM to_jsonb((request->>'sessionEpoch')::bigint)OR request->'authorizationVersion'IS DISTINCT FROM to_jsonb((request->>'authorizationVersion')::bigint)
  OR(request->>'sessionEpoch')::bigint NOT BETWEEN 0 AND 9007199254740991 OR(request->>'authorizationVersion')::bigint NOT BETWEEN 1 AND 9007199254740991
  OR request->>'subjectExpiresAt'!~'^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$'OR request->>'subjectExpiresAt'~'[[:cntrl:]]'
  THEN RAISE EXCEPTION 'Typed current cancellation identity metadata required' USING ERRCODE='23514';END IF;
  PERFORM dreamecho_commerce.require_performance_operation_actor(NEW.tenant_id,NEW.principal_id,NEW.region,(request->>'sessionEpoch')::bigint,(request->>'authorizationVersion')::bigint,request->>'subjectExpiresAt');
  fp:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.authoring_performance_operation.cancel.v1','operationId',NEW.operation_id,'request',jsonb_build_object('ownerScopeHash',ad.owner_scope_hash,'admissionContentHash',ad.content_hash,'expectedControlVersion',c.control_version,'reason','user_requested'))));
  IF request->>'cancellationRequestFingerprint'IS DISTINCT FROM fp OR request->>'cancellationCommandKey'!~'^[A-Za-z0-9_-]{16,128}$'OR request->>'cancellationCommandKey'~'[[:cntrl:]]'THEN RAISE EXCEPTION 'Exact original cancellation fingerprint required' USING ERRCODE='23514';END IF;
  cause:=request;
 ELSIF request->>'kind'='execution_deadline_reached'THEN
  IF dreamecho_commerce.performance_account_closed(request,ARRAY['kind'])IS NOT TRUE OR c.deadline_text::timestamptz IS DISTINCT FROM j.deadline_at OR at_time<j.deadline_at THEN RAISE EXCEPTION 'Actual immutable business deadline must be reached' USING ERRCODE='23514';END IF;
  cause:=jsonb_build_object('kind','execution_deadline_reached','executionDeadlineAt',c.deadline_text);
 ELSIF request->>'kind'='source_erased'THEN
  IF dreamecho_commerce.performance_account_closed(request,ARRAY['kind'])IS NOT TRUE THEN RAISE EXCEPTION 'No caller source proof allowed' USING ERRCODE='23514';END IF;
  ref:=ad.admission_json::jsonb->'inputSource';
  -- Complete current metadata visitor includes latest0043 logical markers and
  -- saved-source ancestors. No body is returned or positive claim installed.
  IF dreamecho_content.generation_source_resolved_state(NEW.tenant_id,NEW.principal_id,NEW.region,ad.input_source_id,ad.input_source_revision)IS DISTINCT FROM'ERASED'THEN RAISE EXCEPTION 'Actual admitted INPUT closure is not erased' USING ERRCODE='23514';END IF;
  SELECT revision INTO rev FROM dreamecho_content.generation_governance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
  cause:=jsonb_build_object('kind','source_erased','inputSource',ref,'ownerGovernanceEpoch',coalesce(rev,0),'resolvedState','ERASED');
 ELSE RAISE EXCEPTION 'Closed authoritative business cause required' USING ERRCODE='23514';END IF;
 b:=jsonb_build_object('kind','dreamecho.operations.author_runtime.business_exclusion.v1','ownerScopeHash',ad.owner_scope_hash,'operationId',NEW.operation_id,'taskId',j.task_id,'admissionContentHash',ad.content_hash,'admissionRequestFingerprint',ad.request_fingerprint,'exclusionId',NEW.exclusion_id,'dispatchId',d.dispatch_id,'providerCallId',d.provider_call_id,'attemptId',d.attempt_id,'requestHash',d.request_hash,'beforeControlVersion',c.control_version,'closedFence',c.fence,'nextFence',c.fence+1,'beforeTaskVersion',j.task_version,'dispatchClaim',jsonb_build_object('claimId',d.claim_id,'leaseEpoch',d.lease_epoch),'currentTaskClaim',jsonb_build_object('runnerId',j.runner_id,'claimId',j.claim_id,'leaseEpoch',j.lease_epoch,'leaseUntil',to_char(j.lease_until AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')),'worker',jsonb_build_object('workerId',j.worker_id,'assignmentId',j.assignment_id,'writerId',j.writer_id,'assignedServiceLogin',j.assigned_service_login::text),'authorityGeneration',j.authority_generation,'authorityIdentityHash',j.authority_identity_hash,'writerEvidenceHash',j.writer_evidence_hash,'cause',cause,'decidedAt',at_text);
 NEW.dispatch_id:=d.dispatch_id;NEW.body_json:=dreamecho_operations.routing_jcs_value(b);NEW.content_hash:=dreamecho_commerce.performance_account_raw_hash(NEW.body_json);NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER author_runtime_business_exclusion_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.author_runtime_business_exclusions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_runtime_business_exclusion();

CREATE FUNCTION dreamecho_operations.stage_author_runtime_business_exclusion(t text,p text,r text,o text,task text,id text,cause text)RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE raw text;h text;
BEGIN
 IF id!~'^de_decision_[0-9a-hjkmnp-tv-z]{26}$'OR octet_length(cause)NOT BETWEEN 2 AND 4096 THEN RAISE EXCEPTION 'Bounded typed business request required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.lock_author_runtime_business_prefix(t,p,r,o);
 IF EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o)THEN RETURN NULL;END IF;
 INSERT INTO dreamecho_operations.author_runtime_business_exclusions(tenant_id,principal_id,region,operation_id,task_id,exclusion_id,body_json)VALUES(t,p,r,o,task,id,cause);
 SELECT body_json,content_hash INTO raw,h FROM dreamecho_operations.author_runtime_business_exclusions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o;
 RETURN dreamecho_operations.routing_jcs_value(jsonb_build_object('body',raw::jsonb,'contentHash',h));
END $$;

CREATE FUNCTION dreamecho_operations.require_author_runtime_business_negative(t text,p text,r text,o text)RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE x dreamecho_operations.author_runtime_business_exclusions%ROWTYPE;b jsonb;
BEGIN
 PERFORM dreamecho_operations.require_author_execution_identity(t,p,r,o);
 SELECT * INTO x FROM dreamecho_operations.author_runtime_business_exclusions WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF x.creation_xid IS DISTINCT FROM pg_current_xact_id()THEN RAISE EXCEPTION 'Actual same-XID business exclusion required' USING ERRCODE='42501';END IF;
 b:=x.body_json::jsonb;
 IF b->'cause'->>'kind'='user_cancelled'THEN PERFORM dreamecho_commerce.require_performance_operation_actor(t,p,r,(b->'cause'->>'sessionEpoch')::bigint,(b->'cause'->>'authorizationVersion')::bigint,b->'cause'->>'subjectExpiresAt');END IF;
 RETURN x.content_hash;
END $$;

CREATE FUNCTION dreamecho_operations.close_author_runtime_business_exclusion()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE x dreamecho_operations.author_runtime_business_exclusions%ROWTYPE;j dreamecho_operations.author_execution_tasks%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;term dreamecho_commerce.performance_terminal_receipts%ROWTYPE;b jsonb;cause jsonb;
BEGIN
 SELECT * INTO x FROM dreamecho_operations.author_runtime_business_exclusions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 PERFORM dreamecho_operations.require_author_runtime_business_negative(x.tenant_id,x.principal_id,x.region,x.operation_id);
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=x.tenant_id AND principal_id=x.principal_id AND region=x.region AND operation_id=x.operation_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=x.tenant_id AND principal_id=x.principal_id AND region=x.region AND operation_id=x.operation_id;
 SELECT * INTO term FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=x.tenant_id AND principal_id=x.principal_id AND region=x.region AND operation_id=x.operation_id AND content_hash=x.terminal_hash;
 b:=x.body_json::jsonb;cause:=b->'cause';
 IF x.terminal_hash IS NULL OR term.creation_xid IS DISTINCT FROM pg_current_xact_id()OR term.terminal_kind IS DISTINCT FROM'aborted'OR term.decision_id IS DISTINCT FROM x.exclusion_id OR term.evidence_json::jsonb->'negative'->>'exclusionHash'IS DISTINCT FROM x.content_hash
 OR j.task_id IS DISTINCT FROM x.task_id OR j.state IS DISTINCT FROM'DONE'OR j.terminal_hash IS DISTINCT FROM x.terminal_hash OR j.task_version IS DISTINCT FROM(b->>'beforeTaskVersion')::bigint+1 OR j.local_authorization_hash IS NOT NULL OR j.local_completion_hash IS NOT NULL
 OR c.business_outcome IS DISTINCT FROM'ABORTED'OR c.terminal_hash IS DISTINCT FROM x.terminal_hash OR c.control_version IS DISTINCT FROM(b->>'beforeControlVersion')::bigint+1 OR c.fence IS DISTINCT FROM(b->>'nextFence')::bigint
 OR EXISTS(SELECT 1 FROM dreamecho_content.generation_sources g WHERE g.tenant_id=x.tenant_id AND g.principal_id=x.principal_id AND g.region=x.region AND g.operation_id=x.operation_id AND g.source_kind='RESULT'AND g.creation_xid=pg_current_xact_id())
 OR EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_events z WHERE z.tenant_id=x.tenant_id AND z.principal_id=x.principal_id AND z.region=x.region AND z.operation_id=x.operation_id)
 THEN RAISE EXCEPTION 'Business exclusion, original financial release and DONE must be one transaction' USING ERRCODE='23514';END IF;
 IF cause->>'kind'='user_cancelled'AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_cancellation_decisions z WHERE z.tenant_id=x.tenant_id AND z.principal_id=x.principal_id AND z.region=x.region AND z.operation_id=x.operation_id AND z.idempotency_key=cause->>'cancellationCommandKey'AND z.request_fingerprint=cause->>'cancellationRequestFingerprint'AND z.creation_xid=pg_current_xact_id()AND z.decision_json::jsonb->'terminal'->'metadata'->>'contentHash'=x.terminal_hash)THEN RAISE EXCEPTION 'Actual current AUTHOR cancellation original required' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER author_runtime_business_exclusion_closed AFTER INSERT OR UPDATE ON dreamecho_operations.author_runtime_business_exclusions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_author_runtime_business_exclusion();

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
  IF(to_jsonb(NEW)->>'terminal_kind')='aborted'OR(to_jsonb(NEW)->>'business_outcome')='ABORTED'THEN
   h:=dreamecho_operations.require_author_runtime_business_negative(NEW.tenant_id,NEW.principal_id,NEW.region,o);
   IF TG_TABLE_NAME='performance_terminal_receipts'AND(to_jsonb(NEW)->>'evidence_json')::jsonb->'negative'->>'exclusionHash'IS DISTINCT FROM h THEN RAISE EXCEPTION 'Terminal must bind actual business exclusion' USING ERRCODE='23514';END IF;
   RETURN NEW;
  END IF;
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
 IF c.business_outcome='ABORTED'AND EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=j.tenant_id AND d.principal_id=j.principal_id AND d.region=j.region AND d.operation_id=j.operation_id)THEN
  IF au.event_id IS NOT NULL OR co.event_id IS NOT NULL OR ex.exclusion_id IS NOT NULL THEN RAISE EXCEPTION 'External business closure cannot claim LOCAL/zero-send' USING ERRCODE='23514';END IF;
  PERFORM dreamecho_operations.require_author_runtime_business_negative(j.tenant_id,j.principal_id,j.region,j.operation_id);RETURN NULL;
 END IF;
 IF c.business_outcome='COMMITTED'AND EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=j.tenant_id AND d.principal_id=j.principal_id AND d.region=j.region AND d.operation_id=j.operation_id)THEN
  IF au.event_id IS NOT NULL OR co.event_id IS NOT NULL OR ex.exclusion_id IS NOT NULL THEN RAISE EXCEPTION 'External closure cannot claim LOCAL/exclusion evidence' USING ERRCODE='23514';END IF;
  PERFORM dreamecho_operations.require_author_runtime_completed_claim(j.tenant_id,j.principal_id,j.region,j.operation_id);RETURN NULL;
 END IF;
 IF au.event_id IS NOT NULL AND(j.state<>'DONE' OR c.business_outcome<>'COMMITTED' OR co.event_id IS NULL OR au.creation_xid<>pg_current_xact_id() OR co.creation_xid<>au.creation_xid OR j.local_authorization_hash IS DISTINCT FROM au.binding_hash OR j.local_completion_hash IS DISTINCT FROM co.binding_hash OR co.terminal_hash IS DISTINCT FROM c.terminal_hash OR ex.exclusion_id IS NOT NULL)THEN RAISE EXCEPTION 'Local consume/result/funds/job completion are one transaction' USING ERRCODE='23514';END IF;
 IF au.event_id IS NOT NULL THEN PERFORM dreamecho_operations.require_author_execution_claim_or_closure(j.tenant_id,j.principal_id,j.region,j.operation_id);END IF;
 IF c.business_outcome='COMMITTED' AND au.event_id IS NULL OR co.event_id IS NOT NULL AND au.event_id IS NULL OR ex.exclusion_id IS NOT NULL AND(j.state<>'DONE' OR c.business_outcome<>'ABORTED' OR ex.creation_xid<>pg_current_xact_id() OR j.local_authorization_hash IS NOT NULL)THEN RAISE EXCEPTION 'Exact local positive or excluded negative closure required' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;

REVOKE ALL ON FUNCTION dreamecho_operations.lock_author_runtime_business_prefix(text,text,text,text),dreamecho_operations.guard_author_runtime_business_exclusion(),dreamecho_operations.stage_author_runtime_business_exclusion(text,text,text,text,text,text,text),dreamecho_operations.require_author_runtime_business_negative(text,text,text,text),dreamecho_operations.close_author_runtime_business_exclusion()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.lock_author_runtime_business_prefix(text,text,text,text),dreamecho_operations.guard_author_runtime_business_exclusion(),dreamecho_operations.stage_author_runtime_business_exclusion(text,text,text,text,text,text,text),dreamecho_operations.require_author_runtime_business_negative(text,text,text,text),dreamecho_operations.close_author_runtime_business_exclusion()TO dreamecho_core;
RESET ROLE;
