package domain

import (
	"errors"
	"time"
)

var ErrDispatchPending = errors.New("prior dispatch outcome requires reconciliation")

// DispatchSpec is original execution identity, independent of transport retries.
type DispatchSpec struct {
	Identity                                                   Identity
	DispatchID, ProviderCallID, StepID, ConsumptionOperationID string
	RequestHash, RouteHash, ManifestHash, ContextHash          string
	PlanRevision, CallAttempt, Fence, AuthorityGeneration      uint64
	BudgetKind                                                 string
}
type DispatchBudget struct{ NormalUsed, ExtraUsed uint64 }
type DispatchConsumption struct {
	ConsumedAt time.Time
	Budget     DispatchBudget
}
type DispatchOutcome struct {
	Identity Identity
	// ResponseHash is empty when no validated response was received. Unknown
	// transport evidence never manufactures a provider response receipt.
	DispatchID, RequestHash, Outcome, ResponseHash string
}
