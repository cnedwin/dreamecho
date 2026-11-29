package postgres

import (
	"context"
	"dreamecho.local/core/internal/commerce/ports"
	pg "dreamecho.local/core/platform/postgres"
)

// Immutable discovery only; actual owner funding/quote/windows are locked before
// the existing wallet ranks. An absent new-lane row preserves the old path.
func lockPlayerTurnIfAny(ctx context.Context, tx pg.Executor, s ports.Scope, turn, run string) (bool, error) {
	var exists bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7)`, append(scopeArgs(s), turn, run)...).Scan(&exists)
	if e != nil || !exists {
		return exists, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_commerce.lock_player_turn_funding($1,$2,$3,$4,$5,$6,$7)`, append(scopeArgs(s), turn, run)...)
	return true, e
}
func validatePlayerTurnReservation(ctx context.Context, tx pg.Executor, s ports.Scope, r ports.Reservation) error {
	var valid bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7 AND quote_id=$8 AND reservation_id=$9 AND currency=$10 AND charge_units=$11::numeric)`, append(scopeArgs(s), r.TurnID, r.RunID, r.QuoteID, r.ID, r.Currency, r.Reserved.String())...).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return ports.ErrConflict
	}
	return nil
}
