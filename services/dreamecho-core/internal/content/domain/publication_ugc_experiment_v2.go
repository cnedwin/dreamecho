package domain

import "encoding/json"

const ApprovedExperimentPolicyV2 = "dreamecho.approved_experiment.public_projection.v2"
const ApprovedExperimentMaxProjectionBytesV2 = 262144

// V2 owns its version and authority. Reusing public field types does not reuse a
// private grant, pairing, rehearsal permission, World, or spending principal.
type ApprovedExperimentProjectionV2 struct {
	SchemaVersion             string                     `json:"schemaVersion"`
	CompilerPolicy            string                     `json:"compilerPolicy"`
	PublicationID             string                     `json:"publicationId"`
	PublicationHash           string                     `json:"publicationHash"`
	PublicationBindingHash    string                     `json:"publicationBindingHash"`
	Title                     string                     `json:"title"`
	Synopsis                  string                     `json:"synopsis"`
	Scene                     PublicWorldSceneV5         `json:"scene"`
	Scenes                    []PublicWorldSceneV5       `json:"scenes"`
	Characters                []PublicWorldCharacterV5   `json:"characters"`
	WorldStory                PublicWorldStoryV5         `json:"worldStory"`
	CompatibilityRequirements PublicWorldCompatibilityV5 `json:"compatibilityRequirements"`
}

type ApprovedExperimentCoverageRequirementV2 struct {
	Kind            string `json:"kind"`
	SceneID         string `json:"sceneId"`
	ObjectID        string `json:"objectId"`
	DecisionPointID string `json:"decisionPointId"`
	TargetSceneID   string `json:"targetSceneId"`
}

type ApprovedExperimentCompiledV2 struct {
	ProjectionJSON, CompatibilityJSON, CoverageJSON json.RawMessage
	ProjectionHash, ContentVersion, CoverageHash    string
	EntrySceneID                                    string
	InitialCharacterIDs, AllCharacterIDs            []string
}

// Private behavior is never a field of the public projection, report, coverage
// item, catalog preview, director pack or Player entry response.
type ApprovedExperimentBehaviorV2 struct {
	CharacterID          string
	BehaviorJSON         json.RawMessage
	BehaviorHash         string
	CharacterAssetID     string
	CharacterRevision    uint64
	CharacterContentHash string
}

// Required coverage is generated from the exact immutable public source. A
// single said action cannot satisfy a choice, item, hotspot or another scene.
func ApprovedExperimentRequiredCoverageV2(p ApprovedExperimentProjectionV2) ([]ApprovedExperimentCoverageRequirementV2, error) {
	if p.SchemaVersion != "2" || p.CompilerPolicy != ApprovedExperimentPolicyV2 || len(p.Scenes) < 1 || len(p.Scenes) > 50 || len(p.Characters) < 2 || len(p.Characters) > 10 {
		return nil, ErrInvalid
	}
	result := make([]ApprovedExperimentCoverageRequirementV2, 0)
	seen := map[string]bool{}
	add := func(v ApprovedExperimentCoverageRequirementV2) error {
		key := v.Kind + ":" + v.SceneID + ":" + v.ObjectID + ":" + v.DecisionPointID
		if seen[key] {
			return ErrInvalid
		}
		seen[key] = true
		result = append(result, v)
		return nil
	}
	for _, scene := range p.Scenes {
		if !TypedID(scene.SceneID, "scene") || len(scene.CharacterIDs) == 0 {
			return nil, ErrInvalid
		}
		if e := add(ApprovedExperimentCoverageRequirementV2{Kind: "scene", SceneID: scene.SceneID, ObjectID: scene.SceneID}); e != nil {
			return nil, e
		}
		for _, choice := range scene.AuthoredChoices {
			if choice.Validate() != nil {
				return nil, ErrInvalid
			}
			for _, option := range choice.Options {
				target := scene.SceneID
				for _, transition := range scene.AuthoredSceneTransitions {
					if transition.DecisionPointID != choice.DecisionPointID {
						continue
					}
					for _, to := range transition.OptionTargets {
						if to.OptionID == option.OptionID {
							target = to.TargetSceneID
						}
					}
				}
				if e := add(ApprovedExperimentCoverageRequirementV2{Kind: "choice", SceneID: scene.SceneID, ObjectID: option.OptionID, DecisionPointID: choice.DecisionPointID, TargetSceneID: target}); e != nil {
					return nil, e
				}
			}
		}
		// Public actor dispatch is certified for each actual scene. Private behavior
		// requires an independent future proof and is never implied by this coverage.
		for _, actor := range scene.CharacterIDs {
			if e := add(ApprovedExperimentCoverageRequirementV2{Kind: "actor", SceneID: scene.SceneID, ObjectID: actor}); e != nil {
				return nil, e
			}

		}
	}
	if game := p.WorldStory.Gameplay; game != nil {
		for _, item := range game.Items {
			// An authored zero-quantity item is still part of the behavior contract.
			// If no real legal execution can use it, coverage remains NOT_RUN.
			if e := add(ApprovedExperimentCoverageRequirementV2{Kind: "item", ObjectID: item.ItemID}); e != nil {
				return nil, e
			}
		}
		for _, hotspot := range game.Hotspots {
			if e := add(ApprovedExperimentCoverageRequirementV2{Kind: "hotspot", SceneID: hotspot.SceneID, ObjectID: hotspot.HotspotID}); e != nil {
				return nil, e
			}
		}
	}
	return result, nil
}
