//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"github.com/jackc/pgx/v5/pgconn"
)

// A failed dispatch lookup is not evidence that the original was never sent.
// Revoke a real fixture privilege rather than replace the store or database.
func TestAuthorCapabilityDispatchLookupFailureCannotRegrantOrClose(t *testing.T) {
	authorCapabilityInitialWithOptions(t, true, authorInitialOptions{playerPrice: "7", beforeExecute: func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, _ *core.AuthorCapabilityInitialService, _ *core.AuthorExecutionCapability, locator domain.AuthorExecutionLocator) {
		ctx := context.Background()
		admin := reg.execution.admin
		snapshot := func() string {
			t.Helper()
			var raw string
			err := admin.QueryRow(ctx, `SELECT jsonb_build_object(
'task',(SELECT to_jsonb(t) FROM dreamecho_operations.author_execution_tasks t WHERE tenant_id=$1 AND operation_id=$2),
'funding',(SELECT to_jsonb(r) FROM dreamecho_commerce.account_money_reservations r WHERE tenant_id=$1 AND operation_id=$2),
'controls',(SELECT to_jsonb(c) FROM dreamecho_commerce.performance_operation_controls c WHERE tenant_id=$1 AND operation_id=$2),
'exclusions',(SELECT count(*) FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1 AND operation_id=$2),
'terminals',(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2),
'dispatches',(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
'followOn',(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2))::text`, locator.Scope.TenantID, locator.OperationID).Scan(&raw)
			if err != nil {
				t.Fatal("read original fixture", err)
			}
			return raw
		}
		before := snapshot()
		var allowed bool
		if err := admin.QueryRow(ctx, `SELECT has_table_privilege('dreamecho_core','dreamecho_operations.capability_execution_dispatches','SELECT')`).Scan(&allowed); err != nil || !allowed {
			t.Fatal("expected original lookup privilege", allowed, err)
		}
		if _, err := admin.Exec(ctx, `REVOKE SELECT ON dreamecho_operations.capability_execution_dispatches FROM dreamecho_core`); err != nil {
			t.Fatal("inject real lookup failure", err)
		}
		restore := func() {
			t.Helper()
			if _, err := admin.Exec(ctx, `GRANT SELECT ON dreamecho_operations.capability_execution_dispatches TO dreamecho_core`); err != nil {
				t.Fatal("restore original lookup privilege", err)
			}
		}
		defer restore()
		for attempt := 0; attempt < 2; attempt++ {
			claim, err := execution.Claim(ctx, locator)
			var sqlError *pgconn.PgError
			if err == nil || !errors.As(err, &sqlError) || sqlError.Code != "42501" || claim.Knowledge != domain.KnownNotCommitted || claim.Capability != nil {
				t.Fatalf("failed lookup fabricated recovery: knowledge=%v capability=%v err=%v", claim.Knowledge, claim.Capability != nil, err)
			}
			if after := snapshot(); after != before {
				t.Fatal("failed lookup changed the original operation or funding")
			}
		}
		restore()
		claim, err := execution.Claim(ctx, locator)
		if err != nil || claim.Knowledge != domain.Committed || claim.Disposition != "busy" || claim.Capability != nil || snapshot() != before {
			t.Fatal("restored lookup failed to preserve live original claim", claim.Knowledge, claim.Disposition, err)
		}
	}})
}

func TestAuthorCapabilityUndispatchedExpiredClaimMayHandoffOnce(t *testing.T) {
	authorCapabilityInitialWithOptions(t, false, authorInitialOptions{playerPrice: "7", leaseDuration: 2 * time.Second, beforeExecute: func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, initial *core.AuthorCapabilityInitialService, original *core.AuthorExecutionCapability, locator domain.AuthorExecutionLocator) {
		ctx := context.Background()
		admin := reg.execution.admin
		var claimID, fundingBefore, frozenBefore string
		var epoch uint64
		var until time.Time
		frozen := `jsonb_build_object('admission',j.admission_hash,'binding',j.admission_request_fingerprint,'task',j.task_hash,'context',j.context_hash,'configuration',j.configuration_hash,'deadline',j.deadline_at,'worker',j.worker_id,'assignment',j.assignment_id,'writer',j.writer_id,'sourceRecipe',j.context_recipe_json,'configurationBody',j.configuration_json)::text`
		if err := admin.QueryRow(ctx, `SELECT j.claim_id,j.lease_epoch,j.lease_until,(SELECT to_jsonb(r)::text FROM dreamecho_commerce.account_money_reservations r WHERE r.tenant_id=j.tenant_id AND r.operation_id=j.operation_id),`+frozen+` FROM dreamecho_operations.author_execution_tasks j WHERE j.tenant_id=$1 AND j.operation_id=$2`, locator.Scope.TenantID, locator.OperationID).Scan(&claimID, &epoch, &until, &fundingBefore, &frozenBefore); err != nil {
			t.Fatal("read live original claim", err)
		}
		if delay := time.Until(until.Add(25 * time.Millisecond)); delay > 0 {
			time.Sleep(delay)
		}
		next, err := execution.Claim(ctx, locator)
		if err != nil || next.Knowledge != domain.Committed || next.Disposition != "claimed" || next.Capability == nil || next.Task.ClaimID == claimID || next.Task.LeaseEpoch != epoch+1 {
			t.Fatal("actual undispatched claim could not hand off", next.Knowledge, next.Disposition, err)
		}
		repeat, err := execution.Claim(ctx, locator)
		if err != nil || repeat.Knowledge != domain.Committed || repeat.Disposition != "busy" || repeat.Capability != nil || repeat.Task.ClaimID != next.Task.ClaimID || repeat.Task.LeaseEpoch != next.Task.LeaseEpoch {
			t.Fatal("handoff repeated or changed original", repeat.Knowledge, repeat.Disposition, err)
		}
		stale, err := initial.Initial(ctx, original)
		if err == nil || stale.Consumed || stale.Result.Terminal != nil {
			t.Fatal("stale claim consumed after handoff", stale.Consumed, err)
		}
		var fundingAfter, frozenAfter string
		var handoffs, dispatches, followOns, terminals int
		if err = admin.QueryRow(ctx, `SELECT (SELECT to_jsonb(r)::text FROM dreamecho_commerce.account_money_reservations r WHERE r.tenant_id=j.tenant_id AND r.operation_id=j.operation_id),`+frozen+`,
(SELECT count(*) FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1 AND operation_id=$2 AND exclusion_kind='CLAIM_HANDOFF'),
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2)
FROM dreamecho_operations.author_execution_tasks j WHERE j.tenant_id=$1 AND j.operation_id=$2`, locator.Scope.TenantID, locator.OperationID).Scan(&fundingAfter, &frozenAfter, &handoffs, &dispatches, &followOns, &terminals); err != nil || fundingAfter != fundingBefore || frozenAfter != frozenBefore || handoffs != 1 || dispatches != 0 || followOns != 0 || terminals != 0 {
			t.Fatal("handoff changed frozen procurement/funding or fabricated dispatch", handoffs, dispatches, followOns, terminals, err)
		}
	}})
}
