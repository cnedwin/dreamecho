//go:build integration

package postgres_test

import (
	"context"
	"testing"
)

func TestAuthorCapabilityInitialPaidSeparateSignedSupplierBilling(t *testing.T) {
	authorCapabilityInitialWithOptions(t, true, authorInitialOptions{
		playerPrice: "7",
		after: func(reg *productionAuthorRegistryFixture) {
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
					t.Fatal("paid user capture changed", held, captured, captures, ledger, err)
				}
			}
			assertCapture()
			// The helper reconciles twice and checks one signed supplier receipt.
			assertAuthorSupplierReceipt(t, reg, callID, "author", "1")
			assertCapture()
		},
	})
}
