package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func sourceIDs(refs []domain.SourceRef) []string {
	ids := []string{}
	for _, ref := range refs {
		ids = append(ids, ref.SourceID)
	}
	return ids
}

// Readers and source-governance writers lock the same complete dependency
// closure in source-ID order. Private grants keep their observer write policy.
func (r *Repository) lockSources(ctx context.Context, s domain.Scope, ids []string, exclusive bool) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	lock := " FOR SHARE OF s"
	if exclusive {
		lock = " FOR UPDATE OF s"
	}
	rows, err := tx.Query(ctx, "WITH RECURSIVE ancestors(id) AS(SELECT unnest($6::text[]) UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5) SELECT s.source_id FROM dreamecho_memory.sources s JOIN ancestors a ON s.source_id=a.id WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 ORDER BY s.source_id"+lock, args(s, ids)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
		found[id] = true
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if !found[id] {
			return domain.ErrNotFound
		}
	}
	return nil
}

func (r *Repository) LockReadLineage(ctx context.Context, s domain.Scope) (domain.Governance, error) {
	if _, err := r.LockGovernanceMetadata(ctx, s); err != nil {
		return domain.Governance{}, err
	}
	if err := lockLineage(ctx, s); err != nil {
		return domain.Governance{}, err
	}
	return r.LockGovernanceMetadata(ctx, s)
}
