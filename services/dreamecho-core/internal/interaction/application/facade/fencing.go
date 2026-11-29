package facade

import (
	"context"
	"dreamecho.local/core/internal/interaction/domain"
	"dreamecho.local/core/internal/interaction/ports"
)

type UndispatchedFenceProof = ports.UndispatchedFenceProof

// BumpUndispatchedFence changes only the execution control, retaining the
// original identity, reservation and accepted revision in the caller's UoW.
func (s *Service) BumpUndispatchedFence(ctx context.Context, scope Scope, p UndispatchedFenceProof) (ControlSnapshot, error) {
	r, state, err := s.locked(ctx, scope, p.Identity)
	if err != nil {
		return ControlSnapshot{}, err
	}
	repository, ok := s.repository.(ports.UndispatchedFenceRepository)
	if !ok {
		return ControlSnapshot{}, ErrInvalid
	}
	next, err := state.BumpUndispatchedFence(domain.UndispatchedFenceProof{Identity: privateIdentity(p.Identity), ExpectedFence: p.ExpectedFence, NextFence: p.NextFence, AuthorityGeneration: p.AuthorityGeneration, ExpectedControlVersion: p.ExpectedControlVersion, OriginalWriterExcluded: p.OriginalWriterExcluded, CurrentAuthorityHistoryVerified: p.CurrentAuthorityHistoryVerified, NoConsumedDispatch: p.NoConsumedDispatch, NoPrepared: p.NoPrepared, NoActiveLineage: p.NoActiveLineage})
	if err != nil {
		return ControlSnapshot{}, err
	}
	if err = repository.BumpUndispatchedFence(ctx, scope, state.ControlVersion(), next.Snapshot(), p); err != nil {
		return ControlSnapshot{}, err
	}
	r.State = next.Snapshot()
	return publicSnapshot(r), nil
}
