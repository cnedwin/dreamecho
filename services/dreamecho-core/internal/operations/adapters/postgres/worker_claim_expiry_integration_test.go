//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	identity "dreamecho.local/core/internal/identity/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

// The observer supplies a real backend PID only. The actual transaction,
// callback, row locks and COMMIT remain the production PostgreSQL UoW.
type claimExpiryObservedUnitOfWork struct {
	inner   ports.UnitOfWork
	backend chan int
}

func (u claimExpiryObservedUnitOfWork) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	return u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, err := platform.Session(txctx)
		if err != nil {
			return err
		}
		var pid int
		if err = tx.QueryRow(txctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
			return err
		}
		select {
		case u.backend <- pid:
		default:
		}
		return fn(txctx)
	})
}

func TestWorkerClaimRechecksMembershipAfterBranchLockWait(t *testing.T) {
	f, c, validator := nativeBase(t)
	manager, err := platform.NewManager(f.pool, platform.Options{LockTimeout: 4 * time.Second, StatementTimeout: 6 * time.Second, TransactionTimeout: 8 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	observed := claimExpiryObservedUnitOfWork{inner: adapter.NewUnitOfWork(manager), backend: make(chan int, 1)}
	runtime := &countedRuntime{inner: realPythonRuntime(t, validator)}
	makeWorker := actualWorkerFactory(t, f, c, runtime, validator, observed)
	worker := makeWorker("membership-expired-during-claim", 60*time.Second)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	var validUntil time.Time
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '1200 milliseconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='PLAYER' RETURNING valid_until`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&validUntil)
	})
	locker, err := f.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer locker.Rollback(context.Background())
	var branch string
	if err = locker.QueryRow(context.Background(), `SELECT branch_id FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 FOR UPDATE`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID).Scan(&branch); err != nil {
		t.Fatal(err)
	}
	var lockerPID int
	if err = locker.QueryRow(context.Background(), `SELECT pg_backend_pid()`).Scan(&lockerPID); err != nil {
		t.Fatal(err)
	}
	type completion struct {
		result core.WorkerClaimResult
		err    error
	}
	done := make(chan completion, 1)
	go func() {
		result, err := worker.ClaimUndispatchedJob(context.Background(), locator)
		done <- completion{result, err}
	}()
	var backend int
	select {
	case backend = <-observed.backend:
	case <-time.After(3 * time.Second):
		t.Fatal("actual claim transaction did not start")
	}
	blocked := false
	setupDeadline := time.Now().Add(time.Second)
	for time.Now().Before(setupDeadline) {
		if err = f.pool.QueryRow(context.Background(), `SELECT $2=ANY(pg_blocking_pids($1))`, backend, lockerPID).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !blocked {
		t.Fatal("claim did not pass initial membership authorization and wait for the actual branch row")
	}
	var beforeExpiry bool
	if err = f.pool.QueryRow(context.Background(), `SELECT clock_timestamp()<$1`, validUntil).Scan(&beforeExpiry); err != nil || !beforeExpiry {
		t.Fatalf("initial membership was not valid at the observed branch wait: %v", err)
	}
	var expired bool
	for !expired {
		if err = f.pool.QueryRow(context.Background(), `SELECT clock_timestamp()>$1::timestamptz+interval '30 milliseconds'`, validUntil).Scan(&expired); err != nil {
			t.Fatal(err)
		}
		if !expired {
			time.Sleep(5 * time.Millisecond)
		}
	}
	if err = locker.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	var completed completion
	select {
	case completed = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("claim did not finish after branch unlock")
	}
	job, inspectErr := worker.InspectJobClaim(context.Background(), locator, "")
	original, originalErr := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if !errors.Is(completed.err, identity.ErrUnauthorized) || completed.result.Capability != nil || completed.result.Knowledge != core.KnownNotCommitted || inspectErr != nil || job.State != "PENDING" || job.LeaseGeneration != 0 || job.Fence != 1 || runtime.calls.Load() != 0 || originalErr != nil || original.Snapshot.HeldUnits != 25 || original.Snapshot.CapturedUnits != 0 || original.Snapshot.ReleasedUnits != 0 {
		t.Fatalf("expired membership persisted a claim or changed funds: result=%+v err=%v job=%+v inspect=%v original=%+v originalErr=%v calls=%d", completed.result, completed.err, job, inspectErr, original, originalErr, runtime.calls.Load())
	}
}
