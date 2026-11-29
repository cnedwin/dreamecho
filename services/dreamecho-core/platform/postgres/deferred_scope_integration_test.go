//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
)

func TestDeferredScopeBarrierActualPostgres(t *testing.T) {
	pool := integrationPool(t)
	m, err := NewManager(pool, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	p := Scope{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "integration", InstanceID: "de_instance_00000000000000000000000000", BranchID: "de_branch_00000000000000000000000000"}
	c := p
	c.BranchID = "de_branch_00000000000000000000000001"
	t.Run("child deferred validation and parent restored", func(t *testing.T) {
		k, e := m.Within(context.Background(), p, func(ctx context.Context) error {
			tx, e := Session(ctx)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `CREATE TEMP TABLE fork_barrier_probe (expected text NOT NULL) ON COMMIT DROP`)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `CREATE FUNCTION pg_temp.fork_barrier_probe_check() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF current_setting('dreamecho.branch_id',true) IS DISTINCT FROM NEW.expected THEN RAISE EXCEPTION 'unexpected deferred branch'; END IF; RETURN NEW; END $$`)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `CREATE CONSTRAINT TRIGGER fork_barrier_probe_closed AFTER INSERT ON fork_barrier_probe DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION pg_temp.fork_barrier_probe_check()`)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `INSERT INTO fork_barrier_probe VALUES ($1)`, c.BranchID)
			if e != nil {
				return e
			}
			return StageDeferredScope(ctx, p, c)
		})
		if e != nil || k != Committed {
			t.Fatalf("barrier: %s %v", k, e)
		}
		k, e = m.Within(context.Background(), p, func(ctx context.Context) error {
			tx, e := Session(ctx)
			if e != nil {
				return e
			}
			var b string
			if e = tx.QueryRow(ctx, `SELECT current_setting('dreamecho.branch_id')`).Scan(&b); e != nil {
				return e
			}
			if b != p.BranchID {
				t.Fatalf("scope leaked: %s", b)
			}
			return nil
		})
		if e != nil || k != Committed {
			t.Fatalf("parent: %s %v", k, e)
		}
	})
	t.Run("unclosed rows reject", func(t *testing.T) {
		k, e := m.Within(context.Background(), p, func(ctx context.Context) error {
			tx, e := Session(ctx)
			if e != nil {
				return e
			}
			_, e = tx.Query(ctx, `SELECT generate_series(1,3)`)
			if e != nil {
				return e
			}
			return StageDeferredScope(ctx, p, c)
		})
		if k != KnownNotCommitted || !errors.Is(e, errOutstandingSQL) {
			t.Fatalf("pending rows: %s %v", k, e)
		}
	})
	t.Run("changed actual parent rejects", func(t *testing.T) {
		k, e := m.Within(context.Background(), p, func(ctx context.Context) error {
			tx, e := Session(ctx)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.branch_id',$1,true)`, c.BranchID); e != nil {
				return e
			}
			return StageDeferredScope(ctx, p, c)
		})
		if k != KnownNotCommitted || !errors.Is(e, errDeferredScope) {
			t.Fatalf("changed scope: %s %v", k, e)
		}
	})
	t.Run("deferred trigger cannot pollute observer", func(t *testing.T) {
		k, e := m.Within(context.Background(), p, func(ctx context.Context) error {
			tx, e := Session(ctx)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `CREATE TEMP TABLE fork_pollution_probe (n integer) ON COMMIT DROP`); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `CREATE FUNCTION pg_temp.fork_pollution_probe_check() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM set_config('dreamecho.observer_id','de_character_00000000000000000000000000',true); RETURN NEW; END $$`); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `CREATE CONSTRAINT TRIGGER fork_pollution_probe_closed AFTER INSERT ON fork_pollution_probe DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION pg_temp.fork_pollution_probe_check()`); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO fork_pollution_probe VALUES (1)`); e != nil {
				return e
			}
			return StageDeferredScope(ctx, p, c)
		})
		if k != KnownNotCommitted || !errors.Is(e, errDeferredScope) {
			t.Fatalf("observer pollution: %s %v", k, e)
		}
	})
}
