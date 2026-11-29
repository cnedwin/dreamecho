-- Actor-private planned dispatch and source authority.
-- Installing these objects leaves the runtime configuration disabled.

-- Source: 0071_actor_private_planner.sql; SHA-256 8d71fa059eb8105c89746aecd2c66082072a4400def20aaf382c6711b12a50c0
-- No provider, wallet, World fact or relationship is written by this module.
SET ROLE dreamecho_migration_owner;
GRANT CREATE ON SCHEMA dreamecho_content TO dreamecho_publication_gate;

-- Same Content gate, same release and role consent records: no second consent
-- authority and no grants to Runtime. Boolean only, no private body/identifier.
CREATE FUNCTION dreamecho_content.approved_actor_private_planning_current_v1(t text,p text,r text,i text,b text,a text,h text)
RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)
 AND a=nullif(current_setting('dreamecho.observer_id',true),'')AND EXISTS(
 SELECT 1 FROM dreamecho_content.approved_experiment_access_grants g
 JOIN dreamecho_content.approved_world_releases_v2 w ON(w.tenant_id,w.principal_id,w.region,w.operation_id,w.release_hash)=(g.tenant_id,g.author_principal_id,g.region,g.release_operation_id,g.release_hash)
 JOIN dreamecho_content.approved_experiment_behaviors_v2 role_body ON(role_body.tenant_id,role_body.principal_id,role_body.region,role_body.grant_id,role_body.character_id)=(g.tenant_id,g.principal_id,g.region,g.grant_id,a)
 WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.release_hash)=(t,p,r,i,b,h)
 AND g.compiler_policy='dreamecho.approved_experiment.public_projection.v2'
 AND w.private_configuration='observer_private_read'AND w.private_planning='observer_only'
 AND role_body.behavior_json IS NOT NULL AND role_body.erased_at IS NULL
 AND dreamecho_content.approved_world_release_current_v2(g)
 AND dreamecho_content.approved_experiment_grant_active(t,p,r,i,b,g.grant_id)),false)
$$;
ALTER FUNCTION dreamecho_content.approved_actor_private_planning_current_v1(text,text,text,text,text,text,text) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.approved_actor_private_planning_current_v1(text,text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.approved_actor_private_planning_current_v1(text,text,text,text,text,text,text) TO dreamecho_core;

CREATE TABLE dreamecho_operations.actor_private_stages_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,commit_key text NOT NULL,input_fingerprint dreamecho_identity.digest NOT NULL,
 observer_id dreamecho_identity.opaque_id NOT NULL,stage text NOT NULL CHECK(stage IN('private_planner','public_realizer')),
 plan_hash dreamecho_identity.digest NOT NULL,dispatch_id dreamecho_identity.opaque_id NOT NULL UNIQUE,provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 context_hash dreamecho_identity.digest NOT NULL,manifest_hash dreamecho_identity.digest NOT NULL,request_hash dreamecho_identity.digest,
 options_hash dreamecho_identity.digest,options_json jsonb,selected_option_id dreamecho_identity.opaque_id,
 fence bigint NOT NULL CHECK(fence>0),authority_generation bigint NOT NULL CHECK(authority_generation>0),
 state text NOT NULL DEFAULT 'PREPARED'CHECK(state IN('PREPARED','NOT_SENT','SENT','UNKNOWN','RECEIVED','APPROVED','REJECTED','COMMITTED')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,dispatch_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,observer_id,stage),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_interaction.runs,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,observer_id)REFERENCES dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id));
ALTER TABLE dreamecho_operations.actor_private_stages_v1 ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.actor_private_stages_v1 FORCE ROW LEVEL SECURITY;
CREATE POLICY actor_stage_scope ON dreamecho_operations.actor_private_stages_v1 TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_operations.actor_private_stages_v1 FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT SELECT,INSERT,UPDATE(request_hash,state,options_hash,options_json,selected_option_id)ON dreamecho_operations.actor_private_stages_v1 TO dreamecho_core;

CREATE FUNCTION dreamecho_operations.guard_actor_private_stage_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Original actor stage is immutable' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT'THEN
  IF NEW.state<>'PREPARED'OR NEW.request_hash IS NOT NULL OR NEW.options_hash IS NOT NULL OR NEW.options_json IS NOT NULL OR NEW.selected_option_id IS NOT NULL THEN RAISE EXCEPTION 'Preparation grants no send' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.context_receipts c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id,c.context_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.context_hash))THEN RAISE EXCEPTION 'Real exact actor context receipt required' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_cast_admissions_v1 a JOIN dreamecho_operations.actor_private_cast_quotes_v1 q USING(tenant_id,principal_id,region,quote_id,plan_hash)CROSS JOIN LATERAL jsonb_array_elements(q.plan_json::jsonb->'actors')actor CROSS JOIN LATERAL jsonb_array_elements(actor->'stages')stage WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.plan_hash,a.commit_key,a.request_fingerprint)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.plan_hash,NEW.commit_key,NEW.input_fingerprint)AND actor->>'actorCharacterId'=NEW.observer_id AND(stage->>'stage',stage->>'dispatchId',stage->>'providerCallId')=(NEW.stage,NEW.dispatch_id::text,NEW.provider_call_id::text))THEN RAISE EXCEPTION 'Exact explicitly accepted complete actor cast quote required' USING ERRCODE='23514';END IF;
  RETURN NEW;
 END IF;
 IF(to_jsonb(NEW)-'state'-'request_hash'-'options_hash'-'options_json'-'selected_option_id')IS DISTINCT FROM(to_jsonb(OLD)-'state'-'request_hash'-'options_hash'-'options_json'-'selected_option_id')THEN RAISE EXCEPTION 'Frozen actor stage cannot change' USING ERRCODE='23514';END IF;
 IF(NEW.options_hash,NEW.options_json)IS DISTINCT FROM(OLD.options_hash,OLD.options_json)THEN
  IF OLD.state<>'PREPARED'OR NEW.state<>'PREPARED'OR OLD.request_hash IS NOT NULL OR OLD.options_hash IS NOT NULL OR OLD.options_json IS NOT NULL OR NEW.stage<>'private_planner'OR jsonb_typeof(NEW.options_json)IS DISTINCT FROM'array'OR jsonb_array_length(NEW.options_json)NOT BETWEEN 1 AND 32 OR NEW.options_hash IS DISTINCT FROM dreamecho_content.playtest_digest(NEW.options_json)THEN RAISE EXCEPTION 'Options bind exactly once before request signing' USING ERRCODE='23514';END IF;
  IF EXISTS(SELECT 1 FROM jsonb_array_elements(NEW.options_json)x WHERE NOT(x?&ARRAY['optionId','actionId','targetId','publicInstruction'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(x)k WHERE k<>ALL(ARRAY['optionId','actionId','targetId','publicInstruction']))OR coalesce(x->>'optionId','')!~'^de_option_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(x->>'actionId','')!~'^de_action_[0-9a-hjkmnp-tv-z]{26}$'OR x->>'targetId'IS DISTINCT FROM''OR coalesce(x->>'publicInstruction','')NOT IN('ACKNOWLEDGE','ASK_PUBLIC_QUESTION','DECLINE_POLITELY','EXPRESS_CAUTION','OFFER_PUBLIC_HELP'))OR jsonb_array_length(NEW.options_json)<>(SELECT count(DISTINCT x->>'optionId')FROM jsonb_array_elements(NEW.options_json)x)OR jsonb_array_length(NEW.options_json)<>(SELECT count(DISTINCT x->>'publicInstruction')FROM jsonb_array_elements(NEW.options_json)x)THEN RAISE EXCEPTION 'Closed finite unique option/code set without variable target required' USING ERRCODE='23514';END IF;
 END IF;
 IF NEW.selected_option_id IS DISTINCT FROM OLD.selected_option_id THEN
  IF OLD.state<>'SENT'OR NEW.state<>'SENT'OR OLD.selected_option_id IS NOT NULL OR NEW.selected_option_id IS NULL OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(OLD.options_json)x WHERE x->>'optionId'=NEW.selected_option_id)OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_observations_v1 o WHERE o.dispatch_id=NEW.dispatch_id AND o.status='proposed'AND o.selected_option_id=NEW.selected_option_id)THEN RAISE EXCEPTION 'Only an actual received finite selection may bind once' USING ERRCODE='23514';END IF;
 END IF;
 IF NEW.request_hash IS DISTINCT FROM OLD.request_hash AND NOT(OLD.state='PREPARED'AND NEW.state='PREPARED'AND OLD.request_hash IS NULL AND NEW.request_hash IS NOT NULL)THEN RAISE EXCEPTION 'Exact request may bind only once before send' USING ERRCODE='23514';END IF;
 IF NEW.state=OLD.state THEN RETURN NEW;END IF;
 IF NEW.stage='private_planner'AND NEW.state='SENT'AND NEW.options_hash IS NULL THEN RAISE EXCEPTION 'Private dispatch needs its exact signed finite option set' USING ERRCODE='23514';END IF;
 IF NEW.stage='private_planner'AND NEW.state IN('RECEIVED','APPROVED')AND NEW.selected_option_id IS NULL THEN RAISE EXCEPTION 'Finite result must be durably bound before approval' USING ERRCODE='23514';END IF;
 IF NOT((OLD.state='PREPARED'AND NEW.state IN('SENT','NOT_SENT'))OR(OLD.state='SENT'AND NEW.state IN('RECEIVED','UNKNOWN','REJECTED'))OR(OLD.state='RECEIVED'AND NEW.state IN('APPROVED','REJECTED'))OR(OLD.state='APPROVED'AND NEW.state IN('COMMITTED','REJECTED')))THEN RAISE EXCEPTION 'Unknown and terminal original stages cannot resend or release' USING ERRCODE='23514';END IF;
 IF NEW.state IN('SENT','RECEIVED','UNKNOWN','APPROVED','COMMITTED','REJECTED')AND NOT dreamecho_operations.actor_private_stage_dispatch_current_v1(NEW)THEN RAISE EXCEPTION 'Actual dedicated one-use actor dispatch/fence/result required' USING ERRCODE='23514';END IF;
 IF NEW.state='NOT_SENT'AND EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 a WHERE a.dispatch_id=NEW.dispatch_id)THEN RAISE EXCEPTION 'Consumed call cannot become not-sent' USING ERRCODE='23514';END IF;
 IF NEW.state='COMMITTED'AND NOT EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id,c.commit_key)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.commit_key))THEN RAISE EXCEPTION 'Actual World commit receipt required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER actor_private_stage_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.actor_private_stages_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_stage_v1();

-- Restricted evidence is separate from the public source/manifest. This table
-- never grants a private read or actual acquisition to a public consumer.
CREATE TABLE dreamecho_memory.actor_public_declassifications_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 certificate_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,scene_id dreamecho_identity.opaque_id NOT NULL,public_source_id dreamecho_identity.opaque_id NOT NULL,public_ingress_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,dispatch_id dreamecho_identity.opaque_id NOT NULL,
 private_context_hash dreamecho_identity.digest NOT NULL,private_manifest_hash dreamecho_identity.digest NOT NULL,release_hash dreamecho_identity.digest NOT NULL,role_consent_hash dreamecho_identity.digest NOT NULL,disclosure_policy_hash dreamecho_identity.digest NOT NULL,
 world_revision dreamecho_identity.safe_counter NOT NULL,fence bigint NOT NULL CHECK(fence>0),authority_generation bigint NOT NULL CHECK(authority_generation>0),
 public_json jsonb NOT NULL CHECK(jsonb_typeof(public_json)='object'AND octet_length(public_json::text)<=8192),public_hash dreamecho_identity.digest NOT NULL,expires_at timestamptz NOT NULL,
 erasure_sources jsonb NOT NULL CHECK(jsonb_typeof(erasure_sources)='array'AND jsonb_array_length(erasure_sources)BETWEEN 1 AND 256),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,certificate_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,public_source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,dispatch_id)REFERENCES dreamecho_operations.actor_private_stages_v1,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,public_source_id)REFERENCES dreamecho_memory.sources DEFERRABLE INITIALLY DEFERRED);

CREATE TABLE dreamecho_memory.actor_public_declassification_public_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 certificate_id dreamecho_identity.opaque_id NOT NULL,public_source_id dreamecho_identity.opaque_id NOT NULL,expires_at timestamptz NOT NULL,state text NOT NULL CHECK(state IN('ACTIVE','BLOCKED','ERASED')),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,certificate_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,public_source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,certificate_id)REFERENCES dreamecho_memory.actor_public_declassifications_v1 DEFERRABLE INITIALLY DEFERRED);
CREATE TABLE dreamecho_memory.actor_private_erasure_dependencies_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 certificate_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,parent_source_id dreamecho_identity.opaque_id NOT NULL,parent_revision bigint NOT NULL CHECK(parent_revision>0),parent_hash dreamecho_identity.digest NOT NULL,child_source_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,certificate_id,parent_source_id),CHECK(parent_source_id<>child_source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,certificate_id)REFERENCES dreamecho_memory.actor_public_declassifications_v1,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,parent_source_id,parent_revision)REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision));
DO $policies$DECLARE n text;pred text;BEGIN
 FOREACH n IN ARRAY ARRAY['actor_public_declassifications_v1','actor_public_declassification_public_v1','actor_private_erasure_dependencies_v1']LOOP
  pred:='dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)';
  IF n='actor_public_declassifications_v1'THEN pred:=pred||'AND dreamecho_operations.observer_matches(observer_id)';END IF;
  EXECUTE format('ALTER TABLE dreamecho_memory.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_memory.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY actor_private_owner ON dreamecho_memory.%I TO dreamecho_core,dreamecho_migration_owner USING(%s)WITH CHECK(%s)',n,pred,pred);
  EXECUTE format('REVOKE ALL ON dreamecho_memory.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_memory.%I TO dreamecho_core',n);
 END LOOP;
END $policies$;
GRANT UPDATE(state)ON dreamecho_memory.actor_public_declassification_public_v1 TO dreamecho_core;

-- Restrictive conjunct only. Existing source/body RLS and recursive source
-- checks are retained unchanged. No hidden private source is made readable.
-- A subsequent private plan may read an already public certificate. Its hidden
-- provenance is not thereby readable, but expiry/revocation must still cascade
-- through that certificate to every subsequent derived public certificate.
-- This predicate examines only graph/lease metadata, never private source bodies.
CREATE FUNCTION dreamecho_memory.actor_public_certificate_current_v1(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN NOT EXISTS (
  SELECT 1 FROM dreamecho_memory.actor_public_declassification_public_v1 c
  WHERE (c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)
    AND (c.state<>'ACTIVE' OR c.expires_at<=clock_timestamp())
 ) THEN true ELSE (
 WITH RECURSIVE edges(parent_id,child_id)AS(
  SELECT parent_source_id::text,child_source_id::text FROM dreamecho_memory.dependencies WHERE(tenant_id,principal_id,region,instance_id,branch_id)=(t,p,r,i,b)
  UNION SELECT parent_source_id::text,child_source_id::text FROM dreamecho_memory.actor_private_erasure_dependencies_v1 WHERE(tenant_id,principal_id,region,instance_id,branch_id)=(t,p,r,i,b)
 ),ancestors(id)AS(SELECT $6 UNION SELECT e.parent_id FROM edges e JOIN ancestors a ON e.child_id=a.id)
 SELECT NOT EXISTS(SELECT 1 FROM ancestors a JOIN dreamecho_memory.actor_public_declassification_public_v1 c ON c.public_source_id=a.id WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)AND(c.state<>'ACTIVE'OR c.expires_at<=clock_timestamp()))
 ) END
$$;
REVOKE ALL ON FUNCTION dreamecho_memory.actor_public_certificate_current_v1(text,text,text,text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.actor_public_certificate_current_v1(text,text,text,text,text,text)TO dreamecho_core;
CREATE POLICY actor_public_certificate_current ON dreamecho_memory.sources AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(
 (
  dreamecho_operations.context_matches(tenant_id,principal_id,region)
  AND dreamecho_operations.object_matches(instance_id,branch_id)
  AND coalesce((
   SELECT min(CASE WHEN cert.state='ACTIVE' THEN cert.expires_at ELSE '-infinity'::timestamptz END)
   FROM dreamecho_memory.actor_public_declassification_public_v1 cert
  ),'infinity'::timestamptz)>clock_timestamp()
 )
 OR dreamecho_memory.actor_public_certificate_current_v1(tenant_id,principal_id,region,instance_id,branch_id,source_id)
);

CREATE FUNCTION dreamecho_memory.invalidate_actor_public_certificate_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS (
  SELECT 1 FROM dreamecho_memory.actor_public_declassification_public_v1 c
  WHERE (c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)
    AND c.state='ACTIVE'
 ) THEN RETURN NEW; END IF;
 WITH RECURSIVE descendants(id)AS(SELECT NEW.source_id::text UNION SELECT e.child_id FROM dreamecho_memory.actor_erasure_graph_v1(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)e JOIN descendants d ON e.parent_id=d.id)
 UPDATE dreamecho_memory.actor_public_declassification_public_v1 c SET state=CASE WHEN NEW.change_kind='ERASED'THEN'ERASED'ELSE'BLOCKED'END
 WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)
 AND c.state='ACTIVE'AND c.public_source_id::text IN(SELECT id FROM descendants);
 RETURN NEW;
END $$;
CREATE TRIGGER actor_private_change_invalidates_public AFTER INSERT ON dreamecho_memory.source_changes FOR EACH ROW
 WHEN (NEW.change_kind IN('BLOCKED','ERASED','CORRECTION','PERMISSION'))
 EXECUTE FUNCTION dreamecho_memory.invalidate_actor_public_certificate_v1();
CREATE FUNCTION dreamecho_memory.invalidate_actor_public_revision_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF(NEW.revision,NEW.content_hash)IS NOT DISTINCT FROM(OLD.revision,OLD.content_hash)THEN RETURN NEW;END IF;
 IF NOT EXISTS (
  SELECT 1 FROM dreamecho_memory.actor_public_declassification_public_v1 c
  WHERE (c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)
    AND c.state='ACTIVE'
 ) THEN RETURN NEW; END IF;
 WITH RECURSIVE descendants(id)AS(SELECT NEW.source_id::text UNION SELECT e.child_id FROM dreamecho_memory.actor_erasure_graph_v1(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)e JOIN descendants d ON e.parent_id=d.id)
 UPDATE dreamecho_memory.actor_public_declassification_public_v1 c SET state='BLOCKED'WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)AND c.state='ACTIVE'AND c.public_source_id::text IN(SELECT id FROM descendants);RETURN NEW;
END $$;
CREATE TRIGGER actor_private_revision_invalidates_public AFTER UPDATE OF revision,content_hash ON dreamecho_memory.sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.invalidate_actor_public_revision_v1();

-- Used by the existing canonical erasure authority, never by compilation or
-- public source manifests. Read graph remains distinct from erasure graph.
CREATE FUNCTION dreamecho_memory.actor_erasure_graph_v1(t text,p text,r text,i text,b text)RETURNS TABLE(parent_id text,child_id text)LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT *FROM dreamecho_memory.lineage_graph(t,p,r,i,b)
 UNION SELECT parent_source_id::text,child_source_id::text FROM dreamecho_memory.actor_private_erasure_dependencies_v1 WHERE(tenant_id,principal_id,region,instance_id,branch_id)=(t,p,r,i,b)
$$;
REVOKE ALL ON FUNCTION dreamecho_memory.actor_erasure_graph_v1(text,text,text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.actor_erasure_graph_v1(text,text,text,text,text)TO dreamecho_core;

CREATE TABLE dreamecho_content.actor_private_release_policies_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 release_operation_id dreamecho_identity.opaque_id NOT NULL,release_hash dreamecho_identity.digest NOT NULL,character_id dreamecho_identity.opaque_id NOT NULL,
 policy_hash dreamecho_identity.digest NOT NULL,configuration_json jsonb NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,release_hash,character_id),
 FOREIGN KEY(tenant_id,principal_id,region,release_operation_id,release_hash)REFERENCES dreamecho_content.approved_world_releases_v2(tenant_id,principal_id,region,operation_id,release_hash),
 CHECK(octet_length(configuration_json::text)BETWEEN 2 AND 8192));
CREATE TABLE dreamecho_content.actor_private_configuration_commands_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,idempotency_key text NOT NULL CHECK(idempotency_key~'^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,receipt_json jsonb NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,idempotency_key),UNIQUE(operation_id));
DO $actor_policy$DECLARE n text;BEGIN FOREACH n IN ARRAY ARRAY['actor_private_release_policies_v1','actor_private_configuration_commands_v1']LOOP
 EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY actor_policy_gate ON dreamecho_content.%I TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 EXECUTE format('CREATE POLICY actor_policy_owner ON dreamecho_content.%I FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);EXECUTE format('GRANT SELECT ON dreamecho_content.%I TO dreamecho_core',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_publication_gate',n);
 EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_content.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;END $actor_policy$;

CREATE FUNCTION dreamecho_content.save_actor_private_configuration_v1(t text,p text,r text,raw jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE q jsonb:=raw->'request';c jsonb:=q->'configuration';h dreamecho_content.approved_world_releases_v2%ROWTYPE;s dreamecho_content.publication_ugc_submissions%ROWTYPE;body jsonb;role_ref jsonb;old dreamecho_content.actor_private_configuration_commands_v1%ROWTYPE;fp text;receipt jsonb;codes text[];BEGIN
 PERFORM dreamecho_content.publication_ugc_actor(t,p,r,(raw->>'sessionEpoch')::bigint,(raw->>'authorizationVersion')::bigint,(raw->>'subjectExpiresAt')::timestamptz,'AUTHOR');
 IF NOT(q?&ARRAY['schemaVersion','releaseHash','configuration','declaration'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(q)k WHERE k<>ALL(ARRAY['schemaVersion','releaseHash','configuration','declaration']))OR q->>'schemaVersion'IS DISTINCT FROM'1'OR q->>'declaration'IS DISTINCT FROM'i_authorize_finite_public_instructions' THEN RAISE EXCEPTION 'Exact explicit finite-code disclosure declaration required' USING ERRCODE='23514';END IF;
 IF jsonb_typeof(c)IS DISTINCT FROM'object'OR NOT(c?&ARRAY['schemaVersion','characterId','revision','mode','privateModelKey','publicModelKey','privateReadConsent','privatePlanningConsent','publicInstructionDisclosure','allowPublicOnly'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(c)k WHERE k<>ALL(ARRAY['schemaVersion','characterId','revision','mode','privateModelKey','publicModelKey','privateReadConsent','privatePlanningConsent','publicInstructionDisclosure','allowPublicOnly']))OR c->>'schemaVersion'IS DISTINCT FROM'1'OR c->'revision'IS DISTINCT FROM'1'::jsonb OR coalesce(c->>'mode','')NOT IN('disabled','private_then_public')OR jsonb_typeof(c->'privateReadConsent')<>'boolean'OR jsonb_typeof(c->'privatePlanningConsent')<>'boolean'OR jsonb_typeof(c->'allowPublicOnly')<>'boolean'OR jsonb_typeof(c->'publicInstructionDisclosure')<>'array'THEN RAISE EXCEPTION 'Closed actual actor configuration required' USING ERRCODE='23514';END IF;
 SELECT array_agg(x)INTO codes FROM jsonb_array_elements_text(c->'publicInstructionDisclosure')x;
 IF cardinality(codes)>5 OR cardinality(codes)<>(SELECT count(DISTINCT x)FROM unnest(codes)x)OR NOT(coalesce(codes,ARRAY[]::text[])<@ARRAY['ACKNOWLEDGE','ASK_PUBLIC_QUESTION','DECLINE_POLITELY','EXPRESS_CAUTION','OFFER_PUBLIC_HELP'])THEN RAISE EXCEPTION 'Only explicitly enumerated finite public instructions permitted' USING ERRCODE='23514';END IF;
 IF c->>'mode'='private_then_public'AND(c->'privateReadConsent'IS DISTINCT FROM'true'::jsonb OR c->'privatePlanningConsent'IS DISTINCT FROM'true'::jsonb OR coalesce(cardinality(codes),0)<1 OR c->>'privateModelKey'!~'^[a-z][a-z0-9_]{0,63}$'OR c->>'publicModelKey'!~'^[a-z][a-z0-9_]{0,63}$')THEN RAISE EXCEPTION 'Separate private model, public model and explicit three-purpose authorization required' USING ERRCODE='23514';END IF;
 fp:=dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.actor_private_configuration.v1','request',q));IF fp IS DISTINCT FROM raw->>'requestFingerprint'THEN RAISE EXCEPTION 'Exact request fingerprint required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.actor_private_configuration.v1',t,p,r,raw->>'idempotencyKey')::text,0));
 SELECT *INTO old FROM dreamecho_content.actor_private_configuration_commands_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.idempotency_key)=(t,p,r,raw->>'idempotencyKey');IF FOUND THEN IF old.request_fingerprint<>fp THEN RAISE EXCEPTION 'Original configuration key conflict' USING ERRCODE='P6305';END IF;RETURN old.receipt_json;END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,p,r)::text,0));
 SELECT *INTO h FROM dreamecho_content.approved_world_releases_v2 x WHERE(x.tenant_id,x.principal_id,x.region,x.release_hash)=(t,p,r,q->>'releaseHash');
 IF NOT FOUND OR h.action<>'grant'OR h.expires_at<=clock_timestamp()OR EXISTS(SELECT 1 FROM dreamecho_content.approved_world_releases_v2 x WHERE(x.tenant_id,x.principal_id,x.region,x.publication_id)=(t,p,r,h.publication_id)AND x.sequence>h.sequence)THEN RAISE EXCEPTION 'Actual current own immutable World release required' USING ERRCODE='P6301';END IF;
 IF c->>'mode'='private_then_public'AND(h.private_configuration<>'observer_private_read'OR h.private_planning<>'observer_only')THEN RAISE EXCEPTION 'World release lacks independent private purposes' USING ERRCODE='P6301';END IF;
 SELECT x.*INTO STRICT s FROM dreamecho_content.publication_ugc_submissions x JOIN dreamecho_content.publication_ugc_publications pub USING(tenant_id,principal_id,region,submission_id)WHERE(pub.tenant_id,pub.principal_id,pub.region,pub.publication_id)=(t,p,r,h.publication_id);
 SELECT x.definition_json::jsonb INTO STRICT body FROM dreamecho_content.private_definition_bodies x WHERE(x.tenant_id,x.principal_id,x.region,x.content_hash,x.body_state)=(t,p,r,s.binding_json#>>'{target,contentHash}','ACTIVE');
 IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(body->'characters')x WHERE x->>'characterId'=c->>'characterId')THEN RAISE EXCEPTION 'Actual character of released World required' USING ERRCODE='P6304';END IF;
 SELECT x INTO role_ref FROM jsonb_array_elements(coalesce(body->'characterReferences','[]'))x WHERE x->>'characterId'=c->>'characterId';
 IF role_ref IS NOT NULL AND NOT EXISTS(SELECT 1 FROM dreamecho_content.approved_world_role_consents_v2 role_use WHERE(role_use.tenant_id,role_use.principal_id,role_use.region,role_use.release_operation_id,role_use.character_asset_id,role_use.revision,role_use.content_hash)=(t,p,r,h.operation_id,role_ref->>'characterAssetId',(role_ref->>'revision')::bigint,role_ref->>'contentHash')AND role_use.expires_at>clock_timestamp()AND(c->>'mode'='disabled'OR(role_use.private_configuration='observer_private_read'AND role_use.private_planning='observer_only')))THEN RAISE EXCEPTION 'Exact same-owner role purpose consent required' USING ERRCODE='P6301';END IF;
 INSERT INTO dreamecho_content.actor_private_release_policies_v1 VALUES(t,p,r,h.operation_id,h.release_hash,c->>'characterId',dreamecho_content.playtest_digest(c),c);
 receipt:=jsonb_build_object('schemaVersion','1','operationId',raw->>'operationId','releaseHash',h.release_hash,'configurationHash',dreamecho_content.playtest_digest(c),'configuration',c,'state','saved');
 INSERT INTO dreamecho_content.actor_private_configuration_commands_v1 VALUES(t,p,r,raw->>'operationId',raw->>'idempotencyKey',fp,receipt);RETURN receipt;
END $$;
ALTER FUNCTION dreamecho_content.save_actor_private_configuration_v1(text,text,text,jsonb) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.save_actor_private_configuration_v1(text,text,text,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.save_actor_private_configuration_v1(text,text,text,jsonb)TO dreamecho_core;

-- Finite disclosure lookup uses the existing Content gate and same immutable
-- owner/release policy. It reveals a boolean, never role bodies or model keys.
CREATE FUNCTION dreamecho_content.actor_private_instruction_disclosed_v1(t text,p text,r text,i text,b text,a text,h text,policy text,code text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT dreamecho_content.approved_actor_private_planning_current_v1(t,p,r,i,b,a,h)AND EXISTS(
 SELECT 1 FROM dreamecho_content.approved_experiment_access_grants g JOIN dreamecho_content.actor_private_release_policies_v1 c ON(c.tenant_id,c.principal_id,c.region,c.release_hash,c.character_id,c.policy_hash)=(g.tenant_id,g.author_principal_id,g.region,g.release_hash,a,policy)
 WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.release_hash)=(t,p,r,i,b,h)
 AND c.configuration_json->>'mode'='private_then_public'AND c.configuration_json->'privateReadConsent'='true'::jsonb AND c.configuration_json->'privatePlanningConsent'='true'::jsonb AND c.configuration_json->'publicInstructionDisclosure'?code)
$$;
ALTER FUNCTION dreamecho_content.actor_private_instruction_disclosed_v1(text,text,text,text,text,text,text,text,text)OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.actor_private_instruction_disclosed_v1(text,text,text,text,text,text,text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.actor_private_instruction_disclosed_v1(text,text,text,text,text,text,text,text,text)TO dreamecho_core;

CREATE FUNCTION dreamecho_content.actor_private_policy_binding_v1(t text,p text,r text,i text,b text,a text,h text)RETURNS jsonb LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('releaseHash',g.release_hash,'roleConsentHash',dreamecho_content.playtest_digest(w.release_json->'characterConsents'),'policyHash',c.policy_hash,'configuration',c.configuration_json,'expiresAt',dreamecho_content.playtest_timestamp(least(g.expires_at,w.expires_at)),
 'privateReadConsentHash',dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.actor_private_read_consent.v1','releaseHash',g.release_hash,'actorCharacterId',a,'roleConsentHash',dreamecho_content.playtest_digest(w.release_json->'characterConsents'),'policyHash',c.policy_hash)),
 'privatePlanningConsentHash',dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.actor_private_planning_consent.v1','releaseHash',g.release_hash,'actorCharacterId',a,'roleConsentHash',dreamecho_content.playtest_digest(w.release_json->'characterConsents'),'policyHash',c.policy_hash)))
 FROM dreamecho_content.approved_experiment_access_grants g JOIN dreamecho_content.approved_world_releases_v2 w ON(w.tenant_id,w.principal_id,w.region,w.operation_id,w.release_hash)=(g.tenant_id,g.author_principal_id,g.region,g.release_operation_id,g.release_hash)
 JOIN dreamecho_content.actor_private_release_policies_v1 c ON(c.tenant_id,c.principal_id,c.region,c.release_hash,c.character_id)=(g.tenant_id,g.author_principal_id,g.region,g.release_hash,a)
 WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.release_hash)=(t,p,r,i,b,h)AND c.configuration_json->>'mode'='private_then_public'AND dreamecho_content.approved_actor_private_planning_current_v1(t,p,r,i,b,a,h)
$$;
ALTER FUNCTION dreamecho_content.actor_private_policy_binding_v1(text,text,text,text,text,text,text)OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.actor_private_policy_binding_v1(text,text,text,text,text,text,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.actor_private_policy_binding_v1(text,text,text,text,text,text,text)TO dreamecho_core;

ALTER TABLE dreamecho_memory.actor_public_declassifications_v1 ADD COLUMN creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id();
CREATE FUNCTION dreamecho_memory.register_actor_public_certificate_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_memory.actor_public_declassification_public_v1 VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.certificate_id,NEW.public_source_id,NEW.expires_at,'ACTIVE');RETURN NEW;
END $$;
CREATE TRIGGER actor_public_certificate_register AFTER INSERT ON dreamecho_memory.actor_public_declassifications_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.register_actor_public_certificate_v1();
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.actor_public_declassifications_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.actor_private_erasure_dependencies_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_memory.guard_actor_public_metadata_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'OR(to_jsonb(OLD)-'state')IS DISTINCT FROM(to_jsonb(NEW)-'state')OR OLD.state<>'ACTIVE'OR NEW.state NOT IN('BLOCKED','ERASED')THEN RAISE EXCEPTION 'Public certificate cannot reopen or mutate provenance' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_public_metadata_monotonic BEFORE UPDATE OR DELETE ON dreamecho_memory.actor_public_declassification_public_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_actor_public_metadata_v1();

CREATE FUNCTION dreamecho_memory.close_actor_public_certificate_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_memory.actor_public_declassifications_v1%ROWTYPE;receipt jsonb;actual jsonb;binding jsonb;ref jsonb;src dreamecho_memory.sources%ROWTYPE;instruction jsonb;deadline timestamptz;grant_until timestamptz;prior_observer text:=coalesce(current_setting('dreamecho.observer_id',true),'');BEGIN
 IF prior_observer<>''AND prior_observer<>NEW.observer_id THEN RAISE EXCEPTION 'Cross-actor validation forbidden' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.observer_id',NEW.observer_id,true);
 SELECT *INTO STRICT c FROM dreamecho_memory.actor_public_declassifications_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.certificate_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.certificate_id);
 IF c.creation_xid<>pg_current_xact_id()OR c.observer_id IS DISTINCT FROM nullif(current_setting('dreamecho.observer_id',true),'')THEN RAISE EXCEPTION 'Same-TX exact actor declassification required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_memory.lock_lineage_scope(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id);
 binding:=dreamecho_content.actor_private_policy_binding_v1(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.observer_id,c.release_hash);
 IF binding IS NULL OR binding->>'roleConsentHash'IS DISTINCT FROM c.role_consent_hash OR binding->>'policyHash'IS DISTINCT FROM c.disclosure_policy_hash THEN RAISE EXCEPTION 'Independent current role/release/finite-disclosure evidence required' USING ERRCODE='23514';END IF;
 deadline:=(binding->>'expiresAt')::timestamptz;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.branches w JOIN dreamecho_world.runtime_scenes s USING(tenant_id,principal_id,region,instance_id,branch_id)JOIN dreamecho_world.runtime_characters a USING(tenant_id,principal_id,region,instance_id,branch_id)WHERE(w.tenant_id,w.principal_id,w.region,w.instance_id,w.branch_id,w.revision,s.scene_id,a.character_id,a.present)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.world_revision,c.scene_id,c.observer_id,true))THEN RAISE EXCEPTION 'Current actor, World revision and scene required' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_stages_v1 s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.turn_id,s.run_id,s.dispatch_id,s.observer_id,s.context_hash,s.manifest_hash,s.fence,s.authority_generation,s.stage)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id,c.dispatch_id,c.observer_id,c.private_context_hash,c.private_manifest_hash,c.fence,c.authority_generation,'private_planner')AND s.state='APPROVED')THEN RAISE EXCEPTION 'Actual approved private-stage receipt required' USING ERRCODE='23514';END IF;
 SELECT x.receipt INTO STRICT receipt FROM dreamecho_memory.context_receipts x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id,x.context_hash)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id,c.private_context_hash);
 IF receipt#>>'{sourceManifest,manifestHash}'IS DISTINCT FROM c.private_manifest_hash THEN RAISE EXCEPTION 'Original complete private manifest required' USING ERRCODE='23514';END IF;
 WITH RECURSIVE roots(id)AS(SELECT x->>'sourceId'FROM jsonb_array_elements(receipt#>'{sourceManifest,sources}')x),ancestors(id)AS(SELECT id FROM roots UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id))SELECT jsonb_agg(id ORDER BY id)INTO actual FROM ancestors;
 IF actual IS DISTINCT FROM(SELECT jsonb_agg(x->>'sourceId'ORDER BY x->>'sourceId')FROM jsonb_array_elements(c.erasure_sources)x)OR actual IS DISTINCT FROM(SELECT jsonb_agg(d.parent_source_id::text ORDER BY d.parent_source_id)FROM dreamecho_memory.actor_private_erasure_dependencies_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.certificate_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.certificate_id))THEN RAISE EXCEPTION 'Complete server erasure DAG required separately from read DAG' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_memory.actor_private_erasure_dependencies_v1 d JOIN LATERAL jsonb_array_elements(c.erasure_sources)ref ON ref->>'sourceId'=d.parent_source_id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.certificate_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.certificate_id)AND(d.observer_id,d.child_source_id,d.parent_revision,d.parent_hash)IS DISTINCT FROM(c.observer_id,c.public_source_id,(ref->>'sourceRevision')::bigint,ref->>'contentHash'))THEN RAISE EXCEPTION 'Exact erasure edge revision/hash/actor/child required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_memory.check_lineage_budget(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,(SELECT coalesce(jsonb_agg(jsonb_build_object('parent_id',d.parent_source_id,'child_id',d.child_source_id)),'[]'::jsonb)FROM dreamecho_memory.actor_private_erasure_dependencies_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)));
 FOR ref IN SELECT value FROM jsonb_array_elements(c.erasure_sources)LOOP
  SELECT *INTO src FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.revision,x.content_hash)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,ref->>'sourceId',(ref->>'sourceRevision')::bigint,ref->>'contentHash');
  IF NOT FOUND OR src.lifecycle<>'ACTIVE'OR NOT dreamecho_memory.source_readable(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,src.source_id)THEN RAISE EXCEPTION 'Exact current private ancestor required' USING ERRCODE='23514';END IF;
  IF src.observer_id IS NOT NULL THEN
   IF src.observer_id<>c.observer_id THEN RAISE EXCEPTION 'Cross-actor private source forbidden' USING ERRCODE='23514';END IF;
   SELECT min(valid_until)INTO grant_until FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,src.source_id,src.revision,c.observer_id,'character_response')AND g.permission IN('generation.use','private_body.read')AND g.valid_until>clock_timestamp();
   IF grant_until IS NULL OR(SELECT count(DISTINCT permission)FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,src.source_id,src.revision,c.observer_id,'character_response')AND g.permission IN('generation.use','private_body.read')AND g.valid_until>clock_timestamp())<>2 THEN RAISE EXCEPTION 'Current exact private use grant required' USING ERRCODE='23514';END IF;deadline:=least(deadline,grant_until);
   -- The AUTHOR's own configuration has finite-code disclosure through its
   -- release policy. Other private knowledge needs independent actual PUBLIC
   -- Disclosure; role consent alone cannot disclose a player's private chat.
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_bootstraps_v2 x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.observer_id,x.configuration_source_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.observer_id,src.source_id))THEN
    SELECT min(valid_until)INTO grant_until FROM dreamecho_memory.disclosure_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose,g.audience_kind)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,src.source_id,src.revision,c.observer_id,'character_response','PUBLIC')AND g.valid_until>clock_timestamp();
    IF grant_until IS NULL THEN RAISE EXCEPTION 'Private knowledge requires independent actual public Disclosure' USING ERRCODE='23514';END IF;deadline:=least(deadline,grant_until);
   END IF;
  END IF;
 END LOOP;
 IF c.expires_at<=clock_timestamp()OR c.expires_at>deadline THEN RAISE EXCEPTION 'Certificate outlives source or permission lease' USING ERRCODE='23514';END IF;
 IF NOT(c.public_json?&ARRAY['schemaVersion','certificateId','actorCharacterId','sceneId','worldRevision','outputAudience','instructions'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(c.public_json)k WHERE k<>ALL(ARRAY['schemaVersion','certificateId','actorCharacterId','sceneId','worldRevision','outputAudience','instructions']))OR(c.public_json->>'schemaVersion',c.public_json->>'certificateId',c.public_json->>'actorCharacterId',c.public_json->>'sceneId',(c.public_json->>'worldRevision')::bigint,c.public_json->>'outputAudience')IS DISTINCT FROM('1',c.certificate_id::text,c.observer_id::text,c.scene_id::text,c.world_revision,'PUBLIC')OR jsonb_array_length(c.public_json->'instructions')<>1 OR c.public_hash<>dreamecho_content.playtest_digest(c.public_json)THEN RAISE EXCEPTION 'Closed independently hashed public certificate required' USING ERRCODE='23514';END IF;
 instruction:=c.public_json#>'{instructions,0}';
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_stages_v1 s CROSS JOIN LATERAL jsonb_array_elements(s.options_json)o WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.dispatch_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.dispatch_id)AND o->>'optionId'=s.selected_option_id AND(o->>'actionId',o->>'targetId',o->>'publicInstruction')=(instruction->>'actionId',instruction->>'targetId',instruction->>'instruction'))THEN RAISE EXCEPTION 'Public instruction must be the actual selected signed option' USING ERRCODE='23514';END IF;
 IF NOT(instruction?&ARRAY['actionId','targetId','instruction'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(instruction)k WHERE k<>ALL(ARRAY['actionId','targetId','instruction']))OR NOT dreamecho_content.actor_private_instruction_disclosed_v1(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.observer_id,c.release_hash,c.disclosure_policy_hash,instruction->>'instruction')THEN RAISE EXCEPTION 'Explicit finite public instruction Disclosure required' USING ERRCODE='23514';END IF;
 IF instruction->>'targetId'IS DISTINCT FROM''THEN RAISE EXCEPTION 'V1 finite speech instruction has no variable target channel' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.content_hash)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.public_source_id,c.public_hash)AND x.observer_id IS NULL AND x.lifecycle='ACTIVE')OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.public_ingress_id)AND x.observer_id IS NULL AND x.source_kind='content_approved_experiment_projection'AND dreamecho_memory.source_readable(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,x.source_id))THEN RAISE EXCEPTION 'Independently current public source and public ingress required' USING ERRCODE='23514';END IF;
 IF(SELECT count(*)FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.child_source_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.public_source_id))<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.parent_source_id,d.child_source_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.public_ingress_id,c.public_source_id))THEN RAISE EXCEPTION 'Public read DAG must contain only its public ingress' USING ERRCODE='23514';END IF;
 PERFORM set_config('dreamecho.observer_id',prior_observer,true);RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER actor_public_certificate_closed AFTER INSERT ON dreamecho_memory.actor_public_declassifications_v1 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_actor_public_certificate_v1();
CREATE CONSTRAINT TRIGGER actor_private_erasure_closed AFTER INSERT ON dreamecho_memory.actor_private_erasure_dependencies_v1 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_actor_public_certificate_v1();
CREATE FUNCTION dreamecho_memory.guard_actor_public_metadata_insert_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.actor_public_declassifications_v1 c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.certificate_id,c.public_source_id,c.expires_at,c.creation_xid)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.certificate_id,NEW.public_source_id,NEW.expires_at,pg_current_xact_id()))OR NEW.state<>'ACTIVE'THEN RAISE EXCEPTION 'Exact same-TX validated certificate required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_public_metadata_bound BEFORE INSERT ON dreamecho_memory.actor_public_declassification_public_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_actor_public_metadata_insert_v1();

-- The closure returns exactly the sources erased in this transaction. Core
-- uses that receipt to match its locked plan before writing per-source tombstones.
CREATE FUNCTION dreamecho_memory.erase_source_closure_v1(t text,p text,r text,i text,b text,id text,complete_group boolean)
RETURNS text[] LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE targets text[]; erased text[]; available integer; live integer;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false)
 THEN RETURN ARRAY[]::text[]; END IF;
 PERFORM dreamecho_memory.lock_lineage_scope(t,p,r,i,b);
 IF NOT EXISTS (SELECT 1 FROM dreamecho_memory.sources s
  WHERE (s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(t,p,r,i,b,id)
    AND s.lifecycle<>'ERASED')
 THEN RETURN ARRAY[]::text[]; END IF;
 IF complete_group THEN
  WITH RECURSIVE descendants(source_id) AS (
   SELECT $6 UNION
   SELECT e.child_id FROM dreamecho_memory.actor_erasure_graph_v1(t,p,r,i,b)e
   JOIN descendants d ON e.parent_id=d.source_id
  )
  SELECT array_agg(x.source_id) INTO targets FROM (SELECT source_id FROM descendants LIMIT 4097)x;
 ELSIF EXISTS (
  SELECT 1 FROM dreamecho_memory.actor_private_erasure_dependencies_v1 e
  WHERE (e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)
 ) THEN
  -- Direct erasure traverses materialized paths that cross actor erasure edges.
  -- Pending candidate/delivery reservations have no materialized body to erase.
  WITH RECURSIVE edges(parent_id,child_id,actor_edge) AS (
   SELECT e.parent_source_id::text,e.child_source_id::text,false FROM dreamecho_memory.dependencies e
   WHERE (e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)
   UNION
   SELECT e.parent_source_id::text,e.child_source_id::text,true FROM dreamecho_memory.actor_private_erasure_dependencies_v1 e
   WHERE (e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)
  ), descendants(source_id,crossed_actor_edge) AS (
   SELECT $6,false UNION
   SELECT e.child_id,d.crossed_actor_edge OR e.actor_edge FROM edges e
   JOIN descendants d ON e.parent_id=d.source_id
  )
  SELECT array_agg(x.source_id) INTO targets FROM (
   SELECT DISTINCT source_id FROM descendants WHERE source_id=$6 OR crossed_actor_edge LIMIT 4097
  )x;
 ELSE
  targets=ARRAY[id];
 END IF;
 IF cardinality(targets)>4096 THEN
  RAISE EXCEPTION 'Erasure closure exceeds admitted graph capacity' USING ERRCODE='23514';
 END IF;
 SELECT count(*),count(*) FILTER(WHERE s.lifecycle<>'ERASED') INTO available,live
 FROM dreamecho_memory.sources s
 WHERE (s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b) AND s.source_id::text=ANY(targets);
 IF available<>cardinality(targets) THEN
  RAISE EXCEPTION 'Erasure requires the complete authorized source closure' USING ERRCODE='42501';
 END IF;
 WITH affected AS (
  UPDATE dreamecho_memory.sources s SET lifecycle='ERASED',deletion_epoch=s.deletion_epoch+1
  WHERE (s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)
    AND s.source_id::text=ANY(targets) AND s.lifecycle<>'ERASED'
  RETURNING s.source_id::text AS source_id
 )
 SELECT coalesce(array_agg(affected.source_id),ARRAY[]::text[]) INTO erased FROM affected;
 IF cardinality(erased)<>live THEN
  RAISE EXCEPTION 'Incomplete source erasure' USING ERRCODE='42501';
 END IF;
 DELETE FROM dreamecho_memory.source_bodies s
 WHERE (s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)
   AND s.source_id::text=ANY(erased);
 RETURN erased;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.erase_source_closure_v1(text,text,text,text,text,text,boolean) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.erase_source_closure_v1(text,text,text,text,text,text,boolean) TO dreamecho_core;

CREATE OR REPLACE FUNCTION dreamecho_memory.erase_source(t text,p text,r text,i text,b text,id text)
RETURNS boolean LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT cardinality(dreamecho_memory.erase_source_closure_v1(t,p,r,i,b,id,false))>0
$$;

-- Fork erasure accounts for the same actor-derived edges in its bounded closure.
CREATE OR REPLACE FUNCTION dreamecho_memory.erase_branch_fork_aliases()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE child record;source_name text;closure text[];available integer;already_erased integer;total integer=coalesce(nullif(current_setting('dreamecho.fork_erasure_count',true),''),'0')::integer;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NEW.lifecycle<>'ERASED'OR OLD.lifecycle='ERASED'THEN RETURN NEW;END IF;
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)THEN RAISE EXCEPTION 'Alias erasure parent scope denied' USING ERRCODE='42501';END IF;
 FOR child IN SELECT x.branch_id,x.source_id FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.parent_branch_id,x.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id)ORDER BY x.branch_id,x.source_id LOOP
  PERFORM set_config('dreamecho.branch_id',child.branch_id,true);
  WITH RECURSIVE descendants(id)AS(SELECT child.source_id::text UNION SELECT e.child_id FROM dreamecho_memory.actor_erasure_graph_v1(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,child.branch_id)e JOIN descendants d ON e.parent_id=d.id)SELECT array_agg(id ORDER BY id)INTO closure FROM descendants;
  IF cardinality(closure)>256 THEN RAISE EXCEPTION 'Complete fork erasure closure budget exceeded' USING ERRCODE='23514';END IF;
  SELECT count(*),count(*)FILTER(WHERE s.lifecycle='ERASED')INTO available,already_erased FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,child.branch_id)AND s.source_id=ANY(closure);
  IF available<>cardinality(closure)THEN RAISE EXCEPTION 'Fork erase requires the complete accessible materialized closure; hidden/missing/reserved nodes cannot be ignored' USING ERRCODE='42501';END IF;
  total=coalesce(nullif(current_setting('dreamecho.fork_erasure_count',true),''),'0')::integer+available-already_erased;
  IF total>256 THEN RAISE EXCEPTION 'Complete cross-branch erase budget exceeded' USING ERRCODE='23514';END IF;
  PERFORM set_config('dreamecho.fork_erasure_count',total::text,true);
  FOREACH source_name IN ARRAY closure LOOP PERFORM dreamecho_memory.erase_source(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,child.branch_id,source_name);END LOOP;
 END LOOP;
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN NEW;
END $$;

-- Frozen full-cast sidecar. This cannot enlarge an ordinary accepted turn: the
-- actual admission must acknowledge its distinct plan hash in the captured
-- CreateTurnRequest. Root's shared fingerprint delta is required before enable.
CREATE TABLE dreamecho_operations.actor_private_cast_quotes_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 quote_id dreamecho_identity.opaque_id NOT NULL,plan_hash dreamecho_identity.digest NOT NULL,plan_json text NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,quote_id),UNIQUE(tenant_id,principal_id,region,quote_id,plan_hash),
 FOREIGN KEY(tenant_id,principal_id,region,quote_id)REFERENCES dreamecho_commerce.performance_retail_quotes,
 CHECK(octet_length(plan_json)BETWEEN 2 AND 65536 AND plan_hash=dreamecho_commerce.performance_account_raw_hash(plan_json)));
CREATE TABLE dreamecho_operations.actor_private_cast_admissions_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 quote_id dreamecho_identity.opaque_id NOT NULL,plan_hash dreamecho_identity.digest NOT NULL,commit_key dreamecho_identity.opaque_id NOT NULL,request_fingerprint dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,quote_id)REFERENCES dreamecho_commerce.player_turn_admissions(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,quote_id),
 FOREIGN KEY(tenant_id,principal_id,region,quote_id,plan_hash)REFERENCES dreamecho_operations.actor_private_cast_quotes_v1(tenant_id,principal_id,region,quote_id,plan_hash));
DO $cast_scope$DECLARE n text;pred text;BEGIN FOREACH n IN ARRAY ARRAY['actor_private_cast_quotes_v1','actor_private_cast_admissions_v1']LOOP
 pred:='dreamecho_operations.context_matches(tenant_id,principal_id,region)';IF n='actor_private_cast_admissions_v1'THEN pred:=pred||'AND dreamecho_operations.object_matches(instance_id,branch_id)';END IF;
 EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY actor_cast_scope ON dreamecho_operations.%I TO dreamecho_core USING(%s)WITH CHECK(%s)',n,pred,pred);
 EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_operations.%I TO dreamecho_core',n);
 EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;END $cast_scope$;
CREATE FUNCTION dreamecho_operations.actor_private_cast_shape_v1(p jsonb)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a jsonb;s jsonb;k text;n numeric;BEGIN
 IF jsonb_typeof(p)IS DISTINCT FROM'object'OR NOT(p?&ARRAY['schemaVersion','quoteId','quoteHash','scopeHash','inputHash','releaseHash','userChargeUnits','supplierCurrency','supplierPoolMinor','normalCallLimit','extraCallLimit','extraSupplierPoolMinor','explicitPublicOnlyConsent','actors','expiresAt'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(p)x WHERE x<>ALL(ARRAY['schemaVersion','quoteId','quoteHash','scopeHash','inputHash','releaseHash','userChargeUnits','supplierCurrency','supplierPoolMinor','normalCallLimit','extraCallLimit','extraSupplierPoolMinor','explicitPublicOnlyConsent','actors','expiresAt']))THEN RETURN false;END IF;
 IF p->>'schemaVersion'IS DISTINCT FROM'1'OR coalesce(p->>'quoteId','')!~'^de_perfquote_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(p->>'userChargeUnits','')!~'^(0|[1-9][0-9]{0,17})$'OR coalesce(p->>'supplierCurrency','')!~'^[A-Z]{3,8}$'OR jsonb_typeof(p->'explicitPublicOnlyConsent')IS DISTINCT FROM'boolean'OR jsonb_typeof(p->'actors')IS DISTINCT FROM'array'OR jsonb_array_length(p->'actors')NOT BETWEEN 1 AND 16 OR jsonb_typeof(p->'expiresAt')IS DISTINCT FROM'string'OR(p->>'expiresAt')::timestamptz<=clock_timestamp()THEN RETURN false;END IF;
 FOREACH k IN ARRAY ARRAY['quoteHash','scopeHash','inputHash','releaseHash']LOOP IF coalesce(p->>k,'')!~'^sha256:[0-9a-f]{64}$'THEN RETURN false;END IF;END LOOP;
 FOREACH k IN ARRAY ARRAY['supplierPoolMinor','normalCallLimit','extraCallLimit','extraSupplierPoolMinor']LOOP
  IF jsonb_typeof(p->k)IS DISTINCT FROM'number'THEN RETURN false;END IF;n:=(p->>k)::numeric;IF n<0 OR n>9007199254740991 OR n<>trunc(n)THEN RETURN false;END IF;
 END LOOP;
 IF(p->>'supplierPoolMinor')::numeric<1 OR(p->>'supplierPoolMinor')::numeric+(p->>'extraSupplierPoolMinor')::numeric>9007199254740991 THEN RETURN false;END IF;
 FOR a IN SELECT value FROM jsonb_array_elements(p->'actors')LOOP
  IF jsonb_typeof(a)IS DISTINCT FROM'object'OR NOT(a?&ARRAY['actorCharacterId','mode','privateReadConsentHash','privatePlanningConsentHash','stages'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(a)x WHERE x<>ALL(ARRAY['actorCharacterId','mode','privateReadConsentHash','privatePlanningConsentHash','stages']))OR coalesce(a->>'actorCharacterId','')!~'^de_character_[0-9a-hjkmnp-tv-z]{26}$'OR jsonb_typeof(a->'stages')IS DISTINCT FROM'array'THEN RETURN false;END IF;
  IF a->>'mode'='private_then_public'THEN
   IF jsonb_array_length(a->'stages')<>2 OR coalesce(a->>'privateReadConsentHash','')!~'^sha256:[0-9a-f]{64}$'OR coalesce(a->>'privatePlanningConsentHash','')!~'^sha256:[0-9a-f]{64}$'THEN RETURN false;END IF;
  ELSIF a->>'mode'='public_only'THEN
   IF jsonb_array_length(a->'stages')<>1 OR a->>'privateReadConsentHash'IS DISTINCT FROM''OR a->>'privatePlanningConsentHash'IS DISTINCT FROM''OR p->'explicitPublicOnlyConsent'IS DISTINCT FROM'true'::jsonb THEN RETURN false;END IF;
  ELSE RETURN false;END IF;
  FOR s IN SELECT value FROM jsonb_array_elements(a->'stages')LOOP
   IF jsonb_typeof(s)IS DISTINCT FROM'object'OR NOT(s?&ARRAY['stage','dispatchId','providerCallId','modelKey','routeHash','authorizationId','outputRightsHash','supplierUpperBoundMinor','maxOutputTokens'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(s)x WHERE x<>ALL(ARRAY['stage','dispatchId','providerCallId','modelKey','routeHash','authorizationId','outputRightsHash','supplierUpperBoundMinor','maxOutputTokens']))THEN RETURN false;END IF;
   IF coalesce(s->>'stage','')NOT IN('private_planner','public_realizer')OR coalesce(s->>'dispatchId','')!~'^de_dispatch_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(s->>'providerCallId','')!~'^de_providercall_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(s->>'authorizationId','')!~'^de_actorstageauth_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(s->>'modelKey','')!~'^[a-z][a-z0-9_]{0,63}$'OR coalesce(s->>'routeHash','')!~'^sha256:[0-9a-f]{64}$'OR coalesce(s->>'outputRightsHash','')!~'^sha256:[0-9a-f]{64}$'THEN RETURN false;END IF;
   FOREACH k IN ARRAY ARRAY['supplierUpperBoundMinor','maxOutputTokens']LOOP
    IF jsonb_typeof(s->k)IS DISTINCT FROM'number'THEN RETURN false;END IF;n:=(s->>k)::numeric;IF n<1 OR n>9007199254740991 OR n<>trunc(n)THEN RETURN false;END IF;
   END LOOP;
   IF(s->>'maxOutputTokens')::numeric>131072 THEN RETURN false;END IF;
  END LOOP;
 END LOOP;RETURN true;
 EXCEPTION WHEN invalid_text_representation OR datetime_field_overflow OR numeric_value_out_of_range THEN RETURN false;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.actor_private_cast_shape_v1(jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.actor_private_cast_shape_v1(jsonb)TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.guard_actor_private_cast_quote_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;p jsonb:=NEW.plan_json::jsonb;calls bigint;total numeric;BEGIN
 PERFORM dreamecho_operations.routing_canonical_json(NEW.plan_json,65536);
 IF NOT dreamecho_operations.actor_private_cast_shape_v1(p)THEN RAISE EXCEPTION 'Exact closed complete cast plan required' USING ERRCODE='23514';END IF;
 SELECT *INTO STRICT q FROM dreamecho_commerce.performance_retail_quotes x WHERE(x.tenant_id,x.principal_id,x.region,x.quote_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id)FOR SHARE;
 IF q.terms_json::jsonb->'procurement'IS DISTINCT FROM((p-ARRAY['quoteId','quoteHash','scopeHash','inputHash','userChargeUnits','expiresAt'])||jsonb_build_object('kind','world_actor_cast'))THEN RAISE EXCEPTION 'User quote itself must freeze every actor private/public call and supplier pool' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_retail_quotes x WHERE(x.tenant_id,x.principal_id,x.region,x.quote_id,x.xmin)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id,pg_current_xact_id()::text::xid))OR(q.required_role,q.purpose_kind)IS DISTINCT FROM('PLAYER','world_turn')OR(p->>'schemaVersion',p->>'quoteId',p->>'quoteHash',p->>'scopeHash',p->>'inputHash',p->>'userChargeUnits')IS DISTINCT FROM('1',q.quote_id::text,q.terms_hash::text,q.owner_scope_hash::text,q.terms_json::jsonb#>>'{task,inputHash}',q.terms_json::jsonb#>>'{price,chargeUnits}')OR(p->>'expiresAt')::timestamptz>q.expires_at_text::timestamptz THEN RAISE EXCEPTION 'Same-TX actual quote, fixed total price and owner/input required' USING ERRCODE='23514';END IF;
 IF jsonb_typeof(p->'actors')IS DISTINCT FROM'array'OR jsonb_array_length(p->'actors')NOT BETWEEN 1 AND 16 THEN RAISE EXCEPTION 'Complete bounded cast required' USING ERRCODE='23514';END IF;
 SELECT count(*),sum((stage->>'supplierUpperBoundMinor')::numeric)INTO calls,total FROM jsonb_array_elements(p->'actors')actor CROSS JOIN LATERAL jsonb_array_elements(actor->'stages')stage;
 IF calls<>(p->>'normalCallLimit')::bigint OR calls NOT BETWEEN 1 AND 32 OR total>(p->>'supplierPoolMinor')::numeric OR(p->>'extraCallLimit')::bigint NOT BETWEEN 0 AND 1 OR((p->>'extraCallLimit')::bigint=0)IS DISTINCT FROM((p->>'extraSupplierPoolMinor')::numeric=0)THEN RAISE EXCEPTION 'Every private/public call needs its own quoted normal budget; extra pool cannot hide missing calls' USING ERRCODE='23514';END IF;
 IF jsonb_array_length(p->'actors')<>(SELECT count(DISTINCT a->>'actorCharacterId')FROM jsonb_array_elements(p->'actors')a)OR calls<>(SELECT count(DISTINCT stage->>'dispatchId')FROM jsonb_array_elements(p->'actors')a CROSS JOIN LATERAL jsonb_array_elements(a->'stages')stage)OR calls<>(SELECT count(DISTINCT stage->>'providerCallId')FROM jsonb_array_elements(p->'actors')a CROSS JOIN LATERAL jsonb_array_elements(a->'stages')stage)OR calls<>(SELECT count(DISTINCT stage->>'authorizationId')FROM jsonb_array_elements(p->'actors')a CROSS JOIN LATERAL jsonb_array_elements(a->'stages')stage)THEN RAISE EXCEPTION 'Actual actors and one-use stage/call/authorization identities must be unique' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(p->'actors')a WHERE NOT(a->>'mode'='private_then_public'AND jsonb_array_length(a->'stages')=2 AND a#>>'{stages,0,stage}'='private_planner'AND a#>>'{stages,1,stage}'='public_realizer'OR a->>'mode'='public_only'AND p->'explicitPublicOnlyConsent'='true'::jsonb AND jsonb_array_length(a->'stages')=1 AND a#>>'{stages,0,stage}'='public_realizer'))THEN RAISE EXCEPTION 'No implicit public-only downgrade or omitted private/public stage' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_private_cast_quote_guard BEFORE INSERT ON dreamecho_operations.actor_private_cast_quotes_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_cast_quote_v1();
CREATE FUNCTION dreamecho_operations.close_actor_private_cast_quote_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.terms_json::jsonb#>>'{procurement,kind}'IS DISTINCT FROM'world_actor_cast'THEN RETURN NULL;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_cast_quotes_v1 q WHERE(q.tenant_id,q.principal_id,q.region,q.quote_id,q.xmin)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id,pg_current_xact_id()::text::xid)
 AND(q.plan_json::jsonb->>'quoteHash',q.plan_json::jsonb->>'scopeHash',q.plan_json::jsonb->>'inputHash',q.plan_json::jsonb->>'userChargeUnits')=(NEW.terms_hash::text,NEW.owner_scope_hash::text,NEW.terms_json::jsonb#>>'{task,inputHash}',NEW.terms_json::jsonb#>>'{price,chargeUnits}')
 AND((q.plan_json::jsonb-ARRAY['quoteId','quoteHash','scopeHash','inputHash','userChargeUnits','expiresAt'])||jsonb_build_object('kind','world_actor_cast'))=NEW.terms_json::jsonb->'procurement')THEN RAISE EXCEPTION 'Actor quote cannot commit without same-TX exact full-cast physical plan freeze' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER actor_private_cast_quote_closed AFTER INSERT ON dreamecho_commerce.performance_retail_quotes DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_actor_private_cast_quote_v1();
CREATE FUNCTION dreamecho_operations.guard_actor_private_cast_admission_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.player_turn_admissions%ROWTYPE;t dreamecho_interaction.turns%ROWTYPE;a dreamecho_interaction.turn_admissions%ROWTYPE;body text;request_body jsonb;BEGIN
 SELECT *INTO STRICT ad FROM dreamecho_commerce.player_turn_admissions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id);
 IF ad.creation_xid<>pg_current_xact_id()OR(ad.quote_id,ad.commit_key,ad.request_fingerprint)IS DISTINCT FROM(NEW.quote_id,NEW.commit_key,NEW.request_fingerprint)THEN RAISE EXCEPTION 'Same-TXA actual existing-wallet turn admission required' USING ERRCODE='23514';END IF;
 SELECT *INTO STRICT t FROM dreamecho_interaction.turns x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id);
 SELECT *INTO STRICT a FROM dreamecho_interaction.turn_admissions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id);
 SELECT x.body INTO STRICT body FROM dreamecho_memory.source_bodies x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,ad.input_source_id);
 request_body:=jsonb_build_object('clientMessageId',t.client_message_id,'expectedWorldRevision',a.expected_revision,'priceAcceptance',jsonb_build_object('kind','performance_quote','quoteId',ad.quote_id,'quoteTag',ad.quote_tag,'priceVersion',ad.price_version,'taskHash',ad.task_hash),'intent',body::jsonb,'locale',a.locale,'actorPrivateCastPlanHash',NEW.plan_hash);
 IF ad.private_compiler_policy IS NOT NULL THEN request_body:=request_body||jsonb_build_object('privatePlaytestCompilerPolicy',ad.private_compiler_policy);END IF;
 IF ad.approved_experiment_policy IS NOT NULL THEN request_body:=request_body||jsonb_build_object('approvedExperimentCompilerPolicy',ad.approved_experiment_policy);END IF;
 IF dreamecho_content.playtest_digest(jsonb_build_object('fingerprintVersion','1','operationType','turn.create','targetId',NEW.branch_id,'body',request_body))IS DISTINCT FROM NEW.request_fingerprint THEN RAISE EXCEPTION 'Exact explicit user acknowledgement of complete actor plan required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_private_cast_admission_guard BEFORE INSERT ON dreamecho_operations.actor_private_cast_admissions_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_cast_admission_v1();

-- Reverse closure is essential: accepting a world_actor_cast parent while
-- omitting its child must never fall back to a cheaper legacy public execution.
CREATE FUNCTION dreamecho_operations.close_actor_private_cast_admission_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_retail_quotes q WHERE(q.tenant_id,q.principal_id,q.region,q.quote_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id)AND q.terms_json::jsonb#>>'{procurement,kind}'='world_actor_cast')THEN RETURN NULL;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_cast_admissions_v1 a JOIN dreamecho_operations.actor_private_cast_quotes_v1 q USING(tenant_id,principal_id,region,quote_id,plan_hash)WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.quote_id,a.commit_key,a.request_fingerprint,a.xmin)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.quote_id,NEW.commit_key,NEW.request_fingerprint,pg_current_xact_id()::text::xid)AND q.plan_json::jsonb->>'inputHash'=NEW.input_hash)THEN RAISE EXCEPTION 'Actor quote requires same-TXA explicit full-cast acknowledgement and admission' USING ERRCODE='23514';END IF;RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER actor_private_cast_admission_closed AFTER INSERT ON dreamecho_commerce.player_turn_admissions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_actor_private_cast_admission_v1();

REVOKE CREATE ON SCHEMA dreamecho_content FROM dreamecho_publication_gate;
RESET ROLE;

-- Source: 0071_actor_private_source_checks.sql; SHA-256 3e8fa4e43d84b5d8dba32588c2e27a70182fec17f52dd0a815cad8645d00bf6a
-- Install after main 71 and before dispatch. Narrow invoker checks only: this
-- does not add an RLS bypass or a second memory/governance authority.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.actor_private_source_current_v1(t text,p text,r text,i text,b text,ref jsonb)RETURNS boolean LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE src dreamecho_memory.sources%ROWTYPE;permission bigint;correction bigint;suppression bigint;ids text[];
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR ref->>'sourceId'IS NULL THEN RETURN false;END IF;
 SELECT *INTO src FROM dreamecho_memory.sources WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=ref->>'sourceId' FOR SHARE;
 IF NOT FOUND OR src.revision IS DISTINCT FROM(ref->>'sourceRevision')::bigint OR src.content_hash IS DISTINCT FROM ref->>'contentHash'OR src.lifecycle<>'ACTIVE'OR dreamecho_memory.source_readable(t,p,r,i,b,src.source_id)IS NOT TRUE THEN RETURN false;END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT src.source_id::text UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.instance_id=i AND d.branch_id=b)SELECT array_agg(id)INTO ids FROM ancestors;
 SELECT coalesce(max(sequence)FILTER(WHERE change_kind='PERMISSION'),0)+(SELECT count(*)FROM dreamecho_memory.source_grants WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=ANY(ids)AND valid_until<=statement_timestamp())+(SELECT count(*)FROM dreamecho_memory.disclosure_grants WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=ANY(ids)AND valid_until<=statement_timestamp()),greatest(coalesce(max(sequence)FILTER(WHERE change_kind='CORRECTION'),0),src.revision)INTO permission,correction FROM dreamecho_memory.source_changes WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=ANY(ids);
 SELECT coalesce(max(x.suppression_epoch),0)INTO suppression FROM dreamecho_memory.profile_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.active AND(x.source_id=src.source_id OR x.facet='*'OR EXISTS(SELECT 1 FROM dreamecho_memory.records m WHERE m.tenant_id=x.tenant_id AND m.principal_id=x.principal_id AND m.region=x.region AND m.instance_id=x.instance_id AND m.branch_id=x.branch_id AND m.source_id=src.source_id AND m.projection->'body'->'fact'->>'facet'=x.facet AND m.projection->'body'->'fact'->>'purpose'=x.purpose));
 RETURN ref->'governanceRevision'=jsonb_build_object('scopeRevision',src.revision,'sourceEpoch',correction,'deletionEpoch',src.deletion_epoch,'suppressionEpoch',suppression,'purposeControlRevision',0,'permissionRevision',permission);
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.actor_private_source_current_v1(text,text,text,text,text,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.actor_private_source_current_v1(text,text,text,text,text,jsonb)TO dreamecho_core;

CREATE FUNCTION dreamecho_operations.actor_private_governance_current_v1(t text,p text,r text,i text,b text,expected jsonb)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)AND EXISTS(
 SELECT 1 FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.read_ready AND g.generation_ready AND expected=(SELECT jsonb_build_object('scopeRevision',g.governance_epoch,'suppressionEpoch',g.suppression_epoch,'sourceEpoch',coalesce(max(sequence)FILTER(WHERE change_kind IN('BLOCKED','ERASED','CORRECTION')),0),'deletionEpoch',coalesce(max(sequence)FILTER(WHERE change_kind='ERASED'),0),'permissionRevision',coalesce(max(sequence)FILTER(WHERE change_kind='PERMISSION'),0),'purposeControlRevision',0)FROM dreamecho_memory.source_changes c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)))
$$;
REVOKE ALL ON FUNCTION dreamecho_operations.actor_private_governance_current_v1(text,text,text,text,text,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.actor_private_governance_current_v1(text,text,text,text,text,jsonb)TO dreamecho_core;
RESET ROLE;

-- Source: 0071_actor_private_task_shape.sql; SHA-256 1efcf605b851dbd18cf0d6db495e1dadd1be751fe7f54d969d27cad440ab1aa2
-- Generated closed unsigned Core task validation; proof is added only after
-- durable consume. No private fields can hide in persisted authorization JSON.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.actor_private_task_shape_v1(j jsonb,job jsonb)RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE a jsonb:=j->'authorization';BEGIN
RETURN coalesce((
(jsonb_typeof(j)='object'AND j?&ARRAY['schemaVersion','authorization','contextPack','options','workingIntent']AND NOT EXISTS(SELECT 1 FROM jsonb_object_keys(j)k WHERE k<>ALL(ARRAY['schemaVersion','authorization','contextPack','options','workingIntent']))
 AND j->>'schemaVersion'='1'
 AND jsonb_typeof(a)='object'AND a?&ARRAY['schemaVersion','protocol','stage','scope','turnId','runId','actorCharacterId','sceneId','worldRevision','dispatchId','providerCallId','providerIdempotencyKey','providerIdentity','configurationHash','routeHash','planHash','releaseHash','roleConsentHash','contextHash','contextCanonicalHash','manifestHash','optionsHash','executionFence','authorityGeneration','maxOutputTokens','supplierUpperBoundMinor','issuedAt','expiresAt','requestHash','authorizationId','outputRightsHash']AND NOT EXISTS(SELECT 1 FROM jsonb_object_keys(a)k WHERE k<>ALL(ARRAY['schemaVersion','protocol','stage','scope','turnId','runId','actorCharacterId','sceneId','worldRevision','dispatchId','providerCallId','providerIdempotencyKey','providerIdentity','configurationHash','routeHash','planHash','releaseHash','roleConsentHash','contextHash','contextCanonicalHash','manifestHash','optionsHash','executionFence','authorityGeneration','maxOutputTokens','supplierUpperBoundMinor','issuedAt','expiresAt','requestHash','authorizationId','outputRightsHash']))
 AND (jsonb_typeof(a->'schemaVersion')='string' AND (a->'schemaVersion'#>>'{}')='1')
 AND (jsonb_typeof(a->'protocol')='string' AND (a->'protocol'#>>'{}')='dreamecho.actor_private_planner.v1')
 AND (jsonb_typeof(a->'stage')='string' AND (a->'stage'#>>'{}')='private_planner')
 AND jsonb_typeof(a->'scope')='object'AND a->'scope'?&ARRAY['tenantId','instanceId','branchId']AND NOT EXISTS(SELECT 1 FROM jsonb_object_keys(a->'scope')k WHERE k<>ALL(ARRAY['tenantId','instanceId','branchId']))AND (jsonb_typeof(a->'scope'->'tenantId')='string' AND (a->'scope'->'tenantId'#>>'{}')~'^de_tenant_[0-9a-hjkmnp-tv-z]{26}$')AND (jsonb_typeof(a->'scope'->'instanceId')='string' AND (a->'scope'->'instanceId'#>>'{}')~'^de_instance_[0-9a-hjkmnp-tv-z]{26}$')AND (jsonb_typeof(a->'scope'->'branchId')='string' AND (a->'scope'->'branchId'#>>'{}')~'^de_branch_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'turnId')='string' AND (a->'turnId'#>>'{}')~'^de_turn_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'runId')='string' AND (a->'runId'#>>'{}')~'^de_run_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'actorCharacterId')='string' AND (a->'actorCharacterId'#>>'{}')~'^de_character_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'sceneId')='string' AND (a->'sceneId'#>>'{}')~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'worldRevision')='number' AND (a->'worldRevision'#>>'{}')::numeric=trunc((a->'worldRevision'#>>'{}')::numeric) AND (a->'worldRevision'#>>'{}')::numeric BETWEEN 0 AND 9007199254740991)
 AND (jsonb_typeof(a->'dispatchId')='string' AND (a->'dispatchId'#>>'{}')~'^de_dispatch_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'providerCallId')='string' AND (a->'providerCallId'#>>'{}')~'^de_providercall_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'providerIdempotencyKey')='string' AND length((a->'providerIdempotencyKey'#>>'{}')) BETWEEN 1 AND 128)
 AND (jsonb_typeof(a->'providerIdentity')='string' AND length((a->'providerIdentity'#>>'{}')) BETWEEN 1 AND 256)
 AND (jsonb_typeof(a->'configurationHash')='string' AND (a->'configurationHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'routeHash')='string' AND (a->'routeHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'planHash')='string' AND (a->'planHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'releaseHash')='string' AND (a->'releaseHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'roleConsentHash')='string' AND (a->'roleConsentHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'contextHash')='string' AND (a->'contextHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'contextCanonicalHash')='string' AND (a->'contextCanonicalHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'manifestHash')='string' AND (a->'manifestHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'optionsHash')='string' AND (a->'optionsHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'executionFence')='number' AND (a->'executionFence'#>>'{}')::numeric=trunc((a->'executionFence'#>>'{}')::numeric) AND (a->'executionFence'#>>'{}')::numeric BETWEEN 1 AND 9007199254740991)
 AND (jsonb_typeof(a->'authorityGeneration')='number' AND (a->'authorityGeneration'#>>'{}')::numeric=trunc((a->'authorityGeneration'#>>'{}')::numeric) AND (a->'authorityGeneration'#>>'{}')::numeric BETWEEN 1 AND 9007199254740991)
 AND (jsonb_typeof(a->'maxOutputTokens')='number' AND (a->'maxOutputTokens'#>>'{}')::numeric=trunc((a->'maxOutputTokens'#>>'{}')::numeric) AND (a->'maxOutputTokens'#>>'{}')::numeric BETWEEN 1 AND 131072)
 AND (jsonb_typeof(a->'supplierUpperBoundMinor')='number' AND (a->'supplierUpperBoundMinor'#>>'{}')::numeric=trunc((a->'supplierUpperBoundMinor'#>>'{}')::numeric) AND (a->'supplierUpperBoundMinor'#>>'{}')::numeric BETWEEN 1 AND 9007199254740991)
 AND (jsonb_typeof(a->'issuedAt')='string' AND (a->'issuedAt'#>>'{}')::timestamptz IS NOT NULL)
 AND (jsonb_typeof(a->'expiresAt')='string' AND (a->'expiresAt'#>>'{}')::timestamptz IS NOT NULL)
 AND (jsonb_typeof(a->'requestHash')='string' AND (a->'requestHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'authorizationId')='string' AND (a->'authorizationId'#>>'{}')~'^de_actorstageauth_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'outputRightsHash')='string' AND (a->'outputRightsHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND jsonb_typeof(j->'contextPack')='object'
 AND jsonb_typeof(j->'options')='array'
 AND jsonb_typeof(j->'workingIntent')='object')
 OR (jsonb_typeof(j)='object'AND j?&ARRAY['schemaVersion','authorization','contextPack','publicCertificate','executionManifest','workingIntent']AND NOT EXISTS(SELECT 1 FROM jsonb_object_keys(j)k WHERE k<>ALL(ARRAY['schemaVersion','authorization','contextPack','publicCertificate','executionManifest','workingIntent']))
 AND j->>'schemaVersion'='1'
 AND jsonb_typeof(a)='object'AND a?&ARRAY['schemaVersion','scope','turnId','runId','actorCharacterId','sceneId','worldRevision','dispatchId','providerCallId','providerIdempotencyKey','providerIdentity','configurationHash','routeHash','contextHash','executionFence','authorityGeneration','maxOutputTokens','supplierUpperBoundMinor','issuedAt','expiresAt','requestHash','authorizationId','outputRightsHash','protocol','stage','publicContextCanonicalHash','publicCertificateHash','publicManifestHash']AND NOT EXISTS(SELECT 1 FROM jsonb_object_keys(a)k WHERE k<>ALL(ARRAY['schemaVersion','scope','turnId','runId','actorCharacterId','sceneId','worldRevision','dispatchId','providerCallId','providerIdempotencyKey','providerIdentity','configurationHash','routeHash','contextHash','executionFence','authorityGeneration','maxOutputTokens','supplierUpperBoundMinor','issuedAt','expiresAt','requestHash','authorizationId','outputRightsHash','protocol','stage','publicContextCanonicalHash','publicCertificateHash','publicManifestHash']))
 AND (jsonb_typeof(a->'schemaVersion')='string' AND (a->'schemaVersion'#>>'{}')='1')
 AND jsonb_typeof(a->'scope')='object'AND a->'scope'?&ARRAY['tenantId','instanceId','branchId']AND NOT EXISTS(SELECT 1 FROM jsonb_object_keys(a->'scope')k WHERE k<>ALL(ARRAY['tenantId','instanceId','branchId']))AND (jsonb_typeof(a->'scope'->'tenantId')='string' AND (a->'scope'->'tenantId'#>>'{}')~'^de_tenant_[0-9a-hjkmnp-tv-z]{26}$')AND (jsonb_typeof(a->'scope'->'instanceId')='string' AND (a->'scope'->'instanceId'#>>'{}')~'^de_instance_[0-9a-hjkmnp-tv-z]{26}$')AND (jsonb_typeof(a->'scope'->'branchId')='string' AND (a->'scope'->'branchId'#>>'{}')~'^de_branch_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'turnId')='string' AND (a->'turnId'#>>'{}')~'^de_turn_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'runId')='string' AND (a->'runId'#>>'{}')~'^de_run_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'actorCharacterId')='string' AND (a->'actorCharacterId'#>>'{}')~'^de_character_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'sceneId')='string' AND (a->'sceneId'#>>'{}')~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'worldRevision')='number' AND (a->'worldRevision'#>>'{}')::numeric=trunc((a->'worldRevision'#>>'{}')::numeric) AND (a->'worldRevision'#>>'{}')::numeric BETWEEN 0 AND 9007199254740991)
 AND (jsonb_typeof(a->'dispatchId')='string' AND (a->'dispatchId'#>>'{}')~'^de_dispatch_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'providerCallId')='string' AND (a->'providerCallId'#>>'{}')~'^de_providercall_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'providerIdempotencyKey')='string' AND length((a->'providerIdempotencyKey'#>>'{}')) BETWEEN 1 AND 128)
 AND (jsonb_typeof(a->'providerIdentity')='string' AND length((a->'providerIdentity'#>>'{}')) BETWEEN 1 AND 256)
 AND (jsonb_typeof(a->'configurationHash')='string' AND (a->'configurationHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'routeHash')='string' AND (a->'routeHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'contextHash')='string' AND (a->'contextHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'executionFence')='number' AND (a->'executionFence'#>>'{}')::numeric=trunc((a->'executionFence'#>>'{}')::numeric) AND (a->'executionFence'#>>'{}')::numeric BETWEEN 1 AND 9007199254740991)
 AND (jsonb_typeof(a->'authorityGeneration')='number' AND (a->'authorityGeneration'#>>'{}')::numeric=trunc((a->'authorityGeneration'#>>'{}')::numeric) AND (a->'authorityGeneration'#>>'{}')::numeric BETWEEN 1 AND 9007199254740991)
 AND (jsonb_typeof(a->'maxOutputTokens')='number' AND (a->'maxOutputTokens'#>>'{}')::numeric=trunc((a->'maxOutputTokens'#>>'{}')::numeric) AND (a->'maxOutputTokens'#>>'{}')::numeric BETWEEN 1 AND 131072)
 AND (jsonb_typeof(a->'supplierUpperBoundMinor')='number' AND (a->'supplierUpperBoundMinor'#>>'{}')::numeric=trunc((a->'supplierUpperBoundMinor'#>>'{}')::numeric) AND (a->'supplierUpperBoundMinor'#>>'{}')::numeric BETWEEN 1 AND 9007199254740991)
 AND (jsonb_typeof(a->'issuedAt')='string' AND (a->'issuedAt'#>>'{}')::timestamptz IS NOT NULL)
 AND (jsonb_typeof(a->'expiresAt')='string' AND (a->'expiresAt'#>>'{}')::timestamptz IS NOT NULL)
 AND (jsonb_typeof(a->'requestHash')='string' AND (a->'requestHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'authorizationId')='string' AND (a->'authorizationId'#>>'{}')~'^de_actorstageauth_[0-9a-hjkmnp-tv-z]{26}$')
 AND (jsonb_typeof(a->'outputRightsHash')='string' AND (a->'outputRightsHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'protocol')='string' AND (a->'protocol'#>>'{}')='dreamecho.actor_public_realizer.v1')
 AND (jsonb_typeof(a->'stage')='string' AND (a->'stage'#>>'{}')='public_realizer')
 AND (jsonb_typeof(a->'publicContextCanonicalHash')='string' AND (a->'publicContextCanonicalHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'publicCertificateHash')='string' AND (a->'publicCertificateHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND (jsonb_typeof(a->'publicManifestHash')='string' AND (a->'publicManifestHash'#>>'{}')~'^sha256:[0-9a-f]{64}$')
 AND jsonb_typeof(j->'contextPack')='object'
 AND jsonb_typeof(j->'publicCertificate')='object'
 AND jsonb_typeof(j->'executionManifest')='object'
 AND jsonb_typeof(j->'workingIntent')='object'))AND jsonb_typeof(job)='object'AND job?&ARRAY['jobId','claimId','workerId','leaseGeneration','leaseServiceVersion']AND NOT EXISTS(SELECT 1 FROM jsonb_object_keys(job)k WHERE k<>ALL(ARRAY['jobId','claimId','workerId','leaseGeneration','leaseServiceVersion']))AND (jsonb_typeof(job->'jobId')='string' AND (job->'jobId'#>>'{}')~'^de_job_[0-9a-hjkmnp-tv-z]{26}$')AND (jsonb_typeof(job->'claimId')='string' AND (job->'claimId'#>>'{}')~'^de_claim_[0-9a-hjkmnp-tv-z]{26}$')AND (jsonb_typeof(job->'workerId')='string' AND (job->'workerId'#>>'{}')~'^de_worker_[0-9a-hjkmnp-tv-z]{26}$')AND (jsonb_typeof(job->'leaseGeneration')='number' AND (job->'leaseGeneration'#>>'{}')::numeric=trunc((job->'leaseGeneration'#>>'{}')::numeric) AND (job->'leaseGeneration'#>>'{}')::numeric BETWEEN 1 AND 9007199254740991)AND (jsonb_typeof(job->'leaseServiceVersion')='number' AND (job->'leaseServiceVersion'#>>'{}')::numeric=trunc((job->'leaseServiceVersion'#>>'{}')::numeric) AND (job->'leaseServiceVersion'#>>'{}')::numeric BETWEEN 1 AND 9007199254740991),false);
EXCEPTION WHEN data_exception THEN RETURN false;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.actor_private_task_shape_v1(jsonb,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.actor_private_task_shape_v1(jsonb,jsonb)TO dreamecho_core;
RESET ROLE;

-- Source: 0071_actor_private_dispatch.sql; SHA-256 6cab5b8251fb26c9776f370b6e0c34c710695b63e04f0da6b76ec3fd7716ee29
-- SCRATCH continuation after 0071_actor_private_planner and 0070 World-actor
-- mechanical extension. Root owns installation. No private body is persisted.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.actor_private_runtime_routes_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 stage text NOT NULL CHECK(stage IN('private_planner','public_realizer')),
 model_key text NOT NULL CHECK(model_key~'^[a-z][a-z0-9_]{0,63}$'),route_hash dreamecho_identity.digest NOT NULL,
 output_rights_hash dreamecho_identity.digest NOT NULL,
 runtime_authorization_id dreamecho_identity.opaque_id NOT NULL,runtime_authorization_revision dreamecho_identity.safe_counter NOT NULL,
 active boolean NOT NULL,valid_until timestamptz NOT NULL,
 approval_operation_id dreamecho_identity.opaque_id NOT NULL,approval_hash dreamecho_identity.digest NOT NULL,
 approval_json text NOT NULL CHECK(octet_length(approval_json)BETWEEN 2 AND 16384),
 PRIMARY KEY(tenant_id,region,stage,route_hash),
 FOREIGN KEY(tenant_id,region,runtime_authorization_id,runtime_authorization_revision)REFERENCES dreamecho_operations.player_text_runtime_authorizations(tenant_id,region,authorization_id,revision)
);
CREATE FUNCTION dreamecho_operations.guard_actor_private_runtime_route_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb;BEGIN
 IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()THEN RAISE EXCEPTION 'Audited independent actor-purpose physical route required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'AND((to_jsonb(NEW)-'active')IS DISTINCT FROM(to_jsonb(OLD)-'active')OR NOT OLD.active OR NEW.active)THEN RAISE EXCEPTION 'Immutable actor-purpose approval may only be revoked' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(NEW.approval_json,16384);j:=NEW.approval_json::jsonb;
 IF NOT(j?&ARRAY['schemaVersion','stage','modelKey','routeHash','outputRightsHash','runtimeAuthorizationId','runtimeAuthorizationRevision','validUntil','approvalOperationId','declaration'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(j)k WHERE k<>ALL(ARRAY['schemaVersion','stage','modelKey','routeHash','outputRightsHash','runtimeAuthorizationId','runtimeAuthorizationRevision','validUntil','approvalOperationId','declaration']))
 OR(j->>'schemaVersion',j->>'stage',j->>'modelKey',j->>'routeHash',j->>'outputRightsHash',j->>'runtimeAuthorizationId',(j->>'runtimeAuthorizationRevision')::bigint,(j->>'validUntil')::timestamptz,j->>'approvalOperationId',j->>'declaration')IS DISTINCT FROM('1',NEW.stage,NEW.model_key,NEW.route_hash::text,NEW.output_rights_hash::text,NEW.runtime_authorization_id::text,NEW.runtime_authorization_revision,NEW.valid_until,NEW.approval_operation_id::text,'i_authorize_this_physical_route_for_exact_actor_stage')
 OR NEW.approval_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(NEW.approval_json)
 THEN RAISE EXCEPTION 'Exact closed actor-purpose approval required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_route_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.actor_private_runtime_routes_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_runtime_route_v1();
ALTER TABLE dreamecho_operations.actor_private_runtime_routes_v1 ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.actor_private_runtime_routes_v1 FORCE ROW LEVEL SECURITY;
CREATE POLICY actor_route_admin ON dreamecho_operations.actor_private_runtime_routes_v1 TO dreamecho_core USING(dreamecho_operations.routing_infrastructure_admin())WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
CREATE POLICY actor_route_assigned ON dreamecho_operations.actor_private_runtime_routes_v1 FOR SELECT TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.player_text_runtime_authorizations a WHERE(a.tenant_id,a.region,a.authorization_id,a.revision)=(actor_private_runtime_routes_v1.tenant_id,actor_private_runtime_routes_v1.region,actor_private_runtime_routes_v1.runtime_authorization_id,actor_private_runtime_routes_v1.runtime_authorization_revision)AND a.execution_login::text=session_user::text));
GRANT SELECT,INSERT,UPDATE(active)ON dreamecho_operations.actor_private_runtime_routes_v1 TO dreamecho_core;
REVOKE ALL ON dreamecho_operations.actor_private_runtime_routes_v1 FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;

-- Shared invocation at quotation and actual TxA acceptance. This is an invoker
-- checker over current RLS-visible sources, never a second permission authority.
CREATE FUNCTION dreamecho_operations.assert_actor_private_cast_sources_v1(q dreamecho_commerce.performance_retail_quotes,p jsonb)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE member jsonb;step jsonb;binding jsonb;prior_observer text:=coalesce(current_setting('dreamecho.observer_id',true),'');BEGIN
 IF q.expires_at_text::timestamptz<=clock_timestamp()OR(p->>'expiresAt')::timestamptz<=clock_timestamp()THEN RAISE EXCEPTION 'Expired actor quote is original evidence only' USING ERRCODE='55000';END IF;
 IF NOT dreamecho_operations.object_matches(q.instance_id,q.branch_id)OR prior_observer<>''OR NOT EXISTS(SELECT 1 FROM dreamecho_world.branches b WHERE(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.revision)=(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,(q.terms_json::jsonb#>>'{task,purpose,expectedWorldRevision}')::bigint))THEN RAISE EXCEPTION 'Actual current public World quotation scope required' USING ERRCODE='23514';END IF;
 IF(SELECT jsonb_agg(x.character_id::text ORDER BY x.character_id)FROM dreamecho_world.runtime_characters x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)AND x.present)IS DISTINCT FROM(SELECT jsonb_agg(x->>'actorCharacterId'ORDER BY x->>'actorCharacterId')FROM jsonb_array_elements(p->'actors')x)THEN RAISE EXCEPTION 'Quote must cover the exact entire current cast' USING ERRCODE='23514';END IF;
 FOR member IN SELECT value FROM jsonb_array_elements(p->'actors')LOOP
  IF member->>'mode'IS DISTINCT FROM'private_then_public'THEN RAISE EXCEPTION 'Public-only cast fallback is not enabled' USING ERRCODE='55000';END IF;
  PERFORM set_config('dreamecho.observer_id',member->>'actorCharacterId',true);
  binding:=dreamecho_content.actor_private_policy_binding_v1(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,member->>'actorCharacterId',p->>'releaseHash');
  IF binding IS NULL OR(binding->>'privateReadConsentHash',binding->>'privatePlanningConsentHash',binding#>>'{configuration,privateModelKey}',binding#>>'{configuration,publicModelKey}')IS DISTINCT FROM(member->>'privateReadConsentHash',member->>'privatePlanningConsentHash',member#>>'{stages,0,modelKey}',member#>>'{stages,1,modelKey}')OR(binding->>'expiresAt')::timestamptz<q.expires_at_text::timestamptz THEN RAISE EXCEPTION 'Every quoted actor requires current separate purpose/configuration consent' USING ERRCODE='42501';END IF;
  PERFORM set_config('dreamecho.observer_id',prior_observer,true);
  FOR step IN SELECT value FROM jsonb_array_elements(member->'stages')LOOP
   IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_runtime_routes_v1 r JOIN dreamecho_operations.player_text_runtime_authorizations a ON(a.tenant_id,a.region,a.authorization_id,a.revision)=(r.tenant_id,r.region,r.runtime_authorization_id,r.runtime_authorization_revision)WHERE(r.tenant_id,r.region,r.stage,r.model_key,r.route_hash,r.output_rights_hash)=(q.tenant_id,q.region,step->>'stage',step->>'modelKey',step->>'routeHash',step->>'outputRightsHash')AND r.active AND r.valid_until>=q.expires_at_text::timestamptz AND a.active AND a.is_current AND a.supplier_currency=p->>'supplierCurrency'AND a.max_output_tokens>=(step->>'maxOutputTokens')::bigint AND a.supplier_upper_bound_minor>=(step->>'supplierUpperBoundMinor')::bigint)THEN RAISE EXCEPTION 'Each quoted private/public stage requires a real reviewed affordable route' USING ERRCODE='55000';END IF;
  END LOOP;
 END LOOP;
END $$;
REVOKE ALL ON FUNCTION dreamecho_operations.assert_actor_private_cast_sources_v1(dreamecho_commerce.performance_retail_quotes,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.assert_actor_private_cast_sources_v1(dreamecho_commerce.performance_retail_quotes,jsonb)TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.guard_actor_private_quote_sources_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;BEGIN
 SELECT *INTO STRICT q FROM dreamecho_commerce.performance_retail_quotes x WHERE(x.tenant_id,x.principal_id,x.region,x.quote_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id);
 PERFORM dreamecho_operations.assert_actor_private_cast_sources_v1(q,NEW.plan_json::jsonb);RETURN NEW;
END $$;
CREATE TRIGGER actor_private_quote_sources BEFORE INSERT ON dreamecho_operations.actor_private_cast_quotes_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_quote_sources_v1();
CREATE FUNCTION dreamecho_operations.guard_actor_private_admission_sources_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;p jsonb;BEGIN
 SELECT *INTO STRICT q FROM dreamecho_commerce.performance_retail_quotes x WHERE(x.tenant_id,x.principal_id,x.region,x.quote_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id);
 SELECT x.plan_json::jsonb INTO STRICT p FROM dreamecho_operations.actor_private_cast_quotes_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.quote_id,x.plan_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.quote_id,NEW.plan_hash);
 IF(q.instance_id,q.branch_id)IS DISTINCT FROM(NEW.instance_id,NEW.branch_id)THEN RAISE EXCEPTION 'Quoted actual World scope must match admission' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.assert_actor_private_cast_sources_v1(q,p);RETURN NEW;
END $$;
CREATE TRIGGER actor_private_admission_sources BEFORE INSERT ON dreamecho_operations.actor_private_cast_admissions_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_admission_sources_v1();

CREATE TABLE dreamecho_operations.actor_private_dispatch_consumptions_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 dispatch_id dreamecho_identity.opaque_id PRIMARY KEY,provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 authorization_id dreamecho_identity.opaque_id NOT NULL UNIQUE,attempt_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 stage text NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,quote_id dreamecho_identity.opaque_id NOT NULL,plan_hash dreamecho_identity.digest NOT NULL,
 runtime_authorization_id dreamecho_identity.opaque_id NOT NULL,runtime_authorization_revision dreamecho_identity.safe_counter NOT NULL,
 route_hash dreamecho_identity.digest NOT NULL,configuration_hash dreamecho_identity.digest NOT NULL,output_rights_hash dreamecho_identity.digest NOT NULL,
 physical_binding_hash dreamecho_identity.digest NOT NULL,provider_identity text NOT NULL,provider_profile_key text NOT NULL,provider_model_key text NOT NULL,provider_idempotency_key text NOT NULL UNIQUE,
 supplier_currency text NOT NULL,supplier_upper_bound_minor dreamecho_identity.safe_counter NOT NULL CHECK(supplier_upper_bound_minor>0),max_output_tokens dreamecho_identity.safe_counter NOT NULL CHECK(max_output_tokens BETWEEN 1 AND 131072),
 request_hash dreamecho_identity.digest NOT NULL,context_hash dreamecho_identity.digest NOT NULL,manifest_hash dreamecho_identity.digest NOT NULL,
 job_id dreamecho_identity.opaque_id NOT NULL,claim_id dreamecho_identity.opaque_id NOT NULL,worker_id dreamecho_identity.opaque_id NOT NULL,lease_generation dreamecho_identity.safe_counter NOT NULL,lease_service_version dreamecho_identity.safe_counter NOT NULL,
 fence dreamecho_identity.safe_counter NOT NULL,authority_generation dreamecho_identity.safe_counter NOT NULL,
 authorization_json text NOT NULL CHECK(octet_length(authorization_json)BETWEEN 2 AND 16384),
 consumed_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 UNIQUE(tenant_id,principal_id,region,dispatch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,dispatch_id)REFERENCES dreamecho_operations.actor_private_stages_v1,
 FOREIGN KEY(tenant_id,principal_id,region,quote_id,plan_hash)REFERENCES dreamecho_operations.actor_private_cast_quotes_v1(tenant_id,principal_id,region,quote_id,plan_hash),
 FOREIGN KEY(tenant_id,region,stage,route_hash)REFERENCES dreamecho_operations.actor_private_runtime_routes_v1,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,job_id)REFERENCES dreamecho_operations.jobs,
 CHECK(expires_at>consumed_at),CHECK(authorization_id~'^de_actorstageauth_[0-9a-hjkmnp-tv-z]{26}$'),CHECK(attempt_id~'^de_routeattempt_[0-9a-hjkmnp-tv-z]{26}$')
);
CREATE TABLE dreamecho_operations.actor_private_dispatch_observations_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 dispatch_id dreamecho_identity.opaque_id NOT NULL PRIMARY KEY,provider_call_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 request_hash dreamecho_identity.digest NOT NULL,response_hash dreamecho_identity.digest NOT NULL,
 status text NOT NULL CHECK(status IN('proposed','rejected','not_sent','unknown')),
 selected_option_id dreamecho_identity.opaque_id,transport_json jsonb NOT NULL CHECK(octet_length(transport_json::text)<=32768),observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(tenant_id,principal_id,region,dispatch_id)REFERENCES dreamecho_operations.actor_private_dispatch_consumptions_v1(tenant_id,principal_id,region,dispatch_id)
);
DO $scope$DECLARE n text;BEGIN FOREACH n IN ARRAY ARRAY['actor_private_dispatch_consumptions_v1','actor_private_dispatch_observations_v1']LOOP
 EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY actor_dispatch_scope ON dreamecho_operations.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 EXECUTE format('GRANT SELECT,INSERT ON dreamecho_operations.%I TO dreamecho_core',n);EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
 EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;END $scope$;

-- Core may insert only through this function's transient-evidence guard, not by
-- fabricating a row that happens to have the same identifiers and hashes.
CREATE FUNCTION dreamecho_operations.guard_actor_private_consumption_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.creation_xid<>pg_current_xact_id()THEN RAISE EXCEPTION 'Actual actor stage consumption boundary required' USING ERRCODE='42501';END IF;
 -- GUCs are only transient input, never authority. The full independent guard
 -- rechecks their real receipt/World/worker/quote/route bindings below.
 PERFORM dreamecho_operations.validate_actor_private_dispatch_v1(nullif(current_setting('dreamecho.actor_private_request',true),''),nullif(current_setting('dreamecho.actor_private_job',true),'')::jsonb,NEW.attempt_id,to_jsonb(NEW));
 RETURN NEW;
END $$;
CREATE TRIGGER actor_consumption_guard BEFORE INSERT ON dreamecho_operations.actor_private_dispatch_consumptions_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_consumption_v1();

CREATE FUNCTION dreamecho_operations.validate_actor_private_dispatch_v1(raw text,job_binding jsonb,attempt text,proposed jsonb)RETURNS timestamptz LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j jsonb;a jsonb;cp jsonb;manifest jsonb;st dreamecho_operations.actor_private_stages_v1%ROWTYPE;rt dreamecho_operations.actor_private_runtime_routes_v1%ROWTYPE;auth dreamecho_operations.player_text_runtime_authorizations%ROWTYPE;job dreamecho_operations.jobs%ROWTYPE;ctrl dreamecho_interaction.turn_controls%ROWTYPE;writer dreamecho_operations.authority_continuity%ROWTYPE;plan jsonb;member jsonb;stage_plan jsonb;receipt jsonb;source jsonb;src dreamecho_memory.sources%ROWTYPE;binding jsonb;now_at timestamptz;lim bigint;expected dreamecho_operations.actor_private_dispatch_consumptions_v1%ROWTYPE;prior_observer text:=coalesce(current_setting('dreamecho.observer_id',true),'');prior_raw text:=coalesce(current_setting('dreamecho.actor_private_request',true),'');prior_job text:=coalesce(current_setting('dreamecho.actor_private_job',true),'');
BEGIN
 IF raw IS NULL OR job_binding IS NULL OR current_role<>'dreamecho_core'OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'Current actual World worker required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(raw,1179648);j:=raw::jsonb;a:=j->'authorization';cp:=j->'contextPack';
 IF dreamecho_operations.actor_private_task_shape_v1(j,job_binding)IS NOT TRUE OR(a->>'expiresAt')::timestamptz>(a->>'issuedAt')::timestamptz+interval '2 minutes'THEN RAISE EXCEPTION 'Closed exact bounded actor task required' USING ERRCODE='23514';END IF;
 SELECT *INTO STRICT st FROM dreamecho_operations.actor_private_stages_v1 x WHERE x.dispatch_id=a->>'dispatchId'FOR UPDATE;
 IF NOT dreamecho_operations.object_matches(st.instance_id,st.branch_id)OR st.state<>'PREPARED'OR st.request_hash IS DISTINCT FROM a->>'requestHash'OR EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 x WHERE x.dispatch_id=st.dispatch_id)THEN RAISE EXCEPTION 'Original actor stage cannot resend' USING ERRCODE='23514';END IF;
 SELECT q.plan_json::jsonb INTO STRICT plan FROM dreamecho_operations.actor_private_cast_admissions_v1 d JOIN dreamecho_operations.actor_private_cast_quotes_v1 q USING(tenant_id,principal_id,region,quote_id,plan_hash)WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id,d.commit_key,d.request_fingerprint,d.plan_hash)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.turn_id,st.run_id,st.commit_key,st.input_fingerprint,st.plan_hash);
 SELECT x INTO STRICT member FROM jsonb_array_elements(plan->'actors')x WHERE x->>'actorCharacterId'=st.observer_id;
 SELECT x INTO STRICT stage_plan FROM jsonb_array_elements(member->'stages')x WHERE x->>'dispatchId'=st.dispatch_id;
 SELECT *INTO STRICT rt FROM dreamecho_operations.actor_private_runtime_routes_v1 x WHERE(x.tenant_id,x.region,x.stage,x.route_hash,x.model_key)=(st.tenant_id,st.region,st.stage,a->>'routeHash',stage_plan->>'modelKey')AND active FOR SHARE;
 SELECT *INTO STRICT auth FROM dreamecho_operations.player_text_runtime_authorizations x WHERE(x.tenant_id,x.region,x.authorization_id,x.revision)=(rt.tenant_id,rt.region,rt.runtime_authorization_id,rt.runtime_authorization_revision)AND active AND is_current AND execution_login::text=session_user::text FOR SHARE;
 SELECT *INTO STRICT writer FROM dreamecho_operations.authority_continuity x WHERE(x.tenant_id,x.principal_id,x.region)=(st.tenant_id,st.principal_id,st.region)ORDER BY generation DESC LIMIT 1 FOR SHARE;
 PERFORM 1 FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id)AND g.read_ready AND g.generation_ready AND g.governance_epoch=(cp#>>'{governanceRevision,scopeRevision}')::bigint AND g.suppression_epoch=(cp#>>'{governanceRevision,suppressionEpoch}')::bigint FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Current governed context required' USING ERRCODE='23514';END IF;
 PERFORM 1 FROM dreamecho_world.branches b JOIN dreamecho_world.runtime_scenes scene USING(tenant_id,principal_id,region,instance_id,branch_id)JOIN dreamecho_world.runtime_characters actor USING(tenant_id,principal_id,region,instance_id,branch_id)WHERE(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.active_turn_id,b.revision,scene.scene_id,actor.character_id,actor.present)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.turn_id,(a->>'worldRevision')::bigint,a->>'sceneId',st.observer_id,true)FOR UPDATE OF b;
 IF NOT FOUND THEN RAISE EXCEPTION 'Current actual World actor required' USING ERRCODE='23514';END IF;
 SELECT *INTO STRICT ctrl FROM dreamecho_interaction.turn_controls x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.turn_id,st.run_id)FOR UPDATE;
 SELECT *INTO STRICT job FROM dreamecho_operations.jobs x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id,x.job_id)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.turn_id,st.run_id,job_binding->>'jobId')FOR UPDATE;
 SELECT max_in_flight INTO STRICT lim FROM dreamecho_operations.provider_physical_roots x WHERE(x.tenant_id,x.region,x.physical_binding_hash)=(st.tenant_id,st.region,auth.physical_binding_hash)FOR UPDATE;
 now_at:=clock_timestamp();
 IF ctrl.business_outcome<>'OPEN'OR ctrl.active_commit_attempt_id IS NOT NULL OR ctrl.execution_status='RECONCILING'OR(ctrl.execution_fence,ctrl.authority_generation)IS DISTINCT FROM(st.fence,st.authority_generation)
 OR writer.ready IS NOT TRUE OR writer.old_writer_fenced IS NOT TRUE OR writer.generation<>st.authority_generation OR writer.proof_expires_at IS NULL OR writer.proof_expires_at<=now_at OR(writer.history_scope_hash,writer.dispatch_budget_scope_hash,writer.proof_hash)IS DISTINCT FROM(auth.authority_identity_hash,auth.authority_identity_hash,auth.authority_identity_hash)
 OR job.state<>'LEASED'OR job.execution_fence<>st.fence OR(job.claim_id,job.lease_owner,job.lease_generation,job.lease_service_version)IS DISTINCT FROM(job_binding->>'claimId',job_binding->>'workerId',(job_binding->>'leaseGeneration')::bigint,(job_binding->>'leaseServiceVersion')::bigint)OR auth.worker_id<>job.lease_owner
 OR job.lease_until<=now_at OR job.deadline_at<=now_at OR rt.valid_until<=now_at OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.worker_services x WHERE x.service_login=job.worker_service_login AND x.region=st.region AND x.active AND x.authorization_version=job.lease_service_version)
 OR(a->>'expiresAt')::timestamptz>least(job.lease_until,job.deadline_at,rt.valid_until,(plan->>'expiresAt')::timestamptz)OR(a->>'expiresAt')::timestamptz<=now_at OR(a->>'issuedAt')::timestamptz>now_at
 THEN RAISE EXCEPTION 'Actual current original claim, fence, authority and bounded lease required' USING ERRCODE='42501';END IF;
 IF(a->>'stage',a->>'actorCharacterId',a->>'turnId',a->>'runId',a->>'providerCallId',a->>'contextHash',a->>'authorizationId',a->>'providerIdentity',a->>'configurationHash',a->>'outputRightsHash')IS DISTINCT FROM(st.stage,st.observer_id::text,st.turn_id::text,st.run_id::text,st.provider_call_id::text,st.context_hash::text,stage_plan->>'authorizationId',auth.provider_identity,auth.configuration_hash::text,rt.output_rights_hash::text)
 OR(a#>>'{scope,tenantId}',a#>>'{scope,instanceId}',a#>>'{scope,branchId}')IS DISTINCT FROM(st.tenant_id::text,st.instance_id::text,st.branch_id::text)
 OR(a->>'executionFence')::bigint<>st.fence OR(a->>'authorityGeneration')::bigint<>st.authority_generation
 OR(a->>'maxOutputTokens')::bigint IS DISTINCT FROM(stage_plan->>'maxOutputTokens')::bigint OR(a->>'maxOutputTokens')::bigint>auth.max_output_tokens
 OR(a->>'supplierUpperBoundMinor')::bigint IS DISTINCT FROM(stage_plan->>'supplierUpperBoundMinor')::bigint OR(a->>'supplierUpperBoundMinor')::bigint>auth.supplier_upper_bound_minor OR plan->>'supplierCurrency'IS DISTINCT FROM auth.supplier_currency
 OR stage_plan->>'routeHash'IS DISTINCT FROM rt.route_hash::text OR stage_plan->>'outputRightsHash'IS DISTINCT FROM rt.output_rights_hash::text
 OR a->>'requestHash'IS DISTINCT FROM dreamecho_content.playtest_digest(jsonb_set(j,'{authorization}',a-'requestHash'))
 THEN RAISE EXCEPTION 'Exact quoted per-call one-use task and physical purpose required' USING ERRCODE='23514';END IF;
 IF prior_observer<>''AND(prior_observer<>st.observer_id OR st.stage='public_realizer')THEN RAISE EXCEPTION 'Actor observer scope cannot widen or switch' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.observer_id',CASE WHEN st.stage='private_planner'THEN st.observer_id::text ELSE''END,true);
 IF dreamecho_operations.actor_private_governance_current_v1(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,cp->'governanceRevision')IS NOT TRUE THEN RAISE EXCEPTION 'Exact current actor-scoped governance revision required' USING ERRCODE='23514';END IF;
 SELECT x.receipt INTO STRICT receipt FROM dreamecho_memory.context_receipts x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id,x.context_hash)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.turn_id,st.run_id,st.context_hash);
 IF receipt IS DISTINCT FROM cp->'contextReceipt'OR cp#>>'{contextReceipt,contextHash}'IS DISTINCT FROM dreamecho_content.playtest_digest(jsonb_set(cp,'{contextReceipt}',(cp->'contextReceipt')-'contextHash'))OR(cp->>'role',cp->>'turnId',cp->>'runId',cp#>>'{readScope,observerCharacterId}',cp#>>'{readScope,purpose}')IS DISTINCT FROM('actor',st.turn_id::text,st.run_id::text,st.observer_id::text,'character_response')THEN RAISE EXCEPTION 'Actual complete actor ContextPack receipt required' USING ERRCODE='23514';END IF;
 IF st.stage='private_planner'THEN
  binding:=dreamecho_content.actor_private_policy_binding_v1(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.observer_id,plan->>'releaseHash');
  IF binding IS NULL OR(binding->>'privateReadConsentHash',binding->>'privatePlanningConsentHash')IS DISTINCT FROM(member->>'privateReadConsentHash',member->>'privatePlanningConsentHash')OR cp#>>'{outputAudience,kind}'IS DISTINCT FROM'private_character'OR NOT(cp#>'{readScope,permissions}'?'private_body.read')OR a->>'optionsHash'IS DISTINCT FROM st.options_hash::text OR j->'options'IS DISTINCT FROM st.options_json OR a->>'contextCanonicalHash'IS DISTINCT FROM dreamecho_content.playtest_digest(cp)OR a->>'planHash'IS DISTINCT FROM st.plan_hash::text OR a->>'releaseHash'IS DISTINCT FROM plan->>'releaseHash'OR a->>'roleConsentHash'IS DISTINCT FROM binding->>'roleConsentHash'THEN RAISE EXCEPTION 'Actual separate actor private purpose/finite options required' USING ERRCODE='23514';END IF;
  manifest:=cp->'sourceManifest';
  IF(j#>>'{workingIntent,turnId}',j#>'{workingIntent,readScope}',j#>'{workingIntent,outputAudience}')IS DISTINCT FROM(st.turn_id::text,cp->'readScope',cp->'outputAudience')OR j#>>'{workingIntent,source,contentHash}'IS DISTINCT FROM dreamecho_content.playtest_digest(j#>'{workingIntent,intent}')
  OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.player_turn_admissions f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.turn_id,f.run_id,f.input_source_id,f.input_hash)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.turn_id,st.run_id,j#>>'{workingIntent,source,sourceId}',j#>>'{workingIntent,source,contentHash}'))
  OR NOT(manifest->'sources'@>jsonb_build_array(j#>'{workingIntent,source}'))
  THEN RAISE EXCEPTION 'Actual current input must be in private context receipt and erasure ancestry' USING ERRCODE='23514';END IF;
 ELSE
  IF cp#>>'{outputAudience,kind}'IS DISTINCT FROM'public_scene'OR cp#>'{readScope,permissions}'?'private_body.read'OR cp->'characterBootstrap'IS NOT NULL AND cp->'characterBootstrap'<>'null'::jsonb OR a->>'publicContextCanonicalHash'IS DISTINCT FROM dreamecho_content.playtest_digest(cp)OR a->>'publicCertificateHash'IS DISTINCT FROM dreamecho_content.playtest_digest(j->'publicCertificate')THEN RAISE EXCEPTION 'Independent public-only context and certificate required' USING ERRCODE='23514';END IF;
  manifest:=j->'executionManifest';
  IF(j#>>'{workingIntent,turnId}',j#>'{workingIntent,readScope}',j#>'{workingIntent,outputAudience}')IS DISTINCT FROM(st.turn_id::text,cp->'readScope',cp->'outputAudience')OR j#>>'{workingIntent,source,contentHash}'IS DISTINCT FROM dreamecho_content.playtest_digest(j#>'{workingIntent,intent}')
  OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.player_turn_admissions f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.turn_id,f.run_id,f.input_source_id,f.input_hash)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.turn_id,st.run_id,j#>>'{workingIntent,source,sourceId}',j#>>'{workingIntent,source,contentHash}'))
  OR manifest->'sources'IS DISTINCT FROM(SELECT jsonb_agg(x ORDER BY x->>'sourceId')FROM(SELECT value x FROM jsonb_array_elements(cp#>'{sourceManifest,sources}')UNION SELECT j#>'{workingIntent,source}')u)
  OR manifest->'governanceRevision'IS DISTINCT FROM cp->'governanceRevision'
  THEN RAISE EXCEPTION 'Exact independently public context and actual working-input contribution union required' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.actor_public_declassification_public_v1 cert JOIN dreamecho_memory.sources src ON(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id)=(cert.tenant_id,cert.principal_id,cert.region,cert.instance_id,cert.branch_id,cert.public_source_id)WHERE(cert.tenant_id,cert.principal_id,cert.region,cert.instance_id,cert.branch_id,cert.certificate_id)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,j#>>'{publicCertificate,certificateId}')AND cert.state='ACTIVE'AND cert.expires_at>=(a->>'expiresAt')::timestamptz AND src.content_hash=a->>'publicCertificateHash'AND cp#>'{sourceManifest,sources}'@>jsonb_build_array(jsonb_build_object('sourceId',src.source_id)))THEN RAISE EXCEPTION 'Actual current independently public certificate source required' USING ERRCODE='23514';END IF;
 END IF;
 IF manifest->>'manifestHash'IS DISTINCT FROM st.manifest_hash::text OR manifest->>'manifestHash'IS DISTINCT FROM dreamecho_content.playtest_digest(manifest-'manifestHash')THEN RAISE EXCEPTION 'Exact stage manifest required' USING ERRCODE='23514';END IF;
 IF jsonb_array_length(manifest->'sources')<>(SELECT count(DISTINCT x->>'sourceId')FROM jsonb_array_elements(manifest->'sources')x)THEN RAISE EXCEPTION 'Unique exact stage sources required' USING ERRCODE='23514';END IF;
 FOR source IN SELECT value FROM jsonb_array_elements(manifest->'sources')LOOP
  SELECT *INTO STRICT src FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.revision,x.content_hash)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,source->>'sourceId',(source->>'sourceRevision')::bigint,source->>'contentHash');
  IF dreamecho_operations.actor_private_source_current_v1(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,source)IS NOT TRUE OR(st.stage='public_realizer'AND src.observer_id IS NOT NULL)THEN RAISE EXCEPTION 'Exact current audience-bound source certificate required' USING ERRCODE='42501';END IF;
  IF src.observer_id IS NOT NULL AND(src.observer_id<>st.observer_id OR(SELECT count(DISTINCT permission)FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision,g.observer_id,g.purpose)=(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,src.source_id,src.revision,st.observer_id,'character_response')AND g.permission IN('generation.use','private_body.read')AND g.valid_until>(a->>'expiresAt')::timestamptz)<>2)THEN RAISE EXCEPTION 'Exact still-current actor private use permission required' USING ERRCODE='42501';END IF;
 END LOOP;
 IF dreamecho_operations.player_text_physical_in_flight(st.tenant_id,st.region,auth.physical_binding_hash)>=lim THEN RAISE EXCEPTION 'Shared physical provider capacity unavailable' USING ERRCODE='55000';END IF;
 expected:=ROW(st.tenant_id,st.principal_id,st.region,st.instance_id,st.branch_id,st.turn_id,st.run_id,st.dispatch_id,st.provider_call_id,a->>'authorizationId',attempt,st.stage,st.observer_id,plan->>'quoteId',st.plan_hash,auth.authorization_id,auth.revision,rt.route_hash,auth.configuration_hash,rt.output_rights_hash,auth.physical_binding_hash,auth.provider_identity,auth.provider_profile_key,auth.provider_model_key,a->>'providerIdempotencyKey',auth.supplier_currency,(a->>'supplierUpperBoundMinor')::bigint,(a->>'maxOutputTokens')::bigint,st.request_hash,st.context_hash,st.manifest_hash,job.job_id,job.claim_id,job.lease_owner,job.lease_generation,job.lease_service_version,st.fence,st.authority_generation,dreamecho_operations.routing_jcs_value(a),now_at,(a->>'expiresAt')::timestamptz,pg_current_xact_id());
 PERFORM set_config('dreamecho.observer_id',prior_observer,true);
 IF proposed IS NOT NULL THEN
  IF(proposed-ARRAY['consumed_at','creation_xid'])IS DISTINCT FROM(to_jsonb(expected)-ARRAY['consumed_at','creation_xid'])OR(proposed->>'consumed_at')::timestamptz>now_at OR(proposed->>'consumed_at')::timestamptz<(a->>'issuedAt')::timestamptz THEN RAISE EXCEPTION 'Exact independently revalidated consumption row required' USING ERRCODE='23514';END IF;
  RETURN(proposed->>'consumed_at')::timestamptz;
 END IF;
 PERFORM set_config('dreamecho.actor_private_request',raw,true);PERFORM set_config('dreamecho.actor_private_job',job_binding::text,true);
 INSERT INTO dreamecho_operations.actor_private_dispatch_consumptions_v1 SELECT(expected).*;
 PERFORM set_config('dreamecho.actor_private_request',prior_raw,true);PERFORM set_config('dreamecho.actor_private_job',prior_job,true);RETURN now_at;
END $$;
CREATE FUNCTION dreamecho_operations.consume_actor_private_dispatch_v1(raw text,job_binding jsonb,attempt text)RETURNS timestamptz LANGUAGE sql SET search_path=pg_catalog AS $$ SELECT dreamecho_operations.validate_actor_private_dispatch_v1(raw,job_binding,attempt,NULL) $$;
REVOKE ALL ON FUNCTION dreamecho_operations.validate_actor_private_dispatch_v1(text,jsonb,text,jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.validate_actor_private_dispatch_v1(text,jsonb,text,jsonb)TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.consume_actor_private_dispatch_v1(text,jsonb,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.consume_actor_private_dispatch_v1(text,jsonb,text)TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.actor_private_stage_dispatch_current_v1(s dreamecho_operations.actor_private_stages_v1)RETURNS boolean LANGUAGE sql SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 d LEFT JOIN dreamecho_operations.actor_private_dispatch_observations_v1 o USING(dispatch_id)
 WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id,d.dispatch_id,d.provider_call_id,d.stage,d.observer_id,d.plan_hash,d.request_hash,d.context_hash,d.manifest_hash,d.fence,d.authority_generation)=(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.turn_id,s.run_id,s.dispatch_id,s.provider_call_id,s.stage,s.observer_id,s.plan_hash,s.request_hash,s.context_hash,s.manifest_hash,s.fence,s.authority_generation)
 AND(s.state='SENT'OR s.state='UNKNOWN'AND o.status='unknown'OR s.state='REJECTED'AND o.status IN('proposed','rejected','not_sent')OR s.state IN('RECEIVED','APPROVED','COMMITTED')AND o.status='proposed'AND o.transport_json->>'state'='response_received'AND o.transport_json->>'outputState'='complete'))
$$;
REVOKE ALL ON FUNCTION dreamecho_operations.actor_private_stage_dispatch_current_v1(dreamecho_operations.actor_private_stages_v1)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.actor_private_stage_dispatch_current_v1(dreamecho_operations.actor_private_stages_v1)TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.guard_actor_private_observation_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.actor_private_dispatch_consumptions_v1%ROWTYPE;s dreamecho_operations.actor_private_stages_v1%ROWTYPE;BEGIN
 SELECT *INTO STRICT d FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.dispatch_id,x.provider_call_id,x.request_hash)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.dispatch_id,NEW.provider_call_id,NEW.request_hash);
 SELECT *INTO STRICT s FROM dreamecho_operations.actor_private_stages_v1 x WHERE x.dispatch_id=d.dispatch_id FOR UPDATE;
 IF NOT dreamecho_operations.object_matches(d.instance_id,d.branch_id)OR s.state<>'SENT'OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_text_runtime_authorizations a WHERE(a.tenant_id,a.region,a.authorization_id,a.revision)=(d.tenant_id,d.region,d.runtime_authorization_id,d.runtime_authorization_revision)AND a.execution_login::text=session_user::text)THEN RAISE EXCEPTION 'Original actual worker dispatch evidence required' USING ERRCODE='42501';END IF;
 IF(NEW.status='proposed'AND NEW.transport_json->>'state'='response_received'AND NEW.transport_json->>'outputState'='complete'OR NEW.status='rejected'AND NEW.transport_json->>'state'='response_received'OR NEW.status='not_sent'AND NEW.transport_json->>'state'='not_sent'OR NEW.status='unknown'AND NEW.transport_json->>'state'='unknown')IS NOT TRUE THEN RAISE EXCEPTION 'Exact outcome and bounded transport state required' USING ERRCODE='23514';END IF;
 IF d.stage='private_planner'AND NEW.status='proposed'THEN
  IF NEW.selected_option_id IS NULL OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(s.options_json)x WHERE x->>'optionId'=NEW.selected_option_id)THEN RAISE EXCEPTION 'Exactly one previously signed finite option required' USING ERRCODE='23514';END IF;
 ELSIF NEW.selected_option_id IS NOT NULL THEN RAISE EXCEPTION 'No unapproved private selection metadata in this result' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER actor_observation_guard BEFORE INSERT ON dreamecho_operations.actor_private_dispatch_observations_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_observation_v1();

-- Even an older worker/abort caller that does not yet inspect the new stage
-- registry cannot reset a consumed-unknown fence or release its business hold.
CREATE FUNCTION dreamecho_operations.guard_actor_private_turn_terminal_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE plan jsonb;BEGIN
 SELECT q.plan_json::jsonb INTO plan FROM dreamecho_operations.actor_private_cast_admissions_v1 a JOIN dreamecho_operations.actor_private_cast_quotes_v1 q USING(tenant_id,principal_id,region,quote_id,plan_hash)WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id);
 IF plan IS NULL THEN RETURN NEW;END IF;
 IF(NEW.execution_fence IS DISTINCT FROM OLD.execution_fence OR NEW.business_outcome='ABORTED')AND EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 d LEFT JOIN dreamecho_operations.actor_private_dispatch_observations_v1 o USING(dispatch_id)WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)AND(o.dispatch_id IS NULL OR o.status='unknown'))THEN RAISE EXCEPTION 'Unknown original actor dispatch retains fence and business responsibility' USING ERRCODE='23514';END IF;
 IF NEW.business_outcome='COMMITTED'AND OLD.business_outcome<>'COMMITTED'AND EXISTS(SELECT 1 FROM jsonb_array_elements(plan->'actors')a CROSS JOIN LATERAL jsonb_array_elements(a->'stages')step WHERE NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_stages_v1 s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.turn_id,s.run_id,s.observer_id,s.dispatch_id,s.stage)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,a->>'actorCharacterId',step->>'dispatchId',step->>'stage')AND s.state IN('APPROVED','COMMITTED')AND dreamecho_operations.actor_private_stage_dispatch_current_v1(s)))THEN RAISE EXCEPTION 'Every explicitly quoted actual actor stage must be approved before World commit' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER actor_private_turn_terminal BEFORE UPDATE ON dreamecho_interaction.turn_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_turn_terminal_v1();

-- Defense in depth against an old public-only worker entering a turn whose
-- entire two-stage call plan has already been accepted by the user.
CREATE FUNCTION dreamecho_operations.guard_actor_private_legacy_send_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_cast_admissions_v1 a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id))THEN RAISE EXCEPTION 'Accepted actor cast requires dedicated actual stage dispatch' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_private_no_legacy_send BEFORE INSERT ON dreamecho_operations.dispatch_authorizations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_legacy_send_v1();

CREATE FUNCTION dreamecho_operations.guard_actor_private_unknown_claim_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF(NEW.execution_fence,NEW.claim_id,NEW.lease_generation,NEW.lease_owner)IS DISTINCT FROM(OLD.execution_fence,OLD.claim_id,OLD.lease_generation,OLD.lease_owner)AND EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 d LEFT JOIN dreamecho_operations.actor_private_dispatch_observations_v1 o USING(dispatch_id)WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)AND(o.dispatch_id IS NULL OR o.status='unknown'))THEN RAISE EXCEPTION 'Unknown actor call retains original worker/fence identity' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_private_unknown_claim BEFORE UPDATE ON dreamecho_operations.jobs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_unknown_claim_v1();
RESET ROLE;

-- Source: 0071_actor_private_supplier.sql; SHA-256 2c5ae7331c198f53a4c7289d82f7643646b6826b3726e3e3c902c9951d912297
-- After 71 dispatch and 70 world_actor mechanical extension. Reuses the existing
-- fourth supplier origin; no second ledger, fake operation, or old World capture.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_operations.capability_execution_dispatches
 ADD FOREIGN KEY(world_actor_dispatch_id)REFERENCES dreamecho_operations.actor_private_dispatch_consumptions_v1(dispatch_id),
 ADD FOREIGN KEY(tenant_id,principal_id,region,world_cast_quote_id,plan_hash)REFERENCES dreamecho_operations.actor_private_cast_quotes_v1(tenant_id,principal_id,region,quote_id,plan_hash);

CREATE FUNCTION dreamecho_operations.guard_actor_private_capability_source_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.actor_private_dispatch_consumptions_v1%ROWTYPE;BEGIN
 IF NEW.source_kind<>'world_actor_stage'THEN RETURN NEW;END IF;
 SELECT *INTO STRICT d FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 x WHERE x.dispatch_id=NEW.world_actor_dispatch_id;
 IF d.creation_xid<>pg_current_xact_id()OR(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id,NEW.provider_call_id,NEW.attempt_id,NEW.world_actor_stage,NEW.actor_character_id,NEW.world_cast_quote_id,NEW.plan_hash,NEW.request_hash,NEW.physical_binding_hash,NEW.provider_identity,NEW.provider_profile_key,NEW.provider_model_key,NEW.provider_idempotency_key,NEW.supplier_currency,NEW.supplier_upper_bound_minor,NEW.world_runtime_authorization_id,NEW.world_runtime_authorization_revision,NEW.claim_id,NEW.lease_epoch,NEW.fence,NEW.authority_generation,NEW.consumed_at,NEW.expires_at,NEW.request_json)
 IS DISTINCT FROM(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id,d.dispatch_id,d.provider_call_id,d.attempt_id,d.stage,d.observer_id,d.quote_id,d.plan_hash,d.request_hash,d.physical_binding_hash,d.provider_identity,d.provider_profile_key,d.provider_model_key,d.provider_idempotency_key,d.supplier_currency,d.supplier_upper_bound_minor,d.runtime_authorization_id,d.runtime_authorization_revision,d.claim_id,d.lease_generation,d.fence,d.authority_generation,d.consumed_at,d.expires_at,d.authorization_json)
 OR(NEW.required_role,NEW.action,NEW.model_index,NEW.attempt_number,NEW.budget_kind)IS DISTINCT FROM('PLAYER','generate',0,1,'normal')
 THEN RAISE EXCEPTION 'Exact actual World actor stage supplier source required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_capability_source_guard BEFORE INSERT ON dreamecho_operations.capability_execution_dispatches FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_capability_source_v1();
-- The old branches retain their original privileged consumption APIs. Granting
-- INSERT for the new invoker path is restricted to its independently checked
-- actual stage source, even in the presence of older permissive owner policies.
CREATE POLICY actor_capability_insert_only ON dreamecho_operations.capability_execution_dispatches AS RESTRICTIVE FOR INSERT TO dreamecho_core WITH CHECK(source_kind='world_actor_stage'AND dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
GRANT INSERT ON dreamecho_operations.capability_execution_dispatches TO dreamecho_core;

CREATE FUNCTION dreamecho_operations.capture_actor_private_capability_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_operations.capability_execution_dispatches(tenant_id,principal_id,region,source_kind,required_role,action,attempt_id,dispatch_id,provider_call_id,plan_hash,request_hash,model_index,attempt_number,budget_kind,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,physical_binding_hash,supplier_currency,supplier_upper_bound_minor,request_json,claim_id,lease_epoch,fence,authority_generation,consumed_at,expires_at,world_actor_dispatch_id,instance_id,branch_id,turn_id,run_id,world_actor_stage,actor_character_id,world_cast_quote_id,world_runtime_authorization_id,world_runtime_authorization_revision)
 VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,'world_actor_stage','PLAYER','generate',NEW.attempt_id,NEW.dispatch_id,NEW.provider_call_id,NEW.plan_hash,NEW.request_hash,0,1,'normal',NEW.provider_identity,NEW.provider_profile_key,NEW.provider_model_key,NEW.provider_idempotency_key,NEW.physical_binding_hash,NEW.supplier_currency,NEW.supplier_upper_bound_minor,NEW.authorization_json,NEW.claim_id,NEW.lease_generation,NEW.fence,NEW.authority_generation,NEW.consumed_at,NEW.expires_at,NEW.dispatch_id,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.stage,NEW.observer_id,NEW.quote_id,NEW.runtime_authorization_id,NEW.runtime_authorization_revision);
 RETURN NEW;
END $$;
CREATE TRIGGER actor_capability_capture AFTER INSERT ON dreamecho_operations.actor_private_dispatch_consumptions_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.capture_actor_private_capability_v1();
CREATE FUNCTION dreamecho_operations.close_actor_private_capability_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches d WHERE(d.tenant_id,d.principal_id,d.region,d.world_actor_dispatch_id,d.provider_call_id,d.request_hash,d.source_kind)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.dispatch_id,NEW.provider_call_id,NEW.request_hash,'world_actor_stage'))THEN RAISE EXCEPTION 'Actual actor consumption requires same-TX single supplier origin' USING ERRCODE='23514';END IF;RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER actor_capability_closed AFTER INSERT ON dreamecho_operations.actor_private_dispatch_consumptions_v1 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_actor_private_capability_v1();

CREATE POLICY actor_capacity_evidence ON dreamecho_operations.actor_private_dispatch_observations_v1 FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY actor_shared_physical_metadata ON dreamecho_operations.capability_execution_dispatches FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.player_text_runtime_authorizations a WHERE(a.tenant_id,a.region,a.physical_binding_hash,a.execution_login::text)=(capability_execution_dispatches.tenant_id,capability_execution_dispatches.region,capability_execution_dispatches.physical_binding_hash,session_user::text)));
-- Existing single physical-root authority, with a narrow actual-terminal
-- exclusion. Not-sent/rejected diagnostics alone do not release uncertainty.
CREATE OR REPLACE FUNCTION dreamecho_operations.player_text_physical_in_flight(t text,r text,h text)RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN NULL ELSE
 (SELECT count(*)FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)WHERE a.tenant_id=t AND a.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions z WHERE(z.tenant_id,z.principal_id,z.region,z.operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id)AND z.exclusion_kind='TERMINAL_NEGATIVE'AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches ad WHERE(ad.tenant_id,ad.principal_id,ad.region,ad.operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id))) AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches ad JOIN dreamecho_operations.author_runtime_observations ao USING(tenant_id,principal_id,region,operation_id)WHERE ad.provider_call_id=a.provider_call_id AND ao.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=a.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id,e.attempt_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id,a.attempt_id)AND e.trusted_terminal))
 +(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings b WHERE b.tenant_id=t AND b.region=r AND b.physical_binding_hash=h)
 +(SELECT count(*)FROM dreamecho_operations.player_media_dispatches m WHERE m.tenant_id=t AND m.region=r AND m.physical_binding_hash=h AND m.resolved_at IS NULL)
 +(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches d WHERE d.tenant_id=t AND d.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_observations ao WHERE ao.provider_call_id=d.provider_call_id AND ao.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=d.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o WHERE(o.tenant_id,o.principal_id,o.region,o.provider_call_id)=(d.tenant_id,d.principal_id,d.region,d.provider_call_id)AND(o.outcome IN('proposed','excluded')OR(d.action='poll'AND o.outcome='pending')))AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=d.provider_call_id AND po.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_observations_v1 o WHERE d.source_kind='world_actor_stage'AND(o.tenant_id,o.principal_id,o.region,o.provider_call_id)=(d.tenant_id,d.principal_id,d.region,d.provider_call_id)AND o.status='proposed'AND o.transport_json->>'state'='response_received'AND o.transport_json->>'outputState'='complete'))END;
$$;
RESET ROLE;

-- Source: 0071_actor_private_resolution.sql; SHA-256 5bb96d0352457ef16cde7dab0f13cb3fd050654b9d90968a699594a02cb08f51
-- After all five 71 fragments. Original-call independent execution facts only.
-- Reuses the existing reviewed resolution authorities; creates no signing key,
-- deployment, performance operation, provider bill, wallet or retry allowance.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_operations.actor_private_resolution_binding_v1(d dreamecho_operations.actor_private_dispatch_consumptions_v1,h text)RETURNS jsonb LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('scopeHash',h,'instanceId',d.instance_id,'branchId',d.branch_id,'turnId',d.turn_id,'runId',d.run_id,'actorCharacterId',d.observer_id,'stage',d.stage,'dispatchId',d.dispatch_id,'providerCallId',d.provider_call_id,'requestHash',d.request_hash,'providerIdentity',d.provider_identity,'providerIdempotencyKey',d.provider_idempotency_key,'runtimeAuthorizationId',d.runtime_authorization_id,'runtimeAuthorizationRevision',d.runtime_authorization_revision,'physicalBindingHash',d.physical_binding_hash,'fence',d.fence,'authorityGeneration',d.authority_generation,'consumedAt',to_char(d.consumed_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'));
$$;
CREATE TABLE dreamecho_operations.actor_private_execution_resolutions_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 provider_call_id dreamecho_identity.opaque_id PRIMARY KEY REFERENCES dreamecho_operations.actor_private_dispatch_consumptions_v1(provider_call_id),
 authority_id text NOT NULL,authority_revision dreamecho_identity.safe_counter NOT NULL,configuration_hash dreamecho_identity.digest NOT NULL,
 evidence_hash dreamecho_identity.digest NOT NULL,envelope_json text NOT NULL CHECK(octet_length(envelope_json)BETWEEN 2 AND 16384),
 outcome text NOT NULL CHECK(outcome IN('not_sent','rejected_not_executed')),verified_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(tenant_id,region,authority_id,authority_revision)REFERENCES dreamecho_operations.capability_resolution_authorities,
 CHECK(evidence_hash=dreamecho_commerce.performance_account_raw_hash(envelope_json))
);
ALTER TABLE dreamecho_operations.actor_private_execution_resolutions_v1 ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.actor_private_execution_resolutions_v1 FORCE ROW LEVEL SECURITY;
CREATE POLICY actor_resolution_owner ON dreamecho_operations.actor_private_execution_resolutions_v1 TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY actor_resolution_capacity ON dreamecho_operations.actor_private_execution_resolutions_v1 FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE TRIGGER actor_resolution_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.actor_private_execution_resolutions_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_operations.guard_actor_private_resolution_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.actor_private_dispatch_consumptions_v1%ROWTYPE;a dreamecho_operations.capability_resolution_authorities%ROWTYPE;e jsonb;b jsonb;expected jsonb;now_at timestamptz:=clock_timestamp();BEGIN
 PERFORM dreamecho_operations.routing_canonical_json(NEW.envelope_json,16384);e:=NEW.envelope_json::jsonb->'evidence';b:=e->'binding';
 SELECT *INTO STRICT d FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.turn_id,x.run_id,x.provider_call_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.provider_call_id);
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.authority_continuity w WHERE(w.tenant_id,w.principal_id,w.region,w.generation)=(d.tenant_id,d.principal_id,d.region,d.authority_generation)AND w.ready AND w.old_writer_fenced AND w.proof_expires_at>now_at AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.authority_continuity newer WHERE(newer.tenant_id,newer.principal_id,newer.region)=(w.tenant_id,w.principal_id,w.region)AND newer.generation>w.generation))THEN RAISE EXCEPTION 'Current original World authority required for resolution' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_text_runtime_authorizations x WHERE(x.tenant_id,x.region,x.authorization_id,x.revision,x.execution_login::text)=(d.tenant_id,d.region,d.runtime_authorization_id,d.runtime_authorization_revision,session_user::text))OR NOT EXISTS(SELECT 1 FROM dreamecho_interaction.turn_controls t WHERE(t.tenant_id,t.principal_id,t.region,t.instance_id,t.branch_id,t.turn_id,t.run_id,t.execution_fence,t.authority_generation)=(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id,d.fence,d.authority_generation)AND t.business_outcome<>'COMMITTED')THEN RAISE EXCEPTION 'Actual original World stage resolver/fence required' USING ERRCODE='42501';END IF;
 SELECT *INTO STRICT a FROM dreamecho_operations.capability_resolution_authorities x WHERE(x.tenant_id,x.region,x.authority_id,x.revision)=(NEW.tenant_id,NEW.region,NEW.authority_id,NEW.authority_revision)FOR SHARE;
 SELECT dreamecho_operations.actor_private_resolution_binding_v1(d,q.plan_json::jsonb->>'scopeHash')INTO STRICT expected FROM dreamecho_operations.actor_private_cast_quotes_v1 q WHERE(q.tenant_id,q.principal_id,q.region,q.quote_id,q.plan_hash)=(d.tenant_id,d.principal_id,d.region,d.quote_id,d.plan_hash);
 IF NOT a.active OR NOT a.is_current OR a.configuration_hash<>NEW.configuration_hash OR a.provider_identity<>d.provider_identity OR now_at<a.valid_from OR now_at>=a.valid_until
 OR dreamecho_commerce.performance_account_closed(NEW.envelope_json::jsonb,ARRAY['schemaVersion','evidence','signature'])IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(e,ARRAY['schemaVersion','kind','audience','issuer','keyId','binding','outcome','noExecution','noOutput','issuedAt','expiresAt'])IS NOT TRUE
 OR(NEW.envelope_json::jsonb->>'schemaVersion',e->>'schemaVersion',e->>'kind',e->>'audience',e->>'issuer',e->>'keyId',e->>'outcome')IS DISTINCT FROM('1','1','dreamecho.world_actor.execution_exclusion.v1','dreamecho.core.world_actor_resolution.v1',a.issuer,a.key_id,NEW.outcome)
 OR coalesce(NEW.envelope_json::jsonb->>'signature','')!~'^[A-Za-z0-9_-]{86}$'
 OR e->'noExecution'IS DISTINCT FROM'true'::jsonb OR e->'noOutput'IS DISTINCT FROM'true'::jsonb
 OR jsonb_typeof(e->'issuedAt')IS DISTINCT FROM'string'OR jsonb_typeof(e->'expiresAt')IS DISTINCT FROM'string'
 OR(b-'consumedAt')IS DISTINCT FROM(expected-'consumedAt')OR(b->>'consumedAt')::timestamptz IS DISTINCT FROM d.consumed_at
 OR(e->>'issuedAt')::timestamptz<greatest(d.consumed_at,a.valid_from)OR(e->>'issuedAt')::timestamptz>now_at OR(e->>'expiresAt')::timestamptz<=now_at OR(e->>'expiresAt')::timestamptz>least(a.valid_until,(e->>'issuedAt')::timestamptz+interval'5 minutes')
 OR EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_observations_v1 o WHERE o.provider_call_id=d.provider_call_id AND(o.status='proposed'OR o.transport_json->>'outputState'IN('partial','complete')))
 THEN RAISE EXCEPTION 'Current exact original World call exclusion without output required' USING ERRCODE='23514';END IF;
 NEW.verified_at:=now_at;RETURN NEW;
END $$;
CREATE TRIGGER actor_resolution_guard BEFORE INSERT ON dreamecho_operations.actor_private_execution_resolutions_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_resolution_v1();
-- A later contradictory response must not silently overwrite independent
-- no-execution evidence. Quarantine is manual; neither evidence is erased.
CREATE FUNCTION dreamecho_operations.guard_actor_private_resolution_observation_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF(NEW.status='proposed'OR NEW.transport_json->>'outputState'IN('partial','complete'))AND EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_execution_resolutions_v1 x WHERE x.provider_call_id=NEW.provider_call_id)THEN RAISE EXCEPTION 'Output contradicts retained independent execution exclusion' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER actor_resolution_observation BEFORE INSERT ON dreamecho_operations.actor_private_dispatch_observations_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_actor_private_resolution_observation_v1();
REVOKE ALL ON dreamecho_operations.actor_private_execution_resolutions_v1 FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT SELECT,INSERT ON dreamecho_operations.actor_private_execution_resolutions_v1 TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.actor_private_resolution_binding_v1(dreamecho_operations.actor_private_dispatch_consumptions_v1,text)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.actor_private_resolution_binding_v1(dreamecho_operations.actor_private_dispatch_consumptions_v1,text)TO dreamecho_core;
-- BEGIN GENERATED RESOLUTION GUARDS
CREATE OR REPLACE FUNCTION dreamecho_operations.guard_actor_private_turn_terminal_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE plan jsonb;BEGIN
 SELECT q.plan_json::jsonb INTO plan FROM dreamecho_operations.actor_private_cast_admissions_v1 a JOIN dreamecho_operations.actor_private_cast_quotes_v1 q USING(tenant_id,principal_id,region,quote_id,plan_hash)WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id);
 IF plan IS NULL THEN RETURN NEW;END IF;
 IF(NEW.execution_fence IS DISTINCT FROM OLD.execution_fence OR NEW.business_outcome='ABORTED')AND EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 d LEFT JOIN dreamecho_operations.actor_private_dispatch_observations_v1 o USING(dispatch_id)WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)AND(o.dispatch_id IS NULL OR o.status='unknown')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_execution_resolutions_v1 x WHERE x.provider_call_id=d.provider_call_id))THEN RAISE EXCEPTION 'Unknown original actor dispatch retains fence and business responsibility' USING ERRCODE='23514';END IF;
 IF NEW.business_outcome='COMMITTED'AND OLD.business_outcome<>'COMMITTED'AND EXISTS(SELECT 1 FROM jsonb_array_elements(plan->'actors')a CROSS JOIN LATERAL jsonb_array_elements(a->'stages')step WHERE NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_stages_v1 s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.turn_id,s.run_id,s.observer_id,s.dispatch_id,s.stage)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,a->>'actorCharacterId',step->>'dispatchId',step->>'stage')AND s.state IN('APPROVED','COMMITTED')AND dreamecho_operations.actor_private_stage_dispatch_current_v1(s)))THEN RAISE EXCEPTION 'Every explicitly quoted actual actor stage must be approved before World commit' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_operations.guard_actor_private_unknown_claim_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF(NEW.execution_fence,NEW.claim_id,NEW.lease_generation,NEW.lease_owner)IS DISTINCT FROM(OLD.execution_fence,OLD.claim_id,OLD.lease_generation,OLD.lease_owner)AND EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 d LEFT JOIN dreamecho_operations.actor_private_dispatch_observations_v1 o USING(dispatch_id)WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)AND(o.dispatch_id IS NULL OR o.status='unknown')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_execution_resolutions_v1 x WHERE x.provider_call_id=d.provider_call_id))THEN RAISE EXCEPTION 'Unknown actor call retains original worker/fence identity' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_operations.player_text_physical_in_flight(t text,r text,h text)RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN NULL ELSE
 (SELECT count(*)FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)WHERE a.tenant_id=t AND a.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_execution_exclusions z WHERE(z.tenant_id,z.principal_id,z.region,z.operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id)AND z.exclusion_kind='TERMINAL_NEGATIVE'AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches ad WHERE(ad.tenant_id,ad.principal_id,ad.region,ad.operation_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id))) AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_runtime_dispatches ad JOIN dreamecho_operations.author_runtime_observations ao USING(tenant_id,principal_id,region,operation_id)WHERE ad.provider_call_id=a.provider_call_id AND ao.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=a.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id,e.attempt_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id,a.attempt_id)AND e.trusted_terminal))
 +(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings b WHERE b.tenant_id=t AND b.region=r AND b.physical_binding_hash=h)
 +(SELECT count(*)FROM dreamecho_operations.player_media_dispatches m WHERE m.tenant_id=t AND m.region=r AND m.physical_binding_hash=h AND m.resolved_at IS NULL)
 +(SELECT count(*)FROM dreamecho_operations.capability_execution_dispatches d WHERE d.tenant_id=t AND d.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.author_capability_observations ao WHERE ao.provider_call_id=d.provider_call_id AND ao.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_resolutions x WHERE x.provider_call_id=d.provider_call_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_observations o WHERE(o.tenant_id,o.principal_id,o.region,o.provider_call_id)=(d.tenant_id,d.principal_id,d.region,d.provider_call_id)AND(o.outcome IN('proposed','excluded')OR(d.action='poll'AND o.outcome='pending')))AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.capability_execution_dispatches pd JOIN dreamecho_operations.capability_execution_observations po USING(tenant_id,principal_id,region,provider_call_id)WHERE pd.original_provider_call_id=d.provider_call_id AND po.outcome='proposed')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_observations_v1 o WHERE d.source_kind='world_actor_stage'AND(o.tenant_id,o.principal_id,o.region,o.provider_call_id)=(d.tenant_id,d.principal_id,d.region,d.provider_call_id)AND o.status='proposed'AND o.transport_json->>'state'='response_received'AND o.transport_json->>'outputState'='complete')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_execution_resolutions_v1 x WHERE x.provider_call_id=d.provider_call_id))END;
$$;
-- END GENERATED RESOLUTION GUARDS
RESET ROLE;

-- Source: 0071_actor_private_view_lease.sql; SHA-256 011a613b5743a172e85042970c88267240a0ff993926e1f111999c19fb713f41
-- Seventh/last 71 fragment: actual public display leases and union-DAG budget.
-- Existing read/acquisition and private-body RLS remain unchanged. This only
-- shortens an already authorized lease using server-only provenance metadata.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_memory.actor_public_sources_until_v1(t text,p text,r text,i text,b text,source_ids text[])
RETURNS timestamptz LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE expiry timestamptz;BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)
 OR cardinality(source_ids)NOT BETWEEN 1 AND 256 OR array_ndims(source_ids)IS DISTINCT FROM 1
 OR EXISTS(SELECT 1 FROM unnest(source_ids)s WHERE s IS NULL OR s!~'^de_source_[0-9a-hjkmnp-tv-z]{26}$')
 THEN RETURN '-infinity'::timestamptz;END IF;
 IF NOT EXISTS (
  SELECT 1 FROM dreamecho_memory.actor_public_declassification_public_v1 c
  WHERE (c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)
 ) THEN RETURN 'infinity'::timestamptz; END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT unnest(source_ids)UNION SELECT e.parent_id FROM dreamecho_memory.actor_erasure_graph_v1(t,p,r,i,b)e JOIN ancestors a ON e.child_id=a.id)
 SELECT min(CASE WHEN c.state='ACTIVE'THEN c.expires_at ELSE '-infinity'::timestamptz END)INTO expiry
 FROM ancestors a JOIN dreamecho_memory.actor_public_declassification_public_v1 c ON(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.public_source_id)=(t,p,r,i,b,a.id);
 RETURN coalesce(expiry,'infinity'::timestamptz);
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.actor_public_sources_until_v1(text,text,text,text,text,text[])FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.actor_public_sources_until_v1(text,text,text,text,text,text[])TO dreamecho_core;

-- Canonical 0102 recursive lease and asset-authority bindings retained;
-- one actor-certificate bound is added. Parent recursion uses this function.
CREATE OR REPLACE FUNCTION dreamecho_memory.player_memory_sources_view_lease(t text,p text,r text,i text,b text,source_ids text[])
RETURNS TABLE(issued_at timestamptz,expires_at timestamptz)LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE started timestamptz=clock_timestamp();expiry timestamptz;parent_expiry timestamptz;scope_group record;ids text[];state jsonb;binding text;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 PERFORM dreamecho_memory.lock_branch_fork_instance(t,p,r,i,b);
 SELECT l.expires_at INTO expiry FROM dreamecho_memory.player_memory_sources_view_lease_local_v1(t,p,r,i,b,source_ids)l;
 IF expiry IS NULL THEN RETURN;END IF;
 IF EXISTS(SELECT 1 FROM unnest(source_ids)s WHERE NOT dreamecho_memory.source_readable(t,p,r,i,b,s))THEN RETURN;END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT unnest(source_ids)UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph(t,p,r,i,b)e JOIN ancestors a ON e.child_id=a.id)SELECT array_agg(id ORDER BY id)INTO ids FROM ancestors;
 -- Stable actual source-scope ordering, with one bounded union lease per parent
 -- scope rather than extending the expiry for each individual source/roundtrip.
 FOR scope_group IN SELECT x.parent_branch_id,array_agg(x.source_id::text ORDER BY x.source_id)AS sources FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids)GROUP BY x.parent_branch_id ORDER BY x.parent_branch_id LOOP
  PERFORM set_config('dreamecho.branch_id',scope_group.parent_branch_id,true);
  SELECT l.expires_at INTO parent_expiry FROM dreamecho_memory.player_memory_sources_view_lease(t,p,r,i,scope_group.parent_branch_id,scope_group.sources)l;
  PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
  IF parent_expiry IS NULL THEN RETURN;END IF;expiry=least(expiry,parent_expiry);
 END LOOP;
 -- Each material binding in the complete current lineage bounds this lease.
 FOR binding IN SELECT DISTINCT u.binding_id::text FROM dreamecho_memory.authoring_asset_use_origins u WHERE(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id)=(t,p,r,i,b)AND u.source_id=ANY(ids)ORDER BY 1 LOOP
  state=dreamecho_asset.authoring_asset_use_state_v2(t,p,r,i,b,binding);IF state IS NULL THEN RETURN;END IF;expiry=least(expiry,(state->>'validUntil')::timestamptz);
 END LOOP;
 expiry=least(expiry,started+interval '30 seconds',dreamecho_memory.approved_experiment_sources_until(t,p,r,i,b,source_ids),dreamecho_memory.actor_public_sources_until_v1(t,p,r,i,b,source_ids));
 IF expiry<=clock_timestamp()THEN RETURN;END IF;
 RETURN QUERY SELECT started,expiry;
END $$;

-- Private erasure edges already participate in each certificate's deferred
-- closure. Later ordinary dependencies/plans must preserve the SAME union
-- capacity, otherwise a later erase could exceed its admitted closure bound.
-- Existing BEFORE STATEMENT governance/branch mutex remains the lock order.
CREATE FUNCTION dreamecho_memory.guard_actor_erasure_budget_v1()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE edges jsonb;BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)THEN RAISE EXCEPTION 'Actual lineage scope required' USING ERRCODE='42501';END IF;
 SELECT jsonb_agg(jsonb_build_object('parent_id',d.parent_source_id,'child_id',d.child_source_id))INTO edges FROM dreamecho_memory.actor_private_erasure_dependencies_v1 d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id);
 IF edges IS NOT NULL THEN
  PERFORM dreamecho_memory.lock_lineage_scope(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id);
  PERFORM dreamecho_memory.check_lineage_budget(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,edges);
 END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER actor_erasure_dependency_capacity AFTER INSERT OR UPDATE ON dreamecho_memory.dependencies DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_actor_erasure_budget_v1();
CREATE CONSTRAINT TRIGGER actor_erasure_plan_capacity AFTER INSERT OR UPDATE ON dreamecho_memory.lineage_plans DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_actor_erasure_budget_v1();
REVOKE ALL ON FUNCTION dreamecho_memory.guard_actor_erasure_budget_v1()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;
