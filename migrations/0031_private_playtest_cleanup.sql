-- Durable non-turn cleanup. All functions are invokers; no body read exception.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.playtest_cleanup_jobs(
 job_id dreamecho_identity.opaque_id PRIMARY KEY CHECK(job_id ~ '^de_cleanupjob_'),
 tenant_id dreamecho_identity.opaque_id NOT NULL,author_principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 grant_id dreamecho_identity.opaque_id NOT NULL,viewer_principal_id dreamecho_identity.opaque_id NOT NULL,
 service_login name NOT NULL,grant_snapshot jsonb NOT NULL,
 expires_at timestamptz NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 state text NOT NULL DEFAULT 'WAITING' CHECK(state IN('WAITING','LEASED','COMPLETE')),
 fence dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 lease_id dreamecho_identity.opaque_id CHECK(lease_id IS NULL OR lease_id ~ '^de_cleanuplease_'),lease_until timestamptz,last_probed_at timestamptz,
 instance_id dreamecho_identity.opaque_id,branch_id dreamecho_identity.opaque_id,ingress_source_id dreamecho_identity.opaque_id,
 source_ids text[] NOT NULL DEFAULT ARRAY[]::text[] CHECK(cardinality(source_ids)<=256),
 completed_at timestamptz,
 UNIQUE(tenant_id,author_principal_id,region,grant_id),
 FOREIGN KEY(tenant_id,author_principal_id,region,grant_id) REFERENCES dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id),
 CHECK((instance_id IS NULL AND branch_id IS NULL AND ingress_source_id IS NULL) OR(instance_id IS NOT NULL AND branch_id IS NOT NULL AND ingress_source_id IS NOT NULL)),
 CHECK((state='WAITING' AND lease_id IS NULL AND lease_until IS NULL AND completed_at IS NULL) OR(state='LEASED' AND fence>0 AND lease_id IS NOT NULL AND lease_until IS NOT NULL AND completed_at IS NULL) OR(state='COMPLETE' AND fence>0 AND completed_at IS NOT NULL))
);
CREATE INDEX playtest_cleanup_poll ON dreamecho_operations.playtest_cleanup_jobs(service_login,state,last_probed_at,job_id);
CREATE TABLE dreamecho_operations.playtest_cleanup_receipts(
 job_id dreamecho_identity.opaque_id PRIMARY KEY REFERENCES dreamecho_operations.playtest_cleanup_jobs(job_id),
 tenant_id dreamecho_identity.opaque_id NOT NULL,author_principal_id dreamecho_identity.opaque_id NOT NULL,viewer_principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,
 service_login name NOT NULL,lease_id dreamecho_identity.opaque_id NOT NULL,fence dreamecho_identity.safe_counter NOT NULL CHECK(fence>0),
 instance_id dreamecho_identity.opaque_id,branch_id dreamecho_identity.opaque_id,ingress_source_id dreamecho_identity.opaque_id,
 cause_kind text NOT NULL,cause_id text NOT NULL,source_count integer NOT NULL CHECK(source_count BETWEEN 0 AND 256),source_ids_hash dreamecho_identity.digest NOT NULL,
 body_rows_deleted integer NOT NULL CHECK(body_rows_deleted>=0),record_rows_cleared integer NOT NULL CHECK(record_rows_cleared>=0),view_rows_cleared integer NOT NULL CHECK(view_rows_cleared>=0),evidence_rows_cleared integer NOT NULL CHECK(evidence_rows_cleared>=0),
 completed_at timestamptz NOT NULL
);
DO $rls$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['playtest_cleanup_jobs','playtest_cleanup_receipts'] LOOP
 EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery,dreamecho_core',n);
 EXECUTE format('GRANT SELECT,INSERT ON dreamecho_operations.%I TO dreamecho_core',n);
 EXECUTE format('CREATE POLICY exact_cleanup_service ON dreamecho_operations.%I TO dreamecho_core USING(service_login=session_user) WITH CHECK(service_login=session_user)',n);
 END LOOP;
END $rls$;
GRANT UPDATE(state,fence,lease_id,lease_until,last_probed_at,instance_id,branch_id,ingress_source_id,source_ids,completed_at) ON dreamecho_operations.playtest_cleanup_jobs TO dreamecho_core;
-- Permanent retirement survives legitimate closure of an ACTIVE reserved plan.
-- It records a completed erasure fact; it is not an editable lineage graph.
CREATE TABLE dreamecho_memory.content_ingress_retirements(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,ingress_source_id dreamecho_identity.opaque_id NOT NULL,
 job_id dreamecho_identity.opaque_id NOT NULL UNIQUE REFERENCES dreamecho_operations.playtest_cleanup_jobs(job_id),
 source_ids text[] NOT NULL CHECK(cardinality(source_ids) BETWEEN 1 AND 256),completed_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id) REFERENCES dreamecho_memory.content_ingress_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id)
);
ALTER TABLE dreamecho_memory.content_ingress_retirements ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.content_ingress_retirements FORCE ROW LEVEL SECURITY;
REVOKE ALL ON dreamecho_memory.content_ingress_retirements FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery,dreamecho_core;
GRANT SELECT,INSERT ON dreamecho_memory.content_ingress_retirements TO dreamecho_core;
CREATE POLICY own_retirement_fact ON dreamecho_memory.content_ingress_retirements FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE FUNCTION dreamecho_memory.playtest_source_retired(t text,p text,r text,i text,b text,s text) RETURNS boolean LANGUAGE sql STABLE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_retirements x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND s=ANY(x.source_ids))
$$;

CREATE FUNCTION dreamecho_operations.cleanup_current_job() RETURNS dreamecho_operations.playtest_cleanup_jobs
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT j FROM dreamecho_operations.playtest_cleanup_jobs j WHERE j.job_id=nullif(current_setting('dreamecho.cleanup_job_id',true),'')
 AND j.service_login=session_user AND j.state='LEASED' AND j.lease_id=nullif(current_setting('dreamecho.cleanup_lease_id',true),'')
 AND j.fence::text=nullif(current_setting('dreamecho.cleanup_fence',true),'') AND j.lease_until>clock_timestamp()
 AND dreamecho_operations.context_matches(j.tenant_id,j.viewer_principal_id,j.region)
 AND (j.instance_id IS NULL OR dreamecho_operations.object_matches(j.instance_id,j.branch_id))
$$;
CREATE FUNCTION dreamecho_operations.cleanup_grant_matches(t text,p text,r text,g text) RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(j.job_id IS NOT NULL AND (j.tenant_id,j.author_principal_id,j.region,j.grant_id)=(t,p,r,g),false) FROM dreamecho_operations.cleanup_current_job() j
$$;
CREATE FUNCTION dreamecho_operations.cleanup_source_matches(t text,p text,r text,i text,b text,s text) RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(j.job_id IS NOT NULL AND (j.tenant_id,j.viewer_principal_id,j.region,j.instance_id,j.branch_id)=(t,p,r,i,b) AND s=ANY(j.source_ids),false) FROM dreamecho_operations.cleanup_current_job() j
$$;
CREATE FUNCTION dreamecho_operations.cleanup_group_matches(t text,p text,r text,i text,b text,g text) RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.group_id=g AND dreamecho_operations.cleanup_source_matches(t,p,r,i,b,x.source_id))
$$;
CREATE FUNCTION dreamecho_operations.cleanup_view_matches(t text,p text,r text,i text,b text,m text) RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.manifest_sources x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.manifest_id=m AND x.selection='SELECTED' AND dreamecho_operations.cleanup_source_matches(t,p,r,i,b,x.source_id))
$$;
CREATE POLICY exact_retirement_lease ON dreamecho_memory.content_ingress_retirements FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.cleanup_source_matches(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id));
CREATE FUNCTION dreamecho_operations.guard_cleanup_retirement() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.playtest_cleanup_jobs%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Completed ingress retirement is immutable' USING ERRCODE='23514';END IF;
 j=dreamecho_operations.cleanup_current_job();IF j.job_id IS NULL OR NEW.job_id<>j.job_id OR(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.ingress_source_id) IS DISTINCT FROM(j.tenant_id,j.viewer_principal_id,j.region,j.instance_id,j.branch_id,j.ingress_source_id) OR NEW.source_ids IS DISTINCT FROM j.source_ids THEN RAISE EXCEPTION 'Retirement must name the actual leased complete DAG' USING ERRCODE='42501';END IF;
 NEW.completed_at=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER cleanup_retirement_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.content_ingress_retirements FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_cleanup_retirement();
CREATE POLICY cleanup_marker_read ON dreamecho_content.private_playtest_revocations FOR SELECT TO dreamecho_core USING(dreamecho_operations.cleanup_grant_matches(tenant_id,principal_id,region,grant_id));
CREATE POLICY cleanup_marker_insert ON dreamecho_content.private_playtest_revocations FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.cleanup_grant_matches(tenant_id,principal_id,region,grant_id));
CREATE POLICY cleanup_grant_update ON dreamecho_content.private_playtest_grants FOR UPDATE TO dreamecho_core USING(dreamecho_operations.cleanup_grant_matches(tenant_id,principal_id,region,grant_id)) WITH CHECK(dreamecho_operations.cleanup_grant_matches(tenant_id,principal_id,region,grant_id));
CREATE POLICY cleanup_grant_exact_update ON dreamecho_content.private_playtest_grants AS RESTRICTIVE FOR UPDATE TO dreamecho_core USING(nullif(current_setting('dreamecho.cleanup_job_id',true),'') IS NULL OR dreamecho_operations.cleanup_grant_matches(tenant_id,principal_id,region,grant_id));
-- This is only immutable entry metadata, never the Content projection.
CREATE POLICY cleanup_entry_locator ON dreamecho_world.instance_entry_bindings FOR SELECT TO dreamecho_core USING(entry_kind='private_playtest' AND EXISTS(SELECT 1 FROM dreamecho_operations.playtest_cleanup_jobs j WHERE j.service_login=session_user AND j.state='LEASED' AND j.lease_until>clock_timestamp() AND j.tenant_id=instance_entry_bindings.tenant_id AND j.viewer_principal_id=instance_entry_bindings.principal_id AND j.region=instance_entry_bindings.region AND j.grant_id=instance_entry_bindings.grant_id AND j.author_principal_id=instance_entry_bindings.grant_author_principal_id));

CREATE FUNCTION dreamecho_operations.cleanup_terminal(j dreamecho_operations.playtest_cleanup_jobs) RETURNS text
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE cause text;
BEGIN
 SELECT kind INTO cause FROM dreamecho_content.private_playtest_revocations z WHERE z.tenant_id=j.tenant_id AND z.principal_id=j.author_principal_id AND z.region=j.region AND z.grant_id=j.grant_id ORDER BY z.created_at,z.kind,z.cause_id LIMIT 1;
 IF FOUND THEN RETURN cause;END IF;
 IF j.expires_at<=clock_timestamp() THEN RETURN 'expired_cleanup';END IF;
 IF NOT dreamecho_content.private_playtest_witness_matches(jsonb_populate_record(NULL::dreamecho_content.private_playtest_grants,j.grant_snapshot)) THEN RETURN 'issuer_invalidated';END IF;
 RETURN NULL;
END $$;
CREATE FUNCTION dreamecho_operations.cleanup_cause_id(j dreamecho_operations.playtest_cleanup_jobs,k text) RETURNS text
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT CASE WHEN k='expired_cleanup' THEN 'expired:'||dreamecho_content.playtest_timestamp(j.expires_at)
 ELSE 'witness:sha256:'||encode(sha256(convert_to(coalesce((SELECT jsonb_agg(to_jsonb(w) ORDER BY w.principal_id) FROM dreamecho_identity.playtest_participant_witnesses w WHERE w.tenant_id=j.tenant_id AND w.region=j.region AND w.principal_id IN(j.author_principal_id,j.viewer_principal_id)),'[]'::jsonb)::text,'UTF8')),'hex') END
$$;

CREATE FUNCTION dreamecho_operations.guard_cleanup_job() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.private_playtest_grants%ROWTYPE;ids text[];
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Cleanup anchors are durable metadata' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN
  SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.author_principal_id AND region=NEW.region AND grant_id=NEW.grant_id;
  IF (pg_trigger_depth()<2 AND current_user<>'dreamecho_migration_owner') OR g.grant_id IS NULL OR NEW.viewer_principal_id<>g.viewer_principal_id OR NEW.service_login<>g.core_login OR NEW.expires_at<>g.expires_at OR NEW.grant_snapshot IS DISTINCT FROM (to_jsonb(g)-ARRAY['projection_json','grant_metadata','character_ancestors']) OR NEW.state<>'WAITING' OR NEW.fence<>0 OR cardinality(NEW.source_ids)<>0 THEN RAISE EXCEPTION 'Cleanup anchor requires its actual immutable grant' USING ERRCODE='23514';END IF;
 ELSIF (to_jsonb(NEW)-ARRAY['state','fence','lease_id','lease_until','last_probed_at','instance_id','branch_id','ingress_source_id','source_ids','completed_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['state','fence','lease_id','lease_until','last_probed_at','instance_id','branch_id','ingress_source_id','source_ids','completed_at']) OR OLD.state='COMPLETE' OR NEW.service_login<>session_user THEN RAISE EXCEPTION 'Cleanup immutable identity/final state mismatch' USING ERRCODE='23514';
 ELSIF NEW.fence<>OLD.fence THEN
  IF NEW.fence<>OLD.fence+1 OR NEW.state<>'LEASED' OR NEW.lease_id IS NULL OR NEW.lease_id IS NOT DISTINCT FROM OLD.lease_id OR (OLD.state='LEASED' AND OLD.lease_until>clock_timestamp()) OR NEW.lease_until<=clock_timestamp() OR NEW.lease_until>clock_timestamp()+interval '30 seconds' OR NEW.source_ids IS DISTINCT FROM OLD.source_ids OR NEW.instance_id IS DISTINCT FROM OLD.instance_id THEN RAISE EXCEPTION 'Cleanup lease claim/fence is not current' USING ERRCODE='23514';END IF;
 ELSE
  IF NOT dreamecho_operations.cleanup_grant_matches(OLD.tenant_id,OLD.author_principal_id,OLD.region,OLD.grant_id) OR NEW.lease_id IS DISTINCT FROM OLD.lease_id OR NEW.lease_until IS DISTINCT FROM OLD.lease_until OR NEW.last_probed_at IS DISTINCT FROM OLD.last_probed_at THEN RAISE EXCEPTION 'Cleanup mutation requires exact current DB lease' USING ERRCODE='42501';END IF;
  IF NEW.instance_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings e WHERE e.tenant_id=NEW.tenant_id AND e.principal_id=NEW.viewer_principal_id AND e.region=NEW.region AND e.grant_id=NEW.grant_id AND e.grant_author_principal_id=NEW.author_principal_id AND e.instance_id=NEW.instance_id AND e.branch_id=NEW.branch_id AND e.ingress_source_id=NEW.ingress_source_id) THEN RAISE EXCEPTION 'Cleanup root is not the actual adopted entry' USING ERRCODE='23514';END IF;
  IF NEW.source_ids IS DISTINCT FROM OLD.source_ids OR NEW.instance_id IS DISTINCT FROM OLD.instance_id THEN
   IF NEW.instance_id IS NULL OR dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id) IS NOT TRUE THEN RAISE EXCEPTION 'Cleanup DAG requires its exact current object scope' USING ERRCODE='42501';END IF;
   PERFORM dreamecho_memory.lock_lineage_scope(NEW.tenant_id,NEW.viewer_principal_id,NEW.region,NEW.instance_id,NEW.branch_id);
   WITH RECURSIVE affected(id) AS(SELECT NEW.ingress_source_id::text UNION SELECT x.child_id FROM dreamecho_memory.lineage_graph(NEW.tenant_id,NEW.viewer_principal_id,NEW.region,NEW.instance_id,NEW.branch_id) x JOIN affected a ON x.parent_id=a.id) SELECT array_agg(id ORDER BY id) INTO ids FROM affected;
   IF NEW.source_ids IS DISTINCT FROM ids THEN RAISE EXCEPTION 'Cleanup source set must be the complete actual reserved DAG' USING ERRCODE='23514';END IF;
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER cleanup_job_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.playtest_cleanup_jobs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_cleanup_job();
CREATE FUNCTION dreamecho_operations.anchor_playtest_cleanup() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_operations.playtest_cleanup_jobs(job_id,tenant_id,author_principal_id,region,grant_id,viewer_principal_id,service_login,grant_snapshot,expires_at)
 VALUES('de_cleanupjob_'||substr(encode(sha256(convert_to(jsonb_build_array(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.grant_id)::text,'UTF8')),'hex'),1,26),NEW.tenant_id,NEW.principal_id,NEW.region,NEW.grant_id,NEW.viewer_principal_id,NEW.core_login,to_jsonb(NEW)-ARRAY['projection_json','grant_metadata','character_ancestors'],NEW.expires_at);
 RETURN NEW;
END $$;
CREATE TRIGGER playtest_cleanup_anchor AFTER INSERT ON dreamecho_content.private_playtest_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.anchor_playtest_cleanup();
-- Upgrade existing exact grants without giving any runtime account a seed path.
CREATE POLICY cleanup_anchor_upgrade ON dreamecho_content.private_playtest_grants FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY cleanup_anchor_upgrade ON dreamecho_operations.playtest_cleanup_jobs TO dreamecho_migration_owner USING(true) WITH CHECK(true);
INSERT INTO dreamecho_operations.playtest_cleanup_jobs(job_id,tenant_id,author_principal_id,region,grant_id,viewer_principal_id,service_login,grant_snapshot,expires_at)
 SELECT 'de_cleanupjob_'||substr(encode(sha256(convert_to(jsonb_build_array(g.tenant_id,g.principal_id,g.region,g.grant_id)::text,'UTF8')),'hex'),1,26),g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id,g.core_login,to_jsonb(g)-ARRAY['projection_json','grant_metadata','character_ancestors'],g.expires_at FROM dreamecho_content.private_playtest_grants g ON CONFLICT DO NOTHING;
DROP POLICY cleanup_anchor_upgrade ON dreamecho_operations.playtest_cleanup_jobs;
DROP POLICY cleanup_anchor_upgrade ON dreamecho_content.private_playtest_grants;

-- Preserve the original public guard, adding only the real leased terminal path.
CREATE OR REPLACE FUNCTION dreamecho_content.guard_private_playtest_revocation() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.private_playtest_grants%ROWTYPE;j dreamecho_operations.playtest_cleanup_jobs%ROWTYPE;k text;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Playtest terminal causes are immutable' USING ERRCODE='23514';END IF;
 IF dreamecho_operations.cleanup_grant_matches(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.grant_id) THEN
  j=dreamecho_operations.cleanup_current_job();k=dreamecho_operations.cleanup_terminal(j);
  IF k IN('expired_cleanup','issuer_invalidated') AND NEW.kind=k AND NEW.cause_scope=(CASE WHEN k='expired_cleanup' THEN 'expiry' ELSE 'issuer_witness' END) AND NEW.cause_id=dreamecho_operations.cleanup_cause_id(j,k) THEN RETURN NEW;END IF;
  RAISE EXCEPTION 'Cleanup terminal cause differs from the real DB event' USING ERRCODE='23514';
 END IF;
 SELECT * INTO STRICT g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=NEW.grant_id FOR UPDATE;
 IF NEW.kind='explicit_revocation' AND NEW.public_etag<>dreamecho_content.private_playtest_etag(g,2) THEN RAISE EXCEPTION 'Explicit revoke seal mismatch' USING ERRCODE='23514';END IF;
 IF NEW.kind='source_erasure' AND NOT((NEW.cause_scope='world_owner_hash' AND NEW.cause_hash=g.content_hash AND EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.content_hash=g.content_hash AND z.erasure_id=NEW.cause_id)) OR(NEW.cause_scope='logical_revision' AND EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.package_id=g.package_id AND z.revision=g.revision AND z.erasure_id=NEW.cause_id)) OR(NEW.cause_scope='character_owner_hash' AND EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z JOIN dreamecho_content.draft_character_dependencies d ON d.tenant_id=z.tenant_id AND d.principal_id=z.principal_id AND d.region=z.region AND d.character_content_hash=z.content_hash WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.content_hash=NEW.cause_hash AND z.erasure_id=NEW.cause_id AND d.package_id=g.package_id AND d.revision=g.revision))) THEN RAISE EXCEPTION 'Source cause lacks exact logical provenance' USING ERRCODE='23514';END IF;
 IF NEW.kind='issuer_invalidated' AND dreamecho_content.private_playtest_witness_matches(g) THEN RAISE EXCEPTION 'Issuer is still valid' USING ERRCODE='23514';END IF;
 IF NEW.kind='expired_cleanup' AND g.expires_at>clock_timestamp() THEN RAISE EXCEPTION 'Grant is not expired' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION dreamecho_operations.cleanup_redaction_noop() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_operations.cleanup_grant_matches(OLD.tenant_id,OLD.principal_id,OLD.region,OLD.grant_id) AND to_jsonb(OLD)=to_jsonb(NEW) THEN RETURN NULL;END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER aa_cleanup_redaction_noop BEFORE UPDATE ON dreamecho_content.private_playtest_grants FOR EACH ROW WHEN(OLD.projection_json IS NULL AND NEW.projection_json IS NULL) EXECUTE FUNCTION dreamecho_operations.cleanup_redaction_noop();
-- Non-command markers have no public receipt and their grant FK/provenance guard
-- already closes the immutable origin. Re-reading hidden author rows adds no proof.
DROP TRIGGER private_playtest_revoke_closed ON dreamecho_content.private_playtest_revocations;
CREATE CONSTRAINT TRIGGER private_playtest_revoke_closed AFTER INSERT ON dreamecho_content.private_playtest_revocations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN(NEW.kind='explicit_revocation') EXECUTE FUNCTION dreamecho_content.close_private_playtest();

-- Planned candidate/delivery ancestry must retain its private external gate.
CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text) RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id) AS(SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 external_ancestors(id) AS(SELECT $6 UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5) e JOIN external_ancestors a ON e.child_id=a.id)
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT dreamecho_memory.playtest_source_retired($1,$2,$3,$4,$5,$6)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection' AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp() AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
$$;

CREATE POLICY cleanup_source_metadata ON dreamecho_memory.sources FOR SELECT TO dreamecho_core USING(dreamecho_operations.cleanup_source_matches(tenant_id,principal_id,region,instance_id,branch_id,source_id));
CREATE POLICY cleanup_body_delete ON dreamecho_memory.source_bodies FOR DELETE TO dreamecho_core USING(dreamecho_operations.cleanup_source_matches(tenant_id,principal_id,region,instance_id,branch_id,source_id));
CREATE POLICY cleanup_body_delete_bound ON dreamecho_memory.source_bodies AS RESTRICTIVE FOR DELETE TO dreamecho_core USING(CASE WHEN nullif(current_setting('dreamecho.cleanup_job_id',true),'') IS NOT NULL OR EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=source_bodies.tenant_id AND o.principal_id=source_bodies.principal_id AND o.region=source_bodies.region AND o.instance_id=source_bodies.instance_id AND o.branch_id=source_bodies.branch_id) THEN dreamecho_operations.cleanup_source_matches(tenant_id,principal_id,region,instance_id,branch_id,source_id) ELSE dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id) END);
CREATE POLICY no_private_body_resurrection ON dreamecho_memory.source_bodies AS RESTRICTIVE FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id) OR EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=source_bodies.tenant_id AND s.principal_id=source_bodies.principal_id AND s.region=source_bodies.region AND s.instance_id=source_bodies.instance_id AND s.branch_id=source_bodies.branch_id AND s.source_id=source_bodies.source_id AND s.source_kind='content_playtest_projection' AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id)));
CREATE POLICY no_private_body_update ON dreamecho_memory.source_bodies AS RESTRICTIVE FOR UPDATE TO dreamecho_core USING(dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id));
CREATE POLICY retired_source_cannot_reappear ON dreamecho_memory.sources AS RESTRICTIVE FOR INSERT TO dreamecho_core WITH CHECK(NOT dreamecho_memory.playtest_source_retired(tenant_id,principal_id,region,instance_id,branch_id,source_id));
CREATE POLICY retired_body_cannot_reappear ON dreamecho_memory.source_bodies AS RESTRICTIVE FOR INSERT TO dreamecho_core WITH CHECK(NOT dreamecho_memory.playtest_source_retired(tenant_id,principal_id,region,instance_id,branch_id,source_id));
CREATE POLICY cleanup_record_update ON dreamecho_memory.records FOR UPDATE TO dreamecho_core USING(dreamecho_operations.cleanup_source_matches(tenant_id,principal_id,region,instance_id,branch_id,source_id)) WITH CHECK(dreamecho_operations.cleanup_source_matches(tenant_id,principal_id,region,instance_id,branch_id,source_id));
CREATE POLICY cleanup_record_update_bound ON dreamecho_memory.records AS RESTRICTIVE FOR UPDATE TO dreamecho_core USING(CASE WHEN nullif(current_setting('dreamecho.cleanup_job_id',true),'') IS NOT NULL THEN dreamecho_operations.cleanup_source_matches(tenant_id,principal_id,region,instance_id,branch_id,source_id) ELSE dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id) END);
CREATE POLICY cleanup_evidence_update ON dreamecho_memory.evidence_groups FOR UPDATE TO dreamecho_core USING(dreamecho_operations.cleanup_group_matches(tenant_id,principal_id,region,instance_id,branch_id,group_id)) WITH CHECK(dreamecho_operations.cleanup_group_matches(tenant_id,principal_id,region,instance_id,branch_id,group_id));
CREATE POLICY cleanup_evidence_update_bound ON dreamecho_memory.evidence_groups AS RESTRICTIVE FOR UPDATE TO dreamecho_core USING(CASE WHEN nullif(current_setting('dreamecho.cleanup_job_id',true),'') IS NOT NULL THEN dreamecho_operations.cleanup_group_matches(tenant_id,principal_id,region,instance_id,branch_id,group_id) ELSE NOT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources x WHERE x.tenant_id=evidence_groups.tenant_id AND x.principal_id=evidence_groups.principal_id AND x.region=evidence_groups.region AND x.instance_id=evidence_groups.instance_id AND x.branch_id=evidence_groups.branch_id AND x.group_id=evidence_groups.group_id AND NOT dreamecho_memory.source_readable(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)) END);
CREATE POLICY cleanup_view_update ON dreamecho_memory.profile_views FOR UPDATE TO dreamecho_core USING(dreamecho_operations.cleanup_view_matches(tenant_id,principal_id,region,instance_id,branch_id,manifest_id)) WITH CHECK(dreamecho_operations.cleanup_view_matches(tenant_id,principal_id,region,instance_id,branch_id,manifest_id));
CREATE POLICY cleanup_view_update_bound ON dreamecho_memory.profile_views AS RESTRICTIVE FOR UPDATE TO dreamecho_core USING(CASE WHEN nullif(current_setting('dreamecho.cleanup_job_id',true),'') IS NOT NULL THEN dreamecho_operations.cleanup_view_matches(tenant_id,principal_id,region,instance_id,branch_id,manifest_id) ELSE NOT EXISTS(SELECT 1 FROM dreamecho_memory.manifest_sources x WHERE x.tenant_id=profile_views.tenant_id AND x.principal_id=profile_views.principal_id AND x.region=profile_views.region AND x.instance_id=profile_views.instance_id AND x.branch_id=profile_views.branch_id AND x.manifest_id=profile_views.manifest_id AND NOT dreamecho_memory.source_readable(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)) END);
-- The non-turn worker's derived scope cannot read ANY text, even independent
-- user input that a live PLAYER could read. Locator presence only removes rights.
DO $no_cleanup_text$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['source_bodies','records','profile_views','evidence_groups'] LOOP
  EXECUTE format('CREATE POLICY cleanup_never_read_text ON dreamecho_memory.%I AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(nullif(current_setting(''dreamecho.cleanup_job_id'',true),'''') IS NULL)',n);
  EXECUTE format('CREATE POLICY cleanup_never_insert_text ON dreamecho_memory.%I AS RESTRICTIVE FOR INSERT TO dreamecho_core WITH CHECK(nullif(current_setting(''dreamecho.cleanup_job_id'',true),'''') IS NULL)',n);
 END LOOP;
END $no_cleanup_text$;
CREATE FUNCTION dreamecho_operations.guard_cleanup_projection_clear() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE allowed boolean;
BEGIN
 IF nullif(current_setting('dreamecho.cleanup_job_id',true),'') IS NULL THEN RETURN NEW;END IF;
 IF TG_TABLE_NAME='records' THEN allowed=dreamecho_operations.cleanup_source_matches(OLD.tenant_id,OLD.principal_id,OLD.region,OLD.instance_id,OLD.branch_id,OLD.source_id);
 ELSE allowed=dreamecho_operations.cleanup_view_matches(OLD.tenant_id,OLD.principal_id,OLD.region,OLD.instance_id,OLD.branch_id,OLD.manifest_id);END IF;
 IF allowed IS NOT TRUE OR NEW.projection IS DISTINCT FROM '{"schemaVersion":"1","body":{}}'::jsonb OR(to_jsonb(NEW)-'projection') IS DISTINCT FROM(to_jsonb(OLD)-'projection') THEN RAISE EXCEPTION 'Cleanup may only clear the exact leased projection body' USING ERRCODE='42501';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER cleanup_projection_clear BEFORE UPDATE ON dreamecho_memory.records FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_cleanup_projection_clear();
CREATE TRIGGER cleanup_projection_clear BEFORE UPDATE ON dreamecho_memory.profile_views FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_cleanup_projection_clear();

CREATE OR REPLACE FUNCTION dreamecho_memory.guard_evidence_append() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE key text;at_index integer;old_count integer;
BEGIN
 IF TG_OP='UPDATE' AND NEW.components='{}'::jsonb AND (to_jsonb(NEW)-'components')=(to_jsonb(OLD)-'components') AND dreamecho_operations.cleanup_group_matches(OLD.tenant_id,OLD.principal_id,OLD.region,OLD.instance_id,OLD.branch_id,OLD.group_id) THEN RETURN NEW;END IF;
 IF nullif(current_setting('dreamecho.cleanup_job_id',true),'') IS NOT NULL THEN RAISE EXCEPTION 'Cleanup may only clear the exact leased evidence body' USING ERRCODE='42501';END IF;
 IF TG_OP='DELETE' OR(to_jsonb(NEW)-'components') IS DISTINCT FROM(to_jsonb(OLD)-'components') OR NEW.components->'claim' IS DISTINCT FROM OLD.components->'claim' OR NEW.components->'subjectBinding' IS DISTINCT FROM OLD.components->'subjectBinding' THEN RAISE EXCEPTION 'Evidence identity, claim and subject binding are immutable' USING ERRCODE='23514';END IF;
 FOREACH key IN ARRAY ARRAY['corrections','negations','conditions','counterEvidence','temporalLimits'] LOOP old_count=jsonb_array_length(OLD.components->key);IF jsonb_array_length(NEW.components->key)<old_count THEN RAISE EXCEPTION 'Evidence qualifiers cannot be removed' USING ERRCODE='23514';END IF;IF old_count>0 THEN FOR at_index IN 0..old_count-1 LOOP IF NEW.components->key->at_index IS DISTINCT FROM OLD.components->key->at_index THEN RAISE EXCEPTION 'Evidence qualifiers cannot be rewritten' USING ERRCODE='23514';END IF;END LOOP;END IF;END LOOP;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_memory.track_evidence_correction() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.components='{}'::jsonb AND dreamecho_operations.cleanup_group_matches(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.group_id) THEN RETURN NEW;END IF;
 INSERT INTO dreamecho_memory.source_changes(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,change_kind) SELECT m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.source_id,s.observer_id,'CORRECTION' FROM dreamecho_memory.evidence_group_sources m JOIN dreamecho_memory.sources s ON s.tenant_id=m.tenant_id AND s.principal_id=m.principal_id AND s.region=m.region AND s.instance_id=m.instance_id AND s.branch_id=m.branch_id AND s.source_id=m.source_id WHERE m.tenant_id=NEW.tenant_id AND m.principal_id=NEW.principal_id AND m.region=NEW.region AND m.instance_id=NEW.instance_id AND m.branch_id=NEW.branch_id AND m.group_id=NEW.group_id ORDER BY m.source_id;
 RETURN NEW;
END $$;

-- The receipt trigger performs the sweep itself; callers cannot assert done.
CREATE FUNCTION dreamecho_operations.complete_playtest_cleanup() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE j dreamecho_operations.playtest_cleanup_jobs%ROWTYPE;e dreamecho_world.instance_entry_bindings%ROWTYPE;k text;cid text;ids text[];n integer;z bigint;retired_at timestamptz;
BEGIN
 j=dreamecho_operations.cleanup_current_job();IF j.job_id IS NULL OR NEW.job_id<>j.job_id THEN RAISE EXCEPTION 'Actual current cleanup lease required' USING ERRCODE='42501';END IF;
 SELECT * INTO j FROM dreamecho_operations.playtest_cleanup_jobs WHERE job_id=j.job_id FOR UPDATE;
 k=dreamecho_operations.cleanup_terminal(j);IF k IS NULL THEN RAISE EXCEPTION 'Active grant is not eligible for cleanup' USING ERRCODE='23514',CONSTRAINT='cleanup_not_eligible';END IF;
 IF k IN('expired_cleanup','issuer_invalidated') AND NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_revocations x WHERE x.tenant_id=j.tenant_id AND x.principal_id=j.author_principal_id AND x.region=j.region AND x.grant_id=j.grant_id) THEN
  cid=dreamecho_operations.cleanup_cause_id(j,k);
  INSERT INTO dreamecho_content.private_playtest_revocations(tenant_id,principal_id,region,grant_id,kind,cause_scope,cause_id) VALUES(j.tenant_id,j.author_principal_id,j.region,j.grant_id,k,CASE WHEN k='expired_cleanup' THEN 'expiry' ELSE 'issuer_witness' END,cid);
 END IF;
 -- No WHERE and no RETURNING: do not request hidden author projection SELECT.
 UPDATE dreamecho_content.private_playtest_grants SET projection_json=NULL;
 SELECT * INTO e FROM dreamecho_world.instance_entry_bindings x WHERE x.tenant_id=j.tenant_id AND x.principal_id=j.viewer_principal_id AND x.region=j.region AND x.grant_id=j.grant_id AND x.grant_author_principal_id=j.author_principal_id;
 IF FOUND THEN
  IF dreamecho_operations.object_matches(e.instance_id,e.branch_id) IS NOT TRUE THEN RAISE EXCEPTION 'Cleanup entry changed while resolving scope' USING ERRCODE='40001',CONSTRAINT='cleanup_scope_changed';END IF;
  PERFORM 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=j.tenant_id AND principal_id=j.viewer_principal_id AND region=j.region AND instance_id=e.instance_id AND branch_id=e.branch_id FOR SHARE;
  PERFORM dreamecho_memory.lock_lineage_scope(j.tenant_id,j.viewer_principal_id,j.region,e.instance_id,e.branch_id);
  PERFORM dreamecho_memory.check_lineage_budget(j.tenant_id,j.viewer_principal_id,j.region,e.instance_id,e.branch_id,'[]'::jsonb);
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=e.tenant_id AND o.principal_id=e.principal_id AND o.region=e.region AND o.instance_id=e.instance_id AND o.branch_id=e.branch_id AND o.source_id=e.ingress_source_id AND o.grant_id=j.grant_id AND o.grant_author_principal_id=j.author_principal_id AND o.world_version_id=e.world_version_id AND o.projection_hash=e.projection_hash AND o.content_version=e.content_version) THEN RAISE EXCEPTION 'Cleanup requires its exact actual ingress' USING ERRCODE='23514';END IF;
  WITH RECURSIVE affected(id) AS(SELECT e.ingress_source_id::text UNION SELECT x.child_id FROM dreamecho_memory.lineage_graph(j.tenant_id,j.viewer_principal_id,j.region,e.instance_id,e.branch_id) x JOIN affected a ON x.parent_id=a.id) SELECT array_agg(id ORDER BY id) INTO ids FROM affected;
  IF cardinality(ids)>256 THEN RAISE EXCEPTION 'Cleanup DAG node budget exceeded' USING ERRCODE='23514';END IF;
  UPDATE dreamecho_operations.playtest_cleanup_jobs SET instance_id=e.instance_id,branch_id=e.branch_id,ingress_source_id=e.ingress_source_id,source_ids=ids WHERE job_id=j.job_id;
  NEW.instance_id=e.instance_id;NEW.branch_id=e.branch_id;NEW.ingress_source_id=e.ingress_source_id;
  DELETE FROM dreamecho_memory.source_bodies;GET DIAGNOSTICS NEW.body_rows_deleted=ROW_COUNT;
  UPDATE dreamecho_memory.records SET projection='{"schemaVersion":"1","body":{}}'::jsonb;GET DIAGNOSTICS NEW.record_rows_cleared=ROW_COUNT;
  UPDATE dreamecho_memory.profile_views SET projection='{"schemaVersion":"1","body":{}}'::jsonb;GET DIAGNOSTICS NEW.view_rows_cleared=ROW_COUNT;
  UPDATE dreamecho_memory.evidence_groups SET components='{}'::jsonb;GET DIAGNOSTICS NEW.evidence_rows_cleared=ROW_COUNT;
  DELETE FROM dreamecho_memory.source_bodies;GET DIAGNOSTICS n=ROW_COUNT;IF n<>0 THEN RAISE EXCEPTION 'Cleanup body sweep did not converge' USING ERRCODE='23514';END IF;
  INSERT INTO dreamecho_memory.content_ingress_retirements(tenant_id,principal_id,region,instance_id,branch_id,ingress_source_id,job_id,source_ids,completed_at) VALUES(j.tenant_id,j.viewer_principal_id,j.region,e.instance_id,e.branch_id,e.ingress_source_id,j.job_id,ids,clock_timestamp()) RETURNING completed_at INTO retired_at;
 ELSE
  IF nullif(current_setting('dreamecho.instance_id',true),'') IS NOT NULL THEN RAISE EXCEPTION 'Cleanup orphan scope mismatch' USING ERRCODE='40001';END IF;
  ids=ARRAY[]::text[];NEW.instance_id=NULL;NEW.branch_id=NULL;NEW.ingress_source_id=NULL;NEW.body_rows_deleted=0;NEW.record_rows_cleared=0;NEW.view_rows_cleared=0;NEW.evidence_rows_cleared=0;
 END IF;
 SELECT x.kind,x.cause_id INTO k,cid FROM dreamecho_content.private_playtest_revocations x WHERE x.tenant_id=j.tenant_id AND x.principal_id=j.author_principal_id AND x.region=j.region AND x.grant_id=j.grant_id ORDER BY x.created_at,x.kind,x.cause_id LIMIT 1;
 IF k IS NULL THEN RAISE EXCEPTION 'Cleanup requires a persistent real terminal cause' USING ERRCODE='23514';END IF;
 NEW.tenant_id=j.tenant_id;NEW.author_principal_id=j.author_principal_id;NEW.viewer_principal_id=j.viewer_principal_id;NEW.region=j.region;NEW.grant_id=j.grant_id;NEW.service_login=j.service_login;NEW.lease_id=j.lease_id;NEW.fence=j.fence;NEW.cause_kind=k;NEW.cause_id=cid;NEW.source_count=cardinality(ids);NEW.source_ids_hash=dreamecho_content.playtest_digest(to_jsonb(ids));NEW.completed_at=coalesce(retired_at,clock_timestamp());
 UPDATE dreamecho_operations.playtest_cleanup_jobs SET state='COMPLETE',completed_at=NEW.completed_at WHERE job_id=j.job_id;
 RETURN NEW;
END $$;
CREATE TRIGGER cleanup_receipt_sweep BEFORE INSERT ON dreamecho_operations.playtest_cleanup_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.complete_playtest_cleanup();
CREATE TRIGGER cleanup_receipt_immutable BEFORE UPDATE OR DELETE ON dreamecho_operations.playtest_cleanup_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_operations.close_playtest_cleanup() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.playtest_cleanup_jobs j JOIN dreamecho_operations.playtest_cleanup_receipts c USING(job_id) WHERE j.job_id=NEW.job_id AND j.state='COMPLETE' AND (c.tenant_id,c.author_principal_id,c.region,c.grant_id,c.viewer_principal_id,c.service_login,c.lease_id,c.fence,c.completed_at)=(j.tenant_id,j.author_principal_id,j.region,j.grant_id,j.viewer_principal_id,j.service_login,j.lease_id,j.fence,j.completed_at) AND c.instance_id IS NOT DISTINCT FROM j.instance_id AND c.branch_id IS NOT DISTINCT FROM j.branch_id AND c.ingress_source_id IS NOT DISTINCT FROM j.ingress_source_id AND c.source_count=cardinality(j.source_ids) AND c.source_ids_hash=dreamecho_content.playtest_digest(to_jsonb(j.source_ids))) THEN
  IF TG_TABLE_NAME='playtest_cleanup_jobs' AND NEW.state<>'COMPLETE' THEN RETURN NEW;END IF;
  RAISE EXCEPTION 'Cleanup done and actual immutable receipt must close together' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER cleanup_job_closed AFTER INSERT OR UPDATE ON dreamecho_operations.playtest_cleanup_jobs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_playtest_cleanup();
CREATE CONSTRAINT TRIGGER cleanup_receipt_closed AFTER INSERT ON dreamecho_operations.playtest_cleanup_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_playtest_cleanup();
CREATE FUNCTION dreamecho_operations.close_cleanup_retirement() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_TABLE_NAME='content_ingress_retirements' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.playtest_cleanup_receipts r WHERE r.job_id=NEW.job_id AND r.instance_id=NEW.instance_id AND r.branch_id=NEW.branch_id AND r.ingress_source_id=NEW.ingress_source_id AND r.source_ids_hash=dreamecho_content.playtest_digest(to_jsonb(NEW.source_ids)) AND r.completed_at=NEW.completed_at) THEN RAISE EXCEPTION 'Retirement requires its actual completion receipt' USING ERRCODE='23514';END IF;
 ELSIF NEW.instance_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_retirements x WHERE x.job_id=NEW.job_id AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.ingress_source_id=NEW.ingress_source_id AND dreamecho_content.playtest_digest(to_jsonb(x.source_ids))=NEW.source_ids_hash AND x.completed_at=NEW.completed_at) THEN RAISE EXCEPTION 'Completed entry cleanup requires its permanent retirement fact' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER cleanup_retirement_closed AFTER INSERT ON dreamecho_memory.content_ingress_retirements DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_cleanup_retirement();
CREATE CONSTRAINT TRIGGER cleanup_receipt_retirement_closed AFTER INSERT ON dreamecho_operations.playtest_cleanup_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_cleanup_retirement();
CREATE OR REPLACE FUNCTION dreamecho_content.playtest_cleanup_completed(t text,p text,r text,g text) RETURNS boolean LANGUAGE sql SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_operations.playtest_cleanup_jobs j JOIN dreamecho_operations.playtest_cleanup_receipts c USING(job_id) WHERE j.tenant_id=t AND j.author_principal_id=p AND j.region=r AND j.grant_id=g AND j.state='COMPLETE' AND c.grant_id=g AND c.completed_at=j.completed_at AND c.fence=j.fence AND c.lease_id=j.lease_id AND c.source_count=cardinality(j.source_ids) AND c.source_ids_hash=dreamecho_content.playtest_digest(to_jsonb(j.source_ids)))
$$;
REVOKE ALL ON FUNCTION dreamecho_operations.guard_cleanup_job(),dreamecho_operations.anchor_playtest_cleanup(),dreamecho_operations.cleanup_redaction_noop(),dreamecho_operations.complete_playtest_cleanup(),dreamecho_operations.close_playtest_cleanup() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_operations.guard_cleanup_retirement(),dreamecho_operations.close_cleanup_retirement() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_operations.guard_cleanup_projection_clear() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
REVOKE ALL ON FUNCTION dreamecho_memory.playtest_source_retired(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.playtest_source_retired(text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.cleanup_current_job(),dreamecho_operations.cleanup_grant_matches(text,text,text,text),dreamecho_operations.cleanup_source_matches(text,text,text,text,text,text),dreamecho_operations.cleanup_group_matches(text,text,text,text,text,text),dreamecho_operations.cleanup_view_matches(text,text,text,text,text,text),dreamecho_operations.cleanup_terminal(dreamecho_operations.playtest_cleanup_jobs),dreamecho_operations.cleanup_cause_id(dreamecho_operations.playtest_cleanup_jobs,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.cleanup_current_job(),dreamecho_operations.cleanup_grant_matches(text,text,text,text),dreamecho_operations.cleanup_source_matches(text,text,text,text,text,text),dreamecho_operations.cleanup_group_matches(text,text,text,text,text,text),dreamecho_operations.cleanup_view_matches(text,text,text,text,text,text),dreamecho_operations.cleanup_terminal(dreamecho_operations.playtest_cleanup_jobs),dreamecho_operations.cleanup_cause_id(dreamecho_operations.playtest_cleanup_jobs,text) TO dreamecho_core;
RESET ROLE;
