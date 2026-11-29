package postgres

import (
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.MediaOriginalReader = (*Repository)(nil)

func (*Repository) InspectLifecycle(ctx context.Context, s domain.Owner, asset, command, action string) (domain.LifecycleReceipt, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LifecycleReceipt{}, err
	}
	var kind, target, fingerprint string
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT command_kind,asset_id,request_fingerprint,receipt_json FROM dreamecho_asset.media_commands WHERE `+own+` AND command_id=$4`, args(s, command)...).Scan(&kind, &target, &fingerprint, &raw)
	if err != nil {
		return domain.LifecycleReceipt{}, storage(err)
	}
	expected := hash(map[string]string{"kind": "dreamecho.media.lifecycle.v1", "assetId": asset, "action": action})
	var result domain.LifecycleReceipt
	if target != asset || kind != action || fingerprint != expected || json.Unmarshal(raw, &result) != nil || result.CommandID != command || result.AssetID != asset || result.Action != action {
		return result, domain.ErrConflict
	}
	result.CreatedAt = result.CreatedAt.UTC()
	return result, nil
}

func (*Repository) InspectShare(ctx context.Context, s domain.Owner, q domain.PlaytestShare) (domain.ShareSnapshot, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.ShareSnapshot{}, err
	}
	var result domain.ShareSnapshot
	err = tx.QueryRow(ctx, `SELECT grant_id,asset_id,asset_version,expires_at FROM dreamecho_asset.media_playtest_shares WHERE `+own+` AND grant_id=$4 AND asset_id=$5 AND asset_version=$6`, args(s, q.GrantID, q.AssetID, q.AssetVersion)...).Scan(&result.GrantID, &result.AssetID, &result.AssetVersion, &result.ExpiresAt)
	if err != nil {
		return result, storage(err)
	}
	if !result.ExpiresAt.Equal(q.ExpiresAt) {
		return result, domain.ErrConflict
	}
	result.ExpiresAt = result.ExpiresAt.UTC()
	return result, nil
}

func (*Repository) InspectLicense(ctx context.Context, s domain.Owner, id, version string) (domain.LicenseSnapshot, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.LicenseSnapshot{}, err
	}
	var approval domain.License
	var revoked bool
	err = tx.QueryRow(ctx, `SELECT license_id,license_version,evidence_hash,evidence,issuer,purposes,valid_until,revoked_at IS NOT NULL FROM dreamecho_asset.media_licenses WHERE `+own+` AND license_id=$4 AND license_version=$5`, args(s, id, version)...).Scan(&approval.LicenseID, &approval.Version, &approval.EvidenceHash, &approval.Evidence, &approval.Issuer, &approval.Purposes, &approval.ValidUntil, &revoked)
	if err != nil {
		return domain.LicenseSnapshot{}, storage(err)
	}
	approval.ValidUntil = approval.ValidUntil.UTC()
	return domain.LicenseSnapshot{LicenseID: id, Version: version, EvidenceHash: approval.EvidenceHash, ApprovalHash: hash(approval), ValidUntil: approval.ValidUntil, Revoked: revoked}, nil
}

func (*Repository) InspectErasure(ctx context.Context, s domain.Owner, id string) (domain.ErasureSnapshot, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.ErasureSnapshot{}, err
	}
	var lifecycle string
	result := domain.ErasureSnapshot{AssetID: id, PhysicalState: "NOT_REQUESTED"}
	err = tx.QueryRow(ctx, `WITH a AS MATERIALIZED(SELECT lifecycle FROM dreamecho_asset.assets WHERE `+own+` AND asset_id=$4),v AS MATERIALIZED(SELECT asset_version FROM dreamecho_asset.media_versions WHERE `+own+` AND asset_id=$4 LIMIT 257),e AS MATERIALIZED(SELECT physical_state FROM dreamecho_asset.media_erasures WHERE `+own+` AND asset_id=$4 LIMIT 257)SELECT a.lifecycle,(SELECT count(*)FROM v),(SELECT count(*)FROM e WHERE physical_state='PENDING'),(SELECT count(*)FROM e WHERE physical_state='ERASED')FROM a`, args(s, id)...).Scan(&lifecycle, &result.Versions, &result.Pending, &result.Erased)
	if err != nil {
		return result, storage(err)
	}
	if result.Versions > 256 || result.Pending+result.Erased > 256 || result.Pending+result.Erased > result.Versions {
		return result, domain.ErrUnavailable
	}
	if lifecycle == "ERASED" {
		result.PhysicalState = "PENDING"
		if result.Versions > 0 && result.Pending == 0 && result.Erased == result.Versions {
			result.PhysicalState = "ERASED"
		}
	}
	return result, nil
}
