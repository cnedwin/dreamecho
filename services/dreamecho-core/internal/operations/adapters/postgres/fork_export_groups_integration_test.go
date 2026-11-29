//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	platform "dreamecho.local/core/platform/postgres"
)

// Real V5 turn and Core-scoped same-transaction export parity; no seeded grants.
func TestForkExportGroupDedupActualPostgres(t *testing.T) {
	ctx := context.Background()
	a := newRecentV5HTTP(t)
	turn := recentV5Turn(t, a)
	a.run(t, turn)
	s := a.scope
	scope := platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
	var captured time.Time
	err := a.f.author.pool.QueryRow(ctx, `SELECT captured_at FROM dreamecho_world.branch_fork_snapshots WHERE (tenant_id,principal_id,region,instance_id,branch_id,event_sequence)=($1,$2,$3,$4,$5,1)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&captured)
	if err != nil {
		t.Fatal("actual event 1 snapshot", err)
	}
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path unavailable")
	}
	root := filepath.Dir(source)
	for i := 0; i < 6; i++ {
		root = filepath.Dir(root)
	}
	extract := func(glob, fullName, tempName string) string {
		t.Helper()
		paths, e := filepath.Glob(filepath.Join(root, "migrations", glob))
		if e != nil || len(paths) != 1 {
			t.Fatal("frozen migration unavailable", glob, e)
		}
		raw, e := os.ReadFile(paths[0])
		if e != nil {
			t.Fatal(e)
		}
		text := string(raw)
		anchor := "CREATE OR REPLACE FUNCTION " + fullName + "("
		start := strings.Index(text, anchor)
		if start < 0 {
			t.Fatal("frozen function missing", fullName)
		}
		end := strings.Index(text[start:], "END $$;")
		if end < 0 {
			t.Fatal("frozen function end missing", fullName)
		}
		return strings.Replace(text[start:start+end+len("END $$;")], anchor, "CREATE OR REPLACE FUNCTION pg_temp."+tempName+"(", 1)
	}
	oldPart := extract("0109*.sql", "dreamecho_memory.export_branch_fork", "a14_old_export")
	oldAll := extract("0103*.sql", "dreamecho_memory.export_branch_fork_all", "a14_old_export_all")
	needle := "dreamecho_memory.export_branch_fork(t,p,r,i,b,cutoff,at_time)"
	if strings.Count(oldAll, needle) != 2 {
		t.Fatal("unexpected frozen actor-export calls")
	}
	oldAll = strings.ReplaceAll(oldAll, needle, "pg_temp.a14_old_export(t,p,r,i,b,cutoff,at_time)")
	k, err := a.f.bootstrap.Within(ctx, scope, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, oldPart); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, oldAll); e != nil {
			return e
		}
		if _, e = a.f.author.config.Memory.LockGovernance(ctx, recentMemoryScope(a)); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `SELECT 1 FROM dreamecho_world.branches WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5) FOR UPDATE`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID); e != nil {
			return e
		}
		// CTE materialization guarantees each function is called once per comparison.
		var equal, clean bool
		var oldSources, newSources, oldGroups, newGroups int
		e = tx.QueryRow(ctx, `WITH old_data AS MATERIALIZED (SELECT pg_temp.a14_old_export_all($1,$2,$3,$4,$5,1,$6) AS v), new_data AS MATERIALIZED (SELECT dreamecho_memory.export_branch_fork_all($1,$2,$3,$4,$5,1,$6) AS v) SELECT old_data.v=new_data.v,NOT(new_data.v ? 'dreamechoLocalGroupIds' OR new_data.v ? 'dreamechoAliasGroupIds'),jsonb_array_length(old_data.v->'sources'),jsonb_array_length(new_data.v->'sources'),jsonb_array_length(old_data.v->'evidence_groups'),jsonb_array_length(new_data.v->'evidence_groups') FROM old_data CROSS JOIN new_data`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, captured).Scan(&equal, &clean, &oldSources, &newSources, &oldGroups, &newGroups)
		if e != nil {
			return e
		}
		if !equal || !clean || oldSources == 0 || newSources == 0 || oldGroups == 0 || newGroups == 0 {
			return fmt.Errorf("all-export parity=%v clean=%v old/new sources=%d/%d groups=%d/%d", equal, clean, oldSources, newSources, oldGroups, newGroups)
		}
		var partEqual, partClean bool
		e = tx.QueryRow(ctx, `WITH old_data AS MATERIALIZED (SELECT pg_temp.a14_old_export($1,$2,$3,$4,$5,1,$6) AS v), new_data AS MATERIALIZED (SELECT dreamecho_memory.export_branch_fork($1,$2,$3,$4,$5,1,$6) AS v) SELECT old_data.v=new_data.v,NOT(new_data.v ? 'dreamechoLocalGroupIds' OR new_data.v ? 'dreamechoAliasGroupIds') FROM old_data CROSS JOIN new_data`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, captured).Scan(&partEqual, &partClean)
		if e != nil {
			return e
		}
		if !partEqual || !partClean {
			return fmt.Errorf("public part parity=%v clean=%v", partEqual, partClean)
		}
		return nil
	})
	if err != nil || k != platform.Committed {
		t.Fatalf("owned Core export comparison: %s %v", k, err)
	}
}
