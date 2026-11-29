package facade

import (
	"context"
	"strings"
	"testing"

	"dreamecho.local/core/internal/commerce/domain"
)

// Sequencing tests only; database lock/commit correctness is tested separately.
type quoteConcurrentWinner struct {
	*quoteMemory
	winner domain.PerformanceQuoteOriginal
}

func (m *quoteConcurrentWinner) LockPerformanceQuoteOwner(ctx context.Context, a ChargeActor) error {
	m.original = m.winner
	return m.quoteMemory.LockPerformanceQuoteOwner(ctx, a)
}

func TestPerformanceQuoteDispositionDistinguishesConcurrentOriginal(t *testing.T) {
	s, m, actor, command, approval := quoteUnit(t)
	first, created, err := s.IssueQuoteWithDisposition(context.Background(), actor, command, approval)
	if err != nil || !created {
		t.Fatal("new quote disposition", created, err)
	}
	winner := m.original
	for _, concurrent := range []bool{false, true} {
		m.calls = nil
		if concurrent {
			m.original = domain.PerformanceQuoteOriginal{}
			s.store = &quoteConcurrentWinner{quoteMemory: m, winner: winner}
		}
		result, created, err := s.IssueQuoteWithDisposition(context.Background(), actor, command, approval)
		if err != nil || created || result.Receipt != first.Receipt {
			t.Fatal("original must never be marked newly created", concurrent, created, err)
		}
		want := "original"
		if concurrent {
			want = "original,owner,original"
		}
		if strings.Join(m.calls, ",") != want {
			t.Fatal("original performed fresh work", m.calls)
		}
	}
}

func TestPerformanceQuoteDispositionNeverMarksFailedWriteCreated(t *testing.T) {
	s, m, actor, command, approval := quoteUnit(t)
	m.tamper = true
	_, created, err := s.IssueQuoteWithDisposition(context.Background(), actor, command, approval)
	if err == nil || created {
		t.Fatal("unverified append reported created", created, err)
	}
}
