package runtimebridge

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
)

// Each independently provisioned authority is tied to one exact provider. A
// missing backup authority retains uncertainty; it cannot borrow another key.
type CapabilityResolutionRegistry struct {
	clients map[string]*CapabilityResolutionClient
}

func NewCapabilityResolutionRegistry(configs []CapabilityResolutionConfig, validator *wire.Validator, resolve func(context.Context, string, uint64) (string, error)) (*CapabilityResolutionRegistry, error) {
	if len(configs) < 1 || len(configs) > 32 {
		return nil, ErrBoundary
	}
	r := &CapabilityResolutionRegistry{clients: map[string]*CapabilityResolutionClient{}}
	for _, c := range configs {
		if r.clients[c.ProviderIdentity] != nil {
			r.Close()
			return nil, ErrBoundary
		}
		client, err := NewCapabilityResolutionClient(c, validator, resolve)
		if err != nil {
			r.Close()
			return nil, err
		}
		r.clients[c.ProviderIdentity] = client
	}
	return r, nil
}

func (r *CapabilityResolutionRegistry) LookupExecutionResolution(ctx context.Context, lookup domain.CapabilityExecutionResolutionLookup) ([]byte, error) {
	if r == nil || r.clients[lookup.Binding.ProviderIdentity] == nil {
		return nil, ErrBoundary
	}
	return r.clients[lookup.Binding.ProviderIdentity].LookupExecutionResolution(ctx, lookup)
}

func (r *CapabilityResolutionRegistry) Close() {
	if r != nil {
		for _, c := range r.clients {
			c.Close()
		}
	}
}
