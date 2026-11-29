//go:build integration

package postgres_test

import (
	"context"
	worldadapter "dreamecho.local/core/internal/world/adapters/postgres"
	"dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"testing"
)

func TestPlaytestEntryStorageIsForcedAndRuntimeHasNoPrivileges(t *testing.T) {
	pool := worldPool(t)
	for _, table := range []string{"dreamecho_world.instance_entry_bindings", "dreamecho_memory.content_ingress_origins"} {
		var enabled, forced, privileged bool
		e := pool.QueryRow(context.Background(), `SELECT relrowsecurity,relforcerowsecurity,has_table_privilege('dreamecho_runtime',oid,'SELECT,INSERT,UPDATE,DELETE') FROM pg_class WHERE oid=$1::regclass`, table).Scan(&enabled, &forced, &privileged)
		if e != nil || !enabled || !forced || privileged {
			t.Fatalf("entry authority table %s is absent/unprotected: %v", table, e)
		}
	}
}
func TestPlaytestStarterBindingComesFromExactOriginalReceipt(t *testing.T) {
	pool := worldPool(t)
	m, _ := platform.NewManager(pool, platform.DefaultOptions())
	service := facade.NewService(worldadapter.NewRepository())
	scope := worldScope()
	scope.Region = "entry-starter-binding"
	seedCreationPrincipal(t, m, scope)
	command := creation(t, scope)
	_, e := m.Within(context.Background(), scope, func(ctx context.Context) error { _, e := service.CreateWorld(ctx, owner(scope), command); return e })
	if e != nil {
		t.Fatal(e)
	}
	_, e = m.Within(context.Background(), scope, func(ctx context.Context) error {
		b, e := service.ReadEntryBinding(ctx, publicScope(scope))
		if e != nil {
			return e
		}
		if b.Kind != "development_fixture" || b.ContentVersion != command.PublishedContentVersion || len(b.OriginJSON) != 0 || b.IngressSourceID != "" {
			t.Fatalf("starter received fabricated private origin: %+v", b)
		}
		tx, _ := platform.Session(ctx)
		_, e = tx.Exec(ctx, `UPDATE dreamecho_world.instance_entry_bindings SET content_version=$1`, "sha256:0000000000000000000000000000000000000000000000000000000000000000")
		return e
	})
	if e == nil {
		t.Fatal("starter persisted binding was mutable")
	}
	stranger := scope
	stranger.PrincipalID = worldID("principal")
	stranger.Region = "entry-wrong-region"
	_, e = m.Within(context.Background(), stranger, func(ctx context.Context) error {
		_, e := service.ReadEntryBinding(ctx, publicScope(stranger))
		if !errors.Is(e, facade.ErrNotFound) {
			t.Fatalf("foreign origin: %v", e)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
