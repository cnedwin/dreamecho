-- All functions are SECURITY INVOKER with fixed search_path; no owner/BYPASSRLS escape.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_memory.manifests ADD COLUMN sealed boolean NOT NULL DEFAULT false;
ALTER TABLE dreamecho_interaction.commit_receipts ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,user_settlement_id) REFERENCES dreamecho_commerce.user_settlements(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,settlement_id);
ALTER TABLE dreamecho_commerce.reservations ADD UNIQUE(tenant_id,principal_id,region,reservation_id);
-- Principal-level aggregate metadata only: prevents invisible cross-branch holds from
-- being missed by a scoped reservation query. Nested reservation triggers alone write it.
CREATE TABLE dreamecho_commerce.account_holds (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 reservation_id dreamecho_identity.opaque_id NOT NULL,
 account_id dreamecho_identity.opaque_id NOT NULL,
 currency text NOT NULL,
 held_units dreamecho_commerce.credit_units NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,reservation_id),
 FOREIGN KEY(tenant_id,principal_id,region,reservation_id) REFERENCES dreamecho_commerce.reservations(tenant_id,principal_id,region,reservation_id),
 FOREIGN KEY(tenant_id,principal_id,region,account_id,currency) REFERENCES dreamecho_commerce.accounts(tenant_id,principal_id,region,account_id,currency)
);
ALTER TABLE dreamecho_interaction.turn_controls ADD CHECK(normal_call_limit<=4 AND extra_call_limit<=1);
ALTER TABLE dreamecho_operations.outbox ADD UNIQUE(run_id,sequence);
ALTER TABLE dreamecho_operations.dispatch_authorizations ADD UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,provider_call_id);
ALTER TABLE dreamecho_commerce.provider_usage_receipts ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,provider_call_id) REFERENCES dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,provider_call_id);
-- Headers and their complete balanced entry set are born in exactly one SQL transaction.
ALTER TABLE dreamecho_commerce.ledger_transactions ADD COLUMN creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id();
CREATE FUNCTION dreamecho_commerce.ledger_header_creation() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 NEW.creation_xid=pg_current_xact_id();
 RETURN NEW;
END $$;
CREATE TRIGGER ledger_header_creation BEFORE INSERT ON dreamecho_commerce.ledger_transactions FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.ledger_header_creation();
CREATE FUNCTION dreamecho_commerce.ledger_entry_creation() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.ledger_transactions t WHERE t.tenant_id=NEW.tenant_id AND t.principal_id=NEW.principal_id AND t.region=NEW.region AND t.transaction_id=NEW.transaction_id AND t.creation_xid=pg_current_xact_id()) THEN RAISE EXCEPTION 'A committed ledger transaction cannot accept later entries' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER ledger_entry_creation BEFORE INSERT ON dreamecho_commerce.ledger_entries FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.ledger_entry_creation();
CREATE FUNCTION dreamecho_memory.guard_source_lifecycle() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF (OLD.lifecycle='BLOCKED' AND NEW.lifecycle='ACTIVE') OR (OLD.lifecycle='ERASED' AND NEW.lifecycle<>'ERASED') THEN RAISE EXCEPTION 'Blocked or erased source cannot be reactivated' USING ERRCODE='23514'; END IF;
 IF TG_TABLE_NAME='account_sources' THEN
  IF NEW.lifecycle='ERASED' THEN NEW.private_body=NULL;
  ELSIF NEW.private_body IS DISTINCT FROM OLD.private_body THEN RAISE EXCEPTION 'Private source body may only be cleared by erasure' USING ERRCODE='23514'; END IF;
 ELSE
  IF NEW.deletion_epoch<OLD.deletion_epoch THEN RAISE EXCEPTION 'Source deletion epoch cannot regress' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER source_lifecycle_guard BEFORE UPDATE ON dreamecho_memory.sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_source_lifecycle();
CREATE FUNCTION dreamecho_commerce.guard_account_holds() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF pg_trigger_depth()<2 THEN RAISE EXCEPTION 'Account holds are maintained only by reservation triggers' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_holds_internal BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.account_holds FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_account_holds();
CREATE FUNCTION dreamecho_commerce.sync_account_hold() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO dreamecho_commerce.account_holds(tenant_id,principal_id,region,reservation_id,account_id,currency,held_units)
 VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.reservation_id,NEW.account_id,NEW.currency,NEW.held_units)
 ON CONFLICT(tenant_id,principal_id,region,reservation_id) DO UPDATE SET held_units=excluded.held_units;
 RETURN NEW;
END $$;
CREATE TRIGGER reservation_hold AFTER INSERT OR UPDATE ON dreamecho_commerce.reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.sync_account_hold();
CREATE FUNCTION dreamecho_commerce.lock_account() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM 1 FROM dreamecho_commerce.accounts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND account_id=NEW.account_id FOR UPDATE;
 RETURN NEW;
END $$;
CREATE TRIGGER ledger_account_lock BEFORE INSERT ON dreamecho_commerce.ledger_entries FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.lock_account();
CREATE TRIGGER reservation_account_lock BEFORE INSERT OR UPDATE ON dreamecho_commerce.reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.lock_account();
CREATE FUNCTION dreamecho_commerce.check_account() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE a dreamecho_commerce.accounts%ROWTYPE; balance numeric; holds numeric;
BEGIN
 SELECT * INTO a FROM dreamecho_commerce.accounts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND account_id=NEW.account_id FOR UPDATE;
 SELECT coalesce(sum(units),0) INTO balance FROM dreamecho_commerce.ledger_entries WHERE tenant_id=a.tenant_id AND principal_id=a.principal_id AND region=a.region AND account_id=a.account_id;
 SELECT coalesce(sum(held_units),0) INTO holds FROM dreamecho_commerce.account_holds WHERE tenant_id=a.tenant_id AND principal_id=a.principal_id AND region=a.region AND account_id=a.account_id;
 IF NOT a.allow_negative AND balance<holds THEN RAISE EXCEPTION 'Account available units would be negative' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER ledger_account_solvent AFTER INSERT ON dreamecho_commerce.ledger_entries DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.check_account();
CREATE CONSTRAINT TRIGGER reservation_account_solvent AFTER INSERT OR UPDATE ON dreamecho_commerce.reservations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.check_account();
CREATE FUNCTION dreamecho_commerce.check_ledger_balance() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE total numeric; entries bigint;
BEGIN
 PERFORM 1 FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND transaction_id=NEW.transaction_id FOR UPDATE;
 SELECT sum(units),count(*) INTO total,entries FROM dreamecho_commerce.ledger_entries WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND transaction_id=NEW.transaction_id;
 IF entries<2 OR total IS DISTINCT FROM 0::numeric THEN RAISE EXCEPTION 'Ledger transaction must have at least two balanced entries in one currency' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER ledger_header_balanced AFTER INSERT ON dreamecho_commerce.ledger_transactions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.check_ledger_balance();
CREATE CONSTRAINT TRIGGER ledger_entries_balanced AFTER INSERT ON dreamecho_commerce.ledger_entries DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.check_ledger_balance();
CREATE FUNCTION dreamecho_interaction.guard_control() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF OLD.business_outcome<>'OPEN' AND NEW.business_outcome<>OLD.business_outcome THEN RAISE EXCEPTION 'Terminal business outcome cannot be reopened or changed' USING ERRCODE='23514'; END IF;
 IF NEW.execution_fence<OLD.execution_fence OR NEW.authority_generation<OLD.authority_generation OR NEW.normal_calls_used<OLD.normal_calls_used OR NEW.extra_calls_used<OLD.extra_calls_used OR NEW.control_version<OLD.control_version THEN RAISE EXCEPTION 'Fences and consumed budgets cannot decrease' USING ERRCODE='23514'; END IF;
 IF NEW.normal_call_limit<>OLD.normal_call_limit OR NEW.extra_call_limit<>OLD.extra_call_limit THEN RAISE EXCEPTION 'D0 operation call limits are immutable' USING ERRCODE='23514'; END IF;
 NEW.control_version=OLD.control_version+1;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_control BEFORE UPDATE ON dreamecho_interaction.turn_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_interaction.guard_control();
CREATE FUNCTION dreamecho_interaction.guard_prepared() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_interaction.turn_controls%ROWTYPE;
BEGIN
 IF TG_OP='UPDATE' THEN
  IF OLD.status<>'PREPARED' AND NEW.status<>OLD.status THEN RAISE EXCEPTION 'Closed prepared identity cannot be reused' USING ERRCODE='23514'; END IF;
 ELSE
  SELECT * INTO c FROM dreamecho_interaction.turn_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id FOR UPDATE;
  IF c.business_outcome IS DISTINCT FROM 'OPEN' OR NEW.expected_fence<>c.execution_fence OR NEW.expected_authority_generation<>c.authority_generation OR NEW.status<>'PREPARED' THEN RAISE EXCEPTION 'Prepared candidate does not match current open control' USING ERRCODE='23514'; END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.manifests WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND manifest_id=NEW.source_manifest_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id AND sealed) THEN RAISE EXCEPTION 'Prepared candidate requires its sealed actual source manifest' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_prepared BEFORE INSERT OR UPDATE ON dreamecho_interaction.prepared_commits FOR EACH ROW EXECUTE FUNCTION dreamecho_interaction.guard_prepared();
CREATE FUNCTION dreamecho_interaction.guard_receipt() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE outcome text; fingerprint text; p dreamecho_interaction.prepared_commits%ROWTYPE;
BEGIN
 SELECT business_outcome INTO outcome FROM dreamecho_interaction.turn_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id FOR UPDATE;
 IF TG_TABLE_NAME='commit_receipts' THEN
  IF outcome='ABORTED' OR EXISTS(SELECT 1 FROM dreamecho_interaction.abort_decision_receipts WHERE turn_id=NEW.turn_id) THEN RAISE EXCEPTION 'Commit and abort receipts cannot coexist' USING ERRCODE='23514'; END IF;
  SELECT input_fingerprint INTO fingerprint FROM dreamecho_interaction.turns WHERE turn_id=NEW.turn_id;
  SELECT * INTO p FROM dreamecho_interaction.prepared_commits WHERE commit_attempt_id=NEW.commit_attempt_id;
  IF fingerprint IS DISTINCT FROM NEW.input_fingerprint OR p.proposal_digest IS DISTINCT FROM NEW.proposal_digest OR p.expected_authority_generation IS DISTINCT FROM NEW.authority_generation THEN RAISE EXCEPTION 'Receipt identity differs from immutable preparation' USING ERRCODE='23514'; END IF;
 ELSE
  IF outcome='COMMITTED' OR EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts WHERE turn_id=NEW.turn_id) THEN RAISE EXCEPTION 'Commit and abort receipts cannot coexist' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER commit_receipt_guard BEFORE INSERT ON dreamecho_interaction.commit_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_interaction.guard_receipt();
CREATE TRIGGER abort_receipt_guard BEFORE INSERT ON dreamecho_interaction.abort_decision_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_interaction.guard_receipt();
CREATE FUNCTION dreamecho_interaction.check_turn_closure() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_interaction.turn_controls%ROWTYPE; r dreamecho_interaction.runs%ROWTYPE; p dreamecho_interaction.prepared_commits%ROWTYPE; a dreamecho_interaction.abort_decision_receipts%ROWTYPE; cr dreamecho_interaction.commit_receipts%ROWTYPE; res dreamecho_commerce.reservations%ROWTYPE; current_revision bigint; occupied text;
BEGIN
 SELECT * INTO c FROM dreamecho_interaction.turn_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND turn_id=NEW.turn_id AND run_id=NEW.run_id FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Turn control is required' USING ERRCODE='23514'; END IF;
 SELECT * INTO r FROM dreamecho_interaction.runs WHERE turn_id=c.turn_id AND run_id=c.run_id;
 SELECT * INTO a FROM dreamecho_interaction.abort_decision_receipts WHERE turn_id=c.turn_id;
 SELECT * INTO cr FROM dreamecho_interaction.commit_receipts WHERE turn_id=c.turn_id;
 SELECT * INTO p FROM dreamecho_interaction.prepared_commits WHERE commit_attempt_id=c.active_commit_attempt_id;
 SELECT revision,active_turn_id INTO current_revision,occupied FROM dreamecho_world.branches WHERE tenant_id=c.tenant_id AND principal_id=c.principal_id AND region=c.region AND instance_id=c.instance_id AND branch_id=c.branch_id;
 IF a.turn_id IS NOT NULL AND cr.turn_id IS NOT NULL THEN RAISE EXCEPTION 'Conflicting terminal receipts' USING ERRCODE='23514'; END IF;
 IF c.business_outcome='OPEN' THEN
  IF EXISTS(SELECT 1 FROM dreamecho_world.events WHERE turn_id=c.turn_id) OR EXISTS(SELECT 1 FROM dreamecho_operations.outbox WHERE turn_id=c.turn_id AND event_type='dreamecho.world.event_committed.v1') OR a.turn_id IS NOT NULL OR cr.turn_id IS NOT NULL OR r.execution_status IN ('COMMITTED','FAILED','CONFLICTED','CANCELED','EXPIRED','REJECTED') THEN RAISE EXCEPTION 'Open turn cannot have terminal effects' USING ERRCODE='23514'; END IF;
  IF c.active_commit_attempt_id IS NOT NULL AND (p.status IS DISTINCT FROM 'PREPARED' OR p.expected_fence<>c.execution_fence OR p.expected_authority_generation<>c.authority_generation) THEN RAISE EXCEPTION 'Active prepared pointer does not match open control' USING ERRCODE='23514'; END IF;
  IF EXISTS(SELECT 1 FROM dreamecho_interaction.prepared_commits WHERE turn_id=c.turn_id AND status='PREPARED' AND commit_attempt_id IS DISTINCT FROM c.active_commit_attempt_id) THEN RAISE EXCEPTION 'Prepared row must be the active control pointer' USING ERRCODE='23514'; END IF;
 ELSIF c.business_outcome='ABORTED' THEN
  IF a.turn_id IS NULL OR cr.turn_id IS NOT NULL OR r.execution_status IS DISTINCT FROM a.reason OR a.closed_fence<>c.execution_fence OR occupied=c.turn_id OR (c.active_commit_attempt_id IS NOT NULL AND p.status IS DISTINCT FROM 'ABORTED') THEN RAISE EXCEPTION 'Abort outcome, receipt, fence, prepared, run and branch closure must be atomic' USING ERRCODE='23514'; END IF;
 ELSE
  IF cr.turn_id IS NULL OR a.turn_id IS NOT NULL OR r.execution_status<>'COMMITTED' OR p.status IS DISTINCT FROM 'COMMITTED' OR c.active_commit_attempt_id IS DISTINCT FROM cr.commit_attempt_id OR current_revision<cr.world_revision_after OR cr.world_revision_after<>p.expected_world_revision+1 OR p.expected_fence<>c.execution_fence OR p.expected_authority_generation<>c.authority_generation OR occupied=c.turn_id THEN RAISE EXCEPTION 'Commit outcome, receipt, prepared, run and branch revision must be atomic' USING ERRCODE='23514'; END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.user_settlements st WHERE st.turn_id=c.turn_id AND st.run_id=c.run_id AND st.settlement_id=cr.user_settlement_id AND st.captured_units=(SELECT coalesce(sum(captured_units),0) FROM dreamecho_commerce.reservations WHERE turn_id=c.turn_id) AND st.released_units=(SELECT coalesce(sum(released_units),0) FROM dreamecho_commerce.reservations WHERE turn_id=c.turn_id)) THEN RAISE EXCEPTION 'Commit requires exact typed user settlement even when free' USING ERRCODE='23514'; END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_world.events WHERE turn_id=c.turn_id AND world_revision=cr.world_revision_after) OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.outbox WHERE turn_id=c.turn_id AND event_type='dreamecho.world.event_committed.v1') THEN RAISE EXCEPTION 'Committed turn requires world event and transactional outbox' USING ERRCODE='23514'; END IF;
 END IF;
 FOR res IN SELECT * FROM dreamecho_commerce.reservations WHERE turn_id=c.turn_id LOOP
  IF c.business_outcome='OPEN' AND (res.held_units<>res.reserved_units OR res.captured_units<>0 OR res.released_units<>0) THEN RAISE EXCEPTION 'Unknown/open outcome cannot settle or release funds' USING ERRCODE='23514'; END IF;
  IF c.business_outcome<>'OPEN' AND res.held_units<>0 THEN RAISE EXCEPTION 'Known terminal outcome cannot retain held funds' USING ERRCODE='23514'; END IF;
  IF c.business_outcome='ABORTED' AND (res.captured_units<>0 OR res.released_units<>res.reserved_units) THEN RAISE EXCEPTION 'Aborted reservation must be released in full' USING ERRCODE='23514'; END IF;
  IF c.business_outcome='COMMITTED' AND res.captured_units>0 THEN
   IF res.capture_transaction_id IS NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.receipts s WHERE s.turn_id=c.turn_id AND s.reservation_id=res.reservation_id AND s.transaction_id=res.capture_transaction_id AND s.captured_units=res.captured_units AND s.receipt_id=cr.user_settlement_id) OR (SELECT coalesce(-sum(units),0) FROM dreamecho_commerce.ledger_entries WHERE tenant_id=res.tenant_id AND principal_id=res.principal_id AND region=res.region AND transaction_id=res.capture_transaction_id AND account_id=res.account_id)<>res.captured_units THEN RAISE EXCEPTION 'Capture must have exact stable settlement receipt and ledger debit' USING ERRCODE='23514'; END IF;
  END IF;
 END LOOP;
 RETURN NULL;
END $$;
DO $triggers$
DECLARE s text; n text;
BEGIN
 FOREACH s IN ARRAY ARRAY['interaction.turn_controls','interaction.runs','interaction.prepared_commits','interaction.commit_receipts','interaction.abort_decision_receipts','commerce.reservations','commerce.receipts','commerce.user_settlements','world.events','operations.outbox'] LOOP
  n=replace(s,'.','_');
  EXECUTE format('CREATE CONSTRAINT TRIGGER %I AFTER INSERT OR UPDATE ON dreamecho_%s DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_interaction.check_turn_closure()',n||'_closure',s);
 END LOOP;
END $triggers$;
CREATE FUNCTION dreamecho_operations.guard_dispatch() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_interaction.turn_controls%ROWTYPE; gate boolean;
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.status<>'AUTHORIZED' OR NEW.consumed_at IS NOT NULL THEN RAISE EXCEPTION 'Dispatch starts unconsumed' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF OLD.status='AUTHORIZED' THEN
  IF NEW.status<>'SENT' OR NEW.consumed_at IS NULL THEN RAISE EXCEPTION 'Dispatch must cross persistent send boundary exactly once' USING ERRCODE='23514'; END IF;
  SELECT ready AND proof_expires_at>clock_timestamp() INTO gate FROM dreamecho_operations.authority_continuity WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND generation=NEW.expected_authority_generation FOR SHARE;
  IF gate IS DISTINCT FROM true THEN RAISE EXCEPTION 'Current independent authority continuity proof is required' USING ERRCODE='23514'; END IF;
  SELECT generation_ready INTO gate FROM dreamecho_memory.governance_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id FOR SHARE;
  IF gate IS DISTINCT FROM true THEN RAISE EXCEPTION 'Current governance readiness is required' USING ERRCODE='23514'; END IF;
  PERFORM 1 FROM dreamecho_world.branches WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id FOR UPDATE;
  SELECT * INTO c FROM dreamecho_interaction.turn_controls WHERE turn_id=NEW.turn_id AND run_id=NEW.run_id FOR UPDATE;
  IF c.business_outcome IS DISTINCT FROM 'OPEN' OR c.execution_fence IS DISTINCT FROM NEW.expected_fence OR c.authority_generation IS DISTINCT FROM NEW.expected_authority_generation THEN RAISE EXCEPTION 'Stale/closed dispatch fence' USING ERRCODE='23514'; END IF;
  IF (NEW.budget_kind='NORMAL' AND c.normal_calls_used>=c.normal_call_limit) OR (NEW.budget_kind='EXTRA' AND c.extra_calls_used>=c.extra_call_limit) THEN RAISE EXCEPTION 'Original operation call budget exhausted' USING ERRCODE='23514'; END IF;
  UPDATE dreamecho_interaction.turn_controls SET normal_calls_used=normal_calls_used+CASE WHEN NEW.budget_kind='NORMAL' THEN 1 ELSE 0 END,extra_calls_used=extra_calls_used+CASE WHEN NEW.budget_kind='EXTRA' THEN 1 ELSE 0 END WHERE turn_id=c.turn_id;
 ELSE
  IF NEW.consumed_at IS DISTINCT FROM OLD.consumed_at OR NEW.status='AUTHORIZED' OR (OLD.status IN ('SUCCEEDED','FAILED') AND NEW.status<>OLD.status) OR NEW.status='SENT' AND OLD.status<>'SENT' THEN RAISE EXCEPTION 'Consumed dispatch cannot be reset or replayed' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER dispatch_guard BEFORE INSERT OR UPDATE ON dreamecho_operations.dispatch_authorizations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_dispatch();
CREATE FUNCTION dreamecho_operations.consume_dispatch(id text) RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE call_id text;
BEGIN
 UPDATE dreamecho_operations.dispatch_authorizations SET status='SENT',consumed_at=clock_timestamp() WHERE dispatch_id=id AND status='AUTHORIZED' RETURNING provider_call_id INTO call_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'Dispatch absent, unauthorized or already consumed' USING ERRCODE='23514'; END IF;
 RETURN call_id;
END $$;
CREATE FUNCTION dreamecho_memory.guard_dependency() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE cyclic boolean; n bigint; maxdepth integer;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN RAISE EXCEPTION 'D0 DAG writes require READ COMMITTED for post-lock validation' USING ERRCODE='23514'; END IF;
 PERFORM 1 FROM dreamecho_world.branches WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id FOR UPDATE;
 WITH RECURSIVE reach(id) AS (SELECT NEW.child_source_id::text UNION SELECT d.child_source_id::text FROM dreamecho_memory.dependencies d JOIN reach r ON d.parent_source_id=r.id WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region AND d.instance_id=NEW.instance_id AND d.branch_id=NEW.branch_id) SELECT EXISTS(SELECT 1 FROM reach WHERE id=NEW.parent_source_id) INTO cyclic;
 IF cyclic OR NEW.parent_source_id=NEW.child_source_id THEN RAISE EXCEPTION 'Source dependency cycle rejected' USING ERRCODE='23514'; END IF;
 SELECT count(*) INTO n FROM (SELECT parent_source_id::text FROM dreamecho_memory.dependencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id UNION SELECT child_source_id::text FROM dreamecho_memory.dependencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id UNION SELECT NEW.parent_source_id::text UNION SELECT NEW.child_source_id::text) nodes;
 IF n>256 THEN RAISE EXCEPTION 'D0 source DAG node budget exceeded' USING ERRCODE='23514'; END IF;
 SELECT count(*) INTO n FROM dreamecho_memory.dependencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 IF n>=1024 THEN RAISE EXCEPTION 'D0 source DAG edge budget exceeded' USING ERRCODE='23514'; END IF;
 SELECT count(*) INTO n FROM dreamecho_memory.dependencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND parent_source_id=NEW.parent_source_id;
 IF n>=32 THEN RAISE EXCEPTION 'D0 source DAG fanout budget exceeded' USING ERRCODE='23514'; END IF;
 WITH RECURSIVE edges AS MATERIALIZED(SELECT parent_source_id::text AS p,child_source_id::text AS c FROM dreamecho_memory.dependencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id UNION ALL SELECT NEW.parent_source_id::text,NEW.child_source_id::text), walk(id,depth) AS (SELECT c,1 FROM edges UNION SELECT e.c,w.depth+1 FROM walk w JOIN edges e ON e.p=w.id WHERE w.depth<33) SELECT coalesce(max(depth),0) INTO maxdepth FROM walk;
 IF maxdepth>32 THEN RAISE EXCEPTION 'D0 source DAG depth budget exceeded' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER dependency_dag BEFORE INSERT ON dreamecho_memory.dependencies FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_dependency();
CREATE FUNCTION dreamecho_memory.guard_manifest() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE is_sealed boolean;
BEGIN
 IF TG_TABLE_NAME='manifests' THEN
  IF OLD.sealed AND NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'Sealed manifest cannot change' USING ERRCODE='23514'; END IF;
 ELSE
  SELECT sealed INTO is_sealed FROM dreamecho_memory.manifests WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND manifest_id=NEW.manifest_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'Manifest does not exist in scope' USING ERRCODE='23503'; END IF;
  IF is_sealed THEN RAISE EXCEPTION 'Sealed actual source manifest membership cannot change' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER manifest_seal BEFORE UPDATE ON dreamecho_memory.manifests FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_manifest();
CREATE TRIGGER manifest_members BEFORE INSERT ON dreamecho_memory.manifest_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_manifest();
CREATE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id) AS (SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5)
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
$$;
CREATE FUNCTION dreamecho_memory.append_governance_journal() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_memory.governance_controls%ROWTYPE;
BEGIN
 SELECT * INTO g FROM dreamecho_memory.governance_controls WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id FOR UPDATE;
 IF NOT FOUND OR NEW.sequence<>g.journal_head+1 OR NEW.previous_digest<>g.journal_digest OR NEW.governance_epoch<=g.governance_epoch THEN RAISE EXCEPTION 'Governance journal must extend the locked current digest chain' USING ERRCODE='23514'; END IF;
 UPDATE dreamecho_memory.governance_controls SET journal_head=NEW.sequence,journal_digest=NEW.effect_digest,governance_epoch=NEW.governance_epoch,read_ready=false,generation_ready=false WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 RETURN NEW;
END $$;
CREATE TRIGGER governance_journal_chain BEFORE INSERT ON dreamecho_memory.governance_journal FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.append_governance_journal();
CREATE FUNCTION dreamecho_memory.guard_governance_control() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.governance_epoch<OLD.governance_epoch OR NEW.suppression_epoch<OLD.suppression_epoch OR NEW.journal_head<OLD.journal_head THEN RAISE EXCEPTION 'Governance controls cannot regress' USING ERRCODE='23514'; END IF;
 IF pg_trigger_depth()<2 AND (NEW.journal_head<>OLD.journal_head OR NEW.journal_digest<>OLD.journal_digest OR NEW.governance_epoch<>OLD.governance_epoch) THEN RAISE EXCEPTION 'Governance journal head is maintained by append-only journal' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER governance_control_guard BEFORE UPDATE ON dreamecho_memory.governance_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_governance_control();
CREATE FUNCTION dreamecho_commerce.guard_provider_usage() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF OLD.cost_state='KNOWN' AND NEW IS DISTINCT FROM OLD THEN RAISE EXCEPTION 'Known original provider receipt is immutable; record a dispute separately' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER provider_known_immutable BEFORE UPDATE ON dreamecho_commerce.provider_usage_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_provider_usage();
CREATE TRIGGER provider_identity BEFORE UPDATE OR DELETE ON dreamecho_commerce.provider_usage_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('cost_state','amount_units','no_further_cost','finality_evidence_hash');
-- Every row bearing tenant identity is forced through a non-owner policy.
DO $policies$
DECLARE x record; predicate text;
BEGIN
 FOR x IN SELECT n.nspname,c.relname,c.oid FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname LIKE 'dreamecho_%' AND c.relkind='r' LOOP
  predicate='dreamecho_operations.context_matches(tenant_id,principal_id,region)';
  IF EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid=x.oid AND attname='instance_id') THEN predicate=predicate||' AND dreamecho_operations.object_matches(instance_id,branch_id)'; END IF;
  -- instances have no branch: instance scope is mandatory; fixed below.
  IF x.relname='instances' THEN predicate='dreamecho_operations.context_matches(tenant_id,principal_id,region) AND instance_id=nullif(current_setting(''dreamecho.instance_id'',true),'''')'; END IF;
  IF EXISTS(SELECT 1 FROM pg_attribute WHERE attrelid=x.oid AND attname='observer_id') THEN predicate=predicate||' AND dreamecho_operations.observer_matches(observer_id)'; END IF;
  EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY',x.nspname,x.relname);
  EXECUTE format('ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY',x.nspname,x.relname);
  EXECUTE format('CREATE POLICY core_scope ON %I.%I TO dreamecho_core USING (%s) WITH CHECK (%s)',x.nspname,x.relname,predicate,predicate);
 END LOOP;
END $policies$;
CREATE POLICY source_current ON dreamecho_memory.sources AS RESTRICTIVE FOR SELECT TO dreamecho_core USING (lifecycle='ACTIVE' AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.tombstones t WHERE t.tenant_id=sources.tenant_id AND t.principal_id=sources.principal_id AND t.region=sources.region AND t.instance_id=sources.instance_id AND t.branch_id=sources.branch_id AND t.source_id=sources.source_id));
CREATE POLICY body_current ON dreamecho_memory.source_bodies AS RESTRICTIVE FOR SELECT TO dreamecho_core USING (dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id));
CREATE POLICY memory_current ON dreamecho_memory.records AS RESTRICTIVE FOR SELECT TO dreamecho_core USING (lifecycle='ACTIVE' AND dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id));
CREATE POLICY fact_current ON dreamecho_memory.profile_facts AS RESTRICTIVE FOR SELECT TO dreamecho_core USING (dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions s WHERE s.tenant_id=profile_facts.tenant_id AND s.principal_id=profile_facts.principal_id AND s.region=profile_facts.region AND s.instance_id=profile_facts.instance_id AND s.branch_id=profile_facts.branch_id AND s.active AND s.purpose=profile_facts.purpose AND (s.facet=profile_facts.facet OR s.facet='*')));
CREATE POLICY view_current ON dreamecho_memory.profile_views AS RESTRICTIVE FOR SELECT TO dreamecho_core USING (EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE g.tenant_id=profile_views.tenant_id AND g.principal_id=profile_views.principal_id AND g.region=profile_views.region AND g.instance_id=profile_views.instance_id AND g.branch_id=profile_views.branch_id AND g.read_ready AND g.learning_enabled AND g.suppression_epoch=profile_views.suppression_epoch) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions s WHERE s.tenant_id=profile_views.tenant_id AND s.principal_id=profile_views.principal_id AND s.region=profile_views.region AND s.instance_id=profile_views.instance_id AND s.branch_id=profile_views.branch_id AND s.active AND s.purpose=profile_views.purpose));
CREATE POLICY view_sources_current ON dreamecho_memory.profile_views AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_memory.manifests m WHERE m.tenant_id=profile_views.tenant_id AND m.principal_id=profile_views.principal_id AND m.region=profile_views.region AND m.instance_id=profile_views.instance_id AND m.branch_id=profile_views.branch_id AND m.manifest_id=profile_views.manifest_id AND m.sealed) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.manifest_sources ms WHERE ms.tenant_id=profile_views.tenant_id AND ms.principal_id=profile_views.principal_id AND ms.region=profile_views.region AND ms.instance_id=profile_views.instance_id AND ms.branch_id=profile_views.branch_id AND ms.manifest_id=profile_views.manifest_id AND ms.selection='SELECTED' AND NOT dreamecho_memory.source_readable(ms.tenant_id,ms.principal_id,ms.region,ms.instance_id,ms.branch_id,ms.source_id)));
-- Append-only facts and stable identity fields. Deleting mutable projections is separate.
DO $immutable$
DECLARE name text;
BEGIN
 FOREACH name IN ARRAY ARRAY['interaction.turns','interaction.commit_intents','interaction.commit_receipts','interaction.abort_decision_receipts','interaction.attempts','world.events','world.observations','commerce.ledger_transactions','commerce.ledger_entries','commerce.receipts','commerce.user_settlements','commerce.refunds','memory.dependencies','memory.manifest_sources','memory.governance_journal','content.versions','content.publications','content.publication_proofs','content.playtest_reports','operations.reconciliation_decisions','operations.operation_receipts','operations.consumer_receipts','operations.outbox'] LOOP
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_%s FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',name);
 END LOOP;
END $immutable$;
CREATE TRIGGER prepared_identity BEFORE UPDATE OR DELETE ON dreamecho_interaction.prepared_commits FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('status');
CREATE TRIGGER control_identity BEFORE UPDATE OR DELETE ON dreamecho_interaction.turn_controls FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('business_outcome','authority_generation','execution_fence','control_version','active_commit_attempt_id','normal_calls_used','extra_calls_used');
CREATE TRIGGER run_identity BEFORE UPDATE OR DELETE ON dreamecho_interaction.runs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('execution_status','plan_revision');
CREATE TRIGGER reservation_identity BEFORE UPDATE OR DELETE ON dreamecho_commerce.reservations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('held_units','captured_units','released_units','capture_transaction_id');
CREATE TRIGGER account_identity BEFORE UPDATE OR DELETE ON dreamecho_commerce.accounts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE TRIGGER dispatch_identity BEFORE UPDATE OR DELETE ON dreamecho_operations.dispatch_authorizations FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('status','consumed_at');
CREATE TRIGGER branch_lineage BEFORE UPDATE OR DELETE ON dreamecho_world.branches FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('revision','active_turn_id');
CREATE TRIGGER source_identity BEFORE UPDATE OR DELETE ON dreamecho_memory.sources FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('lifecycle','deletion_epoch');
CREATE TRIGGER manifest_identity BEFORE UPDATE OR DELETE ON dreamecho_memory.manifests FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('sealed');
CREATE TRIGGER tombstone_identity BEFORE UPDATE OR DELETE ON dreamecho_memory.tombstones FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('physical_state');
-- No public function execution or schema access. Runtime is intentionally absent.
DO $grants$
DECLARE name text;
BEGIN
 FOREACH name IN ARRAY ARRAY['identity','content','world','interaction','memory','commerce','asset','operations'] LOOP
  EXECUTE format('REVOKE ALL ON SCHEMA dreamecho_%I FROM PUBLIC,dreamecho_runtime',name);
  EXECUTE format('GRANT USAGE ON SCHEMA dreamecho_%I TO dreamecho_core',name);
  EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA dreamecho_%I FROM PUBLIC,dreamecho_runtime',name);
  EXECUTE format('REVOKE EXECUTE ON ALL FUNCTIONS IN SCHEMA dreamecho_%I FROM PUBLIC,dreamecho_runtime',name);
  EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA dreamecho_%I TO dreamecho_core',name);
  EXECUTE format('GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA dreamecho_%I TO dreamecho_core',name);
 END LOOP;
END $grants$;
RESET ROLE;
