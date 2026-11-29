package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Store) FindCancellation(ctx context.Context, scope domain.Scope, key, fingerprint string) (domain.CancellationClaim, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.CancellationClaim{}, e
	}
	var v domain.CancellationClaim
	v.Scope.TenantID = scope.TenantID
	v.Scope.PrincipalID = scope.PrincipalID
	v.Scope.Region = scope.Region
	e = tx.QueryRow(ctx, `SELECT instance_id,branch_id,turn_id,run_id,operation_id,idempotency_key,request_fingerprint,accepted_session_epoch,admitted_at FROM dreamecho_operations.cancellation_claims WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`, scope.TenantID, scope.PrincipalID, scope.Region, key).Scan(&v.Scope.InstanceID, &v.Scope.BranchID, &v.Identity.TurnID, &v.Identity.RunID, &v.OperationID, &v.IdempotencyKey, &v.RequestFingerprint, &v.SessionEpoch, &v.AdmittedAt)
	if e != nil {
		return domain.CancellationClaim{}, missing(e)
	}
	if v.RequestFingerprint != fingerprint {
		return domain.CancellationClaim{}, domain.ErrConflict
	}
	return v, nil
}
func (s *Store) ClaimCancellation(ctx context.Context, v domain.CancellationClaim) (domain.CancellationClaim, error) {
	existing, e := s.FindCancellation(ctx, v.Scope, v.IdempotencyKey, v.RequestFingerprint)
	if e == nil {
		if existing.Identity.TurnID != v.Identity.TurnID || existing.Identity.RunID != v.Identity.RunID {
			return domain.CancellationClaim{}, domain.ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(e, domain.ErrNotFound) {
		return domain.CancellationClaim{}, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.CancellationClaim{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.cancellation_claims(`+columns+`,operation_id,idempotency_key,request_fingerprint,accepted_session_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(tenant_id,principal_id,idempotency_key)DO NOTHING`, args(v.Scope, v.Identity.TurnID, v.Identity.RunID, v.OperationID, v.IdempotencyKey, v.RequestFingerprint, v.SessionEpoch)...)
	if e != nil {
		var pg *pgconn.PgError
		if errors.As(e, &pg) && pg.Code == "23505" {
			return domain.CancellationClaim{}, domain.ErrConflict
		}
		return domain.CancellationClaim{}, e
	}
	existing, e = s.FindCancellation(ctx, v.Scope, v.IdempotencyKey, v.RequestFingerprint)
	if errors.Is(e, domain.ErrNotFound) {
		return domain.CancellationClaim{}, domain.ErrConflict
	}
	if e == nil && (existing.Identity.TurnID != v.Identity.TurnID || existing.Identity.RunID != v.Identity.RunID) {
		return domain.CancellationClaim{}, domain.ErrConflict
	}
	return existing, e
}
