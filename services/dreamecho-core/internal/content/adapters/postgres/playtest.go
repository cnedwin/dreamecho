package postgres

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"time"
)

var _ ports.PlaytestStore = (*Store)(nil)

func playtestError(e error) error {
	var p *pgconn.PgError
	if errors.As(e, &p) {
		switch p.ConstraintName {
		case "private_playtest_unavailable":
			return errors.Join(domain.ErrPlaytestUnavailable, e)
		case "private_playtest_budget":
			limits := map[string]domain.PlaytestBudgetError{"Complete ancestor budget exhausted": {Limit: "content_ancestors", Max: 16}, "Revision grant budget exhausted": {Limit: "revision_grants", Max: 8}, "World owner/body grant budget exhausted": {Limit: "world_owner_hash_grants", Max: 32}, "Character owner/body grant budget exhausted": {Limit: "character_owner_hash_grants", Max: 32}}
			if value, ok := limits[p.Message]; ok {
				return errors.Join(value, e)
			}
			return errors.Join(domain.ErrPlaytestBudget, e)
		case "private_playtest_invalid":
			return errors.Join(domain.ErrInvalid, e)
		}
	}
	v := classify(e)
	if v != e {
		return errors.Join(v, e)
	}
	return e
}
func (*Store) PlaytestTransactionIdentity(ctx context.Context) (any, error) {
	return platform.Session(ctx)
}
func (*Store) PlaytestDatabaseNow(ctx context.Context) (time.Time, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return time.Time{}, e
	}
	var now time.Time
	e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC(), e
}
func (*Store) LockPlaytestGrantKey(ctx context.Context, s domain.Scope, key string) error {
	if s.Validate() != nil || !domain.ValidKey(key) {
		return domain.ErrInvalid
	}
	if e := lockOwner(ctx, s); e != nil {
		return e
	}
	tx, _ := platform.Session(ctx)
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.content.playtest.original.v1',$1::text,$2::text,$3::text,$4::text)::text,0))`, args(s, key)...)
	return e
}
func (*Store) InspectPlaytestGrantOperation(ctx context.Context, s domain.Scope, kind, target, key, fp string) (domain.PlaytestGrantReceipt, error) {
	if s.Validate() != nil || !domain.ValidKey(key) || !domain.ValidHash(fp) || (kind != domain.PlaytestGrantCreate && kind != domain.PlaytestGrantRevoke) {
		return domain.PlaytestGrantReceipt{}, domain.ErrInvalid
	}
	tx, e := executor(ctx, s)
	if e != nil {
		return domain.PlaytestGrantReceipt{}, e
	}
	var r domain.PlaytestGrantReceipt
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT operation_id,operation_kind,target_id,idempotency_key,request_fingerprint,coalesce(if_match,''),grant_metadata,grant_revision,etag,created_at FROM dreamecho_content.private_playtest_operation_receipts WHERE `+ownerWhere+` AND idempotency_key=$4`, args(s, key)...).Scan(&r.OperationID, &r.OperationType, &r.TargetID, &r.IdempotencyKey, &r.RequestFingerprint, &r.IfMatch, &raw, &r.GrantRevision, &r.ETag, &r.CreatedAt)
	if e != nil {
		return domain.PlaytestGrantReceipt{}, playtestError(e)
	}
	r.CreatedAt = r.CreatedAt.UTC()
	if r.OperationType != kind || r.TargetID != target || r.RequestFingerprint != fp {
		return domain.PlaytestGrantReceipt{}, domain.ErrConflict
	}
	if json.Unmarshal(raw, &r.Metadata) != nil || r.Metadata.Validate() != nil || !domain.ValidPlaytestGrantETag(r.ETag) {
		return domain.PlaytestGrantReceipt{}, domain.ErrInvalid
	}
	return r, nil
}
func lockPlaytestWitnesses(ctx context.Context, s domain.Scope) error {
	tx, e := executor(ctx, s)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `SELECT dreamecho_identity.lock_playtest_read_scope($1,$2,$3)`, args(s)...); e != nil {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT w.principal_id FROM dreamecho_identity.playtest_participant_witnesses w JOIN dreamecho_identity.playtest_pair_assignments p USING(tenant_id,region,author_principal_id,viewer_principal_id) WHERE p.tenant_id=$1 AND p.region=$3 AND (p.author_principal_id=$2 OR p.viewer_principal_id=$2) AND p.core_login=session_user ORDER BY w.principal_id FOR SHARE OF w`, args(s)...)
	if e != nil {
		return e
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if n != 2 {
		return domain.ErrPlaytestUnavailable
	}
	return nil
}
func insertPlaytestReceipt(ctx context.Context, s domain.Scope, r domain.PlaytestGrantReceipt) error {
	tx, e := executor(ctx, s)
	if e != nil {
		return e
	}
	raw, e := json.Marshal(r.Metadata)
	if e != nil {
		return e
	}
	var tag any
	if r.IfMatch != "" {
		tag = r.IfMatch
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.private_playtest_operation_receipts(tenant_id,principal_id,region,operation_id,operation_kind,target_id,idempotency_key,request_fingerprint,if_match,grant_id,grant_metadata,grant_revision,etag,created_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, args(s, r.OperationID, r.OperationType, r.TargetID, r.IdempotencyKey, r.RequestFingerprint, tag, r.Metadata.GrantID, raw, r.GrantRevision, r.ETag, r.CreatedAt)...)
	return playtestError(e)
}
func (st *Store) CreatePlaytestGrant(ctx context.Context, s domain.Scope, p domain.PersistPlaytestGrant) (domain.PlaytestGrantWrite, error) {
	c, m, b := p.Command, p.Metadata, p.Command.Binding
	if s.Validate() != nil || m.Validate() != nil || b.Validate() != nil || b.Pairing.TenantID != s.TenantID || b.Pairing.Region != s.Region || b.Pairing.IssuerPrincipalID != s.PrincipalID {
		return domain.PlaytestGrantWrite{}, fmt.Errorf("persist metadata validation: %w", domain.ErrInvalid)
	}
	if e := lockPlaytestWitnesses(ctx, s); e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	if e := st.LockPlaytestGrantKey(ctx, s, c.IdempotencyKey); e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	original, e := st.InspectPlaytestGrantOperation(ctx, s, p.Decoded.OperationType, p.Decoded.TargetID, c.IdempotencyKey, p.Decoded.RequestFingerprint)
	if e == nil {
		return domain.PlaytestGrantWrite{Receipt: original, Replayed: true}, nil
	}
	if !errors.Is(e, domain.ErrNotFound) {
		return domain.PlaytestGrantWrite{}, e
	}
	tx, _ := platform.Session(ctx)
	raw, e := json.Marshal(m)
	if e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	v, rev := m.Version, m.Version.ContentRevision
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.private_playtest_grants(tenant_id,principal_id,region,grant_id,viewer_principal_id,package_id,draft_id,revision,content_hash,source_etag,locale,world_version_id,compiler_policy,projection_hash,cast_hash,capability_hash,content_version,viewer_binding_hash,pairing_configuration_hash,core_login,issuer_membership_id,viewer_membership_id,issuer_control_revision,viewer_control_revision,issuer_session_epoch,viewer_session_epoch,issuer_authorization_version,viewer_authorization_version,issuer_authority_generation,viewer_authority_generation,grant_metadata,grant_etag,projection_json,create_operation_id,created_at,expires_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36)`, args(s, m.GrantID, b.Pairing.ViewerPrincipalID, rev.PackageID, rev.DraftID, rev.Revision, rev.ContentHash, rev.ETag, rev.Locale, v.WorldVersionID, v.CompilerPolicy, v.ProjectionHash, v.CastHash, v.CapabilityHash, v.ContentVersion, m.ViewerBindingHash, b.Pairing.PairingConfigurationHash, b.Pairing.CoreLogin, b.Pairing.IssuerMembershipID, b.Pairing.ViewerMembershipID, b.Issuer.ControlRevision, b.Viewer.ControlRevision, b.Issuer.SessionEpoch, b.Viewer.SessionEpoch, b.Issuer.AuthorizationVersion, b.Viewer.AuthorizationVersion, b.Issuer.AuthorityGeneration, b.Viewer.AuthorityGeneration, raw, p.ETag, string(p.Projection.JSON), c.OperationID, m.CreatedAt, m.ExpiresAt)...)
	if e != nil {
		var pe *pgconn.PgError
		if errors.As(e, &pe) {
			return domain.PlaytestGrantWrite{}, fmt.Errorf("insert grant %s/%s: %w", pe.Message, pe.ConstraintName, playtestError(e))
		}
		return domain.PlaytestGrantWrite{}, fmt.Errorf("insert grant: %w", playtestError(e))
	}
	r := domain.PlaytestGrantReceipt{OperationID: c.OperationID, OperationType: domain.PlaytestGrantCreate, TargetID: c.PackageID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: p.Decoded.RequestFingerprint, Metadata: m, GrantRevision: 1, ETag: p.ETag, CreatedAt: m.CreatedAt}
	if e = insertPlaytestReceipt(ctx, s, r); e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	if e = checkPlaytestActive(ctx, s, b.Pairing.IssuerPrincipalID, m.GrantID, b.Pairing.ViewerPrincipalID); e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	return domain.PlaytestGrantWrite{Receipt: r}, nil
}

type playtestRecord struct {
	owner      domain.PlaytestContentOwner
	binding    domain.PlaytestViewerBinding
	meta       domain.PlaytestGrantMetadata
	etag       string
	projection *string
	revision   uint64
}

func loadPlaytest(ctx context.Context, s domain.Scope, id, lock string) (playtestRecord, error) {
	tx, e := executor(ctx, s)
	if e != nil {
		return playtestRecord{}, e
	}
	var r playtestRecord
	var raw []byte
	p := &r.binding.Pairing
	i, v := &r.binding.Issuer, &r.binding.Viewer
	e = tx.QueryRow(ctx, `SELECT g.principal_id,g.viewer_principal_id,g.pairing_configuration_hash,g.core_login::text,g.issuer_membership_id,g.viewer_membership_id,g.issuer_control_revision,g.viewer_control_revision,g.issuer_session_epoch,g.viewer_session_epoch,g.issuer_authorization_version,g.viewer_authorization_version,g.issuer_authority_generation,g.viewer_authority_generation,g.grant_metadata,g.grant_etag,g.projection_json,CASE WHEN z.public_grant_revision=2 THEN 2 ELSE 1 END,coalesce(z.public_etag,g.grant_etag) FROM dreamecho_content.private_playtest_grants g LEFT JOIN dreamecho_content.private_playtest_revocations z ON z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.grant_id=g.grant_id AND z.kind='explicit_revocation' WHERE g.tenant_id=$1 AND (g.principal_id=$2 OR g.viewer_principal_id=$2) AND g.region=$3 AND g.grant_id=$4 `+lock, args(s, id)...).Scan(&p.IssuerPrincipalID, &p.ViewerPrincipalID, &p.PairingConfigurationHash, &p.CoreLogin, &p.IssuerMembershipID, &p.ViewerMembershipID, &i.ControlRevision, &v.ControlRevision, &i.SessionEpoch, &v.SessionEpoch, &i.AuthorizationVersion, &v.AuthorizationVersion, &i.AuthorityGeneration, &v.AuthorityGeneration, &raw, &r.etag, &r.projection, &r.revision, &r.etag)
	if e != nil {
		return playtestRecord{}, playtestError(e)
	}
	p.TenantID = s.TenantID
	p.Region = s.Region
	r.owner = domain.PlaytestContentOwner{TenantID: s.TenantID, PrincipalID: p.IssuerPrincipalID, Region: s.Region}
	if json.Unmarshal(raw, &r.meta) != nil || r.meta.Validate() != nil || r.binding.Validate() != nil || r.meta.GrantID != id {
		return playtestRecord{}, domain.ErrInvalid
	}
	return r, nil
}
func checkPlaytestActive(ctx context.Context, s domain.Scope, author, id, viewer string) error {
	tx, e := executor(ctx, s)
	if e != nil {
		return e
	}
	var ok bool
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.private_playtest_active($1,$2,$3,$4,$5)`, s.TenantID, author, s.Region, id, viewer).Scan(&ok)
	if e != nil {
		return e
	}
	if !ok {
		return domain.ErrPlaytestUnavailable
	}
	return nil
}
func (st *Store) RevokePlaytestGrant(ctx context.Context, s domain.Scope, p domain.PersistPlaytestRevoke, codec ports.PlaytestGrantHasher) (domain.PlaytestGrantWrite, error) {
	c := p.Command
	if e := st.LockPlaytestGrantKey(ctx, s, c.IdempotencyKey); e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	original, e := st.InspectPlaytestGrantOperation(ctx, s, p.Decoded.OperationType, p.Decoded.TargetID, c.IdempotencyKey, p.Decoded.RequestFingerprint)
	if e == nil {
		return domain.PlaytestGrantWrite{Receipt: original, Replayed: true}, nil
	}
	if !errors.Is(e, domain.ErrNotFound) {
		return domain.PlaytestGrantWrite{}, e
	}
	g, e := loadPlaytest(ctx, s, c.GrantID, "FOR UPDATE OF g")
	if e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	if g.owner.PrincipalID != s.PrincipalID {
		return domain.PlaytestGrantWrite{}, domain.ErrNotFound
	}
	if g.etag != c.IfMatch || g.revision != 1 {
		return domain.PlaytestGrantWrite{}, domain.ErrETagConflict
	}
	tag, e := codec.PlaytestGrantETag(g.owner, g.binding, g.meta, 2)
	if e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	now, e := st.PlaytestDatabaseNow(ctx)
	if e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	tx, _ := platform.Session(ctx)
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.private_playtest_revocations(tenant_id,principal_id,region,grant_id,kind,cause_scope,cause_id,operation_id,public_grant_revision,public_etag,created_at)VALUES($1,$2,$3,$4,'explicit_revocation','owner_requested',$5::text,$5::text,2,$6,$7)`, args(s, c.GrantID, c.OperationID, tag, now)...)
	if e != nil {
		return domain.PlaytestGrantWrite{}, playtestError(e)
	}
	r := domain.PlaytestGrantReceipt{OperationID: c.OperationID, OperationType: domain.PlaytestGrantRevoke, TargetID: c.GrantID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: p.Decoded.RequestFingerprint, IfMatch: c.IfMatch, Metadata: g.meta, GrantRevision: 2, ETag: tag, CreatedAt: now}
	if e = insertPlaytestReceipt(ctx, s, r); e != nil {
		return domain.PlaytestGrantWrite{}, e
	}
	return domain.PlaytestGrantWrite{Receipt: r}, nil
}
func (*Store) ReadPrivatePlaytestMetadata(ctx context.Context, s domain.Scope, id string, binding domain.PlaytestViewerBinding) (domain.PlaytestGrantView, error) {
	if s.Validate() != nil || !domain.TypedID(id, "playtestgrant") || binding.Validate() != nil {
		return domain.PlaytestGrantView{}, domain.ErrInvalid
	}
	if s.PrincipalID != binding.Pairing.ViewerPrincipalID && s.PrincipalID != binding.Pairing.IssuerPrincipalID {
		return domain.PlaytestGrantView{}, domain.ErrNotFound
	}
	if e := lockPlaytestWitnesses(ctx, s); e != nil {
		return domain.PlaytestGrantView{}, e
	}
	if e := checkPlaytestActive(ctx, s, binding.Pairing.IssuerPrincipalID, id, binding.Pairing.ViewerPrincipalID); e != nil {
		return domain.PlaytestGrantView{}, e
	}
	g, e := loadPlaytest(ctx, s, id, "FOR SHARE OF g")
	if e != nil {
		if errors.Is(e, domain.ErrNotFound) {
			return domain.PlaytestGrantView{}, domain.ErrPlaytestUnavailable
		}
		return domain.PlaytestGrantView{}, e
	}
	if g.binding != binding {
		return domain.PlaytestGrantView{}, domain.ErrPlaytestUnavailable
	}
	if e = checkPlaytestActive(ctx, s, g.owner.PrincipalID, id, binding.Pairing.ViewerPrincipalID); e != nil {
		return domain.PlaytestGrantView{}, e
	}
	return domain.PlaytestGrantView{Metadata: g.meta, GrantRevision: g.revision, ETag: g.etag}, nil
}
func (st *Store) ReadPrivatePlaytestProjection(ctx context.Context, s domain.Scope, id string, binding domain.PlaytestViewerBinding) (domain.PlaytestAdmittedProjection, error) {
	view, e := st.ReadPrivatePlaytestMetadata(ctx, s, id, binding)
	if e != nil {
		return domain.PlaytestAdmittedProjection{}, e
	}
	g, e := loadPlaytest(ctx, s, id, "FOR SHARE OF g")
	if e != nil {
		return domain.PlaytestAdmittedProjection{}, e
	}
	if g.projection == nil {
		return domain.PlaytestAdmittedProjection{}, domain.ErrPlaytestUnavailable
	}
	var body struct {
		Scene                     struct{ SceneID string }
		Characters                []struct{ CharacterID string }
		CompatibilityRequirements json.RawMessage
	}
	if json.Unmarshal([]byte(*g.projection), &body) != nil {
		return domain.PlaytestAdmittedProjection{}, domain.ErrInvalid
	}
	ids := make([]string, len(body.Characters))
	for n, a := range body.Characters {
		ids[n] = a.CharacterID
	}
	r := domain.PlaytestAdmittedProjection{Grant: view, Owner: g.owner, Binding: g.binding, Projection: domain.PlaytestProjection{JSON: []byte(*g.projection), ProjectionHash: g.meta.Version.ProjectionHash, SceneID: body.Scene.SceneID, CharacterIDs: ids, CompatibilityJSON: body.CompatibilityRequirements}}
	tx, _ := platform.Session(ctx)
	var ancestors []byte
	// PLAYER cannot read the author's dependency table. Only already admitted
	// immutable exact metadata is read through the scoped helper below.
	e = tx.QueryRow(ctx, `SELECT dreamecho_content.private_playtest_ancestors($1,$2,$3,$4,$5)`, s.TenantID, g.owner.PrincipalID, s.Region, id, s.PrincipalID).Scan(&ancestors)
	if e != nil {
		return domain.PlaytestAdmittedProjection{}, e
	}
	if json.Unmarshal(ancestors, &r.Ancestors) != nil {
		return domain.PlaytestAdmittedProjection{}, domain.ErrInvalid
	}
	if e = checkPlaytestActive(ctx, s, g.owner.PrincipalID, id, s.PrincipalID); e != nil {
		return domain.PlaytestAdmittedProjection{}, e
	}
	return r, nil
}
