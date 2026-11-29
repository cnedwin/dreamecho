-- Explicit AUTHOR Runtime TEXT deployment and one-shot consumption lane.
-- Old fixture receipt verification and supplier finality are not extended.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_operations.author_runtime_deployments (
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 deployment_id dreamecho_identity.opaque_id NOT NULL,deployment_revision dreamecho_identity.safe_counter NOT NULL,
 adapter_key text NOT NULL CHECK(adapter_key='dreamecho_author_runtime_text_v1'),
 adapter_version dreamecho_identity.digest NOT NULL CHECK(adapter_version='sha256:7d5886e5226cb4a19689c8b508fa371cb879104ae809178f7e137be99e1a10e0'),
 provider_identity text NOT NULL CHECK(provider_identity~'^http-text:[0-9a-f]{64}$' AND length(provider_identity)=74),
 max_output_tokens integer NOT NULL CHECK(max_output_tokens BETWEEN 1 AND 1048576),
 endpoint_binding_hash dreamecho_identity.digest NOT NULL,
 supplier_currency text NOT NULL CHECK(supplier_currency~'^[A-Z][A-Z0-9]{2,7}$'),
 supplier_upper_bound_minor dreamecho_identity.safe_counter NOT NULL CHECK(supplier_upper_bound_minor>0),
 registered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,region,deployment_id,deployment_revision),
 FOREIGN KEY(tenant_id,region,deployment_id,deployment_revision)REFERENCES dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id,revision)
);
ALTER TABLE dreamecho_operations.author_runtime_deployments ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.author_runtime_deployments FORCE ROW LEVEL SECURITY;
CREATE POLICY author_runtime_registry_reader ON dreamecho_operations.author_runtime_deployments FOR SELECT TO dreamecho_core USING(
 tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'') AND region=nullif(current_setting('dreamecho.region',true),'') AND EXISTS(
 SELECT 1 FROM dreamecho_operations.performance_provider_deployments d WHERE d.tenant_id=author_runtime_deployments.tenant_id AND d.region=author_runtime_deployments.region AND d.deployment_id=author_runtime_deployments.deployment_id AND d.revision=author_runtime_deployments.deployment_revision AND d.execution_login::text=session_user::text));
GRANT SELECT ON dreamecho_operations.author_runtime_deployments TO dreamecho_core;

CREATE FUNCTION dreamecho_operations.guard_author_runtime_registry()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.performance_provider_deployments%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' OR NOT dreamecho_operations.routing_infrastructure_admin()THEN RAISE EXCEPTION 'Trusted immutable AUTHOR adapter registration required' USING ERRCODE='42501';END IF;
 SELECT * INTO d FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND deployment_id=NEW.deployment_id AND revision=NEW.deployment_revision FOR SHARE;
 IF d.deployment_kind IS DISTINCT FROM'provider'OR d.active IS NOT TRUE OR d.is_current IS NOT TRUE OR d.registry_json::jsonb->>'endpointBindingHash'IS DISTINCT FROM NEW.endpoint_binding_hash THEN RAISE EXCEPTION 'Exact active real provider registration required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER author_runtime_registry_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.author_runtime_deployments FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_runtime_registry();

-- Only the new installed protocol broadens provider admission. A matching
-- descriptor identifies software, never a trusted terminal or funding receipt.
CREATE FUNCTION dreamecho_operations.routing_author_provider_allowed(t text,r text,d text,v bigint,k text,h text)RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_operations.performance_provider_deployments p WHERE p.tenant_id=t AND p.region=r AND p.deployment_id=d AND p.revision=v AND
 (p.deployment_kind='protocol_fixture' OR(p.deployment_kind='provider' AND EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_deployments a WHERE a.tenant_id=t AND a.region=r AND a.deployment_id=d AND a.deployment_revision=v AND a.adapter_key=k AND a.adapter_version=h))));
$$;

CREATE TABLE dreamecho_operations.author_runtime_dispatches (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,task_id dreamecho_identity.opaque_id NOT NULL,attempt_id dreamecho_identity.opaque_id NOT NULL,
 dispatch_id dreamecho_identity.opaque_id NOT NULL,provider_call_id dreamecho_identity.opaque_id NOT NULL,
 request_hash dreamecho_identity.digest NOT NULL,authorization_json text NOT NULL CHECK(octet_length(authorization_json)BETWEEN 2 AND 32768),
 claim_id dreamecho_identity.opaque_id NOT NULL,lease_epoch dreamecho_identity.safe_counter NOT NULL CHECK(lease_epoch>0),
 supplier_currency text NOT NULL,supplier_upper_bound_minor dreamecho_identity.safe_counter NOT NULL CHECK(supplier_upper_bound_minor>0),
 authorized_at timestamptz NOT NULL DEFAULT clock_timestamp(),expires_at timestamptz NOT NULL,
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(dispatch_id),UNIQUE(provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region,task_id)REFERENCES dreamecho_operations.author_execution_tasks,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,attempt_id)REFERENCES dreamecho_operations.performance_route_attempts,
 CHECK(expires_at>authorized_at)
);
ALTER TABLE dreamecho_operations.author_runtime_dispatches ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.author_runtime_dispatches FORCE ROW LEVEL SECURITY;
CREATE POLICY author_runtime_dispatch_read ON dreamecho_operations.author_runtime_dispatches FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_commerce.performance_operation_controls c WHERE c.tenant_id=author_runtime_dispatches.tenant_id AND c.principal_id=author_runtime_dispatches.principal_id AND c.region=author_runtime_dispatches.region AND c.operation_id=author_runtime_dispatches.operation_id AND c.assigned_service_login::text=session_user::text));
CREATE POLICY author_runtime_dispatch_insert ON dreamecho_operations.author_runtime_dispatches FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT,INSERT ON dreamecho_operations.author_runtime_dispatches TO dreamecho_core;
CREATE TRIGGER author_runtime_dispatch_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.author_runtime_dispatches FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.routing_immutable_row();

CREATE FUNCTION dreamecho_operations.guard_author_runtime_dispatch()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE req jsonb;a jsonb;source jsonb;context jsonb;task jsonb;binding jsonb;aw jsonb;issued timestamptz;deadline timestamptz;calculated text;
 j dreamecho_operations.author_execution_tasks%ROWTYPE;op dreamecho_commerce.performance_operation_controls%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;
 route dreamecho_operations.performance_route_attempts%ROWTYPE;reg dreamecho_operations.author_runtime_deployments%ROWTYPE;dep dreamecho_operations.performance_provider_deployments%ROWTYPE;
BEGIN
 req:=nullif(current_setting('dreamecho.author_runtime.request',true),'')::jsonb;
 IF req IS NULL OR dreamecho_commerce.performance_account_closed(req,ARRAY['schemaVersion','task','context','authorization'])IS NOT TRUE OR req->'schemaVersion'IS DISTINCT FROM'"1"'::jsonb THEN RAISE EXCEPTION 'Exact independent AUTHOR request required' USING ERRCODE='23514';END IF;
 a:=req->'authorization';context:=req->'context';task:=req->'task';
 IF dreamecho_commerce.performance_account_closed(a,ARRAY['schemaVersion','kind','audience','permission','anchor','taskId','taskHash','contextHash','contextCanonicalBytes','configurationHash','dependencyManifestHash','targetField','routingAttemptId','dispatchAuthorizationId','providerCallId','providerIdempotencyKey','providerIdentity','workerId','assignmentId','writerId','controlVersion','executionFence','authorityGeneration','budgetVersion','attemptNumber','budgetKind','issuedAt','expiresAt','requestHash','proof','adapterKey','adapterVersion'])IS NOT TRUE
 OR a->'schemaVersion'IS DISTINCT FROM'"1"'::jsonb OR a->'kind'IS DISTINCT FROM'"dreamecho.author_runtime.text_consumption.v1"'::jsonb OR a->'audience'IS DISTINCT FROM'"dreamecho-author-runtime"'::jsonb OR a->'permission'IS DISTINCT FROM'"authoring.text.generate"'::jsonb
 OR a->'adapterKey'IS DISTINCT FROM'"dreamecho_author_runtime_text_v1"'::jsonb OR a->'adapterVersion'IS DISTINCT FROM'"sha256:7d5886e5226cb4a19689c8b508fa371cb879104ae809178f7e137be99e1a10e0"'::jsonb
 OR jsonb_typeof(a->'issuedAt')IS DISTINCT FROM'string'OR jsonb_typeof(a->'expiresAt')IS DISTINCT FROM'string'
 OR jsonb_typeof(a->'proof')IS DISTINCT FROM'string'OR a->>'proof'!~'^[A-Za-z0-9_-]{43}$'OR length(a->>'proof')<>43 THEN RAISE EXCEPTION 'Closed typed AUTHOR HMAC envelope required' USING ERRCODE='23514';END IF;
 SELECT * INTO j FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND task_id=NEW.task_id FOR UPDATE;
 SELECT * INTO op FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND operation_id=j.operation_id FOR UPDATE;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND operation_id=j.operation_id;
 SELECT * INTO route FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND operation_id=j.operation_id AND attempt_id=NEW.attempt_id;
 binding:=route.original_json::jsonb->'body'->'binding';aw:=binding->'authority';
 PERFORM dreamecho_operations.routing_require_worker(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,aw);
 SELECT * INTO dep FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=route.tenant_id AND region=route.region AND deployment_id=route.deployment_id AND revision=route.deployment_revision FOR SHARE;
 SELECT * INTO reg FROM dreamecho_operations.author_runtime_deployments WHERE tenant_id=dep.tenant_id AND region=dep.region AND deployment_id=dep.deployment_id AND deployment_revision=dep.revision;
 IF j.task_id IS NULL OR route.attempt_id IS NULL OR reg.deployment_id IS NULL OR dep.deployment_kind IS DISTINCT FROM'provider'OR dep.active IS NOT TRUE OR dep.is_current IS NOT TRUE OR dep.execution_login::text IS DISTINCT FROM session_user::text OR dep.authorization_version IS DISTINCT FROM route.deployment_authorization_version
 OR NEW.operation_id IS DISTINCT FROM j.operation_id OR j.assigned_service_login::text IS DISTINCT FROM session_user::text OR j.state IS DISTINCT FROM'LEASED'OR j.local_authorization_hash IS NOT NULL OR j.terminal_hash IS NOT NULL
 OR (NEW.claim_id,NEW.lease_epoch)IS DISTINCT FROM(j.claim_id,j.lease_epoch)OR j.lease_until<=clock_timestamp()OR j.deadline_at<=clock_timestamp()
 OR op.business_outcome IS DISTINCT FROM'OPEN'OR op.prepared_source_id IS NOT NULL OR op.execution_evidence_json IS NOT NULL
 OR route.attempt_number<>1 OR route.budget_kind<>'normal'OR route.probe_id IS NOT NULL
 OR a->'anchor'IS DISTINCT FROM binding->'anchor'OR task IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'
 OR a->'anchor'->'inputSource'IS DISTINCT FROM ad.admission_json::jsonb->'inputSource'
 OR (a->>'taskId',a->>'taskHash',a->>'contextHash',a->>'configurationHash')IS DISTINCT FROM(j.task_id,j.task_hash,j.context_hash,j.configuration_hash)
 OR a->'contextCanonicalBytes'IS DISTINCT FROM to_jsonb(j.context_canonical_bytes)
 OR a->'taskHash'IS DISTINCT FROM to_jsonb(dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(task)))
 OR a->'contextHash'IS DISTINCT FROM to_jsonb(dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(context)))
 OR octet_length(dreamecho_operations.routing_jcs_value(context))IS DISTINCT FROM j.context_canonical_bytes
 OR context->'parameters'IS DISTINCT FROM task->'parameters'OR context->'capability'IS DISTINCT FROM task->'selection'->'capability'OR context->'locale'IS DISTINCT FROM task->'purpose'->'locale'OR context->>'configurationHash'IS DISTINCT FROM j.configuration_hash
 OR context->>'recipeKey'IS DISTINCT FROM j.context_recipe_json::jsonb->>'recipeKey'OR context->>'recipeVersion'IS DISTINCT FROM j.recipe_version
 OR (a->>'routingAttemptId',a->>'dispatchAuthorizationId',a->>'providerCallId',a->>'providerIdempotencyKey')IS DISTINCT FROM(route.attempt_id,route.dispatch_id,route.provider_call_id,route.provider_idempotency_key)
 OR (NEW.dispatch_id,NEW.provider_call_id)IS DISTINCT FROM(route.dispatch_id,route.provider_call_id)
 OR (a->>'workerId',a->>'assignmentId',a->>'writerId')IS DISTINCT FROM(j.worker_id,j.assignment_id,j.writer_id)
 OR (a->'controlVersion',a->'executionFence',a->'authorityGeneration')IS DISTINCT FROM(to_jsonb(op.control_version),to_jsonb(op.fence),to_jsonb(j.authority_generation))
 OR a->'attemptNumber'IS DISTINCT FROM to_jsonb(route.attempt_number)OR a->'budgetKind'IS DISTINCT FROM'"normal"'::jsonb
 OR a->>'budgetVersion'IS DISTINCT FROM route.original_json::jsonb->'body'->'budgetAfterConsume'->>'budgetVersion'
 OR a->>'providerIdentity'IS DISTINCT FROM reg.provider_identity OR a->>'adapterKey'IS DISTINCT FROM reg.adapter_key OR a->>'adapterVersion'IS DISTINCT FROM reg.adapter_version
 OR jsonb_typeof(task->'parameters'->'maxOutputTokens')IS DISTINCT FROM'number'OR(task->'parameters'->>'maxOutputTokens')!~'^[0-9]+$'OR(task->'parameters'->>'maxOutputTokens')::numeric NOT BETWEEN 1 AND reg.max_output_tokens
 THEN RAISE EXCEPTION 'Exact claimed accepted task, provider, normal route and current authority required' USING ERRCODE='23514';END IF;
 source:=context->'input';
 IF dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(source))IS DISTINCT FROM ad.input_hash OR a->>'targetField'IS DISTINCT FROM (CASE WHEN task->'purpose'->'editor'->>'kind'='world_draft'THEN'synopsis'WHEN task->'selection'->>'capability'='ugc_tags'THEN'tags'ELSE'publicDescription'END)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_sources s WHERE s.tenant_id=j.tenant_id AND s.principal_id=j.principal_id AND s.region=j.region AND s.source_id=ad.input_source_id AND s.source_revision=ad.input_source_revision AND s.content_hash=ad.input_hash AND s.body_state='AVAILABLE'AND s.body_json::jsonb=source AND s.dependency_manifest_hash=a->>'dependencyManifestHash')THEN RAISE EXCEPTION 'Full actual INPUT and dependency lineage required' USING ERRCODE='23514';END IF;
 issued:=(a->>'issuedAt')::timestamptz;deadline:=(a->>'expiresAt')::timestamptz;
 IF issued>clock_timestamp()OR clock_timestamp()>=deadline OR deadline>issued+interval'120 seconds'OR deadline>least(j.lease_until,j.deadline_at,route.effective_deadline_at)THEN RAISE EXCEPTION 'Original bounded AUTHOR lease/deadline required' USING ERRCODE='23514';END IF;
 calculated:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_set(req,'{authorization}',a-ARRAY['requestHash','proof'])));
 IF a->>'requestHash'IS DISTINCT FROM calculated OR NEW.request_hash IS DISTINCT FROM calculated OR NEW.authorization_json IS DISTINCT FROM dreamecho_operations.routing_jcs_value(a)THEN RAISE EXCEPTION 'Complete exact AUTHOR request hash required' USING ERRCODE='23514';END IF;
 NEW.supplier_currency:=reg.supplier_currency;NEW.supplier_upper_bound_minor:=reg.supplier_upper_bound_minor;NEW.authorized_at:=clock_timestamp();NEW.expires_at:=deadline;NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER author_runtime_dispatch_guard BEFORE INSERT ON dreamecho_operations.author_runtime_dispatches FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_runtime_dispatch();

CREATE FUNCTION dreamecho_operations.author_runtime_canonical_request(raw text)RETURNS text LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE result text;
BEGIN
 IF octet_length(raw)NOT BETWEEN 2 AND 1179648 THEN RAISE EXCEPTION 'AUTHOR request byte budget exceeded' USING ERRCODE='23514';END IF;
 result:=dreamecho_operations.routing_jcs_value(raw::jsonb);
 IF result IS DISTINCT FROM raw THEN RAISE EXCEPTION 'Exact unique-key AUTHOR JCS required' USING ERRCODE='23514';END IF;
 RETURN result;
END $$;

CREATE FUNCTION dreamecho_operations.author_runtime_consume(raw_request text,claim text,epoch bigint)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE req jsonb;a jsonb;scope jsonb;old dreamecho_operations.author_runtime_dispatches%ROWTYPE;written integer;
BEGIN
 PERFORM dreamecho_operations.author_runtime_canonical_request(raw_request);req:=raw_request::jsonb;a:=req->'authorization';
 scope:=jsonb_build_object('tenantId',nullif(current_setting('dreamecho.tenant_id',true),''),'principalId',nullif(current_setting('dreamecho.principal_id',true),''),'region',nullif(current_setting('dreamecho.region',true),''));
 PERFORM set_config('dreamecho.author_runtime.request',raw_request,true);
 INSERT INTO dreamecho_operations.author_runtime_dispatches(tenant_id,principal_id,region,operation_id,task_id,attempt_id,dispatch_id,provider_call_id,request_hash,authorization_json,claim_id,lease_epoch,supplier_currency,supplier_upper_bound_minor,expires_at)
 VALUES(scope->>'tenantId',scope->>'principalId',scope->>'region',a->'anchor'->>'operationId',a->>'taskId',a->>'routingAttemptId',a->>'dispatchAuthorizationId',a->>'providerCallId',a->>'requestHash',dreamecho_operations.routing_jcs_value(a),claim,epoch,'XXX',1,(a->>'expiresAt')::timestamptz)
 ON CONFLICT(tenant_id,principal_id,region,operation_id)DO NOTHING;
 GET DIAGNOSTICS written=ROW_COUNT;
 IF written=1 THEN RETURN true;END IF;
 SELECT * INTO old FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=scope->>'tenantId'AND principal_id=scope->>'principalId'AND region=scope->>'region'AND operation_id=a->'anchor'->>'operationId';
 IF old.request_hash IS DISTINCT FROM a->>'requestHash'THEN RAISE EXCEPTION 'Conflicting consumed AUTHOR original' USING ERRCODE='23505';END IF;
 RETURN false;
END $$;

CREATE TABLE dreamecho_operations.author_runtime_observations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 observation_hash dreamecho_identity.digest NOT NULL,observation_json text NOT NULL CHECK(octet_length(observation_json)BETWEEN 2 AND 16384),
 outcome text NOT NULL CHECK(outcome IN('proposed','not_sent','unknown')),
 -- The user reservation and external supplier responsibility are separate.
 -- No transport candidate can assert a provider receipt or zero/final cost.
 supplier_finality text NOT NULL DEFAULT'unknown'CHECK(supplier_finality='unknown'),
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.author_runtime_dispatches,
 CHECK(observation_hash=dreamecho_commerce.performance_account_raw_hash(observation_json))
);
ALTER TABLE dreamecho_operations.author_runtime_observations ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.author_runtime_observations FORCE ROW LEVEL SECURITY;
CREATE POLICY author_runtime_observation_read ON dreamecho_operations.author_runtime_observations FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=author_runtime_observations.tenant_id AND d.principal_id=author_runtime_observations.principal_id AND d.region=author_runtime_observations.region AND d.operation_id=author_runtime_observations.operation_id));
CREATE POLICY author_runtime_observation_insert ON dreamecho_operations.author_runtime_observations FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=author_runtime_observations.tenant_id AND d.principal_id=author_runtime_observations.principal_id AND d.region=author_runtime_observations.region AND d.operation_id=author_runtime_observations.operation_id));
GRANT SELECT,INSERT ON dreamecho_operations.author_runtime_observations TO dreamecho_core;
CREATE TRIGGER author_runtime_observation_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.author_runtime_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.routing_immutable_row();

CREATE FUNCTION dreamecho_operations.guard_author_runtime_observation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb;d dreamecho_operations.author_runtime_dispatches%ROWTYPE;
BEGIN
 PERFORM dreamecho_operations.routing_canonical_json(NEW.observation_json,16384);j:=NEW.observation_json::jsonb;
 SELECT * INTO d FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF d.operation_id IS NULL OR dreamecho_commerce.performance_account_closed(j,ARRAY['schemaVersion','requestHash','status','candidateHash','resultHash','transport'])IS NOT TRUE OR j->'schemaVersion'IS DISTINCT FROM'"1"'::jsonb OR j->>'requestHash'IS DISTINCT FROM d.request_hash OR j->'status'IS DISTINCT FROM to_jsonb(NEW.outcome) OR NOT dreamecho_operations.routing_digest(j->'resultHash')
 OR(NEW.outcome='proposed'AND(NOT dreamecho_operations.routing_digest(j->'candidateHash')OR j->'transport'->'state'IS DISTINCT FROM'"response_received"'::jsonb OR j->'transport'->'outputState'IS DISTINCT FROM'"complete"'::jsonb))
 OR(NEW.outcome<>'proposed'AND j->'candidateHash'IS DISTINCT FROM'null'::jsonb)THEN RAISE EXCEPTION 'Exact consumed AUTHOR observation metadata only' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER author_runtime_observation_guard BEFORE INSERT ON dreamecho_operations.author_runtime_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_runtime_observation();

CREATE FUNCTION dreamecho_operations.guard_author_runtime_task()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=OLD.tenant_id AND d.principal_id=OLD.principal_id AND d.region=OLD.region AND d.operation_id=OLD.operation_id)AND
 (NEW.claim_id,NEW.runner_id,NEW.lease_epoch,NEW.local_authorization_hash)IS DISTINCT FROM(OLD.claim_id,OLD.runner_id,OLD.lease_epoch,OLD.local_authorization_hash)THEN RAISE EXCEPTION 'Consumed external AUTHOR cannot be handed off or run locally' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER author_runtime_task_fence BEFORE UPDATE ON dreamecho_operations.author_execution_tasks FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_runtime_task();
CREATE FUNCTION dreamecho_operations.guard_author_runtime_local_event()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.operation_id=NEW.operation_id)THEN RAISE EXCEPTION 'External AUTHOR cannot use LOCAL or undispatched exclusion evidence' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER author_runtime_no_local_event BEFORE INSERT ON dreamecho_operations.author_execution_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_runtime_local_event();
CREATE TRIGGER author_runtime_no_unsent_exclusion BEFORE INSERT ON dreamecho_operations.author_execution_exclusions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_runtime_local_event();

DO $author_runtime_acl$DECLARE p record;BEGIN
 FOR p IN SELECT oid::regprocedure signature FROM pg_proc WHERE pronamespace='dreamecho_operations'::regnamespace AND proname IN('guard_author_runtime_registry','routing_author_provider_allowed','guard_author_runtime_dispatch','author_runtime_canonical_request','author_runtime_consume','guard_author_runtime_observation','guard_author_runtime_task','guard_author_runtime_local_event')LOOP
 EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',p.signature);
 EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',p.signature);
 END LOOP;
END $author_runtime_acl$;

-- 0038 replacements below preserve the old fixture branch byte for byte apart
-- from the three explicit registered-provider predicates and first-attempt gate.
CREATE OR REPLACE FUNCTION dreamecho_operations.guard_routing_attempt_original()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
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
 OR reg.active IS NOT TRUE OR reg.is_current IS NOT TRUE OR NOT dreamecho_operations.routing_author_provider_allowed(NEW.tenant_id,NEW.region,NEW.deployment_id,NEW.deployment_revision,binding->'selectedDeployment'->>'adapterKey',binding->'selectedDeployment'->>'adapterVersion')OR reg.authorization_version IS DISTINCT FROM NEW.deployment_authorization_version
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
  IF EXISTS(SELECT 1 FROM jsonb_array_elements(f->'orderedModels')m WHERE m->'deployment'->'deployment'->>'deploymentKind'='provider')AND(attempt_no<>1 OR jsonb_array_length(f->'orderedModels')<>1)THEN RAISE EXCEPTION 'AUTHOR Runtime has no fallback or probe verifier installed' USING ERRCODE='55000';END IF;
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
RESET ROLE;
