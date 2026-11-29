package preference_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExplicitPreferenceForgetCodecMatchesIndependentCanonicalVector(t *testing.T) {
	d := decoder(t)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "ExplicitPreferenceForgetRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	out, e := d.DecodeForget(raw)
	if e != nil {
		t.Fatal(e)
	}
	if out.OperationType != "profile.preference.forget" || out.TargetFactID != "de_fact_11111111111111111111111111" || out.ExpectedProfileRevision != 2 || out.Reason != "user_requested" || out.RequestFingerprint != "sha256:3317777fce1be0b4d01d851c8e88d6914841f0110d4b4a4af83414979979aecf" {
		t.Fatal("withdrawal identity differs from independent vector", out)
	}
}
func TestExplicitPreferenceForgetCodecRejectsAmbiguousBodyOrAuthority(t *testing.T) {
	d := decoder(t)
	for _, raw := range []string{
		`{"factId":"de_fact_00000000000000000000000001","expectedProfileRevision":2,"reason":"user_requested","value":"private"}`,
		`{"factId":"de_fact_00000000000000000000000001","expectedProfileRevision":2,"reason":"user_requested","sourceId":"de_source_00000000000000000000000001"}`,
		`{"factId":"de_fact_00000000000000000000000001","expectedProfileRevision":2,"expectedProfileRevision":3,"reason":"user_requested"}`,
		`{"factId":"de_fact_00000000000000000000000001","expectedProfileRevision":2,"reason":"outdated"}`,
	} {
		if _, e := d.DecodeForget([]byte(raw)); e == nil {
			t.Fatal("untrusted withdrawal admitted")
		}
	}
}
