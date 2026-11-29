package facade

import (
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestVisualQuoteReconstructsCanonicalParentHash(t *testing.T) {
	// Pure reconstruction test: no provider, database or payment acceptance is
	// inferred from this fixture. The parent hash uses canonical JSON bytes.
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	h := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	p := domain.CapabilityProcurementPlan{
		SchemaVersion: "2", QuoteID: "de_perfquote_00000000000000000000000000", QuoteContentHash: h, OwnerScopeHash: h, InputHash: h,
		Capability: "ugc_image", RequiredRole: "AUTHOR", PolicyHash: h, UserChargeUnits: "1",
		CircuitPolicy: domain.PerformanceRouteV1{Key: "visual_route", Capability: domain.PerformanceUGCImage, PrimaryModelKey: "visual_model", BackupModelKeys: []string{}, KnownFailureMaxAttempts: 1, FailureThreshold: 2, FailureWindowSeconds: 60, CooldownSeconds: 30, HalfOpenLeaseSeconds: 15, OperationDeadlineMs: 60000},
		Pool: domain.CapabilityProcurementPool{Currency: "USD", MinorExponent: 2, UpperBoundMinor: 10, MaxUnknownLiabilityMinor: 10, NormalCallLimit: 1, NoAdditionalUserCharge: true},
		Models: []domain.CapabilityProcurementModel{{LogicalModelKey: "visual_model", ProviderIdentity: "visual_provider", ProviderProfileKey: "visual_profile", ProviderModelKey: "image-model", DeploymentID: "de_deployment_00000000000000000000000000", DeploymentRevision: 1, ConfigurationHash: h, PhysicalBindingHash: h, UpperBoundMinor: 10, SupplierCurrency: "USD", MinorExponent: 2, OutputRightsEvidenceHash: h, ValidUntil: now.Add(time.Hour)}},
		KnownFailureMaxAttempts: 1, DeadlineAt: now.Add(time.Minute), ValidUntil: now.Add(time.Hour),
	}
	if err := p.Validate(); err != nil { t.Fatal(err) }
	procurement, err := capabilityQuoteProcurement(p)
	if err != nil { t.Fatal(err) }
	var write commerce.PerformanceQuoteWrite
	write.Quote.Metadata.QuoteID = p.QuoteID
	write.Quote.Metadata.IssuedAt = now.Format(time.RFC3339Nano)
	write.Quote.Metadata.ExpiresAt = now.Add(time.Minute).Format(time.RFC3339Nano)
	terms := &write.Quote.Terms
	terms.SchemaVersion, terms.Procurement = "2", procurement
	terms.OwnerScopeHash, terms.Task.InputHash = h, h
	terms.Task.Selection.Capability = p.Capability
	terms.Price.ChargeUnits = 1
	expected, err := canonicalHash(mustPolicyJSON(terms))
	if err != nil { t.Fatal(err) }
	write.Quote.Metadata.ContentHash = expected
	approval := commerce.ApprovedPerformanceQuote{Procurement: procurement}
	approval.SourcePolicy.ContentHash = h
	rebuilt, err := visualPlanFromQuote(write, approval)
	if err != nil || rebuilt.QuoteContentHash != expected || rebuilt.UserChargeUnits != "1" {
		t.Fatalf("canonical parent could not be reconstructed: %v", err)
	}
	write.Quote.Metadata.ContentHash = jsonHash(mustPolicyJSON(terms))
	if _, err := visualPlanFromQuote(write, approval); err == nil {
		t.Fatal("accepted a hash of the base64-encoded JSON bytes")
	}
}
