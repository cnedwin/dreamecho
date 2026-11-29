package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
)

func cancellationQuery(c PerformanceCancellationCommand) PerformanceCancellationOriginalQuery {
	return PerformanceCancellationOriginalQuery{OperationType: "authoring_performance_operation.cancel", TargetID: c.OperationID, OwnerScopeHash: c.Request.OwnerScopeHash, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint}
}
func (s *PerformanceOperationService) validateCancellation(q PerformanceCancellationOriginalQuery, v StoredPerformanceCancellationOriginal) (StoredPerformanceCancellationOriginal, error) {
	bad := func() (StoredPerformanceCancellationOriginal, error) {
		return StoredPerformanceCancellationOriginal{}, ErrPerformanceOperationUnavailable
	}
	if !v.Located {
		if v.Write != nil || len(v.CanonicalDecisionJSON) != 0 || len(v.CanonicalResponseJSON) != 0 || v.Terminal.TerminalHash != "" {
			return bad()
		}
		return v, nil
	}
	if v.Write == nil {
		return bad()
	}
	write := v.Write
	b := write.Decision.Body
	r := write.Receipt
	if !s.operationStored(v.CanonicalDecisionJSON, "PerformanceCancellationDecisionBodyV1", 262144, b) || !s.operationStored(v.CanonicalResponseJSON, "PerformanceCancellationWriteResultV1", 262144, *write) || accountHashBytes(v.CanonicalResponseJSON) != v.ResponseHash {
		return bad()
	}
	hash, tag, raw, e := operationTag("perfcancel", b)
	if e != nil || !bytes.Equal(raw, v.CanonicalDecisionJSON) || hash != v.DecisionHash || write.Decision.Metadata.ContentHash != hash || write.Decision.Metadata.Tag != tag || r.DecisionContentHash != hash || r.DecisionTag != tag {
		return bad()
	}
	command, e := s.DecodeCancellation(accountJSON(b.Request), b.OperationID, r.IdempotencyKey)
	if e != nil || command.RequestFingerprint != r.RequestFingerprint {
		return bad()
	}
	if r.OperationType != q.OperationType || r.OperationID != q.TargetID || b.OperationID != r.OperationID || r.OwnerScopeHash != q.OwnerScopeHash || b.Request.OwnerScopeHash != q.OwnerScopeHash || r.IdempotencyKey != q.IdempotencyKey || r.RequestFingerprint != q.RequestFingerprint || r.DecidedAt != b.DecidedAt {
		return StoredPerformanceCancellationOriginal{}, ErrPerformanceOperationConflict
	}
	terminal, e := s.validateTerminal(terminalQuery(v.Terminal.Admission), StoredPerformanceTerminalOriginal{Located: true, Record: &v.Terminal})
	if e != nil || terminal.Record.Admission.Write.Receipt.OwnerScopeHash != q.OwnerScopeHash || terminal.Record.AdmissionHash != b.Request.AdmissionContentHash || terminal.Record.Actor.OperationID != b.OperationID || !operationSame(terminal.Record.Terminal, b.Terminal) {
		return bad()
	}
	var header struct {
		Kind           string `json:"kind"`
		ControlVersion uint64 `json:"controlVersion"`
		OccurredAt     string `json:"occurredAt"`
		Reason         string `json:"reason"`
	}
	if json.Unmarshal(b.Terminal.Body, &header) != nil {
		return bad()
	}
	decided, e := domain.ParsePerformanceTimestamp(b.DecidedAt)
	if e != nil {
		return bad()
	}
	occurred, e := domain.ParsePerformanceTimestamp(header.OccurredAt)
	if e != nil || decided.Before(occurred) {
		return bad()
	}
	switch b.Disposition {
	case "aborted":
		if header.Kind != "aborted" || header.Reason != "user_cancelled" || b.Request.ExpectedControlVersion >= domain.MaxPerformanceAccountCounter || header.ControlVersion != b.Request.ExpectedControlVersion+1 {
			return bad()
		}
	case "already_terminal":
	default:
		return bad()
	}
	var copy PerformanceCancellationWrite
	if json.Unmarshal(v.CanonicalResponseJSON, &copy) != nil {
		return bad()
	}
	v.Write = &copy
	v.Terminal = *terminal.Record
	v.CanonicalDecisionJSON = append([]byte{}, v.CanonicalDecisionJSON...)
	v.CanonicalResponseJSON = append([]byte{}, v.CanonicalResponseJSON...)
	return v, nil
}
func (s *PerformanceOperationService) InspectCancellation(ctx context.Context, a PerformanceOperationActor, q PerformanceCancellationOriginalQuery) (StoredPerformanceCancellationOriginal, error) {
	if !s.ready() {
		return StoredPerformanceCancellationOriginal{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil {
		return StoredPerformanceCancellationOriginal{}, ErrPerformanceOperationInvalid
	}
	q, e := s.DecodeCancellationOriginal(accountJSON(q))
	if e != nil {
		return StoredPerformanceCancellationOriginal{}, e
	}
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil || q.OwnerScopeHash != owner {
		return StoredPerformanceCancellationOriginal{}, ErrPerformanceOperationInvalid
	}
	a.Intent = "cancellation_original"
	v, e := s.store.InspectPerformanceCancellation(ctx, a, q)
	if e != nil {
		return StoredPerformanceCancellationOriginal{}, e
	}
	return s.validateCancellation(q, v)
}
func (s *PerformanceOperationService) Cancel(ctx context.Context, a PerformanceOperationActor, c PerformanceCancellationCommand, p ApprovedPerformanceCancellation) (PerformanceCancellationWrite, error) {
	if !s.ready() {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationUnavailable
	}
	if domain.ValidatePerformanceOperationActor(a) != nil {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationInvalid
	}
	copy, e := s.DecodeCancellation(c.CanonicalRequestJSON, c.OperationID, c.IdempotencyKey)
	if e != nil || copy.RequestFingerprint != c.RequestFingerprint || !operationSame(copy.Request, c.Request) {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationInvalid
	}
	c = copy
	owner, e := PerformanceOperationScopeHash(a)
	if e != nil || owner != c.Request.OwnerScopeHash {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationInvalid
	}
	q := cancellationQuery(c)
	old, e := s.InspectCancellation(ctx, a, q)
	if e != nil {
		return PerformanceCancellationWrite{}, e
	}
	if old.Located {
		return *old.Write, nil
	}
	a.Intent = "cancellation_create"
	current, e := s.store.ReadPerformanceOperationState(ctx, a, c.OperationID)
	if e != nil {
		return PerformanceCancellationWrite{}, e
	}
	current, e = s.validateCurrentState(current, owner, c.OperationID)
	if e != nil {
		return PerformanceCancellationWrite{}, e
	}
	if current.Admission.AdmissionHash != c.Request.AdmissionContentHash {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationConflict
	}
	now, e := s.store.ReadPerformanceOperationClock(ctx)
	if e != nil || now.IsZero() {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationUnavailable
	}
	expires, e := domain.ParsePerformanceTimestamp(a.SubjectExpiresAt)
	if e != nil || !now.Before(expires) {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationUnavailable
	}
	disposition := "already_terminal"
	var terminal PerformanceTerminalRecord
	if current.Terminal != nil {
		terminal = *current.Terminal
		if p.ExistingTerminal != nil && !operationSame(p.ExistingTerminal.Terminal, terminal.Terminal) {
			return PerformanceCancellationWrite{}, ErrPerformanceOperationConflict
		}
	} else {
		if current.Control.Status != "accepted" && current.Control.Status != "running" {
			return PerformanceCancellationWrite{}, ErrPerformanceOperationStateConflict
		}
		if c.Request.ExpectedControlVersion != current.Control.ControlVersion || c.Request.ExpectedControlVersion >= domain.MaxPerformanceAccountCounter {
			return PerformanceCancellationWrite{}, ErrPerformanceOperationStateConflict
		}
		if p.Negative == nil || p.Negative.Kind != "aborted" || p.Negative.Negative == nil {
			return PerformanceCancellationWrite{}, ErrPerformanceOperationUnavailable
		}
		approved := *p.Negative
		actor := operationControlActor(a, current.Control)
		if !operationSame(actor, approved.Actor) || approved.Negative.Reason != "user_cancelled" || approved.Negative.ControlVersion != c.Request.ExpectedControlVersion+1 {
			return PerformanceCancellationWrite{}, ErrPerformanceOperationInvalid
		}
		approved.Admission = current.Admission
		approved.Current = current
		if _, e = s.AbortKnown(ctx, actor, approved); e != nil {
			return PerformanceCancellationWrite{}, e
		}
		proof, e := s.InspectWorkerTerminal(ctx, actor, terminalQuery(current.Admission))
		if e != nil || !proof.Located {
			return PerformanceCancellationWrite{}, ErrPerformanceOperationUnavailable
		}
		terminal = *proof.Record
		disposition = "aborted"
	}
	now, e = s.store.ReadPerformanceOperationClock(ctx)
	if e != nil || now.IsZero() || !now.Before(expires) {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationUnavailable
	}
	body := PerformanceCancellationDecisionBody{OperationID: c.OperationID, Request: c.Request, Disposition: disposition, Terminal: terminal.Terminal, DecidedAt: now.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")}
	hash, tag, decision, e := operationTag("perfcancel", body)
	if e != nil {
		return PerformanceCancellationWrite{}, e
	}
	write := PerformanceCancellationWrite{Decision: PerformanceCancellationDecision{Body: body, Metadata: PerformanceCancellationMetadata{ContentHash: hash, Tag: tag}}, Receipt: PerformanceCancellationReceipt{OperationID: c.OperationID, OperationType: "authoring_performance_operation.cancel", OwnerScopeHash: owner, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, DecisionContentHash: hash, DecisionTag: tag, DecidedAt: body.DecidedAt}}
	response, e := accountCanonical(write)
	if e != nil || !s.operationSchema("PerformanceCancellationWriteResultV1", response, 262144) {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationUnavailable
	}
	row := PersistPerformanceCancellation{Command: c, Write: write, Terminal: terminal, CanonicalDecisionJSON: decision, CanonicalResponseJSON: response, DecisionHash: hash, ResponseHash: accountHashBytes(response)}
	if _, e = s.validateCancellation(q, StoredPerformanceCancellationOriginal{Located: true, Write: &write, Terminal: terminal, CanonicalDecisionJSON: decision, CanonicalResponseJSON: response, DecisionHash: hash, ResponseHash: row.ResponseHash}); e != nil {
		return PerformanceCancellationWrite{}, e
	}
	saved, e := s.store.AppendPerformanceCancellation(ctx, a, row)
	if e != nil {
		return PerformanceCancellationWrite{}, e
	}
	saved, e = s.validateCancellation(q, saved)
	if e != nil || !saved.Located || !bytes.Equal(saved.CanonicalResponseJSON, response) {
		return PerformanceCancellationWrite{}, ErrPerformanceOperationUnavailable
	}
	return *saved.Write, nil
}
