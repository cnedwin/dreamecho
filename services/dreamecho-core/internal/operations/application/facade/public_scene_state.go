package facade

import (
	content "dreamecho.local/core/internal/content/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
)

type publicSceneProjection struct {
	SchemaVersion, CompilerPolicy string
	Scene                         struct {
		SceneID, Title             string
		AuthoredChoices            []content.AuthoredChoiceTemplate
		AuthoredChoiceConsequences []content.AuthoredChoiceConsequences
		AuthoredSceneTransitions   []content.AuthoredSceneTransitions
	}
	NextScene struct{ SceneID, Title string }
}

// PresentationSceneID is a Core-owned historical display fact. The V4 current
// scene stays in WorldState.SceneID and is never rewritten to match playback.
func PresentationSceneID(w world.WorldState) string {
	if len(w.SceneCatalog) > 0 || len(w.SceneTransitions) > 0 {
		return w.PresentationSceneID
	}
	return w.SceneID
}
func validatedPublicSceneState(raw []byte, w world.WorldState) (map[string]any, error) {
	var p publicSceneProjection
	if json.Unmarshal(raw, &p) == nil && p.CompilerPolicy == content.PlaytestProjectionPolicyV5 {
		return validatedStorySceneStateV5(raw, w)
	}
	if json.Unmarshal(raw, &p) != nil || p.SchemaVersion != "4" || p.CompilerPolicy != content.PlaytestProjectionPolicyV4 || p.Scene.SceneID == p.NextScene.SceneID || len(w.SceneTransitions) < 2 || len(w.SceneTransitions) > 4 || len(w.Decisions) != 1 || len(p.Scene.AuthoredChoices) != 1 || len(p.Scene.AuthoredSceneTransitions) != 1 {
		return nil, ErrInconsistent
	}
	ids := w.PresentCharacterIDs
	graph := []content.AuthoredPublicScene{{SceneID: p.Scene.SceneID, CharacterIDs: ids, Choices: p.Scene.AuthoredChoices, Consequences: p.Scene.AuthoredChoiceConsequences, Transitions: p.Scene.AuthoredSceneTransitions}, {SceneID: p.NextScene.SceneID, CharacterIDs: ids}}
	if content.ValidateAuthoredSceneGraph(p.Scene.SceneID, graph, ids) != nil {
		return nil, ErrInconsistent
	}
	t := p.Scene.AuthoredSceneTransitions[0]
	choice := w.Decisions[0]
	if choice.ID != t.DecisionPointID || len(w.SceneTransitions) != len(t.OptionTargets) || choice.Resolved != (w.SceneID == p.NextScene.SceneID) || w.SceneID != p.Scene.SceneID && w.SceneID != p.NextScene.SceneID || w.PresentationSceneID != p.Scene.SceneID && w.PresentationSceneID != p.NextScene.SceneID {
		return nil, ErrInconsistent
	}
	for n, r := range w.SceneTransitions {
		if r.DecisionPointID != t.DecisionPointID || r.OptionID != t.OptionTargets[n].OptionID || r.FromSceneID != p.Scene.SceneID || r.ToSceneID != p.NextScene.SceneID {
			return nil, ErrInconsistent
		}
	}
	title := p.Scene.Title
	if w.SceneID == p.NextScene.SceneID {
		title = p.NextScene.Title
	}
	return map[string]any{"sceneId": w.SceneID, "title": title, "presentationSceneId": w.PresentationSceneID, "worldRevision": w.Revision}, nil
}
func privateWorldSceneMatches(raw []byte, w world.WorldState, entryScene string) bool {
	var p publicSceneProjection
	if json.Unmarshal(raw, &p) != nil {
		return false
	}
	if p.CompilerPolicy == content.PlaytestProjectionPolicyV5 {
		_, e := validateStoryStateV5(raw, w)
		return e == nil && entryScene == p.Scene.SceneID
	}
	if p.CompilerPolicy != content.PlaytestProjectionPolicyV4 {
		return w.SceneID == entryScene
	}
	_, e := validatedPublicSceneState(raw, w)
	return e == nil && entryScene == p.Scene.SceneID
}
