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

var errPlayerMarkerRollback = errors.New("injected after marker SQL before commit")

type playerMarkerFault struct {
	inner    ports.UnitOfWork
	rollback bool
	fired    atomic.Bool
}

func (u *playerMarkerFault) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	changed := false
	k, err := u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, e := platform.Session(txctx)
		if e != nil {
			return e
		}
		count := func() (int, error) {
			var n int
			e := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_operations.image_video_execution_jobs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND state='RECONCILING'`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&n)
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
		changed = after == before+1 && u.fired.CompareAndSwap(false, true)
		if changed && u.rollback {
			return errPlayerMarkerRollback
		}
		return nil
	})
	if changed && !u.rollback && err == nil && k == domain.Committed {
		return domain.Reconciling, errors.New("marker committed; acknowledgement deliberately lost")
	}
	return k, err
}

func TestImageVideoPlayerMarkerFailureActualPostgres(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rollback bool
		expiry   bool
	}{{name: "known_rollback", rollback: true}, {name: "commit_ack_unknown"}, {name: "rollback_marker_then_lease_expiry", rollback: true, expiry: true}} {
		t.Run(tc.name, func(t *testing.T) {
			fault := &playerPrepareCommitFault{}
			marker := &playerMarkerFault{rollback: tc.rollback}
			hooks := playerVisualFixtureHooks{ConfigureExecution: func(c *core.ImageVideoExecutionConfig) {
				if tc.expiry {
					c.LeaseDuration = time.Second
				}
				marker.inner = c.WorkerUnitOfWork
				fault.inner = marker
				c.WorkerUnitOfWork = fault
			}}
			playerVisualGeneratedPNGScenarioWithHooks(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, _, selector map[string]any, calls *atomic.Int32, _ []byte, storySnapshot func() string) bool {
				owner := recoveryRLSAdmit(t, turn, player, handler, selector)
				scope := domain.Scope{TenantID: owner.scope.TenantID, PrincipalID: owner.scope.PrincipalID, Region: owner.scope.Region}
				operation := owner.receipt.OperationID
				story := storySnapshot()
				if err := svc.Drain(context.Background(), scope, 1); err != nil && !errors.Is(err, errPlayerMarkerRollback) {
					t.Fatal(err)
				}
				if !fault.fired.Load() || !marker.fired.Load() || calls.Load() != 0 {
					t.Fatalf("prepare=%v marker=%v runtime=%d", fault.fired.Load(), marker.fired.Load(), calls.Load())
				}

				var dispatch, provider, state, outcome, held, captured string
				var dispatches, reservations, admissions, terminals, observations int
				var withinLease bool
				read := func(expectedState string) {
					t.Helper()
					err := registry.execution.admin.QueryRow(context.Background(), `SELECT j.state,c.business_outcome,m.held_units::text,m.captured_units::text, j.lease_until > clock_timestamp(),
 (SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches d WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
 (SELECT dispatch_id FROM dreamecho_operations.capability_execution_dispatches d WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
 (SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches d WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
 (SELECT count(*) FROM dreamecho_commerce.account_money_reservations x WHERE (x.tenant_id,x.principal_id,x.region)=(j.tenant_id,j.principal_id,j.region)),
 (SELECT count(*) FROM dreamecho_commerce.performance_admissions x WHERE (x.tenant_id,x.principal_id,x.region)=(j.tenant_id,j.principal_id,j.region)),
 (SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
 (SELECT count(*) FROM dreamecho_operations.capability_execution_observations x JOIN dreamecho_operations.capability_execution_dispatches d USING(tenant_id,principal_id,region,provider_call_id) WHERE (d.tenant_id,d.principal_id,d.region,d.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id))
 FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, operation).Scan(&state, &outcome, &held, &captured, &withinLease, &dispatches, &dispatch, &provider, &reservations, &admissions, &terminals, &observations)
					if err != nil {
						t.Fatal(err)
					}

					if !withinLease || state != expectedState || outcome != "OPEN" || held != "7" || captured != "0" || dispatches != 1 || dispatch == "" || provider == "" || reservations != 1 || admissions != 1 || terminals != 0 || observations != 0 {
						t.Fatalf("unexpected unknown state=%s outcome=%s held=%s captured=%s dispatches=%d reservations=%d admissions=%d terminals=%d observations=%d", state, outcome, held, captured, dispatches, reservations, admissions, terminals, observations)
					}
				}
				expectedState := "RECONCILING"
				if tc.rollback {
					expectedState = "LEASED"
				}
				read(expectedState)
				originalDispatch, originalProvider := dispatch, provider
				snapshot := func() string {
					t.Helper()
					var raw string
					e := registry.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.accounts x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_admissions x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_terminal_receipts x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_dispatches x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billable_calls x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.cost_disputes x WHERE tenant_id=$1),
                  (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_observations x WHERE tenant_id=$1))::text`, scope.TenantID).Scan(&raw)
					if e != nil {
						t.Fatal(e)
					}
					return raw
				}
				beforeReads := snapshot()
				if tc.expiry {
					// Observe the real database clock and lease; never alter either.
					limit := time.Now().Add(5 * time.Second)
					for {
						var expired, beforeDeadline bool
						err := registry.execution.admin.QueryRow(context.Background(), `SELECT lease_until <= clock_timestamp(), deadline_at > clock_timestamp() FROM dreamecho_operations.image_video_execution_jobs WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, operation).Scan(&expired, &beforeDeadline)
						if err != nil {
							t.Fatal(err)
						}
						if !beforeDeadline {
							t.Fatal("original execution deadline elapsed before recovery")
						}
						if expired {
							break
						}
						if time.Now().After(limit) {
							t.Fatal("lease did not expire within five seconds")
						}
						time.Sleep(25 * time.Millisecond)
					}
					if err := svc.Drain(context.Background(), scope, 1); err != nil {
						t.Fatal(err)
					}
					read("RECONCILING")
					if dispatch != originalDispatch || provider != originalProvider || calls.Load() != 0 || storySnapshot() != story || snapshot() != beforeReads {
						t.Fatal("lease recovery changed original or financial/procurement records")
					}
					expectedState = "RECONCILING"
				}
				repeats := 2
				if tc.expiry {
					repeats = 1
				}
				for i := 0; i < repeats; i++ {
					original := recoveryRLSPost(t, handler, owner.token, "originals", "", map[string]any{"schemaVersion": "2", "idempotencyKey": owner.receipt.IdempotencyKey, "requestFingerprint": owner.receipt.RequestFingerprint})
					var located domain.ImageVideoOriginal
					if original.Code != 200 || json.Unmarshal(original.Body.Bytes(), &located) != nil || located.Receipt == nil || located.Receipt.OperationID != operation {
						t.Fatalf("original inspect: %d %s", original.Code, original.Body.String())
					}
					if err := svc.Drain(context.Background(), scope, 1); err != nil {
						t.Fatal(err)
					}
					read(expectedState)
					if dispatch != originalDispatch || provider != originalProvider || calls.Load() != 0 || storySnapshot() != story || snapshot() != beforeReads {
						t.Fatal("unknown original or once-only dispatch changed during recovery")
					}
				}
				return true
			}, time.Minute, hooks)
		})
	}
}
