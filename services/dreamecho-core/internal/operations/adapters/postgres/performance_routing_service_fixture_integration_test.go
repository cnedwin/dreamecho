//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type routingServiceFixture struct {
	actual    *routingActual
	store     *adapter.PerformanceRoutingStore
	service   *core.PerformanceRoutingService
	authority domain.RoutingOriginalAuthority
	request   domain.RoutingAdmissionRequest
	raw       []byte
}

func newRoutingServiceFixture(t *testing.T, price string) *routingServiceFixture {
	t.Helper()
	routingServiceOwnedDatabase(t)
	x := newActualAuthorExecutionPrice(t, price)
	if price != "0" {
		x.http.fixture.tx(func(ctx context.Context) error {
			_, e := commerceDB.New().SeedDevelopmentCredits(ctx, commerce.Scope{TenantID: x.f.scope.TenantID, PrincipalID: x.f.scope.PrincipalID, Region: x.f.scope.Region}, "CREDIT", "explicit-owned-routing-paid-fixture", 100)
			return e
		})
	}
	x.admit(t) // HTTP acceptance persists the actual immutable AUTHOR task only.
	return routingServiceForActual(t, routingRequestFor(t, x, nil, "ugc_text", ""), nil)
}

// Publish and register a real three-model accepted configuration before quote
// admission. Every later routing byte is read from this immutable registration.
func newRoutingServiceThreeCandidateFixture(t *testing.T) *routingServiceFixture {
	t.Helper()
	routingServiceOwnedDatabase(t)
	x := newActualAuthorExecution(t)
	f := x.f
	k, e := f.within(func(ctx context.Context) error {
		current, e := adapter.NewPerformancePolicyCatalogStore().GetCurrent(ctx, f.scope)
		if e != nil {
			return e
		}
		var definition map[string]any
		if e = json.Unmarshal(current.DefinitionJSON, &definition); e != nil {
			return e
		}
		var primary map[string]any
		for _, item := range definition["models"].([]any) {
			m := item.(map[string]any)
			if m["capability"] == "ugc_text" {
				primary = m
				break
			}
		}
		if primary == nil {
			return domain.ErrRoutingNotConfigured
		}
		keys := []any{}
		for n := 1; n <= 2; n++ {
			m := routingCopy(t, primary)
			key := fmt.Sprintf("routing_service_backup_%d", n)
			m["key"] = key
			keys = append(keys, key)
			definition["models"] = append(definition["models"].([]any), m)
		}
		for _, item := range definition["routes"].([]any) {
			route := item.(map[string]any)
			if route["capability"] == "ugc_text" {
				route["backupModelKeys"] = keys
			}
		}
		raw, _ := json.Marshal(map[string]any{"definition": definition})
		_, e = core.NewPerformancePolicyCatalogService(adapter.NewPerformancePolicyCatalogStore(), loadHTTPValidator(t)).Update(ctx, f.scope, domain.PerformancePolicyCommand{OperationID: typed("operation", t.Name()+"three_candidates_policy"), PolicyID: current.Metadata.PolicyID, IdempotencyKey: "routing_service_three_candidates_policy_01", IfMatch: current.Metadata.ETag, RequestJSON: raw, SessionEpoch: 19, AuthorizationVersion: 1})
		if e != nil {
			return e
		}
		current, e = adapter.NewPerformancePolicyCatalogStore().GetCurrent(ctx, f.scope)
		if e != nil {
			return e
		}
		f.registration.CanonicalConfigurationJSON, f.registration.ConfigurationHash, e = core.AuthorExecutionConfiguration(current, core.NewLocalSyntheticAuthorHandler().Describe(), f.registration.Capabilities, f.registration.OfferKeys)
		if e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_services SET is_current=false WHERE region=$1 AND service_key=$2 AND is_current`, f.scope.Region, f.registration.ServiceKey)
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual accepted three-candidate configuration", k, e)
	}
	f.registration.Version++
	f.register()
	var quoteRequest, accept map[string]any
	if json.Unmarshal(retailScratchRequest(t, x.http), &quoteRequest) != nil || json.Unmarshal(x.accept, &accept) != nil {
		t.Fatal("fresh explicit quote review")
	}
	quoteRequest["task"] = x.quote["quote"].(map[string]any)["terms"].(map[string]any)["task"]
	quoteRaw, _ := json.Marshal(quoteRequest)
	x.quote = decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(quoteRaw), "routing_service_three_fresh_quote_01"), 201)
	quote := x.quote["quote"].(map[string]any)
	meta := quote["metadata"].(map[string]any)
	terms := quote["terms"].(map[string]any)
	accept["acceptance"] = map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, terms["task"]))}
	x.accept, _ = json.Marshal(accept)
	x.admit(t)
	return routingServiceForActual(t, routingServiceRequestFor(t, x, nil, "ugc_text", ""), nil)
}

func routingServiceForActual(t *testing.T, r *routingActual, uow ports.UnitOfWork) *routingServiceFixture {
	t.Helper()
	descriptor := core.NewDevelopmentRoutingFixtureFactory().Describe()
	for _, item := range r.request["frozenSelection"].(map[string]any)["orderedModels"].([]any) {
		w := item.(map[string]any)["deployment"].(map[string]any)
		w["adapterKey"], w["adapterVersion"] = descriptor.AdapterKey, descriptor.AdapterVersion
	}
	raw := []byte(performanceCanonical(t, r.request))
	d, e := core.NewRoutingCodec(loadHTTPValidator(t)).DecodeAdmission(raw)
	if e != nil {
		t.Fatal("actual accepted task/configuration routing request", e)
	}
	store, e := adapter.NewPerformanceRoutingStore(adapter.PerformanceRoutingStoreConfig{Validator: loadHTTPValidator(t), FixtureAdapter: descriptor})
	if e != nil {
		t.Fatal(e)
	}
	if uow == nil {
		uow = adapter.NewUnitOfWork(r.x.f.manager)
	}
	service, e := core.NewPerformanceRoutingService(core.PerformanceRoutingServiceConfig{BaseUnitOfWork: uow, Store: store, AuthorityStore: adapter.NewStore(), AuthorityVerifier: r.x.http.fixture.config.Authority, Commerce: r.x.config.PerformanceOperations, AuthorTasks: r.x.f.store, Validator: loadHTTPValidator(t), FixtureFactory: core.NewDevelopmentRoutingFixtureFactory()})
	if e != nil {
		t.Fatal(e)
	}
	authority := domain.RoutingOriginalAuthority{Scope: d.Request.Scope, Anchor: d.Request.Anchor, Authority: d.Request.ExpectedAuthority}
	var task domain.AuthorExecutionTask
	k, e := r.x.f.within(func(ctx context.Context) error {
		var e error
		task, e = r.x.f.store.ReadTask(ctx, r.x.locator)
		return e
	})
	if e != nil || k != platform.Committed || task.State != "PENDING" || task.ConfigurationHash != r.x.f.registration.ConfigurationHash || task.ContextHash != d.Request.FrozenSelection.ContextHash {
		t.Fatal("real accepted immutable PENDING task required", k, task.State, e)
	}
	return &routingServiceFixture{actual: r, store: store, service: service, authority: authority, request: d.Request, raw: raw}
}

func (f *routingServiceFixture) admit(t *testing.T) core.RoutingAdmissionOutcome {
	t.Helper()
	v, e := f.service.Admit(context.Background(), f.authority, f.raw)
	if e != nil || v.Knowledge != domain.Committed || v.Original == nil {
		t.Fatal("actual assigned-Core service admission", v.Knowledge, e)
	}
	return v
}

func routingServiceSameJSON(t *testing.T, a, b any) bool {
	t.Helper()
	return performanceCanonical(t, a) == performanceCanonical(t, b)
}

func (f *routingServiceFixture) evidence(t *testing.T, q domain.RoutingAttemptOriginalQuery, label, scenario string) core.RoutingFixtureEvidenceOutcome {
	t.Helper()
	v, e := f.service.RecordFixtureEvidence(context.Background(), f.authority, core.RoutingFixtureEvidenceCommand{OriginalQuery: q, EvidenceID: typed("operation", t.Name()+label+"evidence"), EventID: typed("operation", t.Name()+label+"event"), Scenario: core.RoutingFixtureScenario(scenario)})
	if e != nil || v.Knowledge != domain.Committed || v.Receipt == nil || v.Health == nil {
		t.Fatal("actual protocol-fixture evidence and health", v.Knowledge, e)
	}
	return v
}

func (f *routingServiceFixture) assertRoutingRows(t *testing.T, attempts, consumptions int) {
	t.Helper()
	var a, c, dispatch, usage int
	e := f.actual.x.f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.performance_attempt_consumptions WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1)`, f.authority.Scope.TenantID).Scan(&a, &c, &dispatch, &usage)
	if e != nil || a != attempts || c != consumptions || dispatch+usage != 0 {
		t.Fatal("exact routing metadata only; no dispatch or supplier-cost receipt", a, c, dispatch, usage, e)
	}
}

func (f *routingServiceFixture) protectedSnapshot(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"dreamecho_commerce.accounts", "dreamecho_commerce.ledger_transactions", "dreamecho_commerce.ledger_entries", "dreamecho_commerce.account_money_reservations", "dreamecho_commerce.performance_retail_quotes", "dreamecho_commerce.performance_admissions", "dreamecho_commerce.performance_operation_controls", "dreamecho_commerce.performance_quota_buckets", "dreamecho_commerce.performance_quota_allocations", "dreamecho_commerce.performance_terminal_receipts", "dreamecho_commerce.provider_usage_receipts", "dreamecho_operations.author_execution_tasks", "dreamecho_operations.author_execution_events", "dreamecho_operations.author_execution_exclusions", "dreamecho_content.generation_sources"} {
		parts := strings.Split(table, ".")
		query := "SELECT coalesce(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb)::text FROM " + pgx.Identifier(parts).Sanitize() + " t WHERE tenant_id=$1"
		var rows string
		if e := f.actual.x.f.admin.QueryRow(context.Background(), query, f.authority.Scope.TenantID).Scan(&rows); e != nil {
			t.Fatal("protected financial/task/source snapshot", table, e)
		}
		var value any
		if e := json.Unmarshal([]byte(rows), &value); e != nil {
			t.Fatal(e)
		}
		out[table] = performanceCanonical(t, value)
	}
	return out
}

// This wrapper observes real caller-UOW entry and real server backend identity;
// it never fabricates a database result or commit decision.
type routingServiceTracedUOW struct {
	inner    ports.UnitOfWork
	calls    atomic.Int32
	backends []int
}

func (u *routingServiceTracedUOW) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.calls.Add(1)
	return u.inner.Within(ctx, s, func(txctx context.Context) error {
		tx, e := platform.Session(txctx)
		if e != nil {
			return e
		}
		var backend int
		if e = tx.QueryRow(txctx, `SELECT pg_backend_pid()`).Scan(&backend); e != nil {
			return e
		}
		u.backends = append(u.backends, backend)
		return fn(txctx)
	})
}

// The existing durable receipt format lets the parent checker independently
// reconcile this fresh child after a process failure. This fixture additionally
// pins its exact local database owner before any destructive cleanup.
func routingServiceOwnedDatabase(t *testing.T) {
	t.Helper()
	parent, e := pgxpool.New(context.Background(), os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(parent.Close)
	pc := parent.Config().ConnConfig
	if !strings.HasPrefix(pc.Database, "dreamecho_d1_") || (pc.Host != "127.0.0.1" && pc.Host != "localhost" && pc.Host != "::1") {
		t.Fatal("explicit owned loopback scratch parent required")
	}
	var random [16]byte
	if _, e = rand.Read(random[:]); e != nil {
		t.Fatal(e)
	}
	name := "dreamecho_d1_playtest_http_" + hex.EncodeToString(random[:])
	quoted := pgx.Identifier{name}.Sanitize()
	privatePlaytestRegisterOwnedDatabase(t, parent, name, 0)
	if _, e = parent.Exec(context.Background(), "CREATE DATABASE "+quoted); e != nil {
		t.Fatal(e)
	}
	var originalOID, originalOwner uint32
	if e = parent.QueryRow(context.Background(), `SELECT oid,datdba FROM pg_database WHERE datname=$1`, name).Scan(&originalOID, &originalOwner); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		var oid, owner uint32
		if e := parent.QueryRow(context.Background(), `SELECT oid,datdba FROM pg_database WHERE datname=$1`, name).Scan(&oid, &owner); e != nil || oid != originalOID || originalOID == 0 || owner != originalOwner || originalOwner == 0 {
			t.Errorf("owned fixture database identity changed; no drop: %v", e)
			return
		}
		if _, e := parent.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
	})
	privatePlaytestRegisterOwnedDatabase(t, parent, name, originalOID)
	config := parent.Config().Copy()
	config.ConnConfig.Database = name
	admin, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(admin.Close)
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	paths, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil || len(paths) == 0 {
		t.Fatal("canonical migration source inventory required", e)
	}
	sort.Strings(paths)
	snapshots := make([][]byte, len(paths))
	for n, path := range paths {
		if !strings.HasPrefix(filepath.Base(path), fmt.Sprintf("%04d_", n+1)) {
			t.Fatal("migration source must have one contiguous canonical sequence", filepath.Base(path))
		}
		snapshots[n], e = os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
	}
	tx, e := admin.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	for n, raw := range snapshots {
		if _, e = tx.Exec(context.Background(), string(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))); e != nil {
			t.Fatal("actual fixture migration", filepath.Base(paths[n]), e)
		}
	}
	after, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	sort.Strings(after)
	if len(after) != len(paths) {
		t.Fatal("migration source inventory changed during fixture creation")
	}
	for n, path := range after {
		raw, e := os.ReadFile(path)
		if e != nil || path != paths[n] || !bytes.Equal(raw, snapshots[n]) {
			t.Fatal("migration source bytes changed during fixture creation", filepath.Base(path), e)
		}
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal("actual fixture DDL commit", e)
	}
	// t.Setenv restores the runner's parent after child fixture pools/roles close.
	// These fixtures are intentionally serial Go tests, never t.Parallel.
	// pgx Config.ConnString preserves its original parse input. Changing the
	// Database field only affects NewWithConfig; publishing ConnString would
	// silently send new fixture pools back to the shared parent database.
	ownedDSN := pc.ConnString()
	if strings.HasPrefix(ownedDSN, "postgres://") || strings.HasPrefix(ownedDSN, "postgresql://") {
		parsed, e := url.Parse(ownedDSN)
		if e != nil {
			t.Fatal("parse owned fixture URL")
		}
		parsed.Path, parsed.RawPath = "/"+name, ""
		query := parsed.Query()
		query.Del("database")
		query.Set("dbname", name)
		parsed.RawQuery = query.Encode()
		ownedDSN = parsed.String()
	} else {
		// The generated name contains only safe identifier characters, and
		// pgx uses the final occurrence of a keyword connection setting.
		ownedDSN += " dbname=" + name
	}
	t.Setenv("DREAMECHO_CORE_TEST_DATABASE_URL", ownedDSN)
	actual, e := pgxpool.New(context.Background(), os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(actual.Close)
	var actualName string
	var pairs int
	if e = actual.QueryRow(context.Background(), `SELECT current_database(),(SELECT count(*) FROM dreamecho_identity.playtest_pair_assignments)`).Scan(&actualName, &pairs); e != nil || actualName != name || pairs != 0 {
		t.Fatal("published fixture DSN must resolve to its own empty registry", "expected", name, "actual", actualName, "pairs", pairs, e)
	}
	t.Log("Actual owned playtest fixture database", actualName, "starts with pair registry", pairs)
}

func routingServiceRequestFor(t *testing.T, x *actualAuthorExecution, reg map[string]any, capability, label string) *routingActual {
	t.Helper()
	var cfg map[string]any
	if json.Unmarshal(x.f.registration.CanonicalConfigurationJSON, &cfg) != nil {
		t.Fatal("accepted configuration")
	}
	var chosen map[string]any
	for _, v := range cfg["offers"].([]any) {
		a := v.(map[string]any)
		if a["offer"].(map[string]any)["capability"] == capability {
			chosen = a
			break
		}
	}
	if chosen == nil {
		t.Fatal("actual accepted route missing")
	}
	route := chosen["route"].(map[string]any)
	models := chosen["models"].([]any)
	primary := models[0].(map[string]any)
	if reg == nil {
		reg = routingRegistry(t, x.f, "actual_routing")
		reg["providerProfileKey"], reg["providerModelKey"] = primary["providerProfileKey"], primary["providerModelKey"]
		routingRegistryHash(t, reg)
		if e := routingInsertRegistry(t, x.f, reg); e != nil {
			t.Fatal("actual metadata deployment", e)
		}
	}
	ref := reg["reference"].(map[string]any)
	if _, e := x.f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.performance_circuit_controls(tenant_id,region,capability,deployment_id,revision,circuit_generation,state)VALUES($1,$2,$3,$4,1,1,'closed')ON CONFLICT DO NOTHING`, x.f.scope.TenantID, x.f.scope.Region, capability, ref["deploymentId"]); e != nil {
		t.Fatal("explicit audited known health", e)
	}
	var contextHash, inputHash, manifestHash, acceptedAt, deadline, admissionFingerprint string
	var contextBytes int
	if e := x.f.admin.QueryRow(context.Background(), `SELECT j.context_hash,j.context_canonical_bytes,ad.input_hash,g.dependency_manifest_hash,ad.accepted_at_text,c.deadline_text,ad.request_fingerprint FROM dreamecho_commerce.performance_admissions ad JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_operations.author_execution_tasks j USING(tenant_id,principal_id,region,operation_id)JOIN dreamecho_content.generation_sources g ON g.tenant_id=ad.tenant_id AND g.principal_id=ad.principal_id AND g.region=ad.region AND g.source_id=ad.input_source_id WHERE ad.tenant_id=$1 AND ad.principal_id=$2 AND ad.region=$3 AND ad.operation_id=$4`, x.f.scope.TenantID, x.f.scope.PrincipalID, x.f.scope.Region, x.locator.OperationID).Scan(&contextHash, &contextBytes, &inputHash, &manifestHash, &acceptedAt, &deadline, &admissionFingerprint); e != nil {
		t.Fatal(e)
	}
	ad := x.write["admission"].(map[string]any)["body"].(map[string]any)
	ordered := []any{}
	locks := []any{}
	descriptor := core.NewDevelopmentRoutingFixtureFactory().Describe()
	for n, item := range models {
		model := item.(map[string]any)
		deployment := reg
		if n > 0 {
			deployment = routingRegistry(t, x.f, fmt.Sprintf("actual_service_candidate_%d", n))
			deployment["providerProfileKey"], deployment["providerModelKey"] = model["providerProfileKey"], model["providerModelKey"]
			routingRegistryHash(t, deployment)
			if e := routingInsertRegistry(t, x.f, deployment); e != nil {
				t.Fatal("actual backup deployment", e)
			}
			if _, e := x.f.admin.Exec(context.Background(), `INSERT INTO dreamecho_operations.performance_circuit_controls(tenant_id,region,capability,deployment_id,revision,circuit_generation,state)VALUES($1,$2,$3,$4,1,1,'closed')`, x.f.scope.TenantID, x.f.scope.Region, capability, deployment["reference"].(map[string]any)["deploymentId"]); e != nil {
				t.Fatal(e)
			}
		}
		identity := map[string]any{"tenantId": x.f.scope.TenantID, "region": x.f.scope.Region, "capability": capability, "deploymentId": deployment["reference"].(map[string]any)["deploymentId"]}
		witness := map[string]any{"identity": identity, "deployment": deployment, "adapterKey": descriptor.AdapterKey, "adapterVersion": descriptor.AdapterVersion}
		ordered = append(ordered, map[string]any{"model": model, "deployment": witness})
		locks = append(locks, map[string]any{"identity": identity, "expectedRevision": 1, "expectedCircuitGeneration": 1})
	}
	sort.Slice(locks, func(i, j int) bool {
		return performanceCanonical(t, locks[i].(map[string]any)["identity"]) < performanceCanonical(t, locks[j].(map[string]any)["identity"])
	})
	meta := cfg["sourcePolicy"].(map[string]any)
	source := map[string]any{"policyId": meta["policyId"], "revision": meta["revision"], "contentHash": meta["contentHash"]}
	selection := map[string]any{"schemaVersion": "1", "sourcePolicy": source, "capability": capability, "offerKey": chosen["offer"].(map[string]any)["key"], "modeKey": nil, "route": route, "orderedModels": ordered, "configurationHash": x.f.registration.ConfigurationHash, "originalStartedAt": acceptedAt, "originalDeadlineAt": deadline, "inputHash": inputHash, "contextHash": contextHash, "contextCanonicalBytes": contextBytes, "manifestHash": manifestHash, "governedExtraGrantHash": nil}
	var aw map[string]any
	k, e := x.f.within(func(ctx context.Context) error {
		c, e := x.f.store.ReadTask(ctx, x.locator)
		if e != nil {
			return e
		}
		aw = map[string]any{"workerId": c.WorkerID, "assignmentId": c.AssignmentID, "writerId": c.WriterID, "assignedServiceLogin": c.AssignedServiceLogin, "operationControlVersion": c.ControlVersion, "operationFence": c.Fence, "authorityGeneration": c.AuthorityGeneration, "writerEvidenceHash": c.WriterEvidenceHash}
		return nil
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	req := map[string]any{"schemaVersion": "1", "scope": map[string]any{"tenantId": x.f.scope.TenantID, "principalId": x.f.scope.PrincipalID, "region": x.f.scope.Region}, "anchor": map[string]any{"kind": "author_performance_operation", "ownerScopeHash": ad["ownerScopeHash"], "operationId": x.locator.OperationID, "admissionContentHash": x.write["admission"].(map[string]any)["metadata"].(map[string]any)["contentHash"], "admissionRequestFingerprint": admissionFingerprint, "inputSource": ad["inputSource"]}, "commandIdempotencyKey": "routing_actual_attempt_command_01", "frozenSelection": selection, "expectedAuthority": aw, "logicalStepId": typed("step", t.Name()), "attemptId": typed("routeattempt", t.Name()), "dispatchId": typed("dispatch", t.Name()), "providerCallId": typed("providercall", t.Name()), "consumptionOperationId": typed("operation", t.Name()+"consume"), "providerIdempotencyKey": "routing_actual_provider_command_01", "budgetKind": "normal", "healthLocks": locks, "priorAttempt": nil, "priorExecutionEvidence": nil}
	if label != "" {
		for field, kind := range map[string]string{"logicalStepId": "step", "attemptId": "routeattempt", "dispatchId": "dispatch", "providerCallId": "providercall", "consumptionOperationId": "operation"} {
			req[field] = typed(kind, t.Name()+label)
		}
		req["commandIdempotencyKey"] = "routing_actual_command_" + label
		req["providerIdempotencyKey"] = "routing_actual_provider_" + label
	}
	return &routingActual{x: x, registry: reg, request: req}
}
