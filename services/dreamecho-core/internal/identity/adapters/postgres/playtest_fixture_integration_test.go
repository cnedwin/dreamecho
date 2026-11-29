//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/identity/adapters/development"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/identity/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type playtestIdentityFixture struct {
	t                         *testing.T
	admin, pool, alternate    *pgxpool.Pool
	manager, alternateManager *platform.Manager
	service                   *identity.Service
	sessions                  map[string]domain.Session
	subjects                  map[string]identity.Subject
	members                   map[string]string
	configurationHash         string
}

func newPlaytestIdentityFixture(t *testing.T, initialize bool) *playtestIdentityFixture {
	t.Helper()
	outer, e := pgxpool.New(context.Background(), os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(outer.Close)
	if !strings.HasPrefix(outer.Config().ConnConfig.Database, "dreamecho_d1_") {
		t.Fatal("owned disposable test runner required")
	}
	sum := sha256.Sum256([]byte(t.Name() + outer.Config().ConnConfig.Database))
	name := "dreamecho_playtest_identity_" + hex.EncodeToString(sum[:8])
	quoted := pgx.Identifier{name}.Sanitize()
	if _, e = outer.Exec(context.Background(), "CREATE DATABASE "+quoted); e != nil {
		t.Fatal(e)
	}
	var oid uint32
	if e = outer.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&oid); e != nil {
		t.Fatal(e)
	}
	config := outer.Config().Copy()
	config.ConnConfig.Database = name
	admin, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	f := &playtestIdentityFixture{t: t, admin: admin, sessions: map[string]domain.Session{}, subjects: map[string]identity.Subject{}, members: map[string]string{}}
	loginA, loginB := "dreamecho_playtest_a_"+hex.EncodeToString(sum[:8]), "dreamecho_playtest_b_"+hex.EncodeToString(sum[:8])
	t.Cleanup(func() {
		if f.pool != nil {
			f.pool.Close()
		}
		if f.alternate != nil {
			f.alternate.Close()
		}
		admin.Close()
		var actual uint32
		if e := outer.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&actual); e != nil || actual != oid {
			t.Errorf("owned database identity changed: %v", e)
			return
		}
		if _, e := outer.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
		for _, login := range []string{loginA, loginB} {
			if _, e := outer.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{login}.Sanitize()); e != nil {
				t.Error(e)
			}
		}
	})
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	files, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	sort.Strings(files)
	for _, path := range files {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		tx, e := admin.Begin(context.Background())
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(context.Background(), string(raw)); e != nil {
			tx.Rollback(context.Background())
			t.Fatal(filepath.Base(path), e)
		}
		if e = tx.Commit(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	var passwordBytes [32]byte
	if _, err := rand.Read(passwordBytes[:]); err != nil {
		t.Fatal("fixture password generation failed")
	}
	password := hex.EncodeToString(passwordBytes[:])
	for _, login := range []string{loginA, loginB} {
		id := pgx.Identifier{login}.Sanitize()
		if _, e = outer.Exec(context.Background(), "CREATE ROLE "+id+" LOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); e != nil {
			t.Fatal(e)
		}
		if _, e = outer.Exec(context.Background(), "GRANT dreamecho_core TO "+id); e != nil {
			t.Fatal(e)
		}
	}
	config.ConnConfig.User = loginA
	config.ConnConfig.Password = password
	f.pool, e = pgxpool.NewWithConfig(context.Background(), config.Copy())
	if e != nil {
		t.Fatal(e)
	}
	config.ConnConfig.User = loginB
	f.alternate, e = pgxpool.NewWithConfig(context.Background(), config.Copy())
	if e != nil {
		t.Fatal(e)
	}
	opts := platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second}
	f.manager, e = platform.NewManager(f.pool, opts)
	if e != nil {
		t.Fatal(e)
	}
	f.alternateManager, e = platform.NewManager(f.alternate, opts)
	if e != nil {
		t.Fatal(e)
	}
	issuer, e := development.NewIssuer(bytes.Repeat([]byte{27}, 32), true, 30*time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	f.service = identity.NewService(issuer, identityDB.NewMembershipReader())
	f.configurationHash = "sha256:" + hex.EncodeToString(sum[:])
	for _, who := range []string{"author", "viewer"} {
		role := domain.Author
		if who == "viewer" {
			role = domain.Player
		}
		now := time.Now().UTC()
		s := domain.Session{TenantID: f.id("tenant", ""), PrincipalID: f.id("principal", who), Region: "playtest-identity", SessionEpoch: 0, AuthorizationVersion: 1, Roles: []domain.Role{role}, IssuedAt: now.Add(-time.Second), ExpiresAt: now.Add(30 * time.Minute)}
		f.sessions[who] = s
		f.members[who] = f.id("membership", who)
		f.tx(who, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,0,1,true)`, s.TenantID, s.PrincipalID, s.Region); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships VALUES($1,$2,$3,$4,$5,1,clock_timestamp()+interval '30 minutes')`, s.TenantID, s.PrincipalID, s.Region, f.members[who], string(role)); e != nil {
				return e
			}
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,proof_hash,history_scope_hash,dispatch_budget_scope_hash,proof_expires_at,old_writer_fenced,ready) VALUES($1,$2,$3,1,'owned-disposable-identity-test',$4,pg_postmaster_start_time()::text,'SAME_AUTHORITY_CONTINUOUS',$5,$5,$5,clock_timestamp()+interval '30 minutes',true,true)`, s.TenantID, s.PrincipalID, s.Region, fmt.Sprint(oid), f.configurationHash)
			return e
		})
		token, e := issuer.Issue(s, now)
		if e != nil {
			t.Fatal(e)
		}
		f.subjects[who], e = f.service.Decode(token, now)
		if e != nil {
			t.Fatal(e)
		}
	}
	adminTx, e := admin.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = adminTx.Exec(context.Background(), `SET LOCAL ROLE dreamecho_migration_owner`); e != nil {
		t.Fatal(e)
	}
	s := f.sessions["author"]
	_, e = adminTx.Exec(context.Background(), `INSERT INTO dreamecho_identity.playtest_pair_assignments(tenant_id,region,author_principal_id,viewer_principal_id,author_membership_id,viewer_membership_id,core_login,configuration_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, s.TenantID, s.Region, s.PrincipalID, f.sessions["viewer"].PrincipalID, f.members["author"], f.members["viewer"], loginA, f.configurationHash)
	if e != nil {
		adminTx.Rollback(context.Background())
		t.Fatal(e)
	}
	if e = adminTx.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	if initialize {
		for _, who := range []string{"author", "viewer"} {
			f.tx(who, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				s := f.sessions[who]
				if _, e := tx.Exec(ctx, `SELECT dreamecho_identity.lock_playtest_witness_scope($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region); e != nil {
					return e
				}
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_identity.playtest_participant_witnesses(tenant_id,principal_id,region,author_principal_id,viewer_principal_id,participant_role)VALUES($1,$2,$3,$4,$5,$6)`, s.TenantID, s.PrincipalID, s.Region, f.sessions["author"].PrincipalID, f.sessions["viewer"].PrincipalID, string(s.Roles[0]))
				return e
			})
		}
	}
	return f
}
func (f *playtestIdentityFixture) id(kind, label string) string {
	sum := sha256.Sum256([]byte(f.t.Name() + f.admin.Config().ConnConfig.Database + kind + label))
	return "de_" + kind + "_" + hex.EncodeToString(sum[:])[:26]
}
func (f *playtestIdentityFixture) scope(who string) platform.Scope {
	s := f.sessions[who]
	return platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}
func (f *playtestIdentityFixture) tx(who string, fn func(context.Context) error) {
	f.t.Helper()
	k, e := f.manager.Within(context.Background(), f.scope(who), fn)
	if e != nil || k != platform.Committed {
		f.t.Fatalf("real paired identity UOW %s: %v", k, e)
	}
}
