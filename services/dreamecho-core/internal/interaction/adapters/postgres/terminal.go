package postgres

import (
	"context"
	"dreamecho.local/core/internal/interaction/ports"
	platform "dreamecho.local/core/platform/postgres"
	"time"
)

func (r *Repository) TerminalTime(ctx context.Context, s ports.Scope, i ports.Identity) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var at time.Time
	e = tx.QueryRow(ctx, `SELECT occurred_at FROM dreamecho_interaction.commit_receipts WHERE `+scoped+original+` UNION ALL SELECT occurred_at FROM dreamecho_interaction.abort_decision_receipts WHERE `+scoped+original, args(s, i.TurnID, i.RunID)...).Scan(&at)
	return at, e
}
