package postgres

import (
	"context"
	"errors"

	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

type RetailPurchaseAuthorityStore struct{}

func NewRetailPurchaseAuthorityStore() *RetailPurchaseAuthorityStore {
	return &RetailPurchaseAuthorityStore{}
}

func (s *RetailPurchaseAuthorityStore) FinanceAllowed(ctx context.Context, tenantID, ownerPrincipalID, region, permission string) (bool, error) {
	if s == nil {
		return false, errors.New("retail purchase authority store unavailable")
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return false, err
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT dreamecho_commerce.retail_finance_allowed_v1($1,$2,$3,$4)`, tenantID, ownerPrincipalID, region, permission).Scan(&allowed)
	return allowed, err
}

var _ ports.RetailPurchaseAuthorityStore = (*RetailPurchaseAuthorityStore)(nil)
