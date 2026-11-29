package facade

import (
	memory "dreamecho.local/core/internal/memory/application/facade"
	"encoding/json"
)

type ActorContextReceipt struct {
	StepID              string                `json:"stepId"`
	ContextID           string                `json:"contextId"`
	ContextHash         string                `json:"contextHash"`
	ObserverCharacterID string                `json:"observerCharacterId"`
	ReadScope           json.RawMessage       `json:"readScope"`
	OutputAudience      json.RawMessage       `json:"outputAudience"`
	EvidenceGroupIDs    []string              `json:"evidenceGroupIds"`
	SourceManifest      memory.SourceManifest `json:"sourceManifest"`
}
type CandidateBuilder interface {
	BuildCandidate(CandidateBinding, []ActorContextReceipt, []json.RawMessage, memory.SourceManifest) ([]byte, error)
}
