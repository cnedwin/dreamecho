package domain

import (
	"encoding/json"
	"time"
)

// Private World metadata, independent of AUTHOR operation identities.
type PlayerTurnScope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID string }
type PlayerTurnActor struct {
	Scope                              PlayerTurnScope
	SessionEpoch, AuthorizationVersion uint64
	SubjectExpiresAt                   string
}
type PlayerTurnIdentity struct{ TurnID, RunID, OperationID, CommitKey, RequestFingerprint string }
type PlayerTurnAcceptance struct{ QuoteID, QuoteTag, PriceVersion, TaskHash string }
type PlayerTurnCommand struct {
	Actor                            PlayerTurnActor
	Identity                         PlayerTurnIdentity
	Acceptance                       PlayerTurnAcceptance
	InputSourceID, InputHash         string
	InputCanonicalBytes              uint64
	PrivateCompilerPolicy            *string
	ApprovedExperimentCompilerPolicy *string
	AuthorityGeneration              uint64
	// Already selected from the actual private S1 snapshot. Store independently
	// compares route/model/selection with that actual source; self-hash is no grant.
	CanonicalRouteJSON json.RawMessage
}
type PlayerTurnFundingLock struct {
	Quote PersistPerformanceQuote
	Usage []PerformanceQuotaUsage
	Now   time.Time
}
type PlayerTurnAdmission struct {
	Command                               PlayerTurnCommand
	ReservationID                         string
	ChargeUnits                           CreditUnits
	ChargeKind, RouteHash, AllocationHash string
	CanonicalAllocationsJSON              json.RawMessage
	CreatedAt                             time.Time
}
