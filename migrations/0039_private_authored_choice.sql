-- Additive private authored-choice policy. Prior migration bytes remain frozen.
SET ROLE dreamecho_migration_owner;

ALTER TABLE dreamecho_content.private_playtest_grants DROP CONSTRAINT private_playtest_grants_compiler_policy_check;
ALTER TABLE dreamecho_content.private_playtest_grants ADD CONSTRAINT private_playtest_grants_compiler_policy_check CHECK(compiler_policy IN('dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2'));
ALTER TABLE dreamecho_world.creation_receipts ADD COLUMN client_capabilities_json bytea CHECK(client_capabilities_json IS NULL OR octet_length(client_capabilities_json) BETWEEN 2 AND 16384);

CREATE FUNCTION dreamecho_content.private_choice_array_valid(v jsonb,lo integer,hi integer,allowed text[])RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
BEGIN
 IF jsonb_typeof(v) IS DISTINCT FROM 'array' THEN RETURN false;END IF;
 IF jsonb_array_length(v)<lo OR jsonb_array_length(v)>hi THEN RETURN false;END IF;
 RETURN NOT EXISTS(SELECT 1 FROM jsonb_array_elements(v)x WHERE jsonb_typeof(x) IS DISTINCT FROM 'string' OR NOT(x#>>'{}'=ANY(allowed)));
END $$;

CREATE FUNCTION dreamecho_content.private_choice_template_valid(choices jsonb)RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE c jsonb;o jsonb;n integer;
BEGIN
 IF jsonb_typeof(choices) IS DISTINCT FROM 'array' OR jsonb_array_length(choices)<>1 THEN RETURN false;END IF;
 c=choices->0;
 IF jsonb_typeof(c) IS DISTINCT FROM 'object' OR NOT(c?&ARRAY['schemaVersion','decisionPointId','options']) OR c-ARRAY['schemaVersion','decisionPointId','options']<>'{}'::jsonb
  OR jsonb_typeof(c->'schemaVersion') IS DISTINCT FROM 'string' OR c->>'schemaVersion' IS DISTINCT FROM '1' OR jsonb_typeof(c->'decisionPointId') IS DISTINCT FROM 'string' OR c->>'decisionPointId'!~'^de_decisionpoint_[0-9a-hjkmnp-tv-z]{26}$' OR jsonb_typeof(c->'options') IS DISTINCT FROM 'array' THEN RETURN false;END IF;
 n=jsonb_array_length(c->'options');IF n<2 OR n>4 THEN RETURN false;END IF;
 FOR o IN SELECT x FROM jsonb_array_elements(c->'options')x LOOP
  IF jsonb_typeof(o) IS DISTINCT FROM 'object' OR NOT(o?&ARRAY['optionId','label']) OR o-ARRAY['optionId','label']<>'{}'::jsonb
   OR jsonb_typeof(o->'optionId') IS DISTINCT FROM 'string' OR o->>'optionId'!~'^de_option_[0-9a-hjkmnp-tv-z]{26}$'
   OR jsonb_typeof(o->'label') IS DISTINCT FROM 'string' OR char_length(o->>'label')NOT BETWEEN 1 AND 512
   OR btrim(o->>'label',U&'\0009\000A\000B\000C\000D\0020\0085\00A0\1680\2000\2001\2002\2003\2004\2005\2006\2007\2008\2009\200A\2028\2029\202F\205F\3000')='' THEN RETURN false;END IF;
 END LOOP;
 RETURN(SELECT count(DISTINCT x->>'optionId')FROM jsonb_array_elements(c->'options')x)=n;
END $$;

CREATE FUNCTION dreamecho_content.private_choice_source_requirements_valid(v jsonb)RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
BEGIN
 IF jsonb_typeof(v) IS DISTINCT FROM 'object' OR NOT(v?&ARRAY['minReaderProtocol','presentationSchemaVersion','requiredCueKinds','decisionSemantics','approvedFallbackSemanticIdentity'])
 OR v-ARRAY['minReaderProtocol','presentationSchemaVersion','requiredCueKinds','decisionSemantics','approvedFallbackSemanticIdentity']<>'{}'::jsonb
 OR jsonb_typeof(v->'minReaderProtocol') IS DISTINCT FROM 'string' OR jsonb_typeof(v->'presentationSchemaVersion') IS DISTINCT FROM 'string'
 OR jsonb_typeof(v->'decisionSemantics') IS DISTINCT FROM 'string' OR jsonb_typeof(v->'approvedFallbackSemanticIdentity') IS DISTINCT FROM 'string'
 OR NOT dreamecho_content.private_choice_array_valid(v->'requiredCueKinds',3,5,ARRAY['scene','dialogue','expression','gesture','interaction']) THEN RETURN false;END IF;
 RETURN coalesce(v->>'minReaderProtocol'='1' AND v->>'presentationSchemaVersion'='1' AND v->>'decisionSemantics'='core_validated_idempotent_v1'
 AND v->>'approvedFallbackSemanticIdentity'='sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb'
 AND dreamecho_content.private_choice_array_valid(v->'requiredCueKinds',3,5,ARRAY['scene','dialogue','expression','gesture','interaction'])
 AND v->'requiredCueKinds'@>'["scene","dialogue","interaction"]'::jsonb
 AND(SELECT count(DISTINCT x)FROM jsonb_array_elements(v->'requiredCueKinds')x)=jsonb_array_length(v->'requiredCueKinds'),false);
END $$;

CREATE FUNCTION dreamecho_world.private_choice_caps_valid(c jsonb)RETURNS boolean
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
  OR NOT dreamecho_content.private_choice_array_valid(c->'supportedPrivatePlaytestPolicies',1,2,ARRAY['dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2']) THEN RETURN false;END IF;
 IF jsonb_typeof(c->'supportedFallbackSemanticIdentities') IS DISTINCT FROM 'array' OR jsonb_array_length(c->'supportedFallbackSemanticIdentities')NOT BETWEEN 1 AND 16
  OR EXISTS(SELECT 1 FROM jsonb_array_elements(c->'supportedFallbackSemanticIdentities')x WHERE jsonb_typeof(x) IS DISTINCT FROM 'string' OR x#>>'{}'!~'^sha256:[a-f0-9]{64}$') THEN RETURN false;END IF;
 RETURN c->'inputModes'@>'["choice"]'::jsonb AND c->'supportedCueKinds'@>'["interaction"]'::jsonb
  AND c->'supportedFallbackSemanticIdentities'@>'["sha256:1c1ae85a7e1cd4b76f7b4164d7526e51abfc4439ab1aa16bd0ea3d43ca9735cb"]'::jsonb
  AND c->'supportedPrivatePlaytestPolicies'@>'["dreamecho.private_playtest.public_projection.v2"]'::jsonb
  AND(SELECT count(DISTINCT x)FROM jsonb_array_elements(c->'supportedPrivatePlaytestPolicies')x)=jsonb_array_length(c->'supportedPrivatePlaytestPolicies');
END $$;

CREATE TABLE dreamecho_world.private_playtest_choice_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL CHECK(length(region)BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 decision_id dreamecho_identity.opaque_id NOT NULL CHECK(decision_id~'^de_decisionpoint_'),scene_id dreamecho_identity.opaque_id NOT NULL CHECK(scene_id~'^de_scene_'),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,decision_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,decision_id)REFERENCES dreamecho_world.runtime_decisions(tenant_id,principal_id,region,instance_id,branch_id,decision_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,scene_id)REFERENCES dreamecho_world.runtime_scenes(tenant_id,principal_id,region,instance_id,branch_id,scene_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.instance_entry_bindings(tenant_id,principal_id,region,instance_id,branch_id)DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_world.private_playtest_choice_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_world.private_playtest_choice_bindings FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_world.private_playtest_choice_bindings TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_world.private_playtest_choice_bindings FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT SELECT,INSERT ON dreamecho_world.private_playtest_choice_bindings TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.private_playtest_choice_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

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
 IF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v1' THEN
  IF body->'scenes'->0 ? 'authoredChoices' AND (jsonb_typeof(body->'scenes'->0->'authoredChoices') IS DISTINCT FROM 'array' OR jsonb_array_length(body->'scenes'->0->'authoredChoices')<>0) THEN
   RAISE EXCEPTION 'V1 cannot activate authored choices' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
 SELECT jsonb_build_object('schemaVersion','1','compilerPolicy',NEW.compiler_policy,'title',body->'title','synopsis',body->'synopsis',
 'scene',jsonb_build_object('sceneId',body->'scenes'->0->'sceneId','title',body->'scenes'->0->'title'),
 'characters',(SELECT jsonb_agg(jsonb_build_object('characterId',c->'characterId','displayName',c->'displayName','publicDescription',c->'publicDescription') ORDER BY c->>'characterId') FROM jsonb_array_elements(body->'characters') c),
 'compatibilityRequirements',jsonb_build_object('minReaderProtocol','1','presentationSchemaVersion','1','requiredCueKinds',jsonb_build_array('scene','dialogue','expression','gesture'),'decisionSemantics','core_validated_idempotent_v1','approvedFallbackSemanticIdentity',body->'compatibilityRequirements'->'approvedFallbackSemanticIdentity')) INTO expected;
 ELSIF NEW.compiler_policy='dreamecho.private_playtest.public_projection.v2' THEN
  IF NEW.projection_json IS DISTINCT FROM dreamecho_content.playtest_canonical_json(projected)
   OR jsonb_typeof(body->'schemaVersion') IS DISTINCT FROM 'string' OR body->>'schemaVersion' IS DISTINCT FROM '1'
   OR dreamecho_content.private_choice_template_valid(body->'scenes'->0->'authoredChoices') IS DISTINCT FROM true
   OR dreamecho_content.private_choice_source_requirements_valid(body->'compatibilityRequirements') IS DISTINCT FROM true
   OR (SELECT count(DISTINCT c->>'characterId') FROM jsonb_array_elements(body->'characters')c)<>2
   OR (SELECT jsonb_agg(c->'characterId' ORDER BY c->>'characterId') FROM jsonb_array_elements(body->'characters')c) IS DISTINCT FROM (SELECT jsonb_agg(c ORDER BY c#>>'{}') FROM jsonb_array_elements(body->'scenes'->0->'characterIds')c)
  THEN RAISE EXCEPTION 'V2 requires one closed real authored choice and exact public roster' USING ERRCODE='23514',CONSTRAINT='private_playtest_invalid';END IF;
  SELECT jsonb_build_object('schemaVersion','2','compilerPolicy',NEW.compiler_policy,'title',body->'title','synopsis',body->'synopsis',
   'scene',jsonb_build_object('sceneId',body->'scenes'->0->'sceneId','title',body->'scenes'->0->'title','authoredChoices',body->'scenes'->0->'authoredChoices'),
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

CREATE FUNCTION dreamecho_world.close_private_playtest_choice()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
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
 IF g.compiler_policy IS DISTINCT FROM 'dreamecho.private_playtest.public_projection.v2' OR r.operation_type IS DISTINCT FROM 'playtest.world.create' OR r.client_capabilities_json IS NULL OR NOT dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id) THEN RAISE EXCEPTION 'Actual active V2 grant and captured capabilities required' USING ERRCODE='23514';END IF;
 c=convert_from(r.client_capabilities_json,'UTF8')::jsonb;
 IF dreamecho_world.private_choice_caps_valid(c) IS DISTINCT FROM true OR convert_from(r.client_capabilities_json,'UTF8')<>dreamecho_world.entry_canonical_json(c) OR c->>'locale'IS DISTINCT FROM r.locale THEN RAISE EXCEPTION 'Exact captured V2 capabilities required' USING ERRCODE='23514';END IF;
 req=jsonb_build_object('kind','dreamecho.private_playtest.world.create.v1','targetId',r.target_grant_id,'request',jsonb_build_object('locale',r.locale,'clientCapabilities',c));
 IF r.request_fingerprint<>'sha256:'||encode(sha256(convert_to(dreamecho_world.entry_canonical_json(req),'UTF8')),'hex') THEN RAISE EXCEPTION 'Captured capabilities differ from original request fingerprint' USING ERRCODE='23514';END IF;
 SELECT body::jsonb INTO p FROM dreamecho_memory.source_bodies WHERE tenant_id=b.tenant_id AND principal_id=b.principal_id AND region=b.region AND instance_id=b.instance_id AND branch_id=b.branch_id AND source_id=b.ingress_source_id AND source_revision=1;
 IF p IS NULL OR p->>'schemaVersion'IS DISTINCT FROM '2' OR p->>'compilerPolicy'IS DISTINCT FROM g.compiler_policy OR dreamecho_content.private_choice_template_valid(p->'scene'->'authoredChoices') IS DISTINCT FROM true THEN RAISE EXCEPTION 'Actual governed V2 source template required' USING ERRCODE='23514';END IF;
 ch=p->'scene'->'authoredChoices'->0;
 IF cb.decision_id IS NULL OR cb.decision_id IS DISTINCT FROM ch->>'decisionPointId' OR cb.scene_id IS DISTINCT FROM p->'scene'->>'sceneId'
  OR NOT EXISTS(SELECT 1 FROM dreamecho_world.branches x WHERE x.tenant_id=b.tenant_id AND x.principal_id=b.principal_id AND x.region=b.region AND x.instance_id=b.instance_id AND x.branch_id=b.branch_id AND x.revision=0 AND x.active_turn_id IS NULL)
 THEN RAISE EXCEPTION 'V2 choice must initialize once in its original scene/world creation' USING ERRCODE='23514';END IF;
 SELECT count(*)INTO n FROM dreamecho_world.runtime_decisions WHERE tenant_id=b.tenant_id AND principal_id=b.principal_id AND region=b.region AND instance_id=b.instance_id AND branch_id=b.branch_id;
 IF n<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions d WHERE d.tenant_id=b.tenant_id AND d.principal_id=b.principal_id AND d.region=b.region AND d.instance_id=b.instance_id AND d.branch_id=b.branch_id AND d.decision_id=cb.decision_id AND NOT d.resolved)THEN RAISE EXCEPTION 'V2 creation needs exactly one unresolved decision' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(jsonb_build_object('optionId',o.option_id,'available',o.available,'requiredItemId',o.required_item_id,'decisionId',o.decision_id)ORDER BY o.option_id)INTO actual_options FROM dreamecho_world.runtime_options o WHERE o.tenant_id=b.tenant_id AND o.principal_id=b.principal_id AND o.region=b.region AND o.instance_id=b.instance_id AND o.branch_id=b.branch_id;
 SELECT jsonb_agg(jsonb_build_object('optionId',o->>'optionId','available',true,'requiredItemId',NULL,'decisionId',cb.decision_id)ORDER BY o->>'optionId')INTO expected_options FROM jsonb_array_elements(ch->'options')o;
 IF actual_options IS DISTINCT FROM expected_options THEN RAISE EXCEPTION 'V2 options must close exact source IDs with no conditions' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER private_choice_closed AFTER INSERT ON dreamecho_world.private_playtest_choice_bindings DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_private_playtest_choice();
CREATE CONSTRAINT TRIGGER private_choice_entry_closed AFTER INSERT ON dreamecho_world.instance_entry_bindings DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_private_playtest_choice();
CREATE CONSTRAINT TRIGGER private_choice_caps_closed AFTER INSERT ON dreamecho_world.creation_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_private_playtest_choice();
CREATE CONSTRAINT TRIGGER private_choice_decision_closed AFTER INSERT ON dreamecho_world.runtime_decisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_private_playtest_choice();
CREATE CONSTRAINT TRIGGER private_choice_option_closed AFTER INSERT ON dreamecho_world.runtime_options DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_private_playtest_choice();

CREATE FUNCTION dreamecho_world.guard_private_choice_fact()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d text;
BEGIN
 IF TG_TABLE_NAME='runtime_decisions'THEN d=OLD.decision_id;ELSE d=OLD.decision_id;END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.private_playtest_choice_bindings b WHERE b.tenant_id=OLD.tenant_id AND b.principal_id=OLD.principal_id AND b.region=OLD.region AND b.instance_id=OLD.instance_id AND b.branch_id=OLD.branch_id AND b.decision_id=d)THEN
  IF TG_OP='DELETE' OR TG_TABLE_NAME='runtime_options' THEN RAISE EXCEPTION 'Bound choice identity/options are immutable' USING ERRCODE='23514';END IF;
  IF(to_jsonb(NEW)-'resolved')IS DISTINCT FROM(to_jsonb(OLD)-'resolved') OR OLD.resolved AND NOT NEW.resolved THEN RAISE EXCEPTION 'Bound choice consumption cannot reset' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='DELETE' THEN RETURN OLD;END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER private_choice_fact_guard BEFORE UPDATE OR DELETE ON dreamecho_world.runtime_decisions FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_private_choice_fact();
CREATE TRIGGER private_choice_option_guard BEFORE UPDATE OR DELETE ON dreamecho_world.runtime_options FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_private_choice_fact();

-- Transaction-local xmin is used only to reject borrowing an already committed
-- event/receipt. It is not persisted or exposed as a second consumption state.
CREATE FUNCTION dreamecho_world.close_private_choice_consumption()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d text;n integer;
BEGIN
 IF TG_TABLE_NAME='runtime_decisions' THEN
  IF OLD.resolved OR NOT NEW.resolved THEN RETURN NEW;END IF;
  SELECT b.decision_id INTO d FROM dreamecho_world.private_playtest_choice_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id AND b.decision_id=NEW.decision_id;
 ELSE
  IF NEW.action_kind<>'chose' THEN RETURN NEW;END IF;
  SELECT b.decision_id INTO d FROM dreamecho_world.private_playtest_choice_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id;
  IF d IS NOT NULL AND NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_options o WHERE o.tenant_id=NEW.tenant_id AND o.principal_id=NEW.principal_id AND o.region=NEW.region AND o.instance_id=NEW.instance_id AND o.branch_id=NEW.branch_id AND o.decision_id=d AND o.option_id=NEW.object_id)THEN RAISE EXCEPTION 'Bound V2 choice event requires an exact source option' USING ERRCODE='23514';END IF;
 END IF;
 IF d IS NULL THEN RETURN NEW;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.decision_id=d AND x.resolved)THEN RAISE EXCEPTION 'Bound chose event requires resolved runtime decision' USING ERRCODE='23514';END IF;
 SELECT count(*) INTO n FROM dreamecho_world.event_actions a JOIN dreamecho_world.runtime_options o ON o.tenant_id=a.tenant_id AND o.principal_id=a.principal_id AND o.region=a.region AND o.instance_id=a.instance_id AND o.branch_id=a.branch_id AND o.option_id=a.object_id WHERE a.tenant_id=NEW.tenant_id AND a.principal_id=NEW.principal_id AND a.region=NEW.region AND a.instance_id=NEW.instance_id AND a.branch_id=NEW.branch_id AND a.action_kind='chose' AND o.decision_id=d;
 IF n<>1 OR NOT EXISTS(
  SELECT 1 FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)
  JOIN dreamecho_world.runtime_options o ON o.tenant_id=a.tenant_id AND o.principal_id=a.principal_id AND o.region=a.region AND o.instance_id=a.instance_id AND o.branch_id=a.branch_id AND o.option_id=a.object_id
  JOIN dreamecho_interaction.commit_receipts c ON c.tenant_id=e.tenant_id AND c.principal_id=e.principal_id AND c.region=e.region AND c.instance_id=e.instance_id AND c.branch_id=e.branch_id AND c.turn_id=e.turn_id AND c.run_id=e.run_id
  JOIN dreamecho_world.branches b ON b.tenant_id=e.tenant_id AND b.principal_id=e.principal_id AND b.region=e.region AND b.instance_id=e.instance_id AND b.branch_id=e.branch_id
  WHERE e.tenant_id=NEW.tenant_id AND e.principal_id=NEW.principal_id AND e.region=NEW.region AND e.instance_id=NEW.instance_id AND e.branch_id=NEW.branch_id AND a.action_kind='chose' AND o.decision_id=d
  AND c.world_revision_after=e.world_revision AND b.revision=e.world_revision
  AND e.xmin=pg_current_xact_id()::text::xid AND c.xmin=pg_current_xact_id()::text::xid
 )THEN RAISE EXCEPTION 'Bound choice consumes once only with this transaction actual chose event and commit receipt' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER private_choice_consumption_closed AFTER UPDATE ON dreamecho_world.runtime_decisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_private_choice_consumption();
CREATE CONSTRAINT TRIGGER private_choice_event_closed AFTER INSERT ON dreamecho_world.event_actions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_private_choice_consumption();

REVOKE ALL ON FUNCTION dreamecho_content.private_choice_array_valid(jsonb,integer,integer,text[]),dreamecho_content.private_choice_template_valid(jsonb),dreamecho_content.private_choice_source_requirements_valid(jsonb),dreamecho_world.private_choice_caps_valid(jsonb)FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.private_choice_array_valid(jsonb,integer,integer,text[]),dreamecho_content.private_choice_template_valid(jsonb),dreamecho_content.private_choice_source_requirements_valid(jsonb),dreamecho_world.private_choice_caps_valid(jsonb)TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_world.close_private_playtest_choice(),dreamecho_world.guard_private_choice_fact(),dreamecho_world.close_private_choice_consumption()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery,dreamecho_core;
RESET ROLE;
