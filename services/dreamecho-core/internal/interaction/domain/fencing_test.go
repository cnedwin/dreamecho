package domain

import (
	"errors"
	"strings"
	"testing"
)

func undispatchedProof(s State) UndispatchedFenceProof {
	return UndispatchedFenceProof{
		Identity: s.Identity(), ExpectedFence: s.Fence(), NextFence: s.Fence() + 1,
		AuthorityGeneration: s.AuthorityGeneration(), ExpectedControlVersion: s.ControlVersion(),
		OriginalWriterExcluded: true, CurrentAuthorityHistoryVerified: true,
		NoConsumedDispatch: true, NoPrepared: true, NoActiveLineage: true,
	}
}

func TestUndispatchedFenceAdvanceRetainsOriginalRunAndPlayerHold(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(map[bool]string{false: "accepted", true: "running"}[running], func(t *testing.T) {
			s := opened(t)
			if running {
				var err error
				s, err = s.Start()
				if err != nil {
					t.Fatal(err)
				}
			}
			before := s.Snapshot()
			next, err := s.BumpUndispatchedFence(undispatchedProof(s))
			if err != nil {
				t.Fatal(err)
			}
			want := before
			want.Fence++
			want.ControlVersion++
			if next.Snapshot() != want || s.Snapshot() != before {
				t.Fatalf("fence transfer changed original business facts: before=%+v after=%+v", before, next.Snapshot())
			}
			if _, err := next.BumpUndispatchedFence(undispatchedProof(s)); !errors.Is(err, ErrStaleFence) {
				t.Fatalf("stale transfer proof advanced a second time: %v", err)
			}
		})
	}
}

func TestUndispatchedFenceInvalidatesAnOldCandidate(t *testing.T) {
	s := opened(t)
	_, candidate := prepared(t, s)
	next, err := s.BumpUndispatchedFence(undispatchedProof(s))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = next.Prepare(candidate); !errors.Is(err, ErrStaleFence) {
		t.Fatalf("old worker candidate was admitted after transfer: %v", err)
	}
	candidate.ExpectedFence = next.Fence()
	if _, err = next.Prepare(candidate); err != nil {
		t.Fatalf("new current execution could not prepare: %v", err)
	}
}

func TestUndispatchedFenceRequiresEveryIndependentNegativeCondition(t *testing.T) {
	for _, tc := range []struct {
		name   string
		remove func(*UndispatchedFenceProof)
	}{
		{"writer exclusion", func(p *UndispatchedFenceProof) { p.OriginalWriterExcluded = false }},
		{"authority history", func(p *UndispatchedFenceProof) { p.CurrentAuthorityHistoryVerified = false }},
		{"no consumed dispatch", func(p *UndispatchedFenceProof) { p.NoConsumedDispatch = false }},
		{"no preparation", func(p *UndispatchedFenceProof) { p.NoPrepared = false }},
		{"no active lineage", func(p *UndispatchedFenceProof) { p.NoActiveLineage = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := opened(t)
			before := s.Snapshot()
			proof := undispatchedProof(s)
			tc.remove(&proof)
			if _, err := s.BumpUndispatchedFence(proof); !errors.Is(err, ErrProofRequired) {
				t.Fatalf("incomplete negative proof advanced fence: %v", err)
			}
			if s.Snapshot() != before {
				t.Fatal("rejected transfer mutated original state")
			}
		})
	}
}

func TestUndispatchedFenceBindsEveryOriginalIdentityAndControl(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func(*UndispatchedFenceProof)
	}{
		{"turn", func(p *UndispatchedFenceProof) { p.Identity.TurnID = "de_turn_" + strings.Repeat("1", 26) }},
		{"run", func(p *UndispatchedFenceProof) { p.Identity.RunID = "de_run_" + strings.Repeat("1", 26) }},
		{"commit key", func(p *UndispatchedFenceProof) { p.Identity.CommitKey = "de_commit_" + strings.Repeat("1", 26) }},
		{"fingerprint", func(p *UndispatchedFenceProof) { p.Identity.InputFingerprint = "sha256:" + strings.Repeat("b", 64) }},
		{"fence", func(p *UndispatchedFenceProof) { p.ExpectedFence++ }},
		{"authority", func(p *UndispatchedFenceProof) { p.AuthorityGeneration++ }},
		{"control version", func(p *UndispatchedFenceProof) { p.ExpectedControlVersion++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := opened(t)
			before := s.Snapshot()
			proof := undispatchedProof(s)
			tc.alter(&proof)
			if _, err := s.BumpUndispatchedFence(proof); !errors.Is(err, ErrStaleFence) {
				t.Fatalf("mismatched proof advanced original fence: %v", err)
			}
			if s.Snapshot() != before {
				t.Fatal("binding failure mutated original state")
			}
		})
	}
}

func TestUndispatchedFenceCannotBorrowPreparedUnknownOrTerminalState(t *testing.T) {
	preparedState, candidate := prepared(t, opened(t))
	unknown, err := opened(t).MarkReconciling()
	if err != nil {
		t.Fatal(err)
	}
	committedState, err := preparedState.Commit(committedProof(preparedState, candidate))
	if err != nil {
		t.Fatal(err)
	}
	abortedState, err := opened(t).Abort(negative(opened(t)), AbortFailed)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		state State
	}{
		{"prepared", preparedState}, {"reconciling", unknown}, {"committed", committedState}, {"aborted", abortedState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := tc.state.Snapshot()
			if _, err := tc.state.BumpUndispatchedFence(undispatchedProof(tc.state)); err == nil {
				t.Fatal("already prepared, unknown or closed original gained a new execution fence")
			}
			if tc.state.Snapshot() != before {
				t.Fatal("refusal changed receipt or reservation")
			}
		})
	}
}

func TestUndispatchedFenceRejectsNonSequentialOrOverflowedCounters(t *testing.T) {
	for _, delta := range []int64{-1, 0, 2} {
		s := opened(t)
		proof := undispatchedProof(s)
		proof.NextFence = uint64(int64(proof.ExpectedFence) + delta)
		if _, err := s.BumpUndispatchedFence(proof); !errors.Is(err, ErrOverflow) {
			t.Fatalf("nonsequential next fence %d accepted: %v", proof.NextFence, err)
		}
	}
	for _, field := range []string{"fence", "control version"} {
		t.Run(field, func(t *testing.T) {
			v := opened(t).Snapshot()
			if field == "fence" {
				v.Fence = MaxSafeCounter
			} else {
				v.ControlVersion = MaxSafeCounter
			}
			s, err := RestoreState(v)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.BumpUndispatchedFence(undispatchedProof(s)); !errors.Is(err, ErrOverflow) {
				t.Fatalf("exhausted bounded counter accepted: %v", err)
			}
			if s.Snapshot() != v {
				t.Fatal("overflow changed original state")
			}
		})
	}
}
