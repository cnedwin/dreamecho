package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"errors"
)

func (s *AuthorExecutionService) token(cap *AuthorExecutionCapability) (*authorExecutionToken, error) {
	if s == nil || cap == nil || cap.token == nil || cap.token.owner != s {
		return nil, domain.ErrAuthority
	}
	return cap.token, nil
}
func (s *AuthorExecutionService) DiscoverPending(ctx context.Context, limit uint32) ([]domain.AuthorExecutionLocator, error) {
	if s == nil || s.config.Discovery == nil || limit < 1 || limit > 32 {
		return nil, domain.ErrAuthorExecutionInvalid
	}
	w, e := s.config.Discovery.DiscoveryWitness(ctx)
	if e != nil {
		return nil, e
	}
	if w.ServiceKey != s.config.ServiceKey || w.Region != s.config.Region || w.DiscoveryLogin == "" || w.ExecutionLogin == "" || w.DiscoveryLogin == w.ExecutionLogin {
		return nil, domain.ErrAuthority
	}
	items, e := s.config.Discovery.Discover(ctx, limit)
	if e != nil {
		return nil, e
	}
	if len(items) > int(limit) {
		return nil, domain.ErrAuthorExecutionInvalid
	}
	out := make([]domain.AuthorExecutionLocator, len(items))
	for i, v := range items {
		if domain.ValidateAuthorExecutionLocator(v) != nil || v.Scope.Region != s.config.Region {
			return nil, domain.ErrAuthority
		}
		out[i] = v
	}
	return out, nil
}
func (s *AuthorExecutionService) InspectClaim(ctx context.Context, locator domain.AuthorExecutionLocator, claimID string) (domain.AuthorExecutionInspection, error) {
	empty := domain.AuthorExecutionInspection{}
	if s == nil || s.config.BaseUnitOfWork == nil || domain.ValidateAuthorExecutionLocator(locator) != nil || locator.Scope.Region != s.config.Region {
		return empty, domain.ErrAuthorExecutionInvalid
	}
	var task domain.AuthorExecutionTask
	located := false
	k, e := s.config.BaseUnitOfWork.Within(ctx, locator.Scope, func(tx context.Context) error {
		v, e := s.config.Store.ReadTask(tx, locator)
		if errors.Is(e, domain.ErrNotFound) {
			return nil
		}
		if e != nil {
			return e
		}
		if !authorTaskMetadata(v, locator) || v.ServiceKey != s.config.ServiceKey || claimID != "" && v.ClaimID != claimID {
			return domain.ErrAuthorExecutionConflict
		}
		task = domain.CloneAuthorExecutionTask(v)
		located = true
		return nil
	})
	if e != nil {
		return empty, e
	}
	if k != domain.Committed {
		return empty, domain.ErrAuthorExecutionUnavailable
	}
	if !located {
		return empty, nil
	}
	return domain.AuthorExecutionInspection{Located: true, Task: &task}, nil
}
func (s *AuthorExecutionService) Claim(ctx context.Context, locator domain.AuthorExecutionLocator) (AuthorExecutionClaimResult, error) {
	out := AuthorExecutionClaimResult{Knowledge: domain.KnownNotCommitted}
	if s == nil || s.config.BaseUnitOfWork == nil || domain.ValidateAuthorExecutionLocator(locator) != nil || locator.Scope.Region != s.config.Region {
		return out, domain.ErrAuthorExecutionInvalid
	}
	var granted bool
	k, e := s.config.BaseUnitOfWork.Within(ctx, locator.Scope, func(tx context.Context) error {
		_, proof, identity, now, e := s.verifyWriterInTransaction(tx, locator.Scope, true)
		if e != nil {
			return e
		}
		before, e := s.config.Store.ReadTask(tx, locator)
		if e != nil {
			return e
		}
		if !authorTaskMetadata(before, locator) || before.ServiceKey != s.config.ServiceKey || before.AuthorityIdentityHash != identity || before.AuthorityGeneration != proof.Generation {
			return domain.ErrAuthorExecutionConflict
		}
		service, e := s.config.Store.ReadService(tx, before.ServiceKey, before.Scope.Region, before.ServiceVersion)
		if e != nil {
			return e
		}
		task, e := s.config.Store.LockTask(tx, locator)
		if e != nil {
			return e
		}
		if !authorTaskMetadata(task, locator) || task.AuthorityIdentityHash != identity || task.AuthorityGeneration != proof.Generation || task.ServiceVersion != service.Version || task.WorkerID != service.WorkerID || task.WriterID != service.WriterID || task.AssignedServiceLogin != service.ExecutionLogin {
			return domain.ErrAuthorExecutionConflict
		}
		now, e = s.config.Store.ReadClock(tx)
		if e != nil {
			return e
		}
		out.Task = domain.CloneAuthorExecutionTask(task)
		decision := domain.AuthorExecutionTaskDecision(task, now)
		if decision == "terminal" {
			out.Disposition = "terminal"
			return nil
		}
		if decision == "inspect_original" {
			out.Disposition = "reconciling"
			return nil
		}
		if s.executionKind() == "production" {
			// Persisted Runtime consumption is authoritative even when the
			// legacy operation-control flags have not observed the call yet.
			undispatched, e := s.authorCapabilityUndispatched(tx, task)
			if e != nil {
				return e
			}
			if !undispatched {
				out.Disposition = "reconciling"
				return nil
			}
		}
		desc := s.config.Handler.Describe()
		unsupported := service.HandlerVersion != desc.HandlerVersion || service.RecipeVersion != desc.RecipeVersion || service.ConfigurationHash != task.ConfigurationHash || string(service.CanonicalConfigurationJSON) != string(task.CanonicalConfigurationJSON)
		if decision == "negative_recovery_required" || !service.Active || unsupported {
			reason := "failed_before_dispatch"
			if !now.Before(task.DeadlineAt) {
				reason = "budget_exhausted"
			}
			result, e := s.closeNegativeInTransaction(tx, task, reason)
			if e != nil {
				return e
			}
			out.Task = result.Task
			out.Disposition = "closed_negative"
			return nil
		}
		if decision == "busy" {
			out.Disposition = "busy"
			return nil
		}
		if task.TaskVersion >= 9007199254740991 || task.LeaseEpoch >= 9007199254740991 {
			return domain.ErrAuthorExecutionConflict
		}
		claimID, e := newPublicID("claim")
		if e != nil {
			return e
		}
		var exclusionID *string
		if decision == "handoff_required" {
			id, e := newPublicID("decision")
			if e != nil {
				return e
			}
			excluded, e := s.config.Store.ExcludeUndispatched(tx, domain.AuthorExecutionExclusionRequest{AuthorExecutionLocator: locator, Kind: "CLAIM_HANDOFF", ExclusionID: id, ExpectedTaskVersion: task.TaskVersion, ExpectedLeaseEpoch: task.LeaseEpoch, ExpectedClaimID: task.ClaimID, ExpectedRunnerID: task.RunnerID, NextClaimID: claimID, NextRunnerID: s.config.RunnerID, NextLeaseEpoch: task.LeaseEpoch + 1, Reason: "lease_expired", AuthorityGeneration: proof.Generation, AuthorityIdentityHash: identity, WriterEvidenceHash: proof.EvidenceHash})
			if e != nil {
				return e
			}
			if excluded.Kind != "CLAIM_HANDOFF" || excluded.ExclusionID != id || excluded.Task.AuthorExecutionLocator != locator || !authorContextHash.MatchString(excluded.EvidenceHash) {
				return domain.ErrAuthorExecutionConflict
			}
			task = excluded.Task
			exclusionID = &id
		}
		claimed, e := s.config.Store.ClaimTask(tx, domain.AuthorExecutionClaim{AuthorExecutionLocator: locator, ServiceKey: task.ServiceKey, ServiceVersion: task.ServiceVersion, RunnerID: s.config.RunnerID, ClaimID: claimID, ExpectedTaskVersion: task.TaskVersion, ExpectedLeaseEpoch: task.LeaseEpoch, LeaseDuration: s.config.LeaseDuration, ExclusionID: exclusionID})
		if e != nil {
			return e
		}
		_, again, againIdentity, after, e := s.verifyWriterInTransaction(tx, locator.Scope, false)
		if e != nil {
			return e
		}
		lease := domain.AuthorExecutionLeaseFromTask(claimed)
		if !authorTaskMetadata(claimed, locator) || againIdentity != identity || again.Generation != proof.Generation || claimed.RunnerID != s.config.RunnerID || claimed.ClaimID != claimID || claimed.LeaseEpoch != task.LeaseEpoch+1 || !domain.AuthorExecutionCanCompute(claimed, lease, after) {
			return domain.ErrAuthorExecutionConflict
		}
		out.Task = domain.CloneAuthorExecutionTask(claimed)
		out.Disposition = "claimed"
		granted = true
		return nil
	})
	out.Knowledge = k
	if e == nil && k == domain.Committed && granted {
		out.Capability = &AuthorExecutionCapability{token: &authorExecutionToken{owner: s, lease: domain.AuthorExecutionLeaseFromTask(out.Task)}}
	}
	return out, e
}
func (s *AuthorExecutionService) Renew(ctx context.Context, cap *AuthorExecutionCapability) (AuthorExecutionClaimResult, error) {
	out := AuthorExecutionClaimResult{Knowledge: domain.KnownNotCommitted}
	token, e := s.token(cap)
	if e != nil {
		return out, e
	}
	if !token.started.CompareAndSwap(false, true) {
		return out, domain.ErrAuthorExecutionConflict
	}
	var renewed bool
	k, e := s.config.BaseUnitOfWork.Within(ctx, token.lease.Scope, func(tx context.Context) error {
		_, proof, identity, now, e := s.verifyWriterInTransaction(tx, token.lease.Scope, true)
		if e != nil {
			return e
		}
		task, e := s.config.Store.LockTask(tx, token.lease.AuthorExecutionLocator)
		if e != nil {
			return e
		}
		if identity != token.lease.AuthorityIdentityHash || proof.Generation != token.lease.AuthorityGeneration || !domain.AuthorExecutionCanCompute(task, token.lease, now) {
			return domain.ErrAuthorExecutionConflict
		}
		next, e := s.config.Store.RenewTask(tx, domain.AuthorExecutionRenew{Lease: token.lease, LeaseDuration: s.config.LeaseDuration})
		if e != nil {
			return e
		}
		_, again, againIdentity, after, e := s.verifyWriterInTransaction(tx, token.lease.Scope, false)
		if e != nil {
			return e
		}
		if againIdentity != identity || again.Generation != proof.Generation || next.LeaseEpoch != task.LeaseEpoch || next.ClaimID != task.ClaimID || next.TaskVersion != task.TaskVersion+1 || !domain.AuthorExecutionCanCompute(next, domain.AuthorExecutionLeaseFromTask(next), after) {
			return domain.ErrAuthorExecutionConflict
		}
		out.Task = domain.CloneAuthorExecutionTask(next)
		out.Disposition = "renewed"
		renewed = true
		return nil
	})
	out.Knowledge = k
	if e == nil && k == domain.Committed && renewed {
		out.Capability = &AuthorExecutionCapability{token: &authorExecutionToken{owner: s, lease: domain.AuthorExecutionLeaseFromTask(out.Task)}}
	}
	return out, e
}
func (s *AuthorExecutionService) closeNegativeInTransaction(ctx context.Context, task domain.AuthorExecutionTask, reason string) (AuthorExecutionPhaseResult, error) {
	out := AuthorExecutionPhaseResult{Knowledge: domain.KnownNotCommitted}
	id, e := newPublicID("decision")
	if e != nil {
		return out, e
	}
	excluded, e := s.ExcludeUndispatchedInTransaction(ctx, task.AuthorExecutionLocator, domain.AuthorExecutionExclusionRequest{AuthorExecutionLocator: task.AuthorExecutionLocator, ExclusionID: id, Reason: reason})
	if e != nil {
		return out, e
	}
	terminal, e := s.config.Commerce.AbortKnown(ctx, excluded.Actor, excluded.Negative)
	if e != nil {
		return out, e
	}
	done, e := s.FinalizeCancelledInTransaction(ctx, excluded, terminal)
	if e != nil {
		return out, e
	}
	out.Task = done
	out.Terminal = &terminal
	return out, nil
}
