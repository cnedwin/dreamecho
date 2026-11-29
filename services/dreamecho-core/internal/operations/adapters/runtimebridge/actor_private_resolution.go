package runtimebridge

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
)

// A full cast may use different providers. Select the independently reviewed
// audit authority by the actual original provider; never borrow a primary key.
func (r *CapabilityResolutionRegistry) LookupActorPrivateResolution(ctx context.Context, q domain.ActorPrivateResolutionLookup) ([]byte, error) {
	if r == nil || r.clients[q.Binding.ProviderIdentity] == nil {
		return nil, ErrBoundary
	}
	return r.clients[q.Binding.ProviderIdentity].LookupActorPrivateResolution(ctx, q)
}

// Reuse the independently provisioned audit transport/key configuration only.
// The actual World binding and endpoint protocol are a separate closed branch.
// No Runtime signer, deployment ID or generation endpoint is involved.
func (c *CapabilityResolutionClient) LookupActorPrivateResolution(ctx context.Context, q domain.ActorPrivateResolutionLookup) ([]byte, error) {
	a := q.Authority
	if c == nil || a.AuthorityID != c.config.AuthorityID || a.ConfigurationHash != c.hash || a.EndpointBindingHash != c.endpointHash || a.Issuer != c.config.Issuer || a.KeyID != c.config.KeyID || a.ProviderIdentity != c.config.ProviderIdentity || a.PublicKeyHash != domain.PerformancePolicyRawHash(c.config.PublicKey) || !bytes.Equal(a.PublicKey, c.config.PublicKey) {
		return nil, ErrBoundary
	}
	secret, e := c.resolve(ctx, c.config.CredentialReference, c.config.CredentialGeneration)
	if e != nil || len(secret) < 16 || len(secret) > 4096 || strings.IndexFunc(secret, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return nil, ErrBoundary
	}
	raw, e := json.Marshal(map[string]any{"schemaVersion": "1", "kind": "dreamecho.world_actor.execution_lookup.v1", "audience": "dreamecho.execution_audit.v2", "binding": q.Binding})
	if e != nil || c.validator.Validate("#/$defs/ActorPrivateResolutionLookupV1", raw) != nil {
		return nil, ErrBoundary
	}
	request, e := http.NewRequestWithContext(ctx, http.MethodPost, c.config.Endpoint, bytes.NewReader(raw))
	if e != nil {
		return nil, ErrBoundary
	}
	request.GetBody = nil
	request.Header.Set("Authorization", "Bearer "+secret)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Cache-Control", "no-store")
	response, e := c.client.Do(request)
	if e != nil {
		return nil, ErrUnknown
	}
	defer response.Body.Close()
	kind, _, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if e != nil || kind != "application/json" || response.StatusCode != 200 || response.Header.Get("Content-Encoding") != "" || response.ContentLength > 16384 {
		return nil, ErrUnknown
	}
	out, e := io.ReadAll(io.LimitReader(response.Body, 16385))
	if e != nil || len(out) > 16384 {
		return nil, ErrUnknown
	}
	return out, nil
}
