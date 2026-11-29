package domain

import "time"

type ActorPrivateStagePlan struct {
	Stage                   string `json:"stage"`
	DispatchID              string `json:"dispatchId"`
	ProviderCallID          string `json:"providerCallId"`
	ModelKey                string `json:"modelKey"`
	RouteHash               string `json:"routeHash"`
	AuthorizationID         string `json:"authorizationId"`
	OutputRightsHash        string `json:"outputRightsHash"`
	SupplierUpperBoundMinor uint64 `json:"supplierUpperBoundMinor"`
	MaxOutputTokens         uint64 `json:"maxOutputTokens"`
}
type ActorPrivateCastMember struct {
	ActorCharacterID           string                  `json:"actorCharacterId"`
	Mode                       string                  `json:"mode"`
	PrivateReadConsentHash     string                  `json:"privateReadConsentHash"`
	PrivatePlanningConsentHash string                  `json:"privatePlanningConsentHash"`
	Stages                     []ActorPrivateStagePlan `json:"stages"`
}
type ActorPrivateCastPlan struct {
	SchemaVersion             string                   `json:"schemaVersion"`
	QuoteID                   string                   `json:"quoteId"`
	QuoteHash                 string                   `json:"quoteHash"`
	ScopeHash                 string                   `json:"scopeHash"`
	InputHash                 string                   `json:"inputHash"`
	ReleaseHash               string                   `json:"releaseHash"`
	UserChargeUnits           string                   `json:"userChargeUnits"`
	SupplierCurrency          string                   `json:"supplierCurrency"`
	SupplierPoolMinor         uint64                   `json:"supplierPoolMinor"`
	NormalCallLimit           uint64                   `json:"normalCallLimit"`
	ExtraCallLimit            uint64                   `json:"extraCallLimit"`
	ExtraSupplierPoolMinor    uint64                   `json:"extraSupplierPoolMinor"`
	ExplicitPublicOnlyConsent bool                     `json:"explicitPublicOnlyConsent"`
	Actors                    []ActorPrivateCastMember `json:"actors"`
	ExpiresAt                 time.Time                `json:"expiresAt"`
}

// No assumed four-call legacy budget and no silent cast truncation. An extra
// pool is frozen for separately authorized recovery; it does not fund the plan.
func (p ActorPrivateCastPlan) Validate(now time.Time) error {
	if p.SchemaVersion != "1" || !ValidPerformancePolicyID(p.QuoteID, "perfquote") || len(p.Actors) < 1 || len(p.Actors) > 16 || now.IsZero() || !now.Before(p.ExpiresAt) || p.NormalCallLimit < 1 || p.NormalCallLimit > 32 || p.ExtraCallLimit > 1 || p.SupplierPoolMinor < 1 || p.SupplierPoolMinor > capabilityMaxCounter || p.ExtraSupplierPoolMinor > capabilityMaxCounter || p.SupplierPoolMinor > capabilityMaxCounter-p.ExtraSupplierPoolMinor || !validCapabilityProcurementCurrency(p.SupplierCurrency) {
		return ErrActorPrivateUnavailable
	}
	if (p.ExtraCallLimit == 0) != (p.ExtraSupplierPoolMinor == 0) {
		return ErrActorPrivateUnavailable
	}
	for _, h := range []string{p.QuoteHash, p.ScopeHash, p.InputHash, p.ReleaseHash} {
		if !validCapabilityProcurementHash(h) {
			return ErrActorPrivateUnavailable
		}
	}
	if p.UserChargeUnits == "" || len(p.UserChargeUnits) > 18 || len(p.UserChargeUnits) > 1 && p.UserChargeUnits[0] == '0' {
		return ErrActorPrivateUnavailable
	}
	for _, r := range p.UserChargeUnits {
		if r < '0' || r > '9' {
			return ErrActorPrivateUnavailable
		}
	}
	actors, dispatches, calls := map[string]bool{}, map[string]bool{}, map[string]bool{}
	authorizations := map[string]bool{}
	var count, total uint64
	for _, a := range p.Actors {
		if !ValidPerformancePolicyID(a.ActorCharacterID, "character") || actors[a.ActorCharacterID] {
			return ErrActorPrivateUnavailable
		}
		actors[a.ActorCharacterID] = true
		switch a.Mode {
		case "private_then_public":
			if len(a.Stages) != 2 || a.Stages[0].Stage != "private_planner" || a.Stages[1].Stage != "public_realizer" || !validCapabilityProcurementHash(a.PrivateReadConsentHash) || !validCapabilityProcurementHash(a.PrivatePlanningConsentHash) {
				return ErrActorPrivateUnavailable
			}
		case "public_only":
			if !p.ExplicitPublicOnlyConsent || len(a.Stages) != 1 || a.Stages[0].Stage != "public_realizer" || a.PrivateReadConsentHash != "" || a.PrivatePlanningConsentHash != "" {
				return ErrActorPrivateUnavailable
			}
		default:
			return ErrActorPrivateUnavailable
		}
		for _, s := range a.Stages {
			if !ValidPerformancePolicyID(s.DispatchID, "dispatch") || !ValidPerformancePolicyID(s.ProviderCallID, "providercall") || dispatches[s.DispatchID] || calls[s.ProviderCallID] || authorizations[s.AuthorizationID] || !validCapabilityProcurementKey(s.ModelKey) || !validCapabilityProcurementHash(s.RouteHash) || !validCapabilityProcurementHash(s.OutputRightsHash) || !ValidPerformancePolicyID(s.AuthorizationID, "actorstageauth") || s.MaxOutputTokens < 1 || s.MaxOutputTokens > 131072 || s.SupplierUpperBoundMinor < 1 || s.SupplierUpperBoundMinor > p.SupplierPoolMinor-total {
				return ErrActorPrivateUnavailable
			}
			dispatches[s.DispatchID] = true
			calls[s.ProviderCallID] = true
			authorizations[s.AuthorizationID] = true
			total += s.SupplierUpperBoundMinor
			count++
		}
	}
	if count != p.NormalCallLimit || total > p.SupplierPoolMinor {
		return ErrActorPrivateUnavailable
	}
	return nil
}

// State is retained under original identity. Unknown is intentionally terminal
// for the sending path: only the original independent reconciler may resolve it.
func ActorPrivateStageTransition(from, to string) bool {
	switch from {
	case "PREPARED":
		return to == "SENT" || to == "NOT_SENT"
	case "SENT":
		return to == "RECEIVED" || to == "UNKNOWN" || to == "REJECTED"
	case "RECEIVED":
		return to == "APPROVED" || to == "REJECTED"
	case "APPROVED":
		return to == "COMMITTED" || to == "REJECTED"
	}
	return false
}
