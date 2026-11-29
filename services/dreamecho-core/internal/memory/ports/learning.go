package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

// Kept separate from Repository so older, non-learning adapters do not silently
// gain permission to admit model-generated profile facts.
type LearningRepository interface {
	InspectLearning(context.Context, domain.Scope, domain.LearningCommand, string) (domain.LearningReceipt, error)
	LoadLearningSnapshot(context.Context, domain.Scope, domain.LearningCommand) (domain.LearningSnapshot, error)
	StoreLearning(context.Context, domain.Scope, domain.LearningWrite) (domain.LearningReceipt, error)
}

type CommittedSourceRepository interface {
	RegisterCommittedSources(context.Context, domain.Scope, string, string, []string) error
	CommittedLearningStatus(context.Context, domain.Scope, string, string, string) (bool, error)
}
