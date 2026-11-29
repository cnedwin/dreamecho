//go:build integration

package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Schema-changing failure probes must not rename another package's relations.
func performanceIsolateSchemaMutation(t *testing.T) *pgxpool.Pool {
	t.Helper()
	parent := performanceStorageAdmin(t)
	pc := parent.Config().ConnConfig
	if pc.Host != "127.0.0.1" && pc.Host != "localhost" && pc.Host != "::1" {
		t.Fatal("explicit loopback scratch parent required")
	}
	var random [8]byte
	if _, e := rand.Read(random[:]); e != nil {
		t.Fatal(e)
	}
	name := "dreamecho_d1_commerce_" + hex.EncodeToString(random[:])
	quoted := pgx.Identifier{name}.Sanitize()
	// Reuse the existing durable intent/completion receipt protocol, so even
	// a stopped child is cleaned only through its proven creation identity.
	operationUpgradeReceipt(t, parent, name, 0)
	if _, e := parent.Exec(context.Background(), "CREATE DATABASE "+quoted); e != nil {
		t.Fatal(e)
	}
	var oid, owner uint32
	if e := parent.QueryRow(context.Background(), `SELECT oid,datdba FROM pg_database WHERE datname=$1`, name).Scan(&oid, &owner); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		var actualOID, actualOwner uint32
		if e := parent.QueryRow(context.Background(), `SELECT oid,datdba FROM pg_database WHERE datname=$1`, name).Scan(&actualOID, &actualOwner); e != nil || oid == 0 || actualOID != oid || actualOwner != owner {
			t.Errorf("owned schema fixture identity changed; no drop: %v", e)
			return
		}
		if _, e := parent.Exec(context.Background(), "DROP DATABASE "+quoted+" WITH(FORCE)"); e != nil {
			t.Error(e)
		}
	})
	operationUpgradeReceipt(t, parent, name, oid)
	config := parent.Config().Copy()
	config.ConnConfig.Database = name
	child, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(child.Close)
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	paths, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil || len(paths) == 0 {
		t.Fatal("canonical migration inventory required", e)
	}
	sort.Strings(paths)
	snapshots := make([][]byte, len(paths))
	for n, path := range paths {
		if !strings.HasPrefix(filepath.Base(path), fmt.Sprintf("%04d_", n+1)) {
			t.Fatal("contiguous canonical migrations required", filepath.Base(path))
		}
		snapshots[n], e = os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
	}
	tx, e := child.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	for n, raw := range snapshots {
		if _, e = tx.Exec(context.Background(), string(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))); e != nil {
			t.Fatal("actual schema fixture migration", filepath.Base(paths[n]), e)
		}
	}
	after, e := filepath.Glob(filepath.Join(root, "migrations", "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	sort.Strings(after)
	if len(after) != len(paths) {
		t.Fatal("migration inventory changed during fixture creation")
	}
	for n, path := range after {
		raw, e := os.ReadFile(path)
		if e != nil || path != paths[n] || !bytes.Equal(raw, snapshots[n]) {
			t.Fatal("migration source changed during fixture creation", filepath.Base(path), e)
		}
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal("actual schema fixture DDL commit", e)
	}
	// ConnString retains its original parse input, not a mutated Database field.
	// Publish a new DSN explicitly, then verify what all later fixture pools use.
	dsn := pc.ConnString()
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		parsed, e := url.Parse(dsn)
		if e != nil {
			t.Fatal(e)
		}
		parsed.Path, parsed.RawPath = "/"+name, ""
		query := parsed.Query()
		query.Del("database")
		query.Set("dbname", name)
		parsed.RawQuery = query.Encode()
		dsn = parsed.String()
	} else {
		dsn += " dbname=" + name
	}
	// These existing schema probes are serial within their Go package. Other
	// packages keep their own process environment and the shared parent intact.
	t.Setenv("DREAMECHO_CORE_TEST_DATABASE_URL", dsn)
	actual := performanceStorageAdmin(t)
	var actualName string
	var actualOID uint32
	if e = actual.QueryRow(context.Background(), `SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database())`).Scan(&actualName, &actualOID); e != nil || actualName != name || actualOID != oid {
		t.Fatal("published schema fixture DSN did not resolve to its owned child", e)
	}
	return actual
}

func TestPerformanceStorageDestructiveFixtureOwnsDatabaseAndPreservesParentRelations(t *testing.T) {
	parent := performanceStorageAdmin(t)
	ctx := context.Background()
	var parentName, childName string
	var parentOID, childOID uint32
	if e := parent.QueryRow(ctx, `SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database())`).Scan(&parentName, &parentOID); e != nil {
		t.Fatal(e)
	}
	t.Run("relation_mutations_remain_in_owned_child", func(t *testing.T) {
		child := performanceIsolateSchemaMutation(t)
		if e := child.QueryRow(ctx, `SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database())`).Scan(&childName, &childOID); e != nil {
			t.Fatal(e)
		}
		if childName == parentName || childOID == parentOID || childOID == 0 {
			t.Fatal("schema mutation fixture reused the shared parent database")
		}
		for _, table := range []string{"dreamecho_operations.performance_policy_heads", "dreamecho_commerce.performance_account_controls", "dreamecho_commerce.performance_quota_buckets"} {
			name := table[stringsLastDot(table)+1:]
			if _, e := child.Exec(ctx, "ALTER TABLE "+table+" RENAME TO "+name+"_isolation_probe"); e != nil {
				t.Fatal(e)
			}
			var missing bool
			if e := child.QueryRow(ctx, `SELECT to_regclass($1) IS NULL`, table).Scan(&missing); e != nil || !missing {
				t.Fatalf("child did not really lose original relation %s: missing=%v err=%v", table, missing, e)
			}
			var count int
			if e := parent.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); e != nil {
				t.Fatalf("child mutation disrupted independent parent reader for %s: %v", table, e)
			}
		}
	})

	t.Run("permission_revocation_keeps_parent_core_reader", func(t *testing.T) {
		child := performanceIsolateSchemaMutation(t)
		var actualChildName, parentACL, afterACL string
		var actualChildOID uint32
		var childAllowed bool
		if e := child.QueryRow(ctx, `SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database())`).Scan(&actualChildName, &actualChildOID); e != nil || actualChildOID == 0 || actualChildOID == parentOID || actualChildName == parentName {
			t.Fatal("permission probe must own a distinct database", e)
		}
		if e := parent.QueryRow(ctx, `SELECT relacl::text FROM pg_class WHERE oid='dreamecho_commerce.performance_quota_buckets'::regclass`).Scan(&parentACL); e != nil {
			t.Fatal(e)
		}
		peer, e := parent.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer peer.Rollback(ctx)
		if _, e = peer.Exec(ctx, `SET LOCAL ROLE dreamecho_core`); e != nil {
			t.Fatal(e)
		}
		var role string
		var allowed bool
		var rows int
		if e = peer.QueryRow(ctx, `SELECT current_role::text,has_table_privilege(current_role,'dreamecho_commerce.performance_quota_buckets','SELECT')`).Scan(&role, &allowed); e != nil || role != "dreamecho_core" || !allowed {
			t.Fatal("actual parent Core reader is not readable before revocation", role, allowed, e)
		}
		if _, e = child.Exec(ctx, `REVOKE SELECT ON dreamecho_commerce.performance_quota_buckets FROM dreamecho_core`); e != nil {
			t.Fatal(e)
		}
		if e = child.QueryRow(ctx, `SELECT has_table_privilege('dreamecho_core','dreamecho_commerce.performance_quota_buckets','SELECT')`).Scan(&childAllowed); e != nil || childAllowed {
			t.Fatal("owned child permission fault did not take effect", childAllowed, e)
		}
		denied, e := child.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer denied.Rollback(ctx)
		if _, e = denied.Exec(ctx, `SET LOCAL ROLE dreamecho_core`); e != nil {
			t.Fatal(e)
		}
		e = denied.QueryRow(ctx, `SELECT count(*) FROM dreamecho_commerce.performance_quota_buckets`).Scan(&rows)
		var pgError *pgconn.PgError
		if !errors.As(e, &pgError) || pgError.Code != "42501" {
			t.Fatal("actual child Core SELECT was not denied", e)
		}
		if e = peer.QueryRow(ctx, `SELECT count(*) FROM dreamecho_commerce.performance_quota_buckets`).Scan(&rows); e != nil {
			t.Fatal("owned child ACL change broke the independent parent Core SELECT", e)
		}
		if e = parent.QueryRow(ctx, `SELECT relacl::text FROM pg_class WHERE oid='dreamecho_commerce.performance_quota_buckets'::regclass`).Scan(&afterACL); e != nil || afterACL != parentACL {
			t.Fatal("owned child ACL change mutated parent ACL", e)
		}
	})

	if childName == parentName || childOID == 0 {
		t.Fatal("owned child identity was not established")
	}
	var remains bool
	if e := parent.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname=$1 OR oid=$2)`, childName, childOID).Scan(&remains); e != nil || remains {
		t.Fatalf("exact owned child cleanup was not certain: remains=%v err=%v", remains, e)
	}
}
