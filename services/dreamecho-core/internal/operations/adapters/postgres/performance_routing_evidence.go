package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

func (s *PerformanceRoutingStore) decodeEvidence(raw []byte, a domain.RoutingAttempt) (domain.RoutingExecutionEvidenceReceipt, error) {
	var out domain.RoutingExecutionEvidenceReceipt
	if e := s.decode(raw, "RoutingExecutionEvidenceReceiptV1", domain.MaxRoutingEvidenceBytes, &out); e != nil {
		return out, e
	}
	if e := routingEnvelope(raw, "dreamecho.operations.routing_execution_evidence.v1"); e != nil {
		return out, e
	}
	b := a.Body.Binding
	if out.Body.AttemptID != b.AttemptID || out.Body.AttemptContentHash != a.ContentHash || out.Body.ProviderCallID != b.ProviderCallID || out.Body.RequestFingerprint != b.RequestFingerprint {
		return out, domain.ErrRoutingEvidenceConflict
	}
	return out, nil
}

func routingOperationID(id string) bool {
	if len(id) != 39 || id[:13] != "de_operation_" {
		return false
	}
	for _, r := range id[13:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'h') || (r >= 'j' && r <= 'k') || (r >= 'm' && r <= 'n') || (r >= 'p' && r <= 't') || (r >= 'v' && r <= 'z')) {
			return false
		}
	}
	return true
}

func (s *PerformanceRoutingStore) AppendRoutingExecutionEvidence(ctx context.Context, p domain.PreparedRoutingEvidence) (domain.RoutingExecutionEvidenceReceipt, error) {
	var out domain.RoutingExecutionEvidenceReceipt
	if !routingOperationID(p.EvidenceID) {
		return out, domain.ErrRoutingInvalid
	}
	valid := false
	switch p.ObservationKind {
	case "not_sent", "rejected_not_executed":
		valid = p.OutputState == "none"
	case "executed":
		valid = p.OutputState == "none" || p.OutputState == "partial" || p.OutputState == "complete"
	case "unknown":
		valid = p.OutputState == "none" || p.OutputState == "partial" || p.OutputState == "unknown"
	}
	if !valid {
		return out, domain.ErrRoutingInvalid
	}
	original, _, e := s.readAttemptSource(ctx, p.Authority, p.AttemptID)
	if e != nil {
		return out, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw string
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_fixture_observe($1,$2,$3,$4,$5,$6,$7,$8)`, routingArgs(p.Authority, p.AttemptID, p.EvidenceID, p.ObservationKind, p.OutputState)...).Scan(&raw)
	if e != nil {
		return out, routingEvidenceError(e)
	}
	return s.decodeEvidence([]byte(raw), original)
}

func (s *PerformanceRoutingStore) readEvidence(ctx context.Context, a domain.RoutingOriginalAuthority, id string) (domain.RoutingExecutionEvidenceReceipt, domain.RoutingAttempt, domain.RoutingAdmissionRequest, error) {
	var out domain.RoutingExecutionEvidenceReceipt
	var req domain.RoutingAdmissionRequest
	tx, e := routingReader(ctx, a)
	if e != nil {
		return out, domain.RoutingAttempt{}, req, e
	}
	var raw string
	var attempt domain.RoutingAttemptID
	e = tx.QueryRow(ctx, `SELECT evidence_json,attempt_id FROM dreamecho_operations.performance_attempt_outcomes WHERE `+routingOwnerWhere+` AND evidence_id=$5`, routingArgs(a, id)...).Scan(&raw, &attempt)
	if e != nil {
		return out, domain.RoutingAttempt{}, req, routingDBError(e)
	}
	original, req, e := s.readAttemptSource(ctx, a, attempt)
	if e != nil {
		return out, original, req, e
	}
	out, e = s.decodeEvidence([]byte(raw), original)
	return out, original, req, e
}

func (s *PerformanceRoutingStore) readHealthEvent(ctx context.Context, a domain.RoutingOriginalAuthority, id string) (domain.RoutingHealthEvent, bool, error) {
	var out domain.RoutingHealthEvent
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, false, e
	}
	var raw string
	e = tx.QueryRow(ctx, `SELECT event_json FROM dreamecho_operations.performance_circuit_events WHERE `+routingOwnerWhere+` AND event_id=$5`, routingArgs(a, id)...).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, false, nil
	}
	if e != nil {
		return out, false, routingDBError(e)
	}
	if e = s.decode([]byte(raw), "RoutingHealthEventV1", 8192, &out); e != nil {
		return out, false, e
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &obj) != nil {
		return out, false, domain.ErrRoutingInvalid
	}
	delete(obj, "contentHash")
	h, e := routingHash(map[string]any{"kind": "dreamecho.operations.routing_health_event.v1", "event": obj})
	if e != nil || h != out.ContentHash {
		return out, false, domain.ErrRoutingInvalid
	}
	return out, true, nil
}

func (s *PerformanceRoutingStore) AppendRoutingHealthEvent(ctx context.Context, p domain.PreparedRoutingHealthEvent) (domain.RoutingHealthRecord, error) {
	var empty domain.RoutingHealthRecord
	if !routingOperationID(p.EventID) || !routingOperationID(p.EvidenceID) {
		return empty, domain.ErrRoutingInvalid
	}
	receipt, original, request, e := s.readEvidence(ctx, p.Authority, p.EvidenceID)
	if e != nil {
		return empty, e
	}
	if receipt.ContentHash != p.ExpectedEvidenceHash {
		return empty, domain.ErrRoutingEvidenceConflict
	}
	if !routingClassification(p.Classification, receipt.Body.Evidence) {
		return empty, domain.ErrRoutingEvidenceConflict
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return empty, e
	}
	old, found, e := s.readHealthEvent(ctx, p.Authority, p.EventID)
	if e != nil {
		return empty, e
	}
	if !found {
		raw, e := routingCanonical(request)
		if e != nil {
			return empty, e
		}
		_, e = tx.Exec(ctx, `SELECT dreamecho_operations.routing_lock_request($1::jsonb)`, string(raw))
		if e != nil {
			return empty, routingDBError(e)
		}
		old, found, e = s.readHealthEvent(ctx, p.Authority, p.EventID)
		if e != nil {
			return empty, e
		}
	}
	if found {
		if old.EvidenceID != p.EvidenceID || old.ExecutionEvidenceHash != p.ExpectedEvidenceHash || old.Classification != p.Classification || old.AttemptID != original.Body.Binding.AttemptID {
			return empty, domain.ErrRoutingEvidenceConflict
		}
		return s.readHealth(ctx, old.Identity)
	}
	id := original.Body.Binding.SelectedDeployment.Identity
	before, e := s.readHealth(ctx, id)
	if e != nil {
		return empty, e
	}
	var raw string
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_fixture_health_event($1,$2,$3,$4,$5,$6,$7)`, routingArgs(p.Authority, p.EvidenceID, p.EventID, p.Classification)...).Scan(&raw)
	if e != nil {
		return empty, routingEvidenceError(e)
	}
	event, found, e := s.readHealthEvent(ctx, p.Authority, p.EventID)
	if e != nil {
		return empty, e
	}
	if !found {
		return empty, domain.ErrRoutingInvalid
	}
	stored, e := routingCanonical(event)
	if e != nil || string(stored) != raw {
		return empty, domain.ErrRoutingInvalid
	}
	if event.EvidenceID != p.EvidenceID || event.ExecutionEvidenceHash != p.ExpectedEvidenceHash {
		return empty, domain.ErrRoutingEvidenceConflict
	}
	routeHash, e := routingHash(request.FrozenSelection.Route)
	if e != nil {
		return empty, e
	}
	now, e := domain.ParseRoutingTimestamp(event.ObservedAt)
	if e != nil {
		return empty, e
	}
	proposal, e := domain.ProjectRoutingHealth(domain.RoutingHealthProjectionInput{Previous: before, Event: event, EvidenceReceipt: receipt, FrozenSelection: request.FrozenSelection, RouteHash: routeHash}, now)
	if e != nil {
		return empty, e
	}
	expected, e := routingSealHealth(proposal)
	if e != nil {
		return empty, e
	}
	after, e := s.readHealth(ctx, id)
	if e != nil {
		return empty, e
	}
	if !routingHealthEquivalent(expected, after) {
		return empty, domain.ErrRoutingInvalid
	}
	// Return actual SQL projection, including its persisted timestamp lexemes.
	return after, nil
}

func routingClassification(class string, e domain.RoutingExecutionEvidence) bool {
	switch class {
	case "provider_success":
		return e.Kind == "executed" && e.OutputState == "complete"
	case "provider_transient_failure":
		return e.Kind != "unknown" && !(e.Kind == "executed" && e.OutputState == "complete")
	case "provider_transport_timeout":
		return e.Kind == "not_sent"
	case "provider_outcome_unknown":
		return e.Kind == "unknown"
	case "caller_invalid", "source_denied", "user_cancelled":
		return true
	}
	return false
}

func routingSealHealth(p domain.RoutingHealthProjection) (domain.RoutingHealthRecord, error) {
	if p.Disposition == "history" && p.Record != nil {
		return domain.CloneRoutingHealthRecord(*p.Record), nil
	}
	if p.Disposition != "transition" || p.Transition == nil {
		return domain.RoutingHealthRecord{}, domain.ErrRoutingInvalid
	}
	d := p.Transition
	out := domain.RoutingHealthRecord{Identity: d.Identity, Revision: d.Revision, CircuitGeneration: d.CircuitGeneration, EvaluatedAt: d.EvaluatedAt, FailureSamples: d.FailureSamples, State: d.State, Incident: d.ExistingIncident, Probe: d.Probe}
	if n := d.NewIncident; n != nil {
		h, e := routingHash(n.TriggerDescriptor)
		if e != nil {
			return out, e
		}
		out.Incident = &domain.RoutingOpenIncident{CircuitGeneration: n.CircuitGeneration, OpenedAt: n.OpenedAt, CooldownUntil: n.CooldownUntil, TriggeringRouteKey: n.TriggeringRouteKey, TriggeringRouteHash: n.TriggeringRouteHash, TriggeringPolicyRef: n.TriggeringPolicyRef, FailureThreshold: n.FailureThreshold, FailureWindowSeconds: n.FailureWindowSeconds, CooldownSeconds: n.CooldownSeconds, TriggerEvidenceHash: h, SourceGeneration: n.SourceGeneration, TriggerSamples: n.TriggerSamples}
	}
	if out.Validate() != nil {
		return domain.RoutingHealthRecord{}, domain.ErrRoutingInvalid
	}
	return domain.CloneRoutingHealthRecord(out), nil
}

func routingHealthEquivalent(expected, actual domain.RoutingHealthRecord) bool {
	// Only a newly calculated derived deadline can have equivalent Go/SQL
	// fractional spellings. Immutable samples and their hashes stay byte exact.
	if expected.Incident != nil && actual.Incident != nil {
		a, e := domain.ParseRoutingTimestamp(expected.Incident.CooldownUntil)
		b, f := domain.ParseRoutingTimestamp(actual.Incident.CooldownUntil)
		if e != nil || f != nil || !a.Equal(b) {
			return false
		}
		expected = domain.CloneRoutingHealthRecord(expected)
		expected.Incident.CooldownUntil = actual.Incident.CooldownUntil
	}
	return routingEqual(expected, actual)
}
