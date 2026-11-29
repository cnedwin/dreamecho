package facade

import (
	"context"
	identity "dreamecho.local/core/internal/identity/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"sync/atomic"
	"time"
)

type WorkerLocator = domain.WorkerLocator
type WorkerJob = domain.WorkerJob

type WorkerServiceConfig struct {
	Coordinator    *Service
	BaseUnitOfWork ports.UnitOfWork
	Identity       *identity.Service
	Discovery      ports.WorkerDiscovery
	WorkerID       string
	LeaseDuration  time.Duration
	Engine         func(*Service) (*TurnEngine, error)
}

type WorkerService struct {
	config             WorkerServiceConfig
	store              ports.WorkerStore
	control, execution *Service
}

type WorkerCapability struct{ token *workerToken }
type workerToken struct {
	owner   *WorkerService
	job     WorkerJob
	started atomic.Bool
}
type workerContext struct {
	token *workerToken
	mode  string
}
type workerContextKey struct{}

type WorkerClaimResult struct {
	Knowledge   Knowledge
	Disposition string
	Job         WorkerJob
	Capability  *WorkerCapability
}

func NewWorkerService(c WorkerServiceConfig) (*WorkerService, error) {
	if c.Coordinator == nil || !c.Coordinator.ready() || c.BaseUnitOfWork == nil || c.Identity == nil || c.Discovery == nil || c.Engine == nil || c.WorkerID == "" || c.LeaseDuration < time.Second || c.LeaseDuration > 90*time.Second {
		return nil, ErrInvalid
	}
	store, ok := c.Coordinator.config.Store.(ports.WorkerStore)
	if !ok {
		return nil, ErrInvalid
	}
	w := &WorkerService{config: c, store: store}
	base := c.Coordinator.config
	base.UnitOfWork = c.BaseUnitOfWork
	w.control = New(base)
	base.UnitOfWork = &workerUnitOfWork{owner: w}
	w.execution = New(base)
	w.execution.worker = w
	return w, nil
}

func workerMatch(job WorkerJob) domain.WorkerLeaseMatch {
	return domain.WorkerLeaseMatch{Identity: job.Identity, JobID: job.JobID, ServiceLogin: job.ServiceLogin, WorkerID: job.LeaseOwner, ClaimID: job.ClaimID, Fence: job.Fence, LeaseGeneration: job.LeaseGeneration, LeaseServiceVersion: job.LeaseServiceVersion}
}
func sameWorkerClaim(a, b WorkerJob) bool {
	return a.WorkerLocator == b.WorkerLocator && workerMatch(a) == workerMatch(b) && a.AcceptedSessionEpoch == b.AcceptedSessionEpoch && a.AcceptedAuthorizationVersion == b.AcceptedAuthorizationVersion
}
func executableWorkerJob(job WorkerJob) bool {
	return job.ServiceActive && job.CurrentServiceVersion == job.LeaseServiceVersion && job.LeaseServiceVersion > 0 && job.State == "LEASED" && job.LeaseGeneration > 0 && job.ClockAt.Before(job.LeaseUntil) && job.ClockAt.Before(job.DeadlineAt)
}
func workerAccount(job WorkerJob) identity.AcceptedJobAuthorization {
	return identity.AcceptedJobAuthorization{TenantID: job.Scope.TenantID, PrincipalID: job.Scope.PrincipalID, Region: job.Scope.Region, SessionEpoch: job.AcceptedSessionEpoch, AuthorizationVersion: job.AcceptedAuthorizationVersion}
}
func (w *WorkerService) witness(ctx context.Context, scope Scope) (domain.WorkerDiscoveryWitness, error) {
	witness, err := w.config.Discovery.DiscoveryWitness(ctx)
	if err != nil {
		return witness, err
	}
	if witness.ServiceLogin == "" || witness.Region != scope.Region {
		return witness, ErrAuthority
	}
	return witness, nil
}

func (w *WorkerService) DiscoverPendingJobs(ctx context.Context, limit uint32) ([]WorkerLocator, error) {
	if w == nil || limit < 1 || limit > 32 {
		return nil, ErrInvalid
	}
	return w.config.Discovery.Discover(ctx, limit)
}

// ClaimUndispatchedJob keeps the original business identity. A lost COMMIT
// acknowledgement never yields an execution capability or resets a send marker.
func (w *WorkerService) ClaimUndispatchedJob(ctx context.Context, locator WorkerLocator) (WorkerClaimResult, error) {
	out := WorkerClaimResult{Knowledge: KnownNotCommitted}
	if w == nil {
		return out, ErrInvalid
	}
	witness, err := w.witness(ctx, locator.Scope)
	if err != nil {
		return out, err
	}
	claimID, err := newPublicID("claim")
	if err != nil {
		return out, err
	}
	var claimed bool
	knowledge, err := w.config.BaseUnitOfWork.Within(ctx, locator.Scope, func(tx context.Context) error {
		// No job row lock is held while taking current membership locks.
		before, err := w.store.GetJob(tx, locator.Scope, locator.Identity, locator.JobID)
		if err != nil {
			return err
		}
		if before.ServiceLogin != witness.ServiceLogin || !before.ServiceActive {
			return ErrAuthority
		}
		executionAuthVerified := false
		// Current player authority is needed to execute, not to refund a proved
		// zero-send exhausted original. The locked checks below can only close
		// those jobs; they cannot mint an execution capability after exhaustion.
		if before.ClockAt.Before(before.DeadlineAt) && before.RetryCount < before.RetryLimit && !before.HasConsumedDispatch && !before.HasUnknownDispatch && !before.HasPrepared && !before.HasActiveLineage && before.State != "DONE" && before.State != "DEAD_LETTER" {
			if err = w.config.Identity.AuthorizeAcceptedJob(tx, workerAccount(before)); err != nil {
				return err
			}
			executionAuthVerified = true
		}
		a, branch, turn, err := w.control.lockPhase(tx, locator.Scope, Identity(locator.Identity))
		if err != nil {
			return err
		}
		job, err := w.store.LockJob(tx, locator.Scope, locator.Identity, locator.JobID)
		if err != nil {
			return err
		}
		out.Job = job
		if job.ServiceLogin != witness.ServiceLogin || !job.ServiceActive {
			return ErrAuthority
		}
		if terminal(turn) {
			out.Disposition = "terminal"
			return verifyTerminal(turn)
		}
		// A stale discovery result never interrupts the current lease, even if
		// its owner has already dispatched or sealed a lineage reservation.
		if job.AvailableAt.After(job.ClockAt) || job.State == "LEASED" && job.LeaseUntil.After(job.ClockAt) {
			out.Disposition = "busy"
			return nil
		}
		if job.HasConsumedDispatch || job.HasUnknownDispatch || job.HasPrepared || job.HasActiveLineage || turn.Prepared != nil || turn.ExecutionStatus == "RECONCILING" || turn.CommitStatus == "RECONCILING" {
			out.Disposition = "reconciling"
			if job.State == "RECONCILING" {
				return nil
			}
			return w.store.MarkJobReconciling(tx, locator.Scope, workerMatch(job), "DREAMECHO_JOB_ORIGINAL_INSPECTION_REQUIRED")
		}
		if !job.ClockAt.Before(job.DeadlineAt) || job.RetryCount >= job.RetryLimit {
			out.Disposition = "exhausted"
			return nil
		}
		if job.State != "PENDING" && job.State != "LEASED" {
			out.Disposition = "reconciling"
			return nil
		}
		if !executionAuthVerified {
			return ErrAuthority
		}
		if branch.ActiveTurnID != locator.Identity.TurnID || turn.Fence != job.Fence || turn.AuthorityGeneration != a.Generation {
			return ErrConflict
		}
		fence := job.Fence
		if job.LeaseGeneration > 0 {
			if fence >= 9007199254740991 {
				return ErrConflict
			}
			_, err = w.control.config.Interaction.BumpUndispatchedFence(tx, interactionScope(locator.Scope), interaction.UndispatchedFenceProof{Identity: Identity(locator.Identity), ExpectedFence: fence, NextFence: fence + 1, AuthorityGeneration: a.Generation, ExpectedControlVersion: turn.ControlVersion, OriginalWriterExcluded: true, CurrentAuthorityHistoryVerified: true, NoConsumedDispatch: true, NoPrepared: true, NoActiveLineage: true})
			if err != nil {
				return err
			}
			fence++
		}
		out.Job, err = w.store.ClaimJob(tx, locator.Scope, domain.WorkerClaim{Identity: locator.Identity, JobID: locator.JobID, ServiceLogin: witness.ServiceLogin, WorkerID: w.config.WorkerID, ClaimID: claimID, ExpectedLeaseGeneration: job.LeaseGeneration, ExpectedFence: job.Fence, NewFence: fence, LeaseDuration: w.config.LeaseDuration})
		if err == nil {
			// The initial identity rows remain share-locked. Reenter only that
			// same authorization after control-lock waits and before this claim
			// can commit; passive membership expiry does not update those rows.
			if err = w.config.Identity.AuthorizeAcceptedJob(tx, workerAccount(out.Job)); err != nil {
				return err
			}
			claimed = true
			out.Disposition = "claimed"
		}
		return err
	})
	out.Knowledge = knowledge
	if err == nil && knowledge == Committed && claimed {
		out.Capability = &WorkerCapability{token: &workerToken{owner: w, job: out.Job}}
	}
	return out, err
}

// InspectJobClaim is bodyless and never remints a capability for a lost reply.
func (w *WorkerService) InspectJobClaim(ctx context.Context, locator WorkerLocator, claimID string) (WorkerJob, error) {
	if w == nil {
		return WorkerJob{}, ErrInvalid
	}
	witness, err := w.witness(ctx, locator.Scope)
	if err != nil {
		return WorkerJob{}, err
	}
	var job WorkerJob
	_, err = w.config.BaseUnitOfWork.Within(ctx, locator.Scope, func(tx context.Context) error {
		candidate, readErr := w.store.GetJob(tx, locator.Scope, locator.Identity, locator.JobID)
		if readErr != nil {
			return readErr
		}
		if candidate.ServiceLogin != witness.ServiceLogin || claimID != "" && candidate.ClaimID != claimID {
			return ErrConflict
		}
		job = candidate
		return nil
	})
	return job, err
}

func (w *WorkerService) RenewJobLease(ctx context.Context, capability *WorkerCapability) (WorkerJob, error) {
	token, err := w.token(capability)
	if err != nil {
		return WorkerJob{}, err
	}
	var job WorkerJob
	_, err = w.config.BaseUnitOfWork.Within(ctx, token.job.Scope, func(tx context.Context) error {
		if err := w.config.Identity.AuthorizeAcceptedJob(tx, workerAccount(token.job)); err != nil {
			return err
		}
		_, _, turn, err := w.control.lockPhase(tx, token.job.Scope, Identity(token.job.Identity))
		if err != nil {
			return err
		}
		current, err := w.store.LockJob(tx, token.job.Scope, token.job.Identity, token.job.JobID)
		if err != nil {
			return err
		}
		if terminal(turn) || turn.Fence != token.job.Fence || !sameWorkerClaim(current, token.job) || !executableWorkerJob(current) {
			return ErrConflict
		}
		job, err = w.store.RenewJob(tx, token.job.Scope, domain.WorkerRenew{Match: workerMatch(current), LeaseDuration: w.config.LeaseDuration})
		return err
	})
	return job, err
}
func (w *WorkerService) token(c *WorkerCapability) (*workerToken, error) {
	if w == nil || c == nil || c.token == nil || c.token.owner != w {
		return nil, ErrAuthority
	}
	return c.token, nil
}

func (w *WorkerService) ExecuteClaim(ctx context.Context, capability *WorkerCapability) (PhaseResult, error) {
	token, err := w.token(capability)
	if err != nil {
		return PhaseResult{Knowledge: KnownNotCommitted}, err
	}
	if !token.started.CompareAndSwap(false, true) {
		return PhaseResult{Knowledge: Reconciling}, ErrConflict
	}
	engine, err := w.config.Engine(w.execution)
	if err != nil {
		return PhaseResult{Knowledge: KnownNotCommitted}, err
	}
	if engine == nil || engine.config.Coordinator != w.execution {
		return PhaseResult{Knowledge: KnownNotCommitted}, ErrInvalid
	}
	ctx = context.WithValue(ctx, workerContextKey{}, workerContext{token: token, mode: "execution"})
	result, err := engine.Process(ctx, token.job.Scope, Identity(token.job.Identity))
	if result.Knowledge != Committed {
		// Execution authority may have expired or been canceled. The original
		// bodyless receipt still wins, without renewing a lease or minting a send.
		original, readErr := w.control.InspectOriginalCommit(ctx, token.job.Scope, Identity(token.job.Identity))
		if readErr == nil && terminal(original.Snapshot) {
			return PhaseResult{Knowledge: Committed, Snapshot: original.Snapshot}, err
		}
	}
	return result, err
}

type workerUnitOfWork struct{ owner *WorkerService }

func (u *workerUnitOfWork) Within(ctx context.Context, scope Scope, fn func(context.Context) error) (Knowledge, error) {
	auth, ok := ctx.Value(workerContextKey{}).(workerContext)
	w := u.owner
	if !ok || auth.token == nil || auth.token.owner != w || auth.token.job.Scope != scope || (auth.mode != "execution" && auth.mode != "evidence") {
		return KnownNotCommitted, ErrAuthority
	}
	return w.config.BaseUnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		job, err := w.store.GetJob(tx, scope, auth.token.job.Identity, auth.token.job.JobID)
		if err != nil {
			return err
		}
		if job.ServiceLogin != auth.token.job.ServiceLogin {
			return ErrAuthority
		}
		if auth.mode == "execution" {
			if !sameWorkerClaim(job, auth.token.job) || !executableWorkerJob(job) {
				return ErrConflict
			}
			if err = w.config.Identity.AuthorizeAcceptedJob(tx, workerAccount(job)); err != nil {
				return err
			}
		}
		if err = fn(tx); err != nil {
			return err
		}
		if auth.mode == "execution" {
			// Recheck after potentially waiting for branch, source or registry
			// locks. Time-based authority cannot use the pre-wait snapshot.
			current, err := w.store.GetJob(tx, scope, auth.token.job.Identity, auth.token.job.JobID)
			if err != nil {
				return err
			}
			if !sameWorkerClaim(current, auth.token.job) || !current.ServiceActive || current.CurrentServiceVersion != current.LeaseServiceVersion || current.LeaseServiceVersion == 0 || (current.State != "LEASED" && current.State != "DONE") || !current.ClockAt.Before(current.LeaseUntil) || !current.ClockAt.Before(current.DeadlineAt) {
				return ErrConflict
			}
			return w.config.Identity.AuthorizeAcceptedJob(tx, workerAccount(current))
		}
		return nil
	})
}

// Called only after authority, governance, branch and turn locks. The job lock
// must never precede those locks, including for late supplier evidence.
func (w *WorkerService) authorizePhase(ctx context.Context, scope Scope, id Identity, turn interaction.ControlSnapshot, mode string) error {
	auth, ok := ctx.Value(workerContextKey{}).(workerContext)
	if !ok || auth.token == nil || auth.token.owner != w || auth.mode != mode || auth.token.job.Scope != scope || auth.token.job.Identity != domain.Identity(id) {
		return ErrAuthority
	}
	job, err := w.store.LockJob(ctx, scope, domain.Identity(id), auth.token.job.JobID)
	if err != nil {
		return err
	}
	if job.ServiceLogin != auth.token.job.ServiceLogin {
		return ErrAuthority
	}
	if mode == "execution" && (!sameWorkerClaim(job, auth.token.job) || !executableWorkerJob(job) || turn.Fence != job.Fence) {
		return ErrConflict
	}
	if mode == "execution" {
		return w.config.Identity.AuthorizeAcceptedJob(ctx, workerAccount(job))
	}
	return nil
}
func (w *WorkerService) evidenceContext(ctx context.Context) context.Context {
	auth, ok := ctx.Value(workerContextKey{}).(workerContext)
	if !ok || auth.token == nil || auth.token.owner != w {
		return ctx
	}
	return context.WithValue(ctx, workerContextKey{}, workerContext{token: auth.token, mode: "evidence"})
}
