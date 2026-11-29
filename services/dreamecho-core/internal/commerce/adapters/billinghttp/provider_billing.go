// Package billinghttp implements the explicitly configured signed_cost_lookup_v1
// read-only supplier invoice bridge. It is not a named vendor integration.
package billinghttp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
)

type Config struct {
	AuthorityID          string `json:"authorityId"`
	Endpoint             string `json:"endpoint"`
	Issuer               string `json:"issuer"`
	KeyID                string `json:"keyId"`
	SupplierKey          string `json:"supplierKey"`
	BillingAccountKey    string `json:"billingAccountKey"`
	ProviderIdentity     string `json:"providerIdentity"`
	Currency             string `json:"currency"`
	MinorExponent        uint32 `json:"minorExponent"`
	CredentialReference  string `json:"credentialReference"`
	CredentialGeneration uint64 `json:"credentialGeneration"`
	PublicKey            []byte `json:"publicKey"`
	DevelopmentLoopback  bool   `json:"developmentLoopback"`
}

// DecodeConfig rejects duplicate/missing fields as well as unknown credentials
// or URLs hidden in a second object. The public key is an explicit trust anchor.
func DecodeConfig(raw []byte) (Config, error) {
	var c Config
	canonical, e := domain.BillingCanonical(evidencecodec.New(), raw)
	if e != nil || len(raw) > 16384 {
		return c, domain.ErrProviderBillingInvalid
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(canonical, &fields) != nil {
		return c, domain.ErrProviderBillingInvalid
	}
	keys := []string{"authorityId", "endpoint", "issuer", "keyId", "supplierKey", "billingAccountKey", "providerIdentity", "currency", "minorExponent", "credentialReference", "credentialGeneration", "publicKey", "developmentLoopback"}
	if len(fields) != len(keys) {
		return c, domain.ErrProviderBillingInvalid
	}
	for _, k := range keys {
		if fields[k] == nil || bytes.Equal(fields[k], []byte("null")) {
			return c, domain.ErrProviderBillingInvalid
		}
	}
	if domain.BillingClosedJSON(canonical, &c) != nil {
		return c, domain.ErrProviderBillingInvalid
	}
	return c, nil
}

type Source struct {
	config       Config
	hash         string
	endpointHash string
	client       *http.Client
	transport    *http.Transport
	resolve      func(context.Context, string, uint64) (string, error)
	now          func() time.Time
}

var token = regexp.MustCompile(`^[A-Za-z0-9_.:/-]{1,128}$`)

func New(c Config, resolve func(context.Context, string, uint64) (string, error)) (*Source, error) {
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || len(c.Endpoint) > 2048 {
		return nil, domain.ErrProviderBillingInvalid
	}
	local := net.ParseIP(u.Hostname())
	loopback := local != nil && local.IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && c.DevelopmentLoopback && loopback) || c.DevelopmentLoopback && !loopback || strings.ContainsAny(c.Endpoint, "\r\n\t ") || len(c.PublicKey) != ed25519.PublicKeySize || resolve == nil || !token.MatchString(c.Issuer) || !token.MatchString(c.KeyID) || !token.MatchString(c.SupplierKey) || len(c.SupplierKey) > 64 || !token.MatchString(c.BillingAccountKey) || !token.MatchString(c.CredentialReference) || c.CredentialGeneration == 0 || c.CredentialGeneration > 9007199254740991 || c.MinorExponent > 9 || !regexp.MustCompile(`^de_billingauth_[0-9a-hjkmnp-tv-z]{26}$`).MatchString(c.AuthorityID) || !regexp.MustCompile(`^http-(text|speech|media):[0-9a-f]{64}$`).MatchString(c.ProviderIdentity) || !regexp.MustCompile(`^[A-Z]{3,8}$`).MatchString(c.Currency) {
		return nil, domain.ErrProviderBillingInvalid
	}
	c.PublicKey = bytes.Clone(c.PublicKey)
	raw, _ := json.Marshal(c)
	canonical, e := domain.BillingCanonical(evidencecodec.New(), raw)
	if e != nil {
		return nil, e
	}
	t := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 15 * time.Second}).DialContext, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 3 * time.Second, ResponseHeaderTimeout: 5 * time.Second, MaxResponseHeaderBytes: 16384, MaxConnsPerHost: 1, MaxIdleConnsPerHost: 1, DisableCompression: true, ForceAttemptHTTP2: false}
	s := &Source{config: c, hash: domain.BillingHash(canonical), endpointHash: domain.BillingHash([]byte("dreamecho.supplier_cost.endpoint.v1\n" + c.Endpoint)), transport: t, resolve: resolve, now: time.Now}
	s.client = &http.Client{Transport: t, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return s, nil
}
func (s *Source) Close() {
	if s != nil {
		s.transport.CloseIdleConnections()
	}
}
func (s *Source) ConfigurationHash() string {
	if s == nil {
		return ""
	}
	return s.hash
}
func (s *Source) EndpointBindingHash() string {
	if s == nil {
		return ""
	}
	return s.endpointHash
}
func (s *Source) matches(a domain.ProviderBillingAuthority) bool {
	return s != nil && a.AuthorityID == s.config.AuthorityID && a.ConfigurationHash == s.hash && a.EndpointBindingHash == s.endpointHash && a.Audience == domain.ProviderBillingAudience && a.Issuer == s.config.Issuer && a.KeyID == s.config.KeyID && a.PublicKeyHash == domain.BillingHash(s.config.PublicKey) && a.SupplierKey == s.config.SupplierKey && a.BillingAccountKey == s.config.BillingAccountKey && a.ProviderIdentity == s.config.ProviderIdentity && a.Currency == s.config.Currency && a.MinorExponent == s.config.MinorExponent
}
func (s *Source) VerifyStored(a domain.ProviderBillingAuthority, c domain.ProviderBillingCall, raw []byte) (domain.VerifiedProviderBillingEvidence, error) {
	if !s.matches(a) {
		return domain.VerifiedProviderBillingEvidence{}, domain.ErrProviderBillingUnavailable
	}
	return domain.VerifyProviderBillingEvidence(evidencecodec.New(), raw, ed25519.PublicKey(s.config.PublicKey), a, c, s.now().UTC())
}
func (s *Source) Fetch(ctx context.Context, a domain.ProviderBillingAuthority, c domain.ProviderBillingCall) (domain.VerifiedProviderBillingEvidence, error) {
	var empty domain.VerifiedProviderBillingEvidence
	if !s.matches(a) || !domain.ValidProviderBillingCall(c) || s.now().Before(a.ValidFrom) || !s.now().Before(a.ValidUntil) {
		return empty, domain.ErrProviderBillingUnavailable
	}
	secret, e := s.resolve(ctx, s.config.CredentialReference, s.config.CredentialGeneration)
	if e != nil || len(secret) < 16 || len(secret) > 8192 || strings.IndexFunc(secret, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return empty, domain.ErrProviderBillingUnavailable
	}
	request := domain.ProviderBillingLookup{SchemaVersion: "1", Kind: domain.ProviderBillingKind, Audience: domain.ProviderBillingAudience, Binding: domain.ProviderBillingBinding{Call: c, SupplierKey: a.SupplierKey, BillingAccountKey: a.BillingAccountKey}}
	raw, e := json.Marshal(request)
	if e != nil {
		return empty, e
	}
	raw, e = domain.BillingCanonical(evidencecodec.New(), raw)
	if e != nil || len(raw) > 16384 {
		return empty, domain.ErrProviderBillingInvalid
	}
	r, e := http.NewRequestWithContext(ctx, http.MethodPost, s.config.Endpoint, bytes.NewReader(raw))
	if e != nil {
		return empty, domain.ErrProviderBillingUnavailable
	}
	r.Header.Set("Authorization", "Bearer "+secret)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Cache-Control", "no-store")
	// No retry, proxy, redirects, credential forwarding, generation, or user URLs.
	response, e := s.client.Do(r)
	if e != nil {
		return empty, domain.ErrProviderBillingUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity" || len(response.Header.Values("Content-Type")) != 1 || strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]) != "application/json" || response.ContentLength > 65536 {
		return empty, domain.ErrProviderBillingUnavailable
	}
	body, e := io.ReadAll(io.LimitReader(response.Body, 65537))
	if e != nil || len(body) > 65536 || len(body) == 0 || response.ContentLength >= 0 && int64(len(body)) != response.ContentLength {
		return empty, domain.ErrProviderBillingUnavailable
	}
	verified, e := s.VerifyStored(a, c, body)
	if e != nil {
		return empty, errors.Join(domain.ErrProviderBillingInvalid, e)
	}
	return verified, nil
}
