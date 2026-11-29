package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (s *Store) VerifyDevelopmentWorkerService(ctx context.Context, login, region string, version uint64, explicit bool) error {
	if !explicit || !workerLoginPattern.MatchString(login) || len(region) < 1 || len(region) > 64 || version == 0 {
		return domain.ErrAuthority
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var active bool
	var current uint64
	if e = tx.QueryRow(ctx, `SELECT active,authorization_version FROM dreamecho_operations.worker_services WHERE service_login=$1 AND region=$2 FOR SHARE`, login, region).Scan(&active, &current); e != nil {
		return missing(e)
	}
	if !active || current != version {
		return domain.ErrAuthority
	}
	return nil
}
