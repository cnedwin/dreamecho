package postgres

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

func (*MembershipReader) VerifyDevelopmentSession(ctx context.Context, s domain.AcceptedJobAuthorization, membershipID string, expectedUntil time.Time) error {
	if s.Validate() != nil || expectedUntil.IsZero() {
		return domain.ErrUnauthorized
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var active bool
	var epoch, version uint64
	var until time.Time
	e = tx.QueryRow(ctx, `SELECT c.active,c.session_epoch,c.authorization_version,m.valid_until FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region) WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 AND m.membership_id=$4 AND m.role_name='PLAYER' AND m.authorization_version=c.authorization_version FOR SHARE OF c,m`, s.TenantID, s.PrincipalID, s.Region, membershipID).Scan(&active, &epoch, &version, &until)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.ErrUnauthorized
	}
	if e != nil {
		return e
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return e
	}
	if !active || epoch != s.SessionEpoch || version != s.AuthorizationVersion || !until.Equal(expectedUntil) || !until.After(now) {
		return domain.ErrUnauthorized
	}
	return nil
}
