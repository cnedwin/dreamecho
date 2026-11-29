package postgres

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/platform/wire"
)

func TestMemoryCharacterBootstrapWireIsPrivateConfigurationAndKeepsExactSources(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	behavior := []byte(`{"profile":null,"portrayal":null,"casting":null}`)
	hash, _ := wire.CanonicalHash(behavior)
	source := domain.SourceRef{SourceID: "de_source_00000000000000000000000001", SourceRevision: 1, ContentHash: hash}
	projection := domain.CharacterBootstrapProjection{CharacterID: "de_character_00000000000000000000000001", Source: source, BehaviorJSON: behavior, InitialKnowledgeSources: []domain.SourceRef{}}
	if err = validator.Validate("#/$defs/CharacterBootstrapProjectionV1", mustJSON(bootstrapWire(projection))); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"DirectorContextPack", "PublicActorContextPack"} {
		raw, e := os.ReadFile(filepath.Join(root, "contracts/examples/accepted", name+".json"))
		if e != nil {
			t.Fatal(e)
		}
		var pack map[string]any
		if json.Unmarshal(raw, &pack) != nil {
			t.Fatal("context fixture")
		}
		pack["characterBootstrap"] = bootstrapWire(projection)
		if validator.Validate("#/$defs/"+name, mustJSON(pack)) == nil {
			t.Fatal("private role source entered public context", name)
		}
	}
	refs := map[string]domain.SourceRef{}
	if err = addBootstrapSources(refs, &projection); err != nil || refs[source.SourceID] != source {
		t.Fatal("actual source closure missing", err)
	}
	conflict := source
	conflict.SourceRevision = 2
	refs[source.SourceID] = conflict
	if addBootstrapSources(refs, &projection) == nil {
		t.Fatal("a caller cannot overwrite a mismatching actual source ref")
	}
}
