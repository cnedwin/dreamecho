package wire

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalExampleReferencesAreExactRegisteredFragments(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	schemaRaw, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := NewValidator(schemaRaw)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Definitions map[string]json.RawMessage `json:"$defs"`
	}
	if json.Unmarshal(schemaRaw, &document) != nil {
		t.Fatal("invalid definition inventory")
	}
	indexRaw, err := os.ReadFile(filepath.Join(root, "contracts/examples/index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index struct {
		Cases []struct{ Name, Schema string }
	}
	if json.Unmarshal(indexRaw, &index) != nil || len(index.Cases) == 0 {
		t.Fatal("empty example inventory")
	}
	for _, c := range index.Cases {
		if !strings.HasPrefix(c.Schema, "#/$defs/") {
			t.Errorf("example %s has a noncanonical schema reference", c.Name)
			continue
		}
		if _, ok := document.Definitions[strings.TrimPrefix(c.Schema, "#/$defs/")]; !ok {
			t.Errorf("example %s names an unregistered definition", c.Name)
		}
	}
	value := []byte(`"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`)
	if err := validator.Validate("#/$defs/Hash", value); err != nil {
		t.Fatal("registered fragment was not admitted", err)
	}
	for _, ref := range []string{"Hash", "$defs/Hash", "#/Hash", "#/$defs/", "#/$defs/NotAContract", "urn:dreamecho:schema:root:v1#/$defs/Hash", "#/$defs/Hash/extra"} {
		if validator.Validate(ref, value) == nil {
			t.Errorf("unknown or aliased schema reference admitted: %s", ref)
		}
	}
}
