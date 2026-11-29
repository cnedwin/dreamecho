package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
)

func (s *ImageVideoExecutionStore) RequestStageErasure(ctx context.Context, t domain.ImageVideoTask, call string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_assets SET lifecycle='erasure_pending' WHERE `+visualOwnerWhere+` AND operation_id=$4 AND provider_call_id=$5 AND lifecycle='active'`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, call)...)
	if e != nil {
		return e
	}
	result, e := tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_stages SET state='erasure_pending' WHERE `+visualOwnerWhere+` AND operation_id=$4 AND provider_call_id=$5 AND state IN('pending','adopted')`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, call)...)
	if e != nil {
		return e
	}
	if result.RowsAffected() != 1 {
		var pending bool
		if e = tx.QueryRow(ctx, `SELECT state IN('erasure_pending','erased')FROM dreamecho_operations.image_video_execution_stages WHERE `+visualOwnerWhere+` AND operation_id=$4 AND provider_call_id=$5`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, call)...).Scan(&pending); e != nil {
			return e
		}
		if !pending {
			return domain.ErrImageVideoConflict
		}
	}
	return nil
}
func (s *ImageVideoExecutionStore) PendingStageErasures(ctx context.Context, scope domain.Scope, limit uint32) ([]domain.ImageVideoStageIntent, error) {
	if limit < 1 || limit > 64 {
		return nil, domain.ErrImageVideoInvalid
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_operations.queue_visual_source_erasures($1,$2,$3,$4)`, visualOwnerArgs(scope, limit)...); e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT intent_json FROM dreamecho_operations.image_video_execution_stages s JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id)WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.state='erasure_pending'AND c.assigned_service_login::text=session_user::text ORDER BY s.provider_call_id LIMIT $4`, visualOwnerArgs(scope, limit)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.ImageVideoStageIntent{}
	for rows.Next() {
		var raw []byte
		var item domain.ImageVideoStageIntent
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if s.decodeVisual("ImageVideoStageIntentV2", raw, &item) != nil {
			return nil, domain.ErrImageVideoConflict
		}
		item.State = "erasure_pending"
		out = append(out, item)
	}
	return out, rows.Err()
}
func (s *ImageVideoExecutionStore) RecordStageErasure(ctx context.Context, scope domain.Scope, i domain.ImageVideoStageIntent, ack json.RawMessage) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var decoded struct {
		IdentityHash string `json:"identityHash"`
	}
	if json.Unmarshal(ack, &decoded) != nil {
		return domain.ErrImageVideoInvalid
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.image_video_execution_erasure_acks(tenant_id,principal_id,region,provider_call_id,identity_hash,ack_json)VALUES($1,$2,$3,$4,$5,$6)ON CONFLICT(tenant_id,principal_id,region,provider_call_id)DO NOTHING`, visualOwnerArgs(scope, i.ProviderCallID, decoded.IdentityHash, string(ack))...)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_stages SET state='erased'WHERE `+visualOwnerWhere+` AND provider_call_id=$4 AND state='erasure_pending'`, visualOwnerArgs(scope, i.ProviderCallID)...)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_assets SET lifecycle='erased'WHERE `+visualOwnerWhere+` AND provider_call_id=$4 AND lifecycle='erasure_pending'`, visualOwnerArgs(scope, i.ProviderCallID)...)
	return e
}
