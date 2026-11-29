package facade

import (
	"dreamecho.local/core/internal/content/domain"
	"encoding/json"
)

func playerMediaGenerationBodySchema(raw []byte) string {
	var body struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return ""
	}
	switch body.Kind {
	case "approved_dialogue":
		return "PlayerMediaApprovedInputV1"
	case "media":
		return "PlayerMediaResultPayloadV1"
	}
	return ""
}
func playerMediaDependencyKey(raw json.RawMessage) (string, bool) {
	d, e := domain.DecodePlayerMediaWorldDependency(raw)
	if e != nil {
		return "", false
	}
	return generationClosureKey("world_delivery", d.Source.SourceID, d.BranchID, d.Source.SourceRevision, d.Source.ContentHash), true
}
