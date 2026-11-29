package definition_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"dreamecho.local/core/internal/content/adapters/definition"
	"dreamecho.local/core/platform/wire"
)

func TestCharacterAssetDefinitionUsesCanonicalGoldenAndRejectsFalseMetadata(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	d := definition.NewDecoder(v)
	body, err := os.ReadFile(filepath.Join(root, "contracts/examples/accepted/CreateCharacterAssetRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.DecodeCharacterCreate(body)
	if err != nil {
		t.Fatal("canonical original role must be admitted", err)
	}
	if got.RequestFingerprint != "sha256:9eb64e208204e3ac721e0cccf846926af5105a5c0abf50a289e7ae3fbdfd1eed" {
		t.Fatal("cross-language original identity mismatch", got.RequestFingerprint)
	}
	bad := [][]byte{
		[]byte(`{"definition":{"displayName":"Mira","publicDescription":"","tags":[],"extensions":[]}}`),
		[]byte(`{"definition":{"displayName":"Mira","publicDescription":"Guide","tags":["same","same"],"extensions":[]}}`),
		[]byte(`{"definition":{"displayName":"\ud800","publicDescription":"Guide","tags":[],"extensions":[]}}`),
		bytes.Replace(body, []byte(`"definition": {`), []byte(`"sourceGrant":"approved","definition": {`), 1),
	}
	for i, raw := range bad {
		if _, err := d.DecodeCharacterCreate(raw); err == nil {
			t.Fatalf("invalid source-free role input %d admitted", i)
		}
	}
}
