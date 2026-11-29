//go:build integration

package postgres_test

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"testing"
	"time"
)

func businessClosureService(t *testing.T, x *actualAuthorExecution, u ports.UnitOfWork, st ports.AuthorRuntimeBusinessClosureStore) *core.AuthorRuntimeBusinessClosureService {
	t.Helper()
	if u == nil {
		u = adapter.NewUnitOfWork(x.f.manager)
	}
	if st == nil {
		var e error
		st, e = adapter.NewAuthorRuntimeBusinessClosureStore(loadHTTPValidator(t))
		if e != nil {
			t.Fatal(e)
		}
	}
	s, e := core.NewAuthorRuntimeBusinessClosureService(core.AuthorRuntimeBusinessClosureServiceConfig{UnitOfWork: u, UserUnitOfWork: composition.NewGuardedUnitOfWork(u, x.config.Identity, time.Now), AuthorityStore: adapter.NewStore(), AuthorityVerifier: x.http.fixture.config.Authority, Tasks: x.f.store, Clock: x.f.store, Commerce: x.config.PerformanceOperations, Identity: x.config.Identity, Store: st, Validator: loadHTTPValidator(t)})
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func businessCancelCommand(t *testing.T, x *actualAuthorExecution) (context.Context, identity.Subject, commerce.PerformanceCancellationCommand) {
	t.Helper()
	var subject identity.Subject
	x.http.fixture.tx(func(ctx context.Context) error {
		var e error
		subject, e = x.config.Identity.RequireRole(ctx, x.http.token, "AUTHOR", time.Now())
		return e
	})
	b := x.write["admission"].(map[string]any)["body"].(map[string]any)
	r := x.write["receipt"].(map[string]any)
	raw, _ := json.Marshal(map[string]any{"ownerScopeHash": b["ownerScopeHash"], "admissionContentHash": r["admissionContentHash"], "expectedControlVersion": 1, "reason": "user_requested"})
	c, e := x.config.PerformanceOperations.DecodeCancellation(raw, x.locator.OperationID, "business_cancel_owned_0001")
	if e != nil {
		t.Fatal(e)
	}
	return core.WithSubject(context.Background(), subject, "AUTHOR"), subject, c
}
func businessErase(t *testing.T, x *actualAuthorExecution) {
	t.Helper()
	body := x.write["admission"].(map[string]any)["body"].(map[string]any)
	ed := body["anchor"].(map[string]any)["purpose"].(map[string]any)["editor"].(map[string]any)
	k, e := x.f.within(func(ctx context.Context) error {
		_, e := x.config.Characters.EraseVersion(ctx, content.Scope{TenantID: x.f.scope.TenantID, PrincipalID: x.f.scope.PrincipalID, Region: x.f.scope.Region}, content.CharacterErasureCommand{CharacterAssetID: ed["characterAssetId"].(string), Revision: uint64(ed["revision"].(float64)), ErasureID: typed("erasure", t.Name()+"business")})
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual source erasure", k, e)
	}
}
func businessAssertReleased(t *testing.T, x *actualAuthorExecution, price string) {
	t.Helper()
	var terminal, proof, results, locals, zeroSend, usage, trusted int
	var held, captured, released, state string
	e := x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND terminal_kind='aborted'),(SELECT count(*)FROM dreamecho_operations.author_runtime_business_exclusions WHERE tenant_id=$1 AND terminal_hash IS NOT NULL),(SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND source_kind='RESULT'),(SELECT count(*)FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=$1 AND trusted_terminal),(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT released_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&terminal, &proof, &results, &locals, &zeroSend, &usage, &trusted, &held, &captured, &released, &state)
	if e != nil || terminal != 1 || proof != 1 || results+locals+zeroSend+usage+trusted != 0 || held != "0" || captured != "0" || released != price || state != "DONE" {
		t.Fatal("business closure forged supplier/local authority or failed release", terminal, proof, results, locals, zeroSend, usage, trusted, held, captured, released, state, e)
	}
	var reserved, used int64
	if e = x.f.admin.QueryRow(context.Background(), `SELECT sum(hard_reserved),sum(hard_used)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1`, x.f.scope.TenantID).Scan(&reserved, &used); e != nil || reserved+used != 0 {
		t.Fatal("original windows not released exactly", reserved, used, e)
	}
	var physical int64
	k, e := x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_deployment_in_flight($1,$2,(SELECT deployment_id FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=$1 LIMIT 1))`, x.f.scope.TenantID, x.f.scope.Region).Scan(&physical)
	})
	if e != nil || k != platform.Committed || physical != 1 {
		t.Fatal("business closure released unknown physical responsibility", physical, k, e)
	}
}
func businessWaitResponse(t *testing.T, b *completionProbeBarrier, done <-chan completionProbeResult, sender *completionProbeSender, calls func() int64) {
	t.Helper()
	b.releaseOnce.Do(func() { close(b.release) })
	select {
	case r := <-done:
		if !sender.proposed || r.err == nil || r.value.Terminal != nil || calls() != 1 {
			t.Fatal("late proposal escaped closed business fence", sender.proposed, r.value, r.err, calls())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("late actual HTTP did not complete")
	}
}
func TestCoreAuthorRuntimeBusinessCancellationClosesUserButKeepsSupplierWhileHTTPInFlight(t *testing.T) {
	x, _, _, sender, b, done, calls := completionProbeStart(t)
	s := businessClosureService(t, x, nil, nil)
	ctx, subject, c := businessCancelCommand(t, x)
	v, e := s.CancelOwned(ctx, x.locator, subject, c)
	if e != nil || v.Knowledge != domain.Committed || v.Terminal == nil || v.Outcome != "aborted" {
		t.Fatal("actual current-author business cancellation", v.Knowledge, v.Outcome, e)
	}
	businessWaitResponse(t, b, done, sender, calls)
	businessAssertReleased(t, x, "7")
	before := completionProbeFinancial(t, x)
	old, e := s.CancelOwned(ctx, x.locator, subject, c)
	if e != nil || old.Terminal == nil || old.Terminal.Metadata != v.Terminal.Metadata || completionProbeFinancial(t, x) != before || calls() != 1 {
		t.Fatal("same-key cancellation replay mutated/rebought", old, e)
	}
}
func TestCoreAuthorRuntimeBusinessSourceErasureClosesWithoutBodyOrFreshClaim(t *testing.T) {
	x, _, _, sender, b, done, calls := completionProbeStart(t)
	businessErase(t, x)
	s := businessClosureService(t, x, nil, nil)
	v, e := s.CloseUnavailable(context.Background(), x.locator, "source_erased")
	if e != nil || v.Knowledge != domain.Committed || v.Terminal == nil || v.Outcome != "aborted" {
		t.Fatal("actual erased-source business exclusion", v.Knowledge, v.Outcome, e)
	}
	businessWaitResponse(t, b, done, sender, calls)
	businessAssertReleased(t, x, "7")
	before := completionProbeFinancial(t, x)
	old, e := s.InspectOriginal(context.Background(), x.locator)
	if e != nil || old.Terminal == nil || old.Terminal.Metadata != v.Terminal.Metadata || completionProbeFinancial(t, x) != before {
		t.Fatal("explicit readonly bodyless original recovery", old, e)
	}
}
func TestCoreAuthorRuntimeBusinessDeadlineAndAbsenceCannotRefundEarlyOrSend(t *testing.T) {
	x, _, _, _, calls := completionFixture(t, "7", false)
	s := businessClosureService(t, x, nil, nil)
	before := completionProbeFinancial(t, x)
	absent, e := s.InspectOriginal(context.Background(), x.locator)
	if e != nil || absent.Outcome != "not_located" || absent.Terminal != nil {
		t.Fatal("explicit absent metadata", absent, e)
	}
	v, e := s.CloseUnavailable(context.Background(), x.locator, "execution_deadline_reached")
	if e == nil || v.Terminal != nil || v.Knowledge != domain.KnownNotCommitted || completionProbeFinancial(t, x) != before || calls.Load() != 0 {
		t.Fatal("absence or unreached deadline became refund/send", v, e, calls.Load())
	}
}
