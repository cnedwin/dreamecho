package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type StoryProfilesQuery = domain.StoryProfilesQuery
type StoryProfilesSnapshot = domain.StoryProfilesSnapshot

const StoryProfilesProtocol = domain.StoryProfilesProtocol

func (s *Service) ReadStoryProfiles(ctx context.Context, scope Scope, query StoryProfilesQuery) (StoryProfilesSnapshot, error) {
	if !s.ready(scope) || !typedID(query.ObserverID, "character") || !typedID(query.SceneID, "scene") || query.WorldRevision > 9007199254740991 {
		return StoryProfilesSnapshot{}, ErrInvalid
	}
	r, ok := s.repository.(ports.StoryProfilesReader)
	if !ok {
		return StoryProfilesSnapshot{}, ErrNotFound
	}
	return r.ReadStoryProfiles(ctx, scope, query)
}
