//go:build integration

package postgres_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCoreAuthorRuntimeRegistrationConsumptionAndUnknownFence(t *testing.T) {
	runnerDSN := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	f := newRoutingServiceFixture(t, "7")
	var installed bool
	if e := f.actual.x.f.admin.QueryRow(context.Background(), `SELECT to_regclass('dreamecho_operations.author_runtime_deployments') IS NOT NULL AND to_regclass('dreamecho_operations.author_runtime_dispatches') IS NOT NULL`).Scan(&installed); e != nil || !installed {
		t.Fatal("new explicit AUTHOR provider/one-shot lane must be installed", e)
	}
	authorRuntimeActual(t, f, false, false)
	t.Run("actual_tcp_consumption_commit_reply_loss", func(t *testing.T) {
		t.Setenv("DREAMECHO_CORE_TEST_DATABASE_URL", runnerDSN)
		authorRuntimeActual(t, newRoutingServiceFixture(t, "7"), false, true)
	})
}

func TestCoreAuthorRuntimeActualUnknownCannotResendOrBecomeLocal(t *testing.T) {
	authorRuntimeActual(t, newRoutingServiceFixture(t, "7"), true, false)
}

// The accepted quote/configuration is the existing actual synthetic fixture.
// An independently installed real HTTP protocol and admin provider registration
// prove this private component. No production offer/readiness is installed.
func authorRuntimeActual(t *testing.T, f *routingServiceFixture, unknown, commitUnknown bool) {
	t.Helper()
	x := f.actual.x
	calls := new(atomic.Int64)
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var request struct {
			Model     string
			MaxTokens uint64 `json:"max_completion_tokens"`
			Messages  []struct{ Role, Content string }
		}
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-author-secret" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&request) != nil || request.Model != "dreamecho_local_author_echo_v1" || request.MaxTokens != 1024 || len(request.Messages) != 2 {
			t.Error("actual vendor request binding")
			w.WriteHeader(400)
			return
		}
		var input map[string]json.RawMessage
		if json.Unmarshal([]byte(request.Messages[1].Content), &input) != nil || input["authorContext"] == nil || input["authorization"] != nil || input["runId"] != nil {
			t.Error("complete pure AUTHOR input only")
			w.WriteHeader(400)
			return
		}
		if unknown {
			conn, _, e := w.(http.Hijacker).Hijack()
			if e == nil {
				conn.Close()
			}
			return
		}
		payload, _ := json.Marshal(map[string]any{"kind": "text", "text": "Synthetic AUTHOR HTTP candidate."})
		response := map[string]any{"id": "owned-author-http-response", "object": "chat.completion", "created": 1, "model": "dreamecho_local_author_echo_v1", "service_tier": "default", "system_fingerprint": "owned-fingerprint", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": string(payload), "refusal": nil, "annotations": []any{}}, "finish_reason": "stop", "logprobs": nil}}, "usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 4, "total_tokens": 16, "prompt_tokens_details": map[string]any{"cached_tokens": 0, "audio_tokens": 0}, "completion_tokens_details": map[string]any{"reasoning_tokens": 0, "audio_tokens": 0}}}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(vendor.Close)
	identity := "http-text:" + strings.TrimPrefix(digest(t.Name()+"actual-provider"), "sha256:")
	runtimeEndpoint := authorRuntimePython(t, x, vendor.URL, identity)
	endpointHash, e := bridge.AuthorRuntimeEndpointBindingHash(runtimeEndpoint, true)
	if e != nil {
		t.Fatal(e)
	}
	reg := routingRegistry(t, x.f, "independent_author_http")
	primary := f.request.FrozenSelection.OrderedModels[0].Model
	reg["deploymentKind"] = "provider"
	reg["providerProfileKey"] = primary.ProviderProfileKey
	reg["providerModelKey"] = primary.ProviderModelKey
	reg["runtimeProtocolKey"] = "dreamecho_author_runtime_text_v1"
	reg["endpointBindingHash"] = endpointHash
	routingRegistryHash(t, reg)
	if e = routingInsertRegistry(t, x.f, reg); e != nil {
		t.Fatal("actual audited provider registration", e)
	}
	ref := reg["reference"].(map[string]any)
	if _, e = x.f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.author_runtime_deployments(tenant_id,region,deployment_id,deployment_revision,adapter_key,adapter_version,provider_identity,max_output_tokens,endpoint_binding_hash,supplier_currency,supplier_upper_bound_minor)VALUES($1,$2,$3,$4,$5,$6,$7,2048,$8,'USD',1)`, x.f.scope.TenantID, x.f.scope.Region, ref["deploymentId"], ref["revision"], core.AuthorRuntimeAdapterKey, core.AuthorRuntimeAdapterVersion, identity, endpointHash); e != nil {
		t.Fatal("explicit installed AUTHOR descriptor", e)
	}
	actual := routingServiceRequestFor(t, x, reg, "ugc_text", "author_runtime")
	for _, v := range actual.request["frozenSelection"].(map[string]any)["orderedModels"].([]any) {
		w := v.(map[string]any)["deployment"].(map[string]any)
		w["adapterKey"] = core.AuthorRuntimeAdapterKey
		w["adapterVersion"] = core.AuthorRuntimeAdapterVersion
	}
	raw := []byte(performanceCanonical(t, actual.request))
	decoded, e := core.NewRoutingCodec(loadHTTPValidator(t)).DecodeAdmission(raw)
	if e != nil {
		t.Fatal(e)
	}
	store, e := adapter.NewAuthorRuntimeRoutingStore(loadHTTPValidator(t))
	if e != nil {
		t.Fatal(e)
	}
	routing, e := core.NewAuthorRuntimeRoutingService(core.PerformanceRoutingServiceConfig{BaseUnitOfWork: adapter.NewUnitOfWork(x.f.manager), Store: store, AuthorityStore: adapter.NewStore(), AuthorityVerifier: x.http.fixture.config.Authority, Commerce: x.config.PerformanceOperations, AuthorTasks: x.f.store, Validator: loadHTTPValidator(t)})
	if e != nil {
		t.Fatal(e)
	}
	execution := x.service
	var dropped <-chan struct{}
	var targeted *authorRuntimeConsumeUOW
	if commitUnknown {
		cfg := x.f.execution.Config().Copy()
		address, notice := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
		dropped = notice
		host, portText, e := net.SplitHostPort(address)
		if e != nil {
			t.Fatal(e)
		}
		port, e := strconv.ParseUint(portText, 10, 16)
		if e != nil {
			t.Fatal(e)
		}
		cfg.ConnConfig.Host = host
		cfg.ConnConfig.Port = uint16(port)
		cfg.MaxConns = 1
		pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(pool.Close)
		manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
		if e != nil {
			t.Fatal(e)
		}
		targeted = &authorRuntimeConsumeUOW{normal: adapter.NewUnitOfWork(x.f.manager), fault: adapter.NewUnitOfWork(manager)}
		execution = x.worker(t, targeted, typed("worker", t.Name()+"actual-consume-ack"), 5*time.Second)
	}
	service, e := core.NewAuthorRuntimeService(core.AuthorRuntimeServiceConfig{Execution: execution, Routing: routing, Store: store, SigningKey: []byte(strings.Repeat("k", 32))})
	if e != nil {
		t.Fatal(e)
	}
	claim, e := execution.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal("actual discovery/assigned task claim", e)
	}
	if targeted != nil {
		targeted.armed = true
	}
	authority := domain.RoutingOriginalAuthority{Scope: decoded.Request.Scope, Anchor: decoded.Request.Anchor, Authority: decoded.Request.ExpectedAuthority}
	prepared, e := service.Prepare(context.Background(), claim.Capability, authority, raw)
	if commitUnknown {
		if prepared.Knowledge != domain.Reconciling || prepared.Permit != nil || prepared.Original != nil || targeted.faultCalls != 1 || calls.Load() != 0 {
			t.Fatal("actual consumption COMMIT uncertainty minted permit/body or followed up", prepared.Knowledge, targeted.faultCalls, calls.Load(), e)
		}
		select {
		case <-dropped:
		case <-time.After(time.Second):
			t.Fatal("actual PostgreSQL COMMIT reply was not discarded")
		}
		var rows int
		if e = x.f.admin.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2`, x.f.scope.TenantID, x.locator.OperationID).Scan(&rows); e != nil || rows != 1 {
			t.Fatal("actual durable original survived lost COMMIT reply", rows, e)
		}
		again, err := x.service.Claim(context.Background(), x.locator)
		if again.Capability != nil || calls.Load() != 0 {
			t.Fatal("consumed original created a successor claim/send", again.Disposition, err)
		}
		t.Log("Actual assigned LOGIN TCP COMMIT response discarded; one durable consumption, no private permit, zero provider HTTP and no follow-up UOW")
		return
	}
	if e != nil || prepared.Knowledge != domain.Committed || prepared.Permit == nil {
		var pg *pgconn.PgError
		if errors.As(e, &pg) {
			t.Log("finite internal SQL phase", pg.Code, pg.Message)
		}
		t.Fatal("actual fresh task and unique AUTHOR dispatch consumption", prepared.Knowledge, "hasOriginal", prepared.Original != nil, e)
	}
	client, e := bridge.NewAuthorClient(bridge.ClientConfig{Endpoint: runtimeEndpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: 2 * time.Second}, loadHTTPValidator(t))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(client.Close)
	result, e := client.Execute(context.Background(), prepared.Permit)
	if unknown {
		if e == nil || result.Candidate.Status != "unknown" || len(result.Candidate.CanonicalCandidateJSON) != 0 || result.Transport.Unknown == nil {
			t.Fatal("actual entered HTTP uncertainty must expose no candidate or zero/finality", result.Candidate.Status, e)
		}
	} else if e != nil || result.Candidate.Status != "proposed" || string(result.Candidate.CanonicalCandidateJSON) != `{"kind":"text","text":"Synthetic AUTHOR HTTP candidate."}` || result.Transport.Response == nil || result.Transport.Response.Usage.Reported == nil || result.Transport.Response.Usage.Reported.TotalTokens != 16 {
		t.Fatal("actual HMAC/Python/vendor/typed Go candidate", result.Candidate.Status, e)
	}
	observed, observeErr := service.Observe(context.Background(), prepared.Permit, result.Candidate.CanonicalResultJSON)
	if observeErr != nil || observed.Knowledge != domain.Committed || observed.Candidate == nil || observed.Candidate.Status != result.Candidate.Status {
		t.Fatal("fresh actual governance/worker before candidate metadata commit", observed.Knowledge, observeErr)
	}
	if calls.Load() != 1 {
		t.Fatal("one original provider call", calls.Load())
	}
	if _, e = client.Execute(context.Background(), prepared.Permit); e == nil || calls.Load() != 1 {
		t.Fatal("permit replay resent provider")
	}
	if _, e = service.Prepare(context.Background(), claim.Capability, authority, raw); e == nil || calls.Load() != 1 {
		t.Fatal("audit original recreated send permission")
	}
	var routes, consumed, locals, receipts, usage, observations int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*) FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.author_runtime_observations WHERE tenant_id=$1 AND supplier_finality='unknown')`, x.f.scope.TenantID).Scan(&routes, &consumed, &locals, &receipts, &usage, &observations); e != nil || routes != 1 || consumed != 1 || locals+receipts+usage != 0 || observations != 1 {
		t.Fatal("exact durable consumption, no LOCAL/terminal/supplier receipt authority", routes, consumed, locals, receipts, usage, observations, e)
	}
	if _, e = x.service.ExecuteLocal(context.Background(), claim.Capability); e == nil {
		t.Fatal("external consumed capability became local execution")
	}
	k, rlsErr := x.f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `SELECT set_config('dreamecho.principal_id',$1,true)`, typed("principal", t.Name()+"other-owner"))
		if e != nil {
			return e
		}
		var visible int
		e = tx.QueryRow(ctx, `SELECT(SELECT count(*)FROM dreamecho_operations.author_runtime_dispatches)+(SELECT count(*)FROM dreamecho_operations.author_runtime_observations)`).Scan(&visible)
		if e == nil && visible != 0 {
			t.Error("foreign owner read external AUTHOR metadata", visible)
		}
		return e
	})
	if rlsErr != nil || k != platform.Committed {
		t.Fatal("actual assigned-role RLS verification", k, rlsErr)
	}
	t.Log("Actual assigned task/HTTP candidate only; accepted configuration is explicitly synthetic, no production offer or supplier finality")
}

type authorRuntimeConsumeUOW struct {
	normal, fault ports.UnitOfWork
	armed         bool
	faultCalls    int
}

func (u *authorRuntimeConsumeUOW) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	if u.armed {
		u.faultCalls++
		return u.fault.Within(ctx, scope, fn)
	}
	return u.normal.Within(ctx, scope, fn)
}

func authorRuntimePython(t *testing.T, x *actualAuthorExecution, vendor, identity string) string {
	t.Helper()
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	provider := os.Getenv("DREAMECHO_AUTHOR_PROVIDER_TEST_ROOT")
	python := os.Getenv("DREAMECHO_RUNTIME_TEST_PYTHON")
	if provider == "" || python == "" {
		t.Fatal("explicit frozen local Runtime/Python fixture required")
	}
	script := `import os,sys
if any(k.upper().startswith(('DREAMECHO_','PG','AWS_','OPENAI_','ANTHROPIC_','AZURE_')) for k in os.environ):raise SystemExit(2)
from pathlib import Path
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
from dreamecho_agent_runtime.execution.author_runtime import AuthorRuntimeHTTPConfig,AuthorHttpTextProvider,create_author_server
v=CanonicalValidator(Path(sys.argv[1])/'contracts/json-schema/dreamecho.schema.json')
p=AuthorHttpTextProvider(HttpTextConfig(provider_identity=sys.argv[3],endpoint=sys.argv[2]+'/v1/chat/completions',model='dreamecho_local_author_echo_v1',credential_reference='owned-author-secret',max_output_tokens=2048,timeout_seconds=.7,development_loopback=True),resolve_secret=lambda r:'synthetic-author-secret' if r=='owned-author-secret' else None,validator=v)
s=create_author_server(config=AuthorRuntimeHTTPConfig(host='127.0.0.1',port=0,mode='development-loopback',service_bearer='b'*32,authorization_hmac_key=b'k'*32),provider=p,validator=v,configuration_hash=sys.argv[4],recipe_key=sys.argv[6],recipe_version=sys.argv[5])
print(s.server_address[1],flush=True)
s.serve_forever()
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	child := exec.CommandContext(ctx, python, "-X", "utf8", "-u", "-c", script, root, vendor, identity, x.f.registration.ConfigurationHash, x.f.registration.RecipeVersion, x.f.registration.HandlerKey)
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		switch strings.ToUpper(key) {
		case "PATH", "SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "TEMP", "TMP", "USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "TZ":
			child.Env = append(child.Env, value)
		}
	}
	child.Env = append(child.Env, "PYTHONPATH="+filepath.Join(provider, "services/dreamecho-agent-runtime/src"), "PYTHONDONTWRITEBYTECODE=1")
	stdout, e := child.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	child.Stderr = os.Stderr
	if e = child.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { child.Process.Kill(); child.Wait() })
	ports := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(stdout)
		if s.Scan() {
			ports <- s.Text()
		} else {
			ports <- ""
		}
	}()
	select {
	case p := <-ports:
		if p == "" {
			t.Fatal("AUTHOR Python unavailable")
		}
		return "http://127.0.0.1:" + p + bridge.AuthorRuntimePath
	case <-time.After(5 * time.Second):
		t.Fatal("AUTHOR Runtime bounded startup")
	}
	return ""
}
