package facade

import (
	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
)

func storySceneRosterV5(raw []byte, id string) ([]string, error) {
	var p content.PublicWorldProjectionV5
	if json.Unmarshal(raw, &p) != nil || p.CompilerPolicy != content.PlaytestProjectionPolicyV5 || p.SchemaVersion != "5" {
		return nil, ErrInconsistent
	}
	for _, s := range p.Scenes {
		if s.SceneID == id {
			return append([]string{}, s.CharacterIDs...), nil
		}
	}
	return nil, ErrInconsistent
}
func validateStoryStateV5(raw []byte, w world.WorldState) (content.PublicWorldProjectionV5, error) {
	var p content.PublicWorldProjectionV5
	if json.Unmarshal(raw, &p) != nil || p.CompilerPolicy != content.PlaytestProjectionPolicyV5 || p.SchemaVersion != "5" || len(p.Scenes) != len(w.SceneCatalog) || len(p.Characters) < 2 || len(p.Characters) > 10 {
		return p, ErrInconsistent
	}
	found := false
	history := false
	for n, s := range p.Scenes {
		actual := w.SceneCatalog[n]
		if s.SceneID != actual.SceneID || !sameStoryRosterV5(s.CharacterIDs, actual.CharacterIDs) {
			return p, ErrInconsistent
		}
		if s.SceneID == w.SceneID {
			found = sameStoryRosterV5(s.CharacterIDs, w.PresentCharacterIDs)
		}
		history = history || s.SceneID == w.PresentationSceneID
	}
	if !found || !history {
		return p, ErrInconsistent
	}
	return p, nil
}
func validatedStorySceneStateV5(raw []byte, w world.WorldState) (map[string]any, error) {
	p, e := validateStoryStateV5(raw, w)
	if e != nil {
		return nil, e
	}
	for _, s := range p.Scenes {
		if s.SceneID == w.SceneID {
			return map[string]any{"sceneId": w.SceneID, "title": s.Title, "presentationSceneId": w.PresentationSceneID, "worldRevision": w.Revision}, nil
		}
	}
	return nil, ErrInconsistent
}
func validateApprovedStoryChoicesV5(entry EntryAdmission, ingress memory.PlaytestIngress, state world.WorldState, bindings []world.PrivatePlaytestChoiceBinding, manifest *memory.SourceManifest) ([]ApprovedPublicChoice, error) {
	p, e := validateStoryStateV5(ingress.ProjectionJSON, state)
	if e != nil {
		return nil, e
	}
	v := entry.proof.grant.Metadata.Version
	ids := []string{}
	for _, c := range p.Characters {
		ids = append(ids, c.CharacterID)
	}
	if !sameStoryRosterV5(ids, ingress.CharacterIDs) {
		return nil, ErrInconsistent
	}
	cast, _ := json.Marshal(p.Characters)
	capabilities, _ := json.Marshal(p.CompatibilityRequirements)
	castHash, e := canonicalHash(cast)
	if e != nil || castHash != v.CastHash {
		return nil, ErrInconsistent
	}
	capHash, e := canonicalHash(capabilities)
	if e != nil || capHash != v.CapabilityHash {
		return nil, ErrInconsistent
	}
	all := map[string]content.AuthoredChoiceTemplate{}
	sceneFor := map[string]string{}
	for _, s := range p.Scenes {
		for _, c := range s.AuthoredChoices {
			if c.Validate() != nil || sceneFor[c.DecisionPointID] != "" {
				return nil, ErrInconsistent
			}
			all[c.DecisionPointID] = c
			sceneFor[c.DecisionPointID] = s.SceneID
		}
	}
	if len(all) != len(bindings) || len(all) != len(state.Decisions) || len(all) != len(state.DecisionScenes) {
		return nil, ErrInconsistent
	}
	seen := map[string]bool{}
	for _, b := range bindings {
		if sceneFor[b.DecisionPointID] != b.SceneID || seen[b.DecisionPointID] {
			return nil, ErrInconsistent
		}
		seen[b.DecisionPointID] = true
	}
	for _, b := range state.DecisionScenes {
		if sceneFor[b.DecisionPointID] != b.SceneID {
			return nil, ErrInconsistent
		}
	}
	result := []ApprovedPublicChoice{}
	for _, d := range state.Decisions {
		template, ok := all[d.ID]
		if !ok || len(template.Options) != len(d.Options) {
			return nil, ErrInconsistent
		}
		options := map[string]bool{}
		for _, o := range d.Options {
			if options[o.ID] || !o.Available || o.RequiredItemID != "" {
				return nil, ErrInconsistent
			}
			options[o.ID] = true
		}
		for _, o := range template.Options {
			if !options[o.OptionID] {
				return nil, ErrInconsistent
			}
		}
		if d.Resolved || sceneFor[d.ID] != PresentationSceneID(state) {
			continue
		}
		point := ApprovedPublicChoice{DecisionPointID: d.ID, SceneID: PresentationSceneID(state), ValidUntil: entry.proof.grant.Metadata.ExpiresAt, Source: ingress.Source, Options: []ApprovedPublicChoiceOption{}}
		for _, o := range template.Options {
			point.Options = append(point.Options, ApprovedPublicChoiceOption{OptionID: o.OptionID, Label: o.Label})
		}
		result = append(result, point)
	}
	if len(result) > 1 {
		return nil, ErrInconsistent
	}
	if manifest != nil {
		matches := 0
		for _, s := range manifest.Sources {
			if s.SourceID == ingress.Source.SourceID {
				if s != ingress.Source {
					return nil, ErrInconsistent
				}
				matches++
			}
		}
		if matches != 1 {
			return nil, ErrInconsistent
		}
	}
	return result, nil
}

// V5 has a complete cast and a separate source-bound scene roster. Neither is
// the legacy two-character cast, nor the smaller per-turn speaker selection.
func sameStoryRosterV5(first, second []string) bool {
	if len(first) < 1 || len(first) > 32 || len(first) != len(second) {
		return false
	}
	seen := make(map[string]bool, len(first))
	for _, id := range first {
		if id == "" || seen[id] {
			return false
		}
		seen[id] = true
	}
	for _, id := range second {
		if !seen[id] {
			return false
		}
		delete(seen, id)
	}
	return len(seen) == 0
}
