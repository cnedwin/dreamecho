package facade

import (
	"context"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type workerDeadLetter struct {
	owner        *WorkerService
	locator      WorkerLocator
	serviceLogin string
	match        domain.WorkerLeaseMatch
	code         string
	job          *WorkerJob
	actorPrivateRecovery bool
}

// CloseUndispatchedDeadLetter is restricted to an exhausted original that has
// never crossed the send boundary. Its private closure participates in Abort's
// exact transaction, so task disposal cannot commit separately from the refund.
func (w *WorkerService) CloseUndispatchedDeadLetter(ctx context.Context, locator WorkerLocator) (PhaseResult, error) {
	if w == nil {
		return PhaseResult{Knowledge: KnownNotCommitted}, ErrInvalid
	}
	witness, err := w.witness(ctx, locator.Scope)
	if err != nil {
		return PhaseResult{Knowledge: KnownNotCommitted}, err
	}
	closure := &workerDeadLetter{owner: w, locator: locator, serviceLogin: witness.ServiceLogin}
	return w.control.Abort(ctx, locator.Scope, AbortCommand{Identity: Identity(locator.Identity), DecisionID: engineID("decision", locator.Identity.TurnID, "job-exhausted"), AbortDecisionID: engineID("abortdecision", locator.Identity.TurnID, "job-exhausted"), OutboxEventID: engineID("event", locator.Identity.TurnID, "job-exhausted"), Reason: "FAILED", workerClose: closure})
}

func (c *workerDeadLetter) authorizeScope(ctx context.Context, s *Service, scope Scope, id Identity) error {
	if c == nil || c.owner == nil || c.owner.control != s || c.locator.Scope != scope || c.locator.Identity != domain.Identity(id) {
		return ErrAuthority
	}
	job, err := c.owner.store.LockJob(ctx, scope, domain.Identity(id), c.locator.JobID)
	if err != nil {
		return err
	}
	if job.ServiceLogin != c.serviceLogin || !job.ServiceActive {
		return ErrAuthority
	}
	c.job = &job
	return nil
}

func (c *workerDeadLetter) authorize(ctx context.Context, s *Service, scope Scope, id Identity, turn interaction.ControlSnapshot) (string, error) {
	if c == nil || c.job == nil {
		return "", ErrAuthority
	}
	if c.actorPrivateRecovery {
		return c.authorizeActorPrivateOriginal(ctx, s, scope, id, turn)
	}
	job := *c.job
	if job.Fence != turn.Fence || job.HasConsumedDispatch || job.HasUnknownDispatch || job.HasPrepared || job.HasActiveLineage || turn.Prepared != nil || turn.ExecutionStatus == "RECONCILING" || turn.CommitStatus == "RECONCILING" {
		return "", ErrReconciliationRequired
	}
	if job.State != "PENDING" && job.State != "LEASED" {
		return "", ErrConflict
	}
	if job.State == "LEASED" && job.LeaseUntil.After(job.ClockAt) {
		return "", ErrConflict
	}
	reason := "FAILED"
	if !job.ClockAt.Before(job.DeadlineAt) {
		c.code = "DREAMECHO_JOB_DEADLINE_EXCEEDED"
		reason = "EXPIRED"
	} else if job.RetryCount >= job.RetryLimit {
		c.code = "DREAMECHO_JOB_RETRIES_EXHAUSTED"
	} else {
		return "", ErrConflict
	}
	c.match = workerMatch(job)
	return reason, nil
}
