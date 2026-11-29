package composition

import (
	"context"
	identity "dreamecho.local/core/internal/identity/application/facade"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDevelopmentStoryRequiresExplicitFixtureAndHashesActualCatalog(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, e := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(schema)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/D1DevelopmentStory.json"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = NewDevelopmentStory(false, raw, v, presentation.NewAdmitter(v, nil)); e == nil {
		t.Fatal("fixture became a production content authority")
	}
	story, e := NewDevelopmentStory(true, raw, v, presentation.NewAdmitter(v, nil))
	if e != nil {
		t.Fatal(e)
	}
	hash, _ := wire.CanonicalHash(raw)
	if story.ContentHash() != hash {
		t.Fatal("catalog hash fabricated")
	}
	if _, e = story.ResolveWorld(context.Background(), identity.Subject{}, []byte(`{}`)); e == nil {
		t.Fatal("arbitrary content request accepted")
	}
}

func TestDevelopmentStorySupportsTwoOrThreeActorsAndRejectsOtherCastSizes(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/D1DevelopmentStory.json"))
	if err != nil {
		t.Fatal(err)
	}
	capabilitiesRaw, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/ClientCapabilities.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{1, 2, 3, 4} {
		t.Run(fmt.Sprintf("cast-%d", count), func(t *testing.T) {
			var definition, capabilities map[string]any
			if json.Unmarshal(original, &definition) != nil || json.Unmarshal(capabilitiesRaw, &capabilities) != nil {
				t.Fatal("fixture decoding failed")
			}
			characters, ids := []any{}, []any{}
			for n := 1; n <= count; n++ {
				id := fmt.Sprintf("de_character_%026d", n)
				characters = append(characters, map[string]any{"characterId": id, "displayName": fmt.Sprintf("Fixture actor %d", n), "publicDescription": "Explicit development cast.", "initialKnowledgeSources": []any{}})
				ids = append(ids, id)
			}
			definition["characters"] = characters
			definition["scenes"].([]any)[0].(map[string]any)["characterIds"] = ids
			raw, err := json.Marshal(definition)
			if err != nil {
				t.Fatal(err)
			}
			story, err := NewDevelopmentStory(true, raw, validator, presentation.NewAdmitter(validator, nil))
			if count < 2 || count > 3 {
				if err == nil {
					t.Fatal("out-of-scope cast admitted")
				}
				return
			}
			if err != nil {
				t.Fatalf("supported D1 cast rejected: %v", err)
			}
			// This case exercises roster admission with all current finite stage capabilities.
			// Incompatible-reader rejection is covered separately before world/purchase.
			capabilities["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture"}
			capabilities["supportedFallbackSemanticIdentities"] = []any{definition["compatibilityRequirements"].(map[string]any)["approvedFallbackSemanticIdentity"]}
			request, _ := json.Marshal(map[string]any{"publishedContentVersion": story.ContentHash(), "locale": "en-US", "clientCapabilities": capabilities})
			entry, err := story.ResolveWorld(context.Background(), identity.Subject{}, request)
			if err != nil || len(entry.Setup.State.PresentCharacterIDs) != count {
				t.Fatalf("resolved cast changed: %+v %v", entry, err)
			}
			for index, expected := range ids {
				if entry.Setup.State.PresentCharacterIDs[index] != expected {
					t.Fatalf("resolved actor identity changed: %+v", entry.Setup.State.PresentCharacterIDs)
				}
			}
			entry.Setup.State.PresentCharacterIDs[0] = "caller mutation"
			again, err := story.ResolveWorld(context.Background(), identity.Subject{}, request)
			if err != nil || again.Setup.State.PresentCharacterIDs[0] != ids[0] {
				t.Fatal("resolved roster shared mutable catalog storage", err)
			}
		})
	}
}
