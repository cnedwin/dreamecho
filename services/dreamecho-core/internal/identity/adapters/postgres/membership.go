// Package postgres implements current identity checks against forced owner RLS.
package postgres

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

type MembershipReader struct{}

func NewMembershipReader() *MembershipReader { return &MembershipReader{} }
func (r *MembershipReader) Authorize(ctx context.Context, s domain.Session, role domain.Role, now time.Time) error {
	if s.Validate(now) != nil || !s.HasRole(role) {
		return domain.ErrUnauthorized
	}
	if err := r.LockPlaytestReadBarrier(ctx, domain.PlaytestScope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}); err != nil {
		return err
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	var authorized bool
	var validUntil time.Time
	// Lock the current session control through COMMIT. Revocation either precedes
	// this check or waits for the already-authorized transaction to finish.
	err = tx.QueryRow(ctx, `SELECT c.active AND c.session_epoch=$4 AND c.authorization_version=$5,m.valid_until
 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m
 ON m.tenant_id=c.tenant_id AND m.principal_id=c.principal_id AND m.region=c.region
 AND m.role_name=$6 AND m.authorization_version=c.authorization_version
 WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 FOR SHARE OF c,m`, s.TenantID, s.PrincipalID, s.Region, s.SessionEpoch, s.AuthorizationVersion, string(role)).Scan(&authorized, &validUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if !authorized {
		return domain.ErrUnauthorized
	}
	// A predicate (even clock_timestamp()) in the locking query can be evaluated
	// before its row-lock wait. Read time in a separate statement after both locks.
	var databaseNow time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&databaseNow); err != nil {
		return err
	}
	if !validUntil.After(now) || !validUntil.After(databaseNow) || s.Validate(databaseNow) != nil {
		return domain.ErrUnauthorized
	}
	return nil
}

func (r *MembershipReader) ReadAuthorizedUntil(ctx context.Context, s domain.Session, role domain.Role, now time.Time) (time.Time, error) {
	if err := r.Authorize(ctx, s, role, now); err != nil {
		return time.Time{}, err
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return time.Time{}, err
	}
	var until, databaseNow time.Time
	err = tx.QueryRow(ctx, `SELECT valid_until,clock_timestamp() FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name=$4 AND authorization_version=$5`, s.TenantID, s.PrincipalID, s.Region, string(role), s.AuthorizationVersion).Scan(&until, &databaseNow)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, domain.ErrUnauthorized
	}
	if err != nil {
		return time.Time{}, err
	}
	if s.ExpiresAt.Before(until) {
		until = s.ExpiresAt
	}
	if !until.After(databaseNow) || !until.After(now) {
		return time.Time{}, domain.ErrUnauthorized
	}
	return until, nil
}
