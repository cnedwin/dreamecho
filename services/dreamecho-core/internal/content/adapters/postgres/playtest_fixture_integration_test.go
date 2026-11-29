//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func registerOwnedGrantDatabase(t *testing.T, parent *pgxpool.Pool, name string, oid uint32) {
	t.Helper()
	directory, nonce := os.Getenv("DREAMECHO_CORE_FIXTURE_RECEIPTS"), os.Getenv("DREAMECHO_CORE_FIXTURE_NONCE")
	if directory == "" && nonce == "" {
		return
	}
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(nonce) || !regexp.MustCompile(`^dreamecho_grant_[0-9a-f]{16}$`).MatchString(name) {
		t.Fatal("explicit owned Core fixture receipt identity required")
	}
	for path := directory; ; path = filepath.Dir(path) {
		info, e := os.Lstat(path)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatal("owned Core fixture receipt directory is not plain")
		}
		if filepath.Dir(path) == path {
			break
		}
	}
	var parentName string
	var parentOID uint32
	if e := parent.QueryRow(context.Background(), `SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database())`).Scan(&parentName, &parentOID); e != nil {
		t.Fatal(e)
	}
	if !strings.HasPrefix(parentName, "dreamecho_d1_") || parentOID == 0 {
		t.Fatal("actual owned Core parent identity required")
	}
	kind, suffix := "dreamecho.core-test.fixture-intent.v1", ".pending.json"
	value := map[string]any{"name": name, "parentName": parentName, "parentOID": parentOID, "nonce": nonce}
	if oid != 0 {
		kind, suffix, value["actualOID"] = "dreamecho.core-test.fixture.v1", ".complete.json", oid
	}
	value["kind"] = kind
	raw, e := json.Marshal(value)
	if e != nil || len(raw) > 4096 {
		t.Fatal("bounded owned Core fixture receipt required", e)
	}
	file, e := os.OpenFile(filepath.Join(directory, name+suffix), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		t.Fatal(e)
	}
	written, e := file.Write(raw)
	if e == nil && written != len(raw) {
		e = io.ErrShortWrite
	}
	if e == nil {
		e = file.Sync()
	}
	closeError := file.Close()
	if e != nil || closeError != nil {
		t.Fatal("durable owned Core fixture receipt required", e, closeError)
	}
}

// The product registry's32-pair cap is preserved. Integration cases get an owned
// disposable database rather than weakening a real capacity rule for the suite.
func isolateGrantDatabase(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	parentDSN := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	outer, e := pgxpool.New(ctx, parentDSN)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(outer.Close)
	if !strings.HasPrefix(outer.Config().ConnConfig.Database, "dreamecho_d1_") {
		t.Fatal("owned disposable Core database required")
	}
	sum := sha256.Sum256([]byte(t.Name() + outer.Config().ConnConfig.Database))
	name := "dreamecho_grant_" + hex.EncodeToString(sum[:8])
	quoted := pgx.Identifier{name}.Sanitize()
	registerOwnedGrantDatabase(t, outer, name, 0)
	if _, e = outer.Exec(ctx, "CREATE DATABASE "+quoted); e != nil {
		t.Fatal(e)
	}
	var oid uint32
	if e = outer.QueryRow(ctx, `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&oid); e != nil {
		t.Fatal(e)
	}
	// ConnString() returns pgx's original parse input, not edited Config fields.
	// Build a new parse input while preserving all existing connection options.
	actualDSN := parentDSN + " dbname='" + name + "'"
	if strings.HasPrefix(parentDSN, "postgres://") || strings.HasPrefix(parentDSN, "postgresql://") {
		u, err := url.Parse(parentDSN)
		if err != nil {
			t.Fatal(err)
		}
		u.Path = "/" + name
		u.RawPath = ""
		q := u.Query()
		q.Del("dbname")
		q.Del("database")
		u.RawQuery = q.Encode()
		actualDSN = u.String()
	}
	cfg, e := pgxpool.ParseConfig(actualDSN)
	if e != nil {
		t.Fatal(e)
	}
	if cfg.ConnConfig.Database != name || cfg.ConnConfig.Host != outer.Config().ConnConfig.Host || cfg.ConnConfig.Port != outer.Config().ConnConfig.Port || cfg.ConnConfig.User != outer.Config().ConnConfig.User {
		t.Fatal("actual child connection input changed unrelated identity or failed to select child")
	}
	admin, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		admin.Close()
		var actual uint32
		if e := outer.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&actual); e != nil || actual != oid {
			t.Errorf("owned grant database identity changed: %v", e)
			return
		}
		if _, e := outer.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
	})
	registerOwnedGrantDatabase(t, outer, name, oid)
	files, e := filepath.Glob(filepath.Join("..", "..", "..", "..", "..", "..", "migrations", "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	sort.Strings(files)
	for _, p := range files {
		raw, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		tx, e := admin.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, string(raw)); e != nil {
			tx.Rollback(ctx)
			t.Fatal(filepath.Base(p), e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
	}
	var actualDB string
	var actualOID uint32
	var pairs int
	if e = admin.QueryRow(ctx, `SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database()),(SELECT count(*) FROM dreamecho_identity.playtest_pair_assignments)`).Scan(&actualDB, &actualOID, &pairs); e != nil || actualDB != name || actualOID != oid || pairs != 0 {
		t.Fatal("actual migrated child is not isolated", actualDB, actualOID, pairs, e)
	}
	t.Setenv("DREAMECHO_CORE_TEST_DATABASE_URL", actualDSN)
	return name
}
