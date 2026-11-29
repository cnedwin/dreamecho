package runtimebridge

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPersonaEnvelopeRejectsMismatchedBinding(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	c := &Client{validator: v}
	root := filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted")
	context, err := os.ReadFile(filepath.Join(root, "PersonaLearningPublicActorContextV1.json"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := os.ReadFile(filepath.Join(root, "RuntimePrivatePersonaResultV1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ctx map[string]any
	var priv map[string]any
	if json.Unmarshal(context, &ctx) != nil || json.Unmarshal(result, &priv) != nil {
		t.Fatal("fixture")
	}
	wrapper := map[string]any{"schemaVersion": "1", "textResult": textObservationFixture(), "privatePersonaResults": []any{priv}}
	if _, _, e := c.decodePersonaResult(marshal(wrapper), context, "proposed"); e != nil {
		t.Fatal(e)
	}
	for _, field := range []string{"contextId", "contextHash", "turnId", "runId", "policyVersion", "observerCharacterId", "subjectId", "outputAudience", "governanceRevision"} {
		original := priv[field]
		priv[field] = "invalid"
		if _, _, e := c.decodePersonaResult(marshal(wrapper), context, "proposed"); e == nil {
			t.Fatalf("accepted %s", field)
		}
		priv[field] = original
	}
	if _, _, e := c.decodePersonaResult(marshal(wrapper), context, "provider_failed"); e == nil {
		t.Fatal("failure carried private result")
	}
	wrapper["privatePersonaResults"] = []any{}
	if _, _, e := c.decodePersonaResult(marshal(wrapper), context, "proposed"); e == nil {
		t.Fatal("success silently dropped private result")
	}
	wrapper["privatePersonaResults"] = []any{priv, priv}
	if _, _, e := c.decodePersonaResult(marshal(wrapper), context, "proposed"); e == nil {
		t.Fatal("duplicate private results accepted")
	}
	wrapper["privatePersonaResults"] = []any{priv}
	wrapper["unknown"] = true
	if _, _, e := c.decodePersonaResult(marshal(wrapper), context, "proposed"); e == nil {
		t.Fatal("unknown envelope field accepted")
	}
	delete(wrapper, "unknown")
	priv["contextId"] = "de_context_11111111111111111111111111"
	if _, _, e := c.decodePersonaResult(marshal(wrapper), context, "proposed"); e == nil {
		t.Fatal("wrong context accepted")
	}
}

func TestPersonaHTTPNegotiationAndLegacyNoSend(t *testing.T) {
	v, input, command := assemblerFixture(t)
	a, e := NewAssembler(v, []byte(strings.Repeat("k", 32)), input)
	if e != nil {
		t.Fatal(e)
	}
	command = a.Bind(command)
	now := time.Now().UTC()
	_, draft, e := a.Build(command, core.DispatchBudget{NormalUsed: 1}, now)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := a.Seal(draft, now.Add(time.Millisecond))
	if e != nil {
		t.Fatal(e)
	}
	body, e := rawObject(raw)
	if e != nil {
		t.Fatal(e)
	}
	ctxRaw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "PersonaLearningPublicActorContextV1.json"))
	if e != nil {
		t.Fatal(e)
	}
	var ctx map[string]any
	if json.Unmarshal(ctxRaw, &ctx) != nil {
		t.Fatal("context")
	}
	step := body["steps"].([]any)[0].(map[string]any)
	step["contextPack"] = ctx
	dispatch := step["sentDispatch"].(map[string]any)
	spec := core.DispatchSpec{DispatchID: dispatch["dispatchAuthorizationId"].(string), ProviderCallID: dispatch["providerCallId"].(string), StepID: dispatch["stepId"].(string), RequestHash: dispatch["requestHash"].(string), ContextHash: ctx["contextReceipt"].(map[string]any)["contextHash"].(string), Fence: 1, AuthorityGeneration: 1}
	spec.Identity.TurnID = dispatch["turnId"].(string)
	spec.Identity.RunID = dispatch["runId"].(string)
	payload := core.DispatchPayload{Payload: marshal(body), Spec: spec}
	if e = v.Validate("#/$defs/RuntimeExecutionRequest", payload.Payload); e != nil {
		t.Fatal(e)
	}
	calls := 0
	responseVersion := personaResultProtocol
	responseBody := `{"schemaVersion":"1","textResult":{"schemaVersion":"1","result":{"status":"rejected","proposals":[],"attemptedProviderCallIds":[],"fixtureOnly":false,"errorCode":"synthetic_rejected"},"observations":[]},"privatePersonaResults":[]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = io.Copy(io.Discard, r.Body)
		if r.Header.Get("X-DreamEcho-Runtime-Result") != personaResultProtocol {
			t.Error("wrong request version")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-DreamEcho-Request-Id", r.Header.Get("X-DreamEcho-Request-Id"))
		w.Header().Set("X-DreamEcho-Runtime-Result", responseVersion)
		io.WriteString(w, responseBody)
	}))
	defer server.Close()
	c, e := NewClient(ClientConfig{Endpoint: server.URL + runtimePath, ServiceBearer: strings.Repeat("s", 32), DevelopmentLoopback: true, Timeout: time.Second}, v)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.executePayload(context.Background(), payload, false); e == nil || calls != 0 {
		t.Fatal("legacy persona request was sent")
	}
	if result, e := c.executePayload(context.Background(), payload, true); e != nil || result.Status != "rejected" || calls != 1 {
		t.Fatalf("negotiated result: %v %+v calls=%d", e, result, calls)
	}

	proposalRaw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "AgentProposal.json"))
	if e != nil {
		t.Fatal(e)
	}
	var proposal map[string]any
	if json.Unmarshal(proposalRaw, &proposal) != nil {
		t.Fatal("proposal")
	}
	proposal["turnId"] = spec.Identity.TurnID
	proposal["runId"] = spec.Identity.RunID
	proposal["stepId"] = spec.StepID
	proposal["contextId"] = ctx["contextId"]
	proposal["contextHash"] = spec.ContextHash
	proposal["expectedFence"] = spec.Fence
	proposal["expectedAuthorityGeneration"] = spec.AuthorityGeneration
	privRaw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "RuntimePrivatePersonaResultV1.json"))
	if e != nil {
		t.Fatal(e)
	}
	var priv any
	if json.Unmarshal(privRaw, &priv) != nil {
		t.Fatal("private")
	}
	observed := textObservationFixture()
	observed["result"] = map[string]any{"status": "proposed", "proposals": []any{proposal}, "attemptedProviderCallIds": []string{spec.ProviderCallID}, "fixtureOnly": true}
	o := observed["observations"].([]any)[0].(map[string]any)
	o["providerIdentity"] = dispatch["providerIdentity"]
	o["providerCallId"] = spec.ProviderCallID
	o["dispatchAuthorizationId"] = spec.DispatchID
	o["runtimeRequestHash"] = spec.RequestHash
	o["transport"] = map[string]any{"state": "response_received", "outputState": "complete", "providerRequestHash": spec.RequestHash, "providerResponseHash": spec.RequestHash, "httpStatus": 200, "billingItemId": nil, "usage": map[string]any{"kind": "absent"}}
	responseBody = string(marshal(map[string]any{"schemaVersion": "1", "textResult": observed, "privatePersonaResults": []any{priv}}))
	actualContext, _, _ := personaContext(payload.Payload)
	tr, _, preErr := c.decodePersonaResult([]byte(responseBody), actualContext, "proposed")
	if preErr != nil {
		t.Fatalf("persona decode: %v", preErr)
	}
	if _, _, preErr = c.decodeTextResult(tr, spec, dispatch["providerIdentity"].(string)); preErr != nil {
		t.Fatalf("text decode: %v", preErr)
	}
	result, e := c.executePayload(context.Background(), payload, true)
	if e != nil || result.Status != "proposed" || len(result.PrivatePersonaResults) != 1 || len(result.Proposals) != 1 {
		t.Fatalf("private success: %v %+v calls=%d size=%d", e, result, calls, len(responseBody))
	}
	responseVersion = textResultProtocol
	if _, e = c.executePayload(context.Background(), payload, true); e != ErrUnknown || calls != 3 {
		t.Fatal("downgrade accepted")
	}
}
