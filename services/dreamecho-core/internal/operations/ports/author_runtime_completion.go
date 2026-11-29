package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// All calls use the caller's actual session/UOW. No method sends or commits.
type AuthorRuntimeCompletionStore interface {
	ReadAuthorRuntimeCompletion(context.Context, domain.AuthorExecutionLocator) (domain.AuthorRuntimeCompletionOriginal, error)
	StageAuthorRuntimeCompletion(context.Context, domain.AuthorRuntimeCompletionStage) error
	FinishAuthorRuntimeCompletion(context.Context, domain.AuthorRuntimeCompletionWrite) (domain.AuthorExecutionTask, error)
}
