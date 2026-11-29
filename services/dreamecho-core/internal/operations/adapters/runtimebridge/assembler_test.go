package runtimebridge

import (
	"crypto/hmac"
	"crypto/sha256"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func assemblerFixture(t *testing.T) (*wire.Validator, StepInput, core.DispatchCommand) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	raw, e := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := wire.NewValidator(raw)
	if e != nil {
		t.Fatal(e)
	}
	raw, e = os.ReadFile(filepath.Join(root, "contracts/examples/accepted/PublicActorContextPack.json"))
	if e != nil {
		t.Fatal(e)
	}
	ctx, e := rawObject(raw)
	if e != nil {
		t.Fatal(e)
	}
	ctx["readScope"].(map[string]any)["permissions"] = []string{"metadata.read", "generation.use"}
	m := memory.SourceManifest{Sources: []memory.SourceRef{}}
	m.ManifestHash = hash(struct {
		Sources    []memory.SourceRef        `json:"sources"`
		Governance memory.GovernanceRevision `json:"governanceRevision"`
	}{m.Sources, m.GovernanceRevision})
	ctx["sourceManifest"] = m
	receipt := ctx["contextReceipt"].(map[string]any)
	receipt["sourceManifest"] = m
	delete(receipt, "contextHash")
	contextHash := hash(ctx)
	receipt["contextHash"] = contextHash
	intent := []byte(`{"type":"say","text":"hello"}`)
	intentHash, _ := wire.CanonicalHash(intent)
	input := StepInput{Context: memory.CompiledContext{JSON: marshal(ctx), ContextHash: contextHash, SourceManifest: m}, Input: memory.SourceContent{Ref: memory.SourceRef{SourceID: "de_source_" + strings.Repeat("0", 26), SourceRevision: 1, ContentHash: intentHash}, Kind: "message", Text: string(intent)}, IntentJSON: intent, ProviderIdentity: "deterministic-fixture:test-only", ProviderIdempotencyKey: strings.Repeat("p", 32), CostUpperBound: "0", CostCurrency: "USD", Lifetime: time.Minute}
	command := core.DispatchCommand{Identity: core.Identity{TurnID: ctx["turnId"].(string), RunID: ctx["runId"].(string)}, DispatchID: "de_dispatch_" + strings.Repeat("0", 26), ProviderCallID: "de_providercall_" + strings.Repeat("0", 26), StepID: "de_step_" + strings.Repeat("0", 26), ConsumptionOperationID: "de_operation_" + strings.Repeat("0", 26), PlanRevision: 1, CallAttempt: 1, Fence: 1, AuthorityGeneration: 1, RouteHash: "sha256:" + strings.Repeat("a", 64), BudgetKind: "NORMAL"}
	return v, input, command
}
func TestAssemblerSignsExactDetachedInputAndConsumptionBoundary(t *testing.T) {
	v, input, command := assemblerFixture(t)
	key := []byte(strings.Repeat("k", 32))
	a, e := NewAssembler(v, key, input)
	if e != nil {
		t.Fatal(e)
	}
	key[0] = 'x'
	for n := range input.Context.JSON {
		input.Context.JSON[n] = 'x'
	} // Caller cannot mutate authorization snapshot.
	command = a.Bind(command)
	bound := a.Bind(command)
	bound.Sources[0].SourceID = "changed"
	if a.Bind(command).Sources[0].SourceID == "changed" {
		t.Fatal("source slice alias")
	}
	now := time.Now().UTC()
	requestHash, draft, e := a.Build(command, core.DispatchBudget{NormalUsed: 1}, now)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := a.Seal(draft, now.Add(time.Millisecond))
	if e != nil {
		t.Fatal(e)
	}
	if v.Validate("#/$defs/RuntimeExecutionRequest", raw) != nil {
		t.Fatal("invalid signed request")
	}
	body, e := rawObject(raw)
	if e != nil {
		t.Fatal(e)
	}
	step := body["steps"].([]any)[0].(map[string]any)
	dispatch := step["sentDispatch"].(map[string]any)
	boundary := dispatch["sendBoundary"].(map[string]any)
	proof := boundary["consumptionProofHash"].(string)
	delete(boundary, "consumptionProofHash")
	encoded, e := canonicalBytes(dispatch)
	if e != nil {
		t.Fatal(e)
	}
	mac := hmac.New(sha256.New, []byte(strings.Repeat("k", 32)))
	_, _ = mac.Write(encoded)
	if proof != "sha256:"+hex.EncodeToString(mac.Sum(nil)) {
		t.Fatal("dispatch HMAC mismatch")
	}
	for _, value := range step["capabilityGrants"].([]any) {
		grant := value.(map[string]any)
		proof := grant["proof"].(string)
		delete(grant, "proof")
		encoded, _ := canonicalBytes(grant)
		mac := hmac.New(sha256.New, []byte(strings.Repeat("k", 32)))
		_, _ = mac.Write(encoded)
		if proof != base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) {
			t.Fatal("grant HMAC mismatch")
		}
	}
	for _, field := range []string{"requestHash", "status", "authorizedAt", "expiresAt", "sendBoundary"} {
		delete(dispatch, field)
	}
	if hash(map[string]any{"contextPack": step["contextPack"], "dispatch": dispatch, "currentWorkingIntent": step["currentWorkingIntent"], "executionSourceManifest": step["executionSourceManifest"]}) != requestHash {
		t.Fatal("request omitted/changed signed field")
	}
}
func TestAssemblerRejectsChangedIntentContextAndUnknownDraft(t *testing.T) {
	for _, kind := range []string{"short-key", "intent", "context", "manifest"} {
		t.Run(kind, func(t *testing.T) {
			v, input, _ := assemblerFixture(t)
			key := []byte(strings.Repeat("k", 32))
			switch kind {
			case "short-key":
				key = key[:31]
			case "intent":
				input.IntentJSON = []byte(`{"type":"say","text":"substituted"}`)
			case "context":
				input.Context.ContextHash = "sha256:" + strings.Repeat("f", 64)
			case "manifest":
				input.Context.SourceManifest.ManifestHash = "sha256:" + strings.Repeat("f", 64)
			}
			if _, e := NewAssembler(v, key, input); e == nil {
				t.Fatal("changed admission accepted")
			}
		})
	}
	v, input, c := assemblerFixture(t)
	a, e := NewAssembler(v, []byte(strings.Repeat("k", 32)), input)
	if e != nil {
		t.Fatal(e)
	}
	c = a.Bind(c)
	c.Identity.RunID = "de_run_" + strings.Repeat("1", 26)
	if _, _, e = a.Build(c, core.DispatchBudget{NormalUsed: 1}, time.Now()); e == nil {
		t.Fatal("crossrun build admitted")
	}
	for _, bad := range []string{`{}`, `{"schemaVersion":"1","steps":[true]}`, `{"schemaVersion":"1","steps":null}`} {
		if _, e = a.Seal([]byte(bad), time.Now()); e == nil {
			t.Fatal("malformed draft sealed")
		}
	}
}
func TestClientConfigurationDefaultsToAuthenticatedTLSAndNoRedirectTrust(t *testing.T) {
	v, _, _ := assemblerFixture(t)
	for _, config := range []ClientConfig{
		{Endpoint: "http://127.0.0.1:9090" + runtimePath, ServiceBearer: strings.Repeat("b", 32), Timeout: time.Second},
		{Endpoint: "https://127.0.0.1:9090" + runtimePath, ServiceBearer: strings.Repeat("b", 32), Timeout: time.Second},
		{Endpoint: "http://localhost:9090" + runtimePath, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: time.Second},
		{Endpoint: "http://127.0.0.1:9090" + runtimePath + "?secret=bad", ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: time.Second},
		{Endpoint: "http://127.0.0.1:9090" + runtimePath, ServiceBearer: "short", DevelopmentLoopback: true, Timeout: time.Second},
	} {
		if client, e := NewClient(config, v); e == nil || client != nil {
			t.Fatal("unsafe Runtime client configuration admitted")
		}
	}
	client, e := NewClient(ClientConfig{Endpoint: "http://127.0.0.1:9090" + runtimePath, ServiceBearer: strings.Repeat("b", 32), DevelopmentLoopback: true, Timeout: time.Second}, v)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	if client.http.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("environment proxy can receive Runtime secrets")
	}
}
