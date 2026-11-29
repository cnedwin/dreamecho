-- Private immutable playtest copies; never publication or author-table access.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_content.private_playtest_grants (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 grant_id dreamecho_identity.opaque_id NOT NULL CHECK(grant_id ~ '^de_playtestgrant_'),
 viewer_principal_id dreamecho_identity.opaque_id NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL,
 draft_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 content_hash dreamecho_identity.digest NOT NULL,
 source_etag text NOT NULL,
 locale text NOT NULL,
 world_version_id dreamecho_identity.opaque_id NOT NULL UNIQUE CHECK(world_version_id ~ '^de_worldversion_'),
 compiler_policy text NOT NULL CHECK(compiler_policy='dreamecho.private_playtest.public_projection.v1'),
 projection_hash dreamecho_identity.digest NOT NULL,
 cast_hash dreamecho_identity.digest NOT NULL,
 capability_hash dreamecho_identity.digest NOT NULL,
 content_version dreamecho_identity.digest NOT NULL,
 viewer_binding_hash dreamecho_identity.digest NOT NULL,
 pairing_configuration_hash dreamecho_identity.digest NOT NULL,
 core_login name NOT NULL,
 issuer_membership_id dreamecho_identity.opaque_id NOT NULL,
 viewer_membership_id dreamecho_identity.opaque_id NOT NULL,
 issuer_control_revision dreamecho_identity.safe_counter NOT NULL CHECK(issuer_control_revision>0),
 viewer_control_revision dreamecho_identity.safe_counter NOT NULL CHECK(viewer_control_revision>0),
 issuer_session_epoch dreamecho_identity.safe_counter NOT NULL,
 viewer_session_epoch dreamecho_identity.safe_counter NOT NULL,
 issuer_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(issuer_authorization_version>0),
 viewer_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(viewer_authorization_version>0),
 issuer_authority_generation dreamecho_identity.safe_counter NOT NULL CHECK(issuer_authority_generation>0),
 viewer_authority_generation dreamecho_identity.safe_counter NOT NULL CHECK(viewer_authority_generation>0),
 grant_metadata jsonb NOT NULL CHECK(jsonb_typeof(grant_metadata)='object'),
 character_ancestors jsonb NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(character_ancestors)='array'),
 grant_etag text NOT NULL CHECK(grant_etag ~ '^"de-playtest-[A-Za-z0-9_-]{43}"$'),
 projection_json text CHECK(projection_json IS NULL OR octet_length(projection_json) BETWEEN 2 AND 65536),
 create_operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE CHECK(create_operation_id ~ '^de_operation_'),
 created_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL CHECK(expires_at=created_at+interval '600 seconds'),
 PRIMARY KEY(tenant_id,principal_id,region,grant_id),
 UNIQUE(tenant_id,principal_id,region,grant_id,viewer_principal_id,world_version_id,projection_hash,content_version),
 UNIQUE(tenant_id,viewer_principal_id,region,grant_id),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,source_etag,locale)
 REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,content_hash,etag,locale),
 FOREIGN KEY(tenant_id,region,principal_id,viewer_principal_id)
 REFERENCES dreamecho_identity.playtest_pair_assignments(tenant_id,region,author_principal_id,viewer_principal_id)
);
CREATE INDEX private_playtest_logical_bucket ON dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,package_id,revision,grant_id);
CREATE INDEX private_playtest_body_bucket ON dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,content_hash,grant_id);

CREATE TABLE dreamecho_content.private_playtest_revocations (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 grant_id dreamecho_identity.opaque_id NOT NULL,
 kind text NOT NULL CHECK(kind IN('explicit_revocation','source_erasure','issuer_invalidated','expired_cleanup')),
 cause_scope text NOT NULL CHECK(cause_scope IN('owner_requested','logical_revision','world_owner_hash','character_owner_hash','issuer_witness','expiry')),
 cause_id text NOT NULL CHECK(length(cause_id) BETWEEN 1 AND 256),
 cause_hash dreamecho_identity.digest,
 operation_id dreamecho_identity.opaque_id UNIQUE,
 public_grant_revision smallint,
 public_etag text,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,grant_id,kind,cause_scope,cause_id),
 CHECK((kind='explicit_revocation' AND cause_scope='owner_requested' AND operation_id IS NOT NULL AND public_grant_revision=2 AND public_etag ~ '^"de-playtest-[A-Za-z0-9_-]{43}"$')
 OR(kind<>'explicit_revocation' AND operation_id IS NULL AND public_grant_revision IS NULL AND public_etag IS NULL)),
 CHECK((kind='explicit_revocation' AND public_grant_revision IS NOT NULL AND public_etag IS NOT NULL) OR kind<>'explicit_revocation'),
 CHECK((kind='source_erasure' AND cause_scope IN('logical_revision','world_owner_hash','character_owner_hash') AND cause_hash IS NOT NULL)
 OR(kind='issuer_invalidated' AND cause_scope='issuer_witness') OR(kind='expired_cleanup' AND cause_scope='expiry') OR(kind='explicit_revocation' AND cause_scope='owner_requested')),
 FOREIGN KEY(tenant_id,principal_id,region,grant_id) REFERENCES dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id)
);
CREATE UNIQUE INDEX private_playtest_explicit_once ON dreamecho_content.private_playtest_revocations(tenant_id,principal_id,region,grant_id) WHERE kind='explicit_revocation';
CREATE TABLE dreamecho_content.private_playtest_operation_receipts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE CHECK(operation_id ~ '^de_operation_'),
 operation_kind text NOT NULL CHECK(operation_kind IN('playtest.grant.create','playtest.grant.revoke')),
 target_id dreamecho_identity.opaque_id NOT NULL,
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 if_match text,
 grant_id dreamecho_identity.opaque_id NOT NULL,
 grant_metadata jsonb NOT NULL,
 grant_revision smallint NOT NULL CHECK((operation_kind='playtest.grant.create' AND grant_revision=1) OR(operation_kind='playtest.grant.revoke' AND grant_revision=2)),
 etag text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,idempotency_key),
 CHECK((operation_kind='playtest.grant.create' AND if_match IS NULL) OR(operation_kind='playtest.grant.revoke' AND if_match ~ '^"de-playtest-[A-Za-z0-9_-]{43}"$')),
 FOREIGN KEY(tenant_id,principal_id,region,grant_id) REFERENCES dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id)
);

-- Exact durable cleanup completion is installed by the owning Operations slice.
-- Until then all reservations remain held, even after revoke/expiry.
CREATE FUNCTION dreamecho_content.playtest_cleanup_completed(t text,p text,r text,g text) RETURNS boolean
 LANGUAGE sql SECURITY INVOKER SET search_path=pg_catalog AS $$ SELECT false $$;

-- This narrow RFC8785 writer is for fixed ASCII machine keys, safe integer
-- metadata and strings. It deliberately rejects floating point and foreign keys.
CREATE FUNCTION dreamecho_content.playtest_canonical_json(v jsonb) RETURNS text
 LANGUAGE plpgsql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE result text; k text; item jsonb; parts text[]:=ARRAY[]::text[];
BEGIN
 CASE jsonb_typeof(v)
 WHEN 'null' THEN RETURN 'null';
 WHEN 'boolean' THEN RETURN v::text;
 WHEN 'string' THEN RETURN v::text;
 WHEN 'number' THEN
  IF v::text !~ '^-?(0|[1-9][0-9]*)$' OR abs(v::numeric)>9007199254740991 THEN RAISE EXCEPTION 'Only exact safe integer metadata is canonicalized' USING ERRCODE='23514'; END IF;
  RETURN v::text;
 WHEN 'array' THEN
  FOR item IN SELECT value FROM jsonb_array_elements(v) LOOP parts=array_append(parts,dreamecho_content.playtest_canonical_json(item)); END LOOP;
  RETURN '['||array_to_string(parts,',')||']';
 WHEN 'object' THEN
  FOR k,item IN SELECT key,value FROM jsonb_each(v) ORDER BY key COLLATE "C" LOOP
   IF k !~ '^[A-Za-z][A-Za-z0-9]*$' THEN RAISE EXCEPTION 'Only fixed ASCII machine keys are canonicalized' USING ERRCODE='23514'; END IF;
   parts=array_append(parts,to_json(k)::text||':'||dreamecho_content.playtest_canonical_json(item));
  END LOOP;
  RETURN '{'||array_to_string(parts,',')||'}';
 ELSE RAISE EXCEPTION 'Unsupported metadata JSON' USING ERRCODE='23514';
 END CASE;
END $$;
CREATE FUNCTION dreamecho_content.playtest_digest(v jsonb) RETURNS text LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT 'sha256:'||encode(sha256(convert_to(dreamecho_content.playtest_canonical_json(v),'UTF8')),'hex')
$$;
CREATE FUNCTION dreamecho_content.playtest_timestamp(v timestamptz) RETURNS text LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT to_char(v AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS')||CASE WHEN rtrim(to_char(v AT TIME ZONE 'UTC','US'),'0')='' THEN '' ELSE '.'||rtrim(to_char(v AT TIME ZONE 'UTC','US'),'0') END||'Z'
$$;
CREATE FUNCTION dreamecho_content.private_playtest_version_json(g dreamecho_content.private_playtest_grants) RETURNS jsonb LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('worldVersionId',g.world_version_id,'contentRevision',jsonb_build_object('packageId',g.package_id,'draftId',g.draft_id,'revision',g.revision,'contentHash',g.content_hash,'etag',g.source_etag,'locale',g.locale),'compilerPolicy',g.compiler_policy,'projectionHash',g.projection_hash,'castHash',g.cast_hash,'capabilityHash',g.capability_hash,'contentVersion',g.content_version)
$$;
CREATE FUNCTION dreamecho_content.private_playtest_etag(g dreamecho_content.private_playtest_grants,n bigint) RETURNS text LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT '"de-playtest-'||translate(rtrim(encode(sha256(convert_to(dreamecho_content.playtest_canonical_json(jsonb_build_object('kind','dreamecho.private_playtest.grant_etag.v1','grantRevision',n,'grant',jsonb_build_object('grantId',g.grant_id,'version',dreamecho_content.private_playtest_version_json(g),'viewerBindingHash',g.viewer_binding_hash,'createdAt',dreamecho_content.playtest_timestamp(g.created_at),'expiresAt',dreamecho_content.playtest_timestamp(g.expires_at),'limits',jsonb_build_object('grantDurationSeconds',600,'maxWorldInstances',1,'maxRootBranches',1,'maxAcceptedTurns',16,'maxProjectionBytes',65536,'maxActors',2,'maxScenes',1)))),'UTF8')),'base64'),'='),'+/','-_')||'"'
$$;

DO $rls$ DECLARE n text; BEGIN
 FOREACH n IN ARRAY ARRAY['private_playtest_grants','private_playtest_revocations','private_playtest_operation_receipts'] LOOP
 EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);
 EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery',n);
 EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_core',n);
 EXECUTE format('CREATE POLICY playtest_author ON dreamecho_content.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 END LOOP;
END $rls$;
CREATE FUNCTION dreamecho_content.playtest_pair_readable(t text,p text,r text,v text) RETURNS boolean
 LANGUAGE sql SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r),false) OR
 (coalesce(dreamecho_operations.context_matches(t,v,r),false) AND EXISTS(
 SELECT 1 FROM dreamecho_identity.playtest_pair_assignments a WHERE a.tenant_id=t AND a.region=r AND a.author_principal_id=p AND a.viewer_principal_id=v AND a.core_login=session_user))
$$;
-- FOR SHARE applies UPDATE USING too. The actual UPDATE WITH CHECK remains owner-only.
CREATE POLICY playtest_viewer_lock ON dreamecho_content.private_playtest_grants FOR UPDATE TO dreamecho_core
 USING(dreamecho_content.playtest_pair_readable(tenant_id,principal_id,region,viewer_principal_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT UPDATE(projection_json) ON dreamecho_content.private_playtest_grants TO dreamecho_core;
CREATE POLICY playtest_viewer_marker_read ON dreamecho_content.private_playtest_revocations FOR SELECT TO dreamecho_core
 USING(EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=private_playtest_revocations.tenant_id AND g.principal_id=private_playtest_revocations.principal_id AND g.region=private_playtest_revocations.region AND g.grant_id=private_playtest_revocations.grant_id AND dreamecho_content.playtest_pair_readable(g.tenant_id,g.principal_id,g.region,g.viewer_principal_id)));

CREATE FUNCTION dreamecho_content.private_playtest_witness_matches(g dreamecho_content.private_playtest_grants) RETURNS boolean
 LANGUAGE sql SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_identity.playtest_pair_assignments a
 JOIN dreamecho_identity.playtest_participant_witnesses i ON i.tenant_id=a.tenant_id AND i.region=a.region AND i.principal_id=a.author_principal_id
 JOIN dreamecho_identity.playtest_participant_witnesses v ON v.tenant_id=a.tenant_id AND v.region=a.region AND v.principal_id=a.viewer_principal_id
 WHERE a.tenant_id=g.tenant_id AND a.region=g.region AND a.author_principal_id=g.principal_id AND a.viewer_principal_id=g.viewer_principal_id
 AND a.core_login=session_user AND a.core_login=g.core_login AND a.configuration_hash=g.pairing_configuration_hash
 AND a.author_membership_id=g.issuer_membership_id AND a.viewer_membership_id=g.viewer_membership_id
 AND i.participant_role='AUTHOR' AND v.participant_role='PLAYER'
 AND i.control_revision=g.issuer_control_revision AND v.control_revision=g.viewer_control_revision
 AND i.session_present AND v.session_present AND i.session_active AND v.session_active
 AND i.session_epoch=g.issuer_session_epoch AND v.session_epoch=g.viewer_session_epoch
 AND i.authorization_version=g.issuer_authorization_version AND v.authorization_version=g.viewer_authorization_version
 AND i.membership_present AND v.membership_present AND i.membership_id=g.issuer_membership_id AND v.membership_id=g.viewer_membership_id
 AND i.membership_authorization_version=g.issuer_authorization_version AND v.membership_authorization_version=g.viewer_authorization_version
 AND i.membership_valid_until>clock_timestamp() AND v.membership_valid_until>clock_timestamp()
 AND i.authority_present AND v.authority_present AND i.authority_ready AND v.authority_ready AND i.old_writer_fenced AND v.old_writer_fenced
 AND i.authority_generation=g.issuer_authority_generation AND v.authority_generation=g.viewer_authority_generation
 AND i.continuity_class IN('SAME_AUTHORITY_CONTINUOUS','NEW_AUTHORITY_PRESERVED') AND v.continuity_class IN('SAME_AUTHORITY_CONTINUOUS','NEW_AUTHORITY_PRESERVED')
 AND i.proof_expires_at>clock_timestamp() AND v.proof_expires_at>clock_timestamp()
 AND i.proof_hash IS NOT NULL AND v.proof_hash IS NOT NULL AND i.history_scope_hash IS NOT NULL AND v.history_scope_hash IS NOT NULL
 AND i.dispatch_budget_scope_hash IS NOT NULL AND v.dispatch_budget_scope_hash IS NOT NULL
 AND i.cluster_identity IS NOT NULL AND v.cluster_identity IS NOT NULL AND i.database_identity IS NOT NULL AND v.database_identity IS NOT NULL AND i.writer_identity IS NOT NULL AND v.writer_identity IS NOT NULL)
$$;

-- Invalidated PLAYER scopes cannot SELECT an old projection directly, including
-- while durable cleanup is paused. No recursion through this grants table.
CREATE POLICY playtest_viewer_read ON dreamecho_content.private_playtest_grants FOR SELECT TO dreamecho_core
 USING(dreamecho_content.playtest_pair_readable(tenant_id,principal_id,region,viewer_principal_id)
 AND projection_json IS NOT NULL AND expires_at>clock_timestamp()
 AND dreamecho_content.private_playtest_witness_matches(private_playtest_grants));

-- Ordinary MVCC predicate for Memory source_readable. It grants no lock or launch
-- capability; callers needing writes first take the opaque facade admission.
CREATE FUNCTION dreamecho_content.private_playtest_active(t text,p text,r text,gid text,v text) RETURNS boolean
 LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_grants g
 WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.grant_id=gid AND g.viewer_principal_id=v
 AND dreamecho_content.playtest_pair_readable(t,p,r,v) AND g.projection_json IS NOT NULL AND g.created_at<=clock_timestamp() AND g.expires_at>clock_timestamp()
 AND dreamecho_content.private_playtest_witness_matches(g)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_revocations z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.grant_id=gid))
$$;

CREATE FUNCTION dreamecho_content.guard_private_playtest_grant() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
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
 SELECT jsonb_build_object('schemaVersion','1','compilerPolicy',NEW.compiler_policy,'title',body->'title','synopsis',body->'synopsis',
 'scene',jsonb_build_object('sceneId',body->'scenes'->0->'sceneId','title',body->'scenes'->0->'title'),
 'characters',(SELECT jsonb_agg(jsonb_build_object('characterId',c->'characterId','displayName',c->'displayName','publicDescription',c->'publicDescription') ORDER BY c->>'characterId') FROM jsonb_array_elements(body->'characters') c),
 'compatibilityRequirements',jsonb_build_object('minReaderProtocol','1','presentationSchemaVersion','1','requiredCueKinds',jsonb_build_array('scene','dialogue','expression','gesture'),'decisionSemantics','core_validated_idempotent_v1','approvedFallbackSemanticIdentity',body->'compatibilityRequirements'->'approvedFallbackSemanticIdentity')) INTO expected;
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
CREATE TRIGGER private_playtest_grant_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.private_playtest_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_private_playtest_grant();

CREATE FUNCTION dreamecho_content.private_playtest_ancestors(t text,p text,r text,gid text,v text) RETURNS jsonb
 LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT g.character_ancestors FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.grant_id=gid AND g.viewer_principal_id=v AND dreamecho_content.private_playtest_active(t,p,r,gid,v)
$$;

CREATE FUNCTION dreamecho_content.guard_private_playtest_revocation() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.private_playtest_grants%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Playtest terminal causes are immutable' USING ERRCODE='23514'; END IF;
 SELECT * INTO STRICT g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=NEW.grant_id FOR UPDATE;
 IF NEW.kind='explicit_revocation' AND NEW.public_etag<>dreamecho_content.private_playtest_etag(g,2) THEN RAISE EXCEPTION 'Explicit revoke seal mismatch' USING ERRCODE='23514'; END IF;
 IF NEW.kind='source_erasure' AND NOT(
 (NEW.cause_scope='world_owner_hash' AND NEW.cause_hash=g.content_hash AND EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.content_hash=g.content_hash AND z.erasure_id=NEW.cause_id)) OR
 (NEW.cause_scope='logical_revision' AND EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.package_id=g.package_id AND z.revision=g.revision AND z.erasure_id=NEW.cause_id)) OR
 (NEW.cause_scope='character_owner_hash' AND EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z JOIN dreamecho_content.draft_character_dependencies d ON d.tenant_id=z.tenant_id AND d.principal_id=z.principal_id AND d.region=z.region AND d.character_content_hash=z.content_hash WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.content_hash=NEW.cause_hash AND z.erasure_id=NEW.cause_id AND d.package_id=g.package_id AND d.revision=g.revision))) THEN RAISE EXCEPTION 'Source cause lacks exact logical provenance' USING ERRCODE='23514'; END IF;
 IF NEW.kind='issuer_invalidated' AND dreamecho_content.private_playtest_witness_matches(g) THEN RAISE EXCEPTION 'Issuer is still valid' USING ERRCODE='23514'; END IF;
 IF NEW.kind='expired_cleanup' AND g.expires_at>clock_timestamp() THEN RAISE EXCEPTION 'Grant is not expired' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER private_playtest_revocation_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.private_playtest_revocations FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_private_playtest_revocation();
CREATE FUNCTION dreamecho_content.redact_private_playtest() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 UPDATE dreamecho_content.private_playtest_grants SET projection_json=NULL WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=NEW.grant_id AND projection_json IS NOT NULL;
 RETURN NEW;
END $$;
CREATE TRIGGER private_playtest_redact AFTER INSERT ON dreamecho_content.private_playtest_revocations FOR EACH ROW EXECUTE FUNCTION dreamecho_content.redact_private_playtest();

CREATE FUNCTION dreamecho_content.invalidate_source_playtests() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE ids text[]; gid text; scope_kind text; event_id text; event_hash text;
BEGIN
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 scope_kind=CASE TG_TABLE_NAME WHEN 'draft_suppressions' THEN 'world_owner_hash' WHEN 'draft_revision_suppressions' THEN 'logical_revision' ELSE 'character_owner_hash' END;
 event_id=CASE WHEN TG_TABLE_NAME='draft_character_erasure_edges' THEN to_jsonb(NEW)->>'source_erasure_id' ELSE to_jsonb(NEW)->>'erasure_id' END;
 event_hash=CASE WHEN TG_TABLE_NAME='draft_character_erasure_edges' THEN to_jsonb(NEW)->>'source_content_hash' ELSE to_jsonb(NEW)->>'content_hash' END;
 SELECT array_agg(grant_id ORDER BY grant_id) INTO ids FROM (SELECT g.grant_id FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region
 AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id)
 AND ((scope_kind='world_owner_hash' AND g.content_hash=event_hash) OR
 (scope_kind='logical_revision' AND g.package_id=to_jsonb(NEW)->>'package_id' AND g.revision=(to_jsonb(NEW)->>'revision')::bigint) OR
 (scope_kind='character_owner_hash' AND EXISTS(SELECT 1 FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=g.tenant_id AND d.principal_id=g.principal_id AND d.region=g.region AND d.package_id=g.package_id AND d.revision=g.revision AND d.character_content_hash=event_hash))) LIMIT 33) q;
 IF coalesce(array_length(ids,1),0)>32 THEN RAISE EXCEPTION 'Playtest erasure fanout exceeded hard bound' USING ERRCODE='23514'; END IF;
 FOREACH gid IN ARRAY coalesce(ids,ARRAY[]::text[]) LOOP
  INSERT INTO dreamecho_content.private_playtest_revocations(tenant_id,principal_id,region,grant_id,kind,cause_scope,cause_id,cause_hash,created_at) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,gid,'source_erasure',scope_kind,event_id,event_hash,clock_timestamp()) ON CONFLICT DO NOTHING;
 END LOOP;
 RETURN NEW;
END $$;
CREATE TRIGGER private_playtest_world_erasure AFTER INSERT ON dreamecho_content.draft_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.invalidate_source_playtests();
CREATE TRIGGER private_playtest_logical_erasure AFTER INSERT ON dreamecho_content.draft_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.invalidate_source_playtests();
CREATE TRIGGER private_playtest_character_erasure AFTER INSERT ON dreamecho_content.character_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.invalidate_source_playtests();
CREATE TRIGGER private_playtest_character_edge_erasure AFTER INSERT ON dreamecho_content.draft_character_erasure_edges FOR EACH ROW EXECUTE FUNCTION dreamecho_content.invalidate_source_playtests();

CREATE FUNCTION dreamecho_content.close_private_playtest() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.private_playtest_grants%ROWTYPE; c dreamecho_content.private_playtest_operation_receipts%ROWTYPE;
BEGIN
 SELECT * INTO STRICT g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=NEW.grant_id;
 SELECT * INTO c FROM dreamecho_content.private_playtest_operation_receipts WHERE tenant_id=g.tenant_id AND principal_id=g.principal_id AND region=g.region AND operation_id=g.create_operation_id;
 IF c.operation_id IS NULL OR c.operation_kind<>'playtest.grant.create' OR c.target_id<>g.package_id OR c.grant_id<>g.grant_id OR c.grant_metadata IS DISTINCT FROM g.grant_metadata OR c.grant_revision<>1 OR c.etag<>g.grant_etag OR c.created_at<>g.created_at THEN RAISE EXCEPTION 'Grant requires exact original metadata receipt' USING ERRCODE='23514'; END IF;
 IF TG_TABLE_NAME='private_playtest_operation_receipts' THEN
  IF NEW.operation_kind='playtest.grant.revoke' THEN
   IF NEW.target_id<>g.grant_id OR NEW.if_match<>g.grant_etag OR NEW.grant_metadata IS DISTINCT FROM g.grant_metadata OR NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_revocations z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.grant_id=g.grant_id AND z.kind='explicit_revocation' AND z.operation_id=NEW.operation_id AND z.public_etag=NEW.etag AND z.created_at=NEW.created_at) THEN RAISE EXCEPTION 'Revoke receipt requires exact terminal command' USING ERRCODE='23514'; END IF;
  ELSIF NEW.operation_id<>g.create_operation_id THEN RAISE EXCEPTION 'Create receipt has a different original operation' USING ERRCODE='23514'; END IF;
 ELSIF TG_TABLE_NAME='private_playtest_revocations' THEN
  IF NEW.kind='explicit_revocation' AND NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_operation_receipts r WHERE r.tenant_id=g.tenant_id AND r.principal_id=g.principal_id AND r.region=g.region AND r.grant_id=g.grant_id AND r.operation_id=NEW.operation_id AND r.operation_kind='playtest.grant.revoke' AND r.etag=NEW.public_etag AND r.grant_metadata=g.grant_metadata AND r.created_at=NEW.created_at) THEN RAISE EXCEPTION 'Explicit revoke requires exact original receipt' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER private_playtest_grant_closed AFTER INSERT ON dreamecho_content.private_playtest_grants DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_private_playtest();
CREATE CONSTRAINT TRIGGER private_playtest_receipt_closed AFTER INSERT ON dreamecho_content.private_playtest_operation_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_private_playtest();
CREATE CONSTRAINT TRIGGER private_playtest_revoke_closed AFTER INSERT ON dreamecho_content.private_playtest_revocations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_private_playtest();
CREATE TRIGGER private_playtest_receipt_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.private_playtest_operation_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();

REVOKE ALL ON FUNCTION dreamecho_content.guard_private_playtest_grant(),dreamecho_content.guard_private_playtest_revocation(),dreamecho_content.redact_private_playtest(),dreamecho_content.invalidate_source_playtests(),dreamecho_content.close_private_playtest() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_content.playtest_cleanup_completed(text,text,text,text),dreamecho_content.playtest_pair_readable(text,text,text,text),dreamecho_content.private_playtest_witness_matches(dreamecho_content.private_playtest_grants),dreamecho_content.private_playtest_active(text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_content.private_playtest_ancestors(text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.private_playtest_ancestors(text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_content.playtest_canonical_json(jsonb),dreamecho_content.playtest_digest(jsonb),dreamecho_content.playtest_timestamp(timestamptz),dreamecho_content.private_playtest_version_json(dreamecho_content.private_playtest_grants),dreamecho_content.private_playtest_etag(dreamecho_content.private_playtest_grants,bigint) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.playtest_canonical_json(jsonb),dreamecho_content.playtest_digest(jsonb),dreamecho_content.playtest_timestamp(timestamptz),dreamecho_content.private_playtest_version_json(dreamecho_content.private_playtest_grants),dreamecho_content.private_playtest_etag(dreamecho_content.private_playtest_grants,bigint) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_content.playtest_cleanup_completed(text,text,text,text),dreamecho_content.playtest_pair_readable(text,text,text,text),dreamecho_content.private_playtest_witness_matches(dreamecho_content.private_playtest_grants),dreamecho_content.private_playtest_active(text,text,text,text,text) TO dreamecho_core;
RESET ROLE;
