package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// Methods run in the caller's actual UOW. No recovery method returns a permit.
type AuthorCapabilityStore interface {
	StoreAuthorCapabilityQuote(context.Context, domain.AuthorCapabilityFrozenQuote) error
	LockAuthorCapability(context.Context, domain.AuthorExecutionLease) (domain.AuthorCapabilitySnapshot, error)
	ConsumeAuthorCapability(context.Context, domain.AuthorCapabilityConsumption) (bool, error)
	ObserveAuthorCapability(context.Context, domain.AuthorCapabilityObservation) error
	StageAuthorCapabilityCompletion(context.Context, domain.AuthorCapabilityCompletion) error
	FinishAuthorCapabilityCompletion(context.Context, domain.AuthorCapabilityCompletion) (domain.AuthorExecutionTask, error)
	ReadAuthorCapabilityCompletion(context.Context, domain.AuthorExecutionLocator) (domain.AuthorRuntimeCompletionOriginal, error)
}

type AuthorCapabilityInitialStore interface {
	ReadAuthorCapabilityInitial(context.Context, domain.AuthorExecutionLease) (domain.AuthorCapabilityInitialData, error)
}
