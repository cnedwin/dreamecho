//go:build integration

package postgres_test

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	bridge "dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"sync"
	"testing"
	"time"
)

type completionProbeBarrier struct {
	entered, release chan struct{}
	once             sync.Once
	releaseOnce      sync.Once
}
type completionProbeSender struct {
	actual   *bridge.AuthorClient
	proposed bool
}

func (s *completionProbeSender) SendAuthorRuntime(ctx context.Context, p *core.AuthorRuntimePermit) ([]byte, error) {
	raw, e := s.actual.SendAuthorRuntime(ctx, p)
	var v struct{ Status string }
	if e == nil && json.Unmarshal(raw, &v) == nil {
		s.proposed = v.Status == "proposed"
	}
	return raw, e
}

type completionProbeResult struct {
	value core.AuthorRuntimeCompletionResult
	err   error
}

func completionProbeFinancial(t *testing.T, x *actualAuthorExecution) string {
	t.Helper()
	var v string
	if e := x.f.admin.QueryRow(context.Background(), `SELECT jsonb_build_object('money',(SELECT jsonb_agg(to_jsonb(z)ORDER BY operation_id)FROM dreamecho_commerce.account_money_reservations z WHERE tenant_id=$1),'quota',(SELECT jsonb_agg(to_jsonb(z)ORDER BY operation_id,logical_quota_key,calendar_kind,window_start)FROM dreamecho_commerce.performance_quota_allocations z WHERE tenant_id=$1),'buckets',(SELECT jsonb_agg(to_jsonb(z)ORDER BY logical_quota_key,calendar_kind,window_start)FROM dreamecho_commerce.performance_quota_buckets z WHERE tenant_id=$1),'ledger',(SELECT jsonb_agg(to_jsonb(z)ORDER BY entry_id)FROM dreamecho_commerce.ledger_entries z WHERE tenant_id=$1))::text`, x.f.scope.TenantID).Scan(&v); e != nil {
		t.Fatal(e)
	}
	return v
}
func completionProbeStart(t *testing.T) (*actualAuthorExecution, *core.AuthorRuntimeCompletionService, *core.AuthorRuntimePermit, *completionProbeSender, *completionProbeBarrier, <-chan completionProbeResult, func() int64) {
	t.Helper()
	b := &completionProbeBarrier{entered: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(func() { b.releaseOnce.Do(func() { close(b.release) }) })
	x, runtime, client, p, calls := completionFixtureWithOptions(t, "7", false, completionFixtureOptions{BeforeVendorResponse: func(ctx context.Context) {
		b.once.Do(func() { close(b.entered) })
		select {
		case <-b.release:
		case <-ctx.Done():
		}
	}})
	store, _ := adapter.NewAuthorRuntimeRoutingStore(loadHTTPValidator(t))
	sender := &completionProbeSender{actual: client}
	service, e := core.NewAuthorRuntimeCompletionService(core.AuthorRuntimeCompletionServiceConfig{Runtime: runtime, Sender: sender, Store: store})
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan completionProbeResult, 1)
	go func() { v, e := service.Run(context.Background(), p); done <- completionProbeResult{v, e} }()
	select {
	case <-b.entered:
	case r := <-done:
		t.Fatal("completion ended before actual vendor barrier", r.value.Knowledge, r.err)
	case <-time.After(2 * time.Second):
		t.Fatal("actual vendor did not receive authenticated request")
	}
	t.Log("Actual signed AUTHOR exchange reached validated vendor request before mutation; no response released")
	return x, service, p, sender, b, done, calls.Load
}
func completionProbeAssertBlocked(t *testing.T, x *actualAuthorExecution, s *core.AuthorRuntimeCompletionService, p *core.AuthorRuntimePermit, sender *completionProbeSender, b *completionProbeBarrier, done <-chan completionProbeResult, calls func() int64, before string) {
	t.Helper()
	b.releaseOnce.Do(func() { close(b.release) })
	var r completionProbeResult
	select {
	case r = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("completion did not settle after response release")
	}
	if !sender.proposed || r.err == nil || r.value.Knowledge != domain.KnownNotCommitted || r.value.Terminal != nil || r.value.Outcome != "unknown" || calls() != 1 {
		t.Fatal("old authority accepted or vendor response not proven", sender.proposed, r.value.Knowledge, r.value.Outcome, r.err, calls())
	}
	if completionProbeFinancial(t, x) != before {
		t.Fatal("blocked post-HTTP completion changed original funding/quota/ledger")
	}
	var sources, terminals, completions, locals, exclusions, usage, dispatches, outcomes int
	var state string
	if e := x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_content.generation_sources WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_runtime_completions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_events WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=$1 AND trusted_terminal),(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&sources, &terminals, &completions, &locals, &exclusions, &usage, &dispatches, &outcomes, &state); e != nil || sources != 1 || terminals != 0 || completions != 0 || locals != 0 || exclusions != 0 || usage != 0 || dispatches != 1 || outcomes != 0 || state != "LEASED" {
		t.Fatal("blocked completion fabricated closure", sources, terminals, completions, locals, exclusions, usage, dispatches, outcomes, state, e)
	}
	var inFlight int64
	k, e := x.f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT dreamecho_operations.routing_deployment_in_flight($1,$2,(SELECT deployment_id FROM dreamecho_operations.performance_route_attempts WHERE tenant_id=$1 AND operation_id=$3))`, x.f.scope.TenantID, x.f.scope.Region, x.locator.OperationID).Scan(&inFlight)
	})
	if e != nil || k != platform.Committed || inFlight != 1 {
		t.Fatal("unknown physical capacity was released", inFlight, k, e)
	}
	if _, e = s.Run(context.Background(), p); e == nil || calls() != 1 {
		t.Fatal("blocked completion resent consumed request", e, calls())
	}
	t.Log("One complete real HTTP candidate rejected after fresh authority recheck; no RESULT/terminal/financial delta; consumed physical capacity remains1")
}
func TestCoreAuthorRuntimeCompletionSourceErasureWhileActualHTTPInFlight(t *testing.T) {
	x, s, p, sender, b, done, calls := completionProbeStart(t)
	before := completionProbeFinancial(t, x)
	body := x.write["admission"].(map[string]any)["body"].(map[string]any)
	editor := body["anchor"].(map[string]any)["purpose"].(map[string]any)["editor"].(map[string]any)
	scope := content.Scope{TenantID: x.f.scope.TenantID, PrincipalID: x.f.scope.PrincipalID, Region: x.f.scope.Region}
	k, e := x.f.within(func(ctx context.Context) error {
		_, e := x.config.Characters.EraseVersion(ctx, scope, content.CharacterErasureCommand{CharacterAssetID: editor["characterAssetId"].(string), Revision: uint64(editor["revision"].(float64)), ErasureID: typed("erasure", t.Name()+"during-http")})
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual source erasure did not commit while provider waited", k, e)
	}
	t.Log("Actual saved source erasure COMMITTED before HTTP response release")
	completionProbeAssertBlocked(t, x, s, p, sender, b, done, calls, before)
}
func TestCoreAuthorRuntimeCompletionClaimRenewalAndCancellationWhileActualHTTPInFlight(t *testing.T) {
	x, s, p, sender, b, done, calls := completionProbeStart(t)
	before := completionProbeFinancial(t, x)
	// Invoke actual exclusion + financial abort + DONE in one real UOW. The
	// existing consumed-external guard must reject this false zero-send claim.
	k, e := x.f.within(func(ctx context.Context) error {
		ex, e := x.service.ExcludeUndispatchedInTransaction(ctx, x.locator, domain.AuthorExecutionExclusionRequest{AuthorExecutionLocator: x.locator, ExclusionID: typed("decision", t.Name()+"cancel"), Reason: "user_cancel_zero_send"})
		if e != nil {
			return e
		}
		terminal, e := x.config.PerformanceOperations.AbortKnown(ctx, ex.Actor, ex.Negative)
		if e != nil {
			return e
		}
		_, e = x.service.FinalizeCancelledInTransaction(ctx, ex, terminal)
		return e
	})
	var pg *pgconn.PgError
	if k != platform.KnownNotCommitted || e == nil || !errors.As(e, &pg) || pg.Code != "23514" {
		t.Fatal("consumed in-flight cancellation was not authoritatively rejected", k, e)
	}
	var oldVersion uint64
	var after domain.AuthorExecutionTask
	k, e = x.f.within(func(ctx context.Context) error {
		task, e := x.f.store.LockTask(ctx, x.locator)
		if e != nil {
			return e
		}
		oldVersion = task.TaskVersion
		after, e = x.f.store.RenewTask(ctx, domain.AuthorExecutionRenew{Lease: domain.AuthorExecutionLeaseFromTask(task), LeaseDuration: 5 * time.Second})
		return e
	})
	if e != nil || k != platform.Committed || after.TaskVersion != oldVersion+1 {
		t.Fatal("actual current claim lease did not advance", k, e, oldVersion, after.TaskVersion)
	}
	t.Log("Actual false-zero-send cancellation rolled back, then actual same-claim task version renewed before HTTP response release")
	completionProbeAssertBlocked(t, x, s, p, sender, b, done, calls, before)
}
