SET ROLE dreamecho_migration_owner;
-- An originating client message can identify only one original turn globally
-- for an account, including retries routed to a different region or branch.
CREATE UNIQUE INDEX original_client_message ON dreamecho_interaction.turns(tenant_id,principal_id,operation_type,client_message_id) WHERE client_message_id IS NOT NULL;
CREATE TABLE dreamecho_operations.cancellation_claims(
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_'),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL,
 admitted_at timestamptz NOT NULL DEFAULT transaction_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,idempotency_key),
 UNIQUE(tenant_id,principal_id,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) REFERENCES dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
);
ALTER TABLE dreamecho_operations.cancellation_claims ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.cancellation_claims FORCE ROW LEVEL SECURITY;
CREATE POLICY current_owner ON dreamecho_operations.cancellation_claims TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.cancellation_claims FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
REVOKE ALL ON dreamecho_operations.cancellation_claims FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_operations.cancellation_claims TO dreamecho_core;
RESET ROLE;
