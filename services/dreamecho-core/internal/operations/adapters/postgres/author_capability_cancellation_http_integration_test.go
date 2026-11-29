//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type cancelAfterCapabilityResponse struct {
	actual   core.AuthorCapabilitySender
	cancel   func()
	proposed bool
}

func (s *cancelAfterCapabilityResponse) SendAuthorCapability(ctx context.Context, permit *core.AuthorCapabilityPermit) ([]byte, error) {
	raw, err := s.actual.SendAuthorCapability(ctx, permit)
	if err != nil {
		return raw, err
	}
	var response struct {
		Status    string
		Transport struct {
			State       string
			OutputState string
			HTTPStatus  int
		}
	}
	if json.Unmarshal(raw, &response) == nil && response.Status == "proposed" && response.Transport.State == "response_received" && response.Transport.OutputState == "complete" && response.Transport.HTTPStatus == 200 {
		s.proposed = true
		s.cancel()
	}
	return raw, nil
}

func TestAuthorCapabilityBackupActualResponseLosesToPublicCancellation(t *testing.T) {
	var author *httpFixture
	var admission map[string]any
	authorCapabilityRealHTTPUnknownThenExtraBackup(t, authorFallbackOptions{
		playerPrice: "7", capabilityCancellation: true,
		captureAuthor: func(h *httpFixture, write map[string]any) { author, admission = h, write },
		scenario: func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, first core.AuthorCapabilityInitialResult, locator domain.AuthorExecutionLocator, sender core.AuthorCapabilitySender, primary, backup *atomic.Int64) {
			if author == nil || admission == nil {
				t.Fatal("real author fixture missing")
			}
			ctx := context.Background()
			receipt := admission["receipt"].(map[string]any)
			var version int64
			if err := reg.execution.admin.QueryRow(ctx, `SELECT control_version FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=$1 AND operation_id=$2`, locator.Scope.TenantID, locator.OperationID).Scan(&version); err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(map[string]any{"ownerScopeHash": receipt["ownerScopeHash"], "admissionContentHash": receipt["admissionContentHash"], "expectedControlVersion": version, "reason": "user_requested"})
			if err != nil {
				t.Fatal(err)
			}
			path := "/api/dreamecho/v1/authoring-performance-operations/" + locator.OperationID + "/cancellation-requests"
			const key = "author_v2_backup_cancel_01"
			var original []byte
			wrapped := &cancelAfterCapabilityResponse{actual: sender}
			wrapped.cancel = func() {
				response := author.call("POST", path, string(body), key)
				if response.Code != 200 {
					t.Fatalf("actual public cancellation HTTP %d: %s", response.Code, response.Body.String())
				}
				var decision map[string]any
				if json.Unmarshal(response.Body.Bytes(), &decision) != nil || decision["decision"] == nil {
					t.Fatal("missing actual cancellation decision")
				}
				original = append([]byte(nil), response.Body.Bytes()...)
			}
			follow, err := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: reg.store, Validator: loadHTTPValidator(t), Sender: wrapped, SigningKey: []byte(strings.Repeat("k", 32))})
			if err != nil {
				t.Fatal(err)
			}
			delay := time.Duration(first.Plan.RetryBackoffMs)*time.Millisecond + 25*time.Millisecond
			if delay > 30*time.Second || !time.Now().Add(delay).Before(first.Lease.LeaseUntil) {
				t.Fatal("bounded original retry window required")
			}
			time.Sleep(delay)
			result, err := follow.Continue(ctx, first.Lease)
			if !wrapped.proposed || len(original) == 0 || err == nil || result.Knowledge != domain.KnownNotCommitted || result.Terminal != nil || primary.Load() != 1 || backup.Load() != 1 {
				t.Fatal("late response escaped cancellation", wrapped.proposed, result.Knowledge, result.Outcome, err, primary.Load(), backup.Load())
			}
			var terminals, exclusions, decisions, results, completions, zeroSend, trusted, dispatches, unknown, extras int
			var held, captured, released, state, primaryID, backupID string
			query := `SELECT
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2 AND terminal_kind='aborted'),
(SELECT count(*) FROM dreamecho_operations.author_runtime_business_exclusions WHERE tenant_id=$1 AND operation_id=$2 AND terminal_hash IS NOT NULL),
(SELECT count(*) FROM dreamecho_commerce.performance_cancellation_decisions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND operation_id=$2 AND source_kind='RESULT'),
(SELECT count(*) FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=$1 AND operation_id=$2 AND trusted_terminal),
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches d LEFT JOIN dreamecho_operations.author_runtime_observations o USING(tenant_id,principal_id,region,operation_id) WHERE d.tenant_id=$1 AND d.operation_id=$2 AND coalesce(o.outcome,'unknown')='unknown'),
(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2 AND budget_kind='extra'),
(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT released_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1 AND operation_id=$2),
(SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2)`
			read := func() {
				t.Helper()
				if e := reg.execution.admin.QueryRow(ctx, query, locator.Scope.TenantID, locator.OperationID).Scan(&terminals, &exclusions, &decisions, &results, &completions, &zeroSend, &trusted, &dispatches, &unknown, &extras, &held, &captured, &released, &state, &primaryID, &backupID); e != nil {
					t.Fatal(e)
				}
			}
			check := func() {
				t.Helper()
				if terminals != 1 || exclusions != 1 || decisions != 1 || results != 0 || completions != 0 || zeroSend != 0 || trusted != 0 || dispatches != 1 || unknown != 1 || extras != 1 || held != "0" || captured != "0" || released != "7" || state != "DONE" || primaryID == "" || backupID == "" || primaryID == backupID {
					t.Fatal("cancellation and supplier invariants", terminals, exclusions, decisions, results, completions, zeroSend, trusted, dispatches, unknown, extras, held, captured, released, state)
				}
			}
			read()
			check()
			p, b := primaryID, backupID
			replay := author.call("POST", path, string(body), key)
			if replay.Code != 200 || replay.Body.String() != string(original) {
				t.Fatal("public cancellation replay changed original", replay.Code)
			}
			if _, err = follow.Continue(ctx, first.Lease); err == nil || primary.Load() != 1 || backup.Load() != 1 {
				t.Fatal("late retry resent", err)
			}
			read()
			check()
			if primaryID != p || backupID != b {
				t.Fatal("original call identities changed")
			}
			// Player cancellation does not erase the supplier's later cost.
			userLedger := func() string {
				t.Helper()
				var value string
				if e := reg.execution.admin.QueryRow(ctx, `SELECT jsonb_build_object(
'accounts',(SELECT jsonb_agg(to_jsonb(x) ORDER BY account_id) FROM dreamecho_commerce.accounts x WHERE tenant_id=$1),
'transactions',(SELECT jsonb_agg(to_jsonb(x) ORDER BY transaction_id) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1),
'entries',(SELECT jsonb_agg(to_jsonb(x) ORDER BY entry_id) FROM dreamecho_commerce.ledger_entries x WHERE tenant_id=$1))::text`, locator.Scope.TenantID).Scan(&value); e != nil {
					t.Fatal("read refunded player ledger", e)
				}
				return value
			}
			ledgerBefore := userLedger()
			assertAuthorSupplierReceipt(t, reg, primaryID, "author", "1")
			assertAuthorSupplierReceipt(t, reg, backupID, "capability_execution", "1")
			if userLedger() != ledgerBefore {
				t.Fatal("late supplier invoices changed refunded player ledger")
			}
			read()
			check()
			var supplierReceipts int
			var supplierCost string
			if err = reg.execution.admin.QueryRow(ctx, `SELECT count(*),sum(amount_units)::text FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1`, locator.Scope.TenantID).Scan(&supplierReceipts, &supplierCost); err != nil || supplierReceipts != 2 || supplierCost != "2" || primaryID != p || backupID != b {
				t.Fatal("late supplier billing changed cancelled player settlement", supplierReceipts, supplierCost, err)
			}
		},
	})
}
