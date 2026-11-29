package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"time"
)

// All methods use the caller's actual UOW. No user/token, input/result body or
// supplier call is retained here. Positive phases retain Content governance
// before LockTask; claim/renew/exclusion never acquire new Content locks later.
type AuthorExecutionStore interface {
	ReadService(context.Context, string, string, uint64) (domain.AuthorExecutionServiceRegistration, error)
	ReadInfrastructure(context.Context, domain.Scope) (domain.AuthorExecutionInfrastructure, error)
	ReadClock(context.Context) (time.Time, error)
	LocateTask(context.Context, domain.Scope, string) (domain.AuthorExecutionLocator, error)
	AppendTask(context.Context, domain.AuthorExecutionPendingTask) (domain.AuthorExecutionTask, error)
	ReadTask(context.Context, domain.AuthorExecutionLocator) (domain.AuthorExecutionTask, error)
	LockTask(context.Context, domain.AuthorExecutionLocator) (domain.AuthorExecutionTask, error)
	ClaimTask(context.Context, domain.AuthorExecutionClaim) (domain.AuthorExecutionTask, error)
	RenewTask(context.Context, domain.AuthorExecutionRenew) (domain.AuthorExecutionTask, error)
	BindClaim(context.Context, domain.AuthorExecutionLease) error
	AppendLocalEvent(context.Context, domain.AuthorExecutionLocalEvent) error
	ExcludeUndispatched(context.Context, domain.AuthorExecutionExclusionRequest) (domain.AuthorExecutionExclusion, error)
	FinishTask(context.Context, domain.AuthorExecutionCompletion) (domain.AuthorExecutionTask, error)
}
type AuthorExecutionDiscovery interface {
	DiscoveryWitness(context.Context) (domain.AuthorExecutionDiscoveryWitness, error)
	Discover(context.Context, uint32) ([]domain.AuthorExecutionLocator, error)
}
