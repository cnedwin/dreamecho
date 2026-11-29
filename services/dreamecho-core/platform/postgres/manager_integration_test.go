//go:build integration

package postgres

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("real disposable Core test database is required")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid dedicated test DSN")
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestRealPoolScopeResetsAfterCommitAndRollback(t *testing.T) {
	pool := integrationPool(t)
	manager, err := NewManager(pool, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	scope := Scope{TenantID: "de_tenant_00000000000000000000000001", PrincipalID: "de_principal_00000000000000000000000001", Region: "integration"}
	var retained context.Context
	var pid int
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		retained = ctx
		tx, err := Session(ctx)
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
			return err
		}
		var role string
		var bypass bool
		if err = tx.QueryRow(ctx, "SELECT current_user,rolbypassrls FROM pg_roles WHERE rolname=current_user").Scan(&role, &bypass); err != nil {
			return err
		}
		if role != "dreamecho_core" || bypass {
			return errors.New("unsafe transaction role")
		}
		_, err = tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES ($1,$2,$3)", scope.TenantID, scope.PrincipalID, scope.Region)
		return err
	})
	if err != nil || knowledge != Committed {
		t.Fatalf("commit: %s %v", knowledge, err)
	}
	if _, err = Session(retained); err == nil {
		t.Fatal("expired transaction session exposed")
	}
	var samePID int
	var tenant, principal string
	if err = pool.QueryRow(context.Background(), "SELECT pg_backend_pid(),coalesce(current_setting('dreamecho.tenant_id',true),''),coalesce(current_setting('dreamecho.principal_id',true),'')").Scan(&samePID, &tenant, &principal); err != nil {
		t.Fatal(err)
	}
	if pid != samePID || tenant != "" || principal != "" {
		t.Fatal("pooled connection leaked authority context")
	}
	other := scope
	other.PrincipalID = "de_principal_00000000000000000000000002"
	sentinel := errors.New("rollback requested")
	knowledge, err = manager.Within(context.Background(), other, func(ctx context.Context) error {
		tx, err := Session(ctx)
		if err != nil {
			return err
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_identity.principals").Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			t.Error("cross-principal read escaped RLS")
		}
		return sentinel
	})
	if knowledge != KnownNotCommitted || !errors.Is(err, sentinel) {
		t.Fatalf("rollback outcome: %s %v", knowledge, err)
	}
	if err = pool.QueryRow(context.Background(), "SELECT coalesce(current_setting('dreamecho.principal_id',true),'')").Scan(&principal); err != nil || principal != "" {
		t.Fatal("rollback leaked context")
	}
}

func TestStatementFailureRollsBackAsKnownUncommitted(t *testing.T) {
	pool := integrationPool(t)
	manager, _ := NewManager(pool, DefaultOptions())
	scope := Scope{TenantID: "de_tenant_00000000000000000000000003", PrincipalID: "de_principal_00000000000000000000000003", Region: "integration"}
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := Session(ctx)
		_, err := tx.Exec(ctx, "SET CONSTRAINTS ALL DEFERRED")
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES ($1,$2,$3)", scope.TenantID, scope.PrincipalID, scope.Region)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "SELECT set_config('statement_timeout','1ms',true)")
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "SELECT pg_sleep(0.05)")
		return err
	})
	if err == nil || knowledge != KnownNotCommitted {
		t.Fatalf("known SQL failure: %s %v", knowledge, err)
	}
}

func TestDeferredCommitConstraintFailureIsKnownRollback(t *testing.T) {
	pool := integrationPool(t)
	manager, _ := NewManager(pool, DefaultOptions())
	scope := Scope{TenantID: "de_tenant_00000000000000000000000005", PrincipalID: "de_principal_00000000000000000000000005", Region: "integration", InstanceID: "de_instance_00000000000000000000000005", BranchID: "de_branch_00000000000000000000000005"}
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := Session(ctx)
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES ($1,$2,$3)", scope.TenantID, scope.PrincipalID, scope.Region); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES ($1,$2,$3,$4)", scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id,active_turn_id) VALUES ($1,$2,$3,$4,$5,$6)", scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, "de_turn_00000000000000000000000005")
		return err
	})
	if err == nil || knowledge != KnownNotCommitted {
		t.Fatalf("deferred commit failure not known rollback: %s %v", knowledge, err)
	}
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM dreamecho_identity.principals WHERE tenant_id=$1", scope.TenantID).Scan(&count); err != nil || count != 0 {
		t.Fatal("deferred failure retained part of original transaction")
	}
}

func TestTransactionDeadlineAndNestedTransactionFailClosed(t *testing.T) {
	pool := integrationPool(t)
	manager, _ := NewManager(pool, DefaultOptions())
	scope := Scope{TenantID: "de_tenant_00000000000000000000000004", PrincipalID: "de_principal_00000000000000000000000004", Region: "integration"}
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	called := false
	_, err := manager.Within(ctx, scope, func(context.Context) error { called = true; return nil })
	if err == nil || called {
		t.Fatal("expired request entered transaction")
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, err := manager.Within(ctx, scope, func(context.Context) error { t.Fatal("nested callback ran"); return nil })
		if err == nil {
			t.Fatal("nested transaction accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRealCommittedTransactionWithLostReplyRemainsUnknown(t *testing.T) {
	admin := integrationPool(t)
	proxyAddress, dropped := dropOneCommitReply(t, admin.Config().ConnConfig.Host, admin.Config().ConnConfig.Port)
	cfg := admin.Config().Copy()
	host, portText, err := net.SplitHostPort(proxyAddress)
	if err != nil {
		t.Fatal(err)
	}
	port, err := net.LookupPort("tcp", portText)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Host = host
	cfg.ConnConfig.Port = uint16(port)
	cfg.ConnConfig.TLSConfig = nil
	cfg.ConnConfig.Fallbacks = nil
	throughProxy, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer throughProxy.Close()
	manager, _ := NewManager(throughProxy, DefaultOptions())
	scope := Scope{TenantID: "de_tenant_00000000000000000000000006", PrincipalID: "de_principal_00000000000000000000000006", Region: "integration"}
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := Session(ctx)
		_, err := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES ($1,$2,$3)", scope.TenantID, scope.PrincipalID, scope.Region)
		return err
	})
	if err == nil || knowledge != UnknownCommit {
		t.Fatalf("lost COMMIT reply pretended known outcome: %s %v", knowledge, err)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("proxy did not drop a real COMMIT acknowledgement")
	}
	var count int
	if err := admin.QueryRow(context.Background(), "SELECT count(*) FROM dreamecho_identity.principals WHERE tenant_id=$1 AND principal_id=$2", scope.TenantID, scope.PrincipalID).Scan(&count); err != nil || count != 1 {
		t.Fatal("original transaction did not durably commit exactly one row")
	}
}
