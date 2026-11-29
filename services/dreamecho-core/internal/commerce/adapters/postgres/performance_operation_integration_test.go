//go:build integration

package postgres

import (
	"context"
	"testing"
)

var performanceOperationTables = []string{
	"dreamecho_commerce.reservation_anchors",
	"dreamecho_commerce.performance_admissions",
	"dreamecho_commerce.performance_operation_controls",
	"dreamecho_commerce.account_money_reservations",
	"dreamecho_commerce.performance_quota_allocations",
	"dreamecho_commerce.performance_quota_mutations",
	"dreamecho_commerce.performance_terminal_receipts",
	"dreamecho_commerce.performance_cancellation_decisions",
	"dreamecho_content.generation_governance",
	"dreamecho_content.generation_sources",
	"dreamecho_content.generation_source_dependencies",
	"dreamecho_content.generation_source_suppressions",
}

func TestPerformanceOperationStorageTwelveConcreteForcedRLSTables(t *testing.T) {
	db := performanceStorageAdmin(t)
	for _, table := range performanceOperationTables {
		var force, enabled bool
		if e := db.QueryRow(context.Background(), `SELECT relforcerowsecurity,relrowsecurity FROM pg_class WHERE oid=$1::regclass`, table).Scan(&force, &enabled); e != nil || !force || !enabled {
			t.Fatalf("required real D1 table %s must have FORCE RLS: %v", table, e)
		}
	}
}

func TestPerformanceOperationStorageNoRuntimeDiscoveryOrPublicPrivileges(t *testing.T) {
	db := performanceStorageAdmin(t)
	for _, table := range performanceOperationTables {
		for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
			var allowed bool
			if e := db.QueryRow(context.Background(), `SELECT has_table_privilege($1,$2,'SELECT,INSERT,UPDATE,DELETE')`, role, table).Scan(&allowed); e != nil || allowed {
				t.Fatalf("D1 internal business table leaked %s/%s: %v", table, role, e)
			}
		}
		var public int
		if e := db.QueryRow(context.Background(), `SELECT count(*) FROM pg_class c CROSS JOIN LATERAL aclexplode(coalesce(c.relacl,acldefault('r',c.relowner))) a WHERE c.oid=$1::regclass AND a.grantee=0`, table).Scan(&public); e != nil || public != 0 {
			t.Fatalf("PUBLIC has D1 table privilege %s: %d %v", table, public, e)
		}
	}
}
