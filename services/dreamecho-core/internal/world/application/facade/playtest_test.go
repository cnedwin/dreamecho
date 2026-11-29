package facade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPlaytestEntryBindingMatchesCanonicalGolden(t *testing.T) {
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "PrivatePlaytestWorldCreationReceipt.json"))
	if e != nil {
		t.Fatal(e)
	}
	var receipt struct {
		EntryBinding json.RawMessage `json:"entryBinding"`
	}
	if e = json.Unmarshal(raw, &receipt); e != nil {
		t.Fatal(e)
	}
	var binding struct {
		BindingHash string `json:"bindingHash"`
	}
	_ = json.Unmarshal(receipt.EntryBinding, &binding)
	got, e := PlaytestEntryBindingHash(receipt.EntryBinding)
	if e != nil || got != binding.BindingHash {
		t.Fatalf("binding hash: %s %v", got, e)
	}
	var body map[string]any
	_ = json.Unmarshal(receipt.EntryBinding, &body)
	body["principalId"] = "de_principal_00000000000000000000000007"
	forged, _ := json.Marshal(body)
	changed, e := PlaytestEntryBindingHash(forged)
	if e != nil || changed == got {
		t.Fatal("principal did not bind hash")
	}
}

func TestPlaytestLaunchFingerprintMatchesCanonicalGolden(t *testing.T) {
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "PrivatePlaytestWorldCreationReceipt.json"))
	if e != nil {
		t.Fatal(e)
	}
	var receipt struct{ TargetID, RequestFingerprint string }
	_ = json.Unmarshal(raw, &receipt)
	request, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "CreatePrivatePlaytestWorldRequest.json"))
	if e != nil {
		t.Fatal(e)
	}
	got, e := PlaytestCreationFingerprint(receipt.TargetID, request)
	if e != nil || got != receipt.RequestFingerprint {
		t.Fatalf("launch fingerprint: %s %v want %s", got, e, receipt.RequestFingerprint)
	}
}
