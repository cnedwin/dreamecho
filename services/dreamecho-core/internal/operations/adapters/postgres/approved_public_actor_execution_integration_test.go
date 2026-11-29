//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	memory "dreamecho.local/core/internal/memory/application/facade"
	candidate "dreamecho.local/core/internal/operations/adapters/candidate"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// prepareApprovedRehearsalPlayerText uses the actual retail quote and TxA on
// the already launched private V5 World. The operator and policy are test
// administration; the quote and admission are created by the Core HTTP APIs.
type approvedPlayerTextOptions struct {
	RealTrial                  *realModelTrialConfig
	ContentOnlyV2              bool // Loopback DeepSeek-shaped protocol test only.
	TextReview                 *trialTextReview
	ExtendedReview             bool
	IntentText                 string
	MaxOutputTokens            uint32
	PersonaLearningPolicy      string
	RelationshipLearningPolicy string
	QuotaLimit                 int
	VendorFactory              func(*testing.T) (*httptest.Server, *atomic.Int64)
	Revision                   int
	Label                      string
	Initialize                 bool
}

func prepareApprovedRehearsalPlayerText(t *testing.T, a *authoredChoiceHTTP) *privatePlaytestHTTPTurn {
	return prepareApprovedRehearsalPlayerTextWithOptions(t, a, approvedPlayerTextOptions{MaxOutputTokens: 128, QuotaLimit: 3, Label: "approved_rehearsal", Initialize: true})
}

func prepareApprovedRehearsalPlayerTextWithOptions(t *testing.T, a *authoredChoiceHTTP, options approvedPlayerTextOptions) *privatePlaytestHTTPTurn {
	t.Helper()
	f := a.f.author.fixture
	if options.Initialize {
		initializeApprovedRehearsalPlayerPolicy(t, a, options)
	}
	state := decodeContentHTTP(t, a.f.player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	intent := map[string]any{"type": "say", "text": "Hello in this World."}
	if options.IntentText != "" {
		intent["text"] = options.IntentText
	}
	input := []byte(performanceCanonical(t, map[string]any{"schemaVersion": "1", "intent": intent, "locale": a.request["locale"], "privatePlaytestCompilerPolicy": recentV5Policy}))
	task := map[string]any{"purpose": map[string]any{"kind": "world_turn", "branchId": a.scope.BranchID, "expectedWorldRevision": options.Revision, "locale": a.request["locale"]}, "selection": map[string]any{"capability": "chat_text", "modeKey": "quick_chat", "offerKey": "chat_text_quick_chat_offer"}, "quantity": 1, "inputHash": digest(string(input)), "inputCanonicalBytes": len(input), "parameters": map[string]any{"kind": "text", "maxOutputTokens": options.MaxOutputTokens}}
	quoteBody, _ := json.Marshal(map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": task})
	quote := decodeContentHTTP(t, a.f.player.call("POST", "/api/dreamecho/v1/performance-quotes", string(quoteBody), options.Label+"_quote_01"), 201)["quote"].(map[string]any)
	meta, terms := quote["metadata"].(map[string]any), quote["terms"].(map[string]any)
	clientLabel := options.Label
	if clientLabel == "approved_rehearsal" {
		clientLabel = "approved-rehearsal"
	}
	body := map[string]any{"clientMessageId": f.id("clientmsg", clientLabel), "expectedWorldRevision": options.Revision, "locale": a.request["locale"], "intent": intent, "privatePlaytestCompilerPolicy": recentV5Policy, "priceAcceptance": map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": digest(performanceCanonical(t, terms["task"]))}}
	accepted := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(privatePlaytestJSON(t, body)), options.Label+"_turn_01"), 202)
	ctx := core.WithSubject(context.Background(), a.f.playerSubject, "PLAYER")
	location, err := a.f.coordinator.Locate(ctx, a.f.playerScope, accepted["runId"].(string))
	if err != nil {
		t.Fatal("locate actual accepted original", err)
	}
	return &privatePlaytestHTTPTurn{fixture: a.f, grant: a.grant, launch: a.launch, accepted: accepted, location: location, ctx: ctx}
}

func initializeApprovedRehearsalPlayerPolicy(t *testing.T, a *authoredChoiceHTTP, options approvedPlayerTextOptions) {
	t.Helper()
	f := a.f.author.fixture
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'OPERATOR',1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "approved-rehearsal-operator"), time.Now().Add(time.Hour))
		return err
	})
	policyService := core.NewPerformancePolicyCatalogService(adapter.NewPerformancePolicyCatalogStore(), loadHTTPValidator(t))
	opPool, err := pgxpool.NewWithConfig(context.Background(), a.f.author.loginPool.Config())
	if err != nil {
		t.Fatal("clone authenticated local configuration", err)
	}
	op := realHTTPWithPool(t, f, 17, identityDomain.Operator, func(c *core.PublicCoreConfig) {
		c.PerformancePolicies = policyService
		configureRetailQuoteHTTP(t, c)
	}, a.f.author.login, opPool)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/PerformancePolicyCreateRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var request map[string]any
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("invalid local policy fixture")
	}
	definition := request["definition"].(map[string]any)
	for _, item := range definition["models"].([]any) {
		m := item.(map[string]any)
		if m["key"] == "chat_text_quick_chat_model" {
			m["providerProfileKey"], m["providerModelKey"] = "local_http", "text-model-1"
			m["providerCostCurrency"], m["providerCostUpperBound"] = "USD", "7"
			m["maxOutputTokens"], m["requestTimeoutMs"] = options.MaxOutputTokens, 3000
			if options.ContentOnlyV2 {
				m["providerProfileKey"], m["providerModelKey"] = "local_deepseek_content_v2", "deepseek-flash"
			}
			if options.RealTrial != nil {
				options.RealTrial.validate(t)
				m["providerProfileKey"], m["providerModelKey"] = "deepseek_live_local_content_v2", "deepseek-flash"
				m["providerCostUpperBound"], m["requestTimeoutMs"] = "4", 45000
			}
			if options.PersonaLearningPolicy != "" {
				m["personaLearningPolicy"] = options.PersonaLearningPolicy
			}
			if options.RelationshipLearningPolicy != "" {
				m["relationshipLearningPolicy"] = options.RelationshipLearningPolicy
			}
		}
	}
	for _, item := range definition["offers"].([]any) {
		offer := item.(map[string]any)
		if offer["capability"] == "chat_text" {
			offer["fixedDiamondUnits"] = "7"
			offer["quotaPolicyKeys"] = []any{"player_turn_text_limits"}
			offer["userSelectable"] = true
		}
	}
	for _, item := range definition["subscriptions"].([]any) {
		item.(map[string]any)["quotaPolicyKeys"] = []any{}
	}
	definition["quotaPolicies"] = append(definition["quotaPolicies"].([]any), map[string]any{"key": "player_turn_text_limits", "capability": "chat_text", "scope": "account_capability", "modeKey": nil, "offerKey": nil, "dailyHardLimit": options.QuotaLimit, "monthlyHardLimit": options.QuotaLimit, "dailyFreeLimit": 0, "monthlyFreeLimit": 0})
	raw, _ = json.Marshal(request)
	policy := policyProof(t, op.call("POST", "/api/dreamecho/v1/performance-policies", string(raw), "approved_rehearsal_policy_01"), 201)
	issuer := decodeContentHTTP(t, op.call("GET", "/api/dreamecho/v1/performance-account-issuer-context", "", ""), 200)
	now := time.Now().UTC()
	grant, _ := json.Marshal(map[string]any{"targetPrincipalId": a.scope.PrincipalID, "subscriptionOfferKey": "all_modes_monthly", "validFrom": now.Add(-time.Second).Format(time.RFC3339Nano), "validUntil": now.Add(time.Hour).Format(time.RFC3339Nano), "origin": "operations_grant", "issuerScopeHash": issuer["issuerScopeHash"]})
	decodeContentHTTP(t, contentRevisionCall(op, "POST", "/api/dreamecho/v1/account-entitlement-grants", grant, "approved_rehearsal_entitlement_01", policyMetadata(policy)["etag"].(string)), 201)
}

// runApprovedRehearsalPlayerText provisions only configuration/worker
// authority, then claims and executes the original accepted retail job.
type approvedPlayerTextRun struct {
	worker        *core.WorkerService
	discovery     *pgxpool.Pool
	providerCalls *atomic.Int64
}

func runApprovedRehearsalPlayerText(t *testing.T, turn *privatePlaytestHTTPTurn) approvedPlayerTextRun {
	return runApprovedRehearsalPlayerTextWithOptions(t, turn, approvedPlayerTextOptions{MaxOutputTokens: 128})
}

func runApprovedRehearsalPlayerTextWithOptions(t *testing.T, turn *privatePlaytestHTTPTurn, options approvedPlayerTextOptions) approvedPlayerTextRun {
	t.Helper()
	if options.RealTrial != nil {
		options.RealTrial.validate(t)
	}
	f := *turn.fixture.author.fixture
	f.scope = turn.location.Scope
	f.service = turn.fixture.coordinator
	id := core.Identity(turn.location.Identity)
	f.namespace += ":" + id.TurnID
	var jobID, authorityHash string
	err := f.pool.QueryRow(context.Background(), `SELECT j.job_id,a.proof_hash FROM dreamecho_operations.jobs j JOIN dreamecho_interaction.turn_controls c USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) JOIN dreamecho_operations.authority_continuity a ON(a.tenant_id,a.principal_id,a.region,a.generation)=(c.tenant_id,c.principal_id,c.region,c.authority_generation) WHERE (j.tenant_id,j.principal_id,j.region,j.instance_id,j.branch_id,j.turn_id,j.run_id)=($1,$2,$3,$4,$5,$6,$7)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID, id.TurnID, id.RunID).Scan(&jobID, &authorityHash)
	if err != nil {
		t.Fatal("original job and authority", err)
	}
	discoveryLogin := "dreamecho_w_" + digest(t.Name() + f.pool.Config().ConnConfig.Database + f.scope.PrincipalID + id.TurnID)[7:23]
	f.tx(func(ctx context.Context) error {
		store := adapter.NewStore()
		if err := store.InitializeDevelopmentWorkerService(ctx, discoveryLogin, f.scope.Region, true); err != nil {
			return err
		}
		return store.AssignJob(ctx, f.scope, domain.Identity(id), jobID, discoveryLogin, 1)
	})
	discoveryPool := approvedRehearsalDiscoveryPool(t, &f, discoveryLogin)
	discovery := adapter.NewWorkerDiscovery(discoveryPool)
	workerID, writerID := f.id("worker", "approved-rehearsal"), f.id("writer", "approved-rehearsal")
	authID := f.id("worldtextauth", "approved-rehearsal")
	registry := map[string]any{
		"reference": map[string]any{"deploymentId": f.id("deployment", "approved-rehearsal"), "revision": 1}, "tenantId": f.scope.TenantID, "region": f.scope.Region,
		// The shared physical root uses the existing AUTHOR deployment registry;
		// chat authority comes separately from player_text_runtime_authorizations.
		"endpointBindingHash": digest("approved local fixture endpoint:" + id.TurnID), "authorizationVersion": 1, "isCurrent": true, "active": true, "deploymentKind": "protocol_fixture", "capabilities": []string{"ugc_text"},
		"executionLogin": turn.fixture.author.login, "runtimeServiceKey": "fixture_runtime", "runtimeDeploymentKey": "fixture_runtime_deployment", "runtimeDeploymentRevision": 1, "runtimeAuthenticationKey": "fixture_runtime_auth_reference", "runtimeAuthenticationKeyVersion": 1,
		"workerId": workerID, "writerId": writerID, "authorityIdentityHash": authorityHash,
		"providerProfileKey": "local_http", "providerProfileVersion": 1, "providerModelKey": "text-model-1", "credentialReferenceKey": "fixture_credential_reference", "credentialReferenceGeneration": 1,
		"runtimeProtocolKey": "local_text_fixture_v1", "runtimeProtocolVersion": 1, "maxInFlight": 1, "auditOperationId": f.id("operation", "approved-text-registration"), "auditHash": digest("approved local fixture registration"),
	}
	if options.ContentOnlyV2 {
		registry["providerProfileKey"], registry["providerModelKey"] = "local_deepseek_content_v2", "deepseek-flash"
		registry["runtimeProtocolKey"] = "local_deepseek_content_v2"
	}
	if options.RealTrial != nil {
		registry["endpointBindingHash"] = digest("https://api.deepseek.com/chat/completions")
		registry["deploymentKind"] = "provider"
		registry["providerProfileKey"], registry["providerModelKey"] = "deepseek_live_local_content_v2", "deepseek-flash"
		registry["credentialReferenceKey"] = "deepseek_local_test_v1"
		registry["runtimeProtocolKey"] = "deepseek_flash_content_v2"
	}
	routingRegistryHash(t, registry)
	ref := registry["reference"].(map[string]any)
	_, err = f.pool.Exec(context.Background(), `INSERT INTO dreamecho_operations.performance_provider_deployments(tenant_id,region,deployment_id,revision,configuration_hash,physical_binding_hash,authorization_version,is_current,active,execution_login,deployment_kind,capabilities,max_in_flight,registry_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, registry["tenantId"], registry["region"], ref["deploymentId"], ref["revision"], ref["configurationHash"], registry["physicalBindingHash"], registry["authorizationVersion"], registry["isCurrent"], registry["active"], registry["executionLogin"], registry["deploymentKind"], registry["capabilities"], registry["maxInFlight"], performanceCanonical(t, registry))
	if err != nil {
		t.Fatal("local physical registration", err)
	}
	doc := localTextPrepareDocument{AuthorizationID: authID, PhysicalBindingHash: registry["physicalBindingHash"].(string), ProviderIdentity: "http-text:" + strings.Repeat("d", 64), ProviderProfileKey: "local_http", ProviderModelKey: "text-model-1", ExecutionLogin: turn.fixture.author.login, WorkerID: workerID, WriterID: writerID, AuthorityIdentityHash: authorityHash, MaxOutputTokens: uint64(options.MaxOutputTokens), SupplierCurrency: "USD", SupplierUpperBoundMinor: 7}
	if options.ContentOnlyV2 {
		doc.ProviderIdentity = "http-text:" + strings.Repeat("e", 64)
		doc.ProviderProfileKey, doc.ProviderModelKey = "local_deepseek_content_v2", "deepseek-flash"
	}
	if options.RealTrial != nil {
		doc.ProviderIdentity = options.RealTrial.identity()
		doc.ProviderProfileKey, doc.ProviderModelKey, doc.SupplierUpperBoundMinor = "deepseek_live_local_content_v2", "deepseek-flash", 4
	}
	document := performanceCanonical(t, doc)
	configHash := digest(document)
	_, err = f.pool.Exec(context.Background(), `INSERT INTO dreamecho_operations.player_text_runtime_authorizations(tenant_id,region,authorization_id,revision,configuration_hash,physical_binding_hash,is_current,active,authorization_version,execution_login,worker_id,writer_id,authority_identity_hash,provider_identity,provider_profile_key,provider_model_key,max_output_tokens,supplier_currency,supplier_upper_bound_minor,authorization_json) VALUES($1,$2,$3,1,$4,$5,true,true,1,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, f.scope.TenantID, f.scope.Region, authID, configHash, doc.PhysicalBindingHash, doc.ExecutionLogin, workerID, writerID, authorityHash, doc.ProviderIdentity, doc.ProviderProfileKey, doc.ProviderModelKey, doc.MaxOutputTokens, doc.SupplierCurrency, doc.SupplierUpperBoundMinor, document)
	if err != nil {
		t.Fatal("local text authorization", err)
	}
	var vendor *httptest.Server
	var calls *atomic.Int64
	if options.RealTrial != nil {
		calls = new(atomic.Int64)
	} else if options.VendorFactory != nil {
		vendor, calls = options.VendorFactory(t)
	} else {
		vendor, calls = textHTTPVendor(t, false)
	}
	var runtimeClient *bridge.Client
	if options.RealTrial != nil {
		runtimeClient = realTrialPythonRuntime(t, turn.fixture.validator, options.RealTrial, options.MaxOutputTokens)
	} else if options.ContentOnlyV2 {
		runtimeClient = contentV2TextPythonRuntime(t, turn.fixture.validator, vendor.URL, options.MaxOutputTokens)
	} else if options.MaxOutputTokens == 128 {
		runtimeClient = textPythonRuntime(t, turn.fixture.validator, vendor.URL)
	} else {
		runtimeClient = relationshipTextPythonRuntime(t, turn.fixture.validator, vendor.URL, options.MaxOutputTokens)
	}
	var invoker core.RuntimeInvoker = runtimeClient
	if options.PersonaLearningPolicy != "" {
		negotiated, e := runtimeClient.WithTextObservations()
		if e != nil {
			t.Fatal("private persona result negotiation", e)
		}
		invoker = negotiated
	}
	review := options.TextReview
	if options.RealTrial != nil {
		review = options.RealTrial.Review
	}
	if review != nil {
		review.Bind(f.scope, id)
		invoker = trialReviewedRuntime{inner: invoker, review: review, trial: options.RealTrial, pool: f.pool, scope: f.scope, id: id, t: t}
	}
	runtime := approvedRehearsalObservedRuntime{inner: invoker, t: t}
	validator := turn.fixture.validator
	hmacKey := []byte(strings.Repeat("k", 32))
	lease, deadline := 30*time.Second, 15*time.Second
	if options.ExtendedReview {
		lease, deadline = 90*time.Second, 90*time.Second
	}
	if options.RealTrial != nil {
		hmacKey = []byte(realTrialHMAC)
		lease, deadline = 90*time.Second, 90*time.Second
	}
	execution, err := core.NewPlayerTextExecutionService(core.PlayerTextExecutionConfig{Funding: commerce.NewPlayerTurnExecutionReader(commerceDB.NewPlayerTurnStore()), Store: adapter.NewStore(), Validator: validator, ModelAuthorizations: map[string]string{"chat_text_quick_chat_model": authID}, Runtime: runtime, LocalReserve: time.Second, BuildFactory: func(in core.PlayerTextFactoryInput) (core.RuntimeStepFactory, string, error) {
		factory, e := bridge.NewTextStepFactory(validator, hmacKey, bridge.TextRouteConfig{ConfigurationHash: in.ConfigurationHash, EffectiveMaxOutputTokens: in.EffectiveMaxOutputTokens, Selection: domain.PerformanceRouteDecision{Model: in.Model, Route: in.Route, AttemptNumber: 1, BudgetKind: "normal", EffectiveDeadline: in.DeadlineAt}, Deployment: bridge.TextDeployment{ProviderIdentity: in.ProviderIdentity, ProviderProfileKey: in.ProviderProfileKey, ProviderModelKey: in.ProviderModelKey, MaxOutputTokens: in.EffectiveMaxOutputTokens}})
		if e != nil {
			return nil, "", e
		}
		return factory.Prepare, factory.RouteHash(), nil
	}})
	if err != nil {
		t.Fatal("actual PlayerText service", err)
	}
	worker, err := core.NewWorkerService(core.WorkerServiceConfig{Coordinator: turn.fixture.coordinator, BaseUnitOfWork: observedHTTPUnitOfWork{adapter.NewUnitOfWork(turn.fixture.bootstrap), t}, Identity: identity.NewService(nil, identityDB.NewMembershipReader()), Discovery: discovery, WorkerID: workerID, LeaseDuration: lease, Engine: func(coordinator *core.Service) (*core.TurnEngine, error) {
		return core.NewTurnEngine(core.TurnEngineConfig{Coordinator: coordinator, Runtime: runtime, PlayerText: execution, Candidates: candidate.NewDecoder(validator), PolicyVersion: digest("approved-text-policy"), BudgetVersion: digest("approved-text-budget"), RouteHash: digest("unused-retail-fallback"), MaxContextBytes: 65536, Deadline: deadline, PrepareStep: func(s core.RuntimeStepSnapshot, c core.DispatchCommand) (core.DispatchCommand, core.DispatchAssembler, memory.SourceManifest, error) {
			return c, nil, memory.SourceManifest{}, core.ErrInvalid
		}})
	}})
	if err != nil {
		t.Fatal("actual worker", err)
	}
	locator := core.WorkerLocator{Scope: f.scope, Identity: domain.Identity(id), JobID: jobID}
	claim, err := worker.ClaimUndispatchedJob(context.Background(), locator)
	if err != nil || claim.Capability == nil {
		t.Fatal("original claim", err)
	}
	result, err := worker.ExecuteClaim(context.Background(), claim.Capability)
	if options.RealTrial != nil {
		calls.Store(options.RealTrial.attemptedCalls(t))
	}
	if err != nil || result.Knowledge != core.Committed || result.Snapshot.Receipt == nil || calls.Load() < 1 {
		t.Fatalf("actual local PlayerText completion: calls=%d knowledge=%s outcome=%s execution=%s commit=%s prepared=%t err=%v", calls.Load(), result.Knowledge, result.Snapshot.BusinessOutcome, result.Snapshot.ExecutionStatus, result.Snapshot.CommitStatus, result.Snapshot.Prepared != nil, err)
	}
	if options.RealTrial != nil {
		options.RealTrial.verifyCompletedObservations(t)
	}
	return approvedPlayerTextRun{worker: worker, discovery: discoveryPool, providerCalls: calls}
}

type approvedRehearsalObservedRuntime struct {
	inner core.RuntimeInvoker
	t     *testing.T
}

func (r approvedRehearsalObservedRuntime) Execute(ctx context.Context, permit *core.DispatchPermit) (core.RuntimeExecution, error) {
	result, err := r.inner.Execute(ctx, permit)
	r.t.Logf("local Runtime status=%s dispatchOutcome=%s proposals=%d observations=%d err=%v", result.Status, result.Outcome.Outcome, len(result.Proposals), len(result.TextObservations), err)
	return result, err
}

func approvedRehearsalDiscoveryPool(t *testing.T, f *fixture, login string) *pgxpool.Pool {
	t.Helper()
	identifier := pgx.Identifier{login}.Sanitize()
	password := fixtureLoginPassword(t)
	_, err := f.pool.Exec(context.Background(), "CREATE ROLE "+identifier+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'")
	if err != nil {
		t.Fatal("create local discovery identity", err)
	}
	if _, err = f.pool.Exec(context.Background(), "GRANT dreamecho_job_discovery TO "+identifier); err != nil {
		t.Fatal(err)
	}
	config := f.pool.Config().Copy()
	config.ConnConfig.User, config.ConnConfig.Password = login, password
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := f.pool.Exec(context.Background(), "DROP ROLE "+identifier); err != nil {
			t.Error("drop only the owned discovery identity", err)
		}
	})
	return pool
}
