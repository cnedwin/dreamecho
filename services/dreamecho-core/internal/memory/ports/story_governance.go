package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type StoryGovernanceInitializer interface {
	InitializeStoryGovernance(context.Context, domain.Scope) error
}
