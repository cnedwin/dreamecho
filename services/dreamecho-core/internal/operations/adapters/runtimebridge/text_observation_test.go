package runtimebridge

import (
	"strings"
	"testing"
)

func textObservationFixture() map[string]any {
	id := func(k string) string { return "de_" + k + "_" + strings.Repeat("0", 26) }
	h := "sha256:" + strings.Repeat("a", 64)
	return map[string]any{"schemaVersion": "1", "result": map[string]any{"status": "provider_unknown", "proposals": []any{}, "attemptedProviderCallIds": []string{id("providercall")}, "fixtureOnly": true, "errorCode": "provider_outcome_unknown"}, "observations": []any{map[string]any{"schemaVersion": "1", "providerIdentity": "http-text:" + strings.Repeat("d", 64), "providerCallId": id("providercall"), "dispatchAuthorizationId": id("dispatch"), "runtimeRequestHash": h, "executionFence": 1, "authorityGeneration": 1, "transport": map[string]any{"state": "unknown", "outputState": "unknown", "providerRequestHash": h, "observedResponseBytesHash": nil, "observedResponseBytes": 0, "reason": "transport_error"}}}}
}

func TestRuntimeTextObservationD0KeepsAbsentReceiptDistinctFromZero(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	body := textObservationFixture()
	if err := v.Validate("#/$defs/RuntimeTextExecutionResultV1", marshal(body)); err != nil {
		t.Fatal("no-receipt unknown must be representable:", err)
	}
	for _, change := range []string{"cost", "receipt", "missing-hash-null", "numeric-version", "mixed-transport", "usage-zero-default"} {
		t.Run(change, func(t *testing.T) {
			body := textObservationFixture()
			o := body["observations"].([]any)[0].(map[string]any)
			transport := o["transport"].(map[string]any)
			switch change {
			case "cost":
				o["costUnits"] = "0"
			case "receipt":
				o["rawReceiptHash"] = "sha256:" + strings.Repeat("0", 64)
			case "missing-hash-null":
				delete(transport, "observedResponseBytesHash")
			case "numeric-version":
				body["schemaVersion"] = 1
			case "mixed-transport":
				transport["httpStatus"] = 200
			case "usage-zero-default":
				transport["usage"] = map[string]any{"kind": "reported", "inputTokens": 0, "outputTokens": 0, "totalTokens": 0, "cachedInputTokens": 0}
			}
			if v.Validate("#/$defs/RuntimeTextExecutionResultV1", marshal(body)) == nil {
				t.Fatal("invented/mixed observation accepted")
			}
		})
	}
}

func TestRuntimeTextObservationD0ReportsOnlyActualTypedUsage(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	body := textObservationFixture()
	o := body["observations"].([]any)[0].(map[string]any)
	h := "sha256:" + strings.Repeat("a", 64)
	transport := map[string]any{"state": "response_received", "outputState": "complete", "providerRequestHash": h, "providerResponseHash": h, "httpStatus": 200, "billingItemId": "actual-synthetic-response", "usage": map[string]any{"kind": "reported", "inputTokens": 11, "outputTokens": 5, "totalTokens": 16, "cachedInputTokens": nil}}
	o["transport"] = transport
	if err := v.Validate("#/$defs/RuntimeTextExecutionResultV1", marshal(body)); err != nil {
		t.Fatal(err)
	}
	reported := transport["usage"].(map[string]any)
	for _, value := range []any{-1, 9007199254740992.0, 1.5, "11", true} {
		reported["inputTokens"] = value
		if v.Validate("#/$defs/RuntimeTextExecutionResultV1", marshal(body)) == nil {
			t.Fatalf("unsafe count type %T accepted", value)
		}
	}
	transport["usage"] = map[string]any{"kind": "absent"}
	if err := v.Validate("#/$defs/RuntimeTextExecutionResultV1", marshal(body)); err != nil {
		t.Fatal("provider did not report usage:", err)
	}
}
