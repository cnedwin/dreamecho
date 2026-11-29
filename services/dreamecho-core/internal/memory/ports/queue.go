package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type LearningQueueRepository interface {
	EnqueueLearning(context.Context, domain.Scope, domain.LearningJobCommand) error
	ReadLearningJob(context.Context, domain.Scope, string) (domain.LearningJob, error)
	ClaimLearningJob(context.Context, domain.Scope, domain.LearningJobClaim) (domain.LearningJob, error)
	AdvanceLearningJob(context.Context, domain.Scope, domain.LearningJobAdvance) (domain.LearningJob, error)
}

type LearningJobDiscovery interface {
	DiscoverLearning(context.Context, string, string, uint32) ([]domain.LearningJobLocator, error)
}
