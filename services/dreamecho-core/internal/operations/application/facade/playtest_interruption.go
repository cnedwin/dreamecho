package facade

import (
	"context"
	"errors"

	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
)

func knownPlaytestInterruption(e error) bool {
	return errors.Is(e, content.ErrPlaytestUnavailable) || errors.Is(e, content.ErrSuppressed) || errors.Is(e, identity.ErrPlaytestUnavailable) || errors.Is(e, memory.ErrBlocked) || errors.Is(e, memory.ErrBudget)
}

// Grant loss is a reason to seek a negative proof, never the proof itself. The
// existing locked abort path independently rejects PREPARED/RECONCILING work,
// excludes the original writer and checks that zero dispatches were consumed.
func (e *TurnEngine) abortInterruptedBeforeDispatch(ctx context.Context, scope Scope, id Identity, initial interaction.ControlSnapshot, cause error) (PhaseResult, error) {
	s := e.config.Coordinator
	result, err := s.Abort(ctx, scope, AbortCommand{Identity: id, DecisionID: engineID("decision", id.TurnID, "entry_interrupted"), AbortDecisionID: engineID("abortdecision", id.TurnID, "entry_interrupted"), OutboxEventID: engineID("event", id.TurnID, "entry_interrupted"), Reason: "FAILED", AutomaticFailure: &AutomaticFailureGuard{owner: s, scope: scope, identity: id, fence: initial.Fence, generation: initial.AuthorityGeneration, beforeDispatch: true}})
	if err == nil && result.Knowledge == Committed && terminal(result.Snapshot) {
		return result, cause
	}
	current, inspectErr := s.InspectOriginalCommit(ctx, scope, id)
	if inspectErr != nil {
		return PhaseResult{Knowledge: Reconciling}, inspectErr
	}
	if terminal(current.Snapshot) {
		return PhaseResult{Knowledge: Committed, Snapshot: current.Snapshot}, nil
	}
	return PhaseResult{Knowledge: Reconciling, Snapshot: current.Snapshot}, ErrReconciliationRequired
}
