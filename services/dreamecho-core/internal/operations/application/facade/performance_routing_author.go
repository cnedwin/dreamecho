package facade

import "dreamecho.local/core/internal/operations/domain"

// This explicit constructor installs only the independently registered AUTHOR
// initial normal-attempt path. It does not install a provider-terminal verifier,
// fallback, half-open probe, extra grant, readiness offer or an HTTP sender.
func NewAuthorRuntimeRoutingService(c PerformanceRoutingServiceConfig) (*PerformanceRoutingService, error) {
	if c.FixtureFactory != nil {
		return nil, domain.ErrRoutingNotConfigured
	}
	s, e := NewPerformanceRoutingService(c)
	if e != nil {
		return nil, e
	}
	s.authorRuntime = true
	return s, nil
}

func (s *PerformanceRoutingService) routingInstalledAdapter() (domain.RoutingFixtureAdapterDescriptor, string, bool) {
	if s.authorRuntime {
		return domain.RoutingFixtureAdapterDescriptor{AdapterKey: AuthorRuntimeAdapterKey, AdapterVersion: AuthorRuntimeAdapterVersion}, "provider", true
	}
	if s.config.FixtureFactory == nil {
		return domain.RoutingFixtureAdapterDescriptor{}, "", false
	}
	return s.config.FixtureFactory.Describe(), "protocol_fixture", true
}
