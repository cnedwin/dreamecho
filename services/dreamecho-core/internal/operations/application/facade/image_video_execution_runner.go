package facade

import (
	"context"
	asset "dreamecho.local/core/internal/asset/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"errors"
)

// Drain performs at most one actual external request per discovered task.
// A resumed original can create only a distinct, newly authorized call selected
// from persisted history. It never reconstructs an already consumed permit.
func (s *ImageVideoExecutionService) Drain(ctx context.Context, namespace Scope, limit uint32) error {
	if e := s.ready(); e != nil {
		return e
	}
	// Finished operations still need revocation erasure. Discovery is independent
	// of execution availability, with a bounded rotating owner cursor.
	if e := s.drainVisualErasures(ctx, namespace, limit); e != nil {
		return e
	}
	var claims []domain.ImageVideoClaim
	k, e := s.config.WorkerUnitOfWork.Within(ctx, namespace, func(tx context.Context) error { var e error; claims, e = s.config.Store.Discover(tx, limit); return e })
	if e != nil {
		return e
	}
	if k != Committed {
		return domain.ErrImageVideoUnknown
	}
	for _, claim := range claims {
		if e = ctx.Err(); e != nil {
			return e
		}
		claim.ClaimID, e = newPublicID("claim")
		if e != nil {
			return e
		}
		if _, e = s.ExecuteStep(ctx, claim); e != nil && !errors.Is(e, domain.ErrImageVideoUnknown) && !errors.Is(e, domain.ErrImageVideoConflict) {
			return e
		}
		if e = s.ErasePending(ctx, claim.Scope, limit); e != nil {
			return e
		}
	}
	return nil
}

func (s *ImageVideoExecutionService) ExecuteStep(ctx context.Context, claim domain.ImageVideoClaim) (Knowledge, error) {
	if e := s.ready(); e != nil {
		return KnownNotCommitted, e
	}
	if claim.WorkerID != s.config.WorkerID {
		return KnownNotCommitted, domain.ErrImageVideoInvalid
	}
	claim.LeaseDuration = s.config.LeaseDuration
	var t domain.ImageVideoTask
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, claim.Scope, func(tx context.Context) error { var e error; t, e = s.config.Store.Claim(tx, claim); return e })
	if e != nil {
		return k, e
	}
	if !s.config.Now().Before(t.DeadlineAt) {
		_, k, e = s.AbortKnownUncommitted(ctx, t, "budget_exhausted")
		return k, e
	}
	var snapshot domain.CapabilityExecutionSnapshot
	var intent *domain.ImageVideoStageIntent
	k, e = s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		var e error
		snapshot, e = s.config.Store.LockExecution(tx, t)
		if e != nil {
			return e
		}
		intent, e = s.config.Store.PendingStage(tx, t)
		return e
	})
	if e != nil {
		return k, e
	}
	if intent != nil {
		var id asset.ImageVideoStageIdentity
		if json.Unmarshal(intent.Identity, &id) != nil {
			return KnownNotCommitted, domain.ErrImageVideoConflict
		}
		stage, body, e := s.config.Stages.Recover(ctx, id, intent.MIME, intent.ContentHash, int64(intent.ByteSize))
		if e != nil {
			_, k, abortError := s.AbortKnownUncommitted(ctx, t, "failed_known_negative")
			return k, abortError
		}
		proof, e := s.config.Stages.Probe(ctx, stage, body, visualProbeBudget(t))
		for i := range body {
			body[i] = 0
		}
		if e != nil {
			_, k, abortError := s.AbortKnownUncommitted(ctx, t, "failed_known_negative")
			return k, abortError
		}
		_, k, e = s.FinalizeCandidate(ctx, t, ImageVideoProbedCandidate{Stage: stage, Evidence: proof, Intent: *intent})
		return k, e
	}
	action, original := "generate", ""
	if s.config.ResolutionReader != nil {
		for _, prior := range snapshot.Generation {
			if prior.Execution == "unknown" {
				_ = s.resolveVisualExecution(ctx, t, prior.ProviderCallID)
			}
		}
		for _, prior := range snapshot.Polls {
			if prior.Execution == "unknown" {
				_ = s.resolveVisualExecution(ctx, t, prior.ProviderCallID)
			}
		}
	}
	for _, job := range snapshot.Jobs {
		if !job.Terminal {
			action, original = "poll", job.OriginalProviderCallID
			break
		}
	}
	prepared, e := s.PrepareCall(ctx, t, action, original)
	if e != nil {
		// Commit knowledge outranks attached error hints. An unknown prepare
		// cannot be yielded or aborted as a deterministic procurement failure.
		if prepared.Knowledge != KnownNotCommitted {
			return prepared.Knowledge, e
		}
		// A positive erased-source observation before dispatch closes only the
		// business result through the existing fenced exclusion and settlement.
		// Unknown COMMIT and transient failures must retain their original state.
		if prepared.Knowledge == KnownNotCommitted && errors.Is(e, domain.ErrImageVideoSourceErased) {
			_, k, abortError := s.AbortKnownUncommitted(ctx, t, "source_unavailable")
			return k, abortError
		}
		if errors.Is(e, domain.ErrRoutingDeadlineElapsed) {
			return s.yieldVisualTask(ctx, t)
		}
		if errors.Is(e, domain.ErrCapabilityProcurementExhausted) || errors.Is(e, domain.ErrCapabilityFallbackUnproven) {
			return s.finishVisualBudgetAttempt(ctx, t)
		}
		return prepared.Knowledge, e
	}
	observed, e := s.InvokeCall(ctx, t, prepared)
	if e != nil {
		// The call has already been sent. Source loss excludes the business
		// result; the original dispatch and any supplier liability remain intact.
		if observed.Knowledge == KnownNotCommitted && errors.Is(e, domain.ErrImageVideoSourceErased) {
			_, k, abortError := s.AbortKnownUncommitted(ctx, t, "source_unavailable")
			return k, abortError
		}
		return observed.Knowledge, e
	}
	if observed.Intent == nil {
		return s.yieldVisualTask(ctx, t)
	}
	candidate, e := s.QuarantineObserved(ctx, t, observed)
	for i := range observed.Result.Body {
		observed.Result.Body[i] = 0
	}
	if e != nil {
		_, k, abortError := s.AbortKnownUncommitted(ctx, t, "failed_known_negative")
		return k, abortError
	}
	_, k, e = s.FinalizeCandidate(ctx, t, candidate)
	return k, e
}

// Re-read after any read-only sender resolution. A spent call with unresolved
// execution is still an original to reconcile, not evidence of known failure.
// Successful, explicitly authorized fallback preparation never enters here.
func (s *ImageVideoExecutionService) finishVisualBudgetAttempt(ctx context.Context, t domain.ImageVideoTask) (Knowledge, error) {
	unresolved := false
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		snapshot, e := s.config.Store.LockExecution(tx, t)
		if e != nil {
			return e
		}
		for _, call := range snapshot.Generation {
			unresolved = unresolved || call.Execution == "unknown"
		}
		for _, call := range snapshot.Polls {
			unresolved = unresolved || call.Execution == "unknown" || call.Execution == "consumed"
		}
		if unresolved {
			return s.config.Store.MarkReconciling(tx, snapshot.Task)
		}
		return nil
	})
	if e != nil {
		return k, e
	}
	if unresolved {
		return Reconciling, domain.ErrImageVideoUnknown
	}
	_, k, e = s.AbortKnownUncommitted(ctx, t, "budget_exhausted")
	return k, e
}

func (s *ImageVideoExecutionService) yieldVisualTask(ctx context.Context, t domain.ImageVideoTask) (Knowledge, error) {
	return s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error { return s.config.Store.YieldTask(tx, t) })
}
