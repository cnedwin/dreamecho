package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

type CustomerPerformancePolicyStore struct{ *PerformancePolicyCatalogStore }

func NewCustomerPerformancePolicyStore() *CustomerPerformancePolicyStore {
	return &CustomerPerformancePolicyStore{NewPerformancePolicyCatalogStore()}
}

var _ ports.CustomerPerformancePolicyStore = (*CustomerPerformancePolicyStore)(nil)

func (*CustomerPerformancePolicyStore) LockPublishedPolicyRead(ctx context.Context, s domain.Scope) error {
	tx, err := policyExecutor(ctx, s)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.performance.policy.catalog.v1',$1::text,$2::text)::text,0))`, s.TenantID, s.Region)
	return err
}
