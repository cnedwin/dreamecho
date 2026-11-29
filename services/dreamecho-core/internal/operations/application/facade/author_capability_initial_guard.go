package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
	"reflect"
)

// The old one-model initial protocol remains valid. A multi-model description
// is accepted only from actual admitted typed parent procurement. This helper
// never chooses a backup or permits a second old-protocol dispatch.
func (s *PerformanceRoutingService) authorCapabilityInitialAllowed(ctx context.Context, a domain.RoutingOriginalAuthority, r domain.RoutingAdmissionRequest) bool {
	if len(r.FrozenSelection.OrderedModels) == 1 {
		return true
	}
	if s == nil || !s.authorRuntime || len(r.FrozenSelection.OrderedModels) < 1 || len(r.FrozenSelection.OrderedModels) > 3 {
		return false
	}
	v, e := s.config.Commerce.ReadWorkerCurrent(ctx, routingTerminalActor(a), a.Anchor.OperationID)
	if e != nil || v.Terminal != nil || v.Admission.Approved.Source.Procurement == nil || v.Admission.Approved.Source.Procurement.Capability == nil {
		return false
	}
	p := v.Admission.Approved.Source.Procurement.Capability
	if p.Kind != "capability_execution" || p.SchemaVersion != "2" || p.RequiredRole != "AUTHOR" || p.OwnerScopeHash != a.Anchor.OwnerScopeHash || p.InputHash != r.FrozenSelection.InputHash || p.Capability != string(r.FrozenSelection.Capability) || len(p.Models) < 1 || len(p.Models) > len(r.FrozenSelection.OrderedModels) || !jsonEqual(mustPolicyJSON(p.CircuitPolicy), mustPolicyJSON(r.FrozenSelection.Route)) {
		return false
	}
	for i, m := range p.Models {
		actual := r.FrozenSelection.OrderedModels[i]
		d := actual.Deployment.Deployment
		if m.LogicalModelKey != actual.Model.Key || m.ProviderProfileKey != actual.Model.ProviderProfileKey || m.ProviderModelKey != actual.Model.ProviderModelKey || m.DeploymentID != string(d.Reference.DeploymentID) || m.DeploymentRevision != d.Reference.Revision || m.ConfigurationHash != d.Reference.ConfigurationHash || m.PhysicalBindingHash != d.PhysicalBindingHash {
			return false
		}
	}
	return true
}

func authorCapabilityRoutingConfigurationKind(kind, key, handler, recipe string) bool {
	if kind == "dreamecho.author.execution.local_configuration.v1" {
		return true
	}
	d := AuthorCapabilityProjectionDescription()
	return kind == "dreamecho.author.capability.projection_configuration.v2" && key == d.HandlerKey && handler == d.HandlerVersion && recipe == d.RecipeVersion
}

// authorCapabilityInitialSelectionAllowed gates the initial V1 dispatch after
// health selection. V1 persists the first procurement model; fallback belongs
// exclusively to the separately authorized capability protocol.
func (s *PerformanceRoutingService) authorCapabilityInitialSelectionAllowed(ctx context.Context, a domain.RoutingOriginalAuthority, r domain.RoutingAdmissionRequest, selected domain.RoutingRouteModel) bool {
	if s == nil || !s.authorRuntime || s.config.Commerce == nil || len(r.FrozenSelection.OrderedModels) < 1 || r.BudgetKind != "normal" || r.PriorAttempt != nil || r.PriorExecutionEvidence != nil || !reflect.DeepEqual(selected, r.FrozenSelection.OrderedModels[0]) {
		return false
	}
	v, err := s.config.Commerce.ReadWorkerCurrent(ctx, routingTerminalActor(a), a.Anchor.OperationID)
	if err != nil || v.Terminal != nil {
		return false
	}
	proc := v.Admission.Approved.Source.Procurement
	if proc == nil {
		return len(r.FrozenSelection.OrderedModels) == 1
	}
	p := proc.Capability
	if p == nil || proc.ActorCast != nil || p.Kind != "capability_execution" || p.SchemaVersion != "2" || p.RequiredRole != "AUTHOR" || p.OwnerScopeHash == "" || p.OwnerScopeHash != a.Anchor.OwnerScopeHash || p.InputHash == "" || p.InputHash != r.FrozenSelection.InputHash || p.Capability == "" || p.Capability != string(r.FrozenSelection.Capability) || p.PolicyHash == "" || p.PolicyHash != r.FrozenSelection.SourcePolicy.ContentHash || len(p.Models) < 1 || len(p.Models) > len(r.FrozenSelection.OrderedModels) || !jsonEqual(mustPolicyJSON(p.CircuitPolicy), mustPolicyJSON(r.FrozenSelection.Route)) {
		return false
	}
	// Validate terms against the original admitted quote identity and charge.
	var plan domain.CapabilityProcurementPlan
	if json.Unmarshal(mustPolicyJSON(p), &plan) != nil {
		return false
	}
	plan.QuoteID = v.Admission.Write.Admission.Body.Quote.Metadata.QuoteID
	plan.QuoteContentHash = v.Admission.Write.Admission.Body.Quote.Metadata.ContentHash
	plan.UserChargeUnits = v.Admission.Write.Admission.Body.Quote.Terms.Price.ChargeUnits.String()
	if plan.Validate() != nil {
		return false
	}
	m, d := p.Models[0], selected.Deployment.Deployment
	return m.LogicalModelKey != "" && m.LogicalModelKey == selected.Model.Key && m.ProviderProfileKey != "" && m.ProviderProfileKey == selected.Model.ProviderProfileKey && m.ProviderProfileKey == d.ProviderProfileKey && m.ProviderModelKey != "" && m.ProviderModelKey == selected.Model.ProviderModelKey && m.ProviderModelKey == d.ProviderModelKey && m.DeploymentID != "" && m.DeploymentID == string(d.Reference.DeploymentID) && m.DeploymentRevision > 0 && m.DeploymentRevision == d.Reference.Revision && m.ConfigurationHash != "" && m.ConfigurationHash == d.Reference.ConfigurationHash && m.PhysicalBindingHash != "" && m.PhysicalBindingHash == d.PhysicalBindingHash
}
