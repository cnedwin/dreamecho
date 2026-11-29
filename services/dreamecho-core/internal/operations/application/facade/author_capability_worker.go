package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"errors"
)

type AuthorCapabilityExecutionWorker struct {
	*AuthorExecutionService
	Initial         *AuthorCapabilityInitialService
	FollowOn        *AuthorCapabilityService
	BusinessClosure *AuthorRuntimeBusinessClosureService
}

func (w *AuthorCapabilityExecutionWorker) Claim(ctx context.Context, l domain.AuthorExecutionLocator) (AuthorExecutionClaimResult, error) {
	if w == nil || w.AuthorExecutionService == nil {
		return AuthorExecutionClaimResult{Knowledge: domain.KnownNotCommitted}, domain.ErrRoutingNotConfigured
	}
	claim, e := w.AuthorExecutionService.Claim(ctx, l)
	if e != nil || claim.Knowledge != domain.Committed || claim.Task.TerminalHash != nil || w.BusinessClosure == nil {
		return claim, e
	}
	if claim.Disposition == "reconciling" && !claim.Task.ClockAt.Before(claim.Task.DeadlineAt) {
		h, ok := w.config.Handler.(*authorCapabilityProjection)
		if ok {
			if store, valid := h.registry.(AuthorCapabilityCancellationStore); valid {
				sent, readErr := func() (bool, error) {
					var sent bool
					k, err := w.config.BaseUnitOfWork.Within(ctx, l.Scope, func(tx context.Context) error {
						var e error
						sent, e = store.HasAuthorCapabilityInitialDispatch(tx, l)
						return e
					})
					if err != nil || k != domain.Committed {
						return false, domain.ErrRoutingOriginalConflict
					}
					return sent, nil
				}()
				if readErr != nil {
					return claim, readErr
				}
				if !sent {
					closed, err := w.closeCapabilityUndispatched(ctx, l, "budget_exhausted")
					claim.Knowledge = closed.Knowledge
					claim.Capability = nil
					if closed.Terminal != nil {
						claim.Task = closed.Task
						claim.Disposition = "closed_negative"
					}
					return claim, err
				}
			}
		}
		closed, err := w.BusinessClosure.CloseUnavailable(ctx, l, "execution_deadline_reached")
		claim.Knowledge = closed.Knowledge
		claim.Capability = nil
		if closed.Outcome == "aborted" {
			claim.Disposition = "closed_negative"
		}
		return claim, err
	}
	return claim, e
}

// The worker owns one exact live claim for all bounded calls. A lost claim,
// unknown COMMIT or process restart yields only original inspection, never a
// reconstructed permit. Original operation/task/Commerce identities are reused.
func (w *AuthorCapabilityExecutionWorker) ExecuteCapability(ctx context.Context, cap *AuthorExecutionCapability) (AuthorExecutionPhaseResult, error) {
	out := AuthorExecutionPhaseResult{Knowledge: domain.KnownNotCommitted}
	if w == nil || w.AuthorExecutionService == nil || w.Initial == nil || w.Initial.Execution != w.AuthorExecutionService || w.FollowOn == nil || w.FollowOn.config.Execution != w.AuthorExecutionService {
		return out, domain.ErrRoutingNotConfigured
	}
	first, e := w.Initial.Initial(ctx, cap)
	out.Knowledge = first.Result.Knowledge
	out.Terminal = first.Result.Terminal
	if first.Result.Knowledge == domain.Reconciling || first.Result.Outcome == "committed" {
		return out, e
	}
	if !first.Consumed {
		if domain.ValidateAuthorExecutionLocator(first.Lease.AuthorExecutionLocator) != nil {
			return out, e
		}
		return w.closeCapabilityUndispatched(ctx, first.Lease.AuthorExecutionLocator, "failed_before_dispatch")
	}
	limit := first.Plan.Pool.NormalCallLimit + first.Plan.Pool.ExtraCallLimit
	if limit < 1 || limit > 5 {
		return out, domain.ErrCapabilityProcurementInvalid
	}
	for n := uint32(1); n < limit; n++ {
		if !authorCapabilityWait(ctx, first.Lease, first.Plan.RetryBackoffMs) {
			return out, domain.ErrRoutingDeadlineElapsed
		}
		result, err := w.FollowOn.Continue(ctx, first.Lease)
		out.Knowledge = result.Knowledge
		out.Terminal = result.Terminal
		e = err
		if result.Knowledge == domain.Reconciling || result.Outcome == "committed" {
			return out, err
		}
		if errors.Is(err, domain.ErrCapabilityProcurementExhausted) || errors.Is(err, domain.ErrCapabilityFallbackUnproven) || errors.Is(err, domain.ErrRoutingAuthorityLost) || errors.Is(err, domain.ErrRoutingOriginalConflict) || ctx.Err() != nil {
			return out, err
		}
	}
	return out, e
}
