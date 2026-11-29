package postgres

import (
	"context"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (r *MembershipReader) InitializeDevelopmentSession(ctx context.Context, s domain.Session, membership string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region) VALUES($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active) VALUES($1,$2,$3,$4,$5,true)`, s.TenantID, s.PrincipalID, s.Region, s.SessionEpoch, s.AuthorizationVersion); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) VALUES($1,$2,$3,$4,'PLAYER',$5,$6)`, s.TenantID, s.PrincipalID, s.Region, membership, s.AuthorizationVersion, s.ExpiresAt)
	return e
}
