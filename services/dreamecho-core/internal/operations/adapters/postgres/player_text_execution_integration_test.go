//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Real PLAYER quote/TxA, then a direct Core-role SQL dispatch. The absent47
// binding boundary is a real durable gap, not a claim that the public UI is on.
func TestCorePlayerTextRetailDispatchCannotBypassFrozenRouteBinding(t *testing.T) {
	p := newPlayerRetailFixture(t, "player-text-binding-raw")
	response := p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(p.request(t, p.quote, "player-text-raw")), "player_text_raw_missing_binding_01")
	if response.Code != 202 {
		t.Fatal("real reviewed retail admission", response.Code, response.Body.String())
	}
	before := retailFinancialCounts(t, p.player)
	var turn, run string
	if e := p.op.pool.QueryRow(context.Background(), `SELECT turn_id,run_id FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, p.scope.TenantID, p.scope.PrincipalID, p.scope.Region, p.scope.InstanceID, p.scope.BranchID).Scan(&turn, &run); e != nil {
		t.Fatal(e)
	}
	for _, clearScope := range []bool{false, true} {
		name := "normal_deferred_commit"
		if clearScope {
			name = "immediate_legacy_constraints_then_hidden_retail_scope"
		}
		t.Run(name, func(t *testing.T) {
			dispatch, call, step, operation := p.op.id("dispatch", name), p.op.id("providercall", name), p.op.id("step", name), p.op.id("operation", name)
			knowledge, e := p.op.config.UnitOfWork.Within(context.Background(), p.scope, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				if clearScope {
					if _, e := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE;SET CONSTRAINTS dreamecho_operations.player_text_old_dispatch_closed DEFERRED`); e != nil {
						return e
					}
				}
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_operations.dispatch_authorizations(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,request_hash,route_hash,step_id,call_attempt,budget_kind,expected_fence,expected_authority_generation)SELECT tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,$8,$9,$10,$11,$12,1,'NORMAL',execution_fence,authority_generation FROM dreamecho_interaction.turn_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7`, p.scope.TenantID, p.scope.PrincipalID, p.scope.Region, p.scope.InstanceID, p.scope.BranchID, turn, run, dispatch, call, digest("unbound request"), digest("not actual frozen route"), step)
				if e != nil {
					return e
				}
				_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.dispatch_bindings(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,plan_revision,step_id,call_attempt,consumption_operation_id,manifest_hash,context_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,1,$9,1,$10,$11,$12)`, p.scope.TenantID, p.scope.PrincipalID, p.scope.Region, p.scope.InstanceID, p.scope.BranchID, turn, run, dispatch, step, operation, digest("unbound manifest"), digest("unbound context"))
				if e != nil {
					return e
				}
				var actualCall string
				if e = tx.QueryRow(ctx, `SELECT dreamecho_operations.consume_dispatch($1)`, dispatch).Scan(&actualCall); e != nil {
					return e
				}
				if clearScope {
					_, e = tx.Exec(ctx, `SELECT set_config('dreamecho.principal_id','',true),set_config('dreamecho.instance_id','',true),set_config('dreamecho.branch_id','',true)`)
					return e
				}
				return nil
			})
			if e == nil || knowledge != core.KnownNotCommitted {
				t.Fatalf("unbound PLAYER dispatch COMMITTED without the accepted route/actor/worker binding: %s %v", knowledge, e)
			}
			var pgError *pgconn.PgError
			if !errors.As(e, &pgError) || (pgError.Code != "23514" && pgError.Code != "42501" && pgError.Code != "23503") {
				t.Fatal("expected actual SQL binding/authority rejection", e)
			}
			if after := retailFinancialCounts(t, p.player); after != before {
				t.Fatal("rejected unbound dispatch changed original resources")
			}
			var used, dispatches int
			if e = p.op.pool.QueryRow(context.Background(), `SELECT normal_calls_used,(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1 AND run_id=$2)FROM dreamecho_interaction.turn_controls WHERE turn_id=$1 AND run_id=$2`, turn, run).Scan(&used, &dispatches); e != nil || used != 0 || dispatches != 0 {
				t.Fatal("rejected raw send consumed original budget", used, dispatches, e)
			}
		})
	}
}

func TestCorePlayerTextWorkerReadsOnlyAcceptedRetailExecutionSnapshot(t *testing.T) {
	p := newPlayerRetailFixture(t, "player-text-original-worker-read")
	response := p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(p.request(t, p.quote, "player-text-worker-original")), "player_text_worker_original_01")
	if response.Code != 202 {
		t.Fatal("actual reviewed PLAYER admission", response.Code, response.Body.String())
	}
	var id commerce.PlayerTurnIdentity
	if e := p.op.pool.QueryRow(context.Background(), `SELECT turn_id,run_id,operation_id,commit_key,request_fingerprint FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, p.scope.TenantID, p.scope.PrincipalID, p.scope.Region, p.scope.InstanceID, p.scope.BranchID).Scan(&id.TurnID, &id.RunID, &id.OperationID, &id.CommitKey, &id.RequestFingerprint); e != nil {
		t.Fatal(e)
	}
	reader := commerce.NewPlayerTurnExecutionReader(commerceDB.NewPlayerTurnStore())
	before := retailFinancialCounts(t, p.player)
	k, e := p.op.config.UnitOfWork.Within(context.Background(), p.scope, func(ctx context.Context) error {
		original, e := reader.Read(ctx, commerce.PlayerTurnScope(p.scope), id)
		if e != nil {
			return e
		}
		if string(original.Command.CanonicalRouteJSON) != string(p.logicalRoute(t)) || original.Command.Identity != id || original.ChargeUnits != 7 || original.ReservationID == "" || original.Command.Actor.SessionEpoch != 19 || original.CreatedAt.IsZero() {
			t.Fatal("worker read did not retain the actual funded original")
		}
		original.Command.CanonicalRouteJSON[0] = '!'
		again, e := reader.Read(ctx, commerce.PlayerTurnScope(p.scope), id)
		if e != nil {
			return e
		}
		if string(again.Command.CanonicalRouteJSON) != string(p.logicalRoute(t)) {
			t.Fatal("worker snapshot aliases caller buffer")
		}
		return nil
	})
	if e != nil || k != core.Committed {
		t.Fatal("actual immutable worker snapshot", k, e)
	}
	if before != retailFinancialCounts(t, p.player) {
		t.Fatal("worker original read purchased or reserved again")
	}
	wrong := id
	wrong.RequestFingerprint = digest("another admitted request")
	k, e = p.op.config.UnitOfWork.Within(context.Background(), p.scope, func(ctx context.Context) error {
		_, e := reader.Read(ctx, commerce.PlayerTurnScope(p.scope), wrong)
		return e
	})
	if e == nil || k != core.KnownNotCommitted {
		t.Fatal("worker read accepted a changed original fingerprint", k, e)
	}
}

func TestCorePlayerTextAuthorPhysicalRegistrationKeepsOneSharedRoot(t *testing.T) {
	x := newActualAuthorExecution(t)
	x.admit(t)
	r := routingRequestFor(t, x, nil, "ugc_text", "player-root")
	deployment := r.request["frozenSelection"].(map[string]any)["orderedModels"].([]any)[0].(map[string]any)["deployment"].(map[string]any)["deployment"].(map[string]any)
	var roots, capacity int
	var raw string
	e := x.f.admin.QueryRow(context.Background(), `SELECT count(*),coalesce(min(max_in_flight),0),coalesce(min(physical_json),'')FROM dreamecho_operations.provider_physical_roots WHERE tenant_id=$1 AND region=$2 AND physical_binding_hash=$3`, x.f.scope.TenantID, x.f.scope.Region, deployment["physicalBindingHash"]).Scan(&roots, &capacity, &raw)
	if e != nil || roots != 1 || fmt.Sprint(capacity) != fmt.Sprint(deployment["maxInFlight"]) {
		t.Fatal("actual AUTHOR physical registration missing common root", roots, capacity, e)
	}
	if digest(raw) != deployment["physicalBindingHash"] {
		t.Fatal("shared physical root does not retain the actual immutable physical hash")
	}
	service := routingServiceForActual(t, r, nil)
	attempt := service.admit(t)
	service.evidence(t, attempt.OriginalQuery, "root-unknown", "unknown_none")
	var occupants int
	k, e := x.f.within(func(ctx context.Context) error {
		tx, err := platform.Session(ctx)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.player_text_physical_in_flight($1,$2,$3)`, x.f.scope.TenantID, x.f.scope.Region, deployment["physicalBindingHash"]).Scan(&occupants)
	})
	if e != nil || k != platform.Committed || occupants != 1 {
		t.Fatal("actual AUTHOR unknown disappeared from common physical occupancy", occupants, k, e)
	}
}
