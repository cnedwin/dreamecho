-- Preserve exact prior origin authority; no old migration is edited.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_asset.authoring_asset_use_state_before_portrait_v1(t text,p text,r text,i text,b text,binding text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE entry jsonb;out jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN NULL;END IF;
 entry=dreamecho_world.authoring_asset_entry_v2(t,p,r,i,b);IF entry IS NULL THEN RETURN NULL;END IF;
 SELECT jsonb_build_object('authorPrincipalId',s.principal_id,'grantId',x.grant_id,'binding',a.binding_json,'assetId',s.asset_id,'assetVersion',s.asset_version,'originHash',s.origin_hash,'objectVersionId',s.object_version_id,'contentHash',s.content_hash,'licenseId',s.license_id,'licenseVersion',s.license_version,'contentType',s.content_type,'mediaType',s.media_type,'totalBytes',s.byte_count,'chunkHashes',s.chunk_hashes,'epoch',s.governance_epoch,'validUntil',least(s.valid_until,s.reviewed_until,x.expires_at,g.expires_at,issuer.membership_valid_until,issuer.proof_expires_at,viewer.membership_valid_until,viewer.proof_expires_at))INTO out
 FROM dreamecho_asset.authoring_asset_states s JOIN dreamecho_asset.authoring_asset_bindings a USING(tenant_id,principal_id,region,asset_id,asset_version)JOIN dreamecho_asset.authoring_playtest_shares x USING(tenant_id,principal_id,region,binding_id)
 JOIN dreamecho_content.private_playtest_grants g ON(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id)
 JOIN dreamecho_identity.playtest_participant_witnesses issuer ON(issuer.tenant_id,issuer.principal_id,issuer.region)=(g.tenant_id,g.principal_id,g.region)JOIN dreamecho_identity.playtest_participant_witnesses viewer ON(viewer.tenant_id,viewer.principal_id,viewer.region)=(g.tenant_id,g.viewer_principal_id,g.region)
 WHERE(s.tenant_id,x.viewer_principal_id,s.region,x.binding_id,s.principal_id,x.grant_id,s.lifecycle,s.review_state)=(t,p,r,binding,entry->>'authorPrincipalId',entry->>'grantId','ACTIVE','approved')AND s.origin_hash=a.origin_hash AND a.target_json->>'kind'='world'AND x.expires_at>clock_timestamp()AND s.valid_until>clock_timestamp()AND s.reviewed_until>clock_timestamp()AND dreamecho_content.private_playtest_active(t,s.principal_id,r,x.grant_id,p)
 FOR SHARE OF s,x,g;
 RETURN out;
END $$;

-- True optional portrait DDL. The exact original 0060 origin function is cloned
-- immediately before this source by the assembler. No old migration is edited.


-- xmin may be a savepoint's subtransaction XID. Preserve the true top-level
-- capture identity explicitly; do not backfill/fabricate it for old sources.
ALTER TABLE dreamecho_memory.authoring_asset_use_origins ADD COLUMN portrait_capture_xid xid8;
ALTER TABLE dreamecho_memory.authoring_asset_use_origins ALTER COLUMN portrait_capture_xid SET DEFAULT pg_current_xact_id();
CREATE FUNCTION dreamecho_memory.guard_portrait_capture_xid_v1()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.portrait_capture_xid IS DISTINCT FROM pg_current_xact_id()THEN RAISE EXCEPTION 'Actual top-level material capture transaction required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER portrait_capture_xid_guard_v1 BEFORE INSERT ON dreamecho_memory.authoring_asset_use_origins FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_portrait_capture_xid_v1();

-- This policy is used only by the following metadata-only Content port. It
-- returns exact character IDs/revision references, never a private definition.
-- The Content helpers below run as migration_owner under FORCE RLS. Preserve
-- the actual viewer/login boundary when checking their current grant, both
-- participant witnesses and every revocation; Core's own policies do not apply
-- inside SECURITY DEFINER. None of these metadata policies extends raw Core ACLs.
CREATE POLICY portrait_viewer_grant_metadata_v1 ON dreamecho_content.private_playtest_grants FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,viewer_principal_id,region)AND core_login=session_user);
CREATE POLICY portrait_viewer_witness_metadata_v1 ON dreamecho_identity.playtest_participant_witnesses FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_identity.playtest_pair_assignments pair WHERE(pair.tenant_id,pair.region,pair.author_principal_id,pair.viewer_principal_id)=(playtest_participant_witnesses.tenant_id,playtest_participant_witnesses.region,playtest_participant_witnesses.author_principal_id,playtest_participant_witnesses.viewer_principal_id)AND pair.core_login=session_user AND dreamecho_operations.context_matches(pair.tenant_id,pair.viewer_principal_id,pair.region)));
CREATE POLICY portrait_viewer_revocation_metadata_v1 ON dreamecho_content.private_playtest_revocations FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.grant_id)=(private_playtest_revocations.tenant_id,private_playtest_revocations.principal_id,private_playtest_revocations.region,private_playtest_revocations.grant_id)AND g.core_login=session_user AND dreamecho_operations.context_matches(g.tenant_id,g.viewer_principal_id,g.region)));
CREATE POLICY portrait_granted_character_reference_v1 ON dreamecho_content.private_definition_bodies FOR SELECT TO dreamecho_migration_owner USING(EXISTS(
 SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.content_hash)=(private_definition_bodies.tenant_id,private_definition_bodies.principal_id,private_definition_bodies.region,private_definition_bodies.content_hash)AND dreamecho_operations.context_matches(g.tenant_id,g.viewer_principal_id,g.region)AND dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)));
CREATE FUNCTION dreamecho_content.portrait_character_references_v1(t text,a text,r text,gid text,v text,target jsonb)RETURNS text[] LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE grant_row dreamecho_content.private_playtest_grants%ROWTYPE;definition jsonb;result text[];
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,v,r),false)OR target->>'kind'IS DISTINCT FROM'character'THEN RETURN ARRAY[]::text[];END IF;
 SELECT *INTO grant_row FROM dreamecho_content.private_playtest_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(t,a,r,gid,v)AND dreamecho_content.private_playtest_active(t,a,r,gid,v);
 IF grant_row.grant_id IS NULL OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(grant_row.character_ancestors)c WHERE(c->>'CharacterAssetID',(c->>'Revision')::bigint,c->>'ContentHash')=(target->>'id',(target->>'revision')::bigint,target->>'contentHash'))THEN RETURN ARRAY[]::text[];END IF;
 SELECT x.definition_json::jsonb INTO definition FROM dreamecho_content.private_definition_bodies x WHERE(x.tenant_id,x.principal_id,x.region,x.content_hash,x.body_state)=(t,a,r,grant_row.content_hash,'ACTIVE');
 SELECT coalesce(array_agg(DISTINCT c->>'characterId'ORDER BY c->>'characterId'),ARRAY[]::text[])INTO result FROM jsonb_array_elements(coalesce(definition->'characterReferences','[]'::jsonb))c WHERE(c->>'characterAssetId',(c->>'revision')::bigint,c->>'contentHash')=(target->>'id',(target->>'revision')::bigint,target->>'contentHash')AND EXISTS(SELECT 1 FROM jsonb_array_elements(grant_row.projection_json::jsonb->'characters')visible WHERE visible->>'characterId'=c->>'characterId');
 RETURN result;
END $$;

-- Existing world background/sound origin semantics remain byte-exact in the
-- preserved function. Character images have a separate exact saved-reference
-- branch; they are never relabelled as backgrounds or granted model derivation.
CREATE OR REPLACE FUNCTION dreamecho_asset.authoring_asset_use_state_v2(t text,p text,r text,i text,b text,binding text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE original jsonb;entry jsonb;result jsonb;
BEGIN
 original=dreamecho_asset.authoring_asset_use_state_before_portrait_v1(t,p,r,i,b,binding);IF original IS NOT NULL THEN RETURN original;END IF;
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN NULL;END IF;
 entry=dreamecho_world.authoring_asset_entry_v2(t,p,r,i,b);IF entry IS NULL THEN RETURN NULL;END IF;
 SELECT jsonb_build_object('authorPrincipalId',s.principal_id,'grantId',x.grant_id,'binding',a.binding_json,'assetId',s.asset_id,'assetVersion',s.asset_version,'originHash',s.origin_hash,'objectVersionId',s.object_version_id,'contentHash',s.content_hash,'licenseId',s.license_id,'licenseVersion',s.license_version,'contentType',s.content_type,'mediaType',s.media_type,'totalBytes',s.byte_count,'chunkHashes',s.chunk_hashes,'epoch',s.governance_epoch,'validUntil',least(s.valid_until,s.reviewed_until,x.expires_at,g.expires_at,issuer.membership_valid_until,issuer.proof_expires_at,viewer.membership_valid_until,viewer.proof_expires_at))INTO result
 FROM dreamecho_asset.authoring_asset_states s JOIN dreamecho_asset.authoring_asset_bindings a USING(tenant_id,principal_id,region,asset_id,asset_version)JOIN dreamecho_asset.authoring_playtest_shares x USING(tenant_id,principal_id,region,binding_id)
 JOIN dreamecho_content.private_playtest_grants g ON(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id)
 JOIN dreamecho_identity.playtest_participant_witnesses issuer ON(issuer.tenant_id,issuer.principal_id,issuer.region)=(g.tenant_id,g.principal_id,g.region)JOIN dreamecho_identity.playtest_participant_witnesses viewer ON(viewer.tenant_id,viewer.principal_id,viewer.region)=(g.tenant_id,g.viewer_principal_id,g.region)
 WHERE(s.tenant_id,x.viewer_principal_id,s.region,x.binding_id,s.principal_id,x.grant_id,s.lifecycle,s.review_state)=(t,p,r,binding,entry->>'authorPrincipalId',entry->>'grantId','ACTIVE','approved')AND s.origin_hash=a.origin_hash AND a.target_json->>'kind'='character'AND a.binding_json->>'slot'='portrait'AND s.media_type='IMAGE'AND s.content_type IN('image/png','image/jpeg')AND s.byte_count BETWEEN 1 AND 4194304 AND cardinality(dreamecho_content.portrait_character_references_v1(t,s.principal_id,r,x.grant_id,p,a.target_json))BETWEEN 1 AND 32 AND x.expires_at>clock_timestamp()AND s.valid_until>clock_timestamp()AND s.reviewed_until>clock_timestamp()AND dreamecho_content.private_playtest_active(t,s.principal_id,r,x.grant_id,p)
 FOR SHARE OF s,x,g;
 RETURN result;
END $$;
CREATE INDEX portrait_share_grant_history_v1 ON dreamecho_asset.authoring_playtest_shares(tenant_id,principal_id,region,grant_id,created_at DESC,binding_id);
-- Viewer Core RLS intentionally hides expired shares. Count the complete
-- immutable original grant history through a bool-only metadata port instead;
-- otherwise expiry silently resets the hard scan budget.
CREATE POLICY portrait_viewer_share_history_v1 ON dreamecho_asset.authoring_playtest_shares FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(authoring_playtest_shares.tenant_id,authoring_playtest_shares.principal_id,authoring_playtest_shares.region,authoring_playtest_shares.grant_id,authoring_playtest_shares.viewer_principal_id)AND g.core_login=session_user AND dreamecho_operations.context_matches(g.tenant_id,g.viewer_principal_id,g.region)));
CREATE FUNCTION dreamecho_asset.portrait_share_history_within_budget_v1(t text,a text,r text,gid text,v text)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE history integer;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,v,r),false)OR NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(t,a,r,gid,v)AND g.core_login=session_user)THEN RETURN false;END IF;
 SELECT count(*)INTO history FROM(SELECT 1 FROM dreamecho_asset.authoring_playtest_shares x WHERE(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id)=(t,a,r,gid,v)LIMIT 129)bounded;
 RETURN history<=128;
END $$;
CREATE FUNCTION dreamecho_asset.portrait_selections_v1(t text,p text,r text,i text,b text,actors text[])RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE entry jsonb;actor text;binding text;state jsonb;result jsonb='[]';actor_count integer=0;outfit_count integer;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR cardinality(actors)NOT BETWEEN 1 AND 32 OR array_ndims(actors)IS DISTINCT FROM 1 OR EXISTS(SELECT 1 FROM unnest(actors)c WHERE c IS NULL OR c !~ '^de_character_[0-9a-hjkmnp-tv-z]{26}$')OR(SELECT count(DISTINCT c)FROM unnest(actors)c)<>cardinality(actors)THEN RETURN result;END IF;
 entry=dreamecho_world.authoring_asset_entry_v2(t,p,r,i,b);IF entry IS NULL THEN RETURN result;END IF;
 IF NOT dreamecho_asset.portrait_share_history_within_budget_v1(t,entry->>'authorPrincipalId',r,entry->>'grantId',p)THEN RAISE EXCEPTION 'Whole original portrait share history budget exceeded' USING ERRCODE='23514';END IF;
 FOREACH actor IN ARRAY actors LOOP
  EXIT WHEN actor_count>=4;outfit_count=0;
  FOR binding IN SELECT a.binding_id::text FROM dreamecho_asset.authoring_asset_bindings a JOIN dreamecho_asset.authoring_playtest_shares x USING(tenant_id,principal_id,region,binding_id)WHERE(a.tenant_id,x.viewer_principal_id,a.region,a.principal_id,x.grant_id,a.target_json->>'kind',a.binding_json->>'slot')=(t,p,r,entry->>'authorPrincipalId',entry->>'grantId','character','portrait')AND x.expires_at>clock_timestamp()AND actor=ANY(dreamecho_content.portrait_character_references_v1(t,a.principal_id,r,x.grant_id,p,a.target_json))ORDER BY x.created_at DESC,a.binding_id DESC LIMIT 2 LOOP
   state=dreamecho_asset.authoring_asset_use_state_v2(t,p,r,i,b,binding);IF state IS NULL THEN CONTINUE;END IF;outfit_count=outfit_count+1;
   result=result||jsonb_build_array(jsonb_build_object('characterId',actor,'bindingId',binding,'reference',jsonb_build_object('assetId',state->>'assetId','assetVersion',(state->>'assetVersion')::bigint,'objectVersionId',state->>'objectVersionId','contentHash',state->>'contentHash','licenseVersion',state->>'licenseVersion')));
  END LOOP;IF outfit_count>0 THEN actor_count=actor_count+1;END IF;
 END LOOP;RETURN result;
END $$;

CREATE TABLE dreamecho_asset.portrait_presentations_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,plan_id dreamecho_identity.opaque_id NOT NULL CHECK(plan_id~'^de_plan_'),presentation_version dreamecho_identity.digest NOT NULL,
 body_json jsonb NOT NULL CHECK(jsonb_typeof(body_json)='object'AND octet_length(body_json::text)BETWEEN 2 AND 2097152),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,run_id,plan_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_interaction.commit_receipts DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_asset.portrait_presentations_v1 ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_asset.portrait_presentations_v1 FORCE ROW LEVEL SECURITY;
CREATE POLICY portrait_scope_v1 ON dreamecho_asset.portrait_presentations_v1 TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_asset.portrait_presentations_v1 FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;GRANT SELECT,INSERT ON dreamecho_asset.portrait_presentations_v1 TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_asset.portrait_presentations_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE POLICY portrait_material_closure_v1 ON dreamecho_memory.authoring_asset_use_origins FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
-- Deferred closure reads only immutable same-transaction identity metadata.
-- Natural license expiry after admission cannot roll back independent text.
CREATE POLICY portrait_binding_closure_v1 ON dreamecho_asset.authoring_asset_bindings FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_memory.authoring_asset_use_origins u WHERE(u.tenant_id,u.author_principal_id,u.region,u.binding_id)=(authoring_asset_bindings.tenant_id,authoring_asset_bindings.principal_id,authoring_asset_bindings.region,authoring_asset_bindings.binding_id)AND dreamecho_operations.context_matches(u.tenant_id,u.principal_id,u.region)AND dreamecho_operations.object_matches(u.instance_id,u.branch_id)AND u.portrait_capture_xid=pg_current_xact_id()));
CREATE POLICY portrait_original_character_closure_v1 ON dreamecho_content.private_definition_bodies FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_grants g JOIN dreamecho_memory.authoring_asset_use_origins u ON(u.tenant_id,u.author_principal_id,u.region,u.grant_id,u.principal_id)=(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)WHERE(g.tenant_id,g.principal_id,g.region,g.content_hash)=(private_definition_bodies.tenant_id,private_definition_bodies.principal_id,private_definition_bodies.region,private_definition_bodies.content_hash)AND dreamecho_operations.context_matches(u.tenant_id,u.principal_id,u.region)AND dreamecho_operations.object_matches(u.instance_id,u.branch_id)AND u.portrait_capture_xid=pg_current_xact_id()));
CREATE FUNCTION dreamecho_content.portrait_original_character_binding_v1(t text,p text,r text,i text,b text,outfit text,actor text)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN false;END IF;
 RETURN EXISTS(SELECT 1 FROM dreamecho_memory.authoring_asset_use_origins u JOIN dreamecho_asset.authoring_asset_bindings a ON(a.tenant_id,a.principal_id,a.region,a.binding_id)=(u.tenant_id,u.author_principal_id,u.region,u.binding_id)JOIN dreamecho_content.private_playtest_grants g ON(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(u.tenant_id,u.author_principal_id,u.region,u.grant_id,u.principal_id)JOIN dreamecho_content.private_definition_bodies body ON(body.tenant_id,body.principal_id,body.region,body.content_hash)=(g.tenant_id,g.principal_id,g.region,g.content_hash)WHERE(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id,u.binding_id)=(t,p,r,i,b,outfit)AND u.portrait_capture_xid=pg_current_xact_id() AND a.target_json->>'kind'='character'AND a.binding_json->>'slot'='portrait'AND EXISTS(SELECT 1 FROM jsonb_array_elements(body.definition_json::jsonb->'characterReferences')c WHERE(c->>'characterId',c->>'characterAssetId',(c->>'revision')::bigint,c->>'contentHash')=(actor,a.target_json->>'id',(a.target_json->>'revision')::bigint,a.target_json->>'contentHash'))AND EXISTS(SELECT 1 FROM jsonb_array_elements(g.character_ancestors)c WHERE(c->>'CharacterAssetID',(c->>'Revision')::bigint,c->>'ContentHash')=(a.target_json->>'id',(a.target_json->>'revision')::bigint,a.target_json->>'contentHash')));
END $$;
CREATE FUNCTION dreamecho_asset.close_portrait_presentation_v1()RETURNS trigger LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE original jsonb;actor jsonb;outfit jsonb;ref jsonb;expected_hash text;actor_ids text[]=ARRAY[]::text[];outfit_ids text[];linked boolean;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)THEN RAISE EXCEPTION 'Original actual viewer scope required' USING ERRCODE='42501';END IF;
 SELECT bytes.body::jsonb INTO original FROM dreamecho_interaction.commit_receipts c JOIN dreamecho_memory.source_bodies bytes ON(bytes.tenant_id,bytes.principal_id,bytes.region,bytes.instance_id,bytes.branch_id,bytes.source_id)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.result_source_id)WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)AND c.xmin=pg_current_xact_id()::text::xid AND c.world_revision_after=(NEW.body_json->>'worldRevision')::bigint AND EXISTS(SELECT 1 FROM dreamecho_memory.sources source WHERE(source.tenant_id,source.principal_id,source.region,source.instance_id,source.branch_id,source.source_id,source.revision,source.source_kind)=(bytes.tenant_id,bytes.principal_id,bytes.region,bytes.instance_id,bytes.branch_id,bytes.source_id,bytes.source_revision,'delivery'));
 expected_hash='sha256:'||encode(sha256(convert_to(dreamecho_operations.routing_jcs_value(NEW.body_json-'presentationVersion'),'UTF8')),'hex');
 IF original IS NULL OR(NEW.body_json->>'schemaVersion',NEW.body_json->>'kind',NEW.body_json->>'runId',NEW.body_json->>'turnId',NEW.body_json->>'planId',NEW.body_json->>'presentationVersion')IS DISTINCT FROM('1','portrait_performance',NEW.run_id,NEW.turn_id,NEW.plan_id,NEW.presentation_version)OR NEW.presentation_version IS DISTINCT FROM expected_hash OR(original->>'planId',original->>'runId',original->>'turnId',original->>'worldRevision',original->>'contentVersion')IS DISTINCT FROM(NEW.plan_id,NEW.run_id,NEW.turn_id,NEW.body_json->>'worldRevision',NEW.body_json->>'contentVersion')OR NEW.body_json->'audience'IS DISTINCT FROM original->'audience'OR NEW.body_json->'sourceManifest'IS DISTINCT FROM original->'sourceManifest'OR original#>>'{audience,kind}'IS DISTINCT FROM'public_scene'OR NEW.body_json-ARRAY['schemaVersion','kind','runId','turnId','planId','worldRevision','contentVersion','audience','sourceManifest','actors','presentationVersion']<>'{}'::jsonb OR coalesce(jsonb_array_length(NEW.body_json->'actors'),0)NOT BETWEEN 1 AND 4 THEN RAISE EXCEPTION 'Same-transaction original committed plan and exact portrait identity required' USING ERRCODE='23514';END IF;
 FOR actor IN SELECT value FROM jsonb_array_elements(NEW.body_json->'actors')LOOP
  IF actor-ARRAY['characterId','outfits']<>'{}'::jsonb OR actor->>'characterId'=ANY(actor_ids)OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(original#>'{audience,participantCharacterIds}')x WHERE x=actor->>'characterId')OR coalesce(jsonb_array_length(actor->'outfits'),0)NOT BETWEEN 1 AND 2 THEN RAISE EXCEPTION 'Only this original plan actor and whole outfit sets permitted' USING ERRCODE='23514';END IF;actor_ids=array_append(actor_ids,actor->>'characterId');outfit_ids=ARRAY[]::text[];
  FOR outfit IN SELECT value FROM jsonb_array_elements(actor->'outfits')LOOP
   IF outfit-ARRAY['outfitId','resources']<>'{}'::jsonb OR outfit->>'outfitId'=ANY(outfit_ids)OR jsonb_array_length(outfit->'resources')IS DISTINCT FROM 1 THEN RAISE EXCEPTION 'Whole single-image outfit required' USING ERRCODE='23514';END IF;outfit_ids=array_append(outfit_ids,outfit->>'outfitId');ref=outfit#>'{resources,0}';
   SELECT EXISTS(SELECT 1 FROM dreamecho_memory.authoring_asset_use_origins u JOIN dreamecho_memory.manifests m ON(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.manifest_id)=(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id,u.manifest_id)WHERE(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id,u.turn_id,u.run_id,u.binding_id,u.asset_id,u.asset_version,u.object_version_id,u.content_hash,u.license_version)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,outfit->>'outfitId',ref->>'assetId',(ref->>'assetVersion')::bigint,ref->>'objectVersionId',ref->>'contentHash',ref->>'licenseVersion')AND m.sealed AND m.actual_manifest=ref->'sourceManifest')INTO linked;
   IF NOT linked OR ref-ARRAY['assetId','assetVersion','objectVersionId','contentHash','governanceRevision','licenseVersion','audience','sourceManifest']<>'{}'::jsonb OR ref->'governanceRevision'IS DISTINCT FROM ref#>'{sourceManifest,governanceRevision}'OR ref->'audience'IS DISTINCT FROM original->'audience'OR NOT dreamecho_content.portrait_original_character_binding_v1(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,outfit->>'outfitId',actor->>'characterId')THEN RAISE EXCEPTION 'Exact same-run governed character image source and complete resource manifest required' USING ERRCODE='23514';END IF;
  END LOOP;
 END LOOP;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER portrait_committed_closure_v1 AFTER INSERT ON dreamecho_asset.portrait_presentations_v1 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.close_portrait_presentation_v1();

REVOKE ALL ON FUNCTION dreamecho_memory.guard_portrait_capture_xid_v1(),dreamecho_content.portrait_character_references_v1(text,text,text,text,text,jsonb),dreamecho_content.portrait_original_character_binding_v1(text,text,text,text,text,text,text),dreamecho_asset.authoring_asset_use_state_before_portrait_v1(text,text,text,text,text,text),dreamecho_asset.authoring_asset_use_state_v2(text,text,text,text,text,text),dreamecho_asset.portrait_selections_v1(text,text,text,text,text,text[]),dreamecho_asset.portrait_share_history_within_budget_v1(text,text,text,text,text),dreamecho_asset.close_portrait_presentation_v1()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.guard_portrait_capture_xid_v1(),dreamecho_content.portrait_character_references_v1(text,text,text,text,text,jsonb),dreamecho_content.portrait_original_character_binding_v1(text,text,text,text,text,text,text),dreamecho_asset.authoring_asset_use_state_before_portrait_v1(text,text,text,text,text,text),dreamecho_asset.authoring_asset_use_state_v2(text,text,text,text,text,text),dreamecho_asset.portrait_selections_v1(text,text,text,text,text,text[]),dreamecho_asset.portrait_share_history_within_budget_v1(text,text,text,text,text),dreamecho_asset.close_portrait_presentation_v1()TO dreamecho_core;
RESET ROLE;
