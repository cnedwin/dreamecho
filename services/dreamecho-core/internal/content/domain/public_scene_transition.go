package domain

type AuthoredSceneOptionTarget struct {
	OptionID      string `json:"optionId"`
	TargetSceneID string `json:"targetSceneId"`
}
type AuthoredSceneTransitions struct {
	SchemaVersion   string                      `json:"schemaVersion"`
	DecisionPointID string                      `json:"decisionPointId"`
	OptionTargets   []AuthoredSceneOptionTarget `json:"optionTargets"`
}
type AuthoredPublicScene struct {
	SceneID      string
	CharacterIDs []string
	Choices      []AuthoredChoiceTemplate
	Consequences []AuthoredChoiceConsequences
	Transitions  []AuthoredSceneTransitions
}

// ValidateAuthoredSceneGraph validates only detached source semantics. It does
// not authorize a saved revision, source read, World mutation or transition.
func ValidateAuthoredSceneGraph(entryID string, scenes []AuthoredPublicScene, actors []string) error {
	has := false
	for _, s := range scenes {
		has = has || len(s.Transitions) > 0
	}
	if entryID == "" && !has {
		return nil
	}
	if !TypedID(entryID, "scene") || len(scenes) != 2 || len(actors) != 2 || actors[0] == actors[1] {
		return ErrInvalid
	}
	entry, next := -1, -1
	for i, s := range scenes {
		if !TypedID(s.SceneID, "scene") || len(s.CharacterIDs) != 2 || s.CharacterIDs[0] == s.CharacterIDs[1] {
			return ErrInvalid
		}
		seen := map[string]bool{}
		for _, a := range s.CharacterIDs {
			if a != actors[0] && a != actors[1] || seen[a] {
				return ErrInvalid
			}
			seen[a] = true
		}
		if s.SceneID == entryID {
			if entry != -1 {
				return ErrInvalid
			}
			entry = i
		} else {
			if next != -1 {
				return ErrInvalid
			}
			next = i
		}
	}
	if entry < 0 || next < 0 {
		return ErrInvalid
	}
	first, last := scenes[entry], scenes[next]
	if len(first.Choices) != 1 || first.Choices[0].Validate() != nil || len(first.Consequences) != 1 || ValidateAuthoredChoiceConsequences(first.Choices, first.Consequences, actors) != nil || len(first.Transitions) != 1 || len(last.Choices) != 0 || len(last.Consequences) != 0 || len(last.Transitions) != 0 {
		return ErrInvalid
	}
	t := first.Transitions[0]
	choice := first.Choices[0]
	if t.SchemaVersion != "1" || t.DecisionPointID != choice.DecisionPointID || len(t.OptionTargets) != len(choice.Options) {
		return ErrInvalid
	}
	for n, target := range t.OptionTargets {
		if target.OptionID != choice.Options[n].OptionID || target.TargetSceneID != last.SceneID {
			return ErrInvalid
		}
	}
	return nil
}
