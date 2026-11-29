package facade

import (
	memory "dreamecho.local/core/internal/memory/application/facade"
	"encoding/json"
)

func relationshipParticipant(ids []string, actor string) bool {
	for _, id := range ids {
		if id == actor {
			return true
		}
	}
	return false
}

// Rebuild the complete source set from every evidence component, rather than
// trusting a self-consistent manifest which might omit a qualifier.
func relationshipComponentsMatch(raw json.RawMessage, manifest memory.SourceManifest, g memory.GovernanceRevision) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	refs := map[string]memory.SourceRef{}
	add := func(raw json.RawMessage) bool {
		var component struct {
			Source *memory.SourceRef `json:"source"`
		}
		if json.Unmarshal(raw, &component) != nil || component.Source == nil {
			return false
		}
		ref := *component.Source
		if !relationshipSourceID.MatchString(ref.SourceID) || ref.SourceRevision == 0 || !relationshipHash.MatchString(ref.ContentHash) {
			return false
		}
		if prior, ok := refs[ref.SourceID]; ok && prior != ref {
			return false
		}
		refs[ref.SourceID] = ref
		return true
	}
	for name, value := range fields {
		switch name {
		case "claim", "subjectBinding":
			if !add(value) {
				return false
			}
		case "corrections", "negations", "conditions", "counterEvidence", "temporalLimits":
			var values []json.RawMessage
			if json.Unmarshal(value, &values) != nil || values == nil {
				return false
			}
			for _, item := range values {
				if !add(item) {
					return false
				}
			}
		default:
			return false
		}
	}
	if _, ok := fields["claim"]; !ok || len(refs) != len(manifest.Sources) {
		return false
	}
	for _, ref := range manifest.Sources {
		// Preserve the exact source-local watermark. It is independently
		// reconstructed by the repository and differs from the branch watermark.
		if found, ok := refs[ref.SourceID]; !ok || found != ref {
			return false
		}
	}
	return true
}
