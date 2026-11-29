-- D1 AUTHOR text/tags only. One existing CREDIT wallet; real account operations.
-- Core owns closed schema/JCS/purpose/execution proof. SQL owns relational,
-- exact raw-hash, source, control, quota, hold and terminal closure.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_commerce.reservation_anchors (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 reservation_id dreamecho_identity.opaque_id NOT NULL,
 anchor_kind text NOT NULL CHECK(anchor_kind IN('world_turn','account_operation')),
 account_id dreamecho_identity.opaque_id,currency text NOT NULL,
 legacy_reservation_id dreamecho_identity.opaque_id,operation_id dreamecho_identity.opaque_id,
 PRIMARY KEY(tenant_id,principal_id,region,reservation_id),
 UNIQUE(tenant_id,principal_id,region,reservation_id,account_id,currency),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,principal_id,region,account_id,currency) REFERENCES dreamecho_commerce.accounts(tenant_id,principal_id,region,account_id,currency),
 FOREIGN KEY(tenant_id,principal_id,region,legacy_reservation_id) REFERENCES dreamecho_commerce.reservations(tenant_id,principal_id,region,reservation_id),
 CHECK((anchor_kind='world_turn' AND legacy_reservation_id=reservation_id AND operation_id IS NULL AND account_id IS NOT NULL)
 OR(anchor_kind='account_operation' AND legacy_reservation_id IS NULL AND operation_id IS NOT NULL AND currency='CREDIT'))
);
CREATE TABLE dreamecho_commerce.performance_admissions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_perfop_[0-9a-hjkmnp-tv-z]{26}$'),owner_scope_hash dreamecho_identity.digest NOT NULL,
 operation_family text NOT NULL DEFAULT 'performance_admission' CHECK(operation_family='performance_admission'),
 operation_type text NOT NULL CHECK(operation_type='authoring_performance_operation.create'),target_id text NOT NULL CHECK(target_id='authoring-performance-operations'),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 allocations_json text NOT NULL CHECK(octet_length(allocations_json) BETWEEN 2 AND 262144 AND jsonb_typeof(allocations_json::jsonb)='array'),allocation_hash dreamecho_identity.digest NOT NULL,
 request_json text NOT NULL CHECK(octet_length(request_json) BETWEEN 2 AND 16384 AND jsonb_typeof(request_json::jsonb)='object'),
 quote_id dreamecho_identity.opaque_id NOT NULL,quote_hash dreamecho_identity.digest NOT NULL,quote_tag text NOT NULL,task_hash dreamecho_identity.digest NOT NULL,
 input_source_id dreamecho_identity.opaque_id NOT NULL,input_source_revision dreamecho_identity.safe_counter NOT NULL CHECK(input_source_revision>0),input_hash dreamecho_identity.digest NOT NULL,input_canonical_bytes integer NOT NULL CHECK(input_canonical_bytes BETWEEN 1 AND 262144),
 reservation_id dreamecho_identity.opaque_id NOT NULL,
 private_json text NOT NULL CHECK(octet_length(private_json) BETWEEN 2 AND 1048576 AND jsonb_typeof(private_json::jsonb)='object'),private_hash dreamecho_identity.digest NOT NULL,
 admission_json text NOT NULL CHECK(octet_length(admission_json) BETWEEN 2 AND 262144 AND jsonb_typeof(admission_json::jsonb)='object'),content_hash dreamecho_identity.digest NOT NULL,tag text NOT NULL,
 response_json text NOT NULL CHECK(octet_length(response_json) BETWEEN 2 AND 262144 AND jsonb_typeof(response_json::jsonb)='object'),response_hash dreamecho_identity.digest NOT NULL,
 accepted_at_text text NOT NULL,accepted_at_ns numeric GENERATED ALWAYS AS(dreamecho_commerce.performance_account_timestamp_ns(accepted_at_text)) STORED,
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL,accepted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(accepted_authorization_version>0),accepted_subject_expires_at text NOT NULL,
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(tenant_id,principal_id,region,operation_family,idempotency_key),UNIQUE(tenant_id,principal_id,region,quote_id),UNIQUE(tenant_id,principal_id,region,reservation_id),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,principal_id,region,quote_id) REFERENCES dreamecho_commerce.performance_retail_quotes(tenant_id,principal_id,region,quote_id),
 CHECK(owner_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,principal_id,region)),
 CHECK(private_hash=dreamecho_commerce.performance_account_raw_hash(private_json) AND content_hash=dreamecho_commerce.performance_account_raw_hash(admission_json) AND response_hash=dreamecho_commerce.performance_account_raw_hash(response_json))
);
CREATE TABLE dreamecho_commerce.performance_operation_controls (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,
 control_version dreamecho_identity.safe_counter NOT NULL CHECK(control_version>0),fence dreamecho_identity.safe_counter NOT NULL CHECK(fence>0),authority_generation dreamecho_identity.safe_counter NOT NULL CHECK(authority_generation>0),
 status text NOT NULL CHECK(status IN('accepted','running','prepared','reconciling','committed','aborted')),business_outcome text NOT NULL CHECK(business_outcome IN('OPEN','COMMITTED','ABORTED')),
 assigned_service_login name NOT NULL,worker_id text NOT NULL,assignment_id text NOT NULL,writer_id text NOT NULL,writer_evidence_hash dreamecho_identity.digest NOT NULL,
 commit_key dreamecho_identity.opaque_id NOT NULL,deadline_text text NOT NULL,
 prepared_result_id dreamecho_identity.opaque_id,prepared_source_id dreamecho_identity.opaque_id,prepared_source_revision dreamecho_identity.safe_counter,prepared_source_hash dreamecho_identity.digest,
 prepared_fence dreamecho_identity.safe_counter,prepared_manifest_hash dreamecho_identity.digest,prepared_manifest_json text CHECK(prepared_manifest_json IS NULL OR octet_length(prepared_manifest_json)<=8192),prepared_at_text text,
 execution_evidence_json text CHECK(execution_evidence_json IS NULL OR octet_length(execution_evidence_json)<=65536),execution_evidence_hash dreamecho_identity.digest,
 terminal_hash dreamecho_identity.digest,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_admissions DEFERRABLE INITIALLY DEFERRED,
 CHECK((business_outcome='COMMITTED')=(status='committed') AND (business_outcome='ABORTED')=(status='aborted')),
 CHECK((business_outcome='OPEN')=(terminal_hash IS NULL)),
 CHECK(length(worker_id) BETWEEN 1 AND 128 AND length(assignment_id) BETWEEN 1 AND 128 AND length(writer_id) BETWEEN 1 AND 256)
);
CREATE INDEX performance_open_owner ON dreamecho_commerce.performance_operation_controls(tenant_id,principal_id,region) WHERE business_outcome='OPEN';
CREATE TABLE dreamecho_commerce.account_money_reservations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 reservation_id dreamecho_identity.opaque_id NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 account_id dreamecho_identity.opaque_id,currency text NOT NULL CHECK(currency='CREDIT'),
 reserved_units dreamecho_commerce.credit_units NOT NULL,held_units dreamecho_commerce.credit_units NOT NULL,captured_units dreamecho_commerce.credit_units NOT NULL DEFAULT 0,released_units dreamecho_commerce.credit_units NOT NULL DEFAULT 0,capture_transaction_id dreamecho_identity.opaque_id,
 PRIMARY KEY(tenant_id,principal_id,region,reservation_id),UNIQUE(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,reservation_id) REFERENCES dreamecho_commerce.reservation_anchors DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_admissions DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,account_id,currency) REFERENCES dreamecho_commerce.accounts(tenant_id,principal_id,region,account_id,currency),
 FOREIGN KEY(tenant_id,principal_id,region,capture_transaction_id,currency) REFERENCES dreamecho_commerce.ledger_transactions(tenant_id,principal_id,region,transaction_id,currency),
 CHECK(reserved_units=held_units+captured_units+released_units),
 CHECK((account_id IS NULL AND reserved_units=0 AND held_units=0 AND captured_units=0 AND released_units=0 AND capture_transaction_id IS NULL) OR(account_id IS NOT NULL AND reserved_units>0)),
 CHECK((captured_units=0)=(capture_transaction_id IS NULL))
);
ALTER TABLE dreamecho_commerce.performance_quota_buckets ADD COLUMN counter_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 0;
CREATE TABLE dreamecho_commerce.performance_quota_allocations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,reservation_id dreamecho_identity.opaque_id NOT NULL,
 logical_quota_key text NOT NULL CHECK(logical_quota_key ~ '^[a-z][a-z0-9_]{0,63}$'),calendar_kind text NOT NULL CHECK(calendar_kind IN('day','month')),window_start date NOT NULL,window_end date NOT NULL,
 hard_quantity integer NOT NULL CHECK(hard_quantity=1),free_quantity integer NOT NULL CHECK(free_quantity IN(0,1)),allocation_state text NOT NULL CHECK(allocation_state IN('RESERVED','USED','RELEASED')),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id,logical_quota_key,calendar_kind,window_start),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_admissions DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,reservation_id) REFERENCES dreamecho_commerce.reservation_anchors,
 FOREIGN KEY(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start) REFERENCES dreamecho_commerce.performance_quota_buckets,
 CHECK(CASE calendar_kind WHEN 'day' THEN window_end=window_start+1 ELSE extract(day FROM window_start)=1 AND window_end=(window_start+interval '1 month')::date END)
);
CREATE TABLE dreamecho_commerce.performance_quota_mutations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 logical_quota_key text NOT NULL,calendar_kind text NOT NULL,window_start date NOT NULL,counter_revision dreamecho_identity.safe_counter NOT NULL CHECK(counter_revision>0),transition_kind text NOT NULL CHECK(transition_kind IN('reserve','use','release')),
 previous_json text NOT NULL,next_json text NOT NULL,delta_hash dreamecho_identity.digest NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,counter_revision),
 UNIQUE(tenant_id,principal_id,region,operation_id,logical_quota_key,calendar_kind,window_start,transition_kind),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,logical_quota_key,calendar_kind,window_start) REFERENCES dreamecho_commerce.performance_quota_allocations DEFERRABLE INITIALLY DEFERRED,
 CHECK(octet_length(previous_json)<=1024 AND octet_length(next_json)<=1024 AND jsonb_typeof(previous_json::jsonb)='object' AND jsonb_typeof(next_json::jsonb)='object')
);
CREATE TABLE dreamecho_commerce.performance_terminal_receipts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 terminal_kind text NOT NULL CHECK(terminal_kind IN('committed','aborted')),admission_hash dreamecho_identity.digest NOT NULL,request_fingerprint dreamecho_identity.digest NOT NULL,
 settlement_id dreamecho_identity.opaque_id,decision_id dreamecho_identity.opaque_id,release_operation_id dreamecho_identity.opaque_id,
 control_version dreamecho_identity.safe_counter NOT NULL,fence dreamecho_identity.safe_counter NOT NULL,next_fence dreamecho_identity.safe_counter,authority_generation dreamecho_identity.safe_counter NOT NULL,
 evidence_json text NOT NULL CHECK(octet_length(evidence_json)<=65536),evidence_hash dreamecho_identity.digest NOT NULL,
 result_source_id dreamecho_identity.opaque_id,result_source_revision dreamecho_identity.safe_counter,result_source_hash dreamecho_identity.digest,
 terminal_json text NOT NULL CHECK(octet_length(terminal_json) BETWEEN 2 AND 262144 AND jsonb_typeof(terminal_json::jsonb)='object'),private_json text NOT NULL CHECK(octet_length(private_json) BETWEEN 2 AND 1048576),private_hash dreamecho_identity.digest NOT NULL,content_hash dreamecho_identity.digest NOT NULL,tag text NOT NULL,allocation_hash dreamecho_identity.digest NOT NULL,occurred_at_text text NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(tenant_id,principal_id,region,operation_id,content_hash),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_admissions,
 CHECK(content_hash=dreamecho_commerce.performance_account_raw_hash(terminal_json)AND private_hash=dreamecho_commerce.performance_account_raw_hash(private_json)),
 CHECK((terminal_kind='committed' AND settlement_id IS NOT NULL AND decision_id IS NULL AND release_operation_id IS NULL AND result_source_id IS NOT NULL AND result_source_revision IS NOT NULL AND result_source_hash IS NOT NULL AND next_fence IS NULL)
 OR(terminal_kind='aborted' AND settlement_id IS NULL AND decision_id IS NOT NULL AND release_operation_id IS NOT NULL AND result_source_id IS NULL AND result_source_revision IS NULL AND result_source_hash IS NULL AND next_fence>fence))
);
CREATE TABLE dreamecho_commerce.performance_cancellation_decisions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 command_family text NOT NULL DEFAULT 'performance_cancellation' CHECK(command_family='performance_cancellation'),idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 request_json text NOT NULL CHECK(octet_length(request_json) BETWEEN 2 AND 4096),decision_json text NOT NULL CHECK(octet_length(decision_json) BETWEEN 2 AND 262144),content_hash dreamecho_identity.digest NOT NULL,tag text NOT NULL,
 response_json text NOT NULL CHECK(octet_length(response_json) BETWEEN 2 AND 262144),response_hash dreamecho_identity.digest NOT NULL,decided_at_text text NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,command_family,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_terminal_receipts,
 CHECK(content_hash=dreamecho_commerce.performance_account_raw_hash(decision_json) AND response_hash=dreamecho_commerce.performance_account_raw_hash(response_json))
);
CREATE TABLE dreamecho_content.generation_governance (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),revision dreamecho_identity.safe_counter NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region),FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals
);
CREATE TABLE dreamecho_content.generation_sources (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,source_id dreamecho_identity.opaque_id NOT NULL CHECK(source_id ~ '^de_gensource_[0-9a-hjkmnp-tv-z]{26}$'),source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision=1),owner_scope_hash dreamecho_identity.digest NOT NULL,
 source_kind text NOT NULL CHECK(source_kind IN('INPUT','RESULT')),operation_id dreamecho_identity.opaque_id NOT NULL,
 content_hash dreamecho_identity.digest NOT NULL,canonical_bytes integer NOT NULL,body_json text,body_state text NOT NULL CHECK(body_state IN('AVAILABLE','ERASED')),
 source_epoch dreamecho_identity.safe_counter NOT NULL CHECK(source_epoch>0),owner_governance_epoch dreamecho_identity.safe_counter NOT NULL,dependency_manifest_hash dreamecho_identity.digest NOT NULL,dependencies_json text NOT NULL CHECK(octet_length(dependencies_json) BETWEEN 2 AND 16384 AND jsonb_typeof(dependencies_json::jsonb)='array'),
 creation_evidence_json text NOT NULL CHECK(octet_length(creation_evidence_json) BETWEEN 2 AND 16384),created_at_text text NOT NULL,erased_at_text text,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,source_id,source_revision),UNIQUE(tenant_id,principal_id,region,operation_id,source_kind),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_admissions DEFERRABLE INITIALLY DEFERRED,
 CHECK(owner_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,principal_id,region)),
 CHECK(canonical_bytes BETWEEN 1 AND CASE source_kind WHEN 'INPUT' THEN 262144 ELSE 1048576 END),
 CHECK((body_state='AVAILABLE' AND body_json IS NOT NULL AND erased_at_text IS NULL AND octet_length(body_json)=canonical_bytes AND content_hash=dreamecho_commerce.performance_account_raw_hash(body_json)) OR(body_state='ERASED' AND body_json IS NULL AND erased_at_text IS NOT NULL))
);
-- The existing primary key already proves this tuple unique; expose the exact
-- saved-draft identity needed by the new dependency FK without changing rows.
ALTER TABLE dreamecho_content.draft_revisions ADD CONSTRAINT generation_draft_revision_identity UNIQUE(tenant_id,principal_id,region,package_id,draft_id,revision);
CREATE TABLE dreamecho_content.generation_source_dependencies (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,child_source_id dreamecho_identity.opaque_id NOT NULL,child_revision dreamecho_identity.safe_counter NOT NULL,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 16),parent_kind text NOT NULL CHECK(parent_kind IN('generation_source','character_revision','world_draft_revision')),
 parent_source_id dreamecho_identity.opaque_id,parent_source_revision dreamecho_identity.safe_counter,character_asset_id dreamecho_identity.opaque_id,character_revision dreamecho_identity.safe_counter,package_id dreamecho_identity.opaque_id,draft_id dreamecho_identity.opaque_id,draft_revision dreamecho_identity.safe_counter,parent_content_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,child_source_id,child_revision,ordinal),
 FOREIGN KEY(tenant_id,principal_id,region,child_source_id,child_revision) REFERENCES dreamecho_content.generation_sources DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,parent_source_id,parent_source_revision) REFERENCES dreamecho_content.generation_sources,
 FOREIGN KEY(tenant_id,principal_id,region,character_asset_id,character_revision) REFERENCES dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,draft_id,draft_revision) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision),
 CHECK((parent_kind='generation_source' AND parent_source_id IS NOT NULL AND parent_source_revision IS NOT NULL AND character_asset_id IS NULL AND character_revision IS NULL AND package_id IS NULL AND draft_id IS NULL AND draft_revision IS NULL)
 OR(parent_kind='character_revision' AND parent_source_id IS NULL AND parent_source_revision IS NULL AND character_asset_id IS NOT NULL AND character_revision IS NOT NULL AND package_id IS NULL AND draft_id IS NULL AND draft_revision IS NULL)
 OR(parent_kind='world_draft_revision' AND parent_source_id IS NULL AND parent_source_revision IS NULL AND character_asset_id IS NULL AND character_revision IS NULL AND package_id IS NOT NULL AND draft_id IS NOT NULL AND draft_revision IS NOT NULL))
);
CREATE TABLE dreamecho_content.generation_source_suppressions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL,erasure_id dreamecho_identity.opaque_id NOT NULL,
 content_hash dreamecho_identity.digest NOT NULL,source_epoch dreamecho_identity.safe_counter NOT NULL,owner_governance_epoch dreamecho_identity.safe_counter NOT NULL,occurred_at_text text NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,source_id,source_revision),UNIQUE(tenant_id,principal_id,region,erasure_id),
 FOREIGN KEY(tenant_id,principal_id,region,source_id,source_revision) REFERENCES dreamecho_content.generation_sources
);
ALTER TABLE dreamecho_commerce.reservation_anchors ADD FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_admissions DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_commerce.performance_admissions ADD FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_commerce.performance_operation_controls DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_commerce.performance_admissions ADD FOREIGN KEY(tenant_id,principal_id,region,input_source_id,input_source_revision) REFERENCES dreamecho_content.generation_sources DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_commerce.performance_operation_controls ADD FOREIGN KEY(tenant_id,principal_id,region,operation_id,terminal_hash) REFERENCES dreamecho_commerce.performance_terminal_receipts(tenant_id,principal_id,region,operation_id,content_hash) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_commerce.performance_terminal_receipts ADD FOREIGN KEY(tenant_id,principal_id,region,result_source_id,result_source_revision) REFERENCES dreamecho_content.generation_sources DEFERRABLE INITIALLY DEFERRED;

-- All new tables are FORCE RLS. Core writers are granted only after complete
-- sanctioned guard/closure functions are installed below; metadata is owner-only.
DO $d1_rls$
DECLARE n text; full_name text;
BEGIN
 FOREACH n IN ARRAY ARRAY['commerce.reservation_anchors','commerce.performance_admissions','commerce.performance_operation_controls','commerce.account_money_reservations','commerce.performance_quota_allocations','commerce.performance_quota_mutations','commerce.performance_terminal_receipts','commerce.performance_cancellation_decisions','content.generation_governance','content.generation_sources','content.generation_source_dependencies','content.generation_source_suppressions'] LOOP
  full_name:='dreamecho_'||n;
  EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY',full_name);
  EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY',full_name);
  EXECUTE format('CREATE POLICY d1_owner_read ON %s FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))',full_name);
  EXECUTE format('REVOKE ALL ON %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery,dreamecho_core',full_name);
  EXECUTE format('GRANT SELECT ON %s TO dreamecho_core',full_name);
 END LOOP;
END $d1_rls$;

-- Identity-only upgrade; no old hold upsert, ledger replay or clock mutation.
CREATE POLICY d1_anchor_upgrade_read ON dreamecho_commerce.reservations FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY d1_anchor_upgrade_insert ON dreamecho_commerce.reservation_anchors FOR INSERT TO dreamecho_migration_owner WITH CHECK(true);
INSERT INTO dreamecho_commerce.reservation_anchors(tenant_id,principal_id,region,reservation_id,anchor_kind,account_id,currency,legacy_reservation_id)
 SELECT tenant_id,principal_id,region,reservation_id,'world_turn',account_id,currency,reservation_id FROM dreamecho_commerce.reservations;
DROP POLICY d1_anchor_upgrade_read ON dreamecho_commerce.reservations;
DROP POLICY d1_anchor_upgrade_insert ON dreamecho_commerce.reservation_anchors;

RESET ROLE;

SET ROLE dreamecho_migration_owner;

CREATE FUNCTION dreamecho_commerce.require_performance_operation_actor(t text,p text,r text,e bigint,v bigint,u text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r)
 OR nullif(current_setting('dreamecho.instance_id',true),'') IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'') IS NOT NULL
 OR e IS NULL OR v IS NULL OR e<0 OR v<1 OR dreamecho_commerce.performance_quote_actor_allowed(t,p,r,'AUTHOR',e,v) IS NOT TRUE
 OR u IS NULL OR dreamecho_commerce.performance_account_timestamp_ns(u)<=extract(epoch FROM clock_timestamp())*1000000000 THEN
  RAISE EXCEPTION 'Current actual AUTHOR owner and subject expiry required' USING ERRCODE='42501';
 END IF;
END $$;
CREATE FUNCTION dreamecho_commerce.lock_performance_admission_source(t text,p text,r text,e bigint,v bigint,u text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_commerce.require_performance_operation_actor(t,p,r,e,v,u);
 PERFORM dreamecho_commerce.lock_performance_quote_identity(t,p,r,'AUTHOR',e,v);
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.performance.policy.catalog.v1',t,r)::text,0));
 PERFORM 1 FROM dreamecho_operations.performance_policy_heads WHERE tenant_id=t AND region=r FOR SHARE;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended('dreamecho.performance.account.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 PERFORM 1 FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=t AND principal_id=p AND region=r FOR SHARE;
END $$;
CREATE FUNCTION dreamecho_commerce.require_performance_operation_worker(t text,p text,r text,w jsonb,lock_control boolean DEFAULT false)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;a dreamecho_operations.authority_continuity%ROWTYPE;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r) IS NOT TRUE OR nullif(current_setting('dreamecho.instance_id',true),'') IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'') IS NOT NULL
 OR jsonb_typeof(w) IS DISTINCT FROM 'object' OR w->>'serviceLogin' IS DISTINCT FROM session_user::text THEN
  RAISE EXCEPTION 'Actual operation worker service context required' USING ERRCODE='42501';
 END IF;
 IF lock_control THEN
  SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=w->>'operationId' FOR SHARE;
 ELSE
  SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=w->>'operationId';
 END IF;
 IF c.operation_id IS NULL OR c.assigned_service_login::text IS DISTINCT FROM session_user::text
 OR c.worker_id IS DISTINCT FROM w->>'workerId' OR c.assignment_id IS DISTINCT FROM w->>'assignmentId' OR c.writer_id IS DISTINCT FROM w->>'writerId'
 OR c.control_version IS DISTINCT FROM (w->>'controlVersion')::bigint OR c.fence IS DISTINCT FROM (w->>'fence')::bigint OR c.authority_generation IS DISTINCT FROM (w->>'authorityGeneration')::bigint
 OR c.writer_evidence_hash IS DISTINCT FROM w->>'authorityEvidenceHash' THEN
  RAISE EXCEPTION 'Exact assigned operation worker and fence required' USING ERRCODE='42501';
 END IF;
 SELECT * INTO a FROM dreamecho_operations.authority_continuity WHERE tenant_id=t AND principal_id=p AND region=r ORDER BY generation DESC LIMIT 1 FOR SHARE;
 IF a.generation IS DISTINCT FROM c.authority_generation OR a.ready IS NOT TRUE OR a.old_writer_fenced IS NOT TRUE OR a.proof_expires_at IS NULL OR a.proof_expires_at<=clock_timestamp() THEN
  RAISE EXCEPTION 'Current original worker writer continuity required' USING ERRCODE='42501';
 END IF;
END $$;
CREATE FUNCTION dreamecho_content.require_generation_actor(t text,p text,r text,a jsonb,lock_control boolean DEFAULT false)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE purpose text;
BEGIN
 purpose:=a->>'purpose';
 IF purpose IN('input_intake','author_result_read','erase') THEN
  IF a->'worker' IS DISTINCT FROM 'null'::jsonb THEN RAISE EXCEPTION 'Author source actor cannot impersonate worker' USING ERRCODE='42501'; END IF;
  PERFORM dreamecho_commerce.require_performance_operation_actor(t,p,r,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,a->>'subjectExpiresAt');
 ELSIF purpose IN('result_prepare','worker_input','worker_result','worker_reference') THEN
  IF a->'sessionEpoch' IS DISTINCT FROM to_jsonb(0) OR a->'authorizationVersion' IS DISTINCT FROM to_jsonb(0) OR a->>'subjectExpiresAt' IS DISTINCT FROM '' THEN
   RAISE EXCEPTION 'Worker source actor must not carry user session gate' USING ERRCODE='42501';
  END IF;
  PERFORM dreamecho_commerce.require_performance_operation_worker(t,p,r,a->'worker',lock_control);
 ELSE RAISE EXCEPTION 'Known source purpose required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_content.lock_generation_governance(t text,p text,r text,a jsonb,m text)
RETURNS bigint LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE rev bigint;
BEGIN
 IF m IS NULL OR m NOT IN('SHARED','EXCLUSIVE') THEN RAISE EXCEPTION 'Exact governance lock mode required' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.require_generation_actor(t,p,r,a,false);
 IF a->>'purpose'='input_intake' THEN
  PERFORM dreamecho_commerce.lock_performance_admission_source(t,p,r,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,a->>'subjectExpiresAt');
 END IF;
 -- Existing saved-content owner always precedes the new namespace. This
 -- protects frozen draft/character bodies against actual erasure races.
 IF m='EXCLUSIVE' THEN
  PERFORM dreamecho_content.lock_private_draft_owner(t,p,r);
  PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
  SELECT revision INTO rev FROM dreamecho_content.generation_governance WHERE tenant_id=t AND principal_id=p AND region=r FOR UPDATE;
 ELSE
  PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,p,r)::text,0));
  PERFORM pg_advisory_xact_lock_shared(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
  SELECT revision INTO rev FROM dreamecho_content.generation_governance WHERE tenant_id=t AND principal_id=p AND region=r FOR SHARE;
 END IF;
 IF a->'worker'<>'null'::jsonb THEN
  PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.operation.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r)||':'||(a->'worker'->>'operationId'),0));
 END IF;
 PERFORM dreamecho_content.require_generation_actor(t,p,r,a,true);
 -- Authorized namespace absence is virtual0; never seed from a lock/read.
 RETURN coalesce(rev,0);
END $$;
DO $generation_helper_acl$
DECLARE f record;
BEGIN
 FOR f IN SELECT p.oid::regprocedure AS signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE(n.nspname='dreamecho_commerce' AND p.proname IN('require_performance_operation_actor','lock_performance_admission_source','require_performance_operation_worker')) OR(n.nspname='dreamecho_content' AND p.proname IN('require_generation_actor','lock_generation_governance')) LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);
  EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);
 END LOOP;
END $generation_helper_acl$;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_content.generation_parent_keys(t text,p text,r text,k text)
RETURNS text[] LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE kind text:=split_part(k,'|',1);i text:=split_part(k,'|',2);j text:=split_part(k,'|',3);v bigint:=split_part(k,'|',4)::bigint;out_keys text[];
BEGIN
 IF kind='generation_source' THEN
  SELECT coalesce(array_agg(d.parent_kind||'|'||CASE d.parent_kind WHEN 'generation_source' THEN d.parent_source_id::text WHEN 'character_revision' THEN d.character_asset_id::text ELSE d.package_id::text END||'|'||coalesce(d.draft_id::text,'')||'|'||CASE d.parent_kind WHEN 'generation_source' THEN d.parent_source_revision WHEN 'character_revision' THEN d.character_revision ELSE d.draft_revision END::text||'|'||substr(d.parent_content_hash,8) ORDER BY d.ordinal),ARRAY[]::text[]) INTO out_keys
  FROM dreamecho_content.generation_source_dependencies d WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.child_source_id=i AND d.child_revision=v;
 ELSIF kind='world_draft_revision' THEN
  SELECT coalesce(array_agg('character_revision|'||d.character_asset_id::text||'||'||d.character_revision::text||'|'||substr(d.character_content_hash,8) ORDER BY d.character_asset_id,d.character_revision),ARRAY[]::text[]) INTO out_keys
  FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.package_id=i AND d.revision=v;
 ELSE out_keys:=ARRAY[]::text[];END IF;
 RETURN out_keys;
END $$;
-- Memoized bounded traversal; no path enumeration of a shared DAG. At most4096
-- actual typed nodes and64 edges in any path, including saved-world characters.
CREATE FUNCTION dreamecho_content.visit_generation_source(t text,p text,r text,k text,trail text[],memo jsonb,nodes integer,edges integer DEFAULT 0)
RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE kind text:=split_part(k,'|',1);i text:=split_part(k,'|',2);j text:=split_part(k,'|',3);v bigint:=split_part(k,'|',4)::bigint;h text:='sha256:'||split_part(k,'|',5);
 state text;erased boolean:=false;depth integer:=0;child text;result jsonb;entry jsonb;count_nodes integer:=nodes;count_edges integer:=edges;parent_keys text[];available text;
BEGIN
 IF k=ANY(trail) THEN RAISE EXCEPTION 'Generation dependency cycle' USING ERRCODE='23514'; END IF;
 IF memo ? k THEN RETURN jsonb_build_object('memo',memo,'depth',(memo->k->>'depth')::integer,'erased',(memo->k->>'erased')::boolean,'nodes',nodes,'edges',edges); END IF;
 IF cardinality(trail)>64 OR nodes>=4096 THEN RAISE EXCEPTION 'Complete generation DAG budget exceeded' USING ERRCODE='54000'; END IF;
 count_nodes:=count_nodes+1;
 IF kind='generation_source' THEN
  SELECT g.body_state INTO state FROM dreamecho_content.generation_sources g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.source_id=i AND g.source_revision=v AND g.content_hash=h;
  IF NOT FOUND THEN RAISE EXCEPTION 'Exact generation dependency missing' USING ERRCODE='23514'; END IF;
  erased:=state='ERASED' OR EXISTS(SELECT 1 FROM dreamecho_content.generation_source_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.source_id=i AND x.source_revision=v);
 ELSIF kind='character_revision' THEN
  erased:=EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.content_hash=h);
  IF NOT erased THEN
   SELECT b.body_state INTO available FROM dreamecho_content.character_revisions q JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.character_asset_id=i AND q.revision=v AND q.content_hash=h;
   IF NOT FOUND THEN RAISE EXCEPTION 'Exact frozen character dependency missing' USING ERRCODE='23514'; END IF;
   erased:=available<>'ACTIVE';
  END IF;
 ELSIF kind='world_draft_revision' THEN
  erased:=EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.content_hash=h) OR EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.package_id=i AND x.revision=v);
  IF NOT erased THEN
   SELECT b.body_state INTO available FROM dreamecho_content.draft_revisions q JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.package_id=i AND q.draft_id=j AND q.revision=v AND q.content_hash=h;
   IF NOT FOUND THEN RAISE EXCEPTION 'Exact frozen saved world dependency missing' USING ERRCODE='23514'; END IF;
   erased:=available<>'ACTIVE';
  END IF;
 ELSE RAISE EXCEPTION 'Closed generation dependency kind required' USING ERRCODE='23514';END IF;
 parent_keys:=dreamecho_content.generation_parent_keys(t,p,r,k);count_edges:=count_edges+cardinality(parent_keys);
 IF count_edges>65536 THEN RAISE EXCEPTION 'Complete generation edge budget exceeded' USING ERRCODE='54000';END IF;
 FOREACH child IN ARRAY parent_keys LOOP
  result:=dreamecho_content.visit_generation_source(t,p,r,child,trail||k,memo,count_nodes,count_edges);
  memo:=result->'memo';count_nodes:=(result->>'nodes')::integer;count_edges:=(result->>'edges')::integer;depth:=greatest(depth,1+(result->>'depth')::integer);erased:=erased OR (result->>'erased')::boolean;
  IF depth>64 THEN RAISE EXCEPTION 'Generation DAG depth exceeded' USING ERRCODE='54000';END IF;
 END LOOP;
 entry:=jsonb_build_object('depth',depth,'erased',erased,'parents',to_jsonb(parent_keys));memo:=jsonb_set(memo,ARRAY[k],entry,true);
 IF octet_length(memo::text)>16777216 THEN RAISE EXCEPTION 'Complete generation closure byte budget exceeded' USING ERRCODE='54000';END IF;
  RETURN jsonb_build_object('memo',memo,'depth',depth,'erased',erased,'nodes',count_nodes,'edges',count_edges);
END $$;
CREATE FUNCTION dreamecho_content.generation_source_closure(t text,p text,r text,i text,v bigint)
RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE h text;result jsonb;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual source owner required' USING ERRCODE='42501';END IF;
 SELECT content_hash INTO h FROM dreamecho_content.generation_sources WHERE tenant_id=t AND principal_id=p AND region=r AND source_id=i AND source_revision=v;
 IF NOT FOUND THEN RAISE EXCEPTION 'Actual source missing' USING ERRCODE='23514';END IF;
 result:=dreamecho_content.visit_generation_source(t,p,r,'generation_source|'||i||'||'||v::text||'|'||substr(h,8),ARRAY[]::text[],'{}'::jsonb,0);
 RETURN result;
END $$;
CREATE FUNCTION dreamecho_content.generation_source_resolved_state(t text,p text,r text,i text,v bigint)
RETURNS text LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE h text;result jsonb;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r) IS NOT TRUE THEN RAISE EXCEPTION 'Actual source owner required' USING ERRCODE='42501';END IF;
 SELECT content_hash INTO h FROM dreamecho_content.generation_sources WHERE tenant_id=t AND principal_id=p AND region=r AND source_id=i AND source_revision=v;
 IF NOT FOUND THEN RAISE EXCEPTION 'Generation source missing' USING ERRCODE='23514';END IF;
 result:=dreamecho_content.visit_generation_source(t,p,r,'generation_source|'||i||'||'||v::text||'|'||substr(h,8),ARRAY[]::text[],'{}'::jsonb,0);
 RETURN CASE WHEN (result->>'erased')::boolean THEN 'ERASED' ELSE 'AVAILABLE' END;
END $$;
CREATE FUNCTION dreamecho_content.check_generation_source_access(t text,p text,r text,i text,v bigint,a jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.generation_sources%ROWTYPE;op text;purpose text:=a->>'purpose';allowed boolean;
BEGIN
 PERFORM dreamecho_content.require_generation_actor(t,p,r,a,true);
 SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=t AND principal_id=p AND region=r AND source_id=i AND source_revision=v;
 IF NOT FOUND THEN RAISE EXCEPTION 'Source access missing' USING ERRCODE='42501'; END IF;
 IF purpose='author_result_read' THEN
  IF g.source_kind<>'RESULT' OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=g.operation_id AND z.terminal_kind='committed' AND z.result_source_id=i AND z.result_source_revision=v AND z.result_source_hash=g.content_hash) THEN
   RAISE EXCEPTION 'Actual original committed result required' USING ERRCODE='42501';
  END IF;
 ELSIF purpose='input_intake' THEN
  IF g.source_kind='RESULT' AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=g.operation_id AND z.terminal_kind='committed' AND z.result_source_id=i AND z.result_source_revision=v AND z.result_source_hash=g.content_hash) THEN
   RAISE EXCEPTION 'Prepared or aborted result cannot become input authority' USING ERRCODE='42501';END IF;
 ELSIF purpose IN('result_prepare','worker_result') THEN
  IF g.source_kind<>'RESULT' OR g.operation_id IS DISTINCT FROM a->'worker'->>'operationId' THEN RAISE EXCEPTION 'Worker result belongs to actual operation' USING ERRCODE='42501';END IF;
 ELSIF purpose='worker_input' THEN
  op:=a->'worker'->>'operationId';
   IF g.operation_id IS DISTINCT FROM op OR g.source_kind<>'INPUT' OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad WHERE ad.tenant_id=t AND ad.principal_id=p AND ad.region=r AND ad.operation_id=op AND ad.input_source_id=i AND ad.input_source_revision=v AND ad.input_hash=g.content_hash)THEN RAISE EXCEPTION 'Worker input is exactly its own admitted INPUT' USING ERRCODE='42501';END IF;
  ELSIF purpose='worker_reference' THEN
   op:=a->'worker'->>'operationId';
   SELECT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad JOIN dreamecho_content.generation_sources own ON own.tenant_id=ad.tenant_id AND own.principal_id=ad.principal_id AND own.region=ad.region AND own.source_id=ad.input_source_id AND own.source_revision=ad.input_source_revision CROSS JOIN LATERAL jsonb_array_elements(own.body_json::jsonb->'referenceSources')ref WHERE ad.tenant_id=t AND ad.principal_id=p AND ad.region=r AND ad.operation_id=op AND own.source_kind='INPUT'AND own.body_state='AVAILABLE'AND ref=jsonb_build_object('ownerScopeHash',g.owner_scope_hash,'sourceId',g.source_id,'sourceRevision',g.source_revision,'contentHash',g.content_hash))INTO allowed;
   IF allowed IS NOT TRUE OR(g.source_kind='RESULT'AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=g.operation_id AND z.terminal_kind='committed'AND z.result_source_id=i AND z.result_source_revision=v AND z.result_source_hash=g.content_hash))THEN RAISE EXCEPTION 'Worker references are explicit direct admitted references only' USING ERRCODE='42501';END IF;
 END IF;
END $$;
CREATE FUNCTION dreamecho_content.guard_generation_governance() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' OR pg_trigger_depth()<2 OR(TG_OP='INSERT' AND NEW.revision<>0) OR(TG_OP='UPDATE' AND((NEW.tenant_id,NEW.principal_id,NEW.region) IS DISTINCT FROM(OLD.tenant_id,OLD.principal_id,OLD.region) OR NEW.revision<>OLD.revision+1)) THEN
  RAISE EXCEPTION 'Generation governance follows real nested source transitions only' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER generation_governance_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.generation_governance FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_governance();
CREATE FUNCTION dreamecho_content.guard_generation_source() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a jsonb;rev bigint;s dreamecho_content.generation_source_suppressions%ROWTYPE;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Generation metadata is immutable' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN a:=NEW.creation_evidence_json::jsonb;ELSE a:=nullif(current_setting('dreamecho.generation.actor',true),'')::jsonb;END IF;
 rev:=dreamecho_content.lock_generation_governance(NEW.tenant_id,NEW.principal_id,NEW.region,a,'EXCLUSIVE');
 IF NEW.owner_governance_epoch IS DISTINCT FROM rev+1 THEN RAISE EXCEPTION 'Exact generation governance predecessor required' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.body_state<>'AVAILABLE' OR NEW.source_epoch<>1 OR NEW.erased_at_text IS NOT NULL OR(NEW.source_kind='INPUT' AND a->>'purpose' IS DISTINCT FROM 'input_intake') OR(NEW.source_kind='RESULT' AND(a->>'purpose' IS DISTINCT FROM 'result_prepare' OR a->'worker'->>'operationId' IS DISTINCT FROM NEW.operation_id)) THEN RAISE EXCEPTION 'Actual source creation purpose required' USING ERRCODE='42501';END IF;
  IF NEW.dependency_manifest_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(NEW.dependencies_json) OR jsonb_array_length(NEW.dependencies_json::jsonb)>17 THEN RAISE EXCEPTION 'Exact complete dependency manifest required' USING ERRCODE='23514';END IF;
  NEW.creation_xid:=pg_current_xact_id();
 ELSE
  IF a->>'purpose' IS DISTINCT FROM 'erase' OR(to_jsonb(NEW)-ARRAY['body_json','body_state','source_epoch','owner_governance_epoch','erased_at_text']) IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['body_json','body_state','source_epoch','owner_governance_epoch','erased_at_text']) OR OLD.body_state<>'AVAILABLE' OR NEW.body_state<>'ERASED' OR NEW.body_json IS NOT NULL OR NEW.source_epoch<>OLD.source_epoch+1 THEN RAISE EXCEPTION 'Only irreversible governed source erasure allowed' USING ERRCODE='23514';END IF;
  SELECT * INTO s FROM dreamecho_content.generation_source_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.source_id AND source_revision=NEW.source_revision;
  IF NOT FOUND OR s.content_hash IS DISTINCT FROM NEW.content_hash OR s.source_epoch IS DISTINCT FROM NEW.source_epoch OR s.owner_governance_epoch IS DISTINCT FROM NEW.owner_governance_epoch OR s.occurred_at_text IS DISTINCT FROM NEW.erased_at_text THEN RAISE EXCEPTION 'Source erasure requires exact prior suppression' USING ERRCODE='23514';END IF;
 END IF;
 INSERT INTO dreamecho_content.generation_governance(tenant_id,principal_id,region,revision)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,0)ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER generation_source_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.generation_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_source();
CREATE FUNCTION dreamecho_content.advance_generation_governance() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 UPDATE dreamecho_content.generation_governance SET revision=revision+1 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND revision=NEW.owner_governance_epoch-1;
 IF NOT FOUND THEN RAISE EXCEPTION 'Generation governance transition lost predecessor' USING ERRCODE='23514';END IF;RETURN NULL;
END $$;
CREATE TRIGGER generation_governance_advance AFTER INSERT OR UPDATE ON dreamecho_content.generation_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_content.advance_generation_governance();
CREATE FUNCTION dreamecho_content.guard_generation_dependency() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.generation_sources%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Admitted source lineage is immutable' USING ERRCODE='23514';END IF;
 SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.child_source_id AND source_revision=NEW.child_revision;
 IF NOT FOUND OR g.creation_xid<>pg_current_xact_id() OR g.body_state<>'AVAILABLE' THEN RAISE EXCEPTION 'Committed source cannot gain later dependencies' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER generation_dependency_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.generation_source_dependencies FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_dependency();
CREATE FUNCTION dreamecho_content.guard_generation_suppression() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a jsonb;rev bigint;g dreamecho_content.generation_sources%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Generation suppressions are immutable' USING ERRCODE='23514';END IF;
 a:=nullif(current_setting('dreamecho.generation.actor',true),'')::jsonb;
 IF a->>'purpose' IS DISTINCT FROM 'erase' THEN RAISE EXCEPTION 'Actual source erase actor required' USING ERRCODE='42501';END IF;
 rev:=dreamecho_content.lock_generation_governance(NEW.tenant_id,NEW.principal_id,NEW.region,a,'EXCLUSIVE');
 SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.source_id AND source_revision=NEW.source_revision FOR UPDATE;
 IF NOT FOUND OR g.body_state<>'AVAILABLE' OR NEW.content_hash IS DISTINCT FROM g.content_hash OR NEW.source_epoch IS DISTINCT FROM g.source_epoch+1 OR NEW.owner_governance_epoch IS DISTINCT FROM rev+1 THEN RAISE EXCEPTION 'Exact current generation source erasure required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER generation_suppression_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.generation_source_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_suppression();
CREATE FUNCTION dreamecho_content.close_generation_source() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.generation_sources%ROWTYPE;j jsonb;actual jsonb;d jsonb;ed jsonb;base jsonb;ad dreamecho_commerce.performance_admissions%ROWTYPE;control dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 IF TG_TABLE_NAME='generation_source_dependencies' THEN
  SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.child_source_id AND source_revision=NEW.child_revision;
 ELSE
  SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.source_id AND source_revision=NEW.source_revision;
 END IF;
 IF g.source_id IS NULL THEN RAISE EXCEPTION 'Source closure missing actual metadata' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(CASE parent_kind
  WHEN 'generation_source' THEN jsonb_build_object('kind',parent_kind,'source',jsonb_build_object('ownerScopeHash',g.owner_scope_hash,'sourceId',parent_source_id,'sourceRevision',parent_source_revision,'contentHash',parent_content_hash))
  WHEN 'character_revision' THEN jsonb_build_object('kind',parent_kind,'characterAssetId',character_asset_id,'revision',character_revision,'contentHash',parent_content_hash)
  ELSE jsonb_build_object('kind',parent_kind,'packageId',package_id,'draftId',draft_id,'revision',draft_revision,'contentHash',parent_content_hash)END ORDER BY ordinal),'[]'::jsonb)INTO actual
 FROM dreamecho_content.generation_source_dependencies WHERE tenant_id=g.tenant_id AND principal_id=g.principal_id AND region=g.region AND child_source_id=g.source_id AND child_revision=g.source_revision;
 IF actual IS DISTINCT FROM g.dependencies_json::jsonb OR g.dependency_manifest_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(g.dependencies_json) THEN RAISE EXCEPTION 'Complete immutable source lineage required' USING ERRCODE='23514';END IF;
 IF g.body_state='ERASED' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_source_suppressions s WHERE s.tenant_id=g.tenant_id AND s.principal_id=g.principal_id AND s.region=g.region AND s.source_id=g.source_id AND s.source_revision=g.source_revision AND s.content_hash=g.content_hash AND s.source_epoch=g.source_epoch AND s.owner_governance_epoch=g.owner_governance_epoch AND s.occurred_at_text=g.erased_at_text)THEN RAISE EXCEPTION 'Exact erasure closure required' USING ERRCODE='23514';END IF;
  RETURN NEW;
 END IF;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=g.tenant_id AND principal_id=g.principal_id AND region=g.region AND operation_id=g.operation_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'Governed source requires actual admitted operation' USING ERRCODE='23514';END IF;
 j:=g.body_json::jsonb;
 IF g.source_kind='INPUT' THEN
  PERFORM dreamecho_content.require_generation_actor(g.tenant_id,g.principal_id,g.region,g.creation_evidence_json::jsonb,false);
  IF ad.input_source_id IS DISTINCT FROM g.source_id OR ad.input_source_revision IS DISTINCT FROM g.source_revision OR ad.input_hash IS DISTINCT FROM g.content_hash OR ad.input_canonical_bytes IS DISTINCT FROM g.canonical_bytes OR ad.creation_xid<>g.creation_xid
  OR dreamecho_commerce.performance_account_closed(j,ARRAY['kind','instruction','referenceSources']) IS NOT TRUE OR j->>'kind' IS DISTINCT FROM 'author_instruction' OR jsonb_typeof(j->'instruction') IS DISTINCT FROM 'string' OR length(j->>'instruction')NOT BETWEEN 1 AND 65536 OR jsonb_typeof(j->'referenceSources') IS DISTINCT FROM 'array' OR jsonb_array_length(j->'referenceSources')>16 THEN RAISE EXCEPTION 'Exact actual typed input/admission source required' USING ERRCODE='23514';END IF;
  SELECT coalesce(jsonb_agg(value->'source'),'[]'::jsonb) INTO d FROM jsonb_array_elements(actual) WHERE value->>'kind'='generation_source';
  IF d IS DISTINCT FROM j->'referenceSources' THEN RAISE EXCEPTION 'Input references cannot be omitted from actual DAG' USING ERRCODE='23514';END IF;
   IF EXISTS(SELECT 1 FROM dreamecho_content.generation_source_dependencies d JOIN dreamecho_content.generation_sources parent ON parent.tenant_id=d.tenant_id AND parent.principal_id=d.principal_id AND parent.region=d.region AND parent.source_id=d.parent_source_id AND parent.source_revision=d.parent_source_revision WHERE d.tenant_id=g.tenant_id AND d.principal_id=g.principal_id AND d.region=g.region AND d.child_source_id=g.source_id AND d.child_revision=g.source_revision AND parent.source_kind='RESULT'AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=parent.tenant_id AND z.principal_id=parent.principal_id AND z.region=parent.region AND z.operation_id=parent.operation_id AND z.terminal_kind='committed'AND z.result_source_id=parent.source_id AND z.result_source_revision=parent.source_revision AND z.result_source_hash=parent.content_hash))THEN RAISE EXCEPTION 'Only actual committed results can enter new direct input references' USING ERRCODE='23514';END IF;
   ed:=ad.admission_json::jsonb->'binding'->'task'->'purpose'->'editor';
   IF ed->>'kind'='character_asset' THEN base:=jsonb_build_object('kind','character_revision','characterAssetId',ed->'characterAssetId','revision',ed->'revision','contentHash',ed->'contentHash');
   ELSIF ed->>'kind'='world_draft' THEN
    SELECT jsonb_build_object('kind','world_draft_revision','packageId',q.package_id,'draftId',q.draft_id,'revision',q.revision,'contentHash',q.content_hash)INTO base FROM dreamecho_content.draft_revisions q WHERE q.tenant_id=g.tenant_id AND q.principal_id=g.principal_id AND q.region=g.region AND q.package_id=ed->>'packageId' AND q.revision=(ed->>'revision')::bigint AND q.content_hash=ed->>'contentHash';
   ELSE RAISE EXCEPTION 'D1 requires actual saved baseline' USING ERRCODE='23514';END IF;
   SELECT coalesce(jsonb_agg(value),'[]'::jsonb)INTO d FROM jsonb_array_elements(actual)WHERE value->>'kind'<>'generation_source';
   IF base IS NULL OR d IS DISTINCT FROM jsonb_build_array(base)THEN RAISE EXCEPTION 'Exact saved input baseline cannot be omitted' USING ERRCODE='23514';END IF;
 ELSE
  PERFORM dreamecho_content.check_generation_result_business(ad.admission_json::jsonb,g.body_json::jsonb);
   SELECT * INTO control FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=g.tenant_id AND principal_id=g.principal_id AND region=g.region AND operation_id=g.operation_id;
  PERFORM dreamecho_commerce.require_performance_writer_continuity(g.tenant_id,g.principal_id,g.region,control.authority_generation);
   IF control.prepared_source_id IS DISTINCT FROM g.source_id OR control.prepared_source_revision IS DISTINCT FROM g.source_revision OR control.prepared_source_hash IS DISTINCT FROM g.content_hash OR jsonb_array_length(actual)<>1 OR actual->0->>'kind' IS DISTINCT FROM 'generation_source' OR actual->0->'source' IS DISTINCT FROM jsonb_build_object('ownerScopeHash',g.owner_scope_hash,'sourceId',ad.input_source_id,'sourceRevision',ad.input_source_revision,'contentHash',ad.input_hash) THEN RAISE EXCEPTION 'Result must close actual prepared control and own INPUT lineage' USING ERRCODE='23514';END IF;
 END IF;
 IF dreamecho_content.generation_source_resolved_state(g.tenant_id,g.principal_id,g.region,g.source_id,g.source_revision)<>'AVAILABLE' THEN RAISE EXCEPTION 'Unavailable ancestor cannot enter known source preparation' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER generation_source_closed AFTER INSERT OR UPDATE ON dreamecho_content.generation_sources DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_generation_source();
CREATE CONSTRAINT TRIGGER generation_dependency_closed AFTER INSERT ON dreamecho_content.generation_source_dependencies DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_generation_source();
CREATE CONSTRAINT TRIGGER generation_suppression_closed AFTER INSERT ON dreamecho_content.generation_source_suppressions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_generation_source();
DO $generation_writers$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['generation_governance','generation_sources','generation_source_dependencies','generation_source_suppressions'] LOOP
  EXECUTE format('CREATE POLICY generation_owner_write ON dreamecho_content.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('GRANT INSERT,UPDATE ON dreamecho_content.%I TO dreamecho_core',n);
 END LOOP;
END $generation_writers$;
DO $generation_functions_acl$
DECLARE f record;
BEGIN
 FOR f IN SELECT p.oid::regprocedure AS signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_content' AND p.proname IN('generation_parent_keys','visit_generation_source','generation_source_closure','generation_source_resolved_state','check_generation_source_access','guard_generation_governance','guard_generation_source','advance_generation_governance','guard_generation_dependency','guard_generation_suppression','close_generation_source') LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);
 END LOOP;
END $generation_functions_acl$;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
-- A common immutable identity preserves both concrete leaves. Backfill above
-- touched identity only, before replacing the obsolete world-only source FK.
CREATE FUNCTION dreamecho_commerce.guard_reservation_anchor() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Reservation anchors are immutable' USING ERRCODE='23514';END IF;
 IF NEW.anchor_kind='world_turn' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.reservations x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.reservation_id=NEW.reservation_id AND x.account_id=NEW.account_id AND x.currency=NEW.currency)THEN RAISE EXCEPTION 'Exact old concrete reservation required' USING ERRCODE='23514';END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.operation_id=NEW.operation_id AND x.reservation_id=NEW.reservation_id AND x.creation_xid=pg_current_xact_id())THEN RAISE EXCEPTION 'Exact new admitted operation required' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER reservation_anchor_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.reservation_anchors FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_reservation_anchor();
CREATE FUNCTION dreamecho_commerce.sync_legacy_reservation_anchor() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_commerce.reservation_anchors(tenant_id,principal_id,region,reservation_id,anchor_kind,account_id,currency,legacy_reservation_id)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.reservation_id,'world_turn',NEW.account_id,NEW.currency,NEW.reservation_id);
 RETURN NEW;
END $$;
-- Alphabetically before reservation_hold, so its FK always has an anchor.
CREATE TRIGGER reservation_anchor_identity AFTER INSERT ON dreamecho_commerce.reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.sync_legacy_reservation_anchor();
ALTER TABLE dreamecho_commerce.account_holds ADD CONSTRAINT account_holds_common_anchor FOREIGN KEY(tenant_id,principal_id,region,reservation_id,account_id,currency)REFERENCES dreamecho_commerce.reservation_anchors(tenant_id,principal_id,region,reservation_id,account_id,currency);
DO $replace_only_world_source$
DECLARE n text;count_old integer:=0;
BEGIN
 FOR n IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_commerce.account_holds'::regclass AND contype='f' AND confrelid='dreamecho_commerce.reservations'::regclass LOOP
  count_old:=count_old+1;EXECUTE format('ALTER TABLE dreamecho_commerce.account_holds DROP CONSTRAINT %I',n);
 END LOOP;
 IF count_old<>1 THEN RAISE EXCEPTION 'Exactly one obsolete holds source FK expected';END IF;
END $replace_only_world_source$;
CREATE FUNCTION dreamecho_commerce.lock_performance_operation_funding(t text,p text,r text,o text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR o!~'^de_perfop_[0-9a-hjkmnp-tv-z]{26}$' THEN RAISE EXCEPTION 'Actual operation owner required' USING ERRCODE='42501';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.operation.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r)||':'||o,0));
 PERFORM 1 FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.funding.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
END $$;
CREATE FUNCTION dreamecho_commerce.lock_performance_admission_purpose(t text,p text,r text,qid text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;task jsonb;editor jsonb;
BEGIN
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=t AND principal_id=p AND region=r AND quote_id=qid;
 IF NOT FOUND OR q.required_role<>'AUTHOR' OR q.purpose_kind<>'account_generation' THEN RAISE EXCEPTION 'Actual AUTHOR saved purpose quote required' USING ERRCODE='23514';END IF;
 task:=q.terms_json::jsonb->'task';editor:=task->'purpose'->'editor';
 IF task->'selection'->>'capability' NOT IN('ugc_text','ugc_tags') OR editor->>'kind' NOT IN('character_asset','world_draft') OR editor->>'kind' IS NULL THEN RAISE EXCEPTION 'Only real saved AUTHOR text or tags admission is installed' USING ERRCODE='55000';END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(t,p,r);
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 PERFORM dreamecho_commerce.performance_quote_source_rows(t,p,r,'AUTHOR',NULL,NULL,task);
END $$;
CREATE FUNCTION dreamecho_commerce.guard_performance_bucket()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 -- Natural SQL-superuser fixture context only; SET ROLE Core never bypasses.
 IF current_setting('role',true) IN('none','') AND EXISTS(SELECT 1 FROM pg_roles WHERE rolname=current_user AND rolsuper)THEN RETURN NEW;END IF;
 IF pg_trigger_depth()<2 OR TG_OP='DELETE' THEN RAISE EXCEPTION 'Quota counters are maintained only by complete allocations' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN IF NEW.hard_used<>0 OR NEW.hard_reserved<>0 OR NEW.free_used<>0 OR NEW.free_reserved<>0 OR NEW.counter_revision<>0 THEN RAISE EXCEPTION 'New bucket starts empty' USING ERRCODE='23514';END IF;
 ELSE IF (to_jsonb(NEW)-ARRAY['hard_used','hard_reserved','free_used','free_reserved','counter_revision']) IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['hard_used','hard_reserved','free_used','free_reserved','counter_revision']) OR NEW.counter_revision<>OLD.counter_revision+1 THEN RAISE EXCEPTION 'Counter identity immutable and revision increments once' USING ERRCODE='23514';END IF;END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_bucket_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_quota_buckets FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_bucket();
-- Seed is invoked by a temporary allocation trigger below, never a read. This
-- helper only locks existing rows; it cannot itself create a counter namespace.
CREATE FUNCTION dreamecho_commerce.ensure_performance_quota_bucket(t text,p text,r text,k text,c text,s date,e date)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual quota owner required' USING ERRCODE='42501';END IF;
 PERFORM 1 FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=t AND principal_id=p AND region=r AND logical_quota_key=k AND calendar_kind=c AND window_start=s AND window_end=e FOR UPDATE;
END $$;
CREATE FUNCTION dreamecho_commerce.guard_performance_allocation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Accepted allocations are immutable' USING ERRCODE='23514';END IF;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF NOT FOUND OR ad.reservation_id IS DISTINCT FROM NEW.reservation_id THEN RAISE EXCEPTION 'Allocation requires actual admitted reservation' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN
  IF ad.creation_xid<>pg_current_xact_id() OR NEW.allocation_state<>'RESERVED' THEN RAISE EXCEPTION 'Reserve only with complete fresh admission' USING ERRCODE='23514';END IF;
  NEW.creation_xid:=pg_current_xact_id();
  INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end,hard_used,hard_reserved,free_used,free_reserved)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.logical_quota_key,NEW.calendar_kind,NEW.window_start,NEW.window_end,0,0,0,0)ON CONFLICT DO NOTHING;
 ELSE
  IF(to_jsonb(NEW)-'allocation_state')IS DISTINCT FROM(to_jsonb(OLD)-'allocation_state')OR OLD.allocation_state<>'RESERVED' OR NEW.allocation_state NOT IN('USED','RELEASED')THEN RAISE EXCEPTION 'Original accepted allocation has one terminal transition' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.operation_id=NEW.operation_id AND x.creation_xid=pg_current_xact_id() AND x.terminal_kind=CASE NEW.allocation_state WHEN 'USED' THEN 'committed' ELSE 'aborted' END)THEN RAISE EXCEPTION 'Terminal receipt required before allocation transition' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER performance_allocation_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_quota_allocations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_allocation();
CREATE FUNCTION dreamecho_commerce.guard_performance_quota_mutation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT' OR pg_trigger_depth()<2 THEN RAISE EXCEPTION 'Counter journal is immutable and allocation maintained' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_quota_mutation_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_quota_mutations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_quota_mutation();
CREATE FUNCTION dreamecho_commerce.sync_performance_allocation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE b dreamecho_commerce.performance_quota_buckets%ROWTYPE;hu bigint;hr bigint;fu bigint;fr bigint;prev text;nxt text;kind text;
BEGIN
 SELECT * INTO b FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND logical_quota_key=NEW.logical_quota_key AND calendar_kind=NEW.calendar_kind AND window_start=NEW.window_start FOR UPDATE;
 hu:=b.hard_used;hr:=b.hard_reserved;fu:=b.free_used;fr:=b.free_reserved;
 IF TG_OP='INSERT' THEN kind:='reserve';hr:=hr+NEW.hard_quantity;fr:=fr+NEW.free_quantity;
 ELSE hr:=hr-NEW.hard_quantity;fr:=fr-NEW.free_quantity;
  IF NEW.allocation_state='USED' THEN kind:='use';hu:=hu+NEW.hard_quantity;fu:=fu+NEW.free_quantity;ELSE kind:='release';END IF;
 END IF;
 prev:=format('{"freeReserved":%s,"freeUsed":%s,"hardReserved":%s,"hardUsed":%s}',b.free_reserved,b.free_used,b.hard_reserved,b.hard_used);
 nxt:=format('{"freeReserved":%s,"freeUsed":%s,"hardReserved":%s,"hardUsed":%s}',fr,fu,hr,hu);
 INSERT INTO dreamecho_commerce.performance_quota_mutations(tenant_id,principal_id,region,operation_id,logical_quota_key,calendar_kind,window_start,counter_revision,transition_kind,previous_json,next_json,delta_hash)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,NEW.logical_quota_key,NEW.calendar_kind,NEW.window_start,b.counter_revision+1,kind,prev,nxt,dreamecho_commerce.performance_account_raw_hash('['||prev||','||nxt||']'));
 UPDATE dreamecho_commerce.performance_quota_buckets SET hard_used=hu,hard_reserved=hr,free_used=fu,free_reserved=fr,counter_revision=b.counter_revision+1 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND logical_quota_key=NEW.logical_quota_key AND calendar_kind=NEW.calendar_kind AND window_start=NEW.window_start;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_allocation_counter AFTER INSERT OR UPDATE ON dreamecho_commerce.performance_quota_allocations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.sync_performance_allocation();
-- Actual paid leaf shares the sole old hold aggregate/solvency/clock. Account
-- NULL zero charge performs no hold write at all, including existing wallets.
CREATE FUNCTION dreamecho_commerce.sync_performance_account_hold()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.account_id IS NOT NULL THEN
  INSERT INTO dreamecho_commerce.account_holds(tenant_id,principal_id,region,reservation_id,account_id,currency,held_units)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.reservation_id,NEW.account_id,NEW.currency,NEW.held_units)ON CONFLICT(tenant_id,principal_id,region,reservation_id)DO UPDATE SET held_units=EXCLUDED.held_units;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER account_operation_account_lock BEFORE INSERT OR UPDATE ON dreamecho_commerce.account_money_reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.lock_account();
CREATE TRIGGER account_operation_hold AFTER INSERT OR UPDATE ON dreamecho_commerce.account_money_reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.sync_performance_account_hold();
CREATE CONSTRAINT TRIGGER account_operation_solvent AFTER INSERT OR UPDATE ON dreamecho_commerce.account_money_reservations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.check_account();
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_commerce.check_performance_admission_source(ad dreamecho_commerce.performance_admissions)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;pri jsonb:=ad.private_json::jsonb;a jsonb:=ad.admission_json::jsonb;policy jsonb;offer jsonb;modes text[];er bigint;pr bigint;tag text;h text;now_ns numeric:=extract(epoch FROM clock_timestamp())*1000000000;
BEGIN
 PERFORM dreamecho_commerce.require_performance_operation_actor(ad.tenant_id,ad.principal_id,ad.region,ad.accepted_session_epoch,ad.accepted_authorization_version,ad.accepted_subject_expires_at);
 PERFORM dreamecho_commerce.require_performance_writer_continuity(ad.tenant_id,ad.principal_id,ad.region,(pri->'approved'->'control'->>'authorityGeneration')::bigint);
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND quote_id=ad.quote_id;
 IF NOT FOUND OR q.required_role<>'AUTHOR' OR q.expires_at_ns<=now_ns OR q.terms_hash IS DISTINCT FROM ad.quote_hash OR q.etag IS DISTINCT FROM ad.quote_tag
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
CREATE FUNCTION dreamecho_commerce.guard_performance_admission()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a jsonb:=NEW.admission_json::jsonb;p jsonb:=NEW.private_json::jsonb;binding jsonb:=NEW.request_json::jsonb;response jsonb:=NEW.response_json::jsonb;ctrl jsonb:=p->'approved'->'control';ref jsonb;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Accepted original immutable' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_commerce.lock_performance_admission_source(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.accepted_session_epoch,NEW.accepted_authorization_version,NEW.accepted_subject_expires_at);
 PERFORM dreamecho_commerce.lock_performance_admission_purpose(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id);
 PERFORM dreamecho_commerce.lock_performance_operation_funding(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 PERFORM 1 FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND quote_id=NEW.quote_id FOR UPDATE;
 IF(SELECT count(*)FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND business_outcome='OPEN')>=64 THEN RAISE EXCEPTION 'Open operation capacity64 exhausted' USING ERRCODE='54000';END IF;
 ref:=jsonb_build_object('ownerScopeHash',NEW.owner_scope_hash,'sourceId',NEW.input_source_id,'sourceRevision',NEW.input_source_revision,'contentHash',NEW.input_hash);
 IF dreamecho_commerce.performance_account_closed(a,ARRAY['operationId','ownerScopeHash','binding','anchor','quote','inputSource','funding','acceptedAt'])IS NOT TRUE
 OR a->>'operationId' IS DISTINCT FROM NEW.operation_id OR a->>'ownerScopeHash' IS DISTINCT FROM NEW.owner_scope_hash OR a->>'acceptedAt' IS DISTINCT FROM NEW.accepted_at_text
 OR a->'inputSource' IS DISTINCT FROM ref OR p->'approved'->'input'->'source' IS DISTINCT FROM ref OR p->'approved'->'input'->>'kind' IS DISTINCT FROM 'INPUT'
 OR p->'approved'->>'operationId' IS DISTINCT FROM NEW.operation_id OR p->'approved'->>'reservationId' IS DISTINCT FROM NEW.reservation_id
 OR p->'funding'->'accepted'->>'operationId' IS DISTINCT FROM NEW.operation_id OR p->'funding'->'accepted'->>'reservationId' IS DISTINCT FROM NEW.reservation_id
 OR a->'binding'->>'operationType' IS DISTINCT FROM NEW.operation_type OR a->'binding'->>'targetId' IS DISTINCT FROM NEW.target_id OR a->'binding'->>'ownerScopeHash' IS DISTINCT FROM NEW.owner_scope_hash
 OR a->'binding'->'clientMessageId' IS DISTINCT FROM 'null'::jsonb OR a->'anchor'->>'kind' IS DISTINCT FROM 'account_operation' OR a->'anchor'->>'operationId' IS DISTINCT FROM NEW.operation_id OR a->'anchor'->'purpose' IS DISTINCT FROM a->'binding'->'task'->'purpose'
 OR binding IS DISTINCT FROM jsonb_build_object('kind','dreamecho.authoring_performance_operation.create.v1','targetId',NEW.target_id,'request',jsonb_build_object('ownerScopeHash',NEW.owner_scope_hash,'clientMessageId',NULL,'acceptance',a->'binding'->'acceptance','task',a->'binding'->'task'))
 OR dreamecho_commerce.performance_account_raw_hash(NEW.request_json) IS DISTINCT FROM NEW.request_fingerprint
 OR NEW.tag IS DISTINCT FROM '"de-perfadmit-v1-'||substr(NEW.content_hash,8)||'"'
 OR response->'admission'->'body' IS DISTINCT FROM a OR response->'admission'->'metadata' IS DISTINCT FROM jsonb_build_object('contentHash',NEW.content_hash,'tag',NEW.tag)
 OR response->'receipt' IS DISTINCT FROM jsonb_build_object('operationId',NEW.operation_id,'operationType',NEW.operation_type,'targetId',NEW.target_id,'ownerScopeHash',NEW.owner_scope_hash,'idempotencyKey',NEW.idempotency_key,'requestFingerprint',NEW.request_fingerprint,'admissionContentHash',NEW.content_hash,'admissionTag',NEW.tag,'acceptedAt',NEW.accepted_at_text)
 OR p->>'schemaVersion' IS DISTINCT FROM '1' OR p->'actor' IS DISTINCT FROM jsonb_build_object('tenantId',NEW.tenant_id,'principalId',NEW.principal_id,'region',NEW.region,'requiredRole','AUTHOR','sessionEpoch',NEW.accepted_session_epoch,'authorizationVersion',NEW.accepted_authorization_version,'subjectExpiresAt',NEW.accepted_subject_expires_at,'intent',p->'actor'->>'intent')
 OR p->'funding'->>'phase' IS DISTINCT FROM 'OPEN' OR a->'funding'->>'phase' IS DISTINCT FROM 'OPEN' OR a->'funding'->>'reservationId' IS DISTINCT FROM NEW.reservation_id
 OR ctrl->>'operationId' IS DISTINCT FROM NEW.operation_id OR ctrl->>'assignedServiceLogin' IS DISTINCT FROM session_user::text
 OR coalesce(ctrl->>'workerId','')!~'^de_worker_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(ctrl->>'assignmentId','')!~'^de_assignment_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(ctrl->>'writerId','')!~'^de_writer_[0-9a-hjkmnp-tv-z]{26}$'
 OR coalesce(ctrl->>'commitKey','')!~'^de_commit_[0-9a-hjkmnp-tv-z]{26}$' OR dreamecho_commerce.performance_account_timestamp_ns(ctrl->>'executionDeadlineAt')<=extract(epoch FROM clock_timestamp())*1000000000
 OR NEW.allocation_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(NEW.allocations_json)THEN RAISE EXCEPTION 'Exact bodyless permanent admission/assignment/receipt closure required' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();PERFORM dreamecho_commerce.check_performance_admission_source(NEW);RETURN NEW;
END $$;
CREATE TRIGGER performance_admission_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_admissions FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_admission();
CREATE FUNCTION dreamecho_commerce.guard_performance_control()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;c jsonb;term dreamecho_commerce.performance_terminal_receipts%ROWTYPE;a dreamecho_operations.authority_continuity%ROWTYPE;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Operation control cannot be removed' USING ERRCODE='23514';END IF;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'Control requires actual admission' USING ERRCODE='23514';END IF;c:=ad.private_json::jsonb->'approved'->'control';
 IF TG_OP='INSERT' THEN
  IF ad.creation_xid<>pg_current_xact_id()OR NEW.business_outcome<>'OPEN'OR NEW.status<>'accepted'OR NEW.control_version<>(c->>'controlVersion')::bigint OR NEW.fence<>(c->>'fence')::bigint OR NEW.authority_generation<>(c->>'authorityGeneration')::bigint
  OR NEW.worker_id IS DISTINCT FROM c->>'workerId'OR NEW.assignment_id IS DISTINCT FROM c->>'assignmentId'OR NEW.writer_id IS DISTINCT FROM c->>'writerId'OR NEW.assigned_service_login::text IS DISTINCT FROM c->>'assignedServiceLogin'OR NEW.writer_evidence_hash IS DISTINCT FROM c->>'writerEvidenceHash'OR NEW.commit_key IS DISTINCT FROM c->>'commitKey'OR NEW.deadline_text IS DISTINCT FROM c->>'executionDeadlineAt' THEN RAISE EXCEPTION 'Exact actually assigned accepted control required' USING ERRCODE='23514';END IF;
  SELECT * INTO a FROM dreamecho_operations.authority_continuity WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region ORDER BY generation DESC LIMIT 1 FOR SHARE;
  IF a.generation IS DISTINCT FROM NEW.authority_generation OR a.ready IS NOT TRUE OR a.old_writer_fenced IS NOT TRUE OR a.proof_expires_at<=clock_timestamp()THEN RAISE EXCEPTION 'Real current writer authority required' USING ERRCODE='42501';END IF;
 ELSE
  IF(to_jsonb(NEW)-ARRAY['control_version','fence','status','business_outcome','prepared_result_id','prepared_source_id','prepared_source_revision','prepared_source_hash','prepared_fence','prepared_manifest_hash','prepared_manifest_json','prepared_at_text','execution_evidence_json','execution_evidence_hash','terminal_hash'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['control_version','fence','status','business_outcome','prepared_result_id','prepared_source_id','prepared_source_revision','prepared_source_hash','prepared_fence','prepared_manifest_hash','prepared_manifest_json','prepared_at_text','execution_evidence_json','execution_evidence_hash','terminal_hash'])OR OLD.business_outcome<>'OPEN'OR NEW.control_version<>OLD.control_version+1 THEN RAISE EXCEPTION 'Immutable assignment and monotonic control required' USING ERRCODE='23514';END IF;
  IF NEW.business_outcome='OPEN' THEN
   IF OLD.prepared_source_id IS NOT NULL AND(to_jsonb(NEW)-ARRAY['control_version','status'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['control_version','status'])THEN RAISE EXCEPTION 'Prepared proof is immutable' USING ERRCODE='23514';END IF;
   IF NEW.status='prepared'THEN
    IF OLD.status NOT IN('accepted','running')OR NEW.prepared_result_id IS NULL OR NEW.prepared_manifest_hash IS NULL OR NEW.prepared_manifest_json IS NULL OR NEW.prepared_manifest_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(NEW.prepared_manifest_json) OR NEW.prepared_fence IS DISTINCT FROM NEW.fence OR NEW.prepared_at_text IS NULL
    OR NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_sources g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND g.operation_id=NEW.operation_id AND g.source_id=NEW.prepared_source_id AND g.source_revision=NEW.prepared_source_revision AND g.content_hash=NEW.prepared_source_hash AND g.source_kind='RESULT'AND g.body_state='AVAILABLE'AND g.creation_xid=pg_current_xact_id()AND NEW.prepared_manifest_json::jsonb=jsonb_build_object('kind','dreamecho.performance.generation.manifest.v1','operationId',NEW.operation_id,'inputSource',jsonb_build_object('ownerScopeHash',ad.owner_scope_hash,'sourceId',ad.input_source_id,'sourceRevision',ad.input_source_revision,'contentHash',ad.input_hash),'result',jsonb_build_object('resultId',NEW.prepared_result_id,'kind',g.body_json::jsonb->>'kind','source',jsonb_build_object('ownerScopeHash',ad.owner_scope_hash,'sourceId',g.source_id,'sourceRevision',g.source_revision,'contentHash',g.content_hash),'contentHash',g.content_hash,'canonicalBytes',g.canonical_bytes),'dependencyManifestHash',g.dependency_manifest_hash))THEN RAISE EXCEPTION 'Prepared control requires same-UOW actual governed result' USING ERRCODE='23514';END IF;
   END IF;
   IF NEW.fence<>OLD.fence OR NEW.status NOT IN('running','prepared','reconciling')OR(OLD.status='prepared'AND NEW.status<>'reconciling')OR(OLD.status='reconciling'AND NEW.status<>'reconciling')THEN RAISE EXCEPTION 'Known nonterminal control transition required' USING ERRCODE='23514';END IF;
   IF NEW.assigned_service_login::text IS DISTINCT FROM session_user::text THEN RAISE EXCEPTION 'Assigned service alone advances control' USING ERRCODE='42501';END IF;
  ELSE
   SELECT * INTO term FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
   IF NOT FOUND OR term.creation_xid<>pg_current_xact_id()OR term.control_version<>NEW.control_version OR term.content_hash IS DISTINCT FROM NEW.terminal_hash OR term.fence<>OLD.fence OR NEW.fence<>coalesce(term.next_fence,term.fence)OR(term.terminal_kind='committed')IS DISTINCT FROM(NEW.business_outcome='COMMITTED')THEN RAISE EXCEPTION 'Atomic exact terminal control required' USING ERRCODE='23514';END IF;
  END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER performance_control_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_operation_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_control();
CREATE FUNCTION dreamecho_commerce.guard_performance_money()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;kind text;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Concrete money reservation cannot be removed' USING ERRCODE='23514';END IF;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF NOT FOUND OR ad.reservation_id IS DISTINCT FROM NEW.reservation_id OR NEW.reserved_units IS DISTINCT FROM(ad.admission_json::jsonb->'funding'->'money'->>'reservedUnits')::numeric THEN RAISE EXCEPTION 'Exact admitted fixed money required' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN IF ad.creation_xid<>pg_current_xact_id()OR NEW.held_units<>NEW.reserved_units OR NEW.captured_units<>0 OR NEW.released_units<>0 THEN RAISE EXCEPTION 'Money starts in complete held admission' USING ERRCODE='23514';END IF;
 ELSE
  IF(to_jsonb(NEW)-ARRAY['held_units','captured_units','released_units','capture_transaction_id'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['held_units','captured_units','released_units','capture_transaction_id'])OR OLD.held_units<>OLD.reserved_units OR OLD.captured_units<>0 OR OLD.released_units<>0 OR NEW.held_units<>0 THEN RAISE EXCEPTION 'Money immutable except exact terminal transition' USING ERRCODE='23514';END IF;
  SELECT terminal_kind INTO kind FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND creation_xid=pg_current_xact_id();
  IF kind IS NULL OR(kind='committed'AND(NEW.captured_units<>NEW.reserved_units OR NEW.released_units<>0))OR(kind='aborted'AND(NEW.captured_units<>0 OR NEW.released_units<>NEW.reserved_units))THEN RAISE EXCEPTION 'Exact known terminal money closure required' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER account_operation_money_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.account_money_reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_money();
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_commerce.close_performance_admission()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;money dreamecho_commerce.account_money_reservations%ROWTYPE;anchor dreamecho_commerce.reservation_anchors%ROWTYPE;g dreamecho_content.generation_sources%ROWTYPE;q dreamecho_commerce.performance_retail_quotes%ROWTYPE;actual jsonb;v jsonb;rule jsonb;fb jsonb;used bigint;free_total bigint;lim bigint;free_lim bigint;key text;kind text;expected_free integer;charge text;now_at timestamptz:=clock_timestamp();count_keys integer;
BEGIN
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'Complete immutable admission required' USING ERRCODE='23514';END IF;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND operation_id=ad.operation_id;
 SELECT * INTO money FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND operation_id=ad.operation_id;
 SELECT * INTO anchor FROM dreamecho_commerce.reservation_anchors WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND reservation_id=ad.reservation_id;
 SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND source_id=ad.input_source_id AND source_revision=ad.input_source_revision;
 IF c.operation_id IS NULL OR money.operation_id IS NULL OR anchor.operation_id IS DISTINCT FROM ad.operation_id OR anchor.anchor_kind IS DISTINCT FROM 'account_operation' OR anchor.account_id IS DISTINCT FROM money.account_id OR anchor.currency IS DISTINCT FROM money.currency
 OR g.operation_id IS DISTINCT FROM ad.operation_id OR g.source_kind IS DISTINCT FROM 'INPUT' OR g.content_hash IS DISTINCT FROM ad.input_hash OR g.canonical_bytes IS DISTINCT FROM ad.input_canonical_bytes THEN RAISE EXCEPTION 'Admission/control/one concrete money leaf/common identity/input close atomically' USING ERRCODE='23514';END IF;
 IF money.account_id IS NULL THEN
  IF EXISTS(SELECT 1 FROM dreamecho_commerce.account_holds h WHERE h.tenant_id=ad.tenant_id AND h.principal_id=ad.principal_id AND h.region=ad.region AND h.reservation_id=ad.reservation_id)THEN RAISE EXCEPTION 'Zero charge must not create wallet hold' USING ERRCODE='23514';END IF;
 ELSIF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.account_holds h WHERE h.tenant_id=ad.tenant_id AND h.principal_id=ad.principal_id AND h.region=ad.region AND h.reservation_id=ad.reservation_id AND h.account_id=money.account_id AND h.currency=money.currency AND h.held_units=money.held_units)THEN RAISE EXCEPTION 'Sole existing hold aggregate must mirror paid leaf' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('window',jsonb_build_object('logicalKey',logical_quota_key,'kind',calendar_kind,'startsAt',to_char(window_start,'YYYY-MM-DD')||'T00:00:00Z','endsAt',to_char(window_end,'YYYY-MM-DD')||'T00:00:00Z'),'hardQuantity',hard_quantity,'freeQuantity',free_quantity)ORDER BY logical_quota_key,calendar_kind),'[]'::jsonb),count(DISTINCT logical_quota_key)INTO actual,count_keys FROM dreamecho_commerce.performance_quota_allocations WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND operation_id=ad.operation_id;
 IF actual IS DISTINCT FROM ad.allocations_json::jsonb OR count_keys>256 OR jsonb_array_length(actual)>512 OR ad.allocation_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(ad.allocations_json)OR ad.admission_json::jsonb->'funding'->'quota'->>'allocationHash' IS DISTINCT FROM ad.allocation_hash THEN RAISE EXCEPTION 'Complete exact original ordered quota allocations required' USING ERRCODE='23514';END IF;
 IF ad.creation_xid=pg_current_xact_id()THEN
  PERFORM dreamecho_commerce.check_performance_admission_source(ad);
  PERFORM dreamecho_commerce.lock_performance_admission_purpose(ad.tenant_id,ad.principal_id,ad.region,ad.quote_id);
  IF c.business_outcome<>'OPEN' OR g.body_state<>'AVAILABLE' OR dreamecho_content.generation_source_resolved_state(ad.tenant_id,ad.principal_id,ad.region,g.source_id,g.source_revision)<>'AVAILABLE' OR(SELECT count(*)FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND business_outcome='OPEN')>64 THEN RAISE EXCEPTION 'Fresh source availability and bounded open capacity required at commit' USING ERRCODE='23514';END IF;
  SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND quote_id=ad.quote_id;
  charge:=q.terms_json::jsonb->'price'->>'chargeKind';fb:=q.private_json::jsonb->'plan'->'freeBasis';
  IF money.reserved_units IS DISTINCT FROM(q.terms_json::jsonb->'price'->>'chargeUnits')::numeric OR money.held_units<>money.reserved_units OR money.captured_units<>0 OR money.released_units<>0 THEN RAISE EXCEPTION 'Accepted retail money is fixed once' USING ERRCODE='23514';END IF;
  SELECT coalesce(jsonb_agg(jsonb_build_object('window',value->'window','hardQuantity',1,'freeQuantity',CASE WHEN charge='free_allowance'AND value->'window'->>'logicalKey'=fb->'rule'->>'key' THEN 1 ELSE 0 END)ORDER BY value->'window'->>'logicalKey',value->'window'->>'kind'),'[]'::jsonb)INTO v FROM jsonb_array_elements(ad.private_json::jsonb->'funding'->'allocations');
  IF v IS DISTINCT FROM actual THEN RAISE EXCEPTION 'Private accepted allocations bind immutable exact projection' USING ERRCODE='23514';END IF;
  FOR v IN SELECT value FROM jsonb_array_elements(actual) LOOP
   key:=v->'window'->>'logicalKey';kind:=v->'window'->>'kind';
   IF(v->'window'->>'startsAt')::timestamptz IS DISTINCT FROM date_trunc(CASE kind WHEN 'day' THEN 'day'ELSE'month'END,now_at AT TIME ZONE'UTC')AT TIME ZONE'UTC'THEN RAISE EXCEPTION 'Fresh acceptance uses actual current UTC windows' USING ERRCODE='23514';END IF;
   SELECT hard_used+hard_reserved,free_used+free_reserved INTO used,free_total FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND logical_quota_key=key AND calendar_kind=kind AND window_start=(v->'window'->>'startsAt')::date;
   IF used IS NULL THEN RAISE EXCEPTION 'Installed reserved counter required' USING ERRCODE='23514';END IF;
   FOR rule IN SELECT value FROM jsonb_array_elements(q.private_json::jsonb->'plan'->'rules')WHERE value->>'key'=key LOOP
    lim:=(rule->>CASE kind WHEN 'day'THEN'dailyHardLimit'ELSE'monthlyHardLimit'END)::bigint;
    IF lim IS NOT NULL AND used>lim THEN RAISE EXCEPTION 'Hard daily/monthly caps cannot be exceeded' USING ERRCODE='23514';END IF;
   END LOOP;
   IF charge='free_allowance'AND key=fb->'rule'->>'key'THEN free_lim:=(fb->'rule'->>CASE kind WHEN 'day'THEN'dailyFreeLimit'ELSE'monthlyFreeLimit'END)::bigint;IF free_lim IS NOT NULL AND free_total>free_lim THEN RAISE EXCEPTION 'Chosen whole free basis cannot be overdrawn' USING ERRCODE='23514';END IF;END IF;
  END LOOP;
  SELECT coalesce(jsonb_agg(jsonb_build_object('logicalKey',value->>'logicalKey','kind',value->>'kind','startsAt',value->>'startsAt','endsAt',value->>'endsAt')ORDER BY value->>'logicalKey',value->>'kind'),'[]'::jsonb)INTO v FROM jsonb_array_elements(q.private_json::jsonb->'plan'->'windows');
  IF v IS DISTINCT FROM(SELECT coalesce(jsonb_agg(value->'window'ORDER BY value->'window'->>'logicalKey',value->'window'->>'kind'),'[]'::jsonb)FROM jsonb_array_elements(actual))THEN RAISE EXCEPTION 'Every applicable logical key has both windows without truncation' USING ERRCODE='23514';END IF;
  IF charge='diamonds'AND fb<>'null'::jsonb AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_quota_buckets b JOIN dreamecho_commerce.performance_quota_allocations allocated ON allocated.tenant_id=b.tenant_id AND allocated.principal_id=b.principal_id AND allocated.region=b.region AND allocated.operation_id=ad.operation_id AND allocated.logical_quota_key=b.logical_quota_key AND allocated.calendar_kind=b.calendar_kind AND allocated.window_start=b.window_start AND allocated.window_end=b.window_end WHERE b.tenant_id=ad.tenant_id AND b.principal_id=ad.principal_id AND b.region=ad.region AND b.logical_quota_key=fb->'rule'->>'key' AND((b.calendar_kind='day'AND fb->'rule'->'dailyFreeLimit'<>'null'::jsonb AND b.free_used+b.free_reserved>=(fb->'rule'->>'dailyFreeLimit')::bigint)OR(b.calendar_kind='month'AND fb->'rule'->'monthlyFreeLimit'<>'null'::jsonb AND b.free_used+b.free_reserved>=(fb->'rule'->>'monthlyFreeLimit')::bigint)))THEN RAISE EXCEPTION 'Paid quote gained free capacity: explicit fresh review required' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_admission_closed AFTER INSERT ON dreamecho_commerce.performance_admissions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_admission();
CREATE CONSTRAINT TRIGGER performance_money_closed AFTER INSERT OR UPDATE ON dreamecho_commerce.account_money_reservations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_admission();
CREATE CONSTRAINT TRIGGER performance_allocation_closed AFTER INSERT OR UPDATE ON dreamecho_commerce.performance_quota_allocations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_admission();
CREATE FUNCTION dreamecho_commerce.require_performance_terminal_read(t text,p text,r text,a jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE private jsonb;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL OR a->>'assignedServiceLogin'IS DISTINCT FROM session_user::text THEN RAISE EXCEPTION 'Actual original worker owner and service required' USING ERRCODE='42501';END IF;
 SELECT private_json::jsonb INTO private FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=a->>'operationId';
 IF FOUND THEN IF private->'actor'IS DISTINCT FROM a THEN RAISE EXCEPTION 'Exact recorded terminal assignment/writer/fence required' USING ERRCODE='42501';END IF;
 ELSE
  PERFORM dreamecho_commerce.require_performance_operation_worker(t,p,r,jsonb_build_object('operationId',a->'operationId','workerId',a->'workerId','assignmentId',a->'assignmentId','writerId',a->'writerId','serviceLogin',a->'assignedServiceLogin','controlVersion',a->'controlVersion','fence',a->'fence','authorityGeneration',a->'authorityGeneration','authorityEvidenceHash',a->'writerEvidenceHash'),false);
 END IF;
END $$;
DO $d1_finance_writers$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['reservation_anchors','performance_admissions','performance_operation_controls','account_money_reservations','performance_quota_allocations','performance_quota_mutations','performance_terminal_receipts','performance_cancellation_decisions','performance_quota_buckets']LOOP
  EXECUTE format('CREATE POLICY d1_owner_writer ON dreamecho_commerce.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('GRANT INSERT,UPDATE ON dreamecho_commerce.%I TO dreamecho_core',n);
 END LOOP;
END $d1_finance_writers$;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_commerce.guard_performance_terminal()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE old_terminal dreamecho_commerce.performance_terminal_receipts%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;j jsonb:=NEW.terminal_json::jsonb;pri jsonb:=NEW.private_json::jsonb;ev jsonb:=NEW.evidence_json::jsonb;a jsonb:=ev->'actor';negative jsonb:=ev->'negative';g dreamecho_content.generation_sources%ROWTYPE;w jsonb;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Terminal receipt immutable' USING ERRCODE='23514';END IF;
 IF NEW.evidence_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(NEW.evidence_json)OR pri->>'schemaVersion' IS DISTINCT FROM '1'OR pri->'actor' IS DISTINCT FROM a THEN RAISE EXCEPTION 'Exact terminal evidence/private assignment required' USING ERRCODE='23514';END IF;
 w:=jsonb_build_object('operationId',a->'operationId','workerId',a->'workerId','assignmentId',a->'assignmentId','writerId',a->'writerId','serviceLogin',a->'assignedServiceLogin','controlVersion',a->'controlVersion','fence',a->'fence','authorityGeneration',a->'authorityGeneration','authorityEvidenceHash',a->'writerEvidenceHash');
 -- Actual worker continuity, then real op-control/G. Never fresh user/session,
 -- policy, entitlement, preference, current-window usage or saved-head CAS.
 SELECT * INTO old_terminal FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF FOUND THEN
  PERFORM dreamecho_commerce.require_performance_terminal_read(NEW.tenant_id,NEW.principal_id,NEW.region,a);
  IF old_terminal.terminal_json IS DISTINCT FROM NEW.terminal_json OR old_terminal.private_json IS DISTINCT FROM NEW.private_json THEN RAISE EXCEPTION 'Terminal original conflicts' USING ERRCODE='23514';END IF;RETURN NULL;
 END IF;
 IF NEW.terminal_kind='committed'THEN PERFORM dreamecho_commerce.lock_performance_terminal_prefix(NEW.tenant_id,NEW.principal_id,NEW.region,a);ELSE PERFORM dreamecho_commerce.require_performance_worker_read(NEW.tenant_id,NEW.principal_id,NEW.region,a);END IF;
 SELECT * INTO old_terminal FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF FOUND THEN
  PERFORM dreamecho_commerce.require_performance_terminal_read(NEW.tenant_id,NEW.principal_id,NEW.region,a);
  IF old_terminal.terminal_json IS DISTINCT FROM NEW.terminal_json OR old_terminal.private_json IS DISTINCT FROM NEW.private_json THEN RAISE EXCEPTION 'Terminal original conflicts' USING ERRCODE='23514';END IF;RETURN NULL;
 END IF;
 PERFORM dreamecho_commerce.lock_performance_operation_funding(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 PERFORM dreamecho_commerce.require_performance_operation_worker(NEW.tenant_id,NEW.principal_id,NEW.region,w,true);
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF NOT FOUND OR c.business_outcome<>'OPEN'OR NEW.control_version<>c.control_version+1 OR NEW.fence<>c.fence OR NEW.authority_generation<>c.authority_generation OR NEW.admission_hash IS DISTINCT FROM ad.content_hash OR NEW.request_fingerprint IS DISTINCT FROM ad.request_fingerprint OR NEW.allocation_hash IS DISTINCT FROM ad.allocation_hash
 OR j->>'kind' IS DISTINCT FROM NEW.terminal_kind OR j->>'operationId' IS DISTINCT FROM NEW.operation_id OR j->>'ownerScopeHash' IS DISTINCT FROM ad.owner_scope_hash OR j->>'admissionContentHash' IS DISTINCT FROM ad.content_hash OR j->>'admissionRequestFingerprint' IS DISTINCT FROM ad.request_fingerprint
 OR(j->>'controlVersion')::bigint IS DISTINCT FROM NEW.control_version OR(j->>'authorityGeneration')::bigint IS DISTINCT FROM NEW.authority_generation OR j->>'occurredAt' IS DISTINCT FROM NEW.occurred_at_text
 OR NEW.tag IS DISTINCT FROM '"de-perfterm-v1-'||substr(NEW.content_hash,8)||'"'
 OR pri->'funding'->'accepted' IS DISTINCT FROM ad.private_json::jsonb->'funding'->'accepted' THEN RAISE EXCEPTION 'Exact immutable admission and current assigned terminal fence required' USING ERRCODE='23514';END IF;
 IF NEW.terminal_kind='committed'THEN
  IF c.status<>'prepared'OR c.prepared_fence IS DISTINCT FROM c.fence OR c.prepared_source_id IS DISTINCT FROM NEW.result_source_id OR c.prepared_source_revision IS DISTINCT FROM NEW.result_source_revision OR c.prepared_source_hash IS DISTINCT FROM NEW.result_source_hash
  OR c.prepared_result_id IS DISTINCT FROM j->'result'->>'resultId'OR c.prepared_manifest_hash IS DISTINCT FROM j->>'generationManifestHash'OR ev->>'generationManifestHash' IS DISTINCT FROM c.prepared_manifest_hash
  OR j->>'commitKey'IS DISTINCT FROM c.commit_key OR j->>'settlementId'IS DISTINCT FROM NEW.settlement_id OR(j->>'fence')::bigint IS DISTINCT FROM c.fence OR pri->'funding'->>'phase' IS DISTINCT FROM 'COMMITTED'
  OR j->'result'->'source' IS DISTINCT FROM jsonb_build_object('ownerScopeHash',ad.owner_scope_hash,'sourceId',NEW.result_source_id,'sourceRevision',NEW.result_source_revision,'contentHash',NEW.result_source_hash)THEN RAISE EXCEPTION 'Positive commit requires actual prepared result/control/manifest' USING ERRCODE='23514';END IF;
  SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.result_source_id AND source_revision=NEW.result_source_revision AND source_kind='RESULT'AND operation_id=NEW.operation_id;
  PERFORM dreamecho_content.check_generation_result_business(ad.admission_json::jsonb,g.body_json::jsonb);
  IF NOT FOUND OR g.content_hash IS DISTINCT FROM NEW.result_source_hash OR g.body_state<>'AVAILABLE'OR g.canonical_bytes IS DISTINCT FROM(j->'result'->>'canonicalBytes')::integer OR dreamecho_content.generation_source_resolved_state(NEW.tenant_id,NEW.principal_id,NEW.region,g.source_id,g.source_revision)<>'AVAILABLE'THEN RAISE EXCEPTION 'Positive result current governed body and entire frozen DAG required' USING ERRCODE='23514';END IF;
 ELSE
  IF c.status NOT IN('accepted','running','prepared','reconciling')OR NEW.next_fence<>c.fence+1 OR(j->>'closedFence')::bigint IS DISTINCT FROM c.fence OR(j->>'nextFence')::bigint IS DISTINCT FROM NEW.next_fence
  OR j->>'decisionId'IS DISTINCT FROM NEW.decision_id OR j->>'releaseOperationId'IS DISTINCT FROM NEW.release_operation_id OR pri->'funding'->>'phase'IS DISTINCT FROM'ABORTED'
  OR dreamecho_commerce.performance_account_raw_hash(ev->>'negativeProofJSON')IS DISTINCT FROM negative->>'evidenceHash' OR (negative->>'reason'IN('user_cancelled','failed_before_dispatch','failed_known_negative','source_unavailable','budget_exhausted'))IS NOT TRUE OR jsonb_typeof(negative)IS DISTINCT FROM'object'OR coalesce(negative->>'evidenceHash','')!~'^sha256:[0-9a-f]{64}$'OR coalesce(negative->>'exclusionHash','')!~'^sha256:[0-9a-f]{64}$'
  OR negative->>'operationId'IS DISTINCT FROM NEW.operation_id OR negative->>'admissionHash'IS DISTINCT FROM ad.content_hash OR(negative->>'controlVersion')::bigint IS DISTINCT FROM NEW.control_version OR(negative->>'fence')::bigint IS DISTINCT FROM c.fence OR(negative->>'closedFence')::bigint IS DISTINCT FROM c.fence OR(negative->>'nextFence')::bigint IS DISTINCT FROM NEW.next_fence OR(negative->>'authorityGeneration')::bigint IS DISTINCT FROM c.authority_generation
  OR(ev->>'negativeProofJSON')::jsonb IS DISTINCT FROM (negative-'evidenceHash')||jsonb_build_object('kind','dreamecho.performance.negative_evidence.v1') OR j->>'negativeEvidenceHash'IS DISTINCT FROM negative->>'evidenceHash'OR j->>'reason'IS DISTINCT FROM negative->>'reason'THEN RAISE EXCEPTION 'Known negative requires actual original writer exclusion and new fence' USING ERRCODE='23514';END IF;
 END IF;NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER performance_terminal_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_terminal_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_terminal();
CREATE FUNCTION dreamecho_commerce.close_performance_terminal()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE t dreamecho_commerce.performance_terminal_receipts%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;m dreamecho_commerce.account_money_reservations%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;state text;pri jsonb;expected jsonb;g dreamecho_content.generation_sources%ROWTYPE;
BEGIN
 SELECT * INTO t FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'Terminal row required for closure' USING ERRCODE='23514';END IF;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t.tenant_id AND principal_id=t.principal_id AND region=t.region AND operation_id=t.operation_id;
 SELECT * INTO m FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=t.tenant_id AND principal_id=t.principal_id AND region=t.region AND operation_id=t.operation_id;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=t.tenant_id AND principal_id=t.principal_id AND region=t.region AND operation_id=t.operation_id;
 PERFORM dreamecho_commerce.require_performance_writer_continuity(t.tenant_id,t.principal_id,t.region,t.authority_generation);
 pri:=t.private_json::jsonb;state:=CASE t.terminal_kind WHEN'committed'THEN'USED'ELSE'RELEASED'END;
 IF c.business_outcome IS DISTINCT FROM(CASE t.terminal_kind WHEN'committed'THEN'COMMITTED'ELSE'ABORTED'END) OR c.control_version IS DISTINCT FROM t.control_version OR c.fence IS DISTINCT FROM coalesce(t.next_fence,t.fence)OR c.terminal_hash IS DISTINCT FROM t.content_hash OR m.held_units IS DISTINCT FROM 0::numeric
 OR(t.terminal_kind='committed'AND(m.captured_units<>m.reserved_units OR m.released_units<>0))OR(t.terminal_kind='aborted'AND(m.captured_units<>0 OR m.released_units<>m.reserved_units))
 OR pri->'funding'->'money'IS DISTINCT FROM jsonb_build_object('reservedUnits',m.reserved_units::text,'heldUnits',m.held_units::text,'capturedUnits',m.captured_units::text,'releasedUnits',m.released_units::text)
 OR t.terminal_json::jsonb->'funding'->'money'IS DISTINCT FROM pri->'funding'->'money'
 OR EXISTS(SELECT 1 FROM dreamecho_commerce.performance_quota_allocations a WHERE a.tenant_id=t.tenant_id AND a.principal_id=t.principal_id AND a.region=t.region AND a.operation_id=t.operation_id AND a.allocation_state<>state)THEN RAISE EXCEPTION 'Control, money, original quota windows and terminal close atomically' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('window',jsonb_build_object('logicalKey',logical_quota_key,'kind',calendar_kind,'startsAt',to_char(window_start,'YYYY-MM-DD')||'T00:00:00Z','endsAt',to_char(window_end,'YYYY-MM-DD')||'T00:00:00Z'),'hardQuantity',hard_quantity,'freeQuantity',free_quantity,'state',allocation_state)ORDER BY logical_quota_key,calendar_kind),'[]'::jsonb)INTO expected FROM dreamecho_commerce.performance_quota_allocations WHERE tenant_id=t.tenant_id AND principal_id=t.principal_id AND region=t.region AND operation_id=t.operation_id;
 IF expected IS DISTINCT FROM pri->'funding'->'allocations'OR t.allocation_hash IS DISTINCT FROM ad.allocation_hash THEN RAISE EXCEPTION 'Terminal retains exact original immutable allocation identities' USING ERRCODE='23514';END IF;
 IF t.terminal_kind='committed'THEN
  SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=t.tenant_id AND principal_id=t.principal_id AND region=t.region AND source_id=t.result_source_id AND source_revision=t.result_source_revision;
  IF g.body_state<>'AVAILABLE'OR dreamecho_content.generation_source_resolved_state(t.tenant_id,t.principal_id,t.region,g.source_id,g.source_revision)<>'AVAILABLE'THEN RAISE EXCEPTION 'Known positive commit cannot outlive governed body erasure' USING ERRCODE='23514';END IF;
 END IF;
 IF m.captured_units>0 THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.ledger_entries e WHERE e.tenant_id=t.tenant_id AND e.principal_id=t.principal_id AND e.region=t.region AND e.transaction_id=m.capture_transaction_id AND e.account_id=m.account_id AND e.currency='CREDIT'AND e.units=-m.captured_units)THEN RAISE EXCEPTION 'Actual same-wallet capture ledger required' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_terminal_closed AFTER INSERT ON dreamecho_commerce.performance_terminal_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_terminal();
CREATE FUNCTION dreamecho_commerce.guard_performance_cancellation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;term dreamecho_commerce.performance_terminal_receipts%ROWTYPE;req jsonb:=NEW.request_json::jsonb;d jsonb:=NEW.decision_json::jsonb;res jsonb:=NEW.response_json::jsonb;a jsonb;
BEGIN
 IF TG_OP<>'INSERT'THEN RAISE EXCEPTION 'Cancellation original immutable' USING ERRCODE='23514';END IF;
 -- Current AUTHOR actor is provided by the authenticated owning UOW. The
 -- already-completed terminal itself retains its independent worker proof.
 a:=nullif(current_setting('dreamecho.performance.operation_actor',true),'')::jsonb;
 PERFORM dreamecho_commerce.require_performance_operation_actor(NEW.tenant_id,NEW.principal_id,NEW.region,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,a->>'subjectExpiresAt');
 PERFORM dreamecho_commerce.lock_performance_operation_funding(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id);
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO term FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF dreamecho_commerce.performance_account_closed(req,ARRAY['ownerScopeHash','admissionContentHash','expectedControlVersion','reason'])IS NOT TRUE OR req->>'reason'IS DISTINCT FROM'user_requested'OR dreamecho_commerce.performance_account_closed(d,ARRAY['operationId','request','disposition','terminal','decidedAt'])IS NOT TRUE OR dreamecho_commerce.performance_account_closed(res,ARRAY['decision','receipt'])IS NOT TRUE OR NEW.request_fingerprint IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash('{"kind":"dreamecho.authoring_performance_operation.cancel.v1","operationId":'||to_json(NEW.operation_id::text)::text||',"request":'||NEW.request_json||'}') OR ad.operation_id IS NULL OR term.operation_id IS NULL OR req->>'ownerScopeHash'IS DISTINCT FROM ad.owner_scope_hash OR req->>'admissionContentHash'IS DISTINCT FROM ad.content_hash
 OR d->>'operationId'IS DISTINCT FROM NEW.operation_id OR d->'request'IS DISTINCT FROM req OR d->>'decidedAt'IS DISTINCT FROM NEW.decided_at_text
 OR d->'terminal'IS DISTINCT FROM jsonb_build_object('body',term.terminal_json::jsonb,'metadata',jsonb_build_object('contentHash',term.content_hash,'tag',term.tag))
 OR NEW.tag IS DISTINCT FROM '"de-perfcancel-v1-'||substr(NEW.content_hash,8)||'"'OR res->'decision'IS DISTINCT FROM jsonb_build_object('body',d,'metadata',jsonb_build_object('contentHash',NEW.content_hash,'tag',NEW.tag))
 OR res->'receipt'IS DISTINCT FROM jsonb_build_object('operationId',NEW.operation_id,'operationType','authoring_performance_operation.cancel','ownerScopeHash',ad.owner_scope_hash,'idempotencyKey',NEW.idempotency_key,'requestFingerprint',NEW.request_fingerprint,'decisionContentHash',NEW.content_hash,'decisionTag',NEW.tag,'decidedAt',NEW.decided_at_text)
 OR(d->>'disposition'IN('aborted','already_terminal'))IS NOT TRUE THEN RAISE EXCEPTION 'Exact cancellation response and already proved terminal required' USING ERRCODE='23514';END IF;
 IF d->>'disposition'='aborted'AND(term.creation_xid<>pg_current_xact_id()OR term.terminal_kind<>'aborted'OR(req->>'expectedControlVersion')::bigint<>term.control_version-1)THEN RAISE EXCEPTION 'Cancellation requires exact locked OPEN control CAS and atomic actual exclusion' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER performance_cancellation_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.performance_cancellation_decisions FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_cancellation();
CREATE FUNCTION dreamecho_commerce.close_performance_cancellation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a jsonb:=nullif(current_setting('dreamecho.performance.operation_actor',true),'')::jsonb;
BEGIN
 PERFORM dreamecho_commerce.require_performance_operation_actor(NEW.tenant_id,NEW.principal_id,NEW.region,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,a->>'subjectExpiresAt');RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_cancellation_closed AFTER INSERT ON dreamecho_commerce.performance_cancellation_decisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_cancellation();
-- Close the newly installed function namespace. All are invoker/fixedpath.
DO $d1_financial_functions_acl$
DECLARE f record;
BEGIN
 FOR f IN SELECT p.oid::regprocedure AS signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_commerce'AND p.proname IN('guard_reservation_anchor','sync_legacy_reservation_anchor','lock_performance_operation_funding','lock_performance_admission_purpose','guard_performance_bucket','ensure_performance_quota_bucket','guard_performance_allocation','guard_performance_quota_mutation','sync_performance_allocation','sync_performance_account_hold','check_performance_admission_source','guard_performance_admission','guard_performance_control','guard_performance_money','close_performance_admission','require_performance_terminal_read','guard_performance_terminal','close_performance_terminal','guard_performance_cancellation','close_performance_cancellation')LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);
 END LOOP;
END $d1_financial_functions_acl$;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
-- Acceptance pins the immutable quote row with FOR UPDATE. The existing0035
-- trigger still rejects every UPDATE; this grant admits row-locking only.
GRANT UPDATE ON dreamecho_commerce.performance_retail_quotes TO dreamecho_core;
CREATE POLICY performance_acceptance_quote_lock ON dreamecho_commerce.performance_retail_quotes FOR UPDATE TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_commerce.require_performance_worker_read(t text,p text,r text,a jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR a->>'tenantId'IS DISTINCT FROM t OR a->>'principalId'IS DISTINCT FROM p OR a->>'region'IS DISTINCT FROM r OR nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL OR a->>'assignedServiceLogin'IS DISTINCT FROM session_user::text THEN RAISE EXCEPTION 'Actual worker read owner and service required' USING ERRCODE='42501';END IF;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=a->>'operationId';
 IF NOT FOUND OR c.assigned_service_login::text IS DISTINCT FROM session_user::text OR c.worker_id IS DISTINCT FROM a->>'workerId'OR c.assignment_id IS DISTINCT FROM a->>'assignmentId'OR c.writer_id IS DISTINCT FROM a->>'writerId'OR c.writer_evidence_hash IS DISTINCT FROM a->>'writerEvidenceHash'OR c.authority_generation IS DISTINCT FROM(a->>'authorityGeneration')::bigint OR((a->>'controlVersion')::bigint BETWEEN 1 AND c.control_version)IS NOT TRUE OR((a->>'fence')::bigint BETWEEN 1 AND c.fence)IS NOT TRUE THEN RAISE EXCEPTION 'Actual recorded worker/assignment/fence read proof required' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.performance.worker_read_witness',a::text,true);
END $$;
CREATE FUNCTION dreamecho_commerce.performance_worker_quote_read(t text,p text,r text,qid text)
RETURNS boolean LANGUAGE plpgsql STABLE SET search_path=pg_catalog AS $$
DECLARE a jsonb:=nullif(current_setting('dreamecho.performance.worker_read_witness',true),'')::jsonb;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR a IS NULL OR a->>'assignedServiceLogin'IS DISTINCT FROM session_user::text THEN RETURN false;END IF;
 RETURN EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id)WHERE ad.tenant_id=t AND ad.principal_id=p AND ad.region=r AND ad.quote_id=qid AND ad.operation_id=a->>'operationId'AND c.assigned_service_login::text=session_user::text AND c.worker_id=a->>'workerId'AND c.assignment_id=a->>'assignmentId'AND c.writer_id=a->>'writerId'AND c.writer_evidence_hash=a->>'writerEvidenceHash'AND c.authority_generation=(a->>'authorityGeneration')::bigint AND(a->>'controlVersion')::bigint BETWEEN 1 AND c.control_version AND(a->>'fence')::bigint BETWEEN 1 AND c.fence);
END $$;
CREATE POLICY performance_admitted_worker_quote_read ON dreamecho_commerce.performance_retail_quote_commands FOR SELECT TO dreamecho_core USING(dreamecho_commerce.performance_worker_quote_read(tenant_id,principal_id,region,quote_id));
REVOKE ALL ON FUNCTION dreamecho_commerce.require_performance_worker_read(text,text,text,jsonb),dreamecho_commerce.performance_worker_quote_read(text,text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_commerce.require_performance_worker_read(text,text,text,jsonb),dreamecho_commerce.performance_worker_quote_read(text,text,text,text)TO dreamecho_core;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE POLICY performance_admitted_worker_quote_body_read ON dreamecho_commerce.performance_retail_quotes FOR SELECT TO dreamecho_core USING(dreamecho_commerce.performance_worker_quote_read(tenant_id,principal_id,region,quote_id));
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_commerce.lock_performance_terminal_prefix(t text,p text,r text,a jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_commerce.require_performance_worker_read(t,p,r,a);
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,p,r)::text,0));
 PERFORM pg_advisory_xact_lock_shared(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.operation.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r)||':'||(a->>'operationId'),0));
 -- Caller rechecks original before exact current mutation authority. No funding
 -- G before Content; no fresh S1/account/user gate in a terminal transaction.
END $$;
REVOKE ALL ON FUNCTION dreamecho_commerce.lock_performance_terminal_prefix(text,text,text,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_commerce.lock_performance_terminal_prefix(text,text,text,jsonb)TO dreamecho_core;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_commerce.require_performance_writer_continuity(t text,p text,r text,g bigint)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_operations.authority_continuity%ROWTYPE;
BEGIN
 SELECT * INTO a FROM dreamecho_operations.authority_continuity WHERE tenant_id=t AND principal_id=p AND region=r ORDER BY generation DESC LIMIT 1 FOR SHARE;
 IF a.generation IS DISTINCT FROM g OR a.ready IS NOT TRUE OR a.old_writer_fenced IS NOT TRUE OR a.proof_expires_at IS NULL OR a.proof_expires_at<=clock_timestamp()THEN RAISE EXCEPTION 'Current original writer continuity required at commit tail' USING ERRCODE='42501';END IF;
END $$;
REVOKE ALL ON FUNCTION dreamecho_commerce.require_performance_writer_continuity(text,text,text,bigint)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_commerce.require_performance_writer_continuity(text,text,text,bigint)TO dreamecho_core;
RESET ROLE;

SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_content.check_generation_result_business(ad jsonb,b jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE capability text:=ad->'binding'->'task'->'selection'->>'capability';max_tags integer;
BEGIN
 IF capability='ugc_text'THEN
  IF dreamecho_commerce.performance_account_closed(b,ARRAY['kind','text'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'text'OR jsonb_typeof(b->'text')IS DISTINCT FROM'string'OR length(b->>'text')<1 THEN RAISE EXCEPTION 'Actual accepted text result shape required' USING ERRCODE='23514';END IF;
 ELSIF capability='ugc_tags'THEN
  max_tags:=(ad->'binding'->'task'->'parameters'->>'maxTags')::integer;
  IF max_tags IS NULL OR max_tags NOT BETWEEN 1 AND 16 OR dreamecho_commerce.performance_account_closed(b,ARRAY['kind','tags'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'tags'OR jsonb_typeof(b->'tags')IS DISTINCT FROM'array'THEN RAISE EXCEPTION 'Actual accepted bounded tags result required' USING ERRCODE='23514';END IF;
  IF jsonb_array_length(b->'tags')NOT BETWEEN 0 AND max_tags OR EXISTS(SELECT 1 FROM jsonb_array_elements(b->'tags')v WHERE jsonb_typeof(v)IS DISTINCT FROM'string'OR length(v#>>'{}')NOT BETWEEN 1 AND 40)OR(SELECT count(*)FROM jsonb_array_elements(b->'tags'))<>(SELECT count(DISTINCT value)FROM jsonb_array_elements(b->'tags'))THEN RAISE EXCEPTION 'Result tags cannot exceed frozen maxTags or global bounds' USING ERRCODE='23514';END IF;
 ELSE RAISE EXCEPTION 'Only accepted AUTHOR text or tags results are installed' USING ERRCODE='23514';END IF;
END $$;
REVOKE ALL ON FUNCTION dreamecho_content.check_generation_result_business(jsonb,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.check_generation_result_business(jsonb,jsonb)TO dreamecho_core;
RESET ROLE;
