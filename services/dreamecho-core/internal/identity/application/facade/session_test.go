package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"errors"
	"strings"
	"testing"
	"time"
)

type fixedVerifier struct{ session domain.Session }

func (v fixedVerifier) Verify(string, time.Time) (domain.Session, error) {
	return v.session.Clone(), nil
}

type memberships struct {
	allow bool
	calls int
	err   error
}

func (m *memberships) Authorize(context.Context, domain.Session, domain.Role, time.Time) error {
	m.calls++
	if m.err != nil {
		return m.err
	}
	if !m.allow {
		return domain.ErrUnauthorized
	}
	return nil
}

func TestMembershipStorageErrorsRemainDistinctFromUnauthorized(t *testing.T) {
	now := time.Now().UTC()
	v := fixedVerifier{domain.Session{TenantID: "de_tenant_" + strings.Repeat("5", 26), PrincipalID: "de_principal_" + strings.Repeat("5", 26), Region: "identity-test", AuthorizationVersion: 1, Roles: []domain.Role{domain.Player}, IssuedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute)}}
	m := &memberships{allow: true}
	s := NewService(v, m)
	subject, err := s.RequireRole(context.Background(), "token", "PLAYER", now)
	if err != nil {
		t.Fatal(err)
	}
	storage := errors.New("temporary identity storage failure")
	m.err = storage
	if _, err = s.RequireRole(context.Background(), "token", "PLAYER", now); !errors.Is(err, storage) || errors.Is(err, ErrUnauthorized) {
		t.Fatalf("RequireRole disguised storage failure: %v", err)
	}
	if err = s.AuthorizeInTransaction(context.Background(), subject, "PLAYER", now); !errors.Is(err, storage) || errors.Is(err, ErrUnauthorized) {
		t.Fatalf("guarded authorization disguised storage failure: %v", err)
	}
}
func TestSubjectCannotBeForgedOrReusedAfterRevocation(t *testing.T) {
	now := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	v := fixedVerifier{domain.Session{TenantID: "de_tenant_" + strings.Repeat("3", 26), PrincipalID: "de_principal_" + strings.Repeat("3", 26), Region: "identity-test", AuthorizationVersion: 1, SessionEpoch: 1, Roles: []domain.Role{domain.Player}, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}}
	m := &memberships{allow: true}
	s := NewService(v, m)
	subject, err := s.RequireRole(context.Background(), "token", "PLAYER", now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AuthorizeInTransaction(context.Background(), subject, "PLAYER", now); err != nil {
		t.Fatal(err)
	}
	forged := Subject{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region, SessionEpoch: 1, AuthorizationVersion: 1, Roles: []string{"PLAYER"}, ExpiresAt: subject.ExpiresAt}
	if s.AuthorizeInTransaction(context.Background(), forged, "PLAYER", now) == nil {
		t.Fatal("forged subject authorized")
	}
	subject.PrincipalID = "de_principal_" + strings.Repeat("4", 26)
	if s.AuthorizeInTransaction(context.Background(), subject, "PLAYER", now) == nil {
		t.Fatal("mutated subject authorized")
	}
	subject, _ = s.RequireRole(context.Background(), "token", "PLAYER", now)
	other := NewService(v, m)
	if other.AuthorizeInTransaction(context.Background(), subject, "PLAYER", now) == nil {
		t.Fatal("foreign service subject authorized")
	}
	m.allow = false
	if s.AuthorizeInTransaction(context.Background(), subject, "PLAYER", now) == nil {
		t.Fatal("revoked membership reused")
	}
	if m.calls < 3 {
		t.Fatal("membership not rechecked")
	}
}

func TestForbiddenRequiresCurrentMembershipInsideTheProtectedTransaction(t *testing.T) {
	now := time.Now().UTC()
	v := fixedVerifier{domain.Session{TenantID: "de_tenant_" + strings.Repeat("6", 26), PrincipalID: "de_principal_" + strings.Repeat("6", 26), Region: "identity-role-test", SessionEpoch: 1, AuthorizationVersion: 1, Roles: []domain.Role{domain.Player}, IssuedAt: now, ExpiresAt: now.Add(time.Minute)}}
	m := &memberships{allow: true}
	s := NewService(v, m)
	subject, err := s.Decode("token", now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AuthorizeInTransaction(context.Background(), subject, "AUTHOR", now); !errors.Is(err, ErrForbidden) || m.calls != 1 {
		t.Fatalf("current wrong role not forbidden: %v, checks %d", err, m.calls)
	}
	m.allow = false
	if err = s.AuthorizeInTransaction(context.Background(), subject, "AUTHOR", now); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("revoked subject became forbidden: %v", err)
	}
	storage := errors.New("role membership storage unavailable")
	m.err = storage
	if _, err = s.RequireRole(context.Background(), "token", "AUTHOR", now); !errors.Is(err, storage) || errors.Is(err, ErrForbidden) {
		t.Fatalf("storage failure became forbidden: %v", err)
	}
}
