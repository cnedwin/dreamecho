//go:build integration

package postgres_test

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type completionFixtureOptions struct {
	RoutingFixture       func(*testing.T, string) *routingServiceFixture
	ChooseUOW            func(*actualAuthorExecution) ports.UnitOfWork
	BeforeVendorResponse func(context.Context)
}

func completionFixture(t *testing.T, price string, unknown bool, chooseUOW ...func(*actualAuthorExecution) ports.UnitOfWork) (*actualAuthorExecution, *core.AuthorRuntimeService, *bridge.AuthorClient, *core.AuthorRuntimePermit, *atomic.Int64) {
	t.Helper()
	options := completionFixtureOptions{}
	if len(chooseUOW) > 0 {
		options.ChooseUOW = chooseUOW[0]
	}
	return completionFixtureWithOptions(t, price, unknown, options)
}
func completionFixtureWithOptions(t *testing.T, price string, unknown bool, options completionFixtureOptions) (*actualAuthorExecution, *core.AuthorRuntimeService, *bridge.AuthorClient, *core.AuthorRuntimePermit, *atomic.Int64) {
	t.Helper()
	var f *routingServiceFixture
	if options.RoutingFixture != nil {
		f = options.RoutingFixture(t, price)
	} else {
		f = newRoutingServiceFixture(t, price)
	}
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
		if options.BeforeVendorResponse != nil {
			options.BeforeVendorResponse(r.Context())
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
	var selected ports.UnitOfWork = adapter.NewUnitOfWork(x.f.manager)
	duration := 5 * time.Second
	if options.ChooseUOW != nil {
		selected = options.ChooseUOW(x)
		duration = 60 * time.Second
	}
	execution := x.worker(t, &completionTraceUOW{inner: selected, t: t}, typed("worker", t.Name()+"completion-runner"), duration)
	service, e := core.NewAuthorRuntimeService(core.AuthorRuntimeServiceConfig{Execution: execution, Routing: routing, Store: store, SigningKey: []byte(strings.Repeat("k", 32))})
	if e != nil {
		t.Fatal(e)
	}
	claim, e := execution.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal("actual discovery/assigned task claim", e)
	}
	authority := domain.RoutingOriginalAuthority{Scope: decoded.Request.Scope, Anchor: decoded.Request.Anchor, Authority: decoded.Request.ExpectedAuthority}
	prepared, e := service.Prepare(context.Background(), claim.Capability, authority, raw)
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

	return x, service, client, prepared.Permit, calls
}
func TestCoreAuthorRuntimeCompletionCommitsGovernedResultAndOriginalMoneyOnce(t *testing.T) {
	for _, price := range []string{"0", "7"} {
		t.Run("retail_"+price, func(t *testing.T) {
			x, runtime, sender, permit, calls := completionFixture(t, price, false)
			store, _ := adapter.NewAuthorRuntimeRoutingStore(loadHTTPValidator(t))
			service, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: runtime, Sender: sender, Store: store})
			if e != nil {
				t.Fatal(e)
			}
			result, e := service.Run(context.Background(), permit)
			if e != nil || result.Knowledge != domain.Committed || result.Terminal == nil || result.Outcome != "committed" {
				t.Fatal("actual external completion", result.Knowledge, result.Outcome, e)
			}
			var terminals, locals, sources, used, ledger, accounts, completions int
			var captured, held, state string
			e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND hard_used=1 AND hard_reserved=0),(SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.accounts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_runtime_completions WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&terminals, &locals, &sources, &used, &ledger, &accounts, &completions, &captured, &held, &state)
			if e != nil || terminals != 1 || locals != 0 || sources != 2 || used != 2 || completions != 1 || captured != price || held != "0" || state != "DONE" || calls.Load() != 1 {
				t.Fatal("single external atomic closure", terminals, locals, sources, used, completions, captured, held, state, calls.Load(), e)
			}
			if price == "0" && (ledger != 0 || accounts != 0) || price == "7" && ledger != 2 {
				t.Fatal("original wallet rules changed", ledger, accounts)
			}
			if _, e = service.Run(context.Background(), permit); e == nil || calls.Load() != 1 {
				t.Fatal("replayed private permit resent HTTP")
			}
			original, e := service.InspectOriginal(context.Background(), x.locator)
			if e != nil || original.Knowledge != domain.Committed || !original.Original.Located || original.Original.TerminalHash != result.Terminal.Metadata.ContentHash {
				t.Fatal("metadata original", original, e)
			}
			current := decodeContentHTTP(t, x.http.call("GET", "/api/dreamecho/v1/authoring-performance-operations/"+x.locator.OperationID, "", ""), 200)
			if current["body"].(map[string]any)["status"] != "committed" {
				t.Fatal("public current not committed")
			}
			var terminal map[string]any
			if json.Unmarshal(result.Terminal.Body, &terminal) != nil {
				t.Fatal("terminal result reference")
			}
			generated := terminal["result"].(map[string]any)
			receipt := x.write["receipt"].(map[string]any)
			query, _ := json.Marshal(map[string]any{"ownerScopeHash": receipt["ownerScopeHash"], "operationId": x.locator.OperationID, "admissionContentHash": receipt["admissionContentHash"], "terminalContentHash": result.Terminal.Metadata.ContentHash, "resultId": generated["resultId"], "resultContentHash": generated["contentHash"]})
			delivered := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-result-body-read-queries", string(query), ""), 200)
			payload := delivered["payload"].(map[string]any)
			if payload["kind"] != "text" || payload["text"] != "Synthetic AUTHOR HTTP candidate." {
				t.Fatal("actual governed external candidate was not delivered")
			}
			var usage, observations int
			if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_runtime_observations WHERE tenant_id=$1 AND supplier_finality='unknown')`, x.f.scope.TenantID).Scan(&usage, &observations); e != nil || usage != 0 || observations != 1 {
				t.Fatal("candidate minted supplier finality", usage, observations, e)
			}
		})
	}
}
func TestCoreAuthorRuntimeCompletionUnknownKeepsOriginalReservation(t *testing.T) {
	x, runtime, sender, permit, calls := completionFixture(t, "7", true)
	store, _ := adapter.NewAuthorRuntimeRoutingStore(loadHTTPValidator(t))
	service, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: runtime, Sender: sender, Store: store})
	if e != nil {
		t.Fatal(e)
	}
	result, e := service.Run(context.Background(), permit)
	if e == nil || result.Terminal != nil || result.Outcome != "unknown" || calls.Load() != 1 {
		t.Fatal("actual network unknown", result, e)
	}
	var terminals, sources, used, local int
	var captured, held string
	e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND hard_reserved=1 AND hard_used=0),(SELECT count(*)FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&terminals, &sources, &used, &local, &captured, &held)
	if e != nil || terminals != 0 || sources != 1 || used != 2 || local != 0 || captured != "0" || held != "7" {
		t.Fatal("unknown lost reservation", terminals, sources, used, local, captured, held, e)
	}
	if _, e = service.Run(context.Background(), permit); e == nil || calls.Load() != 1 {
		t.Fatal("unknown retried")
	}
}

// A consumed HTTP candidate does not authorize storing a detached RESULT. The
// external result, original user terminal and task DONE are one DB commit.
func TestCoreAuthorRuntimeCompletionRawResultRequiresSameTransactionTerminal(t *testing.T) {
	x, _, sender, permit, calls := completionFixture(t, "7", false)
	received, e := sender.Execute(context.Background(), permit)
	if e != nil || received.Candidate.Status != "proposed" || calls.Load() != 1 {
		t.Fatal("actual candidate exchange", e, calls.Load())
	}
	var envelope struct {
		Binding struct {
			RequestHash string `json:"requestHash"`
		}
	}
	if json.Unmarshal(received.Candidate.CanonicalResultJSON, &envelope) != nil || envelope.Binding.RequestHash == "" {
		t.Fatal("candidate binding")
	}
	store, _ := adapter.NewAuthorRuntimeRoutingStore(loadHTTPValidator(t))
	rowWritten := false
	k, e := x.f.within(func(ctx context.Context) error {
		task, e := x.f.store.ReadTask(ctx, x.locator)
		if e != nil {
			return e
		}
		lease := domain.AuthorExecutionLeaseFromTask(task)
		if e = x.f.store.BindClaim(ctx, lease); e != nil {
			return e
		}
		actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: task.Scope.TenantID, PrincipalID: task.Scope.PrincipalID, Region: task.Scope.Region}, Purpose: "worker_input", Worker: &content.GenerationWorkerWitness{OperationID: task.OperationID, ServiceLogin: task.AssignedServiceLogin, WorkerID: task.WorkerID, AssignmentID: task.AssignmentID, WriterID: task.WriterID, ControlVersion: task.ControlVersion, Fence: task.Fence, AuthorityGeneration: task.AuthorityGeneration, AuthorityEvidenceHash: task.WriterEvidenceHash}}
		gov, e := x.config.GenerationSources.LockGovernance(ctx, actor, content.GenerationWriteLock)
		if e != nil {
			return e
		}
		if _, e = x.f.store.LockTask(ctx, x.locator); e != nil {
			return e
		}
		metadata := []byte(performanceCanonical(t, map[string]any{"schemaVersion": "1", "requestHash": envelope.Binding.RequestHash, "status": "proposed", "candidateHash": received.Candidate.CandidateHash, "resultHash": domain.PerformancePolicyRawHash(received.Candidate.CanonicalResultJSON), "transport": json.RawMessage(received.Candidate.CanonicalTransportJSON)}))
		if e = store.RecordAuthorRuntimeObservation(ctx, domain.AuthorRuntimeObservationCommand{Scope: task.Scope, OperationID: task.OperationID, Outcome: "proposed", CanonicalObservationJSON: metadata}); e != nil {
			return e
		}
		if e = store.StageAuthorRuntimeCompletion(ctx, domain.AuthorRuntimeCompletionStage{Lease: lease, RequestHash: envelope.Binding.RequestHash, CandidateHash: received.Candidate.CandidateHash}); e != nil {
			return e
		}
		body := x.write["admission"].(map[string]any)["body"].(map[string]any)
		var input content.GenerationSourceReference
		raw, _ := json.Marshal(body["inputSource"])
		if e = json.Unmarshal(raw, &input); e != nil {
			return e
		}
		actor.Purpose = "result_prepare"
		write, e := x.config.GenerationSources.PrepareSource(actor, typed("gensource", t.Name()+"detached"), task.OperationID, content.GenerationResult, received.Candidate.CanonicalCandidateJSON, []content.GenerationDependencyReference{{Kind: "generation_source", Source: &input}}, gov.Revision)
		if e != nil {
			return e
		}
		_, e = x.config.GenerationSources.Write(ctx, actor, write)
		rowWritten = e == nil
		return e
	})
	if !rowWritten {
		t.Fatal("test did not reach actual external RESULT write", k, e)
	}
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("detached external RESULT committed", k, e)
	}
	var sources, terminals, completions int
	var held string
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_runtime_completions WHERE tenant_id=$1),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&sources, &terminals, &completions, &held); e != nil || sources != 1 || terminals != 0 || completions != 0 || held != "7" {
		t.Fatal("detached write leaked closure", sources, terminals, completions, held, e)
	}
}

func TestCoreAuthorRuntimeCompletionActualCommitReplyLossWithholdsTerminalAndRecoversReadonly(t *testing.T) {
	var targeted *authorRuntimeConsumeUOW
	var dropped <-chan struct{}
	x, runtime, sender, permit, calls := completionFixture(t, "7", false, func(x *actualAuthorExecution) ports.UnitOfWork {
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
		return targeted
	})
	store, _ := adapter.NewAuthorRuntimeRoutingStore(loadHTTPValidator(t))
	service, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: runtime, Sender: sender, Store: store})
	if e != nil {
		t.Fatal(e)
	}
	targeted.armed = true
	result, e := service.Run(context.Background(), permit)
	if e == nil || result.Knowledge != domain.Reconciling || result.Terminal != nil || result.Outcome != "unknown" || targeted.faultCalls != 1 || calls.Load() != 1 {
		t.Fatal("actual COMMIT uncertainty leaked or followed up", result, e, targeted.faultCalls, calls.Load())
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual server COMMIT reply was not dropped")
	}
	var terminal, sources, completed, local, usage int
	var captured, held, state string
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_runtime_completions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&terminal, &sources, &completed, &local, &usage, &captured, &held, &state); e != nil || terminal != 1 || sources != 2 || completed != 1 || local != 0 || usage != 0 || captured != "7" || held != "0" || state != "DONE" {
		t.Fatal("actual one committed external closure", terminal, sources, completed, local, usage, captured, held, state, e)
	}
	targeted.armed = false
	fresh, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: runtime, Sender: sender, Store: store})
	if e != nil {
		t.Fatal(e)
	}
	original, e := fresh.InspectOriginal(context.Background(), x.locator)
	if e != nil || original.Knowledge != domain.Committed || !original.Original.Located || targeted.faultCalls != 1 || calls.Load() != 1 {
		t.Fatal("explicit read-only original recovery", original, e, targeted.faultCalls, calls.Load())
	}
	if _, e = fresh.Run(context.Background(), permit); e == nil || calls.Load() != 1 {
		t.Fatal("recovery resent original operation")
	}
}

// Actual transaction diagnostics contain only finite error identity/SQLSTATE;
// no request/context/provider payload or credentials are logged.
type completionTraceUOW struct {
	inner ports.UnitOfWork
	t     *testing.T
}

func (u *completionTraceUOW) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	k, e := u.inner.Within(ctx, scope, fn)
	if e != nil {
		var pg *pgconn.PgError
		if errors.As(e, &pg) {
			u.t.Log("actual completion SQL phase", pg.Code, pg.ConstraintName, pg.Message)
		} else {
			u.t.Logf("actual completion finite phase %T %v", e, e)
		}
	}
	return k, e
}
