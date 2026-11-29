package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type InitialOpeningWitness = domain.InitialOpeningWitness
type InitialOpeningEvidence = domain.InitialOpeningEvidence

// The caller must choose the actual original entry scope. Inherited knowledge
// in a later branch cannot be relabeled as a fresh INITIAL acquisition.
func (s *Service) ReadInitialOpeningEvidence(ctx context.Context, v Scope) (InitialOpeningEvidence, error) {
	if !s.ready(v) {
		return InitialOpeningEvidence{}, ErrInvalid
	}
	r, ok := s.repository.(ports.InitialOpeningRepository)
	if !ok {
		return InitialOpeningEvidence{}, ErrNotFound
	}
	return r.ReadInitialOpeningEvidence(ctx, v)
}
