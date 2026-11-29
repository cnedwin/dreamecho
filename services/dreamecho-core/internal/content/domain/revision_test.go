package domain_test

import (
	"dreamecho.local/core/internal/content/domain"
	"errors"
	"testing"
)

func TestContentRevisionCounterNeverWrapsOrSkips(t *testing.T) {
	for _, n := range []uint64{1, 2, domain.MaxRevision - 1} {
		got, e := domain.NextRevision(n)
		if e != nil || got != n+1 {
			t.Fatal(n, got, e)
		}
	}
	if got, e := domain.NextRevision(domain.MaxRevision); !errors.Is(e, domain.ErrRevisionLimit) || got != 0 {
		t.Fatal("maximum revision created a successor", got, e)
	}
	for _, n := range []uint64{0, domain.MaxRevision + 1} {
		if got, e := domain.NextRevision(n); !errors.Is(e, domain.ErrInvalid) || got != 0 {
			t.Fatal("invalid revision accepted", n, got, e)
		}
	}
}
