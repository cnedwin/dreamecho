//go:build integration

package postgres_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	billing "dreamecho.local/core/internal/commerce/domain"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

// A repeated reconciliation before the next polling window returns the
// original; it does not retrieve even a newly offered conflicting invoice.
// This is not evidence that a later conflict has been ingested or disputed.
func TestAuthorCapabilityPaidSupplierConflictNotFetchedBeforeNextPoll(t *testing.T) {
	authorCapabilityInitialWithOptions(t, true, authorInitialOptions{playerPrice: "7", after: func(reg *productionAuthorRegistryFixture) {
		f := reg.execution
		ctx := context.Background()
		var callID string
		if err := f.admin.QueryRow(ctx, `SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&callID); err != nil {
			t.Fatal(err)
		}
		assertCapture := func() {
			t.Helper()
			var held, captured string
			var captures, ledger int
			err := f.admin.QueryRow(ctx, `SELECT held_units::text,captured_units::text,(SELECT count(*) FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND capture_transaction_id IS NOT NULL),(SELECT count(*) FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1) FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1`, f.scope.TenantID).Scan(&held, &captured, &captures, &ledger)
			if err != nil || held != "0" || captured != "7" || captures != 1 || ledger != 2 {
				t.Fatal("original capture changed", held, captured, captures, ledger, err)
			}
		}
		assertCapture()
		assertAuthorSupplierReceiptWithOptions(t, reg, callID, "author", "1", authorSupplierReceiptOptions{
			mutateAfterFirst: func(e *billing.ProviderBillingEvidence) { e.Invoice.AmountMinor = "2" },
		})
		assertCapture()
	}})
}

// Two actual consumed calls cannot claim the same supplier invoice item.
func TestAuthorCapabilityPaidSupplierInvoiceItemCollision(t *testing.T) {
	authorCapabilityRealHTTPUnknownThenExtraBackup(t, authorFallbackOptions{playerPrice: "7", scenario: func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, first core.AuthorCapabilityInitialResult, locator domain.AuthorExecutionLocator, sender core.AuthorCapabilitySender, primaryCalls, backupCalls *atomic.Int64) {
		follow, err := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: reg.store, Validator: loadHTTPValidator(t), Sender: sender, SigningKey: []byte(strings.Repeat("k", 32))})
		if err != nil {
			t.Fatal(err)
		}
		delay := time.Duration(first.Plan.RetryBackoffMs)*time.Millisecond + 25*time.Millisecond
		if delay > 30*time.Second || !time.Now().Add(delay).Before(first.Lease.LeaseUntil) {
			t.Fatal("bounded original retry window required")
		}
		time.Sleep(delay)
		result, err := follow.Continue(context.Background(), first.Lease)
		if err != nil || result.Knowledge != domain.Committed || result.Outcome != "committed" || result.Terminal == nil || primaryCalls.Load() != 1 || backupCalls.Load() != 1 {
			t.Fatalf("backup completion: %+v primary=%d backup=%d error=%v", result, primaryCalls.Load(), backupCalls.Load(), err)
		}
		f, ctx := reg.execution, context.Background()
		var primaryID, backupID string
		err = f.admin.QueryRow(ctx, `SELECT (SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),(SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2)`, f.scope.TenantID, locator.OperationID).Scan(&primaryID, &backupID)
		if err != nil || primaryID == backupID {
			t.Fatal("two actual call identities required", err)
		}
		snapshot := func() string {
			t.Helper()
			var held, captured, rows string
			var captures, ledger, terminals int
			err := f.admin.QueryRow(ctx, `SELECT (SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND capture_transaction_id IS NOT NULL),(SELECT count(*) FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),(SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb)::text FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1)`, f.scope.TenantID).Scan(&held, &captured, &captures, &ledger, &terminals, &rows)
			if err != nil || held != "0" || captured != "7" || captures != 1 || ledger != 2 || terminals != 1 {
				t.Fatal("original user settlement", held, captured, captures, ledger, terminals, err)
			}
			return rows
		}
		before := snapshot()
		sameItem := func(e *billing.ProviderBillingEvidence) {
			e.Invoice.InvoiceID = "invoice-shared-collision"
			e.Invoice.ItemID = "item-shared-collision"
		}
		assertAuthorSupplierReceiptWithOptions(t, reg, primaryID, "author", "1", authorSupplierReceiptOptions{mutateEvidence: sameItem})
		var originalReceipt string
		if err := f.admin.QueryRow(ctx, `SELECT to_jsonb(x)::text FROM dreamecho_commerce.provider_usage_receipts x WHERE tenant_id=$1 AND provider_call_id=$2`, f.scope.TenantID, primaryID).Scan(&originalReceipt); err != nil {
			t.Fatal(err)
		}
		assertAuthorSupplierReceiptWithOptions(t, reg, backupID, "capability_execution", "2", authorSupplierReceiptOptions{mutateEvidence: sameItem, expectCollision: true})
		var count, bindings int
		var amount, bound, afterReceipt string
		err = f.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1),(SELECT amount_units::text FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),(SELECT count(*) FROM dreamecho_commerce.provider_billing_invoice_bindings WHERE tenant_id=$1 AND invoice_id='invoice-shared-collision' AND item_id='item-shared-collision'),(SELECT provider_call_id FROM dreamecho_commerce.provider_billing_invoice_bindings WHERE tenant_id=$1 AND invoice_id='invoice-shared-collision' AND item_id='item-shared-collision'),(SELECT to_jsonb(x)::text FROM dreamecho_commerce.provider_usage_receipts x WHERE tenant_id=$1 AND provider_call_id=$2)`, f.scope.TenantID, primaryID).Scan(&count, &amount, &bindings, &bound, &afterReceipt)
		if err != nil || count != 1 || amount != "1" || bindings != 1 || bound != primaryID || originalReceipt != afterReceipt || snapshot() != before {
			t.Fatal("original supplier receipt and user ledger must remain unchanged", count, amount, bindings, bound, err)
		}
	}})
}
