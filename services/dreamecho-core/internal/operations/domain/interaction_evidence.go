package domain

import (
	"encoding/json"
	"time"
)

// InteractionEvidenceFact is a bodyless certificate written by Core in the
// original business transaction. Observations and later knowledge are distinct.
// Candidate/configuration/prompt bodies never belong in this index.
type InteractionEvidenceFact struct {
	ContentWorldVersionID     string   `json:"contentWorldVersionId,omitempty"`
	ActionType                string   `json:"actionType,omitempty"`
	BeforeSceneID             string   `json:"beforeSceneId,omitempty"`
	AfterSceneID              string   `json:"afterSceneId,omitempty"`
	PresentationSceneID       string   `json:"presentationSceneId,omitempty"`
	PresentBefore             []string `json:"presentBefore,omitempty"`
	PresentAfter              []string `json:"presentAfter,omitempty"`
	ApprovedSpeakers          []string `json:"approvedSpeakers,omitempty"`
	PrivateAudience           []string `json:"privateAudience,omitempty"`
	ObservedEventRefs         []string `json:"observedEventRefs,omitempty"`
	KnowledgeAcquisitionRefs  []string `json:"knowledgeAcquisitionRefs,omitempty"`
	KnowledgeAcquisitionState string   `json:"knowledgeAcquisitionState,omitempty"`
	DecisionPointID           string   `json:"decisionPointId,omitempty"`
	ChoiceID                  string   `json:"choiceId,omitempty"`
	ItemID                    string   `json:"itemId,omitempty"`
	Quantity                  *uint64  `json:"quantity,omitempty"`
	PreparedBindingHash       string   `json:"preparedBindingHash,omitempty"`
}
type InspectionOperator struct {
	Scope                              Scope
	SessionEpoch, AuthorizationVersion uint64
}
type InteractionEvidenceQuery struct {
	PlayerID, ContentWorldVersionID, InstanceID, BranchID, CharacterID, TurnID, RunID, EventID, Status string
	From, To                                                                                           time.Time
	Limit                                                                                              int
	Watermark                                                                                          uint64
	BeforeAt                                                                                           time.Time
	BeforeTurnID                                                                                       string
}
type InteractionEvidencePage struct {
	Coverage            json.RawMessage   `json:"coverage"`
	Records             []json.RawMessage `json:"records"`
	ProjectionWatermark uint64            `json:"projectionWatermark"`
	NextCursor          string            `json:"nextCursor,omitempty"`
	HasMore             bool              `json:"-"`
	LastAt              time.Time         `json:"-"`
	LastTurnID          string            `json:"-"`
}
