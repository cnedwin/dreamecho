package definition

import (
	"bytes"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/platform/wire"
	"dreamecho.local/core/platform/wire/generated"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"sort"
)

// The public projection is an explicit whitelist, independent of raw source,
// author casting, role private profiles, media URLs, or knowledge declarations.
func (d *Decoder) compilePrivatePlaytestV5(raw []byte, admitted draftDefinition) (domain.PlaytestProjection, error) {
	if len(admitted.Characters) < 2 || len(admitted.Characters) > 10 {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "actor_count"}
	}
	if len(admitted.Scenes) < 1 || len(admitted.Scenes) > 50 {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "scene_count"}
	}
	var source struct {
		Title, Synopsis string
		Characters      []domain.PublicWorldCharacterV5
		Scenes          []struct{ SceneID, Title string }
	}
	if json.Unmarshal(raw, &source) != nil || admitted.WorldAuthoring == nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	sort.Slice(source.Characters, func(i, j int) bool { return source.Characters[i].CharacterID < source.Characters[j].CharacterID })
	ids := make([]string, len(source.Characters))
	for i, c := range source.Characters {
		ids[i] = c.CharacterID
	}
	a := admitted.WorldAuthoring
	public := domain.PublicWorldProjectionV5{SchemaVersion: "5", CompilerPolicy: domain.PlaytestProjectionPolicyV5, Title: source.Title, Synopsis: source.Synopsis, Characters: source.Characters, Scenes: []domain.PublicWorldSceneV5{}, WorldStory: domain.PublicWorldStoryV5{Background: a.Background, PlayerIdentity: a.PlayerIdentity, Rules: a.Rules, StatusDefinitions: append([]domain.WorldStatusDefinition{}, a.StatusItems...), Opening: domain.PublicWorldOpeningV5{Narration: a.Opening.Narration, Suggestions: append([]string{}, a.Opening.Suggestions...), Lines: []domain.PublicWorldOpeningLineV5{}}}}
	public.WorldStory.Gameplay = a.Gameplay
	public.WorldStory.DirectorConfiguration = admitted.DirectorConfiguration
	for _, l := range a.Opening.Lines {
		public.WorldStory.Opening.Lines = append(public.WorldStory.Opening.Lines, domain.PublicWorldOpeningLineV5{CharacterID: l.CharacterID, Action: l.Action, Dialogue: l.Dialogue})
	}
	entry := admitted.EntrySceneID
	if entry == "" {
		entry = admitted.Scenes[0].SceneID
	}
	withChoice := false
	for i, s := range admitted.Scenes {
		if len(s.CharacterIDs) < 1 {
			return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "actor_count"}
		}
		description := ""
		for _, l := range a.LocationDetails {
			if l.SceneID == s.SceneID {
				description = l.Description
				break
			}
		}
		scene := domain.PublicWorldSceneV5{SceneID: s.SceneID, Title: source.Scenes[i].Title, Description: description, CharacterIDs: append([]string{}, s.CharacterIDs...), AuthoredChoices: append([]domain.AuthoredChoiceTemplate{}, s.AuthoredChoices...), AuthoredChoiceConsequences: append([]domain.AuthoredChoiceConsequences{}, s.AuthoredChoiceConsequences...), AuthoredSceneTransitions: append([]domain.AuthoredSceneTransitions{}, s.AuthoredSceneTransitions...)}
		sort.Strings(scene.CharacterIDs)
		public.Scenes = append(public.Scenes, scene)
		if scene.SceneID == entry {
			public.Scene = scene
		}
		withChoice = withChoice || len(s.AuthoredChoices) > 0
	}
	required := map[string]bool{}
	for _, kind := range admitted.CompatibilityRequirements.RequiredCueKinds {
		switch kind {
		case "scene", "dialogue", "expression", "gesture":
			required[kind] = true
		case "interaction":
			if !withChoice {
				return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "fallback"}
			}
			required[kind] = true
		default:
			return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "media"}
		}
	}
	if !required["scene"] || !required["dialogue"] || (withChoice && !required["interaction"]) || admitted.CompatibilityRequirements.ApprovedFallbackSemanticIdentity != generated.Static2DSemanticIdentity {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "fallback"}
	}
	kinds := []string{"scene", "dialogue", "expression", "gesture"}
	if withChoice {
		kinds = append(kinds, "interaction")
	}
	public.CompatibilityRequirements = domain.PublicWorldCompatibilityV5{MinReaderProtocol: "1", PresentationSchemaVersion: "1", RequiredCueKinds: kinds, DecisionSemantics: "core_validated_idempotent_v1", ApprovedFallbackSemanticIdentity: generated.Static2DSemanticIdentity}
	encoded, e := json.Marshal(public)
	if e != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	encoded, e = jsoncanonicalizer.Transform(encoded)
	if e != nil || len(encoded) > 262144 || d.validator.Validate("#/$defs/PublicPlaytestProjectionV5", encoded) != nil {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "projection_size"}
	}
	h, e := wire.CanonicalHash(encoded)
	if e != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	requirements, _ := json.Marshal(public.CompatibilityRequirements)
	requirements, e = jsoncanonicalizer.Transform(requirements)
	if e != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	return domain.PlaytestProjection{JSON: encoded, ProjectionHash: h, SceneID: entry, CharacterIDs: ids, CompatibilityJSON: requirements}, nil
}

func validatePublicV5Projection(raw []byte, ids []string, entry string) error {
	var p domain.PublicWorldProjectionV5
	if json.Unmarshal(raw, &p) != nil || p.SchemaVersion != "5" || p.CompilerPolicy != domain.PlaytestProjectionPolicyV5 || p.Scene.SceneID != entry || len(p.Characters) != len(ids) || len(ids) < 2 || len(ids) > 10 {
		return domain.ErrInvalid
	}
	for n, c := range p.Characters {
		if c.CharacterID != ids[n] || (n > 0 && ids[n-1] >= ids[n]) {
			return domain.ErrInvalid
		}
	}
	graph := make([]domain.AuthoredPublicScene, len(p.Scenes))
	found := false
	for n, s := range p.Scenes {
		graph[n] = domain.AuthoredPublicScene{SceneID: s.SceneID, CharacterIDs: s.CharacterIDs, Choices: s.AuthoredChoices, Consequences: s.AuthoredChoiceConsequences, Transitions: s.AuthoredSceneTransitions}
		if s.SceneID == entry {
			a, _ := json.Marshal(s)
			b, _ := json.Marshal(p.Scene)
			if !bytes.Equal(a, b) {
				return domain.ErrInvalid
			}
			found = true
		}
	}
	if !found || domain.ValidateWorldAuthoringSceneGraph(entry, graph, ids) != nil {
		return domain.ErrInvalid
	}
	return nil
}
