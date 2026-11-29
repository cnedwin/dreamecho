//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
)

// A real nonowner PostgreSQL mechanism probe, not a product authorization test.
// WHERE needs SELECT RLS; an unconditional DELETE uses only its DELETE policies.
func TestCleanupNoWhereDeleteMechanismProbe(t *testing.T) {
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close()
	sum := sha256.Sum256([]byte(admin.Config().ConnConfig.Database))
	login := "cleanup_probe_" + hex.EncodeToString(sum[:8])
	ident := pgx.Identifier{login}.Sanitize()
	password := fixtureLoginPassword(t)
	if _, e = admin.Exec(ctx, "CREATE ROLE "+ident+" LOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS PASSWORD '"+password+"'"); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := admin.Exec(ctx, "DROP OWNED BY "+ident+";DROP ROLE "+ident); e != nil {
			t.Error(e)
		}
	}()
	if _, e = admin.Exec(ctx, "CREATE TABLE dreamecho_operations.cleanup_probe_body(id int PRIMARY KEY,body text NOT NULL);ALTER TABLE dreamecho_operations.cleanup_probe_body ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_operations.cleanup_probe_body FORCE ROW LEVEL SECURITY;INSERT INTO dreamecho_operations.cleanup_probe_body VALUES(1,'revoked private'),(2,'independent input');GRANT USAGE ON SCHEMA dreamecho_operations TO "+ident+";GRANT SELECT,DELETE ON dreamecho_operations.cleanup_probe_body TO "+ident+";CREATE POLICY probe_owner ON dreamecho_operations.cleanup_probe_body TO "+ident+" USING(true);CREATE POLICY probe_body_current ON dreamecho_operations.cleanup_probe_body AS RESTRICTIVE FOR SELECT TO "+ident+" USING(false);CREATE POLICY probe_exact_delete ON dreamecho_operations.cleanup_probe_body AS RESTRICTIVE FOR DELETE TO "+ident+" USING(id=1)"); e != nil {
		t.Fatal(e)
	}
	defer admin.Exec(ctx, `DROP TABLE dreamecho_operations.cleanup_probe_body`)
	cfg := admin.Config().Copy()
	cfg.ConnConfig.User = login
	cfg.ConnConfig.Password = password
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	tag, e := p.Exec(ctx, `DELETE FROM dreamecho_operations.cleanup_probe_body WHERE id=1`)
	if e != nil || tag.RowsAffected() != 0 {
		t.Fatal("WHERE did not retain restrictive SELECT", tag, e)
	}
	tag, e = p.Exec(ctx, `DELETE FROM dreamecho_operations.cleanup_probe_body`)
	if e != nil || tag.RowsAffected() != 1 {
		t.Fatal("noWHERE failed to apply exact DELETE-only authority", tag, e)
	}
	var n int
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM dreamecho_operations.cleanup_probe_body WHERE id=2 AND body='independent input'`).Scan(&n); e != nil || n != 1 {
		t.Fatal("independent body was deleted", n, e)
	}
}

func TestCleanupProtectedTables(t *testing.T) {
	p, e := pgxpool.New(context.Background(), os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	for _, n := range []string{"playtest_cleanup_jobs", "playtest_cleanup_receipts"} {
		var ok bool
		e = p.QueryRow(context.Background(), `SELECT coalesce((SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid=to_regclass($1)),false)`, "dreamecho_operations."+n).Scan(&ok)
		if e != nil || !ok {
			t.Fatalf("cleanup table %s absent or not FORCE RLS: %v", n, e)
		}
	}
}
