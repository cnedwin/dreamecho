package domain

type PublicSceneOptionTarget struct{ OptionID, TargetSceneID string }
type PublicSceneTransitions struct {
	DecisionPointID, EntrySceneID, NextSceneID string
	Options                                    []PublicSceneOptionTarget
}
type SceneTransitionRule struct{ DecisionPointID, OptionID, FromSceneID, ToSceneID string }
type SceneTransition struct{ DecisionPointID, OptionID, FromSceneID, ToSceneID string }

// PreparePublicSceneTransitions creates a pure source-mapped initial candidate.
// Actual source, complete roster, scope, current branch and IDs remain adapter
// responsibilities; this return is never a database or dispatch capability.
func PreparePublicSceneTransitions(before WorldState, c PublicSceneTransitions) (WorldState, error) {
	if before.validate() != nil || before.Revision != 0 || len(before.SceneTransitions) != 0 || before.PresentationSceneID != "" || len(before.PresentCharacterIDs) != 2 || len(before.Decisions) != 1 || len(before.Inventory) != 0 || len(before.Hotspots) != 0 || before.SceneID != c.EntrySceneID || !validID(c.NextSceneID, "scene") || c.NextSceneID == c.EntrySceneID {
		return WorldState{}, ErrInvalid
	}
	choice := before.Decisions[0]
	if choice.ID != c.DecisionPointID || choice.Resolved || len(choice.Options) < 2 || len(choice.Options) > 4 || len(c.Options) != len(choice.Options) {
		return WorldState{}, ErrInvalid
	}
	next := before.clone()
	next.SceneTransitions = make([]SceneTransitionRule, len(c.Options))
	next.PresentationSceneID = before.SceneID
	for n, o := range c.Options {
		if o.OptionID != choice.Options[n].ID || o.TargetSceneID != c.NextSceneID || !choice.Options[n].Available || choice.Options[n].RequiredItemID != "" {
			return WorldState{}, ErrInvalid
		}
		next.SceneTransitions[n] = SceneTransitionRule{choice.ID, o.OptionID, c.EntrySceneID, c.NextSceneID}
	}
	if validateSceneState(next) != nil {
		return WorldState{}, ErrInvalid
	}
	return next, nil
}

func validateSceneState(w WorldState) error {
	if len(w.SceneCatalog) > 0 {
		return validateStorySceneState(w)
	}
	if len(w.SceneTransitions) == 0 {
		if w.PresentationSceneID != "" {
			return ErrInvalid
		}
		return nil
	}
	if len(w.SceneTransitions) < 2 || len(w.SceneTransitions) > 4 || len(w.Decisions) != 1 || len(w.PresentCharacterIDs) != 2 || len(w.Inventory) != 0 || len(w.Hotspots) != 0 {
		return ErrInvalid
	}
	first := w.SceneTransitions[0]
	choice := w.Decisions[0]
	if !validID(first.FromSceneID, "scene") || !validID(first.ToSceneID, "scene") || first.FromSceneID == first.ToSceneID || first.DecisionPointID != choice.ID || len(choice.Options) != len(w.SceneTransitions) || w.SceneID != first.FromSceneID && w.SceneID != first.ToSceneID || w.PresentationSceneID != first.FromSceneID && w.PresentationSceneID != first.ToSceneID || choice.Resolved != (w.SceneID == first.ToSceneID) {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, r := range w.SceneTransitions {
		if r.DecisionPointID != first.DecisionPointID || r.FromSceneID != first.FromSceneID || r.ToSceneID != first.ToSceneID || !validID(r.OptionID, "option") || seen[r.OptionID] {
			return ErrInvalid
		}
		seen[r.OptionID] = true
	}
	for _, o := range choice.Options {
		if !seen[o.ID] || !o.Available || o.RequiredItemID != "" {
			return ErrInvalid
		}
	}
	return nil
}

func applySceneAction(before WorldState, next *WorldState, a Action) (*SceneTransition, error) {
	if len(before.SceneCatalog) > 0 {
		return applyStorySceneAction(before, next, a)
	}
	if len(before.SceneTransitions) == 0 {
		return nil, nil
	}
	next.PresentationSceneID = before.SceneID
	if a.Kind != ActionChose {
		return nil, nil
	}
	for _, r := range before.SceneTransitions {
		if r.OptionID == a.ObjectID {
			if before.SceneID != r.FromSceneID {
				return nil, ErrUnavailable
			}
			next.SceneID = r.ToSceneID
			return &SceneTransition{r.DecisionPointID, r.OptionID, r.FromSceneID, r.ToSceneID}, nil
		}
	}
	return nil, ErrUnavailable
}
