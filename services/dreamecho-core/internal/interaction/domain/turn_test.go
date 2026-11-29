package domain

import (
	"errors"
	"strings"
	"testing"
)

func id(kind string) string { return "de_" + kind + "_" + strings.Repeat("0", 26) }
func hash() string          { return "sha256:" + strings.Repeat("a", 64) }
func identity(t *testing.T) Identity {
	t.Helper()
	v, e := NewIdentity(id("turn"), id("run"), id("commit"), hash())
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func opened(t *testing.T) State {
	t.Helper()
	r, e := NewReservation(100)
	if e != nil {
		t.Fatal(e)
	}
	s, e := NewState(identity(t), 7, 2, r)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func prepared(t *testing.T, s State) (State, PreparedIdentity) {
	t.Helper()
	p := PreparedIdentity{Identity: s.Identity(), CommitAttemptID: id("commitattempt"), ProposalDigest: hash(), CandidateID: id("candidate"), CandidateContentHash: hash(), SourceManifestHash: hash(), ContextReceiptID: id("context"), PlanRevision: 1, ExpectedWorldRevision: 9, ExpectedFence: s.Fence(), ExpectedAuthorityGeneration: s.AuthorityGeneration()}
	v, e := s.Prepare(p)
	if e != nil {
		t.Fatal(e)
	}
	return v, p
}
func committedProof(s State, p PreparedIdentity) CommitProof {
	return CommitProof{Identity: s.Identity(), Prepared: p, ReceiptID: id("receipt"), SettlementID: id("settlement"), AuthorityGeneration: p.ExpectedAuthorityGeneration, WorldRevisionAfter: 10, CapturedUnits: 70}
}
func negative(s State) NegativeProof {
	return NegativeProof{Identity: s.Identity(), DecisionID: id("decision"), AbortDecisionID: id("abortdecision"), ReleaseOperationID: id("operation"), AuthorityGeneration: s.AuthorityGeneration(), ExpectedControlVersion: s.ControlVersion(), ClosedFence: s.Fence(), NextFence: s.Fence() + 1, AuthorityEvidenceHash: hash(), OriginalWriterExcluded: true, CurrentAuthorityHistoryVerified: true, NoCommitReceipt: true, NoCommittedEffects: true}
}

func TestIdentityRejectsMalformedOrWrongResourceIDs(t *testing.T) {
	for _, tc := range []struct{ name, turn, run, key, fp string }{
		{"turn prefix", id("run"), id("run"), id("commit"), hash()},
		{"run prefix", id("turn"), id("turn"), id("commit"), hash()},
		{"key prefix", id("turn"), id("run"), id("receipt"), hash()},
		{"uppercase", strings.ToUpper(id("turn")), id("run"), id("commit"), hash()},
		{"excluded crockford", strings.Replace(id("turn"), "0", "i", 1), id("run"), id("commit"), hash()},
		{"fingerprint", id("turn"), id("run"), id("commit"), "opaque"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, e := NewIdentity(tc.turn, tc.run, tc.key, tc.fp); !errors.Is(e, ErrInvalid) {
				t.Fatalf("wanted invalid identity, got %v", e)
			}
		})
	}
}

func TestReconcilingDoesNotAbortOrReleaseReservation(t *testing.T) {
	s := opened(t)
	u, e := s.MarkReconciling()
	if e != nil {
		t.Fatal(e)
	}
	if u.Outcome() != Open || u.Execution() != Reconciling || u.CommitStatus() != CommitReconciling || u.Reservation().HeldUnits != 100 {
		t.Fatalf("unknown commit changed business facts: %+v", u.Snapshot())
	}
	if s.Execution() != Accepted {
		t.Fatal("transition mutated original value")
	}
	if _, e := u.Abort(NegativeProof{}, AbortCancelled); !errors.Is(e, ErrProofRequired) {
		t.Fatalf("empty proof released unknown funds: %v", e)
	}
}

func TestAbortRequiresEveryNegativeEvidenceCondition(t *testing.T) {
	s := opened(t)
	cases := []struct {
		name   string
		change func(*NegativeProof)
	}{
		{"writer not excluded", func(p *NegativeProof) { p.OriginalWriterExcluded = false }},
		{"history not proven", func(p *NegativeProof) { p.CurrentAuthorityHistoryVerified = false }},
		{"missing receipt is insufficient", func(p *NegativeProof) { p.NoCommittedEffects = false }},
		{"receipt exists", func(p *NegativeProof) { p.NoCommitReceipt = false }},
		{"no authority evidence", func(p *NegativeProof) { p.AuthorityEvidenceHash = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := negative(s)
			tc.change(&p)
			if _, e := s.Abort(p, AbortFailed); !errors.Is(e, ErrProofRequired) {
				t.Fatalf("unsafe abort accepted: %v", e)
			}
		})
	}
}

func TestKnownAbortClosesReservationAndFenceAtomically(t *testing.T) {
	for _, reason := range []AbortReason{AbortFailed, AbortConflicted, AbortCancelled, AbortExpired, AbortRejected} {
		t.Run(string(reason), func(t *testing.T) {
			s := opened(t)
			u, e := s.MarkReconciling()
			if e != nil {
				t.Fatal(e)
			}
			p := negative(u)
			a, e := u.Abort(p, reason)
			if e != nil {
				t.Fatal(e)
			}
			if a.Outcome() != Aborted || string(a.Execution()) != string(reason) || a.CommitStatus() != KnownRolledBack || a.Reservation().HeldUnits != 0 || a.Reservation().CapturedUnits != 0 || a.Reservation().ReleasedUnits != 100 || a.Fence() != 8 {
				t.Fatalf("incomplete terminal closure: %+v", a.Snapshot())
			}
			again, e := a.Abort(p, reason)
			if e != nil || again.Snapshot() != a.Snapshot() {
				t.Fatalf("original abort did not replay: %v", e)
			}
			if _, e := a.Commit(CommitProof{}); !errors.Is(e, ErrTerminal) {
				t.Fatalf("aborted turn committed: %v", e)
			}
		})
	}
}

func TestAbortRejectsStaleProofAndDifferentOriginalIdentity(t *testing.T) {
	s := opened(t)
	for _, tc := range []struct {
		name   string
		change func(*NegativeProof)
	}{
		{"fence", func(p *NegativeProof) { p.ClosedFence = 6 }},
		{"authority", func(p *NegativeProof) { p.AuthorityGeneration = 1 }},
		{"control", func(p *NegativeProof) { p.ExpectedControlVersion = 99 }},
		{"no advance", func(p *NegativeProof) { p.NextFence = p.ClosedFence }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := negative(s)
			tc.change(&p)
			if _, e := s.Abort(p, AbortFailed); !errors.Is(e, ErrStaleFence) {
				t.Fatalf("stale proof accepted: %v", e)
			}
		})
	}
	p := negative(s)
	p.Identity.CommitKey = id("receipt")
	if _, e := s.Abort(p, AbortFailed); !errors.Is(e, ErrReceiptMismatch) {
		t.Fatalf("different original operation accepted: %v", e)
	}
}

func TestPreparedCandidateIdentityCannotBeRebound(t *testing.T) {
	s, p := prepared(t, opened(t))
	p.ExpectedFence = 8
	if _, e := s.Prepare(p); !errors.Is(e, ErrPreparedImmutable) {
		t.Fatalf("prepared fence rewritten: %v", e)
	}
	p.ExpectedFence = 7
	p.CandidateContentHash = "sha256:" + strings.Repeat("b", 64)
	if _, e := s.Prepare(p); !errors.Is(e, ErrPreparedImmutable) {
		t.Fatalf("candidate rewritten: %v", e)
	}
	if s.Fence() != 7 {
		t.Fatal("rejected transition mutated state")
	}
}

func TestCommitMatchesOriginalReceiptAndClosesUnusedReservation(t *testing.T) {
	s, p := prepared(t, opened(t))
	proof := committedProof(s, p)
	c, e := s.Commit(proof)
	if e != nil {
		t.Fatal(e)
	}
	if c.Outcome() != Committed || c.Execution() != ExecutionCommitted || c.CommitStatus() != CommitCommitted || c.Reservation().CapturedUnits != 70 || c.Reservation().ReleasedUnits != 30 || c.Reservation().HeldUnits != 0 {
		t.Fatalf("incorrect settlement: %+v", c.Snapshot())
	}
	replay, e := c.Commit(proof)
	if e != nil || replay.Snapshot() != c.Snapshot() {
		t.Fatalf("original receipt did not replay: %v", e)
	}
	proof.ReceiptID = strings.Replace(id("receipt"), "0", "1", 1)
	if _, e := c.Commit(proof); !errors.Is(e, ErrReceiptMismatch) {
		t.Fatalf("conflicting receipt accepted: %v", e)
	}
	if _, e := c.Abort(negative(c), AbortCancelled); !errors.Is(e, ErrTerminal) {
		t.Fatalf("committed operation was aborted: %v", e)
	}
}

func TestCommitRejectsWrongCandidateFenceRevisionAndOverCapture(t *testing.T) {
	s, p := prepared(t, opened(t))
	for _, tc := range []struct {
		name   string
		change func(*CommitProof)
	}{
		{"original", func(p *CommitProof) { p.Identity.RunID = id("turn") }},
		{"candidate", func(p *CommitProof) { p.Prepared.ProposalDigest = "sha256:" + strings.Repeat("b", 64) }},
		{"authority", func(p *CommitProof) { p.AuthorityGeneration = 1 }},
		{"world not advanced", func(p *CommitProof) { p.WorldRevisionAfter = 9 }},
		{"capture too high", func(p *CommitProof) { p.CapturedUnits = 101 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proof := committedProof(s, p)
			tc.change(&proof)
			if _, e := s.Commit(proof); e == nil {
				t.Fatal("invalid proof committed")
			}
		})
	}
}

func TestCounterBoundariesRejectUnsafeAndOverflowTransitions(t *testing.T) {
	r, _ := NewReservation(0)
	if _, e := NewState(identity(t), MaxSafeCounter+1, 1, r); !errors.Is(e, ErrInvalid) {
		t.Fatalf("unsafe fence accepted: %v", e)
	}
	if _, e := NewState(identity(t), 1, MaxSafeCounter+1, r); !errors.Is(e, ErrInvalid) {
		t.Fatalf("unsafe generation accepted: %v", e)
	}
	s, _ := NewState(identity(t), MaxSafeCounter, 1, r)
	p := negative(s)
	p.NextFence = MaxSafeCounter + 1
	if _, e := s.Abort(p, AbortExpired); e == nil {
		t.Fatal("fence overflow accepted")
	}
}

func TestReservationExactClosureAtMaximumCredits(t *testing.T) {
	r, e := NewReservation(999999999999999999)
	if e != nil {
		t.Fatal(e)
	}
	c, e := r.CloseCommitted(999999999999999998)
	if e != nil {
		t.Fatal(e)
	}
	if c.ReleasedUnits != 1 || c.HeldUnits != 0 {
		t.Fatalf("lost exact credit: %+v", c)
	}
	if _, e := NewReservation(1000000000000000000); !errors.Is(e, ErrInvalid) {
		t.Fatalf("19-digit credits accepted: %v", e)
	}
	if _, e := c.CloseAborted(); e == nil {
		t.Fatal("captured reservation released again")
	}
	bad := Reservation{ReservedUnits: 1, HeldUnits: ^uint64(0), CapturedUnits: 2}
	if e := bad.Validate(); e == nil {
		t.Fatal("overflowing reservation sum accepted")
	}
}

func TestRestoreRejectsInconsistentTerminalAndHeldReservation(t *testing.T) {
	s := opened(t)
	snap := s.Snapshot()
	snap.Outcome = Committed
	snap.Execution = ExecutionCommitted
	snap.CommitStatus = CommitCommitted
	if _, e := RestoreState(snap); e == nil {
		t.Fatal("committed state without receipt/closure restored")
	}
	restored, e := RestoreState(s.Snapshot())
	if e != nil || restored.Snapshot() != s.Snapshot() {
		t.Fatalf("valid persisted state not restored: %v", e)
	}
}
