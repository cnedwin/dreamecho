package facade

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"dreamecho.local/core/platform/wire"
)

// Controlled ports establish orchestration only, never PostgreSQL/authority or
// commit evidence. The separately owned integration suite uses actual storage.
type routingServiceUOW struct {
	knowledge domain.Knowledge
	calls     int
	before    func()
	tailError error
}

func (u *routingServiceUOW) Within(ctx context.Context, _ domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	if u.before != nil {
		u.before()
	}
	e := fn(ctx)
	if e != nil {
		return domain.KnownNotCommitted, e
	}
	return u.knowledge, u.tailError
}

type routingServiceStore struct {
	ports.PerformanceRoutingStore
	now                       time.Time
	original                  domain.RoutingAttemptOriginalResult
	locked                    domain.LockedRoutingOperation
	candidates                domain.LockedRoutingCandidates
	stored                    domain.StoredRoutingAttempt
	current                   domain.RoutingAttemptCurrent
	receipt                   domain.RoutingExecutionEvidenceReceipt
	health                    domain.RoutingHealthRecord
	calls                     []string
	inspectCount, appendCount int
	afterLock                 bool
}

func (p *routingServiceStore) ReadRoutingClock(context.Context) (time.Time, error) {
	p.calls = append(p.calls, "clock")
	return p.now, nil
}
func (p *routingServiceStore) InspectRoutingAttemptOriginal(context.Context, domain.RoutingOriginalAuthority, domain.RoutingAttemptOriginalQuery) (domain.RoutingAttemptOriginalResult, error) {
	p.inspectCount++
	p.calls = append(p.calls, "original")
	if p.afterLock && p.inspectCount == 1 {
		return domain.RoutingAttemptOriginalResult{Kind: "not_located"}, nil
	}
	return domain.CloneRoutingAttemptOriginalResult(p.original), nil
}
func (p *routingServiceStore) LockRoutingAttemptPrefix(context.Context, domain.RoutingAdmissionAuthority) (domain.LockedRoutingOperation, error) {
	p.calls = append(p.calls, "prefix")
	return domain.CloneLockedRoutingOperation(p.locked), nil
}
func (p *routingServiceStore) ReadLockedRoutingCandidates(context.Context, domain.RoutingAdmissionAuthority, domain.RoutingFrozenSelection, domain.RoutingHealthLockSet) (domain.LockedRoutingCandidates, error) {
	p.calls = append(p.calls, "candidates")
	return domain.CloneLockedRoutingCandidates(p.candidates), nil
}
func (p *routingServiceStore) AppendRoutingAttempt(context.Context, domain.PreparedRoutingAttempt) (domain.StoredRoutingAttempt, error) {
	p.appendCount++
	p.calls = append(p.calls, "append")
	return domain.CloneStoredRoutingAttempt(p.stored), nil
}
func (p *routingServiceStore) ReadRoutingAttemptCurrent(context.Context, domain.RoutingOriginalAuthority, domain.RoutingAttemptOriginalQuery) (domain.RoutingAttemptCurrent, error) {
	p.calls = append(p.calls, "current")
	return domain.CloneRoutingAttemptCurrent(p.current), nil
}
func (p *routingServiceStore) AppendRoutingExecutionEvidence(context.Context, domain.PreparedRoutingEvidence) (domain.RoutingExecutionEvidenceReceipt, error) {
	p.calls = append(p.calls, "evidence")
	return domain.CloneRoutingExecutionEvidenceReceipt(p.receipt), nil
}
func (p *routingServiceStore) AppendRoutingHealthEvent(context.Context, domain.PreparedRoutingHealthEvent) (domain.RoutingHealthRecord, error) {
	p.calls = append(p.calls, "health")
	return domain.CloneRoutingHealthRecord(p.health), nil
}

type routingServiceAuthority struct {
	value domain.Authority
	calls int
}

func (p *routingServiceAuthority) Authority(context.Context, domain.Scope, bool) (domain.Authority, error) {
	p.calls++
	return p.value, nil
}

type routingServiceTasks struct {
	value domain.AuthorExecutionTask
	calls int
}

func (p *routingServiceTasks) LocateTask(context.Context, domain.Scope, string) (domain.AuthorExecutionLocator, error) {
	p.calls++
	return p.value.AuthorExecutionLocator, nil
}
func (p *routingServiceTasks) ReadTask(context.Context, domain.AuthorExecutionLocator) (domain.AuthorExecutionTask, error) {
	p.calls++
	return domain.CloneAuthorExecutionTask(p.value), nil
}

type routingServiceCommerce struct {
	value commerce.StoredPerformanceOperationState
	calls int
}

func (p *routingServiceCommerce) ReadWorkerCurrent(context.Context, commerce.PerformanceTerminalActor, string) (commerce.StoredPerformanceOperationState, error) {
	p.calls++
	return p.value, nil
}

type routingServiceFixture struct {
	s         *PerformanceRoutingService
	store     *routingServiceStore
	uow       *routingServiceUOW
	authority *routingServiceAuthority
	verifier  *authorAdmissionVerifier
	tasks     *routingServiceTasks
	commerce  *routingServiceCommerce
	actual    domain.RoutingOriginalAuthority
	request   domain.RoutingAdmissionRequest
	raw       []byte
	query     domain.RoutingAttemptOriginalQuery
}

func routingServiceLoad[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	if e := json.Unmarshal(routingCodecFixture(t, name), &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func routingServiceSetup(t *testing.T, k domain.Knowledge) *routingServiceFixture {
	t.Helper()
	r := routingServiceLoad[domain.RoutingAdmissionRequest](t, "RoutingAdmissionRequestV1")
	o := routingServiceLoad[domain.RoutingAttempt](t, "RoutingAttemptV1")
	now, _ := domain.ParseRoutingTimestamp(r.FrozenSelection.OriginalStartedAt)
	now = now.Add(time.Second)
	p := &routingServiceStore{now: now, original: domain.RoutingAttemptOriginalResult{Kind: "located", Original: &o}, current: routingServiceLoad[domain.RoutingAttemptCurrent](t, "RoutingAttemptCurrentV1")}
	a := &routingServiceAuthority{}
	v := &authorAdmissionVerifier{}
	tasks := &routingServiceTasks{}
	c := &routingServiceCommerce{}
	u := &routingServiceUOW{knowledge: k}
	cfg := PerformanceRoutingServiceConfig{BaseUnitOfWork: u, Store: p, AuthorityStore: a, AuthorityVerifier: v, Commerce: c, AuthorTasks: tasks, Validator: routingCodecValidator(t), FixtureFactory: NewDevelopmentRoutingFixtureFactory()}
	s, e := NewPerformanceRoutingService(cfg)
	if e != nil {
		t.Fatal(e)
	}
	raw := routingCodecJSON(t, r)
	decoded, e := NewRoutingCodec(routingCodecValidator(t)).DecodeAdmission(raw)
	if e != nil {
		t.Fatal(e)
	}
	q := domain.RoutingAttemptOriginalQuery{SchemaVersion: "1", OwnerScopeHash: r.Anchor.OwnerScopeHash, OperationID: r.Anchor.OperationID, CommandIdempotencyKey: r.CommandIdempotencyKey, AttemptID: r.AttemptID, RequestFingerprint: decoded.RequestFingerprint}
	return &routingServiceFixture{s: s, store: p, uow: u, authority: a, verifier: v, tasks: tasks, commerce: c, actual: domain.RoutingOriginalAuthority{Scope: r.Scope, Anchor: r.Anchor, Authority: r.ExpectedAuthority}, request: r, raw: raw, query: q}
}
func TestRoutingServiceNilAndTypedNilDependenciesFailClosed(t *testing.T) {
	f := routingServiceSetup(t, domain.Committed)
	for _, change := range []func(*PerformanceRoutingServiceConfig){func(c *PerformanceRoutingServiceConfig) { c.BaseUnitOfWork = nil }, func(c *PerformanceRoutingServiceConfig) { var v *routingServiceStore; c.Store = v }, func(c *PerformanceRoutingServiceConfig) { var v *routingServiceAuthority; c.AuthorityStore = v }, func(c *PerformanceRoutingServiceConfig) { var v *routingServiceTasks; c.AuthorTasks = v }, func(c *PerformanceRoutingServiceConfig) { var v *routingServiceCommerce; c.Commerce = v }, func(c *PerformanceRoutingServiceConfig) { var v *wire.Validator; c.Validator = v }} {
		c := f.s.config
		change(&c)
		if _, e := NewPerformanceRoutingService(c); !errors.Is(e, domain.ErrRoutingNotConfigured) {
			t.Fatalf("nil dependency: %v", e)
		}
	}
	if f.uow.calls != 0 {
		t.Fatal("constructor performed I/O")
	}
}
func TestRoutingServiceDecodePrecedesUOWAndOriginalIgnoresCurrentWriter(t *testing.T) {
	f := routingServiceSetup(t, domain.Committed)
	if _, e := f.s.Admit(context.Background(), f.actual, []byte(`{"unknown":true}`)); e == nil || f.uow.calls != 0 {
		t.Fatal("invalid raw opened UOW")
	}
	f.actual.Authority.OperationFence++
	f.actual.Authority.WriterID = "de_writer_" + strings.Repeat("1", 26)
	f.uow.before = func() {
		for i := range f.raw {
			f.raw[i] = 'x'
		}
	}
	out, e := f.s.Admit(context.Background(), f.actual, f.raw)
	if e != nil || out.Original == nil || out.Knowledge != domain.Committed || out.CreatedInThisTransaction || f.authority.calls != 0 || f.verifier.calls != 0 || f.tasks.calls != 0 || f.commerce.calls != 0 || f.store.appendCount != 0 {
		t.Fatalf("original became fresh authority: %+v %v", out, e)
	}
	if out.Original.Body.Binding.Authority == f.actual.Authority {
		t.Fatal("replay rewrote original authority")
	}
}
func TestRoutingServiceUnknownOriginalWithholdsBodyAndNeverProbes(t *testing.T) {
	f := routingServiceSetup(t, domain.Reconciling)
	out, e := f.s.Admit(context.Background(), f.actual, f.raw)
	if !errors.Is(e, ErrReconciliationRequired) || out.Knowledge != domain.Reconciling || out.Original != nil || out.CreatedInThisTransaction || f.uow.calls != 1 || f.store.inspectCount != 1 {
		t.Fatalf("unknown leaked/probed %+v %v", out, e)
	}
}
func TestRoutingServiceReadOriginalAndCurrentHaveNoFreshDependencies(t *testing.T) {
	f := routingServiceSetup(t, domain.Committed)
	f.actual.Authority = domain.RoutingAuthorityWitness{}
	o, e := f.s.InspectOriginal(context.Background(), f.actual, f.query)
	if e != nil || o.Result == nil || o.Result.Kind != "located" {
		t.Fatal(e)
	}
	c, e := f.s.ReadCurrent(context.Background(), f.actual, f.query)
	if e != nil || c.Current == nil || c.Current.Cost.State != "unknown" {
		t.Fatal(e)
	}
	if f.authority.calls+f.verifier.calls+f.tasks.calls+f.commerce.calls != 0 {
		t.Fatal("readonly invoked fresh dependencies")
	}
}
func TestRoutingServiceReadUnknownAndMalformedCurrentStayBodyless(t *testing.T) {
	f := routingServiceSetup(t, domain.Reconciling)
	o, e := f.s.InspectOriginal(context.Background(), f.actual, f.query)
	if !errors.Is(e, ErrReconciliationRequired) || o.Result != nil || f.uow.calls != 1 {
		t.Fatal("unknown read escaped", e)
	}
	f = routingServiceSetup(t, domain.Committed)
	f.store.current.Cost.State = "known"
	x := "0"
	f.store.current.Cost.ActualUnits = &x
	f.store.current.Cost.FinalityReceiptHash = &x
	c, e := f.s.ReadCurrent(context.Background(), f.actual, f.query)
	if e == nil || c.Current != nil {
		t.Fatal("invented supplier cost accepted")
	}
}
func TestRoutingFixtureFactoryIsClosedAndServiceHasNoSenderOrToken(t *testing.T) {
	f := routingServiceSetup(t, domain.Committed)
	d := f.s.config.FixtureFactory.Describe()
	if d.AdapterKey != "dreamecho_routing_protocol_fixture_v1" || d.AdapterVersion != "sha256:9c0adc5f4a3666910cecb3ab26be47cf3040fc8a1f5c6bbfd6456adf88f5e6f9" {
		t.Fatal("descriptor drift")
	}
	_, e := f.s.RecordFixtureEvidence(context.Background(), f.actual, RoutingFixtureEvidenceCommand{OriginalQuery: f.query, EvidenceID: "de_operation_" + strings.Repeat("1", 26), EventID: "de_operation_" + strings.Repeat("2", 26), Scenario: "executed|unknown"})
	if e == nil || f.uow.calls != 0 {
		t.Fatal("unknown fixture opened UOW")
	}
	for _, v := range []any{RoutingAdmissionOutcome{}, RoutingFixtureEvidenceOutcome{}, PerformanceRoutingServiceConfig{}} {
		typ := reflect.TypeOf(v)
		for i := 0; i < typ.NumField(); i++ {
			n := strings.ToLower(typ.Field(i).Name)
			if strings.Contains(n, "token") || strings.Contains(n, "capability") || strings.Contains(n, "sender") {
				t.Fatal("misleading execution capability exposed")
			}
		}
	}
}

func routingServiceFresh(t *testing.T, k domain.Knowledge) *routingServiceFixture {
	t.Helper()
	f := routingServiceSetup(t, k)
	r := &f.request
	sel := &r.FrozenSelection
	desc := f.s.config.FixtureFactory.Describe()
	for i := range sel.OrderedModels {
		sel.OrderedModels[i].Deployment.AdapterKey = desc.AdapterKey
		sel.OrderedModels[i].Deployment.AdapterVersion = desc.AdapterVersion
	}
	offer := domain.PerformanceOfferV1{Key: sel.OfferKey, Capability: domain.PerformanceCapabilityKey(sel.Capability), RouteKey: sel.Route.Key, Enabled: true, UserSelectable: true, Label: sel.OrderedModels[0].Model.Label, RequiredModeKeys: []domain.ExperienceModeKey{}, QuotaPolicyKeys: []string{}, FixedDiamondUnits: "0"}
	models := []domain.PerformanceModelV1{}
	for _, m := range sel.OrderedModels {
		models = append(models, m.Model)
	}
	meta := domain.PerformancePolicyMetadata{PolicyID: sel.SourcePolicy.PolicyID, Revision: sel.SourcePolicy.Revision, ContentHash: sel.SourcePolicy.ContentHash, PublishedBy: r.Scope.PrincipalID, PublishedAt: f.store.now.Add(-time.Hour)}
	meta.ETag = domain.PerformancePolicyETag(meta)
	config, e := routingJSON(map[string]any{"schemaVersion": "1", "kind": "dreamecho.author.execution.local_configuration.v1", "sourcePolicy": meta, "handler": NewLocalSyntheticAuthorHandler().Describe(), "offers": []any{map[string]any{"offer": offer, "route": sel.Route, "models": models}}})
	if e != nil {
		t.Fatal(e)
	}
	// The stored helper uses the exact real configuration handler field names.
	var object map[string]any
	_ = json.Unmarshal(config, &object)
	d := NewLocalSyntheticAuthorHandler().Describe()
	object["handler"] = map[string]any{"handlerKey": d.HandlerKey, "handlerVersion": d.HandlerVersion, "recipeVersion": d.RecipeVersion}
	config, e = routingJSON(object)
	if e != nil {
		t.Fatal(e)
	}
	sel.ConfigurationHash = domain.PerformancePolicyRawHash(config)
	f.raw = routingCodecJSON(t, *r)
	decoded, e := f.s.codec.DecodeAdmission(f.raw)
	if e != nil {
		t.Fatal(e)
	}
	f.query.RequestFingerprint = decoded.RequestFingerprint
	f.actual = domain.RoutingOriginalAuthority{Scope: r.Scope, Anchor: r.Anchor, Authority: r.ExpectedAuthority}
	a := r.ExpectedAuthority
	f.authority.value = domain.Authority{Ready: true, OldWriterFenced: true, Generation: a.AuthorityGeneration, ProofHash: a.WriterEvidenceHash, HistoryScopeHash: a.WriterEvidenceHash, DispatchBudgetScopeHash: a.WriterEvidenceHash, ProofExpiresAt: f.store.now.Add(time.Hour)}
	f.verifier.value = domain.AuthorityEvidence{Generation: a.AuthorityGeneration, EvidenceHash: a.WriterEvidenceHash, HistoryVerified: true}
	f.store.original = domain.RoutingAttemptOriginalResult{Kind: "not_located"}
	f.store.locked = domain.LockedRoutingOperation{Original: domain.RoutingAttemptOriginalResult{Kind: "not_located"}, Anchor: r.Anchor, Authority: a, Budget: domain.RoutingBudgetSnapshot{NormalLimit: 4, ExtraLimit: 1, BudgetVersion: "sha256:" + strings.Repeat("a", 64)}}
	f.store.locked.Budget.BudgetVersion, _ = canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.operations.routing_budget.v1", "anchor": r.Anchor, "normalLimit": 4, "extraLimit": 1, "normalUsed": 0, "extraUsed": 0}))
	f.store.candidates = domain.LockedRoutingCandidates{Candidates: []domain.LockedRoutingCandidate{}, ClockAt: f.store.now}
	for _, m := range sel.OrderedModels {
		h := domain.RoutingHealthRecord{Identity: m.Deployment.Identity, Revision: 1, CircuitGeneration: 1, EvaluatedAt: sel.OriginalStartedAt, State: "closed", FailureSamples: []domain.RoutingFailureSample{}}
		f.store.candidates.Candidates = append(f.store.candidates.Candidates, domain.LockedRoutingCandidate{Deployment: m.Deployment, Health: h})
	}
	loc := domain.AuthorExecutionLocator{Scope: routingScope(f.actual), OperationID: r.Anchor.OperationID, TaskID: "de_job_" + strings.Repeat("0", 26)}
	f.tasks.value = domain.AuthorExecutionTask{AuthorExecutionLocator: loc, AdmissionHash: r.Anchor.AdmissionContentHash, AdmissionRequestFingerprint: r.Anchor.AdmissionRequestFingerprint, ContextHash: sel.ContextHash, ContextCanonicalBytes: sel.ContextCanonicalBytes, ConfigurationHash: sel.ConfigurationHash, CanonicalConfigurationJSON: config, WorkerID: a.WorkerID, AssignmentID: a.AssignmentID, WriterID: a.WriterID, AssignedServiceLogin: a.AssignedServiceLogin, AuthorityGeneration: a.AuthorityGeneration, WriterEvidenceHash: a.WriterEvidenceHash, AuthorityIdentityHash: a.WriterEvidenceHash}
	f.tasks.value.HandlerVersion = d.HandlerVersion
	f.tasks.value.RecipeVersion = d.RecipeVersion
	c := &f.commerce.value
	c.Control = commerce.PerformanceControlWitness{OperationID: r.Anchor.OperationID, WorkerID: a.WorkerID, AssignmentID: a.AssignmentID, WriterID: a.WriterID, AssignedServiceLogin: a.AssignedServiceLogin, ControlVersion: a.OperationControlVersion, Fence: a.OperationFence, AuthorityGeneration: a.AuthorityGeneration, WriterEvidenceHash: a.WriterEvidenceHash, ExecutionDeadlineAt: sel.OriginalDeadlineAt, Status: "accepted"}
	adm := &c.Admission
	adm.AdmissionHash = r.Anchor.AdmissionContentHash
	adm.BindingHash = r.Anchor.AdmissionRequestFingerprint
	adm.Approved.Readiness.ConfigurationHash = sel.ConfigurationHash
	adm.Approved.Input.DependencyManifestHash = sel.ManifestHash
	adm.Approved.Source.SourcePolicy.PolicyID = sel.SourcePolicy.PolicyID
	adm.Approved.Source.SourcePolicy.Revision = sel.SourcePolicy.Revision
	adm.Approved.Source.SourcePolicy.ContentHash = sel.SourcePolicy.ContentHash
	b := &adm.Write.Admission.Body
	b.OperationID = r.Anchor.OperationID
	b.OwnerScopeHash = r.Anchor.OwnerScopeHash
	b.InputSource = commerce.PerformanceGenerationSourceReference(r.Anchor.InputSource)
	b.AcceptedAt = sel.OriginalStartedAt
	b.Binding.Task.Selection.Capability = string(sel.Capability)
	b.Binding.Task.Selection.OfferKey = sel.OfferKey
	b.Binding.Task.InputHash = sel.InputHash
	f.tasks.value.TaskHash, _ = canonicalHash(mustPolicyJSON(b.Binding.Task))
	o := routingServiceLoad[domain.RoutingAttempt](t, "RoutingAttemptV1")
	o.Body.Binding.Scope = r.Scope
	o.Body.Binding.Anchor = r.Anchor
	o.Body.Binding.Authority = a
	o.Body.Binding.SelectedDeployment = sel.OrderedModels[0].Deployment
	o.Body.Binding.SelectedModelKey = sel.OrderedModels[0].Model.Key
	o.Body.Binding.RequestFingerprint = decoded.RequestFingerprint
	o.Body.Binding.FrozenSelectionHash, _ = canonicalHash(mustPolicyJSON(*sel))
	o.Body.ConsumedAt = f.store.now.Format(time.RFC3339Nano)
	o.Body.BudgetAfterConsume.NormalUsed = 1
	budget := &o.Body.BudgetAfterConsume
	budget.BudgetVersion, _ = canonicalHash(mustPolicyJSON(map[string]any{"kind": "dreamecho.operations.routing_budget.v1", "anchor": r.Anchor, "normalLimit": budget.NormalLimit, "extraLimit": budget.ExtraLimit, "normalUsed": budget.NormalUsed, "extraUsed": budget.ExtraUsed}))
	o.ContentHash, _ = canonicalHash(mustPolicyJSON(map[string]any{"kind": routingOriginalHashKind, "body": o.Body}))
	raw, e := routingJSON(o)
	if e != nil {
		t.Fatal(e)
	}
	f.store.stored = domain.StoredRoutingAttempt{Original: o, CanonicalOriginalJSON: raw, CreatedInThisTransaction: true}
	return f
}
func TestRoutingServiceFreshAdmissionBindsStoredInputsAndOnlyAppendsOnce(t *testing.T) {
	f := routingServiceFresh(t, domain.Committed)
	out, e := f.s.Admit(context.Background(), f.actual, f.raw)
	if e != nil || out.Original == nil || !out.CreatedInThisTransaction || f.store.appendCount != 1 || f.uow.calls != 1 || f.tasks.calls != 2 || f.commerce.calls != 1 || f.verifier.calls < 2 {
		t.Fatalf("fresh flow %+v %v calls=%v", out, e, f.store.calls)
	}
}
func TestRoutingServicePostLockOriginalBypassesFreshTaskAndConfiguration(t *testing.T) {
	f := routingServiceFresh(t, domain.Committed)
	o := domain.CloneRoutingAttempt(f.store.stored.Original)
	f.store.locked.Original = domain.RoutingAttemptOriginalResult{Kind: "located", Original: &o}
	f.tasks.value = domain.AuthorExecutionTask{}
	f.authority.value = domain.Authority{}
	out, e := f.s.Admit(context.Background(), f.actual, f.raw)
	if e != nil || out.Original == nil || out.CreatedInThisTransaction || f.store.appendCount != 0 || f.tasks.calls+f.commerce.calls != 0 {
		t.Fatalf("peer original became fresh %+v %v", out, e)
	}
}
func TestRoutingServiceReaderUsesOnlyActualScopeAndTarget(t *testing.T) {
	f := routingServiceSetup(t, domain.Committed)
	f.actual.Anchor = domain.RoutingOperationAnchor{OperationID: f.query.OperationID}
	f.actual.Authority = domain.RoutingAuthorityWitness{}
	out, e := f.s.InspectOriginal(context.Background(), f.actual, f.query)
	if e != nil || out.Result == nil {
		t.Fatal("reader required stale fresh source/authority", e)
	}
}
func TestRoutingServiceRejectsBudgetHashSpliceAndHidesRollbackDiagnostics(t *testing.T) {
	t.Run("budget", func(t *testing.T) {
		f := routingServiceFresh(t, domain.Committed)
		f.store.locked.Budget.BudgetVersion = "sha256:" + strings.Repeat("0", 64)
		out, e := f.s.Admit(context.Background(), f.actual, f.raw)
		if e == nil || out.Original != nil || f.store.appendCount != 0 {
			t.Fatal("budget hash splice accepted")
		}
	})
	t.Run("diagnostic", func(t *testing.T) {
		f := routingServiceSetup(t, domain.KnownNotCommitted)
		f.uow.tailError = errors.New("driver secret sql diagnostic")
		out, e := f.s.Admit(context.Background(), f.actual, f.raw)
		if e == nil || strings.Contains(e.Error(), "secret") || out.Original != nil || out.CreatedInThisTransaction {
			t.Fatal("rollback leaked raw diagnostic", e)
		}
	})
}
func TestRoutingServiceStoredConfigurationContextAndDirectManifestCannotBeSpliced(t *testing.T) {
	changes := map[string]func(*routingServiceFixture){"config": func(f *routingServiceFixture) { f.tasks.value.ConfigurationHash = "sha256:" + strings.Repeat("f", 64) }, "context": func(f *routingServiceFixture) { f.tasks.value.ContextHash = "sha256:" + strings.Repeat("f", 64) }, "task": func(f *routingServiceFixture) { f.tasks.value.TaskHash = "sha256:" + strings.Repeat("f", 64) }, "bytes": func(f *routingServiceFixture) { f.tasks.value.ContextCanonicalBytes++ }, "manifest": func(f *routingServiceFixture) {
		f.commerce.value.Admission.Approved.Input.DependencyManifestHash = "sha256:" + strings.Repeat("f", 64)
	}, "actor": func(f *routingServiceFixture) { f.actual.Authority.OperationFence++ }}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			f := routingServiceFresh(t, domain.Committed)
			change(f)
			out, e := f.s.Admit(context.Background(), f.actual, f.raw)
			if e == nil || out.Original != nil || f.store.appendCount != 0 {
				t.Fatalf("stored binding splice %s %v", name, e)
			}
		})
	}
}
func routingServiceEvidenceFixture(t *testing.T, scenario RoutingFixtureScenario, k domain.Knowledge) (*routingServiceFixture, RoutingFixtureEvidenceCommand) {
	t.Helper()
	f := routingServiceFresh(t, k)
	o := f.store.stored.Original
	f.store.original = domain.RoutingAttemptOriginalResult{Kind: "located", Original: &o}
	kind, output, _, e := f.s.config.FixtureFactory.scenario(scenario)
	if e != nil {
		t.Fatal(e)
	}
	receipt := routingServiceLoad[domain.RoutingExecutionEvidenceReceipt](t, "RoutingExecutionEvidenceReceiptV1")
	b := o.Body.Binding
	receipt.Body.AttemptID = b.AttemptID
	receipt.Body.AttemptContentHash = o.ContentHash
	receipt.Body.ProviderCallID = b.ProviderCallID
	receipt.Body.RequestFingerprint = b.RequestFingerprint
	receipt.Body.RecordedAt = f.store.now.Format(time.RFC3339Nano)
	receipt.Body.Evidence = domain.RoutingExecutionEvidence{Kind: kind, OutputState: output}
	if kind == "not_sent" {
		receipt.Body.Evidence.Proof = &domain.RoutingExecutionProof{CoreZeroSend: &domain.RoutingCoreZeroSendProof{Kind: "core_zero_send_exclusion", ExclusionID: "de_decision_" + strings.Repeat("0", 26), AttemptID: b.AttemptID, ClosedAttemptFence: b.AttemptFence, NextAttemptFence: b.AttemptFence + 1, OperationFence: b.Authority.OperationFence, AuthorityGeneration: b.Authority.AuthorityGeneration, WriterEvidenceHash: b.Authority.WriterEvidenceHash, ExclusionHash: "sha256:" + strings.Repeat("a", 64), ObservedAt: receipt.Body.RecordedAt}}
	} else if kind != "unknown" {
		receipt.Body.Evidence.Proof = &domain.RoutingExecutionProof{ProviderReceipt: &domain.RoutingProviderReceiptProof{Kind: "provider_original_receipt", AdapterKey: b.SelectedDeployment.AdapterKey, AdapterVersion: b.SelectedDeployment.AdapterVersion, ProviderProfileKey: b.SelectedDeployment.Deployment.ProviderProfileKey, ProviderProfileVersion: b.SelectedDeployment.Deployment.ProviderProfileVersion, ProviderRequestID: "protocol_fixture:" + string(b.ProviderCallID), ProviderIdempotencyKey: b.ProviderIdempotencyKey, OriginalRequestHash: b.RequestFingerprint, ResponseHash: "sha256:" + strings.Repeat("a", 64), VerifiedReceiptHash: "sha256:" + strings.Repeat("a", 64), ObservedAt: receipt.Body.RecordedAt}}
	}
	receipt.ContentHash, _ = canonicalHash(mustPolicyJSON(map[string]any{"kind": routingEvidenceHashKind, "body": receipt.Body}))
	f.store.receipt = receipt
	f.store.health = f.store.candidates.Candidates[0].Health
	f.store.health.Revision++
	f.store.health.EvaluatedAt = f.store.now.Format(time.RFC3339Nano)
	return f, RoutingFixtureEvidenceCommand{OriginalQuery: f.query, EvidenceID: "de_operation_" + strings.Repeat("1", 26), EventID: "de_operation_" + strings.Repeat("2", 26), Scenario: scenario}
}
func TestRoutingFixtureEvidenceUsesOnlyActualSQLReceiptAndFiniteScenarios(t *testing.T) {
	for _, scenario := range []RoutingFixtureScenario{"zero_send_timeout", "rejected_not_executed", "executed_complete", "executed_none", "executed_partial", "unknown_none", "unknown_partial"} {
		t.Run(string(scenario), func(t *testing.T) {
			f, c := routingServiceEvidenceFixture(t, scenario, domain.Committed)
			out, e := f.s.RecordFixtureEvidence(context.Background(), f.actual, c)
			if e != nil || out.Receipt == nil || out.Health == nil || f.uow.calls != 1 || f.store.appendCount != 0 || f.tasks.calls+f.commerce.calls != 0 {
				t.Fatalf("fixture %s: %+v %v", scenario, out, e)
			}
			if !reflect.DeepEqual(*out.Receipt, f.store.receipt) {
				t.Fatal("rewrote actual DB clock/original")
			}
		})
	}
}
func TestRoutingFixtureUnknownCommitNeverReturnsReceiptOrHealthOrProbes(t *testing.T) {
	f, c := routingServiceEvidenceFixture(t, "unknown_partial", domain.Reconciling)
	out, e := f.s.RecordFixtureEvidence(context.Background(), f.actual, c)
	if !errors.Is(e, ErrReconciliationRequired) || out.Receipt != nil || out.Health != nil || out.Knowledge != domain.Reconciling || f.uow.calls != 1 {
		t.Fatalf("unknown fixture leaked %+v %v", out, e)
	}
}
func TestRoutingFixtureRejectsCoherentlyRehashedForeignReceipt(t *testing.T) {
	f, c := routingServiceEvidenceFixture(t, "executed_complete", domain.Committed)
	f.store.receipt.Body.ProviderCallID = domain.RoutingProviderCallID("de_providercall_" + strings.Repeat("9", 26))
	f.store.receipt.ContentHash, _ = canonicalHash(mustPolicyJSON(map[string]any{"kind": routingEvidenceHashKind, "body": f.store.receipt.Body}))
	out, e := f.s.RecordFixtureEvidence(context.Background(), f.actual, c)
	if e == nil || out.Receipt != nil || out.Health != nil {
		t.Fatal("foreign actual return escaped")
	}
}
func TestRoutingServiceUnknownFreshCommitWithholdsAuditAndBodyWithoutFollowup(t *testing.T) {
	f := routingServiceFresh(t, domain.Reconciling)
	out, e := f.s.Admit(context.Background(), f.actual, f.raw)
	if !errors.Is(e, ErrReconciliationRequired) || out.Original != nil || out.CreatedInThisTransaction || f.store.appendCount != 1 || f.uow.calls != 1 {
		t.Fatalf("unknown fresh escaped %+v %v", out, e)
	}
}
func TestRoutingServiceRejectsActualSQLBodyMismatchBeforeAcknowledgement(t *testing.T) {
	f := routingServiceFresh(t, domain.Committed)
	o := &f.store.stored.Original
	o.Body.Binding.SelectedModelKey = f.request.FrozenSelection.OrderedModels[1].Model.Key
	o.ContentHash, _ = canonicalHash(mustPolicyJSON(map[string]any{"kind": routingOriginalHashKind, "body": o.Body}))
	f.store.stored.CanonicalOriginalJSON, _ = routingJSON(o)
	out, e := f.s.Admit(context.Background(), f.actual, f.raw)
	if e == nil || out.Original != nil {
		t.Fatal("wrong actual selection acknowledged")
	}
}
func TestRoutingServiceOriginalReplayStillBindsCompleteCapturedRequest(t *testing.T) {
	f := routingServiceSetup(t, domain.Committed)
	o := f.store.original.Original
	o.Body.Binding.ProviderIdempotencyKey = "different_provider_original_key"
	o.ContentHash, _ = canonicalHash(mustPolicyJSON(map[string]any{"kind": routingOriginalHashKind, "body": o.Body}))
	out, e := f.s.Admit(context.Background(), f.actual, f.raw)
	if e == nil || out.Original != nil || f.authority.calls != 0 {
		t.Fatal("coherent envelope substituted fields outside original query")
	}
}
