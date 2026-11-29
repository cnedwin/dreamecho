package facade

import (
	"bytes"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestImageVideoSourceManifestComparison(t *testing.T) {
	equal, err := imageVideoJSONEqual([]byte(`{"b":2,"a":1}`), []byte(`{"a":1,"b":2}`))
	if err != nil || !equal {
		t.Fatalf("equivalent source manifests: equal=%v err=%v", equal, err)
	}
	equal, err = imageVideoJSONEqual([]byte(`{"a":1}`), []byte(`{"a":2}`))
	if err != nil || equal {
		t.Fatalf("different source manifests: equal=%v err=%v", equal, err)
	}
	if _, err = imageVideoJSONEqual([]byte(`{`), []byte(`{`)); err == nil {
		t.Fatal("invalid manifests must not compare equal")
	}
}

func TestImageVideoUnavailableResultUsesWireJSON(t *testing.T) {
	h := "sha256:" + strings.Repeat("a", 64)
	id := func(kind string) string { return "de_" + kind + "_" + strings.Repeat("0", 26) }
	request := ImageVideoRuntimeRequest{Authorization: ImageVideoRuntimeAuthorization{OperationID: id("perfop"), ProviderCallID: id("providercall"), DispatchID: id("dispatch"), RequestHash: h, PlanHash: h, ConfigurationHash: h, Action: "generate"}}
	raw, err := json.Marshal(map[string]any{"schemaVersion": "2", "operationId": request.Authorization.OperationID, "providerCallId": request.Authorization.ProviderCallID, "dispatchId": request.Authorization.DispatchID, "requestHash": h, "planHash": h, "configurationHash": h, "action": "generate", "output": map[string]any{"kind": "unavailable"}, "transport": map[string]any{"kind": "unknown", "reason": "transport_unavailable"}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := decodeImageVideoRuntimeResult(authorRuntimeTestValidator(t), raw, request)
	if err != nil {
		t.Fatal(err)
	}
	got, err := imageVideoJSONHash(result.Output)
	if err != nil {
		t.Fatal(err)
	}
	want, err := wire.CanonicalHash([]byte(`{"kind":"unavailable"}`))
	if err != nil || got != want || got == "" {
		t.Fatalf("unavailable output hash = %q; want %q; err=%v", got, want, err)
	}
}

func TestImageVideoProtocolRejectsTamperedSource(t *testing.T) {
	plan := authorCapabilityConstructed(t).ProcurementPlan
	r := ImageVideoRuntimeRequest{SchemaVersion: "2", ProcurementPlan: plan, Task: json.RawMessage(`{"kind":"task"}`), Input: json.RawMessage(`{"kind":"input"}`), OriginalInput: json.RawMessage(`{"kind":"original"}`), Provenance: json.RawMessage(`{"source":"original"}`)}
	var err error
	r.Authorization.AdapterKey = domain.ImageVideoAdapterKey
	r.Authorization.TaskHash, err = wire.CanonicalHash(r.Task)
	if err != nil {
		t.Fatal(err)
	}
	r.Authorization.InputHash, err = wire.CanonicalHash(r.Input)
	if err != nil {
		t.Fatal(err)
	}
	r.Authorization.OriginalInputHash, err = wire.CanonicalHash(r.OriginalInput)
	if err != nil {
		t.Fatal(err)
	}
	r.Authorization.SourceHash, err = wire.CanonicalHash(r.Provenance)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	r.Authorization.PlanHash, err = wire.CanonicalHash(encoded)
	if err != nil {
		t.Fatal(err)
	}
	r.Provenance = json.RawMessage(`{"source":"tampered"}`)
	_, err = sealImageVideoRuntimeRequest(authorRuntimeTestValidator(t), bytes.Repeat([]byte{1}, 32), r)
	if !errors.Is(err, domain.ErrImageVideoConflict) {
		t.Fatalf("tampered source: %v", err)
	}
}
