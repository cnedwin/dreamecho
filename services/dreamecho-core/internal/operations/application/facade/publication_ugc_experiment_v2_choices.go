package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

func (s *Service) readApprovedExperimentChoicesV2(ctx context.Context, scope Scope, entry EntryAdmission, state world.WorldState, manifest *memory.SourceManifest) ([]ApprovedPublicChoice, error) {
	proof := entry.proof
	if proof == nil || proof.gate != s.config.EntryGate || proof.scope != scope || proof.approved == nil || proof.approved.Grant.CompilerPolicy != content.ApprovedExperimentPolicyV2 {
		return nil, ErrAuthority
	}
	ingress, e := s.config.Memory.ReadApprovedExperimentIngress(ctx, memoryScope(scope))
	if e != nil {
		return nil, e
	}
	if ingress.Source.SourceID != proof.binding.IngressSourceID || ingress.Source.ContentHash != proof.binding.IngressContentHash {
		return nil, ErrInconsistent
	}
	p, e := content.DecodeApprovedExperimentProjectionV2(ingress.ProjectionJSON)
	if e != nil {
		return nil, e
	}
	if _, e = content.CurrentApprovedExperimentViewV2(p, state.SceneID, state.PresentCharacterIDs); e != nil {
		return nil, ErrInconsistent
	}
	if len(state.SceneCatalog) != len(p.Scenes) {
		return nil, ErrInconsistent
	}
	for i, scene := range p.Scenes {
		if scene.SceneID != state.SceneCatalog[i].SceneID || !sameStoryRosterV5(scene.CharacterIDs, state.SceneCatalog[i].CharacterIDs) {
			return nil, ErrInconsistent
		}
	}
	bindings, e := s.config.World.ReadPrivatePlaytestChoiceBindings(ctx, worldScope(scope))
	if e != nil {
		return nil, e
	}
	templates := map[string]content.AuthoredChoiceTemplate{}
	sceneFor := map[string]string{}
	for _, scene := range p.Scenes {
		for _, c := range scene.AuthoredChoices {
			if c.Validate() != nil || sceneFor[c.DecisionPointID] != "" {
				return nil, ErrInconsistent
			}
			templates[c.DecisionPointID] = c
			sceneFor[c.DecisionPointID] = scene.SceneID
		}
	}
	if len(bindings) != len(templates) || len(state.Decisions) != len(templates) || len(state.DecisionScenes) != len(templates) {
		return nil, ErrInconsistent
	}
	seen := map[string]bool{}
	for _, b := range bindings {
		if seen[b.DecisionPointID] || sceneFor[b.DecisionPointID] != b.SceneID {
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
		c, ok := templates[d.ID]
		if !ok || len(d.Options) != len(c.Options) {
			return nil, ErrInconsistent
		}
		options := map[string]bool{}
		for _, o := range d.Options {
			if options[o.ID] || !o.Available || o.RequiredItemID != "" {
				return nil, ErrInconsistent
			}
			options[o.ID] = true
		}
		for _, o := range c.Options {
			if !options[o.OptionID] {
				return nil, ErrInconsistent
			}
		}
		if d.Resolved || sceneFor[d.ID] != PresentationSceneID(state) {
			continue
		}
		point := ApprovedPublicChoice{DecisionPointID: d.ID, SceneID: PresentationSceneID(state), ValidUntil: proof.approved.Grant.ExpiresAt, Source: ingress.Source, Options: []ApprovedPublicChoiceOption{}}
		for _, o := range c.Options {
			point.Options = append(point.Options, ApprovedPublicChoiceOption{OptionID: o.OptionID, Label: o.Label})
		}
		result = append(result, point)
	}
	if len(result) > 1 {
		return nil, ErrInconsistent
	}
	if manifest != nil {
		matches := 0
		for _, ref := range manifest.Sources {
			if ref.SourceID == ingress.Source.SourceID {
				if ref != ingress.Source {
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
