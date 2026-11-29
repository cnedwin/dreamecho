package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/identity/ports"
	"regexp"
	"time"
)

type DevelopmentAccount struct {
	TenantID, PrincipalID, Region, MembershipID string
	SessionEpoch, AuthorizationVersion          uint64
	ExpiresAt                                   time.Time
}

// InitializeDevelopmentAccount inserts a new fixture only. It never upserts,
// reopens a disabled session or grants a production identity.
func (s *Service) InitializeDevelopmentAccount(ctx context.Context, c DevelopmentAccount, explicitDevelopment bool, now time.Time) error {
	if s == nil {
		return ErrUnauthorized
	}
	initializer, ok := s.memberships.(ports.DevelopmentInitializer)
	if !explicitDevelopment || !ok {
		return ErrUnauthorized
	}
	v := domain.Session{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region, SessionEpoch: c.SessionEpoch, AuthorizationVersion: c.AuthorizationVersion, Roles: []domain.Role{domain.Player}, IssuedAt: now.UTC(), ExpiresAt: c.ExpiresAt.UTC()}
	if v.Validate(now) != nil || !developmentMembershipID.MatchString(c.MembershipID) {
		return ErrUnauthorized
	}
	return initializer.InitializeDevelopmentSession(ctx, v, c.MembershipID)
}

var developmentMembershipID = regexp.MustCompile(`^de_membership_[0-9a-hjkmnp-tv-z]{26}$`)
