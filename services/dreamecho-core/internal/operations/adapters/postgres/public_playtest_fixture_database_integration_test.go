//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func privatePlaytestRegisterOwnedDatabase(t *testing.T, parent *pgxpool.Pool, name string, oid uint32) {
	t.Helper()
	directory, nonce := os.Getenv("DREAMECHO_CORE_FIXTURE_RECEIPTS"), os.Getenv("DREAMECHO_CORE_FIXTURE_NONCE")
	if directory == "" && nonce == "" {
		return
	}
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(nonce) || !regexp.MustCompile(`^dreamecho_d1_playtest_http_[0-9a-f]{32}$`).MatchString(name) {
		t.Fatal("explicit owned Core fixture receipt directory required")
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
	expectedOID, e := strconv.ParseUint(os.Getenv("DREAMECHO_CORE_FIXTURE_PARENT_OID"), 10, 32)
	if e != nil || parentName != parent.Config().ConnConfig.Database || parentOID == 0 || uint64(parentOID) != expectedOID {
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
	if _, e = file.Write(raw); e == nil {
		e = file.Sync()
	}
	closeError := file.Close()
	if e != nil || closeError != nil {
		t.Fatal("durable owned Core fixture receipt required", e, closeError)
	}
}

// Each HTTP fixture owns a real database rather than enlarging the product's
// 32-pair registry budget. Only this test runner's explicit loopback scratch
// database may be a parent. Every migration is executed from reviewed source.
func privatePlaytestOwnedDatabase(t *testing.T) {
	t.Helper()
	parentDSN := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if os.Getenv("DREAMECHO_CORE_FIXTURE_RECEIPTS") != "" || os.Getenv("DREAMECHO_CORE_FIXTURE_NONCE") != "" {
		// A nested fixture may inherit a test-scoped DSN. Database creation and
		// ownership receipts must keep using the runner's verified root.
		parentDSN = os.Getenv("DREAMECHO_CORE_FIXTURE_PARENT_URL")
		if parentDSN == "" {
			t.Fatal("explicit owned Core fixture parent connection required")
		}
	}
	parent, e := pgxpool.New(context.Background(), parentDSN)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(parent.Close)
	pc := parent.Config().ConnConfig
	if !strings.HasPrefix(pc.Database, "dreamecho_d1_") || (pc.Host != "127.0.0.1" && pc.Host != "localhost" && pc.Host != "::1") {
		t.Fatal("explicit owned loopback scratch parent required")
	}
	var random [16]byte
	if _, e = rand.Read(random[:]); e != nil {
		t.Fatal(e)
	}
	name := "dreamecho_d1_playtest_http_" + hex.EncodeToString(random[:])
	quoted := pgx.Identifier{name}.Sanitize()
	privatePlaytestRegisterOwnedDatabase(t, parent, name, 0)
	if _, e = parent.Exec(context.Background(), "CREATE DATABASE "+quoted); e != nil {
		t.Fatal(e)
	}
	var originalOID uint32
	if e = parent.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&originalOID); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		var oid uint32
		if e := parent.QueryRow(context.Background(), `SELECT oid FROM pg_database WHERE datname=$1`, name).Scan(&oid); e != nil || oid != originalOID || originalOID == 0 {
			t.Errorf("owned fixture database identity changed; no drop: %v", e)
			return
		}
		if _, e := parent.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
	})
	privatePlaytestRegisterOwnedDatabase(t, parent, name, originalOID)
	config := parent.Config().Copy()
	config.ConnConfig.Database = name
	admin, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(admin.Close)
	root, e := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	paths, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil || len(paths) == 0 {
		t.Fatal("canonical migration source inventory required", e)
	}
	sort.Strings(paths)
	snapshots := make([][]byte, len(paths))
	for n, path := range paths {
		if !strings.HasPrefix(filepath.Base(path), fmt.Sprintf("%04d_", n+1)) {
			t.Fatal("migration source must have one contiguous canonical sequence", filepath.Base(path))
		}
		snapshots[n], e = os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
	}
	tx, e := admin.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	for n, raw := range snapshots {
		if _, e = tx.Exec(context.Background(), string(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))); e != nil {
			t.Fatal("actual fixture migration", filepath.Base(paths[n]), e)
		}
	}
	after, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	sort.Strings(after)
	if len(after) != len(paths) {
		t.Fatal("migration source inventory changed during fixture creation")
	}
	for n, path := range after {
		raw, e := os.ReadFile(path)
		if e != nil || path != paths[n] || !bytes.Equal(raw, snapshots[n]) {
			t.Fatal("migration source bytes changed during fixture creation", filepath.Base(path), e)
		}
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal("actual fixture DDL commit", e)
	}
	// t.Setenv restores the runner's parent after child fixture pools/roles close.
	// These fixtures are intentionally serial Go tests, never t.Parallel.
	// pgx Config.ConnString preserves its original parse input. Changing the
	// Database field only affects NewWithConfig; publishing ConnString would
	// silently send new fixture pools back to the shared parent database.
	ownedDSN := pc.ConnString()
	if strings.HasPrefix(ownedDSN, "postgres://") || strings.HasPrefix(ownedDSN, "postgresql://") {
		parsed, e := url.Parse(ownedDSN)
		if e != nil {
			t.Fatal("parse owned fixture URL")
		}
		parsed.Path, parsed.RawPath = "/"+name, ""
		query := parsed.Query()
		query.Del("database")
		query.Set("dbname", name)
		parsed.RawQuery = query.Encode()
		ownedDSN = parsed.String()
	} else {
		// The generated name contains only safe identifier characters, and
		// pgx uses the final occurrence of a keyword connection setting.
		ownedDSN += " dbname=" + name
	}
	t.Setenv("DREAMECHO_CORE_TEST_DATABASE_URL", ownedDSN)
	actual, e := pgxpool.New(context.Background(), os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(actual.Close)
	var actualName string
	var pairs int
	if e = actual.QueryRow(context.Background(), `SELECT current_database(),(SELECT count(*) FROM dreamecho_identity.playtest_pair_assignments)`).Scan(&actualName, &pairs); e != nil || actualName != name || pairs != 0 {
		t.Fatal("published fixture DSN must resolve to its own empty registry", "expected", name, "actual", actualName, "pairs", pairs, e)
	}
	t.Log("Actual owned playtest fixture database", actualName, "starts with pair registry", pairs)
}
