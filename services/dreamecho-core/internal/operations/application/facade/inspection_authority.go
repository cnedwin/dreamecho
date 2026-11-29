package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// CheckInspectionAuthority grants no data scope. It proves the actual attached
// writer/history continuity using the same independent verifier as Core writes.
// A stale/restored database's own role/source rows cannot substitute for proof.
func (s *Service) CheckInspectionAuthority(ctx context.Context, scope domain.Scope) error {
	if s == nil || !s.ready() || s.config.Authority == nil {
		return ErrAuthority
	}
	_, err := s.authority(ctx, scope, true)
	return err
}
