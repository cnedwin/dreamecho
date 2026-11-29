package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (s *Store) CountPlaytestAcceptedTurns(ctx context.Context, scope domain.Scope) (uint64, error) {
	if count,e:=s.branchForkAcceptedTurnCount(ctx,scope);e!=nil{return 0,e}else if count!=nil{return *count,nil}
	tx, e := platform.Session(ctx)
	if e != nil {
		return 0, e
	}
	var n uint64
	e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_interaction.turns WHERE `+where, args(scope)...).Scan(&n)
	return n, e
}
