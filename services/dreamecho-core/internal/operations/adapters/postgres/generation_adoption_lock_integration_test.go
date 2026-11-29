//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// A genuine HTTP adoption competes with a second actual scoped transaction
// running cancellation's advisory/current-control prefix. Catalog observation
// proves the HTTP transaction is waiting on that exact backend before the
// cancellation read continues. No sleep chooses the ordering.
func TestGenerationAdoptionActualCancellationPrefixCannotDeadlock(t *testing.T) {
	own := actualAdoptionOwnerFixture(t, false)
	before := retailFinancialCounts(t, own.h)
	scope := own.x.f.scope
	actor := commerce.PerformanceOperationActor{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, RequiredRole: "AUTHOR", SessionEpoch: 19, AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano), Intent: "cancellation_create"}
	pinned := make(chan int32, 1)
	continueCancellation := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, e := own.x.f.within(func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `SET LOCAL lock_timeout='5s'`); e != nil {
				return e
			}
			var pid int32
			if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('dreamecho.performance.operation.v1:'||dreamecho_commerce.performance_owner_scope_hash($1,$2,$3)||':'||$4,0))`, scope.TenantID, scope.PrincipalID, scope.Region, own.x.locator.OperationID); e != nil {
				return e
			}
			pinned <- pid
			select {
			case <-continueCancellation:
			case <-time.After(5 * time.Second):
				return errors.New("HTTP adoption did not reach the exact operation barrier")
			}
			state, e := own.x.config.PerformanceOperations.ReadCancellationCurrent(ctx, actor, own.x.locator.OperationID)
			if e == nil && (state.Body.Terminal == nil || state.Body.Status != "committed") {
				return errors.New("actual cancellation read lost terminal")
			}
			return e
		})
		done <- e
	}()
	var pid int32
	select {
	case pid = <-pinned:
	case e := <-done:
		t.Fatal(e)
	case <-time.After(6 * time.Second):
		t.Fatal("cancellation operation lock not acquired")
	}
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		response <- own.h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(own.raw), "r30_adopt_cancel_prefix_01")
	}()
	blocked := false
	until := time.Now().Add(2 * time.Second)
	for time.Now().Before(until) {
		e := own.x.f.admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datid=(SELECT oid FROM pg_database WHERE datname=current_database())AND pid<>$1 AND $1=ANY(pg_blocking_pids(pid))AND wait_event_type='Lock')`, pid).Scan(&blocked)
		if e != nil {
			close(continueCancellation)
			t.Fatal(e)
		}
		if blocked {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(continueCancellation)
	if !blocked {
		t.Fatal("HTTP adoption never waited on the actual cancellation backend")
	}
	if e := <-done; e != nil {
		t.Errorf("actual cancellation control read failed: %v", e)
	}
	reply := <-response
	adopted := decodeContentHTTP(t, reply, 201)
	if adopted["kind"] != "located" {
		t.Fatal("adoption metadata missing")
	}
	var receipts, revisions, roots, writes int
	if e := own.x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_content.generation_adoptions WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_content.character_revisions WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_content.generation_adoption_writes WHERE tenant_id=$1 AND principal_id=$2)`, scope.TenantID, scope.PrincipalID).Scan(&receipts, &revisions, &roots, &writes); e != nil || receipts != 1 || revisions != 2 || roots != 1 || writes != 1 {
		t.Fatal("atomic adoption differed", receipts, revisions, roots, writes, e)
	}
	if before != retailFinancialCounts(t, own.h) {
		t.Fatal("adoption/cancellation metadata read changed money")
	}

	t.Run("exact_original_does_not_wait_for_fresh_operation_lock", func(t *testing.T) {
		k, e := own.x.f.within(func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('dreamecho.performance.operation.v1:'||dreamecho_commerce.performance_owner_scope_hash($1,$2,$3)||':'||$4,0))`, scope.TenantID, scope.PrincipalID, scope.Region, own.x.locator.OperationID); e != nil {
				return e
			}
			replay := own.h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(own.raw), "r30_adopt_cancel_prefix_01")
			got := decodeContentHTTP(t, replay, 200)
			if performanceCanonical(t, got) != performanceCanonical(t, adopted) {
				return errors.New("exact original changed")
			}
			query, _ := json.Marshal(map[string]any{"ownerScopeHash": own.request.OwnerScopeHash, "idempotencyKey": "r30_adopt_cancel_prefix_01", "requestFingerprint": own.fingerprint})
			read := decodeContentHTTP(t, own.h.call("POST", "/api/dreamecho/v1/generated-content-adoption-original-queries", string(query), ""), 200)
			if performanceCanonical(t, read) != performanceCanonical(t, adopted) {
				return errors.New("readonly original changed")
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatal("original used fresh barrier", k, e)
		}
	})
	// No public cancellation mutation is issued: the competing connection only
	// exercises the same real current-control lock prefix and terminal read.
	t.Run("wrong_owner_and_actor_reject_before_source_lock", func(t *testing.T) {
		service := content.NewGenerationAdoptionService(contentDB.NewStore(), loadHTTPValidator(t), own.x.config.GenerationSources, own.x.config.Characters, own.x.config.Content)
		a := content.GenerationSourceActor{Scope: content.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}, Purpose: "author_result_read", SessionEpoch: 19, AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)}
		q := own.request.Source
		q.OwnerScopeHash = "sha256:" + "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
		if e := service.LockSourceOperation(context.Background(), a, q); !errors.Is(e, content.ErrInvalid) {
			t.Fatal("wrong owner reached source lock", e)
		}
		q = own.request.Source
		a.Purpose = "erase"
		if e := service.LockSourceOperation(context.Background(), a, q); !errors.Is(e, content.ErrInvalid) {
			t.Fatal("wrong purpose reached source lock", e)
		}
		a.Purpose = "author_result_read"
		a.AuthorizationVersion = 0
		if e := service.LockSourceOperation(context.Background(), a, q); !errors.Is(e, content.ErrInvalid) {
			t.Fatal("invalid actor reached source lock", e)
		}
	})
}
