package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type UnitOfWork struct{ manager *platform.Manager }

func NewUnitOfWork(m *platform.Manager) *UnitOfWork { return &UnitOfWork{manager: m} }
func (u *UnitOfWork) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	if u == nil || u.manager == nil {
		return domain.KnownNotCommitted, domain.ErrUnavailable
	}
	k, e := u.manager.Within(ctx, platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}, fn)
	return domain.Knowledge(k), e
}

type Repository struct{}

func NewRepository() *Repository { return &Repository{} }

var _ ports.Repository = (*Repository)(nil)
var _ ports.UnitOfWork = (*UnitOfWork)(nil)

const own = "tenant_id=$1 AND principal_id=$2 AND region=$3"

func args(s domain.Owner, x ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region}, x...)
}
func ownScope(s domain.Scope) domain.Owner {
	return domain.Owner{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}
}
func scopedArgs(s domain.Scope, x ...any) []any {
	return append([]any{s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID}, x...)
}
func storage(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.ErrUnavailable
	}
	var p *pgconn.PgError
	if errors.As(e, &p) && (p.Code == "23505" || p.Code == "23514") {
		return errors.Join(domain.ErrConflict, e)
	}
	return e
}
func raw(v any) []byte  { b, _ := json.Marshal(v); return b }
func hash(v any) string { h, _ := wire.CanonicalHash(raw(v)); return h }
func lock(ctx context.Context, s domain.Owner, key string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.media.v1',$1::text,$2::text,$3::text,$4::text)::text,0))`, args(s, key)...)
	return e
}

func (*Repository) InstallLicense(ctx context.Context, s domain.Owner, l domain.License) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if e = lock(ctx, s, "license:"+l.LicenseID); e != nil {
		return e
	}
	var actual []byte
	e = tx.QueryRow(ctx, `SELECT jsonb_build_object('licenseId',license_id,'licenseVersion',license_version,'evidenceHash',evidence_hash,'evidence',evidence,'issuer',issuer,'purposes',purposes,'validUntil',valid_until,'revoked',revoked_at IS NOT NULL) FROM dreamecho_asset.media_licenses WHERE `+own+` AND license_id=$4 AND license_version=$5 FOR SHARE`, args(s, l.LicenseID, l.Version)...).Scan(&actual)
	if e == nil {
		var old domain.License
		if json.Unmarshal(actual, &old) != nil || hash(old) != hash(l) {
			return domain.ErrConflict
		}
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_licenses(tenant_id,principal_id,region,license_id,license_version,evidence_hash,evidence,issuer,purposes,valid_until)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, args(s, l.LicenseID, l.Version, l.EvidenceHash, l.Evidence, l.Issuer, l.Purposes, l.ValidUntil)...)
	return storage(e)
}
func (*Repository) RevokeLicense(ctx context.Context, s domain.Owner, id, version string) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if e = lock(ctx, s, "license:"+id); e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_asset.media_licenses SET revoked_at=coalesce(revoked_at,clock_timestamp()) WHERE `+own+` AND license_id=$4 AND license_version=$5`, args(s, id, version)...)
	if e == nil && tag.RowsAffected() == 0 {
		return domain.ErrUnavailable
	}
	return storage(e)
}
func (*Repository) License(ctx context.Context, s domain.Owner, id, version, purpose string) (domain.License, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.License{}, e
	}
	var l domain.License
	e = tx.QueryRow(ctx, `SELECT license_id,license_version,evidence_hash,evidence,issuer,purposes,valid_until FROM dreamecho_asset.media_licenses WHERE `+own+` AND license_id=$4 AND license_version=$5 AND revoked_at IS NULL AND valid_until>clock_timestamp() AND $6=ANY(purposes) FOR SHARE`, args(s, id, version, purpose)...).Scan(&l.LicenseID, &l.Version, &l.EvidenceHash, &l.Evidence, &l.Issuer, &l.Purposes, &l.ValidUntil)
	return l, storage(e)
}
func (*Repository) InspectImport(ctx context.Context, s domain.Owner, id, fp string) (domain.ImportReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ImportReceipt{}, e
	}
	if e = lock(ctx, s, "command:"+id); e != nil {
		return domain.ImportReceipt{}, e
	}
	var got, kind string
	var b []byte
	e = tx.QueryRow(ctx, `SELECT command_kind,request_fingerprint,receipt_json FROM dreamecho_asset.media_commands WHERE `+own+` AND command_id=$4`, args(s, id)...).Scan(&kind, &got, &b)
	if e != nil {
		return domain.ImportReceipt{}, storage(e)
	}
	if kind != "import" || got != fp {
		return domain.ImportReceipt{}, domain.ErrConflict
	}
	var out domain.ImportReceipt
	if json.Unmarshal(b, &out) != nil || out.CommandID != id || out.Fingerprint != fp {
		return out, domain.ErrConflict
	}
	return out, nil
}
func (r *Repository) Register(ctx context.Context, c domain.ImportCommand, v domain.Version, receipt domain.ImportReceipt) (domain.ImportReceipt, error) {
	s := ownScope(c.Scope)
	tx, e := platform.Session(ctx)
	if e != nil {
		return receipt, e
	}
	if e = lock(ctx, s, "asset:"+c.AssetID); e != nil {
		return receipt, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.assets(tenant_id,principal_id,region,asset_id,content_hash,license_id,media_type,object_version_ref,lifecycle)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'ACTIVE') ON CONFLICT(tenant_id,principal_id,region,asset_id)DO NOTHING`, args(s, c.AssetID, v.Reference.ContentHash, c.LicenseID, v.MediaType, v.Reference.ObjectVersionID)...)
	if e != nil {
		return receipt, storage(e)
	}
	var state string
	var n uint64
	e = tx.QueryRow(ctx, `SELECT lifecycle FROM dreamecho_asset.assets WHERE `+own+` AND asset_id=$4 FOR UPDATE`, args(s, c.AssetID)...).Scan(&state)
	if e != nil {
		return receipt, storage(e)
	}
	if state != "ACTIVE" {
		return receipt, domain.ErrRevoked
	}
	e = tx.QueryRow(ctx, `SELECT coalesce(max(asset_version),0)+1 FROM dreamecho_asset.media_versions WHERE `+own+` AND asset_id=$4`, args(s, c.AssetID)...).Scan(&n)
	if e != nil || n > 9007199254740991 {
		return receipt, domain.ErrConflict
	}
	v.Reference.AssetVersion = n
	receipt.Reference = v.Reference
	// Read the complete bounded source ancestor closure while the admitted
	// Memory facade retains its source/governance locks. No private body is read.
	var manifest struct {
		Sources []struct {
			SourceID string `json:"sourceId"`
		} `json:"sources"`
	}
	if json.Unmarshal(c.SourceManifest, &manifest) != nil {
		return receipt, domain.ErrInvalid
	}
	ids := []string{}
	for _, x := range manifest.Sources {
		ids = append(ids, x.SourceID)
	}
	rows, e := tx.Query(ctx, `WITH RECURSIVE closure(id)AS(SELECT unnest($6::text[]) UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN closure x ON d.child_source_id=x.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5) SELECT s.source_id,s.revision FROM dreamecho_memory.sources s JOIN closure x ON x.id=s.source_id WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND dreamecho_memory.source_readable(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id) ORDER BY s.source_id LIMIT 1025 FOR SHARE OF s`, scopedArgs(c.Scope, ids)...)
	if e != nil {
		return receipt, e
	}
	type dep struct {
		id       string
		revision uint64
	}
	deps := []dep{}
	for rows.Next() {
		var x dep
		if e = rows.Scan(&x.id, &x.revision); e != nil {
			rows.Close()
			return receipt, e
		}
		deps = append(deps, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return receipt, e
	}
	if len(deps) < len(ids) || len(deps) > 1024 {
		return receipt, domain.ErrInvalid
	}
	all := []string{}
	for _, x := range deps {
		all = append(all, x.id)
	}
	var expiry *time.Time
	e = tx.QueryRow(ctx, `SELECT min(valid_until) FROM(SELECT valid_until FROM dreamecho_memory.source_grants WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND source_id=ANY($6::text[]) UNION ALL SELECT valid_until FROM dreamecho_memory.disclosure_grants WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND source_id=ANY($6::text[]))q`, scopedArgs(c.Scope, all)...).Scan(&expiry)
	if e != nil {
		return receipt, e
	}
	if expiry != nil && expiry.Before(v.SourceValidUntil) {
		v.SourceValidUntil = *expiry
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return receipt, e
	}
	if !v.SourceValidUntil.After(now) {
		return receipt, domain.ErrRevoked
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_versions(tenant_id,principal_id,region,asset_id,asset_version,object_version_id,content_hash,license_id,license_version,media_type,content_type,byte_count,chunk_hashes,instance_id,branch_id,source_id,source_revision,manifest_id,reference_json,source_valid_until,lifecycle,created_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,'ACTIVE',$21)`, args(s, c.AssetID, n, v.Reference.ObjectVersionID, v.Reference.ContentHash, c.LicenseID, c.LicenseVersion, v.MediaType, c.MIME, v.Bytes, v.ChunkHashes, c.Scope.InstanceID, c.Scope.BranchID, c.SourceID, v.SourceRevision, c.ManifestID, raw(v.Reference), v.SourceValidUntil, v.CreatedAt)...)
	if e != nil {
		return receipt, storage(e)
	}
	for _, x := range deps {
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_source_dependencies(tenant_id,principal_id,region,asset_id,asset_version,instance_id,branch_id,source_id,source_revision)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(s, c.AssetID, n, c.Scope.InstanceID, c.Scope.BranchID, x.id, x.revision)...)
		if e != nil {
			return receipt, storage(e)
		}
	}
	grantID := "de_assetgrant_" + strings.TrimPrefix(c.CommandID, "de_operation_")
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.grants(tenant_id,principal_id,region,grant_id,asset_id,purpose,valid_until)VALUES($1,$2,$3,$4,$5,'playback',$6)`, args(s, grantID, c.AssetID, v.SourceValidUntil)...)
	if e != nil {
		return receipt, storage(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_commands(tenant_id,principal_id,region,command_id,command_kind,asset_id,request_fingerprint,receipt_json)VALUES($1,$2,$3,$4,'import',$5,$6,$7)`, args(s, c.CommandID, c.AssetID, receipt.Fingerprint, raw(receipt))...)
	return receipt, storage(e)
}
func (*Repository) ShareForPlaytest(ctx context.Context, s domain.Owner, p domain.PlaytestShare) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if e = lock(ctx, s, "share:"+p.GrantID+":"+p.AssetID+":"+fmt.Sprint(p.AssetVersion)); e != nil {
		return e
	}
	var previousExpiry time.Time
	e = tx.QueryRow(ctx, `SELECT expires_at FROM dreamecho_asset.media_playtest_shares WHERE `+own+` AND grant_id=$4 AND asset_id=$5 AND asset_version=$6`, args(s, p.GrantID, p.AssetID, p.AssetVersion)...).Scan(&previousExpiry)
	if e == nil {
		if !previousExpiry.Equal(p.ExpiresAt) {
			return domain.ErrConflict
		}
		return nil // The exact existing share; no expiry or rights are extended.
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	// The existing Content grant supplies issuer/viewer membership witnesses. A
	// share cannot outlive it, cannot choose another viewer, or extend itself.
	var viewer string
	var until time.Time
	e = tx.QueryRow(ctx, `SELECT viewer_principal_id,expires_at FROM dreamecho_content.private_playtest_grants WHERE `+own+` AND grant_id=$4 AND dreamecho_content.private_playtest_active(tenant_id,principal_id,region,grant_id,viewer_principal_id) FOR SHARE`, args(s, p.GrantID)...).Scan(&viewer, &until)
	if e != nil {
		return storage(e)
	}
	if p.ExpiresAt.After(until) {
		return domain.ErrInvalid
	}
	var valid bool
	e = tx.QueryRow(ctx, `SELECT true FROM dreamecho_asset.media_versions v JOIN dreamecho_asset.media_license_states l USING(tenant_id,principal_id,region,license_id,license_version) WHERE v.tenant_id=$1 AND v.principal_id=$2 AND v.region=$3 AND v.asset_id=$4 AND v.asset_version=$5 AND v.lifecycle='ACTIVE' AND l.revoked_at IS NULL AND v.source_valid_until>=$6 AND l.valid_until>=$6 FOR SHARE OF v,l`, args(s, p.AssetID, p.AssetVersion, p.ExpiresAt)...).Scan(&valid)
	if e != nil {
		return storage(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_playtest_shares(tenant_id,principal_id,region,grant_id,viewer_principal_id,asset_id,asset_version,expires_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, args(s, p.GrantID, viewer, p.AssetID, p.AssetVersion, p.ExpiresAt)...)
	return storage(e)
}
func (r *Repository) Authorize(ctx context.Context, s domain.Scope, ref domain.Reference) (domain.ReadAuthorization, error) {
	if out, known, e := r.authorizeAuthoringAsset(ctx, s, ref); e != nil || known {
		return out, e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.ReadAuthorization{}, e
	}
	if e = lockMediaAsset(ctx, s, ref); e != nil {
		return domain.ReadAuthorization{}, e
	}
	// RLS exposes either the subject's own version or an explicitly shared exact
	// version through the subject's actual Content entry. Never SET LOCAL owner.
	var out domain.ReadAuthorization
	var b []byte
	var licenseUntil time.Time
	e = tx.QueryRow(ctx, `SELECT v.tenant_id,v.principal_id,v.region,v.instance_id,v.branch_id,v.reference_json,v.license_id,v.content_type,v.media_type,v.manifest_id,v.source_id,v.source_revision,v.byte_count,v.chunk_hashes,v.created_at,v.source_valid_until,v.lifecycle,v.governance_epoch,l.valid_until FROM dreamecho_asset.media_versions v JOIN dreamecho_asset.assets a USING(tenant_id,principal_id,region,asset_id) JOIN dreamecho_asset.media_license_states l ON l.tenant_id=v.tenant_id AND l.principal_id=v.principal_id AND l.region=v.region AND l.license_id=v.license_id AND l.license_version=v.license_version WHERE v.tenant_id=$1 AND (v.principal_id=$2 OR dreamecho_asset.media_shared_version(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version)) AND v.region=$3 AND v.asset_id=$4 AND v.asset_version=$5 AND v.object_version_id=$6 AND v.content_hash=$7 AND v.license_version=$8 AND v.lifecycle='ACTIVE' AND a.lifecycle='ACTIVE' AND l.revoked_at IS NULL AND l.valid_until>clock_timestamp() AND v.source_valid_until>clock_timestamp() ORDER BY v.principal_id LIMIT 2 FOR SHARE OF v,a,l`, args(ownScope(s), ref.AssetID, ref.AssetVersion, ref.ObjectVersionID, ref.ContentHash, ref.LicenseVersion)...).Scan(&out.Version.Scope.TenantID, &out.Version.Scope.PrincipalID, &out.Version.Scope.Region, &out.Version.Scope.InstanceID, &out.Version.Scope.BranchID, &b, &out.Version.LicenseID, &out.Version.MIME, &out.Version.MediaType, &out.Version.ManifestID, &out.Version.SourceID, &out.Version.SourceRevision, &out.Version.Bytes, &out.Version.ChunkHashes, &out.Version.CreatedAt, &out.Version.SourceValidUntil, &out.Version.Lifecycle, &out.Version.GovernanceEpoch, &licenseUntil)
	if e != nil {
		return out, storage(e)
	}
	if json.Unmarshal(b, &out.Version.Reference) != nil {
		return out, domain.ErrConflict
	}
	out.ValidUntil = licenseUntil
	if out.Version.SourceValidUntil.Before(out.ValidUntil) {
		out.ValidUntil = out.Version.SourceValidUntil
	}
	if out.Version.Scope.PrincipalID == s.PrincipalID {
		var grantUntil time.Time
		e = tx.QueryRow(ctx, `SELECT max(valid_until) FROM dreamecho_asset.grants WHERE `+own+` AND asset_id=$4 AND purpose='playback' AND valid_until>clock_timestamp()`, args(ownScope(s), ref.AssetID)...).Scan(&grantUntil)
		if e != nil {
			return out, domain.ErrRevoked
		}
		if grantUntil.Before(out.ValidUntil) {
			out.ValidUntil = grantUntil
		}
	} else {
		// Lock the same pair witnesses and grant used by Content. Their current
		// membership/proof expiry clips every lease, including author revocation.
		_, e = tx.Exec(ctx, `SELECT dreamecho_identity.lock_playtest_read_scope($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region)
		if e != nil {
			return out, e
		}
		rows, e := tx.Query(ctx, `SELECT w.principal_id FROM dreamecho_identity.playtest_participant_witnesses w JOIN dreamecho_identity.playtest_pair_assignments p USING(tenant_id,region,author_principal_id,viewer_principal_id) WHERE p.tenant_id=$1 AND p.region=$3 AND p.author_principal_id=$4 AND p.viewer_principal_id=$2 AND p.core_login=session_user ORDER BY w.principal_id FOR SHARE OF w`, s.TenantID, s.PrincipalID, s.Region, out.Version.Scope.PrincipalID)
		if e != nil {
			return out, e
		}
		count := 0
		for rows.Next() {
			count++
		}
		e = rows.Err()
		rows.Close()
		if e != nil || count != 2 {
			return out, domain.ErrRevoked
		}
		var shareUntil time.Time
		e = tx.QueryRow(ctx, `SELECT least(x.expires_at,g.expires_at,i.membership_valid_until,v.membership_valid_until,i.proof_expires_at,v.proof_expires_at) FROM dreamecho_asset.media_playtest_shares x JOIN dreamecho_content.private_playtest_grants g ON g.tenant_id=x.tenant_id AND g.principal_id=x.principal_id AND g.region=x.region AND g.grant_id=x.grant_id JOIN dreamecho_identity.playtest_participant_witnesses i ON i.tenant_id=g.tenant_id AND i.region=g.region AND i.principal_id=g.principal_id JOIN dreamecho_identity.playtest_participant_witnesses v ON v.tenant_id=g.tenant_id AND v.region=g.region AND v.principal_id=g.viewer_principal_id WHERE x.tenant_id=$1 AND x.viewer_principal_id=$2 AND x.region=$3 AND x.asset_id=$4 AND x.asset_version=$5 AND x.principal_id=$6 AND dreamecho_asset.media_share_current(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id) ORDER BY x.expires_at DESC LIMIT 1 FOR SHARE OF x,g`, args(ownScope(s), ref.AssetID, ref.AssetVersion, out.Version.Scope.PrincipalID)...).Scan(&shareUntil)
		if e != nil {
			return out, domain.ErrRevoked
		}
		if shareUntil.Before(out.ValidUntil) {
			out.ValidUntil = shareUntil
		}
	}
	return out, nil
}
func (*Repository) ChangeLifecycle(ctx context.Context, s domain.Owner, id, command, action string) (domain.LifecycleReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.LifecycleReceipt{}, e
	}
	if e = lock(ctx, s, "command:"+command); e != nil {
		return domain.LifecycleReceipt{}, e
	}
	if e = lock(ctx, s, "asset:"+id); e != nil {
		return domain.LifecycleReceipt{}, e
	}
	fp := hash(map[string]string{"kind": "dreamecho.media.lifecycle.v1", "assetId": id, "action": action})
	var old, kind string
	var b []byte
	e = tx.QueryRow(ctx, `SELECT command_kind,request_fingerprint,receipt_json FROM dreamecho_asset.media_commands WHERE `+own+` AND command_id=$4`, args(s, command)...).Scan(&kind, &old, &b)
	if e == nil {
		var out domain.LifecycleReceipt
		if old != fp || kind != action || json.Unmarshal(b, &out) != nil {
			return out, domain.ErrConflict
		}
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return domain.LifecycleReceipt{}, e
	}
	state := "BLOCKED"
	physical := "NOT_REQUESTED"
	if action == "erase" {
		state = "ERASED"
		physical = "PENDING"
	}
	var existing string
	e = tx.QueryRow(ctx, `SELECT lifecycle FROM dreamecho_asset.assets WHERE `+own+` AND asset_id=$4 FOR UPDATE`, args(s, id)...).Scan(&existing)
	if e != nil {
		return domain.LifecycleReceipt{}, storage(e)
	}
	if existing == "ERASED" {
		state = "ERASED"
		physical = "PENDING"
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_asset.assets SET lifecycle=$5,governance_epoch=governance_epoch+1 WHERE `+own+` AND asset_id=$4`, args(s, id, state)...)
	if e != nil {
		return domain.LifecycleReceipt{}, e
	}
	_, e = tx.Exec(ctx, `UPDATE dreamecho_asset.media_versions SET lifecycle=$5,governance_epoch=governance_epoch+1 WHERE `+own+` AND asset_id=$4 AND lifecycle<>'ERASED'`, args(s, id, state)...)
	if e != nil {
		return domain.LifecycleReceipt{}, e
	}
	if state == "ERASED" {
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_erasures(tenant_id,principal_id,region,asset_id,asset_version,object_version_id,physical_state) SELECT tenant_id,principal_id,region,asset_id,asset_version,object_version_id,'PENDING' FROM dreamecho_asset.media_versions WHERE `+own+` AND asset_id=$4 ON CONFLICT DO NOTHING`, args(s, id)...)
		if e != nil {
			return domain.LifecycleReceipt{}, e
		}
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return domain.LifecycleReceipt{}, e
	}
	out := domain.LifecycleReceipt{CommandID: command, AssetID: id, Action: action, State: state, PhysicalState: physical, CreatedAt: now.UTC()}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_commands(tenant_id,principal_id,region,command_id,command_kind,asset_id,request_fingerprint,receipt_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, args(s, command, action, id, fp, raw(out))...)
	return out, storage(e)
}
func (r *Repository) PendingErasures(ctx context.Context, s domain.Owner, id string) ([]domain.ErasureJob, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT asset_id,asset_version,object_version_id FROM dreamecho_asset.media_erasures WHERE `+own+` AND asset_id=$4 AND physical_state='PENDING' ORDER BY asset_version LIMIT 256`, args(s, id)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.ErasureJob{}
	for rows.Next() {
		job := domain.ErasureJob{Scope: domain.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region}}
		if e = rows.Scan(&job.AssetID, &job.Version, &job.ObjectVersionID); e != nil {
			return nil, e
		}
		out = append(out, job)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	return r.appendAuthoringErasures(ctx, s, id, out)
}
func (r *Repository) AcknowledgeErasure(ctx context.Context, job domain.ErasureJob) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE dreamecho_asset.media_erasures SET physical_state='ERASED',acknowledged_at=coalesce(acknowledged_at,clock_timestamp()) WHERE `+own+` AND asset_id=$4 AND asset_version=$5 AND object_version_id=$6`, args(ownScope(job.Scope), job.AssetID, job.Version, job.ObjectVersionID)...)
	if e == nil && tag.RowsAffected() != 1 {
		return r.ackAuthoringErasure(ctx, job)
	}
	return storage(e)
}
