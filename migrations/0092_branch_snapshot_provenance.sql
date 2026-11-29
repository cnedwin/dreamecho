-- DreamEcho protected branch snapshot capture and immutable provenance.
-- Fork/memory closure is a separate change from this protected foundation.
-- Bootstrap requires an independently authorized role administrator.
RESET ROLE;
DO $role$
DECLARE gate oid;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='dreamecho_branch_snapshot_gate') THEN
  CREATE ROLE dreamecho_branch_snapshot_gate NOLOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION;
 END IF;
 SELECT oid INTO gate FROM pg_roles WHERE rolname='dreamecho_branch_snapshot_gate';
 IF EXISTS(SELECT 1 FROM pg_roles WHERE oid=gate AND (rolcanlogin OR rolinherit OR rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication)) THEN RAISE EXCEPTION 'unsafe snapshot gate attributes';END IF;
 IF EXISTS(SELECT 1 FROM pg_auth_members WHERE roleid=gate OR member=gate) THEN RAISE EXCEPTION 'snapshot gate membership not empty';END IF;
 IF EXISTS(SELECT 1 FROM pg_class WHERE relowner=gate) OR EXISTS(SELECT 1 FROM pg_proc WHERE proowner=gate) OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspowner=gate) OR EXISTS(SELECT 1 FROM pg_default_acl WHERE defaclrole=gate) THEN RAISE EXCEPTION 'snapshot gate owns target database objects';END IF;
 IF EXISTS(SELECT 1 FROM pg_class c CROSS JOIN LATERAL aclexplode(c.relacl) a WHERE a.grantee=gate) OR
    EXISTS(SELECT 1 FROM pg_attribute c CROSS JOIN LATERAL aclexplode(c.attacl) a WHERE a.grantee=gate) OR
    EXISTS(SELECT 1 FROM pg_proc c CROSS JOIN LATERAL aclexplode(c.proacl) a WHERE a.grantee=gate) OR
    EXISTS(SELECT 1 FROM pg_namespace c CROSS JOIN LATERAL aclexplode(c.nspacl) a WHERE a.grantee=gate) OR
    EXISTS(SELECT 1 FROM pg_default_acl c CROSS JOIN LATERAL aclexplode(c.defaclacl) a WHERE a.grantee=gate) THEN RAISE EXCEPTION 'snapshot gate has target database ACL';END IF;
 IF has_database_privilege(gate,current_database(),'CREATE') THEN RAISE EXCEPTION 'snapshot gate has database CREATE';END IF;
 IF EXISTS(SELECT 1 FROM pg_namespace n WHERE has_schema_privilege(gate,n.oid,'CREATE')) THEN RAISE EXCEPTION 'snapshot gate has schema CREATE';END IF;
END $role$;
SET ROLE dreamecho_migration_owner;
GRANT USAGE ON SCHEMA dreamecho_world,dreamecho_operations,dreamecho_identity TO dreamecho_branch_snapshot_gate;
GRANT EXECUTE ON FUNCTION dreamecho_operations.context_matches(text,text,text),dreamecho_operations.object_matches(text,text),dreamecho_operations.observer_matches(text) TO dreamecho_branch_snapshot_gate;
GRANT SELECT,INSERT ON dreamecho_world.branch_fork_snapshots TO dreamecho_branch_snapshot_gate;
REVOKE INSERT ON dreamecho_world.branch_fork_snapshots FROM dreamecho_core;
GRANT SELECT ON dreamecho_world.branches TO dreamecho_branch_snapshot_gate;
GRANT UPDATE(revision) ON dreamecho_world.branches TO dreamecho_branch_snapshot_gate;
CREATE POLICY snapshot_gate_branches ON dreamecho_world.branches FOR SELECT TO dreamecho_branch_snapshot_gate
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
-- SELECT FOR UPDATE also needs an applicable UPDATE policy and column grant;
-- this role has no public mutation entry point and only the snapshot definer uses it.
CREATE POLICY snapshot_gate_branch_lock ON dreamecho_world.branches FOR UPDATE TO dreamecho_branch_snapshot_gate
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(false);
CREATE POLICY snapshot_gate_snapshot_read ON dreamecho_world.branch_fork_snapshots FOR SELECT TO dreamecho_branch_snapshot_gate
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY snapshot_gate_snapshot_insert ON dreamecho_world.branch_fork_snapshots FOR INSERT TO dreamecho_branch_snapshot_gate
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
DO $tables$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['runtime_scenes','runtime_characters','runtime_inventory','runtime_decisions','runtime_options','runtime_hotspots','runtime_rules','runtime_relationship_metrics','public_scene_catalog','private_scene_transition_rules','private_playtest_choice_bindings','story_scene_catalog','story_decision_scenes','story_transition_rules'] LOOP
  EXECUTE format('GRANT SELECT ON dreamecho_world.%I TO dreamecho_branch_snapshot_gate',n);
  EXECUTE format('CREATE POLICY snapshot_gate_read ON dreamecho_world.%I FOR SELECT TO dreamecho_branch_snapshot_gate USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))',n);
 END LOOP;
END $tables$;
CREATE TABLE dreamecho_world.branch_snapshot_provenance(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 event_sequence dreamecho_identity.safe_counter NOT NULL,state_hash dreamecho_identity.digest NOT NULL,snapshot_captured_at timestamptz NOT NULL,captured_xid xid8 NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,captured_xid),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash) REFERENCES dreamecho_world.branch_fork_snapshots(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash)
);
ALTER TABLE dreamecho_world.branch_snapshot_provenance ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_world.branch_snapshot_provenance FORCE ROW LEVEL SECURITY;
CREATE POLICY snapshot_provenance_select ON dreamecho_world.branch_snapshot_provenance FOR SELECT TO dreamecho_branch_snapshot_gate USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY snapshot_provenance_insert ON dreamecho_world.branch_snapshot_provenance FOR INSERT TO dreamecho_branch_snapshot_gate WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_world.branch_snapshot_provenance FROM PUBLIC,dreamecho_core,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_world.branch_snapshot_provenance TO dreamecho_branch_snapshot_gate;
-- Core may inspect its exact scope's immutable witness, but cannot issue one.
GRANT SELECT ON dreamecho_world.branch_snapshot_provenance TO dreamecho_core;
CREATE POLICY snapshot_provenance_core_read ON dreamecho_world.branch_snapshot_provenance FOR SELECT TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.branch_snapshot_provenance FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

-- Exact 0056 14-table canonical JSON computation; does not change context.
CREATE FUNCTION dreamecho_world.snapshot_gate_body(t text,p text,r text,i text,b text) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE n text;rows_json jsonb;body jsonb='{}';
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false) THEN RAISE EXCEPTION 'Snapshot scope denied' USING ERRCODE='42501'; END IF;
 FOREACH n IN ARRAY ARRAY['runtime_scenes','runtime_characters','runtime_inventory','runtime_decisions','runtime_options','runtime_hotspots','runtime_rules','runtime_relationship_metrics','public_scene_catalog','private_scene_transition_rules','private_playtest_choice_bindings','story_scene_catalog','story_decision_scenes','story_transition_rules'] LOOP
  EXECUTE format('SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),''[]'') FROM dreamecho_world.%I x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)',n) INTO rows_json USING t,p,r,i,b;
  body=body||jsonb_build_object(n,rows_json);
 END LOOP;
 RETURN body;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_world.capture_branch_fork_snapshot(t text,p text,r text,i text,b text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE w dreamecho_world.branches%ROWTYPE;body jsonb;actual_hash text;snap dreamecho_world.branch_fork_snapshots%ROWTYPE;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false) THEN RAISE EXCEPTION 'Fork snapshot scope denied' USING ERRCODE='42501';END IF;
 SELECT * INTO w FROM dreamecho_world.branches x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b) FOR UPDATE;
 IF w.branch_id IS NULL THEN RAISE EXCEPTION 'Fork parent missing' USING ERRCODE='P0002';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_scenes x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)) THEN RETURN;END IF;
 body=dreamecho_world.snapshot_gate_body(t,p,r,i,b);
 actual_hash='sha256:'||encode(sha256(convert_to(body::text,'UTF8')),'hex');
 SELECT * INTO snap FROM dreamecho_world.branch_fork_snapshots x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_sequence)=(t,p,r,i,b,w.revision);
 IF FOUND THEN
  IF snap.state_hash<>actual_hash OR snap.runtime_state IS DISTINCT FROM body THEN RAISE EXCEPTION 'Existing current snapshot differs from actual World' USING ERRCODE='23514';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_world.branch_snapshot_provenance x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_sequence,x.state_hash,x.snapshot_captured_at)=(t,p,r,i,b,w.revision,snap.state_hash,snap.captured_at)) THEN
   RAISE EXCEPTION 'Existing snapshot has no protected provenance' USING ERRCODE='42501';
  END IF;
  RETURN;
 END IF;
 INSERT INTO dreamecho_world.branch_fork_snapshots(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash,runtime_state) VALUES(t,p,r,i,b,w.revision,actual_hash,body) RETURNING * INTO snap;
 INSERT INTO dreamecho_world.branch_snapshot_provenance(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash,snapshot_captured_at,captured_xid)
 VALUES(t,p,r,i,b,w.revision,actual_hash,snap.captured_at,pg_current_xact_id());
END $$;

-- Requeue on every relevant World row change as well as proof insertion; early
-- SET CONSTRAINTS cannot erase the later event. Never create a trusted proof here.
CREATE FUNCTION dreamecho_world.snapshot_gate_recheck() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE row_data jsonb;old_i text=current_setting('dreamecho.instance_id',true);old_b text=current_setting('dreamecho.branch_id',true);old_o text=current_setting('dreamecho.observer_id',true);w dreamecho_world.branches%ROWTYPE;proof record;body jsonb;
BEGIN
 row_data=CASE WHEN TG_OP='DELETE' THEN to_jsonb(OLD) ELSE to_jsonb(NEW) END;
 IF NOT coalesce(dreamecho_operations.context_matches(row_data->>'tenant_id',row_data->>'principal_id',row_data->>'region'),false) THEN RAISE EXCEPTION 'Snapshot recheck owner denied' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.instance_id',row_data->>'instance_id',true),set_config('dreamecho.branch_id',row_data->>'branch_id',true);
 FOR proof IN SELECT * FROM dreamecho_world.branch_snapshot_provenance x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.captured_xid)=(row_data->>'tenant_id',row_data->>'principal_id',row_data->>'region',row_data->>'instance_id',row_data->>'branch_id',pg_current_xact_id()) LOOP
  SELECT * INTO w FROM dreamecho_world.branches x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(proof.tenant_id,proof.principal_id,proof.region,proof.instance_id,proof.branch_id);
  body=dreamecho_world.snapshot_gate_body(proof.tenant_id,proof.principal_id,proof.region,proof.instance_id,proof.branch_id);
  IF w.branch_id IS NULL OR w.revision<>proof.event_sequence OR proof.state_hash<>'sha256:'||encode(sha256(convert_to(body::text,'UTF8')),'hex') THEN RAISE EXCEPTION 'Snapshot final World mismatch' USING ERRCODE='23514';END IF;
 END LOOP;
 PERFORM set_config('dreamecho.instance_id',coalesce(old_i,''),true),set_config('dreamecho.branch_id',coalesce(old_b,''),true),set_config('dreamecho.observer_id',coalesce(old_o,''),true);
 RETURN NULL;
EXCEPTION WHEN OTHERS THEN
 PERFORM set_config('dreamecho.instance_id',coalesce(old_i,''),true),set_config('dreamecho.branch_id',coalesce(old_b,''),true),set_config('dreamecho.observer_id',coalesce(old_o,''),true);
 RAISE;
END $$;
CREATE CONSTRAINT TRIGGER snapshot_provenance_final AFTER INSERT ON dreamecho_world.branch_snapshot_provenance DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.snapshot_gate_recheck();
DO $requeue$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['branches','runtime_scenes','runtime_characters','runtime_inventory','runtime_decisions','runtime_options','runtime_hotspots','runtime_rules','runtime_relationship_metrics','public_scene_catalog','private_scene_transition_rules','private_playtest_choice_bindings','story_scene_catalog','story_decision_scenes','story_transition_rules'] LOOP
  EXECUTE format('CREATE CONSTRAINT TRIGGER snapshot_world_final AFTER INSERT OR UPDATE OR DELETE ON dreamecho_world.%I DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.snapshot_gate_recheck()',n);
 END LOOP;
END $requeue$;
REVOKE ALL ON FUNCTION dreamecho_world.snapshot_gate_body(text,text,text,text,text),dreamecho_world.snapshot_gate_recheck() FROM PUBLIC,dreamecho_core,dreamecho_runtime;
REVOKE ALL ON FUNCTION dreamecho_world.capture_branch_fork_snapshot(text,text,text,text,text) FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_world.capture_branch_fork_snapshot(text,text,text,text,text) TO dreamecho_core;
-- PostgreSQL owner reassignment needs membership and temporary schema CREATE.
RESET ROLE;
GRANT dreamecho_branch_snapshot_gate TO dreamecho_migration_owner;
SET ROLE dreamecho_migration_owner;
GRANT CREATE ON SCHEMA dreamecho_world TO dreamecho_branch_snapshot_gate;
ALTER TABLE dreamecho_world.branch_snapshot_provenance OWNER TO dreamecho_branch_snapshot_gate;
ALTER FUNCTION dreamecho_world.snapshot_gate_body(text,text,text,text,text) OWNER TO dreamecho_branch_snapshot_gate;
ALTER FUNCTION dreamecho_world.snapshot_gate_recheck() OWNER TO dreamecho_branch_snapshot_gate;
ALTER FUNCTION dreamecho_world.capture_branch_fork_snapshot(text,text,text,text,text) OWNER TO dreamecho_branch_snapshot_gate;
REVOKE CREATE ON SCHEMA dreamecho_world FROM dreamecho_branch_snapshot_gate;
DO $catalog_guards$
DECLARE role_name text; table_name text;
BEGIN
 FOREACH role_name IN ARRAY ARRAY['dreamecho_core','dreamecho_runtime','dreamecho_job_discovery'] LOOP
  IF pg_has_role(role_name,'dreamecho_branch_snapshot_gate','MEMBER') THEN RAISE EXCEPTION 'service role reaches snapshot gate';END IF;
  FOREACH table_name IN ARRAY ARRAY['dreamecho_world.branch_fork_snapshots','dreamecho_world.branch_snapshot_provenance'] LOOP
   IF has_table_privilege(role_name,table_name,'INSERT') THEN RAISE EXCEPTION 'service role can insert protected snapshot evidence';END IF;
  END LOOP;
 END LOOP;
 IF has_schema_privilege('dreamecho_branch_snapshot_gate','dreamecho_world','CREATE') THEN RAISE EXCEPTION 'snapshot gate retained schema CREATE';END IF;
END $catalog_guards$;
RESET ROLE;
REVOKE dreamecho_branch_snapshot_gate FROM dreamecho_migration_owner;
DO $membership_final$
DECLARE gate oid;
BEGIN
 SELECT oid INTO gate FROM pg_roles WHERE rolname='dreamecho_branch_snapshot_gate';
 IF EXISTS(SELECT 1 FROM pg_auth_members WHERE roleid=gate OR member=gate) THEN RAISE EXCEPTION 'snapshot gate membership retained';END IF;
END $membership_final$;
