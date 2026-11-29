package facade

import (
	"context"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type LearningJobCommand = domain.LearningJobCommand
type LearningJob = domain.LearningJob
type LearningJobClaim = domain.LearningJobClaim
type LearningJobAdvance = domain.LearningJobAdvance
type LearningJobLocator = domain.LearningJobLocator
type LearningJobDiscovery = ports.LearningJobDiscovery
type LearningCandidateBinding = domain.LearningCandidateBinding
type LearningOriginalIdentity = domain.LearningOriginalIdentity

const LearningJobSchemaVersion = domain.LearningJobSchemaVersion

func (s *Service) EnqueueLearning(ctx context.Context, v Scope, c LearningJobCommand) error {
	if c.Experiences == nil {
		c.Experiences = []CommittedExperienceCertificate{}
	}
	if !s.ready(v) || !domain.ValidLearningJobCommand(c) {
		return ErrInvalid
	}
	r, ok := s.repository.(ports.LearningQueueRepository)
	if !ok {
		return ErrInvalid
	}
	return r.EnqueueLearning(ctx, v, c)
}
func (s *Service) ReadLearningJob(ctx context.Context, v Scope, id string) (LearningJob, error) {
	if !s.ready(v) || !typedID(id, "job") {
		return LearningJob{}, ErrInvalid
	}
	r, ok := s.repository.(ports.LearningQueueRepository)
	if !ok {
		return LearningJob{}, ErrInvalid
	}
	return r.ReadLearningJob(ctx, v, id)
}
func (s *Service) ClaimLearningJob(ctx context.Context, v Scope, c LearningJobClaim) (LearningJob, error) {
	if !s.ready(v) || !typedID(c.JobID, "job") || !typedID(c.WorkerID, "worker") || !typedID(c.ClaimID, "claim") || c.ServiceVersion < 1 || c.LeaseDuration < time.Second || c.LeaseDuration > 90*time.Second {
		return LearningJob{}, ErrInvalid
	}
	r, ok := s.repository.(ports.LearningQueueRepository)
	if !ok {
		return LearningJob{}, ErrInvalid
	}
	return r.ClaimLearningJob(ctx, v, c)
}
func (s *Service) AdvanceLearningJob(ctx context.Context, v Scope, c LearningJobAdvance) (LearningJob, error) {
	if !s.ready(v) || !typedID(c.JobID, "job") || !typedID(c.WorkerID, "worker") || !typedID(c.ClaimID, "claim") || c.LeaseGeneration < 1 || c.ServiceVersion < 1 || c.NextCandidate < 0 || c.NextCandidate > 192 || c.NextExperience < 0 || c.NextExperience > 64 {
		return LearningJob{}, ErrInvalid
	}
	switch c.State {
	case "PENDING", "COMPLETE", "HELD", "SKIPPED", "ERASED", "DEAD_LETTER":
	default:
		return LearningJob{}, ErrInvalid
	}
	r, ok := s.repository.(ports.LearningQueueRepository)
	if !ok {
		return LearningJob{}, ErrInvalid
	}
	return r.AdvanceLearningJob(ctx, v, c)
}
