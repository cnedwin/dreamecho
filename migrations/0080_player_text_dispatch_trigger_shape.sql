-- Access OLD.consumed_at only for the dispatch-authorizations UPDATE row type.
-- Preserve the deferred same-transaction once-only binding and all scope guards.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_operations.close_player_text_dispatch()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d dreamecho_operations.dispatch_authorizations%ROWTYPE;b dreamecho_operations.player_text_dispatch_bindings%ROWTYPE;l dreamecho_operations.dispatch_bindings%ROWTYPE;
BEGIN
 IF(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id))IS NOT TRUE THEN RAISE EXCEPTION 'Exact original dispatch scope must remain visible through COMMIT' USING ERRCODE='42501';END IF;
 IF TG_TABLE_NAME='dispatch_authorizations'AND TG_OP='UPDATE'THEN
  IF OLD.consumed_at IS NOT NULL THEN RETURN NEW;END IF;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.player_turn_admissions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id))THEN RETURN NEW;END IF;
 SELECT * INTO d FROM dreamecho_operations.dispatch_authorizations a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.dispatch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id);
 SELECT * INTO b FROM dreamecho_operations.player_text_dispatch_bindings a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.dispatch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id);
 SELECT * INTO l FROM dreamecho_operations.dispatch_bindings a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id,a.dispatch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id,NEW.dispatch_id);
 IF d.dispatch_id IS NULL OR b.dispatch_id IS NULL OR l.dispatch_id IS NULL OR d.consumed_at IS NULL OR d.status='AUTHORIZED'
 OR b.creation_xid IS DISTINCT FROM pg_current_xact_id()
 OR(d.provider_call_id,d.request_hash,d.route_hash,d.step_id,d.call_attempt,d.budget_kind,d.expected_fence,d.expected_authority_generation)IS DISTINCT FROM(b.provider_call_id,b.request_hash,b.factory_route_hash,b.step_id,1::bigint,'NORMAL'::text,b.expected_fence,b.expected_authority_generation)
 OR(l.step_id,l.call_attempt,l.consumption_operation_id)IS DISTINCT FROM(b.step_id,1::bigint,b.consumption_operation_id)
 THEN RAISE EXCEPTION 'Retail TEXT dispatch requires exact same-transaction physical binding and actual one-shot consumption' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;

RESET ROLE;
