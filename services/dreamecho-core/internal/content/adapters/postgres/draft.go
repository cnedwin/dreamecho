// Package postgres persists private content only inside the caller's Core UOW.
package postgres

import (
	"context"
	"errors"
	"time"

	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Store struct{}

func NewStore() *Store { return &Store{} }

var _ ports.Store = (*Store)(nil)

const ownerWhere = "tenant_id=$1 AND principal_id=$2 AND region=$3"

func args(s domain.Scope, extra ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region}, extra...)
}
func classify(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23514" && p.ConstraintName == "draft_character_reference_invalid" {
		return domain.ErrInvalid
	}
	if errors.As(err, &p) && p.Code == "23505" {
		return domain.ErrConflict
	}
	return err
}
func executor(ctx context.Context, s domain.Scope) (platform.Executor, error) {
	if s.Validate() != nil {
		return nil, domain.ErrInvalid
	}
	return platform.Session(ctx)
}
func lockOwner(ctx context.Context, s domain.Scope) error {
	tx, e := executor(ctx, s)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_content.lock_private_draft_owner($1,$2,$3)`, args(s)...)
	return e
}
func lockRead(ctx context.Context, s domain.Scope) error {
	tx, e := executor(ctx, s)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.content.owner.v1',$1::text,$2::text,$3::text)::text,0))`, args(s)...)
	return e
}

// All content writes acquire this owner barrier before their original key. It
// serializes one body erasure with every new-key/new-package reference to it.
func (*Store) LockCreationKey(ctx context.Context, s domain.Scope, key string) error {
	if !domain.ValidKey(key) {
		return domain.ErrInvalid
	}
	if e := lockOwner(ctx, s); e != nil {
		return e
	}
	tx, _ := platform.Session(ctx)
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.content.package.create.v1',$1::text,$2::text,$3::text,$4::text)::text,0))`, args(s, key)...)
	return e
}
func (st *Store) InspectCreation(ctx context.Context, s domain.Scope, key, fp string) (domain.Creation, error) {
	if !domain.ValidKey(key) || !domain.ValidHash(fp) {
		return domain.Creation{}, domain.ErrInvalid
	}
	if _, e := executor(ctx, s); e != nil {
		return domain.Creation{}, e
	}
	tx, _ := platform.Session(ctx)
	var receipt domain.CreationReceipt
	e := tx.QueryRow(ctx, `SELECT operation_id,idempotency_key,request_fingerprint,package_id,draft_id,revision,content_hash,etag,locale,created_at FROM dreamecho_content.package_creation_receipts WHERE `+ownerWhere+` AND operation_kind='package.create' AND idempotency_key=$4`, args(s, key)...).Scan(&receipt.OperationID, &receipt.IdempotencyKey, &receipt.RequestFingerprint, &receipt.Metadata.PackageID, &receipt.Metadata.DraftID, &receipt.Metadata.Revision, &receipt.Metadata.ContentHash, &receipt.Metadata.ETag, &receipt.Metadata.Locale, &receipt.CreatedAt)
	if e != nil {
		return domain.Creation{}, classify(e)
	}
	if receipt.RequestFingerprint != fp {
		return domain.Creation{}, domain.ErrConflict
	}
	snapshot, e := st.GetSnapshot(ctx, s, receipt.Metadata.PackageID)
	if e != nil {
		return domain.Creation{}, e
	}
	if snapshot.Metadata != receipt.Metadata {
		return domain.Creation{}, domain.ErrInvalid
	}
	return domain.Creation{Receipt: receipt, Snapshot: snapshot, Replayed: true}, nil
}
func (st *Store) CreateSnapshot(ctx context.Context, s domain.Scope, p domain.PersistCreation) (domain.Creation, error) {
	if p.Command.Validate() != nil || p.Metadata.Validate() != nil || p.Metadata.PackageID != p.Command.PackageID || p.Metadata.DraftID != p.Command.DraftID || p.Metadata.ContentHash != p.Decoded.ContentHash || p.Metadata.Locale != p.Decoded.Locale || !domain.ValidHash(p.Decoded.RequestFingerprint) || len(p.Decoded.DefinitionJSON) < 2 || len(p.Decoded.DefinitionJSON) > domain.MaxCanonicalDefinitionBytes {
		return domain.Creation{}, domain.ErrInvalid
	}
	if e := st.LockCreationKey(ctx, s, p.Command.IdempotencyKey); e != nil {
		return domain.Creation{}, e
	}
	original, e := st.InspectCreation(ctx, s, p.Command.IdempotencyKey, p.Decoded.RequestFingerprint)
	if e == nil {
		return original, nil
	}
	if !errors.Is(e, domain.ErrNotFound) {
		return domain.Creation{}, e
	}
	tx, _ := platform.Session(ctx)
	if e = st.stageWorldSource(ctx, s, p.Decoded, p.Metadata.PackageID, p.Metadata.DraftID, 1, p.Command.OperationID); e != nil {
		return domain.Creation{}, e
	}
	var admitted bool
	e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions WHERE `+ownerWhere+` AND content_hash=$4) AND coalesce((SELECT body_state='ACTIVE' FROM dreamecho_content.private_definition_bodies WHERE `+ownerWhere+` AND content_hash=$4),true)`, args(s, p.Metadata.ContentHash)...).Scan(&admitted)
	if e != nil {
		return domain.Creation{}, e
	}
	if !admitted {
		return domain.Creation{}, domain.ErrSuppressed
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json) VALUES($1,$2,$3,$4,$5) ON CONFLICT(tenant_id,principal_id,region,content_hash) DO NOTHING`, args(s, p.Metadata.ContentHash, string(p.Decoded.DefinitionJSON))...)
	if e != nil {
		return domain.Creation{}, classify(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.packages(tenant_id,principal_id,region,package_id,revision,content_hash) VALUES($1,$2,$3,$4,1,$5)`, args(s, p.Metadata.PackageID, p.Metadata.ContentHash)...)
	if e != nil {
		return domain.Creation{}, classify(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id,draft_id,operation_id,revision,content_hash,etag,locale) VALUES($1,$2,$3,$4,$5,$6,1,$7,$8,$9)`, args(s, p.Metadata.PackageID, p.Metadata.DraftID, p.Command.OperationID, p.Metadata.ContentHash, p.Metadata.ETag, p.Metadata.Locale)...)
	if e != nil {
		return domain.Creation{}, classify(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.package_creation_receipts(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,package_id,draft_id,revision,content_hash,etag,locale,accepted_session_epoch,accepted_authorization_version) VALUES($1,$2,$3,$4,'package.create',$5,$6,$7,$8,1,$9,$10,$11,$12,$13)`, args(s, p.Command.OperationID, p.Command.IdempotencyKey, p.Decoded.RequestFingerprint, p.Metadata.PackageID, p.Metadata.DraftID, p.Metadata.ContentHash, p.Metadata.ETag, p.Metadata.Locale, p.Command.SessionEpoch, p.Command.AuthorizationVersion)...)
	if e != nil {
		return domain.Creation{}, classify(e)
	}
	result, e := st.InspectCreation(ctx, s, p.Command.IdempotencyKey, p.Decoded.RequestFingerprint)
	result.Replayed = false
	return result, e
}
func (*Store) GetSnapshot(ctx context.Context, s domain.Scope, id string) (domain.Snapshot, error) {
	if !domain.TypedID(id, "package") {
		return domain.Snapshot{}, domain.ErrInvalid
	}
	if e := lockRead(ctx, s); e != nil {
		return domain.Snapshot{}, e
	}
	tx, _ := platform.Session(ctx)
	var result domain.Snapshot
	sourceErasureSQL, e := worldSourceErasureSQL(ctx, s, "s")
	if e != nil {
		return domain.Snapshot{}, e
	}
	var body *string
	var erased *time.Time
	e = tx.QueryRow(ctx, `SELECT s.package_id,s.draft_id,s.revision,s.content_hash,s.etag,s.locale,CASE WHEN t.content_hash IS NULL AND z.package_id IS NULL AND coalesce(dreamecho_content.generation_revision_erased_at(s.tenant_id,s.principal_id,s.region,'world_draft_revision',s.package_id,s.revision),`+sourceErasureSQL+`) IS NULL AND b.body_state='ACTIVE' THEN b.definition_json ELSE NULL END,CASE WHEN t.content_hash IS NOT NULL THEN t.erased_at ELSE coalesce(z.erased_at,coalesce(dreamecho_content.generation_revision_erased_at(s.tenant_id,s.principal_id,s.region,'world_draft_revision',s.package_id,s.revision),`+sourceErasureSQL+`),b.erased_at)END,CASE WHEN t.content_hash IS NOT NULL THEN 'owner_body_hash' WHEN z.package_id IS NOT NULL OR coalesce(dreamecho_content.generation_revision_erased_at(s.tenant_id,s.principal_id,s.region,'world_draft_revision',s.package_id,s.revision),`+sourceErasureSQL+`) IS NOT NULL THEN 'logical_revision' WHEN b.body_state='ERASED' THEN 'owner_body_hash' ELSE '' END FROM dreamecho_content.private_draft_snapshots s JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.draft_suppressions t USING(tenant_id,principal_id,region,content_hash) LEFT JOIN dreamecho_content.draft_revision_suppressions z ON z.tenant_id=s.tenant_id AND z.principal_id=s.principal_id AND z.region=s.region AND z.package_id=s.package_id AND z.revision=s.revision WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.package_id=$4`, args(s, id)...).Scan(&result.Metadata.PackageID, &result.Metadata.DraftID, &result.Metadata.Revision, &result.Metadata.ContentHash, &result.Metadata.ETag, &result.Metadata.Locale, &body, &erased, &result.ErasureScope)
	if e != nil {
		return domain.Snapshot{}, classify(e)
	}
	if result.Metadata.Validate() != nil {
		return domain.Snapshot{}, domain.ErrInvalid
	}
	if body != nil && erased == nil && result.ErasureScope == "" {
		result.Availability = domain.Available
		result.DefinitionJSON = []byte(*body)
	} else if body == nil && erased != nil && (result.ErasureScope == domain.ErasureLogicalRevision || result.ErasureScope == domain.ErasureOwnerBodyHash) {
		result.Availability = domain.Erased
		result.ErasedAt = *erased
	} else {
		return domain.Snapshot{}, domain.ErrInvalid
	}
	return result, nil
}
func (st *Store) EraseSnapshot(ctx context.Context, s domain.Scope, c domain.ErasureCommand) (domain.ErasureResult, error) {
	if !domain.TypedID(c.PackageID, "package") || !domain.TypedID(c.ErasureID, "erasure") {
		return domain.ErasureResult{}, domain.ErrInvalid
	}
	if e := lockOwner(ctx, s); e != nil {
		return domain.ErasureResult{}, e
	}
	snapshot, e := st.GetSnapshot(ctx, s, c.PackageID)
	if e != nil {
		return domain.ErasureResult{}, e
	}
	tx, _ := platform.Session(ctx)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_suppressions(tenant_id,principal_id,region,content_hash,erasure_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT(tenant_id,principal_id,region,content_hash) DO NOTHING`, args(s, snapshot.Metadata.ContentHash, c.ErasureID)...)
	if e != nil {
		return domain.ErasureResult{}, classify(e)
	}
	var result domain.ErasureResult
	e = tx.QueryRow(ctx, `SELECT erasure_id,content_hash,erased_at FROM dreamecho_content.draft_suppressions WHERE `+ownerWhere+` AND content_hash=$4`, args(s, snapshot.Metadata.ContentHash)...).Scan(&result.ErasureID, &result.ContentHash, &result.ErasedAt)
	return result, classify(e)
}
