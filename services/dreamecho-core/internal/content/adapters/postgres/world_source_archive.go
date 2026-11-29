package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"time"
)

var _ ports.WorldSourceArchiveStore = (*Store)(nil)

// Called only on the fresh create/update branch after original lookup and CAS.
// Its deferred full-owner revision FK forces the original document and saved
// revision/receipt to commit together; it never commits its caller's UOW.
func (st *Store) stageWorldSource(ctx context.Context, s domain.Scope, d domain.DecodedCreate, pkg, draft string, revision uint64, operation string) error {
	if d.WorldSourceArchive == nil {
		return nil
	}
	i := d.WorldSourceArchive
	if i.Validate() != nil {
		return domain.ErrInvalid
	}
	tx, e := executor(ctx, s)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.world_source_archives(tenant_id,principal_id,region,archive_id,format,payload_sha256,payload_utf8_bytes,payload_json,source_id,source_revision,package_id,draft_id,revision,operation_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, args(s, i.ArchiveID, i.Format, i.PayloadSHA256, len(i.PayloadJSON), i.PayloadJSON, i.SourceReference.SourceID, i.SourceReference.SourceRevision, pkg, draft, revision, operation)...)
	return classify(e)
}

func (st *Store) ReadWorldSourceArchive(ctx context.Context, s domain.Scope, q domain.WorldSourceArchiveQuery) (domain.WorldSourceArchiveSnapshot, error) {
	var out domain.WorldSourceArchiveSnapshot
	if q.Validate() != nil {
		return out, domain.ErrInvalid
	}
	snapshot, e := st.ReadRevision(ctx, s, q.PackageID, q.Revision)
	if e != nil {
		return out, e
	}
	if snapshot.Metadata.DraftID != q.DraftID || snapshot.Metadata.ContentHash != q.ContentHash {
		return out, domain.ErrNotFound
	}
	tx, e := executor(ctx, s)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_content.require_world_source_author($1,$2,$3)`, args(s)...); e != nil {
		return out, e
	}
	var has bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_content.world_source_revision_bindings WHERE `+ownerWhere+` AND package_id=$4 AND draft_id=$5 AND revision=$6 AND content_hash=$7)`, args(s, q.PackageID, q.DraftID, q.Revision, q.ContentHash)...).Scan(&has); e != nil {
		return out, e
	}
	if !has {
		if snapshot.Availability != domain.Available {
			return out, domain.ErrSuppressed
		}
		out.Availability = "none"
		return out, nil
	}
	var m domain.WorldSourceArchiveMetadata
	var body *string
	var erased *time.Time
	e = tx.QueryRow(ctx, `SELECT a.archive_id,a.format,a.payload_sha256,a.payload_utf8_bytes,a.source_id,a.source_revision,a.created_at,a.payload_json,a.erased_at FROM dreamecho_content.world_source_revision_bindings b JOIN dreamecho_content.world_source_archives a USING(tenant_id,principal_id,region,archive_id,payload_sha256) WHERE b.tenant_id=$1 AND b.principal_id=$2 AND b.region=$3 AND b.package_id=$4 AND b.draft_id=$5 AND b.revision=$6 AND b.content_hash=$7`, args(s, q.PackageID, q.DraftID, q.Revision, q.ContentHash)...).Scan(&m.ArchiveID, &m.Format, &m.PayloadSHA256, &m.PayloadUTF8Bytes, &m.SourceReference.SourceID, &m.SourceReference.SourceRevision, &m.CreatedAt, &body, &erased)
	if e != nil {
		return out, classify(e)
	}
	m.CreatedAt = m.CreatedAt.UTC()
	out.Metadata = &m
	if erased != nil {
		out.Availability = "unavailable"
		out.Reason = "source_erased"
		out.UnavailableAt = erased.UTC()
		return out, nil
	}
	if snapshot.Availability != domain.Available {
		out.Availability = "unavailable"
		out.Reason = "world_erased"
		out.UnavailableAt = snapshot.ErasedAt
		return out, nil
	}
	if body == nil || domain.WorldSourceRawHash(*body) != m.PayloadSHA256 || uint64(len(*body)) != m.PayloadUTF8Bytes {
		return out, domain.ErrInvalid
	}
	out.Availability = "available"
	out.PayloadJSON = *body
	return out, nil
}

func (st *Store) EraseWorldSourceArchive(ctx context.Context, s domain.Scope, c domain.WorldSourceArchiveErasureCommand) (domain.WorldSourceArchiveErasure, error) {
	var out domain.WorldSourceArchiveErasure
	if !domain.TypedID(c.ArchiveID, "worldsource") || !domain.TypedID(c.ErasureID, "erasure") || !domain.ValidHash(c.PayloadSHA256) {
		return out, domain.ErrInvalid
	}
	if e := lockOwner(ctx, s); e != nil {
		return out, e
	}
	tx, e := executor(ctx, s)
	if e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_content.require_world_source_author($1,$2,$3)`, args(s)...)
	if e != nil {
		return out, e
	}
	var hash string
	e = tx.QueryRow(ctx, `SELECT payload_sha256 FROM dreamecho_content.world_source_archives WHERE `+ownerWhere+` AND archive_id=$4`, args(s, c.ArchiveID)...).Scan(&hash)
	if e != nil {
		return out, classify(e)
	}
	if hash != c.PayloadSHA256 {
		return out, domain.ErrConflict
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.world_source_erasures(tenant_id,principal_id,region,archive_id,payload_sha256,erasure_id)VALUES($1,$2,$3,$4,$5,$6)ON CONFLICT(tenant_id,principal_id,region,archive_id)DO NOTHING`, args(s, c.ArchiveID, c.PayloadSHA256, c.ErasureID)...)
	if e != nil {
		return out, classify(e)
	}
	e = tx.QueryRow(ctx, `SELECT archive_id,payload_sha256,erasure_id,erased_at FROM dreamecho_content.world_source_erasures WHERE `+ownerWhere+` AND archive_id=$4`, args(s, c.ArchiveID)...).Scan(&out.ArchiveID, &out.PayloadSHA256, &out.ErasureID, &out.ErasedAt)
	out.ErasedAt = out.ErasedAt.UTC()
	return out, classify(e)
}

// Historical databases without 0049 keep their old reads unchanged. The SQL
// fragment is selected from two constants, never from caller-provided text.
func worldSourceErasureSQL(ctx context.Context, s domain.Scope, alias string) (string, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return "", e
	}
	var installed bool
	if e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_content.world_source_revision_erased_at(text,text,text,text,bigint)')IS NOT NULL`).Scan(&installed); e != nil {
		return "", e
	}
	if !installed {
		return "NULL::timestamptz", nil
	}
	if alias != "r" && alias != "s" {
		return "", domain.ErrInvalid
	}
	return "dreamecho_content.world_source_revision_erased_at(" + alias + ".tenant_id," + alias + ".principal_id," + alias + ".region," + alias + ".package_id," + alias + ".revision)", nil
}
