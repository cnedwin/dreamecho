-- Fixed development-pair metadata and real identity/authority continuity.
-- Invoker-only statement barriers precede row locks; no prior account RLS/ACL changes.
-- Body reviewed and exercised in independent owned PostgreSQL candidate tests.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_identity.playtest_pair_assignments (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 author_principal_id dreamecho_identity.opaque_id NOT NULL,
 viewer_principal_id dreamecho_identity.opaque_id NOT NULL,
 author_membership_id dreamecho_identity.opaque_id NOT NULL,
 viewer_membership_id dreamecho_identity.opaque_id NOT NULL,
 core_login name NOT NULL,
 bootstrap_login name NOT NULL DEFAULT session_user,
 configuration_hash dreamecho_identity.digest NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(author_principal_id<>viewer_principal_id),
 PRIMARY KEY(tenant_id,region,author_principal_id,viewer_principal_id),
 UNIQUE(tenant_id,region,author_principal_id),
 UNIQUE(tenant_id,region,viewer_principal_id),
 FOREIGN KEY(tenant_id,author_principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,viewer_principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region)
);
ALTER TABLE dreamecho_identity.playtest_pair_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_identity.playtest_pair_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY playtest_pair_bootstrap_insert ON dreamecho_identity.playtest_pair_assignments
 FOR INSERT TO dreamecho_migration_owner WITH CHECK(true);
CREATE POLICY playtest_pair_bootstrap_verify ON dreamecho_identity.playtest_pair_assignments
 FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY playtest_pair_participant_read ON dreamecho_identity.playtest_pair_assignments
 FOR SELECT TO dreamecho_core USING(
 (dreamecho_operations.context_matches(tenant_id,author_principal_id,region)
 OR dreamecho_operations.context_matches(tenant_id,viewer_principal_id,region)));
CREATE TRIGGER playtest_pair_assignment_immutable BEFORE UPDATE OR DELETE ON dreamecho_identity.playtest_pair_assignments
 FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
REVOKE ALL ON dreamecho_identity.playtest_pair_assignments FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
GRANT SELECT ON dreamecho_identity.playtest_pair_assignments TO dreamecho_core;
-- Only the already-authorized disposable fixture controller uses migration role
-- to insert this one fixed configuration row, after both true scopes verify.
-- Runtime servers never acquire that initialization identity.

CREATE TABLE dreamecho_identity.playtest_participant_witnesses (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 author_principal_id dreamecho_identity.opaque_id NOT NULL,
 viewer_principal_id dreamecho_identity.opaque_id NOT NULL,
 participant_role text NOT NULL CHECK(participant_role IN ('AUTHOR','PLAYER')),
 control_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 1 CHECK(control_revision>0),
 session_present boolean NOT NULL DEFAULT false,
 session_active boolean NOT NULL DEFAULT false,
 session_epoch dreamecho_identity.safe_counter,
 authorization_version dreamecho_identity.safe_counter,
 membership_present boolean NOT NULL DEFAULT false,
 membership_id dreamecho_identity.opaque_id,
 membership_authorization_version dreamecho_identity.safe_counter,
 membership_valid_until timestamptz,
 authority_present boolean NOT NULL DEFAULT false,
 authority_generation dreamecho_identity.safe_counter,
 authority_ready boolean NOT NULL DEFAULT false,
 continuity_class text,
 proof_hash dreamecho_identity.digest,
 history_scope_hash dreamecho_identity.digest,
 dispatch_budget_scope_hash dreamecho_identity.digest,
 proof_expires_at timestamptz,
 cluster_identity text,
 database_identity text,
 writer_identity text,
 old_writer_fenced boolean NOT NULL DEFAULT false,
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK((participant_role='AUTHOR' AND principal_id=author_principal_id) OR
       (participant_role='PLAYER' AND principal_id=viewer_principal_id)),
 CHECK(session_present=(session_epoch IS NOT NULL AND authorization_version IS NOT NULL)),
 CHECK(membership_present=(membership_id IS NOT NULL AND membership_authorization_version IS NOT NULL AND membership_valid_until IS NOT NULL)),
 CHECK(authority_present=(authority_generation IS NOT NULL)),
 PRIMARY KEY(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,region,author_principal_id,viewer_principal_id)
 REFERENCES dreamecho_identity.playtest_pair_assignments(tenant_id,region,author_principal_id,viewer_principal_id)
);
ALTER TABLE dreamecho_identity.playtest_participant_witnesses ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_identity.playtest_participant_witnesses FORCE ROW LEVEL SECURITY;
CREATE POLICY playtest_witness_read ON dreamecho_identity.playtest_participant_witnesses
 FOR SELECT TO dreamecho_core USING(
 dreamecho_operations.context_matches(tenant_id,principal_id,region) OR
 EXISTS(SELECT 1 FROM dreamecho_identity.playtest_pair_assignments p
 WHERE p.tenant_id=playtest_participant_witnesses.tenant_id AND p.region=playtest_participant_witnesses.region
 AND p.author_principal_id=playtest_participant_witnesses.author_principal_id
 AND p.viewer_principal_id=playtest_participant_witnesses.viewer_principal_id
 AND p.core_login=session_user));
CREATE POLICY playtest_witness_initialization ON dreamecho_identity.playtest_participant_witnesses
 FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
-- PostgreSQL SELECT FOR SHARE also applies UPDATE USING. Permit participants to
-- lock metadata, while WITH CHECK and the trigger reject a foreign actual write.
CREATE POLICY playtest_witness_sync ON dreamecho_identity.playtest_participant_witnesses
 FOR UPDATE TO dreamecho_core USING(
 dreamecho_operations.context_matches(tenant_id,principal_id,region) OR
 EXISTS(SELECT 1 FROM dreamecho_identity.playtest_pair_assignments p
 WHERE p.tenant_id=playtest_participant_witnesses.tenant_id AND p.region=playtest_participant_witnesses.region
 AND p.author_principal_id=playtest_participant_witnesses.author_principal_id
 AND p.viewer_principal_id=playtest_participant_witnesses.viewer_principal_id
 AND p.core_login=session_user))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
REVOKE ALL ON dreamecho_identity.playtest_participant_witnesses FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
GRANT SELECT,INSERT ON dreamecho_identity.playtest_participant_witnesses TO dreamecho_core;
GRANT UPDATE(control_revision) ON dreamecho_identity.playtest_participant_witnesses TO dreamecho_core;

CREATE FUNCTION dreamecho_identity.lock_playtest_witness_scope(t text,p text,r text)
 RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE a dreamecho_identity.playtest_pair_assignments%ROWTYPE;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r),false) THEN
  RAISE EXCEPTION 'Real current scope required for witness initialization' USING ERRCODE='42501';
 END IF;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended('dreamecho.identity.playtest_registry.v1',0));
 SELECT * INTO a FROM dreamecho_identity.playtest_pair_assignments
 WHERE tenant_id=t AND region=r AND (author_principal_id=p OR viewer_principal_id=p);
 IF FOUND THEN
  PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.identity.playtest_pair.v1',a.tenant_id,a.region,a.author_principal_id,a.viewer_principal_id)::text,0));
 END IF;
END;
$$;

CREATE FUNCTION dreamecho_identity.lock_playtest_read_scope(t text,p text,r text)
 RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE a dreamecho_identity.playtest_pair_assignments%ROWTYPE;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r),false) THEN
  RAISE EXCEPTION 'Real current scope required before identity row locks' USING ERRCODE='42501';
 END IF;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended('dreamecho.identity.playtest_registry.v1',0));
 SELECT * INTO a FROM dreamecho_identity.playtest_pair_assignments
 WHERE tenant_id=t AND region=r AND (author_principal_id=p OR viewer_principal_id=p);
 IF FOUND THEN
  PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.identity.playtest_pair.v1',a.tenant_id,a.region,a.author_principal_id,a.viewer_principal_id)::text,0));
 END IF;
END $$;

CREATE FUNCTION dreamecho_identity.guard_playtest_assignment_insert() RETURNS trigger
 LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE n integer;
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.identity.playtest_registry.v1',0));
 IF NEW.bootstrap_login<>session_user OR EXISTS(SELECT 1 FROM dreamecho_identity.playtest_pair_assignments WHERE bootstrap_login<>session_user) THEN
  RAISE EXCEPTION 'A disposable fixture registry has one real bootstrap identity' USING ERRCODE='42501';
 END IF;
 SELECT count(*) INTO n FROM (SELECT 1 FROM dreamecho_identity.playtest_pair_assignments LIMIT 33) b;
 IF n>=32 OR EXISTS(SELECT 1 FROM dreamecho_identity.playtest_pair_assignments WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND
  (author_principal_id IN(NEW.author_principal_id,NEW.viewer_principal_id) OR viewer_principal_id IN(NEW.author_principal_id,NEW.viewer_principal_id))) THEN
  RAISE EXCEPTION 'Fixture pair registry is bounded and participant-disjoint' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER playtest_pair_insert_guard BEFORE INSERT ON dreamecho_identity.playtest_pair_assignments
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.guard_playtest_assignment_insert();

CREATE FUNCTION dreamecho_identity.guard_playtest_witness() RETURNS trigger
 LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE pairing dreamecho_identity.playtest_pair_assignments%ROWTYPE;
 control_row dreamecho_identity.session_controls%ROWTYPE;
 member_row dreamecho_identity.memberships%ROWTYPE;
 authority_row dreamecho_operations.authority_continuity%ROWTYPE;
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Playtest witness metadata cannot be deleted' USING ERRCODE='23514'; END IF;
 IF TG_OP='UPDATE' AND (pg_trigger_depth()<2 OR
   (NEW.tenant_id,NEW.principal_id,NEW.region,NEW.author_principal_id,NEW.viewer_principal_id,NEW.participant_role)
   IS DISTINCT FROM (OLD.tenant_id,OLD.principal_id,OLD.region,OLD.author_principal_id,OLD.viewer_principal_id,OLD.participant_role)) THEN
  RAISE EXCEPTION 'Playtest witness accepts only real parent-trigger refresh' USING ERRCODE='23514';
 END IF;
 SELECT * INTO STRICT pairing FROM dreamecho_identity.playtest_pair_assignments
 WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND author_principal_id=NEW.author_principal_id AND viewer_principal_id=NEW.viewer_principal_id;
 IF TG_OP='INSERT' AND pairing.core_login<>session_user THEN
  RAISE EXCEPTION 'Only the configured Core login can initialize this witness' USING ERRCODE='42501';
 END IF;
 IF (NEW.participant_role='AUTHOR' AND NEW.principal_id<>pairing.author_principal_id)
 OR (NEW.participant_role='PLAYER' AND NEW.principal_id<>pairing.viewer_principal_id) THEN
  RAISE EXCEPTION 'Playtest witness principal/role mismatch' USING ERRCODE='23514';
 END IF;
 -- Initialization takes the scope barrier BEFORE identity row locks in its
 -- dedicated bootstrap UOW. No raw-parent locks are acquired while holding W.
 IF TG_OP='INSERT' THEN PERFORM dreamecho_identity.lock_playtest_witness_scope(NEW.tenant_id,NEW.principal_id,NEW.region); END IF;
 SELECT * INTO control_row FROM dreamecho_identity.session_controls
 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
 NEW.session_present=FOUND;
 NEW.session_active=coalesce(control_row.active,false);
 NEW.session_epoch=control_row.session_epoch;
 NEW.authorization_version=control_row.authorization_version;
 SELECT * INTO member_row FROM dreamecho_identity.memberships
 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region
 AND membership_id=CASE WHEN NEW.participant_role='AUTHOR' THEN pairing.author_membership_id ELSE pairing.viewer_membership_id END
 AND role_name=NEW.participant_role;
 NEW.membership_present=FOUND;
 NEW.membership_id=member_row.membership_id;
 NEW.membership_authorization_version=member_row.authorization_version;
 NEW.membership_valid_until=member_row.valid_until;
 SELECT * INTO authority_row FROM dreamecho_operations.authority_continuity
 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region ORDER BY generation DESC LIMIT 1;
 NEW.authority_present=FOUND;
 NEW.authority_generation=authority_row.generation;
 NEW.authority_ready=coalesce(authority_row.ready,false);
 NEW.continuity_class=authority_row.continuity_class;
 NEW.proof_hash=authority_row.proof_hash;
 NEW.history_scope_hash=authority_row.history_scope_hash;
 NEW.dispatch_budget_scope_hash=authority_row.dispatch_budget_scope_hash;
 NEW.proof_expires_at=authority_row.proof_expires_at;
 NEW.cluster_identity=authority_row.cluster_identity;
 NEW.database_identity=authority_row.database_identity;
 NEW.writer_identity=authority_row.writer_identity;
 NEW.old_writer_fenced=coalesce(authority_row.old_writer_fenced,false);
 IF TG_OP='INSERT' THEN
  IF NOT NEW.session_present OR NOT NEW.session_active OR NOT NEW.membership_present
   OR NEW.membership_authorization_version<>NEW.authorization_version
   OR NEW.membership_valid_until<=clock_timestamp() OR NOT NEW.authority_present
   OR NOT NEW.authority_ready OR NOT NEW.old_writer_fenced OR NEW.proof_expires_at<=clock_timestamp()
   OR NEW.continuity_class='RECOVERED_HISTORY_UNPROVEN' THEN
   RAISE EXCEPTION 'Real playtest participant authority unavailable at initialization' USING ERRCODE='23514';
  END IF;
  NEW.control_revision=1;
 ELSIF (to_jsonb(NEW)-ARRAY['control_revision','observed_at']) IS NOT DISTINCT FROM
       (to_jsonb(OLD)-ARRAY['control_revision','observed_at']) THEN
  RETURN OLD;
 ELSE
  IF OLD.control_revision=9007199254740991 THEN RAISE EXCEPTION 'Playtest witness revision exhausted' USING ERRCODE='23514'; END IF;
  NEW.control_revision=OLD.control_revision+1;
 END IF;
 NEW.observed_at=clock_timestamp();
 RETURN NEW;
END $$;
CREATE TRIGGER playtest_witness_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_identity.playtest_participant_witnesses
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.guard_playtest_witness();

CREATE FUNCTION dreamecho_identity.lock_playtest_witness_parent() RETURNS trigger
 LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE t text; p text; r text; a record; n integer:=0; seed_authority boolean;
BEGIN
 -- BEFORE STATEMENT: no parent tuple has been locked yet.
 PERFORM pg_advisory_xact_lock_shared(hashtextextended('dreamecho.identity.playtest_registry.v1',0));
 SELECT current_user='dreamecho_migration_owner' OR rolsuper INTO seed_authority FROM pg_roles WHERE rolname=current_user;
 IF seed_authority THEN
  -- This is the existing local disposable fixture/bootstrap identity only.
  -- It may touch several owners, so lock this bounded registry in total order.
  IF EXISTS(SELECT 1 FROM dreamecho_identity.playtest_pair_assignments WHERE bootstrap_login<>session_user) THEN
   RAISE EXCEPTION 'Bootstrap identity does not own this fixture registry' USING ERRCODE='42501';
  END IF;
  FOR a IN SELECT tenant_id,region,author_principal_id,viewer_principal_id FROM dreamecho_identity.playtest_pair_assignments
   ORDER BY tenant_id,region,author_principal_id,viewer_principal_id LIMIT 33 LOOP
   n=n+1;
   IF n>32 THEN RAISE EXCEPTION 'Fixture registry hard budget exceeded' USING ERRCODE='23514'; END IF;
   PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.identity.playtest_pair.v1',a.tenant_id,a.region,a.author_principal_id,a.viewer_principal_id)::text,0));
  END LOOP;
 ELSE
  t=nullif(current_setting('dreamecho.tenant_id',true),'');
  p=nullif(current_setting('dreamecho.principal_id',true),'');
  r=nullif(current_setting('dreamecho.region',true),'');
  IF t IS NULL OR p IS NULL OR r IS NULL THEN RAISE EXCEPTION 'Core identity write requires a real scope' USING ERRCODE='42501'; END IF;
  PERFORM dreamecho_identity.lock_playtest_witness_scope(t,p,r);
 END IF;
 RETURN NULL;
END $$;
CREATE FUNCTION dreamecho_identity.refresh_playtest_witness_parent() RETURNS trigger
 LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE t text; p text; r text;
BEGIN
 IF TG_OP='DELETE' THEN t=OLD.tenant_id;p=OLD.principal_id;r=OLD.region;
 ELSE t=NEW.tenant_id;p=NEW.principal_id;r=NEW.region; END IF;
 -- UPDATE only the allowed marker column; the before trigger derives every
 -- materialized field from real current same-scope source rows.
 UPDATE dreamecho_identity.playtest_participant_witnesses SET control_revision=control_revision
 WHERE tenant_id=t AND principal_id=p AND region=r;
 RETURN NULL;
END $$;
CREATE FUNCTION dreamecho_identity.guard_playtest_parent_scope() RETURNS trigger
 LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.tenant_id,NEW.principal_id,NEW.region) IS DISTINCT FROM (OLD.tenant_id,OLD.principal_id,OLD.region)
 AND EXISTS(SELECT 1 FROM dreamecho_identity.playtest_pair_assignments a
  WHERE (a.tenant_id=OLD.tenant_id AND a.region=OLD.region AND OLD.principal_id IN(a.author_principal_id,a.viewer_principal_id))
     OR (a.tenant_id=NEW.tenant_id AND a.region=NEW.region AND NEW.principal_id IN(a.author_principal_id,a.viewer_principal_id))) THEN
  RAISE EXCEPTION 'Paired identity/authority scope is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER playtest_session_parent_lock BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_identity.session_controls
 FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_identity.lock_playtest_witness_parent();
CREATE TRIGGER playtest_session_parent_scope BEFORE UPDATE ON dreamecho_identity.session_controls
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.guard_playtest_parent_scope();
CREATE TRIGGER playtest_session_parent_sync AFTER INSERT OR UPDATE OR DELETE ON dreamecho_identity.session_controls
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.refresh_playtest_witness_parent();
CREATE TRIGGER playtest_membership_parent_lock BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_identity.memberships
 FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_identity.lock_playtest_witness_parent();
CREATE TRIGGER playtest_membership_parent_scope BEFORE UPDATE ON dreamecho_identity.memberships
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.guard_playtest_parent_scope();
CREATE TRIGGER playtest_membership_parent_sync AFTER INSERT OR UPDATE OR DELETE ON dreamecho_identity.memberships
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.refresh_playtest_witness_parent();
CREATE TRIGGER playtest_authority_parent_lock BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.authority_continuity
 FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_identity.lock_playtest_witness_parent();
CREATE TRIGGER playtest_authority_parent_scope BEFORE UPDATE ON dreamecho_operations.authority_continuity
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.guard_playtest_parent_scope();
CREATE TRIGGER playtest_authority_parent_sync AFTER INSERT OR UPDATE OR DELETE ON dreamecho_operations.authority_continuity
 FOR EACH ROW EXECUTE FUNCTION dreamecho_identity.refresh_playtest_witness_parent();

REVOKE ALL ON FUNCTION dreamecho_identity.guard_playtest_witness() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_identity.lock_playtest_witness_parent() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_identity.refresh_playtest_witness_parent() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_identity.guard_playtest_parent_scope() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_identity.lock_playtest_witness_scope(text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_identity.lock_playtest_witness_scope(text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_identity.lock_playtest_read_scope(text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_identity.lock_playtest_read_scope(text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_identity.guard_playtest_assignment_insert() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;
