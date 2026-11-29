package definition

import (
	"encoding/json"
	"errors"
	"sort"
	"unicode/utf8"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
	"dreamecho.local/core/platform/wire/generated"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

var _ ports.PlaytestProjectionCompiler = (*Decoder)(nil)

// CompilePrivatePlaytest rejects unsupported topology and dependencies instead
// of silently filtering them. Successful bytes confer no read or launch right.
func (d *Decoder) CompilePrivatePlaytest(raw []byte) (domain.PlaytestProjection, error) {
	if d == nil || d.validator == nil || len(raw) == 0 || len(raw) > domain.MaxCanonicalDefinitionBytes || !utf8.Valid(raw) || d.validator.Validate("#/$defs/ContentDefinition", raw) != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	canonicalDefinition, err := jsoncanonicalizer.Transform(raw)
	if err != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	if err = d.ValidateGameplayComponents(canonicalDefinition); err != nil {
		return domain.PlaytestProjection{}, err
	}
	if err = d.ValidateDirectorDefinition(canonicalDefinition); err != nil {
		return domain.PlaytestProjection{}, err
	}
	var admitted draftDefinition
	if json.Unmarshal(canonicalDefinition, &admitted) != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	if err := admitted.validate(); err != nil {
		if errors.Is(err, domain.ErrUnsupportedDraft) {
			violation := "fallback"
			if len(admitted.SourceManifest.Sources) > 0 {
				violation = "initial_knowledge"
			}
			if len(admitted.AssetManifest.Assets) > 0 {
				violation = "media"
			}
			for _, character := range admitted.Characters {
				if len(character.InitialKnowledgeSources) > 0 {
					violation = "initial_knowledge"
				}
				if len(character.AvatarAsset) > 0 {
					violation = "media"
				}
			}
			for _, scene := range admitted.Scenes {
				if len(scene.DecisionPoints) > 0 {
					violation = "gameplay"
				}
				if len(scene.Background) > 0 {
					violation = "media"
				}
			}
			return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: violation}
		}
		return domain.PlaytestProjection{}, err
	}
	if admitted.WorldAuthoring != nil {
		return d.compilePrivatePlaytestV5(canonicalDefinition, admitted)
	}
	for _, character := range admitted.Characters {
		if len(character.Casting) != 0 {
			return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "gameplay"}
		}
	}
	if len(admitted.Characters) != 2 {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "actor_count"}
	}
	withSceneGraph := admitted.EntrySceneID != ""
	if withSceneGraph {
		if len(admitted.Scenes) != 2 {
			return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "scene_count"}
		}
		if admitted.Scenes[0].SceneID != admitted.EntrySceneID {
			admitted.Scenes[0], admitted.Scenes[1] = admitted.Scenes[1], admitted.Scenes[0]
		}
	} else if len(admitted.Scenes) != 1 {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "scene_count"}
	}
	if len(admitted.Scenes[0].CharacterIDs) != 2 {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "actor_count"}
	}
	withChoice := len(admitted.Scenes[0].AuthoredChoices) == 1
	withConsequence := len(admitted.Scenes[0].AuthoredChoiceConsequences) == 1
	required := map[string]bool{}
	for _, kind := range admitted.CompatibilityRequirements.RequiredCueKinds {
		switch kind {
		case "scene", "dialogue", "expression", "gesture":
			required[kind] = true
		case "interaction":
			if !withChoice {
				return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "media"}
			}
			required[kind] = true
		default:
			return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "media"}
		}
	}
	if !required["scene"] || !required["dialogue"] || (withChoice && !required["interaction"]) || admitted.CompatibilityRequirements.ApprovedFallbackSemanticIdentity != generated.Static2DSemanticIdentity {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "fallback"}
	}
	var source struct {
		Title, Synopsis string
		Characters      []struct{ CharacterID, DisplayName, PublicDescription string }
		Scenes          []struct{ SceneID, Title string }
	}
	if json.Unmarshal(canonicalDefinition, &source) != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	if withSceneGraph && source.Scenes[0].SceneID != admitted.EntrySceneID {
		source.Scenes[0], source.Scenes[1] = source.Scenes[1], source.Scenes[0]
	}
	sort.Slice(source.Characters, func(i, j int) bool { return source.Characters[i].CharacterID < source.Characters[j].CharacterID })
	actors := make([]any, 0, len(source.Characters))
	for _, actor := range source.Characters {
		actors = append(actors, map[string]any{"characterId": actor.CharacterID, "displayName": actor.DisplayName, "publicDescription": actor.PublicDescription})
	}
	capabilities := map[string]any{"minReaderProtocol": "1", "presentationSchemaVersion": "1", "requiredCueKinds": []string{"scene", "dialogue", "expression", "gesture"}, "decisionSemantics": "core_validated_idempotent_v1", "approvedFallbackSemanticIdentity": generated.Static2DSemanticIdentity}
	// Requirements describe this compiled policy's actual output, without changing
	// the immutable author definition or approving its arbitrary fallback claims.
	projected := map[string]any{"schemaVersion": "1", "compilerPolicy": domain.PlaytestProjectionPolicy, "title": source.Title, "synopsis": source.Synopsis, "scene": map[string]any{"sceneId": source.Scenes[0].SceneID, "title": source.Scenes[0].Title}, "characters": actors, "compatibilityRequirements": capabilities}
	if withChoice {
		projected["schemaVersion"], projected["compilerPolicy"] = "2", domain.PlaytestProjectionPolicyV2
		projected["scene"].(map[string]any)["authoredChoices"] = admitted.Scenes[0].AuthoredChoices
		capabilities["requiredCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	}
	if withConsequence {
		projected["schemaVersion"], projected["compilerPolicy"] = "3", domain.PlaytestProjectionPolicyV3
		projected["scene"].(map[string]any)["authoredChoiceConsequences"] = admitted.Scenes[0].AuthoredChoiceConsequences
	}
	if withSceneGraph {
		projected["schemaVersion"], projected["compilerPolicy"] = "4", domain.PlaytestProjectionPolicyV4
		projected["scene"].(map[string]any)["authoredSceneTransitions"] = admitted.Scenes[0].AuthoredSceneTransitions
		projected["nextScene"] = map[string]any{"kind": "conditional_preview", "sceneId": source.Scenes[1].SceneID, "title": source.Scenes[1].Title}
	}
	encoded, err := json.Marshal(projected)
	if err != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	encoded, err = jsoncanonicalizer.Transform(encoded)
	if err != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	if len(encoded) > domain.MaxPlaytestProjectionBytes {
		return domain.PlaytestProjection{}, domain.PlaytestUnsupportedError{Violation: "projection_size"}
	}
	digest, err := wire.CanonicalHash(encoded)
	if err != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	requirements, err := json.Marshal(capabilities)
	if err != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	requirements, err = jsoncanonicalizer.Transform(requirements)
	if err != nil {
		return domain.PlaytestProjection{}, domain.ErrInvalid
	}
	return domain.PlaytestProjection{JSON: encoded, ProjectionHash: digest, SceneID: source.Scenes[0].SceneID, CharacterIDs: []string{source.Characters[0].CharacterID, source.Characters[1].CharacterID}, CompatibilityJSON: requirements}, nil
}
