package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (r *Repository) GovernanceStatus(ctx context.Context, scope domain.Scope) (domain.GovernanceRevision, bool, bool, error) {
	g, e := r.governanceSnapshot(ctx, scope, false, false)
	if e != nil {
		return domain.GovernanceRevision{}, false, false, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.GovernanceRevision{}, false, false, e
	}
	var read, generation bool
	e = tx.QueryRow(ctx, `SELECT read_ready,generation_ready FROM dreamecho_memory.governance_controls WHERE `+whereScope, args(scope)...).Scan(&read, &generation)
	return g.Revision, read, generation, e
}
