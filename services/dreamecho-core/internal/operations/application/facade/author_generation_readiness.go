package facade

import (
	"context"
	"strings"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type AuthorGenerationOfferAvailability struct {
	Available     bool    `json:"available"`
	ExecutionKind *string `json:"executionKind"`
	Reason        *string `json:"reason"`
}
type generationOfferAvailability = AuthorGenerationOfferAvailability

type AuthorGenerationOfferInspection struct {
	Capability   string
	OfferKey     string
	Availability AuthorGenerationOfferAvailability
}

// Installed facts are read under this request's current authorized transaction.
// They never allocate a claim or prove that an individual editor source is valid.
type PublicAuthorGenerationReadinessInspector interface {
	InspectAuthorGenerationOffers(context.Context, Scope, CustomerPerformanceCatalog) ([]AuthorGenerationOfferInspection, error)
}

func (p *PublicCore) projectAuthorGenerationReadiness(ctx context.Context, scope Scope, catalog CustomerPerformanceCatalog, account commerce.PerformanceAccountInputs) (generationReadiness, error) {
	if p.config.AuthorGenerationReadinessInspector == nil {
		return buildAuthorGenerationReadiness(catalog, account, nil)
	}
	facts, e := p.config.AuthorGenerationReadinessInspector.InspectAuthorGenerationOffers(ctx, scope, catalog)
	if e != nil {
		return generationReadiness{}, e
	}
	if len(facts) > 128 {
		return generationReadiness{}, commerce.ErrPerformanceOperationUnavailable
	}
	allowed := map[string]string{}
	for _, offer := range catalog.Definition.Offers {
		allowed[offer.Key] = string(offer.Capability)
	}
	indexed := map[string]AuthorGenerationOfferAvailability{}
	for _, fact := range facts {
		key := fact.Capability + ":" + fact.OfferKey
		if (fact.Capability != "ugc_text" && fact.Capability != "ugc_tags") || allowed[fact.OfferKey] != fact.Capability || !generationAvailabilityValid(fact.Availability) {
			return generationReadiness{}, commerce.ErrPerformanceOperationUnavailable
		}
		if _, duplicate := indexed[key]; duplicate {
			return generationReadiness{}, commerce.ErrPerformanceOperationUnavailable
		}
		indexed[key] = fact.Availability
	}
	return buildAuthorGenerationReadiness(catalog, account, func(capability, offer string) generationOfferAvailability {
		if fact, ok := indexed[capability+":"+offer]; ok {
			return fact
		}
		return generationOfferAvailability{Reason: generationReason("execution_not_configured")}
	})
}

// Until the actual source/control/recovery/funding executor is installed and
// verified, this read reports unavailable. A configured offer is never enough.
func (p *PublicCore) authorGenerationReadiness(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.performanceQuoteReady() || !p.config.CustomerPerformance.ready() {
		return PublicResponse{}, unavailable()
	}
	scope := ownerScope(r.Subject)
	var response PublicResponse
	knowledge, e := p.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		if e := p.performanceQuoteAdmission(tx, r, scope, true); e != nil {
			return e
		}
		if e := p.config.CustomerPerformance.LockPublishedPolicyRead(tx, scope); e != nil {
			return e
		}
		inputs, e := p.config.PerformanceQuotes.ReadFundingInputs(tx, chargeActor(r, "account_view", scope, ""))
		if e != nil {
			return e
		}
		catalog, _, e := p.config.CustomerPerformance.Current(tx, scope)
		if e != nil {
			return e
		}
		readiness, e := p.projectAuthorGenerationReadiness(tx, scope, catalog, inputs.Account)
		if e != nil {
			return e
		}
		response, e = p.performanceResponse(200, "PerformanceGenerationReadinessV1", readiness, "")
		if e != nil {
			return e
		}
		return p.performanceQuoteAdmission(tx, r, scope, false)
	})
	if knowledge == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, p.authorGenerationRollbackError(ctx, r, e)
	}
	if knowledge != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}

type generationEligibleOfferReadiness struct {
	OfferKey     string                      `json:"offerKey"`
	Availability generationOfferAvailability `json:"availability"`
}
type generationCapabilityReadiness struct {
	Capability     string                             `json:"capability"`
	Available      bool                               `json:"available"`
	Reason         *string                            `json:"reason"`
	EligibleOffers []generationEligibleOfferReadiness `json:"eligibleOffers"`
}
type generationReadinessBody struct {
	SchemaVersion       string                          `json:"schemaVersion"`
	PrincipalID         string                          `json:"principalId"`
	OwnerScopeHash      string                          `json:"ownerScopeHash"`
	EvaluatedAt         string                          `json:"evaluatedAt"`
	CatalogTag          string                          `json:"catalogTag"`
	EntitlementRevision uint64                          `json:"entitlementRevision"`
	PreferenceTag       string                          `json:"preferenceTag"`
	ReadinessVersion    string                          `json:"readinessVersion"`
	Capabilities        []generationCapabilityReadiness `json:"capabilities"`
}
type generationReadinessMetadata struct {
	ContentHash string `json:"contentHash"`
	Tag         string `json:"tag"`
}
type generationReadiness struct {
	Body     generationReadinessBody     `json:"body"`
	Metadata generationReadinessMetadata `json:"metadata"`
}

func generationReason(value string) *string { return &value }

var generationPrerequisitePrecedence = []string{"content_governance_unavailable", "operation_control_unavailable", "negative_recovery_unavailable", "quota_backend_unavailable", "funding_unavailable", "execution_not_configured"}

func generationReasonRank(reason *string) int {
	if reason != nil {
		for i, v := range generationPrerequisitePrecedence {
			if *reason == v {
				return i
			}
		}
	}
	return -1
}
func generationAvailabilityValid(v generationOfferAvailability) bool {
	if v.Available {
		return v.Reason == nil && v.ExecutionKind != nil && (*v.ExecutionKind == "production" || *v.ExecutionKind == "synthetic_fixture")
	}
	return v.ExecutionKind == nil && generationReasonRank(v.Reason) >= 0
}

// This is a pure projection of already authorized account/catalog state and
// installed infrastructure facts. It never probes by calling a paid provider,
// allocates funds/quota, chooses another offer, or grants execution authority.
func buildAuthorGenerationReadiness(catalog CustomerPerformanceCatalog, account commerce.PerformanceAccountInputs, inspect func(string, string) generationOfferAvailability) (generationReadiness, error) {
	out := generationReadiness{}
	if account.EvaluatedAt.IsZero() {
		return out, commerce.ErrPerformanceOperationUnavailable
	}
	catalogRaw, e := canonical(mustPolicyJSON(catalog.Definition))
	if e != nil || domain.PerformancePolicyRawHash(catalogRaw) != catalog.ContentHash || catalog.ETag != `"dreamecho-capability-catalog-`+strings.TrimPrefix(catalog.ContentHash, "sha256:")+`"` {
		return out, commerce.ErrPerformanceOperationUnavailable
	}
	resolution, e := domain.ResolveCustomerPerformance(customerResolutionInputs(catalog, account))
	if e != nil {
		return out, e
	}
	active := map[domain.ExperienceModeKey]bool{}
	for _, key := range resolution.ActiveModeKeys {
		active[key] = true
	}
	out.Body = generationReadinessBody{SchemaVersion: "1", PrincipalID: account.TargetPrincipalID, OwnerScopeHash: account.OwnerScopeHash, EvaluatedAt: account.EvaluatedAt.UTC().Format(time.RFC3339Nano), CatalogTag: catalog.ETag, EntitlementRevision: account.EntitlementRevision, PreferenceTag: account.Preferences.Metadata.ETag, Capabilities: []generationCapabilityReadiness{}}
	total := 0
	for _, capability := range []string{"ugc_text", "ugc_tags"} {
		item := generationCapabilityReadiness{Capability: capability, EligibleOffers: []generationEligibleOfferReadiness{}}
		enabled := 0
		for _, offer := range catalog.Definition.Offers {
			if string(offer.Capability) != capability {
				continue
			}
			enabled++
			eligible := len(offer.RequiredModeKeys) == 0
			for _, key := range offer.RequiredModeKeys {
				if active[key] {
					eligible = true
				}
			}
			if !eligible {
				continue
			}
			total++
			if total > 128 {
				return generationReadiness{}, commerce.ErrPerformanceOperationUnavailable
			}
			availability := generationOfferAvailability{Reason: generationReason("content_governance_unavailable")}
			if inspect != nil {
				availability = inspect(capability, offer.Key)
			}
			if !generationAvailabilityValid(availability) {
				return generationReadiness{}, commerce.ErrPerformanceOperationUnavailable
			}
			if availability.Available {
				item.Available = true
			} else if item.Reason == nil || generationReasonRank(availability.Reason) < generationReasonRank(item.Reason) {
				copy := *availability.Reason
				item.Reason = &copy
			}
			// Copy trusted facts so later callback mutation cannot alter the snapshot.
			if availability.Reason != nil {
				copy := *availability.Reason
				availability.Reason = &copy
			}
			if availability.ExecutionKind != nil {
				copy := *availability.ExecutionKind
				availability.ExecutionKind = &copy
			}
			item.EligibleOffers = append(item.EligibleOffers, generationEligibleOfferReadiness{OfferKey: offer.Key, Availability: availability})
		}
		if item.Available {
			item.Reason = nil
		} else if catalog.Definition.Kind == "not_configured" {
			item.Reason = generationReason("policy_not_configured")
		} else if enabled == 0 {
			item.Reason = generationReason("offer_unavailable")
		} else if len(item.EligibleOffers) == 0 {
			item.Reason = generationReason("no_eligible_offer")
		}
		out.Body.Capabilities = append(out.Body.Capabilities, item)
	}
	version, e := canonical(mustPolicyJSON(map[string]any{"kind": "dreamecho.authoring.performance.readiness.v1", "ownerScopeHash": out.Body.OwnerScopeHash, "catalogTag": out.Body.CatalogTag, "entitlementRevision": out.Body.EntitlementRevision, "preferenceTag": out.Body.PreferenceTag, "capabilities": out.Body.Capabilities}))
	if e != nil {
		return generationReadiness{}, e
	}
	out.Body.ReadinessVersion = domain.PerformancePolicyRawHash(version)
	raw, e := canonical(mustPolicyJSON(out.Body))
	if e != nil {
		return generationReadiness{}, e
	}
	out.Metadata.ContentHash = domain.PerformancePolicyRawHash(raw)
	out.Metadata.Tag = `"de-generation-readiness-v1-` + strings.TrimPrefix(out.Metadata.ContentHash, "sha256:") + `"`
	return out, nil
}
