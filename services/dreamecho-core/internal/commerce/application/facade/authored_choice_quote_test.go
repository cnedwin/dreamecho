package facade_test

import (
	"strings"
	"testing"

	"dreamecho.local/core/internal/commerce/application/facade"
)

const authoredChoiceAction = `{"branchId":"de_branch_00000000000000000000000001","expectedWorldRevision":7,"intent":{"text":"An original introduction.","type":"say"}}`

func TestAuthoredChoiceQuoteFingerprintsPreserveExplicitPolicyAndLegacyBytes(t *testing.T) {
	legacy := []byte(`{"action":` + authoredChoiceAction + `}`)
	original, err := facade.QuoteRequestFingerprint(legacy)
	if err != nil || original != "sha256:7e06e3a0aac0d6fa1784aeb1f746b748deffc1d077cfeea8ffb3675b1b14fd8e" {
		t.Fatal("legacy quote original fingerprint changed", original, err)
	}
	oldAction, err := facade.QuoteActionFingerprint(legacy)
	if err != nil || oldAction != "sha256:2a27e7ad4edff49aee08ae40e52d10e9260564ef2e7e07d69661aafecb11306f" {
		t.Fatal("legacy action fingerprint changed", oldAction, err)
	}
	for _, version := range []string{"v1", "v2", "v3", "v4"} {
		t.Run(version, func(t *testing.T) {
			policy := "dreamecho.private_playtest.public_projection." + version
			action := strings.TrimSuffix(authoredChoiceAction, "}") + `,"privatePlaytestCompilerPolicy":"` + policy + `"}`
			raw := []byte(`{"action":` + action + `}`)
			requestHash, err := facade.QuoteRequestFingerprint(raw)
			if err != nil || requestHash == original {
				t.Fatal("known captured policy was rejected or stripped from original identity", err)
			}
			actionHash, err := facade.QuoteActionFingerprint(raw)
			if err != nil || actionHash == oldAction || actionHash == requestHash {
				t.Fatal("known policy was stripped from exact quote acceptance", err)
			}
			other := strings.ReplaceAll(string(raw), policy, "dreamecho.private_playtest.public_projection.unregistered")
			if _, err = facade.QuoteRequestFingerprint([]byte(other)); err == nil {
				t.Fatal("unregistered policy accepted")
			}
		})
	}
}

func TestAuthoredChoiceQuotePolicyRejectsNullUnknownAndUnrelatedFields(t *testing.T) {
	for _, test := range []struct{ name, field string }{
		{"null", `null`}, {"empty", `""`}, {"unknown", `"unregistered"`},
		{"array", `["dreamecho.private_playtest.public_projection.v2"]`},
		{"boolean", `true`}, {"number", `1`},
	} {
		t.Run(test.name, func(t *testing.T) {
			action := strings.TrimSuffix(authoredChoiceAction, "}") + `,"privatePlaytestCompilerPolicy":` + test.field + `}`
			if _, err := facade.QuoteRequestFingerprint([]byte(`{"action":` + action + `}`)); err == nil {
				t.Fatal("invalid policy field became a quote")
			}
		})
	}
	for _, raw := range []string{
		`{"action":` + authoredChoiceAction + `,"privatePlaytestCompilerPolicy":"dreamecho.private_playtest.public_projection.v2"}`,
		`{"action":` + strings.TrimSuffix(authoredChoiceAction, "}") + `,"extra":true}}`,
	} {
		if _, err := facade.QuoteRequestFingerprint([]byte(raw)); err == nil {
			t.Fatal("unrelated field entered the closed quotation body")
		}
	}
}
