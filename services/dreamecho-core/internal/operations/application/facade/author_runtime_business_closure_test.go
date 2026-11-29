package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"errors"
	"testing"
)

type businessTestStore struct {
	ports.AuthorRuntimeBusinessClosureStore
	reads int
}

func (s *businessTestStore) ReadAuthorRuntimeBusinessClosure(context.Context, domain.AuthorExecutionLocator) (domain.AuthorRuntimeBusinessClosureOriginal, error) {
	s.reads++
	return domain.AuthorRuntimeBusinessClosureOriginal{}, errors.New("private metadata unavailable")
}

type businessTestUOW struct {
	calls     int
	knowledge domain.Knowledge
}

func (u *businessTestUOW) Within(ctx context.Context, _ domain.Scope, f func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	e := f(ctx)
	return u.knowledge, e
}
func TestAuthorRuntimeBusinessClosureTypedNilAndMissingDependenciesDeny(t *testing.T) {
	var store *businessTestStore
	for _, c := range []AuthorRuntimeBusinessClosureServiceConfig{{}, {Store: store}} {
		if s, e := NewAuthorRuntimeBusinessClosureService(c); s != nil || !errors.Is(e, domain.ErrRoutingNotConfigured) {
			t.Fatal("missing/typednil private dependencies authorized closure", s, e)
		}
	}
}
func TestAuthorRuntimeBusinessClosureUnknownCauseAndMissingLocatorOpenNoUOW(t *testing.T) {
	u := &businessTestUOW{knowledge: domain.Committed}
	s := &AuthorRuntimeBusinessClosureService{config: AuthorRuntimeBusinessClosureServiceConfig{UnitOfWork: u}}
	for _, cause := range []string{"not_located", "http_timeout", "lease_expired", "source_access_denied", "source_erased|user_cancelled", ""} {
		got, e := s.CloseUnavailable(context.Background(), completionTestLocator(), cause)
		if e == nil || got.Terminal != nil || u.calls != 0 {
			t.Fatal("unproven cause entered UOW", cause, e, u.calls)
		}
	}
	if _, e := s.CloseUnavailable(context.Background(), domain.AuthorExecutionLocator{}, "source_erased"); e == nil || u.calls != 0 {
		t.Fatal("missing locator entered UOW", e)
	}
}
func TestAuthorRuntimeBusinessClosureUnknownCommitNeverProbesAgain(t *testing.T) {
	u := &businessTestUOW{knowledge: domain.Reconciling}
	store := &businessTestStore{}
	s := &AuthorRuntimeBusinessClosureService{config: AuthorRuntimeBusinessClosureServiceConfig{UnitOfWork: u, Store: store}}
	got, _ := s.CloseUnavailable(context.Background(), completionTestLocator(), "source_erased")
	if got.Knowledge != domain.Reconciling || got.Terminal != nil || got.ExclusionHash != "" || got.Outcome != "unknown" || u.calls != 1 || store.reads != 1 {
		t.Fatal("unknown close disclosed proof or followed up", got, u.calls, store.reads)
	}
}

func TestAuthorRuntimeBusinessClosureCanonicalProofRejectsHashSplicingAndCounterAliases(t *testing.T) {
	validator := routingCodecValidator(t)
	for _, kind := range []string{"User", "Source", "Deadline"} {
		raw := routingCodecFixture(t, "AuthorRuntimeBusinessExclusionV1"+kind)
		raw, e := canonical(raw)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = decodeBusinessExclusion(validator, raw); e != nil {
			t.Fatal(kind, e)
		}
		var value map[string]any
		if json.Unmarshal(raw, &value) != nil {
			t.Fatal("fixture")
		}
		body := value["body"].(map[string]any)
		body["beforeTaskVersion"] = float64(5)
		changed, _ := json.Marshal(value)
		changed, _ = canonical(changed)
		if _, e = decodeBusinessExclusion(validator, changed); e == nil {
			t.Fatal("schema-valid body/hash splice adopted")
		}
	}
}

type businessOriginalStore struct {
	ports.AuthorRuntimeBusinessClosureStore
	value domain.AuthorRuntimeBusinessClosureOriginal
}

func (s *businessOriginalStore) ReadAuthorRuntimeBusinessClosure(context.Context, domain.AuthorExecutionLocator) (domain.AuthorRuntimeBusinessClosureOriginal, error) {
	return s.value, nil
}

type businessOriginalCommerce struct {
	AuthorBusinessClosureCommerce
	terminal commerce.PerformanceTerminal
}

func (c *businessOriginalCommerce) InspectWorkerTerminal(context.Context, commerce.PerformanceTerminalActor, commerce.PerformanceTerminalOriginalQuery) (commerce.StoredPerformanceTerminalOriginal, error) {
	return commerce.StoredPerformanceTerminalOriginal{Located: true, Record: &commerce.PerformanceTerminalRecord{Terminal: c.terminal}}, nil
}
func TestAuthorRuntimeBusinessClosureOriginalRebindsActualNegativeEvidence(t *testing.T) {
	l := completionTestLocator()
	v := map[string]any{}
	if json.Unmarshal(routingCodecFixture(t, "AuthorRuntimeBusinessExclusionV1Source"), &v) != nil {
		t.Fatal("fixture")
	}
	b := v["body"].(map[string]any)
	b["ownerScopeHash"] = mustOwnerHash(l.Scope)
	b["operationId"] = l.OperationID
	b["taskId"] = l.TaskID
	rawBody, _ := json.Marshal(b)
	rawBody, _ = canonical(rawBody)
	v["contentHash"] = domain.PerformancePolicyRawHash(rawBody)
	raw, _ := json.Marshal(v)
	raw, _ = canonical(raw)
	view, e := decodeBusinessExclusion(routingCodecValidator(t), raw)
	if e != nil {
		t.Fatal(e)
	}
	w := view.Body.Worker
	actor := commerce.PerformanceTerminalActor{TenantID: l.Scope.TenantID, PrincipalID: l.Scope.PrincipalID, Region: l.Scope.Region, OperationID: l.OperationID, WorkerID: w.WorkerID, AssignmentID: w.AssignmentID, WriterID: w.WriterID, AssignedServiceLogin: w.AssignedServiceLogin, ControlVersion: view.Body.BeforeControlVersion, Fence: view.Body.ClosedFence, AuthorityGeneration: view.Body.AuthorityGeneration, WriterEvidenceHash: view.Body.WriterEvidenceHash}
	actorRaw, _ := json.Marshal(actor)
	terminal := commerce.PerformanceTerminal{Body: json.RawMessage(`{"kind":"aborted","negativeEvidenceHash":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`), Metadata: commerce.PerformanceTerminalMetadata{ContentHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}
	store := &businessOriginalStore{value: domain.AuthorRuntimeBusinessClosureOriginal{Located: true, AdmissionHash: view.Body.AdmissionContentHash, AdmissionFingerprint: view.Body.AdmissionRequestFingerprint, TerminalHash: terminal.Metadata.ContentHash, CanonicalActorJSON: actorRaw, CanonicalExclusionJSON: raw}}
	service := &AuthorRuntimeBusinessClosureService{config: AuthorRuntimeBusinessClosureServiceConfig{Store: store, Commerce: &businessOriginalCommerce{terminal: terminal}, Validator: routingCodecValidator(t)}}
	if adopted, e := service.original(context.Background(), l); e == nil || adopted != nil {
		t.Fatal("canonical exclusion was not rebound to actual terminal negative evidence", e)
	}
}
