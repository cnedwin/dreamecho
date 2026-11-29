package facade

import (
	"context"
	"encoding/json"
	"time"

	"dreamecho.local/core/internal/operations/domain"
)

type RuntimeMetrics = domain.RuntimeMetrics

func NewRuntimeMetrics(instanceID string, now time.Time) (*RuntimeMetrics, error) {
	return domain.NewRuntimeMetrics(instanceID, now)
}

func (a *InteractionEvidenceApplication) runtimeMetricsReport(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if a.metrics == nil {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 64 || a.validator.Validate("#/$defs/RuntimeMetricsQueryV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	scope := ownerScope(r.Subject)
	var report domain.RuntimeMetricSnapshot
	k, e := a.unit.Within(WithSubject(ctx, r.Subject, "OPERATOR"), scope, func(tx context.Context) error {
		until, e := a.identity.AuthorizedUntilInTransaction(tx, r.Subject, "OPERATOR", time.Now())
		if e != nil {
			return e
		}
		if e = a.authorityCheck(tx, scope); e != nil {
			return e
		}
		report, e = a.metrics.Snapshot(scope.TenantID, scope.Region, time.Now())
		if e != nil {
			return e
		}
		if until.Before(report.ExpiresAt) {
			report.ExpiresAt = until.UTC()
		}
		if report.StartedAt.After(report.IssuedAt) || !time.Now().Before(report.ExpiresAt) {
			return ErrAuthority
		}
		b, e := json.Marshal(report)
		if e != nil || len(b) > 524288 || a.validator.Validate("#/$defs/RuntimeMetricsSnapshotV1", b) != nil {
			return ErrInconsistent
		}
		if e = a.identity.AuthorizeInTransaction(tx, r.Subject, "OPERATOR", time.Now()); e != nil {
			return e
		}
		return a.authorityCheck(tx, scope)
	})
	if e != nil {
		return PublicResponse{}, publicError(e)
	}
	if k != Committed || !time.Now().Before(report.ExpiresAt) {
		return PublicResponse{}, unavailable()
	}
	b, e := json.Marshal(report)
	return PublicResponse{Status: 200, Body: b, Headers: map[string]string{"Cache-Control": "no-store"}}, e
}
