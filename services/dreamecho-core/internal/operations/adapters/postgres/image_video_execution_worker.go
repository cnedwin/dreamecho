package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
)

func (s *ImageVideoExecutionStore) DiscoverErasureScopes(ctx context.Context, after string, limit uint32) ([]domain.Scope, error) {
	if limit < 1 || limit > 32 || after != "" && !domain.ValidPerformancePolicyID(after, "principal") {
		return nil, domain.ErrImageVideoInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT tenant_id,principal_id,region FROM dreamecho_operations.discover_visual_erasure_scopes($1,$2,$3)`, s.workerID, after, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Scope{}
	for rows.Next() {
		var scope domain.Scope
		if e = rows.Scan(&scope.TenantID, &scope.PrincipalID, &scope.Region); e != nil {
			return nil, e
		}
		out = append(out, scope)
	}
	return out, rows.Err()
}

func (s *ImageVideoExecutionStore) Discover(ctx context.Context, limit uint32) ([]domain.ImageVideoClaim, error) {
	if limit < 1 || limit > 32 {
		return nil, domain.ErrImageVideoInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT tenant_id,principal_id,region,instance_id,branch_id,operation_id,task_id,task_version FROM dreamecho_operations.discover_image_video($1,$2)`, s.workerID, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.ImageVideoClaim{}
	for rows.Next() {
		c := domain.ImageVideoClaim{WorkerID: s.workerID}
		if e = rows.Scan(&c.Scope.TenantID, &c.Scope.PrincipalID, &c.Scope.Region, &c.Scope.InstanceID, &c.Scope.BranchID, &c.OperationID, &c.TaskID, &c.ExpectedTaskVersion); e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (s *ImageVideoExecutionStore) PendingStage(ctx context.Context, t domain.ImageVideoTask) (*domain.ImageVideoStageIntent, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT intent_json FROM dreamecho_operations.image_video_execution_stages WHERE `+visualOwnerWhere+` AND operation_id=$4 AND state='pending'ORDER BY provider_call_id LIMIT 1`, visualOwnerArgs(t.Scope, t.Receipt.OperationID)...).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var i domain.ImageVideoStageIntent
	if s.decodeVisual("ImageVideoStageIntentV2", raw, &i) != nil {
		return nil, domain.ErrImageVideoConflict
	}
	return &i, nil
}
func (s *ImageVideoExecutionStore) YieldTask(ctx context.Context, t domain.ImageVideoTask) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	r, e := tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_jobs SET lease_until=least(deadline_at,clock_timestamp()),task_version=task_version+1 WHERE `+visualOwnerWhere+` AND operation_id=$4 AND claim_id=$5 AND lease_epoch=$6 AND task_version=$7 AND state='LEASED'`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, t.ClaimID, t.LeaseEpoch, t.TaskVersion)...)
	if e != nil {
		return e
	}
	if r.RowsAffected() != 1 {
		return domain.ErrImageVideoConflict
	}
	return nil
}
