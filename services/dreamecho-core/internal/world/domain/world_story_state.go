package domain

// Immutable metadata is materialized once from the admitted public story.
// Runtime decisions retain their own resolved fact; reads never recreate them.
type StoryScene struct {
	SceneID      string
	CharacterIDs []string
}
type StoryDecisionScene struct{ DecisionPointID, SceneID string }

func validateStorySceneState(w WorldState) error {
	if len(w.SceneCatalog) < 1 || len(w.SceneCatalog) > 50 || len(w.DecisionScenes) != len(w.Decisions) || len(w.SceneTransitions) > 200 {
		return ErrInvalid
	}
	catalog := map[string][]string{}
	for _, s := range w.SceneCatalog {
		if !validID(s.SceneID, "scene") || catalog[s.SceneID] != nil || len(s.CharacterIDs) < 1 || len(s.CharacterIDs) > 32 {
			return ErrInvalid
		}
		seen := map[string]bool{}
		for _, id := range s.CharacterIDs {
			if !validID(id, "character") || seen[id] {
				return ErrInvalid
			}
			seen[id] = true
		}
		catalog[s.SceneID] = s.CharacterIDs
	}
	current, ok := catalog[w.SceneID]
	if !ok || catalog[w.PresentationSceneID] == nil || len(current) != len(w.PresentCharacterIDs) {
		return ErrInvalid
	}
	present := map[string]bool{}
	for _, id := range current {
		present[id] = true
	}
	for _, id := range w.PresentCharacterIDs {
		if !present[id] {
			return ErrInvalid
		}
	}
	bindings := map[string]string{}
	decisions := map[string]DecisionPoint{}
	for _, d := range w.Decisions {
		decisions[d.ID] = d
	}
	for _, b := range w.DecisionScenes {
		if !validID(b.DecisionPointID, "decisionpoint") || catalog[b.SceneID] == nil || bindings[b.DecisionPointID] != "" || decisions[b.DecisionPointID].ID == "" {
			return ErrInvalid
		}
		bindings[b.DecisionPointID] = b.SceneID
	}
	seen := map[string]bool{}
	for _, t := range w.SceneTransitions {
		d := decisions[t.DecisionPointID]
		if d.ID == "" || bindings[d.ID] != t.FromSceneID || catalog[t.ToSceneID] == nil || seen[t.OptionID] {
			return ErrInvalid
		}
		found := false
		for _, o := range d.Options {
			found = found || o.ID == t.OptionID
		}
		if !found {
			return ErrInvalid
		}
		seen[t.OptionID] = true
	}
	return nil
}
func storyDecisionCurrent(w WorldState, id string) bool {
	if len(w.SceneCatalog) == 0 {
		return true
	}
	for _, b := range w.DecisionScenes {
		if b.DecisionPointID == id {
			return b.SceneID == w.SceneID
		}
	}
	return false
}
func applyStorySceneAction(before WorldState, next *WorldState, a Action) (*SceneTransition, error) {
	next.PresentationSceneID = before.SceneID
	if a.Kind != ActionChose {
		return nil, nil
	}
	for _, t := range before.SceneTransitions {
		if t.OptionID != a.ObjectID {
			continue
		}
		if t.FromSceneID != before.SceneID {
			return nil, ErrUnavailable
		}
		next.SceneID = t.ToSceneID
		for _, s := range before.SceneCatalog {
			if s.SceneID == t.ToSceneID {
				next.PresentCharacterIDs = append([]string{}, s.CharacterIDs...)
				return &SceneTransition{t.DecisionPointID, t.OptionID, t.FromSceneID, t.ToSceneID}, nil
			}
		}
		return nil, ErrInvalid
	}
	return nil, nil
}
