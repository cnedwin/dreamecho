package facade

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

// This mapping consumes locked Core-owned sources. Caller input supplies only
// witnesses and an explicit public selection, never price, quota or routing.
func approvedPerformanceRetailQuote(catalog CustomerPerformanceCatalog, source *domain.PerformancePolicySnapshot, funding commerce.PerformanceQuoteFundingInputs, request commerce.PerformanceQuoteRequest) (commerce.ApprovedPerformanceQuote, error) {
	empty := commerce.ApprovedPerformanceQuote{}
	account := funding.Account
	if request.OwnerScopeHash != account.OwnerScopeHash || request.CatalogTag != catalog.ETag || request.PreferenceTag != account.Preferences.Metadata.ETag || request.EntitlementRevision != account.EntitlementRevision {
		return empty, commerce.ErrPerformanceQuoteReviewRequired
	}
	if source == nil || source.Validate() != nil || account.EvaluatedAt.IsZero() {
		return empty, commerce.ErrPerformanceQuoteUnavailable
	}
	var definition domain.PerformancePolicyDefinitionV1
	if json.Unmarshal(source.DefinitionJSON, &definition) != nil {
		return empty, commerce.ErrPerformanceQuoteUnavailable
	}
	policy, err := domain.NewPerformancePolicy(definition)
	if err != nil {
		return empty, commerce.ErrPerformanceQuoteUnavailable
	}
	projected, err := domain.ProjectCustomerPerformanceCatalog(policy)
	if err != nil {
		return empty, commerce.ErrPerformanceQuoteUnavailable
	}
	expected, err := canonical(mustPolicyJSON(projected))
	actual, actualErr := canonical(mustPolicyJSON(catalog.Definition))
	if err != nil || actualErr != nil || !bytes.Equal(expected, actual) || domain.PerformancePolicyRawHash(expected) != catalog.ContentHash || catalog.ETag != `"dreamecho-capability-catalog-`+strings.TrimPrefix(catalog.ContentHash, "sha256:")+`"` {
		return empty, commerce.ErrPerformanceQuoteUnavailable
	}
	// Reuse the same eligibility rules as saved preferences, but seed only this
	// explicit selection. An unrelated stale saved choice cannot retarget a quote.
	resolution := customerResolutionInputs(catalog, account)
	resolution.Preferences.SelectedModeKey = nil
	selection := request.Task.Selection
	publicSelection := domain.CustomerPreferredOffer{Capability: domain.PerformanceCapabilityKey(selection.Capability), OfferKey: selection.OfferKey}
	if selection.ModeKey != nil && selection.Capability != "story_image" && selection.Capability != "story_video" {
		mode := domain.ExperienceModeKey(*selection.ModeKey)
		publicSelection.ModeKey = &mode
	}
	resolution.Preferences.OfferSelections = []domain.CustomerPreferredOffer{publicSelection}
	if domain.ValidateNewPerformancePreference(resolution) != nil {
		return empty, commerce.ErrPerformanceSelectionUnavailable
	}
	resolved, err := domain.ResolveCustomerPerformance(resolution)
	if err != nil {
		return empty, commerce.ErrPerformanceQuoteUnavailable
	}
	activeModes := map[string]bool{}
	for _, mode := range resolved.ActiveModeKeys {
		activeModes[string(mode)] = true
	}
	if selection.ModeKey != nil && !activeModes[*selection.ModeKey] {
		return empty, commerce.ErrPerformanceSelectionUnavailable
	}
	var offer *domain.PerformanceOfferV1
	for i := range definition.Offers {
		if definition.Offers[i].Key == selection.OfferKey && string(definition.Offers[i].Capability) == selection.Capability && definition.Offers[i].Enabled && definition.Offers[i].UserSelectable {
			offer = &definition.Offers[i]
			break
		}
	}
	if offer == nil {
		return empty, commerce.ErrPerformanceSelectionUnavailable
	}
	var units commerce.CreditUnits
	if json.Unmarshal(mustPolicyJSON(offer.FixedDiamondUnits), &units) != nil {
		return empty, commerce.ErrPerformanceQuoteUnavailable
	}
	approved := commerce.ApprovedPerformanceQuote{
		OwnerScopeHash: account.OwnerScopeHash, CatalogTag: catalog.ETag, PreferenceTag: account.Preferences.Metadata.ETag,
		EntitlementRevision: account.EntitlementRevision, PreferenceRevision: account.Preferences.Metadata.Revision, SourcePolicy: commerce.PerformancePolicyReference{PolicyID: source.Metadata.PolicyID, Revision: source.Metadata.Revision, ContentHash: source.Metadata.ContentHash},
		PolicyETag: source.Metadata.ETag, Selection: selection, RetailBaseUnits: units,
		OfferQuotaPolicyKeys: append([]string{}, offer.QuotaPolicyKeys...), CurrentQuotaPolicies: []commerce.PerformanceQuotaSnapshot{}, Funding: funding,
		RequiredModeKeys: []string{}, SupportingPeriods: []commerce.CurrentPerformanceEntitlementPeriod{}, CanonicalCatalogJSON: expected,
	}
	for _, rule := range definition.QuotaPolicies {
		q := commerce.PerformanceQuotaSnapshot{Key: rule.Key, Capability: string(rule.Capability), Scope: rule.Scope, OfferKey: rule.OfferKey, DailyHardLimit: rule.DailyHardLimit, MonthlyHardLimit: rule.MonthlyHardLimit, DailyFreeLimit: rule.DailyFreeLimit, MonthlyFreeLimit: rule.MonthlyFreeLimit}
		if rule.ModeKey != nil {
			value := string(*rule.ModeKey)
			q.ModeKey = &value
		}
		approved.CurrentQuotaPolicies = append(approved.CurrentQuotaPolicies, q)
	}
	required := map[string]bool{}
	if selection.ModeKey != nil {
		required[*selection.ModeKey] = true
	}
	// Offer requirements are OR. Pin one deterministic eligible witness instead
	// of converting them to AND or assuming a more expensive tier grants another.
	if len(offer.RequiredModeKeys) > 0 {
		found := false
		for _, mode := range []string{"quick_chat", "deep_story", "soul_mate"} {
			for _, configured := range offer.RequiredModeKeys {
				if string(configured) == mode && activeModes[mode] {
					required[mode], found = true, true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			return empty, commerce.ErrPerformanceSelectionUnavailable
		}
	}
	bound := func(value time.Time) {
		if approved.AdmissionValidUntil == nil || value.Before(*approved.AdmissionValidUntil) {
			copy := value
			approved.AdmissionValidUntil = &copy
		}
	}
	if account.NextTransitionAt != nil {
		bound(*account.NextTransitionAt)
	}
	seenPeriods := map[string]bool{}
	for _, mode := range []string{"quick_chat", "deep_story", "soul_mate"} {
		if !required[mode] {
			continue
		}
		approved.RequiredModeKeys = append(approved.RequiredModeKeys, mode)
		candidates := []commerce.CurrentPerformanceEntitlementPeriod{}
		for _, period := range account.Periods {
			from, ef := time.Parse(time.RFC3339Nano, period.ValidFrom)
			until, eu := time.Parse(time.RFC3339Nano, period.ValidUntil)
			if ef == nil && eu == nil && period.State == "active" && period.BenefitsAvailable && !from.After(account.EvaluatedAt) && until.After(account.EvaluatedAt) && quoteStringContains(period.GrantedModeKeys, mode) {
				candidates = append(candidates, period)
			}
		}
		sort.Slice(candidates, func(i, j int) bool {
			a, _ := time.Parse(time.RFC3339Nano, candidates[i].ValidFrom)
			b, _ := time.Parse(time.RFC3339Nano, candidates[j].ValidFrom)
			if a.Equal(b) {
				return candidates[i].PeriodID < candidates[j].PeriodID
			}
			return a.After(b)
		})
		if len(candidates) == 0 {
			return empty, commerce.ErrPerformanceSelectionUnavailable
		}
		chosen := candidates[0]
		until, _ := time.Parse(time.RFC3339Nano, chosen.ValidUntil)
		bound(until)
		if !seenPeriods[chosen.PeriodID] {
			approved.SupportingPeriods = append(approved.SupportingPeriods, chosen)
			seenPeriods[chosen.PeriodID] = true
		}
	}
	// DTO snapshots must not share slices, optional pointers or raw metadata with
	// request/state projections that the caller may subsequently reuse or edit.
	raw, err := json.Marshal(approved)
	if err != nil || json.Unmarshal(raw, &empty) != nil {
		return commerce.ApprovedPerformanceQuote{}, commerce.ErrPerformanceQuoteUnavailable
	}
	// These fields are intentionally excluded from persisted private snapshots;
	// they still carry fresh in-memory authority until quote compilation ends.
	raw, err = json.Marshal(funding)
	if err != nil || json.Unmarshal(raw, &empty.Funding) != nil {
		return commerce.ApprovedPerformanceQuote{}, commerce.ErrPerformanceQuoteUnavailable
	}
	empty.CanonicalCatalogJSON = append([]byte{}, expected...)
	return empty, nil
}

func quoteStringContains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
