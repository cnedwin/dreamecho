package runtimebridge

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

type AuthorCapabilityInitialClients struct{ clients map[string]*AuthorClient }

func NewAuthorCapabilityInitialClients(configs []ClientConfig, v *wire.Validator) (*AuthorCapabilityInitialClients, error) {
	if len(configs) < 1 || len(configs) > 32 {
		return nil, ErrBoundary
	}
	c := &AuthorCapabilityInitialClients{clients: map[string]*AuthorClient{}}
	for _, config := range configs {
		client, e := NewAuthorClient(config, v)
		if e != nil {
			c.Close()
			return nil, e
		}
		if c.clients[client.endpointHash] != nil {
			client.Close()
			c.Close()
			return nil, ErrBoundary
		}
		c.clients[client.endpointHash] = client
	}
	return c, nil
}
func (c *AuthorCapabilityInitialClients) Close() {
	if c != nil {
		for _, v := range c.clients {
			v.Close()
		}
	}
}
func (c *AuthorCapabilityInitialClients) SendAuthorRuntime(ctx context.Context, p *core.AuthorRuntimePermit) ([]byte, error) {
	if c == nil || p == nil || c.clients[p.EndpointBindingHash()] == nil {
		return nil, ErrBoundary
	}
	return c.clients[p.EndpointBindingHash()].SendAuthorRuntime(ctx, p)
}
