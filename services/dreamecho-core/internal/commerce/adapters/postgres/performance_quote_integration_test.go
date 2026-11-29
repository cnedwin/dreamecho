//go:build integration

package postgres

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"testing"
)

// D0 had no counter writer. D1 adds allocation-maintained counters, never a
// direct Core writer. Validate the installed phase and its real trigger chain.
func performanceQuotaWriterInstalled(t *testing.T, db *pgxpool.Pool) bool {
	t.Helper()
	var installed bool
	if e := db.QueryRow(context.Background(), `SELECT to_regclass('dreamecho_commerce.performance_quota_allocations') IS NOT NULL`).Scan(&installed); e != nil {
		t.Fatal(e)
	}
	if !installed {
		return false
	}
	var guards int
	e := db.QueryRow(context.Background(), `SELECT count(*) FROM(VALUES
 ('dreamecho_commerce.performance_quota_buckets','performance_bucket_guard','dreamecho_commerce.guard_performance_bucket()'),
 ('dreamecho_commerce.performance_quota_allocations','performance_allocation_guard','dreamecho_commerce.guard_performance_allocation()'),
 ('dreamecho_commerce.performance_quota_allocations','performance_allocation_counter','dreamecho_commerce.sync_performance_allocation()'),
 ('dreamecho_commerce.performance_quota_mutations','performance_quota_mutation_guard','dreamecho_commerce.guard_performance_quota_mutation()')
 )e(relation_name,trigger_name,function_name)JOIN pg_trigger t ON t.tgrelid=e.relation_name::regclass AND t.tgname=e.trigger_name AND t.tgfoid=e.function_name::regprocedure WHERE NOT t.tgisinternal AND t.tgenabled='O'`).Scan(&guards)
	if e != nil || guards != 4 {
		t.Fatal("D1 counter writer lacks actual complete enabled guards", guards, e)
	}
	return true
}

func TestPerformanceQuoteStorageInstalledForcedRLSReadFoundation(t *testing.T) {
	db := performanceStorageAdmin(t)
	for _, table := range []string{"performance_retail_quotes", "performance_retail_quote_commands", "performance_quota_buckets"} {
		var forced, enabled bool
		if e := db.QueryRow(context.Background(), `SELECT relforcerowsecurity,relrowsecurity FROM pg_class WHERE oid=$1::regclass`, "dreamecho_commerce."+table).Scan(&forced, &enabled); e != nil || !forced || !enabled {
			t.Fatalf("required actual FORCE-RLS quote/read namespace %s: %v", table, e)
		}
	}
	installed := performanceQuotaWriterInstalled(t, db)
	var read, insert, update, remove bool
	e := db.QueryRow(context.Background(), `SELECT has_table_privilege('dreamecho_core','dreamecho_commerce.performance_quota_buckets','SELECT'),has_table_privilege('dreamecho_core','dreamecho_commerce.performance_quota_buckets','INSERT'),has_table_privilege('dreamecho_core','dreamecho_commerce.performance_quota_buckets','UPDATE'),has_table_privilege('dreamecho_core','dreamecho_commerce.performance_quota_buckets','DELETE')`).Scan(&read, &insert, &update, &remove)
	if e != nil || !read || remove || insert != installed || update != installed {
		t.Fatalf("quota phase grants violate readonly D0/allocation-only D1: installed%v read%v insert%v update%v delete%v %v", installed, read, insert, update, remove, e)
	}
}

func TestPerformanceQuoteStorageNoRuntimeDiscoveryOrPublicPrivilege(t *testing.T) {
	db := performanceStorageAdmin(t)
	for _, table := range []string{"performance_retail_quotes", "performance_retail_quote_commands", "performance_quota_buckets"} {
		for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
			var allowed bool
			if e := db.QueryRow(context.Background(), `SELECT has_table_privilege($1,$2,'SELECT,INSERT,UPDATE,DELETE')`, role, "dreamecho_commerce."+table).Scan(&allowed); e != nil || allowed {
				t.Fatalf("unexpected %s privilege on %s: %v", role, table, e)
			}
		}
		var public int
		if e := db.QueryRow(context.Background(), `SELECT count(*) FROM pg_class c CROSS JOIN LATERAL aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) a WHERE c.oid=$1::regclass AND a.grantee=0`, "dreamecho_commerce."+table).Scan(&public); e != nil || public != 0 {
			t.Fatalf("PUBLIC privilege on %s: %d %v", table, public, e)
		}
	}
	rows, e := db.Query(context.Background(), `SELECT p.proname,p.prosecdef,has_function_privilege('dreamecho_core',p.oid,'EXECUTE'),has_function_privilege('dreamecho_runtime',p.oid,'EXECUTE'),has_function_privilege('dreamecho_job_discovery',p.oid,'EXECUTE'),EXISTS(SELECT 1 FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) a WHERE a.grantee=0) FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_commerce' AND p.proname LIKE '%performance_quote%'`)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var name string
		var definer, core, runtime, discovery, public bool
		if e = rows.Scan(&name, &definer, &core, &runtime, &discovery, &public); e != nil || definer || !core || runtime || discovery || public {
			t.Fatalf("quote function authority/ACL %s: definer%v core%v runtime%v discovery%v public%v %v", name, definer, core, runtime, discovery, public, e)
		}
		count++
	}
	if e = rows.Err(); e != nil || count != 15 {
		t.Fatalf("complete quote function ACL inventory %d: %v", count, e)
	}
}
