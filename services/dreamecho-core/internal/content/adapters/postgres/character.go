package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5"
)

var _ ports.CharacterStore = (*Store)(nil)

func (*Store) LockCharacterOwner(ctx context.Context, s domain.Scope) error { return lockOwner(ctx, s) }
func (*Store) LockCharacterKey(ctx context.Context, s domain.Scope, key string) error {
	if !domain.ValidKey(key) {
		return domain.ErrInvalid
	}
	if err := lockOwner(ctx, s); err != nil {
		return err
	}
	tx, _ := platform.Session(ctx)
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.content.character_asset.command.v1',$1::text,$2::text,$3::text,$4::text)::text,0))`, args(s, key)...)
	return err
}
func (st *Store) InspectCharacter(ctx context.Context, s domain.Scope, q domain.CharacterOriginalQuery) (domain.CharacterWrite, error) {
	if !domain.ValidKey(q.IdempotencyKey) || !domain.ValidHash(q.RequestFingerprint) {
		return domain.CharacterWrite{}, domain.ErrInvalid
	}
	tx, err := executor(ctx, s)
	if err != nil {
		return domain.CharacterWrite{}, err
	}
	var r domain.CharacterReceipt
	var id string
	var previous *uint64
	var revision uint64
	err = tx.QueryRow(ctx, `SELECT operation_id,operation_kind,idempotency_key,request_fingerprint,character_asset_id,previous_revision,revision,created_at FROM dreamecho_content.character_commands WHERE `+ownerWhere+` AND idempotency_key=$4`, args(s, q.IdempotencyKey)...).Scan(&r.OperationID, &r.OperationType, &r.IdempotencyKey, &r.RequestFingerprint, &id, &previous, &revision, &r.CreatedAt)
	if err != nil {
		return domain.CharacterWrite{}, classify(err)
	}
	r.TargetID = id
	if r.OperationType == domain.CharacterCreate {
		r.TargetID = "character-assets"
	}
	if q.OperationType != r.OperationType {
		return domain.CharacterWrite{}, domain.ErrConflict
	}
	if q.TargetID != r.TargetID {
		return domain.CharacterWrite{}, domain.ErrCharacterTargetMismatch
	}
	if q.RequestFingerprint != r.RequestFingerprint {
		return domain.CharacterWrite{}, domain.ErrConflict
	}
	snapshot, err := st.GetCharacterVersion(ctx, s, id, revision)
	if err != nil {
		return domain.CharacterWrite{}, err
	}
	r.Metadata = snapshot.Metadata
	if previous != nil {
		p, e := st.GetCharacterVersion(ctx, s, id, *previous)
		if e != nil {
			return domain.CharacterWrite{}, e
		}
		r.PreviousMetadata = &p.Metadata
	}
	if !r.Metadata.CreatedAt.Equal(r.CreatedAt) {
		return domain.CharacterWrite{}, domain.ErrInvalid
	}
	return domain.CharacterWrite{Receipt: r, Snapshot: snapshot, Replayed: true}, nil
}
func (st *Store) WriteCharacter(ctx context.Context, s domain.Scope, p domain.PersistCharacter) (domain.CharacterWrite, error) {
	c := p.Command
	if err := domain.ValidateCharacterCommand(c, p.Kind); err != nil {
		return domain.CharacterWrite{}, err
	}
	if !domain.ValidHash(p.Decoded.RequestFingerprint) {
		return domain.CharacterWrite{}, domain.ErrInvalid
	}
	if err := st.LockCharacterKey(ctx, s, c.IdempotencyKey); err != nil {
		return domain.CharacterWrite{}, err
	}
	target := c.CharacterAssetID
	if p.Kind == domain.CharacterCreate {
		target = "character-assets"
	}
	q := domain.CharacterOriginalQuery{OperationType: p.Kind, TargetID: target, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: p.Decoded.RequestFingerprint}
	if original, err := st.InspectCharacter(ctx, s, q); err == nil {
		return original, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.CharacterWrite{}, err
	}
	var previous *uint64
	meta := domain.CharacterMetadata{CharacterAssetID: c.CharacterAssetID, Revision: 1, ContentHash: p.Decoded.ContentHash, Status: domain.CharacterActive}
	if p.Kind != domain.CharacterCreate {
		h, err := st.GetCharacterHead(ctx, s, c.CharacterAssetID)
		if err != nil {
			return domain.CharacterWrite{}, err
		}
		if h.Metadata.ETag != c.IfMatch {
			return domain.CharacterWrite{}, domain.ErrETagConflict
		}
		if h.Metadata.Status != domain.CharacterActive {
			return domain.CharacterWrite{}, domain.ErrCharacterArchived
		}
		if h.Snapshot.Availability != domain.Available {
			return domain.CharacterWrite{}, domain.ErrSuppressed
		}
		n, err := domain.NextCharacterRevision(h.Metadata.Revision)
		if err != nil {
			return domain.CharacterWrite{}, err
		}
		previous = &h.Metadata.Revision
		meta.Revision = n
		if p.Kind == domain.CharacterArchive {
			meta.ContentHash = h.Metadata.ContentHash
			meta.Status = domain.CharacterArchived
			p.Decoded.DefinitionJSON = h.Snapshot.DefinitionJSON
		}
	}
	if !domain.ValidHash(meta.ContentHash) || len(p.Decoded.DefinitionJSON) == 0 || len(p.Decoded.DefinitionJSON) > domain.MaxCharacterDefinitionBytes {
		return domain.CharacterWrite{}, domain.ErrInvalid
	}
	tx, _ := platform.Session(ctx)
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions WHERE `+ownerWhere+` AND content_hash=$4) AND coalesce((SELECT body_state='ACTIVE' FROM dreamecho_content.character_definition_bodies WHERE `+ownerWhere+` AND content_hash=$4),true)`, args(s, meta.ContentHash)...).Scan(&allowed)
	if err != nil {
		return domain.CharacterWrite{}, err
	}
	if !allowed {
		return domain.CharacterWrite{}, domain.ErrSuppressed
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_content.character_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json,body_state)VALUES($1,$2,$3,$4,$5,'ACTIVE')ON CONFLICT DO NOTHING`, args(s, meta.ContentHash, string(p.Decoded.DefinitionJSON))...); err != nil {
		return domain.CharacterWrite{}, classify(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_content.character_catalogs(tenant_id,principal_id,region)VALUES($1,$2,$3)ON CONFLICT DO NOTHING`, args(s)...); err != nil {
		return domain.CharacterWrite{}, err
	}
	var sequence uint64
	err = tx.QueryRow(ctx, `UPDATE dreamecho_content.character_catalogs SET sequence=sequence+1 WHERE `+ownerWhere+` AND sequence<9007199254740991 RETURNING sequence,clock_timestamp()`, args(s)...).Scan(&sequence, &meta.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CharacterWrite{}, domain.ErrCharacterCatalogLimit
	}
	if err != nil {
		return domain.CharacterWrite{}, err
	}
	meta.ETag = domain.CharacterETag(meta)
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,revision,content_hash,status,etag,catalog_sequence,operation_id,operation_kind,created_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, args(s, meta.CharacterAssetID, meta.Revision, meta.ContentHash, meta.Status, meta.ETag, sequence, c.OperationID, p.Kind, meta.CreatedAt)...); err != nil {
		return domain.CharacterWrite{}, classify(err)
	}
	if previous == nil {
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_content.character_heads(tenant_id,principal_id,region,character_asset_id,revision,operation_id,created_at)VALUES($1,$2,$3,$4,1,$5,$6)`, args(s, meta.CharacterAssetID, c.OperationID, meta.CreatedAt)...)
	} else {
		_, err = tx.Exec(ctx, `UPDATE dreamecho_content.character_heads SET revision=$5,operation_id=$6 WHERE `+ownerWhere+` AND character_asset_id=$4`, args(s, meta.CharacterAssetID, meta.Revision, c.OperationID)...)
	}
	if err != nil {
		return domain.CharacterWrite{}, classify(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_content.character_commands(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,character_asset_id,previous_revision,revision,catalog_sequence,accepted_session_epoch,accepted_authorization_version,created_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, args(s, c.OperationID, p.Kind, c.IdempotencyKey, p.Decoded.RequestFingerprint, meta.CharacterAssetID, previous, meta.Revision, sequence, c.SessionEpoch, c.AuthorizationVersion, meta.CreatedAt)...); err != nil {
		return domain.CharacterWrite{}, classify(err)
	}
	result, err := st.InspectCharacter(ctx, s, q)
	result.Replayed = false
	return result, err
}
func (st *Store) GetCharacterHead(ctx context.Context, s domain.Scope, id string) (domain.CharacterHead, error) {
	if !domain.TypedID(id, "characterasset") {
		return domain.CharacterHead{}, domain.ErrInvalid
	}
	if err := lockRead(ctx, s); err != nil {
		return domain.CharacterHead{}, err
	}
	tx, _ := platform.Session(ctx)
	var h domain.CharacterHead
	var revision uint64
	err := tx.QueryRow(ctx, `SELECT revision,operation_id,created_at FROM dreamecho_content.character_heads WHERE `+ownerWhere+` AND character_asset_id=$4`, args(s, id)...).Scan(&revision, &h.HeadOperationID, &h.CreatedAt)
	if err != nil {
		return h, classify(err)
	}
	h.Snapshot, err = st.GetCharacterVersion(ctx, s, id, revision)
	h.Metadata = h.Snapshot.Metadata
	h.UpdatedAt = h.Metadata.CreatedAt
	return h, err
}
func (*Store) GetCharacterVersion(ctx context.Context, s domain.Scope, id string, revision uint64) (domain.CharacterSnapshot, error) {
	if !domain.TypedID(id, "characterasset") || revision < 1 || revision > domain.MaxRevision {
		return domain.CharacterSnapshot{}, domain.ErrInvalid
	}
	if err := lockRead(ctx, s); err != nil {
		return domain.CharacterSnapshot{}, err
	}
	tx, _ := platform.Session(ctx)
	var out domain.CharacterSnapshot
	var body *string
	var erased *time.Time
	err := tx.QueryRow(ctx, `SELECT r.character_asset_id,r.revision,r.content_hash,r.etag,r.status,r.created_at,CASE WHEN t.content_hash IS NULL AND b.body_state='ACTIVE' AND dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'character_revision',r.character_asset_id,r.revision) IS NULL THEN b.definition_json ELSE NULL END,coalesce(t.erased_at,dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'character_revision',r.character_asset_id,r.revision),b.erased_at),CASE WHEN t.content_hash IS NOT NULL THEN 'owner_body_hash' WHEN dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'character_revision',r.character_asset_id,r.revision) IS NOT NULL THEN 'logical_revision' WHEN b.body_state='ERASED' THEN 'owner_body_hash' ELSE '' END FROM dreamecho_content.character_revisions r JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.character_suppressions t USING(tenant_id,principal_id,region,content_hash) WHERE r.tenant_id=$1 AND r.principal_id=$2 AND r.region=$3 AND r.character_asset_id=$4 AND r.revision=$5`, args(s, id, revision)...).Scan(&out.Metadata.CharacterAssetID, &out.Metadata.Revision, &out.Metadata.ContentHash, &out.Metadata.ETag, &out.Metadata.Status, &out.Metadata.CreatedAt, &body, &erased, &out.ErasureScope)
	if err != nil {
		return out, classify(err)
	}
	if out.Metadata.Validate() != nil {
		return domain.CharacterSnapshot{}, domain.ErrInvalid
	}
	if body != nil && erased == nil {
		h, err := wire.CanonicalHash([]byte(*body))
		if err != nil || h != out.Metadata.ContentHash {
			return domain.CharacterSnapshot{}, domain.ErrInvalid
		}
		out.Availability = domain.Available
		out.DefinitionJSON = []byte(*body)
	} else if body == nil && erased != nil {
		out.Availability = domain.Erased
		out.ErasedAt = *erased
	} else {
		return domain.CharacterSnapshot{}, domain.ErrInvalid
	}
	return out, nil
}
func (*Store) ListCharacterVersions(ctx context.Context, s domain.Scope, scan domain.CharacterScan) (domain.CharacterScanPage, error) {
	if err := lockRead(ctx, s); err != nil {
		return domain.CharacterScanPage{}, err
	}
	tx, _ := platform.Session(ctx)
	var current uint64
	err := tx.QueryRow(ctx, `SELECT sequence FROM dreamecho_content.character_catalogs WHERE `+ownerWhere, args(s)...).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		current = 0
	} else if err != nil {
		return domain.CharacterScanPage{}, err
	}
	watermark := current
	if scan.Initialized {
		watermark = scan.Position.Watermark
		if watermark > current {
			return domain.CharacterScanPage{}, domain.ErrCharacterCursor
		}
	}
	page := domain.CharacterScanPage{Items: []domain.CharacterSummary{}, Watermark: watermark}
	if watermark == 0 {
		return page, nil
	}
	q := scan.Query
	rows, err := tx.Query(ctx, `WITH exact AS (SELECT DISTINCT ON(character_asset_id) tenant_id,principal_id,region,character_asset_id,revision,content_hash,etag,status,catalog_sequence,created_at FROM dreamecho_content.character_revisions WHERE `+ownerWhere+` AND catalog_sequence<=$4 ORDER BY character_asset_id,catalog_sequence DESC)
SELECT r.character_asset_id,r.revision,r.content_hash,r.etag,r.status,r.created_at,b.definition_json,h.created_at FROM exact r JOIN dreamecho_content.character_heads h USING(tenant_id,principal_id,region,character_asset_id) JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.character_suppressions t USING(tenant_id,principal_id,region,content_hash)
WHERE b.body_state='ACTIVE' AND t.content_hash IS NULL AND dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'character_revision',r.character_asset_id,r.revision) IS NULL AND ($5='' OR (h.created_at,h.character_asset_id)>($6,$5)) AND ($7='all' OR r.status=$7) AND (strpos(lower((b.definition_json::jsonb->>'displayName') COLLATE pg_catalog.pg_c_utf8),lower($8::text COLLATE pg_catalog.pg_c_utf8))>0 OR strpos(lower((b.definition_json::jsonb->>'publicDescription') COLLATE pg_catalog.pg_c_utf8),lower($8::text COLLATE pg_catalog.pg_c_utf8))>0) AND $9::text[] <@ ARRAY(SELECT jsonb_array_elements_text(b.definition_json::jsonb->'tags')) ORDER BY h.created_at,h.character_asset_id LIMIT $10`, args(s, watermark, scan.Position.LastAssetID, scan.Position.LastCreatedAt, q.Status, q.Search, q.Tags, q.Limit+1)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var item domain.CharacterSummary
		var body string
		var created time.Time
		if err = rows.Scan(&item.Metadata.CharacterAssetID, &item.Metadata.Revision, &item.Metadata.ContentHash, &item.Metadata.ETag, &item.Metadata.Status, &item.Metadata.CreatedAt, &body, &created); err != nil {
			return domain.CharacterScanPage{}, err
		}
		if uint64(len(page.Items)) == q.Limit {
			page.HasMore = true
			break
		}
		var fields struct {
			DisplayName, PublicDescription string
			Tags                           []string
		}
		if item.Metadata.Validate() != nil || json.Unmarshal([]byte(body), &fields) != nil {
			return domain.CharacterScanPage{}, domain.ErrInvalid
		}
		h, e := wire.CanonicalHash([]byte(body))
		if e != nil || h != item.Metadata.ContentHash {
			return domain.CharacterScanPage{}, domain.ErrInvalid
		}
		item.DisplayName = fields.DisplayName
		item.PublicDescription = fields.PublicDescription
		item.Tags = append([]string{}, fields.Tags...)
		page.Items = append(page.Items, item)
		page.Last = domain.CharacterPosition{Watermark: watermark, LastCreatedAt: created, LastAssetID: item.Metadata.CharacterAssetID}
	}
	return page, rows.Err()
}
func (st *Store) EraseCharacterVersion(ctx context.Context, s domain.Scope, c domain.CharacterErasureCommand) (domain.ErasureResult, error) {
	if !domain.TypedID(c.CharacterAssetID, "characterasset") || !domain.TypedID(c.ErasureID, "erasure") || c.Revision < 1 || c.Revision > domain.MaxRevision {
		return domain.ErasureResult{}, domain.ErrInvalid
	}
	if err := lockOwner(ctx, s); err != nil {
		return domain.ErasureResult{}, err
	}
	v, err := st.GetCharacterVersion(ctx, s, c.CharacterAssetID, c.Revision)
	if err != nil {
		return domain.ErasureResult{}, err
	}
	tx, _ := platform.Session(ctx)
	out := domain.ErasureResult{ContentHash: v.Metadata.ContentHash}
	if v.Availability == domain.Erased && v.ErasureScope != "logical_revision" {
		err = tx.QueryRow(ctx, `SELECT erasure_id,erased_at FROM dreamecho_content.character_suppressions WHERE `+ownerWhere+` AND content_hash=$4`, args(s, out.ContentHash)...).Scan(&out.ErasureID, &out.ErasedAt)
		return out, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO dreamecho_content.character_suppressions(tenant_id,principal_id,region,content_hash,erasure_id)VALUES($1,$2,$3,$4,$5)RETURNING erasure_id,erased_at`, args(s, out.ContentHash, c.ErasureID)...).Scan(&out.ErasureID, &out.ErasedAt)
	if err != nil {
		return domain.ErasureResult{}, err
	}
	_, err = tx.Exec(ctx, `UPDATE dreamecho_content.character_definition_bodies SET body_state='ERASED',definition_json=NULL,erased_at=$5 WHERE `+ownerWhere+` AND content_hash=$4 AND body_state='ACTIVE'`, args(s, out.ContentHash, out.ErasedAt)...)
	return out, err
}
