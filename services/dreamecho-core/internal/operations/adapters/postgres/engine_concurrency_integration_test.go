//go:build integration

package postgres_test

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// pauseBeforeTransaction changes only scheduling. Every callback and COMMIT
// still runs against the same real PostgreSQL database through the real UoW.
type pauseBeforeTransaction struct {
	inner           ports.UnitOfWork
	calls           atomic.Uint64
	at              uint64
	entered, resume chan struct{}
}

func (p *pauseBeforeTransaction) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	if p.calls.Add(1) == p.at {
		close(p.entered)
		select {
		case <-p.resume:
		case <-ctx.Done():
			return domain.KnownNotCommitted, ctx.Err()
		}
	}
	return p.inner.Within(ctx, scope, fn)
}

type engineCompletion struct {
	result core.PhaseResult
	err    error
}

func startEngine(engine *core.TurnEngine, f *fixture, c core.AcceptCommand) <-chan engineCompletion {
	done := make(chan engineCompletion, 1)
	go func() {
		r, e := engine.Process(context.Background(), f.scope, c.Identity)
		done <- engineCompletion{r, e}
	}()
	return done
}
func waitPause(t *testing.T, p *pauseBeforeTransaction) {
	t.Helper()
	select {
	case <-p.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("engine did not reach its real transaction barrier")
	}
}
func waitEngine(t *testing.T, done <-chan engineCompletion) engineCompletion {
	t.Helper()
	select {
	case v := <-done:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("engine did not finish after the real transaction barrier")
		return engineCompletion{}
	}
}
func assertPreparedWinnerSurvives(t *testing.T, f *fixture, c core.AcceptCommand, p core.PrepareCommand, got engineCompletion) {
	t.Helper()
	if got.result.Knowledge != core.Reconciling || got.err == nil || got.result.Snapshot.BusinessOutcome != "OPEN" || got.result.Snapshot.Prepared == nil || got.result.Snapshot.AbortReceipt != nil || got.result.Snapshot.HeldUnits != 25 {
		t.Fatalf("peer conflict changed the original outcome %+v %v", got.result, got.err)
	}
	current, e := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if e != nil || current.Snapshot.BusinessOutcome != "OPEN" || current.Snapshot.Prepared == nil || current.Snapshot.Prepared.CommitAttemptID != p.CommitAttemptID || current.Snapshot.HeldUnits != 25 {
		t.Fatalf("prepared winner was fenced or refunded %+v %v", current, e)
	}
	committed, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(c, p))
	if e != nil || committed.Snapshot.Receipt == nil || committed.Snapshot.Receipt.CapturedUnits != 25 || committed.Snapshot.Receipt.WorldRevisionAfter != 1 || committed.Snapshot.HeldUnits != 0 {
		t.Fatalf("legitimate prepared writer could not commit %+v %v", committed, e)
	}
}

func TestDuplicateEngineCannotAbortPreparedWinner(t *testing.T) {
	f := newFixture(t, true)
	c := f.command("engine-duplicate-worker")
	f.accept(c)
	v := loadHTTPValidator(t)
	pause := &pauseBeforeTransaction{inner: f.config.UnitOfWork, at: 3, entered: make(chan struct{}), resume: make(chan struct{})}
	duplicate := *f
	duplicate.config = f.config
	duplicate.config.UnitOfWork = pause
	duplicate.service = core.New(duplicate.config)
	engine := newNativeEngine(t, &duplicate, realPythonRuntime(t, v), v)
	done := startEngine(engine, &duplicate, c)
	waitPause(t, pause)
	prepared := f.prepare(c)
	close(pause.resume)
	assertPreparedWinnerSurvives(t, f, c, prepared, waitEngine(t, done))
}

func TestOwnedProviderFailureCannotAbortNewPreparedWinner(t *testing.T) {
	f, c, v := nativeBase(t)
	peer := *f
	peer.config = f.config
	peer.config.CandidateDecoder = candidateDecoder{}
	plan, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/PresentationPlan.json"))
	if e != nil {
		t.Fatal(e)
	}
	peer.config.PresentationCompiler = componentCompiler{v, plan}
	peer.service = core.New(peer.config)
	peer.permits = map[string]*core.CommitPermit{}
	pause := &pauseBeforeTransaction{inner: f.config.UnitOfWork, at: 9, entered: make(chan struct{}), resume: make(chan struct{})}
	f.config.UnitOfWork = pause
	f.service = core.New(f.config)
	engine := newNativeEngine(t, f, realPythonRuntimeWithFailure(t, v, 2), v)
	done := startEngine(engine, f, c)
	waitPause(t, pause)
	prepared := peer.prepare(c)
	close(pause.resume)
	assertPreparedWinnerSurvives(t, &peer, c, prepared, waitEngine(t, done))
}
