package composition

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"sync/atomic"
	"testing"
	"time"
)

type blockingEngine struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (e *blockingEngine) Process(context.Context, core.Scope, core.Identity) (core.PhaseResult, error) {
	e.calls.Add(1)
	e.entered <- struct{}{}
	<-e.release
	return core.PhaseResult{}, nil
}
func TestLocalSchedulerBoundsConcurrencyAndDeduplicatesOriginalRun(t *testing.T) {
	e := &blockingEngine{entered: make(chan struct{}, 4), release: make(chan struct{})}
	s, err := NewLocalScheduler(e, 1, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.Schedule(context.Background(), core.Scope{}, core.Identity{RunID: "one"}) {
		t.Fatal("first rejected")
	}
	select {
	case <-e.entered:
	case <-time.After(time.Second):
		t.Fatal("worker did not start")
	}
	if !s.Schedule(context.Background(), core.Scope{}, core.Identity{RunID: "one"}) {
		t.Fatal("same original not deduplicated")
	}
	if !s.Schedule(context.Background(), core.Scope{}, core.Identity{RunID: "two"}) {
		t.Fatal("queue rejected within budget")
	}
	if s.Schedule(context.Background(), core.Scope{}, core.Identity{RunID: "three"}) {
		t.Fatal("queue budget exceeded")
	}
	if e.calls.Load() != 1 {
		t.Fatal("worker bound exceeded")
	}
	close(e.release)
}
