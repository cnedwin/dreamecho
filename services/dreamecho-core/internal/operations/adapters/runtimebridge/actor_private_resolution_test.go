package runtimebridge

import (
	"context"
	"crypto/ed25519"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/base64"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Real local HTTP and actual canonical validator/Ed25519 boundary; no provider
// generation endpoint, fake DB, installed key or live service. NOT_RUN by worker.
func TestActorPrivateAuditHTTPUsesExactOriginalWorldBinding(t *testing.T) {
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	h := "sha256:" + strings.Repeat("a", 64)
	id := func(k string) string { return "de_" + k + "_" + strings.Repeat("0", 26) }
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	binding := domain.ActorPrivateResolutionBinding{ScopeHash: h, InstanceID: id("instance"), BranchID: id("branch"), TurnID: id("turn"), RunID: id("run"), ActorCharacterID: id("character"), Stage: "public_realizer", DispatchID: id("dispatch"), ProviderCallID: id("providercall"), RequestHash: h, ProviderIdentity: "http-text:" + strings.Repeat("a", 64), ProviderIdempotencyKey: "test-original-actor-call", RuntimeAuthorizationID: id("worldtextauth"), RuntimeAuthorizationRevision: 1, PhysicalBindingHash: h, Fence: 1, AuthorityGeneration: 1, ConsumedAt: now.Add(-time.Second)}
	canonical := func(value any) []byte {
		t.Helper()
		b, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		b, e = jsoncanonicalizer.Transform(b)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	evidence := domain.ActorPrivateResolutionEvidence{SchemaVersion: "1", Kind: "dreamecho.world_actor.execution_exclusion.v1", Audience: "dreamecho.core.world_actor_resolution.v1", Issuer: "test-audit", KeyID: "test-key", Binding: binding, Outcome: "rejected_not_executed", NoExecution: true, NoOutput: true, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}
	response := canonical(domain.ActorPrivateResolutionEnvelope{SchemaVersion: "1", Evidence: evidence, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, canonical(evidence)))})
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/audit/world-actor" || r.Header.Get("Authorization") != "Bearer test-independent-audit-secret" || r.Header.Get("Cache-Control") != "no-store" {
			http.Error(w, "unexpected audit request", 400)
			return
		}
		b, e := io.ReadAll(io.LimitReader(r.Body, 16385))
		if e != nil || v.Validate("#/$defs/ActorPrivateResolutionLookupV1", b) != nil {
			http.Error(w, "not a closed World lookup", 400)
			return
		}
		var q struct {
			Binding domain.ActorPrivateResolutionBinding
		}
		if json.Unmarshal(b, &q) != nil || q.Binding != binding {
			http.Error(w, "not original World binding", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(response)
	}))
	defer server.Close()
	config := CapabilityResolutionConfig{AuthorityID: "test-audit-authority", Endpoint: server.URL + "/audit/world-actor", Issuer: "test-audit", KeyID: "test-key", ProviderIdentity: binding.ProviderIdentity, PublicKey: key.Public().(ed25519.PublicKey), CredentialReference: "env:DREAMECHO_EXECUTION_AUDIT_TEST", CredentialGeneration: 1, DevelopmentLoopback: true}
	registry, e := NewCapabilityResolutionRegistry([]CapabilityResolutionConfig{config}, v, func(context.Context, string, uint64) (string, error) { return "test-independent-audit-secret", nil })
	if e != nil {
		t.Fatal(e)
	}
	defer registry.Close()
	client := registry.clients[binding.ProviderIdentity]
	authority := domain.CapabilityExecutionResolutionAuthority{AuthorityID: config.AuthorityID, Revision: 1, ConfigurationHash: client.hash, EndpointBindingHash: client.endpointHash, Issuer: config.Issuer, KeyID: config.KeyID, ProviderIdentity: config.ProviderIdentity, PublicKey: config.PublicKey, PublicKeyHash: domain.PerformancePolicyRawHash(config.PublicKey), ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)}
	lookup := domain.ActorPrivateResolutionLookup{Authority: authority, Binding: binding}
	lookupJSON, marshalErr := json.Marshal(map[string]any{"schemaVersion": "1", "kind": "dreamecho.world_actor.execution_lookup.v1", "audience": "dreamecho.execution_audit.v2", "binding": binding})
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if validateErr := v.Validate("#/$defs/ActorPrivateResolutionLookupV1", lookupJSON); validateErr != nil {
		t.Fatalf("constructed audit lookup violates canonical contract: %v", validateErr)
	}
	out, e := registry.LookupActorPrivateResolution(context.Background(), lookup)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = domain.VerifyActorPrivateResolution(v, jsoncanonicalizer.Transform, out, authority, binding, now); e != nil {
		t.Fatal(e)
	}
	lookup.Binding.ProviderIdentity = "http-text:" + strings.Repeat("b", 64)
	if _, e = registry.LookupActorPrivateResolution(context.Background(), lookup); e == nil {
		t.Fatal("other actor provider borrowed primary audit authority")
	}
	if requests.Load() != 1 {
		t.Fatal("unconfigured provider performed audit IO")
	}
}
