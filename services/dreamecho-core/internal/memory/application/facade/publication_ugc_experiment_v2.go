package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

// This method is only called by the actual entry coordinator after the separate
// Content read. There is no browser endpoint accepting private configuration.
func (s *Service) InstallApprovedExperimentBootstrapV2(ctx context.Context, scope Scope, c ApprovedCharacterBootstrap) (CharacterBootstrapProjection, error) {
	if !s.ready(scope) || !typedID(c.CharacterID, "character") || len(c.BehaviorJSON) < 2 || len(c.BehaviorJSON) > 122880 || len(c.InitialKnowledgeSources) != 0 {
		return CharacterBootstrapProjection{}, ErrInvalid
	}
	r, ok := s.repository.(interface {
		InstallApprovedExperimentBootstrapV2(context.Context, domain.Scope, domain.ApprovedCharacterBootstrap) (domain.CharacterBootstrapProjection, error)
	})
	if !ok {
		return CharacterBootstrapProjection{}, ErrInvalid
	}
	return r.InstallApprovedExperimentBootstrapV2(ctx, scope, c)
}
