package facade

import (
	"bytes"
	"encoding/json"
	"time"

	"dreamecho.local/core/internal/commerce/domain"
)

// DecodePerformanceQuoteProcurement is a bounded, closed bridge for independently
// approved Operations types. It is not an HTTP approval or a send authorization.
// IssueQuote additionally validates its canonical schema and actual parent scope.
func DecodePerformanceQuoteProcurement(raw []byte) (*PerformanceQuoteProcurement, error) {
	if accountRawBudget(raw, 49152) != nil {
		return nil, ErrPerformanceQuoteInvalid
	}
	var out PerformanceQuoteProcurement
	if json.Unmarshal(raw, &out) != nil {
		return nil, ErrPerformanceQuoteInvalid
	}
	before, err := accountCanonicalRaw(raw)
	if err != nil {
		return nil, ErrPerformanceQuoteInvalid
	}
	after, err := accountCanonical(out)
	if err != nil || !bytes.Equal(before, after) {
		return nil, ErrPerformanceQuoteInvalid
	}
	return &out, nil
}

func (s *PerformanceQuoteService) validateProcurement(p *PerformanceQuoteProcurement, a ChargeActor, task PerformanceQuoteTask, owner string, issued time.Time) error {
	if p == nil {
		return nil
	}
	if !s.quoteSchema("PerformanceQuoteProcurementV2", accountJSON(p), 49152) {
		return ErrPerformanceQuoteUnavailable
	}
	if c := p.Capability; c != nil {
		if c.OwnerScopeHash != owner || c.InputHash != task.InputHash || c.Capability != task.Selection.Capability || c.RequiredRole != a.RequiredRole || !issued.Before(c.ValidUntil) || !issued.Before(c.DeadlineAt) {
			return ErrPerformanceQuoteReviewRequired
		}
		for _, model := range c.Models {
			if !issued.Before(model.ValidUntil) {
				return ErrPerformanceQuoteReviewRequired
			}
		}
	} else if p.ActorCast != nil {
		kind, _, _, err := domain.PerformanceQuoteTaskPurpose(task)
		if err != nil || a.RequiredRole != "PLAYER" || kind != "world_turn" || task.Selection.Capability != "chat_text" {
			return ErrPerformanceQuoteInvalid
		}
	} else {
		return ErrPerformanceQuoteInvalid
	}
	return nil
}

// Procurement validity clips the quote, not the underlying entitlement. The
// latter retains its existing independently verified expiry semantics.
func procurementQuoteExpiry(p *PerformanceQuoteProcurement, until time.Time) time.Time {
	if p == nil || p.Capability == nil {
		return until
	}
	c := p.Capability
	for _, limit := range []time.Time{c.ValidUntil, c.DeadlineAt} {
		if limit.Before(until) {
			until = limit
		}
	}
	for _, m := range c.Models {
		if m.ValidUntil.Before(until) {
			until = m.ValidUntil
		}
	}
	return until
}

func (s *PerformanceQuoteService) validateProcurementOriginal(r PersistPerformanceQuote) error {
	t := r.Result.Quote.Terms
	if t.Procurement == nil {
		if t.SchemaVersion != "" || r.Approval.Procurement != nil {
			return ErrPerformanceQuoteUnavailable
		}
		return nil
	}
	if t.SchemaVersion != "2" || !bytes.Equal(accountJSON(t.Procurement), accountJSON(r.Approval.Procurement)) || s.validateProcurement(t.Procurement, r.Actor, t.Task, t.OwnerScopeHash, r.IssuedAt) != nil || r.ExpiresAt.After(procurementQuoteExpiry(t.Procurement, r.ExpiresAt)) {
		return ErrPerformanceQuoteUnavailable
	}
	return nil
}
