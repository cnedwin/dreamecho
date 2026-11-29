package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"time"
)

// Caller-UOW metadata only. Implementations recheck actual assigned writer and
// operation prefix; copied DTOs and CreatedInThisTransaction confer no authority.
type PerformanceRoutingStore interface {
	ReadRoutingClock(context.Context) (time.Time, error)
	InspectRoutingAttemptOriginal(context.Context, domain.RoutingOriginalAuthority, domain.RoutingAttemptOriginalQuery) (domain.RoutingAttemptOriginalResult, error)
	LockRoutingAttemptPrefix(context.Context, domain.RoutingAdmissionAuthority) (domain.LockedRoutingOperation, error)
	ReadLockedRoutingCandidates(context.Context, domain.RoutingAdmissionAuthority, domain.RoutingFrozenSelection, domain.RoutingHealthLockSet) (domain.LockedRoutingCandidates, error)
	AppendRoutingAttempt(context.Context, domain.PreparedRoutingAttempt) (domain.StoredRoutingAttempt, error)
	AppendRoutingExecutionEvidence(context.Context, domain.PreparedRoutingEvidence) (domain.RoutingExecutionEvidenceReceipt, error)
	AppendRoutingHealthEvent(context.Context, domain.PreparedRoutingHealthEvent) (domain.RoutingHealthRecord, error)
	ReadRoutingAttemptCurrent(context.Context, domain.RoutingOriginalAuthority, domain.RoutingAttemptOriginalQuery) (domain.RoutingAttemptCurrent, error)
	ReadRegisteredRoutingDeployment(context.Context, domain.RoutingDeploymentLookup) (domain.RoutingDeploymentWitness, error)
}

// Routing dependencies expose only the metadata reads this cut requires.
type RoutingAuthorityReader interface {
	Authority(context.Context, domain.Scope, bool) (domain.Authority, error)
}

type RoutingAuthorTaskReader interface {
	LocateTask(context.Context, domain.Scope, string) (domain.AuthorExecutionLocator, error)
	ReadTask(context.Context, domain.AuthorExecutionLocator) (domain.AuthorExecutionTask, error)
}
