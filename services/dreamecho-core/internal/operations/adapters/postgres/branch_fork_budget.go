package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

// Forks cannot reset the original private-world accepted-turn budget. Historical
// fixtures retain their original reader when the additive capability is absent.
func (s *Store) branchForkAcceptedTurnCount(ctx context.Context, scope domain.Scope) (*uint64, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_world.branch_fork_accepted_turn_count(text,text,text,text,text)')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return nil, e
	}
	var count uint64
	e = tx.QueryRow(ctx, `SELECT dreamecho_world.branch_fork_accepted_turn_count($1,$2,$3,$4,$5)`, args(scope)...).Scan(&count)
	if e != nil {
		return nil, e
	}
	return &count, nil
}
