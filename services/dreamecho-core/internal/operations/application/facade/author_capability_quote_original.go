package facade

import (
	"context"
	"errors"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

// Validate the original transaction's immutable evidence, never a newly
// calculated deadline or the current backend registration.
func authorCapabilityOriginal(ctx context.Context, reader authorCapabilityQuoteReader, scope Scope, request AuthorCapabilityQuoteRequest, original commerce.PerformanceQuoteOriginal) (AuthorCapabilityQuoteResult, error) {
	var out AuthorCapabilityQuoteResult
	if !original.Located || !routingDependencyPresent(reader) {
		return out, domain.ErrRoutingNotConfigured
	}
	quote := original.Record.Result
	frozen, err := reader.ReadAuthorCapabilityQuote(ctx, scope, quote.Quote.Metadata.QuoteID)
	if err != nil {
		return out, err
	}
	p := frozen.Plan
	hash, err := authorCapabilityObjectHash(p)
	if err != nil {
		return out, err
	}
	terms, err := capabilityQuoteProcurement(p)
	if err != nil {
		return out, err
	}
	if frozen.Scope != scope || p.Validate() != nil || frozen.PlanHash != hash || p.RequiredRole != "AUTHOR" || p.OwnerScopeHash != request.Request.OwnerScopeHash || p.InputHash != request.Request.Task.InputHash || p.Capability != request.Request.Task.Selection.Capability || p.PolicyHash != original.Record.Approval.SourcePolicy.ContentHash || p.QuoteID != quote.Quote.Metadata.QuoteID || p.QuoteContentHash != quote.Quote.Metadata.ContentHash || p.UserChargeUnits != quote.Quote.Terms.Price.ChargeUnits.String() || !jsonEqual(mustPolicyJSON(request.Request), mustPolicyJSON(original.Record.Command.Request)) || !jsonEqual(mustPolicyJSON(terms), mustPolicyJSON(quote.Quote.Terms.Procurement)) || !jsonEqual(frozen.QuoteJSON, mustPolicyJSON(quote)) || len(frozen.Backends) != len(p.Models) {
		return out, domain.ErrRoutingNotConfigured
	}
	var maxUpper uint64
	for i, b := range frozen.Backends {
		if !jsonEqual(mustPolicyJSON(b.Model), mustPolicyJSON(p.Models[i])) || b.MaxCallsPerMinute < 1 || b.MaxOutputTokens < 1 {
			return out, domain.ErrRoutingNotConfigured
		}
		if b.Model.UpperBoundMinor > maxUpper {
			maxUpper = b.Model.UpperBoundMinor
		}
	}
	c := request.Procurement
	if p.Pool.NormalCallLimit+p.Pool.ExtraCallLimit != c.MaxGenerationCalls || p.Pool.ExplicitBackupConsent != c.AllowBackup || (p.Pool.ExtraCallLimit == 1) != c.AllowUncertainPrimaryBackup || p.Pool.ReadOnlyPollCallLimit != c.MaxReadOnlyPollCalls {
		return out, domain.ErrRoutingOriginalConflict
	}
	if c.MaxGenerationCalls == 0 || maxUpper > 9007199254740991/uint64(c.MaxGenerationCalls) || p.Pool.UpperBoundMinor != maxUpper*uint64(c.MaxGenerationCalls) || p.Pool.MaxUnknownLiabilityMinor != maxUpper*(1+uint64(p.Pool.ExtraCallLimit)) || p.Pool.ReadOnlyPollUpperBoundMinor != 0 {
		return out, domain.ErrRoutingNotConfigured
	}
	return AuthorCapabilityQuoteResult{SchemaVersion: "2", Quote: quote, ProcurementPlan: p, PlanHash: hash, ExpiresAt: p.ValidUntil}, nil
}

// Preserve unknown knowledge first; return only explicitly classified errors
// for known rollbacks, leaving unexpected dependency failures unavailable.
func authorCapabilityQuoteOutcome(k domain.Knowledge, err error) error {
	if k == domain.Reconciling {
		return ErrReconciliationRequired
	}
	if k == domain.Committed && err == nil {
		return nil
	}
	if k != domain.KnownNotCommitted {
		return domain.ErrRoutingNotConfigured
	}
	for _, known := range []error{identity.ErrUnauthorized, identity.ErrForbidden, domain.ErrCapabilityProcurementInvalid, domain.ErrCapabilityProcurementExhausted, domain.ErrRoutingInvalid, domain.ErrRoutingOriginalConflict, commerce.ErrPerformanceQuoteInvalid, commerce.ErrPerformanceQuoteConflict} {
		if errors.Is(err, known) {
			return known
		}
	}
	return domain.ErrRoutingNotConfigured
}
