//go:build integration

package postgres_test

import (
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"fmt"
	"sync/atomic"
	"testing"
)

type countedRuntime struct {
	inner core.RuntimeInvoker
	calls atomic.Uint64
}

// Only the acknowledgement is lost: the callback and actual PostgreSQL COMMIT
// execute normally. The separate platform TCP test exercises real wire loss.
type unknownAfterPreparedCommit struct {
	inner    ports.UnitOfWork
	fixture  *fixture
	identity core.Identity
	fired    atomic.Bool
}

func (u *unknownAfterPreparedCommit) Within(ctx context.Context, scope domain.Scope, callback func(context.Context) error) (domain.Knowledge, error) {
	var prepared bool
	err := u.fixture.pool.QueryRow(ctx, "SELECT business_outcome='OPEN' AND active_commit_attempt_id IS NOT NULL FROM dreamecho_interaction.turn_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7", scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, u.identity.TurnID, u.identity.RunID).Scan(&prepared)
	if err != nil {
		return domain.KnownNotCommitted, err
	}
	knowledge, err := u.inner.Within(ctx, scope, callback)
	if prepared && knowledge == domain.Committed && err == nil && u.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, fmt.Errorf("test acknowledgement lost after actual prepared COMMIT")
	}
	return knowledge, err
}

func TestNativeEngineUnknownCommitRetainsOriginalClosedLineageAndSettlement(t *testing.T) {
	f, c, validator := nativeBase(t)
	unknown := &unknownAfterPreparedCommit{inner: f.config.UnitOfWork, fixture: f, identity: c.Identity}
	f.config.UnitOfWork = unknown
	f.service = core.New(f.config)
	runtime := &countedRuntime{inner: realPythonRuntime(t, validator)}
	engine := newNativeEngine(t, f, runtime, validator)
	result, err := engine.Process(context.Background(), f.scope, c.Identity)
	if err == nil || result.Knowledge != core.Reconciling || !unknown.fired.Load() || runtime.calls.Load() != 2 {
		t.Fatalf("unknown acknowledgement was collapsed: calls=%d %+v %v", runtime.calls.Load(), result, err)
	}
	original, err := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if err != nil || original.Snapshot.Receipt == nil || original.Snapshot.CapturedUnits != 25 || original.Snapshot.HeldUnits != 0 || original.Snapshot.AbortReceipt != nil {
		t.Fatalf("original committed accounting proof lost: %+v %v", original, err)
	}
	f.tx(func(ctx context.Context) error {
		plan, err := f.config.Memory.InspectLineage(ctx, memory.Scope(f.scope), memory.LineagePlanIdentity{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, CommitKey: c.Identity.CommitKey, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1})
		if err == nil && plan.State != "COMMITTED" {
			t.Fatalf("unknown reply reopened or leaked capacity: %+v", plan)
		}
		return err
	})
	replay, err := engine.Process(context.Background(), f.scope, c.Identity)
	if err != nil || replay.Snapshot.Receipt == nil || *replay.Snapshot.Receipt != *original.Snapshot.Receipt || runtime.calls.Load() != 2 {
		t.Fatalf("inspection replay changed original or repurchased: calls=%d %+v %v", runtime.calls.Load(), replay, err)
	}
}

func (r *countedRuntime) Execute(ctx context.Context, permit *core.DispatchPermit) (core.RuntimeExecution, error) {
	r.calls.Add(1)
	return r.inner.Execute(ctx, permit)
}

// A balanced tree reaches the node boundary without hitting depth or fanout.
// Every source and dependency is persisted through the real memory facade.
func seedLineageTree(t *testing.T, f *fixture, count int) {
	t.Helper()
	ids := make([]string, count)
	for start := 0; start < count; start += 24 {
		end := min(start+24, count)
		f.tx(func(ctx context.Context) error {
			for i := start; i < end; i++ {
				ids[i] = f.id("source", fmt.Sprintf("bounded-lineage-%d", i))
				body := fmt.Sprintf("Original bounded lineage fixture %d", i)
				if _, err := f.config.Memory.CreateInputSource(ctx, memory.Scope(f.scope), memory.InputSource{SourceID: ids[i], Kind: "message", Text: body, BodyHash: digest(body)}); err != nil {
					return err
				}
			}
			return nil
		})
	}
	for start := 1; start < count; start += 24 {
		end := min(start+24, count)
		f.tx(func(ctx context.Context) error {
			for i := start; i < end; i++ {
				if err := f.config.Memory.AddDependency(ctx, memory.Scope(f.scope), ids[(i-1)/2], ids[i]); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

func TestNativeEngineRejectsDeliveryCapacityBeforeAnyProviderCall(t *testing.T) {
	f, c, validator := nativeBase(t)
	seedLineageTree(t, f, 254)
	runtime := &countedRuntime{inner: realPythonRuntime(t, validator)}
	engine := newNativeEngine(t, f, runtime, validator)
	result, err := engine.Process(context.Background(), f.scope, c.Identity)
	if runtime.calls.Load() != 0 {
		t.Fatalf("capacity was discovered after %d real Runtime calls", runtime.calls.Load())
	}
	if err == nil || result.Knowledge != core.Committed || result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.ReleasedUnits != 25 || result.Snapshot.HeldUnits != 0 || result.Snapshot.CapturedUnits != 0 {
		t.Fatalf("known pre-dispatch rejection did not refund atomically: %+v %v", result, err)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var calls, events, commits int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1", c.Identity.TurnID).Scan(&calls); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_world.events WHERE turn_id=$1", c.Identity.TurnID).Scan(&events); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1", c.Identity.TurnID).Scan(&commits); err != nil {
			return err
		}
		if calls != 0 || events != 0 || commits != 0 {
			t.Fatalf("pre-dispatch rejection purchased or committed: %d/%d/%d", calls, events, commits)
		}
		return nil
	})
}

func TestNativeEngineMaterializesExactlyReservedNodeBoundary(t *testing.T) {
	f, c, validator := nativeBase(t)
	seedLineageTree(t, f, 253)
	runtime := &countedRuntime{inner: realPythonRuntime(t, validator)}
	result, err := newNativeEngine(t, f, runtime, validator).Process(context.Background(), f.scope, c.Identity)
	if err != nil || runtime.calls.Load() != 2 || result.Snapshot.Receipt == nil || result.Snapshot.CapturedUnits != 25 || result.Snapshot.HeldUnits != 0 {
		t.Fatalf("exactly admissible graph did not commit: calls=%d %+v %v", runtime.calls.Load(), result, err)
	}
	f.tx(func(ctx context.Context) error {
		plan, err := f.config.Memory.InspectLineage(ctx, memory.Scope(f.scope), memory.LineagePlanIdentity{TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, CommitKey: c.Identity.CommitKey, Fence: 1, AuthorityGeneration: 1, PlanRevision: 1})
		if err != nil {
			return err
		}
		if plan.State != "COMMITTED" {
			t.Fatalf("committed graph left active capacity: %+v", plan)
		}
		tx, _ := platform.Session(ctx)
		var nodes int
		err = tx.QueryRow(ctx, `SELECT count(*) FROM (
		 SELECT parent_source_id FROM dreamecho_memory.dependencies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5
		 UNION SELECT child_source_id FROM dreamecho_memory.dependencies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5
		) graph`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID).Scan(&nodes)
		if err == nil && nodes != 256 {
			t.Fatalf("actual lineage nodes=%d, expected 256", nodes)
		}
		return err
	})
}
