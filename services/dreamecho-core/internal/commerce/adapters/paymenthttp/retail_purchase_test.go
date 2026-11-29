package paymenthttp

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"dreamecho.local/core/internal/commerce/domain"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
)

// Configuration/transport boundaries only. No external endpoint is contacted.
func retailBridgeTestConfig(t *testing.T) RetailConfig {
	t.Helper()
	pub, _, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	return RetailConfig{AuthorityID: "de_paymentauth_" + strings.Repeat("0", 26), Endpoint: "https://retail.example.invalid/exchange", CheckoutOrigin: "https://checkout.example.invalid", MerchantID: "owned-merchant", MerchantAccount: "owned-account", Issuer: "owned-issuer", KeyID: "owned-key", Currency: "USD", CredentialReference: "owned-retail-credential", CredentialGeneration: 1, PublicKey: pub}
}
func TestRetailBridgeRequiresIndependentCompleteFixedHTTPSConfiguration(t *testing.T) {
	resolve := func(context.Context, string, uint64) (string, error) { return "owned-synthetic-service-secret", nil }
	for _, mutate := range []func(*RetailConfig){func(c *RetailConfig) { c.Endpoint = "http://retail.example.invalid" }, func(c *RetailConfig) { c.Endpoint = "https://127.0.0.1/pay" }, func(c *RetailConfig) { c.Endpoint = "https://retail.example.invalid/pay?redirect=other" }, func(c *RetailConfig) { c.CheckoutOrigin = "https://checkout.example.invalid/extend" }, func(c *RetailConfig) { c.PublicKey = nil }, func(c *RetailConfig) { c.CredentialGeneration = 0 }, func(c *RetailConfig) { c.MerchantAccount = "" }} {
		c := retailBridgeTestConfig(t)
		mutate(&c)
		if b, e := NewRetailBridge(c, resolve); e == nil {
			b.Close()
			t.Fatal("invalid independent merchant configuration accepted")
		}
	}
	b, e := NewRetailBridge(retailBridgeTestConfig(t), resolve)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	if b.transport.Proxy != nil || b.transport.ForceAttemptHTTP2 || b.client.Timeout <= 0 || b.client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("bridge enabled proxy, redirects or unbounded exchange")
	}
	if _, e = DecodeRetailConfig([]byte(`{"enabled":true}`)); e == nil {
		t.Fatal("missing independent merchant configuration accepted")
	}
}
func TestRetailBridgeRejectsPrivateSpecialAndMappedDestinations(t *testing.T) {
	for _, value := range []string{"127.0.0.1", "10.1.2.3", "169.254.169.254", "100.64.0.1", "192.0.2.1", "198.18.1.1", "::1", "::ffff:127.0.0.1", "fc00::1", "2001:db8::1"} {
		if retailPublicIP(net.ParseIP(value)) {
			t.Fatal("unsafe merchant destination", value)
		}
	}
	for _, value := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		if !retailPublicIP(net.ParseIP(value)) {
			t.Fatal("public destination unexpectedly rejected", value)
		}
	}
}
func TestRetailBridgeNeverResolvesCredentialsForUnboundAccount(t *testing.T) {
	calls := 0
	b, e := NewRetailBridge(retailBridgeTestConfig(t), func(context.Context, string, uint64) (string, error) {
		calls++
		return "", errors.New("must not be reached")
	})
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	if _, e = b.Lookup(context.Background(), domain.RetailBinding{}); e == nil || calls != 0 {
		t.Fatal("unbound order used merchant service credentials")
	}
}
