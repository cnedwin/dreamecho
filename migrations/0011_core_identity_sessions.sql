-- Current session state is checked in each protected Core unit of work.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_identity.session_controls (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 session_epoch dreamecho_identity.safe_counter NOT NULL,
 authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(authorization_version>0),
 active boolean NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region)
);
ALTER TABLE dreamecho_identity.session_controls ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_identity.session_controls FORCE ROW LEVEL SECURITY;
CREATE POLICY current_owner ON dreamecho_identity.session_controls TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE FUNCTION dreamecho_identity.session_control_monotonic() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Session controls cannot be removed' USING ERRCODE='23514'; END IF;
 IF (NEW.tenant_id,NEW.principal_id,NEW.region) IS DISTINCT FROM (OLD.tenant_id,OLD.principal_id,OLD.region)
 OR NEW.session_epoch<OLD.session_epoch OR NEW.authorization_version<OLD.authorization_version
 OR (NOT OLD.active AND NEW.active AND NEW.session_epoch<=OLD.session_epoch) THEN
  RAISE EXCEPTION 'Session authority must advance monotonically' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER session_monotonic BEFORE UPDATE OR DELETE ON dreamecho_identity.session_controls
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.session_control_monotonic();
REVOKE ALL ON dreamecho_identity.session_controls FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT,UPDATE ON dreamecho_identity.session_controls TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_identity.session_control_monotonic() FROM PUBLIC,dreamecho_runtime;
RESET ROLE;
