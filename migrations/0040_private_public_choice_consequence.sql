-- Additive public story-game consequence lane. Existing0001–0039 bytes stay frozen.
-- Canonical authority: ContentChoiceConsequencesV1 / PublicPlaytestProjectionV3.
-- New policy only; all V1/V2 author options and historical receipt bytes retain
-- their exact meaning. There are no provider calls or a second money authority.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_content.private_playtest_grants DROP CONSTRAINT private_playtest_grants_compiler_policy_check;
ALTER TABLE dreamecho_content.private_playtest_grants ADD CONSTRAINT private_playtest_grants_compiler_policy_check CHECK(compiler_policy IN('dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3'));

CREATE FUNCTION dreamecho_content.private_public_consequence_valid(s jsonb) RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE c jsonb;effects jsonb;options jsonb;e jsonb;n integer;i integer;
BEGIN
 IF jsonb_typeof(s) IS DISTINCT FROM 'object' OR dreamecho_content.private_choice_template_valid(s->'authoredChoices') IS DISTINCT FROM true
  OR jsonb_typeof(s->'authoredChoiceConsequences') IS DISTINCT FROM 'array' THEN RETURN false;END IF;
 IF jsonb_array_length(s->'authoredChoiceConsequences')<>1 THEN RETURN false;END IF;
 c=s->'authoredChoiceConsequences'->0;
 IF jsonb_typeof(c) IS DISTINCT FROM 'object' OR NOT(c?&ARRAY['schemaVersion','decisionPointId','characterId','metric','initialValue','minimum','maximum','optionEffects'])
  OR c-ARRAY['schemaVersion','decisionPointId','characterId','metric','initialValue','minimum','maximum','optionEffects']<>'{}'::jsonb
  OR jsonb_typeof(c->'schemaVersion') IS DISTINCT FROM 'string' OR c->>'schemaVersion' IS DISTINCT FROM '1'
  OR jsonb_typeof(c->'decisionPointId') IS DISTINCT FROM 'string' OR c->>'decisionPointId' IS DISTINCT FROM s->'authoredChoices'->0->>'decisionPointId'
  OR jsonb_typeof(c->'characterId') IS DISTINCT FROM 'string' OR c->>'characterId'!~'^de_character_[0-9a-hjkmnp-tv-z]{26}$'
  OR jsonb_typeof(s->'characterIds') IS DISTINCT FROM 'array'
  OR NOT(s->'characterIds' @> jsonb_build_array(c->'characterId'))
  OR jsonb_typeof(c->'metric') IS DISTINCT FROM 'string' OR c->>'metric' IS DISTINCT FROM 'trust'
  OR c->'initialValue' IS DISTINCT FROM '50'::jsonb OR c->'minimum' IS DISTINCT FROM '0'::jsonb OR c->'maximum' IS DISTINCT FROM '100'::jsonb
  OR jsonb_typeof(c->'optionEffects') IS DISTINCT FROM 'array' THEN RETURN false;END IF;
 effects=c->'optionEffects';options=s->'authoredChoices'->0->'options';n=jsonb_array_length(options);
 IF jsonb_array_length(effects)<>n THEN RETURN false;END IF;
 FOR i IN 0..n-1 LOOP
  e=effects->i;
  IF jsonb_typeof(e) IS DISTINCT FROM 'object' OR NOT(e?&ARRAY['optionId','delta']) OR e-ARRAY['optionId','delta']<>'{}'::jsonb
   OR jsonb_typeof(e->'optionId') IS DISTINCT FROM 'string' OR e->>'optionId' IS DISTINCT FROM options->i->>'optionId'
   OR jsonb_typeof(e->'delta') IS DISTINCT FROM 'number' OR e->>'delta'!~'^-?(0|[1-9][0-9]*)$'
   OR (e->>'delta')::numeric NOT BETWEEN -10 AND 10 THEN RETURN false;END IF;
 END LOOP;
 RETURN true;
END $$;

CREATE FUNCTION dreamecho_world.public_choice_rule_id(projection_hash text,option_id text) RETURNS text
LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 SELECT 'de_rule_'||substr(dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.private_playtest.public_choice_rule.v1','projectionHash',projection_hash,'optionId',option_id)),8,26)
$$;

-- The existing actual entry and governed public source are the sole origin.
-- No additional mutable metric authority or second settlement is introduced.
CREATE FUNCTION dreamecho_world.assert_public_choice_state(t text,pid text,rg text,inst text,br text,initial boolean) RETURNS void
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE b dreamecho_world.instance_entry_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;body jsonb;c jsonb;scene jsonb;
 actual jsonb;expected jsonb;m dreamecho_world.runtime_relationship_metrics%ROWTYPE;resolved boolean;n integer;ev dreamecho_world.events%ROWTYPE;chosen text;declared_delta bigint;wanted bigint;
BEGIN
 SELECT * INTO b FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=t AND principal_id=pid AND region=rg AND instance_id=inst AND branch_id=br;
 IF b.entry_kind IS DISTINCT FROM 'private_playtest' THEN RETURN;END IF;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=b.tenant_id AND principal_id=b.grant_author_principal_id AND region=b.region AND grant_id=b.grant_id;
 IF b.origin_json#>>'{version,compilerPolicy}' IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v3' THEN RETURN;END IF;
 IF g.grant_id IS NULL OR g.compiler_policy IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v3' THEN RAISE EXCEPTION 'Actual visible V3 grant identity required' USING ERRCODE='23514';END IF;
 SELECT x.body::jsonb INTO body FROM dreamecho_memory.source_bodies x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.source_id=b.ingress_source_id AND x.source_revision=1;
 IF body IS NULL OR dreamecho_content.playtest_digest(body) IS DISTINCT FROM b.projection_hash THEN RAISE EXCEPTION 'Actual governed public consequence source required' USING ERRCODE='23514';END IF;
 scene=body->'scene';scene=scene||jsonb_build_object('characterIds',(SELECT jsonb_agg(x->'characterId')FROM jsonb_array_elements(body->'characters')x));
 IF dreamecho_content.private_public_consequence_valid(scene) IS DISTINCT FROM true THEN RAISE EXCEPTION 'Exact declared public consequence required' USING ERRCODE='23514';END IF;
 c=scene->'authoredChoiceConsequences'->0;
 SELECT jsonb_agg(jsonb_build_object('id',r.rule_id,'ordinal',r.rule_ordinal,'trigger',r.trigger_kind,'option',r.trigger_option_id,'item',r.trigger_item_id,'hotspot',r.trigger_hotspot_id,'character',r.character_id,'metric',r.metric,'delta',r.delta,'minimum',r.minimum,'maximum',r.maximum)ORDER BY r.rule_ordinal)INTO actual FROM dreamecho_world.runtime_rules r WHERE r.tenant_id=t AND r.principal_id=pid AND r.region=rg AND r.instance_id=inst AND r.branch_id=br;
 SELECT jsonb_agg(jsonb_build_object('id',dreamecho_world.public_choice_rule_id(b.projection_hash,e->>'optionId'),'ordinal',ord-1,'trigger','chose','option',e->>'optionId','item',NULL,'hotspot',NULL,'character',c->>'characterId','metric','trust','delta',(e->>'delta')::bigint,'minimum',0,'maximum',100)ORDER BY ord)INTO expected FROM jsonb_array_elements(c->'optionEffects')WITH ORDINALITY z(e,ord);
 IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Public rules must exactly match immutable source IDs/order/values' USING ERRCODE='23514';END IF;
 SELECT count(*) INTO n FROM dreamecho_world.runtime_relationship_metrics x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT * INTO m FROM dreamecho_world.runtime_relationship_metrics x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.character_id=c->>'characterId' AND x.metric='trust';
 SELECT d.resolved INTO resolved FROM dreamecho_world.runtime_decisions d WHERE d.tenant_id=t AND d.principal_id=pid AND d.region=rg AND d.instance_id=inst AND d.branch_id=br AND d.decision_id=c->>'decisionPointId';
 IF n<>1 OR m.character_id IS NULL OR resolved IS NULL THEN RAISE EXCEPTION 'One actual declared public metric and decision required' USING ERRCODE='23514';END IF;
 IF initial OR NOT resolved THEN
  IF m.value<>50 OR m.revision<>0 OR m.rule_event_id IS NOT NULL OR resolved OR initial AND NOT EXISTS(SELECT 1 FROM dreamecho_world.branches x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.revision=0 AND x.active_turn_id IS NULL) THEN RAISE EXCEPTION 'Public metric initializes exactly once at50' USING ERRCODE='23514';END IF;
 ELSE
  SELECT e.* INTO ev FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id) WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND a.action_kind='chose';
  SELECT a.object_id INTO chosen FROM dreamecho_world.event_actions a WHERE a.tenant_id=t AND a.principal_id=pid AND a.region=rg AND a.instance_id=inst AND a.branch_id=br AND a.event_id=ev.event_id AND a.action_kind='chose';
  SELECT (e->>'delta')::bigint INTO declared_delta FROM jsonb_array_elements(c->'optionEffects')e WHERE e->>'optionId'=chosen;
  wanted=greatest(0,least(100,50+declared_delta));
  IF ev.event_id IS NULL OR declared_delta IS NULL OR m.value IS DISTINCT FROM wanted OR m.revision IS DISTINCT FROM (CASE WHEN declared_delta=0 THEN 0 ELSE 1 END)
   OR m.rule_event_id IS DISTINCT FROM (CASE WHEN declared_delta=0 THEN NULL ELSE ev.event_id END)
   OR NOT EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts cr WHERE cr.tenant_id=t AND cr.principal_id=pid AND cr.region=rg AND cr.instance_id=inst AND cr.branch_id=br AND cr.turn_id=ev.turn_id AND cr.run_id=ev.run_id AND cr.world_revision_after=ev.world_revision AND cr.xmin=pg_current_xact_id()::text::xid)
  THEN RAISE EXCEPTION 'Public value requires same-transaction exact choice/event/receipt' USING ERRCODE='23514';END IF;
 END IF;
 SELECT count(*)INTO n FROM dreamecho_world.relationship_effects x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 IF NOT resolved AND n<>0 OR resolved AND declared_delta=0 AND n<>0 OR resolved AND declared_delta<>0 AND(n<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.relationship_effects x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.event_id=ev.event_id AND x.rule_id=dreamecho_world.public_choice_rule_id(b.projection_hash,chosen) AND x.character_id=c->>'characterId' AND x.metric='trust' AND x.before_value=50 AND x.after_value=wanted AND x.delta=declared_delta AND x.metric_revision=1)) THEN RAISE EXCEPTION 'Public effect must close exact chosen declared_delta once' USING ERRCODE='23514';END IF;
END $$;

CREATE FUNCTION dreamecho_world.close_public_choice_state() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_world.assert_public_choice_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,false);RETURN NEW;
END $$;
CREATE FUNCTION dreamecho_world.guard_public_choice_fact() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE v3 boolean;
BEGIN
 SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=OLD.tenant_id AND b.principal_id=OLD.principal_id AND b.region=OLD.region AND b.instance_id=OLD.instance_id AND b.branch_id=OLD.branch_id AND b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v3')INTO v3;
 IF v3 THEN
  IF TG_OP='DELETE' OR TG_TABLE_NAME='runtime_rules' THEN RAISE EXCEPTION 'Declared public rule/metric identity is immutable' USING ERRCODE='23514';END IF;
  IF(to_jsonb(NEW)-ARRAY['value','revision','rule_event_id'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['value','revision','rule_event_id']) OR OLD.revision<>0 OR OLD.value<>50 OR OLD.rule_event_id IS NOT NULL OR NEW.revision<>1 OR NEW.rule_event_id IS NULL THEN RAISE EXCEPTION 'Public metric can only consume its original source rule once' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
END $$;
CREATE TRIGGER public_choice_rule_immutable BEFORE UPDATE OR DELETE ON dreamecho_world.runtime_rules FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_public_choice_fact();
CREATE TRIGGER public_choice_metric_guard BEFORE UPDATE OR DELETE ON dreamecho_world.runtime_relationship_metrics FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_public_choice_fact();
CREATE CONSTRAINT TRIGGER public_choice_rule_closed AFTER INSERT ON dreamecho_world.runtime_rules DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_public_choice_state();
CREATE CONSTRAINT TRIGGER public_choice_metric_closed AFTER INSERT OR UPDATE ON dreamecho_world.runtime_relationship_metrics DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_public_choice_state();
CREATE CONSTRAINT TRIGGER public_choice_effect_closed AFTER INSERT ON dreamecho_world.relationship_effects DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_public_choice_state();

CREATE OR REPLACE FUNCTION dreamecho_world.private_choice_caps_valid(c jsonb)RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
BEGIN
 IF jsonb_typeof(c) IS DISTINCT FROM 'object' OR NOT(c?&ARRAY['protocolVersion','clientKind','appVersion','presentationSchemaVersions','renderers','audio','inputModes','maxAssetBytes','reducedMotion','locale','supportedCueKinds','supportedDecisionSemantics','supportedFallbackSemanticIdentities','supportedPrivatePlaytestPolicies'])
  OR c-ARRAY['protocolVersion','clientKind','appVersion','presentationSchemaVersions','renderers','audio','inputModes','maxAssetBytes','reducedMotion','locale','supportedCueKinds','supportedDecisionSemantics','supportedFallbackSemanticIdentities','supportedPrivatePlaytestPolicies']<>'{}'::jsonb THEN RETURN false;END IF;
 IF jsonb_typeof(c->'protocolVersion') IS DISTINCT FROM 'string' OR c->>'protocolVersion' IS DISTINCT FROM '1' OR c->>'clientKind'NOT IN('web','native') OR jsonb_typeof(c->'clientKind') IS DISTINCT FROM 'string'
  OR jsonb_typeof(c->'appVersion') IS DISTINCT FROM 'string' OR char_length(c->>'appVersion')NOT BETWEEN 1 AND 64
  OR c->>'audio'NOT IN('none','playback','playback_lipsync') OR jsonb_typeof(c->'audio') IS DISTINCT FROM 'string'
  OR jsonb_typeof(c->'maxAssetBytes') IS DISTINCT FROM 'number' OR c->>'maxAssetBytes'!~'^(0|[1-9][0-9]*)$' OR(c->>'maxAssetBytes')::numeric>9007199254740991
  OR jsonb_typeof(c->'reducedMotion') IS DISTINCT FROM 'boolean' OR jsonb_typeof(c->'locale') IS DISTINCT FROM 'string' OR char_length(c->>'locale')>35 OR c->>'locale'!~'^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$' THEN RETURN false;END IF;
 IF NOT dreamecho_content.private_choice_array_valid(c->'presentationSchemaVersions',1,1,ARRAY['1'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'renderers',1,3,ARRAY['static_2d','live2d','lightweight_2d'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'inputModes',1,4,ARRAY['text','choice','touch','voice'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedCueKinds',1,11,ARRAY['scene','background','dialogue','expression','gesture','voice','sound','transition','camera','interaction','checkpoint'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedDecisionSemantics',1,1,ARRAY['core_validated_idempotent_v1'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedPrivatePlaytestPolicies',1,3,ARRAY['dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3']) THEN RETURN false;END IF;
 IF jsonb_typeof(c->'supportedFallbackSemanticIdentities') IS DISTINCT FROM 'array' OR jsonb_array_length(c->'supportedFallbackSemanticIdentities')NOT BETWEEN 1 AND 16
  OR EXISTS(SELECT 1 FROM jsonb_array_elements(c->'supportedFallbackSemanticIdentities')x WHERE jsonb_typeof(x) IS DISTINCT FROM 'string' OR x#>>'{}'!~'^sha256:[a-f0-9]{64}$') THEN RETURN false;END IF;
 RETURN c->'inputModes'@>'["choice"]'::jsonb AND c->'supportedCueKinds'@>'["interaction"]'::jsonb
  AND c->'supportedFallbackSemanticIdentities'@>'["sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb"]'::jsonb
  AND(c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v2"]'::jsonb OR c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v3"]'::jsonb)
  AND(SELECT count(DISTINCT x)FROM jsonb_array_elements(c->'supportedPrivatePlaytestPolicies')x)=jsonb_array_length(c->'supportedPrivatePlaytestPolicies');
END $$;
CREATE OR REPLACE FUNCTION dreamecho_content.guard_private_playtest_grant() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE body jsonb; projected jsonb; expected jsonb; pairing jsonb; n integer; dep record;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Private playtest metadata is immutable' USING ERRCODE='23514'; END IF;
 IF TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'projection_json') IS DISTINCT FROM (to_jsonb(OLD)-'projection_json') OR OLD.projection_json IS NULL OR NEW.projection_json IS NOT NULL
   OR NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_revocations z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.grant_id=NEW.grant_id) THEN
   RAISE EXCEPTION 'Only a real terminal cause may NULL this exact grant copy' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 PERFORM dreamecho_identity.lock_playtest_read_scope(NEW.tenant_id,NEW.principal_id,NEW.region);
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF NOT dreamecho_content.private_playtest_witness_matches(NEW) OR NEW.created_at>clock_timestamp() OR NEW.created_at<clock_timestamp()-interval '5 seconds' OR NEW.expires_at<=clock_timestamp() THEN
  RAISE EXCEPTION 'Actual pair/witness or database lifetime mismatch' USING ERRCODE='23514',CONSTRAINT='private_playtest_unavailable'; END IF;
 SELECT b.definition_json::jsonb INTO body FROM dreamecho_content.private_definition_bodies b
 WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.content_hash=NEW.content_hash AND b.body_state='ACTIVE'
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions s WHERE s.tenant_id=b.tenant_id AND s.principal_id=b.principal_id AND s.region=b.region AND s.content_hash=b.content_hash)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions s WHERE s.tenant_id=b.tenant_id AND s.principal_id=b.principal_id AND s.region=b.region AND s.package_id=NEW.package_id AND s.revision=NEW.revision);
 IF body IS NULL OR NEW.projection_json IS NULL OR 'sha256:'||encode(sha256(convert_to(NEW.projection_json,'UTF8')),'hex')<>NEW.projection_hash
 OR jsonb_array_length(body->'characters')<>2 OR jsonb_array_length(body->'scenes')<>1
 OR jsonb_array_length(body->'scenes'->0->'characterIds')<>2
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'characters') c WHERE c ? 'casting' OR c ? 'avatarAsset' OR jsonb_array_length(c->'initialKnowledgeSources')<>0)
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'scenes') s WHERE s ? 'background' OR jsonb_array_length(coalesce(s->'decisionPoints','[]'::jsonb))<>0) THEN
  RAISE EXCEPTION 'Unsupported or unavailable exact public projection' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
  projected=NEW.projection_json::jsonb;
 IF NEW.compiler_policy<>'dreamecho.private_playtest.public_projection.v3' AND body->'scenes'->0?'authoredChoiceConsequences' AND (jsonb_typeof(body->'scenes'->0->'authoredChoiceConsequences') IS DISTINCT FROM 'array' OR jsonb_array_length(body->'scenes'->0->'authoredChoiceConsequences')<>0) THEN RAISE EXCEPTION 'Public consequences require explicit V3 policy' USING ERRCODE='23514';END IF;
 IF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v1' THEN
  IF body->'scenes'->0 ? 'authoredChoices' AND (jsonb_typeof(body->'scenes'->0->'authoredChoices') IS DISTINCT FROM 'array' OR jsonb_array_length(body->'scenes'->0->'authoredChoices')<>0) THEN
   RAISE EXCEPTION 'V1 cannot activate authored choices' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
 SELECT jsonb_build_object('schemaVersion','1','compilerPolicy',NEW.compiler_policy,'title',body->'title','synopsis',body->'synopsis',
 'scene',jsonb_build_object('sceneId',body->'scenes'->0->'sceneId','title',body->'scenes'->0->'title'),
 'characters',(SELECT jsonb_agg(jsonb_build_object('characterId',c->'characterId','displayName',c->'displayName','publicDescription',c->'publicDescription') ORDER BY c->>'characterId') FROM jsonb_array_elements(body->'characters') c),
 'compatibilityRequirements',jsonb_build_object('minReaderProtocol','1','presentationSchemaVersion','1','requiredCueKinds',jsonb_build_array('scene','dialogue','expression','gesture'),'decisionSemantics','core_validated_idempotent_v1','approvedFallbackSemanticIdentity',body->'compatibilityRequirements'->'approvedFallbackSemanticIdentity')) INTO expected;
 ELSIF NEW.compiler_policy IN('dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3') THEN
  IF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v3' AND dreamecho_content.private_public_consequence_valid(body->'scenes'->0) IS DISTINCT FROM true THEN RAISE EXCEPTION 'V3 requires one exact public consequence' USING ERRCODE='23514';END IF;
  IF NEW.projection_json IS DISTINCT FROM dreamecho_content.playtest_canonical_json(projected)
   OR jsonb_typeof(body->'schemaVersion') IS DISTINCT FROM 'string' OR body->>'schemaVersion' IS DISTINCT FROM '1'
   OR dreamecho_content.private_choice_template_valid(body->'scenes'->0->'authoredChoices') IS DISTINCT FROM true
   OR dreamecho_content.private_choice_source_requirements_valid(body->'compatibilityRequirements') IS DISTINCT FROM true
   OR (SELECT count(DISTINCT c->>'characterId') FROM jsonb_array_elements(body->'characters')c)<>2
   OR (SELECT jsonb_agg(c->'characterId' ORDER BY c->>'characterId') FROM jsonb_array_elements(body->'characters')c) IS DISTINCT FROM (SELECT jsonb_agg(c ORDER BY c#>>'{}') FROM jsonb_array_elements(body->'scenes'->0->'characterIds')c)
  THEN RAISE EXCEPTION 'V2 requires one closed real authored choice and exact public roster' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
  SELECT jsonb_build_object('schemaVersion',CASE WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN '3' ELSE '2' END,'compilerPolicy',NEW.compiler_policy,'title',body->'title','synopsis',body->'synopsis',
   'scene',jsonb_build_object('sceneId',body->'scenes'->0->'sceneId','title',body->'scenes'->0->'title','authoredChoices',body->'scenes'->0->'authoredChoices')||CASE WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN jsonb_build_object('authoredChoiceConsequences',body->'scenes'->0->'authoredChoiceConsequences') ELSE '{}'::jsonb END,
   'characters',(SELECT jsonb_agg(jsonb_build_object('characterId',c->'characterId','displayName',c->'displayName','publicDescription',c->'publicDescription')ORDER BY c->>'characterId')FROM jsonb_array_elements(body->'characters')c),
   'compatibilityRequirements',jsonb_build_object('minReaderProtocol','1','presentationSchemaVersion','1','requiredCueKinds',jsonb_build_array('scene','dialogue','expression','gesture','interaction'),'decisionSemantics','core_validated_idempotent_v1','approvedFallbackSemanticIdentity',body->'compatibilityRequirements'->'approvedFallbackSemanticIdentity'))INTO expected;
 ELSE RAISE EXCEPTION 'Unsupported private compiler policy' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
 IF projected IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Projection is not the exact public source fields' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 IF NEW.cast_hash<>dreamecho_content.playtest_digest(projected->'characters') OR NEW.capability_hash<>dreamecho_content.playtest_digest(projected->'compatibilityRequirements')
 OR NEW.content_version<>dreamecho_content.playtest_digest((dreamecho_content.private_playtest_version_json(NEW)-'contentVersion')||jsonb_build_object('kind','dreamecho.private_playtest.content_version.v1','contentOwner',jsonb_build_object('tenantId',NEW.tenant_id,'principalId',NEW.principal_id,'region',NEW.region))) THEN
  RAISE EXCEPTION 'Exact public version seals mismatch' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 pairing=jsonb_build_object('kind','dreamecho.private_playtest.pairing_binding.v1','tenantId',NEW.tenant_id,'region',NEW.region,'issuerPrincipalId',NEW.principal_id,'viewerPrincipalId',NEW.viewer_principal_id,'pairingConfigurationHash',NEW.pairing_configuration_hash,'coreLogin',NEW.core_login,'issuerMembershipId',NEW.issuer_membership_id,'viewerMembershipId',NEW.viewer_membership_id);
 IF NEW.viewer_binding_hash<>dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.private_playtest.viewer_binding.v1','pairing',pairing,'issuerControlRevision',NEW.issuer_control_revision,'viewerControlRevision',NEW.viewer_control_revision,'issuerSessionEpoch',NEW.issuer_session_epoch,'viewerSessionEpoch',NEW.viewer_session_epoch,'issuerAuthorizationVersion',NEW.issuer_authorization_version,'viewerAuthorizationVersion',NEW.viewer_authorization_version,'issuerAuthorityGeneration',NEW.issuer_authority_generation,'viewerAuthorityGeneration',NEW.viewer_authority_generation)) OR NEW.grant_etag<>dreamecho_content.private_playtest_etag(NEW,1) THEN
  RAISE EXCEPTION 'Exact private viewer/grant seals mismatch' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 expected=jsonb_build_object('GrantID',NEW.grant_id,'ViewerBindingHash',NEW.viewer_binding_hash,'CreatedAt',dreamecho_content.playtest_timestamp(NEW.created_at),'ExpiresAt',dreamecho_content.playtest_timestamp(NEW.expires_at),
 'Version',jsonb_build_object('WorldVersionID',NEW.world_version_id,'ContentRevision',jsonb_build_object('PackageID',NEW.package_id,'DraftID',NEW.draft_id,'Revision',NEW.revision,'ContentHash',NEW.content_hash,'ETag',NEW.source_etag,'Locale',NEW.locale),'CompilerPolicy',NEW.compiler_policy,'ProjectionHash',NEW.projection_hash,'CastHash',NEW.cast_hash,'CapabilityHash',NEW.capability_hash,'ContentVersion',NEW.content_version),
 'Limits',jsonb_build_object('GrantDurationSeconds',600,'MaxWorldInstances',1,'MaxRootBranches',1,'MaxAcceptedTurns',16,'MaxProjectionBytes',65536,'MaxActors',2,'MaxScenes',1));
 IF NEW.grant_metadata IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Grant metadata differs from exact authoritative columns' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 -- Include the logical world root in the imported ancestor budget.
 SELECT count(*) INTO n FROM (SELECT DISTINCT character_asset_id,character_revision,character_content_hash FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision LIMIT 17) q;
 IF n+1>16 THEN RAISE EXCEPTION 'Complete ancestor budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_budget'; END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('CharacterAssetID',d.character_asset_id,'Revision',d.character_revision,'ContentHash',d.character_content_hash) ORDER BY d.character_asset_id,d.character_revision),'[]'::jsonb) INTO NEW.character_ancestors FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision;
 SELECT count(*) INTO n FROM (SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND g.package_id=NEW.package_id AND g.revision=NEW.revision AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id) LIMIT 9) q;
 IF n>=8 THEN RAISE EXCEPTION 'Revision grant budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_budget'; END IF;
 SELECT count(*) INTO n FROM (SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND g.content_hash=NEW.content_hash AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id) LIMIT 33) q;
 IF n>=32 THEN RAISE EXCEPTION 'World owner/body grant budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_budget'; END IF;
 FOR dep IN SELECT DISTINCT character_content_hash FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision LOOP
  IF EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.content_hash=dep.character_content_hash) THEN RAISE EXCEPTION 'Suppressed complete ancestor' USING ERRCODE='23514',CONSTRAINT='private_playtest_unavailable'; END IF;
  SELECT count(*) INTO n FROM (SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id) AND EXISTS(SELECT 1 FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=g.tenant_id AND d.principal_id=g.principal_id AND d.region=g.region AND d.package_id=g.package_id AND d.revision=g.revision AND d.character_content_hash=dep.character_content_hash) LIMIT 33) q;
  IF n>=32 THEN RAISE EXCEPTION 'Character owner/body grant budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_budget'; END IF;
 END LOOP;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.close_private_playtest_choice()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE b dreamecho_world.instance_entry_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;r dreamecho_world.creation_receipts%ROWTYPE;
 c jsonb;p jsonb;ch jsonb;cb dreamecho_world.private_playtest_choice_bindings%ROWTYPE;n integer;req jsonb;actual_options jsonb;expected_options jsonb;
BEGIN
 SELECT * INTO b FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO r FROM dreamecho_world.creation_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO cb FROM dreamecho_world.private_playtest_choice_bindings WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 IF b.entry_kind IS DISTINCT FROM 'private_playtest' THEN
  IF cb.decision_id IS NOT NULL OR r.client_capabilities_json IS NOT NULL THEN RAISE EXCEPTION 'Choice requires actual private V2 entry' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=b.tenant_id AND principal_id=b.grant_author_principal_id AND region=b.region AND grant_id=b.grant_id;
 IF g.compiler_policy='dreamecho.private_playtest.public_projection.v1' THEN
  IF cb.decision_id IS NOT NULL OR r.client_capabilities_json IS NOT NULL THEN RAISE EXCEPTION 'V1 cannot acquire V2 choice metadata' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 IF g.compiler_policy NOT IN('dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3') OR r.operation_type IS DISTINCT FROM 'playtest.world.create' OR r.client_capabilities_json IS NULL OR NOT dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id) THEN RAISE EXCEPTION 'Actual active V2 grant and captured capabilities required' USING ERRCODE='23514';END IF;
 c=convert_from(r.client_capabilities_json,'UTF8')::jsonb;
 IF NOT(c->'supportedPrivatePlaytestPolicies'@>jsonb_build_array(g.compiler_policy)) OR dreamecho_world.private_choice_caps_valid(c) IS DISTINCT FROM true OR convert_from(r.client_capabilities_json,'UTF8')<>dreamecho_world.entry_canonical_json(c) OR c->>'locale'IS DISTINCT FROM r.locale THEN RAISE EXCEPTION 'Exact captured V2 capabilities required' USING ERRCODE='23514';END IF;
 req=jsonb_build_object('kind','dreamecho.private_playtest.world.create.v1','targetId',r.target_grant_id,'request',jsonb_build_object('locale',r.locale,'clientCapabilities',c));
 IF r.request_fingerprint<>'sha256:'||encode(sha256(convert_to(dreamecho_world.entry_canonical_json(req),'UTF8')),'hex') THEN RAISE EXCEPTION 'Captured capabilities differ from original request fingerprint' USING ERRCODE='23514';END IF;
 SELECT body::jsonb INTO p FROM dreamecho_memory.source_bodies WHERE tenant_id=b.tenant_id AND principal_id=b.principal_id AND region=b.region AND instance_id=b.instance_id AND branch_id=b.branch_id AND source_id=b.ingress_source_id AND source_revision=1;
 IF p IS NULL OR jsonb_typeof(p->'schemaVersion') IS DISTINCT FROM 'string' OR p->>'schemaVersion'IS DISTINCT FROM (CASE WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN '3' ELSE '2' END) OR p->>'compilerPolicy'IS DISTINCT FROM g.compiler_policy OR dreamecho_content.private_choice_template_valid(p->'scene'->'authoredChoices') IS DISTINCT FROM true THEN RAISE EXCEPTION 'Actual governed V2 source template required' USING ERRCODE='23514';END IF;
 ch=p->'scene'->'authoredChoices'->0;
 IF cb.decision_id IS NULL OR cb.decision_id IS DISTINCT FROM ch->>'decisionPointId' OR cb.scene_id IS DISTINCT FROM p->'scene'->>'sceneId'
  OR NOT EXISTS(SELECT 1 FROM dreamecho_world.branches x WHERE x.tenant_id=b.tenant_id AND x.principal_id=b.principal_id AND x.region=b.region AND x.instance_id=b.instance_id AND x.branch_id=b.branch_id AND x.revision=0 AND x.active_turn_id IS NULL)
 THEN RAISE EXCEPTION 'V2 choice must initialize once in its original scene/world creation' USING ERRCODE='23514';END IF;
 SELECT count(*)INTO n FROM dreamecho_world.runtime_decisions WHERE tenant_id=b.tenant_id AND principal_id=b.principal_id AND region=b.region AND instance_id=b.instance_id AND branch_id=b.branch_id;
 IF n<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions d WHERE d.tenant_id=b.tenant_id AND d.principal_id=b.principal_id AND d.region=b.region AND d.instance_id=b.instance_id AND d.branch_id=b.branch_id AND d.decision_id=cb.decision_id AND NOT d.resolved)THEN RAISE EXCEPTION 'V2 creation needs exactly one unresolved decision' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(jsonb_build_object('optionId',o.option_id,'available',o.available,'requiredItemId',o.required_item_id,'decisionId',o.decision_id)ORDER BY o.option_id)INTO actual_options FROM dreamecho_world.runtime_options o WHERE o.tenant_id=b.tenant_id AND o.principal_id=b.principal_id AND o.region=b.region AND o.instance_id=b.instance_id AND o.branch_id=b.branch_id;
 SELECT jsonb_agg(jsonb_build_object('optionId',o->>'optionId','available',true,'requiredItemId',NULL,'decisionId',cb.decision_id)ORDER BY o->>'optionId')INTO expected_options FROM jsonb_array_elements(ch->'options')o;
 IF actual_options IS DISTINCT FROM expected_options THEN RAISE EXCEPTION 'V2 options must close exact source IDs with no conditions' USING ERRCODE='23514';END IF;
 IF g.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN PERFORM dreamecho_world.assert_public_choice_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,true);END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION dreamecho_content.private_public_consequence_valid(jsonb),dreamecho_world.public_choice_rule_id(text,text),dreamecho_world.assert_public_choice_state(text,text,text,text,text,boolean),dreamecho_world.close_public_choice_state(),dreamecho_world.guard_public_choice_fact() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.private_public_consequence_valid(jsonb),dreamecho_world.public_choice_rule_id(text,text),dreamecho_world.assert_public_choice_state(text,text,text,text,text,boolean) TO dreamecho_core;
RESET ROLE;
