package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestRestoreRejectsUnflaggedHiddenPreparedAndReceiptValues(t *testing.T) {
	s := opened(t)
	_, p := prepared(t, s)
	for _, tc := range []struct {
		name   string
		change func(*StateSnapshot)
	}{
		{"hidden prepared", func(v *StateSnapshot) { v.Prepared = p }},
		{"hidden commit receipt", func(v *StateSnapshot) { v.CommitReceipt = committedProof(s, p) }},
		{"hidden abort receipt", func(v *StateSnapshot) { v.AbortReceipt = AbortReceipt{Identity: s.Identity()} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := s.Snapshot()
			tc.change(&v)
			if _, e := RestoreState(v); !errors.Is(e, ErrInvalid) {
				t.Fatalf("unflagged aggregate data accepted: %v", e)
			}
		})
	}
}

func TestAbortReplayRejectsChangedRecoveryDecisionRequest(t *testing.T) {
	s := opened(t)
	p := negative(s)
	a, e := s.Abort(p, AbortCancelled)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name   string
		change func(*NegativeProof)
	}{
		{"next fence", func(p *NegativeProof) { p.NextFence = 99 }},
		{"authority", func(p *NegativeProof) { p.AuthorityGeneration = 99 }},
		{"original control version", func(p *NegativeProof) { p.ExpectedControlVersion = 99 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := p
			tc.change(&changed)
			if _, e := a.Abort(changed, AbortCancelled); !errors.Is(e, ErrReceiptMismatch) {
				t.Fatalf("changed decision request replayed as original: %v", e)
			}
		})
	}
}

func TestDispatchRejectsBudgetFromAnotherOriginalTurn(t *testing.T) {
	s := opened(t)
	other := s.Identity()
	other.TurnID = "de_turn_" + strings.Repeat("1", 26)
	b, _ := NewBudget(other, 4, 1)
	if _, _, e := dispatch(t, s, NormalPool, 0).Consume(s, b, boundary(s)); !errors.Is(e, ErrReceiptMismatch) {
		t.Fatalf("another turn budget consumed: %v", e)
	}
}
