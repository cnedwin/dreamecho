package facade

import (
	"context"
	"encoding/json"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

func (a *InteractionEvidenceApplication) financeReport(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	store, ok := a.store.(ports.FinanceReportStore)
	if !ok {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 2048 || a.validator.Validate("#/$defs/FinanceReportQueryV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	operator := domain.InspectionOperator{Scope: ownerScope(r.Subject), SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion}
	var report domain.FinanceReport
	k, err := a.unit.Within(WithSubject(ctx, r.Subject, "OPERATOR"), operator.Scope, func(tx context.Context) error {
		if err := a.identity.AuthorizeInTransaction(tx, r.Subject, "OPERATOR", time.Now()); err != nil {
			return err
		}
		if err := a.authorityCheck(tx, operator.Scope); err != nil {
			return err
		}
		var err error
		report, err = store.ReadFinanceReport(tx, operator)
		if err != nil {
			return err
		}
		until, err := a.identity.AuthorizedUntilInTransaction(tx, r.Subject, "OPERATOR", time.Now())
		if err != nil {
			return err
		}
		if until.Before(report.ExpiresAt) {
			report.ExpiresAt = until.UTC()
		}
		if err = domain.CheckFinanceReport(report, time.Now()); err != nil {
			return err
		}
		raw, err := json.Marshal(report)
		if err != nil || len(raw) > 32768 || a.validator.Validate("#/$defs/FinanceReportV1", raw) != nil {
			return ErrInconsistent
		}
		if err = a.identity.AuthorizeInTransaction(tx, r.Subject, "OPERATOR", time.Now()); err != nil {
			return err
		}
		return a.authorityCheck(tx, operator.Scope)
	})
	if k == Reconciling {
		return PublicResponse{}, unavailable()
	}
	if err != nil {
		return PublicResponse{}, usagePublicError(err)
	}
	if k != Committed || domain.CheckFinanceReport(report, time.Now()) != nil {
		return PublicResponse{}, unavailable()
	}
	raw, err := json.Marshal(report)
	return PublicResponse{Status: 200, Body: raw, Headers: map[string]string{"Cache-Control": "no-store"}}, err
}
