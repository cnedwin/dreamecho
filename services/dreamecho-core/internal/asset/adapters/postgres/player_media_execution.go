package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.GeneratedRepository = (*Repository)(nil)

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}
func (r *Repository) CommitGenerated(ctx context.Context, c domain.GeneratedCommit) (domain.ImportReceipt, string, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ImportReceipt{}, "", e
	}
	var evidence []byte
	var valid time.Time
	// This narrow SQL port checks actual current operation/consumption/worker,
	// original voice licensor, installed output-rights review and current entry.
	e = tx.QueryRow(ctx, `SELECT evidence_json,valid_until FROM dreamecho_operations.player_media_asset_evidence($1::jsonb)`, string(raw(c))).Scan(&evidence, &valid)
	if e != nil {
		return domain.ImportReceipt{}, "", storage(e)
	}
	var proof any
	if json.Unmarshal(evidence, &proof) != nil {
		return domain.ImportReceipt{}, "", domain.ErrConflict
	}
	proofText, _ := json.Marshal(proof)
	proofHash := hash(proof)
	suffix := strings.TrimPrefix(c.OperationID, "de_perfop_")
	licenseID := "de_license_" + suffix
	assetID := "de_asset_" + suffix
	commandID := "de_operation_" + suffix
	l := domain.License{LicenseID: licenseID, Version: proofHash, EvidenceHash: hashBytes(proofText), Evidence: string(proofText), Issuer: "Core derivative projection; licensor=" + c.LicensorPrincipalID, Purposes: []string{"playback"}, ValidUntil: valid}
	if e = r.InstallLicense(ctx, ownScope(c.Scope), l); e != nil {
		return domain.ImportReceipt{}, "", e
	}
	var manifest struct {
		Governance json.RawMessage `json:"governanceRevision"`
	}
	if json.Unmarshal(c.SourceManifest, &manifest) != nil {
		return domain.ImportReceipt{}, "", domain.ErrInvalid
	}
	ref := domain.Reference{AssetID: assetID, AssetVersion: 1, ObjectVersionID: c.Stage.Object.ObjectVersionID, ContentHash: c.Stage.Object.ContentHash, GovernanceRevision: manifest.Governance, LicenseVersion: proofHash, Audience: c.Audience, SourceManifest: c.SourceManifest}
	cmd := domain.ImportCommand{CommandID: commandID, AssetID: assetID, LicenseID: licenseID, LicenseVersion: proofHash, MIME: c.Stage.MIME, ManifestID: c.ManifestID, SourceID: c.SourceID, Scope: c.Scope, SourceManifest: c.SourceManifest, Audience: c.Audience, Purpose: "playback"}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return domain.ImportReceipt{}, "", e
	}
	version := domain.Version{Scope: c.Scope, Reference: ref, LicenseID: licenseID, MIME: c.Stage.MIME, MediaType: "AUDIO", ManifestID: c.ManifestID, SourceID: c.SourceID, SourceRevision: c.SourceRevision, Bytes: c.Stage.Object.Bytes, ChunkHashes: c.Stage.Object.ChunkHashes, CreatedAt: now.UTC(), SourceValidUntil: valid, Lifecycle: "ACTIVE"}
	// Register's direct import source lookup is deliberately not reused as an
	// authorization gate. This source is the exact separately approved delivery.
	receipt := domain.ImportReceipt{CommandID: commandID, Fingerprint: hash(c), Reference: ref, MIME: c.Stage.MIME, Bytes: c.Stage.Object.Bytes, CreatedAt: version.CreatedAt}
	if existing, e := r.InspectImport(ctx, ownScope(c.Scope), commandID, receipt.Fingerprint); e == nil {
		return existing, proofHash, nil
	} else if !errors.Is(e, domain.ErrUnavailable) {
		return domain.ImportReceipt{}, "", e
	}
	receipt, e = r.Register(ctx, cmd, version, receipt)
	if e != nil {
		return receipt, "", e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_source_dependencies(tenant_id,principal_id,region,asset_id,asset_version,instance_id,branch_id,source_id,source_revision)SELECT $1,$2,$3,$4,$5,$6,$7,s.source_id,s.revision FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$6 AND s.branch_id=$7 AND s.source_id=$8 AND s.revision=$9 ON CONFLICT DO NOTHING`, c.Scope.TenantID, c.Scope.PrincipalID, c.Scope.Region, assetID, receipt.Reference.AssetVersion, c.Scope.InstanceID, c.Scope.BranchID, c.SourceID, c.SourceRevision)
	if e != nil {
		return receipt, "", e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.player_media_asset_origins(tenant_id,principal_id,region,operation_id,asset_id,asset_version,voice_grant_id,provenance_hash,license_id,license_version,origin_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, c.Scope.TenantID, c.Scope.PrincipalID, c.Scope.Region, c.OperationID, assetID, receipt.Reference.AssetVersion, c.VoiceGrantID, proofHash, licenseID, proofHash, string(raw(c)))
	return receipt, proofHash, storage(e)
}
