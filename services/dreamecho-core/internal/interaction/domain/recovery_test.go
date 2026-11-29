package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestContinueSupersedesPreparedUnderNewFenceWithoutChangingOriginalIdentity(t *testing.T) {
	s, old := prepared(t, opened(t))
	unknown, e := s.MarkReconciling()
	if e != nil {
		t.Fatal(e)
	}
	proof := negative(unknown)
	next := old
	next.CommitAttemptID = "de_commitattempt_" + strings.Repeat("1", 26)
	next.ExpectedFence = 8
	next.ExpectedAuthorityGeneration = 3
	transition, e := unknown.Continue(proof, next)
	if e != nil {
		t.Fatal(e)
	}
	continued := transition.State
	if transition.PreviousPrepared != old || continued.Identity() != s.Identity() || continued.Fence() != 8 || continued.AuthorityGeneration() != 3 || continued.Outcome() != Open || continued.Reservation().HeldUnits != 100 || continued.Snapshot().Prepared != next {
		t.Fatalf("invalid recovery continuation: %+v", transition)
	}
	if unknown.Snapshot().Prepared != old || old.ExpectedFence != 7 {
		t.Fatal("recovery rebound the old immutable prepare")
	}
	if _, e := continued.Commit(committedProof(s, old)); !errors.Is(e, ErrReceiptMismatch) {
		t.Fatalf("old prepared attempt committed after takeover: %v", e)
	}
	committed, e := continued.Commit(committedProof(continued, next))
	if e != nil || committed.Outcome() != Committed {
		t.Fatalf("continued candidate did not commit: %v", e)
	}
}

func TestContinueCannotUseMissingProofReuseOldAttemptOrRegressAuthority(t *testing.T) {
	s, old := prepared(t, opened(t))
	next := old
	next.CommitAttemptID = "de_commitattempt_" + strings.Repeat("1", 26)
	next.ExpectedFence = 8
	if _, e := s.Continue(NegativeProof{}, next); !errors.Is(e, ErrProofRequired) {
		t.Fatalf("missing proof allowed continuation: %v", e)
	}
	proof := negative(s)
	next.CommitAttemptID = old.CommitAttemptID
	if _, e := s.Continue(proof, next); !errors.Is(e, ErrPreparedImmutable) {
		t.Fatalf("old prepared rebound under new fence: %v", e)
	}
	next.CommitAttemptID = "de_commitattempt_" + strings.Repeat("1", 26)
	next.ExpectedAuthorityGeneration = 1
	if _, e := s.Continue(proof, next); !errors.Is(e, ErrStaleFence) {
		t.Fatalf("authority regressed: %v", e)
	}
}

func TestPreparedContinuationCannotAuthorizeAnotherProviderPurchase(t *testing.T) {
	s, old := prepared(t, opened(t))
	p := negative(s)
	next := old
	next.CommitAttemptID = "de_commitattempt_" + strings.Repeat("1", 26)
	next.ExpectedFence = 8
	transition, e := s.Continue(p, next)
	if e != nil {
		t.Fatal(e)
	}
	continued := transition.State
	budget, _ := NewBudget(s.Identity(), 4, 1)
	if _, _, e := dispatch(t, continued, NormalPool, 0).Consume(continued, budget, boundary(continued)); !errors.Is(e, ErrProofRequired) {
		t.Fatalf("prepared recovery bought a replacement generation: %v", e)
	}
}

func TestDeliveryFailuresAndRevocationDoNotRewriteCommittedBusinessOutcome(t *testing.T) {
	s, p := prepared(t, opened(t))
	committed, e := s.Commit(committedProof(s, p))
	if e != nil {
		t.Fatal(e)
	}
	failed, e := committed.MarkDelivery(DeliveryFailed)
	if e != nil {
		t.Fatal(e)
	}
	ready, e := failed.MarkDelivery(DeliveryReady)
	if e != nil {
		t.Fatal(e)
	}
	revoked, e := ready.MarkDelivery(DeliveryRevoked)
	if e != nil {
		t.Fatal(e)
	}
	if revoked.Outcome() != Committed || revoked.Execution() != ExecutionCommitted || revoked.Reservation().CapturedUnits != 70 || committed.Delivery() != DeliveryPending {
		t.Fatal("delivery mutated authoritative business outcome")
	}
	if _, e := revoked.MarkDelivery(DeliveryReady); !errors.Is(e, ErrTerminal) {
		t.Fatalf("revoked delivery resurrected: %v", e)
	}
	if _, e := opened(t).MarkDelivery(DeliveryReady); !errors.Is(e, ErrInvalid) {
		t.Fatalf("open turn presented committed content: %v", e)
	}
}

func TestExecutionCannotEscapeReconcilingOrReviveTerminalState(t *testing.T) {
	s := opened(t)
	started, e := s.Start()
	if e != nil || started.Execution() != Running {
		t.Fatalf("run not started: %v", e)
	}
	u, e := started.MarkReconciling()
	if e != nil {
		t.Fatal(e)
	}
	if _, e := u.Start(); !errors.Is(e, ErrProofRequired) {
		t.Fatalf("unknown commit resumed without proof: %v", e)
	}
	a, e := u.Abort(negative(u), AbortFailed)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := a.Start(); !errors.Is(e, ErrTerminal) {
		t.Fatalf("terminal run restarted: %v", e)
	}
}
