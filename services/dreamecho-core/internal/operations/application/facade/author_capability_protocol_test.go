package facade

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/platform/wire"
)

// Constructed cryptographic protocol data only; no funding, DB authority,
// transport, provider execution or production acceptance is represented here.
func authorCapabilityConstructed(t *testing.T) AuthorCapabilityRequest {
	t.Helper()
	var original AuthorRuntimeRequest
	if e := json.Unmarshal([]byte(authorRuntimeConstructed), &original); e != nil {
		t.Fatal(e)
	}
	id := func(kind, n string) string { return "de_" + kind + "_" + strings.Repeat("0", 25) + n }
	h := "sha256:" + strings.Repeat("a", 64)
	now := time.Date(2026, 10, 31, 0, 1, 0, 0, time.UTC)
	model := func(n string) domain.CapabilityProcurementModel {
		return domain.CapabilityProcurementModel{LogicalModelKey: "model_" + n, ProviderIdentity: original.Authorization.ProviderIdentity, ProviderProfileKey: "profile_" + n, ProviderModelKey: "model-" + n, DeploymentID: id("deployment", n), DeploymentRevision: 1, ConfigurationHash: h, PhysicalBindingHash: h, UpperBoundMinor: 100, SupplierCurrency: "USD", MinorExponent: 2, OutputRightsEvidenceHash: h, ValidUntil: now.Add(time.Hour)}
	}
	plan := domain.CapabilityProcurementPlan{SchemaVersion: "2", QuoteID: id("perfquote", "1"), QuoteContentHash: h, OwnerScopeHash: original.Authorization.Anchor.OwnerScopeHash, InputHash: original.Authorization.Anchor.InputSource.ContentHash, Capability: "ugc_text", RequiredRole: "AUTHOR", PolicyHash: h, CircuitPolicy: domain.PerformanceRouteV1{Key: "author_text", Capability: domain.PerformanceUGCText, PrimaryModelKey: "model_1", BackupModelKeys: []string{"model_2"}, KnownFailureMaxAttempts: 2, FailureThreshold: 2, FailureWindowSeconds: 60, CooldownSeconds: 30, HalfOpenLeaseSeconds: 20, OperationDeadlineMs: 300000}, UserChargeUnits: "10", Pool: domain.CapabilityProcurementPool{Currency: "USD", MinorExponent: 2, UpperBoundMinor: 300, MaxUnknownLiabilityMinor: 200, NormalCallLimit: 2, ExtraCallLimit: 1, ExplicitBackupConsent: true, NoAdditionalUserCharge: true}, Models: []domain.CapabilityProcurementModel{model("1"), model("2")}, KnownFailureMaxAttempts: 2, DeadlineAt: now.Add(5 * time.Minute), ValidUntil: now.Add(time.Hour)}
	if e := plan.Validate(); e != nil {
		t.Fatal(e)
	}
	first := domain.AuthorCapabilityFirstDispatch{OperationID: original.Authorization.Anchor.OperationID, TaskID: original.Authorization.TaskID, AttemptID: original.Authorization.RoutingAttemptID, DispatchID: original.Authorization.DispatchAuthorizationID, ProviderCallID: original.Authorization.ProviderCallID, ProviderIdempotencyKey: original.Authorization.ProviderIdempotencyKey, ProviderIdentity: original.Authorization.ProviderIdentity, RequestHash: original.Authorization.RequestHash, AuthorizedAt: now.Add(-time.Second)}
	raw, _ := json.Marshal(original.Authorization)
	var a AuthorCapabilityAuthorization
	var e error
	if json.Unmarshal(raw, &a) != nil {
		t.Fatal("constructed authorization")
	}
	a.SchemaVersion = "2"
	a.Kind = "dreamecho.author_capability.text_consumption.v2"
	a.Audience = "dreamecho-author-capability-runtime"
	a.AdapterKey = AuthorCapabilityAdapterKey
	a.AdapterVersion = AuthorCapabilityAdapterVersion
	a.PlanHash, e = wire.CanonicalHash(mustPolicyJSON(plan))
	if e != nil || a.PlanHash == "" || a.PlanHash != jsonHash(plan) {
		t.Fatal("plan canonical hash mismatch", e)
	}
	a.BudgetVersion = a.PlanHash
	a.FirstDispatchHash, e = wire.CanonicalHash(mustPolicyJSON(first))
	if e != nil || a.FirstDispatchHash == "" || a.FirstDispatchHash != jsonHash(first) {
		t.Fatal("first dispatch canonical hash mismatch", e)
	}
	a.ModelIndex = 1
	a.AttemptNumber = 2
	a.BudgetKind = "extra"
	a.ProviderProfileKey = "profile_2"
	a.ProviderModelKey = "model-2"
	a.ProviderConfigurationHash = h
	a.DeploymentID = id("deployment", "2")
	a.DeploymentRevision = 1
	a.PhysicalBindingHash = h
	a.ClaimID = id("claim", "1")
	a.LeaseEpoch = 1
	a.RoutingAttemptID = id("routeattempt", "2")
	a.DispatchAuthorizationID = id("dispatch", "2")
	a.ProviderCallID = id("providercall", "2")
	a.ProviderIdempotencyKey = "author-capability-distinct-call-2"
	diag := &authorCapabilityDiagnostic{base: authorRuntimeTestValidator(t)}
	sealed, e := authorCapabilitySeal(diag, bytes.Repeat([]byte{0x41}, 32), original.Task, original.Context, a, plan, first)
	if e != nil {
		t.Fatalf("seal=%v definition=%s validation=%v", e, diag.definition, diag.err)
	}
	return sealed
}

func TestAuthorCapabilityProofBindsPoolFirstCallAndDistinctFollowOn(t *testing.T) {
	r := authorCapabilityConstructed(t)
	key := bytes.Repeat([]byte{0x41}, 32)
	if !authorCapabilityProofValid(key, r) {
		t.Fatal("constructed exact signature failed")
	}
	for _, mutate := range []func(*AuthorCapabilityRequest){
		func(x *AuthorCapabilityRequest) { x.ProcurementPlan.Pool.UpperBoundMinor++ },
		func(x *AuthorCapabilityRequest) { x.FirstDispatch.ProviderCallID = x.Authorization.ProviderCallID },
		func(x *AuthorCapabilityRequest) { x.Authorization.ClaimID = "de_claim_00000000000000000000000009" },
		func(x *AuthorCapabilityRequest) {
			x.Authorization.ProviderConfigurationHash = x.Authorization.ContextHash
		},
	} {
		changed := cloneAuthorCapabilityRequest(r)
		mutate(&changed)
		if authorCapabilityProofValid(key, changed) {
			t.Fatal("changed frozen authority accepted")
		}
	}
}

func TestAuthorCapabilityPermitDetachesBuffersAndConsumesOnlyOnce(t *testing.T) {
	r := authorCapabilityConstructed(t)
	p := &AuthorCapabilityPermit{request: cloneAuthorCapabilityRequest(r), owner: &AuthorCapabilityService{}}
	r.Context[0] = '!'
	got, e := p.Consume()
	if e != nil || !json.Valid(got.Context) {
		t.Fatal("permit did not own detached request", e)
	}
	if _, e = p.Consume(); e == nil {
		t.Fatal("second send permit consumed")
	}
}

func TestAuthorCapabilityDisabledConfigurationCannotBecomeReady(t *testing.T) {
	s, e := NewAuthorCapabilityService(AuthorCapabilityConfig{})
	if e != nil || s == nil {
		t.Fatal(e)
	}
	if _, e = NewAuthorCapabilityService(AuthorCapabilityConfig{Enabled: true}); e == nil {
		t.Fatal("missing real dependencies accepted")
	}
}

type authorCapabilityDiagnostic struct {
	base       CanonicalValidator
	definition string
	err        error
}

func (d *authorCapabilityDiagnostic) Validate(name string, raw []byte) error {
	d.definition = name
	d.err = d.base.Validate(name, raw)
	return d.err
}
