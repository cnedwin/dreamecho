package facade

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
)

type completionTestUOW struct {
	calls     int
	knowledge domain.Knowledge
	after     error
}

func (u *completionTestUOW) Within(ctx context.Context, _ domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	if e := fn(ctx); e != nil {
		return domain.KnownNotCommitted, e
	}
	return u.knowledge, u.after
}

type completionTestStore struct {
	reads    int
	original domain.AuthorRuntimeCompletionOriginal
}

func (s *completionTestStore) ReadAuthorRuntimeCompletion(context.Context, domain.AuthorExecutionLocator) (domain.AuthorRuntimeCompletionOriginal, error) {
	s.reads++
	return s.original, nil
}
func (s *completionTestStore) StageAuthorRuntimeCompletion(context.Context, domain.AuthorRuntimeCompletionStage) error {
	panic("unexpected completion stage")
}
func (s *completionTestStore) FinishAuthorRuntimeCompletion(context.Context, domain.AuthorRuntimeCompletionWrite) (domain.AuthorExecutionTask, error) {
	panic("unexpected completion finish")
}

type completionTestSender struct {
	calls int
	err   error
	raw   []byte
}

func (s *completionTestSender) SendAuthorRuntime(_ context.Context, p *AuthorRuntimePermit) ([]byte, error) {
	s.calls++
	if _, e := p.Consume(); e != nil {
		return nil, e
	}
	return s.raw, s.err
}
func completionTestService(t *testing.T, k domain.Knowledge) (*AuthorRuntimeCompletionService, *completionTestSender, *completionTestStore, *completionTestUOW) {
	t.Helper()
	u := &completionTestUOW{knowledge: k}
	r := &AuthorRuntimeService{config: AuthorRuntimeServiceConfig{Execution: &AuthorExecutionService{config: AuthorExecutionServiceConfig{BaseUnitOfWork: u}}}}
	sender := &completionTestSender{err: errors.New("transport outcome unknown")}
	store := &completionTestStore{}
	s, e := NewAuthorRuntimeCompletionService(AuthorRuntimeCompletionServiceConfig{Runtime: r, Sender: sender, Store: store})
	if e != nil {
		t.Fatal(e)
	}
	return s, sender, store, u
}
func completionTestLocator() domain.AuthorExecutionLocator {
	return domain.AuthorExecutionLocator{Scope: domain.Scope{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("1", 26), Region: "test"}, TaskID: "de_job_" + strings.Repeat("2", 26), OperationID: "de_perfop_" + strings.Repeat("3", 26)}
}
func TestAuthorRuntimeCompletionTypedNilDependenciesFailClosed(t *testing.T) {
	s, _, _, _ := completionTestService(t, domain.Committed)
	var sender *completionTestSender
	var store *completionTestStore
	for _, c := range []AuthorRuntimeCompletionServiceConfig{{}, {Runtime: s.config.Runtime, Sender: sender, Store: s.config.Store}, {Runtime: s.config.Runtime, Sender: s.config.Sender, Store: store}, {Runtime: &AuthorRuntimeService{}, Sender: s.config.Sender, Store: s.config.Store}} {
		if got, e := NewAuthorRuntimeCompletionService(c); got != nil || !errors.Is(e, domain.ErrRoutingNotConfigured) {
			t.Fatal("missing actual dependencies admitted", got, e)
		}
	}
}
func TestAuthorRuntimeCompletionTransportUnknownNeverOpensPostSendUnitOfWork(t *testing.T) {
	s, sender, store, u := completionTestService(t, domain.Committed)
	p := &AuthorRuntimePermit{owner: s.config.Runtime}
	got, e := s.Run(context.Background(), p)
	if e == nil || got.Terminal != nil || got.Outcome != "unknown" || u.calls != 0 || store.reads != 0 || sender.calls != 1 || !p.consumed.Load() {
		t.Fatal("unknown exchange opened a successor", got, e, u.calls, store.reads, sender.calls)
	}
	if _, e = s.Run(context.Background(), p); !errors.Is(e, domain.ErrRoutingAuthorityLost) || sender.calls != 1 || u.calls != 0 {
		t.Fatal("unknown permit reused", e, sender.calls, u.calls)
	}
}
func TestAuthorRuntimeCompletionForeignOrConsumedPermitNeverSends(t *testing.T) {
	s, sender, _, u := completionTestService(t, domain.Committed)
	consumed := &AuthorRuntimePermit{owner: s.config.Runtime}
	consumed.consumed.Store(true)
	for _, p := range []*AuthorRuntimePermit{nil, {owner: &AuthorRuntimeService{}}, consumed} {
		if got, e := s.Run(context.Background(), p); !errors.Is(e, domain.ErrRoutingAuthorityLost) || got.Terminal != nil || sender.calls != 0 || u.calls != 0 {
			t.Fatal("unowned permit affected runtime", got, e, sender.calls, u.calls)
		}
	}
}
func TestAuthorRuntimeCompletionOriginalUnknownWithholdsMetadataWithoutProbe(t *testing.T) {
	for _, k := range []domain.Knowledge{domain.Committed, domain.Reconciling, domain.KnownNotCommitted} {
		t.Run(string(k), func(t *testing.T) {
			s, sender, store, u := completionTestService(t, k)
			l := completionTestLocator()
			store.original = domain.AuthorRuntimeCompletionOriginal{Located: true, OperationID: l.OperationID, RequestHash: "sha256:" + strings.Repeat("a", 64), CandidateHash: "sha256:" + strings.Repeat("b", 64), ResultSourceID: "de_gensource_" + strings.Repeat("4", 26), TerminalHash: "sha256:" + strings.Repeat("c", 64)}
			got, e := s.InspectOriginal(context.Background(), l)
			if u.calls != 1 || store.reads != 1 || sender.calls != 0 || got.Knowledge != k {
				t.Fatal("recovery changed execution", got, e, u.calls, store.reads, sender.calls)
			}
			if k == domain.Committed {
				if e != nil || got.Original != store.original {
					t.Fatal("known original missing", got, e)
				}
			} else if e == nil || got.Original.Located || got.Original.ResultSourceID != "" {
				t.Fatal("unknown read exposed metadata or probed", got, e)
			}
		})
	}
}

// Constructed raw protocol counterexamples only; this is not a financial or
// database authority fixture. Rejection must happen before opening a write UOW.
func TestAuthorRuntimeCompletionRejectsUntrustedCandidateBeforeAnyWriteUnitOfWork(t *testing.T) {
	validator := authorRuntimeTestValidator(t)
	var input AuthorRuntimeRequest
	if json.Unmarshal([]byte(authorRuntimeConstructed), &input) != nil {
		t.Fatal("constructed request")
	}
	sealed, e := authorRuntimeSeal(validator, []byte(strings.Repeat("k", 32)), input.Task, input.Context, input.Authorization)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"different_call", "unbound_hash", "extra_authority", "unknown_with_candidate"} {
		t.Run(kind, func(t *testing.T) {
			s, sender, store, u := completionTestService(t, domain.Committed)
			s.config.Runtime.config.Routing = &PerformanceRoutingService{config: PerformanceRoutingServiceConfig{Validator: validator}}
			authRaw, _ := json.Marshal(sealed.Authorization)
			var auth map[string]json.RawMessage
			_ = json.Unmarshal(authRaw, &auth)
			binding := map[string]json.RawMessage{}
			for _, key := range authorRuntimeBindingKeys {
				binding[key] = auth[key]
			}
			candidate := json.RawMessage(`{"kind":"text","text":"Constructed untrusted candidate."}`)
			canonicalCandidate, _ := canonical(candidate)
			hash := domain.PerformancePolicyRawHash(canonicalCandidate)
			result := map[string]any{"schemaVersion": "1", "status": "proposed", "binding": binding, "candidate": candidate, "candidateHash": hash, "candidateCanonicalBytes": len(canonicalCandidate), "transport": map[string]any{"state": "response_received", "outputState": "complete", "providerRequestHash": hash, "providerResponseHash": hash, "httpStatus": 200, "billingItemId": nil, "usage": map[string]any{"kind": "absent"}}}
			switch kind {
			case "different_call":
				binding["providerCallId"] = json.RawMessage(`"de_providercall_00000000000000000000000009"`)
			case "unbound_hash":
				result["candidateHash"] = "sha256:" + strings.Repeat("0", 64)
			case "extra_authority":
				result["fundsReleased"] = true
			case "unknown_with_candidate":
				result["status"] = "unknown"
			}
			sender.raw, _ = json.Marshal(result)
			sender.err = nil
			p := &AuthorRuntimePermit{owner: s.config.Runtime, request: sealed}
			got, e := s.Run(context.Background(), p)
			if e == nil || got.Terminal != nil || u.calls != 0 || store.reads != 0 || sender.calls != 1 {
				t.Fatal("untrusted result started mutation", got, e, u.calls, store.reads, sender.calls)
			}
		})
	}
}
