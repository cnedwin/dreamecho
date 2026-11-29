//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
)

var errInitialStopped = errors.New("synthetic sender stopped before network")

type stoppedInitialSender struct{ calls int }

func (s *stoppedInitialSender) SendAuthorRuntime(context.Context, *core.AuthorRuntimePermit) ([]byte, error) {
	s.calls++
	return nil, errInitialStopped
}

func TestAuthorCapabilityInitialRealAdmissionAndOneShotPreparation(t *testing.T) {
	authorCapabilityInitialReal(t, false)
}
func TestAuthorCapabilityInitialRealCompletion(t *testing.T) { authorCapabilityInitialReal(t, true) }
func authorCapabilityInitialReal(t *testing.T, complete bool) {
	authorCapabilityInitialWithHTTP(t, complete, nil, nil)
}

type authorInitialOptions struct {
	leaseDuration          time.Duration
	capabilityCancellation bool
	captureAuthor          func(*httpFixture, map[string]any)
	playerPrice            string
	executionUOW           func(*authorExecutionFixture, ports.UnitOfWork) ports.UnitOfWork
	bind                   func(*authorExecutionFixture, string, string, map[string]any)
	senderFactory          func(*productionAuthorRegistryFixture) (core.AuthorRuntimeSender, func() int)
	after                  func(*productionAuthorRegistryFixture)
	afterInitial           func(*productionAuthorRegistryFixture, *core.AuthorExecutionService, core.AuthorCapabilityInitialResult, error, domain.AuthorExecutionLocator)
	beforeExecute          func(*productionAuthorRegistryFixture, *core.AuthorExecutionService, *core.AuthorCapabilityInitialService, *core.AuthorExecutionCapability, domain.AuthorExecutionLocator)
	denyUncertain          bool
	backup                 bool
}

func authorCapabilityInitialWithHTTP(t *testing.T, complete bool, bind func(*authorExecutionFixture, string, string, map[string]any), senderFactory func(*productionAuthorRegistryFixture) (core.AuthorRuntimeSender, func() int)) {
	authorCapabilityInitialWithHTTPAndAfter(t, complete, bind, senderFactory, nil)
}
func authorCapabilityInitialWithHTTPAndAfter(t *testing.T, complete bool, bind func(*authorExecutionFixture, string, string, map[string]any), senderFactory func(*productionAuthorRegistryFixture) (core.AuthorRuntimeSender, func() int), after func(*productionAuthorRegistryFixture)) {
	authorCapabilityInitialWithOptions(t, complete, authorInitialOptions{bind: bind, senderFactory: senderFactory, after: after})
}
func authorCapabilityInitialWithOptions(t *testing.T, complete bool, options authorInitialOptions) {
	bind, senderFactory := options.bind, options.senderFactory
	leaseDuration := options.leaseDuration
	if leaseDuration == 0 {
		leaseDuration = 45 * time.Second
	}
	price := options.playerPrice
	if price == "" {
		price = "0"
	}
	registry := newProductionAuthorRegistryFixtureWithBinding(t, func(definition map[string]any) {
		for _, entry := range definition["offers"].([]any) {
			offer := entry.(map[string]any)
			if offer["key"] == "ugc_text_standard_offer" {
				offer["fixedDiamondUnits"] = price
			}
		}
		// The procurement window is intentionally shorter than the valid claim.
		for _, entry := range definition["models"].([]any) {
			m := entry.(map[string]any)
			if m["capability"] == "ugc_text" {
				m["requestTimeoutMs"] = 1000
				if options.backup {
					m["requestTimeoutMs"] = 10000
				}
			}
		}
		if options.backup {
			var primary map[string]any
			for _, entry := range definition["models"].([]any) {
				m := entry.(map[string]any)
				if m["capability"] == "ugc_text" {
					primary = m
					break
				}
			}
			if primary == nil {
				t.Fatal("missing primary model")
			}
			backup := routingCopy(t, primary)
			backup["key"] = "owned_http_backup"
			definition["models"] = append(definition["models"].([]any), backup)
		}
		for _, entry := range definition["routes"].([]any) {
			r := entry.(map[string]any)
			if r["capability"] == "ugc_text" {
				r["operationDeadlineMs"] = 10000
				if options.backup {
					r["operationDeadlineMs"] = 30000
					r["retryBackoffMs"] = 100
					r["backupModelKeys"] = []any{"owned_http_backup"}
				}
			}
		}
	}, bind)
	op, f := registry.operator, registry.execution
	if price != "0" {
		op.tx(func(ctx context.Context) error {
			_, e := commerceDB.New().SeedDevelopmentCredits(ctx, commerce.Scope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}, "CREDIT", "explicit-owned-author-v2-paid-fixture", 100)
			return e
		})
	}
	// Match the real routing fixtures: install initial closed controls for each
	// audited, active capability backend before accepting any operation.
	var backends, controls int
	err := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.author_capability_backends WHERE tenant_id=$1 AND region=$2 AND capability='ugc_text' AND active AND is_current), (SELECT count(*) FROM dreamecho_operations.performance_circuit_controls WHERE tenant_id=$1 AND region=$2 AND capability='ugc_text')`, f.scope.TenantID, f.scope.Region).Scan(&backends, &controls)
	if err != nil || backends == 0 || controls != 0 {
		t.Fatal("initial backend/control fixture", backends, controls, err)
	}
	result, err := f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.performance_circuit_controls(tenant_id,region,capability,deployment_id,revision,circuit_generation,state) SELECT tenant_id,region,capability,deployment_id,1,1,'closed' FROM dreamecho_operations.author_capability_backends WHERE tenant_id=$1 AND region=$2 AND capability='ugc_text' AND active AND is_current ON CONFLICT DO NOTHING`, f.scope.TenantID, f.scope.Region)
	if err != nil || result.RowsAffected() != int64(backends) {
		t.Fatal("initialize closed routing controls", err)
	}
	op.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, op.scope.TenantID, op.scope.PrincipalID, op.scope.Region, op.id("membership", "v2-initial-author"), time.Now().Add(time.Hour))
		return e
	})
	var service *core.AuthorCapabilityQuoteService
	var identityService *identity.Service
	var execution *core.AuthorExecutionService
	var cfg core.PublicCoreConfig
	author := realHTTPUsingRole(t, op.fixture, 19, identityDomain.Author, func(c *core.PublicCoreConfig) {
		identityService = c.Identity
		configureRetailQuoteHTTP(t, c)
		configureAuthorGenerationHTTP(t, c)
		validator := loadHTTPValidator(t)
		c.Content = content.NewService(contentDB.NewStore(), definition.NewDecoder(validator))
		projection := content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), validator)
		base := adapter.NewUnitOfWork(f.manager)
		var executionBase ports.UnitOfWork = base
		if options.executionUOW != nil {
			executionBase = options.executionUOW(f, base)
		}
		var e error
		execution, e = core.NewAuthorCapabilityExecutionService(core.AuthorExecutionServiceConfig{Coordinator: c.Coordinator, BaseUnitOfWork: &initialTracingUOW{base: executionBase, t: t}, Store: f.store, Discovery: adapter.NewAuthorExecutionDiscovery(f.discovery), Commerce: c.PerformanceOperations, Content: c.GenerationSources, EditorProjection: projection, Validator: validator, ServiceKey: f.registration.ServiceKey, Region: f.scope.Region, RunnerID: typed("worker", t.Name()+"v2initial"), LeaseDuration: leaseDuration}, registry.store)
		if e != nil {
			t.Fatal("execution setup", e)
		}
		follow, e := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: registry.store, Validator: validator, Sender: noQuoteVendor{}, SigningKey: []byte(strings.Repeat("k", 32))})
		if e != nil {
			t.Fatal(e)
		}
		service = &core.AuthorCapabilityQuoteService{Enabled: true, UnitOfWork: composition.NewGuardedUnitOfWork(base, c.Identity, time.Now), Identity: c.Identity, Customer: c.CustomerPerformance, Quotes: c.PerformanceQuotes, Coordinator: c.Coordinator, Registry: registry.store, Execution: follow}
		coordinator, e := core.NewAuthorGenerationCoordinator(core.AuthorGenerationCoordinatorConfig{Base: *c, Execution: execution, EditorProjection: projection, ExecutionBudget: 60 * time.Second})
		if e != nil {
			t.Fatal(e)
		}
		c.AuthorGenerationAdmitter = coordinator
		c.AuthorGenerationCanceller = coordinator
		if options.capabilityCancellation {
			closureStore, e := adapter.NewAuthorRuntimeBusinessClosureStore(validator)
			if e != nil {
				t.Fatal(e)
			}
			guarded := composition.NewGuardedUnitOfWork(base, c.Identity, time.Now)
			closure, e := core.NewAuthorRuntimeBusinessClosureService(core.AuthorRuntimeBusinessClosureServiceConfig{UnitOfWork: base, UserUnitOfWork: guarded, AuthorityStore: adapter.NewStore(), AuthorityVerifier: op.fixture.config.Authority, Tasks: f.store, Clock: f.store, Commerce: c.PerformanceOperations, Identity: c.Identity, Store: closureStore, Validator: validator})
			if e != nil {
				t.Fatal(e)
			}
			c.AuthorGenerationCanceller = &core.AuthorCapabilityCoordinator{AuthorGenerationCoordinator: coordinator, Closure: closure, Store: registry.store}
		}
		c.AuthorGenerationReadinessInspector = coordinator
		c.AuthorGenerationWriteUnitOfWork = composition.NewGuardedUnitOfWork(base, c.Identity, time.Now)
		cfg = *c
	})
	character, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CreateCharacterAssetRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	meta := characterMeta(characterHTTPReceipt(t, author.call("POST", "/api/dreamecho/v1/character-assets", string(character), "v2_initial_character_01"), 201))
	input := map[string]any{"kind": "author_instruction", "instruction": "Synthetic fixture: refine the public introduction.", "referenceSources": []any{}}
	inputCanonical := performanceCanonical(t, input)
	var request map[string]any
	if json.Unmarshal(retailScratchRequest(t, author), &request) != nil {
		t.Fatal("quote request")
	}
	task := request["task"].(map[string]any)
	task["purpose"].(map[string]any)["editor"] = map[string]any{"kind": "character_asset", "characterAssetId": meta["characterAssetId"], "revision": meta["revision"], "contentHash": meta["contentHash"], "editorDraftKey": "v2_initial_editor_01", "editGeneration": 0}
	task["inputHash"] = performanceHash(inputCanonical)
	task["inputCanonicalBytes"] = len(inputCanonical)
	schema, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	budget, e := transport.NewAdmissionBudget(transport.AdmissionBudgetConfig{})
	if e != nil {
		t.Fatal(e)
	}
	handler, e := transport.NewAuthorCapabilityQuoteHandler(service, composition.NewSessionAuthorizer(f.manager, identityService, time.Now), schema, budget)
	if e != nil {
		t.Fatal(e)
	}
	consent := map[string]any{"allowBackup": false, "allowUncertainPrimaryBackup": false, "maxGenerationCalls": 1, "maxReadOnlyPollCalls": 0}
	if options.backup {
		consent["allowBackup"], consent["allowUncertainPrimaryBackup"], consent["maxGenerationCalls"] = true, !options.denyUncertain, 2
	}
	body, _ := json.Marshal(map[string]any{"schemaVersion": "2", "request": request, "procurement": consent})
	r := httptest.NewRequest(http.MethodPost, transport.AuthorCapabilityQuotePath, strings.NewReader(string(body)))
	r.Header.Set("Authorization", "Bearer "+author.token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "v2_initial_quote_01")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("V2 quote HTTP %d: %s", w.Code, w.Body.String())
	}
	var quoteResult core.AuthorCapabilityQuoteResult
	if e = json.Unmarshal(w.Body.Bytes(), &quoteResult); e != nil {
		t.Fatal(e)
	}
	rawQuote, _ := json.Marshal(quoteResult.Quote)
	var quoteWrite map[string]any
	if json.Unmarshal(rawQuote, &quoteWrite) != nil {
		t.Fatal("quote decoding")
	}
	quote := quoteWrite["quote"].(map[string]any)
	terms := quote["terms"].(map[string]any)
	metadata := quote["metadata"].(map[string]any)
	accept, _ := json.Marshal(map[string]any{"ownerScopeHash": request["ownerScopeHash"], "acceptance": map[string]any{"kind": "performance_quote", "quoteId": metadata["quoteId"], "quoteTag": metadata["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, terms["task"]))}, "input": input})
	write := decodeContentHTTP(t, author.call("POST", "/api/dreamecho/v1/authoring-performance-operations", string(accept), "v2_initial_accept_01"), 202)
	if options.captureAuthor != nil {
		options.captureAuthor(author, write)
	}
	opID := write["admission"].(map[string]any)["body"].(map[string]any)["operationId"].(string)
	procurement, err := json.Marshal(terms["procurement"])
	if err != nil || string(procurement) == "null" {
		t.Fatal("quote procurement missing", err)
	}
	var frozenProcurementMatches bool
	err = f.admin.QueryRow(context.Background(), `SELECT COALESCE(private_json::jsonb->'approved'->'source'->'procurement' = $5::jsonb,false) FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, opID, string(procurement)).Scan(&frozenProcurementMatches)
	if err != nil || !frozenProcurementMatches {
		t.Fatal("admitted procurement differs from frozen quote", err)
	}
	var locator domain.AuthorExecutionLocator
	k, e := f.within(func(ctx context.Context) error {
		var err error
		locator, err = f.store.LocateTask(ctx, f.scope, opID)
		return err
	})
	if k != platform.Committed || e != nil {
		t.Fatal("locate admission", k, e)
	}
	claim, e := execution.Claim(context.Background(), locator)
	if e != nil || claim.Knowledge != domain.Committed || claim.Capability == nil {
		t.Fatal("initial claim", claim.Disposition, claim.Knowledge, e)
	}
	if complete && !quoteResult.ProcurementPlan.DeadlineAt.Before(claim.Task.LeaseUntil) {
		t.Fatal("fixture must exercise frozen procurement expiry before the claim lease")
	}
	validator := loadHTTPValidator(t)
	runtimeStore, e := adapter.NewAuthorRuntimeRoutingStore(validator)
	if e != nil {
		t.Fatal(e)
	}
	routing, e := core.NewAuthorRuntimeRoutingService(core.PerformanceRoutingServiceConfig{BaseUnitOfWork: &initialTracingUOW{base: adapter.NewUnitOfWork(f.manager), t: t}, Store: runtimeStore, AuthorityStore: adapter.NewStore(), AuthorityVerifier: op.fixture.config.Authority, Commerce: cfg.PerformanceOperations, AuthorTasks: f.store, Validator: validator})
	if e != nil {
		t.Fatal(e)
	}
	runtime, e := core.NewAuthorRuntimeService(core.AuthorRuntimeServiceConfig{Execution: execution, Routing: routing, Store: runtimeStore, SigningKey: []byte(strings.Repeat("k", 32))})
	if e != nil {
		t.Fatal(e)
	}
	stopped := &stoppedInitialSender{}
	successful := &syntheticInitialCompletionSender{t: t, plan: quoteResult.ProcurementPlan}
	var sender core.AuthorRuntimeSender = stopped
	calls := func() int { return successful.calls }
	if complete {
		sender = successful
		if senderFactory != nil {
			sender, calls = senderFactory(registry)
		}
	}
	completion, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: runtime, Sender: sender, Store: runtimeStore})
	if e != nil {
		t.Fatal(e)
	}
	initial := core.AuthorCapabilityInitialService{Execution: execution, Store: registry.store, Runtime: runtime, Completion: completion}
	if options.beforeExecute != nil {
		options.beforeExecute(registry, execution, &initial, claim.Capability, locator)
		return
	}
	first, e := initial.Initial(context.Background(), claim.Capability)
	if options.afterInitial != nil {
		options.afterInitial(registry, execution, first, e, locator)
		return
	}
	if complete {
		if e != nil || !first.Consumed || first.Result.Knowledge != domain.Committed || first.Result.Outcome != "committed" || first.Result.Terminal == nil || calls() != 1 {
			t.Fatalf("synthetic initial completion: consumed=%v calls=%d knowledge=%v outcome=%s err=%v", first.Consumed, calls(), first.Result.Knowledge, first.Result.Outcome, e)
		}
		var terminals, sources, completions, events int
		var held, captured, state string
		err := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.author_runtime_completions WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1)`, f.scope.TenantID).Scan(&terminals, &sources, &completions, &events, &held, &captured, &state)
		if err != nil || terminals != 1 || sources != 2 || completions != 1 || events != 0 || held != "0" || captured != price || state != "DONE" {
			t.Fatal("synthetic completion durable closure", terminals, sources, completions, events, held, captured, state, err)
		}
		if senderFactory != nil {
			original, inspectErr := completion.InspectOriginal(context.Background(), locator)
			if inspectErr != nil || original.Knowledge != domain.Committed || !original.Original.Located || original.Original.TerminalHash != first.Result.Terminal.Metadata.ContentHash {
				t.Fatal("HTTP completion original", inspectErr)
			}
			var terminal map[string]any
			if json.Unmarshal(first.Result.Terminal.Body, &terminal) != nil {
				t.Fatal("HTTP terminal body")
			}
			generated := terminal["result"].(map[string]any)
			receipt := write["receipt"].(map[string]any)
			query, _ := json.Marshal(map[string]any{"ownerScopeHash": receipt["ownerScopeHash"], "operationId": opID, "admissionContentHash": receipt["admissionContentHash"], "terminalContentHash": first.Result.Terminal.Metadata.ContentHash, "resultId": generated["resultId"], "resultContentHash": generated["contentHash"]})
			delivered := decodeContentHTTP(t, author.call("POST", "/api/dreamecho/v1/authoring-performance-result-body-read-queries", string(query), ""), 200)
			payload := delivered["payload"].(map[string]any)
			if payload["kind"] != "text" || payload["text"] != "Synthetic AUTHOR HTTP candidate." {
				t.Fatal("HTTP original result body")
			}
		}
		_, err = initial.Initial(context.Background(), claim.Capability)
		if err == nil || calls() != 1 {
			t.Fatal("completion replay sent again", calls(), err)
		}
		if options.after != nil {
			options.after(registry)
		}
		return
	}
	if !errors.Is(e, errInitialStopped) || !first.Consumed || stopped.calls != 1 {
		t.Fatalf("initial prepare: consumed=%v calls=%d knowledge=%v err=%v", first.Consumed, stopped.calls, first.Result.Knowledge, e)
	}
	var dispatch int
	if e = f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1`, f.scope.TenantID).Scan(&dispatch); e != nil || dispatch != 1 {
		t.Fatal("initial durable dispatch", dispatch, e)
	}
	_, e = initial.Initial(context.Background(), claim.Capability)
	if e == nil || stopped.calls != 1 {
		t.Fatal("repeat recreated send", stopped.calls, e)
	}
	var after int
	if e = f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1`, f.scope.TenantID).Scan(&after); e != nil || after != dispatch {
		t.Fatal("repeat dispatch", after, e)
	}
}
