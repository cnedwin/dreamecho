package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// All writes follow authority -> governance -> branch -> turn -> job. LockJob
// must only be called after the owning Core coordinator acquired turn controls.
type WorkerStore interface {
	AssignJob(context.Context, domain.Scope, domain.Identity, string, string, uint64) error
	GetJob(context.Context, domain.Scope, domain.Identity, string) (domain.WorkerJob, error)
	LockJob(context.Context, domain.Scope, domain.Identity, string) (domain.WorkerJob, error)
	ClaimJob(context.Context, domain.Scope, domain.WorkerClaim) (domain.WorkerJob, error)
	RenewJob(context.Context, domain.Scope, domain.WorkerRenew) (domain.WorkerJob, error)
	MarkJobReconciling(context.Context, domain.Scope, domain.WorkerLeaseMatch, string) error
	MarkJobDeadLetter(context.Context, domain.Scope, domain.WorkerLeaseMatch, string) error
}

// Discovery uses a separate real service login and only assigned metadata.
// Discovery never obtains an execution or commit permission.
type WorkerDiscovery interface {
	DiscoveryWitness(context.Context) (domain.WorkerDiscoveryWitness, error)
	Discover(context.Context, uint32) ([]domain.WorkerLocator, error)
}
