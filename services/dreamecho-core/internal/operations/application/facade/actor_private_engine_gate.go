package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"errors"
)

// Called before the normal public engine resolves any old budget or route.
// Only the absence of an actual accepted cast permits the legacy public path.
// Missing composition, malformed evidence and unknown database outcomes never
// silently downgrade an already accepted two-stage performance.
func (s *Service) actorPrivateTurn(ctx context.Context, v Scope, id Identity, engine *ActorPrivateTurnEngine) (PhaseResult, bool, error) {
	store, ok := s.config.Store.(ports.ActorPrivateCastBudgetStore)
	if !ok {
		return PhaseResult{}, false, nil
	}
	present := false
	k, e := s.activeWithin(ctx, v, func(tx context.Context) error {
		_, _, e := store.ReadActorPrivateAcceptedCast(tx, v, domain.Identity(id))
		if errors.Is(e, domain.ErrNotFound) {
			return nil
		}
		if e != nil {
			return e
		}
		present = true
		return nil
	})
	if e != nil || k != Committed {
		return PhaseResult{Knowledge: Reconciling}, true, ErrReconciliationRequired
	}
	if !present {
		return PhaseResult{}, false, nil
	}
	if engine == nil || engine.config.Coordinator != s {
		return PhaseResult{Knowledge: KnownNotCommitted}, true, domain.ErrActorPrivateUnavailable
	}
	out, e := engine.Process(ctx, v, id)
	return out, true, e
}
