package composition

import (
	"context"
	identity "dreamecho.local/core/internal/identity/application/facade"
	operations "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"time"
)

type SessionAuthorizer struct {
	manager  *platform.Manager
	identity *identity.Service
	now      func() time.Time
}

func NewSessionAuthorizer(m *platform.Manager, i *identity.Service, now func() time.Time) *SessionAuthorizer {
	if now == nil {
		now = time.Now
	}
	return &SessionAuthorizer{m, i, now}
}
func (a *SessionAuthorizer) Authenticate(ctx context.Context, token, role string) (identity.Subject, error) {
	if a == nil || a.manager == nil || a.identity == nil {
		return identity.Subject{}, errors.New("identity authorization unavailable")
	}
	subject, err := a.identity.Decode(token, a.now())
	if err != nil {
		return identity.Subject{}, identity.ErrUnauthorized
	}
	var current identity.Subject
	knowledge, err := a.manager.Within(ctx, platform.Scope{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Region: subject.Region}, func(txctx context.Context) error {
		var e error
		current, e = a.identity.RequireRole(txctx, token, role, a.now())
		return e
	})
	if err != nil {
		return identity.Subject{}, err
	}
	if knowledge != platform.Committed {
		return identity.Subject{}, errors.New("identity authorization transaction is unresolved")
	}
	return current, nil
}

// GuardedUnitOfWork rejects missing/forged/stale player authority before any
// business callback and holds membership locks through the actual commit.
// Background workers require a separate explicit service-authority composition.
type GuardedUnitOfWork struct {
	inner    ports.UnitOfWork
	identity *identity.Service
	now      func() time.Time
}

func NewGuardedUnitOfWork(inner ports.UnitOfWork, i *identity.Service, now func() time.Time) *GuardedUnitOfWork {
	if now == nil {
		now = time.Now
	}
	return &GuardedUnitOfWork{inner, i, now}
}
func (u *GuardedUnitOfWork) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	if u == nil || u.inner == nil || u.identity == nil || fn == nil {
		return domain.KnownNotCommitted, identity.ErrUnauthorized
	}
	subject, role, ok := operations.SubjectFromContext(ctx)
	if !ok || subject.TenantID != scope.TenantID || subject.PrincipalID != scope.PrincipalID || subject.Region != scope.Region {
		return domain.KnownNotCommitted, identity.ErrUnauthorized
	}
	return u.inner.Within(ctx, scope, func(txctx context.Context) error {
		if err := u.identity.AuthorizeInTransaction(txctx, subject, role, u.now()); err != nil {
			return err
		}
		if err := fn(txctx); err != nil {
			return err
		}
		// Initial SHARE locks serialize explicit revocation, but cannot stop a
		// JWT or membership from expiring while another lock is awaited.
		// Worker/evidence UoWs retain their separate service authority path.
		return u.identity.AuthorizeInTransaction(txctx, subject, role, u.now())
	})
}
