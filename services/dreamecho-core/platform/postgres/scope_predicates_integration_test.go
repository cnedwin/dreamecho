//go:build integration

package postgres

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestScopePredicatesActualPostgres(t *testing.T) {
	ctx := context.Background()
	pool := integrationPool(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// All objects and GUC changes are transactional and disappear on rollback.
	_, err = tx.Exec(ctx, `
 CREATE SCHEMA a14_scope_hostile;
 CREATE FUNCTION a14_scope_hostile.current_setting(text,boolean) RETURNS text LANGUAGE sql IMMUTABLE AS $$ SELECT 'hostile'::text $$;
 CREATE FUNCTION a14_scope_hostile.text_equal(text,text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$ SELECT false $$;
 CREATE OPERATOR a14_scope_hostile.= (LEFTARG=pg_catalog.text, RIGHTARG=pg_catalog.text, FUNCTION=a14_scope_hostile.text_equal);
 CREATE FUNCTION pg_temp.reference_context(t text,p text,r text) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$ SELECT t=nullif(current_setting('dreamecho.tenant_id',true),'') AND p=nullif(current_setting('dreamecho.principal_id',true),'') AND r=nullif(current_setting('dreamecho.region',true),'') $$;
 CREATE FUNCTION pg_temp.reference_object(i text,b text) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$ SELECT i=nullif(current_setting('dreamecho.instance_id',true),'') AND b=nullif(current_setting('dreamecho.branch_id',true),'') $$;
 CREATE FUNCTION pg_temp.reference_observer(o text) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$ SELECT o IS NULL OR o=nullif(current_setting('dreamecho.observer_id',true),'') $$;
 CREATE FUNCTION pg_temp.scope_nested(branch_value text, fail boolean) RETURNS boolean LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
 DECLARE previous text := current_setting('dreamecho.branch_id',true); matched boolean;
 BEGIN
  BEGIN
   PERFORM set_config('dreamecho.branch_id',branch_value,true);
   matched := dreamecho_operations.object_matches('instance',branch_value);
   IF fail THEN RAISE EXCEPTION 'injected'; END IF;
   PERFORM set_config('dreamecho.branch_id',previous,true);
  EXCEPTION WHEN raise_exception THEN
   RETURN matched AND dreamecho_operations.object_matches('instance',previous);
  END;
  RETURN matched;
 END $$;
 SET LOCAL search_path=a14_scope_hostile,pg_catalog;
 SET LOCAL plan_cache_mode=force_generic_plan;`)
	if err != nil {
		t.Fatal(err)
	}
	const q = `SELECT
 dreamecho_operations.context_matches($1::pg_catalog.text,$2::pg_catalog.text,$3::pg_catalog.text) IS NOT DISTINCT FROM pg_temp.reference_context($1,$2,$3),
 dreamecho_operations.object_matches($4::pg_catalog.text,$5::pg_catalog.text) IS NOT DISTINCT FROM pg_temp.reference_object($4,$5),
 dreamecho_operations.observer_matches($6::pg_catalog.text) IS NOT DISTINCT FROM pg_temp.reference_observer($6)`
	if _, err = tx.Prepare(ctx, "a14_scope_comparison", q); err != nil {
		t.Fatal(err)
	}
	vals := []any{"tenant", "principal", "region", "instance", "branch", "observer"}
	check := func(label string, args []any) {
		t.Helper()
		var c, o, v bool
		if e := tx.QueryRow(ctx, "a14_scope_comparison", args...).Scan(&c, &o, &v); e != nil {
			t.Fatalf("%s: %v", label, e)
		}
		if !c || !o || !v {
			t.Errorf("%s: context=%v object=%v observer=%v", label, c, o, v)
		}
	}
	check("unset settings", vals)
	names := []string{"tenant_id", "principal_id", "region", "instance_id", "branch_id", "observer_id"}
	set := func(index int, value string) {
		t.Helper()
		if _, e := tx.Exec(ctx, `SELECT pg_catalog.set_config($1,$2,true)`, "dreamecho."+names[index], value); e != nil {
			t.Fatal(e)
		}
	}
	for i, v := range vals {
		set(i, v.(string))
	}
	check("matching", vals)
	for a := 0; a < 64; a++ {
		args := append([]any(nil), vals...)
		n := a
		for i := 0; i < 3; i++ {
			choices := []any{nil, "", vals[i], "wrong"}
			args[i] = choices[n%4]
			n /= 4
		}
		check(fmt.Sprintf("context matrix %d", a), args)
	}
	for a := 0; a < 16; a++ {
		args := append([]any(nil), vals...)
		n := a
		for i := 3; i < 5; i++ {
			choices := []any{nil, "", vals[i], "wrong"}
			args[i] = choices[n%4]
			n /= 4
		}
		check(fmt.Sprintf("object matrix %d", a), args)
	}
	if _, err = tx.Prepare(ctx, "a14_branch_actual", `SELECT dreamecho_operations.object_matches($1::pg_catalog.text,$2::pg_catalog.text)`); err != nil {
		t.Fatal(err)
	}
	for _, current := range []string{"parent", "child", "sibling"} {
		set(4, current)
		for _, candidate := range []string{"parent", "child", "sibling"} {
			var actual *bool
			if err = tx.QueryRow(ctx, "a14_branch_actual", "instance", candidate).Scan(&actual); err != nil {
				t.Fatal(err)
			}
			if actual == nil || *actual != (candidate == current) {
				t.Errorf("branch current=%s candidate=%s: %v", current, candidate, actual)
			}
			args := append([]any(nil), vals...)
			args[4] = candidate
			check("branch prepared "+current+"/"+candidate, args)
		}
	}
	set(4, "parent")
	for _, fail := range []bool{false, true} {
		var nested bool
		if err = tx.QueryRow(ctx, `SELECT pg_temp.scope_nested('child',$1)`, fail).Scan(&nested); err != nil {
			t.Fatal(err)
		}
		if !nested {
			t.Errorf("nested branch check failed, exception=%v", fail)
		}
		var restored *bool
		if err = tx.QueryRow(ctx, "a14_branch_actual", "instance", "parent").Scan(&restored); err != nil {
			t.Fatal(err)
		}
		if restored == nil || !*restored {
			t.Errorf("parent not restored, exception=%v", fail)
		}
	}
	set(4, "branch")
	for i := range vals {
		for _, value := range []any{nil, "", vals[i], "wrong"} {
			args := append([]any(nil), vals...)
			args[i] = value
			check(fmt.Sprintf("argument %s=%v", names[i], value), args)
		}
		for _, value := range []string{"", "wrong", vals[i].(string)} {
			set(i, value)
			check(fmt.Sprintf("setting %s=%q", names[i], value), vals)
		}
	}
	// Inlining is the intended migration property; compare semantics above first.
	if _, err = tx.Exec(ctx, `SET LOCAL search_path=pg_catalog`); err != nil {
		t.Fatal(err)
	}
	var inlineSafe int
	err = tx.QueryRow(ctx, `SELECT count(*) FROM pg_catalog.pg_proc p JOIN pg_catalog.pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_operations' AND p.proname IN ('context_matches','object_matches','observer_matches') AND p.provolatile='s' AND p.proparallel='s' AND NOT p.prosecdef AND p.proconfig IS NULL`).Scan(&inlineSafe)
	if err != nil {
		t.Fatal(err)
	}
	if inlineSafe != 3 {
		t.Errorf("expected three stable invoker predicates without function-local settings; got %d", inlineSafe)
	}
	if err = tx.Rollback(ctx); err != nil && err != pgx.ErrTxClosed {
		t.Fatal(err)
	}
	// The Core manager's transaction-local scope and observer must not leak to pool reuse.
	m, err := NewManager(pool, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	scope := Scope{TenantID: "de_tenant_00000000000000000000000001", PrincipalID: "de_principal_00000000000000000000000001", Region: "integration", InstanceID: "de_instance_00000000000000000000000001", BranchID: "de_branch_00000000000000000000000001"}
	k, err := m.Within(ctx, scope, func(ctx context.Context) error {
		scoped, e := Session(ctx)
		if e != nil {
			return e
		}
		_, e = scoped.Exec(ctx, `SELECT pg_catalog.set_config('dreamecho.observer_id','observer',true)`)
		if e != nil {
			return e
		}
		var yes bool
		e = scoped.QueryRow(ctx, `SELECT dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5) AND dreamecho_operations.observer_matches('observer')`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID).Scan(&yes)
		if e != nil {
			return e
		}
		if !yes {
			return fmt.Errorf("Core scope rejected")
		}
		return nil
	})
	if err != nil || k != Committed {
		t.Fatalf("Core scope: %s %v", k, err)
	}
	var tenant, observer string
	if err = pool.QueryRow(ctx, `SELECT coalesce(pg_catalog.current_setting('dreamecho.tenant_id',true),''),coalesce(pg_catalog.current_setting('dreamecho.observer_id',true),'')`).Scan(&tenant, &observer); err != nil {
		t.Fatal(err)
	}
	if tenant != "" || observer != "" {
		t.Errorf("transaction scope leaked")
	}
}
