-- D1 interaction-owned typed metadata. Private input/candidate/result bodies
-- remain governed Memory sources; no request or candidate JSON is copied here.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_interaction.turns ADD CONSTRAINT canonical_client_message_id
 CHECK(client_message_id IS NULL OR client_message_id ~ '^de_clientmsg_');
CREATE TABLE dreamecho_interaction.turn_admissions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE CHECK(operation_id ~ '^de_operation_'),
 expected_revision dreamecho_identity.safe_counter NOT NULL,
 accepted_revision dreamecho_identity.safe_counter NOT NULL,
 quote_id dreamecho_identity.opaque_id CHECK(quote_id ~ '^de_quote_'),
 accepted_units dreamecho_commerce.credit_units NOT NULL,
 input_source_id dreamecho_identity.opaque_id CHECK(input_source_id ~ '^de_source_'),
 locale text NOT NULL CHECK(length(locale)<=64 AND locale ~ '^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$'),
 CHECK(expected_revision=accepted_revision),
 CHECK(accepted_units=0 OR quote_id IS NOT NULL),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,quote_id) REFERENCES dreamecho_commerce.action_quotes(tenant_id,principal_id,region,instance_id,branch_id,quote_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,input_source_id) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id)
);
CREATE TABLE dreamecho_interaction.prepared_evidence (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 commit_attempt_id dreamecho_identity.opaque_id NOT NULL,
 candidate_content_hash dreamecho_identity.digest NOT NULL,
 source_manifest_hash dreamecho_identity.digest NOT NULL,
 context_receipt_id dreamecho_identity.opaque_id NOT NULL CHECK(context_receipt_id ~ '^de_context_'),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id) REFERENCES dreamecho_interaction.prepared_commits(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_attempt_id)
);
CREATE TABLE dreamecho_interaction.commit_evidence (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 captured_units dreamecho_commerce.credit_units NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.commit_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
);
CREATE TABLE dreamecho_interaction.abort_evidence (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 decision_id dreamecho_identity.opaque_id NOT NULL UNIQUE CHECK(decision_id ~ '^de_decision_'),
 authority_evidence_hash dreamecho_identity.digest NOT NULL,
 previous_fence dreamecho_identity.safe_counter NOT NULL,
 control_version dreamecho_identity.safe_counter NOT NULL,
 released_units dreamecho_commerce.credit_units NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.abort_decision_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
);
DO $tables$
DECLARE name text;
BEGIN
 FOREACH name IN ARRAY ARRAY['turn_admissions','prepared_evidence','commit_evidence','abort_evidence'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_interaction.%I ENABLE ROW LEVEL SECURITY',name);
  EXECUTE format('ALTER TABLE dreamecho_interaction.%I FORCE ROW LEVEL SECURITY',name);
  EXECUTE format('CREATE POLICY core_scope ON dreamecho_interaction.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))',name);
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_interaction.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',name);
  EXECUTE format('REVOKE ALL ON dreamecho_interaction.%I FROM PUBLIC,dreamecho_runtime',name);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_interaction.%I TO dreamecho_core',name);
 END LOOP;
END $tables$;
RESET ROLE;
