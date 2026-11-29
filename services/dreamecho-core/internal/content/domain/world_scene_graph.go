package domain

// V5 authoring preserves the full saved cast/catalog. This is source validation,
// not proof that a player is present, can choose, or may enter a target scene.
func ValidateWorldAuthoringSceneGraph(entry string, scenes []AuthoredPublicScene, actors []string) error {
	if len(scenes) < 1 || len(scenes) > 128 || len(actors) > 64 {
		return ErrInvalid
	}
	cast := map[string]bool{}
	ids := map[string]bool{}
	for _, a := range actors {
		if !TypedID(a, "character") || cast[a] {
			return ErrInvalid
		}
		cast[a] = true
	}
	for _, s := range scenes {
		if !TypedID(s.SceneID, "scene") || ids[s.SceneID] || len(s.CharacterIDs) > 32 {
			return ErrInvalid
		}
		ids[s.SceneID] = true
		seen := map[string]bool{}
		for _, a := range s.CharacterIDs {
			if !cast[a] || seen[a] {
				return ErrInvalid
			}
			seen[a] = true
		}
	}
	if entry != "" && !ids[entry] {
		return ErrInvalid
	}
	var all []AuthoredChoiceTemplate
	for _, s := range scenes {
		if len(s.Choices) > 1 || len(s.Transitions) > 1 || ValidateAuthoredChoiceConsequences(s.Choices, s.Consequences, s.CharacterIDs) != nil {
			return ErrInvalid
		}
		all = append(all, s.Choices...)
		if len(s.Transitions) == 0 {
			continue
		}
		if len(s.Choices) != 1 {
			return ErrInvalid
		}
		t, c := s.Transitions[0], s.Choices[0]
		if t.SchemaVersion != "1" || t.DecisionPointID != c.DecisionPointID || len(t.OptionTargets) != len(c.Options) {
			return ErrInvalid
		}
		for n, o := range t.OptionTargets {
			if o.OptionID != c.Options[n].OptionID || !ids[o.TargetSceneID] {
				return ErrInvalid
			}
		}
	}
	return ValidateAuthoredChoiceTemplates(all)
}
