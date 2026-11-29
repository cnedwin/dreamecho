package facade

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

// Pure projection tests do not stand in for actual infrastructure probes or PG
// acceptance. Only trusted orchestration may supply installed readiness facts.
func generationReadinessFixture(t *testing.T) (CustomerPerformanceCatalog, commerce.PerformanceAccountInputs) {
	t.Helper()
	catalog, _, funding, _ := quoteApprovalFixture(t)
	account := funding.Account
	account.TargetPrincipalID = "de_principal_" + strings.Repeat("0", 26)
	account.Preferences.Metadata.ETag = `"dreamecho-performance-preferences-` + strings.Repeat("b", 64) + `"`
	catalog.Definition.Offers = []domain.CustomerPerformanceOffer{
		{Key: "generation_text_free", Capability: domain.PerformanceUGCText, RequiredModeKeys: []domain.ExperienceModeKey{}, FixedDiamondUnits: "0"},
		{Key: "generation_text_paid", Capability: domain.PerformanceUGCText, RequiredModeKeys: []domain.ExperienceModeKey{domain.ExperienceSoulMate}, FixedDiamondUnits: "2"},
		{Key: "generation_tags_free", Capability: domain.PerformanceUGCTags, RequiredModeKeys: []domain.ExperienceModeKey{}, FixedDiamondUnits: "0"},
	}
	generationReadinessCatalogProof(t, &catalog)
	return catalog, account
}
func generationReadinessCatalogProof(t *testing.T, catalog *CustomerPerformanceCatalog) {
	t.Helper()
	raw, e := canonical(mustPolicyJSON(catalog.Definition))
	if e != nil {
		t.Fatal(e)
	}
	catalog.ContentHash = domain.PerformancePolicyRawHash(raw)
	catalog.ETag = `"dreamecho-capability-catalog-` + strings.TrimPrefix(catalog.ContentHash, "sha256:") + `"`
}
func TestAuthorGenerationReadinessOnlyIncludesCurrentlyEligiblePublicOffers(t *testing.T) {
	catalog, account := generationReadinessFixture(t)
	calls := []string{}
	result, e := buildAuthorGenerationReadiness(catalog, account, func(capability, offer string) generationOfferAvailability {
		calls = append(calls, offer)
		return generationOfferAvailability{Reason: generationReason("execution_not_configured")}
	})
	if e != nil {
		t.Fatal(e)
	}
	if len(calls) != 2 || calls[0] != "generation_text_free" || calls[1] != "generation_tags_free" || len(result.Body.Capabilities) != 2 || len(result.Body.Capabilities[0].EligibleOffers) != 1 {
		t.Fatal("ineligible model probed or declaration order lost", calls)
	}
	if result.Body.Capabilities[0].Available || *result.Body.Capabilities[0].Reason != "execution_not_configured" {
		t.Fatal("config-only catalog asserted live execution")
	}
}
func TestAuthorGenerationReadinessVersionExcludesClockButBodyProofIncludesIt(t *testing.T) {
	catalog, account := generationReadinessFixture(t)
	one, e := buildAuthorGenerationReadiness(catalog, account, nil)
	if e != nil {
		t.Fatal(e)
	}
	account.EvaluatedAt = account.EvaluatedAt.Add(time.Nanosecond)
	two, e := buildAuthorGenerationReadiness(catalog, account, nil)
	if e != nil {
		t.Fatal(e)
	}
	if one.Body.ReadinessVersion != two.Body.ReadinessVersion || one.Metadata.ContentHash == two.Metadata.ContentHash || one.Metadata.Tag == two.Metadata.Tag {
		t.Fatal("clock confused semantic readiness version and body proof")
	}
	service, _, _ := policyUnitFixture(t)
	raw, _ := json.Marshal(two)
	if e = service.validator.Validate("#/$defs/PerformanceGenerationReadinessV1", raw); e != nil {
		t.Fatal("projection violates actual contract", e)
	}
	body, _ := canonical(mustPolicyJSON(two.Body))
	if domain.PerformancePolicyRawHash(body) != two.Metadata.ContentHash {
		t.Fatal("body proof mismatch")
	}
}
func TestAuthorGenerationReadinessAggregatesStrictPrerequisitePrecedence(t *testing.T) {
	catalog, account := generationReadinessFixture(t)
	catalog.Definition.Offers = append([]domain.CustomerPerformanceOffer{{Key: "generation_text_other", Capability: domain.PerformanceUGCText, RequiredModeKeys: []domain.ExperienceModeKey{}, FixedDiamondUnits: "1"}}, catalog.Definition.Offers...)
	generationReadinessCatalogProof(t, &catalog)
	result, e := buildAuthorGenerationReadiness(catalog, account, func(capability, offer string) generationOfferAvailability {
		if offer == "generation_text_other" {
			return generationOfferAvailability{Reason: generationReason("funding_unavailable")}
		}
		return generationOfferAvailability{Reason: generationReason("negative_recovery_unavailable")}
	})
	if e != nil || *result.Body.Capabilities[0].Reason != "negative_recovery_unavailable" {
		t.Fatal("first offer hid earlier failing safety prerequisite", e)
	}
	_, e = buildAuthorGenerationReadiness(catalog, account, func(string, string) generationOfferAvailability { return generationOfferAvailability{Available: true} })
	if e == nil {
		t.Fatal("available fact without actual execution kind admitted")
	}
}
