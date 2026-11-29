package domain

import (
	"strings"
	"testing"
	"time"
)

func procurementFixture() (CapabilityProcurementPlan, string, time.Time) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	digest := "sha256:" + strings.Repeat("a", 64)
	id := func(k, n string) string { return "de_" + k + "_" + strings.Repeat("0", 25) + n }
	model := func(n string, cost uint64) CapabilityProcurementModel {
		return CapabilityProcurementModel{LogicalModelKey: "model_" + n, ProviderIdentity: "fixture-only", ProviderProfileKey: "profile_" + n, ProviderModelKey: "fixture/model-" + n, DeploymentID: id("deployment", n), DeploymentRevision: 1, ConfigurationHash: digest, PhysicalBindingHash: digest, UpperBoundMinor: cost, SupplierCurrency: "USD", MinorExponent: 2, OutputRightsEvidenceHash: digest, ValidUntil: now.Add(time.Hour)}
	}
	return CapabilityProcurementPlan{SchemaVersion: "2", QuoteID: id("perfquote", "1"), QuoteContentHash: digest, OwnerScopeHash: digest, InputHash: digest, Capability: "ugc_image", RequiredRole: "AUTHOR", PolicyHash: digest, CircuitPolicy: PerformanceRouteV1{Key: "fixture_image", Capability: PerformanceUGCImage, PrimaryModelKey: "model_1", BackupModelKeys: []string{"model_2"}, KnownFailureMaxAttempts: 2, FailureThreshold: 2, FailureWindowSeconds: 60, CooldownSeconds: 30, HalfOpenLeaseSeconds: 20, OperationDeadlineMs: 300000}, UserChargeUnits: "10", Pool: CapabilityProcurementPool{Currency: "USD", MinorExponent: 2, UpperBoundMinor: 300, MaxUnknownLiabilityMinor: 300, NormalCallLimit: 2, ExtraCallLimit: 1, ExplicitBackupConsent: true, NoAdditionalUserCharge: true}, Models: []CapabilityProcurementModel{model("1", 100), model("2", 150)}, KnownFailureMaxAttempts: 2, DeadlineAt: now.Add(5 * time.Minute), ValidUntil: now.Add(time.Hour)}, digest, now
}
func procurementUnknown(hash string, now time.Time) CapabilityAttemptHistory {
	id := func(k string) string { return "de_" + k + "_" + strings.Repeat("0", 25) + "1" }
	return CapabilityAttemptHistory{AttemptID: id("routeattempt"), DispatchID: id("dispatch"), ProviderCallID: id("providercall"), ProviderIdempotencyKey: "fixture-provider-key-1", RequestHash: hash, PlanHash: hash, ModelIndex: 0, BudgetKind: "normal", Execution: "unknown", OutputState: "none", EvidenceHash: hash, UpperBoundMinor: 100, ConsumedAt: now.Add(-time.Second), RecordedAt: now}
}
func TestCapabilityUnknownRequiresExtraConsentAndRetainsLiability(t *testing.T) {
	p, h, now := procurementFixture()
	prior := procurementUnknown(h, now)
	decision, e := DecideCapabilityProcurement(p, h, []CapabilityAttemptHistory{prior}, now)
	if e != nil || decision.ModelIndex != 1 || decision.BudgetKind != "extra" || decision.RetainedUnknownLiabilityMinor != 100 || decision.ReservedSupplierUpperBoundMinor != 250 {
		t.Fatalf("unknown liability was not retained: %#v %v", decision, e)
	}
	p.Pool.ExtraCallLimit = 0
	if _, e = DecideCapabilityProcurement(p, h, []CapabilityAttemptHistory{prior}, now); e == nil {
		t.Fatal("unknown generated a backup without extra authorization")
	}
}
func TestCapabilityUnknownPoolCannotUnderflow(t *testing.T) {
	p, h, now := procurementFixture()
	p.Pool.MaxUnknownLiabilityMinor = 200
	if _, e := DecideCapabilityProcurement(p, h, []CapabilityAttemptHistory{procurementUnknown(h, now)}, now); e == nil {
		t.Fatal("new possible uncertainty exceeded the frozen unknown pool")
	}
}
func TestCapabilityTimeoutCannotBecomeKnownNegative(t *testing.T) {
	p, h, now := procurementFixture()
	prior := procurementUnknown(h, now)
	prior.Execution = "not_sent"
	if _, e := DecideCapabilityProcurement(p, h, []CapabilityAttemptHistory{prior}, now); e == nil {
		t.Fatal("an observed timeout was accepted without independent exclusion evidence")
	}
	prior.Execution = "complete"
	prior.OutputState = "complete"
	if _, e := DecideCapabilityProcurement(p, h, []CapabilityAttemptHistory{prior}, now); e == nil {
		t.Fatal("complete output authorized another procurement")
	}
}
