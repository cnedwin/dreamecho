package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *ImageVideoExecutionStore) InspectAdoption(ctx context.Context, scope domain.Scope, q domain.ImageVideoOriginalQuery) (domain.ImageVideoAdoptionOriginal, error) {
	out := domain.ImageVideoAdoptionOriginal{Kind: "not_located"}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	var raw []byte
	var hash string
	e = tx.QueryRow(ctx, `SELECT request_fingerprint,receipt_json FROM dreamecho_content.image_video_adoptions WHERE `+visualOwnerWhere+` AND idempotency_key=$4`, visualOwnerArgs(scope, q.IdempotencyKey)...).Scan(&hash, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if hash != q.RequestFingerprint {
		return out, domain.ErrImageVideoConflict
	}
	var receipt domain.ImageVideoAdoptionReceipt
	if s.decodeVisual("ImageVideoAdoptionReceiptV2", raw, &receipt) != nil {
		return out, domain.ErrImageVideoConflict
	}
	return domain.ImageVideoAdoptionOriginal{Kind: "located", Receipt: &receipt}, nil
}
func (s *ImageVideoExecutionStore) ReadAdoptionHead(ctx context.Context, scope domain.Scope, q domain.ImageVideoAdoptionHeadQuery) (domain.ImageVideoAdoptionHead, error) {
	out := domain.ImageVideoAdoptionHead{SchemaVersion: "2"}
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	raw, e := visualJSON(map[string]any{"target": q.Target, "slot": q.Slot})
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT binding_version FROM dreamecho_content.image_video_adoption_heads WHERE `+visualOwnerWhere+` AND slot_key=$4`, visualOwnerArgs(scope, domain.PerformancePolicyRawHash([]byte(raw)))...).Scan(&out.BindingVersion)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	return out, e
}

func (s *ImageVideoExecutionStore) ReadAdoptedReceipt(ctx context.Context, scope domain.Scope, q domain.ImageVideoAdoptionHeadQuery) (*domain.ImageVideoAdoptionReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	raw, e := visualJSON(map[string]any{"target": q.Target, "slot": q.Slot})
	if e != nil {
		return nil, e
	}
	var receiptJSON, requestJSON []byte
	var bindingID, operationID, assetID, key, fingerprint, sourceID string
	var version, sourceRevision uint64
	e = tx.QueryRow(ctx, `SELECT a.receipt_json,a.request_json,a.binding_id,a.binding_version,a.operation_id,a.asset_id,a.idempotency_key,a.request_fingerprint,a.result_source_id,a.result_source_revision FROM dreamecho_content.image_video_adoption_heads h JOIN dreamecho_content.image_video_adoptions a USING(tenant_id,principal_id,region,slot_key,binding_version) WHERE h.tenant_id=$1 AND h.principal_id=$2 AND h.region=$3 AND h.slot_key=$4`, visualOwnerArgs(scope, domain.PerformancePolicyRawHash([]byte(raw)))...).Scan(&receiptJSON, &requestJSON, &bindingID, &version, &operationID, &assetID, &key, &fingerprint, &sourceID, &sourceRevision)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var receipt domain.ImageVideoAdoptionReceipt
	if s.decodeVisual("ImageVideoAdoptionReceiptV2", receiptJSON, &receipt) != nil {
		return nil, domain.ErrImageVideoConflict
	}
	target, e := visualJSON(map[string]any{"target": receipt.Request.Target, "slot": receipt.Request.Slot})
	request, requestErr := visualJSON(receipt.Request)
	storedRequest, storedErr := visualJSON(json.RawMessage(requestJSON))
	var source struct {
		SourceID       string `json:"sourceId"`
		SourceRevision uint64 `json:"sourceRevision"`
	}
	if e != nil || requestErr != nil || storedErr != nil || request != storedRequest || json.Unmarshal(receipt.ResultSource, &source) != nil || source.SourceID != sourceID || source.SourceRevision != sourceRevision || target != raw || receipt.IdempotencyKey != key || receipt.RequestFingerprint != fingerprint || receipt.BindingID != bindingID || receipt.BindingVersion != version || version == 0 || receipt.Request.OperationID != operationID || receipt.Request.Asset.AssetID != assetID {
		return nil, domain.ErrImageVideoConflict
	}
	return &receipt, nil
}

func (s *ImageVideoExecutionStore) AdoptProduced(ctx context.Context, scope domain.Scope, actor json.RawMessage, key, binding string, q domain.ImageVideoAdoptionRequest) (domain.ImageVideoAdoptionReceipt, error) {
	var out domain.ImageVideoAdoptionReceipt
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	raw, e := visualJSON(q)
	if e != nil {
		return out, e
	}
	var result []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.adopt_generated_visual($1,$2,$3,$4::jsonb,$5,$6,$7)`, visualOwnerArgs(scope, string(actor), key, binding, raw)...).Scan(&result)
	if e != nil {
		var pgError *pgconn.PgError
		if errors.As(e, &pgError) && (pgError.Code == "40001" || pgError.Code == "23505") {
			return out, domain.ErrImageVideoConflict
		}
		return out, visualStoreError(e)
	}
	if s.decodeVisual("ImageVideoAdoptionReceiptV2", result, &out) != nil {
		return out, domain.ErrImageVideoConflict
	}
	return out, nil
}
