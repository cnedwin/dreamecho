package definition

import (
	"dreamecho.local/core/internal/content/adapters/publicationhash"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"sort"
)

var _ ports.ApprovedExperimentCompiler = (*Decoder)(nil)

func (d *Decoder) CompileApprovedExperiment(p domain.ApprovedExperimentPublication) (domain.ApprovedExperimentCompiled, error) {
	if d == nil || d.validator == nil || p.Binding.Validate(publicationhash.Hasher{}) != nil || p.Binding.Target.Kind != "world" || !domain.TypedID(p.PublicationID, "publication") || !domain.TypedID(p.WorldVersionID, "worldversion") || !domain.ValidHash(p.PublicationHash) {
		return domain.ApprovedExperimentCompiled{}, domain.ErrInvalid
	}
	if len(p.UnsupportedFeatures) > 0 {
		return domain.ApprovedExperimentCompiled{}, domain.ApprovedExperimentUnsupported{Feature: p.UnsupportedFeatures[0]}
	}
	var wrapper struct {
		Kind       string          `json:"kind"`
		Projection json.RawMessage `json:"projection"`
	}
	if json.Unmarshal(p.Preview, &wrapper) != nil || wrapper.Kind != "world" || d.validator.Validate("#/$defs/SupportedPublicPlaytestProjection", wrapper.Projection) != nil {
		return domain.ApprovedExperimentCompiled{}, domain.ErrInvalid
	}
	ph, e := wire.CanonicalHash(p.Preview)
	if e != nil || ph != p.Binding.ProjectionHash {
		return domain.ApprovedExperimentCompiled{}, domain.ErrConflict
	}
	var source struct {
		SchemaVersion string `json:"schemaVersion"`
		Title         string `json:"title"`
		Synopsis      string `json:"synopsis"`
		Scene         struct {
			SceneID      string            `json:"sceneId"`
			Title        string            `json:"title"`
			Description  string            `json:"description"`
			CharacterIDs []string          `json:"characterIds"`
			Choices      []json.RawMessage `json:"authoredChoices"`
			Consequences []json.RawMessage `json:"authoredChoiceConsequences"`
			Transitions  []json.RawMessage `json:"authoredSceneTransitions"`
		} `json:"scene"`
		Scenes                    []json.RawMessage                    `json:"scenes"`
		Characters                []domain.ApprovedExperimentCharacter `json:"characters"`
		WorldStory                domain.PublicWorldStoryV5            `json:"worldStory"`
		CompatibilityRequirements json.RawMessage                      `json:"compatibilityRequirements"`
	}
	if json.Unmarshal(wrapper.Projection, &source) != nil {
		return domain.ApprovedExperimentCompiled{}, domain.ErrInvalid
	}
	if len(source.Characters) != 2 {
		return domain.ApprovedExperimentCompiled{}, domain.ApprovedExperimentUnsupported{Feature: "actor_count"}
	}
	if len(source.Scenes) > 1 {
		return domain.ApprovedExperimentCompiled{}, domain.ApprovedExperimentUnsupported{Feature: "multiple_scenes"}
	}
	if len(source.Scene.Choices) > 0 || len(source.Scene.Consequences) > 0 || len(source.Scene.Transitions) > 0 || source.WorldStory.Gameplay != nil {
		return domain.ApprovedExperimentCompiled{}, domain.ApprovedExperimentUnsupported{Feature: "gameplay"}
	}
	if source.WorldStory.DirectorConfiguration != nil {
		return domain.ApprovedExperimentCompiled{}, domain.ApprovedExperimentUnsupported{Feature: "director"}
	}
	sort.Slice(source.Characters, func(i, j int) bool { return source.Characters[i].CharacterID < source.Characters[j].CharacterID })
	actors := []string{source.Characters[0].CharacterID, source.Characters[1].CharacterID}
	if actors[0] == actors[1] {
		return domain.ApprovedExperimentCompiled{}, domain.ErrInvalid
	}
	if source.SchemaVersion == "5" {
		present := append([]string(nil), source.Scene.CharacterIDs...)
		sort.Strings(present)
		if len(present) != 2 || present[0] != actors[0] || present[1] != actors[1] {
			return domain.ApprovedExperimentCompiled{}, domain.ApprovedExperimentUnsupported{Feature: "initial_scene_roster"}
		}
	}
	opening := source.WorldStory.Opening
	if opening.Lines == nil {
		opening.Lines = []domain.PublicWorldOpeningLineV5{}
	}
	if opening.Suggestions == nil {
		opening.Suggestions = []string{}
	}
	var requirements map[string]any
	if json.Unmarshal(source.CompatibilityRequirements, &requirements) != nil {
		return domain.ApprovedExperimentCompiled{}, domain.ErrInvalid
	}
	requirements["requiredCueKinds"] = []string{"scene", "dialogue", "expression", "gesture"}
	source.CompatibilityRequirements, e = json.Marshal(requirements)
	if e != nil {
		return domain.ApprovedExperimentCompiled{}, e
	}
	projection := domain.ApprovedExperimentProjection{SchemaVersion: "1", CompilerPolicy: domain.ApprovedExperimentPolicyV1, PublicationID: p.PublicationID, PublicationHash: p.PublicationHash, PublicationBindingHash: p.Binding.BindingHash, Title: source.Title, Synopsis: source.Synopsis, Scene: domain.ApprovedExperimentScene{SceneID: source.Scene.SceneID, Title: source.Scene.Title, Description: source.Scene.Description}, Characters: source.Characters, WorldStory: domain.ApprovedExperimentStory{Background: source.WorldStory.Background, PlayerIdentity: source.WorldStory.PlayerIdentity, Rules: source.WorldStory.Rules, Opening: opening}, CompatibilityRequirements: source.CompatibilityRequirements}
	raw, e := json.Marshal(projection)
	if e != nil {
		return domain.ApprovedExperimentCompiled{}, e
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil || len(raw) > domain.ApprovedExperimentMaxProjectionBytes || d.validator.Validate("#/$defs/ApprovedExperimentProjectionV1", raw) != nil {
		return domain.ApprovedExperimentCompiled{}, domain.ErrInvalid
	}
	h, e := wire.CanonicalHash(raw)
	if e != nil {
		return domain.ApprovedExperimentCompiled{}, e
	}
	versionInput, _ := json.Marshal(map[string]any{"kind": "dreamecho.approved_experiment.content_version.v1", "publicationHash": p.PublicationHash, "publicationBindingHash": p.Binding.BindingHash, "projectionHash": h, "compilerPolicy": domain.ApprovedExperimentPolicyV1})
	version, e := wire.CanonicalHash(versionInput)
	if e != nil {
		return domain.ApprovedExperimentCompiled{}, e
	}
	return domain.ApprovedExperimentCompiled{ProjectionJSON: raw, CompatibilityJSON: source.CompatibilityRequirements, ProjectionHash: h, ContentVersion: version, SceneID: source.Scene.SceneID, CharacterIDs: actors}, nil
}
