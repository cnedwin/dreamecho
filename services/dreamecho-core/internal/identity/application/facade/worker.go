package facade

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"dreamecho.local/core/internal/identity/ports"
)

type AcceptedJobAuthorization = domain.AcceptedJobAuthorization

// AuthorizeAcceptedJob rechecks the frozen account epoch and grant version.
// Service capability/lease checks remain the owning job coordinator's duty.
// Storage errors are preserved: an outage is not evidence of revocation.
func (s *Service) AuthorizeAcceptedJob(ctx context.Context, original AcceptedJobAuthorization) error {
	if s == nil || original.Validate() != nil {
		return ErrUnauthorized
	}
	reader, ok := s.memberships.(ports.AcceptedJobMembershipReader)
	if !ok {
		return ErrUnauthorized
	}
	return reader.AuthorizeAcceptedJob(ctx, original)
}
