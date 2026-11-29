package runtimebridge

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

type AuthorCapabilityClients struct {
	clients map[string]*AuthorCapabilityClient
}

func NewAuthorCapabilityClients(configs []ClientConfig, validator *wire.Validator) (*AuthorCapabilityClients, error) {
	if len(configs) < 1 || len(configs) > 32 {
		return nil, ErrBoundary
	}
	out := &AuthorCapabilityClients{clients: map[string]*AuthorCapabilityClient{}}
	for _, config := range configs {
		client, e := NewAuthorCapabilityClient(config, validator)
		if e != nil {
			out.Close()
			return nil, e
		}
		if out.clients[client.endpointHash] != nil {
			client.Close()
			out.Close()
			return nil, ErrBoundary
		}
		out.clients[client.endpointHash] = client
	}
	return out, nil
}
func (c *AuthorCapabilityClients) Close() {
	if c != nil {
		for _, client := range c.clients {
			client.Close()
		}
	}
}
func (c *AuthorCapabilityClients) SendAuthorCapability(ctx context.Context, p *core.AuthorCapabilityPermit) ([]byte, error) {
	if c == nil || p == nil || c.clients[p.EndpointBindingHash()] == nil {
		return nil, ErrBoundary
	}
	return c.clients[p.EndpointBindingHash()].SendAuthorCapability(ctx, p)
}
