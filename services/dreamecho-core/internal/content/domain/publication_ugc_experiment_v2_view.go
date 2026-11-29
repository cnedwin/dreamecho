package domain

import (
	"encoding/json"
	"sort"
)

// CurrentApprovedExperimentViewV2 derives current authored configuration only.
// Neither authored opening/history nor the scene catalog is model evidence.
func CurrentApprovedExperimentViewV2(p ApprovedExperimentProjectionV2, sceneID string, visible []string) (map[string]any, error) {
	if p.SchemaVersion != "2" || p.CompilerPolicy != ApprovedExperimentPolicyV2 || len(visible) < 1 || len(visible) > 32 {
		return nil, ErrInvalid
	}
	cast := map[string]PublicWorldCharacterV5{}
	for _, a := range p.Characters {
		if _, ok := cast[a.CharacterID]; ok {
			return nil, ErrInvalid
		}
		cast[a.CharacterID] = a
	}
	var current *PublicWorldSceneV5
	seen := map[string]bool{}
	for i, s := range p.Scenes {
		if seen[s.SceneID] {
			return nil, ErrInvalid
		}
		seen[s.SceneID] = true
		if s.SceneID == sceneID {
			current = &p.Scenes[i]
		}
	}
	if current == nil || len(current.CharacterIDs) != len(visible) {
		return nil, ErrInvalid
	}
	wanted := append([]string{}, current.CharacterIDs...)
	actual := append([]string{}, visible...)
	sort.Strings(wanted)
	sort.Strings(actual)
	actors := make([]PublicWorldCharacterV5, 0, len(wanted))
	for i, id := range wanted {
		a, ok := cast[id]
		if !ok || actual[i] != id || i > 0 && wanted[i-1] == id {
			return nil, ErrInvalid
		}
		actors = append(actors, a)
	}
	scene := *current
	scene.CharacterIDs = wanted
	return map[string]any{"schemaVersion": "2", "compilerPolicy": ApprovedExperimentPolicyV2, "title": p.Title, "synopsis": p.Synopsis, "scene": scene, "characters": actors, "worldStory": map[string]any{"background": p.WorldStory.Background, "playerIdentity": p.WorldStory.PlayerIdentity, "rules": p.WorldStory.Rules, "statusDefinitions": p.WorldStory.StatusDefinitions}, "compatibilityRequirements": p.CompatibilityRequirements}, nil
}

// DecodeApprovedExperimentProjectionV2 performs typed shape extraction after
// the caller's closed-schema/source hash check. It carries no Content rights.
func DecodeApprovedExperimentProjectionV2(raw []byte) (ApprovedExperimentProjectionV2, error) {
	var p ApprovedExperimentProjectionV2
	if json.Unmarshal(raw, &p) != nil || p.SchemaVersion != "2" || p.CompilerPolicy != ApprovedExperimentPolicyV2 {
		return p, ErrInvalid
	}
	return p, nil
}
