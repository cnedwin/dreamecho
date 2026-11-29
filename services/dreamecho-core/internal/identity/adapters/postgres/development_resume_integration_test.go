//go:build integration

package postgres_test

import (
	"context"
	adapter "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"testing"
	"time"
)

func TestDevelopmentResumeVerifiesExactExistingAccountWithoutRepair(t *testing.T) {
	pool, manager, session := identityFixture(t, "j")
	service := identity.NewService(nil, adapter.NewMembershipReader())
	scope := platform.Scope{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region}
	var until time.Time
	if e := pool.QueryRow(context.Background(), `SELECT valid_until FROM dreamecho_identity.memberships WHERE membership_id=$1`, sessionID("membership", "j")).Scan(&until); e != nil {
		t.Fatal(e)
	}
	original := identity.DevelopmentAccount{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region, MembershipID: sessionID("membership", "j"), SessionEpoch: session.SessionEpoch, AuthorizationVersion: session.AuthorizationVersion, ExpiresAt: until}
	verify := func(value identity.DevelopmentAccount) error {
		_, e := manager.Within(context.Background(), scope, func(ctx context.Context) error { return service.VerifyDevelopmentAccount(ctx, value, true) })
		return e
	}
	if e := verify(original); e != nil {
		t.Fatal(e)
	}
	changes := map[string]func(*identity.DevelopmentAccount){"changed membership": func(c *identity.DevelopmentAccount) { c.MembershipID = sessionID("membership", "k") }, "extended expiry": func(c *identity.DevelopmentAccount) { c.ExpiresAt = c.ExpiresAt.Add(time.Minute) }, "shortened expiry": func(c *identity.DevelopmentAccount) { c.ExpiresAt = c.ExpiresAt.Add(-time.Minute) }, "changed epoch": func(c *identity.DevelopmentAccount) { c.SessionEpoch++ }, "changed authorization": func(c *identity.DevelopmentAccount) { c.AuthorizationVersion++ }}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			value := original
			change(&value)
			if verify(value) == nil {
				t.Fatal("changed original metadata accepted")
			}
		})
	}
	if _, e := pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, session.TenantID, session.PrincipalID, session.Region); e != nil {
		t.Fatal(e)
	}
	if verify(original) == nil {
		t.Fatal("disabled account reopened")
	}
	var active bool
	var epoch, version uint64
	var actualUntil time.Time
	if e := pool.QueryRow(context.Background(), `SELECT c.active,c.session_epoch,c.authorization_version,m.valid_until FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region) WHERE c.tenant_id=$1 AND c.principal_id=$2 AND c.region=$3`, session.TenantID, session.PrincipalID, session.Region).Scan(&active, &epoch, &version, &actualUntil); e != nil {
		t.Fatal(e)
	}
	if active || epoch != original.SessionEpoch || version != original.AuthorizationVersion || !actualUntil.Equal(until) {
		t.Fatal("resume repaired or extended disabled authority")
	}
	if _, e := pool.Exec(context.Background(), `DELETE FROM dreamecho_identity.memberships WHERE membership_id=$1`, original.MembershipID); e != nil {
		t.Fatal(e)
	}
	if verify(original) == nil {
		t.Fatal("missing membership recreated")
	}
}
