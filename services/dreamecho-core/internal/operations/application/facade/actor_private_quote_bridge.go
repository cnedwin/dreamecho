package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"errors"
	"time"
)

type ActorPrivateFrozenQuote struct {
	Kind     string               `json:"kind"`
	PlanHash string               `json:"planHash"`
	Plan     ActorPrivateCastPlan `json:"plan"`
}

// This is a typed bridge, not authorization to quote. The caller must have
// derived the complete cast from current actual World/configuration/routes in
// its existing guarded quote UOW before invoking Commerce.IssueQuote.
func BindActorPrivateProcurementApproval(approval commerce.ApprovedPerformanceQuote, terms ActorPrivateCastProcurementTerms, v CanonicalValidator) (commerce.ApprovedPerformanceQuote, error) {
	if !routingValidatorConfigured(v) || terms.Kind != "world_actor_cast" {
		return approval, domain.ErrActorPrivateUnavailable
	}
	for _, a := range terms.Actors {
		if a.Mode != "private_then_public" {
			return approval, domain.ErrActorPrivateUnavailable
		}
	}
	raw, e := json.Marshal(terms)
	if e != nil || v.Validate("#/$defs/ActorPrivateCastProcurementTermsV1", raw) != nil {
		return approval, domain.ErrActorPrivateUnavailable
	}
	raw, e = canonical(raw)
	if e != nil {
		return approval, e
	}
	decoded, e := commerce.DecodePerformanceQuoteProcurement(raw)
	if e != nil {
		return approval, e
	}
	approval.Procurement = decoded
	return approval, nil
}

// Call inside the SAME successful IssueQuote UOW. SQL independently requires
// the actual parent row to have been inserted by this transaction. An already
// frozen original is read and compared, never re-quoted or written again.
func (s *Service) FreezeIssuedActorPrivateCastQuote(ctx context.Context, scope Scope, issued commerce.PerformanceQuoteWrite, v CanonicalValidator) (ActorPrivateFrozenQuote, error) {
	var zero ActorPrivateFrozenQuote
	if !s.ready() || !routingValidatorConfigured(v) {
		return zero, domain.ErrActorPrivateUnavailable
	}
	store, ok := s.config.Store.(ports.ActorPrivateCastBudgetStore)
	if !ok {
		return zero, domain.ErrActorPrivateUnavailable
	}
	quote := issued.Quote
	if quote.Terms.SchemaVersion != "2" || quote.Terms.Procurement == nil || issued.Receipt.QuoteID != quote.Metadata.QuoteID || issued.Receipt.QuoteContentHash != quote.Metadata.ContentHash {
		return zero, domain.ErrActorPrivateRejected
	}
	raw, e := json.Marshal(quote.Terms.Procurement)
	if e != nil || v.Validate("#/$defs/ActorPrivateCastProcurementTermsV1", raw) != nil {
		return zero, domain.ErrActorPrivateRejected
	}
	var terms ActorPrivateCastProcurementTerms
	if json.Unmarshal(raw, &terms) != nil {
		return zero, domain.ErrActorPrivateRejected
	}
	for _, a := range terms.Actors {
		if a.Mode != "private_then_public" {
			return zero, domain.ErrActorPrivateUnavailable
		}
	}
	until, e := time.Parse(time.RFC3339Nano, quote.Metadata.ExpiresAt)
	if e != nil {
		return zero, domain.ErrActorPrivateRejected
	}
	binding := ActorPrivateQuoteBinding{QuoteID: quote.Metadata.QuoteID, QuoteHash: quote.Metadata.ContentHash, ScopeHash: quote.Terms.OwnerScopeHash, InputHash: quote.Terms.Task.InputHash, UserChargeUnits: quote.Terms.Price.ChargeUnits.String(), ExpiresAt: until}
	original, hash, e := store.ReadActorPrivateCastQuote(ctx, scope, binding.QuoteID)
	if e == nil {
		// Expired originals are still readable evidence and must never turn into a
		// new quote. Compare immutable parent/child fields without renewing expiry.
		if original.QuoteHash != binding.QuoteHash || original.ScopeHash != binding.ScopeHash || original.InputHash != binding.InputHash || original.UserChargeUnits != binding.UserChargeUnits || !original.ExpiresAt.Equal(binding.ExpiresAt) || jsonHash(original.ProcurementTerms()) != jsonHash(terms) || jsonHash(original) != hash {
			return zero, domain.ErrActorPrivateStale
		}
		return ActorPrivateFrozenQuote{"world_actor_cast", hash, original}, nil
	}
	if !errors.Is(e, domain.ErrNotFound) {
		return zero, e
	}
	plan, e := BindActorPrivateQuote(terms, binding, s.config.Now())
	if e != nil {
		return zero, e
	}
	hash, e = store.FreezeActorPrivateCastQuote(ctx, scope, plan)
	if e != nil {
		return zero, e
	}
	return ActorPrivateFrozenQuote{"world_actor_cast", hash, plan}, nil
}

// This method belongs immediately after the actual existing-wallet retail
// admission in TxA. There is no second hold and no alternate fingerprint.
func (s *Service) BindAcceptedActorPrivateCastQuote(ctx context.Context, scope Scope, id Identity, quoteID, planHash string) error {
	if !s.ready() || !engineHash(planHash) {
		return domain.ErrActorPrivateUnavailable
	}
	store, ok := s.config.Store.(ports.ActorPrivateCastBudgetStore)
	if !ok {
		return domain.ErrActorPrivateUnavailable
	}
	plan, actual, e := store.ReadActorPrivateCastQuote(ctx, scope, quoteID)
	if e != nil {
		return e
	}
	if actual != planHash || plan.Validate(s.config.Now()) != nil {
		return domain.ErrActorPrivateStale
	}
	for _, a := range plan.Actors {
		if a.Mode != "private_then_public" {
			return domain.ErrActorPrivateUnavailable
		}
	}
	return store.BindActorPrivateCastAdmission(ctx, ports.ActorPrivateCastAdmission{Scope: scope, Identity: domain.Identity(id), QuoteID: quoteID, PlanHash: planHash})
}
