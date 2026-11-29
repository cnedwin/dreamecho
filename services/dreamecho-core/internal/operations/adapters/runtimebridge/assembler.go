// Package runtimebridge is the isolated Runtime adapter. Every request requires
// an acknowledged durable consumption permit; it has no business database handle.
package runtimebridge

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"sort"
	"strings"
	"time"
)

var ErrBoundary = errors.New("Runtime boundary rejected execution")
var ErrUnknown = errors.New("Runtime outcome requires original-identity reconciliation")

type StepInput struct {
	Context                                                                memory.CompiledContext
	Input                                                                  memory.SourceContent
	IntentJSON                                                             []byte
	ProviderIdentity, ProviderIdempotencyKey, CostUpperBound, CostCurrency string
	Lifetime                                                               time.Duration
	TextMaxOutputTokens                                                    uint64
}
type Assembler struct {
	validator *wire.Validator
	key       []byte
	context   map[string]any
	working   map[string]any
	manifest  memory.SourceManifest
	input     StepInput
}

func marshal(v any) []byte { b, _ := json.Marshal(v); return b }
func hash(v any) string    { h, _ := wire.CanonicalHash(marshal(v)); return h }
func equal(a, b any) bool  { return hash(a) == hash(b) }
func rawObject(raw []byte) (map[string]any, error) {
	var value map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&value) != nil {
		return nil, ErrBoundary
	}
	return value, nil
}
func canonicalBytes(value any) ([]byte, error) {
	b, e := jsoncanonicalizer.Transform(marshal(value))
	if e != nil {
		return nil, ErrBoundary
	}
	return b, nil
}

// NewAssembler snapshots Core-produced inputs. Runtime cannot enlarge these
// projections; the current working input remains outside committed memories.
func NewAssembler(v *wire.Validator, key []byte, input StepInput) (*Assembler, error) {
	if v == nil || len(key) < 32 || input.Lifetime <= 0 || input.Lifetime > 2*time.Minute || input.TextMaxOutputTokens > 32768 || v.Validate("#/$defs/ContextPack", input.Context.JSON) != nil || v.Validate("#/$defs/PlayerIntent", input.IntentJSON) != nil {
		return nil, ErrBoundary
	}
	context, e := rawObject(input.Context.JSON)
	if e != nil {
		return nil, e
	}
	intent, e := rawObject(input.IntentJSON)
	if e != nil {
		return nil, e
	}
	receipt, _ := context["contextReceipt"].(map[string]any)
	if context["role"] != "actor" || receipt["contextHash"] != input.Context.ContextHash || input.Input.Ref.ContentHash != hash(intent) || input.Input.Text == "" {
		return nil, ErrBoundary
	}
	if actual, e := wire.CanonicalHash([]byte(input.Input.Text)); e != nil || actual != hash(intent) {
		return nil, ErrBoundary
	}
	clone, e := rawObject(input.Context.JSON)
	if e != nil {
		return nil, e
	}
	delete(clone["contextReceipt"].(map[string]any), "contextHash")
	if hash(clone) != input.Context.ContextHash {
		return nil, ErrBoundary
	}
	if !equal(context["sourceManifest"], input.Context.SourceManifest) || !equal(receipt["sourceManifest"], input.Context.SourceManifest) || !equal(context["governanceRevision"], input.Context.Governance.Revision) {
		return nil, ErrBoundary
	}
	expectedManifestHash := hash(struct {
		Sources    []memory.SourceRef        `json:"sources"`
		Governance memory.GovernanceRevision `json:"governanceRevision"`
	}{input.Context.SourceManifest.Sources, input.Context.SourceManifest.GovernanceRevision})
	if expectedManifestHash != input.Context.SourceManifest.ManifestHash {
		return nil, ErrBoundary
	}
	sources := map[string]memory.SourceRef{}
	for _, ref := range input.Context.SourceManifest.Sources {
		if _, ok := sources[ref.SourceID]; ok {
			return nil, ErrBoundary
		}
		sources[ref.SourceID] = ref
	}
	if old, exists := sources[input.Input.Ref.SourceID]; exists && old != input.Input.Ref {
		return nil, ErrBoundary
	}
	sources[input.Input.Ref.SourceID] = input.Input.Ref
	combined := memory.SourceManifest{Sources: make([]memory.SourceRef, 0, len(sources)), GovernanceRevision: input.Context.Governance.Revision}
	for _, ref := range sources {
		combined.Sources = append(combined.Sources, ref)
	}
	sort.Slice(combined.Sources, func(i, j int) bool { return combined.Sources[i].SourceID < combined.Sources[j].SourceID })
	combined.ManifestHash = hash(struct {
		Sources    []memory.SourceRef        `json:"sources"`
		Governance memory.GovernanceRevision `json:"governanceRevision"`
	}{combined.Sources, combined.GovernanceRevision})
	working := map[string]any{"turnId": context["turnId"], "source": input.Input.Ref, "intent": intent, "readScope": context["readScope"], "outputAudience": context["outputAudience"]}
	if v.Validate("#/$defs/WorkingTurnIntent", marshal(working)) != nil || v.Validate("#/$defs/SourceManifest", marshal(combined)) != nil {
		return nil, ErrBoundary
	}
	input.Context.JSON = nil
	input.IntentJSON = nil
	input.Input.Text = "" // Retain a single detached governed snapshot.
	return &Assembler{v, append([]byte(nil), key...), context, working, combined, input}, nil
}

// Bind fills governance/source certificates from the actual trusted projection.
func (a *Assembler) Bind(c core.DispatchCommand) core.DispatchCommand {
	projection := a.context["readScope"].(map[string]any)["scope"].(map[string]any)
	c.ProjectionScope = core.Scope{TenantID: projection["tenantId"].(string), InstanceID: projection["instanceId"].(string), BranchID: projection["branchId"].(string)}
	c.ProjectionPrincipalID = ""
	if principal, ok := a.context["outputAudience"].(map[string]any)["principalId"].(string); ok {
		c.ProjectionPrincipalID = principal
	}
	c.ContextHash = a.input.Context.ContextHash
	c.WorkingInputSourceID = a.input.Input.Ref.SourceID
	c.ManifestHash = a.manifest.ManifestHash
	c.GovernanceRevision = a.manifest.GovernanceRevision
	c.Sources = append([]memory.SourceRef(nil), a.manifest.Sources...)
	return c
}
func (a *Assembler) Manifest() memory.SourceManifest {
	m := a.manifest
	m.Sources = append([]memory.SourceRef(nil), m.Sources...)
	return m
}
func (a *Assembler) Build(c core.DispatchCommand, budget core.DispatchBudget, now time.Time) (string, []byte, error) {
	if a == nil || a.validator == nil || c.Identity.TurnID != a.context["turnId"] || c.Identity.RunID != a.context["runId"] || c.ContextHash != a.input.Context.ContextHash || c.ManifestHash != a.manifest.ManifestHash || c.GovernanceRevision != a.manifest.GovernanceRevision || !equal(c.Sources, a.manifest.Sources) || now.IsZero() {
		return "", nil, ErrBoundary
	}
	bound := a.Bind(c)
	if c.ProjectionScope.TenantID != bound.ProjectionScope.TenantID || c.ProjectionScope.InstanceID != bound.ProjectionScope.InstanceID || c.ProjectionScope.BranchID != bound.ProjectionScope.BranchID || c.ProjectionPrincipalID != bound.ProjectionPrincipalID || c.WorkingInputSourceID != bound.WorkingInputSourceID {
		return "", nil, ErrBoundary
	}
	world := a.context["worldPerception"].(map[string]any)
	if !equal(world["worldRevision"], c.ExpectedRevision) || budget.NormalUsed > 4 || budget.ExtraUsed > 1 {
		return "", nil, ErrBoundary
	}
	now = now.UTC()
	expires := now.Add(a.input.Lifetime).Format(time.RFC3339Nano)
	budgetVersion := a.context["contextReceipt"].(map[string]any)["budgetVersion"]
	pool := "normal"
	if c.BudgetKind == "EXTRA" {
		pool = "shared_extra"
	}
	dispatch := map[string]any{"dispatchAuthorizationId": c.DispatchID, "providerCallId": c.ProviderCallID, "turnId": c.Identity.TurnID, "runId": c.Identity.RunID, "stepId": c.StepID, "planRevision": c.PlanRevision, "callAttempt": c.CallAttempt, "routeSnapshotHash": c.RouteHash, "providerIdentity": a.input.ProviderIdentity, "providerIdempotencyKey": a.input.ProviderIdempotencyKey, "budget": map[string]any{"budgetVersion": budgetVersion, "normalLimit": 4, "normalUsed": budget.NormalUsed, "extraLimit": 1, "extraUsed": budget.ExtraUsed, "callOrdinal": budget.NormalUsed + budget.ExtraUsed, "pool": pool, "costUpperBound": a.input.CostUpperBound, "costCurrency": a.input.CostCurrency}, "executionFence": c.Fence, "authorityGeneration": c.AuthorityGeneration, "readScope": a.context["readScope"], "outputAudience": a.context["outputAudience"], "sourceManifest": a.manifest, "governanceRevision": a.manifest.GovernanceRevision}
	if a.input.TextMaxOutputTokens > 0 {
		dispatch["budget"].(map[string]any)["maxOutputTokens"] = a.input.TextMaxOutputTokens
	}
	requestHash := hash(map[string]any{"contextPack": a.context, "dispatch": dispatch, "currentWorkingIntent": a.working, "executionSourceManifest": a.manifest})
	dispatch["requestHash"] = requestHash
	dispatch["status"] = "sent"
	dispatch["authorizedAt"] = now.Format(time.RFC3339Nano)
	dispatch["expiresAt"] = expires
	dispatch["sendBoundary"] = map[string]any{"consumptionOperationId": c.ConsumptionOperationID, "consumedAt": now.Format(time.RFC3339Nano), "consumedAuthorityGeneration": c.AuthorityGeneration, "consumedFence": c.Fence, "consumptionProofHash": "sha256:" + strings.Repeat("0", 64)}
	grants := make([]any, 0, 2)
	for _, action := range []string{"context.read", "proposal.submit"} {
		grant := map[string]any{"capabilityId": derivedID("capability", c.DispatchID+":"+action), "audience": "dreamecho-agent-runtime", "runId": c.Identity.RunID, "turnId": c.Identity.TurnID, "agentRole": "actor", "action": action, "issuedAt": now.Format(time.RFC3339Nano), "expiresAt": expires, "executionFence": c.Fence, "authorityGeneration": c.AuthorityGeneration, "sourceVersion": a.manifest.ManifestHash, "budgetVersion": budgetVersion}
		canonical, e := canonicalBytes(grant)
		if e != nil {
			return "", nil, e
		}
		mac := hmac.New(sha256.New, a.key)
		_, _ = mac.Write(canonical)
		grant["proof"] = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
		grants = append(grants, grant)
	}
	step := map[string]any{"contextPack": a.context, "currentWorkingIntent": a.working, "executionSourceManifest": a.manifest, "capabilityGrants": grants, "sentDispatch": dispatch, "expectedWorldRevision": c.ExpectedRevision}
	request := map[string]any{"schemaVersion": "1", "steps": []any{step}}
	if a.validator.Validate("#/$defs/RuntimeExecutionRequest", marshal(request)) != nil {
		return "", nil, ErrBoundary
	}
	return requestHash, marshal(request), nil
}
func (a *Assembler) Seal(draft []byte, consumedAt time.Time) ([]byte, error) {
	if a == nil || a.validator == nil || consumedAt.IsZero() || a.validator.Validate("#/$defs/RuntimeExecutionRequest", draft) != nil {
		return nil, ErrBoundary
	}
	body, e := rawObject(draft)
	if e != nil {
		return nil, e
	}
	steps, ok := body["steps"].([]any)
	if !ok || len(steps) != 1 {
		return nil, ErrBoundary
	}
	step := steps[0].(map[string]any)
	dispatch := step["sentDispatch"].(map[string]any)
	boundary := dispatch["sendBoundary"].(map[string]any)
	boundary["consumedAt"] = consumedAt.UTC().Format(time.RFC3339Nano)
	delete(boundary, "consumptionProofHash")
	encoded, e := canonicalBytes(dispatch)
	if e != nil {
		return nil, e
	}
	mac := hmac.New(sha256.New, a.key)
	_, _ = mac.Write(encoded)
	boundary["consumptionProofHash"] = "sha256:" + hex.EncodeToString(mac.Sum(nil))
	raw := marshal(body)
	if a.validator.Validate("#/$defs/RuntimeExecutionRequest", raw) != nil {
		return nil, ErrBoundary
	}
	return raw, nil
}

func derivedID(kind, seed string) string {
	sum := sha256.Sum256([]byte(seed))
	alphabet := base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding)
	return "de_" + kind + "_" + alphabet.EncodeToString(sum[:16])
}
