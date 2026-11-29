package domain

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func retailTestBinding(t *testing.T, key ed25519.PublicKey) RetailBinding {
	t.Helper()
	z := strings.Repeat("0", 26)
	h := "sha256:" + strings.Repeat("a", 64)
	benefits := PerformanceBenefitSnapshot{SchemaVersion: "1", SourcePolicy: PerformancePolicyReference{PolicyID: "de_policy_" + z, Revision: 1, ContentHash: h}, Subscription: PerformanceSubscriptionSnapshot{Key: "synthetic_monthly", Label: PerformanceLabel{EN: "Synthetic test", ZH: "合成测试"}, Enabled: true, GrantedModeKeys: []string{"quick_chat"}, QuotaPolicyKeys: []string{}, Price: PerformanceSubscriptionPrice{Currency: "USD", MinorUnits: "999999999999999999", BillingInterval: "month"}}, QuotaPolicies: []PerformanceQuotaSnapshot{}}
	raw, _ := RetailCanonical(testEvidenceCodec, benefits)
	return RetailBinding{SchemaVersion: "1", Audience: RetailAudience, TenantID: "de_tenant_" + z, OwnerPrincipalID: "de_principal_" + z, OwnerScopeHash: h, Region: "synthetic-test", OrderID: "de_purchase_" + z, OriginalKey: "synthetic_retail_original", ProviderKey: "synthetic-provider-key", Fence: 1, Authority: RetailAuthority{AuthorityID: "de_paymentauth_" + z, Revision: 1, ConfigurationHash: h, EndpointBindingHash: h, MerchantID: "synthetic-merchant", MerchantAccount: "synthetic-account", Issuer: "synthetic-issuer", KeyID: "synthetic-key", PublicKeyHash: BillingHash(key), Currency: "USD", CheckoutOrigin: "https://checkout.example.invalid"}, Product: RetailProduct{SchemaVersion: "1", Kind: "subscription", ProductKey: benefits.Subscription.Key, PolicyTag: "synthetic-policy-tag", BenefitsHash: BillingHash(raw), Benefits: &benefits, Currency: "USD", AmountMinor: benefits.Subscription.Price.MinorUnits, CreditUnits: "0"}}
}
func retailTestSigned(t *testing.T, p RetailEvidence, key ed25519.PrivateKey) []byte {
	t.Helper()
	payload, e := RetailCanonical(testEvidenceCodec, p)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := RetailCanonical(testEvidenceCodec, RetailEnvelope{Payload: p, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, append([]byte("dreamecho.retail.receipt.v1\n"), payload...)))})
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func TestRetailPaymentSignatureBindsRealAccountOrderAmountAndExactBenefits(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	b := retailTestBinding(t, pub)
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	p := RetailEvidence{SchemaVersion: "1", Kind: "invoice_paid", Issuer: b.Authority.Issuer, KeyID: b.Authority.KeyID, Binding: b, EventID: "real-synthetic-event", InvoiceID: "real-synthetic-invoice", SubscriptionID: "real-synthetic-subscription", PeriodStart: now.Add(-time.Hour).Format(time.RFC3339Nano), PeriodEnd: now.AddDate(0, 1, 0).Format(time.RFC3339Nano), AmountMinor: b.Product.AmountMinor, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	raw := retailTestSigned(t, p, priv)
	if _, e = VerifyRetailEnvelope(testEvidenceCodec, raw, pub, b, now); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*RetailBinding){func(v *RetailBinding) { v.Region = "another-region" }, func(v *RetailBinding) { v.OwnerPrincipalID = "de_principal_" + strings.Repeat("1", 26) }, func(v *RetailBinding) { v.Product.AmountMinor = "1" }, func(v *RetailBinding) { v.Product.BenefitsHash = "sha256:" + strings.Repeat("b", 64) }, func(v *RetailBinding) { v.Authority.MerchantAccount = "another-merchant" }, func(v *RetailBinding) { v.Fence = 2 }} {
		wrong := b
		wrong.Product = CloneRetailProduct(b.Product)
		mutate(&wrong)
		if _, e = VerifyRetailEnvelope(testEvidenceCodec, raw, pub, wrong, now); e == nil {
			t.Fatal("another account/order amount/benefit/merchant became payment authority")
		}
	}
	bad := append([]byte(nil), raw...)
	bad[len(bad)/2] ^= 1
	if _, e = VerifyRetailEnvelope(testEvidenceCodec, bad, pub, b, now); e == nil {
		t.Fatal("tampered evidence accepted")
	}
	if _, e = VerifyRetailEnvelope(testEvidenceCodec, raw, pub, b, now.Add(2*time.Minute)); e == nil {
		t.Fatal("unrecorded expired delivery envelope accepted")
	}
}
func TestRetailClosedProtocolAndCreditSKUHaveNoFloatOrImplicitPriceFallback(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := retailTestBinding(t, pub)
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	p := RetailEvidence{SchemaVersion: "1", Kind: "checkout", Issuer: b.Authority.Issuer, KeyID: b.Authority.KeyID, Binding: b, CommandID: "de_purchasecommand_" + strings.Repeat("0", 26), EventID: "synthetic-checkout", AmountMinor: b.Product.AmountMinor, CheckoutURL: "https://checkout.example.invalid/order", CheckoutExpiresAt: now.Add(time.Hour).Format(time.RFC3339Nano), IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	raw := retailTestSigned(t, p, priv)
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil {
		t.Fatal("fixture")
	}
	body["trusted"] = true
	extra, _ := RetailCanonical(testEvidenceCodec, body)
	if _, e := VerifyRetailEnvelope(testEvidenceCodec, extra, pub, b, now); e == nil {
		t.Fatal("extra trust field accepted")
	}
	p.CheckoutURL = "https://attacker.example.invalid/order"
	if _, e := VerifyRetailEnvelope(testEvidenceCodec, retailTestSigned(t, p, priv), pub, b, now); e == nil {
		t.Fatal("unapproved checkout origin accepted")
	}
	sku := RetailCreditSKU{Key: "synthetic_credit", Revision: 1, Label: PerformanceLabel{EN: "Synthetic credit", ZH: "测试充值"}, Currency: "USD", AmountMinor: "1", CreditUnits: "10", ApprovalHash: b.Product.BenefitsHash}
	skuRaw, _ := RetailCanonical(testEvidenceCodec, sku)
	credit := RetailProduct{SchemaVersion: "1", Kind: "credit_topup", ProductKey: sku.Key, PolicyTag: "synthetic-approved-sku", BenefitsHash: BillingHash(skuRaw), Currency: "USD", AmountMinor: "1", CreditUnits: "10", CreditSKU: &sku}
	if !ValidRetailProduct(testEvidenceCodec, credit) {
		t.Fatal("explicit exact SKU rejected")
	}
	credit.AmountMinor = "1.5"
	if ValidRetailProduct(testEvidenceCodec, credit) {
		t.Fatal("fractional minor units accepted")
	}
	credit.AmountMinor = "1"
	credit.CreditSKU = nil
	if ValidRetailProduct(testEvidenceCodec, credit) {
		t.Fatal("unconfigured SKU received a fallback price")
	}
}
func TestRetailPaidPointersAndOriginalRowsAreDetached(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	b := retailTestBinding(t, pub)
	payment := &RetailPaymentOrigin{AuthorityID: b.Authority.AuthorityID, OrderID: b.OrderID, InvoiceID: "synthetic-invoice", EvidenceHash: b.Product.BenefitsHash}
	g := AccountEntitlementEvent{Kind: "grant", Origin: "verified_payment", Payment: payment, Benefits: b.Product.Benefits}
	if !RetailPaidOriginValid(g) {
		t.Fatal("typed paid provenance rejected")
	}
	without := g
	without.Payment = nil
	if RetailEntitlementOriginValid(without) {
		t.Fatal("unproven paid label accepted")
	}
	raw := []byte("immutable-event")
	rows := PerformanceAccountRows{Periods: []PerformanceEntitlementPeriod{{Grant: g, GrantEventJSON: raw}}}
	copy := CloneRetailPerformanceRows(rows)
	copy.Periods[0].Grant.Payment.InvoiceID = "changed"
	copy.Periods[0].Grant.Benefits.Subscription.GrantedModeKeys[0] = "deep_story"
	copy.Periods[0].GrantEventJSON[0] = 'X'
	if rows.Periods[0].Grant.Payment.InvoiceID != "synthetic-invoice" || rows.Periods[0].Grant.Benefits.Subscription.GrantedModeKeys[0] != "quick_chat" || string(raw) != "immutable-event" {
		t.Fatal("read-only caller mutated original payment proof or benefit bytes")
	}
}

func TestRetailCheckoutHasSignedIndependentProviderDeadline(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := retailTestBinding(t, pub)
	now := time.Now().UTC()
	p := RetailEvidence{SchemaVersion: "1", Kind: "checkout", Issuer: b.Authority.Issuer, KeyID: b.Authority.KeyID, Binding: b, CommandID: "de_purchasecommand_" + strings.Repeat("0", 26), EventID: "owned-expiry-event", AmountMinor: b.Product.AmountMinor, CheckoutURL: "https://checkout.example.invalid/owned", CheckoutExpiresAt: now.Add(time.Hour).Format(time.RFC3339Nano), IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	if _, e := VerifyRetailEnvelope(testEvidenceCodec, retailTestSigned(t, p, priv), pub, b, now); e != nil {
		t.Fatal(e)
	}
	for _, expiry := range []string{"", now.Add(25 * time.Hour).Format(time.RFC3339Nano)} {
		bad := p
		bad.CheckoutExpiresAt = expiry
		if _, e := VerifyRetailEnvelope(testEvidenceCodec, retailTestSigned(t, bad, priv), pub, b, now); e == nil {
			t.Fatal("missing/unbounded actual provider deadline accepted")
		}
	}
	p.CheckoutExpiresAt = now.Add(-time.Second).Format(time.RFC3339Nano)
	if _, e := VerifyRetailEnvelope(testEvidenceCodec, retailTestSigned(t, p, priv), pub, b, now); e != nil {
		t.Fatal("historical actual expiry must remain auditable; display independently denies navigation", e)
	}
}
func TestRetailEvidenceRejectsCanonicalFailureDuringBindingComparison(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := retailTestBinding(t, pub)
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	p := RetailEvidence{SchemaVersion: "1", Kind: "invoice_paid", Issuer: b.Authority.Issuer, KeyID: b.Authority.KeyID, Binding: b, EventID: "synthetic-event", InvoiceID: "synthetic-invoice", SubscriptionID: "synthetic-subscription", PeriodStart: now.Add(-time.Hour).Format(time.RFC3339Nano), PeriodEnd: now.AddDate(0, 1, 0).Format(time.RFC3339Nano), AmountMinor: b.Product.AmountMinor, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	raw := retailTestSigned(t, p, priv)
	calls := 0
	codec := testEvidenceCodec
	codec.Canonical = func(b []byte) ([]byte, error) {
		calls++
		if calls == 4 || calls == 5 {
			return nil, errors.New("codec failed")
		}
		return testEvidenceCodec.Canonical(b)
	}
	if _, err := VerifyRetailEnvelope(codec, raw, pub, b, now); err == nil {
		t.Fatal("comparison accepted two failed canonicalizations")
	}
	if _, err := VerifyRetailEnvelope(EvidenceCodec{}, raw, pub, b, now); err == nil {
		t.Fatal("missing codec accepted")
	}
}
