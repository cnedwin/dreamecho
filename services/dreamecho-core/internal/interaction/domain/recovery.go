package domain

type ContinuationDecision struct {
	Identity                                                                                                         Identity
	DecisionID, AuthorityEvidenceHash                                                                                string
	BeforeControlVersion, AfterControlVersion, ClosedFence, NextFence, PriorAuthorityGeneration, AuthorityGeneration uint64
}
type Continuation struct {
	State            State
	PreviousPrepared PreparedIdentity
	Decision         ContinuationDecision
}

// Continue returns the complete value transition an adapter must apply under one
// control transaction: supersede the previous prepare, insert the new immutable
// identity, advance the fence and CAS the active pointer. It cannot establish
// authority continuity itself. If that transaction's answer is unknown, inspect
// its original DecisionID; do not execute this command again speculatively.
func (s State) Continue(proof NegativeProof, next PreparedIdentity) (Continuation, error) {
	if s.Outcome() != Open {
		return Continuation{}, ErrTerminal
	}
	if e := s.validateNegative(proof); e != nil {
		return Continuation{}, e
	}
	if !s.value.HasPrepared || next.Validate() != nil {
		return Continuation{}, ErrInvalid
	}
	if next.Identity != s.Identity() {
		return Continuation{}, ErrReceiptMismatch
	}
	if next.CommitAttemptID == s.value.Prepared.CommitAttemptID {
		return Continuation{}, ErrPreparedImmutable
	}
	if next.ExpectedFence != proof.NextFence || next.ExpectedAuthorityGeneration < s.AuthorityGeneration() {
		return Continuation{}, ErrStaleFence
	}
	v, e := s.next()
	if e != nil {
		return Continuation{}, e
	}
	v.Prepared = next
	v.Fence = proof.NextFence
	v.AuthorityGeneration = next.ExpectedAuthorityGeneration
	v.Execution = Running
	v.CommitStatus = CommitNotStarted
	v.NoFurtherDispatch = true
	state, e := RestoreState(v)
	if e != nil {
		return Continuation{}, e
	}
	return Continuation{State: state, PreviousPrepared: s.value.Prepared, Decision: ContinuationDecision{Identity: s.Identity(), DecisionID: proof.DecisionID, AuthorityEvidenceHash: proof.AuthorityEvidenceHash, BeforeControlVersion: s.ControlVersion(), AfterControlVersion: state.ControlVersion(), ClosedFence: s.Fence(), NextFence: state.Fence(), PriorAuthorityGeneration: s.AuthorityGeneration(), AuthorityGeneration: state.AuthorityGeneration()}}, nil
}

// MarkDelivery updates only delivery knowledge. Failed presentation cannot undo
// a committed event or settlement, and revoked delivery cannot be resurrected.
func (s State) MarkDelivery(status DeliveryStatus) (State, error) {
	if s.Outcome() != Committed {
		return State{}, ErrInvalid
	}
	if status == s.Delivery() {
		return s, nil
	}
	if s.Delivery() == DeliveryRevoked {
		return State{}, ErrTerminal
	}
	if status != DeliveryReady && status != DeliveryFailed && status != DeliveryRevoked {
		return State{}, ErrInvalid
	}
	v := s.value
	v.Delivery = status
	return RestoreState(v)
}
