package postgres

import (
	"bytes"
	"context"
	"errors"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

func routingQueryMatches(a domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery) error {
	owner, e := routingHash(a.Scope)
	if q.Validate() != nil || a.Scope.Validate() != nil || e != nil || q.OperationID != a.Anchor.OperationID || q.OwnerScopeHash != owner {
		return domain.ErrRoutingInvalid
	}
	return nil
}

func (s *PerformanceRoutingStore) decodeAttempt(raw []byte) (domain.RoutingAttempt, error) {
	var out domain.RoutingAttempt
	if e := s.decode(raw, "RoutingAttemptV1", domain.MaxRoutingOriginalBytes, &out); e != nil {
		return out, e
	}
	if e := routingEnvelope(raw, "dreamecho.operations.routing_attempt.original.v1"); e != nil {
		return out, e
	}
	return out, nil
}

func routingOriginalMatches(v domain.RoutingAttempt, a domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery) error {
	b := v.Body.Binding
	if !routingEqual(b.Scope, a.Scope) || b.Anchor.OperationID != q.OperationID || b.Anchor.OwnerScopeHash != q.OwnerScopeHash || b.AttemptID != q.AttemptID || b.CommandIdempotencyKey != q.CommandIdempotencyKey || b.RequestFingerprint != q.RequestFingerprint {
		return domain.ErrRoutingOriginalConflict
	}
	return nil
}

func (s *PerformanceRoutingStore) InspectRoutingAttemptOriginal(ctx context.Context, a domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery) (domain.RoutingAttemptOriginalResult, error) {
	out := domain.RoutingAttemptOriginalResult{Kind: "not_located"}
	if e := routingQueryMatches(a, q); e != nil {
		return out, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	query, e := routingCanonical(q)
	if e != nil {
		return out, e
	}
	var raw *string
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_attempt_original($1,$2,$3,$4::jsonb)`, a.Scope.TenantID, a.Scope.PrincipalID, a.Scope.Region, string(query)).Scan(&raw)
	if e != nil {
		return out, routingDBError(e)
	}
	if raw == nil {
		return out, nil
	}
	original, e := s.decodeAttempt([]byte(*raw))
	if e != nil {
		return out, e
	}
	if e = routingOriginalMatches(original, a, q); e != nil {
		return out, e
	}
	out.Kind = "located"
	out.Original = &original
	return out, nil
}

func (s *PerformanceRoutingStore) AppendRoutingAttempt(ctx context.Context, p domain.PreparedRoutingAttempt) (domain.StoredRoutingAttempt, error) {
	var out domain.StoredRoutingAttempt
	if e := routingAdmissionMatches(p.Authority); e != nil {
		return out, e
	}
	var captured domain.RoutingAdmissionRequest
	if e := s.decode(p.CanonicalRequestJSON, "RoutingAdmissionRequestV1", domain.MaxRoutingAdmissionBytes, &captured); e != nil {
		return out, e
	}
	if !routingEqual(captured, p.Authority.Request) {
		return out, domain.ErrRoutingInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw string
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_admit_attempt($1)`, string(p.CanonicalRequestJSON)).Scan(&raw)
	if e != nil {
		return out, routingDBError(e)
	}
	q, e := routingQuery(p.Authority)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT original_json,creation_xid=pg_current_xact_id() FROM dreamecho_operations.performance_route_attempts WHERE `+routingOwnerWhere+` AND attempt_id=$5 AND command_idempotency_key=$6 AND request_fingerprint=$7`, routingArgs(p.Authority.RoutingOriginalAuthority, q.AttemptID, q.CommandIdempotencyKey, q.RequestFingerprint)...).Scan(&out.CanonicalOriginalJSON, &out.CreatedInThisTransaction)
	if e != nil {
		return out, routingDBError(e)
	}
	if !bytes.Equal(out.CanonicalOriginalJSON, []byte(raw)) {
		return domain.StoredRoutingAttempt{}, domain.ErrRoutingInvalid
	}
	out.Original, e = s.decodeAttempt(out.CanonicalOriginalJSON)
	if e != nil {
		return domain.StoredRoutingAttempt{}, e
	}
	if e = routingOriginalMatches(out.Original, p.Authority.RoutingOriginalAuthority, q); e != nil {
		return domain.StoredRoutingAttempt{}, e
	}
	frozen, e := routingCanonical(captured.FrozenSelection)
	if e != nil || routingRawHash(frozen) != out.Original.Body.Binding.FrozenSelectionHash {
		return domain.StoredRoutingAttempt{}, domain.ErrRoutingInvalid
	}
	return out, nil
}

// readAttemptSource is owner/actual-login scoped by both the explicit reader
// check and FORCE RLS. Returned raw metadata is never a source body permission.
func (s *PerformanceRoutingStore) readAttemptSource(ctx context.Context, a domain.RoutingOriginalAuthority, id domain.RoutingAttemptID) (domain.RoutingAttempt, domain.RoutingAdmissionRequest, error) {
	var request domain.RoutingAdmissionRequest
	tx, e := routingReader(ctx, a)
	if e != nil {
		return domain.RoutingAttempt{}, request, e
	}
	var raw, requestRaw string
	e = tx.QueryRow(ctx, `SELECT original_json,request_json FROM dreamecho_operations.performance_route_attempts WHERE `+routingOwnerWhere+` AND attempt_id=$5`, routingArgs(a, id)...).Scan(&raw, &requestRaw)
	if e != nil {
		return domain.RoutingAttempt{}, request, routingDBError(e)
	}
	original, e := s.decodeAttempt([]byte(raw))
	if e != nil {
		return original, request, e
	}
	if e = s.decode([]byte(requestRaw), "RoutingAdmissionRequestV1", domain.MaxRoutingAdmissionBytes, &request); e != nil {
		return original, request, e
	}
	owner, hashError := routingHash(a.Scope)
	if hashError != nil || original.Body.Binding.Anchor.OperationID != a.Anchor.OperationID || original.Body.Binding.Anchor.OwnerScopeHash != owner || !routingEqual(original.Body.Binding.Scope, a.Scope) || original.Body.Binding.AttemptID != id {
		return original, request, domain.ErrRoutingOriginalConflict
	}
	f, e := routingCanonical(request.FrozenSelection)
	if e != nil || routingRawHash(f) != original.Body.Binding.FrozenSelectionHash {
		return original, request, domain.ErrRoutingInvalid
	}
	return original, request, nil
}

func (s *PerformanceRoutingStore) ReadRoutingAttemptCurrent(ctx context.Context, a domain.RoutingOriginalAuthority, q domain.RoutingAttemptOriginalQuery) (domain.RoutingAttemptCurrent, error) {
	var out domain.RoutingAttemptCurrent
	located, e := s.InspectRoutingAttemptOriginal(ctx, a, q)
	if e != nil {
		return out, e
	}
	if located.Kind != "located" || located.Original == nil {
		return out, domain.ErrNotFound
	}
	out.Original = domain.CloneRoutingAttempt(*located.Original)
	_, request, e := s.readAttemptSource(ctx, a, q.AttemptID)
	if e != nil {
		return out, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var evidenceRaw string
	var terminal bool
	e = tx.QueryRow(ctx, `SELECT evidence_json,trusted_terminal FROM dreamecho_operations.performance_attempt_outcomes WHERE `+routingOwnerWhere+` AND attempt_id=$5 ORDER BY trusted_terminal DESC,CASE WHEN trusted_terminal THEN first_verified_at END ASC,CASE WHEN NOT trusted_terminal THEN first_verified_at END DESC,evidence_id COLLATE "C" ASC LIMIT 1`, routingArgs(a, q.AttemptID)...).Scan(&evidenceRaw, &terminal)
	out.ExecutionObservation = domain.RoutingExecutionObservation{Kind: "not_observed"}
	out.RecoveryState = "awaiting_dispatch_or_evidence"
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, routingDBError(e)
	}
	if e == nil {
		receipt, e := s.decodeEvidence([]byte(evidenceRaw), out.Original)
		if e != nil {
			return out, e
		}
		out.ExecutionObservation = domain.RoutingExecutionObservation{Kind: "observed", LatestEvidence: &receipt}
		v := receipt.Body.Evidence
		if !terminal || v.Kind == "unknown" {
			out.RecoveryState = "provider_reconciling"
		} else if (v.Kind == "not_sent" || v.Kind == "rejected_not_executed") && v.OutputState == "none" {
			out.RecoveryState = "fallback_proof_ready"
		} else if v.Kind == "executed" && v.OutputState == "complete" {
			out.RecoveryState = "output_ready"
		} else {
			out.RecoveryState = "closed"
		}
	}
	var currency string
	for _, model := range request.FrozenSelection.OrderedModels {
		if model.Model.Key == out.Original.Body.Binding.SelectedModelKey {
			currency = model.Model.ProviderCostCurrency
		}
	}
	if currency == "" {
		return out, domain.ErrRoutingInvalid
	}
	out.Cost = domain.RoutingProviderCostObservation{State: "unknown", Currency: currency}
	e = tx.QueryRow(ctx, `SELECT event_hash FROM dreamecho_operations.performance_circuit_events WHERE `+routingOwnerWhere+` AND attempt_id=$5 ORDER BY (event_json::jsonb->>'observedAt')::timestamptz DESC,event_id COLLATE "C" DESC LIMIT 1`, routingArgs(a, q.AttemptID)...).Scan(&out.LatestHealthEventHash)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, routingDBError(e)
	}
	now, e := s.ReadRoutingClock(ctx)
	if e != nil {
		return out, e
	}
	out.ProjectedAt = now.UTC().Format(time.RFC3339Nano)
	if out.Validate() != nil {
		return domain.RoutingAttemptCurrent{}, domain.ErrRoutingInvalid
	}
	return out, nil
}
