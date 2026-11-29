package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/ports"
)

// VerifyDevelopmentAccount is read-only. It never renews a membership, advances
// an epoch or repairs an absent/disabled identity during process restart.
func (s *Service) VerifyDevelopmentAccount(ctx context.Context, c DevelopmentAccount, explicit bool) error {
	if s == nil || !explicit || !developmentMembershipID.MatchString(c.MembershipID) || c.ExpiresAt.IsZero() {
		return ErrUnauthorized
	}
	reader, ok := s.memberships.(ports.DevelopmentAccountVerifier)
	if !ok {
		return ErrUnauthorized
	}
	original := AcceptedJobAuthorization{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region, SessionEpoch: c.SessionEpoch, AuthorizationVersion: c.AuthorizationVersion}
	if original.Validate() != nil {
		return ErrUnauthorized
	}
	return reader.VerifyDevelopmentSession(ctx, original, c.MembershipID, c.ExpiresAt)
}
