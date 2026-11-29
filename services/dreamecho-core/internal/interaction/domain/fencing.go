package domain

// UndispatchedFenceProof is verified by Core while holding the common controls.
// It is neither a negative commit decision nor permission to replay a model call.
type UndispatchedFenceProof struct {
	Identity                                                              Identity
	ExpectedFence, NextFence, AuthorityGeneration, ExpectedControlVersion uint64
	OriginalWriterExcluded, CurrentAuthorityHistoryVerified               bool
	NoConsumedDispatch, NoPrepared, NoActiveLineage                       bool
}

func (s State) BumpUndispatchedFence(p UndispatchedFenceProof) (State, error) {
	if !p.OriginalWriterExcluded || !p.CurrentAuthorityHistoryVerified || !p.NoConsumedDispatch || !p.NoPrepared || !p.NoActiveLineage {
		return State{}, ErrProofRequired
	}
	if p.Identity != s.value.Identity || p.ExpectedFence != s.value.Fence || p.AuthorityGeneration != s.value.AuthorityGeneration || p.ExpectedControlVersion != s.value.ControlVersion {
		return State{}, ErrStaleFence
	}
	if s.value.Execution == Reconciling || s.value.CommitStatus != CommitNotStarted || s.value.HasPrepared || s.value.HasCommitReceipt || s.value.HasAbortReceipt {
		return State{}, ErrProofRequired
	}
	if p.ExpectedFence == MaxSafeCounter || p.NextFence != p.ExpectedFence+1 {
		return State{}, ErrOverflow
	}
	v, err := s.next()
	if err != nil {
		return State{}, err
	}
	v.Fence = p.NextFence
	return RestoreState(v)
}
