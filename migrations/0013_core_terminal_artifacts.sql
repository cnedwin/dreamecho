-- Immutable bodyless presentation references survive source erasure.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_interaction.commit_receipts ADD UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,receipt_id);
ALTER TABLE dreamecho_interaction.abort_decision_receipts ADD UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,abort_decision_id);
ALTER TABLE dreamecho_world.events ADD UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id);
CREATE TABLE dreamecho_operations.terminal_artifacts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 instance_id dreamecho_identity.opaque_id NOT NULL,
 branch_id dreamecho_identity.opaque_id NOT NULL,
 turn_id dreamecho_identity.opaque_id NOT NULL,
 run_id dreamecho_identity.opaque_id NOT NULL,
 kind text NOT NULL CHECK(kind IN ('COMMITTED','ABORTED')),
 receipt_id dreamecho_identity.opaque_id,
 abort_decision_id dreamecho_identity.opaque_id,
 plan_id dreamecho_identity.opaque_id CHECK(plan_id ~ '^de_plan_'),
 delivery_id dreamecho_identity.opaque_id CHECK(delivery_id ~ '^de_delivery_'),
 result_source_id dreamecho_identity.opaque_id,
 event_id dreamecho_identity.opaque_id,
 source_manifest_hash dreamecho_identity.digest,
 occurred_at timestamptz NOT NULL,
 CHECK((kind='COMMITTED' AND receipt_id IS NOT NULL AND abort_decision_id IS NULL AND plan_id IS NOT NULL AND delivery_id IS NOT NULL AND result_source_id IS NOT NULL AND event_id IS NOT NULL AND source_manifest_hash IS NOT NULL) OR (kind='ABORTED' AND abort_decision_id IS NOT NULL AND receipt_id IS NULL AND plan_id IS NULL AND delivery_id IS NULL AND result_source_id IS NULL AND event_id IS NULL AND source_manifest_hash IS NULL)),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,receipt_id) REFERENCES dreamecho_interaction.commit_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,receipt_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,abort_decision_id) REFERENCES dreamecho_interaction.abort_decision_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,abort_decision_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id) REFERENCES dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,event_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,result_source_id) REFERENCES dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id)
);
ALTER TABLE dreamecho_operations.terminal_artifacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.terminal_artifacts FORCE ROW LEVEL SECURITY;
CREATE POLICY core_scope ON dreamecho_operations.terminal_artifacts TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))
 WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.terminal_artifacts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
REVOKE ALL ON dreamecho_operations.terminal_artifacts FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_operations.terminal_artifacts TO dreamecho_core;
CREATE FUNCTION dreamecho_operations.check_terminal_artifact() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE actual_at timestamptz; actual_source text; actual_hash text;
BEGIN
 IF NEW.kind='COMMITTED' THEN
  SELECT c.occurred_at,c.result_source_id,e.source_manifest_hash INTO actual_at,actual_source,actual_hash
  FROM dreamecho_interaction.commit_receipts c JOIN dreamecho_interaction.prepared_evidence e
   ON e.tenant_id=c.tenant_id AND e.principal_id=c.principal_id AND e.region=c.region AND e.instance_id=c.instance_id AND e.branch_id=c.branch_id AND e.turn_id=c.turn_id AND e.run_id=c.run_id AND e.commit_attempt_id=c.commit_attempt_id
  WHERE c.tenant_id=NEW.tenant_id AND c.principal_id=NEW.principal_id AND c.region=NEW.region AND c.instance_id=NEW.instance_id AND c.branch_id=NEW.branch_id AND c.turn_id=NEW.turn_id AND c.run_id=NEW.run_id AND c.receipt_id=NEW.receipt_id;
  IF actual_at IS DISTINCT FROM NEW.occurred_at OR actual_source IS DISTINCT FROM NEW.result_source_id OR actual_hash IS DISTINCT FROM NEW.source_manifest_hash OR NEW.plan_id IS DISTINCT FROM replace(NEW.receipt_id::text,'de_receipt_','de_plan_') OR NEW.delivery_id IS DISTINCT FROM replace(NEW.receipt_id::text,'de_receipt_','de_delivery_') THEN RAISE EXCEPTION 'Terminal artifact must match the original receipt' USING ERRCODE='23514'; END IF;
 ELSE
  SELECT a.occurred_at INTO actual_at FROM dreamecho_interaction.abort_decision_receipts a WHERE a.tenant_id=NEW.tenant_id AND a.principal_id=NEW.principal_id AND a.region=NEW.region AND a.instance_id=NEW.instance_id AND a.branch_id=NEW.branch_id AND a.turn_id=NEW.turn_id AND a.run_id=NEW.run_id AND a.abort_decision_id=NEW.abort_decision_id;
  IF actual_at IS DISTINCT FROM NEW.occurred_at THEN RAISE EXCEPTION 'Terminal timestamp must match the original abort receipt' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER original_receipt_match BEFORE INSERT ON dreamecho_operations.terminal_artifacts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.check_terminal_artifact();
RESET ROLE;
