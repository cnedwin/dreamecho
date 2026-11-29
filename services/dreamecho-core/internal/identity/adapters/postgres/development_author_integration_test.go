//go:build integration

package postgres_test

import (
	"context"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"testing"
	"time"
)

func TestDevelopmentAuthorFixtureIsDistinctAndResumeNeverGrantsOrRenews(t *testing.T) {
	admin, _, player := identityFixture(t, "p")
	pool := roleBoundaryPool(t, admin)
	manager, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewService(nil, identityDB.NewMembershipReader())
	now := time.Now().UTC().Truncate(time.Microsecond)
	account := identity.DevelopmentAccount{TenantID: player.TenantID, PrincipalID: sessionID("principal", "q"), Region: player.Region, MembershipID: sessionID("membership", "q"), SessionEpoch: 1, AuthorizationVersion: 1, ExpiresAt: now.Add(30 * time.Minute)}
	within := func(c identity.DevelopmentAccount, fn func(context.Context) error) error {
		_, err := manager.Within(context.Background(), platform.Scope{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region}, fn)
		return err
	}
	if err = within(account, func(ctx context.Context) error {
		return service.InitializeDevelopmentAuthorAccount(ctx, account, false, now)
	}); err == nil {
		t.Fatal("implicit AUTHOR fixture")
	}
	if err = within(account, func(ctx context.Context) error {
		return service.InitializeDevelopmentAuthorAccount(ctx, account, true, now)
	}); err != nil {
		t.Fatal(err)
	}
	if err = within(account, func(ctx context.Context) error { return service.VerifyDevelopmentAuthorAccount(ctx, account, true) }); err != nil {
		t.Fatal(err)
	}
	if err = within(account, func(ctx context.Context) error {
		return service.InitializeDevelopmentAuthorAccount(ctx, account, true, now)
	}); err == nil {
		t.Fatal("AUTHOR seed reused existing account")
	}
	playerCollision := account
	playerCollision.PrincipalID = player.PrincipalID
	if err = within(playerCollision, func(ctx context.Context) error {
		return service.InitializeDevelopmentAuthorAccount(ctx, playerCollision, true, now)
	}); err == nil {
		t.Fatal("PLAYER upgraded by AUTHOR initializer")
	}
	var authors, players int
	if err = admin.QueryRow(context.Background(), `SELECT count(*) FILTER(WHERE role_name='AUTHOR'),count(*) FILTER(WHERE role_name='PLAYER') FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, account.TenantID, account.PrincipalID, account.Region).Scan(&authors, &players); err != nil || authors != 1 || players != 0 {
		t.Fatalf("AUTHOR role mixture %d %d %v", authors, players, err)
	}
	altered := account
	altered.ExpiresAt = altered.ExpiresAt.Add(time.Minute)
	if err = within(altered, func(ctx context.Context) error { return service.VerifyDevelopmentAuthorAccount(ctx, altered, true) }); err == nil {
		t.Fatal("resume extended original AUTHOR expiry")
	}
	if _, err = admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET authorization_version=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, account.TenantID, account.PrincipalID, account.Region); err != nil {
		t.Fatal(err)
	}
	if err = within(account, func(ctx context.Context) error { return service.VerifyDevelopmentAuthorAccount(ctx, account, true) }); err == nil {
		t.Fatal("resume repaired stale AUTHOR authorization version")
	}
	if _, err = admin.Exec(context.Background(), `DELETE FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, account.TenantID, account.PrincipalID, account.Region); err != nil {
		t.Fatal(err)
	}
	if err = within(account, func(ctx context.Context) error { return service.VerifyDevelopmentAuthorAccount(ctx, account, true) }); err == nil {
		t.Fatal("resume resurrected removed AUTHOR membership")
	}
	if err = admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, account.TenantID, account.PrincipalID, account.Region).Scan(&authors); err != nil || authors != 0 {
		t.Fatalf("readonly resume recreated AUTHOR membership %d %v", authors, err)
	}
	if err = admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='AUTHOR'`, player.TenantID, player.PrincipalID, player.Region).Scan(&authors); err != nil || authors != 0 {
		t.Fatal("PLAYER acquired AUTHOR membership")
	}
}
