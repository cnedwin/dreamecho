-- D1 durable logical dispatch identity. Bodies remain in governed Memory only.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_operations.resource_locators
 ADD COLUMN accepted_session_epoch dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 ADD COLUMN admitted_at timestamptz NOT NULL DEFAULT transaction_timestamp();
CREATE TABLE dreamecho_operations.dispatch_bindings (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 dispatch_id dreamecho_identity.opaque_id NOT NULL,
 plan_revision dreamecho_identity.safe_counter NOT NULL CHECK(plan_revision=1),
 step_id dreamecho_identity.opaque_id NOT NULL CHECK(step_id ~ '^de_step_'),
 call_attempt dreamecho_identity.safe_counter NOT NULL CHECK(call_attempt=1),
 consumption_operation_id dreamecho_identity.opaque_id NOT NULL CHECK(consumption_operation_id ~ '^de_operation_'),
 manifest_hash dreamecho_identity.digest NOT NULL,
 context_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,plan_revision,step_id),
 UNIQUE(consumption_operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 REFERENCES dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
);
CREATE TABLE dreamecho_operations.dispatch_outcomes (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 dispatch_id dreamecho_identity.opaque_id NOT NULL,
 outcome text NOT NULL CHECK(outcome IN ('SUCCEEDED','FAILED','UNKNOWN')),
 response_hash dreamecho_identity.digest,
 CHECK(outcome='UNKNOWN' OR response_hash IS NOT NULL),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 REFERENCES dreamecho_operations.dispatch_bindings(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
);
DO $scope$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['dispatch_bindings','dispatch_outcomes'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY core_scope ON dreamecho_operations.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))',n);
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
  EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_operations.%I TO dreamecho_core',n);
 END LOOP;
END $scope$;
RESET ROLE;
