package domain

import (
	"errors"
	"strings"
	"testing"
)

func dispatch(t *testing.T, s State, pool DispatchPool, n int) Dispatch {
	t.Helper()
	d, e := NewDispatch(s.Identity(), "de_dispatch_"+strings.Repeat("0", 25)+string(rune('0'+n)), "de_providercall_"+strings.Repeat("0", 25)+string(rune('0'+n)), pool, s.Fence(), s.AuthorityGeneration())
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func boundary(s State) SendBoundary {
	return SendBoundary{ConsumptionOperationID: id("operation"), ConsumedFence: s.Fence(), ConsumedAuthorityGeneration: s.AuthorityGeneration(), ConsumptionProofHash: hash(), ConsumedAtUTC: "2026-10-31T00:00:00Z"}
}

func TestSentAndUnknownDispatchNeverConsumeAuthorizationTwice(t *testing.T) {
	s := opened(t)
	b, e := NewBudget(s.Identity(), 4, 1)
	if e != nil {
		t.Fatal(e)
	}
	d := dispatch(t, s, NormalPool, 0)
	sent, used, e := d.Consume(s, b, boundary(s))
	if e != nil {
		t.Fatal(e)
	}
	if d.Status() != DispatchAuthorized || b.Snapshot().NormalConsumed != 0 || sent.Status() != DispatchSent || used.Snapshot().NormalConsumed != 1 {
		t.Fatal("consumption did not return independent state")
	}
	if _, _, e := sent.Consume(s, used, boundary(s)); !errors.Is(e, ErrDispatchConsumed) {
		t.Fatalf("sent authorization replayed: %v", e)
	}
	unknown, e := sent.RecordOutcome(DispatchUnknown)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := unknown.Consume(s, used, boundary(s)); !errors.Is(e, ErrDispatchConsumed) {
		t.Fatalf("unknown authorization replayed: %v", e)
	}
	done, e := unknown.RecordOutcome(DispatchSucceeded)
	if e != nil {
		t.Fatal(e)
	}
	if done.Snapshot().ProviderCallID != sent.Snapshot().ProviderCallID || done.Snapshot().Boundary != sent.Snapshot().Boundary {
		t.Fatal("reconciliation changed original send identity")
	}
	if _, e := done.RecordOutcome(DispatchFailed); !errors.Is(e, ErrTerminal) {
		t.Fatalf("provider finality overwritten: %v", e)
	}
}

func TestTurnWideNormalAndExtraBudgetSurvivesDispatchAndPlanChanges(t *testing.T) {
	s := opened(t)
	b, _ := NewBudget(s.Identity(), 4, 1)
	for n := 0; n < 4; n++ {
		var e error
		_, b, e = dispatch(t, s, NormalPool, n).Consume(s, b, boundary(s))
		if e != nil {
			t.Fatal(e)
		}
	}
	if _, _, e := dispatch(t, s, NormalPool, 4).Consume(s, b, boundary(s)); !errors.Is(e, ErrBudgetExhausted) {
		t.Fatalf("fifth normal call allowed: %v", e)
	}
	_, b, e := dispatch(t, s, ExtraPool, 5).Consume(s, b, boundary(s))
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := dispatch(t, s, ExtraPool, 6).Consume(s, b, boundary(s)); !errors.Is(e, ErrBudgetExhausted) {
		t.Fatalf("second shared extra call allowed: %v", e)
	}
	restored, e := RestoreBudget(b.Snapshot())
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := dispatch(t, s, NormalPool, 7).Consume(s, restored, boundary(s)); !errors.Is(e, ErrBudgetExhausted) {
		t.Fatalf("persisted budget reset: %v", e)
	}
}

func TestZeroAndReducedBudgetsAreEnforced(t *testing.T) {
	s := opened(t)
	b, _ := NewBudget(s.Identity(), 0, 0)
	for _, p := range []DispatchPool{NormalPool, ExtraPool} {
		if _, _, e := dispatch(t, s, p, 0).Consume(s, b, boundary(s)); !errors.Is(e, ErrBudgetExhausted) {
			t.Fatalf("zero limit consumed: %v", e)
		}
	}
	if _, e := NewBudget(s.Identity(), 5, 1); !errors.Is(e, ErrInvalid) {
		t.Fatalf("normal ceiling exceeded: %v", e)
	}
	if _, e := NewBudget(s.Identity(), 4, 2); !errors.Is(e, ErrInvalid) {
		t.Fatalf("extra ceiling exceeded: %v", e)
	}
}

func TestDispatchRejectsStaleFenceAndUnknownTurn(t *testing.T) {
	s := opened(t)
	b, _ := NewBudget(s.Identity(), 4, 1)
	d := dispatch(t, s, NormalPool, 0)
	stale := boundary(s)
	stale.ConsumedFence = 6
	if _, _, e := d.Consume(s, b, stale); !errors.Is(e, ErrStaleFence) {
		t.Fatalf("stale send boundary allowed: %v", e)
	}
	u, _ := s.MarkReconciling()
	if _, _, e := d.Consume(u, b, boundary(s)); !errors.Is(e, ErrProofRequired) {
		t.Fatalf("unknown operation bought new call: %v", e)
	}
	a, _ := s.Abort(negative(s), AbortCancelled)
	if _, _, e := d.Consume(a, b, boundary(a)); !errors.Is(e, ErrTerminal) {
		t.Fatalf("terminal turn bought call: %v", e)
	}
}

func TestDispatchRestoreRequiresBoundaryOnlyAfterSend(t *testing.T) {
	s := opened(t)
	d := dispatch(t, s, NormalPool, 0)
	v := d.Snapshot()
	v.Status = DispatchUnknown
	if _, e := RestoreDispatch(v); e == nil {
		t.Fatal("unknown dispatch without original boundary restored")
	}
	v = d.Snapshot()
	v.HasBoundary = true
	v.Boundary = boundary(s)
	if _, e := RestoreDispatch(v); e == nil {
		t.Fatal("authorized dispatch with consumed boundary restored")
	}
	if _, e := d.RecordOutcome(DispatchSucceeded); e == nil {
		t.Fatal("unsent dispatch claimed success")
	}
}
