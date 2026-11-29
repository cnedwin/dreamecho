package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (s *Store) LockApprovedExperimentCreation(ctx context.Context, scope domain.Scope, key string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.approved_experiment.world.create.v1',$1::text,$2::text,$3::text,$4::text)::text,0))`, scope.TenantID, scope.PrincipalID, scope.Region, key)
	return e
}
