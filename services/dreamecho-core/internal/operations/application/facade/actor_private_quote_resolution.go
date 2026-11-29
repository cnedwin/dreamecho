package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"sort"
	"time"
)

// Core-owned procurement policy. Extra liability is separately frozen and is
// never used to disguise missing normal private/public stages. V1 currently
// consumes no extras; only an independently implemented recovery can use them.
type ActorPrivateQuoteSupplierPolicy struct {
	Currency                               string
	ExtraCallLimit, ExtraSupplierPoolMinor uint64
}

// Resolve inside the actual quote UOW, before IssueQuote. The complete actor
// list, purpose consents, model choices, routes, output rights and per-call caps
// are read from current authoritative state, not supplied by a quote requester.
// A route is available only when exactly one reviewed current registration
// matches that actor's configured purpose/model for this actual service login.
func (s *Service) ResolveActorPrivateCastProcurement(ctx context.Context, scope Scope, releaseHash string, policy ActorPrivateQuoteSupplierPolicy, v CanonicalValidator) (ActorPrivateCastProcurementTerms, time.Time, error) {
	var zero ActorPrivateCastProcurementTerms
	if !s.ready() || !engineHash(releaseHash) || !routingValidatorConfigured(v) || policy.ExtraCallLimit > 1 || (policy.ExtraCallLimit == 0) != (policy.ExtraSupplierPoolMinor == 0) {
		return zero, time.Time{}, domain.ErrActorPrivateUnavailable
	}
	store, ok := s.config.Store.(ports.ActorPrivateDispatchStore)
	if !ok {
		return zero, time.Time{}, domain.ErrActorPrivateUnavailable
	}
	if _, e := s.authority(ctx, scope, false); e != nil {
		return zero, time.Time{}, e
	}
	world, e := s.config.World.Read(ctx, worldScope(scope))
	if e != nil {
		return zero, time.Time{}, e
	}
	actors := append([]string(nil), world.PresentCharacterIDs...)
	sort.Strings(actors)
	if len(actors) < 1 || len(actors) > 16 {
		return zero, time.Time{}, domain.ErrActorPrivateUnavailable
	}
	terms := ActorPrivateCastProcurementTerms{Kind: "world_actor_cast", SchemaVersion: "1", ReleaseHash: releaseHash, SupplierCurrency: policy.Currency, ExtraCallLimit: policy.ExtraCallLimit, ExtraSupplierPoolMinor: policy.ExtraSupplierPoolMinor, Actors: []domain.ActorPrivateCastMember{}}
	var until time.Time
	bound := func(t time.Time) {
		if until.IsZero() || t.Before(until) {
			until = t
		}
	}
	for n, actor := range actors {
		if n > 0 && actors[n-1] == actor {
			return zero, time.Time{}, domain.ErrActorPrivateRejected
		}
		binding, e := store.ReadActorPrivatePolicyBinding(ctx, scope, actor, releaseHash)
		if e != nil {
			return zero, time.Time{}, e
		}
		if v.Validate("#/$defs/ActorPrivateConfigurationV1", binding.Configuration) != nil || binding.ReleaseHash != releaseHash || !engineHash(binding.PrivateReadConsentHash) || !engineHash(binding.PrivatePlanningConsentHash) || !s.config.Now().Before(binding.ExpiresAt) {
			return zero, time.Time{}, domain.ErrActorPrivateUnavailable
		}
		var config struct {
			CharacterID, Mode, PrivateModelKey, PublicModelKey string
			PrivateReadConsent, PrivatePlanningConsent         bool
			PublicInstructionDisclosure                        []string
		}
		if json.Unmarshal(binding.Configuration, &config) != nil || config.CharacterID != actor || config.Mode != "private_then_public" || !config.PrivateReadConsent || !config.PrivatePlanningConsent || len(config.PublicInstructionDisclosure) < 1 {
			return zero, time.Time{}, domain.ErrActorPrivateUnavailable
		}
		bound(binding.ExpiresAt)
		member := domain.ActorPrivateCastMember{ActorCharacterID: actor, Mode: "private_then_public", PrivateReadConsentHash: binding.PrivateReadConsentHash, PrivatePlanningConsentHash: binding.PrivatePlanningConsentHash, Stages: []domain.ActorPrivateStagePlan{}}
		for i, stage := range []string{"private_planner", "public_realizer"} {
			model := config.PrivateModelKey
			if i == 1 {
				model = config.PublicModelKey
			}
			route, e := store.ReadActorPrivateQuoteRuntimeRoute(ctx, scope, stage, model)
			if e != nil {
				return zero, time.Time{}, e
			}
			auth := route.RuntimeAuthorization
			if route.Stage != stage || route.ModelKey != model || !engineHash(route.RouteHash) || !engineHash(route.OutputRightsHash) || auth.SupplierCurrency != policy.Currency || auth.MaxOutputTokens == 0 || auth.SupplierUpperBoundMinor == 0 || auth.SupplierUpperBoundMinor > 9007199254740991-terms.SupplierPoolMinor {
				return zero, time.Time{}, domain.ErrActorPrivateUnavailable
			}
			bound(route.ValidUntil)
			dispatch, e := newPublicID("dispatch")
			if e != nil {
				return zero, time.Time{}, e
			}
			call, e := newPublicID("providercall")
			if e != nil {
				return zero, time.Time{}, e
			}
			authorization, e := newPublicID("actorstageauth")
			if e != nil {
				return zero, time.Time{}, e
			}
			member.Stages = append(member.Stages, domain.ActorPrivateStagePlan{Stage: stage, DispatchID: dispatch, ProviderCallID: call, AuthorizationID: authorization, ModelKey: model, RouteHash: route.RouteHash, OutputRightsHash: route.OutputRightsHash, MaxOutputTokens: auth.MaxOutputTokens, SupplierUpperBoundMinor: auth.SupplierUpperBoundMinor})
			terms.NormalCallLimit++
			terms.SupplierPoolMinor += auth.SupplierUpperBoundMinor
		}
		terms.Actors = append(terms.Actors, member)
	}
	raw, e := json.Marshal(terms)
	if e != nil || v.Validate("#/$defs/ActorPrivateCastProcurementTermsV1", raw) != nil || policy.ExtraSupplierPoolMinor > 9007199254740991-terms.SupplierPoolMinor || !s.config.Now().Before(until) {
		return zero, time.Time{}, domain.ErrActorPrivateUnavailable
	}
	return terms, until, nil
}

// Keeps the user-facing quote expiry inside every actor consent/physical route
// lease. Does not alter entitlement duration or a previously issued quote.
func ClipActorPrivateQuoteApproval(approval commerce.ApprovedPerformanceQuote, until time.Time) (commerce.ApprovedPerformanceQuote, error) {
	if until.IsZero() {
		return approval, domain.ErrActorPrivateUnavailable
	}
	if approval.AdmissionValidUntil == nil || until.Before(*approval.AdmissionValidUntil) {
		copy := until
		approval.AdmissionValidUntil = &copy
	}
	return approval, nil
}
