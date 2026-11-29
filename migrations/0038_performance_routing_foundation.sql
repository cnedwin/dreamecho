-- Private AUTHOR routing metadata foundation. No Runtime sender is installed.
-- Existing generation, wallet, quota, world and dispatch originals are unchanged.
-- Normative private DTOs and exact hash/clock policies: canonical
-- contracts/json-schema/dreamecho.schema.json, Routing*V1 x-dreamecho-policy.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_operations.performance_provider_deployments (
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 deployment_id dreamecho_identity.opaque_id NOT NULL,revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 configuration_hash dreamecho_identity.digest NOT NULL,physical_binding_hash dreamecho_identity.digest NOT NULL,
 authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(authorization_version>0),
 is_current boolean NOT NULL,active boolean NOT NULL,
 execution_login name NOT NULL,
 deployment_kind text NOT NULL CHECK(deployment_kind IN('provider','protocol_fixture')),
 capabilities text[] NOT NULL CHECK(cardinality(capabilities)BETWEEN 1 AND 2 AND capabilities<@ARRAY['ugc_text','ugc_tags']),
 max_in_flight integer NOT NULL CHECK(max_in_flight BETWEEN 1 AND 1024),
 registry_json text NOT NULL CHECK(octet_length(registry_json)BETWEEN 2 AND 32768),
 registered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,region,deployment_id,revision)
);
CREATE UNIQUE INDEX performance_deployment_current ON dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id)WHERE is_current;
CREATE UNIQUE INDEX performance_deployment_physical_identity ON dreamecho_operations.performance_provider_deployments(tenant_id,region,physical_binding_hash)WHERE revision=1;

CREATE TABLE dreamecho_operations.performance_circuit_controls (
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,capability text NOT NULL CHECK(capability IN('ugc_text','ugc_tags')),
 deployment_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),circuit_generation dreamecho_identity.safe_counter NOT NULL CHECK(circuit_generation>0),
 state text NOT NULL CHECK(state IN('closed','open','half_open','probe_resolution_pending')),
 failure_samples jsonb NOT NULL DEFAULT '[]',incident jsonb,probe jsonb,
 evaluated_at timestamptz NOT NULL DEFAULT clock_timestamp(),latest_event_hash dreamecho_identity.digest,
 identity_revision bigint NOT NULL DEFAULT 1 CHECK(identity_revision=1),
 PRIMARY KEY(tenant_id,region,capability,deployment_id),
 FOREIGN KEY(tenant_id,region,deployment_id,identity_revision)REFERENCES dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id,revision),
 CHECK(jsonb_typeof(failure_samples)='array'AND jsonb_array_length(failure_samples)<=10),
 CHECK((state='closed'AND incident IS NULL AND probe IS NULL)OR(state='open'AND incident IS NOT NULL AND probe IS NULL)OR(state IN('half_open','probe_resolution_pending')AND incident IS NOT NULL AND probe IS NOT NULL))
);

CREATE TABLE dreamecho_operations.performance_route_attempts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,attempt_id dreamecho_identity.opaque_id NOT NULL,
 logical_step_id dreamecho_identity.opaque_id NOT NULL,attempt_number integer NOT NULL CHECK(attempt_number BETWEEN 1 AND 2),
 attempt_fence dreamecho_identity.safe_counter NOT NULL CHECK(attempt_fence>0),
 original_family text NOT NULL DEFAULT 'performance_routing_attempt'CHECK(original_family='performance_routing_attempt'),
 command_idempotency_key text NOT NULL,request_fingerprint dreamecho_identity.digest NOT NULL,
 dispatch_id dreamecho_identity.opaque_id NOT NULL,provider_call_id dreamecho_identity.opaque_id NOT NULL,
 consumption_operation_id dreamecho_identity.opaque_id NOT NULL,provider_idempotency_key text NOT NULL,
 capability text NOT NULL CHECK(capability IN('ugc_text','ugc_tags')),offer_key text NOT NULL,selected_model_key text NOT NULL,
 deployment_id dreamecho_identity.opaque_id NOT NULL,deployment_revision dreamecho_identity.safe_counter NOT NULL,
 deployment_authorization_version dreamecho_identity.safe_counter NOT NULL,
 circuit_generation dreamecho_identity.safe_counter NOT NULL CHECK(circuit_generation>0),
 budget_kind text NOT NULL CHECK(budget_kind IN('normal','extra')),
 frozen_selection_json text NOT NULL CHECK(octet_length(frozen_selection_json)BETWEEN 2 AND 262144),
 frozen_selection_hash dreamecho_identity.digest NOT NULL,
 request_json text NOT NULL CHECK(octet_length(request_json)BETWEEN 2 AND 294912),
 original_json text NOT NULL CHECK(octet_length(original_json)BETWEEN 2 AND 32768),content_hash dreamecho_identity.digest NOT NULL,
 retry_not_before_at timestamptz NOT NULL,effective_deadline_at timestamptz NOT NULL,
 probe_id dreamecho_identity.opaque_id,consumed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id,attempt_id),
 UNIQUE(tenant_id,principal_id,region,original_family,command_idempotency_key),
 UNIQUE(tenant_id,principal_id,region,operation_id,logical_step_id,attempt_number),
 UNIQUE(dispatch_id),UNIQUE(provider_call_id),UNIQUE(consumption_operation_id),
 UNIQUE(tenant_id,region,deployment_id,provider_idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_commerce.performance_operation_controls,
 FOREIGN KEY(tenant_id,region,deployment_id,deployment_revision)REFERENCES dreamecho_operations.performance_provider_deployments,
 FOREIGN KEY(tenant_id,region,capability,deployment_id)REFERENCES dreamecho_operations.performance_circuit_controls
);

CREATE TABLE dreamecho_operations.performance_circuit_probe_leases (
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,capability text NOT NULL,deployment_id dreamecho_identity.opaque_id NOT NULL,
 probe_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,attempt_id dreamecho_identity.opaque_id NOT NULL,
 circuit_generation dreamecho_identity.safe_counter NOT NULL CHECK(circuit_generation>0),probe_fence dreamecho_identity.safe_counter NOT NULL CHECK(probe_fence>0),
 state text NOT NULL CHECK(state IN('consumed_pending','resolved','excluded_unsent')),
 claimed_at timestamptz NOT NULL,lease_until timestamptz NOT NULL,
 resolution_evidence_hash dreamecho_identity.digest,
 PRIMARY KEY(tenant_id,region,capability,deployment_id,probe_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,attempt_id)REFERENCES dreamecho_operations.performance_route_attempts,
 CHECK(lease_until>claimed_at),CHECK((state='consumed_pending')=(resolution_evidence_hash IS NULL))
);
CREATE UNIQUE INDEX performance_one_unresolved_probe ON dreamecho_operations.performance_circuit_probe_leases(tenant_id,region,capability,deployment_id)WHERE state='consumed_pending';

CREATE TABLE dreamecho_operations.performance_attempt_consumptions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,attempt_id dreamecho_identity.opaque_id NOT NULL,
 consumption_operation_id dreamecho_identity.opaque_id NOT NULL,
 normal_used_after integer NOT NULL CHECK(normal_used_after BETWEEN 0 AND 4),extra_used_after integer NOT NULL CHECK(extra_used_after BETWEEN 0 AND 1),
 budget_version dreamecho_identity.digest NOT NULL,consumed_at timestamptz NOT NULL,
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id,attempt_id),UNIQUE(consumption_operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,attempt_id)REFERENCES dreamecho_operations.performance_route_attempts
);

CREATE TABLE dreamecho_operations.performance_attempt_outcomes (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,attempt_id dreamecho_identity.opaque_id NOT NULL,evidence_id dreamecho_identity.opaque_id NOT NULL,
 execution_knowledge text NOT NULL CHECK(execution_knowledge IN('not_sent','rejected_not_executed','executed','unknown')),
 output_state text NOT NULL CHECK(output_state IN('none','partial','complete','unknown')),
 evidence_json text NOT NULL CHECK(octet_length(evidence_json)BETWEEN 2 AND 16384),evidence_hash dreamecho_identity.digest NOT NULL,
 trusted_terminal boolean NOT NULL DEFAULT false,verification_kind text NOT NULL DEFAULT'unverified'CHECK(verification_kind IN('unverified','protocol_fixture_terminal')),
 first_verified_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id,evidence_id),
 UNIQUE(tenant_id,principal_id,region,operation_id,attempt_id,evidence_hash),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,attempt_id)REFERENCES dreamecho_operations.performance_route_attempts
);

CREATE TABLE dreamecho_operations.performance_circuit_events (
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,capability text NOT NULL,deployment_id dreamecho_identity.opaque_id NOT NULL,
 event_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 attempt_id dreamecho_identity.opaque_id NOT NULL,evidence_id dreamecho_identity.opaque_id NOT NULL,
 circuit_generation dreamecho_identity.safe_counter NOT NULL CHECK(circuit_generation>0),
 classification text NOT NULL CHECK(classification IN('provider_success','provider_transient_failure','provider_transport_timeout','provider_outcome_unknown','caller_invalid','source_denied','user_cancelled')),
 event_json text NOT NULL CHECK(octet_length(event_json)BETWEEN 2 AND 8192),event_hash dreamecho_identity.digest NOT NULL,
 counts_provider_failure boolean NOT NULL DEFAULT false,applies_to_current_generation boolean NOT NULL DEFAULT false,
 first_verified_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,region,capability,deployment_id,event_id),
 UNIQUE(tenant_id,principal_id,region,operation_id,evidence_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,evidence_id)REFERENCES dreamecho_operations.performance_attempt_outcomes,
 FOREIGN KEY(tenant_id,region,capability,deployment_id)REFERENCES dreamecho_operations.performance_circuit_controls
);
CREATE UNIQUE INDEX performance_one_failure_sample_per_call ON dreamecho_operations.performance_circuit_events(tenant_id,principal_id,region,operation_id,attempt_id)WHERE counts_provider_failure;

DO $routing_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['performance_provider_deployments','performance_circuit_controls','performance_route_attempts','performance_circuit_probe_leases','performance_attempt_consumptions','performance_attempt_outcomes','performance_circuit_events']LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery,dreamecho_core',n);
 END LOOP;
END $routing_rls$;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.guard_routing_attempt_original()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE req jsonb;f jsonb;j jsonb;b jsonb;binding jsonb;ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;reg dreamecho_operations.performance_provider_deployments%ROWTYPE;h dreamecho_operations.performance_circuit_controls%ROWTYPE;clock_text text;proof jsonb;fp text;
BEGIN
 PERFORM dreamecho_operations.routing_canonical_json(NEW.request_json,294912);PERFORM dreamecho_operations.routing_canonical_json(NEW.original_json,32768);PERFORM dreamecho_operations.routing_canonical_json(NEW.frozen_selection_json,262144);
 req:=NEW.request_json::jsonb;f:=NEW.frozen_selection_json::jsonb;j:=NEW.original_json::jsonb;b:=j->'body';binding:=b->'binding';
 IF req IS DISTINCT FROM nullif(current_setting('dreamecho.routing.request',true),'')::jsonb THEN RAISE EXCEPTION 'Exact statement operation request required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_require_worker(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,binding->'authority');
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO reg FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND deployment_id=NEW.deployment_id AND revision=NEW.deployment_revision FOR SHARE;
 SELECT * INTO h FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND capability=NEW.capability AND deployment_id=NEW.deployment_id;
 fp:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_attempt.admit.v1','request',req-'commandIdempotencyKey')));
 IF dreamecho_commerce.performance_account_closed(j,ARRAY['body','contentHash'])IS NOT TRUE OR dreamecho_commerce.performance_account_closed(b,ARRAY['binding','budgetAfterConsume','probeLease','consumedAt'])IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(binding,ARRAY['schemaVersion','scope','anchor','commandIdempotencyKey','attemptId','logicalStepId','attemptNumber','attemptFence','dispatchId','providerCallId','consumptionOperationId','providerIdempotencyKey','selectedModelKey','selectedDeployment','frozenSelectionHash','requestFingerprint','authority','budgetKind','effectiveDeadlineAt','retryNotBeforeAt'])IS NOT TRUE
 OR req->'scope'IS DISTINCT FROM jsonb_build_object('tenantId',NEW.tenant_id,'principalId',NEW.principal_id,'region',NEW.region)
 OR req->'anchor'->>'operationId'IS DISTINCT FROM NEW.operation_id OR req->'anchor'->>'admissionContentHash'IS DISTINCT FROM ad.content_hash OR req->'anchor'->>'admissionRequestFingerprint'IS DISTINCT FROM ad.request_fingerprint
 OR req->'anchor'->'inputSource'IS DISTINCT FROM jsonb_build_object('ownerScopeHash',ad.owner_scope_hash,'sourceId',ad.input_source_id,'sourceRevision',ad.input_source_revision,'contentHash',ad.input_hash)
 OR f IS DISTINCT FROM req->'frozenSelection'OR binding->'scope'IS DISTINCT FROM req->'scope'OR binding->'anchor'IS DISTINCT FROM req->'anchor'OR binding->'authority'IS DISTINCT FROM req->'expectedAuthority'
 OR(NEW.command_idempotency_key,NEW.attempt_id,NEW.logical_step_id,NEW.dispatch_id,NEW.provider_call_id,NEW.consumption_operation_id,NEW.provider_idempotency_key)IS DISTINCT FROM(req->>'commandIdempotencyKey',req->>'attemptId',req->>'logicalStepId',req->>'dispatchId',req->>'providerCallId',req->>'consumptionOperationId',req->>'providerIdempotencyKey')
 OR(NEW.attempt_number,NEW.attempt_fence,NEW.selected_model_key,NEW.request_fingerprint,NEW.frozen_selection_hash,NEW.budget_kind)IS DISTINCT FROM((binding->>'attemptNumber')::integer,(binding->>'attemptFence')::bigint,binding->>'selectedModelKey',binding->>'requestFingerprint',binding->>'frozenSelectionHash',binding->>'budgetKind')
 OR NEW.request_fingerprint IS DISTINCT FROM fp OR NEW.frozen_selection_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(NEW.frozen_selection_json)
 OR j->>'contentHash'IS DISTINCT FROM NEW.content_hash OR NEW.content_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_attempt.original.v1','body',b)))
 OR NEW.effective_deadline_at IS DISTINCT FROM(binding->>'effectiveDeadlineAt')::timestamptz OR NEW.retry_not_before_at IS DISTINCT FROM(binding->>'retryNotBeforeAt')::timestamptz
 OR reg.active IS NOT TRUE OR reg.is_current IS NOT TRUE OR reg.deployment_kind IS DISTINCT FROM'protocol_fixture'OR reg.authorization_version IS DISTINCT FROM NEW.deployment_authorization_version
 OR binding->'selectedDeployment'->'deployment'IS DISTINCT FROM reg.registry_json::jsonb OR c.business_outcome IS DISTINCT FROM'OPEN'OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL
 OR h.circuit_generation IS DISTINCT FROM NEW.circuit_generation OR h.state NOT IN('closed','open')
 OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(f->'orderedModels')v WHERE v->'deployment'=binding->'selectedDeployment'AND v->'model'->>'key'=NEW.selected_model_key)
 OR NOT dreamecho_operations.routing_id(req->'attemptId','routeattempt')OR NOT dreamecho_operations.routing_id(req->'logicalStepId','step')OR NOT dreamecho_operations.routing_id(req->'dispatchId','dispatch')OR NOT dreamecho_operations.routing_id(req->'providerCallId','providercall')OR NOT dreamecho_operations.routing_id(req->'consumptionOperationId','operation')
 THEN RAISE EXCEPTION 'Exact immutable actual admission, selected fixture, IDs and hashes required' USING ERRCODE='23514';END IF;
 IF dreamecho_operations.routing_deployment_in_flight(NEW.tenant_id,NEW.region,NEW.deployment_id)>=reg.max_in_flight THEN RAISE EXCEPTION 'Actual shared physical capacity exhausted' USING ERRCODE='55000';END IF;
 -- A raw INSERT cannot choose the durable first-consumption timestamp.
 NEW.consumed_at:=clock_timestamp();NEW.creation_xid:=pg_current_xact_id();clock_text:=to_char(NEW.consumed_at AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"');b:=jsonb_set(b,'{consumedAt}',to_jsonb(clock_text));
 IF NEW.probe_id IS NOT NULL THEN proof:=b->'probeLease';proof:=jsonb_set(proof,'{claimedAt}',to_jsonb(clock_text));proof:=jsonb_set(proof,'{leaseUntil}',to_jsonb(dreamecho_operations.routing_ns_timestamp(least(dreamecho_commerce.performance_account_timestamp_ns(binding->>'effectiveDeadlineAt'),extract(epoch FROM NEW.consumed_at)*1000000000+(f->'route'->>'halfOpenLeaseSeconds')::numeric*1000000000))));b:=jsonb_set(b,'{probeLease}',proof);END IF;
 NEW.content_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_attempt.original.v1','body',b)));NEW.original_json:=dreamecho_operations.routing_jcs_value(jsonb_build_object('body',b,'contentHash',NEW.content_hash));RETURN NEW;
END $$;
CREATE TRIGGER routing_attempt_original_guard BEFORE INSERT ON dreamecho_operations.performance_route_attempts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_routing_attempt_original();
CREATE FUNCTION dreamecho_operations.close_routing_attempt()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_operations.performance_route_attempts%ROWTYPE;c dreamecho_operations.performance_attempt_consumptions%ROWTYPE;reg dreamecho_operations.performance_provider_deployments%ROWTYPE;b jsonb;normal_count integer;extra_count integer;total integer;model jsonb;now_ns numeric;
BEGIN
 SELECT * INTO a FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND attempt_id=NEW.attempt_id;
 SELECT * INTO c FROM dreamecho_operations.performance_attempt_consumptions WHERE tenant_id=a.tenant_id AND principal_id=a.principal_id AND region=a.region AND operation_id=a.operation_id AND attempt_id=a.attempt_id;
 b:=a.original_json::jsonb->'body';PERFORM dreamecho_operations.routing_require_worker(a.tenant_id,a.principal_id,a.region,a.operation_id,b->'binding'->'authority');
 SELECT count(*),count(*)FILTER(WHERE budget_kind='normal'AND attempt_number<=a.attempt_number),count(*)FILTER(WHERE budget_kind='extra'AND attempt_number<=a.attempt_number)INTO total,normal_count,extra_count FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=a.tenant_id AND principal_id=a.principal_id AND region=a.region AND operation_id=a.operation_id;
 IF a.attempt_id IS NULL OR c.attempt_id IS NULL OR total>2 OR normal_count>4 OR extra_count>1 OR a.attempt_number>total
 OR(c.creation_xid,c.consumption_operation_id,c.consumed_at,c.normal_used_after,c.extra_used_after,c.budget_version)IS DISTINCT FROM(a.creation_xid,a.consumption_operation_id,a.consumed_at,normal_count,extra_count,b->'budgetAfterConsume'->>'budgetVersion')
 OR b->'budgetAfterConsume'IS DISTINCT FROM jsonb_build_object('normalLimit',4,'extraLimit',1,'normalUsed',normal_count,'extraUsed',extra_count,'budgetVersion',dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_budget.v1','anchor',b->'binding'->'anchor','normalLimit',4,'extraLimit',1,'normalUsed',normal_count,'extraUsed',extra_count))))
 OR(a.probe_id IS NULL)IS DISTINCT FROM(b->'probeLease'='null'::jsonb)
 OR(a.probe_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_circuit_probe_leases p WHERE p.tenant_id=a.tenant_id AND p.principal_id=a.principal_id AND p.region=a.region AND p.operation_id=a.operation_id AND p.attempt_id=a.attempt_id AND p.probe_id=a.probe_id))THEN RAISE EXCEPTION 'Attempt, exact budget consumption and optional probe must close atomically' USING ERRCODE='23514';END IF;
 SELECT * INTO reg FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=a.tenant_id AND region=a.region AND deployment_id=a.deployment_id AND revision=a.deployment_revision;
 SELECT value->'model'INTO model FROM jsonb_array_elements(a.frozen_selection_json::jsonb->'orderedModels')WHERE value->'model'->>'key'=a.selected_model_key;
 now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 IF reg.active IS NOT TRUE OR reg.is_current IS NOT TRUE OR reg.authorization_version<>a.deployment_authorization_version OR now_ns+(model->>'requestTimeoutMs')::numeric*1000000>dreamecho_commerce.performance_account_timestamp_ns(b->'binding'->>'effectiveDeadlineAt')OR now_ns<dreamecho_commerce.performance_account_timestamp_ns(b->'binding'->>'retryNotBeforeAt')THEN RAISE EXCEPTION 'Original live deadline, backoff and registry authorization at commit required' USING ERRCODE='42501';END IF;RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER routing_attempt_closed AFTER INSERT ON dreamecho_operations.performance_route_attempts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_routing_attempt();
CREATE CONSTRAINT TRIGGER routing_consumption_closed AFTER INSERT ON dreamecho_operations.performance_attempt_consumptions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_routing_attempt();
CREATE CONSTRAINT TRIGGER routing_probe_closed AFTER INSERT ON dreamecho_operations.performance_circuit_probe_leases DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_routing_attempt();
REVOKE ALL ON FUNCTION dreamecho_operations.guard_routing_attempt_original(),dreamecho_operations.close_routing_attempt()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.guard_routing_attempt_original(),dreamecho_operations.close_routing_attempt()TO dreamecho_core;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.guard_routing_probe()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_operations.performance_route_attempts%ROWTYPE;proof jsonb;
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Probe originals cannot be deleted' USING ERRCODE='23514';END IF;
 SELECT * INTO a FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND attempt_id=NEW.attempt_id;proof:=a.original_json::jsonb->'body'->'probeLease';
 IF TG_OP='INSERT'THEN
  IF a.creation_xid IS DISTINCT FROM pg_current_xact_id()OR NEW.state<>'consumed_pending'OR NEW.resolution_evidence_hash IS NOT NULL
  OR(NEW.probe_id,NEW.capability,NEW.deployment_id,NEW.circuit_generation,NEW.probe_fence,NEW.claimed_at,NEW.lease_until)IS DISTINCT FROM(proof->>'probeId',a.capability,a.deployment_id,(proof->>'circuitGeneration')::bigint,(proof->>'probeFence')::bigint,(proof->>'claimedAt')::timestamptz,(proof->>'leaseUntil')::timestamptz)
  THEN RAISE EXCEPTION 'Exact probe and consumption must commit in one transaction' USING ERRCODE='23514';END IF;
 ELSE
  IF pg_trigger_depth()<=1 OR(to_jsonb(NEW)-ARRAY['state','resolution_evidence_hash'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['state','resolution_evidence_hash'])OR OLD.state<>'consumed_pending'OR NEW.state NOT IN('resolved','excluded_unsent')
  OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e JOIN dreamecho_operations.performance_circuit_events v ON v.tenant_id=e.tenant_id AND v.principal_id=e.principal_id AND v.region=e.region AND v.operation_id=e.operation_id AND v.evidence_id=e.evidence_id WHERE e.tenant_id=a.tenant_id AND e.principal_id=a.principal_id AND e.region=a.region AND e.operation_id=a.operation_id AND e.attempt_id=a.attempt_id AND e.evidence_hash=NEW.resolution_evidence_hash AND e.trusted_terminal AND v.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Exact trusted current-probe event resolution required; lease time is not exclusion' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER routing_probe_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.performance_circuit_probe_leases FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_routing_probe();
CREATE FUNCTION dreamecho_operations.project_routing_probe_claim()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE h dreamecho_operations.performance_circuit_controls%ROWTYPE;a dreamecho_operations.performance_route_attempts%ROWTYPE;
BEGIN
 SELECT * INTO h FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND capability=NEW.capability AND deployment_id=NEW.deployment_id;
 SELECT * INTO a FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND attempt_id=NEW.attempt_id;
 IF h.state<>'open'OR h.circuit_generation<>NEW.circuit_generation OR NEW.probe_fence<>h.revision+1 OR(h.incident->>'cooldownUntil')::timestamptz>clock_timestamp()OR NEW.lease_until<=clock_timestamp()THEN RAISE EXCEPTION 'Current elapsed incident and exact single probe fence required' USING ERRCODE='23514';END IF;
 UPDATE dreamecho_operations.performance_circuit_controls SET state='half_open',revision=revision+1,probe=a.original_json::jsonb->'body'->'probeLease',evaluated_at=clock_timestamp()WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND capability=NEW.capability AND deployment_id=NEW.deployment_id;RETURN NULL;
END $$;
CREATE TRIGGER routing_probe_projection AFTER INSERT ON dreamecho_operations.performance_circuit_probe_leases FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.project_routing_probe_claim();
CREATE POLICY routing_probe_update ON dreamecho_operations.performance_circuit_probe_leases FOR UPDATE TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_commerce.performance_operation_controls c WHERE c.tenant_id=performance_circuit_probe_leases.tenant_id AND c.principal_id=performance_circuit_probe_leases.principal_id AND c.region=performance_circuit_probe_leases.region AND c.operation_id=performance_circuit_probe_leases.operation_id AND c.assigned_service_login::text=session_user::text))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT UPDATE ON dreamecho_operations.performance_circuit_probe_leases TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.guard_routing_probe(),dreamecho_operations.project_routing_probe_claim()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.guard_routing_probe(),dreamecho_operations.project_routing_probe_claim()TO dreamecho_core;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.guard_routing_health_event()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_operations.performance_route_attempts%ROWTYPE;e dreamecho_operations.performance_attempt_outcomes%ROWTYPE;h dreamecho_operations.performance_circuit_controls%ROWTYPE;j jsonb;existing_time timestamptz;first_call_time timestamptz;now_at timestamptz;
BEGIN
 SELECT * INTO e FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND evidence_id=NEW.evidence_id;
 SELECT * INTO a FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=e.tenant_id AND principal_id=e.principal_id AND region=e.region AND operation_id=e.operation_id AND attempt_id=e.attempt_id;
 IF e.evidence_id IS NULL OR(NEW.attempt_id,NEW.capability,NEW.deployment_id,NEW.circuit_generation)IS DISTINCT FROM(a.attempt_id,a.capability,a.deployment_id,a.circuit_generation)OR NOT dreamecho_operations.routing_id(to_jsonb(NEW.event_id::text),'operation')OR NOT dreamecho_operations.routing_id(to_jsonb(NEW.evidence_id::text),'operation')THEN RAISE EXCEPTION 'Exact actual attempt/evidence/health event binding required' USING ERRCODE='23514';END IF;
 IF(NEW.classification='provider_success'AND(e.execution_knowledge<>'executed'OR e.output_state<>'complete'OR NOT e.trusted_terminal))
 OR(NEW.classification='provider_transient_failure'AND(NOT e.trusted_terminal OR(e.execution_knowledge='executed'AND e.output_state='complete')))
 OR(NEW.classification='provider_transport_timeout'AND(e.execution_knowledge<>'not_sent'OR NOT e.trusted_terminal))
 OR(NEW.classification='provider_outcome_unknown'AND e.execution_knowledge<>'unknown')THEN RAISE EXCEPTION 'Verified terminal classification required; generic timeout/FAILED/UNKNOWN never counts' USING ERRCODE='23514';END IF;
 SELECT * INTO h FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=a.tenant_id AND region=a.region AND capability=a.capability AND deployment_id=a.deployment_id;
 SELECT first_verified_at INTO existing_time FROM dreamecho_operations.performance_circuit_events WHERE tenant_id=a.tenant_id AND principal_id=a.principal_id AND region=a.region AND operation_id=a.operation_id AND attempt_id=a.attempt_id AND counts_provider_failure LIMIT 1;
 -- The sample clock belongs to the actual call, not whichever evidence is
 -- projected first. UNKNOWN and successful terminal receipts are excluded.
 -- Equivalent later terminal receipts cannot refresh eligibility/cooldown.
 SELECT min(v.first_verified_at)INTO first_call_time FROM dreamecho_operations.performance_attempt_outcomes v WHERE v.tenant_id=a.tenant_id AND v.principal_id=a.principal_id AND v.region=a.region AND v.operation_id=a.operation_id AND v.attempt_id=a.attempt_id AND v.trusted_terminal AND(v.execution_knowledge IN('not_sent','rejected_not_executed')OR(v.execution_knowledge='executed'AND v.output_state IN('none','partial')));
 NEW.applies_to_current_generation:=(a.circuit_generation=h.circuit_generation);NEW.counts_provider_failure:=NEW.applies_to_current_generation AND existing_time IS NULL AND e.trusted_terminal AND NEW.classification IN('provider_transient_failure','provider_transport_timeout');
 NEW.creation_xid:=pg_current_xact_id();NEW.first_verified_at:=coalesce(existing_time,first_call_time,e.first_verified_at);now_at:=clock_timestamp();
 j:=jsonb_build_object('schemaVersion','1','identity',a.original_json::jsonb->'body'->'binding'->'selectedDeployment'->'identity','attemptId',a.attempt_id,'attemptContentHash',a.content_hash,'circuitGeneration',a.circuit_generation,'probeId',a.probe_id,'probeFence',a.original_json::jsonb->'body'->'probeLease'->'probeFence','classification',NEW.classification,'executionEvidenceHash',e.evidence_hash,'observedAt',to_char(now_at AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),'evidenceId',NEW.evidence_id,'eventId',NEW.event_id,'firstVerifiedAt',to_char(NEW.first_verified_at AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'));
 NEW.event_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_health_event.v1','event',j)));NEW.event_json:=dreamecho_operations.routing_jcs_value(j||jsonb_build_object('contentHash',NEW.event_hash));RETURN NEW;
END $$;
CREATE TRIGGER routing_health_event_guard BEFORE INSERT ON dreamecho_operations.performance_circuit_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_routing_health_event();
CREATE FUNCTION dreamecho_operations.project_routing_health_event()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
<<health_projection>>
DECLARE h dreamecho_operations.performance_circuit_controls%ROWTYPE;a dreamecho_operations.performance_route_attempts%ROWTYPE;e dreamecho_operations.performance_attempt_outcomes%ROWTYPE;f jsonb;route jsonb;samples jsonb;trigger_samples jsonb;sample jsonb;incident jsonb;probe jsonb;next_state text;next_generation bigint;now_at timestamptz;window_start timestamptz;new_until timestamptz;route_hash text;trigger_hash text;exact_probe boolean;eligible boolean;must_open boolean:=false;
BEGIN
 IF NOT NEW.applies_to_current_generation THEN RETURN NULL;END IF;
 SELECT * INTO h FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND capability=NEW.capability AND deployment_id=NEW.deployment_id;
 SELECT * INTO a FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND attempt_id=NEW.attempt_id;
 SELECT * INTO e FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND evidence_id=NEW.evidence_id;
 f:=a.frozen_selection_json::jsonb;route:=f->'route';now_at:=(NEW.event_json::jsonb->>'observedAt')::timestamptz;window_start:=now_at-(route->>'failureWindowSeconds')::integer*interval'1 second';
 samples:=h.failure_samples;incident:=h.incident;probe:=h.probe;next_state:=h.state;next_generation:=h.circuit_generation;
 exact_probe:=a.probe_id IS NOT NULL AND h.state IN('half_open','probe_resolution_pending')AND h.probe->>'probeId'=a.probe_id AND(h.probe->>'circuitGeneration')::bigint=a.circuit_generation AND EXISTS(SELECT 1 FROM dreamecho_operations.performance_circuit_probe_leases l WHERE l.tenant_id=a.tenant_id AND l.principal_id=a.principal_id AND l.region=a.region AND l.operation_id=a.operation_id AND l.attempt_id=a.attempt_id AND l.probe_id=a.probe_id AND l.state='consumed_pending');
 IF NEW.counts_provider_failure THEN
  sample:=jsonb_build_object('providerCallId',a.provider_call_id,'evidenceId',NEW.evidence_id,'firstVerifiedAt',NEW.event_json::jsonb->'firstVerifiedAt','eventId',NEW.event_id,'circuitGeneration',NEW.circuit_generation,'executionEvidenceHash',e.evidence_hash);
  SELECT coalesce(jsonb_agg(v ORDER BY(v->>'firstVerifiedAt')::timestamptz,v->>'eventId'COLLATE"C"),'[]'::jsonb)INTO samples FROM(SELECT value v FROM jsonb_array_elements(samples||jsonb_build_array(sample))ORDER BY(value->>'firstVerifiedAt')::timestamptz DESC,value->>'eventId'COLLATE"C" DESC LIMIT 10)x;
 END IF;
 SELECT coalesce(jsonb_agg(value ORDER BY(value->>'firstVerifiedAt')::timestamptz,value->>'eventId'COLLATE"C"),'[]'::jsonb)INTO trigger_samples FROM jsonb_array_elements(samples)WHERE(value->>'firstVerifiedAt')::timestamptz BETWEEN window_start AND now_at;
 eligible:=NEW.counts_provider_failure AND NEW.first_verified_at BETWEEN window_start AND now_at;
 IF exact_probe AND e.trusted_terminal AND NEW.classification='provider_success'THEN next_state:='closed';next_generation:=h.circuit_generation+1;samples:='[]'::jsonb;incident:=NULL;probe:=NULL;
 ELSIF exact_probe AND e.execution_knowledge='unknown'THEN next_state:='probe_resolution_pending';
 ELSIF eligible AND((h.state='closed'AND jsonb_array_length(trigger_samples)>=(route->>'failureThreshold')::integer)OR exact_probe)THEN must_open:=true;
 ELSIF eligible AND h.state='open'THEN new_until:=NEW.first_verified_at+(route->>'cooldownSeconds')::integer*interval'1 second';incident:=jsonb_set(incident,'{cooldownUntil}',to_jsonb(to_char(greatest((incident->>'cooldownUntil')::timestamptz,new_until)AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')));
 ELSIF exact_probe AND e.trusted_terminal THEN next_state:='open';probe:=NULL;
 END IF;
 IF must_open THEN
  next_state:='open';next_generation:=h.circuit_generation+1;new_until:=NEW.first_verified_at+(route->>'cooldownSeconds')::integer*interval'1 second';IF h.incident IS NOT NULL THEN new_until:=greatest(new_until,(h.incident->>'cooldownUntil')::timestamptz);END IF;
  route_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(route));trigger_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_incident_trigger.v1','sourceGeneration',h.circuit_generation,'triggeringRouteHash',route_hash,'triggerSamples',trigger_samples)));
  incident:=jsonb_build_object('circuitGeneration',next_generation,'openedAt',NEW.event_json::jsonb->'observedAt','cooldownUntil',to_char(new_until AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),'triggeringRouteKey',route->'key','triggeringRouteHash',route_hash,'triggeringPolicyRef',f->'sourcePolicy','failureThreshold',route->'failureThreshold','failureWindowSeconds',route->'failureWindowSeconds','cooldownSeconds',route->'cooldownSeconds','triggerEvidenceHash',trigger_hash,'sourceGeneration',h.circuit_generation,'triggerSamples',trigger_samples);
  samples:='[]'::jsonb;probe:=NULL;
 END IF;
 IF exact_probe AND e.trusted_terminal THEN UPDATE dreamecho_operations.performance_circuit_probe_leases SET state=CASE WHEN e.execution_knowledge='not_sent'THEN'excluded_unsent'ELSE'resolved'END,resolution_evidence_hash=e.evidence_hash WHERE tenant_id=a.tenant_id AND region=a.region AND capability=a.capability AND deployment_id=a.deployment_id AND probe_id=a.probe_id;END IF;
 UPDATE dreamecho_operations.performance_circuit_controls SET revision=revision+1,circuit_generation=next_generation,state=next_state,failure_samples=samples,incident=health_projection.incident,probe=health_projection.probe,evaluated_at=now_at,latest_event_hash=NEW.event_hash WHERE tenant_id=h.tenant_id AND region=h.region AND capability=h.capability AND deployment_id=h.deployment_id;RETURN NULL;
END $$;
CREATE TRIGGER routing_health_projection AFTER INSERT ON dreamecho_operations.performance_circuit_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.project_routing_health_event();
CREATE FUNCTION dreamecho_operations.routing_fixture_health_event(t text,p text,r text,o text,eid text,id text,classification_key text)
RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE old dreamecho_operations.performance_circuit_events%ROWTYPE;a dreamecho_operations.performance_route_attempts%ROWTYPE;e dreamecho_operations.performance_attempt_outcomes%ROWTYPE;raw text;
BEGIN
 PERFORM dreamecho_operations.routing_require_reader(t,p,r,o);SELECT * INTO old FROM dreamecho_operations.performance_circuit_events WHERE tenant_id=t AND region=r AND event_id=id;
 IF old.event_id IS NOT NULL THEN IF(old.principal_id,old.operation_id,old.evidence_id,old.classification)IS DISTINCT FROM(p,o,eid,classification_key)THEN RAISE EXCEPTION 'Health event original conflict' USING ERRCODE='23505';END IF;RETURN old.event_json;END IF;
 SELECT * INTO e FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o AND evidence_id=eid;SELECT * INTO a FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o AND attempt_id=e.attempt_id;
 IF a.attempt_id IS NULL THEN RAISE EXCEPTION 'Actual verified execution evidence required' USING ERRCODE='23514';END IF;PERFORM dreamecho_operations.routing_lock_request(a.request_json::jsonb);
 INSERT INTO dreamecho_operations.performance_circuit_events(tenant_id,region,capability,deployment_id,event_id,principal_id,operation_id,attempt_id,evidence_id,circuit_generation,classification,event_json,event_hash)VALUES(t,r,a.capability,a.deployment_id,id,p,o,a.attempt_id,eid,a.circuit_generation,classification_key,'{}',e.evidence_hash)RETURNING event_json INTO raw;RETURN raw;
END $$;
DO $routing_health_acl$DECLARE f record;BEGIN
 FOR f IN SELECT p.oid::regprocedure signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_operations'AND p.proname IN('guard_routing_health_event','project_routing_health_event','routing_fixture_health_event')LOOP EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);END LOOP;
END $routing_health_acl$;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
-- D0's only evidence producer is an explicit controlled protocol fixture.
-- The literal fixture proof cannot verify any real provider. In particular,
-- changing a JSON kind/hash never installs a production evidence verifier.
CREATE FUNCTION dreamecho_operations.routing_fixture_receipt_hash(a dreamecho_operations.performance_route_attempts,k text,output text)
RETURNS text LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
 BEGIN RETURN dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_protocol_fixture.terminal.v1','attemptContentHash',a.content_hash,'providerCallId',a.provider_call_id,'requestFingerprint',a.request_fingerprint,'executionKnowledge',k,'outputState',output)));END;
$$;
CREATE FUNCTION dreamecho_operations.guard_routing_evidence()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_operations.performance_route_attempts%ROWTYPE;reg dreamecho_operations.performance_provider_deployments%ROWTYPE;j jsonb;b jsonb;v jsonb;proof jsonb;aw jsonb;envelope jsonb;first_clock text;
BEGIN
 IF TG_OP<>'INSERT'THEN RAISE EXCEPTION 'Evidence originals immutable' USING ERRCODE='23514';END IF;
 IF NOT dreamecho_operations.routing_id(to_jsonb(NEW.evidence_id::text),'operation')THEN RAISE EXCEPTION 'Typed whole OperationId evidence identity required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(NEW.evidence_json,16384);j:=NEW.evidence_json::jsonb;b:=j->'body';v:=b->'evidence';proof:=v->'proof';
 SELECT * INTO a FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND attempt_id=NEW.attempt_id;
 SELECT * INTO reg FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=a.tenant_id AND region=a.region AND deployment_id=a.deployment_id AND revision=a.deployment_revision;
 IF a.attempt_id IS NULL OR reg.deployment_kind IS DISTINCT FROM'protocol_fixture'THEN RAISE EXCEPTION 'No installed real provider verifier in D0' USING ERRCODE='55000';END IF;
 aw:=a.original_json::jsonb->'body'->'binding'->'authority';PERFORM dreamecho_operations.routing_require_worker(a.tenant_id,a.principal_id,a.region,a.operation_id,aw);
 IF dreamecho_commerce.performance_account_closed(j,ARRAY['body','contentHash'])IS NOT TRUE OR dreamecho_commerce.performance_account_closed(b,ARRAY['schemaVersion','attemptId','attemptContentHash','providerCallId','requestFingerprint','evidence','recordedAt'])IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(v,ARRAY['kind','outputState','proof'])IS NOT TRUE OR b->>'schemaVersion'IS DISTINCT FROM'1'
 OR(b->>'attemptId',b->>'attemptContentHash',b->>'providerCallId',b->>'requestFingerprint')IS DISTINCT FROM(a.attempt_id,a.content_hash,a.provider_call_id,a.request_fingerprint)
 OR(v->>'kind',v->>'outputState')IS DISTINCT FROM(NEW.execution_knowledge,NEW.output_state)
 OR j->>'contentHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_execution_evidence.v1','body',b)))THEN RAISE EXCEPTION 'Exact immutable attempt evidence binding required' USING ERRCODE='23514';END IF;
 IF NEW.execution_knowledge='unknown'THEN
  IF NEW.output_state NOT IN('none','partial','unknown')OR proof IS DISTINCT FROM'null'::jsonb THEN RAISE EXCEPTION 'D0 unknown observation has no fabricated receipt' USING ERRCODE='23514';END IF;
  NEW.trusted_terminal:=false;NEW.verification_kind:='unverified';
 ELSIF NEW.execution_knowledge='not_sent'THEN
  IF NEW.output_state<>'none'OR dreamecho_commerce.performance_account_closed(proof,ARRAY['kind','exclusionId','attemptId','closedAttemptFence','nextAttemptFence','operationFence','authorityGeneration','writerEvidenceHash','exclusionHash','observedAt'])IS NOT TRUE
  OR proof->>'kind'IS DISTINCT FROM'core_zero_send_exclusion'OR proof->>'attemptId'IS DISTINCT FROM a.attempt_id
  OR proof->'exclusionId'IS DISTINCT FROM to_jsonb('de_decision_'||substr(NEW.evidence_id::text,14))
  OR proof->'closedAttemptFence'IS DISTINCT FROM to_jsonb(a.attempt_fence)OR proof->'nextAttemptFence'IS DISTINCT FROM to_jsonb(a.attempt_fence+1)
  OR proof->'operationFence'IS DISTINCT FROM aw->'operationFence'OR proof->'authorityGeneration'IS DISTINCT FROM aw->'authorityGeneration'OR proof->'writerEvidenceHash'IS DISTINCT FROM aw->'writerEvidenceHash'
  OR proof->>'exclusionHash'IS DISTINCT FROM dreamecho_operations.routing_fixture_receipt_hash(a,NEW.execution_knowledge,NEW.output_state)THEN RAISE EXCEPTION 'Controlled fixture actual zero-send exclusion required' USING ERRCODE='23514';END IF;
  NEW.trusted_terminal:=true;NEW.verification_kind:='protocol_fixture_terminal';
 ELSE
  IF(NEW.execution_knowledge='rejected_not_executed'AND NEW.output_state<>'none')OR(NEW.execution_knowledge='executed'AND NEW.output_state NOT IN('none','partial','complete'))
  OR dreamecho_commerce.performance_account_closed(proof,ARRAY['kind','adapterKey','adapterVersion','providerProfileKey','providerProfileVersion','providerRequestId','providerIdempotencyKey','originalRequestHash','responseHash','verifiedReceiptHash','observedAt'])IS NOT TRUE
  OR proof->>'kind'IS DISTINCT FROM'provider_original_receipt'
  OR proof->'adapterKey'IS DISTINCT FROM a.original_json::jsonb->'body'->'binding'->'selectedDeployment'->'adapterKey'OR proof->'adapterVersion'IS DISTINCT FROM a.original_json::jsonb->'body'->'binding'->'selectedDeployment'->'adapterVersion'
  OR proof->'providerProfileKey'IS DISTINCT FROM reg.registry_json::jsonb->'providerProfileKey'OR proof->'providerProfileVersion'IS DISTINCT FROM reg.registry_json::jsonb->'providerProfileVersion'
  OR proof->'providerIdempotencyKey'IS DISTINCT FROM to_jsonb(a.provider_idempotency_key)OR proof->'providerRequestId'IS DISTINCT FROM to_jsonb('protocol_fixture:'||a.provider_call_id)
  OR proof->'responseHash'IS DISTINCT FROM to_jsonb(dreamecho_operations.routing_fixture_receipt_hash(a,NEW.execution_knowledge,NEW.output_state))
  OR proof->>'originalRequestHash'IS DISTINCT FROM a.request_fingerprint OR proof->>'verifiedReceiptHash'IS DISTINCT FROM dreamecho_operations.routing_fixture_receipt_hash(a,NEW.execution_knowledge,NEW.output_state)
  THEN RAISE EXCEPTION 'Controlled terminal fixture receipt required, not a partial stream/FAILED/kind claim' USING ERRCODE='23514';END IF;
  NEW.trusted_terminal:=true;NEW.verification_kind:='protocol_fixture_terminal';
 END IF;
 IF NEW.execution_knowledge<>'unknown'THEN
  IF jsonb_typeof(proof->'observedAt')IS DISTINCT FROM'string'THEN RAISE EXCEPTION 'Typed fixture observation timestamp required' USING ERRCODE='23514';END IF;
  PERFORM dreamecho_commerce.performance_account_timestamp_ns(proof->>'observedAt');
 END IF;
 IF NEW.trusted_terminal AND EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE e.tenant_id=a.tenant_id AND e.principal_id=a.principal_id AND e.region=a.region AND e.operation_id=a.operation_id AND e.attempt_id=a.attempt_id AND e.trusted_terminal AND(e.execution_knowledge,e.output_state)IS DISTINCT FROM(NEW.execution_knowledge,NEW.output_state))THEN RAISE EXCEPTION 'Conflicting known terminal evidence requires quarantine' USING ERRCODE='23514';END IF;
 -- Only the actual verification point defines the durable sample clock.
 NEW.creation_xid:=pg_current_xact_id();NEW.first_verified_at:=clock_timestamp();first_clock:=to_char(NEW.first_verified_at AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"');b:=jsonb_set(b,'{recordedAt}',to_jsonb(first_clock));
 NEW.evidence_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_execution_evidence.v1','body',b)));
 NEW.evidence_json:=dreamecho_operations.routing_jcs_value(jsonb_build_object('body',b,'contentHash',NEW.evidence_hash));RETURN NEW;
END $$;
CREATE TRIGGER routing_evidence_guard BEFORE INSERT ON dreamecho_operations.performance_attempt_outcomes FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_routing_evidence();
CREATE FUNCTION dreamecho_operations.routing_fixture_observe(t text,p text,r text,o text,i text,e text,k text,output text)
RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_operations.performance_route_attempts%ROWTYPE;old dreamecho_operations.performance_attempt_outcomes%ROWTYPE;binding jsonb;proof jsonb;v jsonb;b jsonb;hash text;raw text;stamp text;receipt_hash text;
BEGIN
 IF NOT dreamecho_operations.routing_id(to_jsonb(e),'operation')THEN RAISE EXCEPTION 'Typed whole OperationId evidence identity required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.routing_require_reader(t,p,r,o);
 SELECT * INTO a FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o AND attempt_id=i;
 IF a.attempt_id IS NULL THEN RAISE EXCEPTION 'Actual attempt original required' USING ERRCODE='23514';END IF;
 SELECT * INTO old FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o AND evidence_id=e;
 IF old.evidence_id IS NOT NULL THEN IF(old.attempt_id,old.execution_knowledge,old.output_state)IS DISTINCT FROM(i,k,output)THEN RAISE EXCEPTION 'Evidence original conflict' USING ERRCODE='23505';END IF;RETURN old.evidence_json;END IF;
 IF k IS NULL OR output IS NULL OR k NOT IN('not_sent','rejected_not_executed','executed','unknown')THEN RAISE EXCEPTION 'Finite fixture observation required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.routing_lock_request(a.request_json::jsonb);binding:=a.original_json::jsonb->'body'->'binding';stamp:=to_char(clock_timestamp()AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"');receipt_hash:=dreamecho_operations.routing_fixture_receipt_hash(a,k,output);
 IF k='unknown'THEN proof:='null'::jsonb;
 ELSIF k='not_sent'THEN proof:=jsonb_build_object('kind','core_zero_send_exclusion','exclusionId','de_decision_'||substr(e,14),'attemptId',i,'closedAttemptFence',a.attempt_fence,'nextAttemptFence',a.attempt_fence+1,'operationFence',binding->'authority'->'operationFence','authorityGeneration',binding->'authority'->'authorityGeneration','writerEvidenceHash',binding->'authority'->'writerEvidenceHash','exclusionHash',receipt_hash,'observedAt',stamp);
 ELSE proof:=jsonb_build_object('kind','provider_original_receipt','adapterKey',binding->'selectedDeployment'->'adapterKey','adapterVersion',binding->'selectedDeployment'->'adapterVersion','providerProfileKey',binding->'selectedDeployment'->'deployment'->'providerProfileKey','providerProfileVersion',binding->'selectedDeployment'->'deployment'->'providerProfileVersion','providerRequestId','protocol_fixture:'||a.provider_call_id,'providerIdempotencyKey',a.provider_idempotency_key,'originalRequestHash',a.request_fingerprint,'responseHash',receipt_hash,'verifiedReceiptHash',receipt_hash,'observedAt',stamp);END IF;
 v:=jsonb_build_object('kind',k,'outputState',output,'proof',proof);b:=jsonb_build_object('schemaVersion','1','attemptId',i,'attemptContentHash',a.content_hash,'providerCallId',a.provider_call_id,'requestFingerprint',a.request_fingerprint,'evidence',v,'recordedAt',stamp);hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.operations.routing_execution_evidence.v1','body',b)));raw:=dreamecho_operations.routing_jcs_value(jsonb_build_object('body',b,'contentHash',hash));
 INSERT INTO dreamecho_operations.performance_attempt_outcomes(tenant_id,principal_id,region,operation_id,attempt_id,evidence_id,execution_knowledge,output_state,evidence_json,evidence_hash)VALUES(t,p,r,o,i,e,k,output,raw,hash)RETURNING evidence_json INTO raw;RETURN raw;
END $$;
DO $routing_evidence_acl$DECLARE f record;BEGIN
 FOR f IN SELECT p.oid::regprocedure signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_operations'AND p.proname IN('routing_fixture_receipt_hash','guard_routing_evidence','routing_fixture_observe')LOOP EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);END LOOP;
END $routing_evidence_acl$;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE POLICY routing_registry_internal_count ON dreamecho_operations.performance_provider_deployments FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY routing_attempt_internal_count ON dreamecho_operations.performance_route_attempts FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY routing_outcome_internal_count ON dreamecho_operations.performance_attempt_outcomes FOR SELECT TO dreamecho_migration_owner USING(true);
-- Narrow elevated aggregate: fixed SQL, fixed search_path, actual assigned
-- service namespace. No principal ID, original, configuration or body escapes.
CREATE FUNCTION dreamecho_operations.routing_deployment_in_flight(t text,r text,d text)
RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE n bigint;
BEGIN
 IF t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')
 OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_provider_deployments x WHERE x.tenant_id=t AND x.region=r AND x.deployment_id=d AND x.execution_login::text=session_user::text)THEN RAISE EXCEPTION 'Actual assigned physical capacity reader required' USING ERRCODE='42501';END IF;
 SELECT count(*)INTO n FROM dreamecho_operations.performance_route_attempts a WHERE a.tenant_id=t AND a.region=r AND a.deployment_id=d AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE e.tenant_id=a.tenant_id AND e.principal_id=a.principal_id AND e.region=a.region AND e.operation_id=a.operation_id AND e.attempt_id=a.attempt_id AND e.trusted_terminal);RETURN n;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.routing_deployment_in_flight(text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.routing_deployment_in_flight(text,text,text)TO dreamecho_core;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
-- The sole elevated read returns a count, never another owner's attempt.
-- FORCE RLS remains enabled; the owner policies apply only to the NOLOGIN
-- migration owner running this fixed search-path, namespace-checked function.
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.guard_routing_health_write()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT'THEN
  IF NOT dreamecho_operations.routing_infrastructure_admin()OR NEW.revision<>1 OR NEW.circuit_generation<>1 OR NEW.state<>'closed'OR NEW.failure_samples<>'[]'::jsonb OR NEW.latest_event_hash IS NOT NULL
  OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_provider_deployments d WHERE d.tenant_id=NEW.tenant_id AND d.region=NEW.region AND d.deployment_id=NEW.deployment_id AND d.revision=1 AND d.active AND NEW.capability=ANY(d.capabilities))THEN RAISE EXCEPTION 'Explicit audited fresh actual deployment health initialization required' USING ERRCODE='42501';END IF;
  NEW.evaluated_at:=clock_timestamp();RETURN NEW;
 ELSIF TG_OP='UPDATE'AND pg_trigger_depth()>1 THEN
  IF(NEW.tenant_id,NEW.region,NEW.capability,NEW.deployment_id,NEW.identity_revision)IS DISTINCT FROM(OLD.tenant_id,OLD.region,OLD.capability,OLD.deployment_id,OLD.identity_revision)OR NEW.revision<>OLD.revision+1 OR NEW.circuit_generation<OLD.circuit_generation THEN RAISE EXCEPTION 'Monotonic health identity projection required' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;RAISE EXCEPTION 'Health changes require exact evidence/probe projection; no reset by raw update' USING ERRCODE='23514';
END $$;
CREATE TRIGGER routing_health_write BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.performance_circuit_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_routing_health_write();
CREATE POLICY routing_health_update ON dreamecho_operations.performance_circuit_controls FOR UPDATE TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.performance_provider_deployments d WHERE d.tenant_id=performance_circuit_controls.tenant_id AND d.region=performance_circuit_controls.region AND d.deployment_id=performance_circuit_controls.deployment_id))WITH CHECK(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
GRANT UPDATE ON dreamecho_operations.performance_circuit_controls TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.guard_routing_health_write()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.guard_routing_health_write()TO dreamecho_core;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
-- Original metadata reads need actual assigned Core identity, never fresh
-- catalog/health/expiry predicates. These routines return no send capability.
CREATE FUNCTION dreamecho_operations.routing_digest(v jsonb)
RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$SELECT coalesce(jsonb_typeof(v)='string'AND length(v#>>'{}')=71 AND(v#>>'{}')~'^sha256:[0-9a-f]{64}$',false)$$;
CREATE FUNCTION dreamecho_operations.routing_ns_timestamp(ns numeric)
RETURNS text LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE whole_seconds bigint;fraction bigint;out_text text;
BEGIN
 IF ns IS NULL OR ns<>trunc(ns)OR ns NOT BETWEEN 0 AND 253402300799999999999 THEN RAISE EXCEPTION 'Bounded exact current-era nanosecond instant required' USING ERRCODE='23514';END IF;
 whole_seconds:=div(ns,1000000000)::bigint;fraction:=mod(ns,1000000000)::bigint;
 -- Only integral seconds pass through to_timestamp; fractional nanoseconds
 -- never pass through floating point or PostgreSQL's microsecond timestamp.
 out_text:=to_char(to_timestamp(whole_seconds::double precision)AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS');
 RETURN out_text||CASE WHEN fraction=0 THEN'Z'ELSE'.'||rtrim(lpad(fraction::text,9,'0'),'0')||'Z'END;
END $$;
CREATE FUNCTION dreamecho_operations.routing_id(v jsonb,k text)
RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$SELECT coalesce(jsonb_typeof(v)='string'AND length(v#>>'{}')=length(k)+30 AND(v#>>'{}')~('^de_'||k||'_[0-9a-hjkmnp-tv-z]{26}$'),false)$$;
CREATE FUNCTION dreamecho_operations.routing_key(v jsonb)
RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$SELECT coalesce(jsonb_typeof(v)='string'AND length(v#>>'{}')BETWEEN 1 AND 64 AND(v#>>'{}')~'^[a-z]'AND(v#>>'{}')!~'[^a-z0-9_]',false)$$;
CREATE FUNCTION dreamecho_operations.routing_command_key(v jsonb)
RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$SELECT coalesce(jsonb_typeof(v)='string'AND length(v#>>'{}')BETWEEN 16 AND 128 AND(v#>>'{}')!~'[^A-Za-z0-9_-]',false)$$;
CREATE FUNCTION dreamecho_operations.routing_require_reader(t text,p text,r text,o text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL
 OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_operation_controls c WHERE c.tenant_id=t AND c.principal_id=p AND c.region=r AND c.operation_id=o AND c.assigned_service_login::text=session_user::text)THEN RAISE EXCEPTION 'Actual owner-only assigned Core reader required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_operations.routing_require_worker(t text,p text,r text,o text,a jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE proof dreamecho_operations.authority_continuity%ROWTYPE;k text;
BEGIN
 PERFORM dreamecho_operations.routing_require_reader(t,p,r,o);
 IF dreamecho_commerce.performance_account_closed(a,ARRAY['workerId','assignmentId','writerId','assignedServiceLogin','operationControlVersion','operationFence','authorityGeneration','writerEvidenceHash'])IS NOT TRUE THEN RAISE EXCEPTION 'Closed actual routing worker required' USING ERRCODE='42501';END IF;
 IF NOT dreamecho_operations.routing_id(a->'workerId','worker')OR NOT dreamecho_operations.routing_id(a->'assignmentId','assignment')OR NOT dreamecho_operations.routing_id(a->'writerId','writer')OR NOT dreamecho_operations.routing_digest(a->'writerEvidenceHash')OR jsonb_typeof(a->'assignedServiceLogin')IS DISTINCT FROM'string'THEN RAISE EXCEPTION 'Typed actual worker identity required' USING ERRCODE='42501';END IF;
 FOREACH k IN ARRAY ARRAY['operationControlVersion','operationFence','authorityGeneration']LOOP IF jsonb_typeof(a->k)IS DISTINCT FROM'number'OR(a->k)IS DISTINCT FROM to_jsonb((a->>k)::bigint)THEN RAISE EXCEPTION 'Typed actual numeric worker counters required' USING ERRCODE='42501';END IF;END LOOP;
 PERFORM dreamecho_commerce.require_performance_operation_worker(t,p,r,jsonb_build_object('operationId',o,'workerId',a->'workerId','assignmentId',a->'assignmentId','writerId',a->'writerId','serviceLogin',a->'assignedServiceLogin','controlVersion',a->'operationControlVersion','fence',a->'operationFence','authorityGeneration',a->'authorityGeneration','authorityEvidenceHash',a->'writerEvidenceHash'),false);
 PERFORM dreamecho_commerce.require_performance_writer_continuity(t,p,r,(a->>'authorityGeneration')::bigint);
 SELECT * INTO proof FROM dreamecho_operations.authority_continuity WHERE tenant_id=t AND principal_id=p AND region=r ORDER BY generation DESC LIMIT 1;
 IF proof.proof_hash IS DISTINCT FROM proof.history_scope_hash OR proof.proof_hash IS DISTINCT FROM proof.dispatch_budget_scope_hash THEN RAISE EXCEPTION 'Independent history and dispatch continuity identity required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_operations.routing_attempt_original(t text,p text,r text,q jsonb)
RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE old dreamecho_operations.performance_route_attempts%ROWTYPE;
BEGIN
 IF dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','ownerScopeHash','operationId','commandIdempotencyKey','attemptId','requestFingerprint'])IS NOT TRUE OR q->>'schemaVersion'IS DISTINCT FROM'1'
 OR q->>'ownerScopeHash'IS DISTINCT FROM dreamecho_commerce.performance_owner_scope_hash(t,p,r)THEN RAISE EXCEPTION 'Exact original query owner required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_require_reader(t,p,r,q->>'operationId');
 SELECT * INTO old FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=t AND principal_id=p AND region=r AND command_idempotency_key=q->>'commandIdempotencyKey';
 IF old.attempt_id IS NULL THEN RETURN NULL;END IF;
 IF(old.operation_id,old.attempt_id,old.request_fingerprint)IS DISTINCT FROM(q->>'operationId',q->>'attemptId',q->>'requestFingerprint')THEN RAISE EXCEPTION 'Routing command original conflict' USING ERRCODE='23505';END IF;RETURN old.original_json;
END $$;
CREATE FUNCTION dreamecho_operations.routing_lock_request(req jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s jsonb:=req->'scope';a jsonb:=req->'anchor';h jsonb;identity jsonb;previous text:='';sort_key text;count_keys integer:=0;row_revision bigint;row_generation bigint;deployment_key text;
BEGIN
 PERFORM dreamecho_operations.routing_require_worker(s->>'tenantId',s->>'principalId',s->>'region',a->>'operationId',req->'expectedAuthority');
 PERFORM dreamecho_commerce.lock_performance_operation_funding(s->>'tenantId',s->>'principalId',s->>'region',a->>'operationId');
 IF jsonb_typeof(req->'healthLocks')IS DISTINCT FROM'array'OR jsonb_array_length(req->'healthLocks')NOT BETWEEN 1 AND 3 THEN RAISE EXCEPTION 'One through three exact health locks required' USING ERRCODE='23514';END IF;
 -- Physical capacity is global across principals and capabilities. Lock every
 -- candidate physical ID first, sorted independently of preference/capability,
 -- then the finer capability health identities. No network I/O occurs here.
 FOR deployment_key IN SELECT DISTINCT(value->'identity'->>'deploymentId')COLLATE"C" FROM jsonb_array_elements(req->'healthLocks')ORDER BY 1 LOOP
  PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.routing.capacity.v1:'||dreamecho_operations.routing_jcs_value(jsonb_build_object('tenantId',s->'tenantId','region',s->'region','deploymentId',deployment_key)),0));
 END LOOP;
 FOR h IN SELECT value FROM jsonb_array_elements(req->'healthLocks')LOOP
  identity:=h->'identity';sort_key:=dreamecho_operations.routing_jcs_value(identity);
  IF dreamecho_commerce.performance_account_closed(h,ARRAY['identity','expectedRevision','expectedCircuitGeneration'])IS NOT TRUE
  OR dreamecho_commerce.performance_account_closed(identity,ARRAY['tenantId','region','capability','deploymentId'])IS NOT TRUE
  OR identity->>'tenantId'IS DISTINCT FROM s->>'tenantId'OR identity->>'region'IS DISTINCT FROM s->>'region'OR identity->>'capability'IS DISTINCT FROM req->'frozenSelection'->>'capability'
  OR(count_keys>0 AND sort_key COLLATE "C"<=previous COLLATE "C")THEN RAISE EXCEPTION 'Unique sorted exact candidate health identities required' USING ERRCODE='23514';END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.routing.health.v1:'||sort_key,0));
  SELECT revision,circuit_generation INTO row_revision,row_generation FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=s->>'tenantId'AND region=s->>'region'AND capability=identity->>'capability'AND deployment_id=identity->>'deploymentId'FOR UPDATE;
  IF row_revision IS NULL THEN RAISE EXCEPTION 'Actual registered known health required' USING ERRCODE='55000';END IF;
  previous:=sort_key;count_keys:=count_keys+1;
 END LOOP;
 PERFORM set_config('dreamecho.routing.request',dreamecho_operations.routing_jcs_value(req),true);
END $$;
CREATE FUNCTION dreamecho_operations.routing_gate_statement()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE req jsonb;
BEGIN
 req:=nullif(current_setting('dreamecho.routing.request',true),'')::jsonb;
 IF req IS NULL THEN RAISE EXCEPTION 'Actual operation-before-health prefix required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_lock_request(req);RETURN NULL;
END $$;
CREATE FUNCTION dreamecho_operations.routing_immutable_row()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN RAISE EXCEPTION 'Routing original evidence is immutable' USING ERRCODE='23514';END $$;

DO $routing_owner_policies$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['performance_route_attempts','performance_circuit_probe_leases','performance_attempt_consumptions','performance_attempt_outcomes','performance_circuit_events']LOOP
  EXECUTE format('CREATE POLICY routing_owner_read ON dreamecho_operations.%1$I FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_commerce.performance_operation_controls c WHERE c.tenant_id=%1$I.tenant_id AND c.principal_id=%1$I.principal_id AND c.region=%1$I.region AND c.operation_id=%1$I.operation_id AND c.assigned_service_login::text=session_user::text))',n);
  EXECUTE format('CREATE POLICY routing_owner_insert ON dreamecho_operations.%I FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_operations.%I TO dreamecho_core',n);
  EXECUTE format('CREATE TRIGGER routing_statement_prefix BEFORE INSERT ON dreamecho_operations.%I FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_operations.routing_gate_statement()',n);
  IF n<>'performance_circuit_probe_leases'THEN EXECUTE format('CREATE TRIGGER routing_original_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.routing_immutable_row()',n);END IF;
 END LOOP;
END $routing_owner_policies$;

CREATE FUNCTION dreamecho_operations.routing_admit_attempt(raw_request text)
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
  IF reg.registry_json::jsonb IS DISTINCT FROM dep OR reg.active IS NOT TRUE OR reg.is_current IS NOT TRUE OR reg.execution_login::text IS DISTINCT FROM session_user::text OR reg.deployment_kind<>'protocol_fixture'
  OR dep->>'authorityIdentityHash'IS DISTINCT FROM current_identity.proof_hash OR dep->>'providerProfileKey'IS DISTINCT FROM model->>'providerProfileKey'OR dep->>'providerModelKey'IS DISTINCT FROM model->>'providerModelKey'
  OR dep->>'workerId'IS DISTINCT FROM c.worker_id OR dep->>'writerId'IS DISTINCT FROM c.writer_id THEN RAISE EXCEPTION 'Actual whole registered protocol fixture set required' USING ERRCODE='42501';END IF;seen_ids:=array_append(seen_ids,selected_id);
 END LOOP;
 SELECT count(*)FILTER(WHERE budget_kind='normal'),count(*)FILTER(WHERE budget_kind='extra')INTO normal_used,extra_used FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND operation_id=ad.operation_id;
 attempt_no:=normal_used+extra_used+1;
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
  IF reg.registry_json::jsonb IS DISTINCT FROM dep OR reg.active IS NOT TRUE OR reg.is_current IS NOT TRUE OR reg.execution_login::text IS DISTINCT FROM session_user::text OR reg.deployment_kind<>'protocol_fixture'
  OR dep->>'providerProfileKey'IS DISTINCT FROM model->>'providerProfileKey'OR dep->>'providerModelKey'IS DISTINCT FROM model->>'providerModelKey'
  OR dep->>'workerId'IS DISTINCT FROM c.worker_id OR dep->>'writerId'IS DISTINCT FROM c.writer_id THEN RAISE EXCEPTION 'Installed exact protocol-fixture registry required; D0 has no provider sender' USING ERRCODE='42501';END IF;
  SELECT * INTO health FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=ad.tenant_id AND region=ad.region AND capability=f->>'capability'AND deployment_id=selected_id;
  SELECT value INTO h FROM jsonb_array_elements(req->'healthLocks')WHERE value->'identity'=candidate->'deployment'->'identity';
  IF h->'expectedRevision'IS DISTINCT FROM to_jsonb(health.revision)OR h->'expectedCircuitGeneration'IS DISTINCT FROM to_jsonb(health.circuit_generation)THEN RAISE EXCEPTION 'Current health CAS required' USING ERRCODE='40001';END IF;
  IF attempt_no>1 AND(selected_id=prior.deployment_id OR model->>'key'=prior.selected_model_key)THEN CONTINUE;END IF;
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
DO $routing_function_acl$ DECLARE f record;BEGIN
 FOR f IN SELECT p.oid::regprocedure signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_operations'AND p.proname IN('routing_digest','routing_ns_timestamp','routing_id','routing_key','routing_command_key','routing_require_reader','routing_require_worker','routing_attempt_original','routing_lock_request','routing_gate_statement','routing_immutable_row','routing_admit_attempt')LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);
 END LOOP;
END $routing_function_acl$;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.routing_infrastructure_admin()
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=session_user AND rolsuper)OR pg_has_role(session_user,'dreamecho_migration_owner','MEMBER');
$$;
CREATE FUNCTION dreamecho_operations.guard_routing_registry()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb;ref jsonb;physical jsonb;config jsonb;k text;root_hash text;last_revision bigint;
BEGIN
 IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()THEN RAISE EXCEPTION 'Trusted infrastructure registration only; immutable deployment history' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(NEW.registry_json,32768);j:=NEW.registry_json::jsonb;ref:=j->'reference';
 IF dreamecho_commerce.performance_account_closed(j,ARRAY['reference','tenantId','region','physicalBindingHash','endpointBindingHash','authorizationVersion','isCurrent','active','deploymentKind','capabilities','executionLogin','runtimeServiceKey','runtimeDeploymentKey','runtimeDeploymentRevision','runtimeAuthenticationKey','runtimeAuthenticationKeyVersion','workerId','writerId','authorityIdentityHash','providerProfileKey','providerProfileVersion','providerModelKey','credentialReferenceKey','credentialReferenceGeneration','runtimeProtocolKey','runtimeProtocolVersion','maxInFlight','auditOperationId','auditHash'])IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(ref,ARRAY['deploymentId','revision','configurationHash'])IS NOT TRUE THEN RAISE EXCEPTION 'Closed exact deployment registry required' USING ERRCODE='23514';END IF;
 IF j->>'tenantId'IS DISTINCT FROM NEW.tenant_id OR j->>'region'IS DISTINCT FROM NEW.region
 OR ref->>'deploymentId'IS DISTINCT FROM NEW.deployment_id OR ref->'revision'IS DISTINCT FROM to_jsonb(NEW.revision)
 OR ref->>'configurationHash'IS DISTINCT FROM NEW.configuration_hash OR j->>'physicalBindingHash'IS DISTINCT FROM NEW.physical_binding_hash
 OR j->'authorizationVersion'IS DISTINCT FROM to_jsonb(NEW.authorization_version)OR j->'isCurrent'IS DISTINCT FROM to_jsonb(NEW.is_current)OR j->'active'IS DISTINCT FROM to_jsonb(NEW.active)
 OR j->>'executionLogin'IS DISTINCT FROM NEW.execution_login::text OR j->>'deploymentKind'IS DISTINCT FROM NEW.deployment_kind OR j->'capabilities'IS DISTINCT FROM to_jsonb(NEW.capabilities)OR j->'maxInFlight'IS DISTINCT FROM to_jsonb(NEW.max_in_flight)
 OR NEW.deployment_id!~'^de_deployment_[0-9a-hjkmnp-tv-z]{26}$'OR length(NEW.deployment_id)<>40
 OR jsonb_typeof(j->'region')IS DISTINCT FROM'string'OR jsonb_typeof(j->'executionLogin')IS DISTINCT FROM'string'
 OR length(NEW.region)NOT BETWEEN 1 AND 64 OR NEW.region~'[\x01-\x1f\x7f]'
 OR cardinality(NEW.capabilities)<>(SELECT count(DISTINCT x)FROM unnest(NEW.capabilities)x)
 THEN RAISE EXCEPTION 'Exact registry columns and typed identity required' USING ERRCODE='23514';END IF;
 IF NOT dreamecho_operations.author_execution_login_safe(NEW.execution_login,false)THEN RAISE EXCEPTION 'Actual independent safe Core execution LOGIN required' USING ERRCODE='42501';END IF;
 FOREACH k IN ARRAY ARRAY['endpointBindingHash','physicalBindingHash','authorityIdentityHash','auditHash']LOOP
  IF jsonb_typeof(j->k)IS DISTINCT FROM'string'OR length(j->>k)<>71 OR(j->>k)!~'^sha256:[0-9a-f]{64}$'THEN RAISE EXCEPTION 'Registry digest required' USING ERRCODE='23514';END IF;
 END LOOP;
 FOREACH k IN ARRAY ARRAY['providerProfileKey','credentialReferenceKey','runtimeServiceKey','runtimeDeploymentKey','runtimeAuthenticationKey','runtimeProtocolKey']LOOP
  IF jsonb_typeof(j->k)IS DISTINCT FROM'string'OR length(j->>k)NOT BETWEEN 1 AND 64 OR(j->>k)!~'^[a-z]'OR(j->>k)~'[^a-z0-9_]'THEN RAISE EXCEPTION 'Private registry reference key required; no URL or credential body' USING ERRCODE='23514';END IF;
 END LOOP;
 FOREACH k IN ARRAY ARRAY['providerProfileVersion','credentialReferenceGeneration','runtimeDeploymentRevision','runtimeAuthenticationKeyVersion','runtimeProtocolVersion']LOOP
  IF jsonb_typeof(j->k)IS DISTINCT FROM'number'OR(j->>k)~'[^0-9]'OR(j->>k)::numeric NOT BETWEEN 1 AND 9007199254740991 THEN RAISE EXCEPTION 'Positive registry version required' USING ERRCODE='23514';END IF;
 END LOOP;
 IF jsonb_typeof(j->'providerModelKey')IS DISTINCT FROM'string'OR length(j->>'providerModelKey')NOT BETWEEN 1 AND 256 OR(j->>'providerModelKey')~'[\x01-\x1f\x7f]'
 OR jsonb_typeof(j->'workerId')IS DISTINCT FROM'string'OR j->>'workerId'!~'^de_worker_[0-9a-hjkmnp-tv-z]{26}$'OR length(j->>'workerId')<>36
 OR jsonb_typeof(j->'writerId')IS DISTINCT FROM'string'OR j->>'writerId'!~'^de_writer_[0-9a-hjkmnp-tv-z]{26}$'OR length(j->>'writerId')<>36
 OR jsonb_typeof(j->'auditOperationId')IS DISTINCT FROM'string'OR j->>'auditOperationId'!~'^de_operation_[0-9a-hjkmnp-tv-z]{26}$'OR length(j->>'auditOperationId')<>39 THEN RAISE EXCEPTION 'Typed worker/writer/audit and scalar model key required' USING ERRCODE='23514';END IF;
 SELECT jsonb_object_agg(key,value)INTO physical FROM jsonb_each(j)WHERE key=ANY(ARRAY['tenantId','region','endpointBindingHash','providerProfileKey','providerProfileVersion','providerModelKey','credentialReferenceKey','credentialReferenceGeneration','runtimeServiceKey','runtimeDeploymentKey','runtimeDeploymentRevision','runtimeAuthenticationKey','runtimeAuthenticationKeyVersion','runtimeProtocolKey','runtimeProtocolVersion']);
 physical:=physical||jsonb_build_object('kind','dreamecho.operations.routing_physical_binding.v1');
 config:=(j-ARRAY['reference','authorizationVersion','isCurrent','active','auditOperationId','auditHash'])||jsonb_build_object('kind','dreamecho.operations.routing_deployment.configuration.v1','deploymentId',NEW.deployment_id,'revision',NEW.revision);
 IF NEW.physical_binding_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(physical))
 OR NEW.configuration_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(config))THEN RAISE EXCEPTION 'Exact physical and immutable configuration hashes required' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT'AND NEW.revision>1 THEN
  SELECT physical_binding_hash INTO root_hash FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND deployment_id=NEW.deployment_id AND revision=1 FOR UPDATE;
  SELECT max(revision)INTO last_revision FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND deployment_id=NEW.deployment_id;
  IF root_hash IS DISTINCT FROM NEW.physical_binding_hash OR NEW.revision IS DISTINCT FROM last_revision+1 THEN RAISE EXCEPTION 'Same audited physical identity and contiguous history required' USING ERRCODE='23514';END IF;
 ELSIF TG_OP='UPDATE'THEN
  IF(to_jsonb(NEW)-ARRAY['authorization_version','active','is_current','registry_json'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['authorization_version','active','is_current','registry_json'])
  OR(j-ARRAY['authorizationVersion','active','isCurrent'])IS DISTINCT FROM(OLD.registry_json::jsonb-ARRAY['authorizationVersion','active','isCurrent'])
  OR NEW.authorization_version<OLD.authorization_version OR((NEW.active,NEW.is_current)IS DISTINCT FROM(OLD.active,OLD.is_current)AND NEW.authorization_version<=OLD.authorization_version)THEN RAISE EXCEPTION 'Immutable registry version and monotonic authorization required' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER performance_registry_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.performance_provider_deployments FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_routing_registry();
CREATE POLICY routing_registry_reader ON dreamecho_operations.performance_provider_deployments FOR SELECT TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text);
-- PostgreSQL row SHARE locks require UPDATE privilege. The row trigger still
-- rejects every Core registration/update; this grant permits the authority lock.
CREATE POLICY routing_registry_share_lock ON dreamecho_operations.performance_provider_deployments FOR UPDATE TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text)WITH CHECK(execution_login::text=session_user::text);
CREATE POLICY routing_health_reader ON dreamecho_operations.performance_circuit_controls FOR SELECT TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.performance_provider_deployments d WHERE d.tenant_id=performance_circuit_controls.tenant_id AND d.region=performance_circuit_controls.region AND d.deployment_id=performance_circuit_controls.deployment_id));
GRANT SELECT ON dreamecho_operations.performance_provider_deployments,dreamecho_operations.performance_circuit_controls TO dreamecho_core;
GRANT UPDATE ON dreamecho_operations.performance_provider_deployments TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.routing_infrastructure_admin(),dreamecho_operations.guard_routing_registry()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.guard_routing_registry()TO dreamecho_core;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
-- Restricted metadata JCS: every schema object key is ASCII, numbers are
-- nonnegative safe integers. This is deliberately not a general JSON codec.
CREATE FUNCTION dreamecho_operations.routing_jcs_value(v jsonb,d integer DEFAULT 0)
RETURNS text LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE k text;x jsonb;out_text text:='';part text;kind text:=jsonb_typeof(v);
BEGIN
 IF d>64 THEN RAISE EXCEPTION 'Routing metadata depth exceeded' USING ERRCODE='23514';END IF;
 IF kind='object'THEN
  FOR k,x IN SELECT key,value FROM jsonb_each(v)ORDER BY key COLLATE "C" LOOP
   IF k~'[^\x20-\x7e]'THEN RAISE EXCEPTION 'Only closed ASCII routing field keys supported' USING ERRCODE='23514';END IF;
   part:=to_json(k)::text||':'||dreamecho_operations.routing_jcs_value(x,d+1);
   out_text:=out_text||CASE WHEN out_text=''THEN''ELSE','END||part;
  END LOOP;RETURN'{'||out_text||'}';
 ELSIF kind='array'THEN
  FOR x IN SELECT value FROM jsonb_array_elements(v)LOOP
   out_text:=out_text||CASE WHEN out_text=''THEN''ELSE','END||dreamecho_operations.routing_jcs_value(x,d+1);
  END LOOP;RETURN'['||out_text||']';
 ELSIF kind='string'THEN RETURN to_json(v#>>'{}')::text;
 ELSIF kind='number'THEN
  part:=v::text;
  IF part~'[^0-9]'OR length(part)>16 OR part::numeric>9007199254740991 THEN RAISE EXCEPTION 'Routing safe integer required' USING ERRCODE='23514';END IF;
  RETURN part;
 ELSIF kind IN('boolean','null')THEN RETURN v::text;
 END IF;RAISE EXCEPTION 'Known routing JSON type required' USING ERRCODE='23514';
END $$;
CREATE FUNCTION dreamecho_operations.routing_canonical_json(raw text,max_bytes integer)
RETURNS text LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE result text;
BEGIN
 IF max_bytes NOT BETWEEN 2 AND 294912 OR octet_length(raw)NOT BETWEEN 2 AND max_bytes THEN RAISE EXCEPTION 'Routing metadata byte budget exceeded' USING ERRCODE='23514';END IF;
 BEGIN result:=dreamecho_operations.routing_jcs_value(raw::jsonb);EXCEPTION WHEN invalid_text_representation OR numeric_value_out_of_range THEN RAISE EXCEPTION 'Routing metadata JSON invalid' USING ERRCODE='23514';END;
 IF result IS DISTINCT FROM raw THEN RAISE EXCEPTION 'Exact unique-key routing JCS required' USING ERRCODE='23514';END IF;RETURN result;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.routing_jcs_value(jsonb,integer),dreamecho_operations.routing_canonical_json(text,integer)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.routing_jcs_value(jsonb,integer),dreamecho_operations.routing_canonical_json(text,integer)TO dreamecho_core;
RESET ROLE;
