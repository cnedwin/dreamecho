package facade

import (
	"context"
	"encoding/json"
	"errors"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type LearningCommand = domain.LearningCommand
type LearningCandidate = domain.LearningCandidate
type LearningReceipt = domain.LearningReceipt
type LearningPolicy = domain.LearningPolicy

func DefaultLearningPolicy() LearningPolicy { return domain.DefaultLearningPolicy() }

func LearningCandidateID(sourceID, observerID, ordinal string) string {
	return domain.LearningCandidateID(sourceID, observerID, ordinal)
}

func (s *Service) CommittedLearningStatus(ctx context.Context, v Scope, sourceID, turnID, runID string) (bool, error) {
	if !s.ready(v) || !typedID(sourceID, "source") || !typedID(turnID, "turn") || !typedID(runID, "run") {
		return false, ErrInvalid
	}
	r, ok := s.repository.(ports.CommittedSourceRepository)
	if !ok {
		return false, nil
	}
	return r.CommittedLearningStatus(ctx, v, sourceID, turnID, runID)
}

// LearnCommitted runs only inside a Core-owned unit of work. Original receipts
// are inspected before mutable governance: a replay can inspect the original
// outcome, but it cannot recompute a new fact after suppression or deletion.
func (s *Service) LearnCommitted(ctx context.Context, v Scope, c LearningCommand, policy LearningPolicy) (LearningReceipt, error) {
	if !s.ready(v) || !typedID(c.TurnID, "turn") || !typedID(c.RunID, "run") ||
		!typedID(c.SceneID, "scene") || !typedID(c.CandidateSourceID, "source") ||
		!typedID(c.Candidate.CandidateID, "candidate") || !typedID(c.Candidate.ObserverID, "character") || !policy.Valid() {
		return LearningReceipt{}, ErrInvalid
	}
	if len(c.Candidate.EvidenceGroupIDs) < 1 || len(c.Candidate.EvidenceGroupIDs) > 32 || len(c.Candidate.SourceIDs) < 1 || len(c.Candidate.SourceIDs) > 32 {
		return LearningReceipt{}, ErrInvalid
	}
	for _, id := range c.Candidate.EvidenceGroupIDs {
		if !typedID(id, "evidencegroup") {
			return LearningReceipt{}, ErrInvalid
		}
	}
	for _, id := range c.Candidate.SourceIDs {
		if !typedID(id, "source") {
			return LearningReceipt{}, ErrInvalid
		}
	}
	repository, ok := s.repository.(ports.LearningRepository)
	if !ok {
		return LearningReceipt{}, ErrInvalid
	}
	// The exact command and policy are the idempotency input. No current clock,
	// newly inferred text or mutable projection watermarks enter the fingerprint.
	raw, err := json.Marshal(struct {
		Command LearningCommand
		Policy  LearningPolicy
	}{c, policy})
	if err != nil {
		return LearningReceipt{}, ErrInvalid
	}
	fingerprint := bodyHash(string(raw))
	if prior, err := repository.InspectLearning(ctx, v, c, fingerprint); err == nil {
		return prior, nil
	} else if !errors.Is(err, ErrNotFound) {
		return LearningReceipt{}, err
	}
	snapshot, err := repository.LoadLearningSnapshot(ctx, v, c)
	if err != nil {
		return LearningReceipt{}, err
	}
	decision, err := domain.PlanLearning(policy, snapshot, c.Candidate)
	if err != nil {
		return LearningReceipt{}, ErrInvalid
	}
	return repository.StoreLearning(ctx, v, domain.LearningWrite{Command: c, Decision: decision, Governance: snapshot.Governance, RequestFingerprint: fingerprint})
}

// RegisterCommittedSources is called after Interaction has inserted its real
// receipt in the same transaction. Legacy sources without an origin stay
// ineligible for automatic learning; no origin is invented on their behalf.
func (s *Service) RegisterCommittedSources(ctx context.Context, v Scope, turnID, runID string, sourceIDs []string) error {
	if !s.ready(v) || !typedID(turnID, "turn") || !typedID(runID, "run") || len(sourceIDs) < 1 || len(sourceIDs) > 32 {
		return ErrInvalid
	}
	for _, id := range sourceIDs {
		if !typedID(id, "source") {
			return ErrInvalid
		}
	}
	r, ok := s.repository.(ports.CommittedSourceRepository)
	if !ok {
		return nil
	}
	return r.RegisterCommittedSources(ctx, v, turnID, runID, sourceIDs)
}
