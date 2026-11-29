-- Governed, idempotent memory admission. No model or worker gets database grants.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_memory.learning_receipts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 candidate_id dreamecho_identity.opaque_id NOT NULL CHECK(candidate_id ~ '^de_candidate_'),
 observer_id dreamecho_identity.opaque_id NOT NULL CHECK(observer_id ~ '^de_character_'),
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 candidate_source_id dreamecho_identity.opaque_id NOT NULL,
 request_fingerprint dreamecho_identity.digest NOT NULL,
 policy_version text NOT NULL CHECK(policy_version='dreamecho.memory.learning.v1'),
 layer text NOT NULL CHECK(layer IN('L1','L2','L3','L4','L5')),
 view_kind text NOT NULL CHECK(view_kind IN('STORY_PERSONA','CHARACTER_PERSPECTIVE','ACCOUNT_PREFERENCE','UNSUPPORTED')),
 facet text NOT NULL CHECK(length(facet) BETWEEN 1 AND 128),
 purpose text NOT NULL CHECK(purpose IN('story_generation','character_response')),
 disposition text NOT NULL CHECK(disposition IN ('accepted','held','rejected')),
 reason text NOT NULL CHECK(length(reason) BETWEEN 1 AND 96),
 memory_id dreamecho_identity.opaque_id,
 fact_id dreamecho_identity.opaque_id,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,candidate_id,observer_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,memory_id),
 CHECK((disposition='accepted')=(memory_id IS NOT NULL)),
 CHECK(disposition<>'accepted' OR view_kind IN('STORY_PERSONA','CHARACTER_PERSPECTIVE')),
 CHECK(fact_id IS NULL OR memory_id IS NOT NULL),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,candidate_source_id) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,memory_id) REFERENCES dreamecho_memory.records(tenant_id,principal_id,region,instance_id,branch_id,memory_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.commit_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_memory.learning_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.learning_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_memory.learning_receipts TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id) AND dreamecho_operations.observer_matches(observer_id));
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.learning_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
GRANT SELECT,INSERT ON dreamecho_memory.learning_receipts TO dreamecho_core;
CREATE INDEX learning_receipts_turn ON dreamecho_memory.learning_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,observer_id);

CREATE TABLE dreamecho_memory.learning_setting_receipts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 idempotency_key text NOT NULL CHECK(length(idempotency_key) BETWEEN 16 AND 128),
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 receipt jsonb NOT NULL CHECK(jsonb_typeof(receipt)='object'),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,idempotency_key),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_memory.governance_controls
);
ALTER TABLE dreamecho_memory.learning_setting_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.learning_setting_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_memory.learning_setting_receipts TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.learning_setting_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
GRANT SELECT,INSERT ON dreamecho_memory.learning_setting_receipts TO dreamecho_core;

-- Durable asynchronous projections reference the same original committed
-- sources as Operations. Neither the queue nor discovery stores dialogue text.
CREATE FUNCTION dreamecho_memory.learning_job_command_valid(j jsonb) RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE binding jsonb;identity_value jsonb;experience jsonb;source_value jsonb;k text;seen text[]='{}';key_value text;
 top_keys text[]=ARRAY['schemaVersion','policyVersion','jobId','originalJobId','turnId','runId','commitKey','inputFingerprint','serviceLogin','sceneId','worldEventId','candidateSourceId','deliverySourceId','acceptedSessionEpoch','acceptedAuthorizationVersion','binding','experiences'];
 binding_keys text[]=ARRAY['identity','candidateId','commitAttemptId','contextReceiptId','contextHash','sourceManifestHash','expectedRevision','fence','authorityGeneration','planRevision'];
 identity_keys text[]=ARRAY['turnId','runId','commitKey','inputFingerprint'];
 experience_keys text[]=ARRAY['observationId','observerId','sceneId','turnId','runId','eventId','kind','source','eventSequence','worldRevision','occurredAt'];
BEGIN
 IF jsonb_typeof(j) IS DISTINCT FROM 'object' OR octet_length(j::text)>262144 OR (j?&top_keys) IS DISTINCT FROM true OR j-top_keys<>'{}'::jsonb THEN RETURN false;END IF;
 IF j->>'schemaVersion' IS DISTINCT FROM '1' OR j->>'policyVersion' IS DISTINCT FROM 'dreamecho.memory.learning.v1' THEN RETURN false;END IF;
 FOREACH k IN ARRAY ARRAY['schemaVersion','policyVersion','jobId','originalJobId','turnId','runId','commitKey','inputFingerprint','serviceLogin','sceneId','worldEventId','candidateSourceId','deliverySourceId'] LOOP
  IF jsonb_typeof(j->k) IS DISTINCT FROM 'string' THEN RETURN false;END IF;
 END LOOP;
 FOREACH k IN ARRAY ARRAY['acceptedSessionEpoch','acceptedAuthorizationVersion'] LOOP
  IF jsonb_typeof(j->k) IS DISTINCT FROM 'number' OR j->>k!~'^(0|[1-9][0-9]{0,15})$' OR (j->>k)::numeric>9007199254740991 THEN RETURN false;END IF;
 END LOOP;
 IF (j->>'acceptedAuthorizationVersion')::bigint<1 OR j->>'serviceLogin'!~'^[A-Za-z_][A-Za-z0-9_]{0,62}$' OR j->>'candidateSourceId'=j->>'deliverySourceId' THEN RETURN false;END IF;
 binding=j->'binding';identity_value=binding->'identity';
 IF jsonb_typeof(binding) IS DISTINCT FROM 'object' OR (binding?&binding_keys) IS DISTINCT FROM true OR binding-binding_keys<>'{}'::jsonb OR jsonb_typeof(identity_value) IS DISTINCT FROM 'object' OR (identity_value?&identity_keys) IS DISTINCT FROM true OR identity_value-identity_keys<>'{}'::jsonb THEN RETURN false;END IF;
 FOREACH k IN ARRAY identity_keys LOOP
  IF jsonb_typeof(identity_value->k) IS DISTINCT FROM 'string' OR identity_value->>k IS DISTINCT FROM j->>k THEN RETURN false;END IF;
 END LOOP;
 FOREACH k IN ARRAY ARRAY['candidateId','commitAttemptId','contextReceiptId','contextHash','sourceManifestHash'] LOOP
  IF jsonb_typeof(binding->k) IS DISTINCT FROM 'string' THEN RETURN false;END IF;
 END LOOP;
 IF binding->>'candidateId'!~'^de_candidate_[0-9a-hjkmnp-tv-z]{26}$' OR binding->>'commitAttemptId'!~'^de_commitattempt_[0-9a-hjkmnp-tv-z]{26}$' OR binding->>'contextReceiptId'!~'^de_context_[0-9a-hjkmnp-tv-z]{26}$' OR binding->>'contextHash'!~'^sha256:[0-9a-f]{64}$' OR binding->>'sourceManifestHash'!~'^sha256:[0-9a-f]{64}$' THEN RETURN false;END IF;
 FOREACH k IN ARRAY ARRAY['expectedRevision','fence','authorityGeneration','planRevision'] LOOP
  IF jsonb_typeof(binding->k) IS DISTINCT FROM 'number' OR binding->>k!~'^(0|[1-9][0-9]{0,15})$' OR (binding->>k)::numeric>9007199254740991 OR (k<>'expectedRevision' AND (binding->>k)::bigint<1) THEN RETURN false;END IF;
 END LOOP;
 IF jsonb_typeof(j->'experiences') IS DISTINCT FROM 'array' THEN RETURN false;END IF;
 IF jsonb_array_length(j->'experiences')>64 THEN RETURN false;END IF;
 FOR experience IN SELECT jsonb_array_elements(j->'experiences') LOOP
  IF jsonb_typeof(experience) IS DISTINCT FROM 'object' OR (experience?&experience_keys) IS DISTINCT FROM true OR experience-experience_keys<>'{}'::jsonb THEN RETURN false;END IF;
  FOREACH k IN ARRAY ARRAY['observationId','observerId','sceneId','turnId','runId','eventId','kind','occurredAt'] LOOP
   IF jsonb_typeof(experience->k) IS DISTINCT FROM 'string' THEN RETURN false;END IF;
  END LOOP;
  IF experience->>'turnId' IS DISTINCT FROM j->>'turnId' OR experience->>'runId' IS DISTINCT FROM j->>'runId' OR experience->>'eventId' IS DISTINCT FROM j->>'worldEventId' OR experience->>'kind' NOT IN('player_input','approved_delivery') THEN RETURN false;END IF;
  FOREACH k IN ARRAY ARRAY['eventSequence','worldRevision'] LOOP
   IF jsonb_typeof(experience->k) IS DISTINCT FROM 'number' OR experience->>k!~'^[1-9][0-9]{0,15}$' OR (experience->>k)::numeric>9007199254740991 THEN RETURN false;END IF;
  END LOOP;
  source_value=experience->'source';
  IF jsonb_typeof(source_value) IS DISTINCT FROM 'object' OR (source_value?&ARRAY['sourceId','sourceRevision','contentHash']) IS DISTINCT FROM true OR source_value-ARRAY['sourceId','sourceRevision','contentHash']<>'{}'::jsonb OR jsonb_typeof(source_value->'sourceId') IS DISTINCT FROM 'string' OR jsonb_typeof(source_value->'contentHash') IS DISTINCT FROM 'string' OR jsonb_typeof(source_value->'sourceRevision') IS DISTINCT FROM 'number' THEN RETURN false;END IF;
  IF source_value->>'sourceId'!~'^de_source_[0-9a-hjkmnp-tv-z]{26}$' OR source_value->>'contentHash'!~'^sha256:[0-9a-f]{64}$' OR source_value->>'sourceRevision'!~'^[1-9][0-9]{0,15}$' OR (source_value->>'sourceRevision')::numeric>9007199254740991 OR source_value->>'sourceId'=j->>'candidateSourceId' OR (experience->>'kind'='approved_delivery' AND source_value->>'sourceId' IS DISTINCT FROM j->>'deliverySourceId') THEN RETURN false;END IF;
  key_value=(experience->>'observationId')||'/'||(experience->>'observerId');
  IF key_value=ANY(seen) THEN RETURN false;END IF;seen=array_append(seen,key_value);
 END LOOP;
 RETURN true;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.learning_job_command_valid(jsonb) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.learning_job_command_valid(jsonb) TO dreamecho_core;

CREATE TABLE dreamecho_memory.learning_jobs (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 job_id dreamecho_identity.opaque_id NOT NULL CHECK(job_id ~ '^de_job_'),
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 original_job_id dreamecho_identity.opaque_id NOT NULL,
 commit_key dreamecho_identity.opaque_id NOT NULL CHECK(commit_key ~ '^de_commit_'),
 input_fingerprint dreamecho_identity.digest NOT NULL,
 service_login text NOT NULL REFERENCES dreamecho_operations.worker_services(service_login),
 policy_version text NOT NULL DEFAULT 'dreamecho.memory.learning.v1' CHECK(policy_version='dreamecho.memory.learning.v1'),
 world_event_id dreamecho_identity.opaque_id NOT NULL,
 candidate_source_id dreamecho_identity.opaque_id NOT NULL,
 delivery_source_id dreamecho_identity.opaque_id NOT NULL,
 command jsonb NOT NULL CHECK(jsonb_typeof(command)='object' AND octet_length(command::text)<=131072),
 command_fingerprint dreamecho_identity.digest NOT NULL,
 state text NOT NULL DEFAULT 'PENDING' CHECK(state IN('PENDING','LEASED','COMPLETE','HELD','SKIPPED','ERASED','DEAD_LETTER')),
 reason text NOT NULL DEFAULT '' CHECK(length(reason)<=96),
 next_candidate integer NOT NULL DEFAULT 0 CHECK(next_candidate BETWEEN 0 AND 192),
 next_experience integer NOT NULL DEFAULT 0 CHECK(next_experience BETWEEN 0 AND 64),
 retry_count integer NOT NULL DEFAULT 0 CHECK(retry_count BETWEEN 0 AND 5),
 lease_owner dreamecho_identity.opaque_id,
 claim_id dreamecho_identity.opaque_id,
 lease_generation dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 lease_service_version dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 lease_until timestamptz,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 available_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,job_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 CHECK(dreamecho_memory.learning_job_command_valid(command)),
 CHECK((command->>'jobId'=job_id::text AND command->>'turnId'=turn_id::text AND command->>'runId'=run_id::text AND command->>'originalJobId'=original_job_id::text AND command->>'serviceLogin'=service_login AND command->>'candidateSourceId'=candidate_source_id::text AND command->>'deliverySourceId'=delivery_source_id::text AND command->>'worldEventId'=world_event_id::text AND command->>'commitKey'=commit_key::text AND command->>'inputFingerprint'=input_fingerprint::text AND command->>'policyVersion'=policy_version) IS TRUE),
 CHECK(command_fingerprint='sha256:'||encode(sha256(convert_to(dreamecho_operations.routing_jcs_value(command,0),'UTF8')),'hex')),
 CHECK(state<>'LEASED' OR(lease_owner IS NOT NULL AND claim_id IS NOT NULL AND lease_generation>0 AND lease_service_version>0 AND lease_until IS NOT NULL)),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,original_job_id) REFERENCES dreamecho_operations.jobs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,job_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,candidate_source_id) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,delivery_source_id) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,world_event_id) REFERENCES dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.commit_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_memory.learning_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.learning_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_memory.learning_jobs TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY assigned_metadata ON dreamecho_memory.learning_jobs TO dreamecho_job_discovery
 USING(service_login=session_user AND EXISTS(SELECT 1 FROM dreamecho_operations.worker_services s WHERE s.service_login=learning_jobs.service_login AND s.region=learning_jobs.region AND s.active));
GRANT SELECT,INSERT,UPDATE ON dreamecho_memory.learning_jobs TO dreamecho_core;
GRANT USAGE ON SCHEMA dreamecho_memory TO dreamecho_job_discovery;
GRANT SELECT(tenant_id,principal_id,region,instance_id,branch_id,job_id,turn_id,run_id,commit_key,input_fingerprint,service_login,state,available_at,lease_until) ON dreamecho_memory.learning_jobs TO dreamecho_job_discovery;
CREATE INDEX learning_jobs_due ON dreamecho_memory.learning_jobs(service_login,region,available_at,job_id,turn_id) WHERE state IN('PENDING','LEASED');

CREATE FUNCTION dreamecho_memory.guard_learning_job() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE current_version bigint;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Learning identity cannot be removed' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.state<>'PENDING' OR NEW.next_candidate<>0 OR NEW.next_experience<>0 OR NEW.retry_count<>0 OR NEW.lease_generation<>0 OR NEW.lease_owner IS NOT NULL OR NEW.claim_id IS NOT NULL THEN RAISE EXCEPTION 'Learning starts pending without a lease' USING ERRCODE='23514';END IF;
  NEW.created_at:=clock_timestamp();NEW.available_at:=NEW.created_at;RETURN NEW;
 END IF;
 IF(to_jsonb(NEW)-ARRAY['state','reason','next_candidate','next_experience','retry_count','lease_owner','claim_id','lease_generation','lease_service_version','lease_until','available_at']) IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['state','reason','next_candidate','next_experience','retry_count','lease_owner','claim_id','lease_generation','lease_service_version','lease_until','available_at']) THEN RAISE EXCEPTION 'Learning origin is immutable' USING ERRCODE='23514';END IF;
 IF NEW.available_at<OLD.available_at THEN RAISE EXCEPTION 'Learning scheduling clock cannot regress' USING ERRCODE='23514';END IF;
 SELECT authorization_version INTO current_version FROM dreamecho_operations.worker_services WHERE service_login=NEW.service_login AND region=NEW.region AND active FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Current assigned service is required' USING ERRCODE='23514';END IF;
 IF NEW.lease_generation<>OLD.lease_generation THEN
  IF NEW.lease_generation<>OLD.lease_generation+1 OR NEW.state<>'LEASED' OR OLD.state NOT IN('PENDING','LEASED') OR(OLD.state='LEASED' AND OLD.lease_until>clock_timestamp()) OR OLD.retry_count>=5 OR NEW.retry_count<>OLD.retry_count+(CASE WHEN OLD.state='LEASED' THEN 1 ELSE 0 END) OR NEW.next_candidate<>OLD.next_candidate OR NEW.next_experience<>OLD.next_experience OR NEW.lease_service_version<>current_version OR NEW.lease_until<=clock_timestamp() OR NEW.lease_until>clock_timestamp()+interval '90 seconds' THEN RAISE EXCEPTION 'Invalid learning claim' USING ERRCODE='23514';END IF;
 ELSIF NEW.state='DEAD_LETTER' AND OLD.retry_count>=5 AND OLD.state='LEASED' AND OLD.lease_until<=clock_timestamp() THEN
  IF NEW.next_candidate<>OLD.next_candidate OR NEW.next_experience<>OLD.next_experience OR NEW.retry_count<>OLD.retry_count THEN RAISE EXCEPTION 'Exhaustion cannot advance learning' USING ERRCODE='23514';END IF;
 ELSE
  IF OLD.state<>'LEASED' OR OLD.lease_until<=clock_timestamp() OR NEW.state='LEASED' OR NEW.next_candidate<OLD.next_candidate OR NEW.next_experience<OLD.next_experience OR NEW.retry_count<>OLD.retry_count OR(NEW.lease_owner,NEW.claim_id,NEW.lease_service_version,NEW.lease_until) IS DISTINCT FROM(OLD.lease_owner,OLD.claim_id,OLD.lease_service_version,OLD.lease_until) OR NEW.lease_service_version<>current_version THEN RAISE EXCEPTION 'Current exact learning claim required' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.guard_learning_job() FROM PUBLIC,dreamecho_runtime;
CREATE TRIGGER learning_job_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.learning_jobs FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_learning_job();
RESET ROLE;
