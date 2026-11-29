package facade

import (
	world "dreamecho.local/core/internal/world/application/facade"
	"testing"
)

func TestStoryProfilesObserverMustBelongToActualWorldCatalog(t *testing.T) {
	actor := "de_character_00000000000000000000000001"
	state := world.WorldState{SceneCatalog: []world.StoryScene{{SceneID: "de_scene_00000000000000000000000001", CharacterIDs: []string{actor}}}}
	if !storyProfileObserverInWorld(state, actor) {
		t.Fatal("historical participant excluded solely for not being currently present")
	}
	if storyProfileObserverInWorld(state, "de_character_00000000000000000000000002") {
		t.Fatal("query actor identity treated as authorization")
	}
}
