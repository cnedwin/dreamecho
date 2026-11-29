package facade

import (
	"context"
	"errors"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	commerceDomain "dreamecho.local/core/internal/commerce/domain"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type authorOriginalReader struct {
	frozen domain.AuthorCapabilityFrozenQuote
	calls  int
	err    error
}

func (r *authorOriginalReader) ReadAuthorCapabilityQuote(_ context.Context, _ Scope, _ string) (domain.AuthorCapabilityFrozenQuote, error) {
	r.calls++
	return r.frozen, r.err
}

func originalAuthorFixture(t *testing.T) (AuthorCapabilityQuoteRequest, commerce.PerformanceQuoteOriginal, *authorOriginalReader) {
	t.Helper()
	p := authorCapabilityConstructed(t).ProcurementPlan
	terms, err := capabilityQuoteProcurement(p)
	if err != nil {
		t.Fatal(err)
	}
	units, err := commerceDomain.ParseCreditUnits(p.UserChargeUnits)
	if err != nil {
		t.Fatal(err)
	}
	request := AuthorCapabilityQuoteRequest{SchemaVersion: "2", Procurement: domain.ImageVideoProcurementConsent{AllowBackup: true, AllowUncertainPrimaryBackup: true, MaxGenerationCalls: 3}}
	request.Request.OwnerScopeHash = p.OwnerScopeHash
	request.Request.Task.InputHash = p.InputHash
	request.Request.Task.Selection.Capability = p.Capability
	var original commerce.PerformanceQuoteOriginal
	original.Located = true
	original.Record.Command.Request = request.Request
	original.Record.Approval.SourcePolicy.ContentHash = p.PolicyHash
	original.Record.Result.Kind = "located"
	original.Record.Result.Quote.Metadata.QuoteID = p.QuoteID
	original.Record.Result.Quote.Metadata.ContentHash = p.QuoteContentHash
	original.Record.Result.Quote.Terms.Price.ChargeUnits = units
	original.Record.Result.Quote.Terms.Procurement = terms
	h, err := authorCapabilityObjectHash(p)
	if err != nil {
		t.Fatal(err)
	}
	backends := make([]domain.AuthorCapabilityBackend, len(p.Models))
	for i, m := range p.Models {
		backends[i] = domain.AuthorCapabilityBackend{Model: m, MaxCallsPerMinute: 1, MaxOutputTokens: 1}
	}
	reader := &authorOriginalReader{frozen: domain.AuthorCapabilityFrozenQuote{Plan: p, PlanHash: h, Backends: backends, QuoteJSON: mustPolicyJSON(original.Record.Result)}}
	return request, original, reader
}

func TestAuthorCapabilityOriginalPreservesPlanAndRejectsAlterations(t *testing.T) {
	q, original, reader := originalAuthorFixture(t)
	out, err := authorCapabilityOriginal(context.Background(), reader, Scope{}, q, original)
	if err != nil || out.PlanHash != reader.frozen.PlanHash || out.ProcurementPlan.DeadlineAt != reader.frozen.Plan.DeadlineAt || reader.calls != 1 {
		t.Fatalf("original not preserved: %v", err)
	}
	for _, mutate := range []func(*AuthorCapabilityQuoteRequest){
		func(v *AuthorCapabilityQuoteRequest) { v.Procurement.AllowBackup = false },
		func(v *AuthorCapabilityQuoteRequest) { v.Procurement.AllowUncertainPrimaryBackup = false },
		func(v *AuthorCapabilityQuoteRequest) { v.Procurement.MaxGenerationCalls++ },
		func(v *AuthorCapabilityQuoteRequest) { v.Procurement.MaxReadOnlyPollCalls++ },
	} {
		changed := q
		mutate(&changed)
		if _, err = authorCapabilityOriginal(context.Background(), reader, Scope{}, changed, original); !errors.Is(err, domain.ErrRoutingOriginalConflict) {
			t.Fatalf("changed consent: %v", err)
		}
	}
	reader.frozen.PlanHash = "wrong"
	if _, err = authorCapabilityOriginal(context.Background(), reader, Scope{}, q, original); !errors.Is(err, domain.ErrRoutingNotConfigured) {
		t.Fatal("bad hash accepted", err)
	}
	reader.frozen.PlanHash = out.PlanHash
	reader.frozen.Backends[0].MaxOutputTokens = 0
	if _, err = authorCapabilityOriginal(context.Background(), reader, Scope{}, q, original); !errors.Is(err, domain.ErrRoutingNotConfigured) {
		t.Fatal("bad backend accepted", err)
	}
}

func TestAuthorCapabilityQuoteOutcomePreservesUnknownAndKnownErrors(t *testing.T) {
	for _, e := range []error{identity.ErrUnauthorized, identity.ErrForbidden, commerce.ErrPerformanceQuoteConflict, commerce.ErrPerformanceQuoteInvalid, domain.ErrCapabilityProcurementInvalid, domain.ErrRoutingOriginalConflict} {
		if !errors.Is(authorCapabilityQuoteOutcome(domain.KnownNotCommitted, e), e) {
			t.Fatalf("lost known error %v", e)
		}
		if !errors.Is(authorCapabilityQuoteOutcome(domain.Reconciling, e), ErrReconciliationRequired) {
			t.Fatalf("lost unknown for %v", e)
		}
	}
	if authorCapabilityQuoteOutcome(domain.Committed, nil) != nil {
		t.Fatal("committed success rejected")
	}
	if !errors.Is(authorCapabilityQuoteOutcome(domain.KnownNotCommitted, errors.New("database")), domain.ErrRoutingNotConfigured) {
		t.Fatal("unknown dependency leaked")
	}
}

func TestAuthorCapabilityOriginalRejectsMismatchedFrozenEvidence(t *testing.T) {
	for name, change := range map[string]func(*commerce.PerformanceQuoteOriginal, *authorOriginalReader){
		"scope":       func(_ *commerce.PerformanceQuoteOriginal, r *authorOriginalReader) { r.frozen.Scope.TenantID = "other" },
		"quote bytes": func(_ *commerce.PerformanceQuoteOriginal, r *authorOriginalReader) { r.frozen.QuoteJSON = []byte(`{}`) },
		"policy": func(o *commerce.PerformanceQuoteOriginal, _ *authorOriginalReader) {
			o.Record.Approval.SourcePolicy.ContentHash = "other"
		},
		"parent id": func(o *commerce.PerformanceQuoteOriginal, _ *authorOriginalReader) {
			o.Record.Result.Quote.Metadata.QuoteID = "other"
		},
		"backend model": func(_ *commerce.PerformanceQuoteOriginal, r *authorOriginalReader) {
			r.frozen.Backends[0].Model.LogicalModelKey = "other"
		},
	} {
		t.Run(name, func(t *testing.T) {
			q, original, reader := originalAuthorFixture(t)
			change(&original, reader)
			if _, err := authorCapabilityOriginal(context.Background(), reader, Scope{}, q, original); !errors.Is(err, domain.ErrRoutingNotConfigured) {
				t.Fatalf("mismatched evidence accepted: %v", err)
			}
		})
	}
}
