package postgres

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

func (r *MembershipReader) AuthorizeAcceptedJob(ctx context.Context, original domain.AcceptedJobAuthorization) error {
	if original.Validate() != nil {
		return domain.ErrUnauthorized
	}
	if err := r.LockPlaytestReadBarrier(ctx, domain.PlaytestScope{TenantID: original.TenantID, PrincipalID: original.PrincipalID, Region: original.Region}); err != nil {
		return err
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	var authorized bool
	var validUntil time.Time
	err = tx.QueryRow(ctx, `SELECT c.active AND c.session_epoch=$4 AND c.authorization_version=$5,m.valid_until
	 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m
	 ON m.tenant_id=c.tenant_id AND m.principal_id=c.principal_id AND m.region=c.region
	 AND m.role_name='PLAYER' AND m.authorization_version=c.authorization_version
	 WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 FOR SHARE OF c,m`, original.TenantID, original.PrincipalID, original.Region, original.SessionEpoch, original.AuthorizationVersion).Scan(&authorized, &validUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if !authorized {
		return domain.ErrUnauthorized
	}
	// Hold both identity rows before reading the clock; an unchanged lock holder
	// can otherwise make a pre-wait expiry predicate stale without an EPQ recheck.
	var databaseNow time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&databaseNow); err != nil {
		return err
	}
	if !validUntil.After(databaseNow) {
		return domain.ErrUnauthorized
	}
	return nil
}
