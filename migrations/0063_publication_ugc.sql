-- Real scoped creator publication metadata. No World/Memory writes in this slice.
-- The separate experiment-entry extension is appended after this catalog gate.
DO $role_check$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='dreamecho_publication_gate') THEN
  CREATE ROLE dreamecho_publication_gate NOLOGIN NOINHERIT NOBYPASSRLS;
 ELSIF NOT EXISTS(SELECT 1 FROM pg_roles r WHERE r.rolname='dreamecho_publication_gate' AND NOT(r.rolcanlogin OR r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls OR r.rolinherit) AND NOT EXISTS(SELECT 1 FROM pg_auth_members m JOIN pg_roles member ON member.oid=m.member WHERE m.roleid=r.oid AND member.rolname<>'dreamecho_migration_owner')) THEN
  RAISE EXCEPTION 'Existing dedicated role is not a safe migration role';
 END IF;
END $role_check$;
GRANT dreamecho_publication_gate TO dreamecho_migration_owner;
SET ROLE dreamecho_migration_owner;
GRANT USAGE ON SCHEMA dreamecho_identity,dreamecho_content,dreamecho_asset,dreamecho_operations,dreamecho_commerce TO dreamecho_publication_gate;

CREATE TABLE dreamecho_content.publication_ugc_policies(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,policy_hash dreamecho_identity.digest NOT NULL,
 policy_revision dreamecho_identity.safe_counter NOT NULL CHECK(policy_revision>0),reader_hash dreamecho_identity.digest NOT NULL,route_hash dreamecho_identity.digest NOT NULL,
 required_checks text[] NOT NULL CHECK(required_checks=ARRAY['schema','public_projection','source_rights','asset_rights','dependency_closure','reader_compatibility','route_binding','behavior_rehearsal']::text[]),
 valid_until timestamptz NOT NULL,enabled boolean NOT NULL DEFAULT false,
 PRIMARY KEY(tenant_id,region,policy_hash),
 CHECK(policy_hash=dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.publication_ugc.policy.v1','revision',policy_revision,'readerHash',reader_hash,'routeHash',route_hash,'requiredChecks',to_jsonb(required_checks),'use','catalog_preview_only')))
);
CREATE UNIQUE INDEX publication_ugc_one_active_policy ON dreamecho_content.publication_ugc_policies(tenant_id,region)WHERE enabled;
CREATE TABLE dreamecho_content.publication_ugc_validator_authorizations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,authorization_id dreamecho_identity.opaque_id NOT NULL,execution_login name NOT NULL,execution_identity text NOT NULL CHECK(length(execution_identity)BETWEEN 1 AND 128),policy_hash dreamecho_identity.digest NOT NULL,valid_until timestamptz NOT NULL,revoked_at timestamptz,
 PRIMARY KEY(tenant_id,region,authorization_id),FOREIGN KEY(tenant_id,region,policy_hash)REFERENCES dreamecho_content.publication_ugc_policies
);
CREATE UNIQUE INDEX publication_ugc_active_validator ON dreamecho_content.publication_ugc_validator_authorizations(tenant_id,region,execution_login,policy_hash)WHERE revoked_at IS NULL;
CREATE TABLE dreamecho_content.publication_ugc_reviewer_authorizations(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,authorization_id dreamecho_identity.opaque_id NOT NULL,reviewer_principal_id dreamecho_identity.opaque_id NOT NULL,policy_hash dreamecho_identity.digest NOT NULL,valid_until timestamptz NOT NULL,revoked_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,authorization_id),CHECK(principal_id<>reviewer_principal_id),
 FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,reviewer_principal_id,region)REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,region,policy_hash)REFERENCES dreamecho_content.publication_ugc_policies
);
CREATE UNIQUE INDEX publication_ugc_active_reviewer ON dreamecho_content.publication_ugc_reviewer_authorizations(tenant_id,principal_id,region,reviewer_principal_id,policy_hash)WHERE revoked_at IS NULL;
CREATE TABLE dreamecho_content.publication_ugc_validation_reports(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 report_id dreamecho_identity.opaque_id NOT NULL CHECK(report_id~'^de_playtest_[0-9a-hjkmnp-tv-z]{26}$'),binding_hash dreamecho_identity.digest NOT NULL,binding_json jsonb NOT NULL,
 report_hash dreamecho_identity.digest NOT NULL,report_json jsonb NOT NULL,execution_login name NOT NULL,execution_identity text NOT NULL,validator_authorization_id dreamecho_identity.opaque_id NOT NULL,
 result text NOT NULL CHECK(result IN('PASS','FAIL','NOT_RUN')),executed_at timestamptz NOT NULL,valid_until timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,report_id),UNIQUE(tenant_id,principal_id,region,report_hash),
 FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,FOREIGN KEY(tenant_id,region,validator_authorization_id)REFERENCES dreamecho_content.publication_ugc_validator_authorizations(tenant_id,region,authorization_id),
 CHECK(binding_hash=binding_json->>'bindingHash'),CHECK(report_hash=dreamecho_content.playtest_digest(report_json)),CHECK(octet_length(report_json::text)BETWEEN 2 AND 16384)
);
CREATE INDEX publication_ugc_report_binding ON dreamecho_content.publication_ugc_validation_reports(tenant_id,principal_id,region,binding_hash,executed_at DESC,report_id DESC);
CREATE TABLE dreamecho_content.publication_ugc_submissions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 submission_id dreamecho_identity.opaque_id NOT NULL CHECK(submission_id~'^de_submission_[0-9a-hjkmnp-tv-z]{26}$'),binding_json jsonb NOT NULL,binding_hash dreamecho_identity.digest NOT NULL,
 preview_json jsonb,redacted_at timestamptz,visibility text NOT NULL CHECK(visibility IN('unlisted','public')),rights_declaration text NOT NULL CHECK(rights_declaration='i_have_reviewed_and_hold_publication_rights'),
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,submission_id),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 CHECK(binding_hash=binding_json->>'bindingHash'),CHECK(binding_hash=dreamecho_content.playtest_digest(binding_json-'bindingHash')),
 CHECK((preview_json IS NOT NULL AND redacted_at IS NULL AND binding_json->>'projectionHash'=dreamecho_content.playtest_digest(preview_json)AND octet_length(preview_json::text)BETWEEN 2 AND 262144)OR(preview_json IS NULL AND redacted_at IS NOT NULL))
);
CREATE TABLE dreamecho_content.publication_ugc_reviews(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,submission_id dreamecho_identity.opaque_id NOT NULL,
 reviewer_principal_id dreamecho_identity.opaque_id NOT NULL,reviewer_authorization_id dreamecho_identity.opaque_id NOT NULL,decision text NOT NULL CHECK(decision IN('approve','reject')),review_note text NOT NULL CHECK(char_length(review_note)BETWEEN 1 AND 1024),
 report_id dreamecho_identity.opaque_id,report_hash dreamecho_identity.digest,operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,submission_id),CHECK(principal_id<>reviewer_principal_id),CHECK(decision<>'approve'OR(report_id IS NOT NULL AND report_hash IS NOT NULL)),
 FOREIGN KEY(tenant_id,principal_id,region,submission_id)REFERENCES dreamecho_content.publication_ugc_submissions,
 FOREIGN KEY(tenant_id,principal_id,region,report_id)REFERENCES dreamecho_content.publication_ugc_validation_reports,
 FOREIGN KEY(tenant_id,principal_id,region,reviewer_authorization_id)REFERENCES dreamecho_content.publication_ugc_reviewer_authorizations(tenant_id,principal_id,region,authorization_id)
);
CREATE TABLE dreamecho_content.publication_ugc_publications(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,publication_id dreamecho_identity.opaque_id NOT NULL,
 submission_id dreamecho_identity.opaque_id NOT NULL,publication_hash dreamecho_identity.digest NOT NULL,publication_json jsonb NOT NULL,world_version_id dreamecho_identity.opaque_id,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,published_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,publication_id),UNIQUE(tenant_id,principal_id,region,submission_id),
 FOREIGN KEY(tenant_id,principal_id,region,submission_id)REFERENCES dreamecho_content.publication_ugc_submissions,
 FOREIGN KEY(tenant_id,principal_id,region,submission_id)REFERENCES dreamecho_content.publication_ugc_reviews,
 FOREIGN KEY(tenant_id,principal_id,region,world_version_id)REFERENCES dreamecho_content.versions(tenant_id,principal_id,region,version_id),
 CHECK(publication_hash=publication_json->>'publicationHash'),CHECK(publication_hash=dreamecho_content.playtest_digest(publication_json-'publicationHash')),
 CHECK(publication_json->>'publicationUse'='catalog_preview_only'AND publication_json->'grantsWorldEntry'='false'::jsonb)
);
CREATE TABLE dreamecho_content.publication_ugc_withdrawals(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,publication_id dreamecho_identity.opaque_id NOT NULL,reason text NOT NULL CHECK(char_length(reason)BETWEEN 1 AND 512),operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,publication_id),FOREIGN KEY(tenant_id,principal_id,region,publication_id)REFERENCES dreamecho_content.publication_ugc_publications
);
CREATE TABLE dreamecho_content.publication_ugc_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 operation_type text NOT NULL CHECK(operation_type IN('publication_ugc.submit','publication_ugc.review','publication_ugc.publish','publication_ugc.withdraw')),target_id text NOT NULL CHECK(length(target_id)BETWEEN 1 AND 128),idempotency_key text NOT NULL CHECK(idempotency_key~'^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,receipt_json jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 accepted_session_epoch bigint NOT NULL,accepted_authorization_version bigint NOT NULL,subject_expires_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,operation_type,target_id,idempotency_key),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 CHECK(octet_length(receipt_json::text)BETWEEN 2 AND 16384)
);

-- No default rights or reviewer enrollment is installed. Deployment explicitly
-- configures policy, a distinct reviewer and a trusted validation login.
DO $ugc_rls$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['publication_ugc_policies','publication_ugc_validator_authorizations','publication_ugc_reviewer_authorizations','publication_ugc_validation_reports','publication_ugc_submissions','publication_ugc_reviews','publication_ugc_publications','publication_ugc_withdrawals','publication_ugc_commands']LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY publication_gate_scope ON dreamecho_content.%I TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))WITH CHECK(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))',n);
  EXECUTE format('CREATE POLICY publication_admin ON dreamecho_content.%I TO dreamecho_migration_owner USING(true)WITH CHECK(true)',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery',n);
  EXECUTE format('GRANT SELECT ON dreamecho_content.%I TO dreamecho_publication_gate',n);
  IF n NOT IN('publication_ugc_policies','publication_ugc_validator_authorizations','publication_ugc_reviewer_authorizations')THEN
   EXECUTE format('GRANT INSERT ON dreamecho_content.%I TO dreamecho_publication_gate',n);
   IF n<>'publication_ugc_submissions'THEN EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_content.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);END IF;
  END IF;
 END LOOP;
END $ugc_rls$;
CREATE POLICY publication_original_owner ON dreamecho_content.publication_ugc_commands FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
GRANT SELECT ON dreamecho_content.publication_ugc_commands TO dreamecho_core;
GRANT UPDATE(preview_json,redacted_at)ON dreamecho_content.publication_ugc_submissions TO dreamecho_publication_gate;
-- PostgreSQL row SHARE locks require UPDATE privilege on at least one column.
-- Only immutable identity columns are granted for lock admission; the existing
-- monotone/immutable triggers reject any identity mutation. Core cannot SET ROLE
-- to this NOLOGIN gate and none of its public entry functions updates these keys.
GRANT UPDATE(policy_hash)ON dreamecho_content.publication_ugc_policies TO dreamecho_publication_gate;
GRANT UPDATE(authorization_id)ON dreamecho_content.publication_ugc_validator_authorizations,dreamecho_content.publication_ugc_reviewer_authorizations TO dreamecho_publication_gate;
GRANT UPDATE(publication_id)ON dreamecho_content.publication_ugc_publications TO dreamecho_publication_gate;
CREATE FUNCTION dreamecho_content.publication_ugc_grant_monotone()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN IF TG_OP='DELETE'OR(to_jsonb(NEW)-'revoked_at')IS DISTINCT FROM(to_jsonb(OLD)-'revoked_at')OR OLD.revoked_at IS NOT NULL OR NEW.revoked_at IS NULL OR NEW.revoked_at>clock_timestamp()THEN RAISE EXCEPTION 'Authorization is append-only and can only be revoked once' USING ERRCODE='23514';END IF;RETURN NEW;END $$;
CREATE TRIGGER publication_validator_revocation BEFORE UPDATE OR DELETE ON dreamecho_content.publication_ugc_validator_authorizations FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_grant_monotone();
CREATE TRIGGER publication_reviewer_revocation BEFORE UPDATE OR DELETE ON dreamecho_content.publication_ugc_reviewer_authorizations FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_grant_monotone();
CREATE FUNCTION dreamecho_content.publication_ugc_policy_monotone()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN IF TG_OP='DELETE'OR(to_jsonb(NEW)-'enabled')IS DISTINCT FROM(to_jsonb(OLD)-'enabled')OR NOT OLD.enabled OR NEW.enabled THEN RAISE EXCEPTION 'Policy is immutable and can only be disabled; a new revision requires new evidence' USING ERRCODE='23514';END IF;RETURN NEW;END $$;
CREATE TRIGGER publication_policy_monotone BEFORE UPDATE OR DELETE ON dreamecho_content.publication_ugc_policies FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_policy_monotone();

-- Gate role can inspect source availability metadata only through the guarded
-- entry points below. No Runtime or new browser role receives these privileges.
DO $ugc_source_metadata$ DECLARE n text;schema_name text;table_name text;BEGIN
 FOREACH n IN ARRAY ARRAY['identity.session_controls','identity.memberships','content.packages','content.draft_revisions','content.draft_heads','content.private_definition_bodies','content.draft_suppressions','content.draft_revision_suppressions','content.character_revisions','content.character_heads','content.character_definition_bodies','content.character_suppressions','content.draft_character_dependencies','content.generation_adoption_roots','content.generation_sources','content.generation_source_dependencies','content.generation_source_suppressions','content.generation_revision_suppressions','content.world_source_revision_bindings','content.world_source_archives','content.world_source_erasures','asset.media_versions','asset.media_license_states']LOOP
  schema_name:='dreamecho_'||split_part(n,'.',1);table_name:=split_part(n,'.',2);
  EXECUTE format('GRANT SELECT ON %I.%I TO dreamecho_publication_gate',schema_name,table_name);
  EXECUTE format('CREATE POLICY publication_source_metadata ON %I.%I FOR SELECT TO dreamecho_publication_gate USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))',schema_name,table_name);
 END LOOP;
 FOREACH table_name IN ARRAY ARRAY['versions','publication_proofs','publications','playtest_reports']LOOP
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_publication_gate',table_name);
  EXECUTE format('CREATE POLICY publication_baseline_publisher ON dreamecho_content.%I TO dreamecho_publication_gate USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',table_name);
 END LOOP;
END $ugc_source_metadata$;

CREATE FUNCTION dreamecho_content.publication_ugc_actor(t text,p text,r text,e bigint,a bigint,until_at timestamptz,required_role text)RETURNS timestamptz LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE deadline timestamptz;BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR until_at<=clock_timestamp()OR required_role NOT IN('AUTHOR','OPERATOR','ANY')THEN RAISE EXCEPTION 'Actual current session required' USING ERRCODE='42501';END IF;
 SELECT least(max(m.valid_until),until_at)INTO deadline FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)
 WHERE(c.tenant_id,c.principal_id,c.region)=(t,p,r)AND c.active AND c.session_epoch=e AND c.authorization_version=a AND m.authorization_version=a AND m.valid_until>clock_timestamp()AND(required_role='ANY'OR m.role_name=required_role);
 IF deadline IS NULL OR deadline<=clock_timestamp()THEN RAISE EXCEPTION 'Current required membership missing' USING ERRCODE='42501';END IF;RETURN deadline;
END $$;
CREATE FUNCTION dreamecho_content.publication_ugc_author_until(t text,p text,r text)RETURNS timestamptz LANGUAGE sql SET search_path=pg_catalog AS $$
 SELECT max(m.valid_until)FROM dreamecho_identity.memberships m JOIN dreamecho_identity.session_controls c USING(tenant_id,principal_id,region)
 WHERE(m.tenant_id,m.principal_id,m.region)=(t,p,r)AND m.role_name='AUTHOR'AND c.active AND c.authorization_version=m.authorization_version AND m.valid_until>clock_timestamp()
$$;
CREATE FUNCTION dreamecho_content.publication_ugc_current_policy(t text,p text,r text)RETURNS TABLE(policy_hash text,reader_hash text,route_hash text,valid_until timestamptz,enabled boolean) LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Current owner scope required' USING ERRCODE='42501';END IF;
 RETURN QUERY SELECT q.policy_hash::text,q.reader_hash::text,q.route_hash::text,q.valid_until,q.enabled FROM dreamecho_content.publication_ugc_policies q WHERE q.tenant_id=t AND q.region=r AND q.enabled AND q.valid_until>clock_timestamp() LIMIT 1;
 IF NOT FOUND THEN RETURN QUERY SELECT dreamecho_content.playtest_digest(jsonb_build_object('kind','dreamecho.publication_ugc.unconfigured.v1')),dreamecho_content.playtest_digest(jsonb_build_object('kind','unconfigured_reader')),dreamecho_content.playtest_digest(jsonb_build_object('kind','unconfigured_route')),'epoch'::timestamptz,false;END IF;
END $$;
CREATE FUNCTION dreamecho_content.publication_ugc_target_available(t text,p text,r text,target jsonb,require_head boolean DEFAULT false)RETURNS boolean LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE i text:=target->>'targetId';v bigint:=(target->>'revision')::bigint;h text:=target->>'contentHash';target_etag text:=target->>'etag';k text:=target->>'kind';okay boolean;
BEGIN
 IF k='world'THEN
  SELECT EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions d JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash)
   WHERE(d.tenant_id,d.principal_id,d.region,d.package_id,d.revision)=(t,p,r,i,v)AND d.content_hash=h AND d.etag=target_etag AND b.body_state='ACTIVE'
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions z WHERE(z.tenant_id,z.principal_id,z.region,z.content_hash)=(t,p,r,h))
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions z WHERE(z.tenant_id,z.principal_id,z.region,z.package_id,z.revision)=(t,p,r,i,v))
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE(z.tenant_id,z.principal_id,z.region,z.target_kind,z.target_id,z.target_revision)=(t,p,r,'world_draft_revision',i,v))
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.world_source_revision_bindings w LEFT JOIN dreamecho_content.world_source_archives a USING(tenant_id,principal_id,region,archive_id,payload_sha256)LEFT JOIN dreamecho_content.world_source_erasures z USING(tenant_id,principal_id,region,archive_id,payload_sha256)WHERE(w.tenant_id,w.principal_id,w.region,w.package_id,w.revision)=(t,p,r,i,v)AND(a.body_state IS DISTINCT FROM'ACTIVE'OR z.archive_id IS NOT NULL))
   AND(NOT require_head OR EXISTS(SELECT 1 FROM dreamecho_content.draft_heads q WHERE(q.tenant_id,q.principal_id,q.region,q.package_id,q.head_revision)=(t,p,r,i,v))))INTO okay;
 ELSIF k='character'THEN
  SELECT EXISTS(SELECT 1 FROM dreamecho_content.character_revisions d JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash)
   JOIN dreamecho_content.character_heads q USING(tenant_id,principal_id,region,character_asset_id)JOIN dreamecho_content.character_revisions current_head ON(current_head.tenant_id,current_head.principal_id,current_head.region,current_head.character_asset_id,current_head.revision)=(q.tenant_id,q.principal_id,q.region,q.character_asset_id,q.revision)
   WHERE(d.tenant_id,d.principal_id,d.region,d.character_asset_id,d.revision)=(t,p,r,i,v)AND d.content_hash=h AND d.etag=target_etag AND d.status='active'AND current_head.status='active'AND b.body_state='ACTIVE'AND(NOT require_head OR q.revision=v)
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z WHERE(z.tenant_id,z.principal_id,z.region,z.content_hash)=(t,p,r,h))
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE(z.tenant_id,z.principal_id,z.region,z.target_kind,z.target_id,z.target_revision)=(t,p,r,'character_revision',i,v)))INTO okay;
 ELSE RETURN false;END IF;
 RETURN coalesce(okay,false);
END $$;

CREATE FUNCTION dreamecho_content.publication_ugc_dependency_hash_internal(t text,p text,r text,target jsonb)RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE payload jsonb;source_rows jsonb;roles jsonb;archives jsonb;media jsonb;BEGIN
 IF t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')OR dreamecho_content.publication_ugc_target_available(t,p,r,target,false)IS NOT TRUE THEN RAISE EXCEPTION 'Exact original source no longer available' USING ERRCODE='P6302';END IF;
 -- Full bound generation closure; no LIMIT or truncation can hide a dependency.
 WITH RECURSIVE roots AS(
  SELECT g.source_id,g.source_revision FROM dreamecho_content.generation_adoption_roots g WHERE(g.tenant_id,g.principal_id,g.region,g.target_kind,g.target_id,g.target_revision)=(t,p,r,CASE target->>'kind'WHEN'world'THEN'world_draft_revision'ELSE'character_revision'END,target->>'targetId',(target->>'revision')::bigint)
  UNION SELECT g.source_id,g.source_revision FROM dreamecho_content.generation_adoption_roots g JOIN dreamecho_content.draft_character_dependencies d ON(g.tenant_id,g.principal_id,g.region,g.target_kind,g.target_id,g.target_revision)=(d.tenant_id,d.principal_id,d.region,'character_revision',d.character_asset_id,d.character_revision)WHERE(d.tenant_id,d.principal_id,d.region,d.package_id,d.revision)=(t,p,r,target->>'targetId',(target->>'revision')::bigint)AND target->>'kind'='world'
 ),closure AS(SELECT * FROM roots UNION SELECT d.parent_source_id,d.parent_source_revision FROM closure c JOIN dreamecho_content.generation_source_dependencies d ON(d.tenant_id,d.principal_id,d.region,d.child_source_id,d.child_revision)=(t,p,r,c.source_id,c.source_revision)WHERE d.parent_kind='generation_source')
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',c.source_id,'revision',c.source_revision,'hash',s.content_hash,'state',s.body_state,'epoch',s.source_epoch,'dependencies',s.dependency_manifest_hash,'suppressed',z.source_id IS NOT NULL)ORDER BY c.source_id,c.source_revision),'[]'::jsonb)INTO source_rows FROM closure c LEFT JOIN dreamecho_content.generation_sources s ON(s.tenant_id,s.principal_id,s.region,s.source_id,s.source_revision)=(t,p,r,c.source_id,c.source_revision)LEFT JOIN dreamecho_content.generation_source_suppressions z ON(z.tenant_id,z.principal_id,z.region,z.source_id,z.source_revision)=(t,p,r,c.source_id,c.source_revision);
 IF jsonb_array_length(source_rows)>256 OR EXISTS(SELECT 1 FROM jsonb_array_elements(source_rows)x WHERE x->>'state'IS DISTINCT FROM'AVAILABLE'OR x->'suppressed'<>'false'::jsonb)THEN RAISE EXCEPTION 'Complete current generation closure required' USING ERRCODE='P6302';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',d.character_asset_id,'revision',d.character_revision,'hash',d.character_content_hash,'state',b.body_state,'suppressed',z.content_hash IS NOT NULL OR g.target_id IS NOT NULL)ORDER BY d.character_asset_id,d.character_revision),'[]'::jsonb)INTO roles FROM dreamecho_content.draft_character_dependencies d JOIN dreamecho_content.character_definition_bodies b ON(b.tenant_id,b.principal_id,b.region,b.content_hash)=(d.tenant_id,d.principal_id,d.region,d.character_content_hash)LEFT JOIN dreamecho_content.character_suppressions z ON(z.tenant_id,z.principal_id,z.region,z.content_hash)=(d.tenant_id,d.principal_id,d.region,d.character_content_hash)LEFT JOIN dreamecho_content.generation_revision_suppressions g ON(g.tenant_id,g.principal_id,g.region,g.target_kind,g.target_id,g.target_revision)=(d.tenant_id,d.principal_id,d.region,'character_revision',d.character_asset_id,d.character_revision)WHERE(d.tenant_id,d.principal_id,d.region,d.package_id,d.revision)=(t,p,r,target->>'targetId',(target->>'revision')::bigint)AND target->>'kind'='world';
 IF jsonb_array_length(roles)>64 OR EXISTS(SELECT 1 FROM jsonb_array_elements(roles)x WHERE x->>'state'<>'ACTIVE'OR x->'suppressed'<>'false'::jsonb)THEN RAISE EXCEPTION 'Complete current cast closure required' USING ERRCODE='P6302';END IF;
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',a.archive_id,'hash',a.payload_sha256,'state',a.body_state,'suppressed',z.archive_id IS NOT NULL)ORDER BY a.archive_id),'[]'::jsonb)INTO archives FROM dreamecho_content.world_source_revision_bindings w JOIN dreamecho_content.world_source_archives a USING(tenant_id,principal_id,region,archive_id,payload_sha256)LEFT JOIN dreamecho_content.world_source_erasures z USING(tenant_id,principal_id,region,archive_id,payload_sha256)WHERE(w.tenant_id,w.principal_id,w.region,w.package_id,w.revision)=(t,p,r,target->>'targetId',(target->>'revision')::bigint)AND target->>'kind'='world';
 -- Media rights fence is conservative across this owner. It never invents a
 -- license for an imported URL or grants media playback to this catalog view.
 SELECT coalesce(jsonb_agg(jsonb_build_object('id',v.asset_id,'version',v.asset_version,'hash',v.content_hash,'state',v.lifecycle,'epoch',v.governance_epoch,'licenseId',l.license_id,'licenseVersion',l.license_version,'revoked',l.revoked_at IS NOT NULL,'expired',l.valid_until<=clock_timestamp(),'validUntil',dreamecho_content.playtest_timestamp(l.valid_until))ORDER BY v.asset_id,v.asset_version),'[]'::jsonb)INTO media FROM dreamecho_asset.media_versions v LEFT JOIN dreamecho_asset.media_license_states l USING(tenant_id,principal_id,region,license_id,license_version)WHERE(v.tenant_id,v.principal_id,v.region)=(t,p,r);
 IF jsonb_array_length(media)>256 THEN RAISE EXCEPTION 'Complete asset fence budget exceeded' USING ERRCODE='P6301';END IF;
 payload:=jsonb_build_object('target',target,'generationSources',source_rows,'cast',roles,'archives',archives,'assetRights',media);RETURN dreamecho_content.playtest_digest(payload);
END $$;
CREATE FUNCTION dreamecho_content.publication_ugc_dependency_hash(t text,p text,r text,target jsonb)RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual owner scope required' USING ERRCODE='42501';END IF;RETURN dreamecho_content.publication_ugc_dependency_hash_internal(t,p,r,target);END $$;

CREATE FUNCTION dreamecho_content.publication_ugc_validation_internal(t text,p text,r text,binding text)RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_content.publication_ugc_validation_reports%ROWTYPE;status text;BEGIN
 IF t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')THEN RAISE EXCEPTION 'Current tenant/region required' USING ERRCODE='42501';END IF;
 SELECT * INTO q FROM dreamecho_content.publication_ugc_validation_reports v WHERE(v.tenant_id,v.principal_id,v.region,v.binding_hash)=(t,p,r,binding)ORDER BY v.executed_at DESC,v.report_id DESC LIMIT 1;
 IF NOT FOUND THEN RETURN jsonb_build_object('status','NOT_RUN','reportId',NULL,'reportHash',NULL,'bindingHash',binding,'checks','[]'::jsonb,'executedAt',NULL,'validUntil',NULL);END IF;
 status:=CASE WHEN q.valid_until<=clock_timestamp()OR NOT EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_validator_authorizations a WHERE(a.tenant_id,a.region,a.execution_login,a.policy_hash,a.authorization_id)=(t,r,q.execution_login,q.binding_json->>'policyHash',q.validator_authorization_id)AND a.revoked_at IS NULL AND a.valid_until>clock_timestamp())THEN'EXPIRED'ELSE q.result END;
 RETURN jsonb_build_object('status',status,'reportId',q.report_id,'reportHash',q.report_hash,'bindingHash',q.binding_hash,'checks',q.report_json->'checks','executedAt',dreamecho_content.playtest_timestamp(q.executed_at),'validUntil',dreamecho_content.playtest_timestamp(q.valid_until));
END $$;
CREATE FUNCTION dreamecho_content.publication_ugc_validation(t text,p text,r text,binding text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual owner scope required' USING ERRCODE='42501';END IF;RETURN dreamecho_content.publication_ugc_validation_internal(t,p,r,binding);END $$;

CREATE FUNCTION dreamecho_content.register_publication_ugc_validation(t text,p text,r text,report jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE auth dreamecho_content.publication_ugc_validator_authorizations%ROWTYPE;policy dreamecho_content.publication_ugc_policies%ROWTYPE;b jsonb:=report->'binding';checks jsonb:=report->'checks';result text;until_at timestamptz;finished timestamptz;BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR NOT(report?&ARRAY['reportId','binding','checks','startedAt','finishedAt','validUntil','executionIdentity','executionReceiptHash'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(report)k WHERE k<>ALL(ARRAY['reportId','binding','checks','startedAt','finishedAt','validUntil','executionIdentity','executionReceiptHash']))OR coalesce(report->>'reportId','')!~'^de_playtest_[0-9a-hjkmnp-tv-z]{26}$'OR coalesce(report->>'executionReceiptHash','')!~'^sha256:[0-9a-f]{64}$'THEN RAISE EXCEPTION 'Closed real execution report required' USING ERRCODE='42501';END IF;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,p,r)::text,0));
 SELECT * INTO auth FROM dreamecho_content.publication_ugc_validator_authorizations a WHERE(a.tenant_id,a.region,a.execution_login,a.policy_hash)=(t,r,session_user,b->>'policyHash')AND a.revoked_at IS NULL AND a.valid_until>clock_timestamp()FOR SHARE;
 SELECT * INTO policy FROM dreamecho_content.publication_ugc_policies q WHERE(q.tenant_id,q.region,q.policy_hash)=(t,r,b->>'policyHash')AND q.enabled AND q.valid_until>clock_timestamp()FOR SHARE;
 IF auth.execution_login IS NULL OR policy.policy_hash IS NULL OR report->>'executionIdentity'IS DISTINCT FROM auth.execution_identity OR b->>'readerHash'IS DISTINCT FROM policy.reader_hash OR b->>'routeHash'IS DISTINCT FROM policy.route_hash OR b->>'bindingHash'IS DISTINCT FROM dreamecho_content.playtest_digest(b-'bindingHash')OR b->>'dependencyHash'IS DISTINCT FROM dreamecho_content.publication_ugc_dependency_hash_internal(t,p,r,b->'target')OR NOT EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_submissions s WHERE(s.tenant_id,s.principal_id,s.region,s.binding_hash)=(t,p,r,b->>'bindingHash')AND s.binding_json=b AND s.preview_json IS NOT NULL)THEN RAISE EXCEPTION 'Independently configured exact validation execution against a real submission required' USING ERRCODE='42501';END IF;
 IF jsonb_typeof(checks)IS DISTINCT FROM'array'OR jsonb_array_length(checks)<>8 OR(SELECT count(DISTINCT x->>'checkId')FROM jsonb_array_elements(checks)x)<>8 OR EXISTS(SELECT 1 FROM jsonb_array_elements(checks)x WHERE NOT(x?&ARRAY['checkId','result','evidenceHash'])OR coalesce(x->>'checkId','')<>ALL(policy.required_checks)OR coalesce(x->>'result','')NOT IN('PASS','FAIL','NOT_RUN')OR(x->>'result'='PASS'AND coalesce(x->>'evidenceHash','')!~'^sha256:[0-9a-f]{64}$')OR EXISTS(SELECT 1 FROM jsonb_object_keys(x)k WHERE k<>ALL(ARRAY['checkId','result','evidenceHash'])))THEN RAISE EXCEPTION 'Complete actual assertion results required' USING ERRCODE='23514';END IF;
 finished:=(report->>'finishedAt')::timestamptz;until_at:=least((report->>'validUntil')::timestamptz,policy.valid_until,auth.valid_until,dreamecho_content.publication_ugc_author_until(t,p,r));
 IF finished>clock_timestamp()OR finished<(report->>'startedAt')::timestamptz OR until_at<=clock_timestamp()OR until_at>finished+interval'24 hours'THEN RAISE EXCEPTION 'Real bounded execution times required' USING ERRCODE='23514';END IF;
 result:=CASE WHEN EXISTS(SELECT 1 FROM jsonb_array_elements(checks)x WHERE x->>'result'='FAIL')THEN'FAIL'WHEN EXISTS(SELECT 1 FROM jsonb_array_elements(checks)x WHERE x->>'result'='NOT_RUN')THEN'NOT_RUN'ELSE'PASS'END;
 INSERT INTO dreamecho_content.publication_ugc_validation_reports(tenant_id,principal_id,region,report_id,binding_hash,binding_json,report_hash,report_json,execution_login,execution_identity,validator_authorization_id,result,executed_at,valid_until)VALUES(t,p,r,report->>'reportId',b->>'bindingHash',b,dreamecho_content.playtest_digest(report),report,session_user,auth.execution_identity,auth.authorization_id,result,finished,until_at);
 RETURN dreamecho_content.publication_ugc_validation_internal(t,p,r,b->>'bindingHash');
END $$;

CREATE FUNCTION dreamecho_content.publication_ugc_require_bound(t text,p text,r text,b jsonb,require_pass boolean DEFAULT false)RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE policy dreamecho_content.publication_ugc_policies%ROWTYPE;v jsonb;BEGIN
 SELECT * INTO policy FROM dreamecho_content.publication_ugc_policies q WHERE(q.tenant_id,q.region,q.policy_hash)=(t,r,b->>'policyHash')AND q.enabled AND q.valid_until>clock_timestamp()FOR SHARE;
 IF policy.policy_hash IS NULL OR b->>'readerHash'IS DISTINCT FROM policy.reader_hash OR b->>'routeHash'IS DISTINCT FROM policy.route_hash OR dreamecho_content.publication_ugc_author_until(t,p,r)IS NULL THEN RAISE EXCEPTION 'Configured current publication policy required' USING ERRCODE='P6303';END IF;
 IF b->>'bindingHash'IS DISTINCT FROM dreamecho_content.playtest_digest(b-'bindingHash')OR b->>'dependencyHash'IS DISTINCT FROM dreamecho_content.publication_ugc_dependency_hash_internal(t,p,r,b->'target')THEN RAISE EXCEPTION 'Original source/rights/reader/route changed' USING ERRCODE='P6302';END IF;
 v:=dreamecho_content.publication_ugc_validation_internal(t,p,r,b->>'bindingHash');IF require_pass AND v->>'status'IS DISTINCT FROM'PASS'THEN RAISE EXCEPTION 'Actual complete matching validation required' USING ERRCODE='P6301';END IF;RETURN v;
END $$;

CREATE FUNCTION dreamecho_content.publication_ugc_submission_json(t text,p text,r text,id text)RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s dreamecho_content.publication_ugc_submissions%ROWTYPE;review dreamecho_content.publication_ugc_reviews%ROWTYPE;pub dreamecho_content.publication_ugc_publications%ROWTYPE;withdrawal dreamecho_content.publication_ugc_withdrawals%ROWTYPE;status text:='pending';revision bigint:=1;updated timestamptz;BEGIN
 SELECT * INTO s FROM dreamecho_content.publication_ugc_submissions q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,p,r,id);IF NOT FOUND THEN RAISE EXCEPTION 'Submission absent' USING ERRCODE='P6304';END IF;
 SELECT * INTO review FROM dreamecho_content.publication_ugc_reviews q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,p,r,id);updated:=s.created_at;
 IF FOUND THEN status:=CASE review.decision WHEN'approve'THEN'approved'ELSE'rejected'END;revision:=2;updated:=review.created_at;END IF;
 SELECT * INTO pub FROM dreamecho_content.publication_ugc_publications q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,p,r,id);
 IF FOUND THEN status:='published';revision:=3;updated:=pub.published_at;SELECT * INTO withdrawal FROM dreamecho_content.publication_ugc_withdrawals q WHERE(q.tenant_id,q.principal_id,q.region,q.publication_id)=(t,p,r,pub.publication_id);IF FOUND THEN status:='withdrawn';revision:=4;updated:=withdrawal.created_at;END IF;END IF;
 RETURN jsonb_build_object('schemaVersion','1','submissionId',id,'authorPrincipalId',p,'revision',revision,'binding',s.binding_json,'visibility',s.visibility,'status',status,'validation',dreamecho_content.publication_ugc_validation_internal(t,p,r,s.binding_hash),'reviewerPrincipalId',review.reviewer_principal_id,'reviewNote',review.review_note,'publication',pub.publication_json,'createdAt',dreamecho_content.playtest_timestamp(s.created_at),'updatedAt',dreamecho_content.playtest_timestamp(updated),'preview',NULL,'bodyIssuedAt',NULL,'bodyReadableUntil',NULL);
END $$;
CREATE FUNCTION dreamecho_content.publication_ugc_reviewer(t text,reviewer text,r text,e bigint,a bigint,until_at timestamptz,author text,policy text)RETURNS timestamptz LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE deadline timestamptz;grant_until timestamptz;BEGIN
 deadline:=dreamecho_content.publication_ugc_actor(t,reviewer,r,e,a,until_at,'OPERATOR');
 SELECT q.valid_until INTO grant_until FROM dreamecho_content.publication_ugc_reviewer_authorizations q WHERE(q.tenant_id,q.principal_id,q.region,q.reviewer_principal_id,q.policy_hash)=(t,author,r,reviewer,policy)AND q.revoked_at IS NULL AND q.valid_until>clock_timestamp()FOR SHARE;
 IF grant_until IS NULL OR author=reviewer THEN RAISE EXCEPTION 'Independent specifically authorized reviewer required' USING ERRCODE='42501';END IF;RETURN least(deadline,grant_until);
END $$;
CREATE FUNCTION dreamecho_content.read_publication_ugc_submission(t text,p text,r text,e bigint,a bigint,until_at timestamptz,author text,id text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE s dreamecho_content.publication_ugc_submissions%ROWTYPE;v jsonb;deadline timestamptz;issued timestamptz;policy_until timestamptz;BEGIN
 SELECT * INTO s FROM dreamecho_content.publication_ugc_submissions q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,author,r,id);IF NOT FOUND THEN RAISE EXCEPTION 'Submission absent' USING ERRCODE='P6304';END IF;
 IF author=p THEN deadline:=dreamecho_content.publication_ugc_actor(t,p,r,e,a,until_at,'AUTHOR');ELSE deadline:=dreamecho_content.publication_ugc_reviewer(t,p,r,e,a,until_at,author,s.binding_json->>'policyHash');END IF;
 v:=dreamecho_content.publication_ugc_submission_json(t,author,r,id);issued:=clock_timestamp();
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,author,r)::text,0));
 BEGIN
  PERFORM dreamecho_content.publication_ugc_require_bound(t,author,r,s.binding_json,false);
  SELECT q.valid_until INTO policy_until FROM dreamecho_content.publication_ugc_policies q WHERE(q.tenant_id,q.region,q.policy_hash)=(t,r,s.binding_json->>'policyHash')AND q.enabled;
  deadline:=least(deadline,issued+interval'30 seconds',policy_until,dreamecho_content.publication_ugc_author_until(t,author,r));
  IF s.preview_json IS NOT NULL AND deadline>clock_timestamp()THEN v:=v||jsonb_build_object('preview',s.preview_json,'bodyIssuedAt',dreamecho_content.playtest_timestamp(issued),'bodyReadableUntil',dreamecho_content.playtest_timestamp(deadline));END IF;
 EXCEPTION WHEN SQLSTATE'P6301'OR SQLSTATE'P6302'OR SQLSTATE'P6303'THEN NULL;END;
 RETURN v;
END $$;

CREATE FUNCTION dreamecho_content.write_publication_ugc(t text,p text,r text,raw jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE op text:=raw->>'operationType';target text:=raw->>'targetId';key text:=raw->>'idempotencyKey';fp text:=raw->>'requestFingerprint';q jsonb:=raw->'request';b jsonb;v jsonb;s dreamecho_content.publication_ugc_submissions%ROWTYPE;review dreamecho_content.publication_ugc_reviews%ROWTYPE;pub dreamecho_content.publication_ugc_publications%ROWTYPE;old dreamecho_content.publication_ugc_commands%ROWTYPE;receipt jsonb;pub_json jsonb;now_at timestamptz;author text;sid text;revision bigint;deadline timestamptz;epoch bigint:=(raw->>'sessionEpoch')::bigint;av bigint:=(raw->>'authorizationVersion')::bigint;subject_until timestamptz:=(raw->>'subjectExpiresAt')::timestamptz;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR op NOT IN('publication_ugc.submit','publication_ugc.review','publication_ugc.publish','publication_ugc.withdraw')OR key!~'^[A-Za-z0-9_-]{16,128}$'OR q->>'schemaVersion'IS DISTINCT FROM'1'OR raw->>'operationId'!~'^de_operation_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Closed publication command required' USING ERRCODE='23514';END IF;
 deadline:=dreamecho_content.publication_ugc_actor(t,p,r,epoch,av,subject_until,CASE WHEN op='publication_ugc.review'THEN'OPERATOR'ELSE'AUTHOR'END);
 IF fp IS DISTINCT FROM dreamecho_content.playtest_digest(jsonb_build_object('kind',op||'.v1','targetId',target,'request',q))THEN RAISE EXCEPTION 'Exact command fingerprint required' USING ERRCODE='23514';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.publication_ugc.command.v1',t,p,r,op,target,key)::text,0));
 SELECT * INTO old FROM dreamecho_content.publication_ugc_commands c WHERE(c.tenant_id,c.principal_id,c.region,c.operation_type,c.target_id,c.idempotency_key)=(t,p,r,op,target,key);
 IF FOUND THEN IF old.request_fingerprint<>fp THEN RAISE EXCEPTION 'Original key conflict' USING ERRCODE='P6305';END IF;RETURN old.receipt_json;END IF;
 author:=CASE WHEN op='publication_ugc.review'THEN q->>'authorPrincipalId'ELSE p END;
 -- Source erasure and all author writes share this original owner barrier.
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,author,r)::text,0));
 now_at:=clock_timestamp();
 IF op='publication_ugc.submit'THEN
  IF EXISTS(SELECT 1 FROM jsonb_object_keys(q)k WHERE k<>ALL(ARRAY['schemaVersion','target','expectedBindingHash','visibility','rightsDeclaration']))OR q->>'rightsDeclaration'IS DISTINCT FROM'i_have_reviewed_and_hold_publication_rights'OR q->>'visibility'NOT IN('unlisted','public')THEN RAISE EXCEPTION 'Closed explicit submission required' USING ERRCODE='23514';END IF;
  b:=raw->'binding';sid:=raw->>'submissionId';IF target IS DISTINCT FROM(q->'target'->>'kind')||':'||(q->'target'->>'targetId')||':'||(q->'target'->>'revision')OR b->'target'IS DISTINCT FROM q->'target'OR b->>'bindingHash'IS DISTINCT FROM q->>'expectedBindingHash'OR dreamecho_content.publication_ugc_target_available(t,p,r,b->'target',true)IS NOT TRUE OR b->>'projectionHash'IS DISTINCT FROM dreamecho_content.playtest_digest(raw->'preview')THEN RAISE EXCEPTION 'Actual exact current saved target required' USING ERRCODE='P6302';END IF;
  PERFORM dreamecho_content.publication_ugc_require_bound(t,p,r,b,false);
  INSERT INTO dreamecho_content.publication_ugc_submissions(tenant_id,principal_id,region,submission_id,binding_json,binding_hash,preview_json,visibility,rights_declaration,operation_id,created_at)VALUES(t,p,r,sid,b,b->>'bindingHash',raw->'preview',q->>'visibility',q->>'rightsDeclaration',raw->>'operationId',now_at);revision:=1;
 ELSE
  IF op='publication_ugc.withdraw'THEN SELECT * INTO pub FROM dreamecho_content.publication_ugc_publications c WHERE(c.tenant_id,c.principal_id,c.region,c.publication_id)=(t,p,r,q->>'publicationId')FOR SHARE;IF NOT FOUND THEN RAISE EXCEPTION 'Publication absent' USING ERRCODE='P6304';END IF;sid:=pub.submission_id;ELSE sid:=q->>'submissionId';END IF;
  SELECT * INTO s FROM dreamecho_content.publication_ugc_submissions c WHERE(c.tenant_id,c.principal_id,c.region,c.submission_id)=(t,author,r,sid)FOR SHARE;IF NOT FOUND THEN RAISE EXCEPTION 'Submission absent' USING ERRCODE='P6304';END IF;b:=s.binding_json;
  v:=dreamecho_content.publication_ugc_submission_json(t,author,r,sid);revision:=(v->>'revision')::bigint;
  IF op='publication_ugc.review'THEN
   IF EXISTS(SELECT 1 FROM jsonb_object_keys(q)k WHERE k<>ALL(ARRAY['schemaVersion','authorPrincipalId','submissionId','expectedRevision','expectedBindingHash','decision','reviewNote','expectedReportHash']))OR target IS DISTINCT FROM author||':'||sid OR q->>'decision'NOT IN('approve','reject')OR char_length(btrim(q->>'reviewNote'))NOT BETWEEN 1 AND 1024 THEN RAISE EXCEPTION 'Closed review required' USING ERRCODE='23514';END IF;
   deadline:=least(deadline,dreamecho_content.publication_ugc_reviewer(t,p,r,epoch,av,subject_until,author,b->>'policyHash'));
   IF revision<>1 OR revision IS DISTINCT FROM(q->>'expectedRevision')::bigint OR b->>'bindingHash'IS DISTINCT FROM q->>'expectedBindingHash'THEN RAISE EXCEPTION 'Exact pending submission CAS required' USING ERRCODE='P6302';END IF;
   IF q->>'decision'='approve'THEN v:=dreamecho_content.publication_ugc_require_bound(t,author,r,b,true);ELSE v:=dreamecho_content.publication_ugc_validation_internal(t,author,r,b->>'bindingHash');END IF;
   IF q->>'decision'='approve'AND(v->>'reportHash'IS DISTINCT FROM q->>'expectedReportHash')THEN RAISE EXCEPTION 'Exact actually executed report required' USING ERRCODE='P6301';END IF;
   INSERT INTO dreamecho_content.publication_ugc_reviews(tenant_id,principal_id,region,submission_id,reviewer_principal_id,reviewer_authorization_id,decision,review_note,report_id,report_hash,operation_id,created_at)VALUES(t,author,r,sid,p,(SELECT a.authorization_id FROM dreamecho_content.publication_ugc_reviewer_authorizations a WHERE(a.tenant_id,a.principal_id,a.region,a.reviewer_principal_id,a.policy_hash)=(t,author,r,p,b->>'policyHash')AND a.revoked_at IS NULL AND a.valid_until>clock_timestamp()),q->>'decision',q->>'reviewNote',CASE WHEN q->>'decision'='approve'THEN v->>'reportId'ELSE NULL END,CASE WHEN q->>'decision'='approve'THEN v->>'reportHash'ELSE NULL END,raw->>'operationId',now_at);revision:=2;
  ELSIF op='publication_ugc.publish'THEN
   IF EXISTS(SELECT 1 FROM jsonb_object_keys(q)k WHERE k<>ALL(ARRAY['schemaVersion','submissionId','expectedRevision','expectedBindingHash','expectedReportHash']))OR target IS DISTINCT FROM sid OR revision<>2 OR v->>'status'IS DISTINCT FROM'approved'OR revision IS DISTINCT FROM(q->>'expectedRevision')::bigint OR b->>'bindingHash'IS DISTINCT FROM q->>'expectedBindingHash'THEN RAISE EXCEPTION 'Exact approved submission CAS required' USING ERRCODE='P6302';END IF;
   SELECT * INTO review FROM dreamecho_content.publication_ugc_reviews c WHERE(c.tenant_id,c.principal_id,c.region,c.submission_id)=(t,p,r,sid);v:=dreamecho_content.publication_ugc_require_bound(t,p,r,b,true);
   IF v->>'reportHash'IS DISTINCT FROM review.report_hash OR v->>'reportHash'IS DISTINCT FROM q->>'expectedReportHash'OR NOT EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_reviewer_authorizations a WHERE(a.tenant_id,a.principal_id,a.region,a.reviewer_principal_id,a.policy_hash,a.authorization_id)=(t,p,r,review.reviewer_principal_id,b->>'policyHash',review.reviewer_authorization_id)AND a.revoked_at IS NULL AND a.valid_until>clock_timestamp())THEN RAISE EXCEPTION 'Current independent approval and report required' USING ERRCODE='P6301';END IF;
   pub_json:=jsonb_build_object('schemaVersion','1','publicationId',raw->>'publicationId','authorPrincipalId',p,'submissionId',sid,'binding',b,'visibility',s.visibility,'publishedAt',dreamecho_content.playtest_timestamp(now_at),'publicationUse','catalog_preview_only','grantsWorldEntry',false);pub_json:=pub_json||jsonb_build_object('publicationHash',dreamecho_content.playtest_digest(pub_json));
   IF b->'target'->>'kind'='world'THEN
    INSERT INTO dreamecho_content.versions(tenant_id,principal_id,region,package_id,version_id,content_hash,asset_manifest_hash,projection)VALUES(t,p,r,b->'target'->>'targetId',raw->>'versionId',b->'target'->>'contentHash',b->>'assetManifestHash',jsonb_build_object('schemaVersion','1','body',s.preview_json));
    INSERT INTO dreamecho_content.playtest_reports(tenant_id,principal_id,region,report_id,package_id,base_revision,content_hash,asset_manifest_hash,route_hash,result,evidence_hash)VALUES(t,p,r,v->>'reportId',b->'target'->>'targetId',(b->'target'->>'revision')::bigint,b->'target'->>'contentHash',b->>'assetManifestHash',b->>'routeHash','PASS',v->>'reportHash')ON CONFLICT(tenant_id,principal_id,region,report_id)DO NOTHING;
    IF NOT EXISTS(SELECT 1 FROM dreamecho_content.playtest_reports c WHERE(c.tenant_id,c.principal_id,c.region,c.report_id,c.package_id,c.base_revision,c.content_hash,c.asset_manifest_hash,c.route_hash,c.result,c.evidence_hash)=(t,p,r,v->>'reportId',b->'target'->>'targetId',(b->'target'->>'revision')::bigint,b->'target'->>'contentHash',b->>'assetManifestHash',b->>'routeHash','PASS',v->>'reportHash'))THEN RAISE EXCEPTION 'Original report binding conflict' USING ERRCODE='P6305';END IF;
    INSERT INTO dreamecho_content.publication_proofs(tenant_id,principal_id,region,proof_id,report_id,version_id,content_hash,policy_hash)VALUES(t,p,r,raw->>'proofId',v->>'reportId',raw->>'versionId',b->'target'->>'contentHash',b->>'policyHash');
    INSERT INTO dreamecho_content.publications(tenant_id,principal_id,region,publication_id,version_id,proof_id,published_at)VALUES(t,p,r,raw->>'publicationId',raw->>'versionId',raw->>'proofId',now_at);
   END IF;
   INSERT INTO dreamecho_content.publication_ugc_publications(tenant_id,principal_id,region,publication_id,submission_id,publication_hash,publication_json,world_version_id,operation_id,published_at)VALUES(t,p,r,raw->>'publicationId',sid,pub_json->>'publicationHash',pub_json,CASE WHEN b->'target'->>'kind'='world'THEN raw->>'versionId'ELSE NULL END,raw->>'operationId',now_at);revision:=3;
  ELSE
   IF EXISTS(SELECT 1 FROM jsonb_object_keys(q)k WHERE k<>ALL(ARRAY['schemaVersion','publicationId','expectedPublicationHash','reason']))OR target IS DISTINCT FROM pub.publication_id OR pub.publication_hash IS DISTINCT FROM q->>'expectedPublicationHash'OR char_length(btrim(q->>'reason'))NOT BETWEEN 1 AND 512 THEN RAISE EXCEPTION 'Exact owner withdrawal required' USING ERRCODE='P6302';END IF;
   IF revision<>3 THEN RAISE EXCEPTION 'Publication is already withdrawn' USING ERRCODE='P6302';END IF;
   INSERT INTO dreamecho_content.publication_ugc_withdrawals(tenant_id,principal_id,region,publication_id,reason,operation_id,created_at)VALUES(t,p,r,pub.publication_id,q->>'reason',raw->>'operationId',now_at);pub_json:=pub.publication_json;revision:=4;
  END IF;
 END IF;
 IF deadline<=clock_timestamp()THEN RAISE EXCEPTION 'Authority expired while writing' USING ERRCODE='42501';END IF;
 receipt:=jsonb_build_object('schemaVersion','1','operationId',raw->>'operationId','operationType',op,'targetId',target,'idempotencyKey',key,'requestFingerprint',fp,'submissionId',sid,'submissionRevision',revision,'publication',pub_json,'createdAt',dreamecho_content.playtest_timestamp(now_at));
 INSERT INTO dreamecho_content.publication_ugc_commands(tenant_id,principal_id,region,operation_id,operation_type,target_id,idempotency_key,request_fingerprint,receipt_json,created_at,accepted_session_epoch,accepted_authorization_version,subject_expires_at)VALUES(t,p,r,raw->>'operationId',op,target,key,fp,receipt,now_at,epoch,av,deadline);RETURN receipt;
END $$;

CREATE FUNCTION dreamecho_content.read_publication_ugc(t text,p text,r text,e bigint,a bigint,until_at timestamptz,author text,id text,h text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE pub dreamecho_content.publication_ugc_publications%ROWTYPE;s dreamecho_content.publication_ugc_submissions%ROWTYPE;review dreamecho_content.publication_ugc_reviews%ROWTYPE;v jsonb;issued timestamptz:=clock_timestamp();deadline timestamptz;policy_until timestamptz;review_until timestamptz;BEGIN
 deadline:=least(issued+interval'30 seconds',dreamecho_content.publication_ugc_actor(t,p,r,e,a,until_at,'ANY'));
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',t,author,r)::text,0));
 SELECT * INTO pub FROM dreamecho_content.publication_ugc_publications q WHERE(q.tenant_id,q.principal_id,q.region,q.publication_id,q.publication_hash)=(t,author,r,id,h)FOR SHARE;
 IF NOT FOUND OR EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_withdrawals q WHERE(q.tenant_id,q.principal_id,q.region,q.publication_id)=(t,author,r,id))THEN RAISE EXCEPTION 'Publication unavailable' USING ERRCODE='P6304';END IF;
 SELECT * INTO s FROM dreamecho_content.publication_ugc_submissions q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,author,r,pub.submission_id);
 IF s.preview_json IS NULL THEN RAISE EXCEPTION 'Original body was erased' USING ERRCODE='P6304';END IF;
 -- Unlisted is an explicit exact-link publication, not discovery or a source
 -- grant. Caller must still supply its full immutable publication hash.
 v:=dreamecho_content.publication_ugc_require_bound(t,author,r,s.binding_json,true);
 SELECT * INTO review FROM dreamecho_content.publication_ugc_reviews q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id)=(t,author,r,s.submission_id);
 SELECT q.valid_until INTO review_until FROM dreamecho_content.publication_ugc_reviewer_authorizations q WHERE(q.tenant_id,q.principal_id,q.region,q.authorization_id,q.reviewer_principal_id,q.policy_hash)=(t,author,r,review.reviewer_authorization_id,review.reviewer_principal_id,s.binding_json->>'policyHash')AND q.revoked_at IS NULL AND q.valid_until>clock_timestamp();
 IF review_until IS NULL OR v->>'reportHash'IS DISTINCT FROM review.report_hash THEN RAISE EXCEPTION 'Original approval/report no longer current' USING ERRCODE='P6301';END IF;
 SELECT q.valid_until INTO policy_until FROM dreamecho_content.publication_ugc_policies q WHERE(q.tenant_id,q.region,q.policy_hash)=(t,r,s.binding_json->>'policyHash')AND q.enabled;
 deadline:=least(deadline,(v->>'validUntil')::timestamptz,policy_until,review_until,dreamecho_content.publication_ugc_author_until(t,author,r));IF deadline<=clock_timestamp()THEN RAISE EXCEPTION 'Current read lease unavailable' USING ERRCODE='P6301';END IF;
 RETURN jsonb_build_object('schemaVersion','1','publication',pub.publication_json,'preview',s.preview_json,'issuedAt',dreamecho_content.playtest_timestamp(issued),'readableUntil',dreamecho_content.playtest_timestamp(deadline),'grantsWorldEntry',false);
END $$;

CREATE FUNCTION dreamecho_content.close_publication_ugc_command()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE role_name text:=CASE WHEN NEW.operation_type='publication_ugc.review'THEN'OPERATOR'ELSE'AUTHOR'END;author text;sid text;b jsonb;decision text;BEGIN
 PERFORM dreamecho_content.publication_ugc_actor(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.accepted_session_epoch,NEW.accepted_authorization_version,NEW.subject_expires_at,role_name);
 sid:=NEW.receipt_json->>'submissionId';author:=CASE WHEN NEW.operation_type='publication_ugc.review'THEN split_part(NEW.target_id,':',1)ELSE NEW.principal_id END;
 SELECT s.binding_json INTO b FROM dreamecho_content.publication_ugc_submissions s WHERE(s.tenant_id,s.principal_id,s.region,s.submission_id)=(NEW.tenant_id,author,NEW.region,sid);IF NOT FOUND THEN RAISE EXCEPTION 'Actual complete publication command required' USING ERRCODE='23514';END IF;
 IF NEW.operation_type='publication_ugc.review'THEN SELECT q.decision INTO decision FROM dreamecho_content.publication_ugc_reviews q WHERE(q.tenant_id,q.principal_id,q.region,q.submission_id,q.operation_id)=(NEW.tenant_id,author,NEW.region,sid,NEW.operation_id);END IF;
 IF NEW.operation_type IN('publication_ugc.submit','publication_ugc.publish')OR(NEW.operation_type='publication_ugc.review'AND decision='approve')THEN PERFORM dreamecho_content.publication_ugc_require_bound(NEW.tenant_id,author,NEW.region,b,NEW.operation_type<>'publication_ugc.submit');END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER publication_ugc_command_closed AFTER INSERT ON dreamecho_content.publication_ugc_commands DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_publication_ugc_command();
CREATE FUNCTION dreamecho_content.publication_ugc_close_validation()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.execution_login IS DISTINCT FROM session_user OR NEW.valid_until<=clock_timestamp()OR NEW.binding_json->>'dependencyHash'IS DISTINCT FROM dreamecho_content.publication_ugc_dependency_hash_internal(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.binding_json->'target')OR NOT EXISTS(SELECT 1 FROM dreamecho_content.publication_ugc_validator_authorizations a WHERE(a.tenant_id,a.region,a.authorization_id,a.execution_login,a.execution_identity,a.policy_hash)=(NEW.tenant_id,NEW.region,NEW.validator_authorization_id,NEW.execution_login,NEW.execution_identity,NEW.binding_json->>'policyHash')AND a.revoked_at IS NULL AND a.valid_until>clock_timestamp())THEN RAISE EXCEPTION 'Current separately authorized real validation required through commit' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER publication_ugc_validation_closed AFTER INSERT ON dreamecho_content.publication_ugc_validation_reports DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_close_validation();

-- Redact only the derived public preview when the existing authoritative source
-- erasure markers make that exact saved revision unavailable. No new erasure
-- command, generic source traversal or World/Memory deletion authority exists.
CREATE FUNCTION dreamecho_content.publication_ugc_preview_monotone()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'OR(to_jsonb(NEW)-ARRAY['preview_json','redacted_at'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['preview_json','redacted_at'])OR OLD.preview_json IS NULL OR NEW.preview_json IS NOT NULL OR NEW.redacted_at IS NULL OR dreamecho_content.publication_ugc_target_available(OLD.tenant_id,OLD.principal_id,OLD.region,OLD.binding_json->'target',false)IS TRUE THEN RAISE EXCEPTION 'Only existing source-erasure-driven preview redaction is allowed' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER publication_ugc_preview_identity BEFORE UPDATE OR DELETE ON dreamecho_content.publication_ugc_submissions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_preview_monotone();
CREATE FUNCTION dreamecho_content.publication_ugc_redact_from_source()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 UPDATE dreamecho_content.publication_ugc_submissions s SET preview_json=NULL,redacted_at=clock_timestamp()WHERE(s.tenant_id,s.principal_id,s.region)=(NEW.tenant_id,NEW.principal_id,NEW.region)AND s.preview_json IS NOT NULL AND dreamecho_content.publication_ugc_target_available(s.tenant_id,s.principal_id,s.region,s.binding_json->'target',false)IS NOT TRUE;RETURN NEW;
END $$;
CREATE TRIGGER publication_redact_draft_body AFTER INSERT ON dreamecho_content.draft_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_redact_from_source();
CREATE TRIGGER publication_redact_draft_revision AFTER INSERT ON dreamecho_content.draft_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_redact_from_source();
CREATE TRIGGER publication_redact_character_body AFTER INSERT ON dreamecho_content.character_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_redact_from_source();
CREATE TRIGGER publication_redact_generation_revision AFTER INSERT ON dreamecho_content.generation_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_redact_from_source();
CREATE TRIGGER publication_redact_world_archive AFTER INSERT ON dreamecho_content.world_source_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_content.publication_ugc_redact_from_source();

-- Only guarded public gates and the separately authorized validator entry are
-- callable by Core. Internal source/actor helpers are not direct read ports.
DO $ugc_functions$ DECLARE f record;BEGIN
 FOR f IN SELECT p.oid::regprocedure signature,p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_content'AND(p.proname LIKE'publication_ugc_%'OR p.proname IN('write_publication_ugc','read_publication_ugc_submission','read_publication_ugc','register_publication_ugc_validation','close_publication_ugc_command'))LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_publication_gate',f.signature);
  IF f.proname IN('publication_ugc_current_policy','publication_ugc_dependency_hash','publication_ugc_validation','write_publication_ugc','read_publication_ugc_submission','read_publication_ugc','register_publication_ugc_validation')THEN EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);END IF;
 END LOOP;
END $ugc_functions$;
GRANT EXECUTE ON FUNCTION dreamecho_operations.context_matches(text,text,text),dreamecho_content.playtest_digest(jsonb),dreamecho_content.playtest_canonical_json(jsonb),dreamecho_content.playtest_timestamp(timestamptz)TO dreamecho_publication_gate;
GRANT CREATE ON SCHEMA dreamecho_content TO dreamecho_publication_gate;
DO $ugc_owners$ DECLARE f record;BEGIN
 FOR f IN SELECT p.oid::regprocedure signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_content'AND(p.proname LIKE'publication_ugc_%'OR p.proname IN('write_publication_ugc','read_publication_ugc_submission','read_publication_ugc','register_publication_ugc_validation','close_publication_ugc_command'))LOOP EXECUTE format('ALTER FUNCTION %s OWNER TO dreamecho_publication_gate',f.signature);END LOOP;
END $ugc_owners$;
REVOKE CREATE ON SCHEMA dreamecho_content FROM dreamecho_publication_gate;
RESET ROLE;
