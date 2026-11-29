-- Reviewed supplier-built-in voices. No sample asset, fake World source,
-- replacement wallet, new provider dispatch, or relaxation of the old sample
-- licensor=reviewer CHECK. Assembled with precise existing function replacements.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_asset.provider_builtin_voice_reviewers(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 label text NOT NULL CHECK(length(label)BETWEEN 1 AND 80),accept_license_review boolean NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),session_epoch dreamecho_identity.safe_counter NOT NULL,authorization_version dreamecho_identity.safe_counter NOT NULL,
 valid_until timestamptz NOT NULL,PRIMARY KEY(tenant_id,principal_id,region),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals
);
CREATE TABLE dreamecho_asset.provider_builtin_voice_reviewer_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,command_id dreamecho_identity.opaque_id NOT NULL,
 request_fingerprint dreamecho_identity.digest NOT NULL,receipt_json jsonb NOT NULL,PRIMARY KEY(tenant_id,principal_id,region,command_id),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals
);
CREATE TABLE dreamecho_asset.provider_builtin_voice_submissions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 submission_id dreamecho_identity.opaque_id NOT NULL CHECK(submission_id~'^de_voicesubmission_[0-9a-hjkmnp-tv-z]{26}$'),reviewer_principal_id dreamecho_identity.opaque_id NOT NULL,
 source_session_epoch dreamecho_identity.safe_counter NOT NULL,source_authorization_version dreamecho_identity.safe_counter NOT NULL,
 metadata_json jsonb NOT NULL,submission_hash dreamecho_identity.digest NOT NULL,license_text_hash dreamecho_identity.digest NOT NULL,license_valid_until timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(tenant_id,principal_id,region,submission_id),
 FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,reviewer_principal_id,region)REFERENCES dreamecho_identity.principals,CHECK(principal_id<>reviewer_principal_id)
);
CREATE TABLE dreamecho_asset.provider_builtin_voice_submission_bodies(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,submission_id dreamecho_identity.opaque_id NOT NULL,
 license_text text CHECK(license_text IS NULL OR octet_length(license_text)BETWEEN 1 AND 32768),
 PRIMARY KEY(tenant_id,principal_id,region,submission_id),FOREIGN KEY(tenant_id,principal_id,region,submission_id)REFERENCES dreamecho_asset.provider_builtin_voice_submissions
);
CREATE TABLE dreamecho_asset.provider_builtin_voice_submission_states(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,submission_id dreamecho_identity.opaque_id NOT NULL,
 state text NOT NULL CHECK(state IN('PENDING','APPROVED','REJECTED','WITHDRAWN','ERASED')),
 PRIMARY KEY(tenant_id,principal_id,region,submission_id),FOREIGN KEY(tenant_id,principal_id,region,submission_id)REFERENCES dreamecho_asset.provider_builtin_voice_submissions
);
CREATE TABLE dreamecho_asset.provider_builtin_voice_catalog(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 catalog_voice_id dreamecho_identity.opaque_id NOT NULL CHECK(catalog_voice_id~'^de_voicecatalog_[0-9a-hjkmnp-tv-z]{26}$'),revision dreamecho_identity.safe_counter NOT NULL CHECK(revision=1),
 submission_id dreamecho_identity.opaque_id NOT NULL,reviewer_principal_id dreamecho_identity.opaque_id NOT NULL,review_id dreamecho_identity.opaque_id NOT NULL,
 license_owner_session_epoch dreamecho_identity.safe_counter NOT NULL,license_owner_authorization_version dreamecho_identity.safe_counter NOT NULL,
 reviewer_session_epoch dreamecho_identity.safe_counter NOT NULL,reviewer_authorization_version dreamecho_identity.safe_counter NOT NULL,
 authorization_id dreamecho_identity.opaque_id NOT NULL,authorization_revision dreamecho_identity.safe_counter NOT NULL,
 display_name text NOT NULL,locale text NOT NULL,provider_identity text NOT NULL CHECK(provider_identity~'^http-speech:[0-9a-f]{64}$'),provider_profile_key text NOT NULL,provider_model_key text NOT NULL,provider_voice_key text NOT NULL,
 license_id dreamecho_identity.opaque_id NOT NULL,license_version dreamecho_identity.digest NOT NULL,origin_json text NOT NULL,origin_hash dreamecho_identity.digest NOT NULL,review_note text NOT NULL CHECK(octet_length(review_note)BETWEEN 1 AND 4096),review_evidence_hash dreamecho_identity.digest NOT NULL,
 valid_until timestamptz NOT NULL,PRIMARY KEY(tenant_id,region,catalog_voice_id,revision),
 UNIQUE(tenant_id,principal_id,region,license_id,license_version),UNIQUE(tenant_id,principal_id,region,submission_id),
 FOREIGN KEY(tenant_id,principal_id,region,submission_id)REFERENCES dreamecho_asset.provider_builtin_voice_submissions,
 FOREIGN KEY(tenant_id,reviewer_principal_id,region)REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,region,authorization_id,authorization_revision)REFERENCES dreamecho_operations.player_media_execution_authorizations,
 CHECK(principal_id<>reviewer_principal_id),CHECK(origin_hash=dreamecho_commerce.performance_account_raw_hash(origin_json)),CHECK(license_version=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(origin_json::jsonb-'licenseVersion')))
);
CREATE TABLE dreamecho_asset.provider_builtin_voice_controls(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,catalog_voice_id dreamecho_identity.opaque_id NOT NULL,revision dreamecho_identity.safe_counter NOT NULL,
 revoked_at timestamptz,erase_requested_at timestamptz,
 PRIMARY KEY(tenant_id,region,catalog_voice_id,revision),FOREIGN KEY(tenant_id,region,catalog_voice_id,revision)REFERENCES dreamecho_asset.provider_builtin_voice_catalog
);
CREATE TABLE dreamecho_asset.provider_builtin_voice_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,command_id dreamecho_identity.opaque_id NOT NULL,
 command_kind text NOT NULL CHECK(command_kind IN('submit','review','lifecycle')),request_fingerprint dreamecho_identity.digest NOT NULL,receipt_json jsonb NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,command_id),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals
);
CREATE TABLE dreamecho_asset.provider_builtin_voice_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 voice_grant_id dreamecho_identity.opaque_id NOT NULL CHECK(voice_grant_id~'^de_voicegrant_[0-9a-hjkmnp-tv-z]{26}$'),command_id dreamecho_identity.opaque_id NOT NULL,request_fingerprint dreamecho_identity.digest NOT NULL,
 catalog_voice_id dreamecho_identity.opaque_id NOT NULL,catalog_revision dreamecho_identity.safe_counter NOT NULL,character_id dreamecho_identity.opaque_id NOT NULL,
 source_json jsonb NOT NULL,world_delivery_json jsonb NOT NULL,origin_json text NOT NULL,provenance_hash dreamecho_identity.digest NOT NULL,valid_until timestamptz NOT NULL,receipt_json jsonb NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id),UNIQUE(tenant_id,principal_id,region,command_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.branches,
 FOREIGN KEY(tenant_id,region,catalog_voice_id,catalog_revision)REFERENCES dreamecho_asset.provider_builtin_voice_catalog,
 CHECK(provenance_hash=dreamecho_commerce.performance_account_raw_hash(origin_json))
);
-- Exact common projection plus a closed real origin. The old physical table,
-- its sample/source/Content FKs and its licensor=reviewer CHECK remain intact.
CREATE TABLE dreamecho_operations.player_media_voice_references(LIKE dreamecho_operations.player_media_voice_grants INCLUDING DEFAULTS);
ALTER TABLE dreamecho_operations.player_media_voice_references
 ALTER COLUMN content_grant_id DROP NOT NULL,ALTER COLUMN source_asset_id DROP NOT NULL,ALTER COLUMN source_asset_version DROP NOT NULL,ALTER COLUMN source_asset_hash DROP NOT NULL,
 ADD COLUMN origin_kind text NOT NULL CHECK(origin_kind IN('licensed_sample','provider_builtin')),
 ADD COLUMN sample_voice_grant_id dreamecho_identity.opaque_id,ADD COLUMN builtin_voice_grant_id dreamecho_identity.opaque_id,
 ADD PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id),
 ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,sample_voice_grant_id)REFERENCES dreamecho_operations.player_media_voice_grants,
 ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,builtin_voice_grant_id)REFERENCES dreamecho_asset.provider_builtin_voice_bindings,
 ADD CHECK((origin_kind='licensed_sample'AND sample_voice_grant_id=voice_grant_id AND builtin_voice_grant_id IS NULL AND content_grant_id IS NOT NULL AND source_asset_id IS NOT NULL AND source_asset_version IS NOT NULL AND source_asset_hash IS NOT NULL AND licensor_principal_id=reviewer_principal_id)
 OR(origin_kind='provider_builtin'AND builtin_voice_grant_id=voice_grant_id AND sample_voice_grant_id IS NULL AND content_grant_id IS NULL AND source_asset_id IS NULL AND source_asset_version IS NULL AND source_asset_hash IS NULL AND licensor_principal_id<>reviewer_principal_id));
CREATE VIEW dreamecho_operations.player_media_voice_projection WITH(security_invoker=true)AS
 SELECT tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id,licensor_principal_id,content_grant_id,character_id,source_asset_id,source_asset_version,source_asset_hash,provider_voice_key,provider_profile_key,license_id,license_version,provenance_hash,reviewer_principal_id,reviewer_session_epoch,reviewer_authorization_version,review_evidence_hash,grant_json,valid_until,revoked_at FROM dreamecho_operations.player_media_voice_references;

CREATE TABLE dreamecho_operations.provider_builtin_voice_erasure_targets(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,
 catalog_voice_id dreamecho_identity.opaque_id NOT NULL,catalog_revision dreamecho_identity.safe_counter NOT NULL,
 physical_state text NOT NULL CHECK(physical_state IN('PENDING','TOMBSTONED','NOT_CREATED')),identity_hash dreamecho_identity.digest,object_version_id text,acknowledged_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_operations.player_media_execution_jobs,
 FOREIGN KEY(tenant_id,region,catalog_voice_id,catalog_revision)REFERENCES dreamecho_asset.provider_builtin_voice_catalog,
 CHECK((physical_state='PENDING')=(acknowledged_at IS NULL)),CHECK(physical_state<>'TOMBSTONED'OR(identity_hash IS NOT NULL AND object_version_id='media_'||substr(identity_hash,8)))
);

-- All new source bodies remain private. Explicit review tickets and explicit
-- published reviewer profiles authorize narrow metadata access, not source
-- impersonation or a Runtime database role.
DO $builtin_base_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['provider_builtin_voice_reviewers','provider_builtin_voice_reviewer_commands','provider_builtin_voice_submissions','provider_builtin_voice_submission_bodies','provider_builtin_voice_submission_states','provider_builtin_voice_commands','provider_builtin_voice_bindings']LOOP
  EXECUTE format('ALTER TABLE dreamecho_asset.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_asset.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY builtin_owner ON dreamecho_asset.%I TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 END LOOP;
 ALTER TABLE dreamecho_asset.provider_builtin_voice_catalog ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_asset.provider_builtin_voice_catalog FORCE ROW LEVEL SECURITY;
 ALTER TABLE dreamecho_asset.provider_builtin_voice_controls ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_asset.provider_builtin_voice_controls FORCE ROW LEVEL SECURITY;
 ALTER TABLE dreamecho_operations.player_media_voice_references ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.player_media_voice_references FORCE ROW LEVEL SECURITY;
 ALTER TABLE dreamecho_operations.provider_builtin_voice_erasure_targets ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.provider_builtin_voice_erasure_targets FORCE ROW LEVEL SECURITY;
 CREATE POLICY builtin_voice_reference_reader ON dreamecho_operations.player_media_voice_references TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)OR dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)OR dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));
 CREATE POLICY builtin_voice_reference_core ON dreamecho_operations.player_media_voice_references FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
 CREATE POLICY builtin_voice_reference_lock ON dreamecho_operations.player_media_voice_references FOR UPDATE TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(false);
 CREATE POLICY builtin_erasure_owner ON dreamecho_operations.provider_builtin_voice_erasure_targets TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
END $builtin_base_rls$;
GRANT SELECT,UPDATE(voice_grant_id)ON dreamecho_operations.player_media_voice_references,dreamecho_operations.player_media_voice_projection TO dreamecho_core;
CREATE TRIGGER builtin_reference_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.player_media_voice_references FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
DO $builtin_immutable$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['provider_builtin_voice_reviewer_commands','provider_builtin_voice_submissions','provider_builtin_voice_catalog','provider_builtin_voice_commands','provider_builtin_voice_bindings']LOOP EXECUTE format('CREATE TRIGGER builtin_original_immutable BEFORE UPDATE OR DELETE ON dreamecho_asset.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);END LOOP;
END $builtin_immutable$;

CREATE POLICY builtin_reviewer_directory ON dreamecho_asset.provider_builtin_voice_reviewers FOR SELECT TO dreamecho_migration_owner USING(accept_license_review AND tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY builtin_reviewer_directory_lock ON dreamecho_asset.provider_builtin_voice_reviewers FOR UPDATE TO dreamecho_migration_owner USING(accept_license_review AND tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''))WITH CHECK(false);
CREATE POLICY builtin_appointed_reviewer ON dreamecho_asset.provider_builtin_voice_submissions FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));
CREATE POLICY builtin_review_body ON dreamecho_asset.provider_builtin_voice_submission_bodies FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_submissions s WHERE(s.tenant_id,s.principal_id,s.region,s.submission_id)=(provider_builtin_voice_submission_bodies.tenant_id,provider_builtin_voice_submission_bodies.principal_id,provider_builtin_voice_submission_bodies.region,provider_builtin_voice_submission_bodies.submission_id)AND dreamecho_operations.context_matches(s.tenant_id,s.reviewer_principal_id,s.region)));
CREATE POLICY builtin_review_body_lock ON dreamecho_asset.provider_builtin_voice_submission_bodies FOR UPDATE TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_submissions s WHERE(s.tenant_id,s.principal_id,s.region,s.submission_id)=(provider_builtin_voice_submission_bodies.tenant_id,provider_builtin_voice_submission_bodies.principal_id,provider_builtin_voice_submission_bodies.region,provider_builtin_voice_submission_bodies.submission_id)AND dreamecho_operations.context_matches(s.tenant_id,s.reviewer_principal_id,s.region)))WITH CHECK(license_text IS NULL AND EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_submission_states s WHERE(s.tenant_id,s.principal_id,s.region,s.submission_id)=(provider_builtin_voice_submission_bodies.tenant_id,provider_builtin_voice_submission_bodies.principal_id,provider_builtin_voice_submission_bodies.region,provider_builtin_voice_submission_bodies.submission_id)AND s.state='ERASED'));
CREATE POLICY builtin_review_state ON dreamecho_asset.provider_builtin_voice_submission_states TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_submissions s WHERE(s.tenant_id,s.principal_id,s.region,s.submission_id)=(provider_builtin_voice_submission_states.tenant_id,provider_builtin_voice_submission_states.principal_id,provider_builtin_voice_submission_states.region,provider_builtin_voice_submission_states.submission_id)AND dreamecho_operations.context_matches(s.tenant_id,s.reviewer_principal_id,s.region)))WITH CHECK(EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_submissions s WHERE(s.tenant_id,s.principal_id,s.region,s.submission_id)=(provider_builtin_voice_submission_states.tenant_id,provider_builtin_voice_submission_states.principal_id,provider_builtin_voice_submission_states.region,provider_builtin_voice_submission_states.submission_id)AND dreamecho_operations.context_matches(s.tenant_id,s.reviewer_principal_id,s.region)));
-- Only approved, explicitly tenant-licensed metadata is in this catalogue.
-- Neither Core clients nor viewers get a direct table grant or private terms.
CREATE POLICY builtin_published_catalog ON dreamecho_asset.provider_builtin_voice_catalog FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY builtin_published_catalog_lock ON dreamecho_asset.provider_builtin_voice_catalog FOR UPDATE TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''))WITH CHECK(false);
CREATE POLICY builtin_catalog_publisher ON dreamecho_asset.provider_builtin_voice_catalog FOR INSERT TO dreamecho_migration_owner WITH CHECK(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));
CREATE POLICY builtin_published_control ON dreamecho_asset.provider_builtin_voice_controls FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY builtin_published_control_lock ON dreamecho_asset.provider_builtin_voice_controls FOR UPDATE TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''))WITH CHECK(false);
CREATE POLICY builtin_control_publisher ON dreamecho_asset.provider_builtin_voice_controls TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_catalog c WHERE(c.tenant_id,c.region,c.catalog_voice_id,c.revision)=(provider_builtin_voice_controls.tenant_id,provider_builtin_voice_controls.region,provider_builtin_voice_controls.catalog_voice_id,provider_builtin_voice_controls.revision)AND(dreamecho_operations.context_matches(c.tenant_id,c.principal_id,c.region)OR dreamecho_operations.context_matches(c.tenant_id,c.reviewer_principal_id,c.region))))WITH CHECK(EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_catalog c WHERE(c.tenant_id,c.region,c.catalog_voice_id,c.revision)=(provider_builtin_voice_controls.tenant_id,provider_builtin_voice_controls.region,provider_builtin_voice_controls.catalog_voice_id,provider_builtin_voice_controls.revision)AND(dreamecho_operations.context_matches(c.tenant_id,c.principal_id,c.region)OR dreamecho_operations.context_matches(c.tenant_id,c.reviewer_principal_id,c.region))));

CREATE FUNCTION dreamecho_asset.provider_builtin_identity_visible(t text,p text,r text)RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r),false)
 OR EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_reviewers v WHERE(v.tenant_id,v.principal_id,v.region)=(t,p,r)AND v.accept_license_review AND v.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND v.region=nullif(current_setting('dreamecho.region',true),''))
 OR EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_submissions s WHERE(s.tenant_id,s.principal_id,s.region)=(t,p,r)AND dreamecho_operations.context_matches(s.tenant_id,s.reviewer_principal_id,s.region))
 OR EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_catalog c WHERE c.tenant_id=t AND c.region=r AND(p=c.principal_id OR p=c.reviewer_principal_id)AND c.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND c.region=nullif(current_setting('dreamecho.region',true),''));
$$;
CREATE POLICY builtin_identity_metadata ON dreamecho_identity.session_controls FOR SELECT TO dreamecho_migration_owner USING(dreamecho_asset.provider_builtin_identity_visible(tenant_id,principal_id,region));
CREATE POLICY builtin_identity_metadata ON dreamecho_identity.memberships FOR SELECT TO dreamecho_migration_owner USING(dreamecho_asset.provider_builtin_identity_visible(tenant_id,principal_id,region));
-- Metadata locks only, no identity mutation. The owner already has column
-- privileges; these exact USING predicates permit only witnessed source rows.
CREATE POLICY builtin_identity_lock ON dreamecho_identity.session_controls FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_asset.provider_builtin_identity_visible(tenant_id,principal_id,region))WITH CHECK(false);
CREATE POLICY builtin_identity_lock ON dreamecho_identity.memberships FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_asset.provider_builtin_identity_visible(tenant_id,principal_id,region))WITH CHECK(false);

CREATE FUNCTION dreamecho_asset.require_provider_builtin_actor(t text,p text,r text,role_name_arg text,a jsonb)RETURNS timestamptz LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE expiry timestamptz;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR role_name_arg IS NULL OR role_name_arg NOT IN('AUTHOR','OPERATOR','PLAYER')OR a->>'role'IS DISTINCT FROM role_name_arg OR dreamecho_commerce.performance_account_closed(a,ARRAY['role','sessionEpoch','authorizationVersion','subjectExpiresAt'])IS NOT TRUE OR jsonb_typeof(a->'subjectExpiresAt')IS DISTINCT FROM'string'OR(a->>'subjectExpiresAt')::timestamptz<=clock_timestamp()THEN RAISE EXCEPTION 'Actual current voice-workflow subject required' USING ERRCODE='42501';END IF;
 PERFORM m.valid_until FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.principal_id,c.region)=(t,p,r)AND c.active AND c.session_epoch=(a->>'sessionEpoch')::bigint AND c.authorization_version=(a->>'authorizationVersion')::bigint AND m.authorization_version=c.authorization_version AND m.role_name=role_name_arg AND m.valid_until>clock_timestamp()FOR SHARE OF c,m;
 SELECT max(m.valid_until)INTO expiry FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.principal_id,c.region)=(t,p,r)AND c.active AND c.session_epoch=(a->>'sessionEpoch')::bigint AND c.authorization_version=(a->>'authorizationVersion')::bigint AND m.authorization_version=c.authorization_version AND m.role_name=role_name_arg AND m.valid_until>clock_timestamp();
 IF expiry IS NULL OR(a->>'subjectExpiresAt')::timestamptz>expiry THEN RAISE EXCEPTION 'Current actual subject epochs, role and membership expiry required' USING ERRCODE='42501';END IF;
 RETURN expiry;
END $$;
CREATE POLICY builtin_binding_licensor_metadata ON dreamecho_asset.provider_builtin_voice_bindings FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_catalog c WHERE(c.tenant_id,c.region,c.catalog_voice_id,c.revision)=(provider_builtin_voice_bindings.tenant_id,provider_builtin_voice_bindings.region,provider_builtin_voice_bindings.catalog_voice_id,provider_builtin_voice_bindings.catalog_revision)AND(dreamecho_operations.context_matches(c.tenant_id,c.principal_id,c.region)OR dreamecho_operations.context_matches(c.tenant_id,c.reviewer_principal_id,c.region))));
CREATE FUNCTION dreamecho_operations.provider_builtin_erasure_publisher(t text,p text,r text,o text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_bindings b JOIN dreamecho_asset.provider_builtin_voice_catalog c ON(c.tenant_id,c.region,c.catalog_voice_id,c.revision)=(b.tenant_id,b.region,b.catalog_voice_id,b.catalog_revision)JOIN dreamecho_operations.player_media_execution_jobs j ON(j.tenant_id,j.principal_id,j.region,j.instance_id,j.branch_id,j.voice_grant_id)=(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.voice_grant_id)WHERE(j.tenant_id,j.principal_id,j.region,j.operation_id)=(t,p,r,o)AND(dreamecho_operations.context_matches(c.tenant_id,c.principal_id,c.region)OR dreamecho_operations.context_matches(c.tenant_id,c.reviewer_principal_id,c.region)));
$$;
CREATE POLICY builtin_job_licensor_metadata ON dreamecho_operations.player_media_execution_jobs FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_bindings b JOIN dreamecho_asset.provider_builtin_voice_catalog c ON(c.tenant_id,c.region,c.catalog_voice_id,c.revision)=(b.tenant_id,b.region,b.catalog_voice_id,b.catalog_revision)WHERE(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.voice_grant_id)=(player_media_execution_jobs.tenant_id,player_media_execution_jobs.principal_id,player_media_execution_jobs.region,player_media_execution_jobs.instance_id,player_media_execution_jobs.branch_id,player_media_execution_jobs.voice_grant_id)AND(dreamecho_operations.context_matches(c.tenant_id,c.principal_id,c.region)OR dreamecho_operations.context_matches(c.tenant_id,c.reviewer_principal_id,c.region))));
CREATE POLICY builtin_erasure_publisher ON dreamecho_operations.provider_builtin_voice_erasure_targets TO dreamecho_migration_owner USING(dreamecho_operations.provider_builtin_erasure_publisher(tenant_id,principal_id,region,operation_id))WITH CHECK(dreamecho_operations.provider_builtin_erasure_publisher(tenant_id,principal_id,region,operation_id));
CREATE POLICY builtin_stage_licensor ON dreamecho_operations.player_media_stages TO dreamecho_migration_owner USING(dreamecho_operations.provider_builtin_erasure_publisher(tenant_id,principal_id,region,operation_id))WITH CHECK(dreamecho_operations.provider_builtin_erasure_publisher(tenant_id,principal_id,region,operation_id));
CREATE POLICY builtin_asset_origin_licensor ON dreamecho_operations.player_media_asset_origins FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.provider_builtin_erasure_publisher(tenant_id,principal_id,region,operation_id));
CREATE FUNCTION dreamecho_asset.provider_builtin_asset_erasure_publisher(t text,p text,r text,id text,ver bigint)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_asset_origins x WHERE(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)=(t,p,r,id,ver)AND dreamecho_operations.provider_builtin_erasure_publisher(t,p,r,x.operation_id));
$$;
CREATE POLICY builtin_derivative_version_publisher ON dreamecho_asset.media_versions TO dreamecho_migration_owner USING(dreamecho_asset.provider_builtin_asset_erasure_publisher(tenant_id,principal_id,region,asset_id,asset_version))WITH CHECK(dreamecho_asset.provider_builtin_asset_erasure_publisher(tenant_id,principal_id,region,asset_id,asset_version));
CREATE POLICY builtin_derivative_erasure_publisher ON dreamecho_asset.media_erasures TO dreamecho_migration_owner USING(dreamecho_asset.provider_builtin_asset_erasure_publisher(tenant_id,principal_id,region,asset_id,asset_version))WITH CHECK(dreamecho_asset.provider_builtin_asset_erasure_publisher(tenant_id,principal_id,region,asset_id,asset_version));
CREATE FUNCTION dreamecho_asset.change_provider_builtin_voice(t text,p text,r text,q jsonb,a jsonb,fp text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old dreamecho_asset.provider_builtin_voice_commands%ROWTYPE;s dreamecho_asset.provider_builtin_voice_submissions%ROWTYPE;c dreamecho_asset.provider_builtin_voice_catalog%ROWTYPE;result jsonb;now_at timestamptz:=clock_timestamp();
BEGIN
 IF a->>'role'NOT IN('AUTHOR','OPERATOR')THEN RAISE EXCEPTION 'Actual licensor or appointed operator required' USING ERRCODE='42501';END IF;PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,a->>'role',a);
 IF fp IS DISTINCT FROM dreamecho_asset.provider_builtin_request_hash('dreamecho.provider_builtin_voice.lifecycle.v1',q)THEN RAISE EXCEPTION 'Exact lifecycle fingerprint required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('builtin-command:'||t||':'||p||':'||r||':'||(q->>'commandId'),0));
 SELECT * INTO old FROM dreamecho_asset.provider_builtin_voice_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,q->>'commandId');
 IF old.command_id IS NOT NULL THEN IF old.command_kind<>'lifecycle'OR old.request_fingerprint IS DISTINCT FROM fp THEN RAISE EXCEPTION 'Voice lifecycle original conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;END IF;
 IF dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','commandId','submissionId','licenseOwnerPrincipalId','action'])IS NOT TRUE OR q->>'schemaVersion'IS DISTINCT FROM'1'OR q->>'action'NOT IN('withdraw','erase')OR NOT dreamecho_operations.routing_id(q->'commandId','operation')THEN RAISE EXCEPTION 'Closed voice lifecycle command required' USING ERRCODE='23514';END IF;
 SELECT * INTO s FROM dreamecho_asset.provider_builtin_voice_submissions WHERE(tenant_id,principal_id,region,submission_id)=(t,q->>'licenseOwnerPrincipalId',r,q->>'submissionId');
 IF s.submission_id IS NULL OR NOT((a->>'role'='AUTHOR'AND s.principal_id=p)OR(a->>'role'='OPERATOR'AND s.reviewer_principal_id=p AND s.principal_id<>p))THEN RAISE EXCEPTION 'Actual source owner or independently appointed reviewer required' USING ERRCODE='42501';END IF;
 UPDATE dreamecho_asset.provider_builtin_voice_submission_states SET state=CASE WHEN q->>'action'='erase'THEN'ERASED'ELSE CASE WHEN state='ERASED'THEN state ELSE'WITHDRAWN'END END WHERE(tenant_id,principal_id,region,submission_id)=(t,s.principal_id,r,s.submission_id);
 IF q->>'action'='erase'THEN UPDATE dreamecho_asset.provider_builtin_voice_submission_bodies SET license_text=NULL WHERE(tenant_id,principal_id,region,submission_id)=(t,s.principal_id,r,s.submission_id)AND license_text IS NOT NULL;END IF;
 FOR c IN SELECT * FROM dreamecho_asset.provider_builtin_voice_catalog WHERE(tenant_id,principal_id,region,submission_id)=(t,s.principal_id,r,s.submission_id)LOOP
  UPDATE dreamecho_asset.provider_builtin_voice_controls SET revoked_at=coalesce(revoked_at,now_at),erase_requested_at=CASE WHEN q->>'action'='erase'THEN coalesce(erase_requested_at,now_at)ELSE erase_requested_at END WHERE(tenant_id,region,catalog_voice_id,revision)=(t,r,c.catalog_voice_id,c.revision);
  IF q->>'action'='erase'THEN
   INSERT INTO dreamecho_operations.provider_builtin_voice_erasure_targets(tenant_id,principal_id,region,operation_id,catalog_voice_id,catalog_revision,physical_state)
   SELECT j.tenant_id,j.principal_id,j.region,j.operation_id,c.catalog_voice_id,c.revision,'PENDING'FROM dreamecho_operations.player_media_execution_jobs j JOIN dreamecho_asset.provider_builtin_voice_bindings b ON(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.voice_grant_id)=(j.tenant_id,j.principal_id,j.region,j.instance_id,j.branch_id,j.voice_grant_id)WHERE(b.tenant_id,b.region,b.catalog_voice_id,b.catalog_revision)=(t,r,c.catalog_voice_id,c.revision)ON CONFLICT(tenant_id,principal_id,region,operation_id)DO NOTHING;
   UPDATE dreamecho_operations.player_media_stages st SET physical_state='ERASE_PENDING'WHERE st.physical_state='RETAINED'AND EXISTS(SELECT 1 FROM dreamecho_operations.provider_builtin_voice_erasure_targets target WHERE(target.tenant_id,target.principal_id,target.region,target.operation_id)=(st.tenant_id,st.principal_id,st.region,st.operation_id)AND(target.tenant_id,target.region,target.catalog_voice_id,target.catalog_revision)=(t,r,c.catalog_voice_id,c.revision));
   UPDATE dreamecho_asset.media_versions v SET lifecycle='ERASED'WHERE v.lifecycle<>'ERASED'AND EXISTS(SELECT 1 FROM dreamecho_operations.player_media_asset_origins x JOIN dreamecho_operations.provider_builtin_voice_erasure_targets target USING(tenant_id,principal_id,region,operation_id)WHERE(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)=(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version)AND(target.tenant_id,target.region,target.catalog_voice_id,target.catalog_revision)=(t,r,c.catalog_voice_id,c.revision));
   INSERT INTO dreamecho_asset.media_erasures(tenant_id,principal_id,region,asset_id,asset_version,object_version_id,physical_state)
   SELECT v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version,v.object_version_id,'PENDING'FROM dreamecho_asset.media_versions v WHERE EXISTS(SELECT 1 FROM dreamecho_operations.player_media_asset_origins x JOIN dreamecho_operations.provider_builtin_voice_erasure_targets target USING(tenant_id,principal_id,region,operation_id)WHERE(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)=(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version)AND(target.tenant_id,target.region,target.catalog_voice_id,target.catalog_revision)=(t,r,c.catalog_voice_id,c.revision))ON CONFLICT DO NOTHING;
  END IF;
 END LOOP;
 result:=jsonb_build_object('schemaVersion','1','commandId',q->>'commandId','requestFingerprint',fp,'submissionId',s.submission_id,'state',CASE WHEN q->>'action'='erase'THEN'erasure_requested'ELSE'withdrawn'END,'origin',NULL,'physicalState',CASE WHEN q->>'action'='erase'THEN'PENDING'ELSE'NOT_REQUESTED'END,'createdAt',dreamecho_asset.provider_builtin_utc(now_at));
 INSERT INTO dreamecho_asset.provider_builtin_voice_commands VALUES(t,p,r,q->>'commandId','lifecycle',fp,result);RETURN result;
END $$;

CREATE FUNCTION dreamecho_asset.inspect_provider_builtin_voice(t text,p text,r text,q jsonb,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old dreamecho_asset.provider_builtin_voice_commands%ROWTYPE;
BEGIN
 IF a->>'role'NOT IN('AUTHOR','OPERATOR')THEN RAISE EXCEPTION 'Actual voice command actor required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,a->>'role',a);
 SELECT * INTO STRICT old FROM dreamecho_asset.provider_builtin_voice_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,q->>'commandId');
 IF old.request_fingerprint IS DISTINCT FROM q->>'requestFingerprint'THEN RAISE EXCEPTION 'Voice command original conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;
END $$;
CREATE FUNCTION dreamecho_asset.submit_provider_builtin_voice(t text,p text,r text,q jsonb,a jsonb,fp text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old dreamecho_asset.provider_builtin_voice_commands%ROWTYPE;reviewer dreamecho_asset.provider_builtin_voice_reviewers%ROWTYPE;source_hash text;terms_hash text;result jsonb;at_time timestamptz:=clock_timestamp();
BEGIN
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,'AUTHOR',a);
 IF fp IS DISTINCT FROM dreamecho_asset.provider_builtin_request_hash('dreamecho.provider_builtin_voice.submit.v1',q)THEN RAISE EXCEPTION 'Exact voice submission fingerprint required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('builtin-command:'||t||':'||p||':'||r||':'||(q->>'commandId'),0));
 SELECT * INTO old FROM dreamecho_asset.provider_builtin_voice_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,q->>'commandId');
 IF old.command_id IS NOT NULL THEN IF old.command_kind<>'submit'OR old.request_fingerprint IS DISTINCT FROM fp THEN RAISE EXCEPTION 'Voice submission original conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;END IF;
 IF dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','kind','commandId','submissionId','reviewerPrincipalId','displayName','locale','providerName','providerVoiceKey','providerLicenseKey','licenseIssuer','licenseText','rights','licenseValidUntil'])IS NOT TRUE
 OR q->>'schemaVersion'IS DISTINCT FROM'1'OR q->>'kind'IS DISTINCT FROM'provider_builtin'OR NOT dreamecho_operations.routing_id(q->'commandId','operation')OR NOT dreamecho_operations.routing_id(q->'submissionId','voicesubmission')OR NOT dreamecho_operations.routing_id(q->'reviewerPrincipalId','principal')OR q->>'reviewerPrincipalId'=p
 OR octet_length(q->>'displayName')NOT BETWEEN 1 AND 160 OR q->>'locale'!~'^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$'OR octet_length(q->>'providerName')NOT BETWEEN 1 AND 160 OR q->>'providerVoiceKey'!~'^[A-Za-z0-9_.:-]{1,128}$'OR octet_length(q->>'providerLicenseKey')NOT BETWEEN 1 AND 256 OR octet_length(q->>'licenseIssuer')NOT BETWEEN 1 AND 256 OR octet_length(q->>'licenseText')NOT BETWEEN 1 AND 32768 OR(q->>'licenseValidUntil')::timestamptz<=at_time
 OR q->'rights'IS DISTINCT FROM'{"deriveTTS":true,"outputPlayback":true,"tenantWorldDerivative":true,"revocableOutputs":true,"voiceClone":false}'::jsonb THEN RAISE EXCEPTION 'Explicit provider-built-in licence, real source text and limited rights required' USING ERRCODE='23514';END IF;
 SELECT * INTO reviewer FROM dreamecho_asset.provider_builtin_voice_reviewers WHERE(tenant_id,principal_id,region)=(t,q->>'reviewerPrincipalId',r)AND accept_license_review AND valid_until>clock_timestamp()FOR SHARE;
 IF reviewer.principal_id IS NULL OR dreamecho_asset.provider_builtin_subject_current(t,reviewer.principal_id,r,'OPERATOR',reviewer.session_epoch,reviewer.authorization_version)IS NOT TRUE THEN RAISE EXCEPTION 'Real independent opted-in current OPERATOR reviewer required' USING ERRCODE='42501';END IF;
 terms_hash:=dreamecho_commerce.performance_account_raw_hash(q->>'licenseText');
 source_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.asset.provider_builtin_voice.submission.v1','tenantId',t,'licenseOwnerPrincipalId',p,'region',r,'request',q,'sessionEpoch',a->'sessionEpoch','authorizationVersion',a->'authorizationVersion','licenseTextHash',terms_hash)));
 INSERT INTO dreamecho_asset.provider_builtin_voice_submissions VALUES(t,p,r,q->>'submissionId',reviewer.principal_id,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,q-'licenseText',source_hash,terms_hash,(q->>'licenseValidUntil')::timestamptz,at_time);
 INSERT INTO dreamecho_asset.provider_builtin_voice_submission_bodies VALUES(t,p,r,q->>'submissionId',q->>'licenseText');
 INSERT INTO dreamecho_asset.provider_builtin_voice_submission_states VALUES(t,p,r,q->>'submissionId','PENDING');
 result:=jsonb_build_object('schemaVersion','1','commandId',q->>'commandId','requestFingerprint',fp,'submissionId',q->>'submissionId','state','pending_review','origin',NULL,'physicalState','NOT_REQUESTED','createdAt',dreamecho_asset.provider_builtin_utc(at_time));
 INSERT INTO dreamecho_asset.provider_builtin_voice_commands VALUES(t,p,r,q->>'commandId','submit',fp,result);RETURN result;
END $$;

CREATE FUNCTION dreamecho_asset.list_provider_builtin_submissions(t text,p text,r text,review_queue boolean,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE result jsonb;
BEGIN
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,CASE WHEN review_queue THEN'OPERATOR'ELSE'AUTHOR'END,a);
 SELECT coalesce(jsonb_agg(x),'[]'::jsonb)INTO result FROM(SELECT jsonb_build_object('submissionId',s.submission_id,'licenseOwnerPrincipalId',s.principal_id,'reviewerPrincipalId',s.reviewer_principal_id,'displayName',s.metadata_json->>'displayName','locale',s.metadata_json->>'locale','submissionHash',s.submission_hash,'state',d.state,'validUntil',dreamecho_asset.provider_builtin_utc(s.license_valid_until))x
 FROM dreamecho_asset.provider_builtin_voice_submissions s JOIN dreamecho_asset.provider_builtin_voice_submission_states d USING(tenant_id,principal_id,region,submission_id)WHERE s.tenant_id=t AND s.region=r AND(CASE WHEN review_queue THEN s.reviewer_principal_id=p ELSE s.principal_id=p END)ORDER BY s.created_at DESC,s.submission_id LIMIT 65)rows;
 IF jsonb_array_length(result)>64 THEN RAISE EXCEPTION 'Complete voice submission list budget exceeded' USING ERRCODE='54000';END IF;RETURN result;
END $$;
CREATE FUNCTION dreamecho_asset.read_provider_builtin_review(t text,p text,r text,source_owner text,id text,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE s dreamecho_asset.provider_builtin_voice_submissions%ROWTYPE;body text;state_name text;now_at timestamptz:=clock_timestamp();until_at timestamptz;
BEGIN
 until_at:=least(now_at+interval'15 seconds',dreamecho_asset.require_provider_builtin_actor(t,p,r,'OPERATOR',a),(a->>'subjectExpiresAt')::timestamptz);
 SELECT * INTO s FROM dreamecho_asset.provider_builtin_voice_submissions WHERE(tenant_id,principal_id,region,submission_id,reviewer_principal_id)=(t,source_owner,r,id,p)AND principal_id<>p;
 IF s.submission_id IS NULL OR dreamecho_asset.provider_builtin_subject_current(t,source_owner,r,'AUTHOR',s.source_session_epoch,s.source_authorization_version)IS NOT TRUE THEN RAISE EXCEPTION 'Real source-owner consent and appointed independent reviewer required' USING ERRCODE='42501';END IF;
 SELECT license_text INTO body FROM dreamecho_asset.provider_builtin_voice_submission_bodies WHERE(tenant_id,principal_id,region,submission_id)=(t,source_owner,r,id);
 SELECT state INTO state_name FROM dreamecho_asset.provider_builtin_voice_submission_states WHERE(tenant_id,principal_id,region,submission_id)=(t,source_owner,r,id);
 IF body IS NULL OR state_name IN('WITHDRAWN','ERASED')OR dreamecho_commerce.performance_account_raw_hash(body)IS DISTINCT FROM s.license_text_hash THEN RAISE EXCEPTION 'Actual current private licence evidence unavailable' USING ERRCODE='42501';END IF;
 RETURN jsonb_build_object('schemaVersion','1','submission',s.metadata_json||jsonb_build_object('licenseText',body),'licenseOwnerPrincipalId',source_owner,'submissionHash',s.submission_hash,'licenseTextHash',s.license_text_hash,'state',state_name,'issuedAt',dreamecho_asset.provider_builtin_utc(now_at),'expiresAt',dreamecho_asset.provider_builtin_utc(until_at));
END $$;
CREATE POLICY builtin_review_runtime_metadata ON dreamecho_operations.player_media_execution_authorizations FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text);
CREATE POLICY builtin_review_runtime_lock ON dreamecho_operations.player_media_execution_authorizations FOR UPDATE TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text)WITH CHECK(false);
-- Existing C03 readers already use FOR SHARE. Preserve immutable registry
-- writes and grant only the identity column needed for those metadata locks.
GRANT UPDATE(authorization_id)ON dreamecho_operations.player_media_execution_authorizations TO dreamecho_core;
CREATE POLICY builtin_core_runtime_lock ON dreamecho_operations.player_media_execution_authorizations FOR UPDATE TO dreamecho_core USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND execution_login::text=session_user::text)WITH CHECK(false);
CREATE FUNCTION dreamecho_asset.list_provider_builtin_review_backends(t text,p text,r text,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE result jsonb;
BEGIN
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,'OPERATOR',a);
 SELECT coalesce(jsonb_agg(x),'[]'::jsonb)INTO result FROM(SELECT jsonb_build_object('authorizationId',v.authorization_id,'authorizationRevision',v.revision,'providerIdentity',v.provider_identity,'providerProfileKey',v.provider_profile_key,'providerModelKey',v.provider_model_key,'validUntil',dreamecho_asset.provider_builtin_utc(v.valid_until))x FROM dreamecho_operations.player_media_execution_authorizations v JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(v.tenant_id,v.region,v.deployment_id,v.deployment_revision)
 WHERE v.tenant_id=t AND v.region=r AND v.execution_login::text=session_user::text AND v.is_current AND v.active AND v.valid_until>clock_timestamp()AND d.is_current AND d.active AND'chat_tts'=ANY(d.capabilities)ORDER BY v.logical_model_key,v.authorization_id LIMIT 65)rows;
 IF jsonb_array_length(result)>64 THEN RAISE EXCEPTION 'Complete authorized backend list budget exceeded' USING ERRCODE='54000';END IF;RETURN result;
END $$;
CREATE FUNCTION dreamecho_asset.review_provider_builtin_voice(t text,p text,r text,q jsonb,a jsonb,fp text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old dreamecho_asset.provider_builtin_voice_commands%ROWTYPE;s dreamecho_asset.provider_builtin_voice_submissions%ROWTYPE;state_name text;provider dreamecho_operations.player_media_execution_authorizations%ROWTYPE;body text;until_at timestamptz;owner_until timestamptz;reviewer_until timestamptz;review_hash text;origin jsonb;origin_text text;origin_hash text;catalog_id text;review_id text;license_key text;result jsonb;now_at timestamptz:=clock_timestamp();
BEGIN
 reviewer_until:=dreamecho_asset.require_provider_builtin_actor(t,p,r,'OPERATOR',a);
 IF fp IS DISTINCT FROM dreamecho_asset.provider_builtin_request_hash('dreamecho.provider_builtin_voice.review.v1',q)THEN RAISE EXCEPTION 'Exact review command fingerprint required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('builtin-command:'||t||':'||p||':'||r||':'||(q->>'commandId'),0));
 SELECT * INTO old FROM dreamecho_asset.provider_builtin_voice_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,q->>'commandId');
 IF old.command_id IS NOT NULL THEN IF old.command_kind<>'review'OR old.request_fingerprint IS DISTINCT FROM fp THEN RAISE EXCEPTION 'Voice review original conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;END IF;
 IF dreamecho_commerce.performance_account_closed(q,CASE WHEN q->>'decision'='approve'THEN ARRAY['schemaVersion','commandId','submissionId','licenseOwnerPrincipalId','expectedSubmissionHash','decision','authorizationId','authorizationRevision','reviewNote','validUntil']ELSE ARRAY['schemaVersion','commandId','submissionId','licenseOwnerPrincipalId','expectedSubmissionHash','decision','reviewNote','validUntil']END)IS NOT TRUE OR q->>'schemaVersion'IS DISTINCT FROM'1'OR NOT dreamecho_operations.routing_id(q->'commandId','operation')OR q->>'decision'NOT IN('approve','reject')OR q->>'licenseOwnerPrincipalId'=p OR octet_length(q->>'reviewNote')NOT BETWEEN 1 AND 4096 OR(q->>'validUntil')::timestamptz<=now_at THEN RAISE EXCEPTION 'Actual independent closed licence review required' USING ERRCODE='23514';END IF;
 SELECT * INTO s FROM dreamecho_asset.provider_builtin_voice_submissions WHERE(tenant_id,principal_id,region,submission_id,reviewer_principal_id)=(t,q->>'licenseOwnerPrincipalId',r,q->>'submissionId',p);
 IF s.submission_id IS NULL OR s.submission_hash IS DISTINCT FROM q->>'expectedSubmissionHash'THEN RAISE EXCEPTION 'Actual unchanged appointed source submission required' USING ERRCODE='42501';END IF;
 owner_until:=dreamecho_asset.provider_builtin_subject_until(t,s.principal_id,r,'AUTHOR',s.source_session_epoch,s.source_authorization_version);
 IF owner_until IS NULL THEN RAISE EXCEPTION 'Current real author consent expired or revoked' USING ERRCODE='42501';END IF;
 SELECT state INTO state_name FROM dreamecho_asset.provider_builtin_voice_submission_states WHERE(tenant_id,principal_id,region,submission_id)=(t,s.principal_id,r,s.submission_id)FOR UPDATE;
 SELECT license_text INTO body FROM dreamecho_asset.provider_builtin_voice_submission_bodies WHERE(tenant_id,principal_id,region,submission_id)=(t,s.principal_id,r,s.submission_id)FOR SHARE;
 IF state_name IS DISTINCT FROM'PENDING'OR body IS NULL OR dreamecho_commerce.performance_account_raw_hash(body)IS DISTINCT FROM s.license_text_hash OR s.license_valid_until<=now_at THEN RAISE EXCEPTION 'Current unreviewed actual licence bytes required' USING ERRCODE='42501';END IF;
 IF q->>'decision'='approve'THEN
  SELECT * INTO provider FROM dreamecho_operations.player_media_execution_authorizations WHERE tenant_id=t AND region=r AND authorization_id=q->>'authorizationId'AND revision=(q->>'authorizationRevision')::bigint AND is_current AND active AND execution_login::text=session_user::text AND valid_until>clock_timestamp();
  IF provider.authorization_id IS NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_provider_deployments d WHERE(d.tenant_id,d.region,d.deployment_id,d.revision)=(t,r,provider.deployment_id,provider.deployment_revision)AND d.is_current AND d.active AND'chat_tts'=ANY(d.capabilities))THEN RAISE EXCEPTION 'Existing real authorized TTS backend required; author cannot assign a private provider' USING ERRCODE='42501';END IF;
  until_at:=least(s.license_valid_until,(q->>'validUntil')::timestamptz,owner_until,reviewer_until);catalog_id:='de_voicecatalog_'||substring(q->>'commandId'FROM length('de_operation_')+1);review_id:='de_voicereview_'||substring(q->>'commandId'FROM length('de_operation_')+1);license_key:='de_license_'||substring(s.submission_id FROM length('de_voicesubmission_')+1);
  review_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.provider_builtin_voice.review_evidence.v1','reviewerPrincipalId',p,'sessionEpoch',a->'sessionEpoch','authorizationVersion',a->'authorizationVersion','submissionHash',s.submission_hash,'licenseTextHash',s.license_text_hash,'decision',q,'providerIdentity',provider.provider_identity,'providerProfileKey',provider.provider_profile_key,'providerModelKey',provider.provider_model_key)));
  origin:=jsonb_build_object('kind','provider_builtin','catalogVoiceId',catalog_id,'catalogRevision',1,'submissionId',s.submission_id,'submissionHash',s.submission_hash,'licenseOwnerPrincipalId',s.principal_id,'reviewerPrincipalId',p,'reviewId',review_id,'reviewEvidenceHash',review_hash,'licenseId',license_key,'licenseTextHash',s.license_text_hash,'providerIdentity',provider.provider_identity,'providerProfileKey',provider.provider_profile_key,'providerModelKey',provider.provider_model_key,'providerVoiceKey',s.metadata_json->>'providerVoiceKey','rights',s.metadata_json->'rights','validUntil',dreamecho_asset.provider_builtin_utc(until_at));
  -- Version binds the non-self-referential source node; origin_hash binds the
  -- complete versioned origin, including that independently defined version.
  origin_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(origin));origin:=origin||jsonb_build_object('licenseVersion',origin_hash);origin_text:=dreamecho_operations.routing_jcs_value(origin);
  INSERT INTO dreamecho_asset.provider_builtin_voice_catalog(tenant_id,principal_id,region,catalog_voice_id,revision,submission_id,reviewer_principal_id,review_id,license_owner_session_epoch,license_owner_authorization_version,reviewer_session_epoch,reviewer_authorization_version,authorization_id,authorization_revision,display_name,locale,provider_identity,provider_profile_key,provider_model_key,provider_voice_key,license_id,license_version,origin_json,origin_hash,review_note,review_evidence_hash,valid_until)
  VALUES(t,s.principal_id,r,catalog_id,1,s.submission_id,p,review_id,s.source_session_epoch,s.source_authorization_version,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,provider.authorization_id,provider.revision,s.metadata_json->>'displayName',s.metadata_json->>'locale',provider.provider_identity,provider.provider_profile_key,provider.provider_model_key,s.metadata_json->>'providerVoiceKey',license_key,origin_hash,origin_text,dreamecho_commerce.performance_account_raw_hash(origin_text),q->>'reviewNote',review_hash,until_at);
  INSERT INTO dreamecho_asset.provider_builtin_voice_controls VALUES(t,r,catalog_id,1,NULL,NULL);
 END IF;
 UPDATE dreamecho_asset.provider_builtin_voice_submission_states SET state=CASE WHEN q->>'decision'='approve'THEN'APPROVED'ELSE'REJECTED'END WHERE(tenant_id,principal_id,region,submission_id)=(t,s.principal_id,r,s.submission_id);
 result:=jsonb_build_object('schemaVersion','1','commandId',q->>'commandId','requestFingerprint',fp,'submissionId',s.submission_id,'state',CASE WHEN q->>'decision'='approve'THEN'approved'ELSE'rejected'END,'origin',origin,'physicalState','NOT_REQUESTED','createdAt',dreamecho_asset.provider_builtin_utc(now_at));
 INSERT INTO dreamecho_asset.provider_builtin_voice_commands VALUES(t,p,r,q->>'commandId','review',fp,result);RETURN result;
END $$;
CREATE FUNCTION dreamecho_asset.provider_builtin_subject_until(t text,p text,r text,role_name_arg text,e bigint,v bigint)RETURNS timestamptz LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE expiry timestamptz;
BEGIN
 PERFORM m.valid_until FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.principal_id,c.region,c.session_epoch,c.authorization_version,m.role_name)=(t,p,r,e,v,role_name_arg)AND c.active AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp()FOR SHARE OF c,m;
 SELECT max(m.valid_until)INTO expiry FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.principal_id,c.region,c.session_epoch,c.authorization_version,m.role_name)=(t,p,r,e,v,role_name_arg)AND c.active AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp();RETURN expiry;
END $$;
CREATE FUNCTION dreamecho_asset.provider_builtin_subject_current(t text,p text,r text,role_name_arg text,e bigint,v bigint)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT dreamecho_asset.provider_builtin_subject_until(t,p,r,role_name_arg,e,v)>clock_timestamp();
$$;
CREATE FUNCTION dreamecho_asset.provider_builtin_utc(v timestamptz)RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
 SELECT dreamecho_operations.routing_ns_timestamp(extract(epoch FROM v)*1000000000);
$$;
CREATE FUNCTION dreamecho_asset.provider_builtin_request_hash(k text,q jsonb)RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
 SELECT dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind',k,'request',q)));
$$;
CREATE FUNCTION dreamecho_asset.register_provider_builtin_reviewer(t text,p text,r text,q jsonb,a jsonb,fp text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old dreamecho_asset.provider_builtin_voice_reviewer_commands%ROWTYPE;current_revision bigint;expiry timestamptz;result jsonb;
BEGIN
 expiry:=dreamecho_asset.require_provider_builtin_actor(t,p,r,'OPERATOR',a);
 IF dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','commandId','label','acceptLicenseReview','validUntil'])IS NOT TRUE OR q->>'schemaVersion'IS DISTINCT FROM'1'OR NOT dreamecho_operations.routing_id(q->'commandId','operation')OR jsonb_typeof(q->'acceptLicenseReview')IS DISTINCT FROM'boolean'OR octet_length(q->>'label')NOT BETWEEN 1 AND 80 OR(q->>'validUntil')::timestamptz<=clock_timestamp()OR fp IS DISTINCT FROM dreamecho_asset.provider_builtin_request_hash('dreamecho.provider_builtin_voice.reviewer.v1',q)THEN RAISE EXCEPTION 'Closed explicit reviewer publication required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('builtin-reviewer:'||t||':'||p||':'||r,0));
 SELECT * INTO old FROM dreamecho_asset.provider_builtin_voice_reviewer_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,q->>'commandId');
 IF old.command_id IS NOT NULL THEN IF old.request_fingerprint IS DISTINCT FROM fp THEN RAISE EXCEPTION 'Reviewer original conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;END IF;
 SELECT revision INTO current_revision FROM dreamecho_asset.provider_builtin_voice_reviewers WHERE(tenant_id,principal_id,region)=(t,p,r)FOR UPDATE;
 current_revision:=coalesce(current_revision,0)+1;expiry:=least(expiry,(q->>'validUntil')::timestamptz);
 INSERT INTO dreamecho_asset.provider_builtin_voice_reviewers(tenant_id,principal_id,region,label,accept_license_review,revision,session_epoch,authorization_version,valid_until)VALUES(t,p,r,q->>'label',(q->>'acceptLicenseReview')::boolean,current_revision,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,expiry)ON CONFLICT(tenant_id,principal_id,region)DO UPDATE SET label=excluded.label,accept_license_review=excluded.accept_license_review,revision=excluded.revision,session_epoch=excluded.session_epoch,authorization_version=excluded.authorization_version,valid_until=excluded.valid_until;
 result:=jsonb_build_object('schemaVersion','1','commandId',q->>'commandId','requestFingerprint',fp,'reviewer',jsonb_build_object('reviewerPrincipalId',p,'label',q->>'label','revision',current_revision,'validUntil',dreamecho_asset.provider_builtin_utc(expiry)));
 INSERT INTO dreamecho_asset.provider_builtin_voice_reviewer_commands VALUES(t,p,r,q->>'commandId',fp,result);RETURN result;
END $$;
CREATE FUNCTION dreamecho_asset.inspect_provider_builtin_reviewer(t text,p text,r text,q jsonb,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old dreamecho_asset.provider_builtin_voice_reviewer_commands%ROWTYPE;
BEGIN
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,'OPERATOR',a);
 SELECT * INTO STRICT old FROM dreamecho_asset.provider_builtin_voice_reviewer_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,q->>'commandId');IF old.request_fingerprint IS DISTINCT FROM q->>'requestFingerprint'THEN RAISE EXCEPTION 'Reviewer original conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;
END $$;
CREATE FUNCTION dreamecho_asset.list_provider_builtin_reviewers(t text,p text,r text,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE result jsonb;
BEGIN
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,'AUTHOR',a);
 SELECT coalesce(jsonb_agg(x),'[]'::jsonb)INTO result FROM(SELECT jsonb_build_object('reviewerPrincipalId',v.principal_id,'label',v.label,'revision',v.revision,'validUntil',dreamecho_asset.provider_builtin_utc(v.valid_until))x FROM dreamecho_asset.provider_builtin_voice_reviewers v WHERE v.tenant_id=t AND v.region=r AND v.principal_id<>p AND v.accept_license_review AND v.valid_until>clock_timestamp()AND dreamecho_asset.provider_builtin_subject_current(t,v.principal_id,r,'OPERATOR',v.session_epoch,v.authorization_version)ORDER BY v.principal_id LIMIT 65)s;
 IF jsonb_array_length(result)>64 THEN RAISE EXCEPTION 'Complete reviewer directory budget exceeded' USING ERRCODE='54000';END IF;RETURN result;
END $$;

CREATE FUNCTION dreamecho_asset.provider_builtin_effective_until(t text,r text,id text,rev bigint)RETURNS timestamptz LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_asset.provider_builtin_voice_catalog%ROWTYPE;control dreamecho_asset.provider_builtin_voice_controls%ROWTYPE;owner_until timestamptz;reviewer_until timestamptz;
BEGIN
 IF t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN RETURN NULL;END IF;
 SELECT * INTO c FROM dreamecho_asset.provider_builtin_voice_catalog WHERE(tenant_id,region,catalog_voice_id,revision)=(t,r,id,rev);IF NOT FOUND THEN RETURN NULL;END IF;
 -- Retain the real issuer/reviewer rows before licence controls. Both roles
 -- and their actual expiries are required; no client subject is substituted.
 IF c.principal_id<c.reviewer_principal_id THEN
  owner_until:=dreamecho_asset.provider_builtin_subject_until(t,c.principal_id,r,'AUTHOR',c.license_owner_session_epoch,c.license_owner_authorization_version);
  reviewer_until:=dreamecho_asset.provider_builtin_subject_until(t,c.reviewer_principal_id,r,'OPERATOR',c.reviewer_session_epoch,c.reviewer_authorization_version);
 ELSE
  reviewer_until:=dreamecho_asset.provider_builtin_subject_until(t,c.reviewer_principal_id,r,'OPERATOR',c.reviewer_session_epoch,c.reviewer_authorization_version);
  owner_until:=dreamecho_asset.provider_builtin_subject_until(t,c.principal_id,r,'AUTHOR',c.license_owner_session_epoch,c.license_owner_authorization_version);
 END IF;
 IF owner_until IS NULL OR reviewer_until IS NULL THEN RETURN NULL;END IF;
 SELECT * INTO control FROM dreamecho_asset.provider_builtin_voice_controls WHERE(tenant_id,region,catalog_voice_id,revision)=(t,r,id,rev)FOR SHARE;
 IF control.catalog_voice_id IS NULL OR control.revoked_at IS NOT NULL OR control.erase_requested_at IS NOT NULL OR c.valid_until<=clock_timestamp()THEN RETURN NULL;END IF;
 RETURN least(c.valid_until,owner_until,reviewer_until);
END $$;
CREATE FUNCTION dreamecho_asset.provider_builtin_public_origin(c dreamecho_asset.provider_builtin_voice_catalog,expiry timestamptz)RETURNS jsonb LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('kind','provider_builtin','catalogVoiceId',c.catalog_voice_id,'catalogRevision',c.revision,'licenseProvenanceHash',c.origin_hash,'validUntil',dreamecho_asset.provider_builtin_utc(expiry));
$$;
CREATE FUNCTION dreamecho_asset.require_provider_builtin_witness(t text,p text,r text,w jsonb)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 -- Memory/certificate/body validation is performed by the repository under
 -- Core's viewer RLS and by Core's current committed-cue authority on both
 -- sides of this publication. This definer port receives only that witness.
 IF dreamecho_commerce.performance_account_closed(w,ARRAY['Scope','Source','Locale','WorldDelivery','ValidUntil'])IS NOT TRUE
 OR w->'Scope'IS DISTINCT FROM jsonb_build_object('TenantID',t,'PrincipalID',p,'Region',r,'InstanceID',w->'WorldDelivery'->>'instanceId','BranchID',w->'WorldDelivery'->>'branchId')
 OR dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(w->'WorldDelivery'->>'instanceId',w->'WorldDelivery'->>'branchId')IS NOT TRUE OR(w->>'ValidUntil')::timestamptz<=clock_timestamp()
 OR w->'Source'IS DISTINCT FROM jsonb_build_object('sourceRunId',w->'WorldDelivery'->>'sourceRunId','planId',w->'WorldDelivery'->>'planId','deliveryHash',w->'WorldDelivery'->>'deliveryHash','dialogueCueId',w->'WorldDelivery'->>'approvedCueId','speakerCharacterId',w->'WorldDelivery'->>'speakerCharacterId')THEN RAISE EXCEPTION 'Exact Core-certified committed cue and actual viewer World scope required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_asset.list_provider_builtin_catalog(t text,p text,r text,w jsonb,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_asset.provider_builtin_voice_catalog%ROWTYPE;expiry timestamptz;result jsonb:='[]'::jsonb;examined integer:=0;
BEGIN
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,'PLAYER',a);PERFORM dreamecho_asset.require_provider_builtin_witness(t,p,r,w);
 FOR c IN SELECT * FROM dreamecho_asset.provider_builtin_voice_catalog WHERE tenant_id=t AND region=r AND(locale=w->>'Locale'OR locale='mul')ORDER BY display_name,catalog_voice_id LIMIT 65 LOOP
  examined:=examined+1;IF examined>64 THEN RAISE EXCEPTION 'Complete licensed voice source budget exceeded' USING ERRCODE='54000';END IF;
  expiry:=dreamecho_asset.provider_builtin_effective_until(t,r,c.catalog_voice_id,c.revision);
  IF expiry IS NULL OR expiry<=clock_timestamp()THEN CONTINUE;END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_execution_authorizations v JOIN dreamecho_operations.performance_provider_deployments d ON(d.tenant_id,d.region,d.deployment_id,d.revision)=(v.tenant_id,v.region,v.deployment_id,v.deployment_revision)JOIN dreamecho_operations.performance_circuit_controls h ON(h.tenant_id,h.region,h.deployment_id)=(d.tenant_id,d.region,d.deployment_id)AND h.capability='chat_tts'
  WHERE v.tenant_id=t AND v.region=r AND v.execution_login::text=session_user::text AND v.provider_identity=c.provider_identity AND v.provider_profile_key=c.provider_profile_key AND v.provider_model_key=c.provider_model_key AND v.is_current AND v.active AND v.valid_until>clock_timestamp()AND d.is_current AND d.active AND'chat_tts'=ANY(d.capabilities)AND h.state='closed')THEN CONTINUE;END IF;
  result:=result||jsonb_build_array(jsonb_build_object('catalogVoiceId',c.catalog_voice_id,'catalogRevision',c.revision,'displayName',c.display_name,'locale',c.locale,'origin',dreamecho_asset.provider_builtin_public_origin(c,expiry)));
 END LOOP;
 IF jsonb_array_length(result)>64 THEN RAISE EXCEPTION 'Complete licensed voice catalogue budget exceeded' USING ERRCODE='54000';END IF;RETURN result;
END $$;

CREATE FUNCTION dreamecho_operations.guard_player_media_voice_reference()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE sample dreamecho_operations.player_media_voice_grants%ROWTYPE;binding dreamecho_asset.provider_builtin_voice_bindings%ROWTYPE;c dreamecho_asset.provider_builtin_voice_catalog%ROWTYPE;
BEGIN
 IF NEW.origin_kind='licensed_sample'THEN
  SELECT * INTO sample FROM dreamecho_operations.player_media_voice_grants WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.voice_grant_id);
  IF sample.voice_grant_id IS NULL OR(to_jsonb(NEW)-ARRAY['origin_kind','sample_voice_grant_id','builtin_voice_grant_id'])IS DISTINCT FROM to_jsonb(sample)THEN RAISE EXCEPTION 'Exact real legacy sample grant required' USING ERRCODE='23514';END IF;
 ELSE
  SELECT * INTO binding FROM dreamecho_asset.provider_builtin_voice_bindings WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.voice_grant_id);
  SELECT * INTO c FROM dreamecho_asset.provider_builtin_voice_catalog WHERE(tenant_id,region,catalog_voice_id,revision)=(binding.tenant_id,binding.region,binding.catalog_voice_id,binding.catalog_revision);
  IF binding.voice_grant_id IS NULL OR c.catalog_voice_id IS NULL OR(NEW.licensor_principal_id,NEW.reviewer_principal_id,NEW.character_id,NEW.provider_voice_key,NEW.provider_profile_key,NEW.license_id,NEW.license_version,NEW.provenance_hash,NEW.grant_json)IS DISTINCT FROM(c.principal_id,c.reviewer_principal_id,binding.character_id,c.provider_voice_key,c.provider_profile_key,c.license_id,c.license_version,binding.provenance_hash,binding.origin_json)OR NEW.valid_until IS DISTINCT FROM binding.valid_until OR NEW.review_evidence_hash IS DISTINCT FROM c.review_evidence_hash OR NEW.reviewer_session_epoch IS DISTINCT FROM c.reviewer_session_epoch OR NEW.reviewer_authorization_version IS DISTINCT FROM c.reviewer_authorization_version THEN RAISE EXCEPTION 'Exact real reviewed built-in origin and explicit viewer binding required' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER builtin_reference_exact BEFORE INSERT ON dreamecho_operations.player_media_voice_references FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_player_media_voice_reference();
CREATE FUNCTION dreamecho_operations.capture_player_media_sample_reference()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_operations.player_media_voice_references SELECT NEW.*,'licensed_sample',NEW.voice_grant_id,NULL;RETURN NEW;
END $$;
CREATE TRIGGER builtin_capture_legacy_sample AFTER INSERT ON dreamecho_operations.player_media_voice_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.capture_player_media_sample_reference();
-- Preserve already-published legacy grants, including revoked originals. The
-- old world/grant/source uniqueness and CHECK remain on the original table.
CREATE POLICY builtin_reference_migration ON dreamecho_operations.player_media_voice_references FOR INSERT TO dreamecho_migration_owner WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
CREATE POLICY builtin_sample_migration ON dreamecho_operations.player_media_voice_grants FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin());
INSERT INTO dreamecho_operations.player_media_voice_references SELECT v.*,'licensed_sample',v.voice_grant_id,NULL FROM dreamecho_operations.player_media_voice_grants v;
DROP POLICY builtin_reference_migration ON dreamecho_operations.player_media_voice_references;DROP POLICY builtin_sample_migration ON dreamecho_operations.player_media_voice_grants;
DO $builtin_job_reference$
DECLARE x record;
BEGIN
 FOR x IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_operations.player_media_execution_jobs'::regclass AND confrelid='dreamecho_operations.player_media_voice_grants'::regclass LOOP EXECUTE format('ALTER TABLE dreamecho_operations.player_media_execution_jobs DROP CONSTRAINT %I',x.conname);END LOOP;
 ALTER TABLE dreamecho_operations.player_media_execution_jobs ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)REFERENCES dreamecho_operations.player_media_voice_references;
END $builtin_job_reference$;

CREATE FUNCTION dreamecho_operations.player_media_builtin_license_current(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE binding dreamecho_asset.provider_builtin_voice_bindings%ROWTYPE;expiry timestamptz;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RETURN false;END IF;
 SELECT * INTO binding FROM dreamecho_asset.provider_builtin_voice_bindings WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(t,p,r,i,b,id);
 IF binding.voice_grant_id IS NULL OR binding.valid_until<=clock_timestamp()THEN RETURN false;END IF;
 expiry:=dreamecho_asset.provider_builtin_effective_until(t,r,binding.catalog_voice_id,binding.catalog_revision);RETURN coalesce(expiry>clock_timestamp(),false);
END $$;
CREATE FUNCTION dreamecho_operations.player_media_builtin_world_delivery(t text,p text,r text,i text,b text,id text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE evidence jsonb;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RETURN NULL;END IF;
 SELECT world_delivery_json INTO evidence FROM dreamecho_asset.provider_builtin_voice_bindings WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(t,p,r,i,b,id);RETURN evidence;
END $$;
CREATE FUNCTION dreamecho_operations.player_media_builtin_voice_current(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.player_media_builtin_license_current(t,p,r,i,b,id),false)AND dreamecho_content.player_media_world_delivery_current(t,p,r,dreamecho_operations.player_media_builtin_world_delivery(t,p,r,i,b,id));
$$;
CREATE FUNCTION dreamecho_operations.player_media_builtin_voice_expiry(t text,p text,r text,i text,b text,id text)RETURNS timestamptz LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE binding dreamecho_asset.provider_builtin_voice_bindings%ROWTYPE;expiry timestamptz;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RETURN NULL;END IF;
 SELECT * INTO binding FROM dreamecho_asset.provider_builtin_voice_bindings WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(t,p,r,i,b,id);IF NOT FOUND THEN RETURN NULL;END IF;
 expiry:=dreamecho_asset.provider_builtin_effective_until(t,r,binding.catalog_voice_id,binding.catalog_revision);IF expiry IS NULL THEN RETURN NULL;END IF;RETURN least(binding.valid_until,expiry);
END $$;
CREATE FUNCTION dreamecho_operations.player_media_voice_record(t text,p text,r text,i text,b text,id text)RETURNS SETOF dreamecho_operations.player_media_voice_grants LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE v dreamecho_operations.player_media_voice_grants%ROWTYPE;origin_ref dreamecho_operations.player_media_voice_references%ROWTYPE;expiry timestamptz;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RAISE EXCEPTION 'Actual voice viewer World scope required' USING ERRCODE='42501';END IF;
 SELECT * INTO origin_ref FROM dreamecho_operations.player_media_voice_references WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(t,p,r,i,b,id)FOR SHARE;
 IF origin_ref.voice_grant_id IS NULL OR dreamecho_operations.player_media_voice_current(t,p,r,i,b,id)IS NOT TRUE THEN RETURN;END IF;
 SELECT * INTO v FROM dreamecho_operations.player_media_voice_projection WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(t,p,r,i,b,id)FOR SHARE;
 IF origin_ref.origin_kind='provider_builtin'THEN
  expiry:=dreamecho_operations.player_media_builtin_voice_expiry(t,p,r,i,b,id);
  IF expiry IS NULL THEN RETURN;END IF;v.valid_until:=least(v.valid_until,expiry);
 END IF;RETURN NEXT v;
END $$;
CREATE FUNCTION dreamecho_operations.player_media_voice_records(t text,p text,r text,i text,b text,character_arg text)RETURNS SETOF dreamecho_operations.player_media_voice_grants LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE id text;v dreamecho_operations.player_media_voice_grants%ROWTYPE;n integer:=0;
BEGIN
 FOR id IN SELECT voice_grant_id::text FROM dreamecho_operations.player_media_voice_references WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND character_id=character_arg ORDER BY voice_grant_id LIMIT 65 LOOP
  n:=n+1;IF n>64 THEN RAISE EXCEPTION 'Complete voice reference budget exceeded' USING ERRCODE='54000';END IF;
  FOR v IN SELECT * FROM dreamecho_operations.player_media_voice_record(t,p,r,i,b,id)LOOP RETURN NEXT v;END LOOP;
 END LOOP;
END $$;
CREATE FUNCTION dreamecho_operations.player_media_builtin_registry_matches(t text,p text,r text,i text,b text,id text,authorization_key text,authorization_revision_arg bigint)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE binding dreamecho_asset.provider_builtin_voice_bindings%ROWTYPE;c dreamecho_asset.provider_builtin_voice_catalog%ROWTYPE;a dreamecho_operations.player_media_execution_authorizations%ROWTYPE;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RETURN false;END IF;
 SELECT * INTO binding FROM dreamecho_asset.provider_builtin_voice_bindings WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(t,p,r,i,b,id);IF NOT FOUND THEN RETURN false;END IF;
 IF dreamecho_asset.provider_builtin_effective_until(t,r,binding.catalog_voice_id,binding.catalog_revision)IS NULL THEN RETURN false;END IF;
 SELECT * INTO c FROM dreamecho_asset.provider_builtin_voice_catalog WHERE(tenant_id,region,catalog_voice_id,revision)=(t,r,binding.catalog_voice_id,binding.catalog_revision);
 SELECT * INTO a FROM dreamecho_operations.player_media_execution_authorizations WHERE tenant_id=t AND region=r AND authorization_id=authorization_key AND revision=authorization_revision_arg AND execution_login::text=session_user::text AND active AND is_current AND valid_until>clock_timestamp()FOR SHARE;
 RETURN a.authorization_id IS NOT NULL AND(c.provider_identity,c.provider_profile_key,c.provider_model_key)IS NOT DISTINCT FROM(a.provider_identity,a.provider_profile_key,a.provider_model_key);
END $$;
CREATE FUNCTION dreamecho_operations.require_player_media_voice_registry(t text,p text,r text,i text,b text,id text,authorization_key text,authorization_revision_arg bigint)RETURNS void LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE voice dreamecho_operations.player_media_voice_grants%ROWTYPE;kind_name text;a dreamecho_operations.player_media_execution_authorizations%ROWTYPE;
BEGIN
 SELECT * INTO voice FROM dreamecho_operations.player_media_voice_record(t,p,r,i,b,id);IF voice.voice_grant_id IS NULL THEN RAISE EXCEPTION 'Current reviewed voice required' USING ERRCODE='42501';END IF;
 SELECT * INTO a FROM dreamecho_operations.player_media_execution_authorizations WHERE tenant_id=t AND region=r AND authorization_id=authorization_key AND revision=authorization_revision_arg AND execution_login::text=session_user::text AND active AND is_current AND valid_until>clock_timestamp()FOR SHARE;
 IF a.authorization_id IS NULL OR voice.provider_profile_key IS DISTINCT FROM a.provider_profile_key THEN RAISE EXCEPTION 'Actual current voice/provider profile required' USING ERRCODE='42501';END IF;
 SELECT origin_kind INTO kind_name FROM dreamecho_operations.player_media_voice_references WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(t,p,r,i,b,id);
 IF kind_name='provider_builtin'AND dreamecho_operations.player_media_builtin_registry_matches(t,p,r,i,b,id,authorization_key,authorization_revision_arg)IS NOT TRUE THEN
  RAISE EXCEPTION 'Reviewed real provider/model/profile binding differs' USING ERRCODE='42501';
 END IF;
END $$;
CREATE FUNCTION dreamecho_operations.player_media_voice_origin(t text,p text,r text,i text,b text,id text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE v dreamecho_operations.player_media_voice_references%ROWTYPE;origin jsonb;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RAISE EXCEPTION 'Exact voice origin World scope required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT v FROM dreamecho_operations.player_media_voice_references WHERE(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id)=(t,p,r,i,b,id);
 IF v.origin_kind='licensed_sample'THEN RETURN jsonb_build_object('kind','licensed_sample','licensorPrincipalId',v.licensor_principal_id,'reviewerPrincipalId',v.reviewer_principal_id,'contentGrantId',v.content_grant_id,'sourceAssetId',v.source_asset_id,'sourceAssetVersion',v.source_asset_version,'sourceAssetHash',v.source_asset_hash,'licenseId',v.license_id,'licenseVersion',v.license_version);END IF;
 SELECT c.origin_json::jsonb INTO STRICT origin FROM dreamecho_asset.provider_builtin_voice_bindings binding JOIN dreamecho_asset.provider_builtin_voice_catalog c ON(c.tenant_id,c.region,c.catalog_voice_id,c.revision)=(binding.tenant_id,binding.region,binding.catalog_voice_id,binding.catalog_revision)WHERE(binding.tenant_id,binding.principal_id,binding.region,binding.instance_id,binding.branch_id,binding.voice_grant_id)=(t,p,r,i,b,id);RETURN origin;
END $$;
CREATE FUNCTION dreamecho_asset.inspect_provider_builtin_binding(t text,p text,r text,q jsonb,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old dreamecho_asset.provider_builtin_voice_bindings%ROWTYPE;
BEGIN
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,'PLAYER',a);
 SELECT * INTO STRICT old FROM dreamecho_asset.provider_builtin_voice_bindings WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,q->>'commandId');
 IF old.request_fingerprint IS DISTINCT FROM q->>'requestFingerprint'THEN RAISE EXCEPTION 'Voice selection original conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;
END $$;
CREATE FUNCTION dreamecho_asset.bind_provider_builtin_voice(t text,p text,r text,w jsonb,q jsonb,a jsonb,fp text,grant_key text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE old dreamecho_asset.provider_builtin_voice_bindings%ROWTYPE;c dreamecho_asset.provider_builtin_voice_catalog%ROWTYPE;expiry timestamptz;i text:=w->'Scope'->>'InstanceID';b text:=w->'Scope'->>'BranchID';origin jsonb;origin_text text;grant_hash text;result jsonb;
BEGIN
 PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,'PLAYER',a);
 IF fp IS DISTINCT FROM dreamecho_asset.provider_builtin_request_hash('dreamecho.provider_builtin_voice.select.v1',q)THEN RAISE EXCEPTION 'Exact selection fingerprint required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('builtin-selection:'||t||':'||p||':'||r||':'||(q->>'commandId'),0));
 SELECT * INTO old FROM dreamecho_asset.provider_builtin_voice_bindings WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,q->>'commandId');
 IF old.voice_grant_id IS NOT NULL THEN IF old.request_fingerprint IS DISTINCT FROM fp THEN RAISE EXCEPTION 'Voice selection original conflict' USING ERRCODE='23505';END IF;RETURN old.receipt_json;END IF;
 PERFORM dreamecho_asset.require_provider_builtin_witness(t,p,r,w);
 IF dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','commandId','source','catalogVoiceId','catalogRevision','expectedProvenanceHash'])IS NOT TRUE OR q->>'schemaVersion'IS DISTINCT FROM'1'OR q->'source'IS DISTINCT FROM w->'Source'OR NOT dreamecho_operations.routing_id(q->'commandId','operation')OR NOT dreamecho_operations.routing_id(q->'catalogVoiceId','voicecatalog')OR grant_key!~'^de_voicegrant_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Closed real World speaker/voice selection required' USING ERRCODE='23514';END IF;
 SELECT * INTO c FROM dreamecho_asset.provider_builtin_voice_catalog WHERE(tenant_id,region,catalog_voice_id,revision)=(t,r,q->>'catalogVoiceId',(q->>'catalogRevision')::bigint);
 IF c.catalog_voice_id IS NULL OR c.origin_hash IS DISTINCT FROM q->>'expectedProvenanceHash'OR(c.locale IS DISTINCT FROM w->>'Locale'AND c.locale<>'mul')THEN RAISE EXCEPTION 'Unchanged independently reviewed provider voice required' USING ERRCODE='42501';END IF;
 expiry:=dreamecho_asset.provider_builtin_effective_until(t,r,c.catalog_voice_id,c.revision);IF expiry IS NULL OR expiry<=clock_timestamp()THEN RAISE EXCEPTION 'Current licensed origin, source owner and independent reviewer required' USING ERRCODE='42501';END IF;
 origin:=jsonb_build_object('kind','dreamecho.provider_builtin_voice.world_binding.v1','tenantId',t,'viewerPrincipalId',p,'region',r,'instanceId',i,'branchId',b,'voiceGrantId',grant_key,'source',w->'Source','worldDelivery',w->'WorldDelivery','origin',c.origin_json::jsonb,'sourceOriginHash',c.origin_hash,'validUntil',dreamecho_asset.provider_builtin_utc(expiry));origin_text:=dreamecho_operations.routing_jcs_value(origin);grant_hash:=dreamecho_commerce.performance_account_raw_hash(origin_text);
 result:=jsonb_build_object('schemaVersion','1','commandId',q->>'commandId','requestFingerprint',fp,'voiceGrantId',grant_key,'source',q->'source','origin',dreamecho_asset.provider_builtin_public_origin(c,expiry),'licenseProvenanceHash',grant_hash,'validUntil',dreamecho_asset.provider_builtin_utc(expiry));
 INSERT INTO dreamecho_asset.provider_builtin_voice_bindings VALUES(t,p,r,i,b,grant_key,q->>'commandId',fp,c.catalog_voice_id,c.revision,q->'source'->>'speakerCharacterId',q->'source',w->'WorldDelivery',origin_text,grant_hash,expiry,result);
 INSERT INTO dreamecho_operations.player_media_voice_references(tenant_id,principal_id,region,instance_id,branch_id,voice_grant_id,licensor_principal_id,content_grant_id,character_id,source_asset_id,source_asset_version,source_asset_hash,provider_voice_key,provider_profile_key,license_id,license_version,provenance_hash,reviewer_principal_id,reviewer_session_epoch,reviewer_authorization_version,review_evidence_hash,grant_json,valid_until,revoked_at,origin_kind,sample_voice_grant_id,builtin_voice_grant_id)
 VALUES(t,p,r,i,b,grant_key,c.principal_id,NULL,q->'source'->>'speakerCharacterId',NULL,NULL,NULL,c.provider_voice_key,c.provider_profile_key,c.license_id,c.license_version,grant_hash,c.reviewer_principal_id,c.reviewer_session_epoch,c.reviewer_authorization_version,c.review_evidence_hash,origin_text,expiry,NULL,'provider_builtin',NULL,grant_key);
 RETURN result;
END $$;

CREATE FUNCTION dreamecho_operations.player_media_sample_voice_current(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)AND EXISTS(
 SELECT 1 FROM dreamecho_operations.player_media_voice_grants v JOIN dreamecho_asset.media_versions a ON(a.tenant_id,a.principal_id,a.region,a.asset_id,a.asset_version)=(v.tenant_id,v.licensor_principal_id,v.region,v.source_asset_id,v.source_asset_version)
 JOIN dreamecho_asset.media_license_states l ON(l.tenant_id,l.principal_id,l.region,l.license_id,l.license_version)=(v.tenant_id,v.licensor_principal_id,v.region,v.license_id,v.license_version)
 WHERE v.tenant_id=t AND v.principal_id=p AND v.region=r AND v.instance_id=i AND v.branch_id=b AND v.voice_grant_id=id AND v.revoked_at IS NULL AND v.valid_until>clock_timestamp()AND a.lifecycle='ACTIVE'AND a.content_hash=v.source_asset_hash AND a.license_id=v.license_id AND a.license_version=v.license_version AND l.revoked_at IS NULL AND l.valid_until>clock_timestamp()AND dreamecho_asset.media_share_current(t,v.licensor_principal_id,r,v.content_grant_id,p));
$$;
-- Real target discovery and physical acknowledgements; no provider retry.
CREATE POLICY builtin_erasure_discovery ON dreamecho_operations.provider_builtin_voice_erasure_targets FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_operations.player_media_execution_jobs j WHERE(j.tenant_id,j.principal_id,j.region,j.operation_id)=(provider_builtin_voice_erasure_targets.tenant_id,provider_builtin_voice_erasure_targets.principal_id,provider_builtin_voice_erasure_targets.region,provider_builtin_voice_erasure_targets.operation_id)AND j.assigned_service_login::text=session_user::text AND dreamecho_operations.author_execution_login_safe(session_user,false)));
CREATE POLICY builtin_erasure_core ON dreamecho_operations.provider_builtin_voice_erasure_targets TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT,UPDATE(physical_state,identity_hash,object_version_id,acknowledged_at)ON dreamecho_operations.provider_builtin_voice_erasure_targets TO dreamecho_core;

CREATE FUNCTION dreamecho_operations.pending_provider_builtin_voice_erasure(worker text,lim integer)RETURNS TABLE(tenant_id text,principal_id text,region text,instance_id text,branch_id text,operation_id text)LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT j.tenant_id::text,j.principal_id::text,j.region,j.instance_id::text,j.branch_id::text,j.operation_id::text FROM dreamecho_operations.provider_builtin_voice_erasure_targets e JOIN dreamecho_operations.player_media_execution_jobs j USING(tenant_id,principal_id,region,operation_id)WHERE lim BETWEEN 1 AND 32 AND e.physical_state='PENDING'AND j.worker_id=worker AND j.assigned_service_login::text=session_user::text AND j.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND j.region=nullif(current_setting('dreamecho.region',true),'')AND dreamecho_operations.author_execution_login_safe(session_user,false)ORDER BY j.operation_id LIMIT lim;
$$;
CREATE FUNCTION dreamecho_operations.provider_builtin_bytes_erasure_requested(t text,p text,r text,o text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_operations.provider_builtin_voice_erasure_targets e JOIN dreamecho_operations.player_media_execution_jobs j USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_asset.provider_builtin_voice_controls c ON(c.tenant_id,c.region,c.catalog_voice_id,c.revision)=(e.tenant_id,e.region,e.catalog_voice_id,e.catalog_revision)WHERE(e.tenant_id,e.principal_id,e.region,e.operation_id)=(t,p,r,o)AND c.erase_requested_at IS NOT NULL AND((dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(j.instance_id,j.branch_id))OR dreamecho_operations.provider_builtin_erasure_publisher(t,p,r,o)));
$$;
CREATE FUNCTION dreamecho_operations.player_media_bytes_erasure_allowed(t text,p text,r text,o text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_content.player_media_world_erasure_allowed(t,p,r,o),false)OR dreamecho_operations.provider_builtin_bytes_erasure_requested(t,p,r,o);
$$;
CREATE FUNCTION dreamecho_operations.require_provider_builtin_voice_erasure(t text,p text,r text,i text,b text,o text)RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_execution_jobs j WHERE(j.tenant_id,j.principal_id,j.region,j.instance_id,j.branch_id,j.operation_id)=(t,p,r,i,b,o)AND j.assigned_service_login::text=session_user::text AND dreamecho_operations.author_execution_login_safe(session_user,false))OR dreamecho_operations.provider_builtin_bytes_erasure_requested(t,p,r,o)IS NOT TRUE THEN RAISE EXCEPTION 'Actual assigned service, World and irreversible builtin erase target required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_operations.guard_provider_builtin_voice_erasure()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.player_media_execution_jobs%ROWTYPE;d dreamecho_operations.player_media_dispatches%ROWTYPE;digest text;
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Erasure targets are permanent' USING ERRCODE='42501';END IF;
 IF(to_jsonb(NEW)-ARRAY['physical_state','identity_hash','object_version_id','acknowledged_at'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['physical_state','identity_hash','object_version_id','acknowledged_at'])OR OLD.physical_state<>'PENDING'OR NEW.physical_state NOT IN('TOMBSTONED','NOT_CREATED')OR NEW.acknowledged_at IS NULL THEN RAISE EXCEPTION 'Irreversible original physical acknowledgement required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT j FROM dreamecho_operations.player_media_execution_jobs WHERE(tenant_id,principal_id,region,operation_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)FOR SHARE;
 PERFORM dreamecho_operations.require_provider_builtin_voice_erasure(j.tenant_id,j.principal_id,j.region,j.instance_id,j.branch_id,j.operation_id);
 SELECT * INTO d FROM dreamecho_operations.player_media_dispatches WHERE(tenant_id,principal_id,region,operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)FOR SHARE;
 IF d.operation_id IS NOT NULL THEN
  digest:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.player_media.stage.v1','scope',j.task_json::jsonb->'Scope','operationId',j.operation_id,'providerCallId',d.provider_call_id,'requestHash',d.request_hash,'configurationHash',d.configuration_hash,'inputHash',j.task_json::jsonb->'Source'->>'inputHash','voiceProvenanceHash',j.voice_provenance_hash)));
  IF NEW.physical_state<>'TOMBSTONED'OR NEW.identity_hash IS DISTINCT FROM digest OR NEW.object_version_id IS DISTINCT FROM'media_'||substr(digest,8)THEN RAISE EXCEPTION 'Actual immutable call stage identity required' USING ERRCODE='23514';END IF;
 ELSE
  IF NEW.physical_state<>'NOT_CREATED'OR NEW.identity_hash IS NOT NULL OR NEW.object_version_id IS NOT NULL OR j.state<>'ABORTED'OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_exclusions x JOIN dreamecho_commerce.performance_terminal_receipts z USING(tenant_id,principal_id,region,operation_id)WHERE(x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)AND z.terminal_kind='aborted'AND z.evidence_json::jsonb->'negative'->>'exclusionHash'=x.evidence_hash)THEN RAISE EXCEPTION 'Actual same-wallet no-dispatch exclusion required; uncertainty remains pending' USING ERRCODE='42501';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER builtin_erasure_irreversible BEFORE UPDATE OR DELETE ON dreamecho_operations.provider_builtin_voice_erasure_targets FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_provider_builtin_voice_erasure();
CREATE FUNCTION dreamecho_operations.ack_provider_builtin_voice_erasure(t text,p text,r text,i text,b text,o text,digest text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_operations.require_provider_builtin_voice_erasure(t,p,r,i,b,o);
 UPDATE dreamecho_operations.provider_builtin_voice_erasure_targets SET physical_state=CASE WHEN digest=''THEN'NOT_CREATED'ELSE'TOMBSTONED'END,identity_hash=nullif(digest,''),object_version_id=CASE WHEN digest=''THEN NULL ELSE'media_'||substr(digest,8)END,acknowledged_at=clock_timestamp()WHERE(tenant_id,principal_id,region,operation_id)=(t,p,r,o)AND physical_state='PENDING';
 IF digest<>''THEN PERFORM dreamecho_operations.ack_player_media_erasure(t,p,r,o,'media_'||substr(digest,8));END IF;
END $$;

-- Mutable licence state is monotone. Source metadata/originals/catalogue and
-- real references are immutable under the original immutable-row guards.
CREATE FUNCTION dreamecho_asset.guard_provider_builtin_state()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Licence originals are permanent' USING ERRCODE='42501';END IF;
 IF TG_TABLE_NAME='provider_builtin_voice_submission_bodies'THEN
  IF(to_jsonb(NEW)-'license_text')IS DISTINCT FROM(to_jsonb(OLD)-'license_text')OR NEW.license_text IS NOT NULL OR OLD.license_text IS NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_asset.provider_builtin_voice_submission_states s WHERE(s.tenant_id,s.principal_id,s.region,s.submission_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.submission_id)AND s.state='ERASED')THEN RAISE EXCEPTION 'Only explicit irreversible licence body erasure allowed' USING ERRCODE='42501';END IF;
 ELSIF TG_TABLE_NAME='provider_builtin_voice_submission_states'THEN
  IF(to_jsonb(NEW)-'state')IS DISTINCT FROM(to_jsonb(OLD)-'state')OR(OLD.state='ERASED'AND NEW.state<>'ERASED')OR(OLD.state='WITHDRAWN'AND NEW.state NOT IN('WITHDRAWN','ERASED'))OR(OLD.state IN('APPROVED','REJECTED')AND NEW.state NOT IN(OLD.state,'WITHDRAWN','ERASED'))THEN RAISE EXCEPTION 'Licence state cannot be revived' USING ERRCODE='42501';END IF;
 ELSIF TG_TABLE_NAME='provider_builtin_voice_controls'THEN
  IF(to_jsonb(NEW)-ARRAY['revoked_at','erase_requested_at'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['revoked_at','erase_requested_at'])OR(OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at)OR(OLD.erase_requested_at IS NOT NULL AND NEW.erase_requested_at IS DISTINCT FROM OLD.erase_requested_at)OR(NEW.erase_requested_at IS NOT NULL AND NEW.revoked_at IS NULL)THEN RAISE EXCEPTION 'Revocation and erase intent cannot be removed' USING ERRCODE='42501';END IF;
 ELSIF TG_TABLE_NAME='provider_builtin_voice_reviewers'THEN
  IF(NEW.tenant_id,NEW.principal_id,NEW.region)IS DISTINCT FROM(OLD.tenant_id,OLD.principal_id,OLD.region)OR NEW.revision<>OLD.revision+1 THEN RAISE EXCEPTION 'Actual owner profile next revision required' USING ERRCODE='42501';END IF;
 END IF;RETURN NEW;
END $$;
DO $builtin_states$DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['provider_builtin_voice_submission_bodies','provider_builtin_voice_submission_states','provider_builtin_voice_controls','provider_builtin_voice_reviewers']LOOP EXECUTE format('CREATE TRIGGER builtin_state_monotone BEFORE UPDATE OR DELETE ON dreamecho_asset.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_provider_builtin_state()',n);END LOOP;
END $builtin_states$;

-- Explicit live status is independent of immutable original-command receipts.
CREATE FUNCTION dreamecho_asset.provider_builtin_physical_status(t text,p text,r text,source_owner text,id text,a jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE s dreamecho_asset.provider_builtin_voice_submissions%ROWTYPE;n bigint;pending bigint;erased boolean;
BEGIN
 IF a->>'role'NOT IN('AUTHOR','OPERATOR')THEN RAISE EXCEPTION 'Actual source party required' USING ERRCODE='42501';END IF;PERFORM dreamecho_asset.require_provider_builtin_actor(t,p,r,a->>'role',a);
 SELECT * INTO STRICT s FROM dreamecho_asset.provider_builtin_voice_submissions WHERE(tenant_id,principal_id,region,submission_id)=(t,source_owner,r,id);
 IF NOT((a->>'role'='AUTHOR'AND s.principal_id=p)OR(a->>'role'='OPERATOR'AND s.reviewer_principal_id=p AND p<>s.principal_id))THEN RAISE EXCEPTION 'Actual source party required' USING ERRCODE='42501';END IF;
 SELECT state='ERASED'INTO erased FROM dreamecho_asset.provider_builtin_voice_submission_states WHERE(tenant_id,principal_id,region,submission_id)=(t,source_owner,r,id);
 SELECT count(*),count(*)FILTER(WHERE e.physical_state='PENDING')INTO n,pending FROM dreamecho_operations.provider_builtin_voice_erasure_targets e JOIN dreamecho_asset.provider_builtin_voice_catalog c ON(c.tenant_id,c.region,c.catalog_voice_id,c.revision)=(e.tenant_id,e.region,e.catalog_voice_id,e.catalog_revision)WHERE(c.tenant_id,c.principal_id,c.region,c.submission_id)=(t,source_owner,r,id);
 RETURN jsonb_build_object('schemaVersion','1','submissionId',id,'eraseRequested',coalesce(erased,false),'physicalState',CASE WHEN NOT coalesce(erased,false)THEN'NOT_REQUESTED'WHEN pending>0 THEN'PENDING'ELSE'COMPLETE'END,'targetCount',n,'pendingCount',pending);
END $$;



CREATE OR REPLACE FUNCTION dreamecho_operations.player_media_voice_current(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.player_media_sample_voice_current(t,p,r,i,b,id),false)OR coalesce(dreamecho_operations.player_media_builtin_voice_current(t,p,r,i,b,id),false);
$$;

CREATE OR REPLACE FUNCTION dreamecho_commerce.performance_quote_source_rows(t text,p text,r text,k text,i text,b text,task jsonb)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE body jsonb;source jsonb;cue jsonb;voice_id text:=task->'parameters'->>'voiceGrantId';w jsonb;ref jsonb;
BEGIN
 IF k<>'PLAYER'OR task->'purpose'->>'kind'<>'world_derivative'THEN PERFORM dreamecho_commerce.performance_quote_source_rows_before_player_media(t,p,r,k,i,b,task);RETURN;END IF;
 PERFORM dreamecho_operations.lock_player_media_generation(t,p,r,i,b);
 IF task->'selection'->>'capability'IS DISTINCT FROM'chat_tts'OR task->'parameters'->>'kind'IS DISTINCT FROM'speech'OR task->'quantity'IS DISTINCT FROM to_jsonb(1)OR task->'purpose'->>'branchId'IS DISTINCT FROM b OR(task->>'inputCanonicalBytes')::bigint NOT BETWEEN 1 AND 65536 OR task->'parameters'->>'mimeType'NOT IN('audio/wav','audio/mpeg')OR(task->'parameters'->>'maxDurationMs')::bigint NOT BETWEEN 1 AND 120000 THEN RAISE EXCEPTION 'Only explicit approved World chat_tts derivative is installed' USING ERRCODE='23514';END IF;
 SELECT sb.body::jsonb INTO body FROM dreamecho_operations.terminal_artifacts a JOIN dreamecho_memory.source_bodies sb ON(sb.tenant_id,sb.principal_id,sb.region,sb.instance_id,sb.branch_id,sb.source_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.result_source_id)WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.instance_id=i AND a.branch_id=b AND a.run_id=task->'purpose'->>'sourceRunId'AND a.kind='COMMITTED'AND a.result_source_id=task->'purpose'->'source'->>'sourceId'AND sb.source_revision=(task->'purpose'->'source'->>'sourceRevision')::bigint;
 SELECT x INTO cue FROM jsonb_array_elements(body->'orderedCues')x WHERE x->>'type'='dialogue'AND x->>'cueId'=task->'purpose'->>'approvedCueId';
 w:=jsonb_build_object('instanceId',i,'branchId',b,'source',task->'purpose'->'source','sourceManifest',body->'sourceManifest','sourceRunId',body->>'runId','turnId',body->>'turnId','planId',body->>'planId','deliveryHash',task->'purpose'->'source'->>'contentHash','approvedCueId',cue->>'cueId','speakerCharacterId',cue->>'speakerCharacterId','textHash',dreamecho_commerce.performance_account_raw_hash(cue->>'approvedText'));
 source:=jsonb_build_object('kind','approved_dialogue','instruction',cue->>'approvedText','referenceSources','[]'::jsonb);
 IF body IS NULL OR cue IS NULL OR dreamecho_content.player_media_world_delivery_current(t,p,r,w)IS NOT TRUE OR task->>'inputHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(source))OR(task->>'inputCanonicalBytes')::bigint IS DISTINCT FROM octet_length(dreamecho_operations.routing_jcs_value(source))OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.player_media_voice_projection v WHERE v.tenant_id=t AND v.principal_id=p AND v.region=r AND v.instance_id=i AND v.branch_id=b AND v.voice_grant_id=voice_id AND v.character_id=cue->>'speakerCharacterId'AND dreamecho_operations.player_media_voice_current(t,p,r,i,b,voice_id))THEN RAISE EXCEPTION 'Real current exact approved text/speaker and licensed voice required' USING ERRCODE='42501';END IF;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_operations.consume_player_media(raw text)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE req jsonb:=raw::jsonb;a jsonb:=req->'authorization';data jsonb:=req->'input';t text:=nullif(current_setting('dreamecho.tenant_id',true),'');p text:=nullif(current_setting('dreamecho.principal_id',true),'');r text:=nullif(current_setting('dreamecho.region',true),'');o text:=a->>'operationId';j dreamecho_operations.player_media_execution_jobs%ROWTYPE;reg dreamecho_operations.player_media_execution_authorizations%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;voice dreamecho_operations.player_media_voice_projection%ROWTYPE;cap integer;n bigint;unsigned jsonb;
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
 SELECT * INTO voice FROM dreamecho_operations.player_media_voice_projection WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=j.instance_id AND branch_id=j.branch_id AND voice_grant_id=j.voice_grant_id FOR SHARE;
 PERFORM dreamecho_operations.require_player_media_voice_registry(t,p,r,j.instance_id,j.branch_id,j.voice_grant_id,reg.authorization_id,reg.revision);
 unsigned:=jsonb_set(req,ARRAY['authorization'],a-ARRAY['proof','requestHash']);
 IF j.recovery_only OR ad.operation_type IS DISTINCT FROM'player_media_operation.create'OR c.status NOT IN('accepted','running')OR c.prepared_source_id IS NOT NULL OR c.execution_evidence_json IS NOT NULL OR j.deadline_at<=clock_timestamp()OR reg.is_current IS NOT TRUE OR reg.active IS NOT TRUE OR reg.valid_until<=clock_timestamp()OR reg.execution_login::text<>session_user::text OR a->>'schemaVersion'IS DISTINCT FROM'1'OR a->>'kind'IS DISTINCT FROM'dreamecho.player_media.tts_consumption.v1'OR a->>'audience'IS DISTINCT FROM'dreamecho-media-runtime'OR a->>'permission'IS DISTINCT FROM'player.tts.generate'OR a->>'adapterKey'IS DISTINCT FROM'dreamecho_player_media_tts_v1'OR a->>'ownerScopeHash'IS DISTINCT FROM ad.owner_scope_hash OR a->>'admissionContentHash'IS DISTINCT FROM ad.content_hash OR a->>'taskId'IS DISTINCT FROM j.task_id OR a->>'taskHash'IS DISTINCT FROM j.task_hash OR a->>'configurationHash'IS DISTINCT FROM reg.configuration_hash OR a->>'physicalBindingHash'IS DISTINCT FROM reg.physical_binding_hash OR a->>'providerIdentity'IS DISTINCT FROM reg.provider_identity OR a->>'providerModelKey'IS DISTINCT FROM reg.provider_model_key OR a->>'providerProfileKey'IS DISTINCT FROM reg.provider_profile_key OR a->>'authorizationId'IS DISTINCT FROM reg.authorization_id OR(a->>'authorizationRevision')::bigint IS DISTINCT FROM reg.revision OR a->>'workerId'IS DISTINCT FROM c.worker_id OR a->>'assignmentId'IS DISTINCT FROM c.assignment_id OR a->>'writerId'IS DISTINCT FROM c.writer_id OR(a->>'controlVersion')::bigint IS DISTINCT FROM c.control_version OR(a->>'executionFence')::bigint IS DISTINCT FROM c.fence OR(a->>'authorityGeneration')::bigint IS DISTINCT FROM c.authority_generation OR a->>'inputHash'IS DISTINCT FROM ad.input_hash OR a->>'requestHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(unsigned))OR(a->>'expiresAt')::timestamptz<=clock_timestamp()OR(a->>'expiresAt')::timestamptz>least(j.lease_until,j.deadline_at,reg.valid_until,voice.valid_until)OR(a->>'issuedAt')::timestamptz>clock_timestamp()OR(a->>'expiresAt')::timestamptz>(a->>'issuedAt')::timestamptz+interval '120 seconds'OR data->'task'IS DISTINCT FROM ad.admission_json::jsonb->'binding'->'task'OR data->'source'IS DISTINCT FROM j.task_json::jsonb->'Source'->'selector'OR data->'sourceManifest'IS DISTINCT FROM j.task_json::jsonb->'Source'->'sourceManifest'OR a->>'sourceManifestHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(data->'sourceManifest'))OR data->>'licenseProvenanceHash'IS DISTINCT FROM voice.provenance_hash OR data->>'voiceKey'IS DISTINCT FROM voice.provider_voice_key OR data->>'voiceGrantId'IS DISTINCT FROM voice.voice_grant_id OR data->>'mimeType'IS DISTINCT FROM reg.mime_type OR(data->>'maxDurationMs')::bigint>reg.max_duration_ms OR octet_length(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','approved_dialogue','instruction',data->>'text','referenceSources','[]'::jsonb)))>reg.max_input_bytes OR ad.input_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','approved_dialogue','instruction',data->>'text','referenceSources','[]'::jsonb)))OR dreamecho_operations.player_media_voice_current(t,p,r,j.instance_id,j.branch_id,voice.voice_grant_id)IS NOT TRUE THEN RAISE EXCEPTION 'Exact current consumed TTS request and licensed bounded input required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.performance_quote_source_rows(t,p,r,'PLAYER',j.instance_id,j.branch_id,data->'task');
 PERFORM 1 FROM dreamecho_operations.performance_provider_deployments d JOIN dreamecho_operations.performance_circuit_controls h ON(h.tenant_id,h.region,h.deployment_id)=(d.tenant_id,d.region,d.deployment_id)AND h.capability='chat_tts'WHERE d.tenant_id=t AND d.region=r AND d.deployment_id=reg.deployment_id AND d.revision=reg.deployment_revision AND d.is_current AND d.active AND 'chat_tts'=ANY(d.capabilities)AND h.state='closed'FOR SHARE OF d,h;IF NOT FOUND THEN RAISE EXCEPTION 'Original real current closed TTS deployment required' USING ERRCODE='42501';END IF;
 SELECT max_in_flight INTO cap FROM dreamecho_operations.provider_physical_roots WHERE tenant_id=t AND region=r AND physical_binding_hash=reg.physical_binding_hash FOR UPDATE;
 n:=dreamecho_operations.player_text_physical_in_flight(t,r,reg.physical_binding_hash);IF cap IS NULL OR n IS NULL OR n>=cap THEN RAISE EXCEPTION 'Common physical root capacity exhausted' USING ERRCODE='55000';END IF;
 INSERT INTO dreamecho_operations.player_media_dispatches(tenant_id,principal_id,region,operation_id,attempt_id,dispatch_id,provider_call_id,provider_idempotency_key,physical_binding_hash,configuration_hash,request_hash,authorization_json,expires_at)VALUES(t,p,r,o,a->>'attemptId',a->>'dispatchId',a->>'providerCallId',a->>'providerIdempotencyKey',reg.physical_binding_hash,reg.configuration_hash,a->>'requestHash',dreamecho_operations.routing_jcs_value(a),(a->>'expiresAt')::timestamptz);RETURN true;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_operations.player_media_asset_evidence(raw jsonb)RETURNS TABLE(evidence_json jsonb,valid_until timestamptz)LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE t text:=raw->'scope'->>'TenantID';p text:=raw->'scope'->>'PrincipalID';r text:=raw->'scope'->>'Region';o text:=raw->>'operationId';j dreamecho_operations.player_media_execution_jobs%ROWTYPE;d dreamecho_operations.player_media_dispatches%ROWTYPE;v dreamecho_operations.player_media_voice_projection%ROWTYPE;a dreamecho_operations.player_media_execution_authorizations%ROWTYPE;ob jsonb;stage jsonb:=raw->'stage';proof jsonb;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 PERFORM dreamecho_operations.lock_player_media_generation(t,p,r,j.instance_id,j.branch_id);
 PERFORM dreamecho_operations.player_media_worker_current(t,p,r,o,raw->>'claimId',(raw->>'leaseEpoch')::bigint,true);
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO d FROM dreamecho_operations.player_media_dispatches WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 SELECT * INTO v FROM dreamecho_operations.player_media_voice_projection WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=j.instance_id AND branch_id=j.branch_id AND voice_grant_id=j.voice_grant_id FOR SHARE;
 SELECT * INTO a FROM dreamecho_operations.player_media_execution_authorizations WHERE tenant_id=t AND region=r AND authorization_id=j.authorization_id AND revision=j.authorization_revision;
 SELECT observation_json::jsonb INTO ob FROM dreamecho_operations.player_media_observations WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF raw->>'taskId'IS DISTINCT FROM j.task_id OR stage->>'operationId'IS DISTINCT FROM o OR stage->>'providerCallId'IS DISTINCT FROM d.provider_call_id OR stage->>'requestHash'IS DISTINCT FROM d.request_hash OR stage->>'configurationHash'IS DISTINCT FROM d.configuration_hash OR stage->>'inputHash'IS DISTINCT FROM j.task_json::jsonb->'Source'->>'inputHash'OR stage->>'voiceProvenanceHash'IS DISTINCT FROM j.voice_provenance_hash OR ob->>'state'IS DISTINCT FROM'complete'OR ob->>'responseHash'IS DISTINCT FROM stage->'object'->>'ContentHash'OR(ob->>'responseBytes')::bigint IS DISTINCT FROM(stage->'object'->>'Bytes')::bigint OR stage->>'mimeType'IS DISTINCT FROM ob->>'mimeType'OR(stage->>'durationMs')::bigint NOT BETWEEN 1 AND a.max_duration_ms OR raw->>'voiceGrantId'IS DISTINCT FROM v.voice_grant_id OR raw->>'licensorPrincipalId'IS DISTINCT FROM v.licensor_principal_id OR raw->>'originalLicenseId'IS DISTINCT FROM v.license_id OR raw->>'originalLicenseVersion'IS DISTINCT FROM v.license_version OR raw->>'textHash'IS DISTINCT FROM j.text_hash OR raw->'sourceManifest'IS DISTINCT FROM j.task_json::jsonb->'Source'->'sourceManifest'OR raw->>'sourceId'IS DISTINCT FROM j.task_json::jsonb->'Source'->>'deliverySourceId'OR raw->>'manifestId'IS DISTINCT FROM j.task_json::jsonb->'Source'->>'manifestId'OR dreamecho_operations.player_media_voice_current(t,p,r,j.instance_id,j.branch_id,v.voice_grant_id)IS NOT TRUE THEN RAISE EXCEPTION 'Actual observed bytes, immutable source and licensed provenance required' USING ERRCODE='42501';END IF;
 proof:=jsonb_build_object('kind','dreamecho.generated_media.license_projection.v1','operationId',o,'providerCallId',d.provider_call_id,'requestHash',d.request_hash,'licensorPrincipalId',v.licensor_principal_id,'voiceGrantId',v.voice_grant_id,'voiceProvenanceHash',v.provenance_hash,'originalLicenseId',v.license_id,'originalLicenseVersion',v.license_version,'reviewerPrincipalId',v.reviewer_principal_id,'reviewEvidenceHash',v.review_evidence_hash,'executionAuthorizationId',a.authorization_id,'executionAuthorizationRevision',a.revision,'outputRightsEvidenceHash',a.output_rights_evidence_hash,'assetContentHash',stage->'object'->>'ContentHash','sourceManifestHash',raw->'sourceManifest'->>'manifestHash','voiceOrigin',dreamecho_operations.player_media_voice_origin(t,p,r,j.instance_id,j.branch_id,v.voice_grant_id));
 RETURN QUERY SELECT proof,least(v.valid_until,a.valid_until);
END $$;

CREATE OR REPLACE FUNCTION dreamecho_operations.guard_player_media_job()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ad dreamecho_commerce.performance_admissions%ROWTYPE;c dreamecho_commerce.performance_operation_controls%ROWTYPE;a jsonb;t jsonb:=NEW.task_json::jsonb;task jsonb;v dreamecho_operations.player_media_voice_projection%ROWTYPE;
BEGIN
 IF TG_OP='DELETE'OR NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)OR NEW.assigned_service_login::text<>session_user::text THEN RAISE EXCEPTION 'Actual immutable scoped media task required' USING ERRCODE='42501';END IF;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id;
 IF ad.operation_type IS DISTINCT FROM'player_media_operation.create'OR ad.content_hash IS DISTINCT FROM NEW.admission_hash OR c.worker_id IS DISTINCT FROM NEW.worker_id OR c.assigned_service_login IS DISTINCT FROM NEW.assigned_service_login THEN RAISE EXCEPTION 'Exact original accepted funding worker required' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT'THEN
  a:=ad.private_json::jsonb->'actor';PERFORM dreamecho_commerce.require_player_media_actor(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,(a->>'sessionEpoch')::bigint,(a->>'authorizationVersion')::bigint,a->>'subjectExpiresAt');task:=ad.admission_json::jsonb->'binding'->'task';
  SELECT * INTO v FROM dreamecho_operations.player_media_voice_projection WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND voice_grant_id=NEW.voice_grant_id;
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

CREATE OR REPLACE FUNCTION dreamecho_operations.record_player_media_stage(t text,p text,r text,o text,claim text,lease bigint,rec jsonb)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ob jsonb;old_record jsonb;
BEGIN
 PERFORM dreamecho_operations.player_media_worker_current(t,p,r,o,claim,lease,false);SELECT observation_json::jsonb INTO ob FROM dreamecho_operations.player_media_observations WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF ob->>'state'IS DISTINCT FROM'complete'OR ob->>'responseHash'IS DISTINCT FROM rec->>'contentHash'OR(ob->>'responseBytes')::bigint IS DISTINCT FROM(rec->>'byteSize')::bigint OR rec->>'objectVersionId'IS DISTINCT FROM'media_'||substr(rec->>'identityHash',8)OR(rec->>'durationMs')::bigint NOT BETWEEN 1 AND 120000 THEN RAISE EXCEPTION 'Actual verified byte observation required for durable stage intent' USING ERRCODE='42501';END IF;
 SELECT record_json::jsonb INTO old_record FROM dreamecho_operations.player_media_stages WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o FOR UPDATE;
 IF FOUND THEN IF old_record IS DISTINCT FROM rec THEN RAISE EXCEPTION 'Original stage identity conflict' USING ERRCODE='23514';END IF;RETURN;END IF;
 INSERT INTO dreamecho_operations.player_media_stages(tenant_id,principal_id,region,operation_id,identity_hash,object_version_id,content_hash,record_json,physical_state)VALUES(t,p,r,o,rec->>'identityHash',rec->>'objectVersionId',rec->>'contentHash',dreamecho_operations.routing_jcs_value(rec),CASE WHEN dreamecho_operations.player_media_bytes_erasure_allowed(t,p,r,o)THEN'ERASE_PENDING'ELSE'RETAINED'END);
END $$;

CREATE OR REPLACE FUNCTION dreamecho_operations.ack_player_media_erasure(t text,p text,r text,o text,obj text)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.player_media_execution_jobs%ROWTYPE;
BEGIN
 SELECT * INTO j FROM dreamecho_operations.player_media_execution_jobs WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o;
 IF j.assigned_service_login::text IS DISTINCT FROM session_user::text OR NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(j.instance_id,j.branch_id),false)OR dreamecho_operations.player_media_bytes_erasure_allowed(t,p,r,o)IS NOT TRUE THEN RAISE EXCEPTION 'Original assigned service and actual erased source required' USING ERRCODE='42501';END IF;
 UPDATE dreamecho_operations.player_media_stages SET physical_state='ERASED',acknowledged_at=clock_timestamp()WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=o AND object_version_id=obj AND physical_state='ERASE_PENDING';
 UPDATE dreamecho_asset.media_erasures e SET physical_state='ERASED',acknowledged_at=clock_timestamp()FROM dreamecho_operations.player_media_asset_origins x WHERE(e.tenant_id,e.principal_id,e.region,e.asset_id,e.asset_version)=(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)AND x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.operation_id=o AND e.object_version_id=obj AND e.physical_state='PENDING';
END $$;

CREATE OR REPLACE FUNCTION dreamecho_operations.guard_player_media_stage_state()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF(OLD.physical_state='ERASED'AND to_jsonb(NEW)IS DISTINCT FROM to_jsonb(OLD))OR(NEW.physical_state='RETAINED'AND OLD.physical_state<>'RETAINED')OR(NEW.physical_state='ERASED'AND OLD.physical_state<>'ERASE_PENDING')OR dreamecho_operations.player_media_bytes_erasure_allowed(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id)IS NOT TRUE THEN RAISE EXCEPTION 'Real irreversible source erasure transition required' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
DO $builtin_acl$DECLARE f record;BEGIN
 FOR f IN SELECT p.oid::regprocedure sig FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname IN('dreamecho_asset','dreamecho_operations')AND(p.proname LIKE '%provider_builtin%'OR p.proname IN('player_media_sample_voice_current','player_media_builtin_voice_current','player_media_builtin_license_current','player_media_builtin_world_delivery','player_media_builtin_voice_expiry','player_media_voice_record','player_media_voice_records','player_media_builtin_registry_matches','require_player_media_voice_registry','player_media_voice_origin','player_media_bytes_erasure_allowed'))LOOP EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.sig);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.sig);END LOOP;
END $builtin_acl$;
RESET ROLE;
