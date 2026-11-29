//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestAuthorCapabilityErasedSourcePublicCancellationTerminatesOnce(t *testing.T) {
	var author *httpFixture
	var admission map[string]any
	authorCapabilityErasureScenario(t, authorFallbackOptions{
		capabilityCancellation: true,
		captureAuthor:          func(h *httpFixture, write map[string]any) { author, admission = h, write },
	}, func(reg *productionAuthorRegistryFixture, follow *core.AuthorCapabilityService, first core.AuthorCapabilityInitialResult, locator domain.AuthorExecutionLocator, primary, backup *atomic.Int64, primaryID, backupID, asset string, revision uint64) {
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
		const key = "author_v2_erasure_cancel_01"
		response := author.call("POST", path, string(body), key)
		if response.Code != 200 {
			t.Fatalf("public cancellation HTTP %d: %s", response.Code, response.Body.String())
		}
		var decision map[string]any
		if json.Unmarshal(response.Body.Bytes(), &decision) != nil || decision["decision"] == nil {
			t.Fatal("missing cancellation decision")
		}
		original := response.Body.String()
		check := func() {
			t.Helper()
			var terminals, totalTerminals, exclusions, decisions, results, completions, zeroSend, trusted, dispatches, unknown, extras, erased int
			var held, captured, released, state, p, b string
			err := reg.execution.admin.QueryRow(ctx, `SELECT
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2 AND terminal_kind='aborted'),
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.author_runtime_business_exclusions WHERE tenant_id=$1 AND operation_id=$2 AND terminal_hash IS NOT NULL),
(SELECT count(*) FROM dreamecho_commerce.performance_cancellation_decisions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND operation_id=$2 AND source_kind='RESULT'),
(SELECT count(*) FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.author_execution_exclusions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=$1 AND operation_id=$2 AND trusted_terminal),
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches d LEFT JOIN dreamecho_operations.author_runtime_observations o USING(tenant_id,principal_id,region,operation_id) WHERE d.tenant_id=$1 AND d.operation_id=$2 AND coalesce(o.outcome,'unknown')='unknown'),
(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2 AND budget_kind='extra'),
(SELECT count(*) FROM dreamecho_content.character_revisions r JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) JOIN dreamecho_content.character_suppressions s USING(tenant_id,principal_id,region,content_hash) WHERE r.tenant_id=$1 AND r.principal_id=$3 AND r.region=$4 AND r.character_asset_id=$5 AND r.revision=$6 AND b.body_state='ERASED' AND b.definition_json IS NULL),
(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT released_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1 AND operation_id=$2),
(SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2)`, locator.Scope.TenantID, locator.OperationID, locator.Scope.PrincipalID, locator.Scope.Region, asset, revision).Scan(&terminals, &totalTerminals, &exclusions, &decisions, &results, &completions, &zeroSend, &trusted, &dispatches, &unknown, &extras, &erased, &held, &captured, &released, &state, &p, &b)
			if err != nil || terminals != 1 || totalTerminals != 1 || exclusions != 1 || decisions != 1 || results != 0 || completions != 0 || zeroSend != 0 || trusted != 0 || dispatches != 1 || unknown != 1 || extras != 1 || erased != 1 || held != "0" || captured != "0" || released != "7" || state != "DONE" || p != primaryID || b != backupID {
				t.Fatal("erased cancellation invariants", terminals, totalTerminals, exclusions, decisions, results, completions, zeroSend, trusted, dispatches, unknown, extras, erased, held, captured, released, state, err)
			}
		}
		check()
		replay := author.call("POST", path, string(body), key)
		if replay.Code != 200 || replay.Body.String() != original {
			t.Fatal("cancellation replay changed original", replay.Code)
		}
		if _, err = follow.Continue(ctx, first.Lease); err == nil || primary.Load() != 1 || backup.Load() != 1 {
			t.Fatal("retry resent consumed dispatch", err)
		}
		check()
		userLedger := func() string {
			t.Helper()
			var value string
			if err := reg.execution.admin.QueryRow(ctx, `SELECT jsonb_build_object('accounts',(SELECT jsonb_agg(to_jsonb(x) ORDER BY account_id) FROM dreamecho_commerce.accounts x WHERE tenant_id=$1),'transactions',(SELECT jsonb_agg(to_jsonb(x) ORDER BY transaction_id) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1),'entries',(SELECT jsonb_agg(to_jsonb(x) ORDER BY entry_id) FROM dreamecho_commerce.ledger_entries x WHERE tenant_id=$1))::text`, locator.Scope.TenantID).Scan(&value); err != nil {
				t.Fatal(err)
			}
			return value
		}
		before := userLedger()
		assertAuthorSupplierReceipt(t, reg, primaryID, "author", "1")
		assertAuthorSupplierReceipt(t, reg, backupID, "capability_execution", "1")
		if userLedger() != before {
			t.Fatal("supplier reconciliation changed player ledger")
		}
		check()
		var count int
		var amount string
		if err = reg.execution.admin.QueryRow(ctx, `SELECT count(*),sum(amount_units)::text FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1`, locator.Scope.TenantID).Scan(&count, &amount); err != nil || count != 2 || amount != "2" {
			t.Fatal("supplier liabilities", count, amount, err)
		}
	})
}
