package facade

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// NOT_RUN. Real production canonical codec and frozen V1 corpus; no mock DB.
func actorTurnBindingFixture(t *testing.T, edit func(map[string]any)) AcceptCommand {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "policies", "PlayerPerformanceTurnGoldenCorpus.json"))
	if e != nil {
		t.Fatal(e)
	}
	var corpus struct {
		Turn map[string]any `json:"turn"`
	}
	if e = json.Unmarshal(raw, &corpus); e != nil {
		t.Fatal(e)
	}
	if edit != nil {
		edit(corpus.Turn)
	}
	body, e := json.Marshal(corpus.Turn)
	if e != nil {
		t.Fatal(e)
	}
	var captured struct {
		ClientMessageID string          `json:"clientMessageId"`
		Revision        uint64          `json:"expectedWorldRevision"`
		Locale          string          `json:"locale"`
		Intent          json.RawMessage `json:"intent"`
	}
	if e = json.Unmarshal(body, &captured); e != nil {
		t.Fatal(e)
	}
	return AcceptCommand{ClientMessageID: captured.ClientMessageID, ExpectedRevision: captured.Revision, Locale: captured.Locale, IntentJSON: captured.Intent, RequestJSON: body}
}

func TestActorPrivateTurnFingerprintKeepsOmittedV1Golden(t *testing.T) {
	c := actorTurnBindingFixture(t, nil)
	scope := Scope{BranchID: "de_branch_00000000000000000000000000"}
	want := "sha256:eb976a68d8a1c1c3149ba36dc7f67fd051ce6c2540c9e2ea438bfa8c81729256"
	original := bytes.Clone(c.RequestJSON)
	value, e := actorPrivateTurnPlanHash(c)
	if e != nil || value != "" {
		t.Fatalf("omission: %q %v", value, e)
	}
	if _, e = validateRequest(c); e != nil {
		t.Fatal(e)
	}
	got, e := RequestFingerprint(scope, c)
	if e != nil || got != want || !bytes.Equal(original, c.RequestJSON) {
		t.Fatalf("V1 fingerprint or original bytes changed: %s %v", got, e)
	}
	var spaced bytes.Buffer
	if e = json.Indent(&spaced, c.RequestJSON, "", "  "); e != nil {
		t.Fatal(e)
	}
	c.RequestJSON = spaced.Bytes()
	if got, e = RequestFingerprint(scope, c); e != nil || got != want {
		t.Fatalf("whitespace changed canonical hash: %s %v", got, e)
	}
}

func TestActorPrivateTurnFingerprintIncludesExactAcknowledgement(t *testing.T) {
	scope := Scope{BranchID: "de_branch_00000000000000000000000000"}
	seen := map[string]bool{}
	for _, value := range []string{"", "sha256:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("b", 64)} {
		c := actorTurnBindingFixture(t, func(body map[string]any) {
			if value != "" {
				body["actorPrivateCastPlanHash"] = value
			}
		})
		if _, e := validateRequest(c); e != nil {
			t.Fatalf("captured valid plan: %v", e)
		}
		actual, e := actorPrivateTurnPlanHash(c)
		if e != nil || actual != value {
			t.Fatalf("exact captured value: %q %v", actual, e)
		}
		fp, e := RequestFingerprint(scope, c)
		if e != nil || seen[fp] {
			t.Fatalf("changed acknowledgement reused original identity: %s %v", fp, e)
		}
		seen[fp] = true
		other := scope
		other.BranchID = "de_branch_11111111111111111111111111"
		if different, e := RequestFingerprint(other, c); e != nil || different == fp {
			t.Fatal("branch target lost")
		}
	}
}

func TestActorPrivateTurnAcknowledgementIsNotNullableOrLegacyPrice(t *testing.T) {
	for _, value := range []any{nil, "", false, 42, []string{}, "sha256:" + strings.Repeat("A", 64), "sha256:" + strings.Repeat("a", 64) + "\n"} {
		c := actorTurnBindingFixture(t, func(body map[string]any) { body["actorPrivateCastPlanHash"] = value })
		if _, e := actorPrivateTurnPlanHash(c); e == nil {
			t.Fatalf("invalid optional acknowledgement accepted: %#v", value)
		}
		if _, e := validateRequest(c); e == nil {
			t.Fatalf("captured decoder accepted invalid optional acknowledgement: %#v", value)
		}
	}
	c := actorTurnBindingFixture(t, func(body map[string]any) {
		body["actorPrivateCastPlanHash"] = "sha256:" + strings.Repeat("a", 64)
		body["priceAcceptance"] = map[string]any{"kind": "server_free_rule", "ruleVersion": "sha256:" + strings.Repeat("b", 64)}
	})
	if _, e := actorPrivateTurnPlanHash(c); e == nil {
		t.Fatal("actor cast cannot enter legacy free admission")
	}
	if _, e := validateRequest(c); e == nil {
		t.Fatal("captured decoder accepted actor cast with legacy price")
	}
}
