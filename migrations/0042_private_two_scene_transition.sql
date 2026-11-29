-- Explicit two-public-scene V4 lane. Existing0001–0040 bytes remain exact.
-- Canonical: ContentChoiceSceneTransitionsV1 / PublicPlaytestProjectionV4 /
-- PrivatePlaytestPublicSceneStateV1. No AI state patches or external calls.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_content.private_playtest_grants DROP CONSTRAINT private_playtest_grants_compiler_policy_check;
ALTER TABLE dreamecho_content.private_playtest_grants ADD CONSTRAINT private_playtest_grants_compiler_policy_check CHECK(compiler_policy IN('dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4'));
ALTER TABLE dreamecho_world.runtime_scenes ADD COLUMN last_presentation_scene_id dreamecho_identity.opaque_id CHECK(last_presentation_scene_id IS NULL OR last_presentation_scene_id~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$');
COMMENT ON COLUMN dreamecho_world.runtime_scenes.last_presentation_scene_id IS 'V4-only actual pre-turn scene of the latest committed historical presentation. scene_id remains the sole current-scene authority. Legacy rows keep NULL.';

CREATE FUNCTION dreamecho_content.private_two_scene_valid(b jsonb)RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE first jsonb;last jsonb;s jsonb;c jsonb;t jsonb;o jsonb;expected jsonb;n integer;i integer;
BEGIN
 IF jsonb_typeof(b) IS DISTINCT FROM 'object' OR jsonb_typeof(b->'schemaVersion')IS DISTINCT FROM 'string' OR b->>'schemaVersion'IS DISTINCT FROM '1'
  OR jsonb_typeof(b->'entrySceneId')IS DISTINCT FROM 'string' OR b->>'entrySceneId'!~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$'
  OR jsonb_typeof(b->'characters')IS DISTINCT FROM 'array' OR jsonb_typeof(b->'scenes')IS DISTINCT FROM 'array' THEN RETURN false;END IF;
 IF jsonb_array_length(b->'characters')<>2 OR jsonb_array_length(b->'scenes')<>2 OR dreamecho_content.private_choice_source_requirements_valid(b->'compatibilityRequirements')IS DISTINCT FROM true THEN RETURN false;END IF;
 IF jsonb_typeof(b->'title')IS DISTINCT FROM 'string' OR char_length(b->>'title')NOT BETWEEN 1 AND 256 OR jsonb_typeof(b->'synopsis')IS DISTINCT FROM 'string' OR char_length(b->>'synopsis')NOT BETWEEN 1 AND 8192 THEN RETURN false;END IF;
 FOR c IN SELECT x FROM jsonb_array_elements(b->'characters')x LOOP
  IF jsonb_typeof(c)IS DISTINCT FROM 'object' OR jsonb_typeof(c->'characterId')IS DISTINCT FROM 'string' OR c->>'characterId'!~'^de_character_[0-9a-hjkmnp-tv-z]{26}$' OR jsonb_typeof(c->'displayName')IS DISTINCT FROM 'string' OR char_length(c->>'displayName')NOT BETWEEN 1 AND 128 OR jsonb_typeof(c->'publicDescription')IS DISTINCT FROM 'string' OR char_length(c->>'publicDescription')NOT BETWEEN 1 AND 4096 OR c?'casting' OR c?'avatarAsset' OR c->'initialKnowledgeSources'IS DISTINCT FROM '[]'::jsonb THEN RETURN false;END IF;
 END LOOP;
 IF (SELECT count(DISTINCT actor_row->>'characterId')FROM jsonb_array_elements(b->'characters')actor_row)<>2 THEN RETURN false;END IF;
 SELECT jsonb_agg(actor_row->'characterId'ORDER BY actor_row->>'characterId')INTO expected FROM jsonb_array_elements(b->'characters')actor_row;
 FOR s IN SELECT x FROM jsonb_array_elements(b->'scenes')x LOOP
  IF jsonb_typeof(s)IS DISTINCT FROM 'object' OR jsonb_typeof(s->'sceneId')IS DISTINCT FROM 'string' OR s->>'sceneId'!~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$' OR jsonb_typeof(s->'title')IS DISTINCT FROM 'string' OR char_length(s->>'title')NOT BETWEEN 1 AND 256 OR jsonb_typeof(s->'characterIds')IS DISTINCT FROM 'array' OR s?'background' OR coalesce(s->'decisionPoints','[]'::jsonb)IS DISTINCT FROM '[]'::jsonb THEN RETURN false;END IF;
  IF jsonb_array_length(s->'characterIds')<>2 OR EXISTS(SELECT 1 FROM jsonb_array_elements(s->'characterIds')x WHERE jsonb_typeof(x)IS DISTINCT FROM 'string') OR (SELECT jsonb_agg(x ORDER BY x#>>'{}')FROM jsonb_array_elements(s->'characterIds')x)IS DISTINCT FROM expected THEN RETURN false;END IF;
  IF s->>'sceneId'=b->>'entrySceneId' THEN IF first IS NOT NULL THEN RETURN false;END IF;first=s;ELSE IF last IS NOT NULL THEN RETURN false;END IF;last=s;END IF;
 END LOOP;
 IF first IS NULL OR last IS NULL OR first->>'sceneId'=last->>'sceneId' OR dreamecho_content.private_public_consequence_valid(first)IS DISTINCT FROM true THEN RETURN false;END IF;
 IF coalesce(last->'authoredChoices','[]'::jsonb)IS DISTINCT FROM '[]'::jsonb OR coalesce(last->'authoredChoiceConsequences','[]'::jsonb)IS DISTINCT FROM '[]'::jsonb OR coalesce(last->'authoredSceneTransitions','[]'::jsonb)IS DISTINCT FROM '[]'::jsonb OR jsonb_typeof(first->'authoredSceneTransitions')IS DISTINCT FROM 'array' THEN RETURN false;END IF;
 IF jsonb_array_length(first->'authoredSceneTransitions')<>1 THEN RETURN false;END IF;t=first->'authoredSceneTransitions'->0;
 IF jsonb_typeof(t)IS DISTINCT FROM 'object' OR NOT(t?&ARRAY['schemaVersion','decisionPointId','optionTargets']) OR t-ARRAY['schemaVersion','decisionPointId','optionTargets']<>'{}'::jsonb OR jsonb_typeof(t->'schemaVersion')IS DISTINCT FROM 'string' OR t->>'schemaVersion'IS DISTINCT FROM '1' OR jsonb_typeof(t->'decisionPointId')IS DISTINCT FROM 'string' OR t->>'decisionPointId'IS DISTINCT FROM first->'authoredChoices'->0->>'decisionPointId' OR jsonb_typeof(t->'optionTargets')IS DISTINCT FROM 'array' THEN RETURN false;END IF;
 n=jsonb_array_length(first->'authoredChoices'->0->'options');IF jsonb_array_length(t->'optionTargets')<>n THEN RETURN false;END IF;
 FOR i IN 0..n-1 LOOP o=t->'optionTargets'->i;
  IF jsonb_typeof(o)IS DISTINCT FROM 'object' OR NOT(o?&ARRAY['optionId','targetSceneId']) OR o-ARRAY['optionId','targetSceneId']<>'{}'::jsonb OR jsonb_typeof(o->'optionId')IS DISTINCT FROM 'string' OR o->>'optionId'IS DISTINCT FROM first->'authoredChoices'->0->'options'->i->>'optionId' OR jsonb_typeof(o->'targetSceneId')IS DISTINCT FROM 'string' OR o->>'targetSceneId'IS DISTINCT FROM last->>'sceneId' THEN RETURN false;END IF;
 END LOOP;
 RETURN true;
END $$;
CREATE FUNCTION dreamecho_content.private_two_scene_projection(b jsonb)RETURNS jsonb LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE first jsonb;last jsonb;
BEGIN
 IF dreamecho_content.private_two_scene_valid(b)IS DISTINCT FROM true THEN RETURN NULL;END IF;
 SELECT s INTO first FROM jsonb_array_elements(b->'scenes')s WHERE s->>'sceneId'=b->>'entrySceneId';SELECT s INTO last FROM jsonb_array_elements(b->'scenes')s WHERE s->>'sceneId'<>b->>'entrySceneId';
 RETURN jsonb_build_object('schemaVersion','4','compilerPolicy','dreamecho.private_playtest.public_projection.v4','title',b->'title','synopsis',b->'synopsis',
 'scene',jsonb_build_object('sceneId',first->'sceneId','title',first->'title','authoredChoices',first->'authoredChoices','authoredChoiceConsequences',first->'authoredChoiceConsequences','authoredSceneTransitions',first->'authoredSceneTransitions'),
 'nextScene',jsonb_build_object('kind','conditional_preview','sceneId',last->'sceneId','title',last->'title'),
 'characters',(SELECT jsonb_agg(jsonb_build_object('characterId',c->'characterId','displayName',c->'displayName','publicDescription',c->'publicDescription')ORDER BY c->>'characterId')FROM jsonb_array_elements(b->'characters')c),
 'compatibilityRequirements',jsonb_build_object('minReaderProtocol','1','presentationSchemaVersion','1','requiredCueKinds',jsonb_build_array('scene','dialogue','expression','gesture','interaction'),'decisionSemantics','core_validated_idempotent_v1','approvedFallbackSemanticIdentity',b->'compatibilityRequirements'->'approvedFallbackSemanticIdentity'));
END $$;


CREATE OR REPLACE FUNCTION dreamecho_content.private_playtest_etag(g dreamecho_content.private_playtest_grants,n bigint) RETURNS text LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT '"de-playtest-'||translate(rtrim(encode(sha256(convert_to(dreamecho_content.playtest_canonical_json(jsonb_build_object('kind','dreamecho.private_playtest.grant_etag.v1','grantRevision',n,'grant',jsonb_build_object('grantId',g.grant_id,'version',dreamecho_content.private_playtest_version_json(g),'viewerBindingHash',g.viewer_binding_hash,'createdAt',dreamecho_content.playtest_timestamp(g.created_at),'expiresAt',dreamecho_content.playtest_timestamp(g.expires_at),'limits',jsonb_build_object('grantDurationSeconds',600,'maxWorldInstances',1,'maxRootBranches',1,'maxAcceptedTurns',16,'maxProjectionBytes',65536,'maxActors',2,'maxScenes',CASE WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v4' THEN 2 ELSE 1 END)))),'UTF8')),'base64'),'='),'+/','-_')||'"'
$$;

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
 IF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v4' THEN
  IF body IS NULL OR NEW.projection_json IS NULL OR octet_length(NEW.projection_json)>65536 OR 'sha256:'||encode(sha256(convert_to(NEW.projection_json,'UTF8')),'hex')IS DISTINCT FROM NEW.projection_hash OR dreamecho_content.private_two_scene_valid(body)IS DISTINCT FROM true THEN RAISE EXCEPTION 'V4 requires exact saved two-public-scene source' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
  projected=NEW.projection_json::jsonb;expected=dreamecho_content.private_two_scene_projection(body);
  IF NEW.projection_json IS DISTINCT FROM dreamecho_content.playtest_canonical_json(projected) THEN RAISE EXCEPTION 'V4 canonical bytes required' USING ERRCODE='23514';END IF;
 ELSE
 IF body IS NULL OR NEW.projection_json IS NULL OR 'sha256:'||encode(sha256(convert_to(NEW.projection_json,'UTF8')),'hex')<>NEW.projection_hash
 OR jsonb_array_length(body->'characters')<>2 OR jsonb_array_length(body->'scenes')<>1
 OR jsonb_array_length(body->'scenes'->0->'characterIds')<>2
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'characters') c WHERE c ? 'casting' OR c ? 'avatarAsset' OR jsonb_array_length(c->'initialKnowledgeSources')<>0)
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'scenes') s WHERE s ? 'background' OR jsonb_array_length(coalesce(s->'decisionPoints','[]'::jsonb))<>0) THEN
  RAISE EXCEPTION 'Unsupported or unavailable exact public projection' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
  projected=NEW.projection_json::jsonb;
 -- V1/V2/V3 must never silently discard recognized V4 source gameplay.
 -- Omission and explicit [] remain compatible; JSON null/scalar/object cannot
 -- exploit SQL's three-valued logic or jsonb text coercion as an empty rule.
 IF body?'entrySceneId' OR EXISTS(
  SELECT 1 FROM jsonb_array_elements(body->'scenes') legacy_scene
  WHERE legacy_scene?'authoredSceneTransitions' AND
   CASE WHEN jsonb_typeof(legacy_scene->'authoredSceneTransitions')='array'
    THEN jsonb_array_length(legacy_scene->'authoredSceneTransitions')<>0
    ELSE true END
 ) THEN RAISE EXCEPTION 'Scene transitions require explicit V4 policy' USING ERRCODE='23514';END IF;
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
 END IF;
 IF projected IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Projection is not the exact public source fields' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 IF NEW.cast_hash<>dreamecho_content.playtest_digest(projected->'characters') OR NEW.capability_hash<>dreamecho_content.playtest_digest(projected->'compatibilityRequirements')
 OR NEW.content_version<>dreamecho_content.playtest_digest((dreamecho_content.private_playtest_version_json(NEW)-'contentVersion')||jsonb_build_object('kind','dreamecho.private_playtest.content_version.v1','contentOwner',jsonb_build_object('tenantId',NEW.tenant_id,'principalId',NEW.principal_id,'region',NEW.region))) THEN
  RAISE EXCEPTION 'Exact public version seals mismatch' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 pairing=jsonb_build_object('kind','dreamecho.private_playtest.pairing_binding.v1','tenantId',NEW.tenant_id,'region',NEW.region,'issuerPrincipalId',NEW.principal_id,'viewerPrincipalId',NEW.viewer_principal_id,'pairingConfigurationHash',NEW.pairing_configuration_hash,'coreLogin',NEW.core_login,'issuerMembershipId',NEW.issuer_membership_id,'viewerMembershipId',NEW.viewer_membership_id);
 IF NEW.viewer_binding_hash<>dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.private_playtest.viewer_binding.v1','pairing',pairing,'issuerControlRevision',NEW.issuer_control_revision,'viewerControlRevision',NEW.viewer_control_revision,'issuerSessionEpoch',NEW.issuer_session_epoch,'viewerSessionEpoch',NEW.viewer_session_epoch,'issuerAuthorizationVersion',NEW.issuer_authorization_version,'viewerAuthorizationVersion',NEW.viewer_authorization_version,'issuerAuthorityGeneration',NEW.issuer_authority_generation,'viewerAuthorityGeneration',NEW.viewer_authority_generation)) OR NEW.grant_etag<>dreamecho_content.private_playtest_etag(NEW,1) THEN
  RAISE EXCEPTION 'Exact private viewer/grant seals mismatch' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid'; END IF;
 expected=jsonb_build_object('GrantID',NEW.grant_id,'ViewerBindingHash',NEW.viewer_binding_hash,'CreatedAt',dreamecho_content.playtest_timestamp(NEW.created_at),'ExpiresAt',dreamecho_content.playtest_timestamp(NEW.expires_at),
 'Version',jsonb_build_object('WorldVersionID',NEW.world_version_id,'ContentRevision',jsonb_build_object('PackageID',NEW.package_id,'DraftID',NEW.draft_id,'Revision',NEW.revision,'ContentHash',NEW.content_hash,'ETag',NEW.source_etag,'Locale',NEW.locale),'CompilerPolicy',NEW.compiler_policy,'ProjectionHash',NEW.projection_hash,'CastHash',NEW.cast_hash,'CapabilityHash',NEW.capability_hash,'ContentVersion',NEW.content_version),
 'Limits',jsonb_build_object('GrantDurationSeconds',600,'MaxWorldInstances',1,'MaxRootBranches',1,'MaxAcceptedTurns',16,'MaxProjectionBytes',65536,'MaxActors',2,'MaxScenes',CASE WHEN NEW.compiler_policy='dreamecho.private_playtest.public_projection.v4' THEN 2 ELSE 1 END));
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
  OR NOT dreamecho_content.private_choice_array_valid(c->'renderers',1,4,ARRAY['static_2d','live2d','lightweight_2d'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'inputModes',1,4,ARRAY['text','choice','touch','voice'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedCueKinds',1,11,ARRAY['scene','background','dialogue','expression','gesture','voice','sound','transition','camera','interaction','checkpoint'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedDecisionSemantics',1,1,ARRAY['core_validated_idempotent_v1'])
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedPrivatePlaytestPolicies',1,4,ARRAY['dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4']) THEN RETURN false;END IF;
 IF jsonb_typeof(c->'supportedFallbackSemanticIdentities') IS DISTINCT FROM 'array' OR jsonb_array_length(c->'supportedFallbackSemanticIdentities')NOT BETWEEN 1 AND 16
  OR EXISTS(SELECT 1 FROM jsonb_array_elements(c->'supportedFallbackSemanticIdentities')x WHERE jsonb_typeof(x) IS DISTINCT FROM 'string' OR x#>>'{}'!~'^sha256:[a-f0-9]{64}$') THEN RETURN false;END IF;
 RETURN c->'inputModes'@>'["choice"]'::jsonb AND c->'supportedCueKinds'@>'["interaction"]'::jsonb
  AND c->'supportedFallbackSemanticIdentities'@>'["sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb"]'::jsonb
  AND(c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v2"]'::jsonb OR c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v3"]'::jsonb OR c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v4"]'::jsonb)
  AND(SELECT count(DISTINCT x)FROM jsonb_array_elements(c->'supportedPrivatePlaytestPolicies')x)=jsonb_array_length(c->'supportedPrivatePlaytestPolicies');
END $$;

CREATE TABLE dreamecho_world.public_scene_catalog(tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL CHECK(length(region)BETWEEN 1 AND 64),instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 scene_id dreamecho_identity.opaque_id NOT NULL CHECK(scene_id~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$'),PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,scene_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.instance_entry_bindings(tenant_id,principal_id,region,instance_id,branch_id)DEFERRABLE INITIALLY DEFERRED);
CREATE TABLE dreamecho_world.private_scene_transition_rules(tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL CHECK(length(region)BETWEEN 1 AND 64),instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 option_id dreamecho_identity.opaque_id NOT NULL,decision_id dreamecho_identity.opaque_id NOT NULL,
 from_scene_id dreamecho_identity.opaque_id NOT NULL,to_scene_id dreamecho_identity.opaque_id NOT NULL CHECK(from_scene_id<>to_scene_id),option_ordinal integer NOT NULL CHECK(option_ordinal BETWEEN 0 AND 3),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,option_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,option_ordinal),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,option_id)REFERENCES dreamecho_world.runtime_options(tenant_id,principal_id,region,instance_id,branch_id,option_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,decision_id)REFERENCES dreamecho_world.runtime_decisions(tenant_id,principal_id,region,instance_id,branch_id,decision_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,from_scene_id)REFERENCES dreamecho_world.public_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,to_scene_id)REFERENCES dreamecho_world.public_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id));
CREATE TABLE dreamecho_world.public_scene_transitions(tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL CHECK(length(region)BETWEEN 1 AND 64),instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 event_id dreamecho_identity.opaque_id NOT NULL,option_id dreamecho_identity.opaque_id NOT NULL,
 from_scene_id dreamecho_identity.opaque_id NOT NULL,to_scene_id dreamecho_identity.opaque_id NOT NULL CHECK(from_scene_id<>to_scene_id),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,event_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,event_id)REFERENCES dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,option_id)REFERENCES dreamecho_world.private_scene_transition_rules(tenant_id,principal_id,region,instance_id,branch_id,option_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,from_scene_id)REFERENCES dreamecho_world.public_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,to_scene_id)REFERENCES dreamecho_world.public_scene_catalog(tenant_id,principal_id,region,instance_id,branch_id,scene_id));
DO $policies$ DECLARE rel text;BEGIN
 FOREACH rel IN ARRAY ARRAY['public_scene_catalog','private_scene_transition_rules','public_scene_transitions']LOOP
  EXECUTE format('ALTER TABLE dreamecho_world.%I ENABLE ROW LEVEL SECURITY',rel);EXECUTE format('ALTER TABLE dreamecho_world.%I FORCE ROW LEVEL SECURITY',rel);
  EXECUTE format('CREATE POLICY core_scope ON dreamecho_world.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))',rel);
  EXECUTE format('REVOKE ALL ON dreamecho_world.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',rel);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_world.%I TO dreamecho_core',rel);
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',rel);
 END LOOP;END $policies$;


CREATE FUNCTION dreamecho_world.assert_two_scene_metric(t text,pid text,rg text,inst text,br text,initial boolean) RETURNS void
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE b dreamecho_world.instance_entry_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;body jsonb;c jsonb;scene jsonb;
 actual jsonb;expected jsonb;m dreamecho_world.runtime_relationship_metrics%ROWTYPE;resolved boolean;n integer;ev dreamecho_world.events%ROWTYPE;chosen text;declared_delta bigint;wanted bigint;
BEGIN
 SELECT * INTO b FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=t AND principal_id=pid AND region=rg AND instance_id=inst AND branch_id=br;
 IF b.entry_kind IS DISTINCT FROM 'private_playtest' THEN RETURN;END IF;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=b.tenant_id AND principal_id=b.grant_author_principal_id AND region=b.region AND grant_id=b.grant_id;
 IF b.origin_json#>>'{version,compilerPolicy}' IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v4' THEN RETURN;END IF;
 IF g.grant_id IS NULL OR g.compiler_policy IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v4' THEN RAISE EXCEPTION 'Actual visible V3 grant identity required' USING ERRCODE='23514';END IF;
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
   OR NOT EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts cr WHERE cr.tenant_id=t AND cr.principal_id=pid AND cr.region=rg AND cr.instance_id=inst AND cr.branch_id=br AND cr.turn_id=ev.turn_id AND cr.run_id=ev.run_id AND cr.world_revision_after=ev.world_revision AND(NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_relationship_metrics fresh WHERE fresh.tenant_id=t AND fresh.principal_id=pid AND fresh.region=rg AND fresh.instance_id=inst AND fresh.branch_id=br AND fresh.xmin=pg_current_xact_id()::text::xid) OR cr.xmin=pg_current_xact_id()::text::xid))
  THEN RAISE EXCEPTION 'Public value requires same-transaction exact choice/event/receipt' USING ERRCODE='23514';END IF;
 END IF;
 SELECT count(*)INTO n FROM dreamecho_world.relationship_effects x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 IF NOT resolved AND n<>0 OR resolved AND declared_delta=0 AND n<>0 OR resolved AND declared_delta<>0 AND(n<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.relationship_effects x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.event_id=ev.event_id AND x.rule_id=dreamecho_world.public_choice_rule_id(b.projection_hash,chosen) AND x.character_id=c->>'characterId' AND x.metric='trust' AND x.before_value=50 AND x.after_value=wanted AND x.delta=declared_delta AND x.metric_revision=1)) THEN RAISE EXCEPTION 'Public effect must close exact chosen declared_delta once' USING ERRCODE='23514';END IF;
END $$;

CREATE FUNCTION dreamecho_world.assert_two_scene_state(t text,pid text,rg text,inst text,br text,initial boolean)RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE b dreamecho_world.instance_entry_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;r dreamecho_world.creation_receipts%ROWTYPE;
 body jsonb;c jsonb;req jsonb;actual jsonb;expected jsonb;entry_id text;next_id text;decision text;current_id text;display_id text;rev bigint;resolved boolean;n integer;chosen text;move dreamecho_world.public_scene_transitions%ROWTYPE;ev dreamecho_world.events%ROWTYPE;
BEGIN
 SELECT * INTO b FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=t AND principal_id=pid AND region=rg AND instance_id=inst AND branch_id=br;
 IF b.origin_json#>>'{version,compilerPolicy}'IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v4' THEN RETURN;END IF;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=b.tenant_id AND principal_id=b.grant_author_principal_id AND region=b.region AND grant_id=b.grant_id;
 IF b.entry_kind IS DISTINCT FROM 'private_playtest' OR g.grant_id IS NULL OR g.compiler_policy IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v4' THEN RAISE EXCEPTION 'Actual V4 entry/grant required' USING ERRCODE='23514';END IF;
 SELECT s.body::jsonb INTO body FROM dreamecho_memory.source_bodies s WHERE s.tenant_id=t AND s.principal_id=pid AND s.region=rg AND s.instance_id=inst AND s.branch_id=br AND s.source_id=b.ingress_source_id AND s.source_revision=1;
 IF body IS NULL OR dreamecho_content.playtest_digest(body)IS DISTINCT FROM b.projection_hash OR body->'schemaVersion'IS DISTINCT FROM '"4"'::jsonb OR body->>'compilerPolicy'IS DISTINCT FROM g.compiler_policy THEN RAISE EXCEPTION 'Exact governed V4 projection required' USING ERRCODE='23514';END IF;
 entry_id=body->'scene'->>'sceneId';next_id=body->'nextScene'->>'sceneId';decision=body->'scene'->'authoredChoices'->0->>'decisionPointId';
 SELECT jsonb_agg(x.scene_id ORDER BY x.scene_id)INTO actual FROM dreamecho_world.public_scene_catalog x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT jsonb_agg(x ORDER BY x#>>'{}')INTO expected FROM jsonb_array_elements(jsonb_build_array(entry_id,next_id))x;
 IF actual IS DISTINCT FROM expected OR entry_id=next_id THEN RAISE EXCEPTION 'Exact two public scene catalog required' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(jsonb_build_object('optionId',x.option_id,'targetSceneId',x.to_scene_id,'decisionId',x.decision_id,'fromSceneId',x.from_scene_id,'ordinal',x.option_ordinal)ORDER BY x.option_ordinal)INTO actual FROM dreamecho_world.private_scene_transition_rules x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT jsonb_agg(jsonb_build_object('optionId',o->>'optionId','targetSceneId',o->>'targetSceneId','decisionId',decision,'fromSceneId',entry_id,'ordinal',ord-1)ORDER BY ord)INTO expected FROM jsonb_array_elements(body->'scene'->'authoredSceneTransitions'->0->'optionTargets')WITH ORDINALITY z(o,ord);
 IF actual IS DISTINCT FROM expected OR expected IS NULL THEN RAISE EXCEPTION 'Exact ordered option/scene rules required' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.private_playtest_choice_bindings x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br)OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_hotspots x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br)OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_inventory x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br)THEN RAISE EXCEPTION 'V4 cannot borrow legacy singleton-scene bindings or hidden gameplay' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(jsonb_build_object('id',x.character_id,'present',x.present)ORDER BY x.character_id)INTO actual FROM dreamecho_world.runtime_characters x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT jsonb_agg(jsonb_build_object('id',x->>'characterId','present',true)ORDER BY x->>'characterId')INTO expected FROM jsonb_array_elements(body->'characters')x;
 IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Both scenes require the same exact two public actors' USING ERRCODE='23514';END IF;
 SELECT count(*)INTO n FROM dreamecho_world.runtime_decisions x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT x.resolved INTO resolved FROM dreamecho_world.runtime_decisions x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.decision_id=decision;
 IF n<>1 OR resolved IS NULL THEN RAISE EXCEPTION 'Exactly the source choice required' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(jsonb_build_object('optionId',o.option_id,'available',o.available,'requiredItemId',o.required_item_id,'decisionId',o.decision_id)ORDER BY o.option_id)INTO actual FROM dreamecho_world.runtime_options o WHERE o.tenant_id=t AND o.principal_id=pid AND o.region=rg AND o.instance_id=inst AND o.branch_id=br;
 SELECT jsonb_agg(jsonb_build_object('optionId',o->>'optionId','available',true,'requiredItemId',NULL,'decisionId',decision)ORDER BY o->>'optionId')INTO expected FROM jsonb_array_elements(body->'scene'->'authoredChoices'->0->'options')o;
 IF actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Exact source choice options required' USING ERRCODE='23514';END IF;
 SELECT x.scene_id,x.last_presentation_scene_id,y.revision INTO current_id,display_id,rev FROM dreamecho_world.runtime_scenes x JOIN dreamecho_world.branches y USING(tenant_id,principal_id,region,instance_id,branch_id)WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 SELECT count(*)INTO n FROM dreamecho_world.public_scene_transitions x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
 IF NOT resolved THEN
  IF current_id IS DISTINCT FROM entry_id OR n<>0 THEN RAISE EXCEPTION 'Unconsumed source choice must remain in entry scene' USING ERRCODE='23514';END IF;
 ELSE
  SELECT * INTO move FROM dreamecho_world.public_scene_transitions x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br;
  SELECT e.* INTO ev FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND a.action_kind='chose';
  SELECT a.object_id INTO chosen FROM dreamecho_world.event_actions a WHERE a.tenant_id=t AND a.principal_id=pid AND a.region=rg AND a.instance_id=inst AND a.branch_id=br AND a.event_id=ev.event_id AND a.action_kind='chose';
  IF n<>1 OR current_id IS DISTINCT FROM next_id OR move.event_id IS DISTINCT FROM ev.event_id OR move.option_id IS DISTINCT FROM chosen OR move.from_scene_id IS DISTINCT FROM entry_id OR move.to_scene_id IS DISTINCT FROM next_id OR NOT EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts cr WHERE cr.tenant_id=t AND cr.principal_id=pid AND cr.region=rg AND cr.instance_id=inst AND cr.branch_id=br AND cr.turn_id=ev.turn_id AND cr.run_id=ev.run_id AND cr.world_revision_after=ev.world_revision)THEN RAISE EXCEPTION 'One exact source transition/event/receipt required' USING ERRCODE='23514';END IF;
  IF EXISTS(SELECT 1 FROM dreamecho_world.public_scene_transitions x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.xmin=pg_current_xact_id()::text::xid)AND NOT EXISTS(SELECT 1 FROM dreamecho_world.events e JOIN dreamecho_interaction.commit_receipts cr USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND e.event_id=move.event_id AND e.xmin=pg_current_xact_id()::text::xid AND cr.xmin=pg_current_xact_id()::text::xid AND cr.world_revision_after=e.world_revision)THEN RAISE EXCEPTION 'New transition must share its actual TxB event and receipt' USING ERRCODE='23514';END IF;
 END IF;
 IF display_id IS DISTINCT FROM(CASE WHEN NOT resolved OR ev.world_revision=rev THEN entry_id ELSE next_id END)THEN RAISE EXCEPTION 'Historical presentation scene must match latest actual turn' USING ERRCODE='23514';END IF;
 IF rev>0 AND EXISTS(SELECT 1 FROM dreamecho_world.runtime_scenes x WHERE x.tenant_id=t AND x.principal_id=pid AND x.region=rg AND x.instance_id=inst AND x.branch_id=br AND x.xmin=pg_current_xact_id()::text::xid)AND NOT EXISTS(SELECT 1 FROM dreamecho_world.events e JOIN dreamecho_interaction.commit_receipts cr USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)WHERE e.tenant_id=t AND e.principal_id=pid AND e.region=rg AND e.instance_id=inst AND e.branch_id=br AND e.world_revision=rev AND cr.world_revision_after=rev AND e.xmin=pg_current_xact_id()::text::xid AND cr.xmin=pg_current_xact_id()::text::xid)THEN RAISE EXCEPTION 'Scene update requires latest actual same-TxB receipt' USING ERRCODE='23514';END IF;
 IF initial THEN
  SELECT *INTO r FROM dreamecho_world.creation_receipts WHERE tenant_id=t AND principal_id=pid AND region=rg AND instance_id=inst AND branch_id=br;
  IF rev<>0 OR resolved OR r.operation_type IS DISTINCT FROM 'playtest.world.create' OR r.client_capabilities_json IS NULL OR NOT dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)THEN RAISE EXCEPTION 'V4 setup requires original active grant/creation' USING ERRCODE='23514';END IF;
  c=convert_from(r.client_capabilities_json,'UTF8')::jsonb;IF dreamecho_world.private_choice_caps_valid(c)IS DISTINCT FROM true OR NOT(c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v4"]'::jsonb)OR convert_from(r.client_capabilities_json,'UTF8')IS DISTINCT FROM dreamecho_world.entry_canonical_json(c)OR c->>'locale'IS DISTINCT FROM r.locale THEN RAISE EXCEPTION 'V4 explicit captured reader required' USING ERRCODE='23514';END IF;
  req=jsonb_build_object('kind','dreamecho.private_playtest.world.create.v1','targetId',r.target_grant_id,'request',jsonb_build_object('locale',r.locale,'clientCapabilities',c));IF r.request_fingerprint IS DISTINCT FROM 'sha256:'||encode(sha256(convert_to(dreamecho_world.entry_canonical_json(req),'UTF8')),'hex')THEN RAISE EXCEPTION 'V4 original capabilities fingerprint mismatch' USING ERRCODE='23514';END IF;
 END IF;
 PERFORM dreamecho_world.assert_two_scene_metric(t,pid,rg,inst,br,initial);
END $$;

CREATE FUNCTION dreamecho_world.close_two_scene_state()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN PERFORM dreamecho_world.assert_two_scene_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,false);RETURN NEW;END $$;
CREATE FUNCTION dreamecho_world.guard_two_scene_fact()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE v4 boolean;
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id AND b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v4')INTO v4;
  IF NOT v4 THEN RAISE EXCEPTION 'New scene metadata requires actual V4 entry' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=OLD.tenant_id AND b.principal_id=OLD.principal_id AND b.region=OLD.region AND b.instance_id=OLD.instance_id AND b.branch_id=OLD.branch_id AND b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v4')INTO v4;
 IF v4 THEN
  IF TG_OP='DELETE' OR TG_TABLE_NAME='runtime_options' THEN RAISE EXCEPTION 'Source scene/choice facts cannot be removed or rewritten' USING ERRCODE='23514';END IF;
  IF TG_TABLE_NAME='runtime_decisions'THEN
   IF(to_jsonb(NEW)-'resolved')IS DISTINCT FROM(to_jsonb(OLD)-'resolved')OR OLD.resolved AND NOT NEW.resolved THEN RAISE EXCEPTION 'Source choice cannot revive' USING ERRCODE='23514';END IF;
  END IF;
  IF TG_TABLE_NAME='runtime_scenes'AND(to_jsonb(NEW)-ARRAY['scene_id','last_presentation_scene_id'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['scene_id','last_presentation_scene_id'])THEN RAISE EXCEPTION 'Scene identity is immutable' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
END $$;
DO $triggers$ DECLARE rel text;BEGIN
 FOREACH rel IN ARRAY ARRAY['public_scene_catalog','private_scene_transition_rules','public_scene_transitions']LOOP
  EXECUTE format('CREATE TRIGGER require_v4 BEFORE INSERT ON dreamecho_world.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_two_scene_fact()',rel);
  EXECUTE format('CREATE CONSTRAINT TRIGGER close_v4 AFTER INSERT ON dreamecho_world.%I DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_two_scene_state()',rel);
 END LOOP;
 FOREACH rel IN ARRAY ARRAY['runtime_scenes','runtime_decisions','runtime_options','runtime_rules','runtime_relationship_metrics','relationship_effects','event_actions']LOOP
  EXECUTE format('CREATE CONSTRAINT TRIGGER close_v4 AFTER INSERT OR UPDATE ON dreamecho_world.%I DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_two_scene_state()',rel);
 END LOOP;
 FOREACH rel IN ARRAY ARRAY['runtime_scenes','runtime_decisions','runtime_options']LOOP
  EXECUTE format('CREATE TRIGGER guard_v4 BEFORE UPDATE OR DELETE ON dreamecho_world.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_two_scene_fact()',rel);
 END LOOP;
END $triggers$;


CREATE OR REPLACE FUNCTION dreamecho_world.guard_public_choice_fact() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE v3 boolean;
BEGIN
 SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=OLD.tenant_id AND b.principal_id=OLD.principal_id AND b.region=OLD.region AND b.instance_id=OLD.instance_id AND b.branch_id=OLD.branch_id AND b.origin_json#>>'{version,compilerPolicy}'IN('dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4'))INTO v3;
 IF v3 THEN
  IF TG_OP='DELETE' OR TG_TABLE_NAME='runtime_rules' THEN RAISE EXCEPTION 'Declared public rule/metric identity is immutable' USING ERRCODE='23514';END IF;
  IF(to_jsonb(NEW)-ARRAY['value','revision','rule_event_id'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['value','revision','rule_event_id']) OR OLD.revision<>0 OR OLD.value<>50 OR OLD.rule_event_id IS NOT NULL OR NEW.revision<>1 OR NEW.rule_event_id IS NULL THEN RAISE EXCEPTION 'Public metric can only consume its original source rule once' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_world.close_private_playtest_choice()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE b dreamecho_world.instance_entry_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;r dreamecho_world.creation_receipts%ROWTYPE;
 c jsonb;p jsonb;ch jsonb;cb dreamecho_world.private_playtest_choice_bindings%ROWTYPE;n integer;req jsonb;actual_options jsonb;expected_options jsonb;
BEGIN
 SELECT * INTO b FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO r FROM dreamecho_world.creation_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO cb FROM dreamecho_world.private_playtest_choice_bindings WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 IF b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v4' THEN PERFORM dreamecho_world.assert_two_scene_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,true);RETURN NEW;END IF;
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

REVOKE ALL ON FUNCTION dreamecho_content.private_two_scene_valid(jsonb),dreamecho_content.private_two_scene_projection(jsonb),dreamecho_world.assert_two_scene_metric(text,text,text,text,text,boolean),dreamecho_world.assert_two_scene_state(text,text,text,text,text,boolean),dreamecho_world.close_two_scene_state(),dreamecho_world.guard_two_scene_fact()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.private_two_scene_valid(jsonb),dreamecho_content.private_two_scene_projection(jsonb),dreamecho_world.assert_two_scene_metric(text,text,text,text,text,boolean),dreamecho_world.assert_two_scene_state(text,text,text,text,text,boolean)TO dreamecho_core;
RESET ROLE;
