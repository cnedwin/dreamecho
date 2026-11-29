package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"time"
)

var _ ports.RevisionStore = (*Store)(nil)

func (*Store) LockUpdateKey(ctx context.Context, s domain.Scope, key string) error {
	if key == "" {
		return domain.ErrPreconditionRequired
	}
	if !domain.ValidKey(key) {
		return domain.ErrInvalid
	}
	if e := lockOwner(ctx, s); e != nil {
		return e
	}
	tx, _ := platform.Session(ctx)
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.content.package.update.v1',$1::text,$2::text,$3::text,$4::text)::text,0))`, args(s, key)...)
	return e
}
func (st *Store) InspectUpdate(ctx context.Context, s domain.Scope, id, key, fp string) (domain.Update, error) {
	if !domain.TypedID(id, "package") || !domain.ValidKey(key) || !domain.ValidHash(fp) {
		return domain.Update{}, domain.ErrInvalid
	}
	tx, e := executor(ctx, s)
	if e != nil {
		return domain.Update{}, e
	}
	var r domain.UpdateReceipt
	e = tx.QueryRow(ctx, `SELECT operation_id,idempotency_key,request_fingerprint,package_id,draft_id,revision,content_hash,etag,locale,previous_revision,previous_content_hash,previous_etag,previous_locale,created_at FROM dreamecho_content.draft_update_receipts WHERE `+ownerWhere+` AND operation_kind='package.update' AND idempotency_key=$4`, args(s, key)...).Scan(&r.OperationID, &r.IdempotencyKey, &r.RequestFingerprint, &r.Metadata.PackageID, &r.Metadata.DraftID, &r.Metadata.Revision, &r.Metadata.ContentHash, &r.Metadata.ETag, &r.Metadata.Locale, &r.PreviousMetadata.Revision, &r.PreviousMetadata.ContentHash, &r.PreviousMetadata.ETag, &r.PreviousMetadata.Locale, &r.CreatedAt)
	if e != nil {
		return domain.Update{}, classify(e)
	}
	if r.Metadata.PackageID != id {
		return domain.Update{}, domain.ErrUpdateTargetMismatch
	}
	if r.RequestFingerprint != fp {
		return domain.Update{}, domain.ErrConflict
	}
	r.PreviousMetadata.PackageID = r.Metadata.PackageID
	r.PreviousMetadata.DraftID = r.Metadata.DraftID
	if r.Metadata.Validate() != nil || r.PreviousMetadata.Validate() != nil || r.Metadata.Revision != r.PreviousMetadata.Revision+1 {
		return domain.Update{}, domain.ErrInvalid
	}
	snapshot, e := st.ReadRevision(ctx, s, id, r.Metadata.Revision)
	if e != nil {
		return domain.Update{}, e
	}
	if snapshot.Metadata != r.Metadata {
		return domain.Update{}, domain.ErrInvalid
	}
	return domain.Update{Receipt: r, Snapshot: snapshot, Replayed: true}, nil
}
func (st *Store) GetHead(ctx context.Context, s domain.Scope, id string) (domain.DraftHead, error) {
	if !domain.TypedID(id, "package") {
		return domain.DraftHead{}, domain.ErrInvalid
	}
	if e := lockRead(ctx, s); e != nil {
		return domain.DraftHead{}, e
	}
	tx, _ := platform.Session(ctx)
	var h domain.DraftHead
	e := tx.QueryRow(ctx, `SELECT r.package_id,r.draft_id,r.revision,r.content_hash,r.etag,r.locale,h.head_operation_id FROM dreamecho_content.draft_heads h JOIN dreamecho_content.draft_revisions r ON r.tenant_id=h.tenant_id AND r.principal_id=h.principal_id AND r.region=h.region AND r.package_id=h.package_id AND r.draft_id=h.draft_id AND r.revision=h.head_revision AND r.operation_id=h.head_operation_id WHERE h.tenant_id=$1 AND h.principal_id=$2 AND h.region=$3 AND h.package_id=$4`, args(s, id)...).Scan(&h.Metadata.PackageID, &h.Metadata.DraftID, &h.Metadata.Revision, &h.Metadata.ContentHash, &h.Metadata.ETag, &h.Metadata.Locale, &h.HeadOperationID)
	if e != nil {
		return domain.DraftHead{}, classify(e)
	}
	if h.Metadata.Validate() != nil {
		return domain.DraftHead{}, domain.ErrInvalid
	}
	h.Snapshot, e = st.ReadRevision(ctx, s, id, h.Metadata.Revision)
	if e != nil {
		return domain.DraftHead{}, e
	}
	if h.Metadata != h.Snapshot.Metadata {
		return domain.DraftHead{}, domain.ErrInvalid
	}
	return h, nil
}
func (*Store) ReadRevision(ctx context.Context, s domain.Scope, id string, revision uint64) (domain.RevisionSnapshot, error) {
	if !domain.TypedID(id, "package") || revision < 1 || revision > domain.MaxRevision {
		return domain.RevisionSnapshot{}, domain.ErrInvalid
	}
	if e := lockRead(ctx, s); e != nil {
		return domain.RevisionSnapshot{}, e
	}
	tx, _ := platform.Session(ctx)
	var r domain.RevisionSnapshot
	sourceErasureSQL, e := worldSourceErasureSQL(ctx, s, "r")
	if e != nil {
		return domain.RevisionSnapshot{}, e
	}
	var body *string
	var erased *time.Time
	e = tx.QueryRow(ctx, `SELECT r.package_id,r.draft_id,r.revision,r.content_hash,r.etag,r.locale,CASE WHEN t.content_hash IS NULL AND z.package_id IS NULL AND coalesce(dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'world_draft_revision',r.package_id,r.revision),`+sourceErasureSQL+`) IS NULL AND b.body_state='ACTIVE' THEN b.definition_json ELSE NULL END,CASE WHEN t.content_hash IS NOT NULL THEN t.erased_at ELSE coalesce(z.erased_at,coalesce(dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'world_draft_revision',r.package_id,r.revision),`+sourceErasureSQL+`),b.erased_at)END,CASE WHEN t.content_hash IS NOT NULL THEN 'owner_body_hash' WHEN z.package_id IS NOT NULL OR coalesce(dreamecho_content.generation_revision_erased_at(r.tenant_id,r.principal_id,r.region,'world_draft_revision',r.package_id,r.revision),`+sourceErasureSQL+`) IS NOT NULL THEN 'logical_revision' WHEN b.body_state='ERASED' THEN 'owner_body_hash' ELSE '' END FROM dreamecho_content.draft_revisions r JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.draft_suppressions t USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.draft_revision_suppressions z ON z.tenant_id=r.tenant_id AND z.principal_id=r.principal_id AND z.region=r.region AND z.package_id=r.package_id AND z.revision=r.revision WHERE r.tenant_id=$1 AND r.principal_id=$2 AND r.region=$3 AND r.package_id=$4 AND r.revision=$5`, args(s, id, revision)...).Scan(&r.Metadata.PackageID, &r.Metadata.DraftID, &r.Metadata.Revision, &r.Metadata.ContentHash, &r.Metadata.ETag, &r.Metadata.Locale, &body, &erased, &r.ErasureScope)
	if e != nil {
		return domain.RevisionSnapshot{}, classify(e)
	}
	if r.Metadata.Validate() != nil {
		return domain.RevisionSnapshot{}, domain.ErrInvalid
	}
	if body != nil && erased == nil && r.ErasureScope == "" {
		r.Availability = domain.Available
		r.DefinitionJSON = []byte(*body)
	} else if body == nil && erased != nil && (r.ErasureScope == domain.ErasureLogicalRevision || r.ErasureScope == domain.ErasureOwnerBodyHash) {
		r.Availability = domain.Erased
		r.ErasedAt = *erased
	} else {
		return domain.RevisionSnapshot{}, domain.ErrInvalid
	}
	return r, nil
}
func (st *Store) UpdateDraft(ctx context.Context, s domain.Scope, p domain.PersistUpdate) (domain.Update, error) {
	if e := p.Command.Validate(); e != nil {
		return domain.Update{}, e
	}
	if !domain.ValidHash(p.Decoded.ContentHash) || !domain.ValidHash(p.Decoded.RequestFingerprint) || len(p.Decoded.DefinitionJSON) < 2 || len(p.Decoded.DefinitionJSON) > domain.MaxCanonicalDefinitionBytes {
		return domain.Update{}, domain.ErrInvalid
	}
	if e := st.LockUpdateKey(ctx, s, p.Command.IdempotencyKey); e != nil {
		return domain.Update{}, e
	}
	original, e := st.InspectUpdate(ctx, s, p.Command.PackageID, p.Command.IdempotencyKey, p.Decoded.RequestFingerprint)
	if e == nil {
		return original, nil
	}
	if !errors.Is(e, domain.ErrNotFound) {
		return domain.Update{}, e
	}
	tx, _ := platform.Session(ctx)
	var locked uint64
	if e = tx.QueryRow(ctx, `SELECT head_revision FROM dreamecho_content.draft_heads WHERE `+ownerWhere+` AND package_id=$4 FOR UPDATE`, args(s, p.Command.PackageID)...).Scan(&locked); e != nil {
		return domain.Update{}, classify(e)
	}
	head, e := st.GetHead(ctx, s, p.Command.PackageID)
	if e != nil {
		return domain.Update{}, e
	}
	var predecessorSuppressed bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions WHERE `+ownerWhere+` AND package_id=$4 AND revision=$5)`, args(s, p.Command.PackageID, head.Metadata.Revision)...).Scan(&predecessorSuppressed); e != nil {
		return domain.Update{}, e
	}
	if predecessorSuppressed {
		return domain.Update{}, domain.ErrSuppressed
	}
	previous := head.Metadata
	if previous.ETag != p.Command.IfMatch {
		return domain.Update{}, domain.ErrETagConflict
	}
	nextRevision, e := domain.NextRevision(previous.Revision)
	if e != nil {
		return domain.Update{}, e
	}
	var admitted bool
	e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions WHERE `+ownerWhere+` AND content_hash=$4) AND coalesce((SELECT body_state='ACTIVE' FROM dreamecho_content.private_definition_bodies WHERE `+ownerWhere+` AND content_hash=$4),true)`, args(s, p.Decoded.ContentHash)...).Scan(&admitted)
	if e != nil {
		return domain.Update{}, e
	}
	if !admitted {
		return domain.Update{}, domain.ErrSuppressed
	}
	m := domain.RevisionMetadata{PackageID: previous.PackageID, DraftID: previous.DraftID, Revision: nextRevision, ContentHash: p.Decoded.ContentHash, Locale: p.Decoded.Locale}
	m.ETag = domain.RevisionETag(m)
	if m.Validate() != nil {
		return domain.Update{}, domain.ErrInvalid
	}
	if e = st.stageWorldSource(ctx, s, p.Decoded, m.PackageID, m.DraftID, m.Revision, p.Command.OperationID); e != nil {
		return domain.Update{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json)VALUES($1,$2,$3,$4,$5) ON CONFLICT(tenant_id,principal_id,region,content_hash)DO NOTHING`, args(s, m.ContentHash, string(p.Decoded.DefinitionJSON))...)
	if e != nil {
		return domain.Update{}, classify(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_revisions(tenant_id,principal_id,region,package_id,draft_id,revision,operation_id,operation_kind,content_hash,etag,locale)VALUES($1,$2,$3,$4,$5,$6,$7,'package.update',$8,$9,$10)`, args(s, m.PackageID, m.DraftID, m.Revision, p.Command.OperationID, m.ContentHash, m.ETag, m.Locale)...)
	if e != nil {
		return domain.Update{}, classify(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_update_receipts(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,package_id,draft_id,previous_revision,previous_content_hash,previous_etag,previous_locale,revision,content_hash,etag,locale,accepted_session_epoch,accepted_authorization_version)VALUES($1,$2,$3,$4,'package.update',$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`, args(s, p.Command.OperationID, p.Command.IdempotencyKey, p.Decoded.RequestFingerprint, m.PackageID, m.DraftID, previous.Revision, previous.ContentHash, previous.ETag, previous.Locale, m.Revision, m.ContentHash, m.ETag, m.Locale, p.Command.SessionEpoch, p.Command.AuthorizationVersion)...)
	if e != nil {
		return domain.Update{}, classify(e)
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_content.draft_heads SET head_revision=$7,head_operation_id=$8 WHERE `+ownerWhere+` AND package_id=$4 AND head_revision=$5 AND head_operation_id=$6`, args(s, m.PackageID, previous.Revision, head.HeadOperationID, m.Revision, p.Command.OperationID)...)
	if e != nil {
		return domain.Update{}, classify(e)
	}
	if tag.RowsAffected() != 1 {
		return domain.Update{}, domain.ErrETagConflict
	}
	result, e := st.InspectUpdate(ctx, s, m.PackageID, p.Command.IdempotencyKey, p.Decoded.RequestFingerprint)
	result.Replayed = false
	return result, e
}
func (st *Store) EraseRevision(ctx context.Context, s domain.Scope, c domain.RevisionErasureCommand) (domain.ErasureResult, error) {
	if !domain.TypedID(c.PackageID, "package") || !domain.TypedID(c.ErasureID, "erasure") || c.Revision < 1 || c.Revision > domain.MaxRevision {
		return domain.ErasureResult{}, domain.ErrInvalid
	}
	if e := lockOwner(ctx, s); e != nil {
		return domain.ErasureResult{}, e
	}
	r, e := st.ReadRevision(ctx, s, c.PackageID, c.Revision)
	if e != nil {
		return domain.ErasureResult{}, e
	}
	tx, _ := platform.Session(ctx)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_suppressions(tenant_id,principal_id,region,content_hash,erasure_id)VALUES($1,$2,$3,$4,$5)ON CONFLICT(tenant_id,principal_id,region,content_hash)DO NOTHING`, args(s, r.Metadata.ContentHash, c.ErasureID)...)
	if e != nil {
		return domain.ErasureResult{}, classify(e)
	}
	var result domain.ErasureResult
	e = tx.QueryRow(ctx, `SELECT erasure_id,content_hash,erased_at FROM dreamecho_content.draft_suppressions WHERE `+ownerWhere+` AND content_hash=$4`, args(s, r.Metadata.ContentHash)...).Scan(&result.ErasureID, &result.ContentHash, &result.ErasedAt)
	return result, classify(e)
}
