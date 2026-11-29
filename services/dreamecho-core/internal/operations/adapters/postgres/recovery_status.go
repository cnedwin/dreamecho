package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.RecoveryStatusReader = (*Store)(nil)

func (s *Store) ReadRecoveryStatus(ctx context.Context, scope domain.Scope, identity domain.Identity) (domain.RecoveryStatus, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.RecoveryStatus{}, err
	}
	var evidence domain.RecoveryStatus
	err = tx.QueryRow(ctx, `SELECT
 EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_authorizations WHERE `+identityWhere+` AND consumed_at IS NOT NULL),
 EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_outcomes WHERE `+identityWhere+` AND outcome='UNKNOWN')
 OR EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_authorizations WHERE `+identityWhere+` AND status='UNKNOWN'),
 EXISTS(SELECT 1 FROM dreamecho_operations.jobs WHERE `+identityWhere+` AND (state='RECONCILING' OR (state='LEASED' AND lease_until<=clock_timestamp() AND EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_authorizations WHERE `+identityWhere+` AND consumed_at IS NOT NULL))))`, args(scope, identity.TurnID, identity.RunID)...).Scan(&evidence.HasConsumedDispatch, &evidence.HasUnknownDispatch, &evidence.HasReconcilingJob)
	return evidence, err
}
