package runtimebridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

func textResultSpec() core.DispatchSpec {
	return core.DispatchSpec{DispatchID: "de_dispatch_" + strings.Repeat("0", 26), ProviderCallID: "de_providercall_" + strings.Repeat("0", 26), RequestHash: "sha256:" + strings.Repeat("a", 64), Fence: 1, AuthorityGeneration: 1}
}

func TestRuntimeTextObservationNegotiationIsExplicitInRuntimeOpenAPI(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/openapi/runtime.openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		t.Fatal("invalid runtime OpenAPI")
	}
	op := doc["paths"].(map[string]any)["/internal/dreamecho/v1/runtime-executions"].(map[string]any)["post"].(map[string]any)
	found := false
	for _, value := range op["parameters"].([]any) {
		p := value.(map[string]any)
		if p["name"] == "X-DreamEcho-Runtime-Result" {
			s := p["schema"].(map[string]any)
			found = p["in"] == "header" && p["required"] == false && s["type"] == "string" && len(s["enum"].([]any)) == 2 && s["enum"].([]any)[0] == textResultProtocol && s["enum"].([]any)[1] == personaResultProtocol
		}
	}
	if !found {
		t.Fatal("explicit optional TEXT result negotiation missing")
	}
	response := op["responses"].(map[string]any)["200"].(map[string]any)
	if response["headers"].(map[string]any)["X-DreamEcho-Runtime-Result"] == nil {
		t.Fatal("exact echo header missing")
	}
	schema := response["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	variants, ok := schema["oneOf"].([]any)
	if !ok || len(variants) != 3 {
		t.Fatal("legacy/new result response variants missing")
	}
	refs := map[string]bool{}
	for _, v := range variants {
		refs[v.(map[string]any)["$ref"].(string)] = true
	}
	if !refs["../json-schema/dreamecho.schema.json#/$defs/RuntimePersonaTextExecutionResultV1"] || !refs["../json-schema/dreamecho.schema.json#/$defs/RuntimeExecutionResult"] || !refs["../json-schema/dreamecho.schema.json#/$defs/RuntimeTextExecutionResultV1"] {
		t.Fatal("response refs changed")
	}
}

func TestTextResultProtocolRequiresDefinitionInventoryBeforeAnyPermitOrIO(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	client := &Client{validator: v}
	if typed, err := client.WithTextObservations(); err != nil || typed == nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := rawObject(raw)
	if err != nil {
		t.Fatal(err)
	}
	defs := schema["$defs"].(map[string]any)
	for _, name := range []string{"RuntimePersonaTextExecutionResultV1", "RuntimeTextUsageAbsentV1", "RuntimeTextUsageReportedV1", "RuntimeTextUsageObservationV1", "RuntimeTextTransportNotSentV1", "RuntimeTextTransportResponseV1", "RuntimeTextTransportUnknownV1", "RuntimeTextTransportObservationV1", "RuntimeTextExecutionObservationV1", "RuntimeTextExecutionResultV1"} {
		delete(defs, name)
	}
	// The independent AUTHOR protocol also imports these TEXT observations.
	// Remove that complete additive family to reconstruct the old inventory.
	for _, name := range []string{"AuthorRuntimeCharacterBaselineV1", "AuthorRuntimeWorldBaselineV1", "AuthorRuntimeEditorBaselineV1", "AuthorRuntimeInputReferenceV1", "AuthorRuntimeResultReferenceV1", "AuthorRuntimeDirectReferenceV1", "AuthorRuntimeContextV1", "AuthorRuntimeTextAuthorizationV1", "AuthorRuntimeTextExecutionRequestV1", "AuthorRuntimeTextResultBindingV1", "AuthorRuntimeTextExecutionProposedV1", "AuthorRuntimeTextExecutionNoCandidateV1", "AuthorRuntimeTextExecutionResultV1"} {
		delete(defs, name)
	}
	// The additive V2 AUTHOR family uses the same V1 context and transport.
	// Remove the complete family as well, so this old-inventory fixture remains
	// a compilable graph rather than failing on dangling references.
	for _, name := range []string{
		"ActorPrivateRuntimeResultV1", "ActorPublicRuntimeResultV1",
		"AuthorCapabilityTextExecutionRequestV2", "AuthorCapabilityTextAuthorizationV2", "AuthorCapabilityFirstDispatchV2",
		"AuthorCapabilityTextExecutionResultV2", "AuthorCapabilityTextExecutionNoCandidateV2", "AuthorCapabilityTextResultBindingV2", "AuthorCapabilityTextExecutionProposedV2",
		"AuthorCapabilityRuntimeBindingV2", "AuthorCapabilityRuntimeDeploymentV2", "AuthorCapabilityInitialRuntimeDeploymentV2",
		"AuthorCapabilityFrozenQuoteV2", "AuthorCapabilityBackendV2", "AuthorCapabilityObservationV2",
	} {
		delete(defs, name)
	}
	old, err := wire.NewValidator(marshal(schema))
	if err != nil {
		t.Fatal(err)
	}
	client.validator = old
	if typed, err := client.WithTextObservations(); err == nil || typed != nil {
		t.Fatal("missing negotiated schema accepted")
	}
}

func TestTextResultConsumerBindsEveryObservationToActualDispatch(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	c := &Client{validator: v}
	spec := textResultSpec()
	provider := "http-text:" + strings.Repeat("d", 64)
	_, obs, err := c.decodeTextResult(marshal(textObservationFixture()), spec, provider)
	if err != nil || len(obs) != 1 || obs[0].Transport.Unknown == nil || obs[0].Transport.Response != nil || obs[0].Transport.NotSent != nil || obs[0].Transport.Unknown.ObservedResponseBytesHash != nil {
		t.Fatalf("actual receipt absence was not retained: %+v %v", obs, err)
	}
	for _, field := range []string{"providerIdentity", "providerCallId", "dispatchAuthorizationId", "runtimeRequestHash", "executionFence", "authorityGeneration", "duplicate", "missing", "transport-status", "zero-bytes-hash"} {
		t.Run(field, func(t *testing.T) {
			body := textObservationFixture()
			o := body["observations"].([]any)[0].(map[string]any)
			switch field {
			case "providerIdentity":
				o[field] = "http-text:" + strings.Repeat("e", 64)
			case "providerCallId":
				o[field] = "de_providercall_" + strings.Repeat("1", 26)
			case "dispatchAuthorizationId":
				o[field] = "de_dispatch_" + strings.Repeat("1", 26)
			case "runtimeRequestHash":
				o[field] = "sha256:" + strings.Repeat("e", 64)
			case "executionFence", "authorityGeneration":
				o[field] = 2
			case "duplicate":
				body["observations"] = []any{o, o}
			case "missing":
				body["observations"] = []any{}
			case "transport-status":
				o["transport"] = map[string]any{"state": "not_sent", "reason": "configuration_unavailable", "providerRequestHash": nil}
			case "zero-bytes-hash":
				o["transport"].(map[string]any)["observedResponseBytesHash"] = "sha256:" + strings.Repeat("e", 64)
			}
			if _, _, err := c.decodeTextResult(marshal(body), spec, provider); err == nil {
				t.Fatal("unbound or inconsistent observation accepted")
			}
		})
	}
}

func TestTextResultConsumerKeepsReportedUsageSeparateFromPriceAndChecksArithmetic(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	c := &Client{validator: v}
	body := textObservationFixture()
	body["result"].(map[string]any)["status"] = "provider_unknown"
	h := "sha256:" + strings.Repeat("a", 64)
	o := body["observations"].([]any)[0].(map[string]any)
	usage := map[string]any{"kind": "reported", "inputTokens": 11, "outputTokens": 5, "totalTokens": 16, "cachedInputTokens": nil}
	o["transport"] = map[string]any{"state": "response_received", "outputState": "none", "providerRequestHash": h, "providerResponseHash": h, "httpStatus": 200, "billingItemId": "synthetic-id", "usage": usage}
	_, obs, err := c.decodeTextResult(marshal(body), textResultSpec(), "http-text:"+strings.Repeat("d", 64))
	if err != nil || obs[0].Transport.Response == nil || obs[0].Transport.Response.Usage.Reported == nil || obs[0].Transport.Response.Usage.Reported.CachedInputTokens != nil {
		t.Fatal("reported/absent cached count collapsed", err)
	}
	for _, change := range []string{"sum", "cached", "unsafe"} {
		t.Run(change, func(t *testing.T) {
			raw, _ := rawObject(marshal(body))
			transport := raw["observations"].([]any)[0].(map[string]any)["transport"].(map[string]any)
			u := transport["usage"].(map[string]any)
			switch change {
			case "sum":
				u["totalTokens"] = 15
			case "cached":
				u["cachedInputTokens"] = 12
			case "unsafe":
				u["inputTokens"] = json.Number("9007199254740992")
			}
			if _, _, err := c.decodeTextResult(marshal(raw), textResultSpec(), "http-text:"+strings.Repeat("d", 64)); err == nil {
				t.Fatal("unsafe reported usage accepted")
			}
		})
	}
}
