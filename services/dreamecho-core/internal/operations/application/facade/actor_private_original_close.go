package facade

import (
	"context"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

// Close a lost, non-replayable original only after every consumed stage is a
// known response or independently proven never-executed call. This is a narrow
// mode of the existing atomic dead-letter/Abort transaction, not a second refund
// implementation. Root's two workerDeadLetter delta edits are required.
func (w *WorkerService) CloseActorPrivateOriginal(ctx context.Context, locator WorkerLocator) (PhaseResult, error) {
	if w == nil {
		return PhaseResult{Knowledge: KnownNotCommitted}, ErrInvalid
	}
	witness, e := w.witness(ctx, locator.Scope)
	if e != nil {
		return PhaseResult{Knowledge: KnownNotCommitted}, e
	}
	closure := &workerDeadLetter{owner: w, locator: locator, serviceLogin: witness.ServiceLogin, actorPrivateRecovery: true}
	return w.control.Abort(ctx, locator.Scope, AbortCommand{Identity: Identity(locator.Identity), DecisionID: engineID("decision", locator.Identity.TurnID, "actor-private-original-close"), AbortDecisionID: engineID("abortdecision", locator.Identity.TurnID, "actor-private-original-close"), OutboxEventID: engineID("event", locator.Identity.TurnID, "actor-private-original-close"), Reason: "FAILED", workerClose: closure})
}

// Called by the existing closure only AFTER its actual assigned-job lock, in
// the SAME transaction as original receipt checks, refund, lineage close and
// task terminalization. It cannot interrupt a current lease or a prepared/unknown
// World commit, and cannot turn a consumed stage into a fresh dispatch budget.
func (c *workerDeadLetter) authorizeActorPrivateOriginal(ctx context.Context, s *Service, scope Scope, id Identity, turn interaction.ControlSnapshot) (string, error) {
	if c == nil || c.owner == nil || c.owner.control != s || c.job == nil || c.locator.Scope != scope || c.locator.Identity != domain.Identity(id) {
		return "", ErrAuthority
	}
	job := *c.job
	if job.Fence != turn.Fence || job.HasPrepared || turn.Prepared != nil || turn.ExecutionStatus == "RECONCILING" || turn.CommitStatus == "RECONCILING" {
		return "", ErrReconciliationRequired
	}
	if (job.State != "LEASED" && job.State != "RECONCILING") || job.LeaseUntil.After(job.ClockAt) {
		return "", ErrConflict
	}
	store, ok := c.owner.store.(ports.ActorPrivateOriginalRecoveryStore)
	if !ok {
		return "", domain.ErrActorPrivateUnavailable
	}
	status, e := store.ReadActorPrivateOriginalRecovery(ctx, scope, domain.Identity(id))
	if e != nil {
		return "", e
	}
	if !status.HasAcceptedCast || !status.HasConsumedCalls {
		return "", domain.ErrActorPrivateUnavailable
	}
	if status.HasUnresolvedCalls {
		return "", ErrReconciliationRequired
	}
	c.match = workerMatch(job)
	c.code = "DREAMECHO_ACTOR_PRIVATE_ORIGINAL_CLOSED"
	if !job.ClockAt.Before(job.DeadlineAt) {
		return "EXPIRED", nil
	}
	return "FAILED", nil
}
