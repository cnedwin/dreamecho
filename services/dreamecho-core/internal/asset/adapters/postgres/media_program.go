package postgres

import (
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/asset/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func (*Repository) BindCue(ctx context.Context, s domain.Owner, c domain.CueBinding) error {
	tx, e := platform.Session(ctx)
	if e != nil {
		return e
	}
	if e = lock(ctx, s, "program:"+c.GrantID+":"+c.SceneID); e != nil {
		return e
	}
	var reference []byte
	e = tx.QueryRow(ctx, `SELECT v.reference_json FROM dreamecho_asset.media_playtest_shares x JOIN dreamecho_asset.media_versions v USING(tenant_id,principal_id,region,asset_id,asset_version) WHERE x.tenant_id=$1 AND x.principal_id=$2 AND x.region=$3 AND x.grant_id=$4 AND x.asset_id=$5 AND x.asset_version=$6 AND x.expires_at>clock_timestamp() AND v.lifecycle='ACTIVE' AND dreamecho_content.private_playtest_active(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id) FOR SHARE OF x,v`, args(s, c.GrantID, c.AssetID, c.AssetVersion)...).Scan(&reference)
	if e != nil {
		return storage(e)
	}
	var count int
	e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_asset.media_cue_bindings WHERE `+own+` AND grant_id=$4 AND scene_id=$5`, args(s, c.GrantID, c.SceneID)...).Scan(&count)
	if e != nil {
		return e
	}
	var existing []byte
	e = tx.QueryRow(ctx, `SELECT binding_json FROM dreamecho_asset.media_cue_bindings WHERE `+own+` AND binding_id=$4`, args(s, c.BindingID)...).Scan(&existing)
	if e == nil {
		var old domain.CueBinding
		if json.Unmarshal(existing, &old) != nil || hash(old) != hash(c) {
			return domain.ErrConflict
		}
		return nil
	}
	if storage(e) != domain.ErrUnavailable {
		return storage(e)
	}
	if count >= 8 {
		return domain.ErrInvalid
	}
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_asset.media_cue_bindings(tenant_id,principal_id,region,binding_id,grant_id,scene_id,asset_id,asset_version,binding_json)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, args(s, c.BindingID, c.GrantID, c.SceneID, c.AssetID, c.AssetVersion, raw(c))...)
	return storage(e)
}
func (r *Repository) PresentationMedia(ctx context.Context, s domain.Scope, scene string) ([]domain.PresentationMedia, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT c.binding_json,v.reference_json FROM dreamecho_asset.media_cue_bindings c JOIN dreamecho_asset.media_versions v USING(tenant_id,principal_id,region,asset_id,asset_version) JOIN dreamecho_asset.media_playtest_shares x USING(tenant_id,principal_id,region,grant_id,asset_id,asset_version) WHERE c.tenant_id=$1 AND c.region=$3 AND x.viewer_principal_id=$2 AND c.scene_id=$4 AND v.lifecycle='ACTIVE' AND x.expires_at>clock_timestamp() AND dreamecho_asset.media_share_current(c.tenant_id,c.principal_id,c.region,c.grant_id,x.viewer_principal_id) ORDER BY c.binding_id LIMIT 9 FOR SHARE OF c,v,x`, args(ownScope(s), scene)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.PresentationMedia{}
	for rows.Next() {
		var x domain.PresentationMedia
		var b, r []byte
		if e = rows.Scan(&b, &r); e != nil {
			return nil, e
		}
		if json.Unmarshal(b, &x.Binding) != nil || json.Unmarshal(r, &x.Reference) != nil {
			return nil, domain.ErrConflict
		}
		out = append(out, x)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	return r.mergeAuthoringPresentationMedia(ctx, s, scene, out)
}
