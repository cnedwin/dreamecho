package definition_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/platform/wire"
)

func TestCharacterKnowledgeV5CapacityAndPriorVersions(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/CharacterAssetDefinitionV4.json"))
	if err != nil {
		t.Fatal(err)
	}
	var card map[string]any
	if err = json.Unmarshal(raw, &card); err != nil {
		t.Fatal(err)
	}
	decoder := definition.NewDecoder(validator)
	check := func(version string, count int, want bool) {
		t.Helper()
		card["schemaVersion"] = version
		entries := make([]any, count)
		for i := range entries {
			entries[i] = map[string]any{"key": fmt.Sprintf("key_%d", i), "keyword": fmt.Sprintf("key %d", i), "content": "text"}
		}
		card["knowledge"].(map[string]any)["entries"] = entries
		request, _ := json.Marshal(map[string]any{"definition": card})
		_, e := decoder.DecodeCharacterCreate(request)
		if (e == nil) != want {
			t.Fatalf("version %s count %d error %v", version, count, e)
		}
	}
	check("5", 200, true)
	check("5", 201, false)
	check("4", 64, true)
	check("4", 65, false)
	card["schemaVersion"] = "5"
	image := card["creation"].(map[string]any)["image"].(map[string]any)
	image["stylePromptVariants"] = []any{map[string]any{"styleKey": "duplicate", "prompt": "one"}, map[string]any{"styleKey": "duplicate", "prompt": "two"}}
	request, _ := json.Marshal(map[string]any{"definition": card})
	if _, err = decoder.DecodeCharacterCreate(request); err == nil {
		t.Fatal("V5 must retain V4 style key uniqueness")
	}
	image["stylePromptVariants"] = []any{}
	card["schemaVersion"] = "5"
	knowledge := card["knowledge"].(map[string]any)
	entries := make([]any, 200)
	for i := range entries {
		entries[i] = map[string]any{"key": fmt.Sprintf("key_%d", i), "keyword": "x", "content": strings.Repeat("界", 300)}
	}
	knowledge["entries"] = entries
	request, _ = json.Marshal(map[string]any{"definition": card})
	if _, err = decoder.DecodeCharacterCreate(request); err == nil {
		t.Fatal("canonical byte limit must still apply")
	}
}
