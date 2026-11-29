//go:build integration

package postgres_test

import (
	"context"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type businessObservedUOW struct {
	inner ports.UnitOfWork
	armed atomic.Bool
	pid   chan int
}

func (u *businessObservedUOW) Within(ctx context.Context, scope domain.Scope, f func(context.Context) error) (domain.Knowledge, error) {
	return u.inner.Within(ctx, scope, func(txctx context.Context) error {
		if u.armed.Load() {
			tx, _ := platform.Session(txctx)
			var pid int
			if e := tx.QueryRow(txctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
				return e
			}
			select {
			case u.pid <- pid:
			default:
			}
		}
		return f(txctx)
	})
}

type businessStageBarrier struct {
	ports.AuthorRuntimeBusinessClosureStore
	entered chan int
	release chan struct{}
	once    sync.Once
}

func (s *businessStageBarrier) StageAuthorRuntimeBusinessClosure(ctx context.Context, c domain.AuthorRuntimeBusinessClosureStage) (domain.LockedAuthorRuntimeBusinessClosure, error) {
	v, e := s.AuthorRuntimeBusinessClosureStore.StageAuthorRuntimeBusinessClosure(ctx, c)
	if e != nil {
		return v, e
	}
	tx, _ := platform.Session(ctx)
	var pid int
	if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
		return v, e
	}
	s.once.Do(func() { s.entered <- pid })
	select {
	case <-s.release:
	case <-ctx.Done():
		return v, ctx.Err()
	}
	return v, nil
}

type businessPositiveStageBarrier struct {
	ports.AuthorRuntimeCompletionStore
	entered chan int
	release chan struct{}
	once    sync.Once
}

func (s *businessPositiveStageBarrier) StageAuthorRuntimeCompletion(ctx context.Context, c domain.AuthorRuntimeCompletionStage) error {
	if e := s.AuthorRuntimeCompletionStore.StageAuthorRuntimeCompletion(ctx, c); e != nil {
		return e
	}
	tx, _ := platform.Session(ctx)
	var pid int
	if e := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
		return e
	}
	s.once.Do(func() { s.entered <- pid })
	select {
	case <-s.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type businessAsyncResult struct {
	v core.AuthorRuntimeBusinessClosureOutcome
	e error
}

func businessPID(t *testing.T, c <-chan int) int {
	t.Helper()
	select {
	case p := <-c:
		return p
	case <-time.After(2 * time.Second):
		t.Fatal("actual backend PID not observed")
		return 0
	}
}
func businessConfirmBlocked(t *testing.T, x *actualAuthorExecution, blocked, holder int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waits bool
		e := x.f.admin.QueryRow(ctx, `SELECT $1=ANY(pg_blocking_pids($2))AND EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$2 AND wait_event_type='Lock')`, holder, blocked).Scan(&waits)
		if e == nil && waits {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("actual second PID never waited on retained first-PID serialization prefix", blocked, holder, e)
			return
		case <-ticker.C:
		}
	}
}
func TestCoreAuthorRuntimeBusinessPositiveAndNegativeShareActualExclusiveGovernancePrefix(t *testing.T) {
	t.Run("negative_first", func(t *testing.T) {
		var positiveUOW *businessObservedUOW
		x, r, sender, p, calls := completionFixture(t, "7", false, func(x *actualAuthorExecution) ports.UnitOfWork {
			positiveUOW = &businessObservedUOW{inner: adapter.NewUnitOfWork(x.f.manager), pid: make(chan int, 1)}
			return positiveUOW
		})
		store, e := adapter.NewAuthorRuntimeBusinessClosureStore(loadHTTPValidator(t))
		if e != nil {
			t.Fatal(e)
		}
		barrier := &businessStageBarrier{AuthorRuntimeBusinessClosureStore: store, entered: make(chan int, 1), release: make(chan struct{})}
		var release sync.Once
		t.Cleanup(func() { release.Do(func() { close(barrier.release) }) })
		negative := businessClosureService(t, x, nil, barrier)
		ctx, subject, command := businessCancelCommand(t, x)
		negativeDone := make(chan businessAsyncResult, 1)
		go func() {
			v, e := negative.CancelOwned(ctx, x.locator, subject, command)
			negativeDone <- businessAsyncResult{v, e}
		}()
		negativePID := businessPID(t, barrier.entered)
		realStore, _ := adapter.NewAuthorRuntimeRoutingStore(loadHTTPValidator(t))
		positive, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: r, Sender: sender, Store: realStore})
		if e != nil {
			t.Fatal(e)
		}
		positiveUOW.armed.Store(true)
		positiveDone := make(chan completionProbeResult, 1)
		go func() { v, e := positive.Run(context.Background(), p); positiveDone <- completionProbeResult{v, e} }()
		positivePID := businessPID(t, positiveUOW.pid)
		businessConfirmBlocked(t, x, positivePID, negativePID)
		release.Do(func() { close(barrier.release) })
		a := <-negativeDone
		b := <-positiveDone
		if a.e != nil || a.v.Knowledge != domain.Committed || a.v.Outcome != "aborted" || b.err == nil || b.value.Terminal != nil || calls.Load() != 1 {
			t.Fatal("negative-first actual serialization", a.v, a.e, b.value, b.err, calls.Load())
		}
		businessAssertReleased(t, x, "7")
	})
	t.Run("positive_first", func(t *testing.T) {
		x, r, sender, p, calls := completionFixture(t, "7", false)
		realStore, _ := adapter.NewAuthorRuntimeRoutingStore(loadHTTPValidator(t))
		barrier := &businessPositiveStageBarrier{AuthorRuntimeCompletionStore: realStore, entered: make(chan int, 1), release: make(chan struct{})}
		var release sync.Once
		t.Cleanup(func() { release.Do(func() { close(barrier.release) }) })
		positive, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: r, Sender: sender, Store: barrier})
		if e != nil {
			t.Fatal(e)
		}
		positiveDone := make(chan completionProbeResult, 1)
		go func() { v, e := positive.Run(context.Background(), p); positiveDone <- completionProbeResult{v, e} }()
		positivePID := businessPID(t, barrier.entered)
		negativeUOW := &businessObservedUOW{inner: adapter.NewUnitOfWork(x.f.manager), pid: make(chan int, 1)}
		negativeUOW.armed.Store(true)
		negative := businessClosureService(t, x, negativeUOW, nil)
		ctx, subject, command := businessCancelCommand(t, x)
		negativeDone := make(chan businessAsyncResult, 1)
		go func() {
			v, e := negative.CancelOwned(ctx, x.locator, subject, command)
			negativeDone <- businessAsyncResult{v, e}
		}()
		negativePID := businessPID(t, negativeUOW.pid)
		businessConfirmBlocked(t, x, negativePID, positivePID)
		release.Do(func() { close(barrier.release) })
		a := <-positiveDone
		b := <-negativeDone
		if a.err != nil || a.value.Terminal == nil || a.value.Outcome != "committed" || b.e != nil || b.v.Terminal == nil || b.v.Outcome != "already_terminal" || b.v.Terminal.Metadata != a.value.Terminal.Metadata || calls.Load() != 1 {
			t.Fatal("positive original lost after negative lock wait", a.value, a.err, b.v, b.e, calls.Load())
		}
		var captured, released string
		var exclusions int
		e = x.f.admin.QueryRow(context.Background(), `SELECT captured_units::text,released_units::text,(SELECT count(*)FROM dreamecho_operations.author_runtime_business_exclusions WHERE tenant_id=$1)FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1`, x.f.scope.TenantID).Scan(&captured, &released, &exclusions)
		if e != nil || captured != "7" || released != "0" || exclusions != 0 {
			t.Fatal("successful original was refunded", captured, released, exclusions, e)
		}
	})
}
