package facade

import (
	"bytes"
	"encoding/json"
	"testing"
)

func authoredChoiceRequestCommand(t *testing.T, acknowledgement any, present bool) AcceptCommand {
	t.Helper()
	intent := json.RawMessage(`{"type":"say","text":"An original introduction."}`)
	body := map[string]any{
		"clientMessageId":       "de_message_00000000000000000000000001",
		"expectedWorldRevision": 7,
		"intent":                intent,
		"locale":                "en-US",
		"priceAcceptance":       map[string]any{"kind": "quote", "acceptedQuoteId": "de_quote_00000000000000000000000001"},
	}
	if present {
		body["privatePlaytestCompilerPolicy"] = acknowledgement
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return AcceptCommand{ClientMessageID: body["clientMessageId"].(string), ExpectedRevision: 7,
		QuoteID: "de_quote_00000000000000000000000001", Locale: "en-US", IntentJSON: intent, RequestJSON: raw}
}

func TestAuthoredChoiceCapturedRequestAcceptsOnlyExplicitKnownPolicyAcknowledgements(t *testing.T) {
	for _, test := range []struct {
		name           string
		value          any
		present, valid bool
	}{
		{"omitted_legacy", nil, false, true},
		{"explicit_v1", "dreamecho.private_playtest.public_projection.v1", true, true},
		{"explicit_v2", "dreamecho.private_playtest.public_projection.v2", true, true},
		{"explicit_v3", "dreamecho.private_playtest.public_projection.v3", true, true},
		{"explicit_v4", "dreamecho.private_playtest.public_projection.v4", true, true},
		{"null", nil, true, false},
		{"empty", "", true, false},
		{"unknown", "dreamecho.private_playtest.public_projection.unregistered", true, false},
		{"wrong_kind", []string{"dreamecho.private_playtest.public_projection.v2"}, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			command := authoredChoiceRequestCommand(t, test.value, test.present)
			_, err := validateRequest(command)
			if (err == nil) != test.valid {
				t.Fatalf("captured policy acknowledgement validity=%v, want %v; error=%v", err == nil, test.valid, err)
			}
		})
	}
}

func TestAuthoredChoiceTurnAcknowledgementRemainsInExactQuotedAction(t *testing.T) {
	scope := Scope{BranchID: "de_branch_00000000000000000000000001"}
	for _, present := range []bool{false, true} {
		name := "legacy_omission"
		if present {
			name = "captured_v2"
		}
		t.Run(name, func(t *testing.T) {
			command := authoredChoiceRequestCommand(t, "dreamecho.private_playtest.public_projection.v2", present)
			expected := map[string]any{"branchId": scope.BranchID, "intent": json.RawMessage(command.IntentJSON), "expectedWorldRevision": command.ExpectedRevision}
			if present {
				expected["privatePlaytestCompilerPolicy"] = "dreamecho.private_playtest.public_projection.v2"
			}
			raw, err := json.Marshal(expected)
			if err != nil {
				t.Fatal(err)
			}
			want, err := canonical(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := quoteAction(scope, command); !bytes.Equal(got, want) {
				t.Fatalf("quoted action lost or invented a captured compatibility field: got %s want %s", got, want)
			}
		})
	}
}

func TestAuthoredChoicePolicyAcknowledgementBindsActualEntryWithoutGrantingRights(t *testing.T) {
	const v1 = "dreamecho.private_playtest.public_projection.v1"
	const v2 = "dreamecho.private_playtest.public_projection.v2"
	for _, test := range []struct {
		name, kind, stored, declared string
		valid                        bool
	}{
		{"legacy_omission", "", "", "", true},
		{"legacy_v1_ack", "", "", v1, true},
		{"no_entry_v2", "", "", v2, false},
		{"development_v2", "development_fixture", "", v2, false},
		{"private_v1_omission", "private_playtest", v1, "", true},
		{"private_v1_ack", "private_playtest", v1, v1, true},
		{"v2_ack_cannot_upgrade_v1", "private_playtest", v1, v2, false},
		{"private_v2_omission", "private_playtest", v2, "", false},
		{"private_v2_wrong_ack", "private_playtest", v2, v1, false},
		{"private_v2_exact", "private_playtest", v2, v2, true},
		{"unknown_actual_policy", "private_playtest", "unregistered", v2, false},
		{"unknown_entry_kind", "unknown", v2, v2, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			entry := EntryAdmission{}
			if test.kind != "" {
				proof := &entryAdmissionProof{}
				proof.binding.Kind = test.kind
				proof.grant.Metadata.Version.CompilerPolicy = test.stored
				entry.proof = proof
			}
			err := checkPrivateChoicePolicy(entry, test.declared)
			if (err == nil) != test.valid {
				t.Fatalf("actual entry/policy compatibility=%v, want %v; error=%v", err == nil, test.valid, err)
			}
		})
	}
}

func TestAuthoredChoiceCapabilitySupportIsExplicitAndDefaultsOnlyToV1(t *testing.T) {
	const v1 = "dreamecho.private_playtest.public_projection.v1"
	const v2 = "dreamecho.private_playtest.public_projection.v2"
	for _, test := range []struct {
		name, raw, policy string
		valid             bool
	}{
		{"legacy_v1", `{}`, v1, true},
		{"legacy_cannot_v2", `{}`, v2, false},
		{"explicit_both", `{"supportedPrivatePlaytestPolicies":["` + v1 + `","` + v2 + `"]}`, v2, true},
		{"v2_only", `{"supportedPrivatePlaytestPolicies":["` + v2 + `"]}`, v2, true},
		{"v2_only_cannot_v1", `{"supportedPrivatePlaytestPolicies":["` + v2 + `"]}`, v1, false},
		{"explicit_null", `{"supportedPrivatePlaytestPolicies":null}`, v1, false},
		{"explicit_empty", `{"supportedPrivatePlaytestPolicies":[]}`, v1, false},
		{"duplicates", `{"supportedPrivatePlaytestPolicies":["` + v2 + `","` + v2 + `"]}`, v2, false},
		{"wrong_kind", `{"supportedPrivatePlaytestPolicies":"` + v2 + `"}`, v2, false},
		{"unknown_policy", `{"supportedPrivatePlaytestPolicies":["unregistered"]}`, v1, false},
		{"null_capabilities", `null`, v1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := requirePrivatePlaytestPolicyCapability([]byte(test.raw), test.policy)
			if (err == nil) != test.valid {
				t.Fatalf("policy feature support=%v, want %v; error=%v", err == nil, test.valid, err)
			}
		})
	}
}
