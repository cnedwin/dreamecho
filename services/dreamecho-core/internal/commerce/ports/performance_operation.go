package ports

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"time"
)

type PerformanceWalletRead = domain.PerformanceWalletSnapshot

// All methods participate in the caller's current UOW. Fresh admission already
// retains actual auth/S1/account + Content governance/DAG/editor source prefix.
// Funding lock owns/reenters actual operation control -> ownerG -> quote ->
// sorted complete quota windows -> sorted existing wallets -> reservation.
// Exact originals return before fresh source/readiness/capacity checks. Terminal
// uses current assigned worker/writer proof, never current user role or S1/S2B.
type PerformanceOperationStore interface {
	FindPerformanceAdmissionByKey(context.Context, domain.PerformanceOperationActor, string) (domain.StoredPerformanceAdmissionOriginal, error)
	InspectPerformanceAdmission(context.Context, domain.PerformanceOperationActor, domain.PerformanceAdmissionOriginalQuery) (domain.StoredPerformanceAdmissionOriginal, error)
	ReadPerformanceQuoteForAcceptance(context.Context, domain.PerformanceOperationActor, string) (domain.PerformanceQuoteRecord, error)
	ReadPerformanceOperationClock(context.Context) (time.Time, error)
	LockPerformanceAdmissionFunding(context.Context, domain.PerformanceOperationActor, domain.PerformanceAdmissionFundingRequest) (domain.LockedPerformanceAdmissionFunding, error)
	AppendPerformanceAdmission(context.Context, domain.PerformanceOperationActor, domain.PersistPerformanceAdmission) (domain.StoredPerformanceAdmissionOriginal, error)
	ReadPerformanceOperationState(context.Context, domain.PerformanceOperationActor, string) (domain.StoredPerformanceOperationState, error)
	ReadPerformanceWorkerOperationState(context.Context, domain.PerformanceTerminalActor, string) (domain.StoredPerformanceOperationState, error)
	PreparePerformanceOperationResult(context.Context, domain.PerformanceTerminalActor, domain.PerformanceGeneratedResultReference, string) (domain.PerformanceControlWitness, error)
	InspectPerformanceTerminal(context.Context, domain.PerformanceOperationActor, domain.PerformanceTerminalOriginalQuery) (domain.StoredPerformanceTerminalOriginal, error)
	InspectPerformanceWorkerTerminal(context.Context, domain.PerformanceTerminalActor, domain.PerformanceTerminalOriginalQuery) (domain.StoredPerformanceTerminalOriginal, error)
	ApplyPerformanceTerminal(context.Context, domain.PerformanceTerminalActor, domain.PersistPerformanceTerminal) (domain.StoredPerformanceTerminalOriginal, error)
	InspectPerformanceCancellation(context.Context, domain.PerformanceOperationActor, domain.PerformanceCancellationOriginalQuery) (domain.StoredPerformanceCancellationOriginal, error)
	AppendPerformanceCancellation(context.Context, domain.PerformanceOperationActor, domain.PersistPerformanceCancellation) (domain.StoredPerformanceCancellationOriginal, error)
	ReadPerformanceOperationWallet(context.Context, domain.PerformanceOperationActor) (PerformanceWalletRead, error)
}
