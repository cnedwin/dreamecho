package facade

import (
	content "dreamecho.local/core/internal/content/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"testing"
)

func TestStoryV5RosterSeparatesCastCurrentAndHistoricalAudience(t *testing.T) {
	const a = "de_character_00000000000000000000000001"
	const b = "de_character_00000000000000000000000002"
	const c = "de_character_00000000000000000000000003"
	const from = "de_scene_00000000000000000000000001"
	const to = "de_scene_00000000000000000000000002"
	p := content.PublicWorldProjectionV5{SchemaVersion: "5", CompilerPolicy: content.PlaytestProjectionPolicyV5,
		Characters: []content.PublicWorldCharacterV5{{CharacterID: a}, {CharacterID: b}, {CharacterID: c}},
		Scenes:     []content.PublicWorldSceneV5{{SceneID: from, CharacterIDs: []string{a, b, c}}, {SceneID: to, CharacterIDs: []string{c}}}}
	raw, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	w := world.WorldState{SceneID: to, PresentationSceneID: from, PresentCharacterIDs: []string{c}, SceneCatalog: []world.StoryScene{{SceneID: from, CharacterIDs: []string{a, b, c}}, {SceneID: to, CharacterIDs: []string{c}}}}
	if _, e = validateStoryStateV5(raw, w); e != nil {
		t.Fatal("full cast and single current participant must be admitted", e)
	}
	if got := PresentationCharacterIDs(w); len(got) != 3 {
		t.Fatalf("historical audience lost: %v", got)
	}
	w.PresentCharacterIDs = []string{a, b, c}
	if _, e = validateStoryStateV5(raw, w); e == nil {
		t.Fatal("current scene cannot borrow historical audience")
	}
	for _, pair := range [][2][]string{{{a, a}, {a, b}}, {{a, b}, {a, a}}, {{a}, {b}}, {{}, {}}} {
		if sameStoryRosterV5(pair[0], pair[1]) {
			t.Fatal("invalid or unequal roster accepted", pair)
		}
	}
	if samePrivateChoiceRoster([]string{a, b, c}, []string{a, b, c}) {
		t.Fatal("legacy two-character admission changed")
	}
}
