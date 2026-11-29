//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	definitionDecoder "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type actualAuthorExecution struct {
	f       *authorExecutionFixture
	http    *httpFixture
	service *core.AuthorExecutionService
	config  core.PublicCoreConfig
	accept  []byte
	write   map[string]any
	quote   map[string]any
	locator domain.AuthorExecutionLocator
}

func (x *actualAuthorExecution) worker(t *testing.T, uow ports.UnitOfWork, runner string, duration time.Duration) *core.AuthorExecutionService {
	t.Helper()
	s, e := core.NewAuthorExecutionService(core.AuthorExecutionServiceConfig{Coordinator: x.config.Coordinator, BaseUnitOfWork: uow, Store: x.f.store, Discovery: adapter.NewAuthorExecutionDiscovery(x.f.discovery), Commerce: x.config.PerformanceOperations, Content: x.config.GenerationSources, EditorProjection: content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), loadHTTPValidator(t)), Validator: loadHTTPValidator(t), Handler: core.NewLocalSyntheticAuthorHandler(), ServiceKey: x.f.registration.ServiceKey, Region: x.f.scope.Region, RunnerID: runner, LeaseDuration: duration})
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func newActualAuthorExecution(t *testing.T) *actualAuthorExecution {
	return newActualAuthorExecutionPrice(t, "0")
}
func newActualAuthorExecutionPrice(t *testing.T, price string) *actualAuthorExecution {
	return newActualAuthorExecutionPriceWithPolicy(t, price, nil)
}

// configurePolicy is per-test and runs before the real first S1 publication,
// quote, accepted configuration, task and runtime routing request exist.
func newActualAuthorExecutionPriceWithPolicy(t *testing.T, price string, configurePolicy func(map[string]any)) *actualAuthorExecution {
	t.Helper()
	op, _, raw := realPolicyHTTP(t, "actual-author-execution", func(c *core.PublicCoreConfig) { configureRetailQuoteHTTP(t, c) })
	op.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'AUTHOR',1,$5)`, op.scope.TenantID, op.scope.PrincipalID, op.scope.Region, op.id("membership", "actual-execution-author"), time.Now().UTC().Add(time.Hour))
		return e
	})
	var request map[string]any
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("policy")
	}
	definition := request["definition"].(map[string]any)
	for _, item := range definition["models"].([]any) {
		m := item.(map[string]any)
		if m["capability"] == "ugc_text" || m["capability"] == "ugc_tags" {
			m["providerProfileKey"] = "dreamecho_local_synthetic"
			m["providerModelKey"] = "dreamecho_local_author_echo_v1"
			m["providerCostUpperBound"] = "0"
			m["providerCostCurrency"] = "USD"
		}
	}
	for _, item := range definition["offers"].([]any) {
		m := item.(map[string]any)
		if m["capability"] == "ugc_text" || m["capability"] == "ugc_tags" {
			m["userSelectable"] = true
			m["fixedDiamondUnits"] = price
			if m["capability"] == "ugc_text" {
				m["quotaPolicyKeys"] = []any{"execution_text_limits"}
			}
		}
	}
	definition["quotaPolicies"] = append(definition["quotaPolicies"].([]any), map[string]any{"key": "execution_text_limits", "capability": "ugc_text", "scope": "account_capability", "modeKey": nil, "offerKey": nil, "dailyHardLimit": 10, "monthlyHardLimit": 10, "dailyFreeLimit": nil, "monthlyFreeLimit": nil})
	if configurePolicy != nil {
		configurePolicy(definition)
	}
	raw, _ = json.Marshal(request)
	policyProof(t, op.call("POST", "/api/dreamecho/v1/performance-policies", string(raw), "actual_execution_policy_01"), 201)
	f := newAuthorExecutionFixture(t)
	f.scope = domain.Scope{TenantID: op.scope.TenantID, PrincipalID: op.scope.PrincipalID, Region: op.scope.Region}
	f.registration.Region = f.scope.Region
	handler := core.NewLocalSyntheticAuthorHandler()
	description := handler.Describe()
	f.registration.HandlerKey = description.HandlerKey
	f.registration.HandlerVersion = description.HandlerVersion
	f.registration.RecipeVersion = description.RecipeVersion
	f.registration.OfferKeys = []string{"ugc_text_standard_offer", "ugc_tags_standard_offer"}
	k, e := f.within(func(ctx context.Context) error {
		source, e := adapter.NewPerformancePolicyCatalogStore().GetCurrent(ctx, f.scope)
		if e != nil {
			return e
		}
		authority, e := adapter.NewStore().Authority(ctx, f.scope, true)
		if e != nil {
			return e
		}
		proof, e := op.config.Authority.Verify(ctx, f.scope, authority)
		if e != nil {
			return e
		}
		f.registration.AuthorityIdentityHash = proof.EvidenceHash
		f.registration.CanonicalConfigurationJSON, f.registration.ConfigurationHash, e = core.AuthorExecutionConfiguration(source, description, f.registration.Capabilities, f.registration.OfferKeys)
		return e
	})
	if k != platform.Committed || e != nil {
		t.Fatal("actual trusted configuration", k, e)
	}
	f.register()
	x := &actualAuthorExecution{f: f}
	x.http = realHTTPUsingRole(t, op.fixture, 19, identityDomain.Author, func(c *core.PublicCoreConfig) {
		configureRetailQuoteHTTP(t, c)
		configureAuthorGenerationHTTP(t, c)
		c.Content = content.NewService(contentDB.NewStore(), definitionDecoder.NewDecoder(loadHTTPValidator(t)))
		projection := content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), loadHTTPValidator(t))
		var e error
		x.service, e = core.NewAuthorExecutionService(core.AuthorExecutionServiceConfig{Coordinator: c.Coordinator, BaseUnitOfWork: adapter.NewUnitOfWork(f.manager), Store: f.store, Discovery: adapter.NewAuthorExecutionDiscovery(f.discovery), Commerce: c.PerformanceOperations, Content: c.GenerationSources, EditorProjection: projection, Validator: loadHTTPValidator(t), Handler: handler, ServiceKey: f.registration.ServiceKey, Region: f.scope.Region, RunnerID: typed("worker", t.Name()+"process"), LeaseDuration: 5 * time.Second})
		if e != nil {
			t.Fatal(e)
		}
		coordinator, e := core.NewAuthorGenerationCoordinator(core.AuthorGenerationCoordinatorConfig{Base: *c, Execution: x.service, EditorProjection: projection})
		if e != nil {
			t.Fatal(e)
		}
		c.AuthorGenerationAdmitter = coordinator
		c.AuthorGenerationCanceller = coordinator
		c.AuthorGenerationReadinessInspector = coordinator
		c.AuthorGenerationWriteUnitOfWork = observedHTTPUnitOfWork{composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(f.manager), c.Identity, time.Now), t}
		x.config = *c
	})
	x.accept, x.quote = authorGenerationSavedQuote(t, x.http)
	return x
}
func (x *actualAuthorExecution) admit(t *testing.T) {
	t.Helper()
	x.write = decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-operations", string(x.accept), "actual_execution_accept_03"), 202)
	body := x.write["admission"].(map[string]any)["body"].(map[string]any)
	op := body["operationId"].(string)
	k, e := x.f.within(func(ctx context.Context) error {
		var e error
		x.locator, e = x.f.store.LocateTask(ctx, x.f.scope, op)
		return e
	})
	if k != platform.Committed || e != nil {
		t.Fatal("durable accepted task", k, e)
	}
}
func (x *actualAuthorExecution) secondAdmission(t *testing.T) map[string]any {
	t.Helper()
	body := x.write["admission"].(map[string]any)["body"].(map[string]any)
	terms := body["quote"].(map[string]any)["terms"].(map[string]any)
	task := terms["task"].(map[string]any)
	taskCopy := map[string]any{}
	raw, _ := json.Marshal(task)
	_ = json.Unmarshal(raw, &taskCopy)
	input := map[string]any{"kind": "author_instruction", "instruction": "Different operation with its own actual governed INPUT.", "referenceSources": []any{}}
	canonical := performanceCanonical(t, input)
	taskCopy["inputHash"] = performanceHash(canonical)
	taskCopy["inputCanonicalBytes"] = len(canonical)
	quoteRequest := map[string]any{"ownerScopeHash": body["ownerScopeHash"], "catalogTag": terms["catalogTag"], "preferenceTag": terms["preferenceTag"], "entitlementRevision": terms["entitlement"].(map[string]any)["entitlementRevision"], "task": taskCopy}
	raw, _ = json.Marshal(quoteRequest)
	write := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "actual_execution_second_quote_06"), 201)
	quote := write["quote"].(map[string]any)
	metadata := quote["metadata"].(map[string]any)
	newTerms := quote["terms"].(map[string]any)
	accept := map[string]any{"ownerScopeHash": body["ownerScopeHash"], "acceptance": map[string]any{"kind": "performance_quote", "quoteId": metadata["quoteId"], "quoteTag": metadata["etag"], "priceVersion": newTerms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, newTerms["task"]))}, "input": input}
	raw, _ = json.Marshal(accept)
	return decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-operations", string(raw), "actual_execution_second_accept_07"), 202)
}

func TestAuthorExecutionActualHTTPAdmissionUsesDedicatedLoginAndDurableDiscovery(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	if x.http.login == x.f.registration.ExecutionLogin || x.http.login == x.f.registration.DiscoveryLogin || x.f.registration.ExecutionLogin == x.f.registration.DiscoveryLogin {
		t.Fatal("shared service credential")
	}
	k, e := x.f.within(func(ctx context.Context) error {
		task, e := x.f.store.ReadTask(ctx, x.locator)
		if e != nil {
			return e
		}
		if task.State != "PENDING" || task.LeaseEpoch != 0 || task.WorkerID != x.f.registration.WorkerID || task.WriterID != x.f.registration.WriterID || task.AssignedServiceLogin != x.f.registration.ExecutionLogin || task.AuthorityIdentityHash != x.f.registration.AuthorityIdentityHash || task.ContextCanonicalBytes == 0 || task.ContextCanonicalBytes > 1048576 {
			t.Fatal("unbound task", task)
		}
		return nil
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	tasks, e := adapter.NewAuthorExecutionDiscovery(x.f.discovery).Discover(context.Background(), 32)
	if e != nil || len(tasks) != 1 || tasks[0] != x.locator {
		t.Fatal("durable restart discovery", tasks, e)
	}
	var dispatch, usage, jobs int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&dispatch, &usage, &jobs); e != nil || dispatch+usage != 0 || jobs != 1 {
		t.Fatal("synthetic admission emitted external dispatch", dispatch, usage, jobs, e)
	}
}

func TestAuthorExecutionActualCancellationClosesTaskAndOneOriginalWithoutSessionImpersonation(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	receipt := x.write["receipt"].(map[string]any)
	raw, _ := json.Marshal(map[string]any{"ownerScopeHash": receipt["ownerScopeHash"], "admissionContentHash": receipt["admissionContentHash"], "expectedControlVersion": 1, "reason": "user_requested"})
	result := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-operations/"+x.locator.OperationID+"/cancellation-requests", string(raw), "actual_execution_cancel_04"), 200)
	if result["decision"] == nil {
		t.Fatal("missing immutable cancellation", result)
	}
	k, e := x.f.within(func(ctx context.Context) error {
		v, e := x.f.store.ReadTask(ctx, x.locator)
		if e != nil {
			return e
		}
		if v.State != "DONE" || v.TerminalHash == nil || v.LocalAuthorizationHash != nil || v.LocalCompletionHash != nil {
			t.Fatal("negative not atomic task closure", v)
		}
		return nil
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	var terminals, exclusions, events, holds int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND held_units<>0)`, x.f.scope.TenantID).Scan(&terminals, &exclusions, &events, &holds); e != nil || terminals != 1 || exclusions != 1 || events+holds != 0 {
		t.Fatal("negative duplicated or retained funding", terminals, exclusions, events, holds, e)
	}
}

func TestAuthorExecutionInactiveHistoricalServiceStillDiscoversAndClosesWithoutNewCapability(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	k, e := x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_operations.author_execution_services SET active=false,authorization_version=authorization_version+1 WHERE region=$1 AND service_key=$2 AND service_version=1`, x.f.scope.Region, x.f.registration.ServiceKey)
		return e
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	discovered, e := x.service.DiscoverPending(context.Background(), 32)
	if e != nil || len(discovered) != 1 || discovered[0] != x.locator {
		t.Fatal("inactive task orphaned", discovered, e)
	}
	result, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || result.Knowledge != domain.Committed || result.Disposition != "closed_negative" || result.Capability != nil || result.Task.State != "DONE" {
		t.Fatal("inactive service executed or stranded holds", result, e)
	}
}

func TestAuthorExecutionActualWorkerProjectionUsesExactAdmittedBaselineAndCurrentClaim(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	claim, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil || claim.Knowledge != domain.Committed {
		t.Fatal("actual durable claim", claim, e)
	}
	task := claim.Task
	lease := domain.AuthorExecutionLeaseFromTask(task)
	body := x.write["admission"].(map[string]any)["body"].(map[string]any)
	var ref content.GenerationSourceReference
	raw, _ := json.Marshal(body["inputSource"])
	if json.Unmarshal(raw, &ref) != nil {
		t.Fatal("inputref")
	}
	purpose := body["anchor"].(map[string]any)["purpose"].(map[string]any)
	editor := purpose["editor"].(map[string]any)
	q := content.AuthorEditorProjectionRequest{OwnInput: &ref, EditorKind: "character_asset", CharacterAssetID: editor["characterAssetId"].(string), Revision: uint64(editor["revision"].(float64)), ContentHash: editor["contentHash"].(string), ProjectionKind: "character_public_v1"}
	actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: task.Scope.TenantID, PrincipalID: task.Scope.PrincipalID, Region: task.Scope.Region}, Purpose: "worker_input", Worker: &content.GenerationWorkerWitness{OperationID: task.OperationID, ServiceLogin: task.AssignedServiceLogin, WorkerID: task.WorkerID, AssignmentID: task.AssignmentID, WriterID: task.WriterID, ControlVersion: task.ControlVersion, Fence: task.Fence, AuthorityGeneration: task.AuthorityGeneration, AuthorityEvidenceHash: task.WriterEvidenceHash}}
	projection := content.NewAuthorEditorProjectionService(contentDB.NewGenerationStore(), loadHTTPValidator(t))
	read := func(request content.AuthorEditorProjectionRequest) (content.AuthorEditorProjection, platform.CommitKnowledge, error) {
		var out content.AuthorEditorProjection
		k, e := x.f.within(func(ctx context.Context) error {
			if e := x.f.store.BindClaim(ctx, lease); e != nil {
				return e
			}
			var e error
			out, e = projection.Read(ctx, actor, request)
			return e
		})
		return out, k, e
	}
	value, k, e := read(q)
	if k != platform.Committed || e != nil || value.Source.CharacterAssetID != q.CharacterAssetID || value.CurrentGovernanceEpoch == 0 {
		t.Fatal("actual worker baseline unavailable", value, k, e)
	}
	second := x.secondAdmission(t)
	var foreignInput content.GenerationSourceReference
	raw, _ = json.Marshal(second["admission"].(map[string]any)["body"].(map[string]any)["inputSource"])
	_ = json.Unmarshal(raw, &foreignInput)
	crossOperation := q
	crossOperation.OwnInput = &foreignInput
	value, k, e = read(crossOperation)
	if k != platform.KnownNotCommitted || e == nil || len(value.CanonicalFieldsJSON) != 0 {
		t.Fatal("another actual operation INPUT authorized baseline", k, e)
	}
	forged := q
	wrong := ref
	wrong.SourceID = typed("gensource", t.Name()+"not_actual_input")
	forged.OwnInput = &wrong
	value, k, e = read(forged)
	if k != platform.KnownNotCommitted || e == nil || len(value.CanonicalFieldsJSON) != 0 {
		t.Fatal("invented own INPUT read baseline", k, e)
	}
	unselected := characterHTTPReceipt(t, x.http.call("POST", "/api/dreamecho/v1/character-assets", `{"definition":{"displayName":"Unselected actual baseline","publicDescription":"Private unselected saved text","tags":[],"extensions":[]}}`, "actual_execution_unselected_character_08"), 201)
	unselectedMeta := characterMeta(unselected)
	forged = q
	forged.CharacterAssetID = unselectedMeta["characterAssetId"].(string)
	forged.Revision = uint64(unselectedMeta["revision"].(float64))
	forged.ContentHash = unselectedMeta["contentHash"].(string)
	value, k, e = read(forged)
	if k != platform.KnownNotCommitted || e == nil || len(value.CanonicalFieldsJSON) != 0 {
		t.Fatal("unselected saved baseline read", k, e)
	}
	k, e = x.f.within(func(ctx context.Context) error {
		head, e := x.config.Characters.GetHead(ctx, actor.Scope, q.CharacterAssetID)
		if e != nil {
			return e
		}
		var definition map[string]any
		if json.Unmarshal(head.Snapshot.DefinitionJSON, &definition) != nil {
			t.Fatal("actual saved definition")
		}
		definition["publicDescription"] = "New current saved description, historical admitted revision stays exact."
		request, _ := json.Marshal(map[string]any{"definition": definition})
		_, e = x.config.Characters.Update(ctx, actor.Scope, content.CharacterUpdateCommand{OperationID: typed("operation", t.Name()+"newhead"), CharacterAssetID: q.CharacterAssetID, IdempotencyKey: "actual_execution_head_update_09", IfMatch: head.Snapshot.Metadata.ETag, RequestJSON: request, SessionEpoch: 19, AuthorizationVersion: 1})
		return e
	})
	if k != platform.Committed || e != nil {
		t.Fatal("actual newer saved head", k, e)
	}
	value, k, e = read(q)
	if k != platform.Committed || e != nil || value.Source.Revision != 1 {
		t.Fatal("new head invalidated available frozen original revision", value, k, e)
	}
	// A current AUTHOR may erase the saved version; the frozen worker reference
	// then becomes unavailable without an invented replacement or ancestor read.
	k, e = x.f.within(func(ctx context.Context) error {
		_, e := x.config.Characters.EraseVersion(ctx, actor.Scope, content.CharacterErasureCommand{CharacterAssetID: q.CharacterAssetID, Revision: q.Revision, ErasureID: typed("erasure", t.Name())})
		return e
	})
	if k != platform.Committed || e != nil {
		t.Fatal("actual saved erasure", k, e)
	}
	value, k, e = read(q)
	if k != platform.KnownNotCommitted || e == nil || len(value.CanonicalFieldsJSON) != 0 {
		t.Fatal("erased saved source resurrected", k, e)
	}
	if !errors.Is(e, content.ErrGenerationSourceErased) {
		t.Log("erasure conservatively rejected at full source closure", e)
	}
}

func TestAuthorExecutionActualSameAuthorityRestartAdvancesOnlyTaskClaim(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	first := x.worker(t, adapter.NewUnitOfWork(x.f.manager), typed("worker", t.Name()+"before_restart"), time.Second)
	claimed, e := first.Claim(context.Background(), x.locator)
	if e != nil || claimed.Capability == nil {
		t.Fatal("first durable claim", claimed, e)
	}
	if _, e = x.f.admin.Exec(context.Background(), `SELECT pg_sleep(1.05)`); e != nil {
		t.Fatal(e)
	}
	second := x.worker(t, adapter.NewUnitOfWork(x.f.manager), typed("worker", t.Name()+"after_restart"), 5*time.Second)
	next, e := second.Claim(context.Background(), x.locator)
	if e != nil || next.Capability == nil || next.Knowledge != domain.Committed {
		t.Fatal("same-authority restart", next, e)
	}
	a, b := claimed.Task, next.Task
	if b.LeaseEpoch != a.LeaseEpoch+1 || b.TaskVersion != a.TaskVersion+1 || a.ClaimID == b.ClaimID || a.RunnerID == b.RunnerID || a.WorkerID != b.WorkerID || a.AssignmentID != b.AssignmentID || a.WriterID != b.WriterID || a.WriterEvidenceHash != b.WriterEvidenceHash || a.AuthorityIdentityHash != b.AuthorityIdentityHash || a.Fence != b.Fence || a.ControlVersion != b.ControlVersion {
		t.Fatal("restart changed immutable0036 assignment", a, b)
	}
	k, e := x.f.within(func(ctx context.Context) error {
		return x.f.store.BindClaim(ctx, domain.AuthorExecutionLeaseFromTask(a))
	})
	if k != platform.KnownNotCommitted || e == nil {
		t.Fatal("retired claim regained body/compute capability", k, e)
	}
	var handoffs, terminals int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1 AND exclusion_kind='CLAIM_HANDOFF'),(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&handoffs, &terminals); e != nil || handoffs != 1 || terminals != 0 {
		t.Fatal("handoff affected money or lost exclusion", handoffs, terminals, e)
	}
}

type authorExecutionCountedUOW struct {
	inner ports.UnitOfWork
	calls int
}

func (u *authorExecutionCountedUOW) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	return u.inner.Within(ctx, s, fn)
}
func TestAuthorExecutionActualLostClaimCommitReplyMintsNoCapabilityAndOnlyReadOnlyInspection(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	cfg := x.f.execution.Config().Copy()
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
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
	defer pool.Close()
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	observed := &authorExecutionCountedUOW{inner: adapter.NewUnitOfWork(manager)}
	worker := x.worker(t, observed, typed("worker", t.Name()+"uncertain"), 5*time.Second)
	result, e := worker.Claim(context.Background(), x.locator)
	if result.Knowledge != domain.Reconciling || result.Capability != nil || observed.calls != 1 {
		t.Fatal("unknown claim retried or minted execution", result, observed.calls, e)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual PostgreSQL COMMIT reply not dropped")
	}
	original, e := x.service.InspectClaim(context.Background(), x.locator, result.Task.ClaimID)
	if e != nil || !original.Located || original.Task == nil || original.Task.LeaseEpoch != 1 {
		t.Fatal("exact read-only claim original", original, e)
	}
	again, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || again.Disposition != "busy" || again.Capability != nil {
		t.Fatal("unknown prompted second purchase/claim", again, e)
	}
}

func TestAuthorExecutionActualConcurrentClaimsAndCancellationRespectOneOperationBarrier(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	first := x.worker(t, adapter.NewUnitOfWork(x.f.manager), typed("worker", t.Name()+"a"), 5*time.Second)
	second := x.worker(t, adapter.NewUnitOfWork(x.f.manager), typed("worker", t.Name()+"b"), 5*time.Second)
	start := make(chan struct{})
	type result struct {
		value core.AuthorExecutionClaimResult
		e     error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for _, worker := range []*core.AuthorExecutionService{first, second} {
		wg.Add(1)
		go func(worker *core.AuthorExecutionService) {
			defer wg.Done()
			<-start
			r, e := worker.Claim(context.Background(), x.locator)
			results <- result{r, e}
		}(worker)
	}
	close(start)
	wg.Wait()
	close(results)
	granted, busy := 0, 0
	var lease domain.AuthorExecutionLease
	for r := range results {
		if r.e != nil || r.value.Knowledge != domain.Committed {
			t.Fatal("concurrent operation barrier failed", r.value, r.e)
		}
		if r.value.Capability != nil {
			granted++
			lease = domain.AuthorExecutionLeaseFromTask(r.value.Task)
		} else if r.value.Disposition == "busy" {
			busy++
		}
	}
	if granted != 1 || busy != 1 {
		t.Fatal("more than one claim issued", granted, busy)
	}
	receipt := x.write["receipt"].(map[string]any)
	raw, _ := json.Marshal(map[string]any{"ownerScopeHash": receipt["ownerScopeHash"], "admissionContentHash": receipt["admissionContentHash"], "expectedControlVersion": 1, "reason": "user_requested"})
	decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-operations/"+x.locator.OperationID+"/cancellation-requests", string(raw), "actual_execution_cancel_live_05"), 200)
	k, e := x.f.within(func(ctx context.Context) error { return x.f.store.BindClaim(ctx, lease) })
	if k != platform.KnownNotCommitted || e == nil {
		t.Fatal("cancelled live lease regained capability", k, e)
	}
}

func TestAuthorExecutionLocalAuthorizationCannotCommitWithoutAtomicResultFundsAndDone(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	claim, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal(claim, e)
	}
	lease := domain.AuthorExecutionLeaseFromTask(claim.Task)
	accepted := false
	k, e := x.f.within(func(ctx context.Context) error {
		if e := x.f.store.BindClaim(ctx, lease); e != nil {
			return e
		}
		if e := x.f.store.AppendLocalEvent(ctx, domain.AuthorExecutionLocalEvent{Lease: lease, EventID: typed("event", t.Name()), Kind: "LOCAL_AUTHORIZED", BindingHash: digest("actual fixture local authority binding"), ContextHash: claim.Task.ContextHash, ContextCanonicalBytes: claim.Task.ContextCanonicalBytes}); e != nil {
			return e
		}
		accepted = true
		return nil
	})
	if !accepted || k != platform.KnownNotCommitted || e == nil {
		t.Fatal("partial local execution marker committed", accepted, k, e)
	}
	var events, terminals int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&events, &terminals); e != nil || events+terminals != 0 {
		t.Fatal("failed closure retained partial state", events, terminals, e)
	}
}

func TestAuthorExecutionActualLocalPositiveClosesResultMoneyQuotaAndJobExactlyOnce(t *testing.T) {
	for _, price := range []string{"0", "7"} {
		t.Run("retail_"+price, func(t *testing.T) {
			x := newActualAuthorExecutionPrice(t, price)
			if price == "7" {
				k, e := x.f.within(func(ctx context.Context) error {
					_, e := commerceDB.New().SeedDevelopmentCredits(ctx, commerce.Scope{TenantID: x.f.scope.TenantID, PrincipalID: x.f.scope.PrincipalID, Region: x.f.scope.Region}, "CREDIT", "explicit-owned-author-execution-paid-fixture", 100)
					return e
				})
				if k != platform.Committed || e != nil {
					t.Fatal("trusted disposable fixture seed", k, e)
				}
			}
			x.admit(t)
			claim, e := x.service.Claim(context.Background(), x.locator)
			if e != nil || claim.Capability == nil {
				t.Fatal(claim, e)
			}
			result, e := x.service.ExecuteLocal(context.Background(), claim.Capability)
			if e != nil || result.Knowledge != domain.Committed || result.Task.State != "DONE" || result.Terminal == nil {
				t.Fatal("actual local result/prepare/terminal transaction", result, e)
			}
			again, e := x.service.ExecuteLocal(context.Background(), claim.Capability)
			if e == nil || again.Terminal != nil {
				t.Fatal("one-shot execution reused", again, e)
			}
			var terminals, events, sources, allocations, ledger, accounts int
			var captured, held string
			if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND hard_used=1 AND hard_reserved=0),(SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.accounts WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&terminals, &events, &sources, &allocations, &ledger, &accounts, &captured, &held); e != nil || terminals != 1 || events != 2 || sources != 2 || allocations != 2 || captured != price || held != "0" {
				t.Fatal("positive not exactly one atomic closure", terminals, events, sources, allocations, ledger, accounts, captured, held, e)
			}
			if price == "0" && (accounts != 0 || ledger != 0) {
				t.Fatal("zero local execution invented wallet or zero ledger", accounts, ledger)
			}
			if price == "7" && ledger != 2 {
				t.Fatal("paid local execution did not post once beyond trusted seed", ledger)
			}
			current := decodeContentHTTP(t, x.http.call("GET", "/api/dreamecho/v1/authoring-performance-operations/"+x.locator.OperationID, "", ""), 200)
			if current["body"].(map[string]any)["status"] != "committed" {
				t.Fatal("current original not committed", current)
			}
			var terminal map[string]any
			if json.Unmarshal(result.Terminal.Body, &terminal) != nil {
				t.Fatal("terminal body")
			}
			generated := terminal["result"].(map[string]any)
			receipt := x.write["receipt"].(map[string]any)
			query, _ := json.Marshal(map[string]any{"ownerScopeHash": receipt["ownerScopeHash"], "operationId": x.locator.OperationID, "admissionContentHash": receipt["admissionContentHash"], "terminalContentHash": result.Terminal.Metadata.ContentHash, "resultId": generated["resultId"], "resultContentHash": generated["contentHash"]})
			delivered := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-result-body-read-queries", string(query), ""), 200)
			if delivered["payload"].(map[string]any)["kind"] != "text" {
				t.Fatal("governed local candidate unavailable", delivered)
			}
		})
	}
}

func TestAuthorExecutionActualPositiveAfterUserRevocationHasNoFrontendSessionGate(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	if _, e := x.f.admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, x.f.scope.TenantID, x.f.scope.PrincipalID, x.f.scope.Region); e != nil {
		t.Fatal(e)
	}
	claim, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal("durable worker incorrectly required AUTHOR session", claim, e)
	}
	result, e := x.service.ExecuteLocal(context.Background(), claim.Capability)
	if e != nil || result.Knowledge != domain.Committed || result.Terminal == nil {
		t.Fatal("worker terminal required revoked frontend session", result, e)
	}
	if response := x.http.call("GET", "/api/dreamecho/v1/authoring-performance-operations/"+x.locator.OperationID, "", ""); response.Code != 401 {
		t.Fatal("revoked public actor read original", response.Code)
	}
}

func TestAuthorExecutionActualPositiveCommitReplyLossRetainsOneCaptureAndExplicitOriginal(t *testing.T) {
	x := newActualAuthorExecutionPrice(t, "7")
	k, e := x.f.within(func(ctx context.Context) error {
		_, e := commerceDB.New().SeedDevelopmentCredits(ctx, commerce.Scope{TenantID: x.f.scope.TenantID, PrincipalID: x.f.scope.PrincipalID, Region: x.f.scope.Region}, "CREDIT", "explicit-owned-local-unknown-fixture", 100)
		return e
	})
	if k != platform.Committed || e != nil {
		t.Fatal(k, e)
	}
	x.admit(t)
	nth := &retailNthUOW{inner: adapter.NewUnitOfWork(x.f.manager)}
	worker := x.worker(t, nth, typed("worker", t.Name()+"uncertain_positive"), 5*time.Second)
	claim, e := worker.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal(claim, e)
	}
	cfg := x.f.execution.Config().Copy()
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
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
	defer pool.Close()
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	nth.calls, nth.target, nth.override = 0, 1, adapter.NewUnitOfWork(manager)
	result, e := worker.ExecuteLocal(context.Background(), claim.Capability)
	if result.Knowledge != domain.Reconciling || result.Terminal != nil || result.Task.TaskID != "" || nth.calls != 1 {
		t.Fatal("unknown positive exposed body/probed/retried", result, nth.calls, e)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual positive COMMIT reply not dropped")
	}
	_, e = worker.ExecuteLocal(context.Background(), claim.Capability)
	if e == nil || nth.calls != 1 {
		t.Fatal("unknown positive automatically executed again", nth.calls, e)
	}
	original, e := x.service.InspectClaim(context.Background(), x.locator, claim.Task.ClaimID)
	if e != nil || !original.Located || original.Task == nil || original.Task.State != "DONE" {
		t.Fatal("explicit original lost committed task", original, e)
	}
	var ledger, terminals int
	var captured, held string
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&ledger, &terminals, &captured, &held); e != nil || ledger != 2 || terminals != 1 || captured != "7" || held != "0" {
		t.Fatal("unknown knowledge altered original capture", ledger, terminals, captured, held, e)
	}
}

func TestAuthorExecutionActualConcurrentLocalExecutionAndCancellationHaveOneTerminal(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	claim, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal(claim, e)
	}
	receipt := x.write["receipt"].(map[string]any)
	raw, _ := json.Marshal(map[string]any{"ownerScopeHash": receipt["ownerScopeHash"], "admissionContentHash": receipt["admissionContentHash"], "expectedControlVersion": 1, "reason": "user_requested"})
	start := make(chan struct{})
	finished := make(chan error, 1)
	cancelled := make(chan int, 1)
	go func() { <-start; _, e := x.service.ExecuteLocal(context.Background(), claim.Capability); finished <- e }()
	go func() {
		<-start
		response := x.http.call("POST", "/api/dreamecho/v1/authoring-performance-operations/"+x.locator.OperationID+"/cancellation-requests", string(raw), "actual_execution_race_cancel_10")
		cancelled <- response.Code
	}()
	close(start)
	for range 2 {
		select {
		case <-finished:
		case status := <-cancelled:
			if status != 200 {
				t.Fatal("concurrent cancellation did not resolve exact original", status)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("operation/task/governance lock order did not finish")
		}
	}
	var terminals, done int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1 AND state='DONE')`, x.f.scope.TenantID).Scan(&terminals, &done); e != nil || terminals != 1 || done != 1 {
		t.Fatal("concurrent operation split terminal/job closure", terminals, done, e)
	}
}

func TestAuthorExecutionActualWorldSynopsisAndCharacterTagsUseTheirOwnSavedProjection(t *testing.T) {
	for _, kind := range []string{"world_synopsis", "character_tags"} {
		t.Run(kind, func(t *testing.T) {
			x := newActualAuthorExecution(t)
			terms := x.quote["quote"].(map[string]any)["terms"].(map[string]any)
			raw, _ := json.Marshal(terms["task"])
			task := map[string]any{}
			_ = json.Unmarshal(raw, &task)
			if kind == "world_synopsis" {
				story, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/D1DevelopmentStory.json"))
				if e != nil {
					t.Fatal(e)
				}
				body, _ := json.Marshal(map[string]any{"definition": json.RawMessage(story), "locale": "en"})
				saved := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/content-packages", string(body), "actual_execution_world_saved_11"), 201)
				task["purpose"] = map[string]any{"kind": "account_generation", "editor": map[string]any{"kind": "world_draft", "packageId": saved["packageId"], "revision": 1, "contentHash": saved["contentHash"], "editorDraftKey": "actual_world_synopsis_editor", "editGeneration": 0}, "locale": "en"}
			} else {
				task["selection"] = map[string]any{"capability": "ugc_tags", "modeKey": nil, "offerKey": "ugc_tags_standard_offer"}
				task["parameters"] = map[string]any{"kind": "tags", "maxOutputTokens": 1024, "maxTags": 3, "maxTagCharacters": 40}
			}
			request := map[string]any{"ownerScopeHash": terms["ownerScopeHash"], "catalogTag": terms["catalogTag"], "preferenceTag": terms["preferenceTag"], "entitlementRevision": terms["entitlement"].(map[string]any)["entitlementRevision"], "task": task}
			raw, _ = json.Marshal(request)
			quoteWrite := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "actual_execution_selected_quote_12"), 201)
			quote := quoteWrite["quote"].(map[string]any)
			metadata := quote["metadata"].(map[string]any)
			newTerms := quote["terms"].(map[string]any)
			accept := map[string]any{}
			_ = json.Unmarshal(x.accept, &accept)
			accept["acceptance"] = map[string]any{"kind": "performance_quote", "quoteId": metadata["quoteId"], "quoteTag": metadata["etag"], "priceVersion": newTerms["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, newTerms["task"]))}
			x.accept, _ = json.Marshal(accept)
			x.admit(t)
			claim, e := x.service.Claim(context.Background(), x.locator)
			if e != nil || claim.Capability == nil {
				t.Fatal(claim, e)
			}
			result, e := x.service.ExecuteLocal(context.Background(), claim.Capability)
			if e != nil || result.Knowledge != domain.Committed || result.Terminal == nil {
				t.Fatal("selected saved field could not execute", result, e)
			}
			var terminal map[string]any
			_ = json.Unmarshal(result.Terminal.Body, &terminal)
			generated := terminal["result"].(map[string]any)
			expected := "text"
			if kind == "character_tags" {
				expected = "tags"
			}
			if generated["kind"] != expected {
				t.Fatal("capability result mismatch", generated)
			}
		})
	}
}
