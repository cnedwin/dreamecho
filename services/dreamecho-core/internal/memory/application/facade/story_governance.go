package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/ports"
)

// New V5 stories remember authorized fictional experiences by default. Existing
// learning opt-outs, erasure blocks and account preferences remain authoritative.
func (s *Service) InitializeStoryGovernance(ctx context.Context, v Scope) error {
	if !s.ready(v) {
		return ErrInvalid
	}
	r, ok := s.repository.(ports.StoryGovernanceInitializer)
	if !ok {
		return ErrInvalid
	}
	return r.InitializeStoryGovernance(ctx, v)
}
