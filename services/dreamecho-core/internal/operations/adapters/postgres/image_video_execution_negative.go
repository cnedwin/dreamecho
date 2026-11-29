package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (s *ImageVideoExecutionStore) ExcludeBusinessResult(ctx context.Context, t domain.ImageVideoTask, reason string) (domain.ImageVideoResultExclusion, error) {
	var out domain.ImageVideoResultExclusion
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT evidence_hash,control_version,fence,authority_generation,reason FROM dreamecho_operations.exclude_visual_business_result($1,$2,$3,$4,$5,$6,$7)`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, t.ClaimID, t.LeaseEpoch, reason)...).Scan(&out.Hash, &out.ControlVersion, &out.Fence, &out.AuthorityGeneration, &out.Reason)
	return out, visualStoreError(e)
}
func (s *ImageVideoExecutionStore) CompleteAborted(ctx context.Context, t domain.ImageVideoTask, hash string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	changed, e := tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_jobs j SET state='DONE',terminal_hash=$7,task_version=j.task_version+1 FROM dreamecho_commerce.performance_operation_controls c WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4 AND j.claim_id=$5 AND j.lease_epoch=$6 AND j.state IN('LEASED','RECONCILING')AND(c.tenant_id,c.principal_id,c.region,c.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id)AND c.business_outcome='ABORTED'AND c.terminal_hash=$7`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, t.ClaimID, t.LeaseEpoch, hash)...)
	if e != nil {
		return e
	}
	if changed.RowsAffected() != 1 {
		return domain.ErrImageVideoConflict
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_operations.queue_visual_source_erasures($1,$2,$3,64)`, visualOwnerArgs(t.Scope)...)
	return e
}
