package facade

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	identity "dreamecho.local/core/internal/identity/application/facade"
	iddomain "dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type biCtxKey struct{}
type biUOW struct {
	calls   int
	outcome domain.Knowledge
}

func (u *biUOW) Within(ctx context.Context, _ domain.Scope, f func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	err := f(context.WithValue(ctx, biCtxKey{}, true))
	if err != nil {
		return domain.KnownNotCommitted, err
	}
	return u.outcome, nil
}

type biMembership struct{ calls, failAt int }

func (m *biMembership) Authorize(ctx context.Context, _ iddomain.Session, _ iddomain.Role, _ time.Time) error {
	if ctx.Value(biCtxKey{}) != true {
		return errors.New("outside transaction")
	}
	m.calls++
	if m.calls == m.failAt {
		return errors.New("membership denied")
	}
	return nil
}

type biAuthority struct {
	ports.Store
	calls, failAt int
}

func (a *biAuthority) Authority(ctx context.Context, _ domain.Scope, _ bool) (domain.Authority, error) {
	if ctx.Value(biCtxKey{}) != true {
		return domain.Authority{}, errors.New("outside transaction")
	}
	a.calls++
	if a.calls == a.failAt {
		return domain.Authority{}, errors.New("authority denied")
	}
	return domain.Authority{Ready: true, Generation: 1, ProofExpiresAt: time.Now().Add(time.Hour)}, nil
}

type biVerifier struct{}

func (biVerifier) Verify(context.Context, domain.Scope, domain.Authority) (domain.AuthorityEvidence, error) {
	return domain.AuthorityEvidence{Generation: 1, HistoryVerified: true, EvidenceHash: "proof"}, nil
}

type biValidator struct {
	fail bool
	ref  string
	body string
}

func (v *biValidator) Validate(ref string, body []byte) error {
	v.ref = ref
	v.body = string(body)
	if v.fail {
		return errors.New("schema")
	}
	return nil
}

type biStore struct {
	calls  int
	action string
	req    ports.BIAsyncRequest
	raw    []byte
	err    error
}

func (s *biStore) invoke(ctx context.Context, action string, req ports.BIAsyncRequest) ([]byte, error) {
	if ctx.Value(biCtxKey{}) != true {
		return nil, errors.New("outside transaction")
	}
	s.calls++
	s.action = action
	s.req = req
	return s.raw, s.err
}
func (s *biStore) Read(ctx context.Context, r ports.BIAsyncRequest) ([]byte, error) {
	return s.invoke(ctx, "read", r)
}
func (s *biStore) Process(ctx context.Context, r ports.BIAsyncRequest) ([]byte, error) {
	return s.invoke(ctx, "process", r)
}
func (s *biStore) Erase(ctx context.Context, r ports.BIAsyncRequest) ([]byte, error) {
	return s.invoke(ctx, "erase", r)
}
func biFixture(t *testing.T) (*PublicCore, identity.Subject, *biUOW, *biMembership, *biAuthority, *biValidator, *biStore) {
	t.Helper()
	now := time.Now()
	sess := iddomain.Session{TenantID: "de_tenant_" + strings.Repeat("5", 26), PrincipalID: "de_principal_" + strings.Repeat("5", 26), Region: "identity-test", SessionEpoch: 1, AuthorizationVersion: 1, Roles: []iddomain.Role{iddomain.Operator, iddomain.Player}, IssuedAt: now.Add(-time.Second), ExpiresAt: now.Add(30 * time.Minute)}
	m := &biMembership{}
	ids := identity.NewService(communityTestVerifier{sess}, m)
	subject, err := ids.Decode("synthetic", now)
	if err != nil {
		t.Fatal(err)
	}
	u := &biUOW{outcome: domain.Committed}
	a := &biAuthority{}
	v := &biValidator{}
	s := &biStore{raw: []byte(`{"z":1,"a":2}`)}
	p := NewPublicCore(PublicCoreConfig{UnitOfWork: u, Identity: ids, Coordinator: New(Config{Store: a, Authority: biVerifier{}}), Validator: v, BIAsyncStore: s})
	return p, subject, u, m, a, v, s
}
func TestBIAsyncTransactionAndDependencyGuard(t *testing.T) {
	p, sub, u, m, a, v, s := biFixture(t)
	out, err := p.BIAsync(context.Background(), sub, "read", "operational_reporting", "2026-01-01", "2026-02-01", 0)
	if err != nil || string(out) != `{"a":2,"z":1}` || s.calls != 1 || m.calls != 2 || a.calls != 2 || v.ref != "#/$defs/BIAsyncReportV1" || s.req.TenantID != sub.TenantID || s.req.ExpiresAt != sub.ExpiresAt || s.req.From != "2026-01-01" {
		t.Fatalf("positive path: out=%s err=%v calls=%d/%d/%d request=%+v", out, err, s.calls, m.calls, a.calls, s.req)
	}
	var typedNil *biStore
	for _, store := range []ports.BIAsyncStore{nil, typedNil} {
		p.config.BIAsyncStore = store
		before := u.calls
		if _, err = p.BIAsync(context.Background(), sub, "read", "operational_reporting", "2026-01-01", "2026-02-01", 0); !errors.Is(err, ErrBIAsyncUnavailable) || u.calls != before {
			t.Fatalf("missing store reached transaction: %v", err)
		}
	}
}
func TestBIAsyncRejectsFailuresAndUncommitted(t *testing.T) {
	for _, tc := range []struct {
		name      string
		setup     func(*biUOW, *biMembership, *biAuthority, *biValidator, *biStore)
		wantCalls int
	}{
		{"identity before", func(_ *biUOW, m *biMembership, _ *biAuthority, _ *biValidator, _ *biStore) { m.failAt = 1 }, 0},
		{"authority before", func(_ *biUOW, _ *biMembership, a *biAuthority, _ *biValidator, _ *biStore) { a.failAt = 1 }, 0},
		{"identity after", func(_ *biUOW, m *biMembership, _ *biAuthority, _ *biValidator, _ *biStore) { m.failAt = 2 }, 1},
		{"authority after", func(_ *biUOW, _ *biMembership, a *biAuthority, _ *biValidator, _ *biStore) { a.failAt = 2 }, 1},
		{"query", func(_ *biUOW, _ *biMembership, _ *biAuthority, _ *biValidator, s *biStore) {
			s.err = errors.New("query")
		}, 1},
		{"invalid json", func(_ *biUOW, _ *biMembership, _ *biAuthority, _ *biValidator, s *biStore) { s.raw = []byte("bad") }, 1},
		{"oversize", func(_ *biUOW, _ *biMembership, _ *biAuthority, _ *biValidator, s *biStore) {
			s.raw = []byte(`"` + strings.Repeat("a", 262144) + `"`)
		}, 1},
		{"schema", func(_ *biUOW, _ *biMembership, _ *biAuthority, v *biValidator, _ *biStore) { v.fail = true }, 1},
		{"reconciling", func(u *biUOW, _ *biMembership, _ *biAuthority, _ *biValidator, _ *biStore) {
			u.outcome = domain.Reconciling
		}, 1},
		{"not committed", func(u *biUOW, _ *biMembership, _ *biAuthority, _ *biValidator, _ *biStore) {
			u.outcome = domain.KnownNotCommitted
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, sub, u, m, a, v, s := biFixture(t)
			tc.setup(u, m, a, v, s)
			out, err := p.BIAsync(context.Background(), sub, "process", "", "", "", 7)
			if !errors.Is(err, ErrBIAsyncUnavailable) || out != nil || s.calls != tc.wantCalls {
				t.Fatalf("out=%s err=%v calls=%d", out, err, s.calls)
			}
		})
	}
}
func TestBIAsyncActionsAndBounds(t *testing.T) {
	for _, tc := range []struct {
		action, purpose, from, to, ref string
		budget                         int
		ok                             bool
	}{
		{"process", "", "", "", "BIAsyncProcessResultV1", 1, true}, {"process", "", "", "", "BIAsyncProcessResultV1", 128, true}, {"erase", "", "", "", "BIAsyncErasureV1", 0, true},
		{"process", "", "", "", "", 0, false}, {"process", "", "", "", "", 129, false}, {"read", "bad", "2026-01-01", "2026-01-02", "", 0, false}, {"read", "financial_reporting", "2026-01-01", "2026-02-02", "", 0, false}, {"read", "financial_reporting", "2026-01-01", "2026-01-01", "", 0, false}, {"read", "financial_reporting", "bad", "2026-01-02", "", 0, false}, {"bad", "", "", "", "", 0, false},
	} {
		t.Run(tc.action+tc.purpose+tc.from+tc.to+string(rune(tc.budget)), func(t *testing.T) {
			p, sub, u, _, _, v, s := biFixture(t)
			_, err := p.BIAsync(context.Background(), sub, tc.action, tc.purpose, tc.from, tc.to, tc.budget)
			if tc.ok {
				if err != nil || s.action != tc.action || v.ref != "#/$defs/"+tc.ref || s.req.Budget != tc.budget {
					t.Fatalf("action=%s err=%v ref=%s", s.action, err, v.ref)
				}
			} else if !errors.Is(err, ErrBIAsyncUnavailable) || u.calls != 0 {
				t.Fatalf("bounds accepted: %v", err)
			}
		})
	}
}
