//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/base32"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"testing"
	"time"
)

// These tests share the package's disposable parent database with older fixed-ID
// fixtures. Give each new fixture a fresh tenant namespace, including repeat runs.
func operatorIdentityFixture(t *testing.T) (*pgxpool.Pool, domain.Session) {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("real disposable PostgreSQL required")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var database string
	if err = pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&database); err != nil || !strings.HasPrefix(database, "dreamecho_d1_") {
		t.Fatal("refusing non-disposable database")
	}
	var raw [16]byte
	if _, err = rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	suffix := base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding).EncodeToString(raw[:])
	now := time.Now().UTC().Truncate(time.Microsecond)
	account := identity.DevelopmentAccount{TenantID: "de_tenant_" + suffix, PrincipalID: "de_principal_" + suffix, MembershipID: "de_membership_" + suffix, Region: "operator-fixture", SessionEpoch: 1, AuthorizationVersion: 1, ExpiresAt: now.Add(30 * time.Minute)}
	manager, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewService(nil, identityDB.NewMembershipReader())
	_, err = manager.Within(context.Background(), platform.Scope{TenantID: account.TenantID, PrincipalID: account.PrincipalID, Region: account.Region}, func(tx context.Context) error { return service.InitializeDevelopmentAccount(tx, account, true, now) })
	if err != nil {
		t.Fatal(err)
	}
	return pool, domain.Session{TenantID: account.TenantID, PrincipalID: account.PrincipalID, Region: account.Region, SessionEpoch: account.SessionEpoch, AuthorizationVersion: account.AuthorizationVersion, Roles: []domain.Role{domain.Player}, IssuedAt: now, ExpiresAt: account.ExpiresAt}
}

func TestDevelopmentOperatorResumeRejectsEveryAuthorityMutationWithoutWrites(t *testing.T) {
	admin, player := operatorIdentityFixture(t)
	pool := roleBoundaryPool(t, admin)
	manager, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewService(nil, identityDB.NewMembershipReader())
	for index, change := range []struct{ name, sql string }{
		{"inactive", `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`},
		{"epoch", `UPDATE dreamecho_identity.session_controls SET session_epoch=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`},
		{"authorization", `UPDATE dreamecho_identity.session_controls SET authorization_version=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`},
		{"membership_expiry", `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()-interval '1 second' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`},
		{"membership_removed", `DELETE FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`},
		{"mixed_role", `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until) SELECT tenant_id,principal_id,region,'de_membership_'||repeat('z',26),'AUTHOR',authorization_version,valid_until FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`},
	} {
		t.Run(change.name, func(t *testing.T) {
			now := time.Now().UTC().Truncate(time.Microsecond)
			suffix := string("123456"[index])
			c := identity.DevelopmentAccount{TenantID: player.TenantID, PrincipalID: sessionID("principal", suffix), MembershipID: sessionID("membership", suffix), Region: player.Region, SessionEpoch: 1, AuthorizationVersion: 1, ExpiresAt: now.Add(20 * time.Minute)}
			within := func(fn func(context.Context) error) error {
				_, e := manager.Within(context.Background(), platform.Scope{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region}, fn)
				return e
			}
			if e := within(func(tx context.Context) error { return service.InitializeDevelopmentOperatorAccount(tx, c, true, now) }); e != nil {
				t.Fatal(e)
			}
			if e := within(func(tx context.Context) error { return service.VerifyDevelopmentOperatorAccount(tx, c, true) }); e != nil {
				t.Fatal(e)
			}
			if _, e := admin.Exec(context.Background(), change.sql, c.TenantID, c.PrincipalID, c.Region); e != nil {
				t.Fatal(e)
			}
			snapshot := func() string {
				var value string
				e := admin.QueryRow(context.Background(), `SELECT jsonb_build_object('controls',(SELECT to_jsonb(c) FROM dreamecho_identity.session_controls c WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),'memberships',(SELECT coalesce(jsonb_agg(to_jsonb(m) ORDER BY membership_id),'[]'::jsonb) FROM dreamecho_identity.memberships m WHERE tenant_id=$1 AND principal_id=$2 AND region=$3))::text`, c.TenantID, c.PrincipalID, c.Region).Scan(&value)
				if e != nil {
					t.Fatal(e)
				}
				return value
			}
			before := snapshot()
			if e := within(func(tx context.Context) error { return service.VerifyDevelopmentOperatorAccount(tx, c, true) }); e == nil {
				t.Fatal("mutated authority resumed")
			}
			if snapshot() != before {
				t.Fatal("readonly resume repaired authority")
			}
		})
	}
}

func TestDevelopmentOperatorResumeUsesDatabaseClock(t *testing.T) {
	admin, player := operatorIdentityFixture(t)
	pool := roleBoundaryPool(t, admin)
	manager, e := platform.NewManager(pool, platform.DefaultOptions())
	if e != nil {
		t.Fatal(e)
	}
	service := identity.NewService(nil, identityDB.NewMembershipReader())
	now := time.Now().UTC().Truncate(time.Microsecond)
	c := identity.DevelopmentAccount{TenantID: player.TenantID, PrincipalID: sessionID("principal", "t"), MembershipID: sessionID("membership", "t"), Region: player.Region, SessionEpoch: 1, AuthorizationVersion: 1, ExpiresAt: now.Add(500 * time.Millisecond)}
	within := func(fn func(context.Context) error) error {
		_, e := manager.Within(context.Background(), platform.Scope{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Region: c.Region}, fn)
		return e
	}
	if e = within(func(tx context.Context) error { return service.InitializeDevelopmentOperatorAccount(tx, c, true, now) }); e != nil {
		t.Fatal(e)
	}
	// Wait on the database clock, never a forged future caller time.
	if _, e = admin.Exec(context.Background(), `SELECT pg_sleep(greatest(0,extract(epoch FROM $1::timestamptz-clock_timestamp()))+0.01)`, c.ExpiresAt); e != nil {
		t.Fatal(e)
	}
	if e = within(func(tx context.Context) error { return service.VerifyDevelopmentOperatorAccount(tx, c, true) }); e == nil {
		t.Fatal("expired original operator resumed")
	}
}

func TestDevelopmentOperatorFixtureIsDistinctAndResumeNeverGrantsOrRenews(t *testing.T) {
	admin, player := operatorIdentityFixture(t)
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
		return service.InitializeDevelopmentOperatorAccount(ctx, account, false, now)
	}); err == nil {
		t.Fatal("implicit OPERATOR fixture")
	}
	if err = within(account, func(ctx context.Context) error {
		return service.InitializeDevelopmentOperatorAccount(ctx, account, true, now)
	}); err != nil {
		t.Fatal(err)
	}
	if err = within(account, func(ctx context.Context) error { return service.VerifyDevelopmentOperatorAccount(ctx, account, true) }); err != nil {
		t.Fatal(err)
	}
	if err = within(account, func(ctx context.Context) error {
		return service.InitializeDevelopmentOperatorAccount(ctx, account, true, now)
	}); err == nil {
		t.Fatal("OPERATOR seed reused existing account")
	}
	playerCollision := account
	playerCollision.PrincipalID = player.PrincipalID
	if err = within(playerCollision, func(ctx context.Context) error {
		return service.InitializeDevelopmentOperatorAccount(ctx, playerCollision, true, now)
	}); err == nil {
		t.Fatal("PLAYER upgraded by OPERATOR initializer")
	}
	author := account
	author.PrincipalID = sessionID("principal", "v")
	author.MembershipID = sessionID("membership", "v")
	if err = within(author, func(ctx context.Context) error {
		return service.InitializeDevelopmentAuthorAccount(ctx, author, true, now)
	}); err != nil {
		t.Fatal(err)
	}
	if err = within(author, func(ctx context.Context) error {
		return service.InitializeDevelopmentOperatorAccount(ctx, author, true, now)
	}); err == nil {
		t.Fatal("AUTHOR upgraded by OPERATOR initializer")
	}
	if err = within(author, func(ctx context.Context) error { return service.VerifyDevelopmentAuthorAccount(ctx, author, true) }); err != nil {
		t.Fatal("operator attempt changed original AUTHOR")
	}
	var leaked int
	if err = admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='OPERATOR'`, author.TenantID, author.PrincipalID, author.Region).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatal("AUTHOR gained OPERATOR")
	}
	var operators, players int
	if err = admin.QueryRow(context.Background(), `SELECT count(*) FILTER(WHERE role_name='OPERATOR'),count(*) FILTER(WHERE role_name='PLAYER') FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, account.TenantID, account.PrincipalID, account.Region).Scan(&operators, &players); err != nil || operators != 1 || players != 0 {
		t.Fatalf("OPERATOR role mixture %d %d %v", operators, players, err)
	}
	altered := account
	altered.ExpiresAt = altered.ExpiresAt.Add(time.Minute)
	if err = within(altered, func(ctx context.Context) error { return service.VerifyDevelopmentOperatorAccount(ctx, altered, true) }); err == nil {
		t.Fatal("resume extended original OPERATOR expiry")
	}
	if _, err = admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET authorization_version=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, account.TenantID, account.PrincipalID, account.Region); err != nil {
		t.Fatal(err)
	}
	if err = within(account, func(ctx context.Context) error { return service.VerifyDevelopmentOperatorAccount(ctx, account, true) }); err == nil {
		t.Fatal("resume repaired stale OPERATOR authorization version")
	}
	if _, err = admin.Exec(context.Background(), `DELETE FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, account.TenantID, account.PrincipalID, account.Region); err != nil {
		t.Fatal(err)
	}
	if err = within(account, func(ctx context.Context) error { return service.VerifyDevelopmentOperatorAccount(ctx, account, true) }); err == nil {
		t.Fatal("resume resurrected removed OPERATOR membership")
	}
	if err = admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, account.TenantID, account.PrincipalID, account.Region).Scan(&operators); err != nil || operators != 0 {
		t.Fatalf("readonly resume recreated OPERATOR membership %d %v", operators, err)
	}
	if err = admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='OPERATOR'`, player.TenantID, player.PrincipalID, player.Region).Scan(&operators); err != nil || operators != 0 {
		t.Fatal("PLAYER acquired OPERATOR membership")
	}
}
