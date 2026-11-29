package presentation

import (
	"dreamecho.local/core/platform/wire"
	"dreamecho.local/core/platform/wire/generated"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStaticAdmissionBindsRealCapabilitiesAndPublishedSemantics(t *testing.T) {
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	capRaw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "ClientCapabilities.json"))
	if e != nil {
		t.Fatal(e)
	}
	var capabilities map[string]any
	json.Unmarshal(capRaw, &capabilities)
	capabilities["renderers"] = []string{"static_2d"}
	capabilities["supportedCueKinds"] = []string{"scene", "dialogue"}
	capabilities["supportedFallbackSemanticIdentities"] = []string{generated.Static2DSemanticIdentity}
	capRaw, _ = json.Marshal(capabilities)
	req := map[string]any{"minReaderProtocol": "1", "presentationSchemaVersion": "1", "requiredCueKinds": []string{"scene", "dialogue"}, "decisionSemantics": "core_validated_idempotent_v1", "approvedFallbackSemanticIdentity": generated.Static2DSemanticIdentity}
	reqRaw, _ := json.Marshal(req)
	a := NewAdmitter(v, func() time.Time { return time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC) })
	admitted, e := a.Admit(capRaw, reqRaw)
	if e != nil {
		t.Fatal(e)
	}
	if v.Validate("#/$defs/CompatibilityAccepted", admitted) != nil {
		t.Fatal(string(admitted))
	}
	var body map[string]any
	json.Unmarshal(admitted, &body)
	hash, _ := wire.CanonicalHash(capRaw)
	if body["capabilitiesHash"] != hash {
		t.Fatal("capabilities were not bound")
	}
	capabilities["supportedFallbackSemanticIdentities"] = []string{"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	capRaw, _ = json.Marshal(capabilities)
	rejected, e := a.Admit(capRaw, reqRaw)
	if e != nil || v.Validate("#/$defs/CompatibilityRejected", rejected) != nil {
		t.Fatal("preview fixture admitted as production semantics")
	}
	capabilities["supportedFallbackSemanticIdentities"] = []string{generated.Static2DSemanticIdentity}
	capabilities["supportedCueKinds"] = []string{"scene"}
	capRaw, _ = json.Marshal(capabilities)
	rejected, e = a.Admit(capRaw, reqRaw)
	if e != nil || v.Validate("#/$defs/CompatibilityRejected", rejected) != nil {
		t.Fatal("unsupported dialogue silently dropped")
	}
}
