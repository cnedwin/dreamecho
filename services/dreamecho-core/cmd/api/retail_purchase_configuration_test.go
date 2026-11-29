package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"dreamecho.local/core/internal/commerce/adapters/paymenthttp"
)

func TestRetailPurchaseConfigurationDefaultsOffAndRejectsPartialActivation(t *testing.T) {
	get := func(string) string { return "" }
	c, e := loadRetailPurchaseConfiguration(get)
	if e != nil || c.Enabled {
		t.Fatal("retail was enabled without independent configuration", e)
	}
	for _, values := range []map[string]string{{"DREAMECHO_RETAIL_PURCHASES_ENABLED": "1"}, {"DREAMECHO_RETAIL_PAYMENT_SERVICE_BEARER": "owned-synthetic-secret"}, {"DREAMECHO_RETAIL_PURCHASES_ENABLED": "true"}} {
		if _, e = loadRetailPurchaseConfiguration(func(key string) string { return values[key] }); e == nil {
			t.Fatal("partial/ambiguous payment activation accepted")
		}
	}
}
func TestRetailPurchaseConfigurationValidatesWithoutCallingMerchant(t *testing.T) {
	pub, _, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(paymenthttp.RetailConfig{AuthorityID: "de_paymentauth_" + strings.Repeat("0", 26), Endpoint: "https://retail.example.invalid/exchange", CheckoutOrigin: "https://checkout.example.invalid", MerchantID: "owned-merchant", MerchantAccount: "owned-account", Issuer: "owned-issuer", KeyID: "owned-key", Currency: "USD", CredentialReference: "owned-credential", CredentialGeneration: 1, PublicKey: pub})
	if e != nil {
		t.Fatal(e)
	}
	values := map[string]string{"DREAMECHO_RETAIL_PURCHASES_ENABLED": "1", "DREAMECHO_RETAIL_PAYMENT_CONFIG_JSON": string(raw), "DREAMECHO_RETAIL_PAYMENT_SERVICE_BEARER": "owned-synthetic-service-secret"}
	c, e := loadRetailPurchaseConfiguration(func(key string) string { return values[key] })
	if e != nil || !c.Enabled {
		t.Fatal("complete explicit independent configuration rejected", e)
	}
}
