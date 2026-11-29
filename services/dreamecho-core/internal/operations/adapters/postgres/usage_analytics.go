package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"time"
)

var _ ports.UsageAnalyticsStore = (*Store)(nil)

func usageStorageError(e error) error {
	var pgerr *pgconn.PgError
	if errors.As(e, &pgerr) {
		switch pgerr.Code {
		case "54000":
			return domain.ErrUsageBudget
		case "23505":
			return domain.ErrConflict
		}
	}
	return e
}

func usageOwnerArgs(s domain.Scope, values ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region}, values...)
}

func (s *Store) RecordUsageEvent(ctx context.Context, v domain.Scope, c domain.UsageEventCommand) (domain.UsageEventReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.UsageEventReceipt{}, e
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array($1::text,$2::text,$3::text,'usage_intake')::text,58))`, usageOwnerArgs(v)...)
	if e != nil {
		return domain.UsageEventReceipt{}, e
	}
	out := domain.UsageEventReceipt{SchemaVersion: "1", Purpose: domain.UsageAnalyticsPurpose, Trust: "client_reported"}
	e = tx.QueryRow(ctx, `SELECT event_id,event_type,request_fingerprint,recorded_at,expires_at FROM dreamecho_operations.usage_client_events WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`, usageOwnerArgs(v, c.IdempotencyKey)...).Scan(&out.EventID, &out.EventType, &out.RequestFingerprint, &out.RecordedAt, &out.ExpiresAt)
	if e == nil {
		if out.RequestFingerprint != c.RequestFingerprint {
			return out, domain.ErrConflict
		}
		out.RecordedAt, out.ExpiresAt = out.RecordedAt.UTC(), out.ExpiresAt.UTC()
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return out, e
	}
	if !domain.ValidUsageEvent(c.Request, now) {
		return out, domain.ErrInvalid
	}
	out.EventID, out.EventType, out.RequestFingerprint = c.Request.EventID, c.Request.EventType, c.RequestFingerprint
	e = tx.QueryRow(ctx, `INSERT INTO dreamecho_operations.usage_client_events(tenant_id,principal_id,region,event_id,event_type,client_occurred_at,idempotency_key,request_fingerprint,session_epoch,authorization_version,subject_expires_at,request_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb) RETURNING recorded_at,expires_at`, usageOwnerArgs(v, out.EventID, out.EventType, c.Request.ClientOccurredAt, c.IdempotencyKey, c.RequestFingerprint, c.SessionEpoch, c.AuthorizationVersion, c.SubjectExpiresAt, string(c.RequestJSON))...).Scan(&out.RecordedAt, &out.ExpiresAt)
	out.RecordedAt, out.ExpiresAt = out.RecordedAt.UTC(), out.ExpiresAt.UTC()
	return out, usageStorageError(e)
}

func (s *Store) ReadUsageReport(ctx context.Context, o domain.InspectionOperator, q domain.UsageReportQuery) (domain.UsageReport, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.UsageReport{}, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_operations.inspect_usage_report($1,$2,$3,$4)`, o.SessionEpoch, o.AuthorizationVersion, q.From, q.To).Scan(&raw)
	if e != nil {
		return domain.UsageReport{}, usageStorageError(e)
	}
	var out domain.UsageReport
	if json.Unmarshal(raw, &out) != nil {
		return out, domain.ErrInconsistent
	}
	out.From, out.To, out.IssuedAt, out.ExpiresAt, out.ClientRetentionStartsAt = out.From.UTC(), out.To.UTC(), out.IssuedAt.UTC(), out.ExpiresAt.UTC(), out.ClientRetentionStartsAt.UTC()
	return out, nil
}
