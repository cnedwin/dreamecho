//go:build integration

package postgres_test

import (
	"context"
	worldadapter "dreamecho.local/core/internal/world/adapters/postgres"
	"dreamecho.local/core/internal/world/application/facade"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"os"
	"strings"
	"testing"
	"time"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func worldID(kind string) string { return "de_" + kind + "_" + strings.Repeat("2", 26) }
func worldPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("disposable real PostgreSQL required")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
func worldScope() platform.Scope {
	return platform.Scope{TenantID: worldID("tenant"), PrincipalID: worldID("principal"), Region: "world-integration", InstanceID: worldID("instance"), BranchID: worldID("branch")}
}
func TestWorldTypedTablesRequireForcedScopedRLS(t *testing.T) {
	pool := worldPool(t)
	manager, _ := platform.NewManager(pool, platform.DefaultOptions())
	_, err := manager.Within(context.Background(), worldScope(), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, table := range []string{"runtime_scenes", "runtime_characters", "runtime_inventory", "runtime_decisions", "runtime_options", "runtime_hotspots", "runtime_relationship_metrics", "runtime_rules", "event_actions", "relationship_effects"} {
			var forced, enabled bool
			if err := tx.QueryRow(ctx, "SELECT relforcerowsecurity,relrowsecurity FROM pg_class WHERE oid=('dreamecho_world.'||$1)::regclass", table).Scan(&forced, &enabled); err != nil {
				return err
			}
			if !forced || !enabled {
				t.Fatalf("world table %s does not force row security", table)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func scopedFixture() facade.SetupCommand {
	return facade.SetupCommand{DevelopmentFixture: true, State: facade.WorldState{SceneID: worldID("scene"), PresentCharacterIDs: []string{worldID("character"), "de_character_" + strings.Repeat("3", 26)}, Inventory: []facade.InventoryItem{{ItemID: worldID("item"), Quantity: 1}}, Decisions: []facade.DecisionPoint{{ID: worldID("decisionpoint"), Options: []facade.ChoiceOption{{ID: worldID("option"), Available: true, RequiredItemID: worldID("item")}}}}, Hotspots: []facade.Hotspot{{ID: worldID("item"), SceneID: worldID("scene"), Visible: true}}, Relationships: []facade.RelationshipState{{CharacterID: worldID("character"), Metric: "trust", Value: 20}}}, Rules: []facade.RelationshipRule{{RuleID: worldID("rule"), Trigger: "used_item", TriggerObjectID: worldID("item"), CharacterID: worldID("character"), Metric: "trust", Delta: 5, Minimum: 0, Maximum: 100}}}
}
func publicScope(s platform.Scope) facade.Scope {
	return facade.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
}
func seedWorld(t *testing.T, manager *platform.Manager, s platform.Scope, service *facade.Service, setup ...facade.SetupCommand) {
	t.Helper()
	_, err := manager.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES ($1,$2,$3)", s.TenantID, s.PrincipalID, s.Region); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_world.instances(tenant_id,principal_id,region,instance_id) VALUES ($1,$2,$3,$4)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES ($1,$2,$3,$4,$5)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID); err != nil {
			return err
		}
		command := scopedFixture()
		if len(setup) > 0 {
			command = setup[0]
		}
		return service.Setup(ctx, publicScope(s), command)
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestWorldFixtureRoundTripsAndNoScopeCanBorrowIt(t *testing.T) {
	pool := worldPool(t)
	manager, _ := platform.NewManager(pool, platform.DefaultOptions())
	service := facade.NewService(worldadapter.NewRepository())
	s := worldScope()
	seedWorld(t, manager, s, service)
	if _, err := service.Read(context.Background(), publicScope(s)); err == nil {
		t.Fatal("repository accepted a context outside the shared transaction")
	}
	_, err := manager.Within(context.Background(), s, func(ctx context.Context) error {
		state, err := service.Read(ctx, publicScope(s))
		if err != nil {
			return err
		}
		if state.Revision != 0 || len(state.PresentCharacterIDs) != 2 || len(state.Inventory) != 1 || state.Inventory[0].Quantity != 1 || len(state.Decisions) != 1 || len(state.Hotspots) != 1 || len(state.Relationships) != 1 {
			t.Fatalf("typed fixture did not round trip: %+v", state)
		}
		approved, err := service.ValidateAction(ctx, publicScope(s), facade.Intent{Kind: "use_item", ItemID: worldID("item"), TargetCharacterID: worldID("character")}, facade.Proposal{})
		if err != nil {
			return err
		}
		if approved.State().Inventory[0].Quantity != 0 || approved.State().Relationships[0].Value != 25 || len(approved.RelationshipChanges()) != 1 {
			t.Fatal("stored Core rules did not drive the approved action")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, dimension := range []string{"tenant", "principal", "region", "instance", "branch"} {
		t.Run(dimension, func(t *testing.T) {
			other := s
			switch dimension {
			case "tenant":
				other.TenantID = "de_tenant_" + strings.Repeat("4", 26)
			case "principal":
				other.PrincipalID = "de_principal_" + strings.Repeat("4", 26)
			case "region":
				other.Region = "elsewhere"
			case "instance":
				other.InstanceID = "de_instance_" + strings.Repeat("4", 26)
			case "branch":
				other.BranchID = "de_branch_" + strings.Repeat("4", 26)
			}
			_, err := manager.Within(context.Background(), other, func(ctx context.Context) error {
				if _, err := service.Read(ctx, publicScope(s)); !errors.Is(err, facade.ErrNotFound) {
					t.Fatalf("%s scope borrowed another world: %v", dimension, err)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestWorldTypedRowsRejectCrossBranchReferencesAndRetiredWriter(t *testing.T) {
	pool := worldPool(t)
	manager, _ := platform.NewManager(pool, platform.DefaultOptions())
	s := worldScope()
	s.Region = "world-cross-branch"
	service := facade.NewService(worldadapter.NewRepository())
	seedWorld(t, manager, s, service)
	_, err := manager.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, "SELECT * FROM dreamecho_world.relationship_states")
		return err
	})
	if err == nil {
		t.Fatal("retired trust store remained accessible to Core")
	}
	_, err = manager.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, "INSERT INTO dreamecho_world.runtime_options(tenant_id,principal_id,region,instance_id,branch_id,option_id,decision_id,available) VALUES ($1,$2,$3,$4,$5,$6,$7,true)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, "de_option_"+strings.Repeat("4", 26), "de_decisionpoint_"+strings.Repeat("4", 26))
		return err
	})
	if err == nil {
		t.Fatal("option referenced a decision absent from its own scope")
	}
}
func TestWorldSetupAndBranchMutationRollbackWithCaller(t *testing.T) {
	pool := worldPool(t)
	manager, _ := platform.NewManager(pool, platform.DefaultOptions())
	s := worldScope()
	s.Region = "world-rollback"
	service := facade.NewService(worldadapter.NewRepository())
	seedWorld(t, manager, s, service)
	sentinel := errors.New("caller rejected unit of work")
	_, err := manager.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, "UPDATE dreamecho_world.runtime_inventory SET quantity=0 WHERE tenant_id=$1", s.TenantID); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), s, func(ctx context.Context) error {
		state, err := service.Read(ctx, publicScope(s))
		if err != nil {
			return err
		}
		if state.Inventory[0].Quantity != 1 {
			t.Fatal("caller rollback leaked world effect")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestWorldFacadeCreatesOnlyFreshPrivateInstances(t *testing.T) {
	pool := worldPool(t)
	manager, _ := platform.NewManager(pool, platform.DefaultOptions())
	s := worldScope()
	s.Region = "world-created"
	service := facade.NewService(worldadapter.NewRepository())
	_, err := manager.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_identity.principals VALUES ($1,$2,$3)", s.TenantID, s.PrincipalID, s.Region); err != nil {
			return err
		}
		return service.CreateInstance(ctx, publicScope(s), scopedFixture())
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), s, func(ctx context.Context) error { return service.CreateInstance(ctx, publicScope(s), scopedFixture()) })
	if !errors.Is(err, facade.ErrConflict) {
		t.Fatalf("existing private instance was reset: %v", err)
	}
	_, err = manager.Within(context.Background(), s, func(ctx context.Context) error {
		command := scopedFixture()

		return service.Setup(ctx, publicScope(s), command)
	})
	if !errors.Is(err, facade.ErrConflict) {
		t.Fatalf("existing runtime state was reset: %v", err)
	}
}
func TestWorldApprovedCommitHasTypedFactsAndRollsBackWithCaller(t *testing.T) {
	pool := worldPool(t)
	manager, _ := platform.NewManager(pool, platform.DefaultOptions())
	s := worldScope()
	s.Region = "world-commit-rollback"
	service := facade.NewService(worldadapter.NewRepository())
	seedWorld(t, manager, s, service)
	sentinel := errors.New("later module rejected transaction")
	_, err := manager.Within(context.Background(), s, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.turns(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,input_fingerprint,commit_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, worldID("turn"), worldID("run"), "sha256:"+strings.Repeat("2", 64), worldID("commit")); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO dreamecho_interaction.runs(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id) VALUES($1,$2,$3,$4,$5,$6,$7)", s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, worldID("turn"), worldID("run")); err != nil {
			return err
		}
		if err := service.SetActiveTurn(ctx, publicScope(s), 0, "", worldID("turn")); err != nil {
			return err
		}
		approved, err := service.ValidateAction(ctx, publicScope(s), facade.Intent{Kind: "use_item", ItemID: worldID("item"), TargetCharacterID: worldID("character")}, facade.Proposal{})
		if err != nil {
			return err
		}
		result, err := service.CommitApproved(ctx, publicScope(s), facade.CommitCommand{ExpectedRevision: 0, TurnID: worldID("turn"), RunID: worldID("run"), EventID: worldID("event"), Approved: approved})
		if err != nil {
			return err
		}
		if result.AfterRevision != 1 {
			t.Fatal("revision did not advance")
		}
		state, err := service.Read(ctx, publicScope(s))
		if err != nil {
			return err
		}
		if state.Inventory[0].Quantity != 0 || state.Relationships[0].Value != 25 || state.Relationships[0].Revision != 1 {
			t.Fatal("typed approved state missing")
		}
		var kind, object string
		var before, after, delta int64
		if err := tx.QueryRow(ctx, "SELECT action_kind,object_id FROM dreamecho_world.event_actions WHERE event_id=$1", worldID("event")).Scan(&kind, &object); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT before_value,after_value,delta FROM dreamecho_world.relationship_effects WHERE event_id=$1", worldID("event")).Scan(&before, &after, &delta); err != nil {
			return err
		}
		if kind != "used_item" || object != worldID("item") || before != 20 || after != 25 || delta != 5 {
			t.Fatal("authoritative facts lack exact action/rule basis")
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), s, func(ctx context.Context) error {
		state, err := service.Read(ctx, publicScope(s))
		if err != nil {
			return err
		}
		if state.Revision != 0 || state.Inventory[0].Quantity != 1 || state.Relationships[0].Value != 20 {
			t.Fatal("rolled-back approved world effects leaked")
		}
		tx, _ := platform.Session(ctx)
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_world.events").Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			t.Fatal("rolled-back fact survived")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestWorldBranchLockSerializesIndependentConnections(t *testing.T) {
	pool := worldPool(t)
	manager, _ := platform.NewManager(pool, platform.DefaultOptions())
	s := worldScope()
	s.Region = "world-lock"
	service := facade.NewService(worldadapter.NewRepository())
	seedWorld(t, manager, s, service)
	locked := make(chan struct{})
	release := make(chan struct{})
	first := make(chan error, 1)
	go func() {
		_, err := manager.Within(context.Background(), s, func(ctx context.Context) error {
			if _, err := service.LockBranch(ctx, publicScope(s)); err != nil {
				return err
			}
			close(locked)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		first <- err
	}()
	select {
	case <-locked:
	case err := <-first:
		t.Fatalf("first branch lock failed: %v", err)
	case <-time.After(time.Second):
		t.Fatal("first branch lock did not become available")
	}
	knowledge, err := manager.Within(context.Background(), s, func(ctx context.Context) error { _, err := service.LockBranch(ctx, publicScope(s)); return err })
	close(release)
	if err == nil || knowledge != platform.KnownNotCommitted {
		t.Fatalf("independent connection bypassed branch lock: %s %v", knowledge, err)
	}
	var server *pgconn.PgError
	if !errors.As(err, &server) || server.Code != "55P03" {
		t.Fatalf("expected bounded PostgreSQL lock timeout, got %v", err)
	}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}
func TestWorldMigrationRejectsEveryExistingLegacyRelationshipRow(t *testing.T) {
	pool := worldPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// This dedicated scratch-only row is deliberately inserted with FK triggers
	// disabled so retirement must detect even a corrupt legacy orphan, never hide it.
	if _, err = tx.Exec(ctx, "SET LOCAL session_replication_role=replica"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "INSERT INTO dreamecho_world.relationship_states(tenant_id,principal_id,region,instance_id,branch_id,relationship_id,observer_id,subject_id,rule_event_id,revision,trust_score,milestone_code) VALUES($1,$2,'legacy-retirement',$3,$4,$5,$6,$7,$8,0,1,'')", worldID("tenant"), worldID("principal"), worldID("instance"), worldID("branch"), worldID("relationship"), worldID("character"), worldID("character"), worldID("event")); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "SET LOCAL session_replication_role=origin"); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../../../../../migrations/0005_world_state.sql")
	if err != nil {
		t.Fatal(err)
	}
	prefix := strings.SplitN(string(migration), "CREATE TABLE", 2)[0]
	_, err = tx.Exec(ctx, prefix)
	var server *pgconn.PgError
	if !errors.As(err, &server) || server.Code != "P0001" || !strings.Contains(server.Message, "requires explicit migration") {
		t.Fatalf("legacy authority rows were not detected by actual retirement migration: %v", err)
	}
}
func TestWorldPreservesAuthoredRelationshipRuleOrder(t *testing.T) {
	pool := worldPool(t)
	manager, _ := platform.NewManager(pool, platform.DefaultOptions())
	s := worldScope()
	s.Region = "world-rule-order"
	service := facade.NewService(worldadapter.NewRepository())
	command := scopedFixture()
	command.Rules[0].Maximum = 20
	second := command.Rules[0]
	second.RuleID = "de_rule_" + strings.Repeat("1", 26)
	second.Delta = -10
	command.Rules = append(command.Rules, second)
	seedWorld(t, manager, s, service, command)
	_, err := manager.Within(context.Background(), s, func(ctx context.Context) error {
		approved, err := service.ValidateAction(ctx, publicScope(s), facade.Intent{Kind: "use_item", ItemID: worldID("item"), TargetCharacterID: worldID("character")}, facade.Proposal{})
		if err != nil {
			return err
		}
		if approved.State().Relationships[0].Value != 10 {
			t.Fatalf("storage reordered authored clamping rules: %d", approved.State().Relationships[0].Value)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
