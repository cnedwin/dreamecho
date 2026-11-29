package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

var usageIdempotencyKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func usagePublicError(e error) error {
	if errors.Is(e, domain.ErrConflict) {
		return PublicFailure{409, "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT", false}
	}
	if errors.Is(e, domain.ErrUsageBudget) {
		return PublicFailure{422, "DREAMECHO_ANALYTICS_BUDGET_EXCEEDED", false}
	}
	return publicError(e)
}

func (p *PublicCore) recordUsageEvent(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	c := p.config
	if c.Identity == nil || c.UnitOfWork == nil || c.Validator == nil || c.UsageAnalytics == nil {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 2048 || c.Validator.Validate("#/$defs/UsageEventRequestV1", r.Body) != nil || !usageIdempotencyKey.MatchString(r.IdempotencyKey) {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	raw, e := canonical(r.Body)
	if e != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var request domain.UsageEventRequest
	if json.Unmarshal(raw, &request) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var receipt domain.UsageEventReceipt
	k, e := c.UnitOfWork.Within(WithSubject(ctx, r.Subject, "PLAYER"), ownerScope(r.Subject), func(tx context.Context) error {
		if e := c.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now()); e != nil {
			return e
		}
		var e error
		receipt, e = c.UsageAnalytics.RecordUsageEvent(tx, ownerScope(r.Subject), domain.UsageEventCommand{Request: request, RequestJSON: raw, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: hash(raw), SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion, SubjectExpiresAt: r.Subject.ExpiresAt})
		if e != nil {
			return e
		}
		b, e := json.Marshal(receipt)
		if e != nil || c.Validator.Validate("#/$defs/UsageEventReceiptV1", b) != nil {
			return ErrInconsistent
		}
		return c.Identity.AuthorizeInTransaction(tx, r.Subject, "PLAYER", time.Now())
	})
	if k == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, usagePublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	b, e := json.Marshal(receipt)
	return PublicResponse{Status: 201, Body: b, Headers: map[string]string{"Cache-Control": "no-store"}}, e
}

func (a *InteractionEvidenceApplication) usageReport(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	store, ok := a.store.(ports.UsageAnalyticsStore)
	if !ok {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 2048 || a.validator.Validate("#/$defs/UsageReportQueryV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var query domain.UsageReportQuery
	if json.Unmarshal(r.Body, &query) != nil || !domain.ValidUsageReport(query, time.Now()) {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	o := domain.InspectionOperator{Scope: ownerScope(r.Subject), SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion}
	var report domain.UsageReport
	k, e := a.unit.Within(WithSubject(ctx, r.Subject, "OPERATOR"), o.Scope, func(tx context.Context) error {
		if e := a.identity.AuthorizeInTransaction(tx, r.Subject, "OPERATOR", time.Now()); e != nil {
			return e
		}
		if e := a.authorityCheck(tx, o.Scope); e != nil {
			return e
		}
		var e error
		report, e = store.ReadUsageReport(tx, o, query)
		if e != nil {
			return e
		}
		until, e := a.identity.AuthorizedUntilInTransaction(tx, r.Subject, "OPERATOR", time.Now())
		if e != nil {
			return e
		}
		if until.Before(report.ExpiresAt) {
			report.ExpiresAt = until.UTC()
		}
		if !report.IssuedAt.Before(report.ExpiresAt) || !time.Now().Before(report.ExpiresAt) || report.ExpiresAt.Sub(report.IssuedAt) > 30*time.Second || !report.From.Equal(query.From) || !report.To.Equal(query.To) || report.Purpose != domain.UsageAnalyticsPurpose {
			return ErrInconsistent
		}
		b, e := json.Marshal(report)
		if e != nil || len(b) > 16384 || a.validator.Validate("#/$defs/UsageReportV1", b) != nil {
			return ErrInconsistent
		}
		if e := a.identity.AuthorizeInTransaction(tx, r.Subject, "OPERATOR", time.Now()); e != nil {
			return e
		}
		return a.authorityCheck(tx, o.Scope)
	})
	if k == Reconciling {
		return PublicResponse{}, unavailable()
	}
	if e != nil {
		return PublicResponse{}, usagePublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if !time.Now().Before(report.ExpiresAt) {
		return PublicResponse{}, unavailable()
	}
	b, e := json.Marshal(report)
	return PublicResponse{Status: 200, Body: b, Headers: map[string]string{"Cache-Control": "no-store"}}, e
}
