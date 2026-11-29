-- Private persona drafts use separate observer-bound Memory sources. Public
-- candidate, presentation, dispatch and financial formats remain independent.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_memory.private_persona_stages (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 commit_key dreamecho_identity.opaque_id NOT NULL,
 public_candidate_source_id dreamecho_identity.opaque_id NOT NULL,
 fence dreamecho_identity.safe_counter NOT NULL CHECK(fence>0),
 authority_generation dreamecho_identity.safe_counter NOT NULL CHECK(authority_generation>0),
 plan_revision dreamecho_identity.safe_counter NOT NULL CHECK(plan_revision=1),
 observer_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 context_id dreamecho_identity.opaque_id NOT NULL,context_hash dreamecho_identity.digest NOT NULL,
 body_hash dreamecho_identity.digest NOT NULL,
 state text NOT NULL CHECK(state IN('STAGED','COMMITTED')),
 -- Original frozen actor ordinal gives a global three-slot cap even when RLS
 -- only exposes one actor's metadata. No count under narrowed RLS is trusted.
 actor_slot smallint NOT NULL CHECK(actor_slot BETWEEN 1 AND 3),
 created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,observer_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,actor_slot),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id)
 REFERENCES dreamecho_memory.source_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key)
 REFERENCES dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key)
);
ALTER TABLE dreamecho_memory.private_persona_stages ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.private_persona_stages FORCE ROW LEVEL SECURITY;
CREATE POLICY private_persona_scope ON dreamecho_memory.private_persona_stages TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)
 AND dreamecho_operations.object_matches(instance_id,branch_id)
 AND (coalesce(current_setting('dreamecho.observer_id',true),'')='' OR dreamecho_operations.observer_matches(observer_id)))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)
 AND dreamecho_operations.object_matches(instance_id,branch_id)
 AND dreamecho_operations.observer_matches(observer_id));
REVOKE ALL ON dreamecho_memory.private_persona_stages FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT,UPDATE ON dreamecho_memory.private_persona_stages TO dreamecho_core;

CREATE FUNCTION dreamecho_memory.guard_private_persona_stage() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE raw text; body jsonb; cp jsonb; manifest jsonb; route jsonb; input_key text;
 reserved dreamecho_memory.lineage_plans%ROWTYPE;
 dispatch dreamecho_operations.player_text_dispatch_bindings%ROWTYPE;
 slot_number bigint;
BEGIN
 IF current_role<>'dreamecho_core' OR
 (dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)
 AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id)
 AND dreamecho_operations.observer_matches(NEW.observer_id)) IS NOT TRUE
 THEN RAISE EXCEPTION 'Private persona original observer writer required' USING ERRCODE='42501'; END IF;
 IF TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'state') IS DISTINCT FROM (to_jsonb(OLD)-'state')
   OR OLD.state<>'STAGED' OR NEW.state<>'COMMITTED'
   OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_commitments x
    WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id,x.source_id,x.observer_id)
    =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.source_id,NEW.observer_id))
  THEN RAISE EXCEPTION 'Private persona commitment cannot change original identity' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF NEW.state<>'STAGED' OR NEW.source_id=NEW.public_candidate_source_id
 THEN RAISE EXCEPTION 'Private persona must stage a distinct source' USING ERRCODE='23514'; END IF;
 SELECT * INTO reserved FROM dreamecho_memory.lineage_plans x
 WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id)
 =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id) FOR UPDATE;
 IF reserved.state IS DISTINCT FROM 'ACTIVE' OR
 (reserved.commit_key,reserved.fence,reserved.authority_generation,reserved.plan_revision,reserved.candidate_source_id)
 IS DISTINCT FROM(NEW.commit_key,NEW.fence,NEW.authority_generation,NEW.plan_revision,NEW.public_candidate_source_id)
 OR EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts x
 WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id)
 =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id))
 THEN RAISE EXCEPTION 'Private persona requires original active precommit plan' USING ERRCODE='23514'; END IF;
 SELECT b.body INTO raw FROM dreamecho_memory.source_bodies b JOIN dreamecho_memory.sources s
 USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
 WHERE(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.source_id,b.observer_id,s.observer_id,s.source_kind,s.content_hash,b.source_revision)
 =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.observer_id,NEW.observer_id,'context',NEW.body_hash,1);
 IF raw IS NULL OR dreamecho_commerce.performance_account_raw_hash(raw)<>NEW.body_hash
 THEN RAISE EXCEPTION 'Private persona body must be an actual observer source' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_operations.routing_canonical_json(raw,262144);
 body:=raw::jsonb;cp:=body->'contextPack';manifest:=body->'executionSourceManifest';
 IF(body->>'schemaVersion',cp->>'role',cp->>'projectionKind',cp->>'contextId',cp->>'turnId',cp->>'runId',cp->'readScope'->>'observerCharacterId',cp->'contextReceipt'->>'contextHash',cp->'personaLearning'->>'subjectId',cp->'personaLearning'->>'policyVersion')
 IS DISTINCT FROM('1','actor','public',NEW.context_id,NEW.turn_id,NEW.run_id,NEW.observer_id,NEW.context_hash,NEW.principal_id,'dreamecho.persona_learning.public_evidence_private_output.v1')
 OR cp->'contextReceipt'->>'contextHash' IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(cp||jsonb_build_object('contextReceipt',(cp->'contextReceipt')-'contextHash')))
 OR manifest->>'manifestHash' IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(manifest-'manifestHash'))
 OR manifest->'governanceRevision' IS DISTINCT FROM cp->'governanceRevision'
 OR body->'result'->>'contextHash' IS DISTINCT FROM NEW.context_hash
 OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.context_receipts r
 WHERE(r.tenant_id,r.principal_id,r.region,r.instance_id,r.branch_id,r.turn_id,r.run_id,r.context_id,r.context_hash,r.receipt)
 =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.context_id,NEW.context_hash,cp->'contextReceipt'))
 THEN RAISE EXCEPTION 'Private persona original context closure required' USING ERRCODE='23514'; END IF;
 SELECT b.* INTO dispatch FROM dreamecho_operations.player_text_dispatch_bindings b
 JOIN dreamecho_operations.dispatch_bindings d USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 JOIN dreamecho_operations.dispatch_authorizations a USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 WHERE(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.turn_id,b.run_id,b.actor_character_id,b.expected_fence,b.expected_authority_generation,d.context_hash,a.status)
 =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.observer_id,NEW.fence,NEW.authority_generation,NEW.context_hash,'SUCCEEDED') AND a.consumed_at IS NOT NULL;
 SELECT a.route_json::jsonb,a.input_source_id INTO route,input_key FROM dreamecho_commerce.player_turn_admissions a
 WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)
 =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id);
 IF dispatch.dispatch_id IS NULL OR route->'model'->>'personaLearningPolicy' IS DISTINCT FROM 'dreamecho.persona_learning.public_evidence_private_output.v1'
 OR (route->>'effectiveMaxOutputTokens')::bigint<2048
 THEN RAISE EXCEPTION 'Private persona needs once-sent original frozen model budget' USING ERRCODE='23514'; END IF;
 SELECT ordinal INTO slot_number FROM jsonb_array_elements(dispatch.binding_json::jsonb#>'{budget,body,actors}') WITH ORDINALITY x(value,ordinal)
 WHERE value->>'actorCharacterId'=NEW.observer_id;
 IF slot_number IS NULL OR slot_number NOT BETWEEN 1 AND 3 THEN RAISE EXCEPTION 'Private persona actor outside original plan' USING ERRCODE='23514'; END IF;
 NEW.actor_slot:=slot_number;
 IF jsonb_typeof(manifest->'sources') IS DISTINCT FROM 'array'
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(manifest->'sources') x WHERE NOT reserved.sources @> jsonb_build_array(x))
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(cp->'sourceManifest'->'sources') x WHERE NOT (manifest->'sources') @> jsonb_build_array(x))
 OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(manifest->'sources') x WHERE x->>'sourceId'=input_key)
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(manifest->'sources') x WHERE x->>'sourceId'<>input_key AND NOT (cp->'sourceManifest'->'sources') @> jsonb_build_array(x))
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(manifest->'sources') x WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.dependencies dep
  WHERE(dep.tenant_id,dep.principal_id,dep.region,dep.instance_id,dep.branch_id,dep.parent_source_id,dep.child_source_id)
  =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,x->>'sourceId',NEW.source_id)))
 OR EXISTS(SELECT 1 FROM dreamecho_memory.dependencies dep WHERE(dep.tenant_id,dep.principal_id,dep.region,dep.instance_id,dep.branch_id,dep.child_source_id)
  =(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id)
  AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(manifest->'sources') x WHERE x->>'sourceId'=dep.parent_source_id))
 THEN RAISE EXCEPTION 'Private persona execution and erasure parents must be complete' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER private_persona_stage_guard BEFORE INSERT OR UPDATE ON dreamecho_memory.private_persona_stages
 FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_private_persona_stage();
CREATE TRIGGER private_persona_stage_immutable_delete BEFORE DELETE ON dreamecho_memory.private_persona_stages
 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
RESET ROLE;
