-- Real media storage identities, rights attestations, scoped sharing and erasure.
-- No new login, elevated role, SECURITY DEFINER function or Runtime access.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_asset.media_licenses(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 license_id dreamecho_identity.opaque_id NOT NULL,license_version dreamecho_identity.digest NOT NULL,
 evidence_hash dreamecho_identity.digest NOT NULL,evidence text NOT NULL CHECK(octet_length(evidence) BETWEEN 1 AND 32768),
 issuer text NOT NULL CHECK(length(issuer) BETWEEN 1 AND 256),purposes text[] NOT NULL CHECK(cardinality(purposes) BETWEEN 1 AND 5 AND purposes<@ARRAY['playback','derive_tts','derive_image','derive_video','voice_clone']::text[] AND 'playback'=ANY(purposes)),
 valid_until timestamptz NOT NULL,revoked_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,license_id,license_version),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 CHECK(evidence_hash='sha256:'||encode(sha256(convert_to(evidence,'UTF8')),'hex'))
);
-- Minimal rights state is separate from operator evidence. Shared readers never
-- gain SELECT on the author's attestation document or source bodies.
CREATE TABLE dreamecho_asset.media_license_states(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 license_id dreamecho_identity.opaque_id NOT NULL,license_version dreamecho_identity.digest NOT NULL,
 valid_until timestamptz NOT NULL,revoked_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,license_id,license_version),
 FOREIGN KEY(tenant_id,principal_id,region,license_id,license_version) REFERENCES dreamecho_asset.media_licenses(tenant_id,principal_id,region,license_id,license_version)
);
CREATE TABLE dreamecho_asset.media_versions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL CHECK(asset_version>0),
 object_version_id text NOT NULL CHECK(object_version_id ~ '^media_[0-9a-f]{64}$'),content_hash dreamecho_identity.digest NOT NULL,
 license_id dreamecho_identity.opaque_id NOT NULL,license_version dreamecho_identity.digest NOT NULL,
 media_type text NOT NULL CHECK(media_type IN('IMAGE','AUDIO','VIDEO')),content_type text NOT NULL CHECK(content_type IN('image/png','image/jpeg','image/gif','image/webp','audio/mpeg','audio/wav','audio/ogg','audio/flac','audio/mp4','video/mp4','video/webm','video/ogg')),
 byte_count bigint NOT NULL CHECK(byte_count BETWEEN 1 AND 67108864),chunk_hashes text[] NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision>0),manifest_id dreamecho_identity.opaque_id NOT NULL,
 reference_json jsonb NOT NULL CHECK(jsonb_typeof(reference_json)='object'),source_valid_until timestamptz NOT NULL,
 lifecycle text NOT NULL CHECK(lifecycle IN('ACTIVE','BLOCKED','ERASED')),governance_epoch dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,asset_id,asset_version),UNIQUE(object_version_id),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id) REFERENCES dreamecho_asset.assets(tenant_id,principal_id,region,asset_id),
 FOREIGN KEY(tenant_id,principal_id,region,license_id,license_version) REFERENCES dreamecho_asset.media_license_states(tenant_id,principal_id,region,license_id,license_version),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,manifest_id) REFERENCES dreamecho_memory.manifests(tenant_id,principal_id,region,instance_id,branch_id,manifest_id),
 CHECK(cardinality(chunk_hashes)=((byte_count+262143)/262144)::int AND array_to_string(chunk_hashes,',') ~ '^sha256:[0-9a-f]{64}(,sha256:[0-9a-f]{64})*$'),
 CHECK(reference_json->>'assetId'=asset_id AND (reference_json->>'assetVersion')::bigint=asset_version AND reference_json->>'objectVersionId'=object_version_id AND reference_json->>'contentHash'=content_hash AND reference_json->>'licenseVersion'=license_version)
);
CREATE TABLE dreamecho_asset.media_source_dependencies(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,asset_id,asset_version,source_id),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version) REFERENCES dreamecho_asset.media_versions(tenant_id,principal_id,region,asset_id,asset_version),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision)
);
CREATE INDEX media_source_dependency_lookup ON dreamecho_asset.media_source_dependencies(tenant_id,principal_id,region,instance_id,branch_id,source_id);
CREATE TABLE dreamecho_asset.media_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 command_id dreamecho_identity.opaque_id NOT NULL,command_kind text NOT NULL CHECK(command_kind IN('import','revoke','erase')),
 asset_id dreamecho_identity.opaque_id NOT NULL,request_fingerprint dreamecho_identity.digest NOT NULL,receipt_json jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,command_id),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id) REFERENCES dreamecho_asset.assets(tenant_id,principal_id,region,asset_id)
);
CREATE TABLE dreamecho_asset.media_erasures(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,
 object_version_id text NOT NULL,physical_state text NOT NULL CHECK(physical_state IN('PENDING','ERASED')),acknowledged_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,asset_id,asset_version),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version) REFERENCES dreamecho_asset.media_versions(tenant_id,principal_id,region,asset_id,asset_version),
 CHECK((physical_state='ERASED')=(acknowledged_at IS NOT NULL))
);
CREATE TABLE dreamecho_asset.media_playtest_shares(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 grant_id dreamecho_identity.opaque_id NOT NULL,viewer_principal_id dreamecho_identity.opaque_id NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,
 expires_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,grant_id,asset_id,asset_version),
 FOREIGN KEY(tenant_id,principal_id,region,grant_id) REFERENCES dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version) REFERENCES dreamecho_asset.media_versions(tenant_id,principal_id,region,asset_id,asset_version),
 FOREIGN KEY(tenant_id,viewer_principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region)
);
CREATE TABLE dreamecho_asset.media_cue_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 binding_id dreamecho_identity.opaque_id NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,scene_id dreamecho_identity.opaque_id NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,
 binding_json jsonb NOT NULL CHECK(jsonb_typeof(binding_json)='object' AND octet_length(binding_json::text)<=4096),
 PRIMARY KEY(tenant_id,principal_id,region,binding_id),
 FOREIGN KEY(tenant_id,principal_id,region,grant_id,asset_id,asset_version) REFERENCES dreamecho_asset.media_playtest_shares(tenant_id,principal_id,region,grant_id,asset_id,asset_version),
 CHECK(binding_json->>'bindingId'=binding_id AND binding_json->>'grantId'=grant_id AND binding_json->>'sceneId'=scene_id AND binding_json->>'assetId'=asset_id AND(binding_json->>'assetVersion')::bigint=asset_version)
);

DO $rls$ DECLARE n text; BEGIN
 FOREACH n IN ARRAY ARRAY['media_licenses','media_license_states','media_versions','media_source_dependencies','media_commands','media_erasures','media_playtest_shares','media_cue_bindings'] LOOP
 EXECUTE format('ALTER TABLE dreamecho_asset.%I ENABLE ROW LEVEL SECURITY',n);
 EXECUTE format('ALTER TABLE dreamecho_asset.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY media_owner ON dreamecho_asset.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 EXECUTE format('REVOKE ALL ON dreamecho_asset.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
 EXECUTE format('GRANT SELECT,INSERT,UPDATE ON dreamecho_asset.%I TO dreamecho_core',n);
 END LOOP;
END $rls$;

CREATE FUNCTION dreamecho_asset.media_share_current(t text,p text,r text,g text,v text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,v,r),false)
 AND dreamecho_content.private_playtest_active(t,p,r,g,v)
 AND EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings e WHERE e.tenant_id=t AND e.principal_id=v AND e.region=r
 AND e.instance_id=nullif(current_setting('dreamecho.instance_id',true),'') AND e.branch_id=nullif(current_setting('dreamecho.branch_id',true),'')
 AND e.entry_kind='private_playtest' AND e.grant_author_principal_id=p AND e.grant_id=g)
$$;
CREATE POLICY media_share_viewer ON dreamecho_asset.media_playtest_shares FOR SELECT TO dreamecho_core USING(expires_at>clock_timestamp() AND dreamecho_asset.media_share_current(tenant_id,principal_id,region,grant_id,viewer_principal_id));
CREATE POLICY media_share_viewer_lock ON dreamecho_asset.media_playtest_shares FOR UPDATE TO dreamecho_core USING(expires_at>clock_timestamp() AND dreamecho_asset.media_share_current(tenant_id,principal_id,region,grant_id,viewer_principal_id)) WITH CHECK(false);
CREATE FUNCTION dreamecho_asset.media_shared_version(t text,p text,r text,a text,v bigint)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_asset.media_playtest_shares x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.asset_id=a AND (v=0 OR x.asset_version=v)
 AND x.expires_at>clock_timestamp() AND dreamecho_asset.media_share_current(t,p,r,x.grant_id,x.viewer_principal_id))
$$;
CREATE POLICY media_version_viewer ON dreamecho_asset.media_versions FOR SELECT TO dreamecho_core USING(dreamecho_asset.media_shared_version(tenant_id,principal_id,region,asset_id,asset_version));
CREATE POLICY media_cue_viewer ON dreamecho_asset.media_cue_bindings FOR SELECT TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_asset.media_playtest_shares x WHERE x.tenant_id=media_cue_bindings.tenant_id AND x.principal_id=media_cue_bindings.principal_id AND x.region=media_cue_bindings.region AND x.grant_id=media_cue_bindings.grant_id AND x.asset_id=media_cue_bindings.asset_id AND x.asset_version=media_cue_bindings.asset_version AND x.expires_at>clock_timestamp() AND dreamecho_asset.media_share_current(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id)));
CREATE POLICY media_cue_viewer_lock ON dreamecho_asset.media_cue_bindings FOR UPDATE TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_asset.media_playtest_shares x WHERE x.tenant_id=media_cue_bindings.tenant_id AND x.principal_id=media_cue_bindings.principal_id AND x.region=media_cue_bindings.region AND x.grant_id=media_cue_bindings.grant_id AND x.asset_id=media_cue_bindings.asset_id AND x.asset_version=media_cue_bindings.asset_version AND x.expires_at>clock_timestamp() AND dreamecho_asset.media_share_current(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id))) WITH CHECK(false);
CREATE POLICY media_version_viewer_lock ON dreamecho_asset.media_versions FOR UPDATE TO dreamecho_core USING(dreamecho_asset.media_shared_version(tenant_id,principal_id,region,asset_id,asset_version)) WITH CHECK(false);
CREATE POLICY media_asset_viewer ON dreamecho_asset.assets FOR SELECT TO dreamecho_core USING(dreamecho_asset.media_shared_version(tenant_id,principal_id,region,asset_id,0));
CREATE POLICY media_asset_viewer_lock ON dreamecho_asset.assets FOR UPDATE TO dreamecho_core USING(dreamecho_asset.media_shared_version(tenant_id,principal_id,region,asset_id,0)) WITH CHECK(false);
CREATE POLICY media_license_state_viewer ON dreamecho_asset.media_license_states FOR SELECT TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_asset.media_versions v WHERE v.tenant_id=media_license_states.tenant_id AND v.principal_id=media_license_states.principal_id AND v.region=media_license_states.region AND v.license_id=media_license_states.license_id AND v.license_version=media_license_states.license_version AND dreamecho_asset.media_shared_version(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version)));
CREATE POLICY media_license_state_viewer_lock ON dreamecho_asset.media_license_states FOR UPDATE TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_asset.media_versions v WHERE v.tenant_id=media_license_states.tenant_id AND v.principal_id=media_license_states.principal_id AND v.region=media_license_states.region AND v.license_id=media_license_states.license_id AND v.license_version=media_license_states.license_version AND dreamecho_asset.media_shared_version(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version))) WITH CHECK(false);

CREATE FUNCTION dreamecho_asset.sync_media_license()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
 BEGIN
 IF TG_OP='UPDATE' AND OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at THEN RAISE EXCEPTION 'Media license revocation is permanent' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_asset.media_license_states(tenant_id,principal_id,region,license_id,license_version,valid_until,revoked_at)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.license_id,NEW.license_version,NEW.valid_until,NEW.revoked_at)
 ON CONFLICT(tenant_id,principal_id,region,license_id,license_version)DO UPDATE SET revoked_at=excluded.revoked_at;
 IF NEW.revoked_at IS NOT NULL THEN UPDATE dreamecho_asset.media_versions SET lifecycle='BLOCKED',governance_epoch=governance_epoch+1 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND license_id=NEW.license_id AND license_version=NEW.license_version AND lifecycle='ACTIVE';END IF;
 RETURN NEW;
 END $$;
CREATE TRIGGER media_license_identity BEFORE UPDATE OR DELETE ON dreamecho_asset.media_licenses FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('revoked_at');
CREATE TRIGGER media_license_sync AFTER INSERT OR UPDATE ON dreamecho_asset.media_licenses FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.sync_media_license();
CREATE FUNCTION dreamecho_asset.guard_media_license_state()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
 BEGIN
 IF pg_trigger_depth()<2 THEN RAISE EXCEPTION 'Media rights state is maintained only from its exact operator evidence' USING ERRCODE='23514';END IF;
 RETURN NEW;
 END $$;
CREATE TRIGGER media_license_state_internal BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_asset.media_license_states FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_media_license_state();
CREATE TRIGGER media_license_state_identity BEFORE UPDATE OR DELETE ON dreamecho_asset.media_license_states FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('revoked_at');
CREATE FUNCTION dreamecho_asset.guard_media_state()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
 BEGIN
 IF (OLD.lifecycle='BLOCKED' AND NEW.lifecycle='ACTIVE')OR(OLD.lifecycle='ERASED' AND NEW.lifecycle<>'ERASED')OR NEW.governance_epoch<OLD.governance_epoch THEN RAISE EXCEPTION 'Revoked media cannot be reactivated' USING ERRCODE='23514';END IF;
 RETURN NEW;
 END $$;
CREATE TRIGGER media_version_identity BEFORE UPDATE OR DELETE ON dreamecho_asset.media_versions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('lifecycle','governance_epoch');
CREATE TRIGGER media_version_monotonic BEFORE UPDATE ON dreamecho_asset.media_versions FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_media_state();
CREATE TRIGGER media_asset_identity BEFORE UPDATE OR DELETE ON dreamecho_asset.assets FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('lifecycle','governance_epoch');
CREATE TRIGGER media_asset_monotonic BEFORE UPDATE ON dreamecho_asset.assets FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_media_state();
CREATE TRIGGER media_dependency_immutable BEFORE UPDATE OR DELETE ON dreamecho_asset.media_source_dependencies FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER media_command_immutable BEFORE UPDATE OR DELETE ON dreamecho_asset.media_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER media_share_immutable BEFORE UPDATE OR DELETE ON dreamecho_asset.media_playtest_shares FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER media_cue_immutable BEFORE UPDATE OR DELETE ON dreamecho_asset.media_cue_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER media_erasure_identity BEFORE UPDATE OR DELETE ON dreamecho_asset.media_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('physical_state','acknowledged_at');

-- The exact original ancestor closure is captured at import. A later source,
-- permission, suppression, learning-control or lineage change blocks delivery;
-- granting access again never silently revives an old media certificate.
CREATE FUNCTION dreamecho_asset.invalidate_media_source()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
 DECLARE sid text;all_scope boolean:=false;erase_media boolean:=false;
 BEGIN
 IF TG_TABLE_NAME='source_changes' THEN
  IF NEW.change_kind NOT IN('BLOCKED','ERASED','PERMISSION','CORRECTION','PROFILE')THEN RETURN NEW;END IF;sid:=NEW.source_id::text;all_scope:=NEW.change_kind='PROFILE';erase_media:=NEW.change_kind='ERASED';
 ELSIF TG_TABLE_NAME='dependencies' THEN sid:=NEW.child_source_id::text;
 ELSIF TG_TABLE_NAME='profile_suppressions' OR TG_TABLE_NAME='governance_controls' THEN all_scope:=true;
 ELSE sid:=NEW.source_id::text;END IF;
 UPDATE dreamecho_asset.media_versions v SET lifecycle=CASE WHEN erase_media THEN 'ERASED' ELSE 'BLOCKED' END,governance_epoch=governance_epoch+1 WHERE v.tenant_id=NEW.tenant_id AND v.principal_id=NEW.principal_id AND v.region=NEW.region AND (v.lifecycle='ACTIVE' OR(erase_media AND v.lifecycle='BLOCKED'))
 AND EXISTS(SELECT 1 FROM dreamecho_asset.media_source_dependencies d WHERE d.tenant_id=v.tenant_id AND d.principal_id=v.principal_id AND d.region=v.region AND d.asset_id=v.asset_id AND d.asset_version=v.asset_version AND d.instance_id=NEW.instance_id AND d.branch_id=NEW.branch_id AND(all_scope OR d.source_id=sid));
 IF erase_media THEN
 INSERT INTO dreamecho_asset.media_erasures(tenant_id,principal_id,region,asset_id,asset_version,object_version_id,physical_state)
 SELECT v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version,v.object_version_id,'PENDING' FROM dreamecho_asset.media_versions v
 WHERE v.tenant_id=NEW.tenant_id AND v.principal_id=NEW.principal_id AND v.region=NEW.region AND v.lifecycle='ERASED'
 AND EXISTS(SELECT 1 FROM dreamecho_asset.media_source_dependencies d WHERE d.tenant_id=v.tenant_id AND d.principal_id=v.principal_id AND d.region=v.region AND d.asset_id=v.asset_id AND d.asset_version=v.asset_version AND d.instance_id=NEW.instance_id AND d.branch_id=NEW.branch_id AND d.source_id=sid) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NEW;
 END $$;
CREATE TRIGGER media_source_change AFTER INSERT ON dreamecho_memory.source_changes FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.invalidate_media_source();
CREATE TRIGGER media_lineage_change AFTER INSERT ON dreamecho_memory.dependencies FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.invalidate_media_source();
CREATE TRIGGER media_suppression_change AFTER INSERT OR UPDATE ON dreamecho_memory.profile_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.invalidate_media_source();
CREATE TRIGGER media_governance_change AFTER UPDATE ON dreamecho_memory.governance_controls FOR EACH ROW WHEN(OLD.read_ready IS DISTINCT FROM NEW.read_ready OR OLD.suppression_epoch IS DISTINCT FROM NEW.suppression_epoch) EXECUTE FUNCTION dreamecho_asset.invalidate_media_source();

REVOKE ALL ON FUNCTION dreamecho_asset.media_share_current(text,text,text,text,text),dreamecho_asset.media_shared_version(text,text,text,text,bigint),dreamecho_asset.sync_media_license(),dreamecho_asset.guard_media_license_state(),dreamecho_asset.guard_media_state(),dreamecho_asset.invalidate_media_source()FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.media_share_current(text,text,text,text,text),dreamecho_asset.media_shared_version(text,text,text,text,bigint),dreamecho_asset.sync_media_license(),dreamecho_asset.guard_media_license_state(),dreamecho_asset.guard_media_state(),dreamecho_asset.invalidate_media_source()TO dreamecho_core;
RESET ROLE;
