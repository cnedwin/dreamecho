package preference_test

import (
	"dreamecho.local/core/internal/memory/adapters/preference"
	"dreamecho.local/core/platform/wire"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func decoder(t *testing.T) *preference.Decoder {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	return preference.NewDecoder(v)
}
func TestExplicitPreferenceCodecMatchesCanonicalSetVector(t *testing.T) {
	d := decoder(t)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "ExplicitPreferenceSettingRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	out, e := d.DecodeAddress(raw)
	if e != nil {
		t.Fatal(e)
	}
	if out.Text != "小雨🌙" || out.ContentHash != "sha256:7f446faa6f75a3350131c564fc61879b21b2802789248b83921471402ba92eca" || out.RequestFingerprint != "sha256:c7ac2d5ee85c0ec7bcbf8073acb12d06964ced20e9f1967011159382afa7e121" {
		t.Fatal("cross-language original vector differs", out)
	}
}
func TestExplicitPreferenceCodecConsumesSharedUnicodePolicy(t *testing.T) {
	d := decoder(t)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "policies", "ExplicitAddressValuePolicy.json"))
	if e != nil {
		t.Fatal(e)
	}
	var policy struct {
		Cases []struct {
			Name  string `json:"name"`
			Hex   string `json:"valueJsonUtf8Hex"`
			Valid bool   `json:"valid"`
		} `json:"cases"`
	}
	if json.Unmarshal(raw, &policy) != nil {
		t.Fatal("policy decode")
	}
	for _, row := range policy.Cases {
		t.Run(row.Name, func(t *testing.T) {
			value, e := hex.DecodeString(row.Hex)
			if e != nil {
				t.Fatal(e)
			}
			body := append([]byte(`{"facet":"address","value":{"kind":"text","text":`), value...)
			body = append(body, []byte(`},"expectedProfileRevision":0}`)...)
			_, err := d.DecodeAddress(body)
			if (err == nil) != row.Valid {
				t.Fatalf("policy valid=%v actual=%v", row.Valid, err)
			}
		})
	}
}
func TestExplicitPreferenceCodecRejectsDuplicateAndCallerAuthority(t *testing.T) {
	d := decoder(t)
	for _, raw := range []string{`{"facet":"address","value":{"kind":"text","text":"A"},"expectedProfileRevision":0,"expectedProfileRevision":1}`, `{"facet":"address","value":{"kind":"text","text":"A"},"expectedProfileRevision":0,"principalId":"other"}`, `{"facet":"response_length","value":{"kind":"text","text":"A"},"expectedProfileRevision":0}`, strings.Repeat(" ", 8193)} {
		if _, e := d.DecodeAddress([]byte(raw)); e == nil {
			t.Fatal("untrusted or ambiguous request admitted")
		}
	}
}

func TestExplicitPreferenceCodecMatchesCanonicalCorrectionVector(t *testing.T) {
	d := decoder(t)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "ProfileCorrectionRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	out, e := d.DecodeCorrection(raw)
	if e != nil {
		t.Fatal(e)
	}
	if out.OperationType != "profile.correct" || out.TargetFactID != "de_fact_00000000000000000000000000" || out.ExpectedProfileRevision != 1 || out.Text != "Edwin" || out.CorrectionReason != "outdated" || out.RequestFingerprint != "sha256:6475a5caa0aade18c64ceed48f0dac4f7d62f98b4cad9323f4fe8daf01dd995e" {
		t.Fatal("canonical correction identity differed", out)
	}
}
