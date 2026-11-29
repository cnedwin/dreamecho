-- Independent PLAYER chat_tts. Same original funds/quota/physical root.
-- No Runtime database grant, new login, wallet or supplier-cost ledger.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_operations.player_media_execution_authorizations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 authorization_id dreamecho_identity.opaque_id NOT NULL CHECK(authorization_id~'^de_executionauth_[0-9a-hjkmnp-tv-z]{26}$'),revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 configuration_hash dreamecho_identity.digest NOT NULL,physical_binding_hash dreamecho_identity.digest NOT NULL,
 deployment_id dreamecho_identity.opaque_id NOT NULL,deployment_revision dreamecho_identity.safe_counter NOT NULL,
 is_current boolean NOT NULL,active boolean NOT NULL,execution_login name NOT NULL,worker_id dreamecho_identity.opaque_id NOT NULL,writer_id dreamecho_identity.opaque_id NOT NULL,authority_identity_hash dreamecho_identity.digest NOT NULL,
 logical_model_key text NOT NULL CHECK(logical_model_key~'^[a-z][a-z0-9_]{0,63}$'),provider_identity text NOT NULL CHECK(provider_identity~'^http-speech:[0-9a-f]{64}$'),provider_profile_key text NOT NULL,provider_model_key text NOT NULL,
 supplier_currency text NOT NULL CHECK(supplier_currency~'^[A-Z]{3,8}$'),supplier_upper_bound_minor dreamecho_identity.safe_counter NOT NULL CHECK(supplier_upper_bound_minor>0),
 max_input_bytes integer NOT NULL CHECK(max_input_bytes BETWEEN 1 AND 65536),max_duration_ms integer NOT NULL CHECK(max_duration_ms BETWEEN 1 AND 120000),mime_type text NOT NULL CHECK(mime_type IN('audio/wav','audio/mpeg')),
 output_rights_evidence_hash dreamecho_identity.digest NOT NULL,authorization_json text NOT NULL CHECK(octet_length(authorization_json)BETWEEN 2 AND 32768),
 valid_until timestamptz NOT NULL,registered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,region,authorization_id,revision),
 FOREIGN KEY(tenant_id,region,physical_binding_hash)REFERENCES dreamecho_operations.provider_physical_roots,
 FOREIGN KEY(tenant_id,region,deployment_id,deployment_revision)REFERENCES dreamecho_operations.performance_provider_deployments
);
CREATE UNIQUE INDEX player_media_authorization_current ON dreamecho_operations.player_media_execution_authorizations(tenant_id,region,logical_model_key,worker_id)WHERE is_current;

CREATE TABLE dreamecho_operations.player_media_voice_grants(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 voice_grant_id dreamecho_identity.opaque_id NOT NULL CHECK(voice_grant_id~'^de_voicegrant_[0-9a-hjkmnp-tv-z]{26}$'),
 licensor_principal_id dreamecho_identity.opaque_id NOT NULL,content_grant_id dreamecho_identity.opaque_id NOT NULL,character_id dreamecho_identity.opaque_id NOT NULL,
 source_asset_id dreamecho_identity.opaque_id NOT NULL,source_asset_version dreamecho_identity.safe_counter NOT NULL,source_asset_hash dreamecho_identity.digest NOT NULL,
 provider_voice_key text NOT NULL CHECK(provider_voice_key~'^[A-Za-z0-9_.:-]{1,128}$'),provider_profile_key text NOT NULL CHECK(provider_profile_key~'^[a-z][a-z0-9_]{0,63}$'),
 license_id dreamecho_identity.opaque_id NOT NULL,license_version dreamecho_identity.digest NOT NULL,provenance_hash dreamecho_identity.digest NOT NULL,
 reviewer_principal_id dreamecho_identity.opaque_id NOT NULL,reviewer_session_epoch dreamecho_identity.safe_counter NOT NULL,reviewer_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(reviewer_authorization_version>0),
 review_evidence_hash dreamecho_identity.digest NOT NULL,grant_json text NOT NULL CHECK(octet_length(grant_json)BETWEEN 2 AND 16384),valid_until timestamptz NOT NULL,revoked_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,licensor_principal_id,region,license_id,license_version)REFERENCES dreamecho_asset.media_license_states,
 FOREIGN KEY(tenant_id,licensor_principal_id,region,source_asset_id,source_asset_version)REFERENCES dreamecho_asset.media_versions,
 FOREIGN KEY(tenant_id,licensor_principal_id,region,content_grant_id)REFERENCES dreamecho_content.private_playtest_grants,
 CHECK(licensor_principal_id=reviewer_principal_id),CHECK(provenance_hash=dreamecho_commerce.performance_account_raw_hash(grant_json))
);

CREATE TABLE dreamecho_operations.player_media_execution_jobs(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,task_id dreamecho_identity.opaque_id NOT NULL CHECK(task_id~'^de_job_[0-9a-hjkmnp-tv-z]{26}$'),idempotency_key text NOT NULL CHECK(idempotency_key~'^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 admission_hash dreamecho_identity.digest NOT NULL,source_run_id dreamecho_identity.opaque_id NOT NULL,source_plan_id dreamecho_identity.opaque_id NOT NULL,dialogue_cue_id dreamecho_identity.opaque_id NOT NULL,delivery_hash dreamecho_identity.digest NOT NULL,speaker_character_id dreamecho_identity.opaque_id NOT NULL,text_hash dreamecho_identity.digest NOT NULL,
 voice_grant_id dreamecho_identity.opaque_id NOT NULL,voice_provenance_hash dreamecho_identity.digest NOT NULL,authorization_id dreamecho_identity.opaque_id NOT NULL,authorization_revision dreamecho_identity.safe_counter NOT NULL,
 worker_id dreamecho_identity.opaque_id NOT NULL,assigned_service_login name NOT NULL,
 task_json text NOT NULL CHECK(octet_length(task_json)BETWEEN 2 AND 1048576),task_hash dreamecho_identity.digest NOT NULL,
 state text NOT NULL CHECK(state IN('PENDING','LEASED','RECONCILING','COMMITTED','ABORTED')),recovery_only boolean NOT NULL DEFAULT false,task_version dreamecho_identity.safe_counter NOT NULL CHECK(task_version>0),claim_id dreamecho_identity.opaque_id,lease_epoch dreamecho_identity.safe_counter NOT NULL,lease_until timestamptz,deadline_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(tenant_id,principal_id,region,task_id),UNIQUE(tenant_id,principal_id,region,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_commerce.performance_admissions,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)REFERENCES dreamecho_operations.player_media_voice_grants,
 FOREIGN KEY(tenant_id,region,authorization_id,authorization_revision)REFERENCES dreamecho_operations.player_media_execution_authorizations
);
CREATE TABLE dreamecho_operations.player_media_dispatches(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 attempt_id dreamecho_identity.opaque_id NOT NULL,dispatch_id dreamecho_identity.opaque_id NOT NULL,provider_call_id dreamecho_identity.opaque_id NOT NULL,provider_idempotency_key text NOT NULL,
 physical_binding_hash dreamecho_identity.digest NOT NULL,configuration_hash dreamecho_identity.digest NOT NULL,request_hash dreamecho_identity.digest NOT NULL,
 authorization_json text NOT NULL CHECK(octet_length(authorization_json)BETWEEN 2 AND 16384),consumed_at timestamptz NOT NULL DEFAULT clock_timestamp(),expires_at timestamptz NOT NULL,resolved_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(dispatch_id),UNIQUE(provider_call_id),UNIQUE(provider_idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.player_media_execution_jobs,
 FOREIGN KEY(tenant_id,region,physical_binding_hash)REFERENCES dreamecho_operations.provider_physical_roots
);
CREATE TABLE dreamecho_operations.player_media_observations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,provider_call_id dreamecho_identity.opaque_id NOT NULL,request_hash dreamecho_identity.digest NOT NULL,
 state text NOT NULL CHECK(state IN('complete','unknown','not_sent')),observation_json text NOT NULL CHECK(octet_length(observation_json)BETWEEN 2 AND 16384),observation_hash dreamecho_identity.digest NOT NULL,observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.player_media_dispatches,
 CHECK(observation_hash=dreamecho_commerce.performance_account_raw_hash(observation_json))
);
CREATE TABLE dreamecho_operations.player_media_asset_origins(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,voice_grant_id dreamecho_identity.opaque_id NOT NULL,provenance_hash dreamecho_identity.digest NOT NULL,license_id dreamecho_identity.opaque_id NOT NULL,license_version dreamecho_identity.digest NOT NULL,
 origin_json text NOT NULL CHECK(octet_length(origin_json)BETWEEN 2 AND 524288),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(tenant_id,principal_id,region,asset_id,asset_version),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.player_media_dispatches,
 FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version)REFERENCES dreamecho_asset.media_versions,
 FOREIGN KEY(tenant_id,principal_id,region,license_id,license_version)REFERENCES dreamecho_asset.media_license_states
);
CREATE TABLE dreamecho_operations.player_media_sidecars(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 version dreamecho_identity.safe_counter NOT NULL CHECK(version=1),body_json text NOT NULL CHECK(octet_length(body_json)BETWEEN 2 AND 524288),body_hash dreamecho_identity.digest NOT NULL,terminal_hash dreamecho_identity.digest NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id,version),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.player_media_asset_origins,
 FOREIGN KEY(tenant_id,principal_id,region,operation_id,terminal_hash)REFERENCES dreamecho_commerce.performance_terminal_receipts(tenant_id,principal_id,region,operation_id,content_hash),
 CHECK(body_hash=dreamecho_commerce.performance_account_raw_hash(body_json))
);

DO $media_rls$DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['player_media_voice_grants','player_media_execution_jobs','player_media_dispatches','player_media_observations','player_media_asset_origins','player_media_sidecars']LOOP
 EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY player_media_owner ON dreamecho_operations.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 EXECUTE format('GRANT SELECT ON dreamecho_operations.%I TO dreamecho_core',n);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['player_media_execution_jobs','player_media_dispatches','player_media_observations','player_media_asset_origins','player_media_sidecars']LOOP EXECUTE format('GRANT INSERT,UPDATE ON dreamecho_operations.%I TO dreamecho_core',n);END LOOP;
END $media_rls$;
ALTER TABLE dreamecho_operations.player_media_execution_authorizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.player_media_execution_authorizations FORCE ROW LEVEL SECURITY;
CREATE POLICY player_media_registry_reader ON dreamecho_operations.player_media_execution_authorizations FOR SELECT TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text);
CREATE POLICY player_media_registry_provisioner ON dreamecho_operations.player_media_execution_authorizations TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin())WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
GRANT SELECT ON dreamecho_operations.player_media_execution_authorizations TO dreamecho_core;
-- SELECT FOR SHARE on a voice grant is a lock only, never a grant mutation.
GRANT UPDATE ON dreamecho_operations.player_media_voice_grants TO dreamecho_core;
CREATE POLICY player_media_voice_lock ON dreamecho_operations.player_media_voice_grants FOR UPDATE TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);

CREATE FUNCTION dreamecho_commerce.require_player_media_actor(t text,p text,r text,i text,b text,e bigint,v bigint,u text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR i IS NULL OR b IS NULL OR e<0 OR v<1 OR dreamecho_commerce.performance_quote_actor_allowed(t,p,r,'PLAYER',e,v)IS NOT TRUE OR u IS NULL OR dreamecho_commerce.performance_account_timestamp_ns(u)<=extract(epoch FROM clock_timestamp())*1000000000 THEN RAISE EXCEPTION 'Actual current PLAYER, World scope and subject expiry required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_operations.lock_player_media_generation(t text,p text,r text,i text,b text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RAISE EXCEPTION 'Real World generation scope required' USING ERRCODE='42501';END IF;
 PERFORM 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND read_ready AND generation_ready FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Current actual Memory generation gate required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_memory.lock_lineage_scope(t,p,r,i,b);
END $$;

CREATE FUNCTION dreamecho_operations.player_media_source_current(t text,p text,r text,i text,b text,ref jsonb)RETURNS boolean LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE src dreamecho_memory.sources%ROWTYPE;permission bigint;correction bigint;suppression bigint;purpose bigint;ids text[];expiry timestamptz;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR ref->>'sourceId'IS NULL THEN RETURN false;END IF;
 SELECT * INTO src FROM dreamecho_memory.sources WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=ref->>'sourceId' FOR SHARE;
 IF NOT FOUND OR src.revision IS DISTINCT FROM(ref->>'sourceRevision')::bigint OR src.content_hash IS DISTINCT FROM ref->>'contentHash'OR src.lifecycle<>'ACTIVE'OR dreamecho_memory.source_readable(t,p,r,i,b,src.source_id)IS NOT TRUE THEN RETURN false;END IF;
 SELECT l.expires_at INTO expiry FROM dreamecho_memory.player_memory_sources_view_lease(t,p,r,i,b,ARRAY[src.source_id::text])l;IF expiry IS NULL OR expiry<=clock_timestamp()THEN RETURN false;END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT src.source_id::text UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.instance_id=i AND d.branch_id=b)SELECT array_agg(id)INTO ids FROM ancestors;
 SELECT coalesce(max(sequence)FILTER(WHERE change_kind='PERMISSION'),0)+(SELECT count(*)FROM dreamecho_memory.source_grants WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=ANY(ids)AND valid_until<=statement_timestamp())+(SELECT count(*)FROM dreamecho_memory.disclosure_grants WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=ANY(ids)AND valid_until<=statement_timestamp()),greatest(coalesce(max(sequence)FILTER(WHERE change_kind='CORRECTION'),0),src.revision)INTO permission,correction FROM dreamecho_memory.source_changes WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND source_id=ANY(ids);
 SELECT coalesce(max(x.suppression_epoch),0)INTO suppression FROM dreamecho_memory.profile_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.active AND(x.source_id=src.source_id OR x.facet='*'OR EXISTS(SELECT 1 FROM dreamecho_memory.records m WHERE m.tenant_id=x.tenant_id AND m.principal_id=x.principal_id AND m.region=x.region AND m.instance_id=x.instance_id AND m.branch_id=x.branch_id AND m.source_id=src.source_id AND m.projection->'body'->'fact'->>'facet'=x.facet AND m.projection->'body'->'fact'->>'purpose'=x.purpose));
 -- Ordinary World Memory uses the existing source-local purpose component0;
 -- account_governance is a different authority and is never borrowed here.
 SELECT 0 INTO purpose FROM dreamecho_memory.governance_controls WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND read_ready FOR SHARE;
 RETURN ref->'governanceRevision'=jsonb_build_object('scopeRevision',src.revision,'sourceEpoch',correction,'deletionEpoch',src.deletion_epoch,'suppressionEpoch',suppression,'purposeControlRevision',purpose,'permissionRevision',permission);
END $$;
CREATE FUNCTION dreamecho_content.player_media_world_delivery_current(t text,p text,r text,w jsonb)RETURNS boolean LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE i text:=w->>'instanceId';b text:=w->>'branchId';plan jsonb;item text;n integer;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR dreamecho_operations.player_media_source_current(t,p,r,i,b,w->'source')IS NOT TRUE THEN RETURN false;END IF;
 SELECT sb.body::jsonb INTO plan FROM dreamecho_operations.terminal_artifacts a JOIN dreamecho_memory.source_bodies sb ON(sb.tenant_id,sb.principal_id,sb.region,sb.instance_id,sb.branch_id,sb.source_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.result_source_id)WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.instance_id=i AND a.branch_id=b AND a.run_id=w->>'sourceRunId'AND a.turn_id=w->>'turnId'AND a.kind='COMMITTED'AND a.plan_id=w->>'planId'AND a.result_source_id=w->'source'->>'sourceId'AND sb.source_revision=(w->'source'->>'sourceRevision')::bigint;
 IF plan IS NULL OR plan->>'planId'IS DISTINCT FROM w->>'planId'OR plan->>'runId'IS DISTINCT FROM w->>'sourceRunId'OR plan->>'turnId'IS DISTINCT FROM w->>'turnId'OR plan->'sourceManifest'IS DISTINCT FROM w->'sourceManifest'OR w->>'deliveryHash'IS DISTINCT FROM w->'source'->>'contentHash'THEN RETURN false;END IF;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(plan->'sourceManifest'->'sources')x WHERE dreamecho_operations.player_media_source_current(t,p,r,i,b,x)IS NOT TRUE)THEN RETURN false;END IF;
 SELECT count(*),min(x->>'approvedText')INTO n,item FROM jsonb_array_elements(plan->'orderedCues')x WHERE x->>'type'='dialogue'AND x->>'cueId'=w->>'approvedCueId'AND x->>'speakerCharacterId'=w->>'speakerCharacterId';
 RETURN n=1 AND w->>'textHash'=dreamecho_commerce.performance_account_raw_hash(item);
END $$;

CREATE FUNCTION dreamecho_operations.player_media_voice_current(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)AND EXISTS(
 SELECT 1 FROM dreamecho_operations.player_media_voice_grants v JOIN dreamecho_asset.media_versions a ON(a.tenant_id,a.principal_id,a.region,a.asset_id,a.asset_version)=(v.tenant_id,v.licensor_principal_id,v.region,v.source_asset_id,v.source_asset_version)
 JOIN dreamecho_asset.media_license_states l ON(l.tenant_id,l.principal_id,l.region,l.license_id,l.license_version)=(v.tenant_id,v.licensor_principal_id,v.region,v.license_id,v.license_version)
 WHERE v.tenant_id=t AND v.principal_id=p AND v.region=r AND v.instance_id=i AND v.branch_id=b AND v.voice_grant_id=id AND v.revoked_at IS NULL AND v.valid_until>clock_timestamp()AND a.lifecycle='ACTIVE'AND a.content_hash=v.source_asset_hash AND a.license_id=v.license_id AND a.license_version=v.license_version AND l.revoked_at IS NULL AND l.valid_until>clock_timestamp()AND dreamecho_asset.media_share_current(t,v.licensor_principal_id,r,v.content_grant_id,p));
$$;

-- Registration is under the real OPERATOR/licensor owner context. The narrow
-- publisher writes beneficiary metadata only after exact license/share checks.
CREATE POLICY player_media_voice_publisher ON dreamecho_operations.player_media_voice_grants TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));
CREATE POLICY player_media_voice_entry_metadata ON dreamecho_world.instance_entry_bindings FOR SELECT TO dreamecho_migration_owner USING(entry_kind='private_playtest'AND dreamecho_operations.context_matches(tenant_id,grant_author_principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=instance_entry_bindings.tenant_id AND g.principal_id=instance_entry_bindings.grant_author_principal_id AND g.region=instance_entry_bindings.region AND g.grant_id=instance_entry_bindings.grant_id AND g.viewer_principal_id=instance_entry_bindings.principal_id));
CREATE POLICY player_media_voice_license_metadata ON dreamecho_asset.media_licenses FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY player_media_voice_source_metadata ON dreamecho_asset.media_versions FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY player_media_voice_share_metadata ON dreamecho_asset.media_playtest_shares FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY player_media_voice_grant_metadata ON dreamecho_content.private_playtest_grants FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY player_media_voice_reviewer_session ON dreamecho_identity.session_controls FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY player_media_voice_reviewer_membership ON dreamecho_identity.memberships FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY player_media_voice_license_lock ON dreamecho_asset.media_licenses FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
CREATE POLICY player_media_voice_source_lock ON dreamecho_asset.media_versions FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
CREATE POLICY player_media_voice_grant_lock ON dreamecho_content.private_playtest_grants FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
CREATE FUNCTION dreamecho_operations.register_player_media_voice(raw jsonb)RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE t text:=raw->>'tenantId';reviewer text:=raw->>'reviewerPrincipalId';r text:=raw->>'region';g dreamecho_content.private_playtest_grants%ROWTYPE;a dreamecho_asset.media_versions%ROWTYPE;l dreamecho_asset.media_licenses%ROWTYPE;until timestamptz;proof jsonb;proof_text text;
BEGIN
 IF dreamecho_operations.context_matches(t,reviewer,r)IS NOT TRUE OR EXISTS(SELECT 1 FROM jsonb_object_keys(raw)k WHERE k<>ALL(ARRAY['tenantId','reviewerPrincipalId','region','sessionEpoch','authorizationVersion','subjectExpiresAt','instanceId','branchId','voiceGrantId','contentGrantId','characterId','sourceAssetId','sourceAssetVersion','providerVoiceKey','providerProfileKey','reviewEvidenceHash','validUntil']))OR NOT EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE c.tenant_id=t AND c.principal_id=reviewer AND c.region=r AND c.active AND c.session_epoch=(raw->>'sessionEpoch')::bigint AND c.authorization_version=(raw->>'authorizationVersion')::bigint AND m.role_name='OPERATOR'AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp())OR(raw->>'subjectExpiresAt')::timestamptz<=clock_timestamp()THEN RAISE EXCEPTION 'Actual current OPERATOR reviewer required' USING ERRCODE='42501';END IF;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=t AND principal_id=reviewer AND region=r AND grant_id=raw->>'contentGrantId'FOR SHARE;
 SELECT * INTO a FROM dreamecho_asset.media_versions WHERE tenant_id=t AND principal_id=reviewer AND region=r AND asset_id=raw->>'sourceAssetId'AND asset_version=(raw->>'sourceAssetVersion')::bigint FOR SHARE;
 SELECT * INTO l FROM dreamecho_asset.media_licenses WHERE tenant_id=t AND principal_id=reviewer AND region=r AND license_id=a.license_id AND license_version=a.license_version FOR SHARE;
 IF g.grant_id IS NULL OR g.expires_at<=clock_timestamp()OR a.lifecycle IS DISTINCT FROM'ACTIVE'OR a.media_type IS DISTINCT FROM'AUDIO'OR l.revoked_at IS NOT NULL OR l.valid_until<=clock_timestamp()OR NOT('derive_tts'=ANY(l.purposes))OR NOT EXISTS(SELECT 1 FROM dreamecho_asset.media_playtest_shares s WHERE s.tenant_id=t AND s.principal_id=reviewer AND s.region=r AND s.grant_id=g.grant_id AND s.viewer_principal_id=g.viewer_principal_id AND s.asset_id=a.asset_id AND s.asset_version=a.asset_version AND s.expires_at>clock_timestamp())OR NOT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings e WHERE e.tenant_id=t AND e.principal_id=g.viewer_principal_id AND e.region=r AND e.instance_id=raw->>'instanceId'AND e.branch_id=raw->>'branchId'AND e.entry_kind='private_playtest'AND e.grant_author_principal_id=reviewer AND e.grant_id=g.grant_id)THEN RAISE EXCEPTION 'Real licensed shared voice sample and beneficiary entry required' USING ERRCODE='42501';END IF;
 until:=least((raw->>'validUntil')::timestamptz,g.expires_at,l.valid_until,a.source_valid_until);IF until<=clock_timestamp()THEN RAISE EXCEPTION 'Current voice rights expired' USING ERRCODE='42501';END IF;
 proof:=jsonb_build_object('kind','dreamecho.voice_grant.review.v1','voiceGrantId',raw->>'voiceGrantId','viewerPrincipalId',g.viewer_principal_id,'licensorPrincipalId',reviewer,'contentGrantId',g.grant_id,'characterId',raw->>'characterId','sourceAssetId',a.asset_id,'sourceAssetVersion',a.asset_version,'sourceAssetHash',a.content_hash,'licenseId',l.license_id,'licenseVersion',l.license_version,'providerVoiceKey',raw->>'providerVoiceKey','providerProfileKey',raw->>'providerProfileKey','reviewerPrincipalId',reviewer,'reviewEvidenceHash',raw->>'reviewEvidenceHash','validUntil',until);proof_text:=dreamecho_operations.routing_jcs_value(proof);
 INSERT INTO dreamecho_operations.player_media_voice_grants(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id,licensor_principal_id,content_grant_id,character_id,source_asset_id,source_asset_version,source_asset_hash,provider_voice_key,provider_profile_key,license_id,license_version,provenance_hash,reviewer_principal_id,reviewer_session_epoch,reviewer_authorization_version,review_evidence_hash,grant_json,valid_until)VALUES(t,g.viewer_principal_id,r,raw->>'instanceId',raw->>'branchId',raw->>'voiceGrantId',reviewer,g.grant_id,raw->>'characterId',a.asset_id,a.asset_version,a.content_hash,raw->>'providerVoiceKey',raw->>'providerProfileKey',l.license_id,l.license_version,dreamecho_commerce.performance_account_raw_hash(proof_text),reviewer,(raw->>'sessionEpoch')::bigint,(raw->>'authorizationVersion')::bigint,raw->>'reviewEvidenceHash',proof_text,until);
END $$;

CREATE FUNCTION dreamecho_operations.guard_player_media_registry()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.performance_provider_deployments%ROWTYPE;j jsonb:=NEW.authorization_json::jsonb;
BEGIN
 IF NOT dreamecho_operations.routing_infrastructure_admin()OR TG_OP='DELETE'THEN RAISE EXCEPTION 'Explicit audited private infrastructure registration only' USING ERRCODE='42501';END IF;
 SELECT * INTO d FROM dreamecho_operations.performance_provider_deployments WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND deployment_id=NEW.deployment_id AND revision=NEW.deployment_revision FOR SHARE;
 IF d.deployment_id IS NULL OR d.deployment_kind<>'provider'OR NOT('chat_tts'=ANY(d.capabilities))OR d.configuration_hash<>NEW.configuration_hash OR d.physical_binding_hash<>NEW.physical_binding_hash OR d.execution_login<>NEW.execution_login OR d.registry_json::jsonb->>'runtimeProtocolKey'<>'speech_json_v1'OR d.registry_json::jsonb->>'providerProfileKey'<>NEW.provider_profile_key OR d.registry_json::jsonb->>'providerModelKey'<>NEW.provider_model_key OR d.registry_json::jsonb->>'workerId'<>NEW.worker_id OR d.registry_json::jsonb->>'writerId'<>NEW.writer_id OR d.registry_json::jsonb->>'authorityIdentityHash'<>NEW.authority_identity_hash OR j->>'outputRightsEvidenceHash'IS DISTINCT FROM NEW.output_rights_evidence_hash OR j->>'authorizationId'IS DISTINCT FROM NEW.authorization_id OR j->>'providerIdentity'IS DISTINCT FROM NEW.provider_identity THEN RAISE EXCEPTION 'Exact real TTS deployment, output rights and execution identity required' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE'AND(to_jsonb(NEW)-ARRAY['is_current','active'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['is_current','active'])THEN RAISE EXCEPTION 'Authorization history immutable' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_media_registry_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.player_media_execution_authorizations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_registry();

-- Precise replacements of existing closed functions follow. Their original
-- financial reducers, quote/account locks, receipts and erasure proofs remain.

CREATE OR REPLACE FUNCTION dreamecho_commerce.lock_performance_admission_source(t text,p text,r text,e bigint,v bigint,u text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF nullif(current_setting('dreamecho.instance_id',true),'') IS NOT NULL THEN
  PERFORM dreamecho_commerce.require_player_media_actor(t,p,r,nullif(current_setting('dreamecho.instance_id',true),''),nullif(current_setting('dreamecho.branch_id',true),''),e,v,u);
  PERFORM dreamecho_commerce.lock_performance_quote_identity(t,p,r,'PLAYER',e,v);
 ELSE PERFORM dreamecho_commerce.require_performance_operation_actor(t,p,r,e,v,u);PERFORM dreamecho_commerce.lock_performance_quote_identity(t,p,r,'AUTHOR',e,v);END IF;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.performance.policy.catalog.v1',t,r)::text,0));
 PERFORM 1 FROM dreamecho_operations.performance_policy_heads WHERE tenant_id=t AND region=r FOR SHARE;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended('dreamecho.performance.account.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 PERFORM 1 FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=t AND principal_id=p AND region=r FOR SHARE;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_commerce.require_performance_operation_worker(t text,p text,r text,w jsonb,lock_control boolean DEFAULT false)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;a dreamecho_operations.authority_continuity%ROWTYPE;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r) IS NOT TRUE
 OR jsonb_typeof(w) IS DISTINCT FROM 'object' OR w->>'serviceLogin' IS DISTINCT FROM session_user::text THEN
  RAISE EXCEPTION 'Actual operation worker service context required' USING ERRCODE='42501';
 END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad WHERE ad.tenant_id=t AND ad.principal_id=p AND ad.region=r AND ad.operation_id=w->>'operationId' AND ad.operation_type='player_media_operation.create')THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad WHERE ad.tenant_id=t AND ad.principal_id=p AND ad.region=r AND ad.operation_id=w->>'operationId'AND ad.private_json::jsonb->'actor'->>'instanceId'=nullif(current_setting('dreamecho.instance_id',true),'')AND ad.private_json::jsonb->'actor'->>'branchId'=nullif(current_setting('dreamecho.branch_id',true),''))THEN RAISE EXCEPTION 'Exact admitted PLAYER World scope required' USING ERRCODE='42501';END IF;
 ELSIF nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL THEN RAISE EXCEPTION 'Account operation scope differs' USING ERRCODE='42501';END IF;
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

CREATE OR REPLACE FUNCTION dreamecho_commerce.require_performance_worker_read(t text,p text,r text,a jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR a->>'tenantId'IS DISTINCT FROM t OR a->>'principalId'IS DISTINCT FROM p OR a->>'region'IS DISTINCT FROM r OR a->>'assignedServiceLogin'IS DISTINCT FROM session_user::text THEN RAISE EXCEPTION 'Actual worker read owner and service required' USING ERRCODE='42501';END IF;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=a->>'operationId';
 IF NOT FOUND OR c.assigned_service_login::text IS DISTINCT FROM session_user::text OR c.worker_id IS DISTINCT FROM a->>'workerId'OR c.assignment_id IS DISTINCT FROM a->>'assignmentId'OR c.writer_id IS DISTINCT FROM a->>'writerId'OR c.writer_evidence_hash IS DISTINCT FROM a->>'writerEvidenceHash'OR c.authority_generation IS DISTINCT FROM(a->>'authorityGeneration')::bigint OR((a->>'controlVersion')::bigint BETWEEN 1 AND c.control_version)IS NOT TRUE OR((a->>'fence')::bigint BETWEEN 1 AND c.fence)IS NOT TRUE THEN RAISE EXCEPTION 'Actual recorded worker/assignment/fence read proof required' USING ERRCODE='42501';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad WHERE ad.tenant_id=t AND ad.principal_id=p AND ad.region=r AND ad.operation_id=a->>'operationId' AND ad.operation_type='player_media_operation.create')THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad WHERE ad.tenant_id=t AND ad.principal_id=p AND ad.region=r AND ad.operation_id=a->>'operationId'AND ad.private_json::jsonb->'actor'->>'instanceId'=nullif(current_setting('dreamecho.instance_id',true),'')AND ad.private_json::jsonb->'actor'->>'branchId'=nullif(current_setting('dreamecho.branch_id',true),''))THEN RAISE EXCEPTION 'Exact admitted PLAYER World scope required' USING ERRCODE='42501';END IF;
 ELSIF nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL THEN RAISE EXCEPTION 'Account operation scope differs' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.performance.worker_read_witness',a::text,true);
END $$;

CREATE OR REPLACE FUNCTION dreamecho_content.require_generation_actor(t text,p text,r text,a jsonb,lock_control boolean DEFAULT false)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE purpose text;
BEGIN
 purpose:=a->>'purpose';
 IF purpose IN('input_intake','author_result_read','erase') THEN
  IF a->'worker' IS DISTINCT FROM 'null'::jsonb THEN RAISE EXCEPTION 'Author source actor cannot impersonate worker' USING ERRCODE='42501'; END IF;
  IF a->>'requiredRole'='PLAYER'THEN PERFORM dreamecho_commerce.require_player_media_actor(t,p,r,a->>'instanceId',a->>'branchId',(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,a->>'subjectExpiresAt');ELSE PERFORM dreamecho_commerce.require_performance_operation_actor(t,p,r,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,a->>'subjectExpiresAt');END IF;
 ELSIF purpose='world_erasure'THEN
  IF dreamecho_content.player_media_world_erasure_allowed(t,p,r,a->>'operationId')IS NOT TRUE THEN RAISE EXCEPTION 'Actual erased World dependency required' USING ERRCODE='42501';END IF;
 ELSIF purpose IN('result_prepare','worker_input','worker_result','worker_reference') THEN
  IF a->'sessionEpoch' IS DISTINCT FROM to_jsonb(0) OR a->'authorizationVersion' IS DISTINCT FROM to_jsonb(0) OR a->>'subjectExpiresAt' IS DISTINCT FROM '' THEN
   RAISE EXCEPTION 'Worker source actor must not carry user session gate' USING ERRCODE='42501';
  END IF;
  PERFORM dreamecho_commerce.require_performance_operation_worker(t,p,r,a->'worker',lock_control);
 ELSE RAISE EXCEPTION 'Known source purpose required' USING ERRCODE='42501';END IF;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_commerce.lock_performance_admission_purpose(t text,p text,r text,qid text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;task jsonb;editor jsonb;
BEGIN
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=t AND principal_id=p AND region=r AND quote_id=qid;
 IF FOUND AND q.required_role='PLAYER'AND q.purpose_kind='world_derivative'AND q.terms_json::jsonb->'task'->'selection'->>'capability'='chat_tts'THEN
  PERFORM dreamecho_commerce.performance_quote_source_rows(t,p,r,'PLAYER',q.instance_id,q.branch_id,q.terms_json::jsonb->'task');
  PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));RETURN;END IF;
 IF NOT FOUND OR q.required_role<>'AUTHOR' OR q.purpose_kind<>'account_generation' THEN RAISE EXCEPTION 'Actual AUTHOR saved purpose quote required' USING ERRCODE='23514';END IF;
 task:=q.terms_json::jsonb->'task';editor:=task->'purpose'->'editor';
 IF task->'selection'->>'capability' NOT IN('ugc_text','ugc_tags') OR editor->>'kind' NOT IN('character_asset','world_draft') OR editor->>'kind' IS NULL THEN RAISE EXCEPTION 'Only real saved AUTHOR text or tags admission is installed' USING ERRCODE='55000';END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(t,p,r);
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.content.generation.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 PERFORM dreamecho_commerce.performance_quote_source_rows(t,p,r,'AUTHOR',NULL,NULL,task);
END $$;

CREATE OR REPLACE FUNCTION dreamecho_commerce.check_performance_admission_source(ad dreamecho_commerce.performance_admissions)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;pri jsonb:=ad.private_json::jsonb;a jsonb:=ad.admission_json::jsonb;policy jsonb;offer jsonb;modes text[];er bigint;pr bigint;tag text;h text;now_ns numeric:=extract(epoch FROM clock_timestamp())*1000000000;
BEGIN
 IF ad.operation_type='player_media_operation.create'THEN PERFORM dreamecho_commerce.require_player_media_actor(ad.tenant_id,ad.principal_id,ad.region,pri->'actor'->>'instanceId',pri->'actor'->>'branchId',ad.accepted_session_epoch,ad.accepted_authorization_version,ad.accepted_subject_expires_at);ELSE PERFORM dreamecho_commerce.require_performance_operation_actor(ad.tenant_id,ad.principal_id,ad.region,ad.accepted_session_epoch,ad.accepted_authorization_version,ad.accepted_subject_expires_at);END IF;
 PERFORM dreamecho_commerce.require_performance_writer_continuity(ad.tenant_id,ad.principal_id,ad.region,(pri->'approved'->'control'->>'authorityGeneration')::bigint);
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=ad.tenant_id AND principal_id=ad.principal_id AND region=ad.region AND quote_id=ad.quote_id;
 IF NOT FOUND OR NOT((q.required_role='AUTHOR'AND q.purpose_kind='account_generation'AND ad.operation_type='authoring_performance_operation.create')OR(q.required_role='PLAYER'AND q.purpose_kind='world_derivative'AND ad.operation_type='player_media_operation.create'AND q.instance_id=pri->'actor'->>'instanceId'AND q.branch_id=pri->'actor'->>'branchId'AND a->'binding'->'task'->'selection'->>'capability'='chat_tts')) OR q.expires_at_ns<=now_ns OR q.terms_hash IS DISTINCT FROM ad.quote_hash OR q.etag IS DISTINCT FROM ad.quote_tag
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

CREATE OR REPLACE FUNCTION dreamecho_commerce.guard_performance_admission()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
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
 OR binding IS DISTINCT FROM jsonb_build_object('kind',CASE NEW.operation_type WHEN 'player_media_operation.create'THEN'dreamecho.player_media_operation.create.v1'ELSE'dreamecho.authoring_performance_operation.create.v1'END,'targetId',NEW.target_id,'request',jsonb_build_object('ownerScopeHash',NEW.owner_scope_hash,'clientMessageId',NULL,'acceptance',a->'binding'->'acceptance','task',a->'binding'->'task'))
 OR dreamecho_commerce.performance_account_raw_hash(NEW.request_json) IS DISTINCT FROM NEW.request_fingerprint
 OR NEW.tag IS DISTINCT FROM '"de-perfadmit-v1-'||substr(NEW.content_hash,8)||'"'
 OR response->'admission'->'body' IS DISTINCT FROM a OR response->'admission'->'metadata' IS DISTINCT FROM jsonb_build_object('contentHash',NEW.content_hash,'tag',NEW.tag)
 OR response->'receipt' IS DISTINCT FROM jsonb_build_object('operationId',NEW.operation_id,'operationType',NEW.operation_type,'targetId',NEW.target_id,'ownerScopeHash',NEW.owner_scope_hash,'idempotencyKey',NEW.idempotency_key,'requestFingerprint',NEW.request_fingerprint,'admissionContentHash',NEW.content_hash,'admissionTag',NEW.tag,'acceptedAt',NEW.accepted_at_text)
 OR p->>'schemaVersion' IS DISTINCT FROM '1' OR p->'actor' IS DISTINCT FROM (jsonb_build_object('tenantId',NEW.tenant_id,'principalId',NEW.principal_id,'region',NEW.region,'requiredRole',CASE NEW.operation_type WHEN'player_media_operation.create'THEN'PLAYER'ELSE'AUTHOR'END,'sessionEpoch',NEW.accepted_session_epoch,'authorizationVersion',NEW.accepted_authorization_version,'subjectExpiresAt',NEW.accepted_subject_expires_at,'intent',p->'actor'->>'intent')||CASE NEW.operation_type WHEN'player_media_operation.create'THEN jsonb_build_object('instanceId',nullif(current_setting('dreamecho.instance_id',true),''),'branchId',nullif(current_setting('dreamecho.branch_id',true),''))ELSE'{}'::jsonb END)
 OR p->'funding'->>'phase' IS DISTINCT FROM 'OPEN' OR a->'funding'->>'phase' IS DISTINCT FROM 'OPEN' OR a->'funding'->>'reservationId' IS DISTINCT FROM NEW.reservation_id
 OR ctrl->>'operationId' IS DISTINCT FROM NEW.operation_id OR ctrl->>'assignedServiceLogin' IS DISTINCT FROM session_user::text
 OR coalesce(ctrl->>'workerId','')!~'^de_worker_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(ctrl->>'assignmentId','')!~'^de_assignment_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(ctrl->>'writerId','')!~'^de_writer_[0-9a-hjkmnp-tv-z]{26}$'
 OR coalesce(ctrl->>'commitKey','')!~'^de_commit_[0-9a-hjkmnp-tv-z]{26}$' OR dreamecho_commerce.performance_account_timestamp_ns(ctrl->>'executionDeadlineAt')<=extract(epoch FROM clock_timestamp())*1000000000
 OR NEW.allocation_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(NEW.allocations_json)THEN RAISE EXCEPTION 'Exact bodyless permanent admission/assignment/receipt closure required' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();PERFORM dreamecho_commerce.check_performance_admission_source(NEW);RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_content.generation_parent_keys_before_adoption(t text,p text,r text,k text)
RETURNS text[] LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE kind text:=split_part(k,'|',1);i text:=split_part(k,'|',2);j text:=split_part(k,'|',3);v bigint:=split_part(k,'|',4)::bigint;out_keys text[];
BEGIN
 IF kind='generation_source' THEN
  SELECT coalesce(array_agg(d.parent_kind||'|'||CASE d.parent_kind WHEN 'generation_source' THEN d.parent_source_id::text WHEN 'character_revision' THEN d.character_asset_id::text WHEN'world_delivery'THEN d.world_source_json::jsonb->'source'->>'sourceId'ELSE d.package_id::text END||'|'||CASE WHEN d.parent_kind='world_delivery'THEN d.world_source_json::jsonb->>'branchId'ELSE coalesce(d.draft_id::text,'')END||'|'||CASE d.parent_kind WHEN 'generation_source' THEN d.parent_source_revision WHEN 'character_revision' THEN d.character_revision WHEN'world_delivery'THEN(d.world_source_json::jsonb->'source'->>'sourceRevision')::bigint ELSE d.draft_revision END::text||'|'||substr(d.parent_content_hash,8) ORDER BY d.ordinal),ARRAY[]::text[]) INTO out_keys
  FROM dreamecho_content.generation_source_dependencies d WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.child_source_id=i AND d.child_revision=v;
 ELSIF kind='world_draft_revision' THEN
  SELECT coalesce(array_agg('character_revision|'||d.character_asset_id::text||'||'||d.character_revision::text||'|'||substr(d.character_content_hash,8) ORDER BY d.character_asset_id,d.character_revision),ARRAY[]::text[]) INTO out_keys
  FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.package_id=i AND d.revision=v;
 ELSE out_keys:=ARRAY[]::text[];END IF;
 RETURN out_keys;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_content.visit_generation_source(t text,p text,r text,k text,trail text[],memo jsonb,nodes integer,edges integer DEFAULT 0)
RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE kind text:=split_part(k,'|',1);i text:=split_part(k,'|',2);j text:=split_part(k,'|',3);v bigint:=split_part(k,'|',4)::bigint;h text:='sha256:'||split_part(k,'|',5);
 state text;erased boolean:=false;depth integer:=0;child text;result jsonb;entry jsonb;count_nodes integer:=nodes;count_edges integer:=edges;parent_keys text[];available text;world_dependency jsonb;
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
  erased:=EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.content_hash=h)OR EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.target_kind='character_revision'AND x.target_id=i AND x.target_revision=v AND x.content_hash=h);
  IF NOT erased THEN
   SELECT b.body_state INTO available FROM dreamecho_content.character_revisions q JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.character_asset_id=i AND q.revision=v AND q.content_hash=h;
   IF NOT FOUND THEN RAISE EXCEPTION 'Exact frozen character dependency missing' USING ERRCODE='23514'; END IF;
   erased:=available<>'ACTIVE';
  END IF;
 ELSIF kind='world_draft_revision' THEN
  erased:=EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.content_hash=h) OR EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.package_id=i AND x.revision=v)OR EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.target_kind='world_draft_revision'AND x.target_id=i AND x.target_revision=v AND x.content_hash=h);
  IF NOT erased THEN
   SELECT b.body_state INTO available FROM dreamecho_content.draft_revisions q JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.package_id=i AND q.draft_id=j AND q.revision=v AND q.content_hash=h;
   IF NOT FOUND THEN RAISE EXCEPTION 'Exact frozen saved world dependency missing' USING ERRCODE='23514'; END IF;
   erased:=available<>'ACTIVE';
  END IF;
  erased:=erased OR dreamecho_content.world_source_revision_erased_at(t,p,r,i,v) IS NOT NULL;
 ELSIF kind='world_delivery'THEN
  SELECT d.world_source_json::jsonb INTO world_dependency FROM dreamecho_content.generation_source_dependencies d WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.parent_kind='world_delivery'AND d.world_source_json::jsonb->'source'->>'sourceId'=i AND d.world_source_json::jsonb->>'branchId'=j AND(d.world_source_json::jsonb->'source'->>'sourceRevision')::bigint=v AND d.parent_content_hash=h LIMIT 1;
  IF world_dependency IS NULL THEN RAISE EXCEPTION 'Exact original World delivery boundary missing' USING ERRCODE='23514';END IF;
  erased:=dreamecho_content.player_media_world_delivery_current(t,p,r,world_dependency)IS NOT TRUE;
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

CREATE OR REPLACE FUNCTION dreamecho_content.close_generation_source() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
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
  WHEN'world_delivery'THEN jsonb_build_object('kind',parent_kind,'worldSource',world_source_json::jsonb)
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
  OR dreamecho_commerce.performance_account_closed(j,ARRAY['kind','instruction','referenceSources']) IS NOT TRUE OR j->>'kind' IS DISTINCT FROM (CASE ad.operation_type WHEN'player_media_operation.create'THEN'approved_dialogue'ELSE'author_instruction'END) OR jsonb_typeof(j->'instruction') IS DISTINCT FROM 'string' OR length(j->>'instruction')NOT BETWEEN 1 AND 65536 OR jsonb_typeof(j->'referenceSources') IS DISTINCT FROM 'array' OR jsonb_array_length(j->'referenceSources')>16 THEN RAISE EXCEPTION 'Exact actual typed input/admission source required' USING ERRCODE='23514';END IF;
  SELECT coalesce(jsonb_agg(value->'source'),'[]'::jsonb) INTO d FROM jsonb_array_elements(actual) WHERE value->>'kind'='generation_source';
  IF d IS DISTINCT FROM j->'referenceSources' THEN RAISE EXCEPTION 'Input references cannot be omitted from actual DAG' USING ERRCODE='23514';END IF;
   IF EXISTS(SELECT 1 FROM dreamecho_content.generation_source_dependencies d JOIN dreamecho_content.generation_sources parent ON parent.tenant_id=d.tenant_id AND parent.principal_id=d.principal_id AND parent.region=d.region AND parent.source_id=d.parent_source_id AND parent.source_revision=d.parent_source_revision WHERE d.tenant_id=g.tenant_id AND d.principal_id=g.principal_id AND d.region=g.region AND d.child_source_id=g.source_id AND d.child_revision=g.source_revision AND parent.source_kind='RESULT'AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=parent.tenant_id AND z.principal_id=parent.principal_id AND z.region=parent.region AND z.operation_id=parent.operation_id AND z.terminal_kind='committed'AND z.result_source_id=parent.source_id AND z.result_source_revision=parent.source_revision AND z.result_source_hash=parent.content_hash))THEN RAISE EXCEPTION 'Only actual committed results can enter new direct input references' USING ERRCODE='23514';END IF;
   ed:=ad.admission_json::jsonb->'binding'->'task'->'purpose'->'editor';
   IF ad.operation_type='player_media_operation.create'THEN
    base:=actual->0;
    IF jsonb_array_length(actual)<>1 OR base->>'kind'IS DISTINCT FROM'world_delivery'OR dreamecho_content.player_media_world_delivery_current(g.tenant_id,g.principal_id,g.region,base->'worldSource')IS NOT TRUE OR base->'worldSource'->>'textHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(j->>'instruction')OR base->'worldSource'->'source'IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'->'purpose'->'source'OR base->'worldSource'->>'approvedCueId'IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'->'purpose'->>'approvedCueId'OR base->'worldSource'->>'sourceRunId'IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'->'purpose'->>'sourceRunId'THEN RAISE EXCEPTION 'Exact submitted delivery, approved text and World lineage required' USING ERRCODE='23514';END IF;
   ELSIF ed->>'kind'='character_asset' THEN base:=jsonb_build_object('kind','character_revision','characterAssetId',ed->'characterAssetId','revision',ed->'revision','contentHash',ed->'contentHash');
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

CREATE OR REPLACE FUNCTION dreamecho_content.guard_generation_source() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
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
  IF a->>'purpose' NOT IN('erase','world_erasure') OR(to_jsonb(NEW)-ARRAY['body_json','body_state','source_epoch','owner_governance_epoch','erased_at_text']) IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['body_json','body_state','source_epoch','owner_governance_epoch','erased_at_text']) OR OLD.body_state<>'AVAILABLE' OR NEW.body_state<>'ERASED' OR NEW.body_json IS NOT NULL OR NEW.source_epoch<>OLD.source_epoch+1 THEN RAISE EXCEPTION 'Only irreversible governed source erasure allowed' USING ERRCODE='23514';END IF;
  SELECT * INTO s FROM dreamecho_content.generation_source_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.source_id AND source_revision=NEW.source_revision;
  IF NOT FOUND OR s.content_hash IS DISTINCT FROM NEW.content_hash OR s.source_epoch IS DISTINCT FROM NEW.source_epoch OR s.owner_governance_epoch IS DISTINCT FROM NEW.owner_governance_epoch OR s.occurred_at_text IS DISTINCT FROM NEW.erased_at_text THEN RAISE EXCEPTION 'Source erasure requires exact prior suppression' USING ERRCODE='23514';END IF;
 END IF;
 INSERT INTO dreamecho_content.generation_governance(tenant_id,principal_id,region,revision)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,0)ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_content.guard_generation_suppression() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a jsonb;rev bigint;g dreamecho_content.generation_sources%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Generation suppressions are immutable' USING ERRCODE='23514';END IF;
 a:=nullif(current_setting('dreamecho.generation.actor',true),'')::jsonb;
 IF a->>'purpose' NOT IN('erase','world_erasure') THEN RAISE EXCEPTION 'Actual source erase actor required' USING ERRCODE='42501';END IF;
 rev:=dreamecho_content.lock_generation_governance(NEW.tenant_id,NEW.principal_id,NEW.region,a,'EXCLUSIVE');
 SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.source_id AND source_revision=NEW.source_revision FOR UPDATE;
 IF NOT FOUND OR g.body_state<>'AVAILABLE' OR NEW.content_hash IS DISTINCT FROM g.content_hash OR NEW.source_epoch IS DISTINCT FROM g.source_epoch+1 OR NEW.owner_governance_epoch IS DISTINCT FROM rev+1 THEN RAISE EXCEPTION 'Exact current generation source erasure required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_content.check_generation_result_business(ad jsonb,b jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE capability text:=ad->'binding'->'task'->'selection'->>'capability';max_tags integer;
BEGIN
 IF capability='ugc_text'THEN
  IF dreamecho_commerce.performance_account_closed(b,ARRAY['kind','text'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'text'OR jsonb_typeof(b->'text')IS DISTINCT FROM'string'OR length(b->>'text')<1 THEN RAISE EXCEPTION 'Actual accepted text result shape required' USING ERRCODE='23514';END IF;
 ELSIF capability='ugc_tags'THEN
  max_tags:=(ad->'binding'->'task'->'parameters'->>'maxTags')::integer;
  IF max_tags IS NULL OR max_tags NOT BETWEEN 1 AND 16 OR dreamecho_commerce.performance_account_closed(b,ARRAY['kind','tags'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'tags'OR jsonb_typeof(b->'tags')IS DISTINCT FROM'array'THEN RAISE EXCEPTION 'Actual accepted bounded tags result required' USING ERRCODE='23514';END IF;
  IF jsonb_array_length(b->'tags')NOT BETWEEN 0 AND max_tags OR EXISTS(SELECT 1 FROM jsonb_array_elements(b->'tags')v WHERE jsonb_typeof(v)IS DISTINCT FROM'string'OR length(v#>>'{}')NOT BETWEEN 1 AND 40)OR(SELECT count(*)FROM jsonb_array_elements(b->'tags'))<>(SELECT count(DISTINCT value)FROM jsonb_array_elements(b->'tags'))THEN RAISE EXCEPTION 'Result tags cannot exceed frozen maxTags or global bounds' USING ERRCODE='23514';END IF;
 ELSIF capability='chat_tts'AND ad->'binding'->>'operationType'='player_media_operation.create'THEN
  IF dreamecho_commerce.performance_account_closed(b,ARRAY['kind','asset','sourceManifest','licenseProvenanceHash','mimeType','durationMs','byteSize','providerCallId','requestHash','voiceGrantId','textHash'])IS NOT TRUE OR b->>'kind'IS DISTINCT FROM'media'OR b->>'mimeType'IS DISTINCT FROM ad->'binding'->'task'->'parameters'->>'mimeType'OR(b->>'durationMs')::bigint NOT BETWEEN 1 AND(ad->'binding'->'task'->'parameters'->>'maxDurationMs')::bigint OR(b->>'byteSize')::bigint NOT BETWEEN 1 AND 16777216 OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_asset_origins x JOIN dreamecho_asset.media_versions v ON(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version)=(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)WHERE x.operation_id=ad->>'operationId'AND dreamecho_operations.context_matches(x.tenant_id,x.principal_id,x.region)AND v.reference_json=b->'asset'AND x.provenance_hash=b->>'licenseProvenanceHash'AND x.voice_grant_id=b->>'voiceGrantId'AND v.content_type=b->>'mimeType'AND v.byte_count=(b->>'byteSize')::bigint AND v.lifecycle='ACTIVE')THEN RAISE EXCEPTION 'Exact governed produced TTS asset and original licensed provenance required' USING ERRCODE='23514';END IF;
 ELSE RAISE EXCEPTION 'Only accepted AUTHOR text or tags results are installed' USING ERRCODE='23514';END IF;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_operations.player_text_physical_in_flight(t text,r text,h text)RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'') OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'') THEN NULL ELSE (SELECT count(*)FROM dreamecho_operations.performance_route_attempts a JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(a.tenant_id,a.region,a.deployment_id,a.deployment_revision)
 WHERE a.tenant_id=t AND a.region=r AND d.physical_binding_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_attempt_outcomes e WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id,e.attempt_id)=(a.tenant_id,a.principal_id,a.region,a.operation_id,a.attempt_id)AND e.trusted_terminal))
 +(SELECT count(*)FROM dreamecho_operations.player_text_dispatch_bindings b WHERE b.tenant_id=t AND b.region=r AND b.physical_binding_hash=h) +(SELECT count(*)FROM dreamecho_operations.player_media_dispatches m WHERE m.tenant_id=t AND m.region=r AND m.physical_binding_hash=h AND m.resolved_at IS NULL) END;
$$;

-- Preserve existing table constraints, widening only the explicit new lane.
DO $media_constraints$DECLARE c record;n integer;BEGIN
 n:=0;FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_commerce.performance_admissions'::regclass AND contype='c'AND(pg_get_constraintdef(oid)LIKE '%operation_type%authoring_performance_operation.create%'OR pg_get_constraintdef(oid)LIKE '%target_id%authoring-performance-operations%')LOOP EXECUTE format('ALTER TABLE dreamecho_commerce.performance_admissions DROP CONSTRAINT %I',c.conname);n:=n+1;END LOOP;IF n<>2 THEN RAISE EXCEPTION 'Expected exact original operation/target constraints';END IF;
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_operations.performance_provider_deployments'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%capabilities%'LOOP EXECUTE format('ALTER TABLE dreamecho_operations.performance_provider_deployments DROP CONSTRAINT %I',c.conname);END LOOP;
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_operations.performance_circuit_controls'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%capability%ugc_text%'LOOP EXECUTE format('ALTER TABLE dreamecho_operations.performance_circuit_controls DROP CONSTRAINT %I',c.conname);END LOOP;
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_content.generation_source_dependencies'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%parent_kind%'LOOP EXECUTE format('ALTER TABLE dreamecho_content.generation_source_dependencies DROP CONSTRAINT %I',c.conname);END LOOP;
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_content.generation_sources'::regclass AND contype='c'AND pg_get_constraintdef(oid)LIKE '%dependencies_json%'LOOP EXECUTE format('ALTER TABLE dreamecho_content.generation_sources DROP CONSTRAINT %I',c.conname);END LOOP;
END $media_constraints$;
ALTER TABLE dreamecho_commerce.performance_admissions ADD CONSTRAINT performance_admission_closed_lane CHECK((operation_type='authoring_performance_operation.create'AND target_id='authoring-performance-operations')OR(operation_type='player_media_operation.create'AND target_id='player-media-operations'));
ALTER TABLE dreamecho_operations.performance_provider_deployments ADD CONSTRAINT media_deployment_capabilities CHECK(cardinality(capabilities)BETWEEN 1 AND 3 AND capabilities<@ARRAY['ugc_text','ugc_tags','chat_tts']::text[]);
ALTER TABLE dreamecho_operations.performance_circuit_controls ADD CONSTRAINT media_circuit_capability CHECK(capability IN('ugc_text','ugc_tags','chat_tts'));
ALTER TABLE dreamecho_content.generation_sources ADD CONSTRAINT media_generation_dependencies_budget CHECK(octet_length(dependencies_json)BETWEEN 2 AND 524288 AND jsonb_typeof(dependencies_json::jsonb)='array');
ALTER TABLE dreamecho_content.generation_source_dependencies ADD COLUMN world_source_json text CHECK(world_source_json IS NULL OR(octet_length(world_source_json)BETWEEN 2 AND 262144 AND jsonb_typeof(world_source_json::jsonb)='object'));
ALTER TABLE dreamecho_content.generation_source_dependencies ADD CONSTRAINT media_generation_dependency_kind CHECK(parent_kind IN('generation_source','character_revision','world_draft_revision','world_delivery'));
ALTER TABLE dreamecho_content.generation_source_dependencies ADD CONSTRAINT media_generation_dependency_shape CHECK(
 (parent_kind='generation_source'AND world_source_json IS NULL AND parent_source_id IS NOT NULL AND parent_source_revision IS NOT NULL AND character_asset_id IS NULL AND character_revision IS NULL AND package_id IS NULL AND draft_id IS NULL AND draft_revision IS NULL)
 OR(parent_kind='character_revision'AND world_source_json IS NULL AND parent_source_id IS NULL AND parent_source_revision IS NULL AND character_asset_id IS NOT NULL AND character_revision IS NOT NULL AND package_id IS NULL AND draft_id IS NULL AND draft_revision IS NULL)
 OR(parent_kind='world_draft_revision'AND world_source_json IS NULL AND parent_source_id IS NULL AND parent_source_revision IS NULL AND character_asset_id IS NULL AND character_revision IS NULL AND package_id IS NOT NULL AND draft_id IS NOT NULL AND draft_revision IS NOT NULL)
 OR(parent_kind='world_delivery'AND world_source_json IS NOT NULL AND parent_source_id IS NULL AND parent_source_revision IS NULL AND character_asset_id IS NULL AND character_revision IS NULL AND package_id IS NULL AND draft_id IS NULL AND draft_revision IS NULL AND world_source_json::jsonb->'source'->>'contentHash'=parent_content_hash));

ALTER FUNCTION dreamecho_commerce.performance_quote_source_rows(text,text,text,text,text,text,jsonb)RENAME TO performance_quote_source_rows_before_player_media;
CREATE FUNCTION dreamecho_commerce.performance_quote_source_rows(t text,p text,r text,k text,i text,b text,task jsonb)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE body jsonb;source jsonb;cue jsonb;voice_id text:=task->'parameters'->>'voiceGrantId';w jsonb;ref jsonb;
BEGIN
 IF k<>'PLAYER'OR task->'purpose'->>'kind'<>'world_derivative'THEN PERFORM dreamecho_commerce.performance_quote_source_rows_before_player_media(t,p,r,k,i,b,task);RETURN;END IF;
 PERFORM dreamecho_operations.lock_player_media_generation(t,p,r,i,b);
 IF task->'selection'->>'capability'IS DISTINCT FROM'chat_tts'OR task->'parameters'->>'kind'IS DISTINCT FROM'speech'OR task->'quantity'IS DISTINCT FROM to_jsonb(1)OR task->'purpose'->>'branchId'IS DISTINCT FROM b OR(task->>'inputCanonicalBytes')::bigint NOT BETWEEN 1 AND 65536 OR task->'parameters'->>'mimeType'NOT IN('audio/wav','audio/mpeg')OR(task->'parameters'->>'maxDurationMs')::bigint NOT BETWEEN 1 AND 120000 THEN RAISE EXCEPTION 'Only explicit approved World chat_tts derivative is installed' USING ERRCODE='23514';END IF;
 SELECT sb.body::jsonb INTO body FROM dreamecho_operations.terminal_artifacts a JOIN dreamecho_memory.source_bodies sb ON(sb.tenant_id,sb.principal_id,sb.region,sb.instance_id,sb.branch_id,sb.source_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.result_source_id)WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.instance_id=i AND a.branch_id=b AND a.run_id=task->'purpose'->>'sourceRunId'AND a.kind='COMMITTED'AND a.result_source_id=task->'purpose'->'source'->>'sourceId'AND sb.source_revision=(task->'purpose'->'source'->>'sourceRevision')::bigint;
 SELECT x INTO cue FROM jsonb_array_elements(body->'orderedCues')x WHERE x->>'type'='dialogue'AND x->>'cueId'=task->'purpose'->>'approvedCueId';
 w:=jsonb_build_object('instanceId',i,'branchId',b,'source',task->'purpose'->'source','sourceManifest',body->'sourceManifest','sourceRunId',body->>'runId','turnId',body->>'turnId','planId',body->>'planId','deliveryHash',task->'purpose'->'source'->>'contentHash','approvedCueId',cue->>'cueId','speakerCharacterId',cue->>'speakerCharacterId','textHash',dreamecho_commerce.performance_account_raw_hash(cue->>'approvedText'));
 source:=jsonb_build_object('kind','approved_dialogue','instruction',cue->>'approvedText','referenceSources','[]'::jsonb);
 IF body IS NULL OR cue IS NULL OR dreamecho_content.player_media_world_delivery_current(t,p,r,w)IS NOT TRUE OR task->>'inputHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(source))OR(task->>'inputCanonicalBytes')::bigint IS DISTINCT FROM octet_length(dreamecho_operations.routing_jcs_value(source))OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_voice_grants v WHERE v.tenant_id=t AND v.principal_id=p AND v.region=r AND v.instance_id=i AND v.branch_id=b AND v.voice_grant_id=voice_id AND v.character_id=cue->>'speakerCharacterId'AND dreamecho_operations.player_media_voice_current(t,p,r,i,b,voice_id))THEN RAISE EXCEPTION 'Real current exact approved text/speaker and licensed voice required' USING ERRCODE='42501';END IF;
END $$;

CREATE FUNCTION dreamecho_operations.player_media_worker_current(t text,p text,r text,o text,claim text,lease bigint,live boolean DEFAULT true)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.player_media_execution_jobs%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;w jsonb;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
 IF j.operation_id IS NULL OR dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(j.instance_id,j.branch_id)IS NOT TRUE OR j.assigned_service_login::text<>session_user::text OR j.claim_id IS DISTINCT FROM claim OR j.lease_epoch IS DISTINCT FROM lease OR j.state NOT IN('LEASED','RECONCILING')OR(live AND(j.lease_until IS NULL OR j.lease_until<=clock_timestamp()))THEN RAISE EXCEPTION 'Actual current leased media worker required' USING ERRCODE='42501';END IF;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
 w:=jsonb_build_object('operationId',o,'serviceLogin',session_user::text,'workerId',c.worker_id,'assignmentId',c.assignment_id,'writerId',c.writer_id,'controlVersion',c.control_version,'fence',c.fence,'authorityGeneration',c.authority_generation,'authorityEvidenceHash',c.writer_evidence_hash);
 PERFORM dreamecho_commerce.require_performance_operation_worker(t,p,r,w,true);
 IF c.business_outcome<>'OPEN'OR c.worker_id<>j.worker_id THEN RAISE EXCEPTION 'Original open funding assignment required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_operations.claim_player_media(t text,p text,r text,i text,b text,o text,task text,claim text,worker text,expected bigint,duration_ms bigint)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.player_media_execution_jobs%ROWTYPE;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR duration_ms NOT BETWEEN 1000 AND 90000 OR claim!~'^de_claim_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Exact bounded media claim required' USING ERRCODE='42501';END IF;
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND operation_id=o FOR UPDATE;
 IF j.task_id IS DISTINCT FROM task OR j.task_version IS DISTINCT FROM expected OR j.worker_id IS DISTINCT FROM worker OR j.assigned_service_login::text IS DISTINCT FROM session_user::text OR j.state IN('COMMITTED','ABORTED')OR(j.state='LEASED'AND j.lease_until>clock_timestamp())THEN RETURN false;END IF;
 UPDATE dreamecho_operations.player_media_execution_jobs SET state='LEASED',task_version=task_version+1,claim_id=claim,lease_epoch=lease_epoch+1,lease_until=clock_timestamp()+duration_ms*interval '1 millisecond'WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;RETURN true;
END $$;
CREATE FUNCTION dreamecho_operations.consume_player_media(raw text)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE req jsonb:=raw::jsonb;a jsonb:=req->'authorization';data jsonb:=req->'input';t text:=nullif(current_setting('dreamecho.tenant_id',true),'');p text:=nullif(current_setting('dreamecho.principal_id',true),'');r text:=nullif(current_setting('dreamecho.region',true),'');o text:=a->>'operationId';j dreamecho_operations.player_media_execution_jobs%ROWTYPE;reg dreamecho_operations.player_media_execution_authorizations%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;voice dreamecho_operations.player_media_voice_grants%ROWTYPE;cap integer;n bigint;unsigned jsonb;
BEGIN
 IF octet_length(raw)NOT BETWEEN 2 AND 262144 THEN RAISE EXCEPTION 'Bounded request required' USING ERRCODE='23514';END IF;
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 PERFORM dreamecho_operations.lock_player_media_generation(t,p,r,j.instance_id,j.branch_id);
 PERFORM dreamecho_operations.player_media_worker_current(t,p,r,o,a->>'claimId',(a->>'leaseEpoch')::bigint,true);
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF EXISTS(SELECT 1 FROM dreamecho_operations.player_media_dispatches WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o)THEN RETURN false;END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_operations.player_media_exclusions WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o)THEN RAISE EXCEPTION 'Original dispatch was excluded' USING ERRCODE='42501';END IF;
 SELECT * INTO reg FROM dreamecho_operations.player_media_execution_authorizations WHERE tenant_id=t AND region=r AND authorization_id=j.authorization_id AND revision=j.authorization_revision FOR SHARE;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO voice FROM dreamecho_operations.player_media_voice_grants WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=j.instance_id AND branch_id=j.branch_id AND voice_grant_id=j.voice_grant_id FOR SHARE;
 unsigned:=jsonb_set(req,ARRAY['authorization'],a-ARRAY['proof','requestHash']);
 IF j.recovery_only OR ad.operation_type IS DISTINCT FROM'player_media_operation.create'OR c.status NOT IN('accepted','running')OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL OR j.deadline_at<=clock_timestamp()OR reg.is_current IS NOT TRUE OR reg.active IS NOT TRUE OR reg.valid_until<=clock_timestamp()OR reg.execution_login::text<>session_user::text OR a->>'schemaVersion'IS DISTINCT FROM'1'OR a->>'kind'IS DISTINCT FROM'dreamecho.player_media.tts_consumption.v1'OR a->>'audience'IS DISTINCT FROM'dreamecho-media-runtime'OR a->>'permission'IS DISTINCT FROM'player.tts.generate'OR a->>'adapterKey'IS DISTINCT FROM'dreamecho_player_media_tts_v1'OR a->>'ownerScopeHash'IS DISTINCT FROM ad.owner_scope_hash OR a->>'admissionContentHash'IS DISTINCT FROM ad.content_hash OR a->>'taskId'IS DISTINCT FROM j.task_id OR a->>'taskHash'IS DISTINCT FROM j.task_hash OR a->>'configurationHash'IS DISTINCT FROM reg.configuration_hash OR a->>'physicalBindingHash'IS DISTINCT FROM reg.physical_binding_hash OR a->>'providerIdentity'IS DISTINCT FROM reg.provider_identity OR a->>'providerModelKey'IS DISTINCT FROM reg.provider_model_key OR a->>'providerProfileKey'IS DISTINCT FROM reg.provider_profile_key OR a->>'authorizationId'IS DISTINCT FROM reg.authorization_id OR(a->>'authorizationRevision')::bigint IS DISTINCT FROM reg.revision OR a->>'workerId'IS DISTINCT FROM c.worker_id OR a->>'assignmentId'IS DISTINCT FROM c.assignment_id OR a->>'writerId'IS DISTINCT FROM c.writer_id OR(a->>'controlVersion')::bigint IS DISTINCT FROM c.control_version OR(a->>'executionFence')::bigint IS DISTINCT FROM c.fence OR(a->>'authorityGeneration')::bigint IS DISTINCT FROM c.authority_generation OR a->>'inputHash'IS DISTINCT FROM ad.input_hash OR a->>'requestHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(unsigned))OR(a->>'expiresAt')::timestamptz<=clock_timestamp()OR(a->>'expiresAt')::timestamptz>least(j.lease_until,j.deadline_at,reg.valid_until,voice.valid_until)OR(a->>'issuedAt')::timestamptz>clock_timestamp()OR(a->>'expiresAt')::timestamptz>(a->>'issuedAt')::timestamptz+interval '120 seconds'OR data->'task'IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'OR data->'source'IS DISTINCT FROM j.task_json::jsonb->'Source'->'selector'OR data->'sourceManifest'IS DISTINCT FROM j.task_json::jsonb->'Source'->'sourceManifest'OR a->>'sourceManifestHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(data->'sourceManifest'))OR data->>'licenseProvenanceHash'IS DISTINCT FROM voice.provenance_hash OR data->>'voiceKey'IS DISTINCT FROM voice.provider_voice_key OR data->>'voiceGrantId'IS DISTINCT FROM voice.voice_grant_id OR data->>'mimeType'IS DISTINCT FROM reg.mime_type OR(data->>'maxDurationMs')::bigint>reg.max_duration_ms OR octet_length(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','approved_dialogue','instruction',data->>'text','referenceSources','[]'::jsonb)))>reg.max_input_bytes OR ad.input_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','approved_dialogue','instruction',data->>'text','referenceSources','[]'::jsonb)))OR dreamecho_operations.player_media_voice_current(t,p,r,j.instance_id,j.branch_id,voice.voice_grant_id)IS NOT TRUE THEN RAISE EXCEPTION 'Exact current consumed TTS request and licensed bounded input required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.performance_quote_source_rows(t,p,r,'PLAYER',j.instance_id,j.branch_id,data->'task');
 PERFORM 1 FROM dreamecho_operations.performance_provider_deployments d JOIN dreamecho_operations.performance_circuit_controls h ON(h.tenant_id,h.region,h.deployment_id)=(d.tenant_id,d.region,d.deployment_id)AND h.capability='chat_tts'WHERE d.tenant_id=t AND d.region=r AND d.deployment_id=reg.deployment_id AND d.revision=reg.deployment_revision AND d.is_current AND d.active AND 'chat_tts'=ANY(d.capabilities)AND h.state='closed'FOR SHARE OF d,h;IF NOT FOUND THEN RAISE EXCEPTION 'Original real current closed TTS deployment required' USING ERRCODE='42501';END IF;
 SELECT max_in_flight INTO cap FROM dreamecho_operations.provider_physical_roots WHERE tenant_id=t AND region=r AND physical_binding_hash=reg.physical_binding_hash FOR UPDATE;
 n:=dreamecho_operations.player_text_physical_in_flight(t,r,reg.physical_binding_hash);IF cap IS NULL OR n IS NULL OR n>=cap THEN RAISE EXCEPTION 'Common physical root capacity exhausted' USING ERRCODE='55000';END IF;
 INSERT INTO dreamecho_operations.player_media_dispatches(tenant_id,principal_id,region,operation_id,attempt_id,dispatch_id,provider_call_id,provider_idempotency_key,physical_binding_hash,configuration_hash,request_hash,authorization_json,expires_at)VALUES(t,p,r,o,a->>'attemptId',a->>'dispatchId',a->>'providerCallId',a->>'providerIdempotencyKey',reg.physical_binding_hash,reg.configuration_hash,a->>'requestHash',dreamecho_operations.routing_jcs_value(a),(a->>'expiresAt')::timestamptz);RETURN true;
END $$;

CREATE FUNCTION dreamecho_operations.reconcile_player_media(t text,p text,r text,i text,b text,o text,claim text,lease bigint)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_operations.player_media_worker_current(t,p,r,o,claim,lease,false);
 UPDATE dreamecho_operations.player_media_execution_jobs SET state='RECONCILING',recovery_only=true,task_version=task_version+1 WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND operation_id=o AND state<>'RECONCILING';
END $$;

CREATE TABLE dreamecho_operations.player_media_exclusions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 claim_id dreamecho_identity.opaque_id NOT NULL,lease_epoch dreamecho_identity.safe_counter NOT NULL,control_version dreamecho_identity.safe_counter NOT NULL,fence dreamecho_identity.safe_counter NOT NULL,authority_generation dreamecho_identity.safe_counter NOT NULL,
 reason text NOT NULL CHECK(reason IN('user_cancelled','source_unavailable','failed_before_dispatch','budget_exhausted')),evidence_json text NOT NULL,evidence_hash dreamecho_identity.digest NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.player_media_execution_jobs,CHECK(evidence_hash=dreamecho_commerce.performance_account_raw_hash(evidence_json))
);
ALTER TABLE dreamecho_operations.player_media_exclusions ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.player_media_exclusions FORCE ROW LEVEL SECURITY;
CREATE POLICY player_media_exclusion_owner ON dreamecho_operations.player_media_exclusions TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT,INSERT ON dreamecho_operations.player_media_exclusions TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.exclude_player_media_unconsumed(t text,p text,r text,i text,b text,o text,claim text,lease bigint,reason_key text)RETURNS TABLE(evidence_hash text,control_version bigint,fence bigint,authority_generation bigint,reason text)LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;proof text;
BEGIN
 PERFORM dreamecho_operations.player_media_worker_current(t,p,r,o,claim,lease,false);
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
 IF EXISTS(SELECT 1 FROM dreamecho_operations.player_media_execution_jobs j WHERE j.tenant_id=t AND j.principal_id=p AND j.region=r AND j.operation_id=o AND j.recovery_only)OR c.status NOT IN('accepted','running','reconciling')OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL OR EXISTS(SELECT 1 FROM dreamecho_operations.player_media_dispatches d WHERE d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.operation_id=o)OR EXISTS(SELECT 1 FROM dreamecho_operations.performance_route_attempts a WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.operation_id=o)OR EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o)THEN RAISE EXCEPTION 'Consumed, prepared or uncertain original cannot release funds' USING ERRCODE='42501';END IF;
 proof:=dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.player_media.exclusion.v1','operationId',o,'claimId',claim,'leaseEpoch',lease,'controlVersion',c.control_version,'closedFence',c.fence,'nextFence',c.fence+1,'authorityGeneration',c.authority_generation,'reason',reason_key));
 INSERT INTO dreamecho_operations.player_media_exclusions(tenant_id,principal_id,region,operation_id,claim_id,lease_epoch,control_version,fence,authority_generation,reason,evidence_json,evidence_hash)VALUES(t,p,r,o,claim,lease,c.control_version,c.fence,c.authority_generation,reason_key,proof,dreamecho_commerce.performance_account_raw_hash(proof));RETURN QUERY SELECT dreamecho_commerce.performance_account_raw_hash(proof),c.control_version::bigint,c.fence::bigint,c.authority_generation::bigint,reason_key;
END $$;

CREATE FUNCTION dreamecho_operations.player_media_asset_evidence(raw jsonb)RETURNS TABLE(evidence_json jsonb,valid_until timestamptz)LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE t text:=raw->'scope'->>'TenantID';p text:=raw->'scope'->>'PrincipalID';r text:=raw->'scope'->>'Region';o text:=raw->>'operationId';j dreamecho_operations.player_media_execution_jobs%ROWTYPE;d dreamecho_operations.player_media_dispatches%ROWTYPE;v dreamecho_operations.player_media_voice_grants%ROWTYPE;a dreamecho_operations.player_media_execution_authorizations%ROWTYPE;ob jsonb;stage jsonb:=raw->'stage';proof jsonb;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 PERFORM dreamecho_operations.lock_player_media_generation(t,p,r,j.instance_id,j.branch_id);
 PERFORM dreamecho_operations.player_media_worker_current(t,p,r,o,raw->>'claimId',(raw->>'leaseEpoch')::bigint,true);
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO d FROM dreamecho_operations.player_media_dispatches WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO v FROM dreamecho_operations.player_media_voice_grants WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=j.instance_id AND branch_id=j.branch_id AND voice_grant_id=j.voice_grant_id FOR SHARE;
 SELECT * INTO a FROM dreamecho_operations.player_media_execution_authorizations WHERE tenant_id=t AND region=r AND authorization_id=j.authorization_id AND revision=j.authorization_revision;
 SELECT observation_json::jsonb INTO ob FROM dreamecho_operations.player_media_observations WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF raw->>'taskId'IS DISTINCT FROM j.task_id OR stage->>'operationId'IS DISTINCT FROM o OR stage->>'providerCallId'IS DISTINCT FROM d.provider_call_id OR stage->>'requestHash'IS DISTINCT FROM d.request_hash OR stage->>'configurationHash'IS DISTINCT FROM d.configuration_hash OR stage->>'inputHash'IS DISTINCT FROM j.task_json::jsonb->'Source'->>'inputHash'OR stage->>'voiceProvenanceHash'IS DISTINCT FROM j.voice_provenance_hash OR ob->>'state'IS DISTINCT FROM'complete'OR ob->>'responseHash'IS DISTINCT FROM stage->'object'->>'ContentHash'OR(ob->>'responseBytes')::bigint IS DISTINCT FROM(stage->'object'->>'Bytes')::bigint OR stage->>'mimeType'IS DISTINCT FROM ob->>'mimeType'OR(stage->>'durationMs')::bigint NOT BETWEEN 1 AND a.max_duration_ms OR raw->>'voiceGrantId'IS DISTINCT FROM v.voice_grant_id OR raw->>'licensorPrincipalId'IS DISTINCT FROM v.licensor_principal_id OR raw->>'originalLicenseId'IS DISTINCT FROM v.license_id OR raw->>'originalLicenseVersion'IS DISTINCT FROM v.license_version OR raw->>'textHash'IS DISTINCT FROM j.text_hash OR raw->'sourceManifest'IS DISTINCT FROM j.task_json::jsonb->'Source'->'sourceManifest'OR raw->>'sourceId'IS DISTINCT FROM j.task_json::jsonb->'Source'->>'deliverySourceId'OR raw->>'manifestId'IS DISTINCT FROM j.task_json::jsonb->'Source'->>'manifestId'OR dreamecho_operations.player_media_voice_current(t,p,r,j.instance_id,j.branch_id,v.voice_grant_id)IS NOT TRUE THEN RAISE EXCEPTION 'Actual observed bytes, immutable source and licensed provenance required' USING ERRCODE='42501';END IF;
 proof:=jsonb_build_object('kind','dreamecho.generated_media.license_projection.v1','operationId',o,'providerCallId',d.provider_call_id,'requestHash',d.request_hash,'licensorPrincipalId',v.licensor_principal_id,'voiceGrantId',v.voice_grant_id,'voiceProvenanceHash',v.provenance_hash,'originalLicenseId',v.license_id,'originalLicenseVersion',v.license_version,'reviewerPrincipalId',v.reviewer_principal_id,'reviewEvidenceHash',v.review_evidence_hash,'executionAuthorizationId',a.authorization_id,'executionAuthorizationRevision',a.revision,'outputRightsEvidenceHash',a.output_rights_evidence_hash,'assetContentHash',stage->'object'->>'ContentHash','sourceManifestHash',raw->'sourceManifest'->>'manifestHash');
 RETURN QUERY SELECT proof,least(v.valid_until,a.valid_until);
END $$;

CREATE FUNCTION dreamecho_operations.abort_player_media_job(t text,p text,r text,i text,b text,o text,h text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.operation_id=o AND z.terminal_kind='aborted'AND z.content_hash=h)THEN RAISE EXCEPTION 'Actual same-wallet negative terminal required' USING ERRCODE='23514';END IF;
 UPDATE dreamecho_operations.player_media_execution_jobs SET state='ABORTED',task_version=task_version+1 WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND operation_id=o;
END $$;

CREATE FUNCTION dreamecho_operations.guard_player_media_job()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;a jsonb;t jsonb:=NEW.task_json::jsonb;task jsonb;v dreamecho_operations.player_media_voice_grants%ROWTYPE;
BEGIN
 IF TG_OP='DELETE'OR NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)OR NEW.assigned_service_login::text<>session_user::text THEN RAISE EXCEPTION 'Actual immutable scoped media task required' USING ERRCODE='42501';END IF;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF ad.operation_type IS DISTINCT FROM'player_media_operation.create'OR ad.content_hash IS DISTINCT FROM NEW.admission_hash OR c.worker_id IS DISTINCT FROM NEW.worker_id OR c.assigned_service_login IS DISTINCT FROM NEW.assigned_service_login THEN RAISE EXCEPTION 'Exact original accepted funding worker required' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT'THEN
  a:=ad.private_json::jsonb->'actor';PERFORM dreamecho_commerce.require_player_media_actor(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,a->>'subjectExpiresAt');task:=ad.admission_json::jsonb->'binding'->'task';
  SELECT * INTO v FROM dreamecho_operations.player_media_voice_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND voice_grant_id=NEW.voice_grant_id;
  IF NEW.recovery_only OR NEW.state<>'PENDING'OR NEW.task_version<>1 OR NEW.lease_epoch<>0 OR NEW.claim_id IS NOT NULL OR NEW.lease_until IS NOT NULL OR NEW.deadline_at<=clock_timestamp()OR NEW.deadline_at>(c.deadline_text)::timestamptz OR t->'Scope'IS DISTINCT FROM jsonb_build_object('TenantID',NEW.tenant_id,'PrincipalID',NEW.principal_id,'Region',NEW.region,'InstanceID',NEW.instance_id,'BranchID',NEW.branch_id)OR t->'Receipt'->>'operationId'IS DISTINCT FROM NEW.operation_id OR t->'Receipt'->>'idempotencyKey'IS DISTINCT FROM NEW.idempotency_key OR t->'Receipt'->>'requestFingerprint'IS DISTINCT FROM NEW.request_fingerprint OR t->'Source'->'selector'IS DISTINCT FROM jsonb_build_object('sourceRunId',NEW.source_run_id,'planId',NEW.source_plan_id,'deliveryHash',NEW.delivery_hash,'dialogueCueId',NEW.dialogue_cue_id,'speakerCharacterId',NEW.speaker_character_id)OR t->'Source'->>'textHash'IS DISTINCT FROM NEW.text_hash OR NEW.task_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(convert_from(decode(t->>'CanonicalTaskJSON','base64'),'UTF8'))OR convert_from(decode(t->>'CanonicalTaskJSON','base64'),'UTF8')::jsonb IS DISTINCT FROM task OR v.provenance_hash IS DISTINCT FROM NEW.voice_provenance_hash OR v.character_id IS DISTINCT FROM NEW.speaker_character_id OR v.provider_profile_key IS DISTINCT FROM t->'Registry'->>'providerProfileKey'OR dreamecho_operations.player_media_voice_current(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.voice_grant_id)IS NOT TRUE THEN RAISE EXCEPTION 'Exact bodyless original task/source/voice closure required' USING ERRCODE='23514';END IF;
 ELSE
  IF OLD.recovery_only AND NOT NEW.recovery_only THEN RAISE EXCEPTION 'Unknown original remains recovery only' USING ERRCODE='23514';END IF;
  IF(to_jsonb(NEW)-ARRAY['state','task_version','claim_id','lease_epoch','lease_until','recovery_only'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['state','task_version','claim_id','lease_epoch','lease_until','recovery_only'])OR NEW.task_version<>OLD.task_version+1 OR OLD.state IN('COMMITTED','ABORTED')THEN RAISE EXCEPTION 'Media task original identity is immutable' USING ERRCODE='23514';END IF;
  IF NEW.state='LEASED'THEN IF OLD.state='LEASED'AND OLD.lease_until>clock_timestamp()OR NEW.claim_id IS NULL OR NEW.lease_epoch<>OLD.lease_epoch+1 OR NEW.lease_until<=clock_timestamp()OR NEW.lease_until>clock_timestamp()+interval '90 seconds'OR c.business_outcome<>'OPEN'THEN RAISE EXCEPTION 'Only expired bounded original claim can transfer' USING ERRCODE='23514';END IF;
  ELSIF NEW.state='COMMITTED'THEN IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_sidecars s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.operation_id=NEW.operation_id)OR c.business_outcome<>'COMMITTED'THEN RAISE EXCEPTION 'Actual independent positive sidecar required' USING ERRCODE='23514';END IF;
  ELSIF NEW.state='ABORTED'THEN IF c.business_outcome<>'ABORTED'THEN RAISE EXCEPTION 'Actual negative money/quota closure required' USING ERRCODE='23514';END IF;
  ELSIF NEW.state<>'RECONCILING'OR NEW.claim_id IS DISTINCT FROM OLD.claim_id OR NEW.lease_epoch<>OLD.lease_epoch THEN RAISE EXCEPTION 'Known original state transition required' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_media_job_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.player_media_execution_jobs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_job();
CREATE FUNCTION dreamecho_operations.guard_player_media_observation()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.player_media_dispatches%ROWTYPE;j dreamecho_operations.player_media_execution_jobs%ROWTYPE;b jsonb:=NEW.observation_json::jsonb;
BEGIN
 IF TG_OP<>'INSERT'THEN RAISE EXCEPTION 'Media transport observation immutable' USING ERRCODE='23514';END IF;
 SELECT * INTO d FROM dreamecho_operations.player_media_dispatches WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF j.assigned_service_login::text IS DISTINCT FROM session_user::text OR NEW.provider_call_id IS DISTINCT FROM d.provider_call_id OR NEW.request_hash IS DISTINCT FROM d.request_hash OR b->>'operationId'IS DISTINCT FROM NEW.operation_id OR b->>'providerCallId'IS DISTINCT FROM NEW.provider_call_id OR b->>'requestHash'IS DISTINCT FROM NEW.request_hash OR b->>'state'IS DISTINCT FROM NEW.state OR(NEW.state='complete'AND((b->>'responseBytes')::bigint NOT BETWEEN 1 AND 16777216 OR b->>'responseHash'!~'^sha256:[0-9a-f]{64}$'))THEN RAISE EXCEPTION 'Original actual worker/call observation required' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_media_observation_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.player_media_observations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_observation();

CREATE FUNCTION dreamecho_operations.guard_player_media_effect()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.player_media_execution_jobs%ROWTYPE;negative jsonb;ex dreamecho_operations.player_media_exclusions%ROWTYPE;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF j.operation_id IS NULL THEN RETURN NEW;END IF;
 IF TG_TABLE_SCHEMA='dreamecho_content'THEN IF NEW.source_kind<>'RESULT'OR TG_OP<>'INSERT'THEN RETURN NEW;END IF;
 ELSIF TG_TABLE_NAME='performance_operation_controls'THEN IF NEW.business_outcome='OPEN'AND NEW.status<>'prepared'THEN RETURN NEW;END IF;END IF;
 IF to_jsonb(NEW)->>'terminal_kind'='aborted'OR to_jsonb(NEW)->>'business_outcome'='ABORTED'THEN
  SELECT * INTO ex FROM dreamecho_operations.player_media_exclusions WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND operation_id=j.operation_id;
  IF ex.operation_id IS NULL OR ex.creation_xid<>pg_current_xact_id()OR EXISTS(SELECT 1 FROM dreamecho_operations.player_media_dispatches d WHERE d.tenant_id=j.tenant_id AND d.principal_id=j.principal_id AND d.region=j.region AND d.operation_id=j.operation_id)THEN RAISE EXCEPTION 'Exact actual unconsumed original exclusion required' USING ERRCODE='42501';END IF;
  IF TG_TABLE_NAME='performance_terminal_receipts'THEN IF NEW.evidence_json::jsonb->'negative'->>'exclusionHash'IS DISTINCT FROM ex.evidence_hash THEN RAISE EXCEPTION 'Negative receipt must bind actual media exclusion' USING ERRCODE='23514';END IF;END IF;
 ELSE
  PERFORM dreamecho_operations.player_media_worker_current(j.tenant_id,j.principal_id,j.region,j.operation_id,j.claim_id,j.lease_epoch,true);
  IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_asset_origins x WHERE x.tenant_id=j.tenant_id AND x.principal_id=j.principal_id AND x.region=j.region AND x.operation_id=j.operation_id)THEN RAISE EXCEPTION 'Actual staged licensed asset required before result/funding commit' USING ERRCODE='42501';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_media_result_claim BEFORE INSERT ON dreamecho_content.generation_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_effect();
CREATE TRIGGER player_media_control_claim BEFORE UPDATE ON dreamecho_commerce.performance_operation_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_effect();
CREATE TRIGGER player_media_terminal_claim BEFORE INSERT ON dreamecho_commerce.performance_terminal_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_effect();

CREATE FUNCTION dreamecho_operations.close_player_media_sidecar()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.player_media_execution_jobs%ROWTYPE;x dreamecho_operations.player_media_asset_origins%ROWTYPE;z dreamecho_commerce.performance_terminal_receipts%ROWTYPE;b jsonb:=NEW.body_json::jsonb;v dreamecho_asset.media_versions%ROWTYPE;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO x FROM dreamecho_operations.player_media_asset_origins WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO z FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO v FROM dreamecho_asset.media_versions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND asset_id=x.asset_id AND asset_version=x.asset_version;
 IF z.terminal_kind IS DISTINCT FROM'committed'OR z.content_hash IS DISTINCT FROM NEW.terminal_hash OR b->>'operationId'IS DISTINCT FROM j.operation_id OR b->'source'IS DISTINCT FROM j.task_json::jsonb->'Source'->'selector'OR b->>'textHash'IS DISTINCT FROM j.text_hash OR b->>'voiceGrantId'IS DISTINCT FROM j.voice_grant_id OR b->>'licenseProvenanceHash'IS DISTINCT FROM x.provenance_hash OR b->'asset'IS DISTINCT FROM v.reference_json OR b->'sourceManifest'IS DISTINCT FROM j.task_json::jsonb->'Source'->'sourceManifest'OR b->>'terminalContentHash'IS DISTINCT FROM z.content_hash OR v.lifecycle<>'ACTIVE'OR dreamecho_operations.player_media_voice_current(j.tenant_id,j.principal_id,j.region,j.instance_id,j.branch_id,j.voice_grant_id)IS NOT TRUE THEN RAISE EXCEPTION 'Exact positive sidecar/asset/source/terminal closure required' USING ERRCODE='23514';END IF;
 UPDATE dreamecho_operations.player_media_execution_jobs SET state='COMMITTED',task_version=task_version+1 WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND operation_id=j.operation_id;
 UPDATE dreamecho_operations.player_media_dispatches SET resolved_at=clock_timestamp()WHERE tenant_id=j.tenant_id AND principal_id=j.principal_id AND region=j.region AND operation_id=j.operation_id;RETURN NEW;
END $$;
CREATE TRIGGER player_media_sidecar_closed AFTER INSERT ON dreamecho_operations.player_media_sidecars FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_player_media_sidecar();

CREATE FUNCTION dreamecho_content.player_media_world_erasure_allowed(t text,p text,r text,o text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 WITH RECURSIVE roots(i,b,id)AS(SELECT d.world_source_json::jsonb->>'instanceId',d.world_source_json::jsonb->>'branchId',d.world_source_json::jsonb->'source'->>'sourceId'FROM dreamecho_content.generation_sources g JOIN dreamecho_content.generation_source_dependencies d ON(d.tenant_id,d.principal_id,d.region,d.child_source_id,d.child_revision)=(g.tenant_id,g.principal_id,g.region,g.source_id,g.source_revision)WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.operation_id=o AND d.parent_kind='world_delivery'),ancestors(i,b,id)AS(SELECT * FROM roots UNION SELECT a.i,a.b,d.parent_source_id::text FROM ancestors a JOIN dreamecho_memory.dependencies d ON d.tenant_id=t AND d.principal_id=p AND d.region=r AND d.instance_id=a.i AND d.branch_id=a.b AND d.child_source_id=a.id)
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r),false)AND EXISTS(SELECT 1 FROM ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=t AND s.principal_id=p AND s.region=r AND s.instance_id=a.i AND s.branch_id=a.b AND s.source_id=a.id WHERE dreamecho_operations.object_matches(a.i,a.b)AND s.lifecycle='ERASED');
$$;
CREATE FUNCTION dreamecho_content.erase_player_media_world_bodies()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.generation_sources%ROWTYPE;a jsonb;rev bigint;at_text text;erasure text;
BEGIN
 IF NEW.change_kind<>'ERASED'THEN RETURN NEW;END IF;
 FOR g IN SELECT s.* FROM dreamecho_content.generation_sources s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.body_state='AVAILABLE'AND dreamecho_content.player_media_world_erasure_allowed(s.tenant_id,s.principal_id,s.region,s.operation_id)ORDER BY s.source_id LOOP
  a:=jsonb_build_object('purpose','world_erasure','operationId',g.operation_id,'worker',NULL,'sessionEpoch',0,'authorizationVersion',0,'subjectExpiresAt','');PERFORM set_config('dreamecho.generation.actor',a::text,true);rev:=dreamecho_content.lock_generation_governance(g.tenant_id,g.principal_id,g.region,a,'EXCLUSIVE');at_text:=to_char(clock_timestamp()AT TIME ZONE'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"');erasure:='de_erasure_'||substr(encode(sha256(convert_to(g.source_id||':'||NEW.source_id,'UTF8')),'hex'),1,26);
  INSERT INTO dreamecho_content.generation_source_suppressions(tenant_id,principal_id,region,source_id,source_revision,erasure_id,content_hash,source_epoch,owner_governance_epoch,occurred_at_text)VALUES(g.tenant_id,g.principal_id,g.region,g.source_id,g.source_revision,erasure,g.content_hash,g.source_epoch+1,rev+1,at_text);
  UPDATE dreamecho_content.generation_sources SET body_json=NULL,body_state='ERASED',source_epoch=source_epoch+1,owner_governance_epoch=rev+1,erased_at_text=at_text WHERE tenant_id=g.tenant_id AND principal_id=g.principal_id AND region=g.region AND source_id=g.source_id AND source_revision=g.source_revision;
 END LOOP;RETURN NEW;
END $$;
CREATE TRIGGER player_media_world_erasure AFTER INSERT ON dreamecho_memory.source_changes FOR EACH ROW EXECUTE FUNCTION dreamecho_content.erase_player_media_world_bodies();

CREATE POLICY player_media_shared_capacity_count ON dreamecho_operations.player_media_dispatches FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY player_media_worker_discovery ON dreamecho_operations.player_media_execution_jobs FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND assigned_service_login::text=session_user::text AND dreamecho_operations.author_execution_login_safe(session_user,false));
CREATE POLICY player_media_discovery_registry ON dreamecho_operations.player_media_execution_authorizations FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text AND dreamecho_operations.author_execution_login_safe(session_user,false));
CREATE FUNCTION dreamecho_operations.discover_player_media(worker text,lim integer)RETURNS TABLE(tenant_id text,principal_id text,region text,instance_id text,branch_id text,operation_id text,task_id text,task_version bigint)LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT j.tenant_id::text,j.principal_id::text,j.region,j.instance_id::text,j.branch_id::text,j.operation_id::text,j.task_id::text,j.task_version::bigint FROM dreamecho_operations.player_media_execution_jobs j WHERE lim BETWEEN 1 AND 32 AND j.worker_id=worker AND j.assigned_service_login::text=session_user::text AND j.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND j.region=nullif(current_setting('dreamecho.region',true),'')AND dreamecho_operations.author_execution_login_safe(session_user,false)AND EXISTS(SELECT 1 FROM dreamecho_operations.player_media_execution_authorizations a WHERE a.tenant_id=j.tenant_id AND a.region=j.region AND a.worker_id=worker AND a.execution_login::text=session_user::text)AND j.state IN('PENDING','RECONCILING','LEASED')AND(j.lease_until IS NULL OR j.lease_until<=clock_timestamp())ORDER BY j.deadline_at,j.operation_id LIMIT lim;
$$;

CREATE TRIGGER player_media_sidecar_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.player_media_sidecars FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER player_media_origin_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.player_media_asset_origins FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER player_media_exclusion_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.player_media_exclusions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER player_media_dispatch_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.player_media_dispatches FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('resolved_at');
CREATE TRIGGER player_media_voice_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.player_media_voice_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('revoked_at');
CREATE UNIQUE INDEX player_media_one_active_cue ON dreamecho_operations.player_media_execution_jobs(tenant_id,principal_id,region,source_run_id,source_plan_id,dialogue_cue_id,delivery_hash,speaker_character_id)WHERE state<>'ABORTED';
GRANT UPDATE ON dreamecho_operations.player_media_execution_authorizations TO dreamecho_core;
CREATE POLICY player_media_registry_share_lock ON dreamecho_operations.player_media_execution_authorizations FOR UPDATE TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text)WITH CHECK(false);

CREATE FUNCTION dreamecho_operations.close_player_media_dependent_effect()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_TABLE_NAME='player_media_exclusions'THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z JOIN dreamecho_operations.player_media_execution_jobs j USING(tenant_id,principal_id,region,operation_id)WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id AND z.terminal_kind='aborted'AND z.creation_xid=NEW.creation_xid AND j.state='ABORTED'AND z.evidence_json::jsonb->'negative'->>'exclusionHash'=NEW.evidence_hash)THEN RAISE EXCEPTION 'Unconsumed exclusion must close the same original money/quota atomically' USING ERRCODE='23514';END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_terminal_receipts z JOIN dreamecho_operations.player_media_sidecars s USING(tenant_id,principal_id,region,operation_id)WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.operation_id=NEW.operation_id AND z.terminal_kind='committed'AND s.terminal_hash=z.content_hash AND s.body_json::jsonb->>'licenseProvenanceHash'=NEW.provenance_hash)THEN RAISE EXCEPTION 'Generated artifact must close actual positive funding and sidecar atomically' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER player_media_origin_closed AFTER INSERT ON dreamecho_operations.player_media_asset_origins DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_player_media_dependent_effect();
CREATE CONSTRAINT TRIGGER player_media_exclusion_closed AFTER INSERT ON dreamecho_operations.player_media_exclusions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_player_media_dependent_effect();

CREATE FUNCTION dreamecho_operations.guard_player_media_dispatch()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.player_media_execution_jobs%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;a jsonb:=NEW.authorization_json::jsonb;lim integer;used bigint;
BEGIN
 IF TG_OP='UPDATE'THEN
  IF pg_trigger_depth()<2 OR OLD.resolved_at IS NOT NULL OR NEW.resolved_at IS NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_sidecars s JOIN dreamecho_commerce.performance_terminal_receipts z USING(tenant_id,principal_id,region,operation_id)WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.operation_id=NEW.operation_id AND z.terminal_kind='committed'AND s.terminal_hash=z.content_hash)THEN RAISE EXCEPTION 'Physical occupancy resolves only from actual positive sidecar' USING ERRCODE='42501';END IF;RETURN NEW;
 END IF;
 IF TG_OP<>'INSERT'OR NEW.resolved_at IS NOT NULL THEN RAISE EXCEPTION 'Consumed original identity is immutable' USING ERRCODE='23514';END IF;
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 PERFORM dreamecho_operations.lock_player_media_generation(NEW.tenant_id,NEW.principal_id,NEW.region,j.instance_id,j.branch_id);
 PERFORM dreamecho_operations.player_media_worker_current(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,a->>'claimId',(a->>'leaseEpoch')::bigint,true);
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF j.recovery_only OR a->>'operationId'IS DISTINCT FROM NEW.operation_id OR a->>'providerCallId'IS DISTINCT FROM NEW.provider_call_id OR a->>'dispatchId'IS DISTINCT FROM NEW.dispatch_id OR a->>'attemptId'IS DISTINCT FROM NEW.attempt_id OR a->>'providerIdempotencyKey'IS DISTINCT FROM NEW.provider_idempotency_key OR a->>'requestHash'IS DISTINCT FROM NEW.request_hash OR a->>'configurationHash'IS DISTINCT FROM NEW.configuration_hash OR a->>'physicalBindingHash'IS DISTINCT FROM NEW.physical_binding_hash OR a->>'admissionContentHash'IS DISTINCT FROM ad.content_hash OR a->>'taskHash'IS DISTINCT FROM j.task_hash OR(a->>'executionFence')::bigint IS DISTINCT FROM c.fence OR(a->>'controlVersion')::bigint IS DISTINCT FROM c.control_version OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL OR NEW.expires_at<=clock_timestamp()OR NEW.expires_at>least(j.lease_until,j.deadline_at)OR NEW.provider_call_id!~'^de_providercall_[0-9a-hjkmnp-tv-z]{26}$'OR NEW.dispatch_id!~'^de_dispatch_[0-9a-hjkmnp-tv-z]{26}$'OR NEW.attempt_id!~'^de_routeattempt_[0-9a-hjkmnp-tv-z]{26}$'OR NEW.provider_idempotency_key!~'^media-once-[0-9a-hjkmnp-tv-z]{26}$'OR EXISTS(SELECT 1 FROM dreamecho_operations.player_media_exclusions x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.operation_id=NEW.operation_id)OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_execution_authorizations x JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(x.tenant_id,x.region,x.deployment_id,x.deployment_revision)JOIN dreamecho_operations.performance_circuit_controls h ON(h.tenant_id,h.region,h.deployment_id)=(d.tenant_id,d.region,d.deployment_id)AND h.capability='chat_tts'WHERE x.tenant_id=NEW.tenant_id AND x.region=NEW.region AND x.authorization_id=j.authorization_id AND x.revision=j.authorization_revision AND x.authorization_id=a->>'authorizationId' AND x.revision=(a->>'authorizationRevision')::bigint AND x.provider_identity=a->>'providerIdentity' AND x.provider_model_key=a->>'providerModelKey' AND x.provider_profile_key=a->>'providerProfileKey' AND x.configuration_hash=NEW.configuration_hash AND x.physical_binding_hash=NEW.physical_binding_hash AND x.active AND x.is_current AND x.valid_until>clock_timestamp()AND d.active AND d.is_current AND h.state='closed')THEN RAISE EXCEPTION 'Exact current unconsumed original TTS dispatch required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.performance_quote_source_rows(NEW.tenant_id,NEW.principal_id,NEW.region,'PLAYER',j.instance_id,j.branch_id,ad.admission_json::jsonb->'binding'->'task');
 SELECT max_in_flight INTO lim FROM dreamecho_operations.provider_physical_roots WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND physical_binding_hash=NEW.physical_binding_hash FOR UPDATE;used:=dreamecho_operations.player_text_physical_in_flight(NEW.tenant_id,NEW.region,NEW.physical_binding_hash);IF lim IS NULL OR used IS NULL OR used>=lim THEN RAISE EXCEPTION 'Shared actual physical root exhausted' USING ERRCODE='55000';END IF;
 NEW.consumed_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER player_media_dispatch_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.player_media_dispatches FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_dispatch();

CREATE FUNCTION dreamecho_operations.guard_player_media_asset_origin()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE expected jsonb;until timestamptz;v dreamecho_asset.media_versions%ROWTYPE;l dreamecho_asset.media_licenses%ROWTYPE;
BEGIN
 SELECT e.evidence_json,e.valid_until INTO expected,until FROM dreamecho_operations.player_media_asset_evidence(NEW.origin_json::jsonb)e;
 SELECT * INTO v FROM dreamecho_asset.media_versions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND asset_id=NEW.asset_id AND asset_version=NEW.asset_version;
 SELECT * INTO l FROM dreamecho_asset.media_licenses WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND license_id=NEW.license_id AND license_version=NEW.license_version;
 IF v.asset_id IS NULL OR l.license_id IS NULL OR NEW.operation_id IS DISTINCT FROM NEW.origin_json::jsonb->>'operationId'OR NEW.voice_grant_id IS DISTINCT FROM NEW.origin_json::jsonb->>'voiceGrantId'OR NEW.provenance_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(expected))OR NEW.license_version IS DISTINCT FROM NEW.provenance_hash OR l.evidence::jsonb IS DISTINCT FROM expected OR l.valid_until>until OR v.license_id<>l.license_id OR v.license_version<>l.license_version OR v.content_hash IS DISTINCT FROM expected->>'assetContentHash'OR v.object_version_id IS DISTINCT FROM NEW.origin_json::jsonb->'stage'->'object'->>'ObjectVersionID'OR v.source_id IS DISTINCT FROM NEW.origin_json::jsonb->>'sourceId'OR v.source_revision IS DISTINCT FROM(NEW.origin_json::jsonb->>'sourceRevision')::bigint THEN RAISE EXCEPTION 'Exact Core derivative projection with real licensor/reviewer provenance required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_media_asset_origin_guard BEFORE INSERT ON dreamecho_operations.player_media_asset_origins FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_asset_origin();

CREATE FUNCTION dreamecho_operations.guard_player_media_exclusion()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.performance_operation_controls%ROWTYPE;
BEGIN
 PERFORM dreamecho_operations.player_media_worker_current(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,NEW.claim_id,NEW.lease_epoch,false);
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id FOR UPDATE;
 IF EXISTS(SELECT 1 FROM dreamecho_operations.player_media_execution_jobs j WHERE j.tenant_id=NEW.tenant_id AND j.principal_id=NEW.principal_id AND j.region=NEW.region AND j.operation_id=NEW.operation_id AND j.recovery_only)OR c.control_version<>NEW.control_version OR c.fence<>NEW.fence OR c.authority_generation<>NEW.authority_generation OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL OR EXISTS(SELECT 1 FROM dreamecho_operations.player_media_dispatches d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.operation_id=NEW.operation_id)OR EXISTS(SELECT 1 FROM dreamecho_operations.performance_route_attempts a WHERE a.tenant_id=NEW.tenant_id AND a.principal_id=NEW.principal_id AND a.region=NEW.region AND a.operation_id=NEW.operation_id)OR NEW.evidence_json::jsonb IS DISTINCT FROM jsonb_build_object('kind','dreamecho.player_media.exclusion.v1','operationId',NEW.operation_id,'claimId',NEW.claim_id,'leaseEpoch',NEW.lease_epoch,'controlVersion',c.control_version,'closedFence',c.fence,'nextFence',c.fence+1,'authorityGeneration',c.authority_generation,'reason',NEW.reason)THEN RAISE EXCEPTION 'Original unconsumed exact fence exclusion required' USING ERRCODE='42501';END IF;NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER player_media_exclusion_guard BEFORE INSERT ON dreamecho_operations.player_media_exclusions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_exclusion();

-- No data bodies or registry credentials are granted to Runtime/discovery.
CREATE TABLE dreamecho_operations.player_media_stages(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 identity_hash dreamecho_identity.digest NOT NULL,object_version_id text NOT NULL CHECK(object_version_id~'^media_[0-9a-f]{64}$'),content_hash dreamecho_identity.digest NOT NULL,record_json text NOT NULL CHECK(octet_length(record_json)BETWEEN 2 AND 16384),
 physical_state text NOT NULL CHECK(physical_state IN('RETAINED','ERASE_PENDING','ERASED')),acknowledged_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),UNIQUE(object_version_id),FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.player_media_dispatches,
 CHECK((physical_state='ERASED')=(acknowledged_at IS NOT NULL)),CHECK(object_version_id='media_'||substr(identity_hash,8))
);
ALTER TABLE dreamecho_operations.player_media_stages ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.player_media_stages FORCE ROW LEVEL SECURITY;
CREATE POLICY player_media_stage_owner ON dreamecho_operations.player_media_stages TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY player_media_stage_discovery ON dreamecho_operations.player_media_stages FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.player_media_execution_jobs j WHERE j.tenant_id=player_media_stages.tenant_id AND j.principal_id=player_media_stages.principal_id AND j.region=player_media_stages.region AND j.operation_id=player_media_stages.operation_id AND j.assigned_service_login::text=session_user::text));
GRANT SELECT,INSERT,UPDATE ON dreamecho_operations.player_media_stages TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.record_player_media_stage(t text,p text,r text,o text,claim text,lease bigint,rec jsonb)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ob jsonb;old_record jsonb;
BEGIN
 PERFORM dreamecho_operations.player_media_worker_current(t,p,r,o,claim,lease,false);SELECT observation_json::jsonb INTO ob FROM dreamecho_operations.player_media_observations WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF ob->>'state'IS DISTINCT FROM'complete'OR ob->>'responseHash'IS DISTINCT FROM rec->>'contentHash'OR(ob->>'responseBytes')::bigint IS DISTINCT FROM(rec->>'byteSize')::bigint OR rec->>'objectVersionId'IS DISTINCT FROM'media_'||substr(rec->>'identityHash',8)OR(rec->>'durationMs')::bigint NOT BETWEEN 1 AND 120000 THEN RAISE EXCEPTION 'Actual verified byte observation required for durable stage intent' USING ERRCODE='42501';END IF;
 SELECT record_json::jsonb INTO old_record FROM dreamecho_operations.player_media_stages WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
 IF FOUND THEN IF old_record IS DISTINCT FROM rec THEN RAISE EXCEPTION 'Original stage identity conflict' USING ERRCODE='23514';END IF;RETURN;END IF;
 INSERT INTO dreamecho_operations.player_media_stages(tenant_id,principal_id,region,operation_id,identity_hash,object_version_id,content_hash,record_json,physical_state)VALUES(t,p,r,o,rec->>'identityHash',rec->>'objectVersionId',rec->>'contentHash',dreamecho_operations.routing_jcs_value(rec),CASE WHEN dreamecho_content.player_media_world_erasure_allowed(t,p,r,o)THEN'ERASE_PENDING'ELSE'RETAINED'END);
END $$;
CREATE FUNCTION dreamecho_operations.mark_player_media_stage_erasure()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.change_kind='ERASED'THEN UPDATE dreamecho_operations.player_media_stages s SET physical_state='ERASE_PENDING'FROM dreamecho_operations.player_media_execution_jobs j WHERE(s.tenant_id,s.principal_id,s.region,s.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)AND j.tenant_id=NEW.tenant_id AND j.principal_id=NEW.principal_id AND j.region=NEW.region AND j.instance_id=NEW.instance_id AND j.branch_id=NEW.branch_id AND s.physical_state='RETAINED'AND dreamecho_content.player_media_world_erasure_allowed(j.tenant_id,j.principal_id,j.region,j.operation_id);END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_media_stage_erasure AFTER INSERT ON dreamecho_memory.source_changes FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.mark_player_media_stage_erasure();
CREATE FUNCTION dreamecho_operations.pending_player_media_erasure(worker text,lim integer)RETURNS TABLE(tenant_id text,principal_id text,region text,instance_id text,branch_id text,operation_id text,record_json text)LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT j.tenant_id::text,j.principal_id::text,j.region,j.instance_id::text,j.branch_id::text,j.operation_id::text,s.record_json FROM dreamecho_operations.player_media_stages s JOIN dreamecho_operations.player_media_execution_jobs j USING(tenant_id,principal_id,region,operation_id)WHERE lim BETWEEN 1 AND 32 AND s.physical_state='ERASE_PENDING'AND j.worker_id=worker AND j.assigned_service_login::text=session_user::text AND j.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND j.region=nullif(current_setting('dreamecho.region',true),'')AND dreamecho_operations.author_execution_login_safe(session_user,false)ORDER BY j.operation_id LIMIT lim;
$$;
CREATE FUNCTION dreamecho_operations.ack_player_media_erasure(t text,p text,r text,o text,obj text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.player_media_execution_jobs%ROWTYPE;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF j.assigned_service_login::text IS DISTINCT FROM session_user::text OR NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(j.instance_id,j.branch_id),false)OR dreamecho_content.player_media_world_erasure_allowed(t,p,r,o)IS NOT TRUE THEN RAISE EXCEPTION 'Original assigned service and actual erased source required' USING ERRCODE='42501';END IF;
 UPDATE dreamecho_operations.player_media_stages SET physical_state='ERASED',acknowledged_at=clock_timestamp()WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o AND object_version_id=obj AND physical_state='ERASE_PENDING';
 UPDATE dreamecho_asset.media_erasures e SET physical_state='ERASED',acknowledged_at=clock_timestamp()FROM dreamecho_operations.player_media_asset_origins x WHERE(e.tenant_id,e.principal_id,e.region,e.asset_id,e.asset_version)=(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)AND x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.operation_id=o AND e.object_version_id=obj AND e.physical_state='PENDING';
END $$;
CREATE TRIGGER player_media_stage_identity BEFORE UPDATE OR DELETE ON dreamecho_operations.player_media_stages FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('physical_state','acknowledged_at');
CREATE FUNCTION dreamecho_operations.guard_player_media_stage_state()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF(OLD.physical_state='ERASED'AND to_jsonb(NEW)IS DISTINCT FROM to_jsonb(OLD))OR(NEW.physical_state='RETAINED'AND OLD.physical_state<>'RETAINED')OR(NEW.physical_state='ERASED'AND OLD.physical_state<>'ERASE_PENDING')OR dreamecho_content.player_media_world_erasure_allowed(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)IS NOT TRUE THEN RAISE EXCEPTION 'Real irreversible source erasure transition required' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE TRIGGER player_media_stage_state BEFORE UPDATE ON dreamecho_operations.player_media_stages FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_stage_state();

DO $media_acl$DECLARE f record;BEGIN
 FOR f IN SELECT p.oid::regprocedure signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE(n.nspname IN('dreamecho_operations','dreamecho_content')AND(p.proname LIKE '%player_media%'OR p.proname='register_player_media_voice'))OR(n.nspname='dreamecho_commerce'AND p.proname IN('require_player_media_actor','performance_quote_source_rows_before_player_media','performance_quote_source_rows'))LOOP EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);END LOOP;
END $media_acl$;
RESET ROLE;

