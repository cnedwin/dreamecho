//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

// playerSignedSenderGate is the only sender path in this local fixture. It
// records acceptance before forwarding and fences an unaccepted call before
// an independent audit server may attest exclusion. Failed journal writes are
// fail-closed; the mutex makes acceptance and rejection mutually exclusive.
type playerSignedSenderGate struct {
	mu       sync.Mutex
	journal  *os.File
	states   map[string]string
	poisoned bool
}

func newPlayerSignedSenderGate(dir string) (*playerSignedSenderGate, error) {
	f, err := os.OpenFile(filepath.Join(dir, "sender-journal.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	return &playerSignedSenderGate{journal: f, states: map[string]string{}}, nil
}
func (g *playerSignedSenderGate) record(call, state string) error {
	raw, err := json.Marshal(map[string]string{"providerCallId": call, "state": state})
	if err != nil {
		return err
	}
	if _, err = g.journal.Write(append(raw, '\n')); err != nil {
		g.poisoned = true
		return err
	}
	if err = g.journal.Sync(); err != nil {
		g.poisoned = true
		return err
	}
	g.states[call] = state
	return nil
}
func (g *playerSignedSenderGate) fence(call string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.poisoned || call == "" || g.states[call] != "" {
		if !g.poisoned && call != "" && g.states[call] == "rejected" {
			return nil
		}
		return fmt.Errorf("call already fenced or accepted")
	}
	return g.record(call, "rejected")
}
func (g *playerSignedSenderGate) before(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost || r.URL.Path != "/internal/dreamecho/v2/image-video-executions" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("b", 32) || r.Header.Get("X-DreamEcho-Runtime-Result") != "image-video-v2" || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "authenticated sender required", http.StatusUnauthorized)
		return true
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil || len(body) >= 2<<20 {
		http.Error(w, "invalid request", 400)
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var req struct {
		Authorization struct {
			ProviderCallID string `json:"providerCallId"`
		} `json:"authorization"`
	}
	if json.Unmarshal(body, &req) != nil || req.Authorization.ProviderCallID == "" {
		http.Error(w, "invalid identity", 400)
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.poisoned || g.states[req.Authorization.ProviderCallID] != "" {
		http.Error(w, "call fenced or consumed", 409)
		return true
	}
	if g.record(req.Authorization.ProviderCallID, "accepted") != nil {
		http.Error(w, "journal unavailable", 503)
		return true
	}
	return false
}

func (g *playerSignedSenderGate) state(call string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.states[call]
}

func TestImageVideoPlayerSignedResolutionActualPostgres(t *testing.T) {
	for _, limit := range []uint32{1, 2} {
		t.Run(fmt.Sprintf("call_limit_%d", limit), func(t *testing.T) { playerSignedResolutionScenario(t, limit) })
	}
}

func playerSignedResolutionScenario(t *testing.T, maxCalls uint32) {
	gate, e := newPlayerSignedSenderGate(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer gate.journal.Close()
	audit := newPlayerSignedAudit(t, gate)
	defer audit.Close()
	var endpoint string
	var fault *playerPrepareCommitFault
	var executionStore ports.ImageVideoExecutionStore
	hooks := playerVisualFixtureHooks{BeforeRuntimeRequest: gate.before, OnRuntimeEndpoint: func(s string) { endpoint = s }, ConfigureExecution: func(c *core.ImageVideoExecutionConfig) {
		c.LeaseDuration = time.Second
		fault = &playerPrepareCommitFault{inner: c.WorkerUnitOfWork}
		c.WorkerUnitOfWork = fault
		c.ResolutionReader = audit
		executionStore = c.Store
	}}
	playerVisualGeneratedPNGScenarioWithHooks(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, _, selector map[string]any, calls *atomic.Int32, png []byte, storySnapshot func() string) bool {
		owner := recoveryRLSAdmit(t, turn, player, handler, selector, maxCalls)
		scope := domain.Scope{TenantID: owner.scope.TenantID, PrincipalID: owner.scope.PrincipalID, Region: owner.scope.Region}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		story := storySnapshot()
		if e := svc.Drain(ctx, scope, 1); e != nil {
			t.Fatal(e)
		}
		if !fault.fired.Load() || calls.Load() != 0 {
			t.Fatal("prepare acknowledgement not lost before sender")
		}
		var provider, oldCall, oldDispatch string
		var oldRequest []byte
		e := registry.execution.admin.QueryRow(ctx, `SELECT provider_identity,provider_call_id,dispatch_id,request_json FROM dreamecho_operations.capability_execution_dispatches WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, owner.receipt.OperationID).Scan(&provider, &oldCall, &oldDispatch, &oldRequest)
		if e != nil {
			t.Fatal(e)
		}
		seedPlayerResolutionAuthority(t, registry.execution.admin, owner.scope, audit.Config(provider))
		assertPlayerResolutionAuthorityLockAccess(t, owner.manager, owner.scope, audit.Config(provider).AuthorityID)
		configJSON, configError := json.Marshal(audit.Config(provider))
		if configError != nil {
			t.Fatal(configError)
		}
		if configError = loadHTTPValidator(t).Validate("#/$defs/CapabilityExecutionResolutionConfigV2", configJSON); configError != nil {
			t.Fatalf("independent audit configuration: %v", configError)
		}
		reader, ok := executionStore.(ports.CapabilityExecutionResolutionStore)
		if !ok {
			t.Fatal("actual execution resolution store required")
		}
		var original domain.CapabilityExecutionResolutionLookup
		k, e := owner.manager.Within(ctx, platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, func(tx context.Context) error {
			var e error
			original, e = reader.ReadResolutionLookup(tx, scope, oldCall)
			return e
		})
		if e != nil || k != platform.Committed || original.Binding.ProviderCallID != oldCall || original.Binding.DispatchID != oldDispatch {
			t.Fatalf("original bound lookup %v %v", k, e)
		}
		audit.RegisterBinding(original.Binding)
		wrong := original
		wrong.Binding.RequestHash = "sha256:" + strings.Repeat("0", 64)
		if _, e = audit.LookupExecutionResolution(ctx, wrong); e == nil || gate.state(oldCall) != "" {
			t.Fatal("wrong binding obtained or changed sender evidence")
		}
		var originalProcurement, originalSupplier string
		e = registry.execution.admin.QueryRow(ctx, `SELECT (SELECT private_json::jsonb->'approved'->'source'->'procurement' FROM dreamecho_commerce.performance_admissions WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4))::text,jsonb_build_array((SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billable_calls x WHERE x.tenant_id=$1),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE x.tenant_id=$1),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.cost_disputes x WHERE x.tenant_id=$1))::text`, scope.TenantID, scope.PrincipalID, scope.Region, owner.receipt.OperationID).Scan(&originalProcurement, &originalSupplier)
		if e != nil {
			t.Fatal(e)
		}
		// Wait for the actual database lease, not a fabricated expiry/clock.
		for {
			var expired, beforeDeadline bool
			if e = registry.execution.admin.QueryRow(ctx, `SELECT lease_until<=clock_timestamp(),deadline_at>clock_timestamp() FROM dreamecho_operations.image_video_execution_jobs WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, owner.receipt.OperationID).Scan(&expired, &beforeDeadline); e != nil {
				t.Fatal(e)
			}
			if !beforeDeadline {
				t.Fatal("original deadline elapsed")
			}
			if expired {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(20 * time.Millisecond):
			}
		}
		var state, outcome, held, captured string
		for until := time.Now().Add(8 * time.Second); ; {
			if e = svc.Drain(ctx, scope, 1); e != nil {
				t.Fatal(e)
			}
			e = registry.execution.admin.QueryRow(ctx, `SELECT j.state,c.business_outcome,m.held_units::text,m.captured_units::text FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, owner.receipt.OperationID).Scan(&state, &outcome, &held, &captured)
			if e != nil {
				t.Fatal(e)
			}
			if state == "DONE" {
				break
			}
			if time.Now().After(until) {
				t.Fatalf("original did not resolve: %s %s held%s calls%d", state, outcome, held, calls.Load())
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(20 * time.Millisecond):
			}
		}
		var dispatches, resolutions, admissions, reservations, terminals int
		var newCall string
		e = registry.execution.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_operations.capability_execution_resolutions WHERE (tenant_id,principal_id,region,provider_call_id)=($1,$2,$3,$5)),(SELECT count(*) FROM dreamecho_commerce.performance_admissions WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_commerce.account_money_reservations WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)),coalesce((SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4) AND provider_call_id<>$5 LIMIT 1),'')`, scope.TenantID, scope.PrincipalID, scope.Region, owner.receipt.OperationID, oldCall).Scan(&dispatches, &resolutions, &admissions, &reservations, &terminals, &newCall)
		wantOutcome, wantCaptured, wantCalls, wantDispatches := "COMMITTED", "7", int32(1), 2
		if maxCalls == 1 {
			wantOutcome, wantCaptured, wantCalls, wantDispatches = "ABORTED", "0", 0, 1
		}
		if e != nil || outcome != wantOutcome || held != "0" || captured != wantCaptured || calls.Load() != wantCalls || dispatches != wantDispatches || resolutions != 1 || admissions != 1 || reservations != 1 || terminals != 1 || gate.state(oldCall) != "rejected" || storySnapshot() != story || (maxCalls == 2 && (newCall == "" || newCall == oldCall || gate.state(newCall) != "accepted")) || (maxCalls == 1 && newCall != "") {
			t.Fatalf("signed recovery state=%s/%s held%s captured%s calls%d dispatch%d proof%d admissions%d reservations%d terminals%d newCall%v: %v", state, outcome, held, captured, calls.Load(), dispatches, resolutions, admissions, reservations, terminals, newCall != "", e)
		}
		var storedRequest, storedEnvelope []byte
		var storedProcurement string
		var supplierRetained bool
		e = registry.execution.admin.QueryRow(ctx, `SELECT d.request_json,r.envelope_json,(a.private_json::jsonb->'approved'->'source'->'procurement')::text,jsonb_build_array((SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billable_calls x WHERE x.tenant_id=d.tenant_id),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE x.tenant_id=d.tenant_id),(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.cost_disputes x WHERE x.tenant_id=d.tenant_id)) @> $6::jsonb FROM dreamecho_operations.capability_execution_dispatches d JOIN dreamecho_operations.capability_execution_resolutions r USING(tenant_id,principal_id,region,provider_call_id) JOIN dreamecho_commerce.performance_admissions a USING(tenant_id,principal_id,region,operation_id) WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id,d.provider_call_id)=($1,$2,$3,$4,$5)`, scope.TenantID, scope.PrincipalID, scope.Region, owner.receipt.OperationID, oldCall, originalSupplier).Scan(&storedRequest, &storedEnvelope, &storedProcurement, &supplierRetained)
		if e != nil || !bytes.Equal(storedRequest, oldRequest) || storedProcurement != originalProcurement || !supplierRetained {
			t.Fatalf("original request, purchase or supplier history changed: %v", e)
		}
		if _, e = domain.VerifyCapabilityExecutionResolution(loadHTTPValidator(t), jsoncanonicalizer.Transform, storedEnvelope, original.Authority, original.Binding, time.Now().UTC()); e != nil {
			t.Fatalf("persisted exact signed binding invalid: %v", e)
		}
		var altered domain.CapabilityExecutionResolutionEnvelope
		if e = json.Unmarshal(storedEnvelope, &altered); e != nil {
			t.Fatal(e)
		}
		signature, e := base64.RawURLEncoding.DecodeString(altered.Signature)
		if e != nil || len(signature) != ed25519.SignatureSize {
			t.Fatal("stored signature shape")
		}
		signature[0] ^= 1
		altered.Signature = base64.RawURLEncoding.EncodeToString(signature)
		bad, e := playerSignedAuditCanonical(altered)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = domain.VerifyCapabilityExecutionResolution(loadHTTPValidator(t), jsoncanonicalizer.Transform, bad, original.Authority, original.Binding, time.Now().UTC()); e == nil {
			t.Fatal("tampered persisted signature accepted")
		}
		journal, e := os.ReadFile(gate.journal.Name())
		if e != nil {
			t.Fatal(e)
		}
		entries := bytes.Split(bytes.TrimSpace(journal), []byte("\n"))
		if len(entries) != wantDispatches {
			t.Fatal("sender journal cardinality changed")
		}
		seen := map[string]string{}
		for _, raw := range entries {
			var entry map[string]string
			if json.Unmarshal(raw, &entry) != nil || len(entry) != 2 || entry["providerCallId"] == "" || seen[entry["providerCallId"]] != "" {
				t.Fatal("invalid durable sender journal")
			}
			seen[entry["providerCallId"]] = entry["state"]
		}
		if seen[oldCall] != "rejected" || (maxCalls == 2 && seen[newCall] != "accepted") {
			t.Fatal("durable sender state differs from attested outcome")
		}
		// A valid late old request cannot cross the durably closed sender gate.
		req, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(oldRequest))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+strings.Repeat("b", 32))
		req.Header.Set("X-DreamEcho-Runtime-Result", "image-video-v2")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict || calls.Load() != wantCalls {
			t.Fatal("late old sender request escaped fence")
		}
		if maxCalls == 1 {
			result := recoveryRLSPost(t, handler, owner.token, "results", "", map[string]any{"schemaVersion": "2", "operationId": owner.receipt.OperationID})
			if result.Code != http.StatusNotFound && result.Code != http.StatusForbidden {
				t.Fatalf("excluded result visible: %d", result.Code)
			}
			return true
		}
		result := recoveryRLSPost(t, handler, owner.token, "results", "", map[string]any{"schemaVersion": "2", "operationId": owner.receipt.OperationID})
		var view struct {
			Payload struct {
				Asset struct {
					AssetID string `json:"assetId"`
				} `json:"asset"`
			} `json:"payload"`
		}
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &view) != nil || view.Payload.Asset.AssetID == "" {
			t.Fatalf("resolved PNG result %d", result.Code)
		}
		lease := recoveryRLSPost(t, handler, owner.token, "read-leases", "", map[string]any{"schemaVersion": "2", "assetId": view.Payload.Asset.AssetID})
		if lease.Code != 200 {
			t.Fatalf("resolved PNG lease %d", lease.Code)
		}
		read := httptest.NewRequest("GET", "/api/dreamecho/v2/image-video/player/assets/"+view.Payload.Asset.AssetID+"/content", nil)
		read.Header.Set("Authorization", "Bearer "+owner.token)
		read.Header.Set("X-DreamEcho-Visual-Lease", base64.RawURLEncoding.EncodeToString(lease.Body.Bytes()))
		read.Header.Set("Range", fmt.Sprintf("bytes=0-%d", len(png)-1))
		got := httptest.NewRecorder()
		handler.ServeHTTP(got, read)
		if got.Code != http.StatusPartialContent || !bytes.Equal(got.Body.Bytes(), png) || calls.Load() != 1 {
			t.Fatalf("resolved PNG bytes %d", got.Code)
		}
		// The auditor's required rejection-fence precondition cannot be
		// established for the actually accepted new call.
		if e = gate.fence(newCall); e == nil {
			t.Fatal("accepted sender call obtained an exclusion fence")
		}
		return true
	}, 90*time.Second, hooks)
}
