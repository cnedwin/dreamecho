package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
)

// A missing or RLS-hidden result is indistinguishable to a caller. Backend,
// transaction and unknown-COMMIT errors keep their original classifications.
func visualResultReadError(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.ErrImageVideoNotFound
	}
	return e
}

func (s *ImageVideoExecutionStore) ReadProducedAsset(ctx context.Context, scope domain.Scope, assetID string) (domain.ImageVideoTask, domain.ImageVideoProducedAsset, error) {
	var t domain.ImageVideoTask
	var a domain.ImageVideoProducedAsset
	tx, e := platform.Session(ctx)
	if e != nil {
		return t, a, e
	}
	var operation string
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT operation_id,asset_json FROM dreamecho_operations.image_video_execution_assets WHERE `+visualOwnerWhere+` AND asset_id=$4 AND lifecycle='active'`, visualOwnerArgs(scope, assetID)...).Scan(&operation, &raw)
	if e != nil {
		return t, a, visualResultReadError(e)
	}
	if s.decodeVisual("ImageVideoProducedAssetV2", raw, &a) != nil || a.Reference.AssetID != assetID {
		return t, a, domain.ErrImageVideoConflict
	}
	t, e = s.ReadTask(ctx, scope, operation)
	return t, a, e
}

func (s *ImageVideoExecutionStore) ReadProducedOperation(ctx context.Context, scope domain.Scope, operation string) (domain.ImageVideoTask, domain.ImageVideoProducedAsset, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ImageVideoTask{}, domain.ImageVideoProducedAsset{}, e
	}
	var assetID string
	e = tx.QueryRow(ctx, `SELECT asset_id FROM dreamecho_operations.image_video_execution_assets WHERE `+visualOwnerWhere+` AND operation_id=$4 AND lifecycle='active'`, visualOwnerArgs(scope, operation)...).Scan(&assetID)
	if e != nil {
		return domain.ImageVideoTask{}, domain.ImageVideoProducedAsset{}, visualResultReadError(e)
	}
	return s.ReadProducedAsset(ctx, scope, assetID)
}

func (s *ImageVideoExecutionStore) RegisterProducedAsset(ctx context.Context, t domain.ImageVideoTask, a domain.ImageVideoProducedAsset) error {
	raw, e := s.encodeVisual("ImageVideoProducedAssetV2", a)
	if e != nil {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.image_video_execution_assets(tenant_id,principal_id,region,operation_id,asset_id,provider_call_id,asset_json,lifecycle) VALUES($1,$2,$3,$4,$5,$6,$7,'prepared')`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, a.Reference.AssetID, a.ProviderCallID, raw)...)
	return e
}
func (s *ImageVideoExecutionStore) CompleteProducedAsset(ctx context.Context, t domain.ImageVideoTask, a domain.ImageVideoProducedAsset, version uint64) error {
	raw, e := s.encodeVisual("ImageVideoProducedAssetV2", a)
	if e != nil {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	changed, e := tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_assets SET asset_json=$7,lifecycle='active',terminal_hash=$8 WHERE `+visualOwnerWhere+` AND operation_id=$4 AND asset_id=$5 AND provider_call_id=$6 AND lifecycle='prepared'`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, a.Reference.AssetID, a.ProviderCallID, raw, a.TerminalHash)...)
	if e != nil {
		return e
	}
	if changed.RowsAffected() != 1 {
		return domain.ErrImageVideoConflict
	}
	changed, e = tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_stages SET state='adopted' WHERE `+visualOwnerWhere+` AND operation_id=$4 AND provider_call_id=$5 AND state='pending'`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, a.ProviderCallID)...)
	if e != nil {
		return e
	}
	if changed.RowsAffected() != 1 {
		return domain.ErrImageVideoConflict
	}
	changed, e = tx.Exec(ctx, `UPDATE dreamecho_operations.image_video_execution_jobs j SET state='DONE',terminal_hash=$7,task_version=j.task_version+1 FROM dreamecho_commerce.performance_operation_controls c WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4 AND j.claim_id=$5 AND j.lease_epoch=$6 AND j.state='LEASED' AND(c.tenant_id,c.principal_id,c.region,c.operation_id)=(j.tenant_id,j.principal_id,j.region,j.operation_id) AND c.control_version>$8 AND c.business_outcome='COMMITTED'`, visualOwnerArgs(t.Scope, t.Receipt.OperationID, t.ClaimID, t.LeaseEpoch, a.TerminalHash, version)...)
	if e != nil {
		return e
	}
	if changed.RowsAffected() != 1 {
		return domain.ErrImageVideoConflict
	}
	return nil
}
