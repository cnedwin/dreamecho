package wire

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type playtestWireGolden struct {
	Positive []struct {
		ID     string          `json:"id"`
		Schema string          `json:"schema"`
		Value  json.RawMessage `json:"value"`
	} `json:"positive"`
	Negative []struct {
		ID     string          `json:"id"`
		Schema string          `json:"schema"`
		Value  json.RawMessage `json:"value"`
	} `json:"negative"`
	Digests    map[string]string `json:"digests"`
	HashInputs map[string]struct {
		Schema         string          `json:"schema"`
		Value          json.RawMessage `json:"value"`
		ExpectedDigest string          `json:"expectedDigest"`
		ExpectedETag   string          `json:"expectedETag"`
	} `json:"hashInputs"`
}

func loadPlaytestWireGolden(t *testing.T) (*Validator, playtestWireGolden) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewValidator(raw)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Definitions map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if _, exists := schema.Definitions["PrivatePlaytestWorldLocated"]; !exists {
		t.Fatal("private playtest contracts are not registered")
	}
	raw, err = os.ReadFile(filepath.Join(root, "contracts/examples/policies/PrivatePlaytestContractGoldenCorpus.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus playtestWireGolden
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Positive) != 25 || len(corpus.Negative) != 24 || len(corpus.HashInputs) != 8 {
		t.Fatal("private playtest golden inventory changed without review")
	}
	for _, row := range corpus.Positive {
		if !strings.HasPrefix(row.Schema, "#/$defs/") || schema.Definitions[strings.TrimPrefix(row.Schema, "#/$defs/")] == nil {
			t.Fatal("golden names an unregistered or aliased schema")
		}
	}
	for _, row := range corpus.Negative {
		if !strings.HasPrefix(row.Schema, "#/$defs/") || schema.Definitions[strings.TrimPrefix(row.Schema, "#/$defs/")] == nil {
			t.Fatal("negative golden must fail a registered schema, never an unknown reference")
		}
	}
	return v, corpus
}

func TestCanonicalPrivatePlaytestGoldens(t *testing.T) {
	v, corpus := loadPlaytestWireGolden(t)
	for _, row := range corpus.Positive {
		t.Run("accept_"+row.ID, func(t *testing.T) {
			if err := v.Validate(row.Schema, row.Value); err != nil {
				t.Fatal("positive private playtest golden rejected", err)
			}
		})
	}
	for _, row := range corpus.Negative {
		t.Run("reject_"+row.ID, func(t *testing.T) {
			if err := v.Validate(row.Schema, row.Value); err == nil {
				t.Fatal("negative private playtest golden accepted")
			}
		})
	}
}

func TestCanonicalPrivatePlaytestJCSFingerprints(t *testing.T) {
	_, corpus := loadPlaytestWireGolden(t)
	values := map[string]map[string]any{}
	for _, row := range corpus.Positive {
		var value map[string]any
		if err := json.Unmarshal(row.Value, &value); err != nil {
			t.Fatal(err)
		}
		values[row.ID] = value
	}
	hash := func(value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		got, err := CanonicalHash(raw)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, test := range []struct{ Name, Request, Query, Kind string }{
		{"grantCreateFingerprint", "create-request", "create-original-query", "dreamecho.private_playtest.grant.create.v1"},
		{"grantRevokeFingerprint", "revoke-request", "revoke-original-query", "dreamecho.private_playtest.grant.revoke.v1"},
		{"worldCreateFingerprint", "world-create-request", "world-original-query", "dreamecho.private_playtest.world.create.v1"},
	} {
		t.Run(test.Name, func(t *testing.T) {
			envelope := map[string]any{"kind": test.Kind, "targetId": values[test.Query]["targetId"], "request": values[test.Request]}
			if test.Name == "grantRevokeFingerprint" {
				envelope["ifMatch"] = values["create-located"]["receipt"].(map[string]any)["etag"]
			}
			if got := hash(envelope); got != corpus.Digests[test.Name] {
				t.Fatal("Go JCS fingerprint disagrees with independent RFC8785 golden")
			}
			envelope["targetId"] = "de_instance_00000000000000000000000004"
			if hash(envelope) == corpus.Digests[test.Name] {
				t.Fatal("changed original target did not change fingerprint")
			}
		})
	}
	receipt := values["create-located"]["receipt"].(map[string]any)
	seal := hash(map[string]any{"kind": "dreamecho.private_playtest.grant_etag.v1", "grant": receipt["grant"], "grantRevision": 1})
	digest, err := hex.DecodeString(strings.TrimPrefix(seal, "sha256:"))
	if err != nil {
		t.Fatal(err)
	}
	etag := `"de-playtest-` + base64.RawURLEncoding.EncodeToString(digest) + `"`
	if etag != corpus.Digests["grantEntityTag1"] {
		t.Fatal("grant ETag disagrees with independently computed RFC8785 golden")
	}
}

func TestCanonicalPrivatePlaytestPureHashInputs(t *testing.T) {
	v, corpus := loadPlaytestWireGolden(t)
	for name, input := range corpus.HashInputs {
		t.Run(name, func(t *testing.T) {
			if input.Schema != "#/$defs/"+name || v.Validate(input.Schema, input.Value) != nil {
				t.Fatal("canonical pure hash input was not admitted")
			}
			hash, err := CanonicalHash(input.Value)
			if err != nil || hash != input.ExpectedDigest {
				t.Fatal("Go JCS disagrees with independent expected input digest", err)
			}
			if input.ExpectedETag != "" {
				digest, err := hex.DecodeString(strings.TrimPrefix(hash, "sha256:"))
				if err != nil || `"de-playtest-`+base64.RawURLEncoding.EncodeToString(digest)+`"` != input.ExpectedETag {
					t.Fatal("pure ETag input did not yield exact strong tag")
				}
			}
			var changed map[string]any
			if json.Unmarshal(input.Value, &changed) != nil {
				t.Fatal("input is not an object")
			}
			changed["idempotencyKey"] = "not-an-input"
			raw, err := json.Marshal(changed)
			if err != nil || v.Validate(input.Schema, raw) == nil {
				t.Fatal("pure hash input admitted a non-input key")
			}
		})
	}
}
