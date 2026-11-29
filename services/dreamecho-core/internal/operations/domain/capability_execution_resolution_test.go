package domain

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"strings"
	"testing"
	"time"
)

// Cryptographic unit boundary only; Root separately validates canonical schemas
// and the real Postgres authority/dispatch transaction. No provider is contacted.
type resolutionTestEnvelopeValidator struct{}

func (resolutionTestEnvelopeValidator) Validate(name string, raw []byte) error {
	if name != "#/$defs/CapabilityExecutionResolutionEnvelopeV2" {
		return errors.New("schema")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var envelope CapabilityExecutionResolutionEnvelope
	return decoder.Decode(&envelope)
}

func TestCapabilityExecutionResolutionRequiresExactIndependentSignature(t *testing.T) {
	_, digest, now := procurementFixture()
	id := func(k string) string { return "de_" + k + "_" + strings.Repeat("0", 26) }
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)) // deterministic test key; never installed
	a := CapabilityExecutionResolutionAuthority{AuthorityID: "test-audit", Revision: 1, ConfigurationHash: digest, EndpointBindingHash: digest, Issuer: "test-audit", KeyID: "test-key", PublicKey: key.Public().(ed25519.PublicKey), ProviderIdentity: "http-media:" + strings.Repeat("a", 64), ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)}
	a.PublicKeyHash = PerformancePolicyRawHash(a.PublicKey)
	b := CapabilityExecutionResolutionBinding{OwnerScopeHash: digest, ProviderCallID: id("providercall"), DispatchID: id("dispatch"), RequestHash: digest, ProviderIdentity: a.ProviderIdentity, ProviderIdempotencyKey: "test-only-call", DeploymentID: id("deployment"), DeploymentRevision: 1, PhysicalBindingHash: digest, ConsumedAt: now.Add(-time.Second)}
	e := CapabilityExecutionResolutionEvidence{SchemaVersion: "2", Kind: "dreamecho.capability.execution_exclusion.v2", Audience: "dreamecho.core.execution_resolution.v2", Issuer: a.Issuer, KeyID: a.KeyID, Binding: b, Outcome: "rejected_not_executed", NoExecution: true, NoOutput: true, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	sign := func(value CapabilityExecutionResolutionEvidence) []byte {
		signed, err := capabilityResolutionCanonical(jsoncanonicalizer.Transform, value)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := capabilityResolutionCanonical(jsoncanonicalizer.Transform, CapabilityExecutionResolutionEnvelope{SchemaVersion: "2", Evidence: value, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, signed))})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw := sign(e)
	verified, err := VerifyCapabilityExecutionResolution(resolutionTestEnvelopeValidator{}, jsoncanonicalizer.Transform, raw, a, b, now)
	if err != nil || verified.Hash() != PerformancePolicyRawHash(raw) {
		t.Fatalf("valid exact receipt rejected: %v", err)
	}
	copy := verified.Envelope()
	copy[0] ^= 1
	if bytes.Equal(copy, verified.Envelope()) {
		t.Fatal("verified receipt leaked mutable backing bytes")
	}
	for name, mutate := range map[string]func(*CapabilityExecutionResolutionEvidence){
		"different call": func(v *CapabilityExecutionResolutionEvidence) { v.Binding.ProviderCallID = id("dispatch") },
		"timeout only":   func(v *CapabilityExecutionResolutionEvidence) { v.NoExecution = false },
		"output exists":  func(v *CapabilityExecutionResolutionEvidence) { v.NoOutput = false },
		"old fence":      func(v *CapabilityExecutionResolutionEvidence) { v.Binding.DeploymentRevision++ },
		"expired":        func(v *CapabilityExecutionResolutionEvidence) { v.ExpiresAt = now },
		"wrong audience": func(v *CapabilityExecutionResolutionEvidence) { v.Audience = "dreamecho.core.supplier_cost.v1" },
	} {
		t.Run(name, func(t *testing.T) {
			v := e
			mutate(&v)
			if _, err := VerifyCapabilityExecutionResolution(resolutionTestEnvelopeValidator{}, jsoncanonicalizer.Transform, sign(v), a, b, now); err == nil {
				t.Fatal("unbound execution exclusion accepted")
			}
		})
	}
	for label, codec := range map[string]ResolutionCanonicalizer{
		"missing":     nil,
		"failure":     func([]byte) ([]byte, error) { return nil, errors.New("codec unavailable") },
		"wrong bytes": func([]byte) ([]byte, error) { return []byte(`{}`), nil },
	} {
		t.Run("canonical dependency "+label, func(t *testing.T) {
			if _, err := VerifyCapabilityExecutionResolution(resolutionTestEnvelopeValidator{}, codec, raw, a, b, now); err == nil {
				t.Fatal("unverified canonical evidence accepted")
			}
		})
	}
	wrong := a
	wrong.PublicKey = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	wrong.PublicKeyHash = PerformancePolicyRawHash(wrong.PublicKey)
	if _, err := VerifyCapabilityExecutionResolution(resolutionTestEnvelopeValidator{}, jsoncanonicalizer.Transform, raw, wrong, b, now); err == nil {
		t.Fatal("unrelated authority key accepted")
	}
}
