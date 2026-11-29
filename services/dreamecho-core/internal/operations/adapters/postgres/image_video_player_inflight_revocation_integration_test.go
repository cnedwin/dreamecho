//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestImageVideoPlayerInflightRevocationActualPostgres(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	playerVisualGeneratedPNGScenarioWithHooks(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, _, selector map[string]any, calls *atomic.Int32, png []byte, storySnapshot func() string) bool {
		owner := recoveryRLSAdmit(t, turn, player, handler, selector)
		scope := domain.Scope{TenantID: owner.scope.TenantID, PrincipalID: owner.scope.PrincipalID, Region: owner.scope.Region}
		op := owner.receipt.OperationID
		story := storySnapshot()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- svc.Drain(ctx, scope, 1) }()
		select {
		case <-entered:
		case err := <-done:
			t.Fatalf("drain ended before vendor received request: %v", err)
		case <-ctx.Done():
			t.Fatal("vendor request not reached")
		}
		if calls.Load() != 1 {
			t.Fatalf("vendor calls at gate: %d", calls.Load())
		}
		// Capture immutable dispatch identity and supplier accounting as they exist when the vendor has consumed the request.
		var dispatchID, supplierBefore string
		err := registry.execution.admin.QueryRow(ctx, `SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches WHERE (tenant_id,principal_id,region,operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, op).Scan(&dispatchID)
		if err != nil || dispatchID == "" {
			t.Fatalf("original dispatch identity: %v", err)
		}
		supplier := func() string {
			t.Helper()
			var raw string
			e := registry.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
    (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billable_calls x WHERE tenant_id=$1),
    (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE tenant_id=$1),
    (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.cost_disputes x WHERE tenant_id=$1),
    (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_observations x WHERE tenant_id=$1))::text`, scope.TenantID).Scan(&raw)
			if e != nil {
				t.Fatal(e)
			}
			return raw
		}
		supplierBefore = supplier()
		turn.revoke(t)
		unblock()
		select {
		case err = <-done:
			if err != nil {
				t.Fatalf("in-flight drain after revocation: %v", err)
			}
		case <-ctx.Done():
			t.Fatal("in-flight drain did not finish")
		}
		var state, outcome, held, captured, released, afterID string
		var terminals, dispatches, stages, assets, adoptions int
		err = registry.execution.admin.QueryRow(ctx, `SELECT j.state,c.business_outcome,m.held_units::text,m.captured_units::text,m.released_units::text,
   (SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
   (SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
   (SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
   (SELECT count(*) FROM dreamecho_operations.image_video_execution_stages x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
   (SELECT count(*) FROM dreamecho_operations.image_video_execution_assets x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),
   (SELECT count(*) FROM dreamecho_content.image_video_adoptions x WHERE (x.tenant_id,x.principal_id,x.region)=(j.tenant_id,j.principal_id,j.region))
   FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, op).Scan(&state, &outcome, &held, &captured, &released, &terminals, &dispatches, &afterID, &stages, &assets, &adoptions)
		if err != nil || state != "DONE" || outcome != "ABORTED" || held != "0" || captured != "0" || released != "7" || terminals != 1 || dispatches != 1 || afterID != dispatchID || stages != 0 || assets != 0 || adoptions != 0 {
			t.Fatalf("revoked terminal state=%s outcome=%s held=%s captured=%s released=%s terminals=%d dispatches=%d stage=%d asset=%d adoption=%d identityRetained=%v: %v", state, outcome, held, captured, released, terminals, dispatches, stages, assets, adoptions, afterID == dispatchID, err)
		}
		supplierAfter := supplier()
		var retained bool
		if e := registry.execution.admin.QueryRow(context.Background(), `SELECT $1::jsonb @> $2::jsonb`, supplierAfter, supplierBefore).Scan(&retained); e != nil || !retained {
			t.Fatal("supplier call/cost history changed or erased across revocation")
		}
		financial := func() string {
			t.Helper()
			var raw string
			e := registry.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
			 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.accounts x WHERE tenant_id=$1),
			 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1),
			 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE tenant_id=$1),
			 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE tenant_id=$1),
			 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_terminal_receipts x WHERE tenant_id=$1),
			 (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_dispatches x WHERE tenant_id=$1))::text`, scope.TenantID).Scan(&raw)
			if e != nil {
				t.Fatal(e)
			}
			return raw
		}
		beforeReads := financial()
		result := recoveryRLSPost(t, handler, owner.token, "results", "", map[string]any{"schemaVersion": "2", "operationId": op})
		var problem struct {
			Status    int            `json:"status"`
			ErrorCode string         `json:"errorCode"`
			Details   map[string]any `json:"details"`
		}
		if (result.Code != http.StatusForbidden && result.Code != http.StatusNotFound) || json.Unmarshal(result.Body.Bytes(), &problem) != nil || problem.Status != result.Code || (result.Code == 403 && problem.ErrorCode != "DREAMECHO_IDENTITY_FORBIDDEN") || (result.Code == 404 && problem.ErrorCode != "DREAMECHO_RESOURCE_NOT_FOUND") || len(problem.Details) != 0 || result.Header().Get("Content-Type") != "application/problem+json" || bytes.Contains(result.Body.Bytes(), png) {
			t.Fatalf("revoked result disclosed, status %d", result.Code)
		}
		if err := svc.Drain(ctx, scope, 1); err != nil {
			t.Fatalf("repeat drain: %v", err)
		}
		if calls.Load() != 1 || storySnapshot() != story || supplier() != supplierAfter || financial() != beforeReads {
			t.Fatal("retry changed committed story, supplier history, or resent source")
		}
		return true
	}, time.Minute, playerVisualFixtureHooks{BeforeVendorReply: func() { close(entered); <-release }, RuntimeTimeout: 5 * time.Second})
}
