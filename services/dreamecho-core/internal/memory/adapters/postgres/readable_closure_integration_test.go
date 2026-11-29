//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
)

// Real lineage plan and Core/RLS scope. EXPLAIN executes the current SQL body,
// not only the opaque top-level SQL-function call.
func TestReadableClosurePlanActualPostgres(t *testing.T) {
	f := newLineageFixture(t)
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source unavailable")
	}
	root := filepath.Dir(file)
	for i := 0; i < 6; i++ {
		root = filepath.Dir(root)
	}
	oldBytes, err := os.ReadFile(filepath.Join(root, "migrations", "0112_branch_fork_parent_batch.sql"))
	if err != nil { // Preserve the exact 0112 source even if its descriptive suffix differs.
		paths, e := filepath.Glob(filepath.Join(root, "migrations", "0112*.sql"))
		if e != nil || len(paths) != 1 {
			t.Fatal("exact 0112 migration unavailable", e)
		}
		oldBytes, err = os.ReadFile(paths[0])
		if err != nil {
			t.Fatal(err)
		}
	}
	old := string(oldBytes)
	start := strings.Index(old, "CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(")
	if start < 0 {
		t.Fatal("0112 scalar definition missing")
	}
	end := strings.Index(old[start:], "$$;")
	if end < 0 {
		t.Fatal("0112 scalar end missing")
	}
	old = old[start : start+end+3]
	old = strings.Replace(old, "CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(", "CREATE OR REPLACE FUNCTION pg_temp.a14_readable_reference(", 1)
	label := t.Name() + "-root"
	rootID := lineageID("source", label)
	f.within(func(ctx context.Context) error { _, e := f.source(ctx, label); return e })
	var planSource string
	// Each fixture transaction may use a different pooled session, so install the
	// reference in the exact transaction used by each comparison.
	verify := func(active bool) {
		t.Helper()
		f.within(func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, old); e != nil {
				return e
			}
			if e = tx.QueryRow(ctx, `SELECT p.prosrc FROM pg_catalog.pg_proc p WHERE p.oid='dreamecho_memory.source_readable(text,text,text,text,text,text)'::pg_catalog.regprocedure`).Scan(&planSource); e != nil {
				return e
			}
			for _, item := range []struct {
				id   string
				want bool
			}{{rootID, true}, {lineageID("source", t.Name()+"-missing"), false}} {
				var current, reference *bool
				e = tx.QueryRow(ctx, `SELECT dreamecho_memory.source_readable($1,$2,$3,$4,$5,$6),pg_temp.a14_readable_reference($1,$2,$3,$4,$5,$6)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID, item.id).Scan(&current, &reference)
				if e != nil {
					return e
				}
				if current == nil || reference == nil || *current != item.want || *reference != item.want {
					return fmt.Errorf("active=%v root/missing expected=%v current=%v reference=%v", active, item.want, current, reference)
				}
			}
			var raw []byte
			e = tx.QueryRow(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+planSource, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID, rootID).Scan(&raw)
			if e != nil {
				return e
			}
			var tree any
			if e = json.Unmarshal(raw, &tree); e != nil {
				return e
			}
			loops := float64(0)
			found := false
			var walk func(any)
			walk = func(v any) {
				switch x := v.(type) {
				case map[string]any:
					if x["Function Name"] == "lineage_graph" {
						found = true
						if n, ok := x["Actual Loops"].(float64); ok {
							loops += n
						}
					}
					for _, v := range x {
						walk(v)
					}
				case []any:
					for _, v := range x {
						walk(v)
					}
				}
			}
			walk(tree)
			if (!active && loops != 0) || (active && (!found || loops < 1)) {
				return fmt.Errorf("active=%v lineage_graph found=%v actualLoops=%v", active, found, loops)
			}
			return nil
		})
	}
	verify(false)
	var candidate string
	f.within(func(ctx context.Context) error {
		p, e := f.plan(ctx, rootID)
		if e != nil {
			return e
		}
		candidate = p.CandidateSourceID
		result, e := f.service.ReserveLineage(ctx, f.owner, p)
		if e != nil {
			return e
		}
		if result.State != "ACTIVE" {
			return fmt.Errorf("real plan not ACTIVE")
		}
		return nil
	})
	verify(true)
	f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, old); e != nil {
			return e
		}
		var current, reference *bool
		e = tx.QueryRow(ctx, `SELECT dreamecho_memory.source_readable($1,$2,$3,$4,$5,$6),pg_temp.a14_readable_reference($1,$2,$3,$4,$5,$6)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, f.scope.InstanceID, f.scope.BranchID, candidate).Scan(&current, &reference)
		if e != nil {
			return e
		}
		if current == nil || reference == nil || *current || *reference {
			return fmt.Errorf("future candidate became readable")
		}
		return nil
	})
}
