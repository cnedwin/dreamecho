package postgres

import (
	"context"
	"fmt"

	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (s *ImageVideoExecutionStore) ReadOriginalRecoveryPage(ctx context.Context, scope domain.Scope, q domain.ImageVideoOriginalRecoveryQuery) (domain.ImageVideoOriginalRecoveryPage, error) {
	out := domain.ImageVideoOriginalRecoveryPage{SchemaVersion: "2", Originals: []domain.ImageVideoReceipt{}}
	if e := domain.ValidateImageVideoOriginalRecoveryQuery(q); e != nil {
		return out, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	// Project the immutable receipt only. Do not fetch task, prompt, input,
	// provenance or result bodies merely to discover an owner's original.
	query := `SELECT j.operation_id::text,j.idempotency_key,j.request_fingerprint,j.task_json::jsonb->'Receipt',j.state,c.business_outcome
 FROM dreamecho_operations.image_video_execution_jobs j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id)
 WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.required_role='PLAYER' AND j.source_kind='world_committed'`
	args := []any{scope.TenantID, scope.PrincipalID, scope.Region}
	if q.BeforeOperationID != nil {
		args = append(args, *q.BeforeOperationID)
		query += ` AND j.operation_id COLLATE "C" < $4::text COLLATE "C"`
	}
	query += fmt.Sprintf(` ORDER BY j.operation_id COLLATE "C" DESC LIMIT $%d`, len(args)+1)
	args = append(args, int(q.PageSize)+1)
	rows, e := tx.Query(ctx, query, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var operation, key, fp, state, outcome string
		var raw []byte
		var receipt domain.ImageVideoReceipt
		if e = rows.Scan(&operation, &key, &fp, &raw, &state, &outcome); e != nil {
			return out, e
		}
		if s.decodeVisual("ImageVideoPlayerRecoveryReceiptV2", raw, &receipt) != nil || receipt.OperationID != operation || receipt.IdempotencyKey != key || receipt.RequestFingerprint != fp {
			return out, domain.ErrImageVideoConflict
		}
		switch state {
		case "PENDING":
			receipt.State = "accepted"
		case "LEASED":
			receipt.State = "running"
		case "RECONCILING":
			receipt.State = "reconciling"
		case "DONE":
			switch outcome {
			case "COMMITTED":
				receipt.State = "committed"
			case "ABORTED":
				receipt.State = "aborted"
			default:
				return out, domain.ErrImageVideoConflict
			}
		default:
			return out, domain.ErrImageVideoConflict
		}
		if len(out.Originals) == int(q.PageSize) {
			last := out.Originals[len(out.Originals)-1].OperationID
			out.NextBeforeOperationID = &last
			break
		}
		out.Originals = append(out.Originals, receipt)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	return out, nil
}
