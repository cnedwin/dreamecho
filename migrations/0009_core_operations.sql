-- D1 owner-scoped discovery contains identities only, never private bodies.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.resource_locators (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 resource_id dreamecho_identity.opaque_id NOT NULL,
 resource_kind text NOT NULL CHECK(resource_kind IN ('RUN','TURN','OPERATION')),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,
 commit_key dreamecho_identity.opaque_id NOT NULL,
 input_fingerprint dreamecho_identity.digest NOT NULL,
 CHECK((resource_kind='RUN' AND resource_id=run_id) OR (resource_kind='TURN' AND resource_id=turn_id) OR (resource_kind='OPERATION' AND resource_id=operation_id)),
 PRIMARY KEY(tenant_id,principal_id,region,resource_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
);
ALTER TABLE dreamecho_operations.resource_locators ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.resource_locators FORCE ROW LEVEL SECURITY;
CREATE POLICY owner_scope ON dreamecho_operations.resource_locators TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.resource_locators FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
REVOKE ALL ON dreamecho_operations.resource_locators FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_operations.resource_locators TO dreamecho_core;
CREATE TABLE dreamecho_operations.prepared_source_refs (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 commit_attempt_id dreamecho_identity.opaque_id NOT NULL CHECK(commit_attempt_id ~ '^de_commitattempt_'),
 candidate_id dreamecho_identity.opaque_id NOT NULL CHECK(candidate_id ~ '^de_candidate_'),
 source_id dreamecho_identity.opaque_id NOT NULL CHECK(source_id ~ '^de_source_'),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id) REFERENCES dreamecho_interaction.prepared_commits(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id)
);
ALTER TABLE dreamecho_operations.prepared_source_refs ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.prepared_source_refs FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_operations.prepared_source_refs TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.prepared_source_refs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
REVOKE ALL ON dreamecho_operations.prepared_source_refs FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_operations.prepared_source_refs TO dreamecho_core;
RESET ROLE;
