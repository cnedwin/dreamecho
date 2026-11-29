//go:build integration

package postgres_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"dreamecho.local/core/internal/operations/adapters/runtimebridge"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

const playerSignedAuditSecret = "player-independent-audit-secret-2026"

type playerSignedAudit struct {
	mu        sync.Mutex
	gate      *playerSignedSenderGate
	key       ed25519.PrivateKey
	server    *httptest.Server
	validator *wire.Validator
	binding   *domain.CapabilityExecutionResolutionBinding
	envelope  []byte
}

func newPlayerSignedAudit(t *testing.T, gate *playerSignedSenderGate) *playerSignedAudit {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := &playerSignedAudit{gate: gate, key: key, validator: loadHTTPValidator(t)}
	a.server = httptest.NewServer(http.HandlerFunc(a.serve))
	return a
}

func (a *playerSignedAudit) Config(providerIdentity string) runtimebridge.CapabilityResolutionConfig {
	return runtimebridge.CapabilityResolutionConfig{
		AuthorityID: "player-test-independent-audit", Endpoint: a.server.URL + "/audit/execution",
		Issuer: "player-test-audit", KeyID: "player-test-key", ProviderIdentity: providerIdentity,
		PublicKey:           append([]byte(nil), a.key.Public().(ed25519.PublicKey)...),
		CredentialReference: "env:DREAMECHO_EXECUTION_AUDIT_PLAYER_FIXTURE", CredentialGeneration: 1, DevelopmentLoopback: true,
	}
}

func (a *playerSignedAudit) RegisterBinding(binding domain.CapabilityExecutionResolutionBinding) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.binding != nil {
		panic("player audit binding already registered")
	}
	a.binding = &binding
}

func (a *playerSignedAudit) LookupExecutionResolution(ctx context.Context, q domain.CapabilityExecutionResolutionLookup) ([]byte, error) {
	client, err := runtimebridge.NewCapabilityResolutionClient(a.Config(q.Binding.ProviderIdentity), a.validator, func(_ context.Context, ref string, generation uint64) (string, error) {
		if ref != "env:DREAMECHO_EXECUTION_AUDIT_PLAYER_FIXTURE" || generation != 1 {
			return "", runtimebridge.ErrBoundary
		}
		return playerSignedAuditSecret, nil
	})
	if err != nil {
		return nil, err
	}
	defer client.Close()
	return client.LookupExecutionResolution(ctx, q)
}

func (a *playerSignedAudit) Close() { a.server.Close() }

func (a *playerSignedAudit) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/audit/execution" || r.Header.Get("Authorization") != "Bearer "+playerSignedAuditSecret || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16385))
	if err != nil || len(raw) > 16384 || a.validator.Validate("#/$defs/CapabilityExecutionResolutionLookupV2", raw) != nil {
		http.Error(w, "invalid lookup", http.StatusBadRequest)
		return
	}
	var lookup struct {
		Binding domain.CapabilityExecutionResolutionBinding `json:"binding"`
	}
	if json.Unmarshal(raw, &lookup) != nil {
		http.Error(w, "invalid lookup", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.binding == nil || lookup.Binding != *a.binding {
		http.Error(w, "binding mismatch", http.StatusConflict)
		return
	}
	if a.envelope == nil {
		if a.gate.fence(lookup.Binding.ProviderCallID) != nil {
			http.Error(w, "call not excluded", http.StatusConflict)
			return
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		evidence := domain.CapabilityExecutionResolutionEvidence{
			SchemaVersion: "2", Kind: "dreamecho.capability.execution_exclusion.v2", Audience: "dreamecho.core.execution_resolution.v2",
			Issuer: "player-test-audit", KeyID: "player-test-key", Binding: lookup.Binding,
			Outcome: "not_sent", NoExecution: true, NoOutput: true, IssuedAt: now, ExpiresAt: now.Add(2 * time.Minute),
		}
		signed, err := playerSignedAuditCanonical(evidence)
		if err != nil {
			http.Error(w, "encoding failure", 500)
			return
		}
		envelope := domain.CapabilityExecutionResolutionEnvelope{SchemaVersion: "2", Evidence: evidence, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(a.key, signed))}
		a.envelope, err = playerSignedAuditCanonical(envelope)
		if err != nil {
			http.Error(w, "encoding failure", 500)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(a.envelope)
}

func playerSignedAuditCanonical(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return jsoncanonicalizer.Transform(raw)
}
