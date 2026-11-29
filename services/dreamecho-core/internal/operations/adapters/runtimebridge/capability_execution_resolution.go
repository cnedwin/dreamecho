package runtimebridge

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// A separately provisioned audit service/public key; not Runtime credentials.
type CapabilityResolutionConfig struct {
	AuthorityID          string `json:"authorityId"`
	Endpoint             string `json:"endpoint"`
	Issuer               string `json:"issuer"`
	KeyID                string `json:"keyId"`
	ProviderIdentity     string `json:"providerIdentity"`
	PublicKey            []byte `json:"publicKey"`
	CredentialReference  string `json:"credentialReference"`
	CredentialGeneration uint64 `json:"credentialGeneration"`
	DevelopmentLoopback  bool   `json:"developmentLoopback"`
}
type CapabilityResolutionClient struct {
	config             CapabilityResolutionConfig
	hash, endpointHash string
	client             *http.Client
	validator          *wire.Validator
	resolve            func(context.Context, string, uint64) (string, error)
}

func NewCapabilityResolutionClient(c CapabilityResolutionConfig, v *wire.Validator, resolve func(context.Context, string, uint64) (string, error)) (*CapabilityResolutionClient, error) {
	raw, e := json.Marshal(c)
	if e != nil || v == nil || v.Validate("#/$defs/CapabilityExecutionResolutionConfigV2", raw) != nil || resolve == nil || len(c.PublicKey) != ed25519.PublicKeySize {
		return nil, ErrBoundary
	}
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.Path == "" || u.Path == "/" || strings.ContainsAny(c.Endpoint, "\r\n\t ") {
		return nil, ErrBoundary
	}
	local := net.ParseIP(u.Hostname())
	loop := local != nil && local.IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && c.DevelopmentLoopback && loop) || c.DevelopmentLoopback && !loop {
		return nil, ErrBoundary
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil {
		return nil, e
	}
	c.PublicKey = bytes.Clone(c.PublicKey)
	transport := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 3 * time.Second, ResponseHeaderTimeout: 5 * time.Second, MaxResponseHeaderBytes: 16384, MaxConnsPerHost: 1, DisableCompression: true, DisableKeepAlives: true}
	return &CapabilityResolutionClient{c, domain.PerformancePolicyRawHash(raw), domain.PerformancePolicyRawHash([]byte("dreamecho.execution_resolution.endpoint.v2\n" + c.Endpoint)), &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, v, resolve}, nil
}
func (c *CapabilityResolutionClient) Close() {
	if c != nil {
		c.client.CloseIdleConnections()
	}
}
func (c *CapabilityResolutionClient) LookupExecutionResolution(ctx context.Context, q domain.CapabilityExecutionResolutionLookup) ([]byte, error) {
	a := q.Authority
	if c == nil || a.AuthorityID != c.config.AuthorityID || a.ConfigurationHash != c.hash || a.EndpointBindingHash != c.endpointHash || a.Issuer != c.config.Issuer || a.KeyID != c.config.KeyID || a.ProviderIdentity != c.config.ProviderIdentity || a.PublicKeyHash != domain.PerformancePolicyRawHash(c.config.PublicKey) || !bytes.Equal(a.PublicKey, c.config.PublicKey) {
		return nil, ErrBoundary
	}
	secret, e := c.resolve(ctx, c.config.CredentialReference, c.config.CredentialGeneration)
	if e != nil || len(secret) < 16 || len(secret) > 4096 || strings.IndexFunc(secret, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return nil, ErrBoundary
	}
	raw, e := json.Marshal(map[string]any{"schemaVersion": "2", "kind": "dreamecho.capability.execution_lookup.v2", "audience": "dreamecho.execution_audit.v2", "binding": q.Binding})
	if e != nil || c.validator.Validate("#/$defs/CapabilityExecutionResolutionLookupV2", raw) != nil {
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
	typ, _, e := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if e != nil || typ != "application/json" || response.StatusCode != 200 || response.Header.Get("Content-Encoding") != "" || response.ContentLength > 16384 {
		return nil, ErrUnknown
	}
	out, e := io.ReadAll(io.LimitReader(response.Body, 16385))
	if e != nil || len(out) > 16384 {
		return nil, ErrUnknown
	}
	return out, nil
}
