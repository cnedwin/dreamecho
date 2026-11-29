package facade

import (
	"encoding/json"
	"time"

	memory "dreamecho.local/core/internal/memory/application/facade"
)

// Private candidates remain distinct from public AgentProposals and retain
// their own committed Source as the erasure ancestor and idempotency identity.
func privatePersonaLearningCandidates(record memory.PrivatePersonaRecord) ([]memory.LearningCandidate, error) {
	if err := validatePrivatePersonaResult(record.ContextJSON, record.ResultJSON); err != nil {
		return nil, err
	}
	var ctx struct {
		Watermark            struct{ CutoffAt time.Time }
		PublicEvidenceGroups []struct {
			GroupID     string
			ValidPeriod struct{ EndsAt *time.Time }
		}
	}
	var result struct {
		ObserverCharacterID string
		Candidates          []struct {
			Value                               json.RawMessage
			SupportingEvidence, CounterEvidence []string
			SourceManifest                      memory.SourceManifest
		}
	}
	if json.Unmarshal(record.ContextJSON, &ctx) != nil || json.Unmarshal(record.ResultJSON, &result) != nil || result.ObserverCharacterID != record.ObserverID || ctx.Watermark.CutoffAt.IsZero() {
		return nil, ErrInvalid
	}
	out := make([]memory.LearningCandidate, 0, len(result.Candidates))
	for _, draft := range result.Candidates {
		var value struct{ Text string }
		if json.Unmarshal(draft.Value, &value) != nil {
			return nil, ErrInvalid
		}
		groups := append(append([]string{}, draft.SupportingEvidence...), draft.CounterEvidence...)
		selected := map[string]bool{}
		for _, id := range groups {
			selected[id] = true
		}
		var until *time.Time
		for _, g := range ctx.PublicEvidenceGroups {
			if selected[g.GroupID] && g.ValidPeriod.EndsAt != nil && (until == nil || g.ValidPeriod.EndsAt.Before(*until)) {
				v := *g.ValidPeriod.EndsAt
				until = &v
			}
		}
		ids := make([]string, 0, len(draft.SourceManifest.Sources))
		for _, ref := range draft.SourceManifest.Sources {
			ids = append(ids, ref.SourceID)
		}
		from := ctx.Watermark.CutoffAt
		out = append(out, memory.LearningCandidate{CandidateID: memory.LearningCandidateID(record.SourceID, record.ObserverID, "0"), ObserverID: record.ObserverID, Layer: "L4", ViewKind: "STORY_PERSONA", Facet: "current_goal", Purpose: "character_response", Value: append(json.RawMessage(nil), draft.Value...), Summary: value.Text, EvidenceGroupIDs: groups, CounterEvidenceGroupIDs: append([]string{}, draft.CounterEvidence...), SourceIDs: ids, ValidFrom: &from, ValidUntil: until})
	}
	return out, nil
}
