package postgres

import (
	"context"

	"dreamecho.local/core/internal/asset/domain"
	platform "dreamecho.local/core/platform/postgres"
)

// Content witness/grant admission precedes Memory/source and asset locks. The
// initial projection is metadata only; it supplies no body or owner impersonation.
func (r *Repository) LockReadAuthority(ctx context.Context, s domain.Scope, ref domain.Reference) error {
	if known, e := r.lockAuthoringReadAuthority(ctx, s, ref); e != nil || known {
		return e
	}
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var principal string
	e = tx.QueryRow(ctx, `SELECT principal_id FROM dreamecho_asset.media_versions WHERE tenant_id=$1 AND region=$3 AND asset_id=$4 AND asset_version=$5 AND object_version_id=$6 AND (principal_id=$2 OR dreamecho_asset.media_shared_version(tenant_id,principal_id,region,asset_id,asset_version))`, args(ownScope(s), ref.AssetID, ref.AssetVersion, ref.ObjectVersionID)...).Scan(&principal)
	if e != nil {
		return storage(e)
	}
	if principal == s.PrincipalID {
		return nil
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_identity.lock_playtest_read_scope($1,$2,$3)`, s.TenantID, s.PrincipalID, s.Region)
	if e != nil {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT w.principal_id FROM dreamecho_identity.playtest_participant_witnesses w JOIN dreamecho_identity.playtest_pair_assignments p USING(tenant_id,region,author_principal_id,viewer_principal_id) WHERE p.tenant_id=$1 AND p.region=$3 AND p.author_principal_id=$4 AND p.viewer_principal_id=$2 AND p.core_login=session_user ORDER BY w.principal_id FOR SHARE OF w`, s.TenantID, s.PrincipalID, s.Region, principal)
	if e != nil {
		return e
	}
	count := 0
	for rows.Next() {
		count++
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if count != 2 {
		return domain.ErrRevoked
	}
	var grant string
	e = tx.QueryRow(ctx, `SELECT x.grant_id FROM dreamecho_asset.media_playtest_shares x JOIN dreamecho_content.private_playtest_grants g ON g.tenant_id=x.tenant_id AND g.principal_id=x.principal_id AND g.region=x.region AND g.grant_id=x.grant_id WHERE x.tenant_id=$1 AND x.viewer_principal_id=$2 AND x.region=$3 AND x.asset_id=$4 AND x.asset_version=$5 AND x.principal_id=$6 AND dreamecho_asset.media_share_current(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id) ORDER BY x.expires_at DESC LIMIT 1 FOR SHARE OF x,g`, args(ownScope(s), ref.AssetID, ref.AssetVersion, principal)...).Scan(&grant)
	return storage(e)
}

func lockMediaAsset(ctx context.Context, s domain.Scope, ref domain.Reference) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	var id string
	// Operator revocation holds license-state before media versions; owner erase
	// holds asset before versions. Every delivery uses the same order.
	e = tx.QueryRow(ctx, `SELECT l.license_id FROM dreamecho_asset.media_license_states l JOIN dreamecho_asset.media_versions v USING(tenant_id,principal_id,region,license_id,license_version) WHERE v.tenant_id=$1 AND v.region=$3 AND v.asset_id=$4 AND v.asset_version=$5 AND v.object_version_id=$6 AND(v.principal_id=$2 OR dreamecho_asset.media_shared_version(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version)) FOR SHARE OF l`, args(ownScope(s), ref.AssetID, ref.AssetVersion, ref.ObjectVersionID)...).Scan(&id)
	if e != nil {
		return storage(e)
	}
	e = tx.QueryRow(ctx, `SELECT a.asset_id FROM dreamecho_asset.assets a JOIN dreamecho_asset.media_versions v USING(tenant_id,principal_id,region,asset_id) WHERE v.tenant_id=$1 AND v.region=$3 AND v.asset_id=$4 AND v.asset_version=$5 AND v.object_version_id=$6 AND(v.principal_id=$2 OR dreamecho_asset.media_shared_version(v.tenant_id,v.principal_id,v.region,v.asset_id,v.asset_version)) FOR SHARE OF a`, args(ownScope(s), ref.AssetID, ref.AssetVersion, ref.ObjectVersionID)...).Scan(&id)
	return storage(e)
}
