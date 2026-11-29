package facade

import (
	content "dreamecho.local/core/internal/content/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
)

func validatedPublicChoiceState(raw []byte, state world.WorldState) (map[string]any, error) {
	var p struct {
		SchemaVersion, CompilerPolicy string
		Scene                         struct {
			SceneID                    string
			AuthoredChoices            []content.AuthoredChoiceTemplate
			AuthoredChoiceConsequences []content.AuthoredChoiceConsequences
		}
	}
	if json.Unmarshal(raw, &p) != nil || (p.SchemaVersion != "3" || p.CompilerPolicy != content.PlaytestProjectionPolicyV3 || p.Scene.SceneID != state.SceneID) && (p.SchemaVersion != "4" || p.CompilerPolicy != content.PlaytestProjectionPolicyV4 || !privateWorldSceneMatches(raw, state, p.Scene.SceneID)) || len(p.Scene.AuthoredChoiceConsequences) != 1 || content.ValidateAuthoredChoiceConsequences(p.Scene.AuthoredChoices, p.Scene.AuthoredChoiceConsequences, state.PresentCharacterIDs) != nil || len(state.Relationships) != 1 || len(state.Decisions) != 1 {
		return nil, ErrInconsistent
	}
	c := p.Scene.AuthoredChoiceConsequences[0]
	metric := state.Relationships[0]
	decision := state.Decisions[0]
	if metric.CharacterID != c.CharacterID || string(metric.Metric) != "trust" || metric.Value < 0 || metric.Value > 100 || metric.Revision > 1 || decision.ID != c.DecisionPointID || !decision.Resolved && (metric.Value != 50 || metric.Revision != 0) || decision.Resolved && ((metric.Value == 50 && metric.Revision != 0) || (metric.Value != 50 && metric.Revision != 1)) {
		return nil, ErrInconsistent
	}
	return map[string]any{"decisionPointId": c.DecisionPointID, "characterId": c.CharacterID, "metric": "trust", "value": metric.Value, "metricRevision": metric.Revision, "resolved": decision.Resolved}, nil
}
