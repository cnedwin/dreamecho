//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	identity "dreamecho.local/core/internal/identity/adapters/postgres"
	"dreamecho.local/core/internal/identity/domain"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/hex"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"testing"
	"time"
)

func sessionID(kind, suffix string) string { return "de_" + kind + "_" + strings.Repeat(suffix, 26) }
func identityFixture(t *testing.T, suffix string) (*pgxpool.Pool, *platform.Manager, domain.Session) {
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
	manager, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	session := domain.Session{TenantID: sessionID("tenant", suffix), PrincipalID: sessionID("principal", suffix), Region: "identity-" + suffix, SessionEpoch: 1, AuthorizationVersion: 1, Roles: []domain.Role{domain.Player}, IssuedAt: now.Add(-time.Second), ExpiresAt: now.Add(20 * time.Minute)}
	_, err = manager.Within(context.Background(), platform.Scope{TenantID: session.TenantID, PrincipalID: session.PrincipalID, Region: session.Region}, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, query := range []string{`INSERT INTO dreamecho_identity.principals(tenant_id,principal_id,region)VALUES($1,$2,$3)`, `INSERT INTO dreamecho_identity.session_controls(tenant_id,principal_id,region,session_epoch,authorization_version,active)VALUES($1,$2,$3,1,1,true)`} {
			if _, e := tx.Exec(ctx, query, session.TenantID, session.PrincipalID, session.Region); e != nil {
				return e
			}
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'PLAYER',1,$5)`, session.TenantID, session.PrincipalID, session.Region, sessionID("membership", suffix), now.Add(time.Hour))
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool, manager, session
}
func authorize(t *testing.T, m *platform.Manager, s domain.Session) error {
	t.Helper()
	_, e := m.Within(context.Background(), platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, func(ctx context.Context) error {
		return identity.NewMembershipReader().Authorize(ctx, s, domain.Player, time.Now().UTC())
	})
	return e
}
func TestCurrentMembershipRequiresExactEpochAndOwner(t *testing.T) {
	pool, m, s := identityFixture(t, "7")
	if err := authorize(t, m, s); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*domain.Session){"epoch": func(v *domain.Session) { v.SessionEpoch++ }, "authorization": func(v *domain.Session) { v.AuthorizationVersion++ }, "principal": func(v *domain.Session) { v.PrincipalID = sessionID("principal", "8") }, "region": func(v *domain.Session) { v.Region = "other-region" }, "role": func(v *domain.Session) { v.Roles = []domain.Role{domain.Operator} }} {
		t.Run(name, func(t *testing.T) {
			v := s.Clone()
			change(&v)
			if !errors.Is(authorize(t, m, v), domain.ErrUnauthorized) {
				t.Fatal("stale or foreign authority accepted")
			}
		})
	}
	if _, err := pool.Exec(context.Background(), `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()-interval '1 second' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, s.TenantID, s.PrincipalID, s.Region); err != nil {
		t.Fatal(err)
	}
	if authorize(t, m, s) == nil {
		t.Fatal("expired current membership accepted")
	}
}
func TestMembershipLockSerializesRevocationWithProtectedTransaction(t *testing.T) {
	pool, m, s := identityFixture(t, "8")
	started := make(chan struct{})
	done := make(chan error, 1)
	_, err := m.Within(context.Background(), platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}, func(ctx context.Context) error {
		if e := identity.NewMembershipReader().Authorize(ctx, s, domain.Player, time.Now().UTC()); e != nil {
			return e
		}
		go func() {
			close(started)
			_, e := pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET session_epoch=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, s.TenantID, s.PrincipalID, s.Region)
			done <- e
		}()
		<-started
		select {
		case e := <-done:
			t.Fatalf("revocation bypassed live authorization lock: %v", e)
		case <-time.After(50 * time.Millisecond):
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("revocation did not finish after commit")
	}
	if authorize(t, m, s) == nil {
		t.Fatal("old epoch remained authorized")
	}
	if _, err = pool.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET session_epoch=1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, s.TenantID, s.PrincipalID, s.Region); err == nil {
		t.Fatal("epoch rollback accepted")
	}
}
func TestMembershipChecksThroughNonOwnerNonBypassLogin(t *testing.T) {
	admin, _, s := identityFixture(t, "9")
	var nonce [8]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		t.Fatal(e)
	}
	role := "dreamecho_identity_test_" + hex.EncodeToString(nonce[:])
	var passwordBytes [32]byte
	if _, err := rand.Read(passwordBytes[:]); err != nil {
		t.Fatal("fixture password generation failed")
	}
	password := hex.EncodeToString(passwordBytes[:])
	quoted := pgx.Identifier{role}.Sanitize()
	if _, err := admin.Exec(context.Background(), "CREATE ROLE "+quoted+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DROP ROLE "+quoted) })
	if _, err := admin.Exec(context.Background(), "GRANT dreamecho_core TO "+quoted); err != nil {
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.User = role
	config.ConnConfig.Password = password
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if composition.ValidateApplicationConnection(context.Background(), pool) != nil {
		t.Fatal("safe Core application identity rejected")
	}
	if composition.ValidateApplicationConnection(context.Background(), admin) == nil {
		t.Fatal("administrator admitted to running Core")
	}
	disguised, err := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	disguised.ConnConfig.RuntimeParams["role"] = role
	disguisedPool, err := pgxpool.NewWithConfig(context.Background(), disguised)
	if err != nil {
		t.Fatal(err)
	}
	defer disguisedPool.Close()
	if composition.ValidateApplicationConnection(context.Background(), disguisedPool) == nil {
		t.Fatal("administrator masked by startup SET ROLE admitted")
	}
	var unsafe bool
	if err = pool.QueryRow(context.Background(), `SELECT rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication FROM pg_roles WHERE rolname=current_user`).Scan(&unsafe); err != nil || unsafe {
		t.Fatalf("unsafe application login: %v", err)
	}
	m, err := platform.NewManager(pool, platform.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if err = authorize(t, m, s); err != nil {
		t.Fatal(err)
	}
	foreign := s.Clone()
	foreign.Region = "foreign-region"
	if authorize(t, m, foreign) == nil {
		t.Fatal("RLS allowed foreign owner")
	}
}
