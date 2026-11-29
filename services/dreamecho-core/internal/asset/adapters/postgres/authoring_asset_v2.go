package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
)

var _ ports.AuthoringRepository = (*Repository)(nil)

func (r *Repository) ReadAuthoringAsset(ctx context.Context, s domain.Owner, id string, n uint64) (domain.AuthoringVersion, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.AuthoringVersion{}, e
	}
	var v domain.AuthoringVersion
	v.Owner = s
	e = tx.QueryRow(ctx, `SELECT v.asset_id,v.asset_version,v.origin_id,v.origin_hash,v.license_id,v.license_version,v.content_type,v.media_type,v.object_version_id,v.content_hash,v.byte_count,v.chunk_hashes,v.private_metadata,v.created_at,v.valid_until,s.lifecycle,s.governance_epoch,s.review_state FROM dreamecho_asset.authoring_asset_versions v JOIN dreamecho_asset.authoring_asset_states s USING(tenant_id,principal_id,region,asset_id,asset_version)JOIN dreamecho_asset.assets a USING(tenant_id,principal_id,region,asset_id)WHERE v.tenant_id=$1 AND v.principal_id=$2 AND v.region=$3 AND v.asset_id=$4 AND v.asset_version=$5 AND s.lifecycle='ACTIVE'AND a.lifecycle='ACTIVE'AND v.private_metadata IS NOT NULL AND v.valid_until>clock_timestamp()FOR SHARE OF v,s,a`, args(s, id, n)...).Scan(&v.AssetID, &v.Version, &v.OriginID, &v.OriginHash, &v.LicenseID, &v.LicenseVersion, &v.ContentType, &v.MediaType, &v.Object.ObjectVersionID, &v.Object.ContentHash, &v.Object.Bytes, &v.Object.ChunkHashes, &v.MetadataJSON, &v.CreatedAt, &v.ValidUntil, &v.Lifecycle, &v.Epoch, &v.ReviewState)
	return v, storage(e)
}
func authoringPublic(v domain.AuthoringVersion) (domain.AuthoringAsset, error) {
	var m domain.AuthoringMetadata
	if json.Unmarshal(v.MetadataJSON, &m) != nil {
		return domain.AuthoringAsset{}, domain.ErrRevoked
	}
	return domain.AuthoringAsset{SchemaVersion: "2", Kind: "author_upload", AssetID: v.AssetID, AssetVersion: v.Version, OriginID: v.OriginID, OriginHash: v.OriginHash, ContentHash: v.Object.ContentHash, ContentType: v.ContentType, TotalBytes: v.Object.Bytes, LicenseVersion: v.LicenseVersion, ReviewState: v.ReviewState, Metadata: m, CreatedAt: v.CreatedAt}, nil
}
func (r *Repository) InspectAuthoringUpload(ctx context.Context, s domain.Owner, id, key, fp string) (domain.AuthoringReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.AuthoringReceipt{}, e
	}
	if e = lock(ctx, s, "authoring-command:"+key); e != nil {
		return domain.AuthoringReceipt{}, e
	}
	var out domain.AuthoringReceipt
	var asset string
	var version uint64
	e = tx.QueryRow(ctx, `SELECT command_id,idempotency_key,request_fingerprint,asset_id,asset_version,created_at FROM dreamecho_asset.authoring_upload_commands WHERE `+own+` AND(idempotency_key=$4 OR command_id=$5)`, args(s, key, id)...).Scan(&out.CommandID, &out.IdempotencyKey, &out.Fingerprint, &asset, &version, &out.CreatedAt)
	if e != nil {
		return out, storage(e)
	}
	if out.CommandID != id || out.IdempotencyKey != key || out.Fingerprint != fp {
		return out, domain.ErrConflict
	}
	v, e := r.ReadAuthoringAsset(ctx, s, asset, version)
	if errors.Is(e, domain.ErrUnavailable) {
		return out, domain.ErrRevoked
	}
	if e != nil {
		return out, e
	}
	out.SchemaVersion = "2"
	out.Asset, e = authoringPublic(v)
	return out, e
}
func (r *Repository) RegisterAuthoringUpload(ctx context.Context, c domain.AuthoringUpload, v domain.AuthoringVersion, receipt domain.AuthoringReceipt) (domain.AuthoringReceipt, error) {
	s := v.Owner
	tx, e := platform.Session(ctx)
	if e != nil {
		return receipt, e
	}
	if e = lock(ctx, s, "asset:"+c.AssetID); e != nil {
		return receipt, e
	}
	var state string
	e = tx.QueryRow(ctx, `SELECT lifecycle FROM dreamecho_asset.assets WHERE `+own+` AND asset_id=$4 FOR UPDATE`, args(s, c.AssetID)...).Scan(&state)
	if errors.Is(e, pgx.ErrNoRows) {
		if c.ExpectedVersion != 0 {
			return receipt, domain.ErrConflict
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.assets(tenant_id,principal_id,region,asset_id,content_hash,license_id,media_type,object_version_ref,lifecycle)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'ACTIVE')`, args(s, c.AssetID, v.Object.ContentHash, v.LicenseID, v.MediaType, v.Object.ObjectVersionID)...)
		state = "ACTIVE"
	}
	if e != nil {
		return receipt, storage(e)
	}
	if state != "ACTIVE" {
		return receipt, domain.ErrRevoked
	}
	var latest uint64
	if e = tx.QueryRow(ctx, `SELECT coalesce(max(asset_version),0)FROM dreamecho_asset.authoring_asset_versions WHERE `+own+` AND asset_id=$4`, args(s, c.AssetID)...).Scan(&latest); e != nil {
		return receipt, e
	}
	if latest != c.ExpectedVersion || latest >= 256 {
		return receipt, domain.ErrConflict
	}
	var legacy bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_asset.media_versions WHERE `+own+` AND asset_id=$4)`, args(s, c.AssetID)...).Scan(&legacy); e != nil || legacy {
		return receipt, domain.ErrConflict
	}
	v.Version = latest + 1
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.authoring_asset_versions(tenant_id,principal_id,region,asset_id,asset_version,origin_id,origin_hash,command_id,license_id,license_version,content_type,media_type,object_version_id,content_hash,byte_count,chunk_hashes,private_metadata,created_at,valid_until)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`, args(s, c.AssetID, v.Version, v.OriginID, v.OriginHash, c.CommandID, v.LicenseID, v.LicenseVersion, v.ContentType, v.MediaType, v.Object.ObjectVersionID, v.Object.ContentHash, v.Object.Bytes, v.Object.ChunkHashes, v.MetadataJSON, v.CreatedAt, v.ValidUntil)...)
	if e != nil {
		return receipt, storage(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.authoring_asset_states(tenant_id,principal_id,region,asset_id,asset_version,origin_id,origin_hash,license_id,license_version,content_hash,object_version_id,content_type,media_type,byte_count,chunk_hashes,valid_until,lifecycle,review_state)SELECT tenant_id,principal_id,region,asset_id,asset_version,origin_id,origin_hash,license_id,license_version,content_hash,object_version_id,content_type,media_type,byte_count,chunk_hashes,valid_until,'ACTIVE','unreviewed'FROM dreamecho_asset.authoring_asset_versions WHERE `+own+` AND asset_id=$4 AND asset_version=$5`, args(s, c.AssetID, v.Version)...)
	if e != nil {
		return receipt, storage(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.authoring_upload_commands(tenant_id,principal_id,region,command_id,idempotency_key,request_fingerprint,asset_id,asset_version,created_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(s, c.CommandID, c.IdempotencyKey, receipt.Fingerprint, c.AssetID, v.Version, receipt.CreatedAt)...)
	if e != nil {
		return receipt, storage(e)
	}
	receipt.Asset, e = authoringPublic(v)
	return receipt, e
}
func (r *Repository) ListAuthoringAssets(ctx context.Context, s domain.Owner, q domain.AuthoringQuery) (domain.AuthoringPage, error) {
	tx, e := platform.Session(ctx)
	out := domain.AuthoringPage{SchemaVersion: "2", Items: []domain.AuthoringAsset{}}
	if e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `WITH latest AS(SELECT DISTINCT ON(asset_id)asset_id,asset_version,private_metadata FROM dreamecho_asset.authoring_asset_versions WHERE `+own+` ORDER BY asset_id,asset_version DESC)SELECT v.asset_id,v.asset_version FROM latest v JOIN dreamecho_asset.authoring_asset_states s ON(s.tenant_id,s.principal_id,s.region,s.asset_id,s.asset_version)=($1,$2,$3,v.asset_id,v.asset_version)WHERE s.lifecycle='ACTIVE'AND v.private_metadata IS NOT NULL AND($4=''OR strpos(lower(v.private_metadata->>'title'),lower($4))>0 OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(v.private_metadata->'tags')tag WHERE strpos(lower(tag),lower($4))>0))AND($5=''OR v.asset_id>$5)ORDER BY v.asset_id LIMIT $6`, args(s, q.Search, q.AfterAssetID, q.Limit+1)...)
	if e != nil {
		return out, e
	}
	type key struct {
		id string
		n  uint64
	}
	keys := []key{}
	for rows.Next() {
		var k key
		if e = rows.Scan(&k.id, &k.n); e != nil {
			rows.Close()
			return out, e
		}
		keys = append(keys, k)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(keys) > int(q.Limit) {
		keys = keys[:q.Limit]
		out.NextAssetID = keys[len(keys)-1].id
	}
	for _, k := range keys {
		v, e := r.ReadAuthoringAsset(ctx, s, k.id, k.n)
		if errors.Is(e, domain.ErrUnavailable) {
			continue
		}
		if e != nil {
			return out, e
		}
		a, e := authoringPublic(v)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, a)
	}
	return out, nil
}
func (r *Repository) bindAuthoringAsset(ctx context.Context, s domain.Owner, b domain.AuthoringBinding) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	v, e := r.ReadAuthoringAsset(ctx, s, b.AssetID, b.AssetVersion)
	if e != nil || v.OriginHash != b.OriginHash {
		return domain.ErrRevoked
	}
	if (b.Slot == "portrait" && v.MediaType != "IMAGE") || (b.Slot == "motion" && v.MediaType != "VIDEO") || ((b.Slot == "voice_sample" || b.Slot == "voice" || b.Slot == "music" || b.Slot == "effect" || b.Slot == "ambient") && v.MediaType != "AUDIO") || (b.Slot == "background" && v.MediaType != "IMAGE" && v.MediaType != "VIDEO") {
		return domain.ErrInvalid
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.authoring_asset_bindings(tenant_id,principal_id,region,binding_id,asset_id,asset_version,origin_hash,target_json,binding_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)ON CONFLICT DO NOTHING`, args(s, b.BindingID, b.AssetID, b.AssetVersion, b.OriginHash, raw(b.Target), authoringMutationBody(b, b.OriginalJSON))...)
	if e != nil {
		return storage(e)
	}
	var exact bool
	e = tx.QueryRow(ctx, `SELECT binding_json=$5::jsonb FROM dreamecho_asset.authoring_asset_bindings WHERE `+own+` AND binding_id=$4`, args(s, b.BindingID, authoringMutationBody(b, b.OriginalJSON))...).Scan(&exact)
	if e == nil && !exact {
		return domain.ErrConflict
	}
	return storage(e)
}
func (r *Repository) shareAuthoringAsset(ctx context.Context, s domain.Owner, q domain.AuthoringShare) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_asset.share_authoring_asset_v2($1,$2,$3,$4,$5,$6)`, args(s, q.BindingID, q.GrantID, q.ExpiresAt)...)
	return storage(e)
}
func (r *Repository) submitAuthoringReview(ctx context.Context, s domain.Owner, t domain.AuthoringReviewTicket, epoch, auth uint64) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_asset.submit_authoring_review_v2($1,$2,$3,$4::jsonb,$5,$6)`, args(s, authoringMutationBody(t, t.OriginalJSON), epoch, auth)...)
	return storage(e)
}
func (r *Repository) ReadAuthoringReview(ctx context.Context, s domain.Owner, id string) (domain.AuthoringReviewRecord, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.AuthoringReviewRecord{}, e
	}
	var b []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_asset.read_authoring_review_v2($1,$2,$3,$4)`, args(s, id)...).Scan(&b)
	var out domain.AuthoringReviewRecord
	if e == nil && json.Unmarshal(b, &out) != nil {
		return out, domain.ErrConflict
	}
	return out, storage(e)
}
func (r *Repository) decideAuthoringReview(ctx context.Context, s domain.Owner, d domain.AuthoringReview, epoch, auth uint64) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_asset.decide_authoring_review_v2($1,$2,$3,$4::jsonb,$5,$6)`, args(s, authoringMutationBody(d, d.OriginalJSON), epoch, auth)...)
	return storage(e)
}
