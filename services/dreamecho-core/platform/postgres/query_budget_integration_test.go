//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRealQueryAdmissionExhaustionLeavesTransactionUsable(t *testing.T) {
	pool := integrationPool(t)
	manager, err := NewManager(pool, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	scope := Scope{TenantID: "de_tenant_00000000000000000000000041", PrincipalID: "de_principal_00000000000000000000000041", Region: "integration"}
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		limited, e := WithQueryBudget(ctx, 1, time.Second)
		if e != nil {
			return e
		}
		if _, e = WithQueryBudget(limited, 1, time.Second); e == nil {
			return errors.New("nested reset admitted")
		}
		tx, e := Session(limited)
		if e != nil {
			return e
		}
		var answer int
		if e = tx.QueryRow(limited, "SELECT 42").Scan(&answer); e != nil || answer != 42 {
			return errors.New("first real query unavailable")
		}
		// Invalid SQL would poison this transaction if it reached PostgreSQL.
		if e = tx.QueryRow(limited, "SELECT this_must_not_reach_postgresql").Scan(&answer); !errors.Is(e, ErrQueryBudget) {
			return errors.New("query not rejected before server")
		}
		base, e := Session(ctx)
		if e != nil {
			return e
		}
		return base.QueryRow(ctx, "SELECT 43").Scan(&answer)
	})
	if err != nil || knowledge != Committed {
		t.Fatalf("budget poisoned transaction: %s %v", knowledge, err)
	}
}

func TestRealQueryExhaustionRestoresNarrowedObserver(t *testing.T) {
	pool := integrationPool(t)
	manager, err := NewManager(pool, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	scope := Scope{TenantID: "de_tenant_00000000000000000000000042", PrincipalID: "de_principal_00000000000000000000000042", Region: "integration"}
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		limited, e := WithQueryBudget(ctx, 2, time.Second)
		if e != nil {
			return e
		}
		e = WithinObserver(limited, "de_character_00000000000000000000000042", func(inner context.Context) error {
			tx, e := Session(inner)
			if e != nil {
				return e
			}
			var value string
			if e = tx.QueryRow(inner, "SELECT current_setting('dreamecho.observer_id')").Scan(&value); e != nil {
				return e
			}
			return tx.QueryRow(inner, "SELECT this_must_not_reach_postgresql").Scan(&value)
		})
		if !errors.Is(e, ErrQueryBudget) {
			return errors.New("expected optional query exhaustion")
		}
		tx, e := Session(ctx)
		if e != nil {
			return e
		}
		var observer string
		if e = tx.QueryRow(ctx, "SELECT current_setting('dreamecho.observer_id')").Scan(&observer); e != nil {
			return e
		}
		if observer != "" {
			return errors.New("private observer leaked into fallback")
		}
		return nil
	})
	if err != nil || knowledge != Committed {
		t.Fatalf("observer restoration: %s %v", knowledge, err)
	}
}
