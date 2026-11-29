package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// Calls never send or commit. Stage reenters the common metadata-only EXCLUSIVE
// Gov -> operation/control -> funding G -> task prefix for EVERY cause.
type AuthorRuntimeBusinessClosureStore interface {
	ReadAuthorRuntimeBusinessClosure(context.Context, domain.AuthorExecutionLocator) (domain.AuthorRuntimeBusinessClosureOriginal, error)
	StageAuthorRuntimeBusinessClosure(context.Context, domain.AuthorRuntimeBusinessClosureStage) (domain.LockedAuthorRuntimeBusinessClosure, error)
	FinishAuthorRuntimeBusinessClosure(context.Context, domain.AuthorRuntimeBusinessClosureFinish) (domain.AuthorExecutionTask, error)
}
