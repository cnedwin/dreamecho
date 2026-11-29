package ports

import "context"

// RetailPurchaseAuthorityStore performs the transaction-bound cross-owner finance check.
// Its result supplements, and never replaces, the authenticated subject checks.
type RetailPurchaseAuthorityStore interface {
	FinanceAllowed(ctx context.Context, tenantID, ownerPrincipalID, region, permission string) (bool, error)
}
