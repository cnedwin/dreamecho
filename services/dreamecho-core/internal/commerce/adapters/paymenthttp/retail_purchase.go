// Package paymenthttp implements an independently configured retail merchant
// bridge. It has no supplier-cost authority and performs no automatic retries.
package paymenthttp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"dreamecho.local/core/internal/commerce/application/evidencecodec"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type RetailConfig struct {
	AuthorityID          string `json:"authorityId"`
	Endpoint             string `json:"endpoint"`
	CheckoutOrigin       string `json:"checkoutOrigin"`
	MerchantID           string `json:"merchantId"`
	MerchantAccount      string `json:"merchantAccount"`
	Issuer               string `json:"issuer"`
	KeyID                string `json:"keyId"`
	Currency             string `json:"currency"`
	CredentialReference  string `json:"credentialReference"`
	CredentialGeneration uint64 `json:"credentialGeneration"`
	PublicKey            []byte `json:"publicKey"`
}
type RetailBridge struct {
	config             RetailConfig
	hash, endpointHash string
	client             *http.Client
	transport          *http.Transport
	resolve            func(context.Context, string, uint64) (string, error)
	now                func() time.Time
}

func DecodeRetailConfig(raw []byte) (RetailConfig, error) {
	var c RetailConfig
	canonical, e := domain.BillingCanonical(evidencecodec.New(), raw)
	if e != nil || len(raw) > 16384 || domain.BillingClosedJSON(canonical, &c) != nil {
		return c, domain.ErrRetailInvalid
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(canonical, &fields)
	if len(fields) != 11 {
		return c, domain.ErrRetailInvalid
	}
	return c, nil
}
func NewRetailBridge(c RetailConfig, resolve func(context.Context, string, uint64) (string, error)) (*RetailBridge, error) {
	u, e := url.Parse(c.Endpoint)
	origin, oe := url.Parse(c.CheckoutOrigin)
	if e != nil || oe != nil || !regexp.MustCompile(`^de_paymentauth_[0-9a-hjkmnp-tv-z]{26}$`).MatchString(c.AuthorityID) || !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(c.Currency) || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" || len(c.Endpoint) > 2048 || strings.ContainsAny(c.Endpoint, "\r\n\t ") || len(c.PublicKey) != ed25519.PublicKeySize || resolve == nil || !domain.RetailKey.MatchString(c.MerchantID) || !domain.RetailKey.MatchString(c.MerchantAccount) || !domain.RetailKey.MatchString(c.Issuer) || !domain.RetailKey.MatchString(c.KeyID) || !domain.RetailKey.MatchString(c.CredentialReference) || c.CredentialGeneration < 1 || c.CredentialGeneration > domain.MaxPerformanceAccountCounter || !strings.HasPrefix(c.AuthorityID, "de_paymentauth_") {
		return nil, domain.ErrRetailInvalid
	}
	if literal := net.ParseIP(u.Hostname()); literal != nil && !retailPublicIP(literal) {
		return nil, domain.ErrRetailInvalid
	}
	if literal := net.ParseIP(origin.Hostname()); literal != nil && !retailPublicIP(literal) {
		return nil, domain.ErrRetailInvalid
	}
	raw, _ := domain.RetailCanonical(evidencecodec.New(), c)
	t := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 3 * time.Second, ResponseHeaderTimeout: 5 * time.Second, MaxResponseHeaderBytes: 16384, MaxConnsPerHost: 1, MaxIdleConnsPerHost: 1, DisableCompression: true, ForceAttemptHTTP2: false}
	t.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil {
			return nil, e
		}
		ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
		if e != nil || len(ips) == 0 {
			return nil, domain.ErrRetailUnavailable
		}
		for _, ip := range ips {
			if !retailPublicIP(ip.IP) {
				return nil, domain.ErrRetailUnavailable
			}
		}
		return (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 15 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
	}
	c.PublicKey = bytes.Clone(c.PublicKey)
	s := &RetailBridge{config: c, hash: domain.BillingHash(raw), endpointHash: domain.BillingHash([]byte("dreamecho.retail.endpoint.v1\n" + c.Endpoint)), transport: t, resolve: resolve, now: time.Now}
	s.client = &http.Client{Transport: t, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return s, nil
}
func (s *RetailBridge) Close() {
	if s != nil {
		s.transport.CloseIdleConnections()
	}
}
func (s *RetailBridge) AuthorityID() string       { return s.config.AuthorityID }
func (s *RetailBridge) ConfigurationHash() string { return s.hash }
func (s *RetailBridge) matches(b domain.RetailBinding) bool {
	a := b.Authority
	return domain.ValidRetailBinding(evidencecodec.New(), b) && a.AuthorityID == s.config.AuthorityID && a.ConfigurationHash == s.hash && a.EndpointBindingHash == s.endpointHash && a.CheckoutOrigin == s.config.CheckoutOrigin && a.MerchantID == s.config.MerchantID && a.MerchantAccount == s.config.MerchantAccount && a.Currency == s.config.Currency && a.Issuer == s.config.Issuer && a.KeyID == s.config.KeyID && a.PublicKeyHash == domain.BillingHash(s.config.PublicKey)
}
func (s *RetailBridge) Verify(b domain.RetailBinding, raw []byte) (domain.VerifiedRetailEvidence, error) {
	if s == nil || !s.matches(b) {
		return domain.VerifiedRetailEvidence{}, domain.ErrRetailUnavailable
	}
	return domain.VerifyRetailEnvelope(evidencecodec.New(), raw, ed25519.PublicKey(s.config.PublicKey), b, s.now().UTC())
}
func (s *RetailBridge) SendOnce(ctx context.Context, d domain.RetailDispatch) (domain.VerifiedRetailEvidence, error) {
	if d.Kind != "checkout" && d.Kind != "cancel" && d.Kind != "refund" {
		return domain.VerifiedRetailEvidence{}, domain.ErrRetailInvalid
	}
	return s.exchange(ctx, d.Binding, d)
}
func (s *RetailBridge) Lookup(ctx context.Context, b domain.RetailBinding) (domain.VerifiedRetailEvidence, error) {
	return s.exchange(ctx, b, struct {
		SchemaVersion string               `json:"schemaVersion"`
		Kind          string               `json:"kind"`
		Binding       domain.RetailBinding `json:"binding"`
	}{"1", "lookup", b})
}
func (s *RetailBridge) exchange(ctx context.Context, b domain.RetailBinding, v any) (domain.VerifiedRetailEvidence, error) {
	var empty domain.VerifiedRetailEvidence
	if s == nil || !s.matches(b) {
		return empty, domain.ErrRetailUnavailable
	}
	secret, e := s.resolve(ctx, s.config.CredentialReference, s.config.CredentialGeneration)
	if e != nil || len(secret) < 16 || len(secret) > 8192 || strings.IndexFunc(secret, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return empty, domain.ErrRetailUnavailable
	}
	raw, e := domain.RetailCanonical(evidencecodec.New(), v)
	if e != nil || len(raw) > 65536 {
		return empty, domain.ErrRetailInvalid
	}
	r, e := http.NewRequestWithContext(ctx, http.MethodPost, s.config.Endpoint, bytes.NewReader(raw))
	if e != nil {
		return empty, e
	}
	r.GetBody = nil
	r.Header.Set("Authorization", "Bearer "+secret)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Cache-Control", "no-store")
	response, e := s.client.Do(r)
	if e != nil {
		return empty, e
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity" || len(response.Header.Values("Content-Type")) != 1 || strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]) != "application/json" || response.ContentLength > 131072 {
		return empty, domain.ErrRetailUnavailable
	}
	body, e := io.ReadAll(io.LimitReader(response.Body, 131073))
	if e != nil || len(body) > 131072 || response.ContentLength >= 0 && int64(len(body)) != response.ContentLength {
		return empty, domain.ErrRetailUnavailable
	}
	return s.Verify(b, body)
}
