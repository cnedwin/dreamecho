//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func TestPerformanceOperationStorageCancellationWaitsBeforeControlReadAndNeverReleasesPrepared(t *testing.T) {
	x := operationActualFixture(t, 7, []domain.PerformanceQuotaSnapshot{operationHardRule()})
	seedOperationWallet(t, x)
	operationAdmit(t, x)
	worker := operationWorker(x)
	workerReady, proceed, cancelEntering, cancelHold := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	workerDone := make(chan error, 1)
	cancelRead := make(chan domain.PerformanceOperationState, 1)
	type outcome struct {
		k platform.CommitKnowledge
		e error
	}
	cancelDone := make(chan outcome, 1)
	go func() {
		_, e := quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if _, e := tx.Exec(ctx, `SET LOCAL lock_timeout='1500ms'`); e != nil {
				return e
			}
			r, _, h, e := operationResultSource(t, x, ctx)
			if e != nil {
				return e
			}
			close(workerReady)
			<-proceed
			_, e = x.service.PrepareResult(ctx, worker, r, h)
			return e
		})
		workerDone <- e
	}()
	select {
	case <-workerReady:
	case e := <-workerDone:
		t.Fatal("worker source prefix failed", e)
	case <-time.After(5 * time.Second):
		t.Fatal("worker source prefix timed out")
	}
	request := domain.PerformanceCancellationRequest{OwnerScopeHash: x.admission.Receipt.OwnerScopeHash, AdmissionContentHash: x.admission.Receipt.AdmissionContentHash, ExpectedControlVersion: 1, Reason: "user_requested"}
	command, e := x.service.DecodeCancellation(performanceTestCanonical(t, request), worker.OperationID, "concurrent_cancel_"+x.f.nonce)
	if e != nil {
		close(proceed)
		t.Fatal(e)
	}
	go func() {
		k, e := quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if _, e := tx.Exec(ctx, `SET LOCAL lock_timeout='2500ms'`); e != nil {
				return e
			}
			close(cancelEntering)
			state, e := x.service.ReadCancellationCurrent(ctx, x.actor, worker.OperationID)
			if e != nil {
				return e
			}
			cancelRead <- state
			<-cancelHold
			_, e = x.service.Cancel(ctx, x.actor, command, domain.ApprovedPerformanceCancellation{})
			return e
		})
		cancelDone <- outcome{k, e}
	}()
	<-cancelEntering
	early := false
	select {
	case <-cancelRead:
		early = true
	case <-time.After(75 * time.Millisecond):
	}
	close(proceed)
	select {
	case e := <-workerDone:
		if e != nil {
			close(cancelHold)
			t.Fatal("cancel read blocked real preparation control upgrade", e)
		}
	case <-time.After(5 * time.Second):
		close(cancelHold)
		t.Fatal("cancellation/prepare lock cycle")
	}
	close(cancelHold)
	result := <-cancelDone
	if early {
		t.Fatal("cancellation read acquired mutable control before waiting for actual op advisory")
	}
	if result.k != platform.KnownNotCommitted || !errors.Is(result.e, domain.ErrPerformanceOperationStateConflict) {
		t.Fatalf("unproved cancellation of actual prepared result released or changed outcome: %s %v", result.k, result.e)
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND held_units=7`); n != 1 {
		t.Fatal("unproved concurrent cancel released paidhold")
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1`); n != 0 {
		t.Fatal("unproved concurrent cancel wrote terminal")
	}
}
