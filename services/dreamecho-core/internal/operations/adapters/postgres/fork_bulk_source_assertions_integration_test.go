//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Call inside the actual child Core transaction after selecting an inherited
// group. Save IDs and call assertBulkSources in separate parent/child Core
// transactions before and after an actual grant withdrawal. No source or grant
// identity is manufactured by this helper.
func actualForkGroupSourceIDs(t *testing.T, ctx context.Context, scope platform.Scope, gid string) []string {
	t.Helper()
	tx, err := platform.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	err = tx.QueryRow(ctx, `SELECT source_ids FROM dreamecho_memory.branch_fork_groups WHERE (tenant_id,principal_id,region,instance_id,branch_id,group_id)=($1,$2,$3,$4,$5,$6)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, gid).Scan(&ids)
	if err != nil || len(ids) == 0 {
		t.Fatalf("actual inherited source IDs: count=%d error=%v", len(ids), err)
	}
	return ids
}

func assertBulkSources(t *testing.T, ctx context.Context, scope platform.Scope, ids []string) bool {
	t.Helper()
	tx, err := platform.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var bulk, scalar bool
	err = tx.QueryRow(ctx, `SELECT dreamecho_memory.sources_readable($1,$2,$3,$4,$5,$6::text[]), (SELECT coalesce(bool_and(dreamecho_memory.source_readable($1,$2,$3,$4,$5,id)),false) FROM unnest($6::text[]) AS id)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, ids).Scan(&bulk, &scalar)
	if err != nil {
		t.Fatalf("bulk/scalar checks: %v", err)
	}
	if bulk != scalar {
		t.Errorf("bulk/scalar result differs: bulk=%v scalar=%v", bulk, scalar)
	}
	if _, err = tx.Exec(ctx, "SAVEPOINT fork_bulk_certificate_probe"); err != nil {
		t.Fatal(err)
	}
	var count, matches int
	err = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE c.certificate IS NOT DISTINCT FROM dreamecho_memory.branch_fork_certificate($1,$2,$3,$4,$5,c.source_id)) FROM dreamecho_memory.branch_fork_certificates($1,$2,$3,$4,$5,$6::text[])c`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, ids).Scan(&count, &matches)
	if bulk {
		if err != nil || count != len(ids) || matches != count {
			t.Fatalf("batch/scalar certificate mismatch: %d %d roots=%d %v", count, matches, len(ids), err)
		}
	} else {
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Fatalf("revoked source batch emitted certificates: %d %v", count, err)
		}
		if _, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT fork_bulk_certificate_probe"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec(ctx, "RELEASE SAVEPOINT fork_bulk_certificate_probe"); err != nil {
		t.Fatal(err)
	}
	return bulk
}

func assertBulkSourcesInvalidAndACL(t *testing.T, ctx context.Context, scope platform.Scope, actualID string) {
	t.Helper()
	tx, err := platform.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	oversized := make([]string, 257)
	for i := range oversized {
		oversized[i] = actualID
	}
	one := actualID
	cases := []struct {
		name   string
		values any
	}{{"null array", []string(nil)}, {"empty array", []string{}}, {"257 entries", oversized}, {"null member", []*string{&one, nil}}}
	for _, test := range cases {
		var v *bool
		e := tx.QueryRow(ctx, `SELECT dreamecho_memory.sources_readable($1,$2,$3,$4,$5,$6::text[])`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, test.values).Scan(&v)
		if e != nil {
			t.Errorf("%s: %v", test.name, e)
		} else if v == nil || *v {
			t.Errorf("%s accepted or returned NULL", test.name)
		}
	}
	var runtimeExecute, publicExecute bool
	err = tx.QueryRow(ctx, `SELECT pg_catalog.has_function_privilege('dreamecho_runtime','dreamecho_memory.sources_readable(text,text,text,text,text,text[])','EXECUTE'), EXISTS(SELECT 1 FROM pg_catalog.pg_proc p CROSS JOIN LATERAL pg_catalog.aclexplode(coalesce(p.proacl,pg_catalog.acldefault('f',p.proowner))) a WHERE p.oid='dreamecho_memory.sources_readable(text,text,text,text,text,text[])'::pg_catalog.regprocedure AND a.grantee=0 AND a.privilege_type='EXECUTE')`).Scan(&runtimeExecute, &publicExecute)
	if err != nil {
		t.Fatal(err)
	}
	if runtimeExecute || publicExecute {
		t.Errorf("bulk source function executable by Runtime or PUBLIC")
	}
}
