package domain

import "time"

const CommittedExperiencePolicy = "committed_public_experience.v1"

// A bodyless locator of a persisted World observation. The receiving store
// checks every field against World's actual certificate and current governance.
type CommittedExperienceSource struct {
	SourceID       string `json:"sourceId"`
	SourceRevision uint64 `json:"sourceRevision"`
	ContentHash    string `json:"contentHash"`
}
type CommittedExperienceCertificate struct {
	ObservationID string                    `json:"observationId"`
	ObserverID    string                    `json:"observerId"`
	SceneID       string                    `json:"sceneId"`
	TurnID        string                    `json:"turnId"`
	RunID         string                    `json:"runId"`
	EventID       string                    `json:"eventId"`
	Kind          string                    `json:"kind"`
	Source        CommittedExperienceSource `json:"source"`
	EventSequence uint64                    `json:"eventSequence"`
	WorldRevision uint64                    `json:"worldRevision"`
	OccurredAt    time.Time                 `json:"occurredAt"`
}
type CommittedExperienceResult struct {
	ObservationID, ObserverID string
	GroupIDs, MemoryIDs       []string
	AlreadyStored             bool
}

func ValidCommittedExperience(c CommittedExperienceCertificate, observer string) bool {
	return PreferenceID(observer, "character") && c.ObserverID == observer && PreferenceID(c.ObservationID, "observation") && PreferenceID(c.SceneID, "scene") && PreferenceID(c.TurnID, "turn") && PreferenceID(c.RunID, "run") && PreferenceID(c.EventID, "event") && PreferenceID(c.Source.SourceID, "source") && c.Source.SourceRevision > 0 && c.Source.SourceRevision <= PreferenceMaxCounter && preferenceHash.MatchString(c.Source.ContentHash) && c.EventSequence > 0 && c.EventSequence <= PreferenceMaxCounter && c.WorldRevision > 0 && c.WorldRevision <= PreferenceMaxCounter && !c.OccurredAt.IsZero() && (c.Kind == "player_input" || c.Kind == "approved_delivery")
}
