package facade

import (
	"context"

	identity "dreamecho.local/core/internal/identity/application/facade"
)

// A SHARE lock serializes revocation, but cannot stop wall-clock expiry while
// another row lock is awaited. Every user-bound Asset UOW checks both edges.
func (s *Service) transactAs(ctx context.Context, v Scope, sub identity.Subject, role string, fn func(context.Context) error) error {
	if v.TenantID != sub.TenantID || v.PrincipalID != sub.PrincipalID || v.Region != sub.Region || fn == nil || (role != "PLAYER" && role != "AUTHOR" && role != "OPERATOR") {
		return ErrRevoked
	}
	return s.transact(ctx, v, func(tx context.Context) error {
		if _, err := s.authorize(tx, sub, role); err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		_, err := s.authorize(tx, sub, role)
		return err
	})
}
