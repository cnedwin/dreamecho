package facade

import (
	"context"
	"fmt"
	memory "dreamecho.local/core/internal/memory/application/facade"
)

// Runtime only proposes cognition; the application owns all durable admission.
type CandidateLearningDecoder interface {
	DecodeLearningCandidates([]byte, CandidateBinding, string) ([]memory.LearningCandidate, error)
}

// TxB registers only a bodyless job. Long-memory processing is asynchronous.
func (s *Service) enqueueCommittedMemory(ctx context.Context, v Scope, id Identity, sourceID, deliveryID, eventID, sceneID string, b CandidateBinding, experiences []memory.CommittedExperienceCertificate) error {
	if _, ok := s.config.CandidateDecoder.(CandidateLearningDecoder); !ok {
		return nil
	}
	ready, err := s.config.Memory.CommittedLearningStatus(ctx, memoryScope(v), sourceID, id.TurnID, id.RunID)
	if err != nil {
		return fmt.Errorf("read committed learning readiness: %w", err)
	}
	if !ready {
		return nil
	}
	auth, ok := ctx.Value(workerContextKey{}).(workerContext)
	if !ok || auth.token == nil || auth.token.owner != s.worker || auth.token.job.Scope != v || Identity(auth.token.job.Identity) != id {
		return nil
	}
	job := auth.token.job
	if job.ServiceLogin == "" || job.AcceptedAuthorizationVersion == 0 {
		return ErrAuthority
	}
	bound := memory.LearningCandidateBinding{Identity: memory.LearningOriginalIdentity{TurnID: id.TurnID, RunID: id.RunID, CommitKey: id.CommitKey, InputFingerprint: id.InputFingerprint}, CandidateID: b.CandidateID, CommitAttemptID: b.CommitAttemptID, ContextReceiptID: b.ContextReceiptID, ContextHash: b.ContextHash, SourceManifestHash: b.SourceManifestHash, ExpectedRevision: b.ExpectedRevision, Fence: b.Fence, AuthorityGeneration: b.AuthorityGeneration, PlanRevision: b.PlanRevision}
	err = s.config.Memory.EnqueueLearning(ctx, memoryScope(v), memory.LearningJobCommand{SchemaVersion: memory.LearningJobSchemaVersion, PolicyVersion: memory.DefaultLearningPolicy().Version, JobID: engineID("job", id.TurnID, "memory_learning_v1"), OriginalJobID: job.JobID, TurnID: id.TurnID, RunID: id.RunID, CommitKey: id.CommitKey, InputFingerprint: id.InputFingerprint, ServiceLogin: job.ServiceLogin, SceneID: sceneID, WorldEventID: eventID, CandidateSourceID: sourceID, DeliverySourceID: deliveryID, AcceptedSessionEpoch: job.AcceptedSessionEpoch, AcceptedAuthorizationVersion: job.AcceptedAuthorizationVersion, Binding: bound, Experiences: experiences})
	if err != nil {
		return fmt.Errorf("append learning job: %w", err)
	}
	return nil
}
