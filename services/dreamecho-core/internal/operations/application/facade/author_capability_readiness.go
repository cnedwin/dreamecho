package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"time"

	"dreamecho.local/core/internal/operations/domain"
)

type authorCapabilityQuoteReader interface {
	ReadAuthorCapabilityQuote(context.Context, Scope, string) (domain.AuthorCapabilityFrozenQuote, error)
}

func (s *AuthorExecutionService) reviewCapabilityQuote(ctx context.Context, scope Scope, q commerce.PerformanceQuoteRecord, approved commerce.ApprovedPerformanceQuote) (commerce.ApprovedPerformanceQuote, error) {
	h, production := s.config.Handler.(*authorCapabilityProjection)
	if !production {
		if q.Result.Quote.Terms.Procurement != nil {
			return approved, domain.ErrRoutingNotConfigured
		}
		return approved, nil
	}
	reader, ok := h.registry.(authorCapabilityQuoteReader)
	if !ok || !routingDependencyPresent(reader) {
		return approved, domain.ErrRoutingNotConfigured
	}
	f, e := reader.ReadAuthorCapabilityQuote(ctx, scope, q.Result.Quote.Metadata.QuoteID)
	if e != nil {
		return approved, e
	}
	p, e := capabilityQuoteProcurement(f.Plan)
	if e != nil || f.Plan.QuoteContentHash != q.Result.Quote.Metadata.ContentHash || f.Plan.PolicyHash != approved.SourcePolicy.ContentHash || !jsonEqual(mustPolicyJSON(p), mustPolicyJSON(q.Result.Quote.Terms.Procurement)) {
		return approved, domain.ErrCapabilityProcurementInvalid
	}
	for i, m := range f.Plan.Models {
		if i >= len(f.Backends) {
			return approved, domain.ErrCapabilityProcurementInvalid
		}
		b, e := h.registry.ReadAuthorCapabilityBackend(ctx, scope, domain.PerformanceModelV1{Key: m.LogicalModelKey, ProviderProfileKey: m.ProviderProfileKey, ProviderModelKey: m.ProviderModelKey}, f.Plan.Capability)
		if e != nil || !jsonEqual(mustPolicyJSON(b), mustPolicyJSON(f.Backends[i])) {
			return approved, domain.ErrRoutingNotConfigured
		}
	}
	approved.Procurement = p
	return approved, nil
}

// This descriptor configures source projection only. Generate deliberately has
// no implementation: every real text call must cross the consumed Runtime gate.
type authorCapabilityProjection struct{ registry AuthorCapabilityRegistry }

func AuthorCapabilityProjectionDescription() AuthorSyntheticHandlerDescription {
	return AuthorSyntheticHandlerDescription{HandlerKey: "author_capability_projection_v2", HandlerVersion: domain.PerformancePolicyRawHash([]byte("dreamecho.author.capability.projection-only.v2")), RecipeVersion: domain.PerformancePolicyRawHash([]byte("dreamecho.author.capability.complete-authorized-context.v2")), Capabilities: []string{"ugc_text", "ugc_tags"}}
}
func (h *authorCapabilityProjection) Describe() AuthorSyntheticHandlerDescription {
	return AuthorCapabilityProjectionDescription()
}
func (h *authorCapabilityProjection) Generate(AuthorSyntheticContext) (AuthorSyntheticResult, error) {
	return AuthorSyntheticResult{}, domain.ErrAuthorExecutionUnavailable
}
func (h *authorCapabilityProjection) authorSyntheticLocalHandler() {}

// Existing synthetic constructor remains closed. Only this explicit constructor
// installs the non-generating projection descriptor and a real registry reader.
func NewAuthorCapabilityExecutionService(c AuthorExecutionServiceConfig, registry AuthorCapabilityRegistry) (*AuthorExecutionService, error) {
	if c.Coordinator == nil || c.Coordinator.config.Store == nil || c.Coordinator.config.Authority == nil || c.BaseUnitOfWork == nil || c.Store == nil || c.Discovery == nil || c.Commerce == nil || c.Content == nil || c.EditorProjection == nil || c.Validator == nil || c.Handler != nil || c.ServiceKey == "" || c.Region == "" || !domain.ValidPerformancePolicyID(c.RunnerID, "worker") || c.LeaseDuration < time.Second || c.LeaseDuration > 90*time.Second || !routingDependencyPresent(registry) {
		return nil, domain.ErrAuthorExecutionUnavailable
	}
	c.Handler = &authorCapabilityProjection{registry: registry}
	return &AuthorExecutionService{config: c}, nil
}

func (s *AuthorExecutionService) executionKind() string {
	if s != nil {
		if _, ok := s.config.Handler.(*authorCapabilityProjection); ok {
			return "production"
		}
	}
	return "synthetic_fixture"
}

func authorExecutionConfigurationKind(h AuthorSyntheticHandlerDescription) string {
	if h.HandlerKey == AuthorCapabilityProjectionDescription().HandlerKey {
		return "dreamecho.author.capability.projection_configuration.v2"
	}
	return "dreamecho.author.execution.local_configuration.v1"
}

func (s *AuthorExecutionService) installedOffer(ctx context.Context, scope Scope, definition domain.PerformancePolicyDefinitionV1, capability, key string) bool {
	h, production := s.config.Handler.(*authorCapabilityProjection)
	if !production {
		return authorExecutionFixtureOffer(definition, capability, key)
	}
	if h == nil || !routingDependencyPresent(h.registry) {
		return false
	}
	var route *domain.PerformanceRouteV1
	for _, offer := range definition.Offers {
		if offer.Key == key && string(offer.Capability) == capability && offer.Enabled && offer.UserSelectable {
			for i := range definition.Routes {
				if definition.Routes[i].Key == offer.RouteKey && string(definition.Routes[i].Capability) == capability {
					route = &definition.Routes[i]
					break
				}
			}
		}
	}
	if route == nil {
		return false
	}
	for _, modelKey := range append([]string{route.PrimaryModelKey}, route.BackupModelKeys...) {
		found := false
		for _, model := range definition.Models {
			if model.Key != modelKey {
				continue
			}
			if !model.Enabled || string(model.Capability) != capability {
				return false
			}
			backend, e := h.registry.ReadAuthorCapabilityBackend(ctx, scope, model, capability)
			if e != nil || backend.Model.LogicalModelKey != model.Key || backend.Model.ProviderProfileKey != model.ProviderProfileKey || backend.Model.ProviderModelKey != model.ProviderModelKey || backend.Model.UpperBoundMinor < 1 {
				return false
			}
			if _, e = h.registry.ReadAuthorCapabilityInitialDeployment(ctx, scope, backend.Model); e != nil {
				return false
			}
			found = true
			break
		}
		if !found {
			return false
		}
	}
	return true
}
