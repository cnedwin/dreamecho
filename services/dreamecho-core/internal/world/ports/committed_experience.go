package ports

import (
	"context"
	"time"
)

// These values describe persisted World observations; none is a permission token.
type ExperienceSource struct {
	SourceID       string
	SourceRevision uint64
	ContentHash    string
}
type CommittedExperienceObservation struct {
	ObservationID, ObserverID, SceneID, TurnID, RunID, EventID, Kind string
	Source                                                           ExperienceSource
	EventSequence, WorldRevision                                     uint64
	OccurredAt                                                       time.Time
}
type CaptureCommittedExperience struct {
	TurnID, RunID, EventID, BeforeScene string
	BeforePresent                       []string
	BeforeRevision                      uint64
	InputSource, DeliverySource         ExperienceSource
}
type CommittedExperienceRepository interface {
	CaptureCommittedPublicExperience(context.Context, Scope, CaptureCommittedExperience) ([]CommittedExperienceObservation, error)
}
