package facade

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

// Knowledge-to-problem mapping only; this does not simulate a database or
// certify any commit/identity behavior. Real TCP loss has a separate PG test.
func TestPerformanceQuoteReadProbeUnknownUsesStableOutcomeCode(t *testing.T) {
	probe := &policyProbeOutcome{knowledge: Reconciling}
	p := NewPublicCore(PublicCoreConfig{UnitOfWork: probe})
	_, err := p.performanceQuoteKnownRollback(context.Background(), PublicRequest{}, commerce.PerformanceQuoteOriginalQuery{}, commerce.ErrPerformanceQuoteReviewRequired)
	var failure PublicFailure
	if !errors.As(err, &failure) || failure.Code != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || failure.Status != 503 || probe.calls != 1 {
		t.Fatal("unknown read probe changed recovery semantics", err, probe.calls)
	}
}

func quoteApprovalFixture(t *testing.T) (CustomerPerformanceCatalog, *domain.PerformancePolicySnapshot, commerce.PerformanceQuoteFundingInputs, commerce.PerformanceQuoteRequest) {
	t.Helper()
	_, stored, _ := policyUnitFixture(t)
	source := stored.result.Snapshot
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(source.DefinitionJSON, &definition) != nil {
		t.Fatal("policy fixture")
	}
	policy, err := domain.NewPerformancePolicy(definition)
	if err != nil {
		t.Fatal(err)
	}
	projected, err := domain.ProjectCustomerPerformanceCatalog(policy)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := canonical(mustPolicyJSON(projected))
	hash := domain.PerformancePolicyRawHash(raw)
	catalog := CustomerPerformanceCatalog{Definition: projected, ContentHash: hash, ETag: `"dreamecho-capability-catalog-` + strings.TrimPrefix(hash, "sha256:") + `"`}
	now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	mode := "quick_chat"
	inputs := commerce.PerformanceQuoteFundingInputs{Account: commerce.PerformanceAccountInputs{OwnerScopeHash: "sha256:" + strings.Repeat("a", 64), EvaluatedAt: now, EntitlementRevision: 7, GrantedModeKeys: []string{mode}, Periods: []commerce.CurrentPerformanceEntitlementPeriod{{PeriodID: "de_entitlement_period_00000000000000000000000001", ValidFrom: "2026-10-01T00:00:00Z", ValidUntil: "2026-11-01T00:00:00Z", State: "active", BenefitsAvailable: true, GrantedModeKeys: []string{mode}}}, Preferences: commerce.PerformancePreferenceSnapshot{Definition: commerce.PerformancePreferenceDefinition{SchemaVersion: "1", OfferSelections: []commerce.PerformanceOfferSelection{}}, Metadata: commerce.PerformancePreferenceMetadata{ETag: `"observed-preference"`}}}}
	request := commerce.PerformanceQuoteRequest{OwnerScopeHash: inputs.Account.OwnerScopeHash, CatalogTag: catalog.ETag, PreferenceTag: inputs.Account.Preferences.Metadata.ETag, EntitlementRevision: 7, Task: commerce.PerformanceQuoteTask{Selection: commerce.PerformanceOfferSelection{Capability: "chat_text", ModeKey: &mode, OfferKey: "chat_text_quick_chat_offer"}}}
	return catalog, &source, inputs, request
}

func TestPerformanceQuoteApprovalRejectsEachStaleWitness(t *testing.T) {
	for _, field := range []string{"owner", "catalog", "preference", "entitlement"} {
		t.Run(field, func(t *testing.T) {
			catalog, source, funding, request := quoteApprovalFixture(t)
			switch field {
			case "owner":
				request.OwnerScopeHash = "sha256:" + strings.Repeat("b", 64)
			case "catalog":
				request.CatalogTag += "changed"
			case "preference":
				request.PreferenceTag += "changed"
			case "entitlement":
				request.EntitlementRevision++
			}
			if _, err := approvedPerformanceRetailQuote(catalog, source, funding, request); !errors.Is(err, commerce.ErrPerformanceQuoteReviewRequired) {
				t.Fatalf("stale %s accepted: %v", field, err)
			}
		})
	}
}

func TestPerformanceQuoteApprovalUsesExactRetailUnitsAndDetachedInputs(t *testing.T) {
	catalog, source, funding, request := quoteApprovalFixture(t)
	approved, err := approvedPerformanceRetailQuote(catalog, source, funding, request)
	if err != nil {
		t.Fatal(err)
	}
	if approved.RetailBaseUnits.String() != "9007199254740993" || len(approved.RequiredModeKeys) != 1 || approved.RequiredModeKeys[0] != "quick_chat" || len(approved.SupportingPeriods) != 1 {
		t.Fatalf("wrong retail/support projection: %+v", approved)
	}
	if approved.Funding.Account.EntitlementRevision != 7 || len(approved.CanonicalCatalogJSON) == 0 {
		t.Fatal("detachment discarded the fresh-memory-only funding or catalog authority")
	}
	*request.Task.Selection.ModeKey = "soul_mate"
	funding.Account.Periods[0].GrantedModeKeys[0] = "soul_mate"
	if *approved.Selection.ModeKey != "quick_chat" || approved.SupportingPeriods[0].GrantedModeKeys[0] != "quick_chat" {
		t.Fatal("approval aliases mutable caller state")
	}
}

func TestPerformanceQuoteApprovalRejectsImplicitTierInheritance(t *testing.T) {
	catalog, source, funding, request := quoteApprovalFixture(t)
	funding.Account.GrantedModeKeys = []string{"soul_mate"}
	funding.Account.Periods[0].GrantedModeKeys = []string{"soul_mate"}
	if _, err := approvedPerformanceRetailQuote(catalog, source, funding, request); !errors.Is(err, commerce.ErrPerformanceSelectionUnavailable) {
		t.Fatalf("higher tier silently granted quick: %v", err)
	}
}

func TestPerformanceQuoteApprovalPinsLatestSupportingPeriodWithASCTie(t *testing.T) {
	catalog, source, funding, request := quoteApprovalFixture(t)
	old := funding.Account.Periods[0]
	newer := old
	newer.PeriodID = "de_entitlement_period_00000000000000000000000003"
	newer.ValidFrom = "2026-10-30T00:00:00Z"
	newer.ValidUntil = "2026-10-31T12:01:00.000000123Z"
	tied := newer
	tied.PeriodID = "de_entitlement_period_00000000000000000000000002"
	funding.Account.Periods = []commerce.CurrentPerformanceEntitlementPeriod{old, newer, tied}
	approved, err := approvedPerformanceRetailQuote(catalog, source, funding, request)
	if err != nil {
		t.Fatal(err)
	}
	if len(approved.SupportingPeriods) != 1 || approved.SupportingPeriods[0].PeriodID != tied.PeriodID || approved.AdmissionValidUntil == nil || approved.AdmissionValidUntil.Nanosecond() != 123 {
		t.Fatalf("wrong deterministic support/deadline: %+v", approved)
	}
}

func TestPerformanceQuoteApprovalRejectsIncoherentPrivatePublicProjection(t *testing.T) {
	catalog, source, funding, request := quoteApprovalFixture(t)
	catalog.Definition.Offers[0].FixedDiamondUnits = "1"
	if _, err := approvedPerformanceRetailQuote(catalog, source, funding, request); !errors.Is(err, commerce.ErrPerformanceQuoteUnavailable) {
		t.Fatalf("mismatched projection admitted: %v", err)
	}
}

func TestPerformanceQuoteApprovalDoesNotPromoteInternalOffers(t *testing.T) {
	catalog, source, funding, request := quoteApprovalFixture(t)
	request.Task.Selection = commerce.PerformanceOfferSelection{Capability: "director_text", OfferKey: "director_text_standard_offer"}
	if _, err := approvedPerformanceRetailQuote(catalog, source, funding, request); !errors.Is(err, commerce.ErrPerformanceSelectionUnavailable) {
		t.Fatalf("internal offer reached customer quote: %v", err)
	}
}

func TestPerformanceQuoteApprovalORWitnessUsesEnabledActiveMode(t *testing.T) {
	_, source, funding, request := quoteApprovalFixture(t)
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(source.DefinitionJSON, &definition) != nil {
		t.Fatal("source fixture")
	}
	for i := range definition.Modes {
		if definition.Modes[i].Key == domain.ExperienceQuickChat {
			definition.Modes[i].Enabled = false
		}
	}
	for i := range definition.Subscriptions {
		definition.Subscriptions[i].Enabled = false
	}
	for i := range definition.Offers {
		if definition.Offers[i].Key == "ugc_image_standard_offer" {
			definition.Offers[i].RequiredModeKeys = []domain.ExperienceModeKey{domain.ExperienceQuickChat, domain.ExperienceSoulMate}
		}
	}
	var err error
	source.DefinitionJSON, err = canonical(mustPolicyJSON(definition))
	if err != nil {
		t.Fatal(err)
	}
	source.Metadata.Revision++
	source.Metadata.ContentHash = domain.PerformancePolicyRawHash(source.DefinitionJSON)
	source.Metadata.ETag = domain.PerformancePolicyETag(source.Metadata)
	policy, err := domain.NewPerformancePolicy(definition)
	if err != nil {
		t.Fatal(err)
	}
	projection, err := domain.ProjectCustomerPerformanceCatalog(policy)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := canonical(mustPolicyJSON(projection))
	hash := domain.PerformancePolicyRawHash(raw)
	catalog := CustomerPerformanceCatalog{Definition: projection, ContentHash: hash, ETag: `"dreamecho-capability-catalog-` + strings.TrimPrefix(hash, "sha256:") + `"`}
	funding.Account.GrantedModeKeys = []string{"quick_chat", "soul_mate"}
	soul := funding.Account.Periods[0]
	soul.PeriodID = "de_entitlement_period_00000000000000000000000002"
	soul.GrantedModeKeys = []string{"soul_mate"}
	funding.Account.Periods = append(funding.Account.Periods, soul)
	request.CatalogTag = catalog.ETag
	request.Task.Selection = commerce.PerformanceOfferSelection{Capability: "ugc_image", OfferKey: "ugc_image_standard_offer"}
	approved, err := approvedPerformanceRetailQuote(catalog, source, funding, request)
	if err != nil {
		t.Fatal(err)
	}
	if len(approved.RequiredModeKeys) != 1 || approved.RequiredModeKeys[0] != "soul_mate" || len(approved.SupportingPeriods) != 1 || approved.SupportingPeriods[0].PeriodID != soul.PeriodID {
		t.Fatal("disabled granted mode chosen as OR witness", approved.RequiredModeKeys, approved.SupportingPeriods)
	}
}
