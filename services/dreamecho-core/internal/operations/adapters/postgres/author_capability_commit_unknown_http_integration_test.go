//go:build integration

package postgres_test

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type armAfterCapabilityResponse struct {
	inner core.AuthorCapabilitySender
	uow   *authorRuntimeConsumeUOW
}

func (s *armAfterCapabilityResponse) SendAuthorCapability(ctx context.Context, permit *core.AuthorCapabilityPermit) ([]byte, error) {
	raw, err := s.inner.SendAuthorCapability(ctx, permit)
	if err == nil {
		s.uow.armed = true
	}
	return raw, err
}

func TestAuthorCapabilityBackupActualCommitReplyLossRecoversOriginal(t *testing.T) {
	var target *authorRuntimeConsumeUOW
	var dropped <-chan struct{}
	authorCapabilityRealHTTPUnknownThenExtraBackup(t, authorFallbackOptions{
		playerPrice: "7",
		executionUOW: func(f *authorExecutionFixture, normal ports.UnitOfWork) ports.UnitOfWork {
			cfg := f.execution.Config().Copy()
			address, notice := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
			dropped = notice
			host, portText, err := net.SplitHostPort(address)
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.ParseUint(portText, 10, 16)
			if err != nil {
				t.Fatal(err)
			}
			cfg.ConnConfig.Host, cfg.ConnConfig.Port, cfg.MaxConns = host, uint16(port), 1
			pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pool.Close)
			manager, err := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			target = &authorRuntimeConsumeUOW{normal: normal, fault: adapter.NewUnitOfWork(manager)}
			return target
		},
		scenario: func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, first core.AuthorCapabilityInitialResult, locator domain.AuthorExecutionLocator, sender core.AuthorCapabilitySender, primary, backup *atomic.Int64) {
			wrapped := &armAfterCapabilityResponse{inner: sender, uow: target}
			config := core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: reg.store, Validator: loadHTTPValidator(t), Sender: wrapped, SigningKey: []byte(strings.Repeat("k", 32))}
			follow, err := core.NewAuthorCapabilityService(config)
			if err != nil {
				t.Fatal(err)
			}
			delay := time.Duration(first.Plan.RetryBackoffMs)*time.Millisecond + 25*time.Millisecond
			if delay > 30*time.Second || !time.Now().Add(delay).Before(first.Lease.LeaseUntil) {
				t.Fatal("bounded original retry window required")
			}
			time.Sleep(delay)
			result, err := follow.Continue(context.Background(), first.Lease)
			if err == nil || result.Knowledge != domain.Reconciling || result.Outcome != "unknown" || result.Terminal != nil || target.faultCalls != 1 || primary.Load() != 1 || backup.Load() != 1 {
				t.Fatalf("lost completion reply: knowledge=%v outcome=%s terminal=%v fault=%d primary=%d backup=%d err=%v", result.Knowledge, result.Outcome, result.Terminal != nil, target.faultCalls, primary.Load(), backup.Load(), err)
			}
			select {
			case <-dropped:
			case <-time.After(time.Second):
				t.Fatal("server COMMIT reply was not dropped")
			}
			target.armed = false
			var dispatches, extras, completions, sources, terminals int
			var captured, held, state, op, requestHash, candidateHash, resultID, terminalHash string
			err = reg.execution.admin.QueryRow(context.Background(), `SELECT
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND operation_id=$2 AND source_kind='RESULT'),
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2),
(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1 AND operation_id=$2),
(SELECT operation_id FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT request_hash FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT candidate_hash FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT result_source_id FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT terminal_hash FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2)`, locator.Scope.TenantID, locator.OperationID).Scan(&dispatches, &extras, &completions, &sources, &terminals, &captured, &held, &state, &op, &requestHash, &candidateHash, &resultID, &terminalHash)
			if err != nil || dispatches != 1 || extras != 1 || completions != 1 || sources != 1 || terminals != 1 || captured != "7" || held != "0" || state != "DONE" {
				t.Fatal("committed original", dispatches, extras, completions, sources, terminals, captured, held, state, err)
			}
			fresh, err := core.NewAuthorCapabilityService(config)
			if err != nil {
				t.Fatal(err)
			}
			original, err := fresh.InspectOriginal(context.Background(), locator)
			v := original.Original
			if err != nil || original.Knowledge != domain.Committed || !v.Located || v.OperationID != op || v.RequestHash != requestHash || v.CandidateHash != candidateHash || v.ResultSourceID != resultID || v.TerminalHash != terminalHash || target.faultCalls != 1 || primary.Load() != 1 || backup.Load() != 1 {
				t.Fatal("explicit original inspection", original, err)
			}
			if _, err = fresh.Continue(context.Background(), first.Lease); err == nil || primary.Load() != 1 || backup.Load() != 1 {
				t.Fatal("recovery resent", err)
			}
			var sameResult, sameTerminal, afterDispatches, afterExtras, afterCompletions, afterSources, afterTerminals int
			var afterCaptured, afterHeld string
			err = reg.execution.admin.QueryRow(context.Background(), `SELECT
(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND operation_id=$2 AND source_id=$3 AND source_kind='RESULT'),
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2 AND content_hash=$4),
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND operation_id=$2 AND source_kind='RESULT'),
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2),
(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2)`, locator.Scope.TenantID, locator.OperationID, resultID, terminalHash).Scan(&sameResult, &sameTerminal, &afterDispatches, &afterExtras, &afterCompletions, &afterSources, &afterTerminals, &afterCaptured, &afterHeld)
			if err != nil || sameResult != 1 || sameTerminal != 1 || afterDispatches != dispatches || afterExtras != extras || afterCompletions != completions || afterSources != sources || afterTerminals != terminals || afterCaptured != captured || afterHeld != held || target.faultCalls != 1 {
				t.Fatal("inspection or replay changed original", err)
			}
		},
	})
}
