package domain

import "time"

// This child is frozen inside quote terms before the quote is hashed. Parent
// quote identity/price/expiry must never be included here, avoiding a hash cycle.
type ActorPrivateCastProcurementTerms struct {
	Kind                      string                   `json:"kind"`
	SchemaVersion             string                   `json:"schemaVersion"`
	ReleaseHash               string                   `json:"releaseHash"`
	SupplierCurrency          string                   `json:"supplierCurrency"`
	SupplierPoolMinor         uint64                   `json:"supplierPoolMinor"`
	NormalCallLimit           uint64                   `json:"normalCallLimit"`
	ExtraCallLimit            uint64                   `json:"extraCallLimit"`
	ExtraSupplierPoolMinor    uint64                   `json:"extraSupplierPoolMinor"`
	ExplicitPublicOnlyConsent bool                     `json:"explicitPublicOnlyConsent"`
	Actors                    []ActorPrivateCastMember `json:"actors"`
}

// Binding is reconstructed from the actual issued quote, never accepted from
// Runtime or the player's price-acceptance fields without original quote reads.
type ActorPrivateQuoteBinding struct {
	QuoteID, QuoteHash, ScopeHash, InputHash, UserChargeUnits string
	ExpiresAt                                                 time.Time
}

func actorPrivateCopyCast(actors []ActorPrivateCastMember) []ActorPrivateCastMember {
	out := append([]ActorPrivateCastMember(nil), actors...)
	for i := range out {
		out[i].Stages = append([]ActorPrivateStagePlan(nil), actors[i].Stages...)
	}
	return out
}

func (p ActorPrivateCastPlan) ProcurementTerms() ActorPrivateCastProcurementTerms {
	return ActorPrivateCastProcurementTerms{Kind: "world_actor_cast", SchemaVersion: p.SchemaVersion, ReleaseHash: p.ReleaseHash, SupplierCurrency: p.SupplierCurrency, SupplierPoolMinor: p.SupplierPoolMinor, NormalCallLimit: p.NormalCallLimit, ExtraCallLimit: p.ExtraCallLimit, ExtraSupplierPoolMinor: p.ExtraSupplierPoolMinor, ExplicitPublicOnlyConsent: p.ExplicitPublicOnlyConsent, Actors: actorPrivateCopyCast(p.Actors)}
}

func BindActorPrivateQuote(t ActorPrivateCastProcurementTerms, q ActorPrivateQuoteBinding, now time.Time) (ActorPrivateCastPlan, error) {
	if t.Kind != "world_actor_cast" {
		return ActorPrivateCastPlan{}, ErrActorPrivateUnavailable
	}
	p := ActorPrivateCastPlan{SchemaVersion: t.SchemaVersion, QuoteID: q.QuoteID, QuoteHash: q.QuoteHash, ScopeHash: q.ScopeHash, InputHash: q.InputHash, ReleaseHash: t.ReleaseHash, UserChargeUnits: q.UserChargeUnits, SupplierCurrency: t.SupplierCurrency, SupplierPoolMinor: t.SupplierPoolMinor, NormalCallLimit: t.NormalCallLimit, ExtraCallLimit: t.ExtraCallLimit, ExtraSupplierPoolMinor: t.ExtraSupplierPoolMinor, ExplicitPublicOnlyConsent: t.ExplicitPublicOnlyConsent, Actors: actorPrivateCopyCast(t.Actors), ExpiresAt: q.ExpiresAt}
	if e := p.Validate(now); e != nil {
		return ActorPrivateCastPlan{}, e
	}
	return p, nil
}
