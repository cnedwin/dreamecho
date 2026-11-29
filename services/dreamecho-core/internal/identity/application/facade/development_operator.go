package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/identity/ports"
	"time"
)

func operatorFixtureSession(c DevelopmentAccount, now time.Time) domain.Session {
	return domain.Session{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region, SessionEpoch: c.SessionEpoch, AuthorizationVersion: c.AuthorizationVersion, Roles: []domain.Role{domain.Operator}, IssuedAt: now.UTC(), ExpiresAt: c.ExpiresAt.UTC()}
}

// InitializeDevelopmentOperatorAccount inserts an independent OPERATOR fixture. It
// cannot add roles to an existing PLAYER identity or repair a revoked account.
func (s *Service) InitializeDevelopmentOperatorAccount(ctx context.Context, c DevelopmentAccount, explicit bool, now time.Time) error {
	if s == nil || !explicit || !developmentMembershipID.MatchString(c.MembershipID) {
		return ErrUnauthorized
	}
	initializer, ok := s.memberships.(ports.DevelopmentOperatorInitializer)
	if !ok {
		return ErrUnauthorized
	}
	v := operatorFixtureSession(c, now)
	if v.Validate(now) != nil {
		return ErrUnauthorized
	}
	return initializer.InitializeDevelopmentOperatorSession(ctx, v, c.MembershipID)
}

// VerifyDevelopmentOperatorAccount only verifies original immutable fixture
// metadata. The adapter locks the rows and compares the database clock; it does
// not create a session, change an epoch, renew a membership or add a role.
func (s *Service) VerifyDevelopmentOperatorAccount(ctx context.Context, c DevelopmentAccount, explicit bool) error {
	if s == nil || !explicit || c.ExpiresAt.IsZero() || !developmentMembershipID.MatchString(c.MembershipID) {
		return ErrUnauthorized
	}
	verifier, ok := s.memberships.(ports.DevelopmentOperatorVerifier)
	if !ok {
		return ErrUnauthorized
	}
	v := operatorFixtureSession(c, c.ExpiresAt.Add(-time.Hour))
	if v.Validate(v.IssuedAt) != nil {
		return ErrUnauthorized
	}
	return verifier.VerifyDevelopmentOperatorSession(ctx, v, c.MembershipID)
}
