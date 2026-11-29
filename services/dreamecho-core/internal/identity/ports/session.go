package ports

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	"time"
)

type TokenVerifier interface {
	Verify(string, time.Time) (domain.Session, error)
}
type MembershipReader interface {
	Authorize(context.Context, domain.Session, domain.Role, time.Time) error
}

// This optional port returns a deadline from the same locked current authority.
// Readers that cannot prove the deadline cannot authorize retained body views.
type AuthorizationExpiryReader interface {
	ReadAuthorizedUntil(context.Context, domain.Session, domain.Role, time.Time) (time.Time, error)
}
