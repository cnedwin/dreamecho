//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type topoEdge struct {
	Parent string `json:"parent_id"`
	Child  string `json:"child_id"`
}

// Real PostgreSQL execution; synthetic edge arguments do not seed business authority.
func TestLineageTopologicalEquivalenceActualPostgres(t *testing.T) {
	ctx := context.Background()
	pool := integrationPool(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path unavailable")
	}
	root := filepath.Dir(source)
	for i := 0; i < 4; i++ {
		root = filepath.Dir(root)
	}
	data, err := os.ReadFile(filepath.Join(root, "migrations", "0017_lineage_reservations.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "CREATE FUNCTION dreamecho_memory.check_lineage_budget(")
	if start < 0 {
		t.Fatal("frozen checker missing")
	}
	end := strings.Index(text[start:], "END $$;")
	if end < 0 {
		t.Fatal("frozen checker end missing")
	}
	original := text[start : start+end+len("END $$;")]
	original = strings.Replace(original, "CREATE FUNCTION dreamecho_memory.check_lineage_budget(", "CREATE FUNCTION pg_temp.a14_old_lineage_budget(", 1)
	if _, err = tx.Exec(ctx, original); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `CREATE FUNCTION pg_temp.a14_lineage_result(old_checker boolean, graph jsonb) RETURNS text LANGUAGE plpgsql SET search_path=pg_catalog AS $$
 DECLARE code text; constraint_name text;
 BEGIN
  IF old_checker THEN PERFORM pg_temp.a14_old_lineage_budget('tenant','principal','region','instance','branch',graph);
  ELSE PERFORM dreamecho_memory.check_lineage_budget('tenant','principal','region','instance','branch',graph); END IF;
  RETURN 'ok';
 EXCEPTION WHEN OTHERS THEN GET STACKED DIAGNOSTICS code=RETURNED_SQLSTATE,constraint_name=CONSTRAINT_NAME; RETURN code||':'||coalesce(constraint_name,'');
 END $$;
 SET LOCAL ROLE dreamecho_core;
 SELECT set_config('dreamecho.tenant_id','tenant',true),set_config('dreamecho.principal_id','principal',true),set_config('dreamecho.region','region',true),set_config('dreamecho.instance_id','instance',true),set_config('dreamecho.branch_id','branch',true);`)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, edges any, want string) {
		t.Helper()
		raw, e := json.Marshal(edges)
		if e != nil {
			t.Fatal(e)
		}
		var oldResult, newResult string
		e = tx.QueryRow(ctx, `SELECT pg_temp.a14_lineage_result(true,$1::jsonb),pg_temp.a14_lineage_result(false,$1::jsonb)`, raw).Scan(&oldResult, &newResult)
		if e != nil {
			t.Fatalf("%s query: %v", name, e)
		}
		if oldResult != want || newResult != want {
			t.Errorf("%s old=%s new=%s expected=%s", name, oldResult, newResult, want)
		}
	}
	pass := "ok"
	reject := "23514:dreamecho_lineage_capacity"
	check("empty", []topoEdge{}, pass)
	check("disjoint", []topoEdge{{"a", "b"}, {"c", "d"}}, pass)
	check("diamond", []topoEdge{{"a", "b"}, {"a", "c"}, {"b", "d"}, {"c", "d"}}, pass)
	check("cycle", []topoEdge{{"a", "b"}, {"b", "a"}}, reject)
	check("self", []topoEdge{{"a", "a"}}, reject)
	check("duplicate", []topoEdge{{"a", "b"}, {"a", "b"}}, pass)
	check("nullable", []map[string]any{{"parent_id": nil, "child_id": "a"}, {"parent_id": "a", "child_id": nil}}, pass)
	fan := func(n int) []topoEdge {
		v := make([]topoEdge, 0, n)
		for i := 0; i < n; i++ {
			v = append(v, topoEdge{"p", fmt.Sprintf("v%03d", i)})
		}
		return v
	}
	check("fanout32", fan(32), pass)
	check("fanout33", fan(33), reject)
	chain := func(n int) []topoEdge {
		v := make([]topoEdge, 0, n)
		for i := 0; i < n; i++ {
			v = append(v, topoEdge{fmt.Sprintf("v%03d", i), fmt.Sprintf("v%03d", i+1)})
		}
		return v
	}
	check("depth32", chain(32), pass)
	check("depth33", chain(33), reject)
	nodes := func(n int) []topoEdge {
		v := make([]topoEdge, 0, (n+1)/2)
		for i := 0; i+1 < n; i += 2 {
			v = append(v, topoEdge{fmt.Sprintf("v%03d", i), fmt.Sprintf("v%03d", i+1)})
		}
		if n%2 != 0 {
			v = append(v, topoEdge{"v000", fmt.Sprintf("v%03d", n-1)})
		}
		return v
	}
	check("nodes256", nodes(256), pass)
	check("nodes257", nodes(257), reject)
	edges := make([]topoEdge, 0, 1025)
	for i := 0; i < 32; i++ {
		for j := 0; j < 32; j++ {
			edges = append(edges, topoEdge{fmt.Sprintf("a%02d", i), fmt.Sprintf("b%02d", j)})
		}
	}
	check("edges1024", edges, pass)
	edges = append(edges, topoEdge{"extra", "b00"})
	check("edges1025", edges, reject)
	rng := rand.New(rand.NewSource(912345))
	for i := 0; i < 100; i++ {
		// Random DAGs have independently known valid outcomes; reverse-order edges
		// are added to selected cases to form an independently known cycle.
		g := []topoEdge{}
		for a := 0; a < 8; a++ {
			for b := a + 1; b < 8; b++ {
				if rng.Intn(4) == 0 {
					g = append(g, topoEdge{fmt.Sprintf("r%d", a), fmt.Sprintf("r%d", b)})
				}
			}
		}
		want := pass
		if i%2 == 1 {
			g = append(g, topoEdge{"cycle-a", "cycle-b"}, topoEdge{"cycle-b", "cycle-a"})
			want = reject
		}
		check(fmt.Sprintf("deterministic-%03d", i), g, want)
	}
}
