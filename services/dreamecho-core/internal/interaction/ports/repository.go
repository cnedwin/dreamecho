package ports

import (
	"context"
	"errors"

	"dreamecho.local/core/internal/interaction/domain"
)

var (
	ErrNotFound            = errors.New("original turn not found")
	ErrConflict            = errors.New("turn control conflict")
	ErrOriginConflict      = errors.New("original idempotency identity conflict")
	ErrPlaytestTurnLimit   = errors.New("private playtest accepted turn budget exhausted")
	ErrPlaytestUnavailable = errors.New("private playtest entry unavailable")
)

// These command and projection values contain no private input or result body.
type Scope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID string }
type Identity struct{ TurnID, RunID, CommitKey, InputFingerprint string }
type Admission struct {
	RetailQuoteID                                string
	Identity                                     Identity
	OperationID, ClientMessageID, IdempotencyKey string
	ExpectedRevision, AcceptedRevision           uint64
	QuoteID                                      string
	ReservedUnits                                uint64
	InputSourceID, Locale                        string
	AuthorityGeneration, Fence                   uint64
}
type Accepted struct {
	RetailQuoteID                                string
	Identity                                     Identity
	OperationID, ClientMessageID, IdempotencyKey string
	ExpectedRevision, AcceptedRevision           uint64
	QuoteID                                      string
	ReservedUnits                                uint64
	InputSourceID, Locale                        string
	AuthorityGeneration, Fence, ControlVersion   uint64
	BusinessOutcome, ExecutionStatus             string
}
type PreparedCandidate struct {
	Identity                                                            Identity
	CommitAttemptID, ProposalDigest, CandidateRef, CandidateContentHash string
	SourceManifestID, SourceManifestHash, ContextReceiptID              string
	PlanRevision, ExpectedRevision, Fence, AuthorityGeneration          uint64
}
type Receipt struct {
	Identity                                                                 Identity
	ReceiptID, SettlementID, ResultSourceID, ProposalDigest, CommitAttemptID string
	AuthorityGeneration, WorldRevisionAfter, CapturedUnits                   uint64
}
type AbortReceipt struct {
	Identity                                                                       Identity
	AbortDecisionID, ReleaseOperationID, DecisionID, AuthorityEvidenceHash, Reason string
	ClosedFence, NextFence, ControlVersion, ReleasedUnits                          uint64
}

// CommitProof carries references already checked by the owning Core coordinator
// under the common authority/branch/turn/resource/account lock chain.
type CommitProof struct {
	Identity                                               Identity
	Prepared                                               PreparedCandidate
	ReceiptID, SettlementID, ResultSourceID                string
	AuthorityGeneration, WorldRevisionAfter, CapturedUnits uint64
	ReservationVerified, WorldVerified, SettlementVerified bool
}

// NegativeProof is not produced by a missing receipt. Only the Core coordinator
// may supply it after checking current authority history and excluding the writer.
type NegativeProof struct {
	Identity                                                                                     Identity
	DecisionID, AbortDecisionID, ReleaseOperationID, AuthorityEvidenceHash                       string
	AuthorityGeneration, ExpectedControlVersion, ClosedFence, NextFence                          uint64
	OriginalWriterExcluded, CurrentAuthorityHistoryVerified, NoCommitReceipt, NoCommittedEffects bool
}
type ControlSnapshot struct {
	Accepted                                               Accepted
	Identity                                               Identity
	BusinessOutcome, ExecutionStatus, CommitStatus         string
	Fence, AuthorityGeneration, ControlVersion             uint64
	ReservedUnits, CapturedUnits, ReleasedUnits, HeldUnits uint64
	Prepared                                               *PreparedCandidate
	Receipt                                                *Receipt
	AbortReceipt                                           *AbortReceipt
}
type Closure struct {
	Snapshot ControlSnapshot
	// These obligations must be fulfilled through their owning facades in the
	// same unit of work; deferred database checks reject incomplete closure.
	BranchReleaseRequired, CommerceClosureRequired, OutboxRequired bool
}

// Record is private to interaction's application/adapter boundary. Domain values
// must never cross another module's facade.
type Record struct {
	Accepted       Accepted
	State          domain.StateSnapshot
	Prepared       PreparedCandidate
	ResultSourceID string
}
type Repository interface {
	Accept(context.Context, Scope, Admission) error
	FindOriginal(context.Context, Scope, string, string) (*Accepted, error)
	FindByRun(context.Context, Scope, string) (*Accepted, error)
	ReadSnapshot(context.Context, Scope, Identity) (Record, error)
	LockTurn(context.Context, Scope, Identity) (Record, error)
	Prepare(context.Context, Scope, uint64, domain.StateSnapshot, PreparedCandidate) error
	ReadReceipt(context.Context, Scope, Identity) (*Receipt, error)
	Commit(context.Context, Scope, uint64, domain.StateSnapshot, CommitProof) error
	Abort(context.Context, Scope, uint64, domain.StateSnapshot, NegativeProof) error
}
