package postgres

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/platform/wire"
	"dreamecho.local/core/platform/wire/generated"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)

func currentV5Fixture(t *testing.T) (*Repository, domain.PlaytestIngress, domain.CompileCommand) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	a := "de_character_00000000000000000000000001"
	b := "de_character_00000000000000000000000002"
	c := "de_character_00000000000000000000000003"
	first := "de_scene_00000000000000000000000001"
	second := "de_scene_00000000000000000000000002"
	scene := func(id, description string, actors []string) content.PublicWorldSceneV5 {
		return content.PublicWorldSceneV5{SceneID: id, Title: id, Description: description, CharacterIDs: actors, AuthoredChoices: []content.AuthoredChoiceTemplate{}, AuthoredChoiceConsequences: []content.AuthoredChoiceConsequences{}, AuthoredSceneTransitions: []content.AuthoredSceneTransitions{}}
	}
	entry := scene(first, "ENTRY_ONLY_PUBLIC_DESCRIPTION", []string{a, b})
	next := scene(second, "NEXT_ONLY_PUBLIC_DESCRIPTION", []string{c})
	full := content.PublicWorldProjectionV5{SchemaVersion: "5", CompilerPolicy: content.PlaytestProjectionPolicyV5, Title: "Public world", Synopsis: "Current scene projection", Scene: entry, Scenes: []content.PublicWorldSceneV5{entry, next}, Characters: []content.PublicWorldCharacterV5{{CharacterID: a, DisplayName: "Mira", PublicDescription: "Guide"}, {CharacterID: b, DisplayName: "Nora", PublicDescription: "Companion"}, {CharacterID: c, DisplayName: "Taro", PublicDescription: "Other room"}}, WorldStory: content.PublicWorldStoryV5{Background: "Public setting", PlayerIdentity: "Visitor", Rules: "Public author rules", Opening: content.PublicWorldOpeningV5{Narration: "Author script", Lines: []content.PublicWorldOpeningLineV5{{CharacterID: a, Action: "wave", Dialogue: "Hello"}}, Suggestions: []string{}}, StatusDefinitions: []content.WorldStatusDefinition{}}, CompatibilityRequirements: content.PublicWorldCompatibilityV5{MinReaderProtocol: "1", PresentationSchemaVersion: "1", RequiredCueKinds: []string{"scene", "dialogue", "expression", "gesture", "interaction"}, DecisionSemantics: "core_validated_idempotent_v1", ApprovedFallbackSemanticIdentity: generated.Static2DSemanticIdentity}}
	raw, _ := json.Marshal(full)
	raw, err = jsoncanonicalizer.Transform(raw)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := wire.CanonicalHash(raw)
	if err != nil {
		t.Fatal(err)
	}
	originRaw, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/PrivatePlaytestContentOrigin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var origin map[string]any
	if json.Unmarshal(originRaw, &origin) != nil {
		t.Fatal("origin")
	}
	version := origin["version"].(map[string]any)
	version["compilerPolicy"] = content.PlaytestProjectionPolicyV5
	version["projectionHash"] = hash
	capHash, _ := wire.CanonicalHash(mustJSON(full.CompatibilityRequirements))
	version["capabilityHash"] = capHash
	originRaw, _ = json.Marshal(origin)
	ingress := domain.PlaytestIngress{Source: domain.SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: hash}, OriginJSON: originRaw, ProjectionJSON: raw, SceneID: first, CharacterIDs: []string{a, b, c}}
	command := domain.CompileCommand{SceneID: first, Role: "director", Projection: "public", Purpose: "story_generation", ParticipantCharacterIDs: []string{a, b}, World: domain.WorldPerception{SceneID: first, VisibleCharacterIDs: []string{a, b}}, MaxBytes: 65536}
	return NewRepository(validator), ingress, command
}

func TestMemoryV5CurrentProjectionKeepsFullSourceHashAndOnlyCurrentPublicRoster(t *testing.T) {
	r, ingress, command := currentV5Fixture(t)
	view, err := r.currentPlaytestViewV5(ingress, command)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(mustJSON(view))
	if strings.Contains(raw, "NEXT_ONLY_PUBLIC_DESCRIPTION") || strings.Contains(raw, "Other room") {
		t.Fatal("off-scene body entered current view")
	}
	if view["sourceProjectionHash"] != ingress.Source.ContentHash || view["projectionHash"] == ingress.Source.ContentHash {
		t.Fatal("full source and derived hash roles collapsed")
	}
	if view["projection"].(map[string]any)["openingPreview"] == nil {
		t.Fatal("actual entry revision0 must preserve labelled authored preview")
	}
}
func TestMemoryV5CurrentProjectionUsesActualLaterSceneAndRejectsPartialAudience(t *testing.T) {
	r, ingress, command := currentV5Fixture(t)
	actor := ingress.CharacterIDs[2]
	command.SceneID = "de_scene_00000000000000000000000002"
	command.World.SceneID = command.SceneID
	command.World.WorldRevision = 3
	command.ParticipantCharacterIDs = []string{actor}
	command.World.VisibleCharacterIDs = []string{actor}
	view, err := r.currentPlaytestViewV5(ingress, command)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(mustJSON(view))
	if strings.Contains(raw, "ENTRY_ONLY_PUBLIC_DESCRIPTION") || view["projection"].(map[string]any)["openingPreview"] != nil {
		t.Fatal("entry snapshot was revived after scene change")
	}
	command.World.VisibleCharacterIDs = append(command.World.VisibleCharacterIDs, ingress.CharacterIDs[0])
	if _, err = r.currentPlaytestViewV5(ingress, command); err == nil {
		t.Fatal("partial speaker set cannot replace complete actual audience")
	}
}
func TestMemoryV5MandatoryProjectionBudgetFailsWithoutTruncatingSource(t *testing.T) {
	r, ingress, command := currentV5Fixture(t)
	before := string(ingress.ProjectionJSON)
	command.MaxBytes = 1024
	if _, err := r.currentPlaytestViewV5(ingress, command); !errors.Is(err, domain.ErrBudget) {
		t.Fatal("required projection must fail hard budget", err)
	}
	if string(ingress.ProjectionJSON) != before {
		t.Fatal("immutable source was changed to fit")
	}
}
