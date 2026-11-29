-- Private PLAYER TEXT execution. A retail admission is funding metadata, not
-- a physical send grant. Legacy action-quote and zero-price lanes are unchanged.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_operations.provider_physical_roots (
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 physical_binding_hash dreamecho_identity.digest NOT NULL,
 physical_json text NOT NULL CHECK(octet_length(physical_json)BETWEEN 2 AND 16384),
 max_in_flight integer NOT NULL CHECK(max_in_flight BETWEEN 1 AND 1024),
 capacity_revision dreamecho_identity.safe_counter NOT NULL CHECK(capacity_revision>0),
 audit_operation_id dreamecho_identity.opaque_id NOT NULL,audit_hash dreamecho_identity.digest NOT NULL,
 registered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,region,physical_binding_hash),
 CHECK(physical_binding_hash=dreamecho_commerce.performance_account_raw_hash(physical_json))
);
CREATE TABLE dreamecho_operations.player_text_runtime_authorizations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 authorization_id dreamecho_identity.opaque_id NOT NULL CHECK(authorization_id~'^de_worldtextauth_[0-9a-hjkmnp-tv-z]{26}$'),
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),configuration_hash dreamecho_identity.digest NOT NULL,
 physical_binding_hash dreamecho_identity.digest NOT NULL,
 is_current boolean NOT NULL,active boolean NOT NULL,authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(authorization_version>0),
 execution_login name NOT NULL,worker_id dreamecho_identity.opaque_id NOT NULL,writer_id dreamecho_identity.opaque_id NOT NULL,
 authority_identity_hash dreamecho_identity.digest NOT NULL,
 provider_identity text NOT NULL CHECK(provider_identity~'^http-text:[0-9a-f]{64}$'),
 provider_profile_key text NOT NULL,provider_model_key text NOT NULL,
 max_output_tokens integer NOT NULL CHECK(max_output_tokens BETWEEN 1 AND 32768),
 supplier_currency text NOT NULL CHECK(supplier_currency~'^[A-Z]{3,8}$'),
 supplier_upper_bound_minor dreamecho_identity.safe_counter NOT NULL CHECK(supplier_upper_bound_minor>0),
 authorization_json text NOT NULL CHECK(octet_length(authorization_json)BETWEEN 2 AND 32768),
 registered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,region,authorization_id,revision),
 FOREIGN KEY(tenant_id,region,physical_binding_hash)REFERENCES dreamecho_operations.provider_physical_roots
);
CREATE UNIQUE INDEX player_text_authorization_current ON dreamecho_operations.player_text_runtime_authorizations(tenant_id,region,authorization_id)WHERE is_current;

CREATE TABLE dreamecho_operations.player_text_dispatch_bindings (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,dispatch_id dreamecho_identity.opaque_id NOT NULL,
 actor_character_id dreamecho_identity.opaque_id NOT NULL,step_id dreamecho_identity.opaque_id NOT NULL,
 provider_call_id dreamecho_identity.opaque_id NOT NULL,consumption_operation_id dreamecho_identity.opaque_id NOT NULL,
 physical_binding_hash dreamecho_identity.digest NOT NULL,authorization_id dreamecho_identity.opaque_id NOT NULL,authorization_revision dreamecho_identity.safe_counter NOT NULL,
 budget_hash dreamecho_identity.digest NOT NULL,binding_json text NOT NULL CHECK(octet_length(binding_json)BETWEEN 2 AND 65536),binding_hash dreamecho_identity.digest NOT NULL,
 request_hash dreamecho_identity.digest NOT NULL,factory_route_hash dreamecho_identity.digest NOT NULL,
 expected_fence dreamecho_identity.safe_counter NOT NULL,expected_authority_generation dreamecho_identity.safe_counter NOT NULL,
 job_id dreamecho_identity.opaque_id NOT NULL,claim_id dreamecho_identity.opaque_id NOT NULL,worker_id dreamecho_identity.opaque_id NOT NULL,
 lease_generation dreamecho_identity.safe_counter NOT NULL,lease_service_version dreamecho_identity.safe_counter NOT NULL,
 authorized_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,
 supplier_currency text NOT NULL CHECK(supplier_currency~'^[A-Z]{3,8}$'),supplier_upper_bound_minor dreamecho_identity.safe_counter NOT NULL CHECK(supplier_upper_bound_minor>0),
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,actor_character_id),
 UNIQUE(provider_call_id),UNIQUE(consumption_operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_commerce.player_turn_admissions,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)REFERENCES dreamecho_operations.dispatch_bindings DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,region,authorization_id,authorization_revision)REFERENCES dreamecho_operations.player_text_runtime_authorizations,
 CHECK(binding_hash=dreamecho_commerce.performance_account_raw_hash(binding_json)),CHECK(expires_at>authorized_at)
);
CREATE TABLE dreamecho_operations.player_text_runtime_observations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,dispatch_id dreamecho_identity.opaque_id NOT NULL,
 observation_json text NOT NULL CHECK(octet_length(observation_json)BETWEEN 2 AND 16384),observation_hash dreamecho_identity.digest NOT NULL,
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)REFERENCES dreamecho_operations.player_text_dispatch_bindings,
 CHECK(observation_hash=dreamecho_commerce.performance_account_raw_hash(observation_json))
);

CREATE FUNCTION dreamecho_operations.player_text_physical_json(j jsonb)RETURNS text LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 SELECT dreamecho_operations.routing_jcs_value(coalesce(jsonb_object_agg(key,value),'{}'::jsonb)||jsonb_build_object('kind','dreamecho.operations.routing_physical_binding.v1'))FROM jsonb_each(j)WHERE key=ANY(ARRAY['tenantId','region','endpointBindingHash','providerProfileKey','providerProfileVersion','providerModelKey','credentialReferenceKey','credentialReferenceGeneration','runtimeServiceKey','runtimeDeploymentKey','runtimeDeploymentRevision','runtimeAuthenticationKey','runtimeAuthenticationKeyVersion','runtimeProtocolKey','runtimeProtocolVersion']);
$$;
-- Existing AUTHOR history is never rewritten or marked resolved by this
-- backfill. The root uses the most conservative registered historic capacity;
-- an explicit later audited root revision may change that bound.
INSERT INTO dreamecho_operations.provider_physical_roots(tenant_id,region,physical_binding_hash,physical_json,max_in_flight,capacity_revision,audit_operation_id,audit_hash)
 SELECT d.tenant_id,d.region,d.physical_binding_hash,dreamecho_operations.player_text_physical_json(d.registry_json::jsonb),
 (SELECT min(x.max_in_flight)FROM dreamecho_operations.performance_provider_deployments x WHERE x.tenant_id=d.tenant_id AND x.region=d.region AND x.physical_binding_hash=d.physical_binding_hash),1,d.registry_json::jsonb->>'auditOperationId',d.registry_json::jsonb->>'auditHash'
 FROM dreamecho_operations.performance_provider_deployments d WHERE d.revision=1;
CREATE FUNCTION dreamecho_operations.guard_player_text_physical_root()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()THEN RAISE EXCEPTION 'Audited infrastructure physical root only' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(NEW.physical_json,16384);
 IF NEW.physical_json::jsonb->>'tenantId'IS DISTINCT FROM NEW.tenant_id OR NEW.physical_json::jsonb->>'region'IS DISTINCT FROM NEW.region
 OR NEW.physical_json IS DISTINCT FROM dreamecho_operations.player_text_physical_json(NEW.physical_json::jsonb)
 THEN RAISE EXCEPTION 'Exact immutable physical identity required' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE'AND((to_jsonb(NEW)-ARRAY['max_in_flight','capacity_revision','audit_operation_id','audit_hash'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['max_in_flight','capacity_revision','audit_operation_id','audit_hash'])
 OR NEW.capacity_revision<>OLD.capacity_revision+1 OR NEW.audit_operation_id=OLD.audit_operation_id OR NEW.audit_hash=OLD.audit_hash)THEN RAISE EXCEPTION 'Explicit audited capacity revision without identity or history reset required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER physical_root_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.provider_physical_roots FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_text_physical_root();
CREATE FUNCTION dreamecho_operations.sync_player_text_physical_root()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_operations.provider_physical_roots(tenant_id,region,physical_binding_hash,physical_json,max_in_flight,capacity_revision,audit_operation_id,audit_hash)
 VALUES(NEW.tenant_id,NEW.region,NEW.physical_binding_hash,dreamecho_operations.player_text_physical_json(NEW.registry_json::jsonb),NEW.max_in_flight,1,NEW.registry_json::jsonb->>'auditOperationId',NEW.registry_json::jsonb->>'auditHash')ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER shared_physical_registration AFTER INSERT ON dreamecho_operations.performance_provider_deployments FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.sync_player_text_physical_root();

-- Internal aggregate only. No owner attempt or body rows are returned. The
-- caller must hold the common root row until its actual consumption commits.
CREATE FUNCTION dreamecho_operations.player_text_physical_in_flight(t text,r text,h text)RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'') OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'') THEN NULL ELSE (SELECT count(*)FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)
 WHERE a.tenant_id=t AND a.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id,e.attempt_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id,a.attempt_id)AND e.trusted_terminal))
 +(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings b WHERE b.tenant_id=t AND b.region=r AND b.physical_binding_hash=h) END;
$$;
-- Preserve the exact existing actual AUTHOR reader check. Both directions now
-- lock/count the common physical root, including every retained unknown call.
CREATE OR REPLACE FUNCTION dreamecho_operations.routing_deployment_in_flight(t text,r text,d text)
RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE h text;
BEGIN
 IF t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')
 OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_provider_deployments x WHERE x.tenant_id=t AND x.region=r AND x.deployment_id=d AND x.execution_login::text=session_user::text)THEN RAISE EXCEPTION 'Actual assigned physical capacity reader required' USING ERRCODE='42501';END IF;
 SELECT physical_binding_hash INTO h FROM dreamecho_operations.performance_provider_deployments x WHERE x.tenant_id=t AND x.region=r AND x.deployment_id=d AND x.revision=1;
 PERFORM 1 FROM dreamecho_operations.provider_physical_roots x WHERE x.tenant_id=t AND x.region=r AND x.physical_binding_hash=h FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Actual shared physical root unavailable' USING ERRCODE='55000';END IF;
 RETURN dreamecho_operations.player_text_physical_in_flight(t,r,h);
END $$;
CREATE FUNCTION dreamecho_operations.guard_author_shared_physical_capacity()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE h text;lim integer;n bigint;
BEGIN
 -- The original BEFORE guard has already checked the complete AUTHOR request,
 -- funding, worker and health. Recheck its actual assigned reader here as well.
 n:=dreamecho_operations.routing_deployment_in_flight(NEW.tenant_id,NEW.region,NEW.deployment_id);
 SELECT physical_binding_hash INTO h FROM dreamecho_operations.performance_provider_deployments d WHERE(d.tenant_id,d.region,d.deployment_id,d.revision)=(NEW.tenant_id,NEW.region,NEW.deployment_id,NEW.deployment_revision);
 SELECT max_in_flight INTO lim FROM dreamecho_operations.provider_physical_roots p WHERE(p.tenant_id,p.region,p.physical_binding_hash)=(NEW.tenant_id,NEW.region,h);
 IF lim IS NULL OR n>=lim THEN RAISE EXCEPTION 'Actual shared AUTHOR and World physical capacity exhausted' USING ERRCODE='55000';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER z_player_text_shared_capacity BEFORE INSERT ON dreamecho_operations.performance_route_attempts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_author_shared_physical_capacity();

-- The old authorization and new binding close in both directions. This runs
-- at COMMIT and rereads the actual final old row, not the trigger's INSERT image.
-- A binding cannot be attached in a later transaction after a physical send.
CREATE FUNCTION dreamecho_operations.close_player_text_dispatch()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.dispatch_authorizations%ROWTYPE;b dreamecho_operations.player_text_dispatch_bindings%ROWTYPE;l dreamecho_operations.dispatch_bindings%ROWTYPE;
BEGIN
 IF(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id))IS NOT TRUE THEN RAISE EXCEPTION 'Exact original dispatch scope must remain visible through COMMIT' USING ERRCODE='42501';END IF;
 IF TG_TABLE_NAME='dispatch_authorizations'AND TG_OP='UPDATE'AND OLD.consumed_at IS NOT NULL THEN RETURN NEW;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.player_turn_admissions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id))THEN RETURN NEW;END IF;
 SELECT * INTO d FROM dreamecho_operations.dispatch_authorizations a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.dispatch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id);
 SELECT * INTO b FROM dreamecho_operations.player_text_dispatch_bindings a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.dispatch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id);
 SELECT * INTO l FROM dreamecho_operations.dispatch_bindings a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.dispatch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id);
 IF d.dispatch_id IS NULL OR b.dispatch_id IS NULL OR l.dispatch_id IS NULL OR d.consumed_at IS NULL OR d.status='AUTHORIZED'
 OR b.creation_xid IS DISTINCT FROM pg_current_xact_id()
 OR(d.provider_call_id,d.request_hash,d.route_hash,d.step_id,d.call_attempt,d.budget_kind,d.expected_fence,d.expected_authority_generation)IS DISTINCT FROM(b.provider_call_id,b.request_hash,b.factory_route_hash,b.step_id,1::bigint,'NORMAL'::text,b.expected_fence,b.expected_authority_generation)
 OR(l.step_id,l.call_attempt,l.consumption_operation_id)IS DISTINCT FROM(b.step_id,1::bigint,b.consumption_operation_id)
 THEN RAISE EXCEPTION 'Retail TEXT dispatch requires exact same-transaction physical binding and actual one-shot consumption' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER player_text_old_dispatch_closed AFTER INSERT OR UPDATE ON dreamecho_operations.dispatch_authorizations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_player_text_dispatch();
CREATE CONSTRAINT TRIGGER player_text_binding_closed AFTER INSERT ON dreamecho_operations.player_text_dispatch_bindings DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_player_text_dispatch();

DO $player_text_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['provider_physical_roots','player_text_runtime_authorizations','player_text_dispatch_bindings','player_text_runtime_observations']LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery,dreamecho_core',n);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['provider_physical_roots','player_text_runtime_authorizations','player_text_dispatch_bindings']LOOP
  EXECUTE format('CREATE POLICY player_text_internal ON dreamecho_operations.%I TO dreamecho_migration_owner USING(true)WITH CHECK(true)',n);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['player_text_dispatch_bindings','player_text_runtime_observations']LOOP
  EXECUTE format('CREATE POLICY player_text_scope ON dreamecho_operations.%I FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))',n);
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
  EXECUTE format('GRANT SELECT ON dreamecho_operations.%I TO dreamecho_core',n);
 END LOOP;
END $player_text_rls$;
REVOKE ALL ON FUNCTION dreamecho_operations.close_player_text_dispatch()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.close_player_text_dispatch()TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.player_text_physical_json(jsonb),dreamecho_operations.guard_player_text_physical_root(),dreamecho_operations.sync_player_text_physical_root(),dreamecho_operations.player_text_physical_in_flight(text,text,text),dreamecho_operations.guard_author_shared_physical_capacity()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery,dreamecho_core;
-- This foundation deliberately grants no new send INSERT until the actual
-- worker/roster/context/physical-registration guard is installed below.
RESET ROLE;


SET ROLE dreamecho_migration_owner;
CREATE POLICY assigned_player_text_authorization ON dreamecho_operations.player_text_runtime_authorizations FOR SELECT TO dreamecho_core
 USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'') AND region=nullif(current_setting('dreamecho.region',true),'') AND execution_login::text=session_user::text);
CREATE POLICY assigned_player_text_physical_root ON dreamecho_operations.provider_physical_roots FOR SELECT TO dreamecho_core
 USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'') AND region=nullif(current_setting('dreamecho.region',true),'') AND EXISTS(SELECT 1 FROM dreamecho_operations.player_text_runtime_authorizations a WHERE a.tenant_id=provider_physical_roots.tenant_id AND a.region=provider_physical_roots.region AND a.physical_binding_hash=provider_physical_roots.physical_binding_hash AND a.execution_login::text=session_user::text));
GRANT SELECT ON dreamecho_operations.player_text_runtime_authorizations,dreamecho_operations.provider_physical_roots TO dreamecho_core;
GRANT UPDATE(active) ON dreamecho_operations.player_text_runtime_authorizations TO dreamecho_core;
CREATE POLICY assigned_player_text_authorization_lock ON dreamecho_operations.player_text_runtime_authorizations FOR UPDATE TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'') AND region=nullif(current_setting('dreamecho.region',true),'') AND execution_login::text=session_user::text) WITH CHECK(false);
-- FOR UPDATE of a shared root needs table UPDATE privilege; RLS denies row
-- mutation. Only the audited infrastructure policy can change root capacity.
GRANT UPDATE(max_in_flight) ON dreamecho_operations.provider_physical_roots TO dreamecho_core;
CREATE POLICY assigned_player_text_root_lock ON dreamecho_operations.provider_physical_roots FOR UPDATE TO dreamecho_core
 USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'') AND region=nullif(current_setting('dreamecho.region',true),'') AND EXISTS(SELECT 1 FROM dreamecho_operations.player_text_runtime_authorizations a WHERE a.tenant_id=provider_physical_roots.tenant_id AND a.region=provider_physical_roots.region AND a.physical_binding_hash=provider_physical_roots.physical_binding_hash AND a.execution_login::text=session_user::text)) WITH CHECK(false);
CREATE POLICY scoped_player_text_insert ON dreamecho_operations.player_text_dispatch_bindings FOR INSERT TO dreamecho_core
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY scoped_player_text_observation_insert ON dreamecho_operations.player_text_runtime_observations FOR INSERT TO dreamecho_core
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY player_text_observation_internal ON dreamecho_operations.player_text_runtime_observations TO dreamecho_migration_owner USING(true) WITH CHECK(true);
GRANT INSERT ON dreamecho_operations.player_text_dispatch_bindings,dreamecho_operations.player_text_runtime_observations TO dreamecho_core;

CREATE FUNCTION dreamecho_operations.guard_player_text_authorization()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' OR NOT dreamecho_operations.routing_infrastructure_admin() THEN RAISE EXCEPTION 'Audited World TEXT infrastructure registration required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(NEW.authorization_json,32768);
 IF NEW.configuration_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(NEW.authorization_json)
 OR NEW.authorization_json::jsonb->>'authorizationId' IS DISTINCT FROM NEW.authorization_id
 OR NEW.authorization_json::jsonb->>'physicalBindingHash' IS DISTINCT FROM NEW.physical_binding_hash
 OR NEW.authorization_json::jsonb->>'providerIdentity' IS DISTINCT FROM NEW.provider_identity
 OR NEW.authorization_json::jsonb->>'providerProfileKey' IS DISTINCT FROM NEW.provider_profile_key
 OR NEW.authorization_json::jsonb->>'providerModelKey' IS DISTINCT FROM NEW.provider_model_key
 OR NEW.authorization_json::jsonb->>'workerId' IS DISTINCT FROM NEW.worker_id
 OR NEW.authorization_json::jsonb->>'writerId' IS DISTINCT FROM NEW.writer_id
 OR NEW.authorization_json::jsonb->>'authorityIdentityHash' IS DISTINCT FROM NEW.authority_identity_hash
 OR NEW.authorization_json::jsonb->>'executionLogin' IS DISTINCT FROM NEW.execution_login::text
 OR (NEW.authorization_json::jsonb->>'maxOutputTokens')::bigint IS DISTINCT FROM NEW.max_output_tokens
 OR (NEW.authorization_json::jsonb->>'supplierUpperBoundMinor')::bigint IS DISTINCT FROM NEW.supplier_upper_bound_minor
 OR NEW.authorization_json::jsonb->>'supplierCurrency' IS DISTINCT FROM NEW.supplier_currency
 THEN RAISE EXCEPTION 'Exact complete immutable authorization metadata required' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE' AND ((to_jsonb(NEW)-ARRAY['is_current','active','authorization_version']) IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['is_current','active','authorization_version']) OR NEW.authorization_version<>OLD.authorization_version+1 OR NOT OLD.is_current AND NEW.is_current) THEN RAISE EXCEPTION 'Versioned registration cannot rewrite physical identity or reactivate old authority' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER player_text_authorization_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.player_text_runtime_authorizations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_text_authorization();

CREATE FUNCTION dreamecho_operations.guard_player_text_dispatch()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb;b jsonb;s jsonb;p jsonb;actor jsonb;cp jsonb;manifest jsonb;receipt jsonb;job dreamecho_operations.jobs%ROWTYPE;auth dreamecho_operations.player_text_runtime_authorizations%ROWTYPE;fund dreamecho_commerce.player_turn_admissions%ROWTYPE;control dreamecho_interaction.turn_controls%ROWTYPE;writer dreamecho_operations.authority_continuity%ROWTYPE;lim bigint;n bigint;count_actors bigint;now_at timestamptz;
BEGIN
 IF current_role<>'dreamecho_core' OR (dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id)) IS NOT TRUE THEN RAISE EXCEPTION 'Actual World owner writer required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(NEW.binding_json,65536);j:=NEW.binding_json::jsonb;b:=j->'budget'->'body';s:=b->'scope';p:=b->'actors';cp:=nullif(current_setting('dreamecho.player_text_context',true),'')::jsonb;manifest:=nullif(current_setting('dreamecho.player_text_manifest',true),'')::jsonb;
 IF cp IS NULL OR manifest IS NULL OR jsonb_typeof(p)<>'array' OR jsonb_array_length(p)NOT BETWEEN 1 AND 3 OR (s->>'tenantId',s->>'principalId',s->>'region',s->>'instanceId',s->>'branchId') IS DISTINCT FROM(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)
 OR(j->>'schemaVersion',b->>'schemaVersion',b->>'kind')IS DISTINCT FROM('1','1','dreamecho.player_text.turn_budget.v1')
 OR j->'budget'->>'contentHash' IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(b)) THEN RAISE EXCEPTION 'Closed canonical frozen player budget required' USING ERRCODE='23514';END IF;
 IF (j->>'actorCharacterId',j->>'runtimeRequestHash',j->>'factoryRouteHash',j->>'physicalBindingHash',j->'worldAuthorization'->>'authorizationId',j->'job'->>'jobId',j->'job'->>'claimId',j->'job'->>'workerId') IS DISTINCT FROM(NEW.actor_character_id,NEW.request_hash,NEW.factory_route_hash,NEW.physical_binding_hash,NEW.authorization_id,NEW.job_id,NEW.claim_id,NEW.worker_id)
 OR(j->'job'->>'leaseGeneration')::bigint IS DISTINCT FROM NEW.lease_generation OR(j->'job'->>'leaseServiceVersion')::bigint IS DISTINCT FROM NEW.lease_service_version OR(j->'worldAuthorization'->>'revision')::bigint IS DISTINCT FROM NEW.authorization_revision OR(j->>'authorizedAt')::timestamptz IS DISTINCT FROM NEW.authorized_at OR(j->>'expiresAt')::timestamptz IS DISTINCT FROM NEW.expires_at OR j->'budget'->>'contentHash' IS DISTINCT FROM NEW.budget_hash THEN RAISE EXCEPTION 'Physical row must exactly match frozen binding' USING ERRCODE='23514';END IF;
 SELECT * INTO fund FROM dreamecho_commerce.player_turn_admissions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id);
 SELECT * INTO writer FROM dreamecho_operations.authority_continuity a WHERE(a.tenant_id,a.principal_id,a.region)=(NEW.tenant_id,NEW.principal_id,NEW.region)ORDER BY generation DESC LIMIT 1 FOR SHARE;
 SELECT * INTO control FROM dreamecho_interaction.turn_controls c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)FOR UPDATE;
 SELECT * INTO job FROM dreamecho_operations.jobs a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.job_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.job_id)FOR UPDATE;
 SELECT * INTO auth FROM dreamecho_operations.player_text_runtime_authorizations a WHERE(a.tenant_id,a.region,a.authorization_id,a.revision)=(NEW.tenant_id,NEW.region,NEW.authorization_id,NEW.authorization_revision)AND is_current AND active AND execution_login::text=session_user::text FOR SHARE;
 SELECT max_in_flight INTO lim FROM dreamecho_operations.provider_physical_roots a WHERE(a.tenant_id,a.region,a.physical_binding_hash)=(NEW.tenant_id,NEW.region,NEW.physical_binding_hash)FOR UPDATE;
 now_at:=clock_timestamp();
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)AND g.read_ready AND g.generation_ready AND g.governance_epoch=(cp->'governanceRevision'->>'scopeRevision')::bigint AND g.suppression_epoch=(cp->'governanceRevision'->>'suppressionEpoch')::bigint) THEN RAISE EXCEPTION 'Current governed actor projection required' USING ERRCODE='23514';END IF;
 IF fund.turn_id IS NULL OR control.business_outcome IS DISTINCT FROM 'OPEN' OR control.active_commit_attempt_id IS NOT NULL OR writer.ready IS NOT TRUE OR writer.old_writer_fenced IS NOT TRUE OR writer.generation IS DISTINCT FROM NEW.expected_authority_generation OR writer.proof_expires_at IS NULL OR writer.proof_expires_at<=clock_timestamp() OR writer.history_scope_hash IS DISTINCT FROM auth.authority_identity_hash OR writer.dispatch_budget_scope_hash IS DISTINCT FROM auth.authority_identity_hash OR writer.proof_hash IS DISTINCT FROM auth.authority_identity_hash
 OR NOT dreamecho_operations.author_execution_login_safe(session_user,false) OR auth.authorization_id IS NULL OR j->>'providerIdentity' IS DISTINCT FROM auth.provider_identity OR auth.worker_id IS DISTINCT FROM job.lease_owner OR auth.physical_binding_hash IS DISTINCT FROM NEW.physical_binding_hash OR auth.configuration_hash IS DISTINCT FROM j->'worldAuthorization'->>'configurationHash'
 OR job.job_id IS NULL OR job.state IS DISTINCT FROM 'LEASED' OR job.execution_fence IS DISTINCT FROM NEW.expected_fence OR job.claim_id IS DISTINCT FROM NEW.claim_id OR job.lease_owner IS DISTINCT FROM NEW.worker_id OR job.lease_generation IS DISTINCT FROM NEW.lease_generation OR job.lease_service_version IS DISTINCT FROM NEW.lease_service_version OR job.lease_until<=now_at OR job.deadline_at<=now_at
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.worker_services w WHERE w.service_login=job.worker_service_login AND w.region=NEW.region AND w.active AND w.authorization_version=job.lease_service_version)
 OR NEW.expires_at>job.lease_until OR NEW.expires_at>job.deadline_at OR NEW.expires_at<=now_at OR NEW.authorized_at>now_at OR NEW.creation_xid IS DISTINCT FROM pg_current_xact_id() OR control.execution_fence IS DISTINCT FROM NEW.expected_fence OR control.authority_generation IS DISTINCT FROM NEW.expected_authority_generation
 THEN RAISE EXCEPTION 'Actual original writer, immutable registration and live job claim required' USING ERRCODE='42501';END IF;
 IF (b->>'turnId',b->>'runId',b->>'commitKey',b->>'requestFingerprint',b->>'quoteId',b->>'taskHash',b->>'acceptedRouteHash',b->>'inputSourceId',b->>'inputHash') IS DISTINCT FROM(fund.turn_id,fund.run_id,fund.commit_key,fund.request_fingerprint,fund.quote_id,fund.task_hash,fund.route_hash,fund.input_source_id,fund.input_hash)
 OR(b->>'executionFence')::bigint IS DISTINCT FROM NEW.expected_fence OR(b->>'authorityGeneration')::bigint IS DISTINCT FROM NEW.expected_authority_generation
 OR(b->>'acceptedAt')::timestamptz IS DISTINCT FROM fund.accepted_at OR(b->>'deadlineAt')::timestamptz>job.deadline_at OR(b->>'deadlineAt')::timestamptz>job.lease_until OR NEW.expires_at>(b->>'deadlineAt')::timestamptz
 OR fund.route_json::jsonb->'model'->>'providerProfileKey' IS DISTINCT FROM auth.provider_profile_key OR fund.route_json::jsonb->'model'->>'providerModelKey' IS DISTINCT FROM auth.provider_model_key
 OR fund.route_json::jsonb->'model'->>'providerCostCurrency' IS DISTINCT FROM auth.supplier_currency OR auth.supplier_currency IS DISTINCT FROM NEW.supplier_currency OR auth.supplier_upper_bound_minor IS DISTINCT FROM NEW.supplier_upper_bound_minor
 THEN RAISE EXCEPTION 'Accepted original route and funding budget differ' USING ERRCODE='23514';END IF;
 SELECT count(*) INTO count_actors FROM jsonb_array_elements(p)x;
 SELECT x INTO actor FROM jsonb_array_elements(p)x WHERE x->>'actorCharacterId'=NEW.actor_character_id;
 IF actor IS NULL OR count_actors<>(SELECT count(DISTINCT x->>'actorCharacterId')FROM jsonb_array_elements(p)x)
 OR(b->>'normalCallLimit')::bigint<>count_actors OR(b->>'totalMaxOutputTokens')::numeric<>(SELECT sum((x->>'maxOutputTokens')::numeric)FROM jsonb_array_elements(p)x) OR(b->>'totalSupplierUpperBoundMinor')::numeric<>(SELECT sum((x->>'supplierUpperBoundMinor')::numeric)FROM jsonb_array_elements(p)x)
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(p)x WHERE(x->>'maxOutputTokens')::bigint IS DISTINCT FROM(fund.route_json::jsonb->>'effectiveMaxOutputTokens')::bigint OR(x->>'maxOutputTokens')::bigint>auth.max_output_tokens OR(x->>'supplierUpperBoundMinor')::bigint IS DISTINCT FROM auth.supplier_upper_bound_minor OR(x->>'callAttempt')::bigint<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_characters c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.character_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,x->>'actorCharacterId')AND present))
 OR(actor->>'stepId',actor->>'dispatchId',actor->>'providerCallId',actor->>'consumptionOperationId')IS DISTINCT FROM(NEW.step_id,NEW.dispatch_id,NEW.provider_call_id,NEW.consumption_operation_id)
 OR EXISTS(SELECT 1 FROM dreamecho_operations.player_text_dispatch_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)AND(x.budget_hash<>NEW.budget_hash OR x.factory_route_hash<>NEW.factory_route_hash))
 THEN RAISE EXCEPTION 'One immutable actual actor plan per original turn required' USING ERRCODE='23514';END IF;
 SELECT r.receipt INTO receipt FROM dreamecho_memory.context_receipts r WHERE(r.tenant_id,r.principal_id,r.region,r.instance_id,r.branch_id,r.turn_id,r.run_id,r.context_id,r.context_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,cp->>'contextId',cp->'contextReceipt'->>'contextHash');
 IF receipt IS NULL OR receipt IS DISTINCT FROM cp->'contextReceipt' OR cp->>'role' IS DISTINCT FROM 'actor' OR cp->'readScope'->>'observerCharacterId' IS DISTINCT FROM NEW.actor_character_id
 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_bindings d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id,d.dispatch_id,d.context_hash,d.manifest_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id,cp->'contextReceipt'->>'contextHash',manifest->>'manifestHash'))
 OR cp->'contextReceipt'->>'contextHash' IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_set(cp,'{contextReceipt}',(cp->'contextReceipt')-'contextHash')))
 OR manifest->>'manifestHash' IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(manifest-'manifestHash'))
 OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(manifest->'sources')x WHERE x->>'sourceId'=fund.input_source_id)
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(cp->'sourceManifest'->'sources')x WHERE NOT(manifest->'sources' @> jsonb_build_array(x)))
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(manifest->'sources')x WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources src WHERE(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id,src.revision,src.content_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,x->>'sourceId',(x->>'sourceRevision')::bigint,x->>'contentHash')AND src.lifecycle='ACTIVE'))
 THEN RAISE EXCEPTION 'Exact governed actual actor ContextPack receipt required' USING ERRCODE='23514';END IF;
 n:=dreamecho_operations.player_text_physical_in_flight(NEW.tenant_id,NEW.region,NEW.physical_binding_hash);IF lim IS NULL OR n>=lim THEN RAISE EXCEPTION 'Shared AUTHOR and World physical capacity exhausted' USING ERRCODE='55000';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER player_text_actual_dispatch BEFORE INSERT ON dreamecho_operations.player_text_dispatch_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_text_dispatch();

CREATE FUNCTION dreamecho_operations.bind_player_text_dispatch(raw text,context_pack text,context_id text,context_hash text,manifest_hash text,execution_manifest text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb;b jsonb;s jsonb;a jsonb;
BEGIN
 PERFORM dreamecho_operations.routing_canonical_json(raw,65536);PERFORM dreamecho_operations.routing_canonical_json(context_pack,262144);PERFORM dreamecho_operations.routing_canonical_json(execution_manifest,262144);j:=raw::jsonb;b:=j->'budget'->'body';s:=b->'scope';
 IF(context_pack::jsonb->>'contextId',context_pack::jsonb->'contextReceipt'->>'contextHash',execution_manifest::jsonb->>'manifestHash')IS DISTINCT FROM(context_id,context_hash,manifest_hash)THEN RAISE EXCEPTION 'Context metadata differs' USING ERRCODE='23514';END IF;
 SELECT x INTO a FROM jsonb_array_elements(b->'actors')x WHERE x->>'actorCharacterId'=j->>'actorCharacterId';
 PERFORM set_config('dreamecho.player_text_context',context_pack,true);PERFORM set_config('dreamecho.player_text_manifest',execution_manifest,true);
 INSERT INTO dreamecho_operations.player_text_dispatch_bindings(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,actor_character_id,step_id,provider_call_id,consumption_operation_id,physical_binding_hash,authorization_id,authorization_revision,budget_hash,binding_json,binding_hash,request_hash,factory_route_hash,expected_fence,expected_authority_generation,job_id,claim_id,worker_id,lease_generation,lease_service_version,authorized_at,expires_at,supplier_currency,supplier_upper_bound_minor)
 VALUES(s->>'tenantId',s->>'principalId',s->>'region',s->>'instanceId',s->>'branchId',b->>'turnId',b->>'runId',a->>'dispatchId',j->>'actorCharacterId',a->>'stepId',a->>'providerCallId',a->>'consumptionOperationId',j->>'physicalBindingHash',j->'worldAuthorization'->>'authorizationId',(j->'worldAuthorization'->>'revision')::bigint,j->'budget'->>'contentHash',raw,dreamecho_commerce.performance_account_raw_hash(raw),j->>'runtimeRequestHash',j->>'factoryRouteHash',(b->>'executionFence')::bigint,(b->>'authorityGeneration')::bigint,j->'job'->>'jobId',j->'job'->>'claimId',j->'job'->>'workerId',(j->'job'->>'leaseGeneration')::bigint,(j->'job'->>'leaseServiceVersion')::bigint,(j->>'authorizedAt')::timestamptz,(j->>'expiresAt')::timestamptz,b->>'supplierCurrency',(a->>'supplierUpperBoundMinor')::bigint);
 PERFORM set_config('dreamecho.player_text_context','',true);PERFORM set_config('dreamecho.player_text_manifest','',true);
END $$;

CREATE FUNCTION dreamecho_operations.guard_player_text_observation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE b dreamecho_operations.player_text_dispatch_bindings%ROWTYPE;j jsonb;
BEGIN
 PERFORM dreamecho_operations.routing_canonical_json(NEW.observation_json,16384);j:=NEW.observation_json::jsonb;
 SELECT * INTO b FROM dreamecho_operations.player_text_dispatch_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id,x.dispatch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id);
 IF b.dispatch_id IS NULL OR(j->>'providerCallId',j->>'dispatchAuthorizationId',j->>'runtimeRequestHash')IS DISTINCT FROM(b.provider_call_id,b.dispatch_id,b.request_hash)OR(j->>'executionFence')::bigint IS DISTINCT FROM b.expected_fence OR(j->>'authorityGeneration')::bigint IS DISTINCT FROM b.expected_authority_generation THEN RAISE EXCEPTION 'Observation must bind original consumed dispatch' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER player_text_observation_guard BEFORE INSERT ON dreamecho_operations.player_text_runtime_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_text_observation();
REVOKE ALL ON FUNCTION dreamecho_operations.guard_player_text_authorization(),dreamecho_operations.guard_player_text_dispatch(),dreamecho_operations.guard_player_text_observation(),dreamecho_operations.bind_player_text_dispatch(text,text,text,text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.guard_player_text_dispatch(),dreamecho_operations.guard_player_text_observation(),dreamecho_operations.bind_player_text_dispatch(text,text,text,text,text,text),dreamecho_operations.player_text_physical_in_flight(text,text,text)TO dreamecho_core;
RESET ROLE;
