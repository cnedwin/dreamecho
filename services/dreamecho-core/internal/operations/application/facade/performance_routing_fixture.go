package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// This development protocol describes deterministic fixture observations only.
// Its presence never authorizes sending, customer settlement or local compute.
type DevelopmentRoutingFixtureFactory struct{}

func NewDevelopmentRoutingFixtureFactory() *DevelopmentRoutingFixtureFactory {
	return &DevelopmentRoutingFixtureFactory{}
}
func (*DevelopmentRoutingFixtureFactory) Describe() domain.RoutingFixtureAdapterDescriptor {
	return domain.RoutingFixtureAdapterDescriptor{AdapterKey: "dreamecho_routing_protocol_fixture_v1", AdapterVersion: "sha256:9c0adc5f4a3666910cecb3ab26be47cf3040fc8a1f5c6bbfd6456adf88f5e6f9"}
}
func (f *DevelopmentRoutingFixtureFactory) scenario(v RoutingFixtureScenario) (kind, output, classification string, e error) {
	if f == nil {
		return "", "", "", domain.ErrRoutingNotConfigured
	}
	switch v {
	case "zero_send_timeout":
		return "not_sent", "none", "provider_transport_timeout", nil
	case "rejected_not_executed":
		return "rejected_not_executed", "none", "provider_transient_failure", nil
	case "executed_complete":
		return "executed", "complete", "provider_success", nil
	case "executed_none":
		return "executed", "none", "provider_transient_failure", nil
	case "executed_partial":
		return "executed", "partial", "provider_transient_failure", nil
	case "unknown_none":
		return "unknown", "none", "provider_outcome_unknown", nil
	case "unknown_partial":
		return "unknown", "partial", "provider_outcome_unknown", nil
	}
	return "", "", "", domain.ErrRoutingInvalid
}
func (s *PerformanceRoutingService) RecordFixtureEvidence(ctx context.Context, actual domain.RoutingOriginalAuthority, c RoutingFixtureEvidenceCommand) (RoutingFixtureEvidenceOutcome, error) {
	out := RoutingFixtureEvidenceOutcome{Knowledge: domain.KnownNotCommitted, OriginalQuery: c.OriginalQuery, EvidenceID: c.EvidenceID, EventID: c.EventID}
	if !s.routingReady() {
		return out, domain.ErrRoutingNotConfigured
	}
	kind, output, classification, e := s.config.FixtureFactory.scenario(c.Scenario)
	if e != nil {
		return out, e
	}
	actual = domain.CloneRoutingOriginalAuthority(actual)
	c.OriginalQuery = domain.CloneRoutingAttemptOriginalQuery(c.OriginalQuery)
	if e = routingReadBinding(actual, c.OriginalQuery); e != nil {
		return out, e
	}
	if !domain.ValidPerformancePolicyID(c.EvidenceID, "operation") || !domain.ValidPerformancePolicyID(c.EventID, "operation") {
		return out, domain.ErrRoutingInvalid
	}
	var receipt domain.RoutingExecutionEvidenceReceipt
	var health domain.RoutingHealthRecord
	k, e := s.config.BaseUnitOfWork.Within(ctx, routingScope(actual), func(tx context.Context) error {
		original, e := s.config.Store.InspectRoutingAttemptOriginal(tx, actual, c.OriginalQuery)
		if e != nil {
			return e
		}
		original, e = s.routingOriginal(actual, c.OriginalQuery, original)
		if e != nil {
			return e
		}
		if original.Kind != "located" {
			return domain.ErrRoutingOriginalConflict
		}
		o := *original.Original
		// Factory presence alone is not a proof. SQL checks actual assigned login,
		// immutable protocol-fixture registry and original evidence before writing.
		descriptor := s.config.FixtureFactory.Describe()
		w := o.Body.Binding.SelectedDeployment
		if w.Deployment.DeploymentKind != "protocol_fixture" || w.AdapterKey != descriptor.AdapterKey || w.AdapterVersion != descriptor.AdapterVersion {
			return domain.ErrRoutingNotConfigured
		}
		proof, _, e := s.routingWriter(tx, routingScope(actual), true)
		if e != nil {
			return e
		}
		if proof.Generation != o.Body.Binding.Authority.AuthorityGeneration || proof.EvidenceHash != o.Body.Binding.Authority.WriterEvidenceHash {
			return domain.ErrRoutingAuthorityLost
		}
		value, e := s.config.Store.AppendRoutingExecutionEvidence(tx, domain.PreparedRoutingEvidence{Authority: actual, AttemptID: o.Body.Binding.AttemptID, EvidenceID: c.EvidenceID, ObservationKind: kind, OutputState: output})
		if e != nil {
			return e
		}
		receipt, e = s.routingReceipt(o, value)
		if e != nil {
			return e
		}
		if receipt.Body.Evidence.Kind != kind || receipt.Body.Evidence.OutputState != output {
			return domain.ErrRoutingEvidenceConflict
		}
		valueHead, e := s.config.Store.AppendRoutingHealthEvent(tx, domain.PreparedRoutingHealthEvent{Authority: actual, EvidenceID: c.EvidenceID, ExpectedEvidenceHash: receipt.ContentHash, EventID: c.EventID, Classification: classification})
		if e != nil {
			return e
		}
		health, e = s.routingHealth(valueHead, w.Identity)
		if e != nil {
			return e
		}
		tail, after, e := s.routingWriter(tx, routingScope(actual), false)
		if e != nil {
			return e
		}
		at, e := domain.ParseRoutingTimestamp(receipt.Body.RecordedAt)
		if e != nil || at.After(after) || proof.Generation != tail.Generation || proof.EvidenceHash != tail.EvidenceHash {
			return domain.ErrRoutingAuthorityLost
		}
		return nil
	})
	out.Knowledge = k
	if e = routingOutcomeError(k, e); e != nil {
		return out, e
	}
	out.Receipt = &receipt
	out.Health = &health
	return out, nil
}
