//go:build integration

package postgres_test

import (
	"context"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

// UNKNOWN by itself is not a terminal. A later actual Core control-lock barrier
// can prove this business turn did not commit, close its fence and atomically
// refund the user. Supplier transport uncertainty is retained independently.
func TestCoreTextRouteUnknownOriginalBarrierRefundsCustomerWithoutErasingSupplierUncertainty(t *testing.T) {
	f, c, v := textNativeBase(t)
	vendor, calls := textHTTPVendor(t, true)
	runtime := textPythonRuntime(t, v, vendor.URL)
	worker := textRouteWorker(t, f, c, v, runtime)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || claim.Capability == nil {
		t.Fatal("claim", err)
	}
	result, err := worker.ExecuteClaim(context.Background(), claim.Capability)
	if err == nil || result.Knowledge != core.Reconciling || calls.Load() != 1 {
		t.Fatal("actual provider reply loss did not leave one UNKNOWN original", err)
	}
	before, err := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if err != nil || before.Snapshot.BusinessOutcome != "OPEN" || before.Snapshot.HeldUnits != 25 || before.Snapshot.Receipt != nil || before.Snapshot.AbortReceipt != nil {
		t.Fatal("UNKNOWN falsely marked terminal", err)
	}
	// This API reacquires actual authority, governance, branch and exclusive turn
	// locks, re-reads the original receipt, excludes the prior fence, then calls
	// Commerce.AbortRelease and closes the job in that same PostgreSQL UOW.
	closed, err := f.service.ResolveCommitOutcome(context.Background(), f.scope, f.abortCommand(c))
	if err != nil || closed.Knowledge != core.Committed || closed.Snapshot.BusinessOutcome != "ABORTED" || closed.Snapshot.AbortReceipt == nil || closed.Snapshot.Receipt != nil || closed.Snapshot.HeldUnits != 0 || closed.Snapshot.ReleasedUnits != 25 || closed.Snapshot.CapturedUnits != 0 || closed.Snapshot.Fence != before.Snapshot.Fence+1 {
		t.Fatalf("barrier did not atomically refund original: %+v %v", closed.Snapshot, err)
	}
	replay, err := f.service.ResolveCommitOutcome(context.Background(), f.scope, f.abortCommand(c))
	if err != nil || replay.Snapshot.AbortReceipt == nil || *replay.Snapshot.AbortReceipt != *closed.Snapshot.AbortReceipt {
		t.Fatal("barrier replay changed original abort", err)
	}
	terminal, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || terminal.Capability != nil || terminal.Disposition != "terminal" || calls.Load() != 1 {
		t.Fatal("terminal closure minted another provider call", err)
	}
	f.tx(func(ctx context.Context) error {
		wallet, err := f.config.Commerce.Wallet(ctx, commerce.Scope(f.scope), "CREDIT")
		if err != nil {
			return err
		}
		if wallet.Balance != 100 || wallet.Held != 0 || wallet.Available != 100 {
			t.Fatalf("user funds remained held after negative-proof terminal: %+v", wallet)
		}
		tx, _ := platform.Session(ctx)
		var dispatches, unknowns, aborts, commits, settlements, jobs int
		err = tx.QueryRow(ctx, `SELECT (SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1),(SELECT count(*)FROM dreamecho_operations.dispatch_outcomes WHERE turn_id=$1 AND outcome='UNKNOWN'),(SELECT count(*)FROM dreamecho_interaction.abort_decision_receipts WHERE turn_id=$1),(SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE turn_id=$1),(SELECT count(*)FROM dreamecho_operations.jobs WHERE turn_id=$1 AND state='DONE')`, c.Identity.TurnID).Scan(&dispatches, &unknowns, &aborts, &commits, &settlements, &jobs)
		if err == nil && (dispatches != 1 || unknowns != 1 || aborts != 1 || commits != 0 || settlements != 0 || jobs != 1) {
			t.Fatalf("supplier evidence or terminal accounting changed: %d/%d/%d/%d/%d/%d", dispatches, unknowns, aborts, commits, settlements, jobs)
		}
		return err
	})
	if calls.Load() != 1 {
		t.Fatal("read-only recovery or refund re-executed supplier")
	}
}
