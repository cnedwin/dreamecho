//go:build integration

package postgres_test

import (
	"context"
	"testing"

	billing "dreamecho.local/core/internal/commerce/domain"
)

func TestAuthorCapabilityPaidRejectsInvalidSignedSupplierEvidence(t *testing.T) {
	cases := []struct {
		name    string
		options authorSupplierReceiptOptions
	}{
		{"wrong_call", authorSupplierReceiptOptions{mutateEvidence: func(e *billing.ProviderBillingEvidence) {
			e.Binding.Call.ProviderCallID = typed("providercall", "different supplier call")
		}, expectRejection: true}},
		{"wrong_currency", authorSupplierReceiptOptions{mutateEvidence: func(e *billing.ProviderBillingEvidence) {
			e.Invoice.Currency = "EUR"
		}, expectRejection: true}},
		{"tampered_signature", authorSupplierReceiptOptions{tamperSignature: true, expectRejection: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			authorCapabilityInitialWithOptions(t, true, authorInitialOptions{playerPrice: "7", after: func(reg *productionAuthorRegistryFixture) {
				f := reg.execution
				ctx := context.Background()
				var callID string
				if err := f.admin.QueryRow(ctx, `SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&callID); err != nil {
					t.Fatal(err)
				}
				snapshot := func() (string, string, string, string) {
					t.Helper()
					var operation, terminal, reservation, ledgerRows, state, held, captured string
					var captures, ledger, receipts, terminals int
					err := f.admin.QueryRow(ctx, `SELECT
                        (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text), '[]'::jsonb)::text FROM dreamecho_operations.author_execution_tasks x WHERE tenant_id=$1),
                        (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text), '[]'::jsonb)::text FROM dreamecho_commerce.performance_terminal_receipts x WHERE tenant_id=$1),
                        (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text), '[]'::jsonb)::text FROM dreamecho_commerce.account_money_reservations x WHERE tenant_id=$1),
						(SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text), '[]'::jsonb)::text FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1),
						(SELECT state FROM dreamecho_operations.author_execution_tasks WHERE tenant_id=$1),
						(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1),
						(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),
                        (SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),
                        (SELECT count(*) FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND capture_transaction_id IS NOT NULL),
                        (SELECT count(*) FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1),
                        (SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1)`, f.scope.TenantID).Scan(&operation, &terminal, &reservation, &ledgerRows, &state, &terminals, &held, &captured, &captures, &ledger, &receipts)
					if err != nil || held != "0" || captured != "7" || captures != 1 || ledger != 2 || receipts != 0 || terminals != 1 || state != "DONE" || operation == "[]" || terminal == "[]" {
						t.Fatalf("original settlement or receipt changed: held=%s captured=%s captures=%d ledger=%d receipts=%d error=%v", held, captured, captures, ledger, receipts, err)
					}
					return operation, terminal, reservation, ledgerRows
				}
				operation, terminal, reservation, ledgerRows := snapshot()
				assertAuthorSupplierReceiptWithOptions(t, reg, callID, "author", "1", tc.options)
				afterOperation, afterTerminal, afterReservation, afterLedger := snapshot()
				if operation != afterOperation || terminal != afterTerminal || reservation != afterReservation || ledgerRows != afterLedger {
					t.Fatal("original operation or terminal changed after rejected supplier evidence")
				}
			}})
		})
	}
}
