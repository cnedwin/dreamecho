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

// Cryptographic domain test only. This strict decoder is not a substitute for
// Root's real canonical-schema, PostgreSQL or independent-provider validation.
// NOT_RUN by this worker; deterministic test keys are never registered.
type actorResolutionTestValidator struct{}

func (actorResolutionTestValidator) Validate(name string, raw []byte) error {
	if name != "#/$defs/ActorPrivateResolutionEnvelopeV1" {
		return errors.New("wrong schema")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var e ActorPrivateResolutionEnvelope
	return d.Decode(&e)
}
func TestActorPrivateExclusionBindsActualWorldActorAndOriginalCall(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	h := "sha256:" + strings.Repeat("a", 64)
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	authority := CapabilityExecutionResolutionAuthority{AuthorityID: "test-independent-audit", Revision: 1, ConfigurationHash: h, EndpointBindingHash: h, Issuer: "test-audit", KeyID: "test-key", PublicKey: key.Public().(ed25519.PublicKey), ProviderIdentity: "http-text:" + strings.Repeat("a", 64), ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)}
	authority.PublicKeyHash = PerformancePolicyRawHash(authority.PublicKey)
	binding := ActorPrivateResolutionBinding{ScopeHash: h, InstanceID: actorPrivateID("instance"), BranchID: actorPrivateID("branch"), TurnID: actorPrivateID("turn"), RunID: actorPrivateID("run"), ActorCharacterID: actorPrivateID("character"), Stage: "private_planner", DispatchID: actorPrivateID("dispatch"), ProviderCallID: actorPrivateID("providercall"), RequestHash: h, ProviderIdentity: authority.ProviderIdentity, ProviderIdempotencyKey: "test-original-call", RuntimeAuthorizationID: actorPrivateID("worldtextauth"), RuntimeAuthorizationRevision: 1, PhysicalBindingHash: h, Fence: 1, AuthorityGeneration: 1, ConsumedAt: now.Add(-time.Second)}
	evidence := ActorPrivateResolutionEvidence{SchemaVersion: "1", Kind: "dreamecho.world_actor.execution_exclusion.v1", Audience: "dreamecho.core.world_actor_resolution.v1", Issuer: authority.Issuer, KeyID: authority.KeyID, Binding: binding, Outcome: "not_sent", NoExecution: true, NoOutput: true, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	sign := func(e ActorPrivateResolutionEvidence) []byte {
		t.Helper()
		signed, err := capabilityResolutionCanonical(jsoncanonicalizer.Transform, e)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := capabilityResolutionCanonical(jsoncanonicalizer.Transform, ActorPrivateResolutionEnvelope{"1", e, base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, signed))})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw := sign(evidence)
	proof, e := VerifyActorPrivateResolution(actorResolutionTestValidator{}, jsoncanonicalizer.Transform, raw, authority, binding, now)
	if e != nil || proof.Hash() != PerformancePolicyRawHash(raw) {
		t.Fatalf("valid original exclusion: %v", e)
	}
	detached := proof.Envelope()
	detached[0] ^= 1
	if bytes.Equal(detached, proof.Envelope()) {
		t.Fatal("verified evidence backing bytes exposed")
	}
	for label, change := range map[string]func(*ActorPrivateResolutionEvidence){"other actor": func(e *ActorPrivateResolutionEvidence) { e.Binding.ActorCharacterID = actorStageTestID("character", 2) }, "public stage": func(e *ActorPrivateResolutionEvidence) { e.Binding.Stage = "public_realizer" }, "different call": func(e *ActorPrivateResolutionEvidence) {
		e.Binding.ProviderCallID = actorStageTestID("providercall", 2)
	}, "other runtime authorization": func(e *ActorPrivateResolutionEvidence) { e.Binding.RuntimeAuthorizationRevision++ }, "other fence": func(e *ActorPrivateResolutionEvidence) { e.Binding.Fence++ }, "timeout only": func(e *ActorPrivateResolutionEvidence) { e.NoExecution = false }, "partial output": func(e *ActorPrivateResolutionEvidence) { e.NoOutput = false }, "expired": func(e *ActorPrivateResolutionEvidence) { e.ExpiresAt = now }, "overlong": func(e *ActorPrivateResolutionEvidence) { e.ExpiresAt = now.Add(6 * time.Minute) }, "supplier invoice audience": func(e *ActorPrivateResolutionEvidence) { e.Audience = "dreamecho.core.supplier_cost.v1" }} {
		t.Run(label, func(t *testing.T) {
			other := evidence
			change(&other)
			if _, e := VerifyActorPrivateResolution(actorResolutionTestValidator{}, jsoncanonicalizer.Transform, sign(other), authority, binding, now); e == nil {
				t.Fatal("unbound or insufficient World exclusion accepted")
			}
		})
	}
	for label, codec := range map[string]ResolutionCanonicalizer{
		"missing":     nil,
		"failure":     func([]byte) ([]byte, error) { return nil, errors.New("codec unavailable") },
		"wrong bytes": func([]byte) ([]byte, error) { return []byte(`{}`), nil },
	} {
		t.Run("canonical dependency "+label, func(t *testing.T) {
			if _, err := VerifyActorPrivateResolution(actorResolutionTestValidator{}, codec, raw, authority, binding, now); err == nil {
				t.Fatal("unverified canonical evidence accepted")
			}
		})
	}
	wrong := authority
	wrong.PublicKey = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	wrong.PublicKeyHash = PerformancePolicyRawHash(wrong.PublicKey)
	if _, e := VerifyActorPrivateResolution(actorResolutionTestValidator{}, jsoncanonicalizer.Transform, raw, wrong, binding, now); e == nil {
		t.Fatal("unrelated signing authority accepted")
	}
}
