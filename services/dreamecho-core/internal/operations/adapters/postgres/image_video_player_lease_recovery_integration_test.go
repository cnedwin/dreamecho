//go:build integration

package postgres_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

// The missing reader is deliberate: absence of sender evidence is not proof of no send.
func TestImageVideoPlayerLeaseRecoveryActualPostgres(t *testing.T) {
	fault := &playerPrepareCommitFault{}
	hooks := playerVisualFixtureHooks{ConfigureExecution: func(c *core.ImageVideoExecutionConfig) {
		fault.inner = c.WorkerUnitOfWork
		c.WorkerUnitOfWork = fault
		c.LeaseDuration = time.Second
		c.ResolutionReader = nil
	}}
	playerVisualGeneratedPNGScenarioWithHooks(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, _, selector map[string]any, calls *atomic.Int32, _ []byte, storySnapshot func() string) bool {
		owner := recoveryRLSAdmit(t, turn, player, handler, selector)
		scope := domain.Scope{TenantID: owner.scope.TenantID, PrincipalID: owner.scope.PrincipalID, Region: owner.scope.Region}
		op := owner.receipt.OperationID
		story := storySnapshot()
		ctx := context.Background()
		if err := svc.Drain(ctx, scope, 1); err != nil {
			t.Fatal(err)
		}
		if !fault.fired.Load() || calls.Load() != 0 {
			t.Fatalf("prepare fault=%v runtime calls=%d", fault.fired.Load(), calls.Load())
		}
		var lease time.Time
		var dispatch, provider, supplier, funding, initialState string
		var initialVersion int64
		err := registry.execution.admin.QueryRow(ctx, `SELECT j.lease_until,j.state,j.task_version,d.dispatch_id,d.provider_call_id,
          jsonb_build_array((SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billable_calls x WHERE x.tenant_id=j.tenant_id),
          (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE x.tenant_id=j.tenant_id),
          (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.cost_disputes x WHERE x.tenant_id=j.tenant_id))::text,
          (SELECT private_json::jsonb->'approved'->'source'->'procurement' FROM dreamecho_commerce.performance_admissions a WHERE (a.tenant_id,a.principal_id,a.region,a.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id))::text
          FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_operations.capability_execution_dispatches d USING(tenant_id,principal_id,region,operation_id)
          WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, op).Scan(&lease, &initialState, &initialVersion, &dispatch, &provider, &supplier, &funding)
		if err != nil || initialState != "RECONCILING" || dispatch == "" || provider == "" {
			t.Fatalf("original lease/dispatch: %v", err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			var expired bool
			if err := registry.execution.admin.QueryRow(ctx, `SELECT lease_until <= clock_timestamp() FROM dreamecho_operations.image_video_execution_jobs WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, op).Scan(&expired); err != nil {
				t.Fatal(err)
			}
			if expired {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("lease %s did not expire within bound", lease)
			}
			time.Sleep(20 * time.Millisecond)
		}
		if err := svc.Drain(ctx, scope, 1); err != nil {
			t.Fatalf("expired lease recovery: %v", err)
		}
		var state, outcome, held, captured, released, afterDispatch, afterProvider, afterSupplier, afterFunding string
		var dispatches, reservations, admissions, terminals, observations int
		var afterVersion int64
		err = registry.execution.admin.QueryRow(ctx, `SELECT j.state,j.task_version,c.business_outcome,m.held_units::text,m.captured_units::text,m.released_units::text,
          (SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
          d.dispatch_id,d.provider_call_id,
          (SELECT count(*) FROM dreamecho_commerce.account_money_reservations x WHERE (x.tenant_id,x.principal_id,x.region)=(j.tenant_id,j.principal_id,j.region)),
          (SELECT count(*) FROM dreamecho_commerce.performance_admissions x WHERE (x.tenant_id,x.principal_id,x.region)=(j.tenant_id,j.principal_id,j.region)),
          (SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
          (SELECT count(*) FROM dreamecho_operations.capability_execution_observations x JOIN dreamecho_operations.capability_execution_dispatches y USING(tenant_id,principal_id,region,provider_call_id) WHERE (y.tenant_id,y.principal_id,y.region,y.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
          jsonb_build_array((SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billable_calls x WHERE x.tenant_id=j.tenant_id),
          (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE x.tenant_id=j.tenant_id),
          (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.cost_disputes x WHERE x.tenant_id=j.tenant_id))::text,
          (SELECT private_json::jsonb->'approved'->'source'->'procurement' FROM dreamecho_commerce.performance_admissions a WHERE (a.tenant_id,a.principal_id,a.region,a.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id))::text
          FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id)
          JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id)
          JOIN dreamecho_operations.capability_execution_dispatches d USING(tenant_id,principal_id,region,operation_id)
          WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, op).Scan(&state, &afterVersion, &outcome, &held, &captured, &released, &dispatches, &afterDispatch, &afterProvider, &reservations, &admissions, &terminals, &observations, &afterSupplier, &afterFunding)
		if err != nil {
			t.Fatal(err)
		}
		if afterVersion <= initialVersion || state != "RECONCILING" || outcome != "OPEN" || held != "7" || captured != "0" || released != "0" || dispatches != 1 || reservations != 1 || admissions != 1 || terminals != 0 || observations != 0 || afterDispatch != dispatch || afterProvider != provider || afterSupplier != supplier || afterFunding != funding || calls.Load() != 0 || storySnapshot() != story {
			t.Fatalf("unsafe recovery state=%s outcome=%s held=%s captured=%s released=%s dispatches=%d reservations=%d admissions=%d terminals=%d observations=%d calls=%d identity=%v supplier=%v procurement=%v", state, outcome, held, captured, released, dispatches, reservations, admissions, terminals, observations, calls.Load(), afterDispatch == dispatch && afterProvider == provider, afterSupplier == supplier, afterFunding == funding)
		}
		return true
	}, time.Minute, hooks)
}
