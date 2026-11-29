package actorprivatehash_test

import (
	"dreamecho.local/core/internal/operations/adapters/actorprivatehash"
	"dreamecho.local/core/platform/wire"
	"testing"
)

func TestCanonicalHashCompatibility(t *testing.T) {
	h := actorprivatehash.Hasher{}
	for _, raw := range []string{`{"b":2,"a":1}`, `{"number":1e0,"zero":-0,"text":"<&雪"}`, `null`, `[]`, `{"a":1,"a":2}`, `{"a":`, `{"n":1e400}`, `{} {}`} {
		got, ge := h.CanonicalHash([]byte(raw))
		old, oe := wire.CanonicalHash([]byte(raw))
		if got != old || (ge == nil) != (oe == nil) {
			t.Fatalf("hash behavior changed for %q", raw)
		}
	}
}
