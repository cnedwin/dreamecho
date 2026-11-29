package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type StoryProfileCommandRepository interface {
	ReadStoryProfileCommandTarget(context.Context, domain.Scope, domain.StoryProfileTargetQuery, string) (domain.StoryProfileCommandPreview, error)
	ApplyStoryProfileCommand(context.Context, domain.Scope, domain.StoryProfileCommand, domain.StoryProfileCommandRequest) (domain.StoryProfileCommandReceipt, error)
	InspectStoryProfileCommand(context.Context, domain.Scope, domain.StoryProfileCommandOriginalQuery) (domain.StoryProfileCommandReceipt, error)
}
