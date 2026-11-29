package postgres

import (
	"context"
	"encoding/json"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	platform "dreamecho.local/core/platform/postgres"
)

type authoringRuntimeState struct {
	AuthorPrincipalID string                  `json:"authorPrincipalId"`
	GrantID           string                  `json:"grantId"`
	AssetID           string                  `json:"assetId"`
	AssetVersion      uint64                  `json:"assetVersion"`
	OriginHash        string                  `json:"originHash"`
	ObjectVersionID   string                  `json:"objectVersionId"`
	ContentHash       string                  `json:"contentHash"`
	LicenseID         string                  `json:"licenseId"`
	LicenseVersion    string                  `json:"licenseVersion"`
	ContentType       string                  `json:"contentType"`
	MediaType         string                  `json:"mediaType"`
	TotalBytes        int64                   `json:"totalBytes"`
	ChunkHashes       []string                `json:"chunkHashes"`
	ValidUntil        time.Time               `json:"validUntil"`
	Epoch             uint64                  `json:"epoch"`
	Binding           domain.AuthoringBinding `json:"binding"`
}

func authoringInstalled(ctx context.Context) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var installed bool
	e = tx.QueryRow(ctx, `SELECT to_regprocedure('dreamecho_asset.authoring_asset_use_state_v2(text,text,text,text,text,text)')IS NOT NULL`).Scan(&installed)
	return installed, e
}
func (r *Repository) AuthoringPresentationMedia(ctx context.Context, s domain.Scope, scene string) ([]domain.PresentationMedia, error) {
	installed, e := authoringInstalled(ctx)
	if e != nil || !installed {
		return nil, e
	}
	tx, _ := platform.Session(ctx)
	var rawStates []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_asset.authoring_presentation_media_v2($1,$2,$3,$4,$5,$6)`, scopedArgs(s, scene)...).Scan(&rawStates)
	if e != nil {
		return nil, storage(e)
	}
	var states []authoringRuntimeState
	if json.Unmarshal(rawStates, &states) != nil || len(states) > 8 {
		return nil, domain.ErrConflict
	}
	out := []domain.PresentationMedia{}
	for _, v := range states {
		b := domain.CueBinding{BindingID: v.Binding.BindingID, GrantID: v.GrantID, SceneID: scene, AssetID: v.AssetID, AssetVersion: v.AssetVersion}
		switch v.Binding.Slot {
		case "background":
			if v.MediaType != "IMAGE" && v.MediaType != "VIDEO" {
				continue
			}
			b.Kind = "background"
			b.Fit = "cover"
		case "music", "effect", "ambient":
			if v.MediaType != "AUDIO" {
				continue
			}
			b.Kind = "sound"
			b.Channel = v.Binding.Slot
			b.VolumePercent = 100
		case "voice":
			if v.MediaType != "AUDIO" || v.Binding.Cue == nil {
				continue
			}
			b = *v.Binding.Cue
			b.BindingID = v.Binding.BindingID
			b.GrantID = v.GrantID
		default:
			continue
		}
		out = append(out, domain.PresentationMedia{Binding: b, Reference: domain.Reference{AssetID: v.AssetID, AssetVersion: v.AssetVersion, ObjectVersionID: v.ObjectVersionID, ContentHash: v.ContentHash, LicenseVersion: v.LicenseVersion}})
	}
	return out, nil
}

func (r *Repository) mergeAuthoringPresentationMedia(ctx context.Context, s domain.Scope, scene string, legacy []domain.PresentationMedia) ([]domain.PresentationMedia, error) {
	authored, e := r.AuthoringPresentationMedia(ctx, s, scene)
	if e != nil || len(authored) == 0 {
		return legacy, e
	}
	key := func(b domain.CueBinding) string { return b.Kind + ":" + b.Channel + ":" + b.CharacterID }
	slots := make(map[string]bool, len(authored))
	for _, a := range authored {
		slots[key(a.Binding)] = true
	}
	out := make([]domain.PresentationMedia, 0, len(legacy)+len(authored))
	for _, a := range legacy {
		if !slots[key(a.Binding)] {
			out = append(out, a)
		}
	}
	// The unchanged application boundary omits optional media if the combined
	// scene exceeds its eight-cue budget; it retains the original approved text.
	return append(out, authored...), nil
}
func (r *Repository) AuthoringPlanManifest(ctx context.Context, s domain.Scope, p domain.Plan, ref domain.Reference) (bool, error) {
	installed, e := authoringInstalled(ctx)
	if e != nil || !installed {
		return false, e
	}
	tx, _ := platform.Session(ctx)
	var exact bool
	e = tx.QueryRow(ctx, `SELECT dreamecho_memory.authoring_asset_plan_manifest_v2($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8,$9)`, scopedArgs(s, raw(ref), p.SourceManifest, p.TurnID, p.RunID)...).Scan(&exact)
	return exact, storage(e)
}
func (r *Repository) lockAuthoringReadAuthority(ctx context.Context, s domain.Scope, ref domain.Reference) (bool, error) {
	installed, e := authoringInstalled(ctx)
	if e != nil || !installed {
		return false, e
	}
	tx, _ := platform.Session(ctx)
	var known bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.authoring_asset_use_origins WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND asset_id=$6 AND asset_version=$7 AND object_version_id=$8)`, scopedArgs(s, ref.AssetID, ref.AssetVersion, ref.ObjectVersionID)...).Scan(&known)
	if e != nil || !known {
		return known, e
	}
	_, e = tx.Exec(ctx, `SELECT dreamecho_asset.lock_authoring_asset_read_v2($1,$2,$3,$4,$5,$6::jsonb)`, scopedArgs(s, raw(ref))...)
	return true, storage(e)
}
func (r *Repository) authorizeAuthoringAsset(ctx context.Context, s domain.Scope, ref domain.Reference) (domain.ReadAuthorization, bool, error) {
	installed, e := authoringInstalled(ctx)
	if e != nil || !installed {
		return domain.ReadAuthorization{}, false, e
	}
	tx, _ := platform.Session(ctx)
	var binding, source, manifest string
	e = tx.QueryRow(ctx, `SELECT u.binding_id,u.source_id,u.manifest_id FROM dreamecho_memory.authoring_asset_use_origins u JOIN dreamecho_memory.manifests m ON(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.manifest_id)=(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id,u.manifest_id)WHERE(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id,u.asset_id,u.asset_version,u.object_version_id,u.content_hash,u.license_version)=($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)AND m.sealed AND m.actual_manifest=$11::jsonb LIMIT 1`, scopedArgs(s, ref.AssetID, ref.AssetVersion, ref.ObjectVersionID, ref.ContentHash, ref.LicenseVersion, ref.SourceManifest)...).Scan(&binding, &source, &manifest)
	// Missing V2 use falls through to the old governed-media path. If a V2 use is
	// present but no longer authorized, no alternative owner/version is tried.
	if storage(e) == domain.ErrUnavailable {
		return domain.ReadAuthorization{}, false, nil
	}
	if e != nil {
		return domain.ReadAuthorization{}, true, e
	}
	var rawState []byte
	e = tx.QueryRow(ctx, `SELECT dreamecho_asset.authoring_asset_use_state_v2($1,$2,$3,$4,$5,$6)`, scopedArgs(s, binding)...).Scan(&rawState)
	if e != nil {
		return domain.ReadAuthorization{}, true, storage(e)
	}
	var state authoringRuntimeState
	if json.Unmarshal(rawState, &state) != nil || state.AssetID != ref.AssetID || state.AssetVersion != ref.AssetVersion || state.ObjectVersionID != ref.ObjectVersionID || state.ContentHash != ref.ContentHash || state.LicenseVersion != ref.LicenseVersion {
		return domain.ReadAuthorization{}, true, domain.ErrRevoked
	}
	return domain.ReadAuthorization{Version: domain.Version{Scope: s, Reference: ref, LicenseID: state.LicenseID, MIME: state.ContentType, MediaType: state.MediaType, ManifestID: manifest, SourceID: source, SourceRevision: 1, Bytes: state.TotalBytes, ChunkHashes: state.ChunkHashes, SourceValidUntil: state.ValidUntil, Lifecycle: "ACTIVE", GovernanceEpoch: state.Epoch}, ValidUntil: state.ValidUntil}, true, nil
}
