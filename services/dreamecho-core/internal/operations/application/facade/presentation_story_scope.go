package facade

import world "dreamecho.local/core/internal/world/application/facade"

// A committed turn presents its actual pre-action audience. The current scene
// after a transition can have a different complete roster and is not substituted.
func PresentationCharacterIDs(w world.WorldState) []string {
	if len(w.SceneCatalog) > 0 {
		for _, s := range w.SceneCatalog {
			if s.SceneID == PresentationSceneID(w) {
				return append([]string{}, s.CharacterIDs...)
			}
		}
		return nil
	}
	return append([]string{}, w.PresentCharacterIDs...)
}
func PresentationChoiceState(w world.WorldState, id string) (world.DecisionPoint, bool) {
	if len(w.SceneCatalog) == 0 {
		if len(w.Decisions) == 1 && w.Decisions[0].ID == id {
			return w.Decisions[0], true
		}
		return world.DecisionPoint{}, false
	}
	scene := ""
	for _, b := range w.DecisionScenes {
		if b.DecisionPointID == id {
			scene = b.SceneID
			break
		}
	}
	if scene != PresentationSceneID(w) {
		return world.DecisionPoint{}, false
	}
	for _, d := range w.Decisions {
		if d.ID == id {
			return d, true
		}
	}
	return world.DecisionPoint{}, false
}
func HasAvailablePresentationChoice(w world.WorldState) bool {
	for _, d := range w.Decisions {
		state, ok := PresentationChoiceState(w, d.ID)
		if ok && !state.Resolved {
			return true
		}
	}
	return false
}
