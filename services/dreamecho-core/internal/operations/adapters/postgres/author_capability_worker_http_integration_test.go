//go:build integration

package postgres_test

import (
	"context"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuthorCapabilityWorkerRealHTTPUnknownBackupConsent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed bool
	}{{"uncertain_backup_allowed", true}, {"uncertain_backup_denied", false}} {
		t.Run(tc.name, func(t *testing.T) {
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
			before := func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, initial *core.AuthorCapabilityInitialService, cap *core.AuthorExecutionCapability, locator domain.AuthorExecutionLocator) {
				client, e := bridge.NewAuthorCapabilityClient(bridge.ClientConfig{Endpoint: backupEndpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: 2 * time.Second}, loadHTTPValidator(t))
				if e != nil {
					t.Fatal(e)
				}
				defer client.Close()
				follow, e := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: reg.store, Validator: loadHTTPValidator(t), Sender: client, SigningKey: []byte(strings.Repeat("k", 32))})
				if e != nil {
					t.Fatal(e)
				}
				worker := core.AuthorCapabilityExecutionWorker{AuthorExecutionService: execution, Initial: initial, FollowOn: follow}
				result, e := worker.ExecuteCapability(context.Background(), cap)
				if tc.allowed {
					if e != nil || result.Knowledge != domain.Committed || result.Terminal == nil || primaryCalls.Load() != 1 || backupCalls.Load() != 1 {
						t.Fatalf("automatic backup knowledge=%v terminal=%v primary=%d backup=%d err=%v", result.Knowledge, result.Terminal != nil, primaryCalls.Load(), backupCalls.Load(), e)
					}
				} else if e == nil || result.Terminal != nil || primaryCalls.Load() != 1 || backupCalls.Load() != 0 {
					t.Fatalf("missing consent knowledge=%v terminal=%v primary=%d backup=%d err=%v", result.Knowledge, result.Terminal != nil, primaryCalls.Load(), backupCalls.Load(), e)
				}
				// Sequence increments survive rollback, exposing attempted inserts.
				_, e = reg.execution.admin.Exec(context.Background(), `CREATE SEQUENCE public.author_replay_exclusion_probe;
CREATE FUNCTION public.author_replay_exclusion_probe() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN PERFORM nextval('public.author_replay_exclusion_probe'); RETURN NEW; END $$;
CREATE TRIGGER a_author_replay_exclusion_probe BEFORE INSERT ON dreamecho_operations.author_execution_exclusions FOR EACH ROW EXECUTE FUNCTION public.author_replay_exclusion_probe()`)
				if e != nil {
					t.Fatal("install replay probe", e)
				}
				defer func() {
					_, err := reg.execution.admin.Exec(context.Background(), `DROP TRIGGER a_author_replay_exclusion_probe ON dreamecho_operations.author_execution_exclusions; DROP FUNCTION public.author_replay_exclusion_probe(); DROP SEQUENCE public.author_replay_exclusion_probe`)
					if err != nil {
						t.Error("remove replay probe", err)
					}
				}()
				_, repeatErr := worker.ExecuteCapability(context.Background(), cap)
				var exclusionAttempted bool
				if e = reg.execution.admin.QueryRow(context.Background(), `SELECT is_called FROM public.author_replay_exclusion_probe`).Scan(&exclusionAttempted); e != nil || exclusionAttempted {
					t.Fatal("replay attempted exclusion insertion", exclusionAttempted, e)
				}
				if !tc.allowed && !errors.Is(repeatErr, domain.ErrAuthorExecutionConflict) {
					t.Fatalf("replay must report original conflict, got %v", repeatErr)
				}
				if repeatErr == nil || primaryCalls.Load() != 1 || (tc.allowed && backupCalls.Load() != 1) || (!tc.allowed && backupCalls.Load() != 0) {
					t.Fatal("worker replay sent again", repeatErr)
				}
				var initialCount, unknown, extra, normalFollow, completions, terminals, resolutions int
				e = reg.execution.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches d LEFT JOIN dreamecho_operations.author_runtime_observations o USING(tenant_id,principal_id,region,operation_id) WHERE d.tenant_id=$1 AND d.operation_id=$2 AND coalesce(o.outcome,'unknown')='unknown'),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2 AND budget_kind='extra'),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2 AND budget_kind='normal'),(SELECT count(*) FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2),(SELECT count(*) FROM dreamecho_operations.capability_execution_resolutions x JOIN dreamecho_operations.author_runtime_dispatches d USING(tenant_id,principal_id,region,provider_call_id) WHERE d.tenant_id=$1 AND d.operation_id=$2)`, reg.execution.scope.TenantID, locator.OperationID).Scan(&initialCount, &unknown, &extra, &normalFollow, &completions, &terminals, &resolutions)
				expected := 0
				if tc.allowed {
					expected = 1
				}
				if e != nil || initialCount != 1 || unknown != 1 || extra != expected || normalFollow != 0 || completions != expected || terminals != expected || resolutions != 0 {
					t.Fatal("automatic worker originals", initialCount, unknown, extra, normalFollow, completions, terminals, resolutions, e)
				}
			}
			authorCapabilityInitialWithOptions(t, true, authorInitialOptions{bind: bind, senderFactory: factory, beforeExecute: before, backup: true, denyUncertain: !tc.allowed})
		})
	}
}
