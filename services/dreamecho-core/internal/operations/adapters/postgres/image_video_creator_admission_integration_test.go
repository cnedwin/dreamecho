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
	"sync/atomic"
	"testing"
	"time"

	assetLocal "dreamecho.local/core/internal/asset/adapters/local"
	asset "dreamecho.local/core/internal/asset/application/facade"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	definitionDecoder "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	"dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

type visualAdmissionLoginTrace struct {
	inner           ports.UnitOfWork
	t               *testing.T
	registeredLogin string
	rollback        *bool
	observed        *bool
}

var errVisualLateRollback = errors.New("owned visual late rollback fixture")

func (u visualAdmissionLoginTrace) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	return u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, err := platform.Session(txctx)
		if err != nil {
			return err
		}
		var matches bool
		if err = tx.QueryRow(txctx, `SELECT session_user::text=$1`, u.registeredLogin).Scan(&matches); err != nil {
			return err
		}
		u.t.Logf("visual admission sessionMatchesRegisteredBackend=%v", matches)
		if !matches {
			return errors.New("visual admission must use the registered execution login")
		}
		if err := fn(txctx); err != nil {
			u.t.Logf("visual transaction callback %T: %v", err, err)
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				u.t.Logf("visual SQL state=%s message=%s", pgErr.Code, pgErr.Message)
				for _, frame := range strings.Split(pgErr.Where, "\n") {
					if strings.HasPrefix(frame, "PL/pgSQL function ") {
						u.t.Log(frame)
					}
				}
			}
			return err
		}
		if u.rollback != nil && *u.rollback {
			var complete bool
			err := tx.QueryRow(txctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_admissions a USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_content.generation_sources s USING(tenant_id,principal_id,region,operation_id) WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.idempotency_key=$4 AND s.source_kind='INPUT' AND m.held_units=7 AND m.captured_units=0)`, scope.TenantID, scope.PrincipalID, scope.Region, "visual_creator_rollback_01").Scan(&complete)
			if err != nil {
				return err
			}
			if !complete {
				return errors.New("late rollback fixture did not observe real admission closure")
			}
			*u.observed = true
			return errVisualLateRollback
		}
		return nil
	})
}

// Trace only the actual store calls; all reads and writes still use PostgreSQL.
type visualAdmissionTraceStore struct {
	*adapter.ImageVideoExecutionStore
	t               *testing.T
	acceptedQuoteID *string
	lockCheck       func(context.Context, domain.ImageVideoTask) error
}

func (s visualAdmissionTraceStore) LockExecution(ctx context.Context, task domain.ImageVideoTask) (domain.CapabilityExecutionSnapshot, error) {
	snapshot, err := s.ImageVideoExecutionStore.LockExecution(ctx, task)
	if err == nil && s.lockCheck != nil {
		err = s.lockCheck(ctx, task)
	}
	return snapshot, err
}

func (s visualAdmissionTraceStore) ReadImageVideoBackend(ctx context.Context, scope domain.Scope, model domain.PerformanceModelV1, capability string) (domain.ImageVideoBackend, error) {
	v, err := s.ImageVideoExecutionStore.ReadImageVideoBackend(ctx, scope, model, capability)
	s.t.Logf("visual ReadImageVideoBackend err=%v", err)
	return v, err
}

func (s visualAdmissionTraceStore) InspectOriginal(ctx context.Context, scope domain.Scope, q domain.ImageVideoOriginalQuery) (domain.ImageVideoOriginal, error) {
	v, err := s.ImageVideoExecutionStore.InspectOriginal(ctx, scope, q)
	s.t.Logf("visual InspectOriginal kind=%s err=%v", v.Kind, err)
	return v, err
}

func (s visualAdmissionTraceStore) ReadFrozenQuote(ctx context.Context, scope domain.Scope, hash string) (domain.ImageVideoFrozenQuote, error) {
	v, err := s.ImageVideoExecutionStore.ReadFrozenQuote(ctx, scope, hash)
	if err == nil && s.acceptedQuoteID != nil {
		s.t.Logf("visual ReadFrozenQuote acceptanceMatchesStoredPlan=%v", *s.acceptedQuoteID == v.Plan.QuoteID)
	}
	s.t.Logf("visual ReadFrozenQuote err=%v", err)
	return v, err
}

func (s visualAdmissionTraceStore) AppendTask(ctx context.Context, task domain.ImageVideoTask) error {
	err := s.ImageVideoExecutionStore.AppendTask(ctx, task)
	s.t.Logf("visual AppendTask err=%v", err)
	if err != nil {
		raw, marshalErr := json.Marshal(task)
		if marshalErr == nil {
			s.t.Logf("visual task schema err=%v", loadHTTPValidator(s.t).Validate("#/$defs/ImageVideoTaskV2", raw))
		}
	}
	return err
}

// This fixture registers a separate visual infrastructure identity. The endpoint
// is never contacted and this does not create a business operation or receipt.
func imageVideoCreatorBackendFixture(t *testing.T) (*productionAuthorRegistryFixture, *adapter.ImageVideoExecutionStore, domain.PerformanceModelV1, domain.ImageVideoBackend) {
	return imageVideoCreatorBackendFixtureWithEndpoint(t, "")
}

func imageVideoCreatorBackendFixtureWithEndpoint(t *testing.T, endpointHash string) (*productionAuthorRegistryFixture, *adapter.ImageVideoExecutionStore, domain.PerformanceModelV1, domain.ImageVideoBackend) {
	t.Helper()
	registry := newProductionAuthorRegistryFixtureWithPolicy(t, func(def map[string]any) {
		for _, item := range def["offers"].([]any) {
			offer := item.(map[string]any)
			if offer["key"] == "ugc_image_standard_offer" {
				offer["enabled"], offer["userSelectable"], offer["fixedDiamondUnits"] = true, true, "7"
				offer["quotaPolicyKeys"] = []any{}
			}
		}
		for _, item := range def["models"].([]any) {
			model := item.(map[string]any)
			if model["capability"] == "ugc_image" {
				model["providerCostUpperBound"], model["providerCostCurrency"] = "1", "USD"
				model["requestTimeoutMs"] = 10000
			}
		}
		for _, item := range def["routes"].([]any) {
			route := item.(map[string]any)
			if route["capability"] == "ugc_image" {
				route["operationDeadlineMs"], route["retryBackoffMs"] = 30000, 100
			}
		}
	})
	f := registry.execution
	var published struct {
		Definition domain.PerformancePolicyDefinitionV1 `json:"definition"`
	}
	if err := json.Unmarshal(registry.policyBody, &published); err != nil {
		t.Fatal(err)
	}
	var selected domain.PerformanceModelV1
	for _, model := range published.Definition.Models {
		if model.Key == "ugc_image_standard_model" && string(model.Capability) == "ugc_image" {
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
	deployment := routingRegistry(t, f, "visual-image")
	deployment["deploymentKind"] = "provider"
	deployment["capabilities"] = []string{"ugc_image"}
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
	_, err = f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.image_video_execution_backends(tenant_id,region,deployment_id,revision,capability,logical_model_key,provider_profile_key,provider_model_key,provider_identity,physical_binding_hash,configuration_hash,execution_login,worker_id,writer_id,authority_identity_hash,backend_json,max_in_flight,max_calls_per_minute,active,is_current,valid_until,approval_operation_id,approval_hash) VALUES($1,$2,$3,1,'ugc_image',$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,1,$15,true,true,$16,$17,$18)`, f.scope.TenantID, f.scope.Region, backend.Model.DeploymentID, selected.Key, selected.ProviderProfileKey, selected.ProviderModelKey, backend.Model.ProviderIdentity, backend.Model.PhysicalBindingHash, backend.Model.ConfigurationHash, backend.AssignedServiceLogin, backend.WorkerID, backend.WriterID, backend.AuthorityIdentityHash, string(body), backend.MaxCallsPerMinute, until, deployment["auditOperationId"], deployment["auditHash"])
	if err != nil {
		t.Fatalf("visual backend registration: %v", err)
	}
	store, err := adapter.NewImageVideoExecutionStore(f.registration.WorkerID, loadHTTPValidator(t))
	if err != nil {
		t.Fatal(err)
	}
	return registry, store, selected, backend
}

func TestImageVideoCreatorBackendRegistrationActualPostgres(t *testing.T) {
	registry, store, model, expected := imageVideoCreatorBackendFixture(t)
	f := registry.execution
	k, err := f.within(func(ctx context.Context) error {
		got, e := store.ReadImageVideoBackend(ctx, f.scope, model, "ugc_image")
		if e != nil {
			return e
		}
		if got != expected {
			t.Error("real Core backend projection differs from registered backend")
		}
		return nil
	})
	if k != platform.Committed || err != nil {
		t.Fatalf("Core visual backend read: %v %v", k, err)
	}
	k, err = f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_backends SET active=active WHERE tenant_id=$1 AND region=$2 AND deployment_id=$3`, f.scope.TenantID, f.scope.Region, expected.Model.DeploymentID)
		return e
	})
	var pgErr *pgconn.PgError
	if k == platform.Committed || !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("Core backend mutation was not denied: %v %v", k, err)
	}
	k, err = f.within(func(ctx context.Context) error {
		got, e := store.ReadImageVideoBackend(ctx, f.scope, model, "ugc_image")
		if e == nil && got != expected {
			t.Error("denied update changed backend")
		}
		return e
	})
	if k != platform.Committed || err != nil {
		t.Fatalf("backend after denied mutation: %v %v", k, err)
	}
}

type visualLoopHooks struct {
	worldBackground bool
	endpoint        string
	endpointHash    string
	backend         func(domain.ImageVideoBackend, string)
	lockCheck       func(context.Context, domain.ImageVideoTask) error
	admitted        func(*core.ImageVideoExecutionService, *productionAuthorRegistryFixture, domain.ImageVideoOriginal, http.Handler, string, map[string]any)
	beforeAdmission func(*core.ImageVideoExecutionService, *productionAuthorRegistryFixture, http.Handler, *httpFixture, map[string]any) bool
}

func TestImageVideoCreatorQuoteAndAdmissionActualPostgres(t *testing.T) {
	imageVideoCreatorQuoteAndAdmission(t, nil)
}

func imageVideoCreatorQuoteAndAdmission(t *testing.T, hooks *visualLoopHooks) {
	endpointHash := ""
	if hooks != nil {
		endpointHash = hooks.endpointHash
	}
	registry, store, _, backend := imageVideoCreatorBackendFixtureWithEndpoint(t, endpointHash)
	if hooks != nil {
		hooks.backend(backend, registry.execution.scope.Region)
	}
	op, f := registry.operator, registry.execution
	op.tx(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, op.scope.TenantID, op.scope.PrincipalID, op.scope.Region, op.id("membership", "visual-author"), time.Now().Add(time.Hour))
		if e != nil {
			return e
		}
		_, e = commerceDB.New().SeedDevelopmentCredits(ctx, commerce.Scope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region}, "CREDIT", "visual-creator-explicit-fixture", 100)
		return e
	})
	objects, err := assetLocal.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = objects.Close() })
	stages, err := asset.NewImageVideoAssetStageService(objects, nil, []byte(strings.Repeat("s", 32)))
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "unexpected vendor invocation", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	endpoint := server.URL + "/internal/dreamecho/v2/image-video-executions"
	if hooks != nil {
		endpoint = hooks.endpoint
	}
	runtime, err := runtimebridge.NewImageVideoRuntimeClient(runtimebridge.ClientConfig{Endpoint: endpoint, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: time.Second}, loadHTTPValidator(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	var cfg core.PublicCoreConfig
	author := realHTTPUsingRole(t, op.fixture, 19, identityDomain.Author, func(c *core.PublicCoreConfig) {
		configureRetailQuoteHTTP(t, c)
		configureAuthorGenerationHTTP(t, c)
		if hooks != nil && hooks.worldBackground {
			c.Content = content.NewService(contentDB.NewStore(), definitionDecoder.NewDecoder(loadHTTPValidator(t)))
		}
		cfg = *c
	})
	v := loadHTTPValidator(t)
	source := &core.ImageVideoExistingSource{Coordinator: cfg.Coordinator, Sources: cfg.GenerationSources, Projections: content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), v), CreatorTargets: composition.AuthoringAssetTargetAuthority(cfg.Content, cfg.Characters), Validator: observedHTTPValidator{v, t}}
	var acceptedQuoteID string
	traceStore := visualAdmissionTraceStore{ImageVideoExecutionStore: store, t: t, acceptedQuoteID: &acceptedQuoteID}
	if hooks != nil {
		traceStore.lockCheck = hooks.lockCheck
	}
	funding := &core.ImageVideoExistingFunding{Customer: cfg.CustomerPerformance, Quotes: cfg.PerformanceQuotes, Operations: cfg.PerformanceOperations, Sources: cfg.GenerationSources, Coordinator: cfg.Coordinator, Registry: traceStore, Source: source, Validator: observedHTTPValidator{v, t}, FixtureBenefits: cfg.PerformanceQuoteFixtureBenefits}
	rollback, rollbackObserved := false, false
	var workerUOW ports.UnitOfWork = adapter.NewUnitOfWork(f.manager)
	if hooks != nil {
		workerUOW = &initialTracingUOW{base: workerUOW, t: t}
	}
	service, err := core.NewImageVideoExecutionService(core.ImageVideoExecutionConfig{Enabled: true, AdmissionUnitOfWork: visualAdmissionLoginTrace{inner: composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(f.manager), cfg.Identity, time.Now), t: t, registeredLogin: f.registration.ExecutionLogin, rollback: &rollback, observed: &rollbackObserved}, WorkerUnitOfWork: workerUOW, Store: traceStore, Identity: cfg.Identity, Source: source, Funding: funding, Runtime: runtime, Stages: stages, Validator: observedHTTPValidator{v, t}, SigningKey: []byte(strings.Repeat("k", 32)), WorkerID: f.registration.WorkerID, LeaseDuration: 45 * time.Second, Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := transport.NewImageVideoExecutionHandler(service, composition.NewSessionAuthorizer(f.manager, cfg.Identity, time.Now), schema)
	if err != nil {
		t.Fatal(err)
	}
	var editor, target map[string]any
	slot, instruction := "portrait", "Create a portrait for the saved character."
	if hooks != nil && hooks.worldBackground {
		story, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "D1DevelopmentStory.json"))
		if e != nil {
			t.Fatal(e)
		}
		var definition map[string]any
		if e = json.Unmarshal(story, &definition); e != nil {
			t.Fatal(e)
		}
		scenes := definition["scenes"].([]any)
		second := map[string]any{}
		for k, v := range scenes[0].(map[string]any) {
			second[k] = v
		}
		second["sceneId"] = "de_scene_00000000000000000000000002"
		definition["scenes"] = append(scenes, second)
		create, e := json.Marshal(map[string]any{"definition": definition, "locale": "en"})
		if e != nil {
			t.Fatal(e)
		}
		saved := decodeContentHTTP(t, author.call("POST", "/api/dreamecho/v1/content-packages", string(create), "visual_world_baseline_01"), 201)
		head := decodeContentHTTP(t, author.call("GET", "/api/dreamecho/v1/content-packages/"+saved["packageId"].(string)+"/draft", "", ""), 200)
		meta := head["metadata"].(map[string]any)
		savedDefinition := head["snapshot"].(map[string]any)["definition"].(map[string]any)
		savedScenes := savedDefinition["scenes"].([]any)
		if len(savedScenes) != 2 || savedScenes[1].(map[string]any)["sceneId"] != second["sceneId"] {
			t.Fatal("saved second scene missing")
		}
		scene := savedScenes[0].(map[string]any)["sceneId"]
		editor = map[string]any{"kind": "world_draft", "packageId": meta["packageId"], "revision": meta["revision"], "contentHash": meta["contentHash"], "editorDraftKey": "visual_creator_editor_01", "editGeneration": 0}
		target = map[string]any{"kind": "world", "id": meta["packageId"], "revision": meta["revision"], "contentHash": meta["contentHash"], "sceneId": scene}
		slot, instruction = "background", "Create a background for the saved world scene."
	} else {
		character, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "CreateCharacterAssetRequest.json"))
		if e != nil {
			t.Fatal(e)
		}
		meta := characterMeta(characterHTTPReceipt(t, author.call("POST", "/api/dreamecho/v1/character-assets", string(character), "visual_creator_character_01"), 201))
		editor = map[string]any{"kind": "character_asset", "characterAssetId": meta["characterAssetId"], "revision": meta["revision"], "contentHash": meta["contentHash"], "editorDraftKey": "visual_creator_editor_01", "editGeneration": 0}
		target = map[string]any{"kind": "character", "id": meta["characterAssetId"], "revision": meta["revision"], "contentHash": meta["contentHash"]}
	}
	input := map[string]any{"kind": "author_instruction", "instruction": instruction, "referenceSources": []any{}}
	canonical := performanceCanonical(t, input)
	var account map[string]any
	if json.Unmarshal(retailScratchRequest(t, author), &account) != nil {
		t.Fatal("account quote context")
	}
	selector := map[string]any{"kind": "author_creator", "creator": map[string]any{"editor": editor, "target": target, "slot": slot, "locale": "en-US"}}
	if hooks != nil && hooks.beforeAdmission != nil && hooks.beforeAdmission(service, registry, handler, author, selector["creator"].(map[string]any)["target"].(map[string]any)) {
		return
	}
	request := map[string]any{"schemaVersion": "2", "source": selector, "capability": "ugc_image", "modeKey": nil, "offerKey": "ugc_image_standard_offer", "catalogTag": account["catalogTag"], "preferenceTag": account["preferenceTag"], "entitlementRevision": account["entitlementRevision"], "inputHash": performanceHash(canonical), "inputCanonicalBytes": len(canonical), "parameters": map[string]any{"kind": "image", "width": 512, "height": 512}, "procurement": map[string]any{"allowBackup": false, "allowUncertainPrimaryBackup": false, "maxGenerationCalls": 1, "maxReadOnlyPollCalls": 0}}
	send := func(path, key string, body any) *httptest.ResponseRecorder {
		raw, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest(http.MethodPost, transport.ImageVideoExecutionPrefix+path, strings.NewReader(string(raw)))
		r.Header.Set("Authorization", "Bearer "+author.token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	quoteHTTP := send("author/quotes", "visual_creator_quote_01", request)
	if quoteHTTP.Code != http.StatusOK {
		t.Fatalf("visual quote HTTP %d: %s", quoteHTTP.Code, quoteHTTP.Body.String())
	}
	var quote struct {
		PlanHash        string                           `json:"planHash"`
		ProcurementPlan domain.CapabilityProcurementPlan `json:"procurementPlan"`
		Quote           struct {
			Quote struct {
				Metadata map[string]any `json:"metadata"`
				Terms    map[string]any `json:"terms"`
			} `json:"quote"`
		} `json:"quote"`
	}
	if err = json.Unmarshal(quoteHTTP.Body.Bytes(), &quote); err != nil || quote.PlanHash == "" {
		t.Fatalf("visual quote decode: %v", err)
	}
	metadata, terms := quote.Quote.Quote.Metadata, quote.Quote.Quote.Terms
	if metadata == nil || terms == nil {
		t.Fatal("visual quote metadata or terms missing")
	}
	if terms["price"].(map[string]any)["chargeUnits"] != "7" {
		t.Fatal("visual paid fixture did not quote seven credits")
	}
	acceptance := map[string]any{"kind": "performance_quote", "quoteId": metadata["quoteId"], "quoteTag": metadata["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, terms["task"]))}
	acceptRaw, err := json.Marshal(acceptance)
	if err != nil {
		t.Fatal(err)
	}
	var accepted commerce.PerformanceQuoteAcceptance
	err = json.Unmarshal(acceptRaw, &accepted)
	acceptedQuoteID = accepted.QuoteID
	match := accepted.QuoteID == quote.ProcurementPlan.QuoteID
	t.Logf("visual acceptance unmarshal=%v kindOK=%v quoteMatchesReturnedPlan=%v", err, accepted.Kind == "performance_quote", match)
	if err != nil || accepted.Kind != "performance_quote" || !match {
		t.Fatal("actual quote acceptance does not bind returned plan")
	}
	create := map[string]any{"schemaVersion": "2", "clientMessageId": typed("clientmsg", t.Name()+"visual"), "source": selector, "acceptance": acceptance, "planHash": quote.PlanHash, "input": input}
	first := send("author/operations", "visual_creator_create_01", create)
	if first.Code != http.StatusOK {
		t.Fatalf("visual admission HTTP %d: %s", first.Code, first.Body.String())
	}
	var original domain.ImageVideoOriginal
	if json.Unmarshal(first.Body.Bytes(), &original) != nil || original.Kind != "located" || original.Receipt == nil || original.Receipt.PlanHash != quote.PlanHash {
		t.Fatal("visual original missing frozen identity")
	}
	var held, captured string
	var epoch, manifestEpoch, sourceEpoch, currentEpoch int64
	var linked int
	err = f.admin.QueryRow(context.Background(), `SELECT (j.task_json::jsonb->'Source'->'creatorLease'->>'ownerGovernanceEpoch')::bigint,(j.task_json::jsonb->'Source'->'sourceManifest'->>'ownerGovernanceEpoch')::bigint,s.owner_governance_epoch, g.revision, m.held_units::text,m.captured_units::text, (SELECT count(*) FROM dreamecho_commerce.performance_quota_allocations q WHERE q.tenant_id=j.tenant_id AND q.principal_id=j.principal_id AND q.region=j.region AND q.operation_id=j.operation_id) FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_content.generation_sources s ON (s.tenant_id,s.principal_id,s.region,s.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id) AND s.source_kind='INPUT' AND s.source_id=j.task_json::jsonb->'Source'->'generationInputSource'->>'sourceId' JOIN dreamecho_content.generation_governance g ON (g.tenant_id,g.principal_id,g.region)=(j.tenant_id,j.principal_id,j.region) JOIN dreamecho_commerce.account_money_reservations m ON (m.tenant_id,m.principal_id,m.region,m.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id) WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, original.Receipt.OperationID).Scan(&epoch, &manifestEpoch, &sourceEpoch, &currentEpoch, &held, &captured, &linked)
	if err != nil || epoch < 1 || epoch != manifestEpoch || epoch != sourceEpoch || epoch != currentEpoch || held != "7" || captured != "0" || linked != 0 {
		t.Fatalf("visual source and paid reservation: lease=%d manifest=%d source=%d current=%d held=%s captured=%s quota=%d: %v", epoch, manifestEpoch, sourceEpoch, currentEpoch, held, captured, linked, err)
	}
	snapshot := func() string {
		t.Helper()
		var raw string
		err := f.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.accounts x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.reservation_anchors x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_holds x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_quota_buckets x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_quota_allocations x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_content.generation_sources x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_content.generation_source_dependencies x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_content.generation_governance x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_admissions x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_operation_controls x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_quotes x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),
		 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.image_video_execution_jobs x WHERE tenant_id=$1 AND principal_id=$2 AND region=$3))::text`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&raw)
		if err != nil {
			t.Fatal("visual durable snapshot", err)
		}
		return raw
	}
	beforeReplay := snapshot()
	replay := send("author/operations", "visual_creator_create_01", create)
	if replay.Code != first.Code || replay.Body.String() != first.Body.String() {
		t.Fatal("visual admission replay differs", replay.Code, replay.Body.String())
	}
	if snapshot() != beforeReplay {
		t.Fatal("visual replay changed durable financial, quota, source or job state")
	}
	changed := make(map[string]any, len(create))
	for key, value := range create {
		changed[key] = value
	}
	changed["clientMessageId"] = typed("clientmsg", t.Name()+"visual-conflict")
	conflict := send("author/operations", "visual_creator_create_01", changed)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("changed request must conflict: HTTP %d %s", conflict.Code, conflict.Body.String())
	}
	if snapshot() != beforeReplay {
		t.Fatal("visual conflict changed durable state")
	}
	freshHTTP := send("author/quotes", "visual_creator_quote_02", request)
	if freshHTTP.Code != http.StatusOK {
		t.Fatalf("fresh visual quote HTTP %d: %s", freshHTTP.Code, freshHTTP.Body.String())
	}
	nextQuote := quote
	if err = json.Unmarshal(freshHTTP.Body.Bytes(), &nextQuote); err != nil || nextQuote.PlanHash == "" || nextQuote.ProcurementPlan.QuoteID == quote.ProcurementPlan.QuoteID {
		t.Fatalf("fresh quote identity: %v", err)
	}
	nextMeta, nextTerms := nextQuote.Quote.Quote.Metadata, nextQuote.Quote.Quote.Terms
	if nextMeta == nil || nextTerms == nil || nextTerms["price"].(map[string]any)["chargeUnits"] != "7" {
		t.Fatal("fresh paid quote invalid")
	}
	nextAcceptance := map[string]any{"kind": "performance_quote", "quoteId": nextMeta["quoteId"], "quoteTag": nextMeta["etag"], "priceVersion": nextTerms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, nextTerms["task"]))}
	acceptedQuoteID = nextQuote.ProcurementPlan.QuoteID
	lateCreate := map[string]any{"schemaVersion": "2", "clientMessageId": typed("clientmsg", t.Name()+"visual-rollback"), "source": selector, "acceptance": nextAcceptance, "planHash": nextQuote.PlanHash, "input": input}
	beforeRollback := snapshot()
	rollback = true
	failed := send("author/operations", "visual_creator_rollback_01", lateCreate)
	rollback = false
	var failureBody map[string]any
	if json.Unmarshal(failed.Body.Bytes(), &failureBody) != nil || failed.Code == http.StatusOK || failureBody["receipt"] != nil || !rollbackObserved {
		t.Fatalf("late rollback did not return an error after real writes: HTTP %d observed=%v", failed.Code, rollbackObserved)
	}
	if snapshot() != beforeRollback {
		t.Fatal("late rollback changed durable financial, quota, source or job state")
	}
	var frozen, admissions, controls, jobs, sources int
	err = f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.capability_execution_quotes WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND plan_hash=$4),(SELECT count(*) FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$5),(SELECT count(*) FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$5),(SELECT count(*) FROM dreamecho_operations.image_video_execution_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$5),(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, quote.PlanHash, original.Receipt.OperationID).Scan(&frozen, &admissions, &controls, &jobs, &sources)
	if err != nil || frozen != 1 || admissions != 1 || controls != 1 || jobs != 1 || sources < 1 {
		t.Fatalf("visual durable admission: frozen=%d admissions=%d controls=%d jobs=%d sources=%d: %v", frozen, admissions, controls, jobs, sources, err)
	}
	if calls.Load() != 0 {
		t.Fatal("quote or admission contacted Runtime")
	}
	if hooks != nil {
		hooks.admitted(service, registry, original, handler, author.token, selector["creator"].(map[string]any)["target"].(map[string]any))
	}
}
