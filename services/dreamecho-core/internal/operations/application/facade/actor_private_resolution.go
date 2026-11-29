package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"time"
)

type ActorPrivateResolutionReader = ports.ActorPrivateResolutionReader

// Resolve only the original actual worker call. The independent audit lookup is
// read-only and occurs outside database transactions. This method never resends,
// changes an old observation, spends extra budget or releases a financial hold.
// The existing deterministic Abort transaction remains the only refund path.
func (s *Service) ResolveActorPrivateDispatch(ctx context.Context, v Scope, id Identity, call string, reader ActorPrivateResolutionReader, validator CanonicalValidator) (Knowledge, error) {
	if !s.ready() || s.worker == nil || !routingValidatorConfigured(validator) {
		return KnownNotCommitted, domain.ErrActorPrivateUnavailable
	}
	store, ok := s.config.Store.(ports.ActorPrivateResolutionStore)
	if !ok {
		return KnownNotCommitted, domain.ErrActorPrivateUnavailable
	}
	ctx, cancel := context.WithTimeout(s.worker.evidenceContext(ctx), 15*time.Second)
	defer cancel()
	var lookup domain.ActorPrivateResolutionLookup
	var recorded bool
	locked := func(tx context.Context, record []byte) error {
		authority, e := s.authority(tx, v, true)
		if e != nil {
			return e
		}
		if _, e = s.config.Memory.LockGovernanceMetadata(tx, memoryScope(v)); e != nil {
			return e
		}
		if _, e = s.config.World.LockBranch(tx, worldScope(v)); e != nil {
			return e
		}
		turn, e := s.config.Interaction.LockTurn(tx, interactionScope(v), id)
		if e != nil {
			return e
		}
		if e = s.worker.authorizePhase(tx, v, id, turn, "evidence"); e != nil {
			return e
		}
		recorded, e = store.ReadActorPrivateResolutionOriginal(tx, v, domain.Identity(id), call)
		if e != nil || recorded {
			return e
		}
		lookup, e = store.ReadActorPrivateResolutionLookup(tx, v, domain.Identity(id), call)
		if e != nil {
			return e
		}
		if lookup.Binding.Fence != turn.Fence || lookup.Binding.AuthorityGeneration != turn.AuthorityGeneration || authority.Generation != turn.AuthorityGeneration || turn.BusinessOutcome == "COMMITTED" {
			return domain.ErrActorPrivateStale
		}
		if record == nil {
			return nil
		}
		proof, e := domain.VerifyActorPrivateResolution(validator, canonical, record, lookup.Authority, lookup.Binding, s.config.Now().UTC())
		if e != nil {
			return e
		}
		return store.RecordActorPrivateResolution(tx, v, proof)
	}
	k, e := s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error { return locked(tx, nil) })
	if k == Reconciling || e != nil {
		return k, e
	}
	if recorded {
		return k, nil
	}
	if !routingDependencyPresent(reader) {
		return KnownNotCommitted, domain.ErrActorPrivateUnavailable
	}
	raw, e := reader.LookupActorPrivateResolution(ctx, lookup)
	if e != nil {
		return KnownNotCommitted, e
	}
	if _, e = domain.VerifyActorPrivateResolution(validator, canonical, raw, lookup.Authority, lookup.Binding, s.config.Now().UTC()); e != nil {
		return KnownNotCommitted, e
	}
	return s.config.UnitOfWork.Within(ctx, v, func(tx context.Context) error { return locked(tx, raw) })
}
