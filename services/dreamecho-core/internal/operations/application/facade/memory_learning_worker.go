package facade

import (
	"context"
	"errors"

	identity "dreamecho.local/core/internal/identity/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type MemoryLearningWorkerConfig struct {
	ExecutionWorker *WorkerService
	Discovery       memory.LearningJobDiscovery
	// A governed experience projection processes whole observation certificates.
	// Nonempty certificates cannot be declared processed without this installer.
	ProjectExperience func(context.Context, Scope, memory.LearningJob) (int, bool, error)
}
type MemoryLearningWorker struct{ config MemoryLearningWorkerConfig }
type MemoryLearningResult struct {
	Knowledge   Knowledge
	Disposition string
	Job         memory.LearningJob
}

func NewMemoryLearningWorker(c MemoryLearningWorkerConfig) (*MemoryLearningWorker, error) {
	if c.ExecutionWorker == nil || c.Discovery == nil || c.ExecutionWorker.control == nil {
		return nil, ErrInvalid
	}
	if _, ok := c.ExecutionWorker.control.config.CandidateDecoder.(CandidateLearningDecoder); !ok {
		return nil, ErrInvalid
	}
	return &MemoryLearningWorker{c}, nil
}

func (m *MemoryLearningWorker) Discover(ctx context.Context, limit uint32) ([]memory.LearningJobLocator, error) {
	if m == nil {
		return nil, ErrInvalid
	}
	w := m.config.ExecutionWorker
	witness, err := w.config.Discovery.DiscoveryWitness(ctx)
	if err != nil {
		return nil, err
	}
	return m.config.Discovery.DiscoverLearning(ctx, witness.ServiceLogin, witness.Region, limit)
}

func learningJobIdentity(q memory.LearningJob) Identity {
	c := q.Command
	return Identity{TurnID: c.TurnID, RunID: c.RunID, CommitKey: c.CommitKey, InputFingerprint: c.InputFingerprint}
}
func learningScope(v memory.Scope) Scope {
	return Scope{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, InstanceID: v.InstanceID, BranchID: v.BranchID}
}

// Process only derives private cognition. No model, world action, dispatch
// authorization, settlement or reservation method is called by this worker.
func (m *MemoryLearningWorker) Process(ctx context.Context, locator memory.LearningJobLocator) (MemoryLearningResult, error) {
	out := MemoryLearningResult{Knowledge: KnownNotCommitted}
	if m == nil {
		return out, ErrInvalid
	}
	w := m.config.ExecutionWorker
	s := w.control
	v := learningScope(locator.Scope)
	witness, err := w.witness(ctx, v)
	if err != nil {
		return out, err
	}
	claimID, err := newPublicID("claim")
	if err != nil {
		return out, err
	}
	var claimed memory.LearningJob
	knowledge, err := w.config.BaseUnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if _, e := s.authority(tx, v, true); e != nil {
			return e
		}
		q, e := s.config.Memory.ReadLearningJob(tx, memoryScope(v), locator.JobID)
		if e != nil {
			return e
		}
		if q.Command.TurnID != locator.TurnID || q.Command.RunID != locator.RunID || q.Command.CommitKey != locator.CommitKey || q.Command.InputFingerprint != locator.InputFingerprint || q.Command.ServiceLogin != witness.ServiceLogin {
			return ErrAuthority
		}
		if q.State != "PENDING" && q.State != "LEASED" {
			out.Job = q
			out.Disposition = "terminal"
			return nil
		}
		if q.State == "LEASED" && q.LeaseUntil.After(q.ClockAt) {
			out.Job = q
			out.Disposition = "busy"
			return nil
		}
		original, e := w.store.GetJob(tx, v, domain.Identity(learningJobIdentity(q)), q.Command.OriginalJobID)
		if e != nil {
			return e
		}
		if !original.ServiceActive || original.ServiceLogin != witness.ServiceLogin || original.CurrentServiceVersion == 0 {
			return ErrAuthority
		}
		claimed, e = s.config.Memory.ClaimLearningJob(tx, memoryScope(v), memory.LearningJobClaim{JobID: locator.JobID, ServiceLogin: witness.ServiceLogin, WorkerID: w.config.WorkerID, ClaimID: claimID, ExpectedLeaseGeneration: q.LeaseGeneration, ServiceVersion: original.CurrentServiceVersion, LeaseDuration: w.config.LeaseDuration})
		return e
	})
	out.Knowledge = knowledge
	if err != nil || knowledge != Committed {
		return out, err
	}
	if claimed.Command.JobID == "" {
		return out, nil
	}
	out.Job = claimed
	if claimed.State == "DEAD_LETTER" {
		out.Disposition = "dead_letter"
		return out, nil
	}
	knowledge, err = w.config.BaseUnitOfWork.Within(ctx, v, func(tx context.Context) error {
		if _, e := s.authority(tx, v, true); e != nil {
			return e
		}
		q, e := s.config.Memory.ReadLearningJob(tx, memoryScope(v), locator.JobID)
		if e != nil {
			return e
		}
		if q.State != "LEASED" || q.ClaimID != claimID || q.LeaseGeneration != claimed.LeaseGeneration || q.LeaseOwner != w.config.WorkerID || q.LeaseServiceVersion != claimed.LeaseServiceVersion || !q.ClockAt.Before(q.LeaseUntil) {
			return ErrConflict
		}
		advance := memory.LearningJobAdvance{JobID: locator.JobID, ServiceLogin: witness.ServiceLogin, WorkerID: w.config.WorkerID, ClaimID: claimID, LeaseGeneration: q.LeaseGeneration, ServiceVersion: q.LeaseServiceVersion, NextCandidate: q.NextCandidate, NextExperience: q.NextExperience, State: "COMPLETE", Reason: "processed"}
		finish := func() error {
			var e error
			out.Job, e = s.config.Memory.AdvanceLearningJob(tx, memoryScope(v), advance)
			out.Disposition = advance.State
			return e
		}
		if e = w.config.Identity.AuthorizeAcceptedJob(tx, identity.AcceptedJobAuthorization{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, SessionEpoch: q.Command.AcceptedSessionEpoch, AuthorizationVersion: q.Command.AcceptedAuthorizationVersion}); e != nil {
			if errors.Is(e, identity.ErrUnauthorized) || errors.Is(e, identity.ErrForbidden) {
				advance.State = "SKIPPED"
				advance.Reason = "current_account_unavailable"
				return finish()
			}
			return e
		}
		settings, e := s.config.Memory.ReadLearningSettings(tx, memoryScope(v))
		if e != nil {
			return e
		}
		if !settings.LearningEnabled {
			advance.State = "SKIPPED"
			advance.Reason = "learning_disabled"
			return finish()
		}
		body, e := s.config.Memory.ReadSourceBody(tx, memoryScope(v), q.Command.CandidateSourceID)
		if errors.Is(e, memory.ErrNotFound) || errors.Is(e, memory.ErrBlocked) {
			advance.State = "HELD"
			advance.Reason = "source_unavailable"
			return finish()
		}
		if e != nil {
			return e
		}
		if len(q.Command.Experiences) > 0 {
			if m.config.ProjectExperience == nil {
				advance.State = "HELD"
				advance.Reason = "experience_projector_unavailable"
				return finish()
			}
			next, complete, e := m.config.ProjectExperience(tx, v, q)
			if e != nil {
				if errors.Is(e, memory.ErrBudget) {
					advance.State = "HELD"
					advance.Reason = "evidence_budget_exceeded"
					return finish()
				}
				return e
			}
			if next < q.NextExperience || next > 64 {
				return ErrInconsistent
			}
			advance.NextExperience = next
			if !complete {
				advance.State = "PENDING"
				advance.Reason = "experience_projection_pending"
				return finish()
			}
		}
		b := q.Command.Binding
		binding := CandidateBinding{Identity: Identity{TurnID: b.Identity.TurnID, RunID: b.Identity.RunID, CommitKey: b.Identity.CommitKey, InputFingerprint: b.Identity.InputFingerprint}, CandidateID: b.CandidateID, CommitAttemptID: b.CommitAttemptID, ContextReceiptID: b.ContextReceiptID, ContextHash: b.ContextHash, SourceManifestHash: b.SourceManifestHash, ExpectedRevision: b.ExpectedRevision, Fence: b.Fence, AuthorityGeneration: b.AuthorityGeneration, PlanRevision: b.PlanRevision}
		if binding.Identity != learningJobIdentity(q) {
			return ErrInconsistent
		}
		decoder := s.config.CandidateDecoder.(CandidateLearningDecoder)
		candidates, e := decoder.DecodeLearningCandidates([]byte(body.Text), binding, q.Command.CandidateSourceID)
		if e != nil {
			return e
		}
		candidateSources := make([]string, len(candidates))
		for index := range candidateSources {
			candidateSources[index] = q.Command.CandidateSourceID
		}
		privateRecords, e := s.config.Memory.ReadCommittedPrivatePersonas(tx, memoryScope(v), memory.PrivatePersonaBinding{TurnID: q.Command.TurnID, RunID: q.Command.RunID, CommitKey: q.Command.CommitKey, PublicCandidateSourceID: q.Command.CandidateSourceID, Fence: binding.Fence, AuthorityGeneration: binding.AuthorityGeneration, PlanRevision: binding.PlanRevision})
		if errors.Is(e, memory.ErrNotFound) || errors.Is(e, memory.ErrBlocked) {
			advance.State = "HELD"
			advance.Reason = "source_unavailable"
			return finish()
		}
		if e != nil {
			return e
		}
		for _, record := range privateRecords {
			privateCandidates, e := privatePersonaLearningCandidates(record)
			if e != nil {
				return e
			}
			for _, candidate := range privateCandidates {
				candidates = append(candidates, candidate)
				candidateSources = append(candidateSources, record.SourceID)
			}
		}
		if len(candidates) > 192 || q.NextCandidate > len(candidates) {
			return ErrInconsistent
		}
		end := q.NextCandidate + 4
		if end > len(candidates) {
			end = len(candidates)
		}
		for index, candidate := range candidates[q.NextCandidate:end] {
			if _, e = s.config.Memory.LearnCommitted(tx, memoryScope(v), memory.LearningCommand{TurnID: q.Command.TurnID, RunID: q.Command.RunID, SceneID: q.Command.SceneID, CandidateSourceID: candidateSources[q.NextCandidate+index], Candidate: candidate}, memory.DefaultLearningPolicy()); e != nil {
				return e
			}
		}
		advance.NextCandidate = end
		if end < len(candidates) {
			advance.State = "PENDING"
			advance.Reason = "candidate_budget_yield"
		} else if len(candidates) == 0 {
			advance.Reason = "no_memory_candidates"
		}
		original, e := w.store.GetJob(tx, v, domain.Identity(learningJobIdentity(q)), q.Command.OriginalJobID)
		if e != nil {
			return e
		}
		if !original.ServiceActive || original.ServiceLogin != witness.ServiceLogin || original.CurrentServiceVersion != q.LeaseServiceVersion {
			return ErrAuthority
		}
		if e = w.config.Identity.AuthorizeAcceptedJob(tx, identity.AcceptedJobAuthorization{TenantID: v.TenantID, PrincipalID: v.PrincipalID, Region: v.Region, SessionEpoch: q.Command.AcceptedSessionEpoch, AuthorizationVersion: q.Command.AcceptedAuthorizationVersion}); e != nil {
			return e
		}
		if _, e = s.authority(tx, v, true); e != nil {
			return e
		}
		return finish()
	})
	out.Knowledge = knowledge
	if knowledge != Committed {
		out.Job = claimed
		if knowledge == Reconciling {
			out.Disposition = "reconciling"
		} else {
			out.Disposition = "known_not_committed"
		}
	}
	return out, err
}
