package facade

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestPerformanceQuoteApprovalVisualModeSelection(t *testing.T) {
	for _, capability := range []string{"story_image", "story_video"} {
		for _, mode := range []string{"quick_chat", "deep_story", "soul_mate"} {
			t.Run(capability+"/"+mode, func(t *testing.T) {
				_, source, funding, request := quoteApprovalFixture(t)
				var definition domain.PerformancePolicyDefinitionV1
				if err := json.Unmarshal(source.DefinitionJSON, &definition); err != nil {
					t.Fatal(err)
				}
				for i := range definition.Modes {
					definition.Modes[i].Enabled = true
				}
				found := false
				for i := range definition.Offers {
					if definition.Offers[i].Key == capability+"_standard_offer" {
						definition.Offers[i].Enabled = true
						definition.Offers[i].UserSelectable = true
						definition.Offers[i].RequiredModeKeys = []domain.ExperienceModeKey{}
						found = true
					}
				}
				if !found {
					t.Fatal("visual offer missing")
				}
				for i := range definition.Models {
					if string(definition.Models[i].Capability) == capability {
						definition.Models[i].Enabled = true
					}
				}
				var err error
				source.DefinitionJSON, err = canonical(mustPolicyJSON(definition))
				if err != nil {
					t.Fatal(err)
				}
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
				raw, err := canonical(mustPolicyJSON(projection))
				if err != nil {
					t.Fatal(err)
				}
				hash := domain.PerformancePolicyRawHash(raw)
				catalog := CustomerPerformanceCatalog{Definition: projection, ContentHash: hash, ETag: `"dreamecho-capability-catalog-` + strings.TrimPrefix(hash, "sha256:") + `"`}
				funding.Account.GrantedModeKeys = []string{mode}
				funding.Account.Periods[0].GrantedModeKeys = []string{mode}
				request.CatalogTag = catalog.ETag
				request.Task.Selection = commerce.PerformanceOfferSelection{Capability: capability, ModeKey: &mode, OfferKey: capability + "_standard_offer"}
				before := mustPolicyJSON(funding.Account.Preferences)
				approved, err := approvedPerformanceRetailQuote(catalog, source, funding, request)
				if err != nil {
					t.Fatalf("valid visual selection rejected: %v", err)
				}
				if approved.Selection.ModeKey == nil || *approved.Selection.ModeKey != mode || len(approved.RequiredModeKeys) != 1 || approved.RequiredModeKeys[0] != mode || len(approved.SupportingPeriods) != 1 || approved.SupportingPeriods[0].PeriodID != funding.Account.Periods[0].PeriodID {
					t.Fatal("mode or supporting period not preserved")
				}
				if string(before) != string(mustPolicyJSON(funding.Account.Preferences)) {
					t.Fatal("saved preferences mutated")
				}
				funding.Account.GrantedModeKeys = []string{}
				funding.Account.Periods[0].GrantedModeKeys = []string{}
				if _, err = approvedPerformanceRetailQuote(catalog, source, funding, request); !errors.Is(err, commerce.ErrPerformanceSelectionUnavailable) {
					t.Fatalf("inactive mode accepted: %v", err)
				}
				invalid := "invalid_mode"
				request.Task.Selection.ModeKey = &invalid
				if _, err = approvedPerformanceRetailQuote(catalog, source, funding, request); !errors.Is(err, commerce.ErrPerformanceSelectionUnavailable) {
					t.Fatalf("invalid mode accepted: %v", err)
				}
			})
		}
	}
}
