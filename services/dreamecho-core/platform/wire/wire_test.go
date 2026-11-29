package wire

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestJCSFingerprintNormalizesNumbersKeysAndUnicode(t *testing.T) {
	a, err := CanonicalHash([]byte(`{"z":1.0,"a":"探索 <>&\u2028","n":-0.0}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := CanonicalHash([]byte(`{"a":"探索 <>&\u2028","n":0,"z":1}`))
	if err != nil || a != b {
		t.Fatalf("canonical identities differ: %s %s %v", a, b, err)
	}
	for _, raw := range []string{`{"a":1,"a":2}`, `{"x":NaN}`, `{"x":1} {"y":2}`} {
		if _, err := CanonicalHash([]byte(raw)); err == nil {
			t.Fatalf("invalid JSON accepted: %s", raw)
		}
	}
}

func TestCanonicalScalarRootsAndAmbiguity(t *testing.T) {
	for _, pair := range [][2]string{{`1.0`, `1`}, {`-0.0`, `0`}, {`"\u0061"`, `"a"`}, {`true`, `true`}, {`null`, `null`}} {
		a, e := CanonicalHash([]byte(pair[0]))
		if e != nil {
			t.Fatal(e)
		}
		b, e := CanonicalHash([]byte(pair[1]))
		if e != nil || a != b {
			t.Fatal("scalar identities differ")
		}
	}
	for _, raw := range []string{`1 2`, `"a" "b"`, `null,"escape":true`, `1e400`, `NaN`, ``} {
		if _, e := CanonicalHash([]byte(raw)); e == nil {
			t.Fatalf("ambiguous scalar accepted %s", raw)
		}
	}
}

func TestCanonicalSchemaValidatesAllD0Examples(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "contracts", "json-schema", "dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := NewValidator(raw)
	if err != nil {
		t.Fatal(err)
	}
	indexRaw, err := os.ReadFile(filepath.Join(root, "contracts", "examples", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index struct {
		Cases []struct {
			Name, Schema, File string
			Valid              bool
		}
	}
	if err := json.Unmarshal(indexRaw, &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Cases) == 0 {
		t.Fatal("empty fixture inventory")
	}
	for _, c := range index.Cases {
		t.Run(c.Name, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join(root, "contracts", "examples", c.File))
			if err != nil {
				t.Fatal(err)
			}
			err = validator.Validate(c.Schema, body)
			if (err == nil) != c.Valid {
				t.Fatalf("schema validity mismatch: expected %v, err %v", c.Valid, err)
			}
		})
	}
	if err := validator.Validate("#/$defs/NotAContract", []byte(`{}`)); err == nil {
		t.Fatal("unknown schema accepted")
	}
}

func TestValidatorRejectsDuplicateKeysAndTrailingDocuments(t *testing.T) {
	v, err := NewValidator([]byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"urn:dreamecho:schema:root:v1","$defs":{"Simple":{"type":"object","properties":{"v":{"type":"integer"}},"additionalProperties":false}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"v":1,"v":2}`, `{"v":1} {}`, `{"v":1e400}`} {
		if v.Validate("#/$defs/Simple", []byte(raw)) == nil {
			t.Fatalf("accepted ambiguous JSON: %s", raw)
		}
	}
}
