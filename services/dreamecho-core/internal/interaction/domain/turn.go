package domain

import (
	"errors"
	"regexp"
)

const MaxSafeCounter uint64 = 9007199254740991
const MaxCreditUnits uint64 = 999999999999999999

var (
	ErrInvalid           = errors.New("invalid domain value")
	ErrStaleFence        = errors.New("stale execution or control identity")
	ErrTerminal          = errors.New("operation is terminal")
	ErrProofRequired     = errors.New("verified negative evidence required")
	ErrReceiptMismatch   = errors.New("original operation or receipt mismatch")
	ErrPreparedImmutable = errors.New("prepared identity is immutable")
	ErrOverflow          = errors.New("bounded counter overflow")
)

var opaqueSuffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func validID(v, kind string) bool {
	prefix := "de_" + kind + "_"
	return len(v) == len(prefix)+26 && v[:len(prefix)] == prefix && opaqueSuffix.MatchString(v[len(prefix):])
}
func validHash(v string) bool { return digestPattern.MatchString(v) }
func bounded(v uint64) bool   { return v <= MaxSafeCounter }

type Identity struct{ TurnID, RunID, CommitKey, InputFingerprint string }

func NewIdentity(turnID, runID, commitKey, inputFingerprint string) (Identity, error) {
	v := Identity{turnID, runID, commitKey, inputFingerprint}
	return v, v.Validate()
}
func (i Identity) Validate() error {
	if !validID(i.TurnID, "turn") || !validID(i.RunID, "run") || !validID(i.CommitKey, "commit") || !validHash(i.InputFingerprint) {
		return ErrInvalid
	}
	return nil
}

type BusinessOutcome string

const (
	Open      BusinessOutcome = "open"
	Committed BusinessOutcome = "committed"
	Aborted   BusinessOutcome = "aborted"
)

type ExecutionStatus string

const (
	Accepted            ExecutionStatus = "accepted"
	Running             ExecutionStatus = "running"
	Reconciling         ExecutionStatus = "reconciling"
	ExecutionCommitted  ExecutionStatus = "committed"
	ExecutionFailed     ExecutionStatus = "failed"
	ExecutionConflicted ExecutionStatus = "conflicted"
	ExecutionCancelled  ExecutionStatus = "cancelled"
	ExecutionExpired    ExecutionStatus = "expired"
	ExecutionRejected   ExecutionStatus = "rejected"
)

type CommitStatus string

const (
	CommitNotStarted  CommitStatus = "not_started"
	CommitReconciling CommitStatus = "reconciling"
	CommitCommitted   CommitStatus = "committed"
	KnownRolledBack   CommitStatus = "known_rolled_back"
)

type DeliveryStatus string

const (
	DeliveryPending DeliveryStatus = "pending"
	DeliveryReady   DeliveryStatus = "ready"
	DeliveryFailed  DeliveryStatus = "failed"
	DeliveryRevoked DeliveryStatus = "revoked"
)

type AbortReason string

const (
	AbortFailed     AbortReason = "failed"
	AbortConflicted AbortReason = "conflicted"
	AbortCancelled  AbortReason = "cancelled"
	AbortExpired    AbortReason = "expired"
	AbortRejected   AbortReason = "rejected"
)

func (r AbortReason) valid() bool {
	switch r {
	case AbortFailed, AbortConflicted, AbortCancelled, AbortExpired, AbortRejected:
		return true
	}
	return false
}

type Reservation struct{ ReservedUnits, CapturedUnits, ReleasedUnits, HeldUnits uint64 }

func NewReservation(units uint64) (Reservation, error) {
	r := Reservation{ReservedUnits: units, HeldUnits: units}
	return r, r.Validate()
}
func (r Reservation) Validate() error {
	if r.ReservedUnits > MaxCreditUnits || r.CapturedUnits > r.ReservedUnits || r.ReleasedUnits > r.ReservedUnits-r.CapturedUnits || r.HeldUnits != r.ReservedUnits-r.CapturedUnits-r.ReleasedUnits {
		return ErrInvalid
	}
	return nil
}
func (r Reservation) CloseCommitted(captured uint64) (Reservation, error) {
	if e := r.Validate(); e != nil {
		return Reservation{}, e
	}
	if r.CapturedUnits != 0 || r.ReleasedUnits != 0 || r.HeldUnits != r.ReservedUnits || captured > r.ReservedUnits {
		return Reservation{}, ErrInvalid
	}
	return Reservation{ReservedUnits: r.ReservedUnits, CapturedUnits: captured, ReleasedUnits: r.ReservedUnits - captured}, nil
}
func (r Reservation) CloseAborted() (Reservation, error) {
	if e := r.Validate(); e != nil {
		return Reservation{}, e
	}
	if r.CapturedUnits != 0 {
		return Reservation{}, ErrInvalid
	}
	return Reservation{ReservedUnits: r.ReservedUnits, ReleasedUnits: r.ReservedUnits}, nil
}

// PreparedIdentity is an immutable local candidate identity. It grants no dispatch.
type PreparedIdentity struct {
	Identity                                                                                                 Identity
	CommitAttemptID, ProposalDigest, CandidateID, CandidateContentHash, SourceManifestHash, ContextReceiptID string
	PlanRevision, ExpectedWorldRevision, ExpectedFence, ExpectedAuthorityGeneration                          uint64
}

func (p PreparedIdentity) Validate() error {
	if p.Identity.Validate() != nil || !validID(p.CommitAttemptID, "commitattempt") || !validID(p.CandidateID, "candidate") || !validID(p.ContextReceiptID, "context") || !validHash(p.ProposalDigest) || !validHash(p.CandidateContentHash) || !validHash(p.SourceManifestHash) || !bounded(p.PlanRevision) || !bounded(p.ExpectedWorldRevision) || !bounded(p.ExpectedFence) || !bounded(p.ExpectedAuthorityGeneration) {
		return ErrInvalid
	}
	return nil
}

// CommitProof is the application-validated atomic settlement input; database,
// world, source, permission and continuity validation remain application duties.
type CommitProof struct {
	Identity                                               Identity
	Prepared                                               PreparedIdentity
	ReceiptID, SettlementID                                string
	AuthorityGeneration, WorldRevisionAfter, CapturedUnits uint64
}

// NegativeProof is evidence already verified by Core under its authority and
// control locks. These values cannot verify a database or establish history
// continuity: an adapter must obtain actual evidence before constructing it.
// In particular, absence of a receipt alone is insufficient.
type NegativeProof struct {
	Identity                                                                                     Identity
	DecisionID, AbortDecisionID, ReleaseOperationID, AuthorityEvidenceHash                       string
	AuthorityGeneration, ExpectedControlVersion, ClosedFence, NextFence                          uint64
	OriginalWriterExcluded, CurrentAuthorityHistoryVerified, NoCommitReceipt, NoCommittedEffects bool
}

type AbortReceipt struct {
	Identity                                                               Identity
	AbortDecisionID, ReleaseOperationID, DecisionID, AuthorityEvidenceHash string
	Reason                                                                 AbortReason
	ClosedFence, ControlVersion, ReleasedUnits                             uint64
}

// StateSnapshot contains value fields only; callers cannot mutate State through
// returned snapshots. RestoreState rejects inconsistent persisted aggregates.
type StateSnapshot struct {
	Identity                                   Identity
	Outcome                                    BusinessOutcome
	Execution                                  ExecutionStatus
	CommitStatus                               CommitStatus
	Delivery                                   DeliveryStatus
	Fence, AuthorityGeneration, ControlVersion uint64
	Reservation                                Reservation
	Prepared                                   PreparedIdentity
	HasPrepared                                bool
	CommitReceipt                              CommitProof
	HasCommitReceipt                           bool
	AbortReceipt                               AbortReceipt
	HasAbortReceipt                            bool
	NoFurtherDispatch                          bool
}
type State struct{ value StateSnapshot }

func NewState(identity Identity, fence, authorityGeneration uint64, reservation Reservation) (State, error) {
	return RestoreState(StateSnapshot{Identity: identity, Outcome: Open, Execution: Accepted, CommitStatus: CommitNotStarted, Delivery: DeliveryPending, Fence: fence, AuthorityGeneration: authorityGeneration, Reservation: reservation})
}
func RestoreState(v StateSnapshot) (State, error) {
	if v.Identity.Validate() != nil || !bounded(v.Fence) || !bounded(v.AuthorityGeneration) || !bounded(v.ControlVersion) || v.Reservation.Validate() != nil {
		return State{}, ErrInvalid
	}
	if (!v.HasPrepared && v.Prepared != (PreparedIdentity{})) || (!v.HasCommitReceipt && v.CommitReceipt != (CommitProof{})) || (!v.HasAbortReceipt && v.AbortReceipt != (AbortReceipt{})) {
		return State{}, ErrInvalid
	}
	switch v.Delivery {
	case DeliveryPending, DeliveryReady, DeliveryFailed, DeliveryRevoked:
	default:
		return State{}, ErrInvalid
	}
	if v.HasPrepared && (v.Prepared.Validate() != nil || v.Prepared.Identity != v.Identity) {
		return State{}, ErrInvalid
	}
	if v.NoFurtherDispatch && !v.HasPrepared {
		return State{}, ErrInvalid
	}
	switch v.Outcome {
	case Open:
		if v.HasAbortReceipt || v.HasCommitReceipt || v.Reservation.CapturedUnits != 0 || v.Reservation.ReleasedUnits != 0 || v.Reservation.HeldUnits != v.Reservation.ReservedUnits || v.Delivery != DeliveryPending {
			return State{}, ErrInvalid
		}
		if v.Execution == Reconciling {
			if v.CommitStatus != CommitReconciling {
				return State{}, ErrInvalid
			}
		} else if (v.Execution != Accepted && v.Execution != Running) || v.CommitStatus != CommitNotStarted {
			return State{}, ErrInvalid
		}
		if v.HasPrepared && (v.Prepared.ExpectedFence != v.Fence || v.Prepared.ExpectedAuthorityGeneration != v.AuthorityGeneration) {
			return State{}, ErrInvalid
		}
	case Committed:
		p := v.CommitReceipt
		if !v.HasCommitReceipt || v.HasAbortReceipt || !v.HasPrepared || v.Execution != ExecutionCommitted || v.CommitStatus != CommitCommitted || v.Reservation.HeldUnits != 0 || p.Identity != v.Identity || p.Prepared != v.Prepared || p.CapturedUnits != v.Reservation.CapturedUnits || validateCommit(p, v.Prepared) != nil {
			return State{}, ErrInvalid
		}
	case Aborted:
		r := v.AbortReceipt
		if v.HasCommitReceipt || !v.HasAbortReceipt || !r.Reason.valid() || v.Execution != ExecutionStatus(r.Reason) || v.CommitStatus != KnownRolledBack || v.Reservation.HeldUnits != 0 || v.Reservation.CapturedUnits != 0 || r.ReleasedUnits != v.Reservation.ReservedUnits || r.Identity != v.Identity || !validID(r.AbortDecisionID, "abortdecision") || !validID(r.ReleaseOperationID, "operation") || !validID(r.DecisionID, "decision") || !validHash(r.AuthorityEvidenceHash) || r.ControlVersion != v.ControlVersion || r.ClosedFence >= v.Fence || v.Delivery != DeliveryPending {
			return State{}, ErrInvalid
		}
	default:
		return State{}, ErrInvalid
	}
	return State{v}, nil
}
func (s State) Snapshot() StateSnapshot     { return s.value }
func (s State) Identity() Identity          { return s.value.Identity }
func (s State) Outcome() BusinessOutcome    { return s.value.Outcome }
func (s State) Execution() ExecutionStatus  { return s.value.Execution }
func (s State) CommitStatus() CommitStatus  { return s.value.CommitStatus }
func (s State) Delivery() DeliveryStatus    { return s.value.Delivery }
func (s State) Fence() uint64               { return s.value.Fence }
func (s State) AuthorityGeneration() uint64 { return s.value.AuthorityGeneration }
func (s State) ControlVersion() uint64      { return s.value.ControlVersion }
func (s State) Reservation() Reservation    { return s.value.Reservation }

func (s State) next() (StateSnapshot, error) {
	if s.value.Outcome != Open {
		return StateSnapshot{}, ErrTerminal
	}
	if s.value.ControlVersion == MaxSafeCounter {
		return StateSnapshot{}, ErrOverflow
	}
	v := s.value
	v.ControlVersion++
	return v, nil
}
func (s State) Start() (State, error) {
	if s.value.Execution == Reconciling {
		return State{}, ErrProofRequired
	}
	v, e := s.next()
	if e != nil {
		return State{}, e
	}
	v.Execution = Running
	return RestoreState(v)
}
func (s State) MarkReconciling() (State, error) {
	v, e := s.next()
	if e != nil {
		return State{}, e
	}
	v.Execution = Reconciling
	v.CommitStatus = CommitReconciling
	return RestoreState(v)
}
func (s State) Prepare(p PreparedIdentity) (State, error) {
	if s.value.Outcome != Open {
		return State{}, ErrTerminal
	}
	if s.value.HasPrepared {
		if s.value.Prepared == p {
			return s, nil
		}
		return State{}, ErrPreparedImmutable
	}
	if s.value.Execution == Reconciling {
		return State{}, ErrProofRequired
	}
	if p.Validate() != nil {
		return State{}, ErrInvalid
	}
	if p.Identity != s.value.Identity {
		return State{}, ErrReceiptMismatch
	}
	if p.ExpectedFence != s.value.Fence || p.ExpectedAuthorityGeneration != s.value.AuthorityGeneration {
		return State{}, ErrStaleFence
	}
	v, e := s.next()
	if e != nil {
		return State{}, e
	}
	v.Prepared = p
	v.HasPrepared = true
	v.Execution = Running
	return RestoreState(v)
}
func validateCommit(p CommitProof, prepared PreparedIdentity) error {
	if p.Identity != prepared.Identity || p.Prepared != prepared {
		return ErrReceiptMismatch
	}
	if !validID(p.ReceiptID, "receipt") || !validID(p.SettlementID, "settlement") || p.Prepared.Validate() != nil || !bounded(p.WorldRevisionAfter) || p.CapturedUnits > MaxCreditUnits {
		return ErrInvalid
	}
	if p.AuthorityGeneration != prepared.ExpectedAuthorityGeneration {
		return ErrStaleFence
	}
	if p.WorldRevisionAfter <= prepared.ExpectedWorldRevision {
		return ErrInvalid
	}
	return nil
}
func (s State) Commit(p CommitProof) (State, error) {
	if s.value.Outcome == Committed {
		if s.value.CommitReceipt == p {
			return s, nil
		}
		return State{}, ErrReceiptMismatch
	}
	if s.value.Outcome == Aborted {
		return State{}, ErrTerminal
	}
	if p.Identity != s.value.Identity {
		return State{}, ErrReceiptMismatch
	}
	if !s.value.HasPrepared {
		return State{}, ErrInvalid
	}
	if e := validateCommit(p, s.value.Prepared); e != nil {
		return State{}, e
	}
	if s.value.Prepared.ExpectedFence != s.value.Fence || p.AuthorityGeneration != s.value.AuthorityGeneration {
		return State{}, ErrStaleFence
	}
	r, e := s.value.Reservation.CloseCommitted(p.CapturedUnits)
	if e != nil {
		return State{}, e
	}
	v, e := s.next()
	if e != nil {
		return State{}, e
	}
	v.Outcome = Committed
	v.Execution = ExecutionCommitted
	v.CommitStatus = CommitCommitted
	v.Reservation = r
	v.CommitReceipt = p
	v.HasCommitReceipt = true
	return RestoreState(v)
}
func (s State) validateNegative(p NegativeProof) error {
	if p.Identity != (Identity{}) && p.Identity != s.value.Identity {
		return ErrReceiptMismatch
	}
	if p.Identity.Validate() != nil || !validID(p.DecisionID, "decision") || !validHash(p.AuthorityEvidenceHash) || !p.OriginalWriterExcluded || !p.CurrentAuthorityHistoryVerified || !p.NoCommitReceipt || !p.NoCommittedEffects {
		return ErrProofRequired
	}
	if p.AuthorityGeneration != s.value.AuthorityGeneration || p.ExpectedControlVersion != s.value.ControlVersion || p.ClosedFence != s.value.Fence || p.NextFence <= p.ClosedFence || !bounded(p.NextFence) {
		return ErrStaleFence
	}
	return nil
}
func (s State) Abort(p NegativeProof, reason AbortReason) (State, error) {
	if s.value.Outcome == Committed {
		return State{}, ErrTerminal
	}
	if s.value.Outcome == Aborted {
		r := s.value.AbortReceipt
		if r.Identity == p.Identity && r.AbortDecisionID == p.AbortDecisionID && r.ReleaseOperationID == p.ReleaseOperationID && r.DecisionID == p.DecisionID && r.Reason == reason && r.ClosedFence == p.ClosedFence && r.AuthorityEvidenceHash == p.AuthorityEvidenceHash && p.NextFence == s.value.Fence && p.AuthorityGeneration == s.value.AuthorityGeneration && r.ControlVersion > 0 && p.ExpectedControlVersion == r.ControlVersion-1 {
			return s, nil
		}
		return State{}, ErrReceiptMismatch
	}
	if !reason.valid() {
		return State{}, ErrInvalid
	}
	if e := s.validateNegative(p); e != nil {
		return State{}, e
	}
	if !validID(p.AbortDecisionID, "abortdecision") || !validID(p.ReleaseOperationID, "operation") {
		return State{}, ErrProofRequired
	}
	v, e := s.next()
	if e != nil {
		return State{}, e
	}
	r, e := v.Reservation.CloseAborted()
	if e != nil {
		return State{}, e
	}
	v.Outcome = Aborted
	v.Execution = ExecutionStatus(reason)
	v.CommitStatus = KnownRolledBack
	v.Reservation = r
	v.Fence = p.NextFence
	v.HasAbortReceipt = true
	v.AbortReceipt = AbortReceipt{Identity: v.Identity, AbortDecisionID: p.AbortDecisionID, ReleaseOperationID: p.ReleaseOperationID, DecisionID: p.DecisionID, AuthorityEvidenceHash: p.AuthorityEvidenceHash, Reason: reason, ClosedFence: p.ClosedFence, ControlVersion: v.ControlVersion, ReleasedUnits: r.ReleasedUnits}
	return RestoreState(v)
}
