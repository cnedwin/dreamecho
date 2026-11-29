package facade

import (
	"context"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
)

func TestAuthorCapabilityInitialSelectionConsentAndBinding(t *testing.T) {
	plan := authorCapabilityConstructed(t).ProcurementPlan
	proc, err := capabilityQuoteProcurement(plan)
	if err != nil {
		t.Fatal(err)
	}
	var r domain.RoutingAdmissionRequest
	r.BudgetKind = "normal"
	r.FrozenSelection.InputHash = plan.InputHash
	r.FrozenSelection.Capability = domain.RoutingAuthorCapability(plan.Capability)
	r.FrozenSelection.SourcePolicy.ContentHash = plan.PolicyHash
	r.FrozenSelection.Route = plan.CircuitPolicy
	for _, m := range plan.Models {
		var item domain.RoutingRouteModel
		item.Model.Key, item.Model.ProviderProfileKey, item.Model.ProviderModelKey = m.LogicalModelKey, m.ProviderProfileKey, m.ProviderModelKey
		d := &item.Deployment.Deployment
		d.ProviderProfileKey, d.ProviderModelKey = m.ProviderProfileKey, m.ProviderModelKey
		d.Reference.DeploymentID, d.Reference.Revision, d.Reference.ConfigurationHash = domain.RoutingDeploymentID(m.DeploymentID), m.DeploymentRevision, m.ConfigurationHash
		d.PhysicalBindingHash = m.PhysicalBindingHash
		r.FrozenSelection.OrderedModels = append(r.FrozenSelection.OrderedModels, item)
	}
	var a domain.RoutingOriginalAuthority
	a.Anchor.OwnerScopeHash = plan.OwnerScopeHash
	reader := &routingServiceCommerce{}
	reader.value.Admission.Write.Admission.Body.Quote.Metadata.QuoteID = plan.QuoteID
	reader.value.Admission.Write.Admission.Body.Quote.Metadata.ContentHash = plan.QuoteContentHash
	reader.value.Admission.Approved.Source.Procurement = proc
	s := &PerformanceRoutingService{authorRuntime: true, config: PerformanceRoutingServiceConfig{Commerce: reader}}
	selected := r.FrozenSelection.OrderedModels[0]
	check := func(want bool) {
		t.Helper()
		if got := s.authorCapabilityInitialSelectionAllowed(context.Background(), a, r, selected); got != want {
			t.Fatalf("selection allowed = %v, want %v", got, want)
		}
	}
	check(true)
	// The first candidate is unavailable: routing picked the second despite
	// either consent setting. V1 must never dispatch that selection.
	selected = r.FrozenSelection.OrderedModels[1]
	check(false)
	proc.Capability.Pool.ExplicitBackupConsent = false
	check(false)
	selected = r.FrozenSelection.OrderedModels[0]
	check(false) // inconsistent pool/model list is malformed
	proc.Capability.Pool.ExplicitBackupConsent = true
	proc.Capability.Models[0].PhysicalBindingHash = "different"
	check(false)
	proc.Capability.Models[0].PhysicalBindingHash = plan.Models[0].PhysicalBindingHash
	proc.Capability.OwnerScopeHash = "different"
	check(false)
	proc.Capability.OwnerScopeHash = plan.OwnerScopeHash
	proc.Capability.CircuitPolicy.PrimaryModelKey = "different"
	check(false)
	proc.Capability.CircuitPolicy.PrimaryModelKey = plan.CircuitPolicy.PrimaryModelKey
	proc.Capability.Kind = "different"
	check(false)
	reader.value.Admission.Approved.Source.Procurement = nil
	check(false)
	r.FrozenSelection.OrderedModels = r.FrozenSelection.OrderedModels[:1]
	check(true)
	selected.Deployment.Deployment.PhysicalBindingHash = "tampered"
	check(false)
}
