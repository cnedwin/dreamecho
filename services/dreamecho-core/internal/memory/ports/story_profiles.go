package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type StoryProfilesReader interface {
	ReadStoryProfiles(context.Context, domain.Scope, domain.StoryProfilesQuery) (domain.StoryProfilesSnapshot, error)
}
