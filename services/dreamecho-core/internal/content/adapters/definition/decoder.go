// Package definition admits original private draft data without granting source,
// asset, execution, rendering or publication authority.
package definition

import (
	"encoding/json"
	"unicode/utf8"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

type Decoder struct{ validator *wire.Validator }

func NewDecoder(v *wire.Validator) *Decoder { return &Decoder{v} }

var _ ports.Decoder = (*Decoder)(nil)

// Empty dependency seals cover only the zero-governance manifest payload,
// excluding their own hash fields. They assert no external dependency rights.
const emptySourceManifestHash = "sha256:871716d8c8b68f01a05193a4350e58c72d284036dc35b2d707e40213e7235a72"
const emptyAssetManifestHash = "sha256:a7a31fa654e2c36d49fd8830ed7f7e15f2a4c41c9b99a0e8236124635dbd455f"

type governanceRevision struct {
	ScopeRevision, SourceEpoch, DeletionEpoch, SuppressionEpoch, PurposeControlRevision, PermissionRevision uint64
}

type draftDefinition struct {
	DirectorConfiguration *domain.DirectorConfiguration `json:"directorConfiguration"`
	WorldAuthoring        *domain.WorldAuthoring        `json:"worldAuthoring"`
	EntrySceneID          string
	CharacterReferences   []domain.CharacterReference
	Characters            []struct {
		CharacterID             string
		InitialKnowledgeSources []json.RawMessage
		AvatarAsset             json.RawMessage
		Casting                 json.RawMessage
	}
	Scenes []struct {
		SceneID                    string
		CharacterIDs               []string
		DecisionPoints             []json.RawMessage
		AuthoredChoices            []domain.AuthoredChoiceTemplate
		AuthoredChoiceConsequences []domain.AuthoredChoiceConsequences
		AuthoredSceneTransitions   []domain.AuthoredSceneTransitions
		Background                 json.RawMessage
	}
	SourceManifest struct {
		ManifestHash       string
		Sources            []json.RawMessage
		GovernanceRevision governanceRevision
	}
	AssetManifest struct {
		ManifestVersion    string
		Assets             []json.RawMessage
		GovernanceRevision governanceRevision
	}
	CompatibilityRequirements struct {
		RequiredCueKinds                 []string
		ApprovedFallbackSemanticIdentity string
	}
}

func (d *Decoder) DecodeCreate(raw []byte) (domain.DecodedCreate, error) {
	if d == nil || d.validator == nil || len(raw) == 0 || !domain.WithinWorldSourceRequestBudget(raw) || !utf8.Valid(raw) || d.validator.Validate("#/$defs/CreateContentPackageRequest", raw) != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	canonical, err := jsoncanonicalizer.Transform(raw)
	if err != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	var request struct {
		Definition         json.RawMessage                 `json:"definition"`
		Locale             string                          `json:"locale"`
		WorldSourceArchive *domain.WorldSourceArchiveInput `json:"worldSourceArchive"`
	}
	if json.Unmarshal(canonical, &request) != nil || len(request.Definition) > domain.MaxCanonicalDefinitionBytes {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	var definition draftDefinition
	if json.Unmarshal(request.Definition, &definition) != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	if request.WorldSourceArchive != nil {
		if request.WorldSourceArchive.Validate() != nil || definition.WorldAuthoring == nil || definition.WorldAuthoring.Source == nil {
			return domain.DecodedCreate{}, domain.ErrInvalid
		}
		source := definition.WorldAuthoring.Source
		if source.ArchiveID != request.WorldSourceArchive.ArchiveID || source.SourceSHA256 != request.WorldSourceArchive.PayloadSHA256 || source.SourceUTF8Bytes != uint64(len(request.WorldSourceArchive.PayloadJSON)) {
			return domain.DecodedCreate{}, domain.ErrInvalid
		}
	}
	if err = definition.validate(); err != nil {
		return domain.DecodedCreate{}, err
	}
	if err = d.ValidateGameplayComponents(request.Definition); err != nil {
		return domain.DecodedCreate{}, err
	}
	if err = d.ValidateDirectorDefinition(request.Definition); err != nil {
		return domain.DecodedCreate{}, err
	}
	contentHash, err := wire.CanonicalHash(request.Definition)
	if err != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	envelope, err := json.Marshal(struct {
		Kind    string          `json:"kind"`
		Request json.RawMessage `json:"request"`
	}{"dreamecho.content.package.create.v1", canonical})
	if err != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	fingerprint, err := wire.CanonicalHash(envelope)
	if err != nil {
		return domain.DecodedCreate{}, domain.ErrInvalid
	}
	return domain.DecodedCreate{WorldSourceArchive: request.WorldSourceArchive, DefinitionJSON: request.Definition, Locale: request.Locale, ContentHash: contentHash, RequestFingerprint: fingerprint}, nil
}

func (d draftDefinition) validate() error {
	if d.WorldAuthoring != nil {
		ids := make([]string, len(d.Characters))
		for n, c := range d.Characters {
			ids[n] = c.CharacterID
		}
		scenes := make([]string, len(d.Scenes))
		for n, c := range d.Scenes {
			scenes[n] = c.SceneID
		}
		if d.WorldAuthoring.Validate(ids, scenes) != nil {
			return domain.ErrInvalid
		}
	}
	if len(d.SourceManifest.Sources) != 0 || len(d.AssetManifest.Assets) != 0 || d.SourceManifest.GovernanceRevision != (governanceRevision{}) || d.AssetManifest.GovernanceRevision != (governanceRevision{}) || d.SourceManifest.ManifestHash != emptySourceManifestHash || d.AssetManifest.ManifestVersion != emptyAssetManifestHash {
		return domain.ErrUnsupportedDraft
	}
	characters := make(map[string]bool, len(d.Characters))
	for _, character := range d.Characters {
		if characters[character.CharacterID] {
			return domain.ErrInvalid
		}
		characters[character.CharacterID] = true
		if len(character.InitialKnowledgeSources) != 0 || len(character.AvatarAsset) != 0 {
			return domain.ErrUnsupportedDraft
		}
	}
	references := make(map[string]bool, len(d.CharacterReferences))
	for _, reference := range d.CharacterReferences {
		if reference.Validate() != nil || !characters[reference.CharacterID] || references[reference.CharacterID] {
			return domain.ErrInvalid
		}
		references[reference.CharacterID] = true
	}
	scenes := make(map[string]bool, len(d.Scenes))
	var templates []domain.AuthoredChoiceTemplate
	for _, scene := range d.Scenes {
		if scenes[scene.SceneID] {
			return domain.ErrInvalid
		}
		scenes[scene.SceneID] = true
		if len(scene.AuthoredChoices) > 1 {
			return domain.ErrInvalid
		}
		templates = append(templates, scene.AuthoredChoices...)
		if domain.ValidateAuthoredChoiceConsequences(scene.AuthoredChoices, scene.AuthoredChoiceConsequences, scene.CharacterIDs) != nil {
			return domain.ErrInvalid
		}
		if len(scene.Background) != 0 || len(scene.DecisionPoints) != 0 {
			return domain.ErrUnsupportedDraft
		}
		participants := make(map[string]bool, len(scene.CharacterIDs))
		for _, characterID := range scene.CharacterIDs {
			if !characters[characterID] || participants[characterID] {
				return domain.ErrInvalid
			}
			participants[characterID] = true
		}
	}
	graph := make([]domain.AuthoredPublicScene, len(d.Scenes))
	for n, s := range d.Scenes {
		graph[n] = domain.AuthoredPublicScene{SceneID: s.SceneID, CharacterIDs: s.CharacterIDs, Choices: s.AuthoredChoices, Consequences: s.AuthoredChoiceConsequences, Transitions: s.AuthoredSceneTransitions}
	}
	actors := make([]string, len(d.Characters))
	for n, c := range d.Characters {
		actors[n] = c.CharacterID
	}
	graphError := domain.ValidateAuthoredSceneGraph(d.EntrySceneID, graph, actors)
	if d.WorldAuthoring != nil {
		graphError = domain.ValidateWorldAuthoringSceneGraph(d.EntrySceneID, graph, actors)
	}
	if graphError != nil {
		return domain.ErrInvalid
	}
	if d.WorldAuthoring != nil && d.WorldAuthoring.Gameplay != nil && d.WorldAuthoring.Gameplay.Validate(actors, graph) != nil {
		return domain.ErrInvalid
	}
	if domain.ValidateAuthoredChoiceTemplates(templates) != nil {
		return domain.ErrInvalid
	}
	cueKinds := make(map[string]bool, len(d.CompatibilityRequirements.RequiredCueKinds))
	for _, kind := range d.CompatibilityRequirements.RequiredCueKinds {
		if cueKinds[kind] {
			return domain.ErrInvalid
		}
		cueKinds[kind] = true
	}
	return nil
}
