//go:build integration

package postgres_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// This combines the actual scheduler, discovery LOGIN/RLS and transaction
// authorization. The engine factory explicitly declines generation: a claim
// proves neither model execution nor a committed world or charged wallet.
func TestDurableSchedulerUsesRealRLSDiscoveryToClaimAuthorizedTail(t *testing.T) {
	f := newFairDiscoveryFixture(t)
	for n := 0; n < 16; n++ {
		f.add(t, n, false, f.available, "")
	}
	valid := f.add(t, 16, true, f.available, "")
	var factories atomic.Int32
	worker, err := core.NewWorkerService(core.WorkerServiceConfig{Coordinator: f.anchor.service, BaseUnitOfWork: f.anchor.config.UnitOfWork, Identity: identity.NewService(nil, identityDB.NewMembershipReader()), Discovery: f.discovery, WorkerID: f.anchor.id("worker", "real-fair-scheduler"), LeaseDuration: 30 * time.Second, Engine: func(*core.Service) (*core.TurnEngine, error) { factories.Add(1); return nil, core.ErrInvalid }})
	if err != nil {
		t.Fatal(err)
	}
	claimed := make(chan composition.DurableSchedulerEvent, 1)
	scheduler, err := composition.NewDurableScheduler(composition.DurableSchedulerConfig{Worker: worker, Workers: 2, QueueSize: 16, PollInterval: 50 * time.Millisecond, RenewInterval: time.Second, Observe: func(event composition.DurableSchedulerEvent) {
		if event.Phase == "claim" && event.Job == valid {
			select {
			case claimed <- event:
			default:
			}
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scheduler.Close)
	select {
	case event := <-claimed:
		if event.Err != nil || event.Knowledge != core.Committed || event.Disposition != "claimed" {
			t.Fatalf("authorized tail was not really claimed: %+v", event)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("revoked head starved actual authorized scheduler claim")
	}
	scheduler.Close()
	job, err := worker.InspectJobClaim(context.Background(), valid, "")
	if err != nil || job.State != "LEASED" || job.LeaseGeneration != 1 || job.Fence != 1 || factories.Load() != 1 {
		t.Fatalf("scheduler did not retain exact original capability: %+v %v factories=%d", job, err, factories.Load())
	}
	for turn, item := range f.entries {
		item.tx(func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			var state string
			if err := tx.QueryRow(ctx, `SELECT state FROM dreamecho_operations.jobs WHERE turn_id=$1`, turn).Scan(&state); err != nil {
				return err
			}
			if turn != valid.Identity.TurnID && state != "PENDING" {
				t.Fatalf("revoked account was leased: %s", state)
			}
			var sends, events int
			if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_world.events WHERE turn_id=$1)`, turn).Scan(&sends, &events); err != nil {
				return err
			}
			if sends != 0 || events != 0 {
				t.Fatalf("metadata fairness invented generation/world effects: %d/%d", sends, events)
			}
			return nil
		})
	}
}
