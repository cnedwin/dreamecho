package postgres

import (
	"context"
	"dreamecho.local/core/internal/asset/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (r *Repository) appendAuthoringErasures(ctx context.Context, s domain.Owner, id string, jobs []domain.ErasureJob) ([]domain.ErasureJob, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_asset.authoring_asset_erasures')IS NOT NULL`).Scan(&installed); e != nil || !installed {
		return jobs, e
	}
	rows, e := tx.Query(ctx, `SELECT asset_id,asset_version,object_version_id FROM dreamecho_asset.authoring_asset_erasures WHERE `+own+` AND asset_id=$4 AND physical_state='PENDING'ORDER BY asset_version LIMIT 257`, args(s, id)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		job := domain.ErasureJob{Scope: domain.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}}
		if e = rows.Scan(&job.AssetID, &job.Version, &job.ObjectVersionID); e != nil {
			return nil, e
		}
		jobs = append(jobs, job)
		if len(jobs) > 256 {
			return nil, domain.ErrConflict
		}
	}
	return jobs, rows.Err()
}
func (r *Repository) ackAuthoringErasure(ctx context.Context, job domain.ErasureJob) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('dreamecho_asset.authoring_asset_erasures')IS NOT NULL`).Scan(&installed); e != nil {
		return e
	}
	if !installed {
		return domain.ErrUnavailable
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_asset.authoring_asset_erasures SET physical_state='ERASED',acknowledged_at=coalesce(acknowledged_at,clock_timestamp())WHERE `+own+` AND asset_id=$4 AND asset_version=$5 AND object_version_id=$6 AND EXISTS(SELECT 1 FROM dreamecho_asset.assets a WHERE(a.tenant_id,a.principal_id,a.region,a.asset_id,a.lifecycle)=($1,$2,$3,$4,'ERASED'))`, args(ownScope(job.Scope), job.AssetID, job.Version, job.ObjectVersionID)...)
	if e == nil && tag.RowsAffected() != 1 {
		return domain.ErrUnavailable
	}
	return storage(e)
}
