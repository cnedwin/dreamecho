//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func routeWorkerJob(t *testing.T, f *fixture, c core.AcceptCommand) (ports.WorkerStore, string) {
	t.Helper()
	store := adapter.NewStore()
	login := "dreamecho_w_" + digest(t.Name() + f.pool.Config().ConnConfig.Database + f.scope.PrincipalID)[7:23]
	f.tx(func(ctx context.Context) error {
		if err := store.InitializeDevelopmentWorkerService(ctx, login, f.scope.Region, true); err != nil {
			return err
		}
		return store.AssignJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID, login, 1)
	})
	return store, login
}

func lockWorkerControls(ctx context.Context, f *fixture, c core.AcceptCommand) (interaction.ControlSnapshot, error) {
	if _, err := f.config.Store.Authority(ctx, f.scope, true); err != nil {
		return interaction.ControlSnapshot{}, err
	}
	if _, err := f.config.Memory.LockGovernanceMetadata(ctx, memory.Scope(f.scope)); err != nil {
		return interaction.ControlSnapshot{}, err
	}
	if _, err := f.config.World.LockBranch(ctx, world.Scope(f.scope)); err != nil {
		return interaction.ControlSnapshot{}, err
	}
	turn, err := f.config.Interaction.LockTurn(ctx, interaction.Scope(f.scope), c.Identity)
	if err != nil {
		return turn, err
	}
	return turn, nil
}
func lockWorkerJob(ctx context.Context, f *fixture, c core.AcceptCommand, store ports.WorkerStore) (interaction.ControlSnapshot, error) {
	turn, err := lockWorkerControls(ctx, f, c)
	if err != nil {
		return turn, err
	}
	_, err = store.LockJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID)
	return turn, err
}

func claimWorker(t *testing.T, f *fixture, c core.AcceptCommand, store ports.WorkerStore, login string, duration time.Duration) domain.WorkerJob {
	t.Helper()
	var job domain.WorkerJob
	f.tx(func(ctx context.Context) error {
		if _, err := lockWorkerJob(ctx, f, c, store); err != nil {
			return err
		}
		var err error
		job, err = store.ClaimJob(ctx, f.scope, domain.WorkerClaim{Identity: domain.Identity(c.Identity), JobID: c.JobID, ServiceLogin: login, WorkerID: f.id("worker", "first"), ClaimID: f.id("claim", "first"), ExpectedFence: 1, NewFence: 1, LeaseDuration: duration})
		return err
	})
	return job
}
func workerMatch(j domain.WorkerJob) domain.WorkerLeaseMatch {
	return domain.WorkerLeaseMatch{Identity: j.Identity, JobID: j.JobID, ServiceLogin: j.ServiceLogin, WorkerID: j.LeaseOwner, ClaimID: j.ClaimID, Fence: j.Fence, LeaseGeneration: j.LeaseGeneration, LeaseServiceVersion: j.LeaseServiceVersion}
}

func TestWorkerStorageExpiredLeaseTransfersOnlyWithOriginalFenceBarrier(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("lease-transfer")
	f.accept(c)
	store, login := routeWorkerJob(t, f, c)
	first := claimWorker(t, f, c, store, login, time.Second)
	if first.AcceptedAuthorizationVersion != 1 || first.LeaseGeneration != 1 || first.RetryCount != 0 {
		t.Fatalf("incorrect accepted authority or initial attempt: %+v", first)
	}
	wrong := workerMatch(first)
	wrong.WorkerID = f.id("worker", "foreign")
	_, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		if _, err := lockWorkerJob(ctx, f, c, store); err != nil {
			return err
		}
		_, err := store.RenewJob(ctx, f.scope, domain.WorkerRenew{Match: wrong, LeaseDuration: time.Second})
		return err
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("foreign owner renewed: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)
	var second domain.WorkerJob
	f.tx(func(ctx context.Context) error {
		turn, err := lockWorkerJob(ctx, f, c, store)
		if err != nil {
			return err
		}
		if _, err = f.config.Interaction.BumpUndispatchedFence(ctx, interaction.Scope(f.scope), interaction.UndispatchedFenceProof{Identity: c.Identity, ExpectedFence: turn.Fence, NextFence: turn.Fence + 1, AuthorityGeneration: turn.AuthorityGeneration, ExpectedControlVersion: turn.ControlVersion, OriginalWriterExcluded: true, CurrentAuthorityHistoryVerified: true, NoConsumedDispatch: true, NoPrepared: true, NoActiveLineage: true}); err != nil {
			return err
		}
		second, err = store.ClaimJob(ctx, f.scope, domain.WorkerClaim{Identity: domain.Identity(c.Identity), JobID: c.JobID, ServiceLogin: login, WorkerID: f.id("worker", "second"), ClaimID: f.id("claim", "second"), ExpectedLeaseGeneration: 1, ExpectedFence: 1, NewFence: 2, LeaseDuration: 30 * time.Second})
		return err
	})
	if second.Identity != domain.Identity(c.Identity) || second.Fence != 2 || second.LeaseGeneration != 2 || second.RetryCount != 1 {
		t.Fatalf("transfer changed original identity: %+v", second)
	}
	_, err = f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		if _, err := lockWorkerJob(ctx, f, c, store); err != nil {
			return err
		}
		_, err := store.RenewJob(ctx, f.scope, domain.WorkerRenew{Match: workerMatch(first), LeaseDuration: 30 * time.Second})
		return err
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale owner renewed new lease: %v", err)
	}
	f.tx(func(ctx context.Context) error {
		r, err := f.config.Commerce.InspectReservation(ctx, commerce.Scope(f.scope), c.Identity.TurnID, c.Identity.RunID)
		if err == nil && (r.Held != 25 || r.Captured != 0 || r.Released != 0) {
			t.Fatalf("lease transfer settled player funds: %+v", r)
		}
		return err
	})
}

func TestWorkerStorageCannotReclaimConsumedPreparedOrReservedOriginal(t *testing.T) {
	for _, mode := range []string{"sent", "prepared", "active_lineage"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t, true)
			c := f.command(mode)
			f.accept(c)
			store, login := routeWorkerJob(t, f, c)
			claimWorker(t, f, c, store, login, time.Second)
			if mode == "prepared" {
				f.prepare(c)
			} else {
				builder, command, _ := dispatchFixture(f, c, "worker-recovery")
				if mode == "sent" {
					if _, err := f.service.AdmitDispatch(context.Background(), f.scope, command, builder); err != nil {
						t.Fatal(err)
					}
				} else {
					f.tx(func(ctx context.Context) error {
						_, err := f.config.Memory.ReserveLineage(ctx, memory.Scope(f.scope), *command.LineagePlan)
						return err
					})
				}
			}
			time.Sleep(1100 * time.Millisecond)
			_, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
				turn, err := lockWorkerJob(ctx, f, c, store)
				if err != nil {
					return err
				}
				_, err = f.config.Interaction.BumpUndispatchedFence(ctx, interaction.Scope(f.scope), interaction.UndispatchedFenceProof{Identity: c.Identity, ExpectedFence: 1, NextFence: 2, AuthorityGeneration: 1, ExpectedControlVersion: turn.ControlVersion, OriginalWriterExcluded: true, CurrentAuthorityHistoryVerified: true, NoConsumedDispatch: true, NoPrepared: true, NoActiveLineage: true})
				return err
			})
			if err == nil {
				t.Fatal("fabricated zero-dispatch proof advanced persisted fence")
			}
			f.tx(func(ctx context.Context) error {
				job, err := store.GetJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID)
				if err == nil && (job.Fence != 1 || job.LeaseGeneration != 1) {
					t.Fatal("rejected transfer changed original lease")
				}
				return err
			})
		})
	}
}

func TestWorkerStorageDeadLetterCannotCommitWithoutOriginalRelease(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("orphan-dead-letter")
	f.accept(c)
	store, login := routeWorkerJob(t, f, c)
	first := claimWorker(t, f, c, store, login, 30*time.Second)
	knowledge, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		if _, err := lockWorkerJob(ctx, f, c, store); err != nil {
			return err
		}
		return store.MarkJobDeadLetter(ctx, f.scope, workerMatch(first), "RETRY_EXHAUSTED")
	})
	var p *pgconn.PgError
	if knowledge != domain.KnownNotCommitted || !errors.As(err, &p) || p.Code != "23514" {
		t.Fatalf("orphan terminal committed: %s %v", knowledge, err)
	}
	f.tx(func(ctx context.Context) error {
		job, err := store.GetJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID)
		if err == nil && job.State != "LEASED" {
			t.Fatal("failed transaction left terminal scheduling state")
		}
		return err
	})
}

func TestWorkerStorageReconcilingCannotReopenExistingLease(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("reconciling-no-reopen")
	f.accept(c)
	store, login := routeWorkerJob(t, f, c)
	first := claimWorker(t, f, c, store, login, 30*time.Second)
	f.tx(func(ctx context.Context) error {
		if _, err := lockWorkerJob(ctx, f, c, store); err != nil {
			return err
		}
		return store.MarkJobReconciling(ctx, f.scope, workerMatch(first), "ORIGINAL_UNKNOWN")
	})
	_, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_operations.jobs SET state='LEASED' WHERE job_id=$1`, c.JobID)
		return err
	})
	var p *pgconn.PgError
	if !errors.As(err, &p) || p.Code != "23514" {
		t.Fatalf("reconciling reused prior execution lease: %v", err)
	}
}

func TestWorkerStorageFenceCannotCommitWithoutMatchingJobTransfer(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("atomic-job-fence")
	f.accept(c)
	store, _ := routeWorkerJob(t, f, c)
	knowledge, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		turn, err := lockWorkerJob(ctx, f, c, store)
		if err != nil {
			return err
		}
		_, err = f.config.Interaction.BumpUndispatchedFence(ctx, interaction.Scope(f.scope), interaction.UndispatchedFenceProof{Identity: c.Identity, ExpectedFence: 1, NextFence: 2, AuthorityGeneration: 1, ExpectedControlVersion: turn.ControlVersion, OriginalWriterExcluded: true, CurrentAuthorityHistoryVerified: true, NoConsumedDispatch: true, NoPrepared: true, NoActiveLineage: true})
		return err
	})
	var p *pgconn.PgError
	if knowledge != domain.KnownNotCommitted || !errors.As(err, &p) || p.Code != "23514" {
		t.Fatalf("job/control fencing committed partially: %s %v", knowledge, err)
	}
	original, err := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if err != nil || original.Snapshot.Fence != 1 || original.Snapshot.HeldUnits != 25 {
		t.Fatalf("partial fencing survived rollback: %+v %v", original, err)
	}
}

func TestWorkerAcceptedAuthorizationCannotBeRebound(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("accepted-worker-authority")
	f.accept(c)
	store, login := routeWorkerJob(t, f, c)
	_, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		return store.AssignJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID, login, 2)
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("new authorization borrowed original job: %v", err)
	}
	_, err = f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_operations.jobs SET accepted_authorization_version=2 WHERE job_id=$1`, c.JobID)
		return err
	})
	var p *pgconn.PgError
	if !errors.As(err, &p) || p.Code != "23514" {
		t.Fatalf("direct SQL rebound authorization: %v", err)
	}
}

func TestWorkerClaimAndRenewCannotPromiseBeyondJobDeadline(t *testing.T) {
	f := newFixture(t, false)
	c := f.command("short-queue-deadline")
	store := adapter.NewStore()
	login := "dreamecho_d_" + digest(t.Name())[7:23]
	// The short deadline is original persisted metadata, not a mutation of an
	// accepted job or a mocked clock. No inference or user reservation is needed
	// for this isolated storage contract.
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		a := []any{f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID, c.Identity.TurnID, c.Identity.RunID}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,input_fingerprint) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, append(a, c.Identity.CommitKey, c.Identity.InputFingerprint)...); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, a...); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_interaction.turn_controls(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, a...); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_operations.resource_locators(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,operation_id,commit_key,input_fingerprint,resource_id,resource_kind) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$7,'RUN')`, append(a, c.OperationID, c.Identity.CommitKey, c.Identity.InputFingerprint)...); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_operations.jobs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,job_id,job_kind,execution_fence,state,retry_limit,available_at,deadline_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'TURN_EXECUTION',1,'PENDING',3,clock_timestamp()-interval '1 second',clock_timestamp()+interval '5 seconds')`, append(a, c.JobID)...); err != nil {
			return err
		}
		if err := store.InitializeDevelopmentWorkerService(ctx, login, f.scope.Region, true); err != nil {
			return err
		}
		return store.AssignJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID, login, 1)
	})
	var job domain.WorkerJob
	f.tx(func(ctx context.Context) error {
		var err error
		job, err = store.ClaimJob(ctx, f.scope, domain.WorkerClaim{Identity: domain.Identity(c.Identity), JobID: c.JobID, ServiceLogin: login, WorkerID: f.id("worker", "deadline"), ClaimID: f.id("claim", "deadline"), ExpectedFence: 1, NewFence: 1, LeaseDuration: 90 * time.Second})
		return err
	})
	if !job.LeaseUntil.Equal(job.DeadlineAt) {
		t.Fatalf("claim promised beyond original deadline: %+v", job)
	}
	f.tx(func(ctx context.Context) error {
		renewed, err := store.RenewJob(ctx, f.scope, domain.WorkerRenew{Match: workerMatch(job), LeaseDuration: 90 * time.Second})
		if err == nil && !renewed.LeaseUntil.Equal(renewed.DeadlineAt) {
			t.Fatalf("renewal exceeded original deadline: %+v", renewed)
		}
		return err
	})
}

func TestWorkerServiceRevocationBlocksRenewalWithoutErasingMetadata(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("worker-service-revocation")
	f.accept(c)
	store, login := routeWorkerJob(t, f, c)
	first := claimWorker(t, f, c, store, login, 30*time.Second)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_operations.worker_services SET active=false WHERE service_login=$1`, login)
		return err
	})
	f.tx(func(ctx context.Context) error {
		job, err := store.GetJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID)
		if err == nil && (job.ServiceActive || job.JobID != c.JobID) {
			t.Fatal("service revocation lost original metadata or remained active")
		}
		return err
	})
	_, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		if _, err := lockWorkerJob(ctx, f, c, store); err != nil {
			return err
		}
		_, err := store.RenewJob(ctx, f.scope, domain.WorkerRenew{Match: workerMatch(first), LeaseDuration: 60 * time.Second})
		return err
	})
	var p *pgconn.PgError
	if !errors.Is(err, domain.ErrConflict) && (!errors.As(err, &p) || p.Code != "23514") {
		t.Fatalf("inactive service renewed execution: %v", err)
	}
	f.tx(func(ctx context.Context) error {
		if _, err := lockWorkerJob(ctx, f, c, store); err != nil {
			return err
		}
		return store.MarkJobReconciling(ctx, f.scope, workerMatch(first), "SERVICE_REVOKED")
	})
}

func TestWorkerServiceDisableAndReenableCannotReviveOriginalLease(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("service-authorization-generation")
	f.accept(c)
	store, login := routeWorkerJob(t, f, c)
	first := claimWorker(t, f, c, store, login, 30*time.Second)
	if first.CurrentServiceVersion != 1 || first.LeaseServiceVersion != 1 {
		t.Fatalf("claim did not freeze DB service authorization: %+v", first)
	}
	for _, active := range []bool{false, true} {
		f.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, err := tx.Exec(ctx, `UPDATE dreamecho_operations.worker_services SET active=$2 WHERE service_login=$1`, login, active)
			return err
		})
	}
	f.tx(func(ctx context.Context) error {
		current, err := store.GetJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID)
		if err == nil && (current.CurrentServiceVersion != 3 || current.LeaseServiceVersion != 1 || !current.ServiceActive) {
			t.Fatalf("reactivation revived or rewrote old service authority: %+v", current)
		}
		return err
	})
	_, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		if _, err := lockWorkerJob(ctx, f, c, store); err != nil {
			return err
		}
		_, err := store.RenewJob(ctx, f.scope, domain.WorkerRenew{Match: workerMatch(first), LeaseDuration: 60 * time.Second})
		return err
	})
	var p *pgconn.PgError
	if !errors.Is(err, domain.ErrConflict) && (!errors.As(err, &p) || p.Code != "23514") {
		t.Fatalf("service reenable revived the prior execution lease: %v", err)
	}
	for _, query := range []string{`UPDATE dreamecho_operations.jobs SET lease_until=lease_until+interval '1 second' WHERE job_id=$1`, `UPDATE dreamecho_operations.jobs SET lease_service_version=3 WHERE job_id=$1`} {
		_, err = f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, err := tx.Exec(ctx, query, c.JobID)
			return err
		})
		if !errors.As(err, &p) || p.Code != "23514" {
			t.Fatalf("direct SQL revived frozen lease with %q: %v", query, err)
		}
	}
	_, err = f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_operations.worker_services SET authorization_version=1 WHERE service_login=$1`, login)
		return err
	})
	if !errors.As(err, &p) || p.Code != "23514" {
		t.Fatalf("service authorization regressed: %v", err)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, `UPDATE dreamecho_operations.worker_services SET authorization_version=authorization_version+1 WHERE service_login=$1`, login); err != nil {
			return err
		}
		return store.MarkJobReconciling(ctx, f.scope, workerMatch(first), "SERVICE_AUTHORIZATION_CHANGED")
	})
}

func TestWorkerLockedClockIncludesServiceRevocationLockWait(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("post-lock-clock")
	f.accept(c)
	store, login := routeWorkerJob(t, f, c)
	first := claimWorker(t, f, c, store, login, time.Second)
	locker, err := f.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer locker.Rollback(context.Background())
	if _, err = locker.Exec(context.Background(), `UPDATE dreamecho_operations.worker_services SET active=active WHERE service_login=$1`, login); err != nil {
		t.Fatal(err)
	}
	pid := make(chan int, 1)
	done := make(chan error, 1)
	var locked domain.WorkerJob
	go func() {
		_, err := f.config.UnitOfWork.Within(context.Background(), f.scope, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var backend int
			if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&backend); err != nil {
				return err
			}
			pid <- backend
			if _, err := lockWorkerControls(ctx, f, c); err != nil {
				return err
			}
			var err error
			locked, err = store.LockJob(ctx, f.scope, domain.Identity(c.Identity), c.JobID)
			return err
		})
		done <- err
	}()
	backend := <-pid
	blocked := false
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if err = f.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND NOT granted)`, backend).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !blocked {
		t.Fatal("worker did not wait for real registry row lock")
	}
	if pause := time.Until(first.LeaseUntil.Add(50 * time.Millisecond)); pause > 0 {
		time.Sleep(pause)
	}
	if err = locker.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if locked.ClockAt.Before(locked.LeaseUntil) {
		t.Fatalf("expired lease retained a pre-lock authorization clock: clock=%s lease=%s", locked.ClockAt, locked.LeaseUntil)
	}
}

func workerLoginPool(t *testing.T, f *fixture, login string) *pgxpool.Pool {
	t.Helper()
	identifier := pgx.Identifier{login}.Sanitize()
	password := fixtureLoginPassword(t)
	if _, err := f.pool.Exec(context.Background(), "CREATE ROLE "+identifier+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(context.Background(), "GRANT dreamecho_job_discovery TO "+identifier); err != nil {
		t.Fatal(err)
	}
	config := f.pool.Config().Copy()
	config.ConnConfig.User = login
	config.ConnConfig.Password = password
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := f.pool.Exec(context.Background(), "DROP ROLE "+identifier); err != nil {
			t.Errorf("drop only this test's discovery login: %v", err)
		}
	})
	return pool
}
func TestWorkerDiscoveryRealLoginSeesOnlyAssignedMetadata(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("metadata-discovery")
	f.accept(c)
	_, login := routeWorkerJob(t, f, c)
	pool := workerLoginPool(t, f, login)
	discovery := adapter.NewWorkerDiscovery(pool)
	witness, err := discovery.DiscoveryWitness(context.Background())
	if err != nil || witness.ServiceLogin != login || witness.Region != f.scope.Region {
		t.Fatalf("real session identity missing: %+v %v", witness, err)
	}
	jobs, err := discovery.Discover(context.Background(), 32)
	if err != nil || len(jobs) != 1 || jobs[0].Identity != domain.Identity(c.Identity) || jobs[0].Scope != f.scope {
		t.Fatalf("assigned original not discovered: %+v %v", jobs, err)
	}
	for _, query := range []string{"SELECT * FROM dreamecho_memory.sources", "SELECT last_error_code FROM dreamecho_operations.jobs", "SET ROLE dreamecho_core"} {
		_, err := pool.Exec(context.Background(), query)
		var p *pgconn.PgError
		if !errors.As(err, &p) || p.Code != "42501" {
			t.Fatalf("queue login acquired excessive permission for %q: %v", query, err)
		}
	}
	other := fmt.Sprintf("%s_other", login)
	f.tx(func(ctx context.Context) error {
		return adapter.NewStore().InitializeDevelopmentWorkerService(ctx, other, f.scope.Region, true)
	})
	foreign := adapter.NewWorkerDiscovery(workerLoginPool(t, f, other))
	jobs, err = foreign.Discover(context.Background(), 32)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("other real login discovered foreign work: %+v %v", jobs, err)
	}
	// An accidentally privileged login is rejected even if it can assume the
	// discovery group. It must not silently become a generic Core worker.
	if _, err = f.pool.Exec(context.Background(), "GRANT dreamecho_core TO "+pgx.Identifier{login}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if _, err = discovery.DiscoveryWitness(context.Background()); err == nil {
		t.Fatal("Core-member login was accepted as a restricted discovery service")
	}
	if _, err = discovery.Discover(context.Background(), 32); err == nil {
		t.Fatal("privileged login bypassed discovery witness")
	}
}

// This exercises an actual lease transition against migrated PostgreSQL. A
// missing lease schema, rather than a mocked store, is the initial red case.
func TestWorkerDurableJobCanHoldOneOriginalLease(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("durable-lease")
	f.accept(c)
	routeWorkerJob(t, f, c)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `UPDATE dreamecho_operations.jobs SET state='LEASED',lease_owner=$2,claim_id=$3,lease_generation=1,lease_service_version=1,lease_until=clock_timestamp()+interval '30 seconds' WHERE turn_id=$1`, c.Identity.TurnID, f.id("worker", "first"), f.id("claim", "first"))
		if err != nil {
			return err
		}
		var generation, fence uint64
		var until time.Time
		if err = tx.QueryRow(ctx, `SELECT lease_generation,execution_fence,lease_until FROM dreamecho_operations.jobs WHERE turn_id=$1`, c.Identity.TurnID).Scan(&generation, &fence, &until); err != nil {
			return err
		}
		if generation != 1 || fence != 1 || !until.After(time.Now()) {
			t.Fatalf("lease altered original execution: generation=%d fence=%d until=%s", generation, fence, until)
		}
		return nil
	})
}
