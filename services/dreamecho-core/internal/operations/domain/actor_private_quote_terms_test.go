package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Source tests, NOT_RUN by the implementation worker.
func TestActorPrivateQuoteTermsHaveNoParentHashCycle(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	original := actorCastTestPlan(now)
	terms := original.ProcurementTerms()
	raw, e := json.Marshal(terms)
	if e != nil {
		t.Fatal(e)
	}
	var fields map[string]json.RawMessage
	if e = json.Unmarshal(raw, &fields); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"quoteId", "quoteHash", "scopeHash", "inputHash", "userChargeUnits", "expiresAt"} {
		if _, exists := fields[key]; exists {
			t.Fatalf("procurement child contains circular/duplicate parent %s", key)
		}
	}
	binding := ActorPrivateQuoteBinding{QuoteID: original.QuoteID, QuoteHash: original.QuoteHash, ScopeHash: original.ScopeHash, InputHash: original.InputHash, UserChargeUnits: original.UserChargeUnits, ExpiresAt: original.ExpiresAt}
	plan, e := BindActorPrivateQuote(terms, binding, now)
	if e != nil {
		t.Fatal(e)
	}
	terms.Actors[0].Stages[0].ModelKey = "mutated"
	if plan.Actors[0].Stages[0].ModelKey == "mutated" || original.Actors[0].Stages[0].ModelKey == "mutated" {
		t.Fatal("frozen quote aliases mutable actor configuration")
	}
	binding.QuoteHash = "sha256:" + strings.Repeat("b", 64)
	second, e := BindActorPrivateQuote(original.ProcurementTerms(), binding, now)
	if e != nil || second.QuoteHash == plan.QuoteHash {
		t.Fatal("actual second quote identity was not bound independently")
	}
}
func TestActorPrivateBindingCannotFundPartialOrExpiredPlan(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	p := actorCastTestPlan(now)
	q := ActorPrivateQuoteBinding{QuoteID: p.QuoteID, QuoteHash: p.QuoteHash, ScopeHash: p.ScopeHash, InputHash: p.InputHash, UserChargeUnits: p.UserChargeUnits, ExpiresAt: p.ExpiresAt}
	terms := p.ProcurementTerms()
	terms.Actors = terms.Actors[:2]
	if _, e := BindActorPrivateQuote(terms, q, now); e == nil {
		t.Fatal("six-call quote accepted omitted cast")
	}
	q.ExpiresAt = now
	if _, e := BindActorPrivateQuote(p.ProcurementTerms(), q, now); e == nil {
		t.Fatal("expired actual quote accepted")
	}
}
