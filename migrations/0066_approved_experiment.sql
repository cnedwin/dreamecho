-- Independent approved-experiment admission. The 0063 catalog alone grants none.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_content.publication_rehearsal_probe_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,submission_id dreamecho_identity.opaque_id NOT NULL,idempotency_key text NOT NULL CHECK(idempotency_key~'^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 private_rehearsal_grant_id dreamecho_identity.opaque_id NOT NULL,report_id dreamecho_identity.opaque_id NOT NULL,receipt_json jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,submission_id,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,submission_id)REFERENCES dreamecho_content.publication_ugc_submissions,
 FOREIGN KEY(tenant_id,principal_id,region,private_rehearsal_grant_id)REFERENCES dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id),
 FOREIGN KEY(tenant_id,principal_id,region,report_id)REFERENCES dreamecho_content.publication_ugc_validation_reports,
 CHECK(octet_length(receipt_json::text)BETWEEN 2 AND 16384)
);
CREATE TABLE dreamecho_content.approved_experiment_access_grants(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL CHECK(grant_id~'^de_contentgrant_[0-9a-hjkmnp-tv-z]{26}$'),
 author_principal_id dreamecho_identity.opaque_id NOT NULL,publication_id dreamecho_identity.opaque_id NOT NULL,publication_hash dreamecho_identity.digest NOT NULL,publication_binding_hash dreamecho_identity.digest NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,world_version_id dreamecho_identity.opaque_id NOT NULL,compiler_policy text NOT NULL CHECK(compiler_policy='dreamecho.approved_experiment.public_projection.v1'),
 projection_hash dreamecho_identity.digest NOT NULL,projection_json text,content_version dreamecho_identity.digest NOT NULL,grant_json jsonb NOT NULL,
 viewer_session_epoch bigint NOT NULL,viewer_authorization_version bigint NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,created_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,grant_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id),
 UNIQUE(tenant_id,principal_id,region,grant_id,instance_id,branch_id,projection_hash,content_version),
 FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,author_principal_id,region,publication_id)REFERENCES dreamecho_content.publication_ugc_publications(tenant_id,principal_id,region,publication_id),
 CHECK(expires_at>created_at AND expires_at<=created_at+interval'1 hour'),
 CHECK(projection_json IS NULL OR(octet_length(projection_json)BETWEEN 2 AND 131072 AND projection_hash=dreamecho_commerce.performance_account_raw_hash(projection_json))),
 CHECK(grant_json->>'grantId'=grant_id AND grant_json->>'projectionHash'=projection_hash AND grant_json->>'contentVersion'=content_version)
);
CREATE TABLE dreamecho_content.approved_experiment_revocations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,
 reason text NOT NULL CHECK(reason IN('publication_withdrawn','source_erased','explicit_owner_revocation')),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,grant_id),FOREIGN KEY(tenant_id,principal_id,region,grant_id)REFERENCES dreamecho_content.approved_experiment_access_grants
);

DO $experiment_content_rls$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['publication_rehearsal_probe_commands','approved_experiment_access_grants','approved_experiment_revocations']LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY experiment_content_gate ON dreamecho_content.%I TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))WITH CHECK(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))',n);
  EXECUTE format('CREATE POLICY experiment_content_admin ON dreamecho_content.%I TO dreamecho_migration_owner USING(true)WITH CHECK(true)',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_publication_gate',n);
  IF n<>'approved_experiment_access_grants'THEN EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_content.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);END IF;
 END LOOP;
END $experiment_content_rls$;
CREATE POLICY experiment_probe_original_owner ON dreamecho_content.publication_rehearsal_probe_commands FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT ON dreamecho_content.publication_rehearsal_probe_commands TO dreamecho_core;
GRANT UPDATE(projection_json)ON dreamecho_content.approved_experiment_access_grants TO dreamecho_publication_gate;

-- Read-only metadata for a real exact rehearsal. No input, candidate, dialogue,
-- private character configuration or license attestation body is returned.
DO $experiment_probe_metadata$ DECLARE n text;ns text;tb text;BEGIN
 FOREACH n IN ARRAY ARRAY['content.private_playtest_grants','content.private_playtest_revocations','identity.playtest_pair_assignments','identity.playtest_participant_witnesses','world.instance_entry_bindings','world.instances','world.branches','world.events','world.runtime_scenes','world.runtime_characters','memory.content_ingress_origins','memory.sources','memory.acquisitions','memory.source_grants','memory.disclosure_grants','interaction.commit_receipts','operations.interaction_evidence']LOOP
  ns:='dreamecho_'||split_part(n,'.',1);tb:=split_part(n,'.',2);EXECUTE format('GRANT SELECT ON %I.%I TO dreamecho_publication_gate',ns,tb);
  EXECUTE format('CREATE POLICY approved_probe_metadata ON %I.%I FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))',ns,tb);
 END LOOP;
END $experiment_probe_metadata$;
GRANT USAGE ON SCHEMA dreamecho_world,dreamecho_memory,dreamecho_interaction TO dreamecho_publication_gate;
GRANT EXECUTE ON FUNCTION dreamecho_content.private_playtest_active(text,text,text,text,text),dreamecho_content.private_playtest_witness_matches(dreamecho_content.private_playtest_grants),dreamecho_content.playtest_pair_readable(text,text,text,text)TO dreamecho_publication_gate;

CREATE FUNCTION dreamecho_content.approved_experiment_player(t text,p text,r text,e bigint,a bigint,until_at timestamptz)RETURNS timestamptz LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE deadline timestamptz;BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR until_at IS NULL OR until_at<=clock_timestamp()THEN RAISE EXCEPTION 'Actual PLAYER owner required' USING ERRCODE='42501';END IF;
 SELECT least(m.valid_until,until_at)INTO deadline FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.principal_id,c.region)=(t,p,r)AND c.active AND c.session_epoch=e AND c.authorization_version=a AND m.authorization_version=a AND m.role_name='PLAYER'FOR SHARE OF c,m;
 IF deadline IS NULL OR deadline<=clock_timestamp()THEN RAISE EXCEPTION 'Current PLAYER membership required' USING ERRCODE='42501';END IF;RETURN deadline;
END $$;

-- The old fixture/private identities retain their complete old branches. A new
-- operation discriminator does not use target_grant_id/private_receipt_json.
ALTER TABLE dreamecho_world.creation_receipts DROP CONSTRAINT creation_receipts_operation_type_check;
ALTER TABLE dreamecho_world.creation_receipts ADD CONSTRAINT creation_receipts_operation_type_check CHECK(operation_type IN('world.create','playtest.world.create','approved_experiment.world.create'));
ALTER TABLE dreamecho_world.creation_receipts DROP CONSTRAINT private_creation_identity;
ALTER TABLE dreamecho_world.creation_receipts ADD CONSTRAINT private_creation_identity CHECK(
 (operation_type='world.create'AND operation_id IS NULL AND target_grant_id IS NULL AND private_receipt_json IS NULL)OR
 (operation_type='playtest.world.create'AND operation_id IS NOT NULL AND target_grant_id IS NOT NULL AND private_receipt_json IS NOT NULL AND octet_length(private_receipt_json)BETWEEN 2 AND 65536)OR
 (operation_type='approved_experiment.world.create'AND operation_id IS NOT NULL AND target_grant_id IS NULL AND private_receipt_json IS NULL AND client_capabilities_json IS NOT NULL));
CREATE TABLE dreamecho_world.approved_experiment_entries(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 grant_id dreamecho_identity.opaque_id NOT NULL,grant_author_principal_id dreamecho_identity.opaque_id NOT NULL,publication_id dreamecho_identity.opaque_id NOT NULL,publication_hash dreamecho_identity.digest NOT NULL,
 world_version_id dreamecho_identity.opaque_id NOT NULL,projection_hash dreamecho_identity.digest NOT NULL,content_version dreamecho_identity.digest NOT NULL,ingress_source_id dreamecho_identity.opaque_id NOT NULL,creation_operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 binding_hash dreamecho_identity.digest NOT NULL,origin_json jsonb NOT NULL,binding_json bytea NOT NULL,receipt_json bytea NOT NULL,idempotency_key text NOT NULL,request_fingerprint dreamecho_identity.digest NOT NULL,created_at timestamptz NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id),UNIQUE(tenant_id,principal_id,region,idempotency_key),UNIQUE(tenant_id,principal_id,region,grant_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.creation_receipts(tenant_id,principal_id,region,instance_id,branch_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.instance_catalog(tenant_id,principal_id,region,instance_id,branch_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,grant_id,instance_id,branch_id,projection_hash,content_version)REFERENCES dreamecho_content.approved_experiment_access_grants(tenant_id,principal_id,region,grant_id,instance_id,branch_id,projection_hash,content_version)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id)REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id)DEFERRABLE INITIALLY DEFERRED,
 CHECK(octet_length(binding_json)BETWEEN 2 AND 32768 AND octet_length(receipt_json)BETWEEN 2 AND 65536),
 CHECK(binding_hash=dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.approved_experiment.entry_binding.v1','binding',convert_from(binding_json,'UTF8')::jsonb-'bindingHash')))
);
ALTER TABLE dreamecho_content.approved_experiment_access_grants ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.approved_experiment_entries(tenant_id,principal_id,region,instance_id,branch_id)DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_world.approved_experiment_entries ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_world.approved_experiment_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY approved_world_owner ON dreamecho_world.approved_experiment_entries TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY approved_world_gate ON dreamecho_world.approved_experiment_entries FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
REVOKE ALL ON dreamecho_world.approved_experiment_entries FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;GRANT SELECT,INSERT ON dreamecho_world.approved_experiment_entries TO dreamecho_core;GRANT SELECT ON dreamecho_world.approved_experiment_entries TO dreamecho_publication_gate;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.approved_experiment_entries FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

ALTER TABLE dreamecho_memory.sources DROP CONSTRAINT sources_source_kind_check;
ALTER TABLE dreamecho_memory.sources ADD CONSTRAINT sources_source_kind_check CHECK(source_kind IN('message','event','memory','delivery','stream','checkpoint','translation','tts','image','export','context','profile','asset','content_playtest_projection','content_approved_experiment_projection'));
CREATE TABLE dreamecho_memory.approved_experiment_ingress(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,grant_author_principal_id dreamecho_identity.opaque_id NOT NULL,projection_hash dreamecho_identity.digest NOT NULL,content_version dreamecho_identity.digest NOT NULL,creation_operation_id dreamecho_identity.opaque_id NOT NULL,
 origin_json jsonb NOT NULL,scene_id dreamecho_identity.opaque_id NOT NULL,imported_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id)REFERENCES dreamecho_world.approved_experiment_entries(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id)REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,grant_id,instance_id,branch_id,projection_hash,content_version)REFERENCES dreamecho_content.approved_experiment_access_grants(tenant_id,principal_id,region,grant_id,instance_id,branch_id,projection_hash,content_version)DEFERRABLE INITIALLY DEFERRED,
 CHECK(expires_at>imported_at AND source_id~'^de_source_[0-9a-hjkmnp-tv-z]{26}$'AND scene_id~'^de_scene_[0-9a-hjkmnp-tv-z]{26}$')
);
CREATE TABLE dreamecho_memory.approved_experiment_initial_observers(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,source_id dreamecho_identity.opaque_id NOT NULL,
 observer_id dreamecho_identity.opaque_id NOT NULL,observation_id dreamecho_identity.opaque_id NOT NULL,scene_id dreamecho_identity.opaque_id NOT NULL,imported_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,observation_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id)REFERENCES dreamecho_memory.approved_experiment_ingress DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,observer_id)REFERENCES dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id)DEFERRABLE INITIALLY DEFERRED,
 CHECK(observer_id~'^de_character_[0-9a-hjkmnp-tv-z]{26}$'AND observation_id~'^de_observation_[0-9a-hjkmnp-tv-z]{26}$')
);
DO $approved_memory_rls$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['approved_experiment_ingress','approved_experiment_initial_observers']LOOP
  EXECUTE format('ALTER TABLE dreamecho_memory.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_memory.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY approved_memory_owner ON dreamecho_memory.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))',n);
  EXECUTE format('CREATE POLICY approved_memory_gate ON dreamecho_memory.%I FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_memory.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_memory.%I TO dreamecho_core',n);EXECUTE format('GRANT SELECT ON dreamecho_memory.%I TO dreamecho_publication_gate',n);EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;
END $approved_memory_rls$;

CREATE FUNCTION dreamecho_content.read_publication_for_experiment(t text,p text,r text,e bigint,a bigint,until_at timestamptz,author text,id text,h text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE pub dreamecho_content.publication_ugc_publications%ROWTYPE;s dreamecho_content.publication_ugc_submissions%ROWTYPE;review dreamecho_content.publication_ugc_reviews%ROWTYPE;v jsonb;deadline timestamptz;policy_until timestamptz;review_until timestamptz;body jsonb;features jsonb:='[]';BEGIN
 deadline:=dreamecho_content.approved_experiment_player(t,p,r,e,a,until_at);
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,author,r)::text,0));
 SELECT * INTO pub FROM dreamecho_content.publication_ugc_publications q WHERE(q.tenant_id,q.principal_id,q.region,q.publication_id,q.publication_hash)=(t,author,r,id,h)FOR SHARE;
 IF NOT FOUND OR pub.world_version_id IS NULL OR EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_withdrawals q WHERE(q.tenant_id,q.principal_id,q.region,q.publication_id)=(t,author,r,id))THEN RAISE EXCEPTION 'Live published World required' USING ERRCODE='P6304';END IF;
 SELECT * INTO s FROM dreamecho_content.publication_ugc_submissions q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,author,r,pub.submission_id);
 IF s.preview_json IS NULL OR s.binding_json#>>'{target,kind}'IS DISTINCT FROM'world'THEN RAISE EXCEPTION 'Readable World source required' USING ERRCODE='P6304';END IF;
 v:=dreamecho_content.publication_ugc_require_bound(t,author,r,s.binding_json,true);
 SELECT * INTO review FROM dreamecho_content.publication_ugc_reviews q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,author,r,s.submission_id);
 SELECT q.valid_until INTO review_until FROM dreamecho_content.publication_ugc_reviewer_authorizations q WHERE(q.tenant_id,q.principal_id,q.region,q.authorization_id,q.reviewer_principal_id,q.policy_hash)=(t,author,r,review.reviewer_authorization_id,review.reviewer_principal_id,s.binding_json->>'policyHash')AND q.revoked_at IS NULL AND q.valid_until>clock_timestamp()FOR SHARE;
 IF review_until IS NULL OR review.decision IS DISTINCT FROM'approve'OR v->>'reportHash'IS DISTINCT FROM review.report_hash THEN RAISE EXCEPTION 'Original live report and independent approval required' USING ERRCODE='P6301';END IF;
 SELECT q.valid_until INTO policy_until FROM dreamecho_content.publication_ugc_policies q WHERE(q.tenant_id,q.region,q.policy_hash)=(t,r,s.binding_json->>'policyHash')AND q.enabled AND q.valid_until>clock_timestamp()FOR SHARE;
 deadline:=least(deadline,(v->>'validUntil')::timestamptz,policy_until,review_until,dreamecho_content.publication_ugc_author_until(t,author,r));
 -- Only finite feature metadata is returned, never private author content.
 SELECT b.definition_json::jsonb INTO body FROM dreamecho_content.private_definition_bodies b WHERE(b.tenant_id,b.principal_id,b.region,b.content_hash)=(t,author,r,s.binding_json#>>'{target,contentHash}')AND b.body_state='ACTIVE';
 IF body IS NULL THEN RAISE EXCEPTION 'Actual immutable author source required' USING ERRCODE='P6304';END IF;
 IF jsonb_array_length(coalesce(body->'characterReferences','[]'))>0 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'characters')c WHERE coalesce(c->'casting','null')<>'null'::jsonb)THEN features:=features||jsonb_build_array('actor_configuration');END IF;
 IF jsonb_array_length(coalesce(body#>'{assetManifest,assets}','[]'))>0 OR jsonb_array_length(coalesce(body#>'{worldAuthoring,mediaDeclarations}','[]'))>0 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'characters')c WHERE c?'avatarAsset')THEN features:=features||jsonb_build_array('media');END IF;
 IF jsonb_array_length(coalesce(body#>'{sourceManifest,sources}','[]'))>0 OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'characters')c WHERE jsonb_array_length(coalesce(c->'initialKnowledgeSources','[]'))>0)THEN features:=features||jsonb_build_array('initial_knowledge');END IF;
 IF jsonb_array_length(body->'scenes')<>1 THEN features:=features||jsonb_build_array('multiple_scenes');END IF;
 IF coalesce(body#>'{worldAuthoring,gameplay}','null')<>'null'::jsonb OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'scenes')c WHERE jsonb_array_length(coalesce(c->'authoredChoices','[]'))>0 OR jsonb_array_length(coalesce(c->'authoredChoiceConsequences','[]'))>0 OR jsonb_array_length(coalesce(c->'authoredSceneTransitions','[]'))>0)THEN features:=features||jsonb_build_array('gameplay');END IF;
 IF body?'directorConfiguration'THEN features:=features||jsonb_build_array('director');END IF;
 IF deadline IS NULL OR deadline<=clock_timestamp()THEN RAISE EXCEPTION 'Current Content access deadline required' USING ERRCODE='P6301';END IF;
 RETURN jsonb_build_object('publicationId',id,'authorPrincipalId',author,'publicationHash',h,'worldVersionId',pub.world_version_id,'binding',s.binding_json,'preview',s.preview_json,'unsupportedFeatures',features,'validUntil',dreamecho_content.playtest_timestamp(deadline));
END $$;

CREATE FUNCTION dreamecho_content.approved_experiment_expected_projection(pub dreamecho_content.publication_ugc_publications,s dreamecho_content.publication_ugc_submissions)RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE src jsonb:=s.preview_json->'projection';story jsonb:=coalesce(src->'worldStory','{}');opening jsonb;BEGIN
 IF s.preview_json->>'kind'IS DISTINCT FROM'world'OR jsonb_array_length(src->'characters')<>2 OR jsonb_array_length(coalesce(src->'scenes',jsonb_build_array(src->'scene')))<>1 THEN RAISE EXCEPTION 'Starter source topology unsupported' USING ERRCODE='P6301';END IF;
 opening:=coalesce(story->'opening',jsonb_build_object('narration','','lines','[]'::jsonb,'suggestions','[]'::jsonb));
 RETURN jsonb_build_object('schemaVersion','1','compilerPolicy','dreamecho.approved_experiment.public_projection.v1','publicationId',pub.publication_id,'publicationHash',pub.publication_hash,'publicationBindingHash',s.binding_hash,'title',src->'title','synopsis',src->'synopsis','scene',jsonb_build_object('sceneId',src->'scene'->'sceneId','title',src->'scene'->'title','description',coalesce(src->'scene'->>'description','')),'characters',(SELECT jsonb_agg(x ORDER BY x->>'characterId')FROM jsonb_array_elements(src->'characters')x),'worldStory',jsonb_build_object('background',coalesce(story->>'background',''),'playerIdentity',coalesce(story->>'playerIdentity',''),'rules',coalesce(story->>'rules',''),'opening',opening),'compatibilityRequirements',jsonb_set(src->'compatibilityRequirements','{requiredCueKinds}','["scene","dialogue","expression","gesture"]'::jsonb));
END $$;
CREATE FUNCTION dreamecho_content.create_approved_experiment_grant(t text,p text,r text,raw jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE prepared jsonb;pub dreamecho_content.publication_ugc_publications%ROWTYPE;s dreamecho_content.publication_ugc_submissions%ROWTYPE;expected jsonb;grant_json jsonb;started timestamptz;deadline timestamptz;source text;version text;BEGIN
 IF NOT(raw?&ARRAY['operationId','grantId','instanceId','branchId','authorPrincipalId','publicationId','publicationHash','validForSeconds','sessionEpoch','authorizationVersion','subjectExpiresAt','projection','projectionHash','contentVersion'])OR dreamecho_operations.object_matches(raw->>'instanceId',raw->>'branchId')IS NOT TRUE OR raw->>'grantId'!~'^de_contentgrant_[0-9a-hjkmnp-tv-z]{26}$'OR(raw->>'validForSeconds')::bigint NOT BETWEEN 60 AND 3600 THEN RAISE EXCEPTION 'Exact actual player-owned experiment request required' USING ERRCODE='42501';END IF;
 prepared:=dreamecho_content.read_publication_for_experiment(t,p,r,(raw->>'sessionEpoch')::bigint,(raw->>'authorizationVersion')::bigint,(raw->>'subjectExpiresAt')::timestamptz,raw->>'authorPrincipalId',raw->>'publicationId',raw->>'publicationHash');IF jsonb_array_length(prepared->'unsupportedFeatures')<>0 THEN RAISE EXCEPTION 'Unsupported starter feature requires a later approved protocol' USING ERRCODE='P6301';END IF;
 SELECT * INTO pub FROM dreamecho_content.publication_ugc_publications q WHERE(q.tenant_id,q.principal_id,q.region,q.publication_id)=(t,raw->>'authorPrincipalId',r,raw->>'publicationId');SELECT * INTO s FROM dreamecho_content.publication_ugc_submissions q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,raw->>'authorPrincipalId',r,pub.submission_id);
 expected:=dreamecho_content.approved_experiment_expected_projection(pub,s);source:=dreamecho_content.playtest_canonical_json(expected);version:=dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.approved_experiment.content_version.v1','publicationHash',pub.publication_hash,'publicationBindingHash',s.binding_hash,'projectionHash',dreamecho_commerce.performance_account_raw_hash(source),'compilerPolicy','dreamecho.approved_experiment.public_projection.v1'));
 IF raw->'projection'IS DISTINCT FROM expected OR raw->>'projectionHash'IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(source)OR raw->>'contentVersion'IS DISTINCT FROM version THEN RAISE EXCEPTION 'Exact Core projection compiled from this approved source required' USING ERRCODE='23514';END IF;
 started:=clock_timestamp();deadline:=least((prepared->>'validUntil')::timestamptz,started+make_interval(secs=>(raw->>'validForSeconds')::integer));IF deadline<=started THEN RAISE EXCEPTION 'Current real Content lease required' USING ERRCODE='P6301';END IF;
 grant_json:=jsonb_build_object('schemaVersion','1','grantId',raw->>'grantId','viewerPrincipalId',p,'authorPrincipalId',pub.principal_id,'publicationId',pub.publication_id,'publicationHash',pub.publication_hash,'publicationBindingHash',s.binding_hash,'worldVersionId',pub.world_version_id,'compilerPolicy','dreamecho.approved_experiment.public_projection.v1','locale',s.binding_json->>'locale','projectionHash',raw->>'projectionHash','contentVersion',version,'createdAt',dreamecho_content.playtest_timestamp(started),'expiresAt',dreamecho_content.playtest_timestamp(deadline));
 INSERT INTO dreamecho_content.approved_experiment_access_grants(tenant_id,principal_id,region,grant_id,author_principal_id,publication_id,publication_hash,publication_binding_hash,instance_id,branch_id,world_version_id,compiler_policy,projection_hash,projection_json,content_version,grant_json,viewer_session_epoch,viewer_authorization_version,operation_id,created_at,expires_at)VALUES(t,p,r,raw->>'grantId',pub.principal_id,pub.publication_id,pub.publication_hash,s.binding_hash,raw->>'instanceId',raw->>'branchId',pub.world_version_id,'dreamecho.approved_experiment.public_projection.v1',raw->>'projectionHash',source,version,grant_json,(raw->>'sessionEpoch')::bigint,(raw->>'authorizationVersion')::bigint,raw->>'operationId',started,deadline);
 RETURN jsonb_build_object('grant',grant_json,'projection',expected,'databaseNow',dreamecho_content.playtest_timestamp(clock_timestamp()));
END $$;

CREATE FUNCTION dreamecho_content.approved_experiment_grant_active(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.approved_experiment_access_grants%ROWTYPE;s dreamecho_content.publication_ugc_submissions%ROWTYPE;pub dreamecho_content.publication_ugc_publications%ROWTYPE;review dreamecho_content.publication_ugc_reviews%ROWTYPE;v jsonb;BEGIN
 IF t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN RETURN false;END IF;
 SELECT * INTO g FROM dreamecho_content.approved_experiment_access_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.grant_id)=(t,p,r,i,b,id);
 IF NOT FOUND OR g.expires_at<=clock_timestamp()OR g.projection_json IS NULL OR EXISTS(SELECT 1 FROM dreamecho_content.approved_experiment_revocations z WHERE(z.tenant_id,z.principal_id,z.region,z.grant_id)=(t,p,r,id))OR NOT EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.principal_id,c.region)=(t,p,r)AND c.active AND c.session_epoch=g.viewer_session_epoch AND c.authorization_version=g.viewer_authorization_version AND m.role_name='PLAYER'AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp())THEN RETURN false;END IF;
 SELECT * INTO pub FROM dreamecho_content.publication_ugc_publications q WHERE(q.tenant_id,q.principal_id,q.region,q.publication_id,q.publication_hash)=(t,g.author_principal_id,r,g.publication_id,g.publication_hash);
 IF NOT FOUND OR EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_withdrawals q WHERE(q.tenant_id,q.principal_id,q.region,q.publication_id)=(t,g.author_principal_id,r,g.publication_id))THEN RETURN false;END IF;
 SELECT * INTO s FROM dreamecho_content.publication_ugc_submissions q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id,q.binding_hash)=(t,g.author_principal_id,r,pub.submission_id,g.publication_binding_hash);IF NOT FOUND OR s.preview_json IS NULL THEN RETURN false;END IF;
 -- This MVCC predicate is also called by Memory RLS: it must take no Content
 -- locks after a caller holds governance/World locks. The outer admission gate
 -- acquires the exact rights rows first and retains them through its Tail.
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_policies q WHERE(q.tenant_id,q.region,q.policy_hash)=(t,r,s.binding_json->>'policyHash')AND q.enabled AND q.valid_until>clock_timestamp())OR dreamecho_content.publication_ugc_author_until(t,g.author_principal_id,r)IS NULL THEN RETURN false;END IF;
 BEGIN IF s.binding_json->>'dependencyHash'IS DISTINCT FROM dreamecho_content.publication_ugc_dependency_hash_internal(t,g.author_principal_id,r,s.binding_json->'target')THEN RETURN false;END IF;EXCEPTION WHEN SQLSTATE'P6301'OR SQLSTATE'P6302' THEN RETURN false;END;
 v:=dreamecho_content.publication_ugc_validation_internal(t,g.author_principal_id,r,s.binding_hash);IF v->>'status'IS DISTINCT FROM'PASS'THEN RETURN false;END IF;
 SELECT * INTO review FROM dreamecho_content.publication_ugc_reviews q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,g.author_principal_id,r,s.submission_id);
 RETURN review.decision='approve'AND review.report_hash=v->>'reportHash'AND EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_reviewer_authorizations a WHERE(a.tenant_id,a.principal_id,a.region,a.authorization_id,a.reviewer_principal_id,a.policy_hash)=(t,g.author_principal_id,r,review.reviewer_authorization_id,review.reviewer_principal_id,s.binding_json->>'policyHash')AND a.revoked_at IS NULL AND a.valid_until>clock_timestamp());
END $$;
CREATE FUNCTION dreamecho_content.read_approved_experiment_grant(t text,p text,r text,i text,b text,id text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.approved_experiment_access_grants%ROWTYPE;BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RAISE EXCEPTION 'Actual player scope required' USING ERRCODE='42501';END IF;
 SELECT * INTO g FROM dreamecho_content.approved_experiment_access_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.grant_id)=(t,p,r,i,b,id)FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Actual Content grant missing' USING ERRCODE='P6304';END IF;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,g.author_principal_id,r)::text,0));
 PERFORM 1 FROM dreamecho_content.publication_ugc_policies policy JOIN dreamecho_content.publication_ugc_submissions s ON(s.tenant_id,s.region,s.binding_hash)=(policy.tenant_id,policy.region,g.publication_binding_hash)AND s.principal_id=g.author_principal_id AND s.binding_json->>'policyHash'=policy.policy_hash WHERE policy.tenant_id=t AND policy.region=r FOR SHARE OF policy;
 PERFORM 1 FROM dreamecho_content.publication_ugc_reviewer_authorizations a JOIN dreamecho_content.publication_ugc_reviews q ON(q.tenant_id,q.principal_id,q.region,q.reviewer_authorization_id)=(a.tenant_id,a.principal_id,a.region,a.authorization_id)JOIN dreamecho_content.publication_ugc_publications pub ON(pub.tenant_id,pub.principal_id,pub.region,pub.submission_id)=(q.tenant_id,q.principal_id,q.region,q.submission_id)WHERE(pub.tenant_id,pub.principal_id,pub.region,pub.publication_id)=(t,g.author_principal_id,r,g.publication_id)FOR SHARE OF a;
 PERFORM 1 FROM dreamecho_content.publication_ugc_validator_authorizations a JOIN dreamecho_content.publication_ugc_validation_reports v ON(v.tenant_id,v.region,v.validator_authorization_id)=(a.tenant_id,a.region,a.authorization_id)WHERE(v.tenant_id,v.principal_id,v.region,v.binding_hash)=(t,g.author_principal_id,r,g.publication_binding_hash)FOR SHARE OF a;
 IF dreamecho_content.approved_experiment_grant_active(t,p,r,i,b,id)IS NOT TRUE THEN RAISE EXCEPTION 'Actual Content grant no longer active' USING ERRCODE='P6301';END IF;
 RETURN jsonb_build_object('grant',g.grant_json,'projection',g.projection_json::jsonb,'databaseNow',dreamecho_content.playtest_timestamp(clock_timestamp()));
END $$;

-- World, Memory, probe production and all final grants follow in this migration.

DO $experiment_probe_more_metadata$ DECLARE n text;tb text;ns text;BEGIN
 FOREACH n IN ARRAY ARRAY['world.event_actions','memory.governance_controls','memory.source_changes','memory.dependencies','memory.profile_suppressions','memory.records','memory.manifests','memory.manifest_sources','operations.dispatch_authorizations','commerce.player_turn_admissions']LOOP
  ns:='dreamecho_'||split_part(n,'.',1);tb:=split_part(n,'.',2);EXECUTE format('GRANT SELECT ON %I.%I TO dreamecho_publication_gate',ns,tb);EXECUTE format('CREATE POLICY approved_probe_metadata ON %I.%I FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))',ns,tb);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['dreamecho_identity.session_controls','dreamecho_identity.memberships','dreamecho_memory.governance_controls']LOOP
  EXECUTE format('GRANT UPDATE(principal_id)ON %s TO dreamecho_publication_gate',n);
  EXECUTE format('CREATE POLICY approved_metadata_lock ON %s FOR UPDATE TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))WITH CHECK(false)',n);
 END LOOP;
END $experiment_probe_more_metadata$;
GRANT SELECT ON dreamecho_world.runtime_inventory,dreamecho_world.runtime_decisions TO dreamecho_publication_gate;
CREATE POLICY approved_state_metadata ON dreamecho_world.runtime_inventory FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY approved_state_metadata ON dreamecho_world.runtime_decisions FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
GRANT SELECT ON dreamecho_memory.source_bodies TO dreamecho_publication_gate;
CREATE POLICY approved_source_exact_public_body ON dreamecho_memory.source_bodies FOR SELECT TO dreamecho_publication_gate USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_ingress o WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)=(source_bodies.tenant_id,source_bodies.principal_id,source_bodies.region,source_bodies.instance_id,source_bodies.branch_id,source_bodies.source_id)));
GRANT EXECUTE ON FUNCTION dreamecho_identity.lock_playtest_read_scope(text,text,text)TO dreamecho_publication_gate;

-- This purpose-specific helper inspects only the public root certificate in a
-- real rehearsal. It does not change the generic exact native/manifest rules or
-- synthesize a viewer Subject/ContextPack. The active author->viewer grant is
-- independently checked before any metadata of that scope is inspected.
CREATE FUNCTION dreamecho_content.publication_rehearsal_root_current(g dreamecho_content.private_playtest_grants,o dreamecho_memory.content_ingress_origins,ref jsonb)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE src dreamecho_memory.sources%ROWTYPE;permission bigint;correction bigint;suppression bigint;actor text;BEGIN
 IF dreamecho_operations.context_matches(g.tenant_id,g.principal_id,g.region)IS NOT TRUE OR dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)IS NOT TRUE THEN RETURN false;END IF;
 PERFORM 1 FROM dreamecho_memory.governance_controls x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)AND x.read_ready AND x.generation_ready FOR SHARE;
 IF NOT FOUND THEN RETURN false;END IF;
 SELECT * INTO src FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id);
 IF NOT FOUND OR src.lifecycle<>'ACTIVE'OR src.revision IS DISTINCT FROM(ref->>'sourceRevision')::bigint OR src.source_id IS DISTINCT FROM ref->>'sourceId'OR src.content_hash IS DISTINCT FROM ref->>'contentHash'OR src.content_hash<>g.projection_hash OR EXISTS(SELECT 1 FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.child_source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id))THEN RETURN false;END IF;
 SELECT coalesce(max(x.sequence)FILTER(WHERE x.change_kind='PERMISSION'),0)+(SELECT count(*)FROM dreamecho_memory.source_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)AND q.valid_until<=statement_timestamp())+(SELECT count(*)FROM dreamecho_memory.disclosure_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)AND q.valid_until<=statement_timestamp()),greatest(coalesce(max(x.sequence)FILTER(WHERE x.change_kind='CORRECTION'),0),src.revision)INTO permission,correction FROM dreamecho_memory.source_changes x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id);
 SELECT coalesce(max(x.suppression_epoch),0)INTO suppression FROM dreamecho_memory.profile_suppressions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)AND x.active AND(x.source_id=o.source_id OR x.facet='*');
 IF ref->'governanceRevision'IS DISTINCT FROM jsonb_build_object('scopeRevision',src.revision,'sourceEpoch',correction,'deletionEpoch',src.deletion_epoch,'suppressionEpoch',suppression,'purposeControlRevision',0,'permissionRevision',permission)THEN RETURN false;END IF;
 FOR actor IN SELECT value FROM jsonb_array_elements_text(CASE WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v5'THEN g.projection_json::jsonb#>'{scene,characterIds}'ELSE jsonb_build_array(o.first_character_id,o.second_character_id)END)LOOP
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.acquisition_kind,a.event_sequence,a.acquired_at)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,actor,'story_generation','INITIAL',0,o.imported_at)AND a.observation_id IS NOT NULL)OR EXISTS(SELECT perm_name FROM unnest(ARRAY['metadata.read','generation.use'])permissions(perm_name) WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.permission)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,actor,'story_generation',perm_name)AND a.valid_until>clock_timestamp()))OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.audience_kind)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,actor,'story_generation','PUBLIC')AND a.valid_until>clock_timestamp())THEN RETURN false;END IF;
 END LOOP;RETURN true;
END $$;

-- Bodyless validation of every real sealed source reference. This helper uses
-- the existing actual author-to-viewer grant, never changes session identity.
CREATE FUNCTION dreamecho_content.publication_rehearsal_manifest_current(g dreamecho_content.private_playtest_grants,o dreamecho_memory.content_ingress_origins,manifest jsonb)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ref jsonb;src dreamecho_memory.sources%ROWTYPE;ids text[];permission bigint;correction bigint;suppression bigint;BEGIN
 IF dreamecho_operations.context_matches(g.tenant_id,g.principal_id,g.region)IS NOT TRUE OR dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)IS NOT TRUE OR (o.tenant_id,o.principal_id,o.region,o.grant_author_principal_id,o.grant_id,o.projection_hash)IS DISTINCT FROM(g.tenant_id,g.viewer_principal_id,g.region,g.principal_id,g.grant_id,g.projection_hash)THEN RETURN false;END IF;
 IF jsonb_typeof(manifest->'sources')IS DISTINCT FROM'array'OR jsonb_array_length(manifest->'sources')NOT BETWEEN 1 AND 256 OR dreamecho_content.playtest_digest(manifest-'manifestHash')IS DISTINCT FROM manifest->>'manifestHash'OR(SELECT count(DISTINCT x->>'sourceId')FROM jsonb_array_elements(manifest->'sources')x)<>jsonb_array_length(manifest->'sources')THEN RETURN false;END IF;
 FOR ref IN SELECT value FROM jsonb_array_elements(manifest->'sources')LOOP
  SELECT * INTO src FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,ref->>'sourceId');
  IF NOT FOUND OR src.lifecycle<>'ACTIVE'OR src.revision IS DISTINCT FROM(ref->>'sourceRevision')::bigint OR src.content_hash IS DISTINCT FROM ref->>'contentHash'THEN RETURN false;END IF;
  WITH RECURSIVE ancestors(id)AS(SELECT src.source_id::text UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id))SELECT array_agg(id)INTO ids FROM ancestors;
  IF EXISTS(SELECT 1 FROM unnest(ids)a(id)LEFT JOIN dreamecho_memory.sources x ON(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,a.id)WHERE x.source_id IS NULL OR x.lifecycle<>'ACTIVE')THEN RETURN false;END IF;
  SELECT coalesce(max(x.sequence)FILTER(WHERE x.change_kind='PERMISSION'),0)+(SELECT count(*)FROM dreamecho_memory.source_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)AND q.source_id=ANY(ids)AND q.valid_until<=statement_timestamp())+(SELECT count(*)FROM dreamecho_memory.disclosure_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)AND q.source_id=ANY(ids)AND q.valid_until<=statement_timestamp()),greatest(coalesce(max(x.sequence)FILTER(WHERE x.change_kind='CORRECTION'),0),src.revision)INTO permission,correction FROM dreamecho_memory.source_changes x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)AND x.source_id=ANY(ids);
  SELECT coalesce(max(x.suppression_epoch),0)INTO suppression FROM dreamecho_memory.profile_suppressions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)AND x.active AND(x.source_id=src.source_id OR x.facet='*'OR EXISTS(SELECT 1 FROM dreamecho_memory.records m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,src.source_id)AND m.projection#>>'{body,fact,facet}'=x.facet AND m.projection#>>'{body,fact,purpose}'=x.purpose));
  IF ref->'governanceRevision'IS DISTINCT FROM jsonb_build_object('scopeRevision',src.revision,'sourceEpoch',correction,'deletionEpoch',src.deletion_epoch,'suppressionEpoch',suppression,'purposeControlRevision',0,'permissionRevision',permission)THEN RETURN false;END IF;
 END LOOP;RETURN true;
END $$;

CREATE FUNCTION dreamecho_content.run_publication_rehearsal_probe(t text,p text,r text,raw jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE q jsonb:=raw->'request';s dreamecho_content.publication_ugc_submissions%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;o dreamecho_memory.content_ingress_origins%ROWTYPE;policy dreamecho_content.publication_ugc_policies%ROWTYPE;auth dreamecho_content.publication_ugc_validator_authorizations%ROWTYPE;old dreamecho_content.publication_rehearsal_probe_commands%ROWTYPE;body jsonb;checks jsonb:='[]';report jsonb;validation jsonb;receipt jsonb;execution jsonb;root jsonb;route_evidence jsonb;actual_private_source jsonb;schema_ok boolean;source_ok boolean;asset_ok boolean;binding_ok boolean;behavior_ok boolean:=false;check_id text;check_result text;evidence jsonb;started timestamptz:=clock_timestamp();finished timestamptz;deadline timestamptz;row_item record;expected text;action_name text;
BEGIN
 IF NOT(q?&ARRAY['schemaVersion','submissionId','expectedBindingHash','privateRehearsalGrantId','expectedPrivateProjectionHash'])OR q->>'schemaVersion'IS DISTINCT FROM'1'OR EXISTS(SELECT 1 FROM jsonb_object_keys(q)k WHERE k<>ALL(ARRAY['schemaVersion','submissionId','expectedBindingHash','privateRehearsalGrantId','expectedPrivateProjectionHash']))THEN RAISE EXCEPTION 'Closed probe query has no caller PASS field' USING ERRCODE='23514';END IF;
 deadline:=dreamecho_content.publication_ugc_actor(t,p,r,(raw->>'sessionEpoch')::bigint,(raw->>'authorizationVersion')::bigint,(raw->>'subjectExpiresAt')::timestamptz,'AUTHOR');
 expected:=dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.publication_ugc.validation.v1','request',q));IF raw->>'requestFingerprint'IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Exact probe fingerprint required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.publication_ugc.probe.v1',t,p,r,q->>'submissionId',raw->>'idempotencyKey')::text,0));
 SELECT * INTO old FROM dreamecho_content.publication_rehearsal_probe_commands c WHERE(c.tenant_id,c.principal_id,c.region,c.submission_id,c.idempotency_key)=(t,p,r,q->>'submissionId',raw->>'idempotencyKey');IF FOUND THEN IF old.request_fingerprint<>expected THEN RAISE EXCEPTION 'Original probe key conflict' USING ERRCODE='P6305';END IF;RETURN old.receipt_json;END IF;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants c WHERE(c.tenant_id,c.principal_id,c.region,c.grant_id)=(t,p,r,q->>'privateRehearsalGrantId');IF NOT FOUND THEN RAISE EXCEPTION 'Actual author rehearsal grant missing' USING ERRCODE='P6304';END IF;
 PERFORM dreamecho_identity.lock_playtest_read_scope(t,p,r);PERFORM dreamecho_identity.lock_playtest_read_scope(t,g.viewer_principal_id,r);
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,p,r)::text,0));
 SELECT * INTO s FROM dreamecho_content.publication_ugc_submissions c WHERE(c.tenant_id,c.principal_id,c.region,c.submission_id,c.binding_hash)=(t,p,r,q->>'submissionId',q->>'expectedBindingHash');IF NOT FOUND OR s.preview_json IS NULL THEN RAISE EXCEPTION 'Exact real submission required' USING ERRCODE='P6302';END IF;
 IF g.projection_hash IS DISTINCT FROM q->>'expectedPrivateProjectionHash'OR dreamecho_content.private_playtest_active(t,p,r,g.grant_id,g.viewer_principal_id)IS NOT TRUE OR g.created_at<clock_timestamp()-interval'10 minutes'THEN RAISE EXCEPTION 'Current fresh exact rehearsal grant required' USING ERRCODE='P6301';END IF;
 IF s.binding_json#>>'{target,kind}'='world'THEN binding_ok:=(g.package_id,g.revision,g.content_hash)=(s.binding_json#>>'{target,targetId}',(s.binding_json#>>'{target,revision}')::bigint,s.binding_json#>>'{target,contentHash}')AND s.preview_json=jsonb_build_object('kind','world','projection',g.projection_json::jsonb);
  SELECT b.definition_json::jsonb INTO body FROM dreamecho_content.private_definition_bodies b WHERE(b.tenant_id,b.principal_id,b.region,b.content_hash)=(t,p,r,g.content_hash)AND b.body_state='ACTIVE';
 ELSE
  binding_ok:=EXISTS(SELECT 1 FROM jsonb_array_elements(g.character_ancestors)x WHERE(x->>'CharacterAssetID',(x->>'Revision')::bigint,x->>'ContentHash')=(s.binding_json#>>'{target,targetId}',(s.binding_json#>>'{target,revision}')::bigint,s.binding_json#>>'{target,contentHash}'));
  SELECT b.definition_json::jsonb INTO body FROM dreamecho_content.character_definition_bodies b WHERE(b.tenant_id,b.principal_id,b.region,b.content_hash)=(t,p,r,s.binding_json#>>'{target,contentHash}')AND b.body_state='ACTIVE';
 END IF;
 IF NOT coalesce(binding_ok,false)THEN RAISE EXCEPTION 'Old or foreign rehearsal cannot license a new version' USING ERRCODE='P6302';END IF;
 SELECT * INTO policy FROM dreamecho_content.publication_ugc_policies c WHERE(c.tenant_id,c.region,c.policy_hash)=(t,r,s.binding_json->>'policyHash')AND c.enabled AND c.valid_until>clock_timestamp()FOR SHARE;
 SELECT * INTO auth FROM dreamecho_content.publication_ugc_validator_authorizations c WHERE(c.tenant_id,c.region,c.execution_login,c.policy_hash)=(t,r,session_user,s.binding_json->>'policyHash')AND c.execution_identity='dreamecho.core_committed_rehearsal.v1'AND c.revoked_at IS NULL AND c.valid_until>clock_timestamp()FOR SHARE;
 IF policy.policy_hash IS NULL OR auth.authorization_id IS NULL THEN RAISE EXCEPTION 'Explicit trusted builtin probe policy/login required' USING ERRCODE='P6303';END IF;
 PERFORM dreamecho_content.publication_ugc_require_bound(t,p,r,s.binding_json,false);
 schema_ok:=body IS NOT NULL;source_ok:=schema_ok AND coalesce(body#>'{worldAuthoring,source}','null')='null'::jsonb AND NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_adoption_roots a WHERE(a.tenant_id,a.principal_id,a.region,a.target_id,a.target_revision)=(t,p,r,s.binding_json#>>'{target,targetId}',(s.binding_json#>>'{target,revision}')::bigint));
 asset_ok:=jsonb_array_length(coalesce(body#>'{assetManifest,assets}','[]'))=0 AND jsonb_array_length(coalesce(body#>'{worldAuthoring,mediaDeclarations}','[]'))=0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(coalesce(body->'characters','[]'))x WHERE x?'avatarAsset');
 -- V1's real behavior proof covers the starter only. Later protocol versions
 -- must add actual per-decision/scene/item/hotspot coverage before allowing them.
 IF s.binding_json#>>'{target,kind}'='world'AND(jsonb_array_length(coalesce(body->'scenes','[]'))<>1 OR jsonb_array_length(coalesce(body->'characters','[]'))<>2 OR coalesce(body#>'{worldAuthoring,gameplay}','null')<>'null'::jsonb OR EXISTS(SELECT 1 FROM jsonb_array_elements(body->'scenes')x WHERE jsonb_array_length(coalesce(x->'authoredChoices','[]'))>0 OR jsonb_array_length(coalesce(x->'authoredChoiceConsequences','[]'))>0 OR jsonb_array_length(coalesce(x->'authoredSceneTransitions','[]'))>0))THEN schema_ok:=false;END IF;
 SELECT * INTO o FROM dreamecho_memory.content_ingress_origins c WHERE(c.tenant_id,c.principal_id,c.region,c.grant_author_principal_id,c.grant_id,c.projection_hash)=(t,g.viewer_principal_id,r,p,g.grant_id,g.projection_hash);
 IF FOUND THEN
  FOR row_item IN SELECT e.*,m.actual_manifest FROM dreamecho_operations.interaction_evidence e JOIN dreamecho_interaction.commit_receipts cr USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)JOIN dreamecho_world.events we ON(we.tenant_id,we.principal_id,we.region,we.instance_id,we.branch_id,we.event_id,we.turn_id,we.run_id,we.world_revision)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.world_event_id,e.turn_id,e.run_id,cr.world_revision_after)JOIN dreamecho_memory.manifests m ON(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.turn_id,m.run_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.turn_id,e.run_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.world_version_id,e.business_outcome,e.execution_status)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,g.world_version_id,'COMMITTED','COMMITTED')AND e.accepted_at>=g.created_at AND e.business_terminal_at>=o.imported_at AND e.business_terminal_at>=clock_timestamp()-interval'10 minutes' AND m.sealed AND m.actual_manifest->>'manifestHash'=e.source_manifest_hash AND dreamecho_content.playtest_digest(m.actual_manifest-'manifestHash')=e.source_manifest_hash ORDER BY e.business_terminal_at DESC,e.turn_id LOOP
   SELECT x INTO root FROM jsonb_array_elements(row_item.actual_manifest->'sources')x WHERE x->>'sourceId'=o.source_id;
   IF root IS NULL OR NOT dreamecho_content.publication_rehearsal_root_current(g,o,root)OR NOT dreamecho_content.publication_rehearsal_manifest_current(g,o,row_item.actual_manifest)THEN CONTINUE;END IF;
   SELECT a.action_kind INTO action_name FROM dreamecho_world.event_actions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.event_id)=(row_item.tenant_id,row_item.principal_id,row_item.region,row_item.instance_id,row_item.branch_id,row_item.world_event_id);IF action_name IS DISTINCT FROM'said'THEN CONTINUE;END IF;
   SELECT jsonb_build_object('retailRouteHash',(SELECT a.route_hash FROM dreamecho_commerce.player_turn_admissions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(row_item.tenant_id,row_item.principal_id,row_item.region,row_item.instance_id,row_item.branch_id,row_item.turn_id,row_item.run_id)),'dispatchRouteHashes',coalesce((SELECT jsonb_agg(DISTINCT a.route_hash ORDER BY a.route_hash)FROM dreamecho_operations.dispatch_authorizations a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(row_item.tenant_id,row_item.principal_id,row_item.region,row_item.instance_id,row_item.branch_id,row_item.turn_id,row_item.run_id)AND a.status='SUCCEEDED'),'[]'::jsonb),'catalogRouteHash',s.binding_json->>'routeHash')INTO route_evidence;
   IF route_evidence->>'retailRouteHash'IS NULL OR NOT(route_evidence->'dispatchRouteHashes' @> jsonb_build_array(route_evidence->>'retailRouteHash')) THEN CONTINUE;END IF;
   execution:=jsonb_build_object('actionKind',action_name,'kind','actual_committed_core_rehearsal','grantId',g.grant_id,'worldVersionId',g.world_version_id,'instanceId',o.instance_id,'branchId',o.branch_id,'turnId',row_item.turn_id,'runId',row_item.run_id,'worldEventId',row_item.world_event_id,'sourceManifestHash',row_item.source_manifest_hash,'initialSource',root,'inputHash',row_item.input_hash,'deliveryHash',row_item.delivery_hash,'routes',route_evidence);behavior_ok:=true;EXIT;
  END LOOP;
 END IF;
 FOR check_id IN SELECT unnest(policy.required_checks)LOOP
  check_result:='PASS';evidence:=jsonb_build_object('checkId',check_id,'bindingHash',s.binding_hash,'policyHash',policy.policy_hash);
  CASE check_id
   WHEN'schema'THEN IF NOT schema_ok THEN check_result:='FAIL';END IF;
   WHEN'public_projection'THEN IF dreamecho_content.playtest_digest(s.preview_json)IS DISTINCT FROM s.binding_json->>'projectionHash'THEN check_result:='FAIL';END IF;
   WHEN'source_rights'THEN IF NOT source_ok THEN check_result:='FAIL';END IF;
   WHEN'asset_rights'THEN IF NOT asset_ok THEN check_result:='FAIL';END IF;
   WHEN'dependency_closure'THEN evidence:=evidence||jsonb_build_object('dependencyHash',s.binding_json->>'dependencyHash');
   WHEN'reader_compatibility'THEN evidence:=evidence||jsonb_build_object('readerHash',s.binding_json->>'readerHash','rehearsalCapabilityHash',g.capability_hash);
   WHEN'route_binding'THEN IF NOT behavior_ok THEN check_result:='NOT_RUN';ELSE evidence:=evidence||jsonb_build_object('routes',route_evidence);END IF;
   WHEN'behavior_rehearsal'THEN IF NOT behavior_ok THEN check_result:='NOT_RUN';ELSE evidence:=evidence||jsonb_build_object('execution',execution);END IF;
   ELSE RAISE EXCEPTION 'Unknown installed report check' USING ERRCODE='23514';
  END CASE;
  checks:=checks||jsonb_build_array(jsonb_build_object('checkId',check_id,'result',check_result,'evidenceHash',CASE WHEN check_result='NOT_RUN'THEN NULL ELSE dreamecho_content.playtest_digest(evidence)END));
 END LOOP;
 finished:=clock_timestamp();report:=jsonb_build_object('reportId',raw->>'reportId','binding',s.binding_json,'checks',checks,'startedAt',dreamecho_content.playtest_timestamp(started),'finishedAt',dreamecho_content.playtest_timestamp(finished),'validUntil',dreamecho_content.playtest_timestamp(least(finished+interval'24 hours',g.expires_at,policy.valid_until,auth.valid_until,dreamecho_content.publication_ugc_author_until(t,p,r))),'executionIdentity',auth.execution_identity,'executionReceiptHash',dreamecho_content.playtest_digest(jsonb_build_object('bindingHash',s.binding_hash,'privateGrantId',g.grant_id,'projectionHash',g.projection_hash,'execution',execution,'checks',checks)));
 validation:=dreamecho_content.register_publication_ugc_validation(t,p,r,report);receipt:=jsonb_build_object('schemaVersion','1','operationId',raw->>'operationId','operationType','publication_ugc.validation.v1','submissionId',s.submission_id,'idempotencyKey',raw->>'idempotencyKey','requestFingerprint',expected,'validation',validation,'createdAt',dreamecho_content.playtest_timestamp(finished));
 INSERT INTO dreamecho_content.publication_rehearsal_probe_commands(tenant_id,principal_id,region,operation_id,submission_id,idempotency_key,request_fingerprint,private_rehearsal_grant_id,report_id,receipt_json,created_at)VALUES(t,p,r,raw->>'operationId',s.submission_id,raw->>'idempotencyKey',expected,g.grant_id,raw->>'reportId',receipt,finished);RETURN receipt;
END $$;

CREATE FUNCTION dreamecho_memory.approved_experiment_source_current(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r),false)AND EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_ingress o JOIN dreamecho_memory.sources s ON(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)=(t,p,r,i,b,id)AND s.source_kind='content_approved_experiment_projection'AND s.revision=1 AND s.content_hash=o.projection_hash AND s.lifecycle='ACTIVE'AND o.expires_at>clock_timestamp()AND dreamecho_content.approved_experiment_grant_active(t,p,r,i,b,o.grant_id))
$$;
CREATE FUNCTION dreamecho_memory.approved_experiment_initial_observer(t text,p text,r text,i text,b text,id text,actor text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)AND EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_initial_observers o JOIN dreamecho_memory.approved_experiment_ingress a USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,o.observer_id)=(t,p,r,i,b,id,actor)AND o.scene_id=a.scene_id AND o.imported_at=a.imported_at AND dreamecho_memory.approved_experiment_source_current(t,p,r,i,b,id))
$$;
CREATE FUNCTION dreamecho_memory.approved_experiment_body_reader(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)AND dreamecho_memory.approved_experiment_source_current(t,p,r,i,b,id)AND(nullif(current_setting('dreamecho.observer_id',true),'')IS NULL OR EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_initial_observers a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.observer_id)=(t,p,r,i,b,id,current_setting('dreamecho.observer_id',true))))
$$;
CREATE POLICY approved_public_source_body ON dreamecho_memory.source_bodies FOR SELECT TO dreamecho_core USING(dreamecho_memory.approved_experiment_body_reader(tenant_id,principal_id,region,instance_id,branch_id,source_id));
DO $approved_initial_rls$ DECLARE n text;BEGIN FOREACH n IN ARRAY ARRAY['acquisitions','source_grants','disclosure_grants']LOOP EXECUTE format('CREATE POLICY approved_initial_actor ON dreamecho_memory.%I FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_memory.approved_experiment_initial_observer(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id))',n);END LOOP;END $approved_initial_rls$;

CREATE FUNCTION dreamecho_memory.guard_approved_experiment_permission()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.approved_experiment_ingress%ROWTYPE;a dreamecho_memory.approved_experiment_initial_observers%ROWTYPE;kind text;BEGIN
 SELECT s.source_kind INTO kind FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id);IF kind IS DISTINCT FROM'content_approved_experiment_projection'THEN RETURN NEW;END IF;
 SELECT * INTO o FROM dreamecho_memory.approved_experiment_ingress q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id);SELECT * INTO a FROM dreamecho_memory.approved_experiment_initial_observers q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.source_id,q.observer_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,NEW.observer_id);
 IF o.source_id IS NULL OR a.observer_id IS NULL OR NEW.source_revision<>1 OR NEW.purpose NOT IN('story_generation','character_response')THEN RAISE EXCEPTION 'Actual admitted initial actor/purpose required' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME='acquisitions'THEN IF NEW.acquisition_kind<>'INITIAL'OR NEW.event_sequence<>0 OR NEW.observation_id IS DISTINCT FROM a.observation_id OR NEW.acquired_at IS DISTINCT FROM a.imported_at OR o.creation_xid<>pg_current_xact_id()THEN RAISE EXCEPTION 'Only real same-entry INITIAL certificate may establish knowledge' USING ERRCODE='23514';END IF;
 ELSE IF NEW.valid_until>o.expires_at OR o.expires_at<=clock_timestamp()THEN RAISE EXCEPTION 'Permission cannot outlive actual Content access' USING ERRCODE='23514';END IF;
  IF TG_TABLE_NAME='source_grants'THEN IF NEW.permission NOT IN('metadata.read','generation.use')THEN RAISE EXCEPTION 'Public source does not authorize private-body or extra use' USING ERRCODE='23514';END IF;
  ELSE IF NEW.audience_kind<>'PUBLIC'OR NEW.audience_id IS NOT NULL THEN RAISE EXCEPTION 'Public initial setting requires exact public audience' USING ERRCODE='23514';END IF;END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER approved_ingress_permission BEFORE INSERT OR UPDATE ON dreamecho_memory.source_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_approved_experiment_permission();
CREATE TRIGGER approved_ingress_disclosure BEFORE INSERT OR UPDATE ON dreamecho_memory.disclosure_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_approved_experiment_permission();
CREATE TRIGGER approved_ingress_acquisition BEFORE INSERT ON dreamecho_memory.acquisitions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_approved_experiment_permission();

CREATE FUNCTION dreamecho_world.assert_approved_experiment_state(t text,p text,r text,i text,b text,initial boolean)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE e dreamecho_world.approved_experiment_entries%ROWTYPE;g dreamecho_content.approved_experiment_access_grants%ROWTYPE;body jsonb;actual jsonb;expected jsonb;rev bigint;scene text;BEGIN
 SELECT * INTO e FROM dreamecho_world.approved_experiment_entries q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b);IF NOT FOUND THEN RETURN;END IF;
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RAISE EXCEPTION 'Actual approved World scope required' USING ERRCODE='42501';END IF;
 SELECT * INTO g FROM dreamecho_content.approved_experiment_access_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.grant_id,q.instance_id,q.branch_id)=(t,p,r,e.grant_id,i,b);IF NOT FOUND OR g.projection_json IS NULL THEN RAISE EXCEPTION 'Actual approved public source required' USING ERRCODE='23514';END IF;body:=g.projection_json::jsonb;
 SELECT q.revision,s.scene_id INTO rev,scene FROM dreamecho_world.branches q JOIN dreamecho_world.runtime_scenes s USING(tenant_id,principal_id,region,instance_id,branch_id)WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b);
 IF rev IS NULL OR(initial AND rev<>0)OR scene IS DISTINCT FROM body#>>'{scene,sceneId}'THEN RAISE EXCEPTION 'Starter cannot invent scenes or initial revision' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(q.character_id ORDER BY q.character_id)INTO actual FROM dreamecho_world.runtime_characters q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b)AND q.present;SELECT jsonb_agg(q->'characterId'ORDER BY q->>'characterId')INTO expected FROM jsonb_array_elements(body->'characters')q;
 IF actual IS DISTINCT FROM expected OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_characters q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b)AND NOT q.present)OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_inventory q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b))OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b))THEN RAISE EXCEPTION 'Starter permits only its actual public roster and no unapproved gameplay' USING ERRCODE='23514';END IF;
END $$;

CREATE FUNCTION dreamecho_world.close_approved_experiment_entry()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE e dreamecho_world.approved_experiment_entries%ROWTYPE;g dreamecho_content.approved_experiment_access_grants%ROWTYPE;o dreamecho_memory.approved_experiment_ingress%ROWTYPE;binding jsonb;receipt jsonb;creation dreamecho_world.creation_receipts%ROWTYPE;actual jsonb;expected jsonb;BEGIN
 IF TG_TABLE_NAME='creation_receipts'THEN IF NEW.operation_type<>'approved_experiment.world.create'THEN RETURN NEW;END IF;END IF;
 SELECT * INTO e FROM dreamecho_world.approved_experiment_entries q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id);IF NOT FOUND THEN RAISE EXCEPTION 'Real approved World entry required' USING ERRCODE='23514';END IF;
 SELECT * INTO g FROM dreamecho_content.approved_experiment_access_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.grant_id,q.instance_id,q.branch_id)=(e.tenant_id,e.principal_id,e.region,e.grant_id,e.instance_id,e.branch_id);SELECT * INTO o FROM dreamecho_memory.approved_experiment_ingress q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.source_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.ingress_source_id);SELECT * INTO creation FROM dreamecho_world.creation_receipts q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id);
 IF g.grant_id IS NULL OR o.source_id IS NULL OR e.creation_xid<>pg_current_xact_id()OR g.creation_xid<>e.creation_xid OR o.creation_xid<>e.creation_xid OR g.operation_id<>e.creation_operation_id OR o.creation_operation_id<>e.creation_operation_id OR creation.operation_id IS DISTINCT FROM e.creation_operation_id OR creation.operation_type<>'approved_experiment.world.create'OR creation.content_version<>e.content_version OR creation.request_fingerprint<>e.request_fingerprint OR creation.idempotency_key<>e.idempotency_key OR creation.created_at<>e.created_at OR creation.locale IS DISTINCT FROM g.grant_json->>'locale' OR NOT dreamecho_content.approved_experiment_grant_active(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.grant_id)THEN RAISE EXCEPTION 'Same transaction actual Content/World/Memory provenance required' USING ERRCODE='23514';END IF;
 binding:=convert_from(e.binding_json,'UTF8')::jsonb;receipt:=convert_from(e.receipt_json,'UTF8')::jsonb;expected:=jsonb_build_object('kind','approved_experiment','scope',jsonb_build_object('tenantId',e.tenant_id,'instanceId',e.instance_id,'branchId',e.branch_id),'principalId',e.principal_id,'origin',e.origin_json,'contentVersion',e.content_version,'ingress',jsonb_build_object('sourceId',e.ingress_source_id,'sourceRevision',1,'contentHash',e.projection_hash));
 IF binding-'bindingHash'IS DISTINCT FROM expected OR binding->>'bindingHash'IS DISTINCT FROM e.binding_hash OR e.origin_json IS DISTINCT FROM jsonb_build_object('kind','approved_experiment_content','contentOwner',jsonb_build_object('tenantId',e.tenant_id,'principalId',e.grant_author_principal_id,'region',e.region),'grant',g.grant_json)OR o.origin_json IS DISTINCT FROM e.origin_json OR receipt->'entryBinding'IS DISTINCT FROM binding OR receipt->>'requestFingerprint'IS DISTINCT FROM e.request_fingerprint OR receipt->>'operationType'IS DISTINCT FROM'approved_experiment.world.create'OR receipt->>'operationId'IS DISTINCT FROM e.creation_operation_id OR receipt#>>'{instance,instanceId}'IS DISTINCT FROM e.instance_id OR receipt#>>'{instance,rootBranchId}'IS DISTINCT FROM e.branch_id OR receipt#>>'{instance,contentVersion}'IS DISTINCT FROM e.content_version OR receipt#>'{instance,revision}'<>'0'::jsonb THEN RAISE EXCEPTION 'Exact immutable approved entry/receipt binding required' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(convert_from(creation.client_capabilities_json,'UTF8')::jsonb->'supportedApprovedExperimentPolicies')x WHERE x='dreamecho.approved_experiment.public_projection.v1')OR convert_from(creation.client_capabilities_json,'UTF8')::jsonb->>'locale'IS DISTINCT FROM creation.locale THEN RAISE EXCEPTION 'Independent approved reader capability required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_world.assert_approved_experiment_state(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,true);RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER approved_entry_closed AFTER INSERT ON dreamecho_world.approved_experiment_entries DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_approved_experiment_entry();
CREATE CONSTRAINT TRIGGER approved_creation_closed AFTER INSERT ON dreamecho_world.creation_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_approved_experiment_entry();

CREATE FUNCTION dreamecho_memory.close_approved_experiment_ingress()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.approved_experiment_ingress%ROWTYPE;src dreamecho_memory.sources%ROWTYPE;body text;expected jsonb;actual jsonb;a record;purpose_name text;permission_name text;BEGIN
 IF TG_TABLE_NAME='sources'AND NEW.source_kind<>'content_approved_experiment_projection'THEN RETURN NEW;END IF;
 SELECT * INTO o FROM dreamecho_memory.approved_experiment_ingress q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id);IF NOT FOUND THEN RAISE EXCEPTION 'Real approved source origin required' USING ERRCODE='23514';END IF;
 SELECT * INTO src FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id);SELECT b.body INTO body FROM dreamecho_memory.source_bodies b WHERE(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.source_id,b.source_revision)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1);
 IF src.source_kind<>'content_approved_experiment_projection'OR src.observer_id IS NOT NULL OR src.revision<>1 OR src.content_hash<>o.projection_hash OR body IS NULL OR octet_length(body)>131072 OR dreamecho_commerce.performance_account_raw_hash(body)<>o.projection_hash OR NOT dreamecho_memory.approved_experiment_source_current(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)THEN RAISE EXCEPTION 'Exact independently approved public source bytes required' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(x->'characterId'ORDER BY x->>'characterId')INTO expected FROM jsonb_array_elements(body::jsonb->'characters')x;SELECT jsonb_agg(x.observer_id ORDER BY x.observer_id)INTO actual FROM dreamecho_memory.approved_experiment_initial_observers x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id);
 IF jsonb_array_length(expected)<>2 OR actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Only complete actual initial roster can acquire this source' USING ERRCODE='23514';END IF;
 FOR a IN SELECT * FROM dreamecho_memory.approved_experiment_initial_observers x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)LOOP
  IF a.imported_at<>o.imported_at OR a.scene_id<>o.scene_id OR a.scene_id IS DISTINCT FROM body::jsonb#>>'{scene,sceneId}'OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_characters c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.character_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,a.observer_id)AND c.present)THEN RAISE EXCEPTION 'Actual initial scene/presence observation required' USING ERRCODE='23514';END IF;
  FOREACH purpose_name IN ARRAY ARRAY['story_generation','character_response']LOOP
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.acquisition_kind,x.event_sequence,x.acquired_at,x.observation_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,a.observer_id,purpose_name,'INITIAL',0,a.imported_at,a.observation_id))THEN RAISE EXCEPTION 'Persisted actual INITIAL certificate required' USING ERRCODE='23514';END IF;
   FOREACH permission_name IN ARRAY ARRAY['metadata.read','generation.use']LOOP IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.permission,x.valid_until)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,a.observer_id,purpose_name,permission_name,o.expires_at))THEN RAISE EXCEPTION 'Separate actual metadata/generation rights required' USING ERRCODE='23514';END IF;END LOOP;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.audience_kind,x.valid_until)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,a.observer_id,purpose_name,'PUBLIC',o.expires_at)AND x.audience_id IS NULL)THEN RAISE EXCEPTION 'Actual public disclosure required' USING ERRCODE='23514';END IF;
  END LOOP;
 END LOOP;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER approved_source_closed AFTER INSERT ON dreamecho_memory.sources DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_approved_experiment_ingress();
CREATE CONSTRAINT TRIGGER approved_ingress_closed AFTER INSERT ON dreamecho_memory.approved_experiment_ingress DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_approved_experiment_ingress();
CREATE CONSTRAINT TRIGGER approved_observer_closed AFTER INSERT ON dreamecho_memory.approved_experiment_initial_observers DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_approved_experiment_ingress();
-- FINAL CLOSED ADMISSION
GRANT SELECT ON dreamecho_world.creation_receipts,dreamecho_world.runtime_rules,dreamecho_world.runtime_relationship_metrics,dreamecho_world.runtime_options,dreamecho_world.runtime_hotspots TO dreamecho_publication_gate;
CREATE POLICY approved_creation_metadata ON dreamecho_world.creation_receipts FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY approved_rules_metadata ON dreamecho_world.runtime_rules FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY approved_metrics_metadata ON dreamecho_world.runtime_relationship_metrics FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY approved_options_metadata ON dreamecho_world.runtime_options FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY approved_hotspots_metadata ON dreamecho_world.runtime_hotspots FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));

-- A derived public copy may only be erased because the existing source-erasure
-- authority already made its exact original unavailable. No second erase API.
CREATE FUNCTION dreamecho_content.guard_approved_experiment_grant()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE s dreamecho_content.publication_ugc_submissions%ROWTYPE;BEGIN
 IF TG_OP='DELETE'OR(to_jsonb(NEW)-'projection_json')IS DISTINCT FROM(to_jsonb(OLD)-'projection_json')OR OLD.projection_json IS NULL OR NEW.projection_json IS NOT NULL THEN RAISE EXCEPTION 'Approved Content identity is immutable' USING ERRCODE='23514';END IF;
 SELECT q.* INTO s FROM dreamecho_content.publication_ugc_submissions q JOIN dreamecho_content.publication_ugc_publications u USING(tenant_id,principal_id,region,submission_id)WHERE(u.tenant_id,u.principal_id,u.region,u.publication_id)=(OLD.tenant_id,OLD.author_principal_id,OLD.region,OLD.publication_id);
 IF s.submission_id IS NULL OR s.preview_json IS NOT NULL OR dreamecho_content.publication_ugc_target_available(s.tenant_id,s.principal_id,s.region,s.binding_json->'target',false)IS TRUE THEN RAISE EXCEPTION 'Only existing original-source erasure can remove this public copy' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER approved_grant_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.approved_experiment_access_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_approved_experiment_grant();
CREATE FUNCTION dreamecho_content.retire_approved_experiment()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_TABLE_NAME='publication_ugc_withdrawals'THEN
  INSERT INTO dreamecho_content.approved_experiment_revocations(tenant_id,principal_id,region,grant_id,reason)SELECT g.tenant_id,g.principal_id,g.region,g.grant_id,'publication_withdrawn'FROM dreamecho_content.approved_experiment_access_grants g WHERE(g.tenant_id,g.author_principal_id,g.region,g.publication_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.publication_id)ON CONFLICT DO NOTHING;
 ELSE
  IF OLD.preview_json IS NULL OR NEW.preview_json IS NOT NULL THEN RETURN NEW;END IF;
  INSERT INTO dreamecho_content.approved_experiment_revocations(tenant_id,principal_id,region,grant_id,reason)SELECT g.tenant_id,g.principal_id,g.region,g.grant_id,'source_erased'FROM dreamecho_content.approved_experiment_access_grants g JOIN dreamecho_content.publication_ugc_publications u ON(u.tenant_id,u.principal_id,u.region,u.publication_id)=(g.tenant_id,g.author_principal_id,g.region,g.publication_id)WHERE(u.tenant_id,u.principal_id,u.region,u.submission_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.submission_id)ON CONFLICT DO NOTHING;
  UPDATE dreamecho_content.approved_experiment_access_grants g SET projection_json=NULL FROM dreamecho_content.publication_ugc_publications u WHERE(u.tenant_id,u.principal_id,u.region,u.publication_id)=(g.tenant_id,g.author_principal_id,g.region,g.publication_id)AND(u.tenant_id,u.principal_id,u.region,u.submission_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.submission_id)AND g.projection_json IS NOT NULL;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER approved_retire_publication AFTER INSERT ON dreamecho_content.publication_ugc_withdrawals FOR EACH ROW EXECUTE FUNCTION dreamecho_content.retire_approved_experiment();
CREATE TRIGGER approved_redact_original AFTER UPDATE OF preview_json ON dreamecho_content.publication_ugc_submissions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.retire_approved_experiment();
CREATE CONSTRAINT TRIGGER approved_grant_closed AFTER INSERT ON dreamecho_content.approved_experiment_access_grants DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_approved_experiment_entry();

CREATE FUNCTION dreamecho_world.guard_approved_experiment_state()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE t text;p text;r text;i text;b text;BEGIN
 IF TG_OP='DELETE'THEN t:=OLD.tenant_id;p:=OLD.principal_id;r:=OLD.region;i:=OLD.instance_id;b:=OLD.branch_id;ELSE t:=NEW.tenant_id;p:=NEW.principal_id;r:=NEW.region;i:=NEW.instance_id;b:=NEW.branch_id;END IF;
 PERFORM dreamecho_world.assert_approved_experiment_state(t,p,r,i,b,false);
 IF EXISTS(SELECT 1 FROM dreamecho_world.approved_experiment_entries e WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b))AND(EXISTS(SELECT 1 FROM dreamecho_world.runtime_rules q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b))OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_relationship_metrics q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b))OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_options q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b))OR EXISTS(SELECT 1 FROM dreamecho_world.runtime_hotspots q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b)))THEN RAISE EXCEPTION 'Starter cannot install unapproved gameplay or relationship rules' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;
DO $approved_state_triggers$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['runtime_scenes','runtime_characters','runtime_inventory','runtime_decisions','runtime_rules','runtime_relationship_metrics','runtime_options','runtime_hotspots']LOOP
  EXECUTE format('CREATE CONSTRAINT TRIGGER approved_state_closed AFTER INSERT OR UPDATE OR DELETE ON dreamecho_world.%I DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_approved_experiment_state()',n);
 END LOOP;
END $approved_state_triggers$;
CREATE FUNCTION dreamecho_world.close_approved_experiment_event()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE e dreamecho_world.approved_experiment_entries%ROWTYPE;BEGIN
 SELECT * INTO e FROM dreamecho_world.approved_experiment_entries x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id);IF NOT FOUND THEN RETURN NEW;END IF;
 IF NOT dreamecho_content.approved_experiment_grant_active(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.grant_id)OR NOT EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id,c.world_revision_after)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.world_revision)AND c.xmin=pg_current_xact_id()::text::xid)THEN RAISE EXCEPTION 'Approved actions require current Content and their real same-TxB receipt' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_world.assert_approved_experiment_state(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,false);RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER approved_event_closed AFTER INSERT ON dreamecho_world.events DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_approved_experiment_event();

CREATE FUNCTION dreamecho_content.close_publication_rehearsal_probe()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.private_playtest_grants%ROWTYPE;v dreamecho_content.publication_ugc_validation_reports%ROWTYPE;BEGIN
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants q WHERE(q.tenant_id,q.principal_id,q.region,q.grant_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.private_rehearsal_grant_id);
 SELECT * INTO v FROM dreamecho_content.publication_ugc_validation_reports q WHERE(q.tenant_id,q.principal_id,q.region,q.report_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.report_id);
 IF g.grant_id IS NULL OR v.report_id IS NULL OR NOT dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)OR NOT EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_validator_authorizations a WHERE(a.tenant_id,a.region,a.authorization_id,a.execution_login)=(v.tenant_id,v.region,v.validator_authorization_id,session_user)AND a.revoked_at IS NULL AND a.valid_until>clock_timestamp())THEN RAISE EXCEPTION 'Probe actual authority must remain current through commit' USING ERRCODE='P6301';END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER publication_probe_closed AFTER INSERT ON dreamecho_content.publication_rehearsal_probe_commands DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_publication_rehearsal_probe();

CREATE FUNCTION dreamecho_memory.approved_experiment_sources_until(t text,p text,r text,i text,b text,ids text[])RETURNS timestamptz LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE expiry timestamptz;BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR dreamecho_operations.object_matches(i,b)IS NOT TRUE THEN RETURN NULL;END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT unnest(ids)UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b))
 SELECT min(o.expires_at)INTO expiry FROM ancestors a JOIN dreamecho_memory.approved_experiment_ingress o ON(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)=(t,p,r,i,b,a.id);
 RETURN coalesce(expiry,'infinity'::timestamptz);
END $$;

-- Entire latest 0056 source closure retained; the new independent Content kind adds a conjunct.
CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id)AS(SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 external_ancestors(id)AS(SELECT $6 UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e JOIN external_ancestors a ON e.child_id=a.id)
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT dreamecho_memory.playtest_source_retired($1,$2,$3,$4,$5,$6)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection'AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp()AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources src ON(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id)=($1,$2,$3,$4,$5,a.id)WHERE src.source_kind='content_approved_experiment_projection'AND NOT dreamecho_memory.approved_experiment_source_current($1,$2,$3,$4,$5,a.id))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.branch_fork_copy_current($1,$2,$3,$4,$5,a.id))
$$;

-- The complete existing local and recursive parent leases remain authoritative.
CREATE OR REPLACE FUNCTION dreamecho_memory.player_memory_sources_view_lease(t text,p text,r text,i text,b text,source_ids text[])
RETURNS TABLE(issued_at timestamptz,expires_at timestamptz)LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE started timestamptz=clock_timestamp();expiry timestamptz;parent_expiry timestamptz;scope_group record;ids text[];old_b text=current_setting('dreamecho.branch_id',true);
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
 expiry=least(expiry,started+interval '30 seconds',dreamecho_memory.approved_experiment_sources_until(t,p,r,i,b,source_ids));
 IF expiry<=clock_timestamp()THEN RETURN;END IF;
 RETURN QUERY SELECT started,expiry;
END $$;

ALTER TABLE dreamecho_commerce.player_turn_admissions ADD COLUMN approved_experiment_policy text CHECK(approved_experiment_policy IS NULL OR approved_experiment_policy='dreamecho.approved_experiment.public_projection.v1'),ADD CHECK(approved_experiment_policy IS NULL OR private_compiler_policy IS NULL);
-- Core already has SELECT under approved_world_owner. The retail source check
-- runs as the invoker and independently verifies the exact instance and branch.
CREATE OR REPLACE FUNCTION dreamecho_commerce.check_player_turn_source(ad dreamecho_commerce.player_turn_admissions)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE;a dreamecho_interaction.turn_admissions%ROWTYPE;t dreamecho_interaction.turns%ROWTYPE;
 policy jsonb;offer jsonb;route jsonb;model jsonb;frozen jsonb:=ad.route_json::jsonb;task jsonb;input jsonb;request_body jsonb;input_raw text;body text;er bigint;pr bigint;tag text;h text;modes text[];now_ns numeric:=extract(epoch FROM clock_timestamp())*1000000000;
BEGIN
 PERFORM dreamecho_commerce.check_performance_quote_context('PLAYER','quote_create','world_turn',ad.instance_id,ad.branch_id);
 IF EXISTS(SELECT 1 FROM dreamecho_world.approved_experiment_entries e WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(ad.tenant_id,ad.principal_id,ad.region,ad.instance_id,ad.branch_id))IS DISTINCT FROM(ad.approved_experiment_policy IS NOT NULL)THEN RAISE EXCEPTION 'Independent actual approved entry acknowledgement required' USING ERRCODE='23514';END IF;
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

-- Transfer ownership only during migration, then remove schema creation.
GRANT CREATE ON SCHEMA dreamecho_content,dreamecho_memory,dreamecho_world TO dreamecho_publication_gate;
ALTER FUNCTION dreamecho_content.approved_experiment_player(text,text,text,bigint,bigint,timestamptz) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.approved_experiment_player(text,text,text,bigint,bigint,timestamptz) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.read_publication_for_experiment(text,text,text,bigint,bigint,timestamptz,text,text,text) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.read_publication_for_experiment(text,text,text,bigint,bigint,timestamptz,text,text,text) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.approved_experiment_expected_projection(dreamecho_content.publication_ugc_publications,dreamecho_content.publication_ugc_submissions) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.approved_experiment_expected_projection(dreamecho_content.publication_ugc_publications,dreamecho_content.publication_ugc_submissions) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.create_approved_experiment_grant(text,text,text,jsonb) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.create_approved_experiment_grant(text,text,text,jsonb) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.approved_experiment_grant_active(text,text,text,text,text,text) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.approved_experiment_grant_active(text,text,text,text,text,text) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.read_approved_experiment_grant(text,text,text,text,text,text) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.read_approved_experiment_grant(text,text,text,text,text,text) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.publication_rehearsal_root_current(dreamecho_content.private_playtest_grants,dreamecho_memory.content_ingress_origins,jsonb) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.publication_rehearsal_root_current(dreamecho_content.private_playtest_grants,dreamecho_memory.content_ingress_origins,jsonb) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.run_publication_rehearsal_probe(text,text,text,jsonb) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.run_publication_rehearsal_probe(text,text,text,jsonb) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_memory.approved_experiment_source_current(text,text,text,text,text,text) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_memory.approved_experiment_source_current(text,text,text,text,text,text) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_memory.approved_experiment_initial_observer(text,text,text,text,text,text,text) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_memory.approved_experiment_initial_observer(text,text,text,text,text,text,text) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_memory.approved_experiment_body_reader(text,text,text,text,text,text) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_memory.approved_experiment_body_reader(text,text,text,text,text,text) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_memory.guard_approved_experiment_permission() OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_memory.guard_approved_experiment_permission() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_world.assert_approved_experiment_state(text,text,text,text,text,boolean) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_world.assert_approved_experiment_state(text,text,text,text,text,boolean) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_world.close_approved_experiment_entry() OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_world.close_approved_experiment_entry() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_memory.close_approved_experiment_ingress() OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_memory.close_approved_experiment_ingress() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.guard_approved_experiment_grant() OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.guard_approved_experiment_grant() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.retire_approved_experiment() OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.retire_approved_experiment() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_world.guard_approved_experiment_state() OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_world.guard_approved_experiment_state() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_world.close_approved_experiment_event() OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_world.close_approved_experiment_event() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_content.close_publication_rehearsal_probe() OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.close_publication_rehearsal_probe() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
ALTER FUNCTION dreamecho_memory.approved_experiment_sources_until(text,text,text,text,text,text[]) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_memory.approved_experiment_sources_until(text,text,text,text,text,text[]) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.read_publication_for_experiment(text,text,text,bigint,bigint,timestamptz,text,text,text) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_content.create_approved_experiment_grant(text,text,text,jsonb) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_content.read_approved_experiment_grant(text,text,text,text,text,text) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_content.run_publication_rehearsal_probe(text,text,text,jsonb) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_memory.approved_experiment_source_current(text,text,text,text,text,text) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_memory.approved_experiment_initial_observer(text,text,text,text,text,text,text) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_memory.approved_experiment_body_reader(text,text,text,text,text,text) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_memory.approved_experiment_sources_until(text,text,text,text,text,text[]) TO dreamecho_core;
ALTER FUNCTION dreamecho_content.publication_rehearsal_manifest_current(dreamecho_content.private_playtest_grants,dreamecho_memory.content_ingress_origins,jsonb) OWNER TO dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_content.publication_rehearsal_manifest_current(dreamecho_content.private_playtest_grants,dreamecho_memory.content_ingress_origins,jsonb) FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE CREATE ON SCHEMA dreamecho_content,dreamecho_memory,dreamecho_world FROM dreamecho_publication_gate;
RESET ROLE;
