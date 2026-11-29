-- Preserve all reviewed PLAYER pricing and original-input checks; resolve inherited entry kind through exact lineage.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_commerce.check_player_turn_source(ad dreamecho_commerce.player_turn_admissions)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;a dreamecho_interaction.turn_admissions%ROWTYPE;t dreamecho_interaction.turns%ROWTYPE;
 policy jsonb;offer jsonb;route jsonb;model jsonb;frozen jsonb:=ad.route_json::jsonb;task jsonb;input jsonb;request_body jsonb;input_raw text;body text;er bigint;pr bigint;tag text;h text;modes text[];now_ns numeric:=extract(epoch FROM clock_timestamp())*1000000000;
BEGIN
 PERFORM dreamecho_commerce.check_performance_quote_context('PLAYER','quote_create','world_turn',ad.instance_id,ad.branch_id);
 IF coalesce(dreamecho_world.branch_fork_entry_binding(ad.tenant_id,ad.principal_id,ad.region,ad.instance_id,ad.branch_id)->>'Kind'='approved_experiment',false)IS DISTINCT FROM(ad.approved_experiment_policy IS NOT NULL)THEN RAISE EXCEPTION 'Independent actual approved entry acknowledgement required' USING ERRCODE='23514';END IF;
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
 IF ad.approved_experiment_policy IS NOT NULL THEN input:=input||jsonb_build_object('approvedExperimentCompilerPolicy',ad.approved_experiment_policy);END IF;
 input_raw:=dreamecho_operations.routing_jcs_value(input);
 IF dreamecho_commerce.performance_account_raw_hash(input_raw) IS DISTINCT FROM ad.input_hash OR octet_length(input_raw) IS DISTINCT FROM ad.input_canonical_bytes
 OR task->>'inputHash' IS DISTINCT FROM ad.input_hash OR(task->>'inputCanonicalBytes')::integer IS DISTINCT FROM ad.input_canonical_bytes THEN RAISE EXCEPTION 'Whole actual typed PLAYER input binding required' USING ERRCODE='23514';END IF;
 request_body:=jsonb_build_object('clientMessageId',t.client_message_id,'expectedWorldRevision',a.expected_revision,'priceAcceptance',jsonb_build_object('kind','performance_quote','quoteId',ad.quote_id,'quoteTag',ad.quote_tag,'priceVersion',ad.price_version,'taskHash',ad.task_hash),'intent',body::jsonb,'locale',a.locale);
 IF ad.private_compiler_policy IS NOT NULL THEN request_body:=request_body||jsonb_build_object('privatePlaytestCompilerPolicy',ad.private_compiler_policy);END IF;
 IF ad.approved_experiment_policy IS NOT NULL THEN request_body:=request_body||jsonb_build_object('approvedExperimentCompilerPolicy',ad.approved_experiment_policy);END IF;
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
RESET ROLE;
