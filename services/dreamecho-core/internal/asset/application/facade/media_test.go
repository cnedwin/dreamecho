package facade

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/asset/domain"
)

func TestMediaByteRangesAreBounded(t *testing.T) {
	for _, c := range []struct {
		rangeValue        string
		total, start, end int64
		valid             bool
	}{
		{"", 10, 0, 9, true}, {"bytes=2-5", 10, 2, 5, true}, {"bytes=7-", 10, 7, 9, true}, {"bytes=-4", 10, 6, 9, true}, {"bytes=0-999", 10, 0, 9, true}, {"bytes=-100", 10, 0, 9, true},
		{"", domain.MaxRangeBytes + 1, 0, 0, false}, {"bytes=0-1048576", domain.MaxRangeBytes + 1, 0, 0, false}, {"bytes=0-1,4-5", 10, 0, 0, false}, {"bytes=10-", 10, 0, 0, false}, {"bytes=3-2", 10, 0, 0, false}, {"bytes=-0", 10, 0, 0, false}, {"bytes=01-2", 10, 0, 0, false}, {"bytes=+1-2", 10, 0, 0, false}, {"items=0-1", 10, 0, 0, false}, {"bytes=0-1", 0, 0, 0, false},
	} {
		t.Run(c.rangeValue+strings.Repeat("x", int(c.total%3)), func(t *testing.T) {
			a, b, e := ByteRange(c.rangeValue, c.total)
			if c.valid {
				if e != nil || a != c.start || b != c.end {
					t.Fatalf("range=%q got %d-%d %v", c.rangeValue, a, b, e)
				}
			} else if !errors.Is(e, ErrRange) {
				t.Fatalf("unsafe range admitted: %q", c.rangeValue)
			}
		})
	}
}
func TestMediaLeaseRejectsTamperingAndLateTime(t *testing.T) {
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	s, _ := NewService(Config{LeaseKey: []byte(strings.Repeat("x", 32)), Now: func() time.Time { return now }})
	b := domain.LeaseBinding{Version: 1, OwnerHash: "owner", IssuedAt: now, ExpiresAt: now.Add(15 * time.Second)}
	token, e := s.seal(b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.unseal(token); e != nil {
		t.Fatal(e)
	}
	p := strings.Split(token, ".")
	p[0] = "A" + p[0][1:]
	if _, e = s.unseal(strings.Join(p, ".")); !errors.Is(e, ErrRevoked) {
		t.Fatal("tampered lease accepted")
	}
	now = now.Add(15 * time.Second)
	if _, e = s.unseal(token); !errors.Is(e, ErrRevoked) {
		t.Fatal("expired lease accepted")
	}
	b.IssuedAt = now
	b.ExpiresAt = now.Add(16 * time.Second)
	token, _ = s.seal(b)
	if _, e = s.unseal(token); !errors.Is(e, ErrRevoked) {
		t.Fatal("oversized lease window accepted")
	}
}
func TestMediaCueOffsetsPreserveNewAndOriginalNumberTypes(t *testing.T) {
	for _, c := range []struct {
		value any
		want  uint64
		valid bool
	}{{json.Number("3000"), 3000, true}, {uint64(6000), 6000, true}, {0, 0, true}, {json.Number("3.5"), 0, false}, {-1, 0, false}, {json.Number("9007199254740992"), 0, false}} {
		got, ok := number(c.value)
		if ok != c.valid || ok && got != c.want {
			t.Fatalf("offset %v => %d %t", c.value, got, ok)
		}
	}
	if a, b := mediaCueID("one", "binding"), mediaCueID("two", "binding"); a == b || !typed(a, "cue") || !typed(b, "cue") {
		t.Fatal("media identities are not deterministic per original plan")
	}
}
