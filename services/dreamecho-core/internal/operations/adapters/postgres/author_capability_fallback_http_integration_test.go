//go:build integration

package postgres_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

func TestAuthorCapabilityRealHTTPUnknownThenExtraBackup(t *testing.T) {
	authorCapabilityRealHTTPUnknownThenExtraBackup(t, authorFallbackOptions{})
}

type authorFallbackOptions struct {
	capabilityCancellation bool
	captureAuthor          func(*httpFixture, map[string]any)
	playerPrice            string
	executionUOW           func(*authorExecutionFixture, ports.UnitOfWork) ports.UnitOfWork
	scenario               func(*productionAuthorRegistryFixture, *core.AuthorExecutionService, core.AuthorCapabilityInitialResult, domain.AuthorExecutionLocator, core.AuthorCapabilitySender, *atomic.Int64, *atomic.Int64)
}

func authorCapabilityRealHTTPUnknownThenExtraBackup(t *testing.T, options authorFallbackOptions) {
	var primaryCalls, backupCalls atomic.Int64
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryCalls.Add(1)
		c, _, e := w.(http.Hijacker).Hijack()
		if e != nil {
			t.Error(e)
			return
		}
		_ = c.Close()
	}))
	defer primary.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backupCalls.Add(1)
		var request struct {
			Model     string
			MaxTokens uint64 `json:"max_completion_tokens"`
			Messages  []struct{ Role, Content string }
		}
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-author-secret" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1048576)).Decode(&request) != nil || request.Model != "dreamecho_local_author_echo_v1" || request.MaxTokens != 1024 || len(request.Messages) != 2 {
			t.Error("backup vendor binding")
			w.WriteHeader(400)
			return
		}
		payload, _ := json.Marshal(map[string]any{"kind": "text", "text": "Synthetic AUTHOR HTTP candidate."})
		response := map[string]any{"id": "owned-backup-response", "object": "chat.completion", "created": 1, "model": "dreamecho_local_author_echo_v1", "service_tier": "default", "system_fingerprint": "owned-fingerprint", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": string(payload), "refusal": nil, "annotations": []any{}}, "finish_reason": "stop", "logprobs": nil}}, "usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 4, "total_tokens": 16, "prompt_tokens_details": map[string]any{"cached_tokens": 0, "audio_tokens": 0}, "completion_tokens_details": map[string]any{"reasoning_tokens": 0, "audio_tokens": 0}}}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer backup.Close()
	var primaryEndpoint, backupEndpoint string
	var target *url.URL
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if target == nil {
			http.Error(w, "not ready", 503)
			return
		}
		p := httputil.NewSingleHostReverseProxy(target)
		p.ModifyResponse = func(response *http.Response) error {
			t.Logf("backup Runtime HTTP status=%d protocol=%s", response.StatusCode, response.Header.Get("X-DreamEcho-Runtime-Result"))
			return nil
		}
		p.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, e error) {
			t.Logf("backup Runtime proxy transport=%T", e)
			w.WriteHeader(502)
		}
		p.ServeHTTP(w, r)
	}))
	defer proxy.Close()
	index := 0
	bind := func(f *authorExecutionFixture, _ string, identity string, reg map[string]any) {
		index++
		if index == 1 {
			primaryEndpoint = authorRuntimePython(t, &actualAuthorExecution{f: f}, primary.URL, identity)
			hash, e := bridge.AuthorRuntimeEndpointBindingHash(primaryEndpoint, true)
			if e != nil {
				t.Fatal(e)
			}
			reg["endpointBindingHash"] = hash
			return
		}
		if index != 2 {
			t.Fatal("fixture requires exactly two ordered models")
		}
		backupEndpoint = proxy.URL + bridge.AuthorCapabilityPath
		hash, e := bridge.AuthorCapabilityEndpointBindingHash(backupEndpoint, true)
		if e != nil {
			t.Fatal(e)
		}
		reg["endpointBindingHash"] = hash
		routingRegistryHash(t, reg)
		ref := reg["reference"].(map[string]any)
		binding := map[string]any{"deploymentId": ref["deploymentId"], "deploymentRevision": ref["revision"], "physicalBindingHash": reg["physicalBindingHash"], "providerConfigurationHash": ref["configurationHash"], "providerProfileKey": reg["providerProfileKey"]}
		runtimeURL := authorCapabilityPython(t, f, backup.URL, identity, binding)
		target, e = url.Parse(runtimeURL)
		if e != nil {
			t.Fatal(e)
		}
		target.Path = ""
	}
	factory := func(_ *productionAuthorRegistryFixture) (core.AuthorRuntimeSender, func() int) {
		client, e := bridge.NewAuthorClient(bridge.ClientConfig{Endpoint: primaryEndpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: 2 * time.Second}, loadHTTPValidator(t))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(client.Close)
		return client, func() int { return int(primaryCalls.Load()) }
	}
	after := func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, first core.AuthorCapabilityInitialResult, firstErr error, locator domain.AuthorExecutionLocator) {
		if !first.Consumed || first.Result.Outcome != "unknown" || first.Result.Terminal != nil || primaryCalls.Load() != 1 || firstErr == nil || index != 2 {
			t.Fatalf("primary unknown consumed=%v outcome=%s calls=%d err=%v models=%d", first.Consumed, first.Result.Outcome, primaryCalls.Load(), firstErr, index)
		}
		client, e := bridge.NewAuthorCapabilityClient(bridge.ClientConfig{Endpoint: backupEndpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: 2 * time.Second}, loadHTTPValidator(t))
		if e != nil {
			t.Fatal(e)
		}
		defer client.Close()
		if options.scenario != nil {
			options.scenario(reg, execution, first, locator, client, &primaryCalls, &backupCalls)
			return
		}
		follow, e := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: reg.store, Validator: loadHTTPValidator(t), Sender: client, SigningKey: []byte(strings.Repeat("k", 32))})
		if e != nil {
			t.Fatal(e)
		}
		delay := time.Duration(first.Plan.RetryBackoffMs)*time.Millisecond + 25*time.Millisecond
		if delay > 30*time.Second || !time.Now().Add(delay).Before(first.Lease.LeaseUntil) {
			t.Fatal("bounded original retry window required")
		}
		time.Sleep(delay)
		result, e := follow.Continue(context.Background(), first.Lease)
		if e != nil || result.Knowledge != domain.Committed || result.Outcome != "committed" || result.Terminal == nil || backupCalls.Load() != 1 {
			t.Fatalf("backup completion knowledge=%v outcome=%s calls=%d err=%v", result.Knowledge, result.Outcome, backupCalls.Load(), e)
		}
		_, e = follow.Continue(context.Background(), first.Lease)
		if e == nil || primaryCalls.Load() != 1 || backupCalls.Load() != 1 {
			t.Fatal("repeat dispatched", e)
		}
		var dispatches, unknown, extras, completions, terminals, resolutions int
		e = reg.execution.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches d LEFT JOIN dreamecho_operations.author_runtime_observations o USING(tenant_id,principal_id,region,operation_id) WHERE d.tenant_id=$1 AND d.operation_id=$2 AND coalesce(o.outcome,'unknown')='unknown'),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2 AND budget_kind='extra'),(SELECT count(*) FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2),(SELECT count(*) FROM dreamecho_operations.capability_execution_resolutions x JOIN dreamecho_operations.author_runtime_dispatches d USING(tenant_id,principal_id,region,provider_call_id) WHERE d.tenant_id=$1 AND d.operation_id=$2)`, reg.execution.scope.TenantID, locator.OperationID).Scan(&dispatches, &unknown, &extras, &completions, &terminals, &resolutions)
		if e != nil || dispatches != 1 || unknown != 1 || extras != 1 || completions != 1 || terminals != 1 || resolutions != 0 {
			t.Fatal("originals and liability", dispatches, unknown, extras, completions, terminals, resolutions, e)
		}
		var primaryID, backupID string
		e = reg.execution.admin.QueryRow(context.Background(), `SELECT (SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),(SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2)`, reg.execution.scope.TenantID, locator.OperationID).Scan(&primaryID, &backupID)
		if e != nil {
			t.Fatal("actual billing call identities", e)
		}
		assertAuthorSupplierReceipt(t, reg, primaryID, "author", "1")
		assertAuthorSupplierReceipt(t, reg, backupID, "capability_execution", "1")
		var supplierCount int
		var supplierTotal string
		e = reg.execution.admin.QueryRow(context.Background(), `SELECT count(*),sum(amount_units)::text FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1`, reg.execution.scope.TenantID).Scan(&supplierCount, &supplierTotal)
		if e != nil || supplierCount != 2 || supplierTotal != "2" {
			t.Fatal("actual per-call supplier total", supplierCount, supplierTotal, e)
		}
	}
	authorCapabilityInitialWithOptions(t, true, authorInitialOptions{bind: bind, senderFactory: factory, afterInitial: after, backup: true, playerPrice: options.playerPrice, executionUOW: options.executionUOW, capabilityCancellation: options.capabilityCancellation, captureAuthor: options.captureAuthor})
}

func authorCapabilityPython(t *testing.T, f *authorExecutionFixture, vendor, identity string, binding map[string]any) string {
	t.Helper()
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	provider, python := os.Getenv("DREAMECHO_AUTHOR_PROVIDER_TEST_ROOT"), os.Getenv("DREAMECHO_RUNTIME_TEST_PYTHON")
	if provider == "" || python == "" {
		t.Fatal("frozen Runtime/Python required")
	}
	raw, e := json.Marshal(binding)
	if e != nil {
		t.Fatal(e)
	}
	script := `import os,sys,json
if any(k.upper().startswith(('DREAMECHO_','PG','AWS_','OPENAI_','ANTHROPIC_','AZURE_')) for k in os.environ):raise SystemExit(2)
from pathlib import Path
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
from dreamecho_agent_runtime.execution.author_capability import AuthorCapabilityHTTPConfig,AuthorCapabilityHttpTextProvider,create_author_capability_server
v=CanonicalValidator(Path(sys.argv[1])/'contracts/json-schema/dreamecho.schema.json')
p=AuthorCapabilityHttpTextProvider(HttpTextConfig(provider_identity=sys.argv[3],endpoint=sys.argv[2]+'/v1/chat/completions',model='dreamecho_local_author_echo_v1',credential_reference='owned-author-secret',max_output_tokens=2048,timeout_seconds=.7,development_loopback=True),resolve_secret=lambda r:'synthetic-author-secret' if r=='owned-author-secret' else None,validator=v)
s=create_author_capability_server(config=AuthorCapabilityHTTPConfig(host='127.0.0.1',port=0,mode='development-loopback',service_bearer='b'*32,authorization_hmac_key=b'k'*32),provider=p,validator=v,configuration_hash=sys.argv[4],recipe_key=sys.argv[6],recipe_version=sys.argv[5],binding=json.loads(sys.argv[7]))
import traceback
original_admit=s.author_executor._admit
def diagnosed_admit(body):
    try:return original_admit(body)
    except Exception as error:
        for frame in traceback.extract_tb(error.__traceback__):
            print("AUTHOR_V2_ADMIT_FRAME",Path(frame.filename).name,frame.lineno,frame.name,file=sys.stderr,flush=True)
        raise
s.author_executor._admit=diagnosed_admit
print(s.server_address[1],flush=True)
s.serve_forever()
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	child := exec.CommandContext(ctx, python, "-X", "utf8", "-u", "-c", script, root, vendor, identity, f.registration.ConfigurationHash, f.registration.RecipeVersion, f.registration.HandlerKey, string(raw))
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(key) {
		case "PATH", "SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "TEMP", "TMP", "USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "TZ":
			child.Env = append(child.Env, v)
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
	select {
	case port := <-ports:
		if port == "" {
			t.Fatal("backup Runtime unavailable")
		}
		return "http://127.0.0.1:" + port
	case <-time.After(5 * time.Second):
		t.Fatal("backup Runtime startup timeout")
	}
	return ""
}
