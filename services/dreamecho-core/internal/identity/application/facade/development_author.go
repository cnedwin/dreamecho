package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/identity/ports"
	"time"
)

func authorFixtureSession(c DevelopmentAccount, now time.Time) domain.Session {
	return domain.Session{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region, SessionEpoch: c.SessionEpoch, AuthorizationVersion: c.AuthorizationVersion, Roles: []domain.Role{domain.Author}, IssuedAt: now.UTC(), ExpiresAt: c.ExpiresAt.UTC()}
}

// InitializeDevelopmentAuthorAccount inserts an independent AUTHOR fixture. It
// cannot add roles to an existing PLAYER identity or repair a revoked account.
func (s *Service) InitializeDevelopmentAuthorAccount(ctx context.Context, c DevelopmentAccount, explicit bool, now time.Time) error {
	if s == nil || !explicit || !developmentMembershipID.MatchString(c.MembershipID) {
		return ErrUnauthorized
	}
	initializer, ok := s.memberships.(ports.DevelopmentAuthorInitializer)
	if !ok {
		return ErrUnauthorized
	}
	v := authorFixtureSession(c, now)
	if v.Validate(now) != nil {
		return ErrUnauthorized
	}
	return initializer.InitializeDevelopmentAuthorSession(ctx, v, c.MembershipID)
}

// VerifyDevelopmentAuthorAccount only verifies original immutable fixture
// metadata. The adapter locks the rows and compares the database clock; it does
// not create a session, change an epoch, renew a membership or add a role.
func (s *Service) VerifyDevelopmentAuthorAccount(ctx context.Context, c DevelopmentAccount, explicit bool) error {
	if s == nil || !explicit || c.ExpiresAt.IsZero() || !developmentMembershipID.MatchString(c.MembershipID) {
		return ErrUnauthorized
	}
	verifier, ok := s.memberships.(ports.DevelopmentAuthorVerifier)
	if !ok {
		return ErrUnauthorized
	}
	v := authorFixtureSession(c, c.ExpiresAt.Add(-time.Hour))
	if v.Validate(v.IssuedAt) != nil {
		return ErrUnauthorized
	}
	return verifier.VerifyDevelopmentAuthorSession(ctx, v, c.MembershipID)
}
