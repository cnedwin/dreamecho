//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestImageVideoPlayerSourceRevocationActualPostgres(t *testing.T) {
	for _, mode := range []string{"before_dispatch", "after_completion", "transient_source_lock"} {
		t.Run(mode, func(t *testing.T) {
			playerVisualGeneratedPNGScenarioWithin(t, func(turn *privatePlaytestHTTPTurn, svc *core.ImageVideoExecutionService, registry *productionAuthorRegistryFixture, player *httpFixture, handler http.Handler, _, selector map[string]any, calls *atomic.Int32, png []byte, storySnapshot func() string) bool {
				owner := recoveryRLSAdmit(t, turn, player, handler, selector)
				scope := domain.Scope{TenantID: owner.scope.TenantID, PrincipalID: owner.scope.PrincipalID, Region: owner.scope.Region}
				operation := owner.receipt.OperationID
				originalStory := storySnapshot()
				snapshot := func() string {
					t.Helper()
					var raw string
					e := registry.execution.admin.QueryRow(context.Background(), `SELECT jsonb_build_array(
      (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_quotes x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
      (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_admissions x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
      (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
      (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
      (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
      (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_operations.capability_execution_dispatches x WHERE (tenant_id,principal_id,region)=($1,$2,$3)),
      (SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (tenant_id,principal_id,region)=($1,$2,$3)))::text`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&raw)
					if e != nil {
						t.Fatal(e)
					}
					return raw
				}
				financial := func(wantOutcome, wantHeld, wantCaptured string, wantDispatch int) {
					t.Helper()
					var state, outcome, held, captured string
					var terminals, dispatches int
					e := registry.execution.admin.QueryRow(context.Background(), `SELECT j.state,c.business_outcome,m.held_units::text,m.captured_units::text,(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)) FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id) JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, operation).Scan(&state, &outcome, &held, &captured, &terminals, &dispatches)
					if e != nil || state != "DONE" || outcome != wantOutcome || held != wantHeld || captured != wantCaptured || terminals != 1 || dispatches != wantDispatch {
						t.Fatalf("terminal state=%s outcome=%s held=%s captured=%s terminals=%d dispatches=%d: %v", state, outcome, held, captured, terminals, dispatches, e)
					}
				}
				if mode == "transient_source_lock" {
					// A real competing database transaction must not be confused
					// with a positive erased-source observation.
					blocker, e := registry.execution.admin.Begin(context.Background())
					if e != nil {
						t.Fatal(e)
					}
					defer blocker.Rollback(context.Background())
					var revision int64
					if e = blocker.QueryRow(context.Background(), `SELECT revision FROM dreamecho_content.generation_governance WHERE (tenant_id,principal_id,region)=($1,$2,$3) FOR UPDATE`, scope.TenantID, scope.PrincipalID, scope.Region).Scan(&revision); e != nil {
						t.Fatal(e)
					}
					before := snapshot()
					e = svc.Drain(context.Background(), scope, 1)
					var lockError *pgconn.PgError
					if !errors.As(e, &lockError) || lockError.Code != "55P03" {
						t.Fatalf("expected actual source lock timeout, got %v", e)
					}
					if e = blocker.Rollback(context.Background()); e != nil {
						t.Fatal(e)
					}
					var held, captured, state string
					var terminals, dispatches int
					e = registry.execution.admin.QueryRow(context.Background(), `SELECT j.state,m.held_units::text,m.captured_units::text,(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)),(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches x WHERE (x.tenant_id,x.principal_id,x.region,x.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)) FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.account_money_reservations m USING(tenant_id,principal_id,region,operation_id) WHERE (j.tenant_id,j.principal_id,j.region,j.operation_id)=($1,$2,$3,$4)`, scope.TenantID, scope.PrincipalID, scope.Region, operation).Scan(&state, &held, &captured, &terminals, &dispatches)
					if e != nil || (state != "PENDING" && state != "LEASED") || held != "7" || captured != "0" || terminals != 0 || dispatches != 0 || calls.Load() != 0 || snapshot() != before || storySnapshot() != originalStory {
						t.Fatalf("transient read was incorrectly terminalized: state=%s held=%s captured=%s terminals=%d dispatches=%d error=%v", state, held, captured, terminals, dispatches, e)
					}
					return true
				}
				if mode == "before_dispatch" {
					turn.revoke(t)
					if e := svc.Drain(context.Background(), scope, 1); e != nil {
						t.Fatalf("post-revocation drain: %v", e)
					}
					if calls.Load() != 0 {
						t.Fatalf("provider calls=%d", calls.Load())
					}
					financial("ABORTED", "0", "0", 0)
					if storySnapshot() != originalStory {
						t.Fatal("optional media altered committed story")
					}
					return true
				}
				if e := svc.Drain(context.Background(), scope, 1); e != nil {
					t.Fatal(e)
				}
				if calls.Load() != 1 {
					t.Fatalf("provider calls=%d", calls.Load())
				}
				financial("COMMITTED", "0", "7", 1)
				result := recoveryRLSPost(t, handler, owner.token, "results", "", map[string]any{"schemaVersion": "2", "operationId": operation})
				var view struct {
					Payload struct {
						Asset struct {
							AssetID string `json:"assetId"`
						} `json:"asset"`
					} `json:"payload"`
				}
				if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &view) != nil || view.Payload.Asset.AssetID == "" {
					t.Fatalf("result %d %s", result.Code, result.Body.String())
				}
				id := view.Payload.Asset.AssetID
				lease := recoveryRLSPost(t, handler, owner.token, "read-leases", "", map[string]any{"schemaVersion": "2", "assetId": id})
				if lease.Code != 200 {
					t.Fatalf("lease %d", lease.Code)
				}
				var leaseView core.ImageVideoReadLease
				if json.Unmarshal(lease.Body.Bytes(), &leaseView) != nil || !leaseView.ExpiresAt.After(time.Now()) {
					t.Fatal("lease already expired")
				}
				read := func() *httptest.ResponseRecorder {
					r := httptest.NewRequest(http.MethodGet, "/api/dreamecho/v2/image-video/player/assets/"+id+"/content", nil)
					r.Header.Set("Authorization", "Bearer "+owner.token)
					r.Header.Set("X-DreamEcho-Visual-Lease", base64.RawURLEncoding.EncodeToString(lease.Body.Bytes()))
					r.Header.Set("Range", fmt.Sprintf("bytes=0-%d", len(png)-1))
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					return w
				}
				first := read()
				if first.Code != http.StatusPartialContent || !bytes.Equal(first.Body.Bytes(), png) {
					t.Fatalf("initial range %d", first.Code)
				}
				before := snapshot()
				turn.revoke(t)
				original := recoveryRLSPost(t, handler, owner.token, "originals", "", map[string]any{"schemaVersion": "2", "idempotencyKey": owner.receipt.IdempotencyKey, "requestFingerprint": owner.receipt.RequestFingerprint})
				var resolved domain.ImageVideoOriginal
				if original.Code != 200 || json.Unmarshal(original.Body.Bytes(), &resolved) != nil || resolved.Receipt == nil || resolved.Receipt.OperationID != operation {
					t.Fatalf("original metadata unavailable %d %s", original.Code, original.Body.String())
				}
				for _, w := range []*httptest.ResponseRecorder{recoveryRLSPost(t, handler, owner.token, "results", "", map[string]any{"schemaVersion": "2", "operationId": operation}), recoveryRLSPost(t, handler, owner.token, "read-leases", "", map[string]any{"schemaVersion": "2", "assetId": id}), read()} {
					var problem struct {
						Status    int            `json:"status"`
						ErrorCode string         `json:"errorCode"`
						Details   map[string]any `json:"details"`
					}
					if (w.Code != http.StatusNotFound && w.Code != http.StatusForbidden) || json.Unmarshal(w.Body.Bytes(), &problem) != nil || problem.Status != w.Code || (w.Code == http.StatusNotFound && problem.ErrorCode != "DREAMECHO_RESOURCE_NOT_FOUND") || (w.Code == http.StatusForbidden && problem.ErrorCode != "DREAMECHO_IDENTITY_FORBIDDEN") || len(problem.Details) != 0 || w.Header().Get("Content-Type") != "application/problem+json" || bytes.Contains(w.Body.Bytes(), png) {
						t.Fatalf("revoked media remained readable HTTP %d", w.Code)
					}
				}
				if calls.Load() != 1 || snapshot() != before || storySnapshot() != originalStory {
					t.Fatal("revocation/read changed dispatch, finance, procurement or committed story")
				}
				financial("COMMITTED", "0", "7", 1)
				return true
			}, time.Minute)
		})
	}
}
