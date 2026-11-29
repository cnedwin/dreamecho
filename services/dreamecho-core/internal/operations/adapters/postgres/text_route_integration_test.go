//go:build integration

package postgres_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	candidate "dreamecho.local/core/internal/operations/adapters/candidate"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

// An explicitly loaded deterministic test approval; vendor prose never grants
// itself approval and no remote moderation runs inside TxB.
type textFixtureApproval struct{}

func (textFixtureApproval) Approve(scope core.Scope, speaker, text string, audience json.RawMessage) bool {
	var a struct {
		Kind  string
		Scope struct{ TenantID, InstanceID, BranchID string }
	}
	return json.Unmarshal(audience, &a) == nil && speaker != "" && text == "Local HTTP provider candidate." && a.Kind == "public_scene" && a.Scope.TenantID == scope.TenantID && a.Scope.InstanceID == scope.InstanceID && a.Scope.BranchID == scope.BranchID
}

func textNativeBase(t *testing.T) (*fixture, core.AcceptCommand, *wire.Validator) {
	f, c, v := nativeBase(t)
	f.config.PresentationCompiler = presentation.NewCompiler(v, presentation.Config{DevelopmentFixture: true, ContentVersion: digest("original-fixture-content"), TextPolicy: textFixtureApproval{}})
	f.service = core.New(f.config)
	return f, c, v
}

// This local provider is an actual HTTP listener. Its finite synthetic output
// proves the protocol and transaction seam, not model quality or supplier bills.
func textHTTPVendor(t *testing.T, unknown bool) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	calls := new(atomic.Int64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer local-text-fixture-secret" || !strings.HasPrefix(r.Header.Get("X-DreamEcho-Provider-Call-Id"), "de_providercall_") || r.Header.Get("Idempotency-Key") != "dreamecho-provider-"+r.Header.Get("X-DreamEcho-Provider-Call-Id") {
			t.Error("provider request method/path/auth or original identity mismatch")
		}
		var request struct {
			Model     string `json:"model"`
			MaxTokens uint64 `json:"max_completion_tokens"`
			Messages  []struct{ Role, Content string }
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&request) != nil || request.Model != "text-model-1" || request.MaxTokens != 128 || len(request.Messages) != 2 || request.Messages[1].Role != "user" {
			t.Error("model/request was not bound to selected TEXT deployment")
			w.WriteHeader(400)
			return
		}
		var input map[string]any
		if json.Unmarshal([]byte(request.Messages[1].Content), &input) != nil {
			t.Error("missing governed input")
			w.WriteHeader(400)
			return
		}
		context, ok := input["contextPack"].(map[string]any)
		if !ok {
			t.Error("missing actor context")
			w.WriteHeader(400)
			return
		}
		if context["role"] != "actor" || input["currentWorkingIntent"] == nil || input["contributionManifest"] == nil {
			t.Error("provider lacked actual authorized actor projections")
			w.WriteHeader(400)
			return
		}
		if unknown {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		readScope := context["readScope"].(map[string]any)
		items := map[string]any{"items": []any{map[string]any{"kind": "dialogue", "speakerCharacterId": readScope["observerCharacterId"], "text": "Local HTTP provider candidate.", "audience": context["outputAudience"], "sourceManifest": input["contributionManifest"]}}}
		content, _ := json.Marshal(items)
		response := map[string]any{"id": "local-response-1", "object": "chat.completion", "created": 1, "model": "text-model-1", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": string(content)}, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 5, "total_tokens": 16}}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(server.Close)
	return server, calls
}

func textPythonRuntime(t *testing.T, v *wire.Validator, vendor string) *bridge.Client {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	providerRoot := os.Getenv("DREAMECHO_TEXT_PROVIDER_TEST_ROOT")
	if providerRoot == "" {
		providerRoot = root
	}
	python := os.Getenv("DREAMECHO_RUNTIME_TEST_PYTHON")
	if python == "" {
		python = filepath.Join(root, "work/d0-venv/Scripts/python.exe")
	}
	script := `import os,sys
if any(key.upper().startswith(('DREAMECHO_', 'PG', 'AWS_', 'OPENAI_', 'ANTHROPIC_', 'AZURE_')) for key in os.environ):
    print('environment_denied',flush=True);raise SystemExit(2)
from pathlib import Path
from datetime import datetime,timezone
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig,HttpTextProvider
from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig,create_server
validator=CanonicalValidator(Path(sys.argv[1])/'contracts/json-schema/dreamecho.schema.json')
provider=HttpTextProvider(HttpTextConfig(provider_identity='http-text:'+'d'*64,endpoint=sys.argv[2]+'/v1/chat/completions',model='text-model-1',credential_reference='local-fixture',max_output_tokens=128,timeout_seconds=2,development_loopback=True),resolve_secret=lambda reference:'local-text-fixture-secret' if reference=='local-fixture' else None,validator=validator)
server=create_server(config=RuntimeHTTPConfig(host='127.0.0.1',port=0,mode='development-loopback',service_bearer='b'*32,authorization_hmac_key=b'k'*32),provider=provider,validator=validator,now=lambda:datetime.now(timezone.utc))
print(server.server_address[1],flush=True)
server.serve_forever()
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	child := exec.CommandContext(ctx, python, "-X", "utf8", "-u", "-c", script, root, vendor)
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		switch strings.ToUpper(key) {
		case "PATH", "SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "TEMP", "TMP", "USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "TZ":
			child.Env = append(child.Env, value)
		}
	}
	child.Env = append(child.Env, "PYTHONPATH="+filepath.Join(providerRoot, "services/dreamecho-agent-runtime/src"), "PYTHONDONTWRITEBYTECODE=1")
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	ports := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(stdout)
		if s.Scan() {
			ports <- s.Text()
		} else {
			ports <- ""
		}
	}()
	var port string
	select {
	case port = <-ports:
	case <-time.After(5 * time.Second):
		t.Fatal("real HTTP provider Runtime did not start within5s")
	}
	if port == "" || port == "environment_denied" {
		t.Fatal("real HTTP provider Runtime unavailable or inherited forbidden environment")
	}
	client, err := bridge.NewClient(bridge.ClientConfig{Endpoint: "http://127.0.0.1:" + port + "/internal/dreamecho/v1/runtime-executions", ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: 4 * time.Second}, v)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client
}

func textRouteWorker(t *testing.T, f *fixture, c core.AcceptCommand, v *wire.Validator, runtime core.RuntimeInvoker) *core.WorkerService {
	t.Helper()
	_, login := routeWorkerJob(t, f, c)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active) VALUES($1,$2,$3,$4,1,true)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.SessionEpoch); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'PLAYER',1,clock_timestamp()+interval '30 minutes')`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "text-worker"))
		return err
	})
	factory, err := bridge.NewTextStepFactory(v, []byte(strings.Repeat("k", 32)), bridge.TextRouteConfig{ConfigurationHash: digest("synthetic-registered-text-config"), EffectiveMaxOutputTokens: 128, Deployment: bridge.TextDeployment{ProviderIdentity: "http-text:" + strings.Repeat("d", 64), ProviderProfileKey: "local_http", ProviderModelKey: "text-model-1", MaxOutputTokens: 128}, Selection: domain.PerformanceRouteDecision{Model: domain.PerformanceModelV1{Key: "actor_text", Capability: domain.PerformanceChatText, Label: domain.PerformanceLabelV1{EN: "Text", ZH: "文本"}, ProviderProfileKey: "local_http", ProviderModelKey: "text-model-1", Enabled: true, ProviderCostUpperBound: "7", ProviderCostCurrency: "USD", MaxInputTokens: 1024, MaxOutputTokens: 128, RequestTimeoutMs: 3000}, Route: domain.PerformanceRouteV1{Key: "chat", Capability: domain.PerformanceChatText, PrimaryModelKey: "actor_text", BackupModelKeys: []string{}, KnownFailureMaxAttempts: 2, FailureThreshold: 2, FailureWindowSeconds: 60, CooldownSeconds: 30, HalfOpenLeaseSeconds: 10, RetryBackoffMs: 0, OperationDeadlineMs: 30000}, BudgetKind: "normal", AttemptNumber: 1, EffectiveDeadline: time.Now().UTC().Add(20 * time.Second)}})
	if err != nil {
		t.Fatal(err)
	}
	worker, err := core.NewWorkerService(core.WorkerServiceConfig{Coordinator: f.service, BaseUnitOfWork: f.config.UnitOfWork, Identity: identity.NewService(nil, identityDB.NewMembershipReader()), Discovery: adapter.NewWorkerDiscovery(workerLoginPool(t, f, login)), WorkerID: f.id("worker", "text-http"), LeaseDuration: 30 * time.Second, Engine: func(coordinator *core.Service) (*core.TurnEngine, error) {
		return core.NewTurnEngine(core.TurnEngineConfig{Coordinator: coordinator, Runtime: runtime, Candidates: candidate.NewDecoder(v), PrepareStep: factory.Prepare, PolicyVersion: digest("text-engine-policy"), BudgetVersion: digest("text-engine-budget"), RouteHash: factory.RouteHash(), MaxContextBytes: 65536, Deadline: 15 * time.Second})
	}})
	if err != nil {
		t.Fatal(err)
	}
	return worker
}

func TestCoreTextRouteWorkerLocalHTTPCommitsOnce(t *testing.T) {
	f, c, v := textNativeBase(t)
	vendor, calls := textHTTPVendor(t, false)
	runtime := textPythonRuntime(t, v, vendor.URL)
	worker := textRouteWorker(t, f, c, v, runtime)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || claim.Capability == nil {
		t.Fatalf("actual worker claim: %v", err)
	}
	result, err := worker.ExecuteClaim(context.Background(), claim.Capability)
	if err != nil || result.Knowledge != core.Committed || result.Snapshot.Receipt == nil || result.Snapshot.CapturedUnits != 25 || result.Snapshot.HeldUnits != 0 || calls.Load() != 2 {
		t.Fatalf("local HTTP actor pipeline calls=%d outcome=%s err=%v", calls.Load(), result.Snapshot.BusinessOutcome, err)
	}
	if _, err = worker.ExecuteClaim(context.Background(), claim.Capability); err == nil || calls.Load() != 2 {
		t.Fatal("worker capability resent provider HTTP")
	}
	job, err := worker.InspectJobClaim(context.Background(), locator, claim.Job.ClaimID)
	if err != nil || job.State != "DONE" {
		t.Fatal("original job not atomically terminal", err)
	}
	body, err := f.service.ReadResult(context.Background(), f.scope, c.Identity)
	if err != nil || v.Validate("#/$defs/PresentationPlan", []byte(body.Text)) != nil {
		t.Fatal("no governed canonical presentation", err)
	}
	var plan struct {
		OrderedCues []struct{ Type, ApprovedText string }
	}
	_ = json.Unmarshal([]byte(body.Text), &plan)
	dialogues := 0
	for _, cue := range plan.OrderedCues {
		if cue.Type == "dialogue" {
			dialogues++
			if cue.ApprovedText != "Local HTTP provider candidate." {
				t.Fatal("unexpected provider text")
			}
		}
	}
	if dialogues != 2 {
		t.Fatal("actor contributions not exact")
	}
}

func TestCoreTextRouteWorkerUnknownHTTPPreservesOriginalHoldAndBlocksSuccessor(t *testing.T) {
	f, c, v := textNativeBase(t)
	vendor, calls := textHTTPVendor(t, true)
	runtime := textPythonRuntime(t, v, vendor.URL)
	worker := textRouteWorker(t, f, c, v, runtime)
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(c.Identity), JobID: c.JobID}
	claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || claim.Capability == nil {
		t.Fatal(err)
	}
	result, err := worker.ExecuteClaim(context.Background(), claim.Capability)
	if err == nil || result.Knowledge != core.Reconciling || calls.Load() != 1 {
		t.Fatalf("unknown bought another provider call=%d knowledge=%s err=%v", calls.Load(), result.Knowledge, err)
	}
	again, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || again.Capability != nil || calls.Load() != 1 {
		t.Fatal("unknown original obtained successor", err)
	}
	original, err := f.service.InspectOriginalCommit(context.Background(), f.scope, c.Identity)
	if err != nil || original.Snapshot.BusinessOutcome != "OPEN" || original.Snapshot.HeldUnits != 25 || original.Snapshot.CapturedUnits != 0 || original.Snapshot.ReleasedUnits != 0 || original.Snapshot.Receipt != nil || original.Snapshot.AbortReceipt != nil {
		t.Fatal("unknown altered original customer funds/outcome", err)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var dispatches, outcomes, commits, events int
		err := tx.QueryRow(ctx, `SELECT (SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1),(SELECT count(*)FROM dreamecho_operations.dispatch_outcomes WHERE turn_id=$1 AND outcome='UNKNOWN'),(SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1),(SELECT count(*)FROM dreamecho_world.events WHERE turn_id=$1)`, c.Identity.TurnID).Scan(&dispatches, &outcomes, &commits, &events)
		if err == nil && (dispatches != 1 || outcomes != 1 || commits != 0 || events != 0) {
			t.Fatalf("unknown durable facts %d/%d/%d/%d", dispatches, outcomes, commits, events)
		}
		return err
	})
}
