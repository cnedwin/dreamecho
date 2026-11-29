package facade

import (
	"context"
	commerceDomain "dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"dreamecho.local/core/platform/wire"
	"testing"
)

type authorHashRecordingStore struct {
	ports.AuthorCapabilityStore
	frozen domain.AuthorCapabilityFrozenQuote
}

func (s *authorHashRecordingStore) StoreAuthorCapabilityQuote(_ context.Context, frozen domain.AuthorCapabilityFrozenQuote) error {
	s.frozen = frozen
	return nil
}

func TestAuthorCapabilityFreezeQuoteStoresCanonicalPlanHash(t *testing.T) {
	request := authorCapabilityConstructed(t)
	plan := request.ProcurementPlan
	terms, err := capabilityQuoteProcurement(plan)
	if err != nil {
		t.Fatal(err)
	}
	units, err := commerceDomain.ParseCreditUnits(plan.UserChargeUnits)
	if err != nil {
		t.Fatal(err)
	}
	quote := commerceDomain.PerformanceQuoteWrite{}
	quote.Quote.Metadata.QuoteID = plan.QuoteID
	quote.Quote.Metadata.ContentHash = plan.QuoteContentHash
	quote.Quote.Terms.Price.ChargeUnits = units
	quote.Quote.Terms.Procurement = terms
	backends := make([]domain.AuthorCapabilityBackend, len(plan.Models))
	for i, m := range plan.Models {
		backends[i] = domain.AuthorCapabilityBackend{Model: m, MaxCallsPerMinute: 1, MaxOutputTokens: 128}
	}
	store := &authorHashRecordingStore{}
	service := &AuthorCapabilityService{config: AuthorCapabilityConfig{Enabled: true, Store: store}}
	if err = service.FreezeQuoteInTransaction(context.Background(), Scope{}, quote, plan, backends); err != nil {
		t.Fatal(err)
	}
	want, err := wire.CanonicalHash(mustPolicyJSON(plan))
	if err != nil || want == "" {
		t.Fatal("invalid canonical fixture", err)
	}
	if store.frozen.PlanHash != want {
		t.Fatalf("frozen plan hash differs from canonical original object")
	}
	if store.frozen.PlanHash != request.Authorization.PlanHash {
		t.Fatal("issued binding and frozen plan differ")
	}
}

func TestAuthorCapabilityFirstDispatchBindingUsesCanonicalOriginal(t *testing.T) {
	request := authorCapabilityConstructed(t)
	want, err := wire.CanonicalHash(mustPolicyJSON(request.FirstDispatch))
	if err != nil || want == "" || request.Authorization.FirstDispatchHash != want {
		t.Fatal("first dispatch binding differs from canonical original", err)
	}
	changed := request.FirstDispatch
	changed.RequestHash = "sha256:" + "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	other, err := wire.CanonicalHash(mustPolicyJSON(changed))
	if err != nil || other == want {
		t.Fatal("first dispatch hash failed to bind original")
	}
}
func TestAuthorCapabilityObjectHashRejectsUnencodableValue(t *testing.T) {
	if _, err := authorCapabilityObjectHash(map[string]any{"invalid": make(chan int)}); err == nil {
		t.Fatal("marshal failure must not become a hash")
	}
}
