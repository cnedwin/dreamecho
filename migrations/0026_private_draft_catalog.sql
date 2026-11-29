-- A projection ordinal freezes package membership without assuming a monotonic
-- wall clock. Existing rows receive a deterministic migration order, not a
-- fabricated historical event or account-governance sequence.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_content.private_draft_catalogs (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 sequence dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 PRIMARY KEY(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region)
);
CREATE TABLE dreamecho_content.private_draft_catalog_entries (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 package_id dreamecho_identity.opaque_id NOT NULL,
 creation_ordinal dreamecho_identity.safe_counter NOT NULL CHECK(creation_ordinal>0),
 PRIMARY KEY(tenant_id,principal_id,region,package_id),
 UNIQUE(tenant_id,principal_id,region,creation_ordinal),
 FOREIGN KEY(tenant_id,principal_id,region,package_id) REFERENCES dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_content.private_draft_catalogs(tenant_id,principal_id,region)
);
CREATE INDEX private_draft_catalog_keyset ON dreamecho_content.private_draft_catalog_entries(tenant_id,principal_id,region,creation_ordinal,package_id);
-- Prevent an old concurrent writer from landing between the two backfill
-- statements; no owner advisory lock is acquired during metadata backfill.
LOCK TABLE dreamecho_content.private_draft_snapshots IN SHARE MODE;
CREATE POLICY draft_catalog_migration ON dreamecho_content.private_draft_snapshots FOR SELECT TO dreamecho_migration_owner USING(true);
INSERT INTO dreamecho_content.private_draft_catalogs(tenant_id,principal_id,region,sequence)
 SELECT tenant_id,principal_id,region,count(*) FROM dreamecho_content.private_draft_snapshots GROUP BY tenant_id,principal_id,region;
INSERT INTO dreamecho_content.private_draft_catalog_entries(tenant_id,principal_id,region,package_id,creation_ordinal)
 SELECT tenant_id,principal_id,region,package_id,row_number() OVER(PARTITION BY tenant_id,principal_id,region ORDER BY created_at,package_id) FROM dreamecho_content.private_draft_snapshots;
DROP POLICY draft_catalog_migration ON dreamecho_content.private_draft_snapshots;

CREATE FUNCTION dreamecho_content.guard_private_draft_catalog() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Private draft catalog identity is retained' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.sequence<>0 THEN RAISE EXCEPTION 'New private draft catalog starts at zero' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-'sequence') IS DISTINCT FROM (to_jsonb(OLD)-'sequence') OR NEW.sequence<>OLD.sequence+1 THEN RAISE EXCEPTION 'Private draft catalog advances by one creation' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER private_draft_catalog_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.private_draft_catalogs FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_private_draft_catalog();
CREATE FUNCTION dreamecho_content.guard_private_draft_catalog_entry() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Private draft creation ordinal is immutable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.private_draft_catalogs c WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.sequence=NEW.creation_ordinal) THEN RAISE EXCEPTION 'Private draft ordinal requires its exact current catalog sequence' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER private_draft_catalog_entry_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.private_draft_catalog_entries FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_private_draft_catalog_entry();
CREATE FUNCTION dreamecho_content.register_private_draft_catalog_entry() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE n bigint;
BEGIN
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 INSERT INTO dreamecho_content.private_draft_catalogs(tenant_id,principal_id,region) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region) ON CONFLICT DO NOTHING;
 UPDATE dreamecho_content.private_draft_catalogs SET sequence=sequence+1 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND sequence<9007199254740991 RETURNING sequence INTO n;
 IF NOT FOUND THEN RAISE EXCEPTION 'Private draft catalog counter exhausted' USING ERRCODE='23514',CONSTRAINT='private_draft_catalog_exhausted'; END IF;
 INSERT INTO dreamecho_content.private_draft_catalog_entries(tenant_id,principal_id,region,package_id,creation_ordinal) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.package_id,n);
 RETURN NEW;
END $$;
CREATE TRIGGER private_snapshot_catalog AFTER INSERT ON dreamecho_content.private_draft_snapshots FOR EACH ROW EXECUTE FUNCTION dreamecho_content.register_private_draft_catalog_entry();
CREATE FUNCTION dreamecho_content.close_private_draft_catalog() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.sequence>0 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.private_draft_catalog_entries e WHERE e.tenant_id=NEW.tenant_id AND e.principal_id=NEW.principal_id AND e.region=NEW.region AND e.creation_ordinal=NEW.sequence)) OR NOT EXISTS(SELECT 1 FROM dreamecho_content.private_draft_catalogs c WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.sequence=(SELECT coalesce(max(e.creation_ordinal),0) FROM dreamecho_content.private_draft_catalog_entries e WHERE e.tenant_id=NEW.tenant_id AND e.principal_id=NEW.principal_id AND e.region=NEW.region)) THEN RAISE EXCEPTION 'Private catalog counter requires an exact committed creation entry' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER private_draft_catalog_closed AFTER INSERT OR UPDATE ON dreamecho_content.private_draft_catalogs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_private_draft_catalog();
CREATE FUNCTION dreamecho_content.close_private_snapshot_catalog() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_content.private_draft_catalog_entries e WHERE e.tenant_id=NEW.tenant_id AND e.principal_id=NEW.principal_id AND e.region=NEW.region AND e.package_id=NEW.package_id) THEN RAISE EXCEPTION 'Private snapshot requires its immutable catalog identity' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER private_snapshot_catalog_closed AFTER INSERT ON dreamecho_content.private_draft_snapshots DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_private_snapshot_catalog();
DO $catalog_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['private_draft_catalogs','private_draft_catalog_entries'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY private_catalog_owner ON dreamecho_content.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_content.%I TO dreamecho_core',n);
 END LOOP;
END $catalog_rls$;
GRANT UPDATE(sequence) ON dreamecho_content.private_draft_catalogs TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_content.guard_private_draft_catalog(),dreamecho_content.guard_private_draft_catalog_entry(),dreamecho_content.register_private_draft_catalog_entry(),dreamecho_content.close_private_draft_catalog(),dreamecho_content.close_private_snapshot_catalog() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;
