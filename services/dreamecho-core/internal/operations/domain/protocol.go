package domain

import (
	"errors"
	"time"
)

var ErrInvalid = errors.New("invalid Core operation")
var ErrAuthority = errors.New("current authority continuity is unproven")
var ErrConflict = errors.New("Core operation conflict")
var ErrNotFound = errors.New("Core operation not found")
var ErrInconsistent = errors.New("inconsistent original operation")
var ErrPricePolicy = errors.New("server price policy does not authorize action")

type Scope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID string }
type Knowledge string

const (
	Committed         Knowledge = "COMMITTED"
	KnownNotCommitted Knowledge = "KNOWN_NOT_COMMITTED"
	Reconciling       Knowledge = "RECONCILING"
)

type Identity struct{ TurnID, RunID, CommitKey, InputFingerprint string }
type Attachment struct {
	DatabaseName        string
	DatabaseOID         uint32
	PostmasterStartedAt time.Time
	InRecovery          bool
}
type Authority struct {
	Generation                                                         uint64
	ClusterIdentity, DatabaseIdentity, WriterIdentity, ContinuityClass string
	ProofHash, HistoryScopeHash, DispatchBudgetScopeHash               string
	ProofExpiresAt                                                     time.Time
	OldWriterFenced, Ready                                             bool
	Attachment                                                         Attachment
}
type AuthorityEvidence struct {
	Generation      uint64
	EvidenceHash    string
	HistoryVerified bool
}
type Location struct {
	Scope                Scope
	Identity             Identity
	OperationID          string
	SessionEpoch         uint64
	CreatedAt, UpdatedAt time.Time
}
type AcceptedWork struct {
	Location             Location
	JobID, OutboxEventID string
	Fence                uint64
}
type PendingWork struct {
	Location Location
	JobID    string
	Fence    uint64
}
type Event struct {
	ID, Type, SourceID string
	Sequence, Attempt  uint64
	At                 time.Time
}
type PreparedSource struct {
	Identity                         Identity
	AttemptID, CandidateID, SourceID string
}
type Decision struct {
	Identity                                                                       Identity
	DecisionID, RequestDigest, EvidenceHash, EffectDigest                          string
	Generation, BeforeControlVersion, AfterControlVersion, PreviousFence, NewFence uint64
}
