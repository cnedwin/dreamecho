//go:build integration

package postgres_test

import (
	"context"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func actualWorkerFactory(t *testing.T, f *fixture, c core.AcceptCommand, runtime core.RuntimeInvoker, validator *wire.Validator, base ports.UnitOfWork) func(string, time.Duration) *core.WorkerService {
	t.Helper()
	_, login := routeWorkerJob(t, f, c)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active) VALUES($1,$2,$3,$4,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.SessionEpoch)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'PLAYER',1,clock_timestamp()+interval '30 minutes')`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "worker"))
		return err
	})
	discovery := adapter.NewWorkerDiscovery(workerLoginPool(t, f, login))
	return func(label string, duration time.Duration) *core.WorkerService {
		worker, err := core.NewWorkerService(core.WorkerServiceConfig{Coordinator: f.service, BaseUnitOfWork: base, Identity: identity.NewService(nil, identityDB.NewMembershipReader()), Discovery: discovery, WorkerID: f.id("worker", label), LeaseDuration: duration, Engine: func(coordinator *core.Service) (*core.TurnEngine, error) {
			copy := *f
			copy.service = coordinator
			return newNativeEngine(t, &copy, runtime, validator), nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		return worker
	}
}

type lateKnownRuntime struct {
	inner  core.RuntimeInvoker
	cancel context.CancelFunc
}

func (r lateKnownRuntime) Execute(ctx context.Context, permit *core.DispatchPermit) (core.RuntimeExecution, error) {
	result, err := r.inner.Execute(ctx, permit)
	// Actual HTTP generation has already completed; only its return to the Core
	// coordinator is delayed beyond the original lease and caller lifetime.
	time.Sleep(1100 * time.Millisecond)
	r.cancel()
	return result, err
}

func TestWorkerLateSupplierEvidenceSurvivesLeaseAndCallerExpiryWithoutReexecution(t *testing.T) {
	f, c, validator := nativeBase(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runtime := &countedRuntime{inner: lateKnownRuntime{inner: realPythonRuntime(t, validator), cancel: cancel}}
	makeWorker := actualWorkerFactory(t, f, c, runtime, validator, f.config.UnitOfWork)
	worker := makeWorker("late-original-outcome", time.Second)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || claim.Capability == nil {
		t.Fatalf("claim %+v %v", claim, err)
	}
	result, err := worker.ExecuteClaim(ctx, claim.Capability)
	if err == nil || result.Knowledge != core.Reconciling || runtime.calls.Load() != 1 {
		t.Fatalf("expired original executed again: calls=%d %+v %v", runtime.calls.Load(), result, err)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var outcomes int
		err := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_operations.dispatch_outcomes WHERE turn_id=$1 AND run_id=$2 AND outcome='SUCCEEDED' AND response_hash IS NOT NULL", c.Identity.TurnID, c.Identity.RunID).Scan(&outcomes)
		if err == nil && outcomes != 1 {
			t.Fatalf("late actual supplier outcome was dropped: %d", outcomes)
		}
		return err
	})
	httpFixture := realHTTPUsingExistingIdentity(t, f, c.SessionEpoch)
	response := httpFixture.call(http.MethodGet, "/api/dreamecho/v1/runs/"+c.Identity.RunID, "", "")
	var run struct{ Status, CommitStatus string }
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &run) != nil || run.Status != "reconciling" || run.CommitStatus != "reconciling" {
		t.Fatalf("expired consumed run was advertised executable: %d %s", response.Code, response.Body.String())
	}
	recovery, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || recovery.Disposition != "reconciling" || recovery.Capability != nil || runtime.calls.Load() != 1 {
		t.Fatalf("consumed lease bought a new run %+v %v", recovery, err)
	}
	original, err := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if err != nil || original.Snapshot.BusinessOutcome != "OPEN" || original.Snapshot.HeldUnits != 25 || original.Snapshot.CapturedUnits != 0 || original.Snapshot.AbortReceipt != nil {
		t.Fatalf("late evidence invented a business terminal %+v %v", original, err)
	}
}

func TestWorkerExpiredUnsentClaimResumesOriginalWithRealActorsAndOneSettlement(t *testing.T) {
	f, c, validator := nativeBase(t)
	runtime := &countedRuntime{inner: realPythonRuntime(t, validator)}
	makeWorker := actualWorkerFactory(t, f, c, runtime, validator, f.config.UnitOfWork)
	first := makeWorker("before-restart", time.Second)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	claim, err := first.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || claim.Capability == nil || claim.Job.Fence != 1 {
		t.Fatalf("first claim %+v %v", claim, err)
	}
	time.Sleep(1100 * time.Millisecond)
	second := makeWorker("after-restart", 60*time.Second)
	jobs, err := second.DiscoverPendingJobs(context.Background(), 8)
	if err != nil || len(jobs) != 1 || jobs[0] != locator {
		t.Fatalf("durable discovery %+v %v", jobs, err)
	}
	resumed, err := second.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || resumed.Capability == nil || resumed.Job.Fence != 2 || resumed.Job.LeaseGeneration != 2 {
		t.Fatalf("original lease recovery %+v %v", resumed, err)
	}
	if _, err = first.ExecuteClaim(context.Background(), claim.Capability); err == nil || runtime.calls.Load() != 0 {
		t.Fatal("expired worker retained dispatch authority", err)
	}
	result, err := second.ExecuteClaim(context.Background(), resumed.Capability)
	if err != nil || result.Snapshot.Receipt == nil || result.Snapshot.HeldUnits != 0 || result.Snapshot.CapturedUnits != 25 || runtime.calls.Load() != 2 {
		t.Fatalf("real recovered execution calls=%d %+v %v", runtime.calls.Load(), result, err)
	}
	job, err := second.InspectJobClaim(context.Background(), locator, resumed.Job.ClaimID)
	if err != nil || job.State != "DONE" || job.Fence != 2 {
		t.Fatalf("job did not close with original receipt %+v %v", job, err)
	}
	if _, err = second.ExecuteClaim(context.Background(), resumed.Capability); err == nil || runtime.calls.Load() != 2 {
		t.Fatal("execution capability replayed original purchase", err)
	}
}

func TestWorkerLostClaimAcknowledgementMintsNoExecutionCapability(t *testing.T) {
	f, c, validator := nativeBase(t)
	runtime := &countedRuntime{inner: realPythonRuntime(t, validator)}
	enabled := true
	base := responseUnknown{f.config.UnitOfWork, &enabled}
	makeWorker := actualWorkerFactory(t, f, c, runtime, validator, base)
	worker := makeWorker("lost-claim-reply", 60*time.Second)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err == nil || claim.Knowledge != core.Reconciling || claim.Capability != nil {
		t.Fatalf("unknown claim response authorized execution %+v %v", claim, err)
	}
	enabled = false // The connection is readable again; no execution is replayed.
	job, err := worker.InspectJobClaim(context.Background(), locator, claim.Job.ClaimID)
	if err != nil || job.State != "LEASED" || job.LeaseGeneration != 1 || runtime.calls.Load() != 0 {
		t.Fatalf("original claim could not be inspected %+v %v", job, err)
	}
	busy, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || busy.Capability != nil || busy.Disposition != "busy" || runtime.calls.Load() != 0 {
		t.Fatalf("lost claim reply created second executor %+v %v", busy, err)
	}
	original, err := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if err != nil || original.Snapshot.HeldUnits != 25 || original.Snapshot.CapturedUnits != 0 || original.Snapshot.BusinessOutcome != "OPEN" {
		t.Fatalf("unknown claim altered original reservation %+v %v", original, err)
	}
}

func TestWorkerExhaustionClosesOriginalAndRefundsInDeadLetterTransaction(t *testing.T) {
	f, c, validator := nativeBase(t)
	runtime := &countedRuntime{inner: realPythonRuntime(t, validator)}
	makeWorker := actualWorkerFactory(t, f, c, runtime, validator, f.config.UnitOfWork)
	worker := makeWorker("exhausted-before-send", time.Second)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	var claim core.WorkerClaimResult
	for n := 0; n < 4; n++ {
		if n > 0 {
			time.Sleep(1100 * time.Millisecond)
		}
		var err error
		claim, err = worker.ClaimUndispatchedJob(context.Background(), locator)
		if err != nil || claim.Capability == nil || claim.Job.RetryCount != uint64(n) {
			t.Fatalf("lease attempt %d: %+v %v", n, claim, err)
		}
	}
	busy, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || busy.Disposition != "busy" || busy.Capability != nil {
		t.Fatalf("last valid lease was treated as exhausted: %+v %v", busy, err)
	}
	if _, err = worker.CloseUndispatchedDeadLetter(context.Background(), locator); err == nil {
		t.Fatal("live last attempt was refunded before it expired")
	}
	time.Sleep(1100 * time.Millisecond)
	// Revocation removes execution authority; it must not prevent an assigned
	// service from closing a proved zero-send, exhausted original and refunding it.
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_identity.session_controls SET authorization_version=authorization_version+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
		return err
	})
	exhausted, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || exhausted.Disposition != "exhausted" || exhausted.Capability != nil {
		t.Fatalf("retry budget did not stop execution %+v %v", exhausted, err)
	}
	result, err := worker.CloseUndispatchedDeadLetter(context.Background(), locator)
	if err != nil || result.Knowledge != core.Committed || result.Snapshot.AbortReceipt == nil || result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.ReleasedUnits != 25 || result.Snapshot.HeldUnits != 0 || runtime.calls.Load() != 0 {
		t.Fatalf("dead-letter refund not atomic: calls=%d %+v %v", runtime.calls.Load(), result, err)
	}
	job, err := worker.InspectJobClaim(context.Background(), locator, claim.Job.ClaimID)
	if err != nil || job.State != "DEAD_LETTER" || job.LastErrorCode != "DREAMECHO_JOB_RETRIES_EXHAUSTED" {
		t.Fatalf("original did not persist dead-letter with refund %+v %v", job, err)
	}
	replay, err := worker.CloseUndispatchedDeadLetter(context.Background(), locator)
	if err != nil || replay.Snapshot.AbortReceipt == nil || *replay.Snapshot.AbortReceipt != *result.Snapshot.AbortReceipt || runtime.calls.Load() != 0 {
		t.Fatal("dead-letter replay changed original accounting", err)
	}
}

func TestWorkerDeadLetterCannotReadAnotherServiceTerminalReceipt(t *testing.T) {
	f, c, validator := nativeBase(t)
	runtime := &countedRuntime{inner: realPythonRuntime(t, validator)}
	makeWorker := actualWorkerFactory(t, f, c, runtime, validator, f.config.UnitOfWork)
	serviceA := makeWorker("service-a", 60*time.Second)
	foreign := newScopedFixture(t, true, "service-b")
	other := foreign.command("foreign-terminal")
	foreign.accept(other)
	_, otherLogin := routeWorkerJob(t, foreign, other)
	workerLoginPool(t, foreign, otherLogin)
	closed, err := foreign.service.Abort(context.Background(), foreign.scope, foreign.abortCommand(other))
	if err != nil || closed.Snapshot.AbortReceipt == nil {
		t.Fatal("foreign terminal fixture", err)
	}
	locator := core.WorkerLocator{Scope: foreign.scope, Identity: domain.Identity(other.Identity), JobID: other.JobID}
	leaked, inspectErr := serviceA.InspectJobClaim(context.Background(), locator, "")
	if inspectErr == nil || leaked.JobID != "" || leaked.Scope.TenantID != "" || leaked.Identity.TurnID != "" {
		t.Fatalf("foreign job metadata escaped through error: %+v %v", leaked, inspectErr)
	}
	denied, err := serviceA.CloseUndispatchedDeadLetter(context.Background(), locator)
	if err == nil || denied.Snapshot.AbortReceipt != nil || denied.Snapshot.Receipt != nil || denied.Snapshot.BusinessOutcome != "" {
		t.Fatalf("foreign terminal receipt escaped service scope: %+v %v", denied, err)
	}
	own, err := f.service.Abort(context.Background(), f.scope, f.abortCommand(c))
	if err != nil || own.Snapshot.AbortReceipt == nil {
		t.Fatal("own terminal fixture", err)
	}
	wrongJob := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: f.id("job", "missing")}
	denied, err = serviceA.CloseUndispatchedDeadLetter(context.Background(), wrongJob)
	if err == nil || denied.Snapshot.AbortReceipt != nil || denied.Snapshot.BusinessOutcome != "" {
		t.Fatalf("terminal early return ignored original job identity: %+v %v", denied, err)
	}
}

type pausedFirstRuntime struct {
	inner           core.RuntimeInvoker
	entered, resume chan struct{}
	first           atomic.Bool
}

func (r *pausedFirstRuntime) Execute(ctx context.Context, permit *core.DispatchPermit) (core.RuntimeExecution, error) {
	if r.first.CompareAndSwap(false, true) {
		close(r.entered)
		select {
		case <-r.resume:
		case <-ctx.Done():
			return core.RuntimeExecution{}, ctx.Err()
		}
	}
	return r.inner.Execute(ctx, permit)
}

func TestWorkerStaleDiscoveryCandidateCannotInterruptLiveSentExecution(t *testing.T) {
	f, c, validator := nativeBase(t)
	paused := &pausedFirstRuntime{inner: realPythonRuntime(t, validator), entered: make(chan struct{}), resume: make(chan struct{})}
	runtime := &countedRuntime{inner: paused}
	makeWorker := actualWorkerFactory(t, f, c, runtime, validator, f.config.UnitOfWork)
	first, rival := makeWorker("active-winner", 60*time.Second), makeWorker("stale-discovery", 60*time.Second)
	jobs, err := rival.DiscoverPendingJobs(context.Background(), 8)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("original discovery %+v %v", jobs, err)
	}
	claim, err := first.ClaimUndispatchedJob(context.Background(), jobs[0])
	if err != nil || claim.Capability == nil {
		t.Fatalf("first claim %+v %v", claim, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan engineCompletion, 1)
	go func() { r, e := first.ExecuteClaim(ctx, claim.Capability); done <- engineCompletion{r, e} }()
	select {
	case <-paused.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("original did not cross persistent send boundary")
	}
	competing, competingErr := rival.ClaimUndispatchedJob(context.Background(), jobs[0])
	close(paused.resume)
	var winner engineCompletion
	select {
	case winner = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("original failed to finish")
	}
	if competingErr != nil || competing.Disposition != "busy" || competing.Capability != nil {
		t.Fatalf("stale candidate changed a live lease: %+v %v", competing, competingErr)
	}
	if winner.err != nil || winner.result.Snapshot.Receipt == nil || winner.result.Snapshot.CapturedUnits != 25 || runtime.calls.Load() != 2 {
		t.Fatalf("live original was interrupted calls=%d %+v %v", runtime.calls.Load(), winner.result, winner.err)
	}
}

func TestWorkerRevocationDuringActualCallPreservesEvidenceAndStopsNextActor(t *testing.T) {
	for _, kind := range []string{"account-version", "session-logout", "service-regrant"} {
		t.Run(kind, func(t *testing.T) {
			f, c, validator := nativeBase(t)
			paused := &pausedFirstRuntime{inner: realPythonRuntime(t, validator), entered: make(chan struct{}), resume: make(chan struct{})}
			runtime := &countedRuntime{inner: paused}
			worker := actualWorkerFactory(t, f, c, runtime, validator, f.config.UnitOfWork)("revoke-during-call", 60*time.Second)
			locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
			claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
			if err != nil || claim.Capability == nil {
				t.Fatalf("claim %+v %v", claim, err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan engineCompletion, 1)
			go func() { r, e := worker.ExecuteClaim(ctx, claim.Capability); done <- engineCompletion{r, e} }()
			select {
			case <-paused.entered:
			case <-time.After(5 * time.Second):
				t.Fatal("original did not consume its durable dispatch")
			}
			f.tx(func(txctx context.Context) error {
				tx, _ := platform.Session(txctx)
				switch kind {
				case "account-version":
					if _, err := tx.Exec(txctx, `UPDATE dreamecho_identity.session_controls SET authorization_version=authorization_version+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); err != nil {
						return err
					}
					_, err := tx.Exec(txctx, `UPDATE dreamecho_identity.memberships SET authorization_version=authorization_version+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
					return err
				case "session-logout":
					_, err := tx.Exec(txctx, `UPDATE dreamecho_identity.session_controls SET session_epoch=session_epoch+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
					return err
				default:
					if _, err := tx.Exec(txctx, `UPDATE dreamecho_operations.worker_services SET active=false WHERE service_login=$1`, claim.Job.ServiceLogin); err != nil {
						return err
					}
					_, err := tx.Exec(txctx, `UPDATE dreamecho_operations.worker_services SET active=true WHERE service_login=$1`, claim.Job.ServiceLogin)
					return err
				}
			})
			close(paused.resume)
			select {
			case outcome := <-done:
				if outcome.err == nil || outcome.result.Knowledge != core.Reconciling || runtime.calls.Load() != 1 {
					t.Fatalf("revocation allowed another actor or business terminal: calls=%d %+v %v", runtime.calls.Load(), outcome.result, outcome.err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("revoked original did not settle its local knowledge")
			}
			f.tx(func(txctx context.Context) error {
				tx, _ := platform.Session(txctx)
				var known int
				err := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_operations.dispatch_outcomes WHERE turn_id=$1 AND outcome='SUCCEEDED' AND response_hash IS NOT NULL`, c.Identity.TurnID).Scan(&known)
				if err == nil && known != 1 {
					t.Fatalf("revocation erased supplier evidence: %d", known)
				}
				return err
			})
			original, err := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
			if err != nil || original.Snapshot.BusinessOutcome != "OPEN" || original.Snapshot.HeldUnits != 25 || original.Snapshot.CapturedUnits != 0 || original.Snapshot.AbortReceipt != nil {
				t.Fatalf("revocation invented refund or capture: %+v %v", original, err)
			}
			if _, err := worker.RenewJobLease(context.Background(), claim.Capability); err == nil {
				t.Fatal("revoked original lease was renewed")
			}
		})
	}
}
