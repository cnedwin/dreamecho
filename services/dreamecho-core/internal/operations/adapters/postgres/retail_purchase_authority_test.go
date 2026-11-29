package postgres

import (
	"context"
	"testing"
)

func TestRetailPurchaseAuthorityRequiresTransaction(t *testing.T) {
	store := NewRetailPurchaseAuthorityStore()
	if allowed, err := store.FinanceAllowed(context.Background(), "tenant", "owner", "region", "refund"); err == nil || allowed {
		t.Fatalf("accepted without transaction: allowed=%v err=%v", allowed, err)
	}
	var missing *RetailPurchaseAuthorityStore
	if allowed, err := missing.FinanceAllowed(context.Background(), "tenant", "owner", "region", "read"); err == nil || allowed {
		t.Fatalf("nil store accepted: allowed=%v err=%v", allowed, err)
	}
}
