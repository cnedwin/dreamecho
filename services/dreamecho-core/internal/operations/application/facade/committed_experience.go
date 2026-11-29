package facade

import (
	"context"

	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

// captureCommittedExperiences is called in the existing TxB after World commit.
// Its return value is metadata for the durable queue, never a learning result.
// SQL closes every certificate against the actual Interaction receipt at COMMIT.
func (s *Service) captureCommittedExperiences(ctx context.Context, scope Scope, c CommitCommand, expectedRevision uint64, approved world.Approved, input, delivery memory.SourceRef) ([]memory.CommittedExperienceCertificate, error) {
	if s == nil || s.config.World == nil {
		return nil, ErrInvalid
	}
	ref := func(s memory.SourceRef) world.ExperienceSource {
		return world.ExperienceSource{SourceID: s.SourceID, SourceRevision: s.SourceRevision, ContentHash: s.ContentHash}
	}
	observations, err := s.config.World.CaptureCommittedPublicExperience(ctx, worldScope(scope), world.CommittedPublicExperienceCommand{Commit: world.CommitCommand{ExpectedRevision: expectedRevision, TurnID: c.Identity.TurnID, RunID: c.Identity.RunID, EventID: c.WorldEventID, Approved: approved}, InputSource: ref(input), DeliverySource: ref(delivery)})
	if err != nil {
		return nil, err
	}
	result := make([]memory.CommittedExperienceCertificate, 0, len(observations))
	for _, ob := range observations {
		result = append(result, memory.CommittedExperienceCertificate{ObservationID: ob.ObservationID, ObserverID: ob.ObserverID, SceneID: ob.SceneID, TurnID: ob.TurnID, RunID: ob.RunID, EventID: ob.EventID, Kind: ob.Kind, Source: memory.CommittedExperienceSource{SourceID: ob.Source.SourceID, SourceRevision: ob.Source.SourceRevision, ContentHash: ob.Source.ContentHash}, EventSequence: ob.EventSequence, WorldRevision: ob.WorldRevision, OccurredAt: ob.OccurredAt.UTC()})
	}
	return result, nil
}
