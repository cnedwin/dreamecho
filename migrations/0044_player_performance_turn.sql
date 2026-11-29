-- PLAYER World retail funding. Private metadata only; no AUTHOR identities,
-- new wallet, provider permission, retry lane or public switch.
SET ROLE dreamecho_migration_owner;

ALTER TABLE dreamecho_interaction.turn_admissions ADD COLUMN retail_quote_id dreamecho_identity.opaque_id;
ALTER TABLE dreamecho_commerce.reservations ADD COLUMN retail_quote_id dreamecho_identity.opaque_id;
ALTER TABLE dreamecho_commerce.reservations ALTER COLUMN quote_id DROP NOT NULL;
ALTER TABLE dreamecho_commerce.reservations ADD CONSTRAINT reservation_price_lane CHECK((quote_id IS NOT NULL)::integer+(retail_quote_id IS NOT NULL)::integer=1);
DO $replace_paid_admission_check$
DECLARE n text;found_count integer:=0;
BEGIN
 FOR n IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_interaction.turn_admissions'::regclass AND contype='c' AND pg_get_constraintdef(oid) LIKE '%accepted_units%' AND pg_get_constraintdef(oid) LIKE '%quote_id%' LOOP
  found_count:=found_count+1;EXECUTE format('ALTER TABLE dreamecho_interaction.turn_admissions DROP CONSTRAINT %I',n);
 END LOOP;
 IF found_count<>1 THEN RAISE EXCEPTION 'Exactly one old paid-admission check required';END IF;
END $replace_paid_admission_check$;
ALTER TABLE dreamecho_interaction.turn_admissions ADD CONSTRAINT turn_admission_price_lane CHECK((quote_id IS NOT NULL)::integer+(retail_quote_id IS NOT NULL)::integer<=1 AND(accepted_units=0 OR quote_id IS NOT NULL OR retail_quote_id IS NOT NULL));

CREATE TABLE dreamecho_commerce.player_turn_admissions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id~'^de_operation_[0-9a-hjkmnp-tv-z]{26}$'),
 commit_key dreamecho_identity.opaque_id NOT NULL,request_fingerprint dreamecho_identity.digest NOT NULL,
 quote_id dreamecho_identity.opaque_id NOT NULL CHECK(quote_id~'^de_perfquote_[0-9a-hjkmnp-tv-z]{26}$'),
 quote_hash dreamecho_identity.digest NOT NULL,quote_tag text NOT NULL,price_version dreamecho_identity.digest NOT NULL,task_hash dreamecho_identity.digest NOT NULL,
 input_source_id dreamecho_identity.opaque_id NOT NULL,input_hash dreamecho_identity.digest NOT NULL,input_canonical_bytes integer NOT NULL CHECK(input_canonical_bytes BETWEEN 1 AND 262144),
 private_compiler_policy text CHECK(private_compiler_policy IS NULL OR private_compiler_policy IN('dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4')),
 currency text NOT NULL CHECK(currency='CREDIT'),charge_units dreamecho_commerce.credit_units NOT NULL,reservation_id dreamecho_identity.opaque_id,
 route_json text NOT NULL CHECK(octet_length(route_json) BETWEEN 2 AND 65536),route_hash dreamecho_identity.digest NOT NULL,
 allocations_json text NOT NULL CHECK(octet_length(allocations_json) BETWEEN 2 AND 262144),allocation_hash dreamecho_identity.digest NOT NULL,
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL,accepted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(accepted_authorization_version>0),subject_expires_at text NOT NULL,
 authority_generation dreamecho_identity.safe_counter NOT NULL CHECK(authority_generation>0),accepted_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 UNIQUE(tenant_id,principal_id,region,operation_id),UNIQUE(tenant_id,principal_id,region,quote_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,quote_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,quote_id,currency,charge_units),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_interaction.turn_admissions,
 FOREIGN KEY(tenant_id,principal_id,region,quote_id)REFERENCES dreamecho_commerce.performance_retail_quotes(tenant_id,principal_id,region,quote_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,input_source_id)REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 CHECK(route_hash=dreamecho_commerce.performance_account_raw_hash(route_json) AND allocation_hash=dreamecho_commerce.performance_account_raw_hash(allocations_json)),
 CHECK((charge_units=0)=(reservation_id IS NULL))
);
ALTER TABLE dreamecho_interaction.turn_admissions ADD CONSTRAINT turn_admission_exact_retail_quote FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,retail_quote_id)REFERENCES dreamecho_commerce.player_turn_admissions(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,quote_id)DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_commerce.reservations ADD CONSTRAINT reservation_exact_retail_quote FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,retail_quote_id,currency,reserved_units)REFERENCES dreamecho_commerce.player_turn_admissions(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,quote_id,currency,charge_units)DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE dreamecho_commerce.player_turn_quota_allocations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 logical_quota_key text NOT NULL CHECK(logical_quota_key~'^[a-z][a-z0-9_]{0,63}$'),calendar_kind text NOT NULL CHECK(calendar_kind IN('day','month')),window_start date NOT NULL,window_end date NOT NULL,
 hard_quantity integer NOT NULL CHECK(hard_quantity=1),free_quantity integer NOT NULL CHECK(free_quantity IN(0,1)),allocation_state text NOT NULL CHECK(allocation_state IN('RESERVED','USED','RELEASED')),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,logical_quota_key,calendar_kind,window_start),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_commerce.player_turn_admissions DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start)REFERENCES dreamecho_commerce.performance_quota_buckets,
 CHECK(CASE calendar_kind WHEN'day'THEN window_end=window_start+1 ELSE extract(day FROM window_start)=1 AND window_end=(window_start+interval'1 month')::date END)
);
CREATE TABLE dreamecho_commerce.player_turn_quota_mutations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 logical_quota_key text NOT NULL,calendar_kind text NOT NULL,window_start date NOT NULL,counter_revision dreamecho_identity.safe_counter NOT NULL CHECK(counter_revision>0),transition_kind text NOT NULL CHECK(transition_kind IN('reserve','use','release')),
 previous_json text NOT NULL CHECK(octet_length(previous_json)<=1024),next_json text NOT NULL CHECK(octet_length(next_json)<=1024),delta_hash dreamecho_identity.digest NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,counter_revision),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,logical_quota_key,calendar_kind,window_start,transition_kind),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,logical_quota_key,calendar_kind,window_start)REFERENCES dreamecho_commerce.player_turn_quota_allocations DEFERRABLE INITIALLY DEFERRED
);
-- An audit of the actual World receipt insertion, never another business state.
CREATE TABLE dreamecho_commerce.player_turn_terminal_proofs (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 terminal_kind text NOT NULL CHECK(terminal_kind IN('COMMITTED','ABORTED')),receipt_id dreamecho_identity.opaque_id NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_commerce.player_turn_admissions
);

CREATE FUNCTION dreamecho_commerce.check_player_turn_source(ad dreamecho_commerce.player_turn_admissions)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;a dreamecho_interaction.turn_admissions%ROWTYPE;t dreamecho_interaction.turns%ROWTYPE;
 policy jsonb;offer jsonb;route jsonb;model jsonb;frozen jsonb:=ad.route_json::jsonb;task jsonb;input jsonb;request_body jsonb;input_raw text;body text;er bigint;pr bigint;tag text;h text;modes text[];now_ns numeric:=extract(epoch FROM clock_timestamp())*1000000000;
BEGIN
 PERFORM dreamecho_commerce.check_performance_quote_context('PLAYER','quote_create','world_turn',ad.instance_id,ad.branch_id);
 PERFORM dreamecho_commerce.require_performance_quote_actor(ad.tenant_id,ad.principal_id,ad.region,'PLAYER',ad.accepted_session_epoch,ad.accepted_authorization_version);
 IF dreamecho_commerce.performance_account_timestamp_ns(ad.subject_expires_at)<=now_ns THEN RAISE EXCEPTION 'Actual PLAYER subject expired' USING ERRCODE='42501';END IF;
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND quote_id=ad.quote_id;
 IF NOT FOUND OR q.required_role IS DISTINCT FROM 'PLAYER' OR q.purpose_kind IS DISTINCT FROM 'world_turn' OR q.instance_id IS DISTINCT FROM ad.instance_id OR q.branch_id IS DISTINCT FROM ad.branch_id
 OR q.expires_at_ns<=now_ns OR q.terms_hash IS DISTINCT FROM ad.quote_hash OR q.etag IS DISTINCT FROM ad.quote_tag THEN RAISE EXCEPTION 'Exact current PLAYER World quote required' USING ERRCODE='23514';END IF;
 task:=q.terms_json::jsonb->'task';
 IF task->'selection'->>'capability' IS DISTINCT FROM 'chat_text' OR task->'purpose'->>'kind' IS DISTINCT FROM 'world_turn' OR task->'purpose'->>'branchId' IS DISTINCT FROM ad.branch_id
 OR task->'parameters'->>'kind' IS DISTINCT FROM 'text' OR q.terms_json::jsonb->'price'->>'priceVersion' IS DISTINCT FROM ad.price_version
 OR dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(task)) IS DISTINCT FROM ad.task_hash
 OR (q.terms_json::jsonb->'price'->>'chargeUnits')::numeric IS DISTINCT FROM ad.charge_units THEN RAISE EXCEPTION 'Exact reviewed task and retail amount required' USING ERRCODE='23514';END IF;
 SELECT * INTO a FROM dreamecho_interaction.turn_admissions WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
 SELECT * INTO t FROM dreamecho_interaction.turns WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
 IF a.operation_id IS DISTINCT FROM ad.operation_id OR a.quote_id IS NOT NULL OR a.retail_quote_id IS DISTINCT FROM ad.quote_id OR a.accepted_units IS DISTINCT FROM ad.charge_units
 OR a.input_source_id IS DISTINCT FROM ad.input_source_id OR a.expected_revision IS DISTINCT FROM(task->'purpose'->>'expectedWorldRevision')::bigint
 OR a.locale IS DISTINCT FROM task->'purpose'->>'locale' OR t.commit_key IS DISTINCT FROM ad.commit_key OR t.input_fingerprint IS DISTINCT FROM ad.request_fingerprint THEN RAISE EXCEPTION 'Actual World turn original and accepted task required' USING ERRCODE='23514';END IF;
 SELECT b.body INTO body FROM dreamecho_memory.sources s JOIN dreamecho_memory.source_bodies b ON b.tenant_id=s.tenant_id AND b.principal_id=s.principal_id AND b.region=s.region AND b.instance_id=s.instance_id AND b.branch_id=s.branch_id AND b.source_id=s.source_id AND b.source_revision=s.revision
 WHERE s.tenant_id=ad.tenant_id AND s.principal_id=ad.principal_id AND s.region=ad.region AND s.instance_id=ad.instance_id AND s.branch_id=ad.branch_id AND s.source_id=ad.input_source_id AND s.source_kind='message' AND s.lifecycle='ACTIVE' AND s.content_hash=dreamecho_commerce.performance_account_raw_hash(b.body);
 IF body IS NULL THEN RAISE EXCEPTION 'Actual governed World input body required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(body,262144);
 input:=jsonb_build_object('schemaVersion','1','intent',body::jsonb,'locale',a.locale);
 IF ad.private_compiler_policy IS NOT NULL THEN input:=input||jsonb_build_object('privatePlaytestCompilerPolicy',ad.private_compiler_policy);END IF;
 input_raw:=dreamecho_operations.routing_jcs_value(input);
 IF dreamecho_commerce.performance_account_raw_hash(input_raw) IS DISTINCT FROM ad.input_hash OR octet_length(input_raw) IS DISTINCT FROM ad.input_canonical_bytes
 OR task->>'inputHash' IS DISTINCT FROM ad.input_hash OR(task->>'inputCanonicalBytes')::integer IS DISTINCT FROM ad.input_canonical_bytes THEN RAISE EXCEPTION 'Whole actual typed PLAYER input binding required' USING ERRCODE='23514';END IF;
 request_body:=jsonb_build_object('clientMessageId',t.client_message_id,'expectedWorldRevision',a.expected_revision,'priceAcceptance',jsonb_build_object('kind','performance_quote','quoteId',ad.quote_id,'quoteTag',ad.quote_tag,'priceVersion',ad.price_version,'taskHash',ad.task_hash),'intent',body::jsonb,'locale',a.locale);
 IF ad.private_compiler_policy IS NOT NULL THEN request_body:=request_body||jsonb_build_object('privatePlaytestCompilerPolicy',ad.private_compiler_policy);END IF;
 IF dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('fingerprintVersion','1','operationType','turn.create','targetId',ad.branch_id,'body',request_body)))IS DISTINCT FROM ad.request_fingerprint THEN RAISE EXCEPTION 'Captured whole PLAYER request fingerprint required' USING ERRCODE='23514';END IF;
 SELECT b.definition_json::jsonb INTO policy FROM dreamecho_operations.performance_policy_heads h JOIN dreamecho_operations.performance_policy_revisions v USING(tenant_id,region,policy_id,revision,operation_id)JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash)
 WHERE h.tenant_id=ad.tenant_id AND h.region=ad.region AND v.policy_id=q.source_policy_id AND v.revision=q.source_policy_revision AND v.content_hash=q.source_policy_hash;
 IF policy IS NULL THEN RAISE EXCEPTION 'Current exact private routing policy required' USING ERRCODE='23514';END IF;
 SELECT entitlement_revision,preference_revision INTO er,pr FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region;
 IF coalesce(er,0)IS DISTINCT FROM q.entitlement_revision OR coalesce(pr,0)IS DISTINCT FROM q.preference_revision THEN RAISE EXCEPTION 'Current account revisions must match reviewed quote' USING ERRCODE='23514';END IF;
 IF coalesce(pr,0)=0 THEN h:=dreamecho_commerce.performance_account_raw_hash('{"offerSelections":[],"schemaVersion":"1","selectedModeKey":null}');tag:=dreamecho_commerce.performance_preference_etag(ad.principal_id,dreamecho_commerce.performance_owner_scope_hash(ad.tenant_id,ad.principal_id,ad.region),0,h);
 ELSE SELECT etag INTO tag FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND revision=pr;END IF;
 IF tag IS DISTINCT FROM q.preference_tag THEN RAISE EXCEPTION 'Current preference CAS required' USING ERRCODE='23514';END IF;
 SELECT value INTO offer FROM jsonb_array_elements(policy->'offers')WHERE value->>'key'=task->'selection'->>'offerKey' AND value->>'capability'='chat_text' AND value->'enabled'='true'::jsonb AND value->'userSelectable'='true'::jsonb;
 IF offer IS NULL OR offer->>'fixedDiamondUnits' IS DISTINCT FROM q.terms_json::jsonb->'price'->>'retailBaseUnits' THEN RAISE EXCEPTION 'Current actual enabled fixed-price offer required' USING ERRCODE='23514';END IF;
 modes:=dreamecho_commerce.performance_account_active_modes(ad.tenant_id,ad.principal_id,ad.region,q.allow_development_fixture_benefits);
 SELECT coalesce(array_agg(m->>'key'),ARRAY[]::text[])INTO modes FROM jsonb_array_elements(policy->'modes')m WHERE m->'enabled'='true'::jsonb AND m->>'key'=ANY(modes);
 IF EXISTS(SELECT 1 FROM jsonb_array_elements_text(q.terms_json::jsonb->'entitlement'->'requiredModeKeys')x WHERE NOT(x=ANY(modes)))
 OR(task->'selection'->>'modeKey')IS NULL OR NOT((task->'selection'->>'modeKey')=ANY(modes))
 OR(jsonb_array_length(offer->'requiredModeKeys')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(offer->'requiredModeKeys')x WHERE x=ANY(modes)))THEN RAISE EXCEPTION 'Current independent mode entitlement required' USING ERRCODE='23514';END IF;
 SELECT value INTO route FROM jsonb_array_elements(policy->'routes')WHERE value->>'key'=offer->>'routeKey' AND value->>'capability'='chat_text';
 SELECT value INTO model FROM jsonb_array_elements(policy->'models')WHERE value->>'key'=route->>'primaryModelKey' AND value->>'capability'='chat_text' AND value->'enabled'='true'::jsonb;
 IF route IS NULL OR model IS NULL OR (task->'parameters'->>'maxOutputTokens')::integer NOT BETWEEN 1 AND(model->>'maxOutputTokens')::integer
 OR frozen IS DISTINCT FROM jsonb_build_object('schemaVersion','1','sourcePolicy',jsonb_build_object('policyId',q.source_policy_id,'revision',q.source_policy_revision,'contentHash',q.source_policy_hash),'selection',task->'selection','route',route,'model',model,'effectiveMaxOutputTokens',task->'parameters'->'maxOutputTokens')THEN RAISE EXCEPTION 'Exact accepted logical route and effective output bound required' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.authority_continuity w WHERE w.tenant_id=ad.tenant_id AND w.principal_id=ad.principal_id AND w.region=ad.region AND w.generation=ad.authority_generation AND w.ready AND w.old_writer_fenced AND w.proof_expires_at>clock_timestamp()
 AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.authority_continuity n WHERE n.tenant_id=w.tenant_id AND n.principal_id=w.principal_id AND n.region=w.region AND n.generation>w.generation))THEN RAISE EXCEPTION 'Actual current World writer authority required' USING ERRCODE='42501';END IF;
END $$;

CREATE FUNCTION dreamecho_commerce.guard_player_turn_admission()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;alloc jsonb;basis jsonb;charge text;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Accepted World retail metadata immutable' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_commerce.lock_performance_quote_source(NEW.tenant_id,NEW.principal_id,NEW.region,'PLAYER',NEW.accepted_session_epoch,NEW.accepted_authorization_version,'quote_create','world_turn',NEW.instance_id,NEW.branch_id);
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.funding.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(NEW.tenant_id,NEW.principal_id,NEW.region),0));
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND quote_id=NEW.quote_id FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Actual PLAYER retail quote missing' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_commerce.performance_quote_source_rows(NEW.tenant_id,NEW.principal_id,NEW.region,'PLAYER',NEW.instance_id,NEW.branch_id,q.terms_json::jsonb->'task');
 PERFORM dreamecho_operations.routing_canonical_json(NEW.route_json,65536);
 PERFORM dreamecho_commerce.check_player_turn_source(NEW);
 charge:=q.terms_json::jsonb->'price'->>'chargeKind';basis:=q.private_json::jsonb->'plan'->'freeBasis';
 SELECT coalesce(jsonb_agg(jsonb_build_object('window',value,'hardQuantity',1,'freeQuantity',CASE WHEN charge='free_allowance' AND value->>'logicalKey'=basis->'rule'->>'key' THEN 1 ELSE 0 END)ORDER BY value->>'logicalKey',value->>'kind'),'[]'::jsonb)INTO alloc FROM jsonb_array_elements(q.private_json::jsonb->'plan'->'windows');
 IF jsonb_array_length(alloc)>512 THEN RAISE EXCEPTION 'Complete World quota budget exceeded' USING ERRCODE='54000';END IF;
 NEW.allocations_json:=dreamecho_operations.routing_jcs_value(alloc);NEW.allocation_hash:=dreamecho_commerce.performance_account_raw_hash(NEW.allocations_json);
 NEW.creation_xid:=pg_current_xact_id();NEW.accepted_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER player_turn_admission_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.player_turn_admissions FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_player_turn_admission();

CREATE FUNCTION dreamecho_commerce.guard_player_turn_allocation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.player_turn_admissions%ROWTYPE;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'World quota original immutable' USING ERRCODE='23514';END IF;
 SELECT * INTO ad FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'Actual World retail admission required' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN
  IF ad.creation_xid<>pg_current_xact_id()OR NEW.allocation_state<>'RESERVED' THEN RAISE EXCEPTION 'Fresh World allocation requires same transaction admission' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(ad.allocations_json::jsonb)x WHERE x->'window'->>'logicalKey'=NEW.logical_quota_key AND x->'window'->>'kind'=NEW.calendar_kind AND(x->'window'->>'startsAt')::timestamptz=NEW.window_start::timestamp AT TIME ZONE'UTC' AND(x->'window'->>'endsAt')::timestamptz=NEW.window_end::timestamp AT TIME ZONE'UTC' AND(x->>'hardQuantity')::integer=NEW.hard_quantity AND(x->>'freeQuantity')::integer=NEW.free_quantity)THEN RAISE EXCEPTION 'Allocation must exactly match the complete reviewed plan' USING ERRCODE='23514';END IF;
  NEW.creation_xid:=pg_current_xact_id();
  INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end,hard_used,hard_reserved,free_used,free_reserved)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.logical_quota_key,NEW.calendar_kind,NEW.window_start,NEW.window_end,0,0,0,0)ON CONFLICT DO NOTHING;
 ELSE
  IF(to_jsonb(NEW)-'allocation_state')IS DISTINCT FROM(to_jsonb(OLD)-'allocation_state')OR OLD.allocation_state<>'RESERVED'OR NEW.allocation_state NOT IN('USED','RELEASED')THEN RAISE EXCEPTION 'One immutable World quota terminal transition required' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.player_turn_terminal_proofs p WHERE p.tenant_id=NEW.tenant_id AND p.principal_id=NEW.principal_id AND p.region=NEW.region AND p.instance_id=NEW.instance_id AND p.branch_id=NEW.branch_id AND p.turn_id=NEW.turn_id AND p.run_id=NEW.run_id AND p.creation_xid=pg_current_xact_id()AND p.terminal_kind=CASE NEW.allocation_state WHEN'USED'THEN'COMMITTED'ELSE'ABORTED'END)THEN RAISE EXCEPTION 'Actual same transaction World receipt required' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_turn_allocation_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.player_turn_quota_allocations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_player_turn_allocation();
CREATE TRIGGER player_turn_quota_mutation_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.player_turn_quota_mutations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_quota_mutation();
CREATE FUNCTION dreamecho_commerce.sync_player_turn_allocation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE b dreamecho_commerce.performance_quota_buckets%ROWTYPE;hu bigint;hr bigint;fu bigint;fr bigint;prev text;nxt text;kind text;
BEGIN
 SELECT * INTO b FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND logical_quota_key=NEW.logical_quota_key AND calendar_kind=NEW.calendar_kind AND window_start=NEW.window_start FOR UPDATE;
 hu:=b.hard_used;hr:=b.hard_reserved;fu:=b.free_used;fr:=b.free_reserved;
 IF TG_OP='INSERT' THEN kind:='reserve';hr:=hr+NEW.hard_quantity;fr:=fr+NEW.free_quantity;
 ELSE hr:=hr-NEW.hard_quantity;fr:=fr-NEW.free_quantity;IF NEW.allocation_state='USED'THEN kind:='use';hu:=hu+NEW.hard_quantity;fu:=fu+NEW.free_quantity;ELSE kind:='release';END IF;END IF;
 prev:=format('{"freeReserved":%s,"freeUsed":%s,"hardReserved":%s,"hardUsed":%s}',b.free_reserved,b.free_used,b.hard_reserved,b.hard_used);
 nxt:=format('{"freeReserved":%s,"freeUsed":%s,"hardReserved":%s,"hardUsed":%s}',fr,fu,hr,hu);
 INSERT INTO dreamecho_commerce.player_turn_quota_mutations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,logical_quota_key,calendar_kind,window_start,counter_revision,transition_kind,previous_json,next_json,delta_hash)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.logical_quota_key,NEW.calendar_kind,NEW.window_start,b.counter_revision+1,kind,prev,nxt,dreamecho_commerce.performance_account_raw_hash('['||prev||','||nxt||']'));
 UPDATE dreamecho_commerce.performance_quota_buckets SET hard_used=hu,hard_reserved=hr,free_used=fu,free_reserved=fr,counter_revision=b.counter_revision+1 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND logical_quota_key=NEW.logical_quota_key AND calendar_kind=NEW.calendar_kind AND window_start=NEW.window_start;
 RETURN NEW;
END $$;
CREATE TRIGGER player_turn_allocation_counter AFTER INSERT OR UPDATE ON dreamecho_commerce.player_turn_quota_allocations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.sync_player_turn_allocation();

-- Call under the existing World authority/branch/turn prefix, before any wallet
-- lock. Reuses the exact common owner funding lock and complete sorted windows.
CREATE FUNCTION dreamecho_commerce.lock_player_turn_funding(t text,p text,r text,i text,b text,u text,v text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q text;slot record;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RAISE EXCEPTION 'Actual World funding owner required' USING ERRCODE='42501';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.funding.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 SELECT quote_id INTO q FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND turn_id=u AND run_id=v;
 IF q IS NULL THEN RAISE EXCEPTION 'Actual World retail original required' USING ERRCODE='23514';END IF;
 PERFORM 1 FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=t AND principal_id=p AND region=r AND quote_id=q FOR UPDATE;
 FOR slot IN SELECT logical_quota_key,calendar_kind,window_start FROM dreamecho_commerce.player_turn_quota_allocations WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND turn_id=u AND run_id=v ORDER BY logical_quota_key,calendar_kind,window_start LOOP
  PERFORM 1 FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=t AND principal_id=p AND region=r AND logical_quota_key=slot.logical_quota_key AND calendar_kind=slot.calendar_kind AND window_start=slot.window_start FOR UPDATE;
 END LOOP;
END $$;

CREATE FUNCTION dreamecho_commerce.guard_player_turn_terminal_proof()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT'OR pg_trigger_depth()<2 THEN RAISE EXCEPTION 'Only the actual World receipt trigger creates its quota proof' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER player_turn_terminal_proof_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.player_turn_terminal_proofs FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_player_turn_terminal_proof();
CREATE FUNCTION dreamecho_commerce.close_player_turn_from_world_receipt()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE kind text;receipt text;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id)THEN RETURN NEW;END IF;
 IF TG_TABLE_NAME='commit_receipts'THEN kind:='COMMITTED';receipt:=NEW.receipt_id;ELSE kind:='ABORTED';receipt:=NEW.abort_decision_id;END IF;
 INSERT INTO dreamecho_commerce.player_turn_terminal_proofs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,terminal_kind,receipt_id)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,kind,receipt);
 UPDATE dreamecho_commerce.player_turn_quota_allocations SET allocation_state=CASE kind WHEN'COMMITTED'THEN'USED'ELSE'RELEASED'END WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id;
 RETURN NEW;
END $$;
CREATE TRIGGER player_turn_commit_quota AFTER INSERT ON dreamecho_interaction.commit_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_player_turn_from_world_receipt();
CREATE TRIGGER player_turn_abort_quota AFTER INSERT ON dreamecho_interaction.abort_decision_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_player_turn_from_world_receipt();

CREATE FUNCTION dreamecho_commerce.close_player_turn_funding()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.player_turn_admissions%ROWTYPE;money dreamecho_commerce.reservations%ROWTYPE;proof dreamecho_commerce.player_turn_terminal_proofs%ROWTYPE;q dreamecho_commerce.performance_retail_quotes%ROWTYPE;
 outcome text;actual jsonb;states text[];v jsonb;rule jsonb;basis jsonb;charge text;used bigint;free_total bigint;lim bigint;free_lim bigint;key text;kind text;now_at timestamptz:=clock_timestamp();count_keys integer;receipt text;amount numeric;
BEGIN
 SELECT * INTO ad FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id;
 IF NOT FOUND THEN
  IF TG_TABLE_NAME='reservations'THEN IF NEW.retail_quote_id IS NULL THEN RETURN NEW;END IF;END IF;
  RAISE EXCEPTION 'Complete actual World retail original required' USING ERRCODE='23514';
 END IF;
 SELECT business_outcome INTO outcome FROM dreamecho_interaction.turn_controls WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
 SELECT * INTO money FROM dreamecho_commerce.reservations WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
 IF ad.charge_units>0 THEN
  IF money.reservation_id IS DISTINCT FROM ad.reservation_id OR money.quote_id IS NOT NULL OR money.retail_quote_id IS DISTINCT FROM ad.quote_id OR money.currency IS DISTINCT FROM ad.currency OR money.reserved_units IS DISTINCT FROM ad.charge_units
  OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.account_holds h WHERE h.tenant_id=ad.tenant_id AND h.principal_id=ad.principal_id AND h.region=ad.region AND h.reservation_id=ad.reservation_id AND h.account_id=money.account_id AND h.currency=money.currency AND h.held_units=money.held_units)THEN RAISE EXCEPTION 'Exactly one existing-wallet reservation and hold required' USING ERRCODE='23514';END IF;
 ELSIF money.reservation_id IS NOT NULL THEN RAISE EXCEPTION 'Retail zero/free has no synthetic wallet hold' USING ERRCODE='23514';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('window',jsonb_build_object('logicalKey',logical_quota_key,'kind',calendar_kind,'startsAt',to_char(window_start,'YYYY-MM-DD')||'T00:00:00Z','endsAt',to_char(window_end,'YYYY-MM-DD')||'T00:00:00Z'),'hardQuantity',hard_quantity,'freeQuantity',free_quantity)ORDER BY logical_quota_key,calendar_kind),'[]'::jsonb),array_agg(DISTINCT allocation_state),count(DISTINCT logical_quota_key)INTO actual,states,count_keys FROM dreamecho_commerce.player_turn_quota_allocations WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
 IF actual IS DISTINCT FROM ad.allocations_json::jsonb OR count_keys>256 OR jsonb_array_length(actual)>512 THEN RAISE EXCEPTION 'Complete exact World quota allocation required' USING ERRCODE='23514';END IF;
 SELECT * INTO proof FROM dreamecho_commerce.player_turn_terminal_proofs WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
 IF outcome='OPEN'THEN
  IF proof.receipt_id IS NOT NULL OR(states IS NOT NULL AND states<>ARRAY['RESERVED'])OR(ad.charge_units>0 AND(money.held_units<>ad.charge_units OR money.captured_units<>0 OR money.released_units<>0))THEN RAISE EXCEPTION 'Open World funding cannot imply a terminal or release' USING ERRCODE='23514';END IF;
 ELSIF outcome='COMMITTED'THEN
  SELECT receipt_id INTO receipt FROM dreamecho_interaction.commit_receipts WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
  SELECT captured_units INTO amount FROM dreamecho_commerce.user_settlements WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
  IF receipt IS NULL OR proof.receipt_id IS DISTINCT FROM receipt OR proof.terminal_kind IS DISTINCT FROM'COMMITTED'OR amount IS DISTINCT FROM ad.charge_units OR(states IS NOT NULL AND states<>ARRAY['USED'])OR(ad.charge_units>0 AND(money.held_units<>0 OR money.captured_units<>ad.charge_units OR money.released_units<>0))THEN RAISE EXCEPTION 'Actual World commit and one capture/quota-use close together' USING ERRCODE='23514';END IF;
 ELSIF outcome='ABORTED'THEN
  SELECT abort_decision_id INTO receipt FROM dreamecho_interaction.abort_decision_receipts WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND instance_id=ad.instance_id AND branch_id=ad.branch_id AND turn_id=ad.turn_id AND run_id=ad.run_id;
  IF receipt IS NULL OR proof.receipt_id IS DISTINCT FROM receipt OR proof.terminal_kind IS DISTINCT FROM'ABORTED'OR(states IS NOT NULL AND states<>ARRAY['RELEASED'])OR(ad.charge_units>0 AND(money.held_units<>0 OR money.captured_units<>0 OR money.released_units<>ad.charge_units))THEN RAISE EXCEPTION 'Actual known-negative World receipt and complete refund/quota-release close together' USING ERRCODE='23514';END IF;
 ELSE RAISE EXCEPTION 'Actual World control state required' USING ERRCODE='23514';END IF;
 IF ad.creation_xid=pg_current_xact_id()THEN
  IF outcome<>'OPEN'THEN RAISE EXCEPTION 'Fresh World retail admission starts open' USING ERRCODE='23514';END IF;
  PERFORM dreamecho_commerce.check_player_turn_source(ad);
  SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND quote_id=ad.quote_id;
  charge:=q.terms_json::jsonb->'price'->>'chargeKind';basis:=q.private_json::jsonb->'plan'->'freeBasis';
  FOR v IN SELECT value FROM jsonb_array_elements(actual)LOOP
   key:=v->'window'->>'logicalKey';kind:=v->'window'->>'kind';
   IF(v->'window'->>'startsAt')::timestamptz IS DISTINCT FROM date_trunc(CASE kind WHEN'day'THEN'day'ELSE'month'END,now_at AT TIME ZONE'UTC')AT TIME ZONE'UTC'THEN RAISE EXCEPTION 'Fresh World allocation uses current UTC windows' USING ERRCODE='23514';END IF;
   SELECT hard_used+hard_reserved,free_used+free_reserved INTO used,free_total FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND logical_quota_key=key AND calendar_kind=kind AND window_start=(v->'window'->>'startsAt')::date;
   IF used IS NULL THEN RAISE EXCEPTION 'Actual reserved World quota counter required' USING ERRCODE='23514';END IF;
   FOR rule IN SELECT value FROM jsonb_array_elements(q.private_json::jsonb->'plan'->'rules')WHERE value->>'key'=key LOOP
    lim:=(rule->>CASE kind WHEN'day'THEN'dailyHardLimit'ELSE'monthlyHardLimit'END)::bigint;
    IF lim IS NOT NULL AND used>lim THEN RAISE EXCEPTION 'World hard quota cannot be overdrawn' USING ERRCODE='23514';END IF;
   END LOOP;
   IF charge='free_allowance'AND key=basis->'rule'->>'key'THEN free_lim:=(basis->'rule'->>CASE kind WHEN'day'THEN'dailyFreeLimit'ELSE'monthlyFreeLimit'END)::bigint;IF free_lim IS NOT NULL AND free_total>free_lim THEN RAISE EXCEPTION 'Frozen whole free basis cannot be overdrawn' USING ERRCODE='23514';END IF;END IF;
  END LOOP;
  IF charge='diamonds'AND basis<>'null'::jsonb AND NOT EXISTS(
   SELECT 1 FROM dreamecho_commerce.player_turn_quota_allocations w
   JOIN dreamecho_commerce.performance_quota_buckets b ON b.tenant_id=w.tenant_id AND b.principal_id=w.principal_id AND b.region=w.region AND b.logical_quota_key=w.logical_quota_key AND b.calendar_kind=w.calendar_kind AND b.window_start=w.window_start AND b.window_end=w.window_end
   WHERE w.tenant_id=ad.tenant_id AND w.principal_id=ad.principal_id AND w.region=ad.region AND w.instance_id=ad.instance_id AND w.branch_id=ad.branch_id AND w.turn_id=ad.turn_id AND w.run_id=ad.run_id AND w.allocation_state='RESERVED'AND w.logical_quota_key=basis->'rule'->>'key'
   AND((b.calendar_kind='day'AND basis->'rule'->'dailyFreeLimit'<>'null'::jsonb AND b.free_used+b.free_reserved>=(basis->'rule'->>'dailyFreeLimit')::bigint)OR(b.calendar_kind='month'AND basis->'rule'->'monthlyFreeLimit'<>'null'::jsonb AND b.free_used+b.free_reserved>=(basis->'rule'->>'monthlyFreeLimit')::bigint)))THEN RAISE EXCEPTION 'Paid World quote gained free capacity: new review required' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER player_turn_admission_closed AFTER INSERT ON dreamecho_commerce.player_turn_admissions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_player_turn_funding();
CREATE CONSTRAINT TRIGGER player_turn_allocation_closed AFTER INSERT OR UPDATE ON dreamecho_commerce.player_turn_quota_allocations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_player_turn_funding();
CREATE CONSTRAINT TRIGGER player_turn_proof_closed AFTER INSERT ON dreamecho_commerce.player_turn_terminal_proofs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_player_turn_funding();
CREATE CONSTRAINT TRIGGER player_turn_reservation_closed AFTER INSERT OR UPDATE ON dreamecho_commerce.reservations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_player_turn_funding();

DO $acl$
DECLARE n text;f record;
BEGIN
 FOREACH n IN ARRAY ARRAY['player_turn_admissions','player_turn_quota_allocations','player_turn_quota_mutations','player_turn_terminal_proofs']LOOP
  EXECUTE format('ALTER TABLE dreamecho_commerce.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_commerce.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY world_owner ON dreamecho_commerce.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_commerce.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
 END LOOP;
 GRANT SELECT,INSERT ON dreamecho_commerce.player_turn_admissions,dreamecho_commerce.player_turn_quota_mutations,dreamecho_commerce.player_turn_terminal_proofs TO dreamecho_core;
 GRANT SELECT,INSERT,UPDATE ON dreamecho_commerce.player_turn_quota_allocations TO dreamecho_core;
 FOR f IN SELECT p.oid::regprocedure AS signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_commerce'AND p.proname IN('check_player_turn_source','guard_player_turn_admission','guard_player_turn_allocation','sync_player_turn_allocation','lock_player_turn_funding','guard_player_turn_terminal_proof','close_player_turn_from_world_receipt','close_player_turn_funding')LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);
 END LOOP;
END $acl$;
RESET ROLE;
