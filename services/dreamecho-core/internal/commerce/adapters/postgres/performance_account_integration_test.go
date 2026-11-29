//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5/pgxpool"
)

func performanceStorageAdmin(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("owned disposable PostgreSQL required")
	}
	pool, e := pgxpool.New(context.Background(), dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	var name string
	if e = pool.QueryRow(context.Background(), `SELECT current_database()`).Scan(&name); e != nil || !strings.HasPrefix(name, "dreamecho_d1_") {
		t.Fatal("refusing non-disposable database")
	}
	return pool
}

func TestPerformanceAccountStorageFourTablesAndExactScopeHash(t *testing.T) {
	pool := performanceStorageAdmin(t)
	for _, name := range []string{"performance_account_controls", "performance_entitlement_events", "performance_preference_revisions", "performance_account_commands"} {
		var forced, enabled bool
		if e := pool.QueryRow(context.Background(), `SELECT relforcerowsecurity,relrowsecurity FROM pg_class WHERE oid=$1::regclass`, "dreamecho_commerce."+name).Scan(&forced, &enabled); e != nil || !forced || !enabled {
			t.Fatalf("missing bounded RLS table %s: %v", name, e)
		}
	}
	for _, v := range []string{"ordinary", "<>&", "quote\"slash\\", "汉字 🌌", "é", "e\u0301", "line\u2028next\u2029end", "literal\\u2028", "\b\f\n\r\t\x01\x1f"} {
		tenant, principal, region := v+"tenant", v+"principal", v+"region"
		raw, _ := json.Marshal(map[string]string{"tenantId": tenant, "principalId": principal, "region": region})
		want, e := wire.CanonicalHash(raw)
		if e != nil {
			t.Fatal(e)
		}
		var got string
		if e = pool.QueryRow(context.Background(), `SELECT dreamecho_commerce.performance_owner_scope_hash($1,$2,$3)`, tenant, principal, region).Scan(&got); e != nil || got != want {
			t.Fatalf("scope JCS mismatch for %q: %s != %s / %v", v, got, want, e)
		}
	}
}

func TestPerformanceAccountStorageNoRuntimeDiscoveryOrPublicPrivilege(t *testing.T) {
	pool := performanceStorageAdmin(t)
	for _, name := range []string{"performance_account_controls", "performance_entitlement_events", "performance_preference_revisions", "performance_account_commands"} {
		for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
			var leaked bool
			if e := pool.QueryRow(context.Background(), `SELECT has_table_privilege($1,$2,'SELECT,INSERT,UPDATE,DELETE')`, role, "dreamecho_commerce."+name).Scan(&leaked); e != nil || leaked {
				t.Fatalf("unexpected role privilege %s %s: %v", role, name, e)
			}
		}
		var public int
		if e := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_class c CROSS JOIN LATERAL aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) a WHERE c.oid=$1::regclass AND a.grantee=0`, "dreamecho_commerce."+name).Scan(&public); e != nil || public != 0 {
			t.Fatalf("PUBLIC privilege %s: %d %v", name, public, e)
		}
	}
}
