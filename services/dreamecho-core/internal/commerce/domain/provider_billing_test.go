package domain

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func billingFixture(t *testing.T) (ed25519.PrivateKey, ProviderBillingCall, ProviderBillingAuthority, ProviderBillingEvidence, time.Time) {
	t.Helper()
	now := time.Date(2026, 11, 3, 4, 5, 6, 0, time.UTC)
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)) // public deterministic fixture, never an installed supplier key
	c := ProviderBillingCall{SchemaVersion: "1", TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "test", Origin: "player_media", ProviderCallID: "de_providercall_00000000000000000000000000", OperationID: "de_perfop_00000000000000000000000000", ProviderIdentity: "http-speech:" + strings.Repeat("a", 64), ProviderProfileKey: "speech_test", ProviderModelKey: "speech-model", ProviderIdempotencyKey: "media-once-00000000000000000000000000", RequestHash: "sha256:" + strings.Repeat("b", 64), SupplierCurrency: "USD", SupplierUpperBoundMinor: "5", ConsumedAt: now.Add(-time.Hour)}
	a := ProviderBillingAuthority{AuthorityID: "de_billingauth_00000000000000000000000000", Revision: 1, Issuer: "fixture_supplier", Audience: ProviderBillingAudience, KeyID: "fixture_key", PublicKeyHash: BillingHash(key.Public().(ed25519.PublicKey)), SupplierKey: "fixture_supplier", BillingAccountKey: "fixture_account", ProviderIdentity: c.ProviderIdentity, Currency: "USD", MinorExponent: 2, ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)}
	e := ProviderBillingEvidence{SchemaVersion: "1", Kind: ProviderBillingKind, Issuer: a.Issuer, Audience: a.Audience, KeyID: a.KeyID, IssuedAt: now, ExpiresAt: now.Add(time.Minute), Binding: ProviderBillingBinding{Call: c, SupplierKey: a.SupplierKey, BillingAccountKey: a.BillingAccountKey}, State: "final", Invoice: &ProviderBillingInvoiceItem{InvoiceID: "invoice-fixture", ItemID: "item-fixture", DocumentHash: "sha256:" + strings.Repeat("c", 64), Currency: "USD", AmountMinor: "0", MinorExponent: 2, NoFurtherCost: true, BilledAt: now.Add(-time.Minute)}}
	return key, c, a, e, now
}
func signedBillingFixture(t *testing.T, key ed25519.PrivateKey, e ProviderBillingEvidence) []byte {
	t.Helper()
	raw, _ := json.Marshal(e)
	raw, err := BillingCanonical(testEvidenceCodec, raw)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(key, append([]byte("dreamecho.supplier_cost.evidence.v1\n"), raw...))
	envelope, _ := json.Marshal(ProviderBillingEnvelope{SchemaVersion: "1", Evidence: raw, Signature: base64.RawURLEncoding.EncodeToString(sig)})
	envelope, err = BillingCanonical(testEvidenceCodec, envelope)
	if err != nil {
		t.Fatal(err)
	}
	return envelope
}
func TestProviderBillingRequiresIndependentExactFinality(t *testing.T) {
	key, c, a, e, now := billingFixture(t)
	pub := key.Public().(ed25519.PublicKey)
	v, err := VerifyProviderBillingEvidence(testEvidenceCodec, signedBillingFixture(t, key, e), pub, a, c, now)
	if err != nil || v.Hash() == "" || v.Evidence().Invoice.AmountMinor != "0" {
		t.Fatalf("independently verified actual zero rejected: %v", err)
	}
	cases := map[string]func(*ProviderBillingEvidence){
		"not final":      func(v *ProviderBillingEvidence) { v.Invoice.NoFurtherCost = false },
		"wrong model":    func(v *ProviderBillingEvidence) { v.Binding.Call.ProviderModelKey = "different-model" },
		"wrong profile":  func(v *ProviderBillingEvidence) { v.Binding.Call.ProviderProfileKey = "other_profile" },
		"wrong account":  func(v *ProviderBillingEvidence) { v.Binding.BillingAccountKey = "other_account" },
		"wrong audience": func(v *ProviderBillingEvidence) { v.Audience = "dreamecho-media-runtime" },
		"expired": func(v *ProviderBillingEvidence) {
			v.IssuedAt = now.Add(-time.Hour)
			v.ExpiresAt = now.Add(-time.Minute)
		},
		"missing item":      func(v *ProviderBillingEvidence) { v.Invoice.ItemID = "" },
		"currency mismatch": func(v *ProviderBillingEvidence) { v.Invoice.Currency = "EUR" },
		"different units":   func(v *ProviderBillingEvidence) { v.Invoice.MinorExponent = 6 },
		"partial invoice":   func(v *ProviderBillingEvidence) { v.Invoice.AmountMinor = "" },
		"pre-call invoice":  func(v *ProviderBillingEvidence) { v.Invoice.BilledAt = c.ConsumedAt.Add(-time.Hour) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			bad := e
			invoice := *e.Invoice
			bad.Invoice = &invoice
			change(&bad)
			if _, err := VerifyProviderBillingEvidence(testEvidenceCodec, signedBillingFixture(t, key, bad), pub, a, c, now); err == nil {
				t.Fatal("invalid supplier evidence accepted")
			}
		})
	}
	pending := e
	pending.State = "pending"
	pending.Invoice = nil
	if _, err = VerifyProviderBillingEvidence(testEvidenceCodec, signedBillingFixture(t, key, pending), pub, a, c, now); err != nil {
		t.Fatal(err)
	}
	pending.Invoice = e.Invoice
	if _, err = VerifyProviderBillingEvidence(testEvidenceCodec, signedBillingFixture(t, key, pending), pub, a, c, now); err == nil {
		t.Fatal("pending was permitted to assert an amount")
	}
	wrong := ed25519.NewKeyFromSeed([]byte(strings.Repeat("x", 32)))
	if _, err = VerifyProviderBillingEvidence(testEvidenceCodec, signedBillingFixture(t, wrong, e), pub, a, c, now); err == nil {
		t.Fatal("Runtime/untrusted key accepted")
	}
}
func TestProviderBillingRejectsNoncanonicalAndWrongKeyBinding(t *testing.T) {
	key, c, a, e, now := billingFixture(t)
	raw := signedBillingFixture(t, key, e)
	pub := key.Public().(ed25519.PublicKey)
	if _, err := VerifyProviderBillingEvidence(testEvidenceCodec, append([]byte(" "), raw...), pub, a, c, now); err == nil {
		t.Fatal("noncanonical envelope accepted")
	}
	a.PublicKeyHash = "sha256:" + strings.Repeat("0", 64)
	if _, err := VerifyProviderBillingEvidence(testEvidenceCodec, raw, pub, a, c, now); err == nil {
		t.Fatal("unregistered receipt key accepted")
	}
}

func TestProviderBillingUsesActualAccountPerformanceOperationIdentity(t *testing.T) {
	_, call, _, _, _ := billingFixture(t)
	if !ValidProviderBillingCall(call) {
		t.Fatal("actual de_perfop_ account operation rejected")
	}
	call.OperationID = "de_operation_00000000000000000000000000"
	if ValidProviderBillingCall(call) {
		t.Fatal("World operation identity accepted as account performance operation")
	}
}
func TestProviderBillingRejectsMissingCanonicalCodec(t *testing.T) {
	key, call, authority, evidence, now := billingFixture(t)
	raw := signedBillingFixture(t, key, evidence)
	if _, err := VerifyProviderBillingEvidence(EvidenceCodec{}, raw, key.Public().(ed25519.PublicKey), authority, call, now); err == nil {
		t.Fatal("missing canonical codec accepted")
	}
}
