//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

type playerPrepareCommitFault struct {
	inner       ports.UnitOfWork
	fired       atomic.Bool
	afterCommit func()
	hint        error
}

func (u *playerPrepareCommitFault) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	inserted := false
	k, err := u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, e := platform.Session(txctx)
		if e != nil {
			return e
		}
		count := func() (int, error) {
			var n int
			e := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&n)
			return n, e
		}
		before, e := count()
		if e != nil {
			return e
		}
		if e = fn(txctx); e != nil {
			return e
		}
		after, e := count()
		if e != nil {
			return e
		}
		inserted = after == before+1
		return nil
	})
	if err == nil && k == domain.Committed && inserted && u.fired.CompareAndSwap(false, true) {
		if u.afterCommit != nil {
			u.afterCommit()
		}
		return domain.Reconciling, errors.Join(errors.New("committed PLAYER prepare acknowledgement deliberately lost"), u.hint)
	}
	return k, err
}

func TestImageVideoPlayerPrepareCommitUnknownActualPostgres(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
		hint   error
	}{
		{name: "normal"}, {name: "cancelled_request", cancel: true}, {name: "joined_budget_hint", hint: domain.ErrCapabilityProcurementExhausted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fault := &playerPrepareCommitFault{hint: tc.hint}
			hooks := playerVisualFixtureHooks{ConfigureExecution: func(c *core.ImageVideoExecutionConfig) {
				fault.inner = c.WorkerUnitOfWork
				c.WorkerUnitOfWork = fault
			}}
			playerVisualGeneratedPNGScenarioWithHooks(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, _, selector map[string]any, calls *atomic.Int32, _ []byte, storySnapshot func() string) bool {
				owner := recoveryRLSAdmit(t, turn, player, handler, selector)
				scope := domain.Scope{TenantID: owner.scope.TenantID, PrincipalID: owner.scope.PrincipalID, Region: owner.scope.Region}
				operation := owner.receipt.OperationID
				story := storySnapshot()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if tc.cancel {
					fault.afterCommit = cancel
				}
				if err := svc.Drain(ctx, scope, 1); err != nil && !(tc.cancel && errors.Is(err, context.Canceled)) {
					t.Fatal(err)
				}
				if !fault.fired.Load() || calls.Load() != 0 {
					t.Fatalf("lost prepare acknowledgement=%v synthetic runtime calls=%d", fault.fired.Load(), calls.Load())
				}
				var dispatch, provider, state, outcome, held, captured string
				var dispatches, reservations, admissions, terminals, observations int
				read := func() {
					t.Helper()
					err := registry.execution.admin.QueryRow(context.Background(), `SELECT j.state,c.business_outcome,m.held_units::text,m.captured_units::text,
 (SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches d WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
 (SELECT dispatch_id FROM dreamecho_operations.capability_execution_dispatches d WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
 (SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches d WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
 (SELECT count(*) FROM dreamecho_commerce.account_money_reservations x WHERE (x.tenant_id,x.principal_id,x.region)=(j.tenant_id,j.principal_id,j.region)),
 (SELECT count(*) FROM dreamecho_commerce.performance_admissions x WHERE (x.tenant_id,x.principal_id,x.region)=(j.tenant_id,j.principal_id,j.region)),
 (SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
 (SELECT count(*) FROM dreamecho_operations.capability_execution_observations x JOIN dreamecho_operations.capability_execution_dispatches d USING(tenant_id,principal_id,region,provider_call_id) WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id))
 FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, operation).Scan(&state, &outcome, &held, &captured, &dispatches, &dispatch, &provider, &reservations, &admissions, &terminals, &observations)
					if err != nil {
						t.Fatal(err)
					}
					if state != "RECONCILING" || outcome != "OPEN" || held != "7" || captured != "0" || dispatches != 1 || dispatch == "" || provider == "" || reservations != 1 || admissions != 1 || terminals != 0 || observations != 0 {
						t.Fatalf("unexpected unknown state=%s outcome=%s held=%s captured=%s dispatches=%d reservations=%d admissions=%d terminals=%d observations=%d", state, outcome, held, captured, dispatches, reservations, admissions, terminals, observations)
					}
				}
				read()
				originalDispatch, originalProvider := dispatch, provider
				for i := 0; i < 2; i++ {
					original := recoveryRLSPost(t, handler, owner.token, "originals", "", map[string]any{"schemaVersion": "2", "idempotencyKey": owner.receipt.IdempotencyKey, "requestFingerprint": owner.receipt.RequestFingerprint})
					var located domain.ImageVideoOriginal
					if original.Code != 200 || json.Unmarshal(original.Body.Bytes(), &located) != nil || located.Receipt == nil || located.Receipt.OperationID != operation {
						t.Fatalf("original inspect: %d %s", original.Code, original.Body.String())
					}
					if err := svc.Drain(context.Background(), scope, 1); err != nil {
						t.Fatal(err)
					}
					read()
					if dispatch != originalDispatch || provider != originalProvider || calls.Load() != 0 || storySnapshot() != story {
						t.Fatal("unknown original or once-only dispatch changed during recovery")
					}
				}
				return true
			}, time.Minute, hooks)
		})
	}
}
