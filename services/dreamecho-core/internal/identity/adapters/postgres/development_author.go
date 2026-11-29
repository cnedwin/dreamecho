package postgres

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

func (*MembershipReader) InitializeDevelopmentAuthorSession(ctx context.Context, s domain.Session, membership string) error {
	if len(s.Roles) != 1 || s.Roles[0] != domain.Author || s.Validate(s.IssuedAt) != nil {
		return domain.ErrUnauthorized
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active) VALUES($1,$2,$3,$4,$5,true)`, s.TenantID, s.PrincipalID, s.Region, s.SessionEpoch, s.AuthorizationVersion); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'AUTHOR',$5,$6)`, s.TenantID, s.PrincipalID, s.Region, membership, s.AuthorizationVersion, s.ExpiresAt)
	return err
}

func (*MembershipReader) VerifyDevelopmentAuthorSession(ctx context.Context, s domain.Session, membership string) error {
	if len(s.Roles) != 1 || s.Roles[0] != domain.Author || s.Validate(s.IssuedAt) != nil {
		return domain.ErrUnauthorized
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	var active bool
	var epoch, version uint64
	var until time.Time
	err = tx.QueryRow(ctx, `SELECT c.active,c.session_epoch,c.authorization_version,m.valid_until FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region) WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3 AND m.membership_id=$4 AND m.role_name='AUTHOR' AND m.authorization_version=c.authorization_version FOR SHARE OF c,m`, s.TenantID, s.PrincipalID, s.Region, membership).Scan(&active, &epoch, &version, &until)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	var databaseNow time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&databaseNow); err != nil {
		return err
	}
	if !active || epoch != s.SessionEpoch || version != s.AuthorizationVersion || !until.Equal(s.ExpiresAt) || !until.After(databaseNow) {
		return domain.ErrUnauthorized
	}
	return nil
}
