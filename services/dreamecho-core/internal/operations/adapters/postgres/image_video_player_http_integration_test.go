//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	assetLocal "dreamecho.local/core/internal/asset/adapters/local"
	asset "dreamecho.local/core/internal/asset/application/facade"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	identityDev "dreamecho.local/core/internal/identity/adapters/development"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	runtimebridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// playerVisualCommittedFixture starts from the real private-playtest launch and
// its independently authenticated PLAYER. It must not be replaced by an
// AUTHOR asset or by a development World with no entry gate.
func playerVisualCommittedFixture(t *testing.T) (*privatePlaytestHTTPTurn, map[string]any, map[string]any) {
	t.Helper()
	turn := newPrivatePlaytestHTTPTurn(t)
	return playerVisualCommittedFixtureFromTurn(t, turn)
}

func playerVisualCommittedFixtureFromTurn(t *testing.T, turn *privatePlaytestHTTPTurn) (*privatePlaytestHTTPTurn, map[string]any, map[string]any) {
	t.Helper()
	engine := turn.engine(t, realPythonRuntime(t, turn.fixture.validator))
	result, err := engine.Process(turn.ctx, turn.location.Scope, core.Identity(turn.location.Identity))
	if err != nil || result.Knowledge != core.Committed || result.Snapshot.Receipt == nil {
		t.Fatalf("actual PLAYER turn did not commit: knowledge=%v error=%v", result.Knowledge, err)
	}
	body, err := turn.fixture.coordinator.ReadResult(turn.ctx, turn.location.Scope, core.Identity(turn.location.Identity))
	if err != nil || turn.fixture.validator.Validate("#/$defs/PresentationPlan", []byte(body.Text)) != nil {
		t.Fatalf("committed delivery unavailable or invalid: %v", err)
	}
	var plan map[string]any
	if json.Unmarshal([]byte(body.Text), &plan) != nil || plan["runId"] != turn.location.Identity.RunID {
		t.Fatal("committed delivery does not match PLAYER run")
	}
	cues, ok := plan["orderedCues"].([]any)
	if !ok {
		t.Fatal("committed delivery has no cues")
	}
	var cue map[string]any
	for _, item := range cues {
		c, ok := item.(map[string]any)
		if ok && c["type"] == "dialogue" && c["cueId"] != nil && c["speakerCharacterId"] != nil {
			cue = c
			break
		}
	}
	if cue == nil {
		t.Fatal("committed delivery has no dialogue speaker")
	}
	selector := map[string]any{"kind": "world_committed", "world": map[string]any{
		"sourceRunId": plan["runId"], "planId": plan["planId"],
		"deliveryHash":  performanceHash(performanceCanonical(t, json.RawMessage(body.Text))),
		"dialogueCueId": cue["cueId"], "speakerCharacterId": cue["speakerCharacterId"],
	}}
	return turn, plan, selector
}

func playerVisualBackend(t *testing.T, registry *productionAuthorRegistryFixture, endpointHash string) (*productionAuthorRegistryFixture, *adapter.ImageVideoExecutionStore, domain.PerformanceModelV1, domain.ImageVideoBackend) {
	t.Helper()
	f := registry.execution
	var published struct {
		Definition domain.PerformancePolicyDefinitionV1 `json:"definition"`
	}
	if err := json.Unmarshal(registry.policyBody, &published); err != nil {
		t.Fatal(err)
	}
	var selected domain.PerformanceModelV1
	for _, model := range published.Definition.Models {
		if model.Key == "story_image_standard_model" && string(model.Capability) == "story_image" {
			selected = model
		}
	}
	if selected.Key == "" || !selected.Enabled {
		t.Fatal("published visual model missing")
	}
	var actualAuthority string
	k, err := f.within(func(ctx context.Context) error {
		a, e := adapter.NewStore().Authority(ctx, f.scope, true)
		if e != nil {
			return e
		}
		proof, e := registry.operator.config.Authority.Verify(ctx, f.scope, a)
		if e == nil {
			actualAuthority = proof.EvidenceHash
		}
		return e
	})
	if err != nil || k != platform.Committed || actualAuthority != f.registration.AuthorityIdentityHash {
		t.Fatalf("actual authority: %v %v", k, err)
	}
	deployment := routingRegistry(t, f, "player-visual-image")
	deployment["deploymentKind"] = "provider"
	deployment["capabilities"] = []string{"story_image"}
	deployment["providerProfileKey"], deployment["providerModelKey"] = selected.ProviderProfileKey, selected.ProviderModelKey
	deployment["runtimeProtocolKey"] = "dreamecho_image_video_v2"
	if endpointHash != "" {
		deployment["endpointBindingHash"] = endpointHash
	}
	routingRegistryHash(t, deployment)
	// The older performance deployment table supports only text and TTS.
	// Register this visual identity directly with the shared audited root guard;
	// the visual backend below is its own capability-specific deployment.
	physical := map[string]any{"kind": "dreamecho.operations.routing_physical_binding.v1"}
	for _, key := range routingPhysicalFields {
		physical[key] = deployment[key]
	}
	physicalJSON := performanceCanonical(t, physical)
	if performanceHash(physicalJSON) != deployment["physicalBindingHash"] {
		t.Fatal("visual physical identity hash mismatch")
	}
	_, err = f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.provider_physical_roots(tenant_id,region,physical_binding_hash,physical_json,max_in_flight,capacity_revision,audit_operation_id,audit_hash) VALUES($1,$2,$3,$4,1,1,$5,$6)`, f.scope.TenantID, f.scope.Region, deployment["physicalBindingHash"], physicalJSON, deployment["auditOperationId"], deployment["auditHash"])
	if err != nil {
		t.Fatalf("visual physical root: %v", err)
	}
	ref := deployment["reference"].(map[string]any)
	until := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
	backend := domain.ImageVideoBackend{
		Model:           domain.CapabilityProcurementModel{LogicalModelKey: selected.Key, ProviderIdentity: "http-media:" + strings.TrimPrefix(digest(t.Name()+"visual-provider"), "sha256:"), ProviderProfileKey: selected.ProviderProfileKey, ProviderModelKey: selected.ProviderModelKey, DeploymentID: ref["deploymentId"].(string), DeploymentRevision: 1, ConfigurationHash: ref["configurationHash"].(string), PhysicalBindingHash: deployment["physicalBindingHash"].(string), UpperBoundMinor: 1, SupplierCurrency: "USD", MinorExponent: 2, OutputRightsEvidenceHash: digest(t.Name() + "visual-rights"), ValidUntil: until},
		AuthorizationID: "fixture_visual_authorization", AuthorizationRevision: 1, WorkerID: f.registration.WorkerID, WriterID: f.registration.WriterID, AssignedServiceLogin: f.registration.ExecutionLogin, AuthorityIdentityHash: actualAuthority,
		MaxInputBytes: 262144, MaxWidth: 2048, MaxHeight: 2048, MaxDurationMs: 8000, MaxFrames: 240, ReadOnlyPollMinIntervalMs: 250, MaxCallsPerMinute: 20, EndpointBindingHash: deployment["endpointBindingHash"].(string),
	}
	body, err := json.Marshal(backend)
	if err != nil {
		t.Fatal(err)
	}
	if err = loadHTTPValidator(t).Validate("#/$defs/ImageVideoBackendV2", body); err != nil {
		t.Fatalf("backend contract: %v", err)
	}
	_, err = f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.image_video_execution_backends(tenant_id,region,deployment_id,revision,capability,logical_model_key,provider_profile_key,provider_model_key,provider_identity,physical_binding_hash,configuration_hash,execution_login,worker_id,writer_id,authority_identity_hash,backend_json,max_in_flight,max_calls_per_minute,active,is_current,valid_until,approval_operation_id,approval_hash) VALUES($1,$2,$3,1,'story_image',$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,1,$15,true,true,$16,$17,$18)`, f.scope.TenantID, f.scope.Region, backend.Model.DeploymentID, selected.Key, selected.ProviderProfileKey, selected.ProviderModelKey, backend.Model.ProviderIdentity, backend.Model.PhysicalBindingHash, backend.Model.ConfigurationHash, backend.AssignedServiceLogin, backend.WorkerID, backend.WriterID, backend.AuthorityIdentityHash, string(body), backend.MaxCallsPerMinute, until, deployment["auditOperationId"], deployment["auditHash"])
	if err != nil {
		t.Fatalf("visual backend registration: %v", err)
	}
	store, err := adapter.NewImageVideoExecutionStore(f.registration.WorkerID, loadHTTPValidator(t))
	if err != nil {
		t.Fatal(err)
	}
	return registry, store, selected, backend
}

type playerVisualBeforeQuote func(*privatePlaytestHTTPTurn, *core.ImageVideoExecutionService, *productionAuthorRegistryFixture, *httpFixture, http.Handler, map[string]any, map[string]any, *atomic.Int32, []byte, func() string) bool

func TestImageVideoPlayerGeneratedPNGRealHTTPRuntime(t *testing.T) {
	playerVisualGeneratedPNGScenario(t, nil)
}

func playerVisualGeneratedPNGScenario(t *testing.T, beforeQuote playerVisualBeforeQuote) {
	playerVisualGeneratedPNGScenarioWithin(t, beforeQuote, 90*time.Second)
}

type playerVisualFixtureHooks struct {
	BeforeRuntimeRequest func(http.ResponseWriter, *http.Request) bool
	OnRuntimeEndpoint    func(string)
	BeforeVendorReply    func()
	ConfigureExecution   func(*core.ImageVideoExecutionConfig)
	RuntimeTimeout       time.Duration
}

func playerVisualGeneratedPNGScenarioWithin(t *testing.T, beforeQuote playerVisualBeforeQuote, lifetime time.Duration) {
	playerVisualGeneratedPNGScenarioWithHooks(t, beforeQuote, lifetime, playerVisualFixtureHooks{})
}

func playerVisualGeneratedPNGScenarioWithHooks(t *testing.T, beforeQuote playerVisualBeforeQuote, lifetime time.Duration, hooks playerVisualFixtureHooks) {
	t.Helper()
	turn, plan, selector := playerVisualCommittedFixture(t)
	playerVisualGeneratedPNGScenarioFromCommittedWithHooks(t, turn, plan, selector, beforeQuote, lifetime, hooks)
}

func playerVisualGeneratedPNGScenarioFromCommitted(t *testing.T, turn *privatePlaytestHTTPTurn, plan, selector map[string]any, beforeQuote playerVisualBeforeQuote, lifetime time.Duration) {
	playerVisualGeneratedPNGScenarioFromCommittedWithHooks(t, turn, plan, selector, beforeQuote, lifetime, playerVisualFixtureHooks{})
}

func playerVisualGeneratedPNGScenarioFromCommittedWithHooks(t *testing.T, turn *privatePlaytestHTTPTurn, plan, selector map[string]any, beforeQuote playerVisualBeforeQuote, lifetime time.Duration, hooks playerVisualFixtureHooks) {
	t.Helper()
	pf := turn.fixture
	f := pf.author.fixture
	storySnapshot := func() string {
		t.Helper()
		var raw string
		e := f.pool.QueryRow(context.Background(), `SELECT jsonb_build_array(
          (SELECT to_jsonb(b) FROM dreamecho_world.branches b WHERE(tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5)),
          (SELECT to_jsonb(c) FROM dreamecho_interaction.commit_receipts c WHERE(tenant_id,principal_id,region,run_id)=($1,$2,$3,$6)),
          (SELECT coalesce(jsonb_agg(to_jsonb(e) ORDER BY to_jsonb(e)::text),'[]'::jsonb) FROM dreamecho_world.events e WHERE(tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5)))::text`, pf.playerScope.TenantID, pf.playerScope.PrincipalID, pf.playerScope.Region, turn.location.Scope.InstanceID, turn.location.Scope.BranchID, turn.location.Identity.RunID).Scan(&raw)
		if e != nil {
			t.Fatal("committed story snapshot", e)
		}
		return raw
	}
	originalStory := storySnapshot()
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'OPERATOR',1,$5),($1,$2,$3,$6,'PLAYER',1,$5)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.id("membership", "visual-player-operator"), time.Now().Add(time.Hour), f.id("membership", "visual-other-player"))
		return err
	})
	var opCfg core.PublicCoreConfig
	op := realHTTPUsingRole(t, f, 17, identityDomain.Operator, func(c *core.PublicCoreConfig) {
		configureRetailQuoteHTTP(t, c)
		c.PerformancePolicies = core.NewPerformancePolicyCatalogService(adapter.NewPerformancePolicyCatalogStore(), loadHTTPValidator(t))
		opCfg = *c
	})
	_ = opCfg
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/PerformancePolicyCreateRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pngBody bytes.Buffer
	im := image.NewRGBA(image.Rect(0, 0, 512, 512))
	im.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err = png.Encode(&pngBody, im); err != nil {
		t.Fatal(err)
	}
	var vendorCalls atomic.Int32
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vendorCalls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/generate" {
			http.Error(w, "unexpected", 400)
			return
		}
		if hooks.BeforeVendorReply != nil {
			hooks.BeforeVendorReply()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "complete", "mimeType": "image/png", "bodyBase64": base64.StdEncoding.EncodeToString(pngBody.Bytes())})
	}))
	defer vendor.Close()
	var target atomic.Value
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hooks.BeforeRuntimeRequest != nil && hooks.BeforeRuntimeRequest(w, r) {
			return
		}
		v := target.Load()
		if v == nil {
			http.Error(w, "not ready", 503)
			return
		}
		httputil.NewSingleHostReverseProxy(v.(*url.URL)).ServeHTTP(w, r)
	}))
	defer proxy.Close()
	endpoint := proxy.URL + "/internal/dreamecho/v2/image-video-executions"
	if hooks.OnRuntimeEndpoint != nil {
		hooks.OnRuntimeEndpoint(endpoint)
	}
	endpointHash := performanceHash(performanceCanonical(t, map[string]any{"kind": "dreamecho.image_video.runtime.endpoint.v1", "endpoint": endpoint, "developmentLoopback": true}))
	scope := domain.Scope{TenantID: pf.playerScope.TenantID, PrincipalID: pf.playerScope.PrincipalID, Region: pf.playerScope.Region}
	registry := newProductionAuthorRegistryFixtureFromOperator(t, op, raw, scope, func(def map[string]any) {
		for _, v := range def["offers"].([]any) {
			x := v.(map[string]any)
			if x["key"] == "story_image_standard_offer" {
				x["enabled"], x["userSelectable"], x["fixedDiamondUnits"] = true, true, "7"
				x["quotaPolicyKeys"] = []any{}
			}
		}
		for _, v := range def["models"].([]any) {
			x := v.(map[string]any)
			if x["capability"] == "story_image" {
				x["providerCostUpperBound"], x["providerCostCurrency"], x["requestTimeoutMs"] = "1", "USD", 10000
			}
		}
		for _, v := range def["routes"].([]any) {
			x := v.(map[string]any)
			if x["capability"] == "story_image" {
				x["operationDeadlineMs"], x["retryBackoffMs"] = 30000, 100
			}
		}
	}, func(execution *authorExecutionFixture, _ string, _ string, deployment map[string]any) {
		// Register the existing paired Core login. A fresh unrelated login cannot
		// borrow its initialized private-playtest identity continuity.
		execution.manager = pf.bootstrap
		execution.execution = pf.author.loginPool
		execution.registration.ExecutionLogin = pf.author.login
		deployment["executionLogin"] = pf.author.login
	})
	_, store, _, backend := playerVisualBackend(t, registry, endpointHash)
	var guardOwner string
	var guardDefiner, publicationScopeCheck, publicExecution, runtimeExecution, discoveryExecution bool
	err = registry.execution.admin.QueryRow(context.Background(), `SELECT pg_get_userbyid(p.proowner),p.prosecdef,
        has_function_privilege('dreamecho_publication_gate','dreamecho_operations.object_matches(text,text)','EXECUTE'),
        EXISTS(SELECT 1 FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) a WHERE a.grantee=0 AND a.privilege_type='EXECUTE'),
        has_function_privilege('dreamecho_runtime',p.oid,'EXECUTE'),has_function_privilege('dreamecho_job_discovery',p.oid,'EXECUTE')
        FROM pg_proc p WHERE p.oid='dreamecho_commerce.performance_quote_source_rows(text,text,text,text,text,text,jsonb)'::regprocedure`).Scan(&guardOwner, &guardDefiner, &publicationScopeCheck, &publicExecution, &runtimeExecution, &discoveryExecution)
	if err != nil || guardOwner != "dreamecho_migration_owner" || guardDefiner || !publicationScopeCheck || publicExecution || runtimeExecution || discoveryExecution {
		t.Fatalf("visual guard ownership/ACL owner=%s definer=%v publicationScope=%v public=%v runtime=%v discovery=%v: %v", guardOwner, guardDefiner, publicationScopeCheck, publicExecution, runtimeExecution, discoveryExecution, err)
	}
	runtimeURL := visualImagePythonRuntimeWithCapability(t, vendor.URL, backend, scope.Region, "story_image", lifetime)
	parsed, err := url.Parse(runtimeURL)
	if err != nil {
		t.Fatal(err)
	}
	target.Store(parsed)
	issuer := decodeContentHTTP(t, op.call("GET", "/api/dreamecho/v1/performance-account-issuer-context", "", ""), 200)
	now := time.Now().UTC()
	grant, _ := json.Marshal(map[string]any{"targetPrincipalId": scope.PrincipalID, "subscriptionOfferKey": "all_modes_monthly", "validFrom": now.Add(-time.Second).Format(time.RFC3339Nano), "validUntil": now.Add(time.Hour).Format(time.RFC3339Nano), "origin": "operations_grant", "issuerScopeHash": issuer["issuerScopeHash"]})
	decodeContentHTTP(t, contentRevisionCall(op, "POST", "/api/dreamecho/v1/account-entitlement-grants", grant, "visual_player_mode_01", registry.policyMeta["etag"].(string)), 201)
	playerFixture := *f
	playerFixture.scope = pf.playerScope
	var cfg core.PublicCoreConfig
	player := realHTTPUsingRole(t, &playerFixture, 23, identityDomain.Player, func(c *core.PublicCoreConfig) {
		configureRetailQuoteHTTP(t, c)
		configureAuthorGenerationHTTP(t, c)
		c.PerformanceQuotes = commerce.NewPerformanceQuoteService(commerceDB.NewPerformanceQuoteStore(), observedHTTPValidator{loadHTTPValidator(t), t}, commerce.PerformanceQuoteOptions{})
		c.PerformanceOperations = commerce.NewPerformanceOperationService(commerceDB.NewPerformanceOperationStore(), observedHTTPValidator{loadHTTPValidator(t), t}, commerce.PerformanceOperationOptions{})
		cfg = *c
	})
	state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	objects, err := assetLocal.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer objects.Close()
	stages, err := asset.NewImageVideoAssetStageService(objects, nil, []byte(strings.Repeat("s", 32)))
	if err != nil {
		t.Fatal(err)
	}
	runtimeTimeout := time.Second
	if hooks.RuntimeTimeout != 0 {
		runtimeTimeout = hooks.RuntimeTimeout
	}
	if runtimeTimeout < time.Second || runtimeTimeout > 15*time.Second {
		t.Fatal("bounded fixture runtime timeout required")
	}
	runtime, err := runtimebridge.NewImageVideoRuntimeClient(runtimebridge.ClientConfig{Endpoint: endpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: runtimeTimeout}, loadHTTPValidator(t))
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	v := loadHTTPValidator(t)
	source := &core.ImageVideoExistingSource{Coordinator: pf.coordinator, Sources: cfg.GenerationSources, Projections: content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), v), Validator: v}
	funding := &core.ImageVideoExistingFunding{Customer: cfg.CustomerPerformance, Quotes: cfg.PerformanceQuotes, Operations: cfg.PerformanceOperations, Sources: cfg.GenerationSources, Coordinator: pf.coordinator, Registry: store, Source: source, Validator: v, FixtureBenefits: cfg.PerformanceQuoteFixtureBenefits}
	executionConfig := core.ImageVideoExecutionConfig{Enabled: true, AdmissionUnitOfWork: observedHTTPUnitOfWork{composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(registry.execution.manager), pf.identity, time.Now), t}, WorkerUnitOfWork: observedHTTPUnitOfWork{adapter.NewUnitOfWork(registry.execution.manager), t}, Store: store, Identity: pf.identity, Source: source, Funding: funding, Runtime: runtime, Stages: stages, Validator: v, SigningKey: []byte(strings.Repeat("k", 32)), WorkerID: registry.execution.registration.WorkerID, LeaseDuration: 45 * time.Second, Now: time.Now}
	if hooks.ConfigureExecution != nil {
		hooks.ConfigureExecution(&executionConfig)
	}
	svc, err := core.NewImageVideoExecutionService(executionConfig)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := transport.NewImageVideoExecutionHandler(svc, composition.NewSessionAuthorizer(pf.bootstrap, pf.identity, time.Now), schema)
	if err != nil {
		t.Fatal(err)
	}
	if beforeQuote != nil && beforeQuote(turn, svc, registry, player, handler, plan, selector, &vendorCalls, pngBody.Bytes(), storySnapshot) {
		return
	}
	post := func(role, path, key, token string, body any) *httptest.ResponseRecorder {
		raw, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest(http.MethodPost, "/api/dreamecho/v2/image-video/"+role+"/"+path, bytes.NewReader(raw))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	request := map[string]any{"schemaVersion": "2", "source": selector, "capability": "story_image", "modeKey": "quick_chat", "offerKey": "story_image_standard_offer", "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "parameters": map[string]any{"kind": "image", "width": 512, "height": 512}, "procurement": map[string]any{"allowBackup": false, "allowUncertainPrimaryBackup": false, "maxGenerationCalls": 1, "maxReadOnlyPollCalls": 0}}
	q := post("player", "quotes", "visual_player_quote_01", pf.player.token, request)
	if q.Code != 200 {
		t.Fatalf("PLAYER quote %d: %s", q.Code, q.Body.String())
	}
	var quote struct {
		PlanHash string `json:"planHash"`
		Quote    struct {
			Quote struct {
				Metadata map[string]any `json:"metadata"`
				Terms    map[string]any `json:"terms"`
			} `json:"quote"`
		} `json:"quote"`
	}
	if json.Unmarshal(q.Body.Bytes(), &quote) != nil || quote.PlanHash == "" {
		t.Fatal("quote missing")
	}
	meta, terms := quote.Quote.Quote.Metadata, quote.Quote.Quote.Terms
	if terms["price"].(map[string]any)["chargeUnits"] != "7" {
		t.Fatal("unexpected price")
	}
	acceptance := map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, terms["task"]))}
	create := map[string]any{"schemaVersion": "2", "clientMessageId": typed("clientmsg", t.Name()+"player-image"), "source": selector, "acceptance": acceptance, "planHash": quote.PlanHash}
	first := post("player", "operations", "visual_player_create_01", pf.player.token, create)
	if first.Code != 200 {
		t.Fatalf("PLAYER create %d: %s", first.Code, first.Body.String())
	}
	var original domain.ImageVideoOriginal
	if json.Unmarshal(first.Body.Bytes(), &original) != nil || original.Kind != "located" || original.Receipt == nil {
		t.Fatal("original missing")
	}
	replay := post("player", "operations", "visual_player_create_01", pf.player.token, create)
	if replay.Code != 200 || replay.Body.String() != first.Body.String() {
		t.Fatal("original replay changed")
	}
	if vendorCalls.Load() != 0 {
		t.Fatal("early vendor call")
	}
	var discovered []domain.ImageVideoClaim
	discoveryKnowledge, discoveryError := registry.execution.within(func(ctx context.Context) error {
		var e error
		discovered, e = store.Discover(ctx, 1)
		return e
	})
	if discoveryError != nil || discoveryKnowledge != platform.Committed || len(discovered) != 1 {
		t.Fatalf("PLAYER visual discovery count=%d knowledge=%v: %v", len(discovered), discoveryKnowledge, discoveryError)
	}
	if err = svc.Drain(context.Background(), scope, 1); err != nil {
		t.Fatal(err)
	}
	if vendorCalls.Load() != 1 {
		var diagnostic string
		_ = registry.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_object('state',j.state,'deadline',j.deadline_at,'now',clock_timestamp(),'control',to_jsonb(c),'exclusion',(SELECT to_jsonb(x) FROM dreamecho_operations.image_video_result_exclusions x WHERE(x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)))::text FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id) WHERE(j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, original.Receipt.OperationID).Scan(&diagnostic)
		t.Logf("PLAYER synthetic visual state: %s", diagnostic)
		t.Fatal("unexpected vendor calls", vendorCalls.Load())
	}
	snapshot := func() string {
		t.Helper()
		var raw string
		e := registry.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.accounts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservation_anchors x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_holds x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_quota_buckets x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_quota_allocations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
         (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_dispatches x WHERE (tenant_id,principal_id,region)=($1,$2,$3)))::text`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&raw)
		if e != nil {
			t.Fatal("ledger/dispatch snapshot", e)
		}
		return raw
	}
	beforeRead := snapshot()
	result := post("player", "results", "", pf.player.token, map[string]any{"schemaVersion": "2", "operationId": original.Receipt.OperationID})
	if result.Code != 200 {
		t.Fatalf("PLAYER result %d: %s", result.Code, result.Body.String())
	}
	var view map[string]any
	if json.Unmarshal(result.Body.Bytes(), &view) != nil {
		t.Fatal("result decode")
	}
	payload := view["payload"].(map[string]any)
	imageRef := payload["asset"].(map[string]any)
	id := imageRef["assetId"].(string)
	if imageRef["contentHash"] != digest(string(pngBody.Bytes())) {
		t.Fatal("PNG content hash mismatch")
	}
	var held, captured string
	var terminals, dispatches int
	err = registry.execution.admin.QueryRow(context.Background(), `SELECT m.held_units::text,m.captured_units::text,(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(m.tenant_id,m.principal_id,m.region,m.operation_id)),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(m.tenant_id,m.principal_id,m.region,m.operation_id)) FROM dreamecho_commerce.account_money_reservations m WHERE (m.tenant_id,m.principal_id,m.region,m.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, original.Receipt.OperationID).Scan(&held, &captured, &terminals, &dispatches)
	if err != nil || held != "0" || captured != "7" || terminals != 1 || dispatches != 1 {
		t.Fatalf("PLAYER financial terminal: held=%s captured=%s terminal=%d dispatch=%d: %v", held, captured, terminals, dispatches, err)
	}
	lease := post("player", "read-leases", "", pf.player.token, map[string]any{"schemaVersion": "2", "assetId": id})
	if lease.Code != 200 {
		t.Fatalf("lease %d: %s", lease.Code, lease.Body.String())
	}
	r := httptest.NewRequest(http.MethodGet, "/api/dreamecho/v2/image-video/player/assets/"+id+"/content", nil)
	r.Header.Set("Authorization", "Bearer "+pf.player.token)
	r.Header.Set("X-DreamEcho-Visual-Lease", base64.RawURLEncoding.EncodeToString(lease.Body.Bytes()))
	r.Header.Set("Range", fmt.Sprintf("bytes=0-%d", pngBody.Len()-1))
	got := httptest.NewRecorder()
	handler.ServeHTTP(got, r)
	if got.Code != http.StatusPartialContent || !bytes.Equal(got.Body.Bytes(), pngBody.Bytes()) {
		t.Fatal("PLAYER PNG range mismatch", got.Code)
	}
	if snapshot() != beforeRead {
		t.Fatal("read changed financial or dispatch state")
	}
	wrong := post("author", "results", "", pf.player.token, map[string]any{"schemaVersion": "2", "operationId": original.Receipt.OperationID})
	if wrong.Code != http.StatusUnauthorized && wrong.Code != http.StatusForbidden {
		t.Fatalf("PLAYER token via AUTHOR route must be denied: %d", wrong.Code)
	}
	issuerForOther, err := identityDev.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := issuerForOther.Issue(identityDomain.Session{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region, SessionEpoch: 17, AuthorizationVersion: 1, Roles: []identityDomain.Role{identityDomain.Player}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"results", "read-leases"} {
		body := map[string]any{"schemaVersion": "2", "operationId": original.Receipt.OperationID}
		if route == "read-leases" {
			body = map[string]any{"schemaVersion": "2", "assetId": id}
		}
		denied := post("player", route, "", otherToken, body)
		if denied.Code != 403 && denied.Code != 404 {
			t.Fatalf("cross-owner %s not denied: %d", route, denied.Code)
		}
		if bytes.Contains(denied.Body.Bytes(), []byte(id)) || bytes.Contains(denied.Body.Bytes(), []byte("sourceManifest")) {
			t.Fatal("cross-owner read leaked metadata")
		}
	}
	otherRead := r.Clone(context.Background())
	otherRead.Header.Set("Authorization", "Bearer "+otherToken)
	otherBytes := httptest.NewRecorder()
	handler.ServeHTTP(otherBytes, otherRead)
	if otherBytes.Code != 403 && otherBytes.Code != 404 {
		t.Fatalf("cross-owner lease not denied: %d", otherBytes.Code)
	}
	after, err := pf.coordinator.ReadResult(turn.ctx, turn.location.Scope, core.Identity(turn.location.Identity))
	if err != nil || performanceCanonical(t, json.RawMessage(after.Text)) != performanceCanonical(t, plan) {
		t.Fatal("original text delivery changed", err)
	}
	if storySnapshot() != originalStory {
		t.Fatal("optional visual changed original branch, commit receipt or story events")
	}
	// The original terminal must remain readable only under its exact recorded
	// worker and admitted World. Current grants are deliberately not re-purchased.
	var terminalActor json.RawMessage
	err = registry.execution.admin.QueryRow(context.Background(), `SELECT private_json::jsonb->'actor' FROM dreamecho_commerce.performance_terminal_receipts WHERE(tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, original.Receipt.OperationID).Scan(&terminalActor)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"none", "branch", "instance", "account_only", "writerId", "fence"} {
		workerScope := discovered[0].Scope
		var actor map[string]any
		if json.Unmarshal(terminalActor, &actor) != nil {
			t.Fatal("terminal actor decode")
		}
		switch mutation {
		case "branch":
			workerScope.BranchID = f.id("branch", "wrong-visual-terminal")
		case "instance":
			workerScope.InstanceID = f.id("instance", "wrong-visual-terminal")
		case "account_only":
			workerScope.InstanceID, workerScope.BranchID = "", ""
		case "writerId":
			actor[mutation] = f.id("writer", "wrong-visual-terminal")
		case "fence":
			actor[mutation] = float64(999)
		}
		proof, _ := json.Marshal(actor)
		knowledge, denied := registry.execution.manager.Within(context.Background(), platform.Scope{TenantID: workerScope.TenantID, PrincipalID: workerScope.PrincipalID, Region: workerScope.Region, InstanceID: workerScope.InstanceID, BranchID: workerScope.BranchID}, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `SELECT dreamecho_commerce.require_performance_terminal_read($1,$2,$3,$4::jsonb)`, scope.TenantID, scope.PrincipalID, scope.Region, string(proof))
			return e
		})
		var pgError *pgconn.PgError
		if mutation == "none" {
			if denied != nil || knowledge != platform.Committed {
				t.Fatalf("original terminal unreadable: %v %v", knowledge, denied)
			}
		} else if knowledge != platform.KnownNotCommitted || !errors.As(denied, &pgError) || pgError.Code != "42501" {
			t.Fatalf("terminal %s did not fail closed: %v %v", mutation, knowledge, denied)
		}
	}
	turn.revoke(t)
	for _, route := range []string{"results", "read-leases"} {
		body := map[string]any{"schemaVersion": "2", "operationId": original.Receipt.OperationID}
		if route == "read-leases" {
			body = map[string]any{"schemaVersion": "2", "assetId": id}
		}
		denied := post("player", route, "", pf.player.token, body)
		if denied.Code != 403 && denied.Code != 404 && denied.Code != 409 && denied.Code != 410 {
			t.Fatalf("revoked %s must fail closed: %d", route, denied.Code)
		}
		if bytes.Contains(denied.Body.Bytes(), []byte(id)) || bytes.Contains(denied.Body.Bytes(), []byte("sourceManifest")) {
			t.Fatal("revoked read leaked visual metadata")
		}
	}
	oldLeaseRead := httptest.NewRecorder()
	handler.ServeHTTP(oldLeaseRead, r.Clone(context.Background()))
	if oldLeaseRead.Code != 403 && oldLeaseRead.Code != 404 && oldLeaseRead.Code != 409 && oldLeaseRead.Code != 410 {
		t.Fatalf("revoked original lease still readable: %d", oldLeaseRead.Code)
	}
	if bytes.Contains(oldLeaseRead.Body.Bytes(), pngBody.Bytes()) {
		t.Fatal("revoked original lease leaked PNG")
	}
	if snapshot() != beforeRead || storySnapshot() != originalStory || vendorCalls.Load() != 1 {
		t.Fatal("negative reads changed story, financial state or dispatches")
	}
}
