//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	world "dreamecho.local/core/internal/world/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestCorePrivateAuthoredChoiceWorldInitializesOnceAndReadsWithoutRebuilding(t *testing.T) {
	f := newAuthoredChoiceRuntimeFixture(t)
	scope, command := f.launchCommand(t)
	var original world.PlaytestCreationReceipt
	f.base.tx(scope, func(ctx context.Context) error {
		var e error
		original, e = f.createWithin(ctx, scope, command)
		return e
	})
	ws := world.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}
	for i := 0; i < 3; i++ {
		f.base.tx(scope, func(ctx context.Context) error {
			state, e := f.base.world.Read(ctx, ws)
			if e != nil {
				return e
			}
			bindings, e := f.base.world.ReadPrivatePlaytestChoiceBindings(ctx, ws)
			if e != nil {
				return e
			}
			if state.Revision != 0 || len(state.Decisions) != 1 || state.Decisions[0].Resolved || len(state.Decisions[0].Options) != 2 || len(bindings) != 1 || bindings[0].DecisionPointID != state.Decisions[0].ID || bindings[0].SceneID != state.SceneID {
				t.Fatal("actual V2 entry must initialize one bound unresolved decision before any intro", state, bindings)
			}
			for _, option := range state.Decisions[0].Options {
				if !option.Available || option.RequiredItemID != "" {
					t.Fatal("author choice cannot carry conditions", option)
				}
			}
			if _, e = f.base.world.ValidateAction(ctx, ws, world.Intent{Kind: "choose", DecisionPointID: state.Decisions[0].ID, OptionID: state.Decisions[0].Options[0].ID}, world.Proposal{}); e != nil {
				t.Fatal("direct legal choose must be allowed before intro", e)
			}
			got, e := f.createWithin(ctx, scope, command)
			if e != nil || !got.Replayed || !bytes.Equal(got.JSON, original.JSON) {
				t.Fatal("original replay cannot rebuild choice or rewrite receipt", got.Replayed, e)
			}
			return nil
		})
	}
	var decisions, options, bindings int
	if e := f.base.admin.QueryRow(context.Background(), `SELECT (SELECT count(*)FROM dreamecho_world.runtime_decisions WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.runtime_options WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.private_playtest_choice_bindings WHERE instance_id=$1)`, scope.InstanceID).Scan(&decisions, &options, &bindings); e != nil || decisions != 1 || options != 2 || bindings != 1 {
		t.Fatal("read and replay must leave exact one-time rows", decisions, options, bindings, e)
	}
	for _, axis := range []string{"tenant", "principal", "region", "instance", "branch"} {
		t.Run("rls_"+axis, func(t *testing.T) {
			other := scope
			switch axis {
			case "tenant":
				other.TenantID = f.base.id("tenant", "other")
			case "principal":
				other.PrincipalID = f.base.id("principal", "other")
			case "region":
				other.Region = "another-private-region"
			case "instance":
				other.InstanceID = f.base.id("instance", "other")
			case "branch":
				other.BranchID = f.base.id("branch", "other")
			}
			f.base.tx(other, func(ctx context.Context) error {
				got, e := f.base.world.ReadPrivatePlaytestChoiceBindings(ctx, ws)
				if e != nil || len(got) != 0 {
					t.Fatal("full five-key actual RLS must hide original choice origin", axis, got, e)
				}
				return nil
			})
			k, e := f.base.manager.Within(context.Background(), other, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_world.private_playtest_choice_bindings SELECT * FROM jsonb_populate_record(NULL::dreamecho_world.private_playtest_choice_bindings,jsonb_build_object('tenant_id',$1::text,'principal_id',$2::text,'region',$3::text,'instance_id',$4::text,'branch_id',$5::text,'decision_id',$6::text,'scene_id',$7::text))`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, f.base.id("decisionpoint", "cross_scope"), f.base.id("scene", "cross_scope"))
				return e
			})
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "42501" {
				t.Fatal("full five-key write RLS must reject before foreign keys/closure", axis, k, e)
			}
		})
	}
}
