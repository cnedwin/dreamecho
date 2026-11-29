package definition_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/platform/wire"
)

func TestCharacterProfileV4DecoderPreservesExpandedJTGOAuthorValues(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	cardRaw, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/CharacterAssetDefinitionV4.json"))
	if err != nil {
		t.Fatal(err)
	}
	var card map[string]any
	if err = json.Unmarshal(cardRaw, &card); err != nil {
		t.Fatal(err)
	}
	decoder := definition.NewDecoder(validator)
	request, err := json.Marshal(map[string]any{"definition": card})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = decoder.DecodeCharacterCreate(request); err != nil {
		t.Fatal("expanded complete authored card", err)
	}
	card["schemaVersion"] = "3"
	request, _ = json.Marshal(map[string]any{"definition": card})
	if _, err = decoder.DecodeCharacterCreate(request); err == nil {
		t.Fatal("old V3 limits must remain")
	}
	card["schemaVersion"] = "4"
	image := card["creation"].(map[string]any)["image"].(map[string]any)
	image["stylePromptVariants"] = []any{map[string]any{"styleKey": "same", "prompt": "one"}, map[string]any{"styleKey": "same", "prompt": "two"}}
	request, _ = json.Marshal(map[string]any{"definition": card})
	if _, err = decoder.DecodeCharacterCreate(request); err == nil {
		t.Fatal("V4 must retain exact V3 relationship checks")
	}
}
