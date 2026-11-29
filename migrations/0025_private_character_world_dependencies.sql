-- Additive logical-revision lineage, independently reviewed; preserves existing body guards and owner RLS.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_content.draft_character_dependencies (
 tenant_id dreamecho_identity.opaque_id NOT NULL, principal_id dreamecho_identity.opaque_id NOT NULL, region text NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL, revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0), content_hash dreamecho_identity.digest NOT NULL,
 character_asset_id dreamecho_identity.opaque_id NOT NULL, character_revision dreamecho_identity.safe_counter NOT NULL CHECK(character_revision>0), character_content_hash dreamecho_identity.digest NOT NULL,
 parent_revision dreamecho_identity.safe_counter CHECK(parent_revision>0 AND parent_revision+1=revision),
 PRIMARY KEY(tenant_id,principal_id,region,package_id,revision,character_asset_id,character_revision),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,revision) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,parent_revision) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,character_asset_id,character_revision) REFERENCES dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,revision)
);
CREATE INDEX draft_character_erasure_descendants ON dreamecho_content.draft_character_dependencies(tenant_id,principal_id,region,character_content_hash,package_id,revision);
CREATE TABLE dreamecho_content.draft_revision_suppressions (
 tenant_id dreamecho_identity.opaque_id NOT NULL, principal_id dreamecho_identity.opaque_id NOT NULL, region text NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL, revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0), content_hash dreamecho_identity.digest NOT NULL,
 erasure_id dreamecho_identity.opaque_id NOT NULL UNIQUE, source_content_hash dreamecho_identity.digest NOT NULL, source_erasure_id dreamecho_identity.opaque_id NOT NULL, erased_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,package_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,revision) REFERENCES dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,source_content_hash) REFERENCES dreamecho_content.character_suppressions(tenant_id,principal_id,region,content_hash)
);
CREATE INDEX draft_revision_suppression_body ON dreamecho_content.draft_revision_suppressions(tenant_id,principal_id,region,content_hash);
CREATE TABLE dreamecho_content.draft_character_erasure_edges (
 tenant_id dreamecho_identity.opaque_id NOT NULL, principal_id dreamecho_identity.opaque_id NOT NULL, region text NOT NULL,
 source_content_hash dreamecho_identity.digest NOT NULL, source_erasure_id dreamecho_identity.opaque_id NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL, revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0), target_erasure_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,source_content_hash,package_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,source_content_hash) REFERENCES dreamecho_content.character_suppressions(tenant_id,principal_id,region,content_hash),
 FOREIGN KEY(tenant_id,principal_id,region,package_id,revision) REFERENCES dreamecho_content.draft_revision_suppressions(tenant_id,principal_id,region,package_id,revision)
);
DO $rls$ DECLARE n text; BEGIN
 FOREACH n IN ARRAY ARRAY['draft_character_dependencies','draft_revision_suppressions','draft_character_erasure_edges'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY character_lineage_owner ON dreamecho_content.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_core',n);
  EXECUTE format('CREATE TRIGGER character_lineage_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except()',n);
 END LOOP;
END $rls$;
CREATE FUNCTION dreamecho_content.guard_draft_character_dependency() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE body jsonb;
BEGIN
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF EXISTS(SELECT 1 FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision AND d.character_asset_id=NEW.character_asset_id AND d.character_revision=NEW.character_revision AND d.character_content_hash=NEW.character_content_hash) THEN RETURN NULL; END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.character_revisions r JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE r.tenant_id=NEW.tenant_id AND r.principal_id=NEW.principal_id AND r.region=NEW.region AND r.character_asset_id=NEW.character_asset_id AND r.revision=NEW.character_revision AND r.content_hash=NEW.character_content_hash AND b.body_state='ACTIVE') OR EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.content_hash=NEW.character_content_hash) THEN RAISE EXCEPTION 'Unavailable character dependency' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
 SELECT b.definition_json::jsonb INTO body FROM dreamecho_content.draft_revisions r JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE r.tenant_id=NEW.tenant_id AND r.principal_id=NEW.principal_id AND r.region=NEW.region AND r.package_id=NEW.package_id AND r.revision=NEW.revision AND r.content_hash=NEW.content_hash AND b.body_state='ACTIVE';
 IF body IS NULL THEN RAISE EXCEPTION 'Dependency target revision/hash mismatch' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
 IF NEW.parent_revision IS NULL THEN
  IF NOT EXISTS(SELECT 1 FROM jsonb_array_elements(coalesce(body->'characterReferences','[]'::jsonb)) r WHERE r @> jsonb_build_object('characterAssetId',NEW.character_asset_id,'revision',NEW.character_revision,'contentHash',NEW.character_content_hash)) THEN RAISE EXCEPTION 'Direct dependency lacks an actual reference' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
 ELSIF NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.parent_revision AND d.character_asset_id=NEW.character_asset_id AND d.character_revision=NEW.character_revision AND d.character_content_hash=NEW.character_content_hash) OR EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.package_id=NEW.package_id AND s.revision=NEW.parent_revision) THEN RAISE EXCEPTION 'Inherited dependency lacks its available predecessor' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
 IF (SELECT count(*) FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision)>=256 OR (SELECT count(*) FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.character_content_hash=NEW.character_content_hash)>=1024 THEN RAISE EXCEPTION 'Dependency hard budget exhausted' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER draft_character_dependency_guard BEFORE INSERT ON dreamecho_content.draft_character_dependencies FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_draft_character_dependency();

CREATE FUNCTION dreamecho_content.bind_draft_character_references() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE body jsonb; ref jsonb; projection jsonb; asset jsonb; seen text[]:=ARRAY[]::text[]; asset_status text; head_status text;
BEGIN
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 SELECT definition_json::jsonb INTO STRICT body FROM dreamecho_content.private_definition_bodies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND body_state='ACTIVE';
 IF NEW.revision>1 THEN
  -- Removing a visible reference cannot wash the previously adopted lineage.
  INSERT INTO dreamecho_content.draft_character_dependencies SELECT tenant_id,principal_id,region,NEW.package_id,NEW.revision,NEW.content_hash,character_asset_id,character_revision,character_content_hash,NEW.revision-1 FROM dreamecho_content.draft_character_dependencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND package_id=NEW.package_id AND revision=NEW.revision-1 ON CONFLICT DO NOTHING;
 END IF;
 IF body ? 'characterReferences' AND (jsonb_typeof(body->'characterReferences')<>'array' OR jsonb_array_length(body->'characterReferences')>64) THEN
  RAISE EXCEPTION 'Invalid character reference collection' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid';
 END IF;
 FOR ref IN SELECT value FROM jsonb_array_elements(coalesce(body->'characterReferences','[]'::jsonb)) LOOP
  IF jsonb_typeof(ref)<>'object' OR (ref - ARRAY['characterId','characterAssetId','revision','contentHash'])<>'{}'::jsonb OR NOT(ref ?& ARRAY['characterId','characterAssetId','revision','contentHash']) OR ref->>'characterId'=ANY(seen) THEN
   RAISE EXCEPTION 'Character reference must be closed and unique by slot' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid';
  END IF;
  seen:=array_append(seen,ref->>'characterId');
  SELECT c INTO projection FROM jsonb_array_elements(body->'characters') c WHERE c->>'characterId'=ref->>'characterId';
  IF projection IS NULL THEN RAISE EXCEPTION 'Character reference has no world slot' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
  SELECT b.definition_json::jsonb,r.status,hr.status INTO asset,asset_status,head_status FROM dreamecho_content.character_revisions r JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) JOIN dreamecho_content.character_heads h USING(tenant_id,principal_id,region,character_asset_id) JOIN dreamecho_content.character_revisions hr ON hr.tenant_id=h.tenant_id AND hr.principal_id=h.principal_id AND hr.region=h.region AND hr.character_asset_id=h.character_asset_id AND hr.revision=h.revision WHERE r.tenant_id=NEW.tenant_id AND r.principal_id=NEW.principal_id AND r.region=NEW.region AND r.character_asset_id=ref->>'characterAssetId' AND r.revision=(ref->>'revision')::bigint AND r.content_hash=ref->>'contentHash' AND b.body_state='ACTIVE';
  IF asset IS NULL OR asset_status<>'active' OR asset->>'displayName' IS DISTINCT FROM projection->>'displayName' OR asset->>'publicDescription' IS DISTINCT FROM projection->>'publicDescription' OR (head_status<>'active' AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision-1 AND d.character_asset_id=ref->>'characterAssetId' AND d.character_revision=(ref->>'revision')::bigint AND d.character_content_hash=ref->>'contentHash')) THEN
   RAISE EXCEPTION 'Character reference must preserve its owned immutable public projection' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid';
  END IF;
  INSERT INTO dreamecho_content.draft_character_dependencies VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.package_id,NEW.revision,NEW.content_hash,ref->>'characterAssetId',(ref->>'revision')::bigint,ref->>'contentHash',NULL) ON CONFLICT DO NOTHING;
 END LOOP;
 RETURN NEW;
END $$;
CREATE TRIGGER draft_character_references_bound AFTER INSERT ON dreamecho_content.draft_revisions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.bind_draft_character_references();


CREATE FUNCTION dreamecho_content.guard_character_revision_erasure() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.content_hash=NEW.source_content_hash AND s.erasure_id=NEW.source_erasure_id) OR NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.package_id=NEW.package_id AND d.revision=NEW.revision AND d.character_content_hash=NEW.source_content_hash) THEN RAISE EXCEPTION 'Erasure requires its exact source event and logical dependency' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
 IF TG_TABLE_NAME='draft_revision_suppressions' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions r WHERE r.tenant_id=NEW.tenant_id AND r.principal_id=NEW.principal_id AND r.region=NEW.region AND r.package_id=NEW.package_id AND r.revision=NEW.revision AND r.content_hash=NEW.content_hash) THEN RAISE EXCEPTION 'Erasure target hash mismatch' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions s WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.package_id=NEW.package_id AND s.revision=NEW.revision AND s.erasure_id=NEW.target_erasure_id) THEN RAISE EXCEPTION 'Erasure edge target mismatch' USING ERRCODE='23514',CONSTRAINT='draft_character_reference_invalid'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER draft_revision_suppression_guard BEFORE INSERT ON dreamecho_content.draft_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_character_revision_erasure();
CREATE TRIGGER draft_character_erasure_edge_guard BEFORE INSERT ON dreamecho_content.draft_character_erasure_edges FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_character_revision_erasure();
CREATE FUNCTION dreamecho_content.erase_character_draft_descendants() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 INSERT INTO dreamecho_content.draft_revision_suppressions(tenant_id,principal_id,region,package_id,revision,content_hash,erasure_id,source_content_hash,source_erasure_id,erased_at)
 SELECT DISTINCT d.tenant_id,d.principal_id,d.region,d.package_id,d.revision,d.content_hash,'de_erasure_'||substr(encode(sha256(convert_to(jsonb_build_array('dreamecho.content.character_revision_erasure.v1',NEW.erasure_id,d.tenant_id,d.principal_id,d.region,d.package_id,d.revision)::text,'UTF8')),'hex'),1,26),NEW.content_hash,NEW.erasure_id,NEW.erased_at FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.character_content_hash=NEW.content_hash ON CONFLICT(tenant_id,principal_id,region,package_id,revision) DO NOTHING;
 INSERT INTO dreamecho_content.draft_character_erasure_edges(tenant_id,principal_id,region,source_content_hash,source_erasure_id,package_id,revision,target_erasure_id)
 SELECT DISTINCT d.tenant_id,d.principal_id,d.region,NEW.content_hash,NEW.erasure_id,d.package_id,d.revision,s.erasure_id FROM dreamecho_content.draft_character_dependencies d JOIN dreamecho_content.draft_revision_suppressions s USING(tenant_id,principal_id,region,package_id,revision) WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.character_content_hash=NEW.content_hash ON CONFLICT DO NOTHING;
 -- Reuse the original global erasure guard only after every logical owner of
 -- these bytes is suppressed. Independent same-byte originals remain readable.
 INSERT INTO dreamecho_content.draft_suppressions(tenant_id,principal_id,region,content_hash,erasure_id)
 SELECT DISTINCT b.tenant_id,b.principal_id,b.region,b.content_hash,'de_erasure_'||substr(encode(sha256(convert_to(jsonb_build_array('dreamecho.content.character_body_purge.v1',NEW.erasure_id,b.tenant_id,b.principal_id,b.region,b.content_hash)::text,'UTF8')),'hex'),1,26)
 FROM dreamecho_content.private_definition_bodies b JOIN (SELECT DISTINCT d.content_hash FROM dreamecho_content.draft_character_dependencies d WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.character_content_hash=NEW.content_hash) affected ON affected.content_hash=b.content_hash WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.body_state='ACTIVE' AND EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions s WHERE s.tenant_id=b.tenant_id AND s.principal_id=b.principal_id AND s.region=b.region AND s.content_hash=b.content_hash) AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions r LEFT JOIN dreamecho_content.draft_revision_suppressions s USING(tenant_id,principal_id,region,package_id,revision) WHERE r.tenant_id=b.tenant_id AND r.principal_id=b.principal_id AND r.region=b.region AND r.content_hash=b.content_hash AND s.package_id IS NULL)
 ON CONFLICT(tenant_id,principal_id,region,content_hash) DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER character_draft_descendants_erased AFTER INSERT ON dreamecho_content.character_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.erase_character_draft_descendants();
REVOKE ALL ON FUNCTION dreamecho_content.guard_draft_character_dependency(),dreamecho_content.bind_draft_character_references(),dreamecho_content.guard_character_revision_erasure(),dreamecho_content.erase_character_draft_descendants() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;
