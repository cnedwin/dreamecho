package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5/pgconn"
)

func (r *Repository) CreateAuthoringAssetUse(ctx context.Context, s domain.Scope, c domain.AuthoringAssetUse) (domain.SourceManifest, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.SourceManifest{}, e
	}
	if _, e = tx.Exec(ctx, `SAVEPOINT dreamecho_authoring_asset_use_v2`); e != nil {
		return domain.SourceManifest{}, e
	}
	result, e := r.createAuthoringAssetUse(ctx, s, c)
	if e != nil {
		if _, rollback := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT dreamecho_authoring_asset_use_v2`); rollback != nil {
			return domain.SourceManifest{}, rollback
		}
		if _, release := tx.Exec(ctx, `RELEASE SAVEPOINT dreamecho_authoring_asset_use_v2`); release != nil {
			return domain.SourceManifest{}, release
		}
		var pg *pgconn.PgError
		if errors.As(e, &pg) && (pg.Code == "42501" || pg.Code == "23514") {
			return domain.SourceManifest{}, domain.ErrBlocked
		}
		return domain.SourceManifest{}, e
	}
	_, e = tx.Exec(ctx, `RELEASE SAVEPOINT dreamecho_authoring_asset_use_v2`)
	return result, e
}
func (r *Repository) createAuthoringAssetUse(ctx context.Context, s domain.Scope, c domain.AuthoringAssetUse) (domain.SourceManifest, error) {
	if r.validator == nil || r.validator.Validate("#/$defs/SourceManifest", c.SourceManifest) != nil || r.validator.Validate("#/$defs/OutputAudience", c.Audience) != nil {
		return domain.SourceManifest{}, domain.ErrInvalid
	}
	var parents domain.SourceManifest
	var audience struct {
		Kind    string                                          `json:"kind"`
		Scope   struct{ TenantID, InstanceID, BranchID string } `json:"scope"`
		SceneID string                                          `json:"sceneId"`
		Actors  []string                                        `json:"participantCharacterIds"`
	}
	if json.Unmarshal(c.SourceManifest, &parents) != nil || json.Unmarshal(c.Audience, &audience) != nil || len(parents.Sources) < 1 || len(parents.Sources) > 255 || audience.Kind != "public_scene" || audience.Scope.TenantID != s.TenantID || audience.Scope.InstanceID != s.InstanceID || audience.Scope.BranchID != s.BranchID || len(audience.Actors) < 1 || len(audience.Actors) > 32 {
		return domain.SourceManifest{}, domain.ErrInvalid
	}
	if _, e := r.LockGovernance(ctx, s); e != nil {
		return domain.SourceManifest{}, e
	}
	tx, _ := platform.Session(ctx)
	var original bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.manifests WHERE `+whereScope+` AND turn_id=$6 AND run_id=$7 AND sealed AND actual_manifest=$8::jsonb)`, args(s, c.TurnID, c.RunID, c.SourceManifest)...).Scan(&original); e != nil {
		return domain.SourceManifest{}, e
	}
	if !original {
		return domain.SourceManifest{}, domain.ErrBlocked
	}
	for _, parent := range parents.Sources {
		actual, e := r.ReadSource(ctx, s, parent.SourceID)
		if e != nil || actual != parent {
			return domain.SourceManifest{}, domain.ErrBlocked
		}
	}
	var stateRaw []byte
	e := tx.QueryRow(ctx, `SELECT dreamecho_asset.authoring_asset_use_state_v2($1,$2,$3,$4,$5,$6)`, args(s, c.BindingID)...).Scan(&stateRaw)
	if e != nil {
		return domain.SourceManifest{}, e
	}
	var state struct {
		AuthorPrincipalID string    `json:"authorPrincipalId"`
		GrantID           string    `json:"grantId"`
		AssetID           string    `json:"assetId"`
		AssetVersion      uint64    `json:"assetVersion"`
		OriginHash        string    `json:"originHash"`
		ObjectVersionID   string    `json:"objectVersionId"`
		ContentHash       string    `json:"contentHash"`
		LicenseVersion    string    `json:"licenseVersion"`
		ValidUntil        time.Time `json:"validUntil"`
	}
	if json.Unmarshal(stateRaw, &state) != nil || state.AssetID != c.AssetID || state.AssetVersion != c.AssetVersion || state.ObjectVersionID != c.ObjectVersionID || state.ContentHash != c.ContentHash || state.LicenseVersion != c.LicenseVersion || !state.ValidUntil.After(time.Now()) {
		return domain.SourceManifest{}, domain.ErrBlocked
	}
	body := map[string]any{"schemaVersion": "2", "kind": "authoring_asset_use", "scope": scopeIdentity(s), "assetOwnerPrincipalId": state.AuthorPrincipalID, "bindingId": c.BindingID, "grantId": state.GrantID, "assetId": c.AssetID, "assetVersion": c.AssetVersion, "originHash": state.OriginHash, "contentHash": c.ContentHash, "objectVersionId": c.ObjectVersionID, "licenseVersion": c.LicenseVersion, "audience": json.RawMessage(c.Audience), "sourceManifest": parents}
	raw := mustJSON(body)
	if r.validator.Validate("#/$defs/AuthoringAssetUseSourceBodyV2", raw) != nil {
		return domain.SourceManifest{}, domain.ErrInvalid
	}
	canonical, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		return domain.SourceManifest{}, e
	}
	bodyHash, e := wire.CanonicalHash(canonical)
	if e != nil {
		return domain.SourceManifest{}, e
	}
	// Install the metadata bridge before bytes; its source FK is deferred and the
	// body INSERT already sees current exact Asset/Content rights through this row.
	_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.authoring_asset_use_origins(tenant_id,principal_id,region,instance_id,branch_id,source_id,manifest_id,binding_id,author_principal_id,grant_id,asset_id,asset_version,origin_hash,object_version_id,content_hash,license_version,body_hash,turn_id,run_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`, args(s, c.SourceID, c.ManifestID, c.BindingID, state.AuthorPrincipalID, state.GrantID, c.AssetID, c.AssetVersion, state.OriginHash, c.ObjectVersionID, c.ContentHash, c.LicenseVersion, bodyHash, c.TurnID, c.RunID)...)
	if e != nil {
		return domain.SourceManifest{}, storageError(e)
	}
	if _, e = r.CreateInputSource(ctx, s, domain.InputSource{SourceID: c.SourceID, Kind: "asset", BodyHash: bodyHash, Text: string(canonical), OriginTurnID: c.TurnID, OriginRunID: c.RunID}); e != nil {
		return domain.SourceManifest{}, e
	}
	for _, parent := range parents.Sources {
		if e = r.AddDependency(ctx, s, parent.SourceID, c.SourceID); e != nil {
			return domain.SourceManifest{}, e
		}
	}
	seen := map[string]bool{}
	for _, actor := range audience.Actors {
		if !domain.PreferenceID(actor, "character") || seen[actor] {
			return domain.SourceManifest{}, domain.ErrInvalid
		}
		seen[actor] = true
		e = withMemoryObserver(ctx, actor, func(ctx context.Context) error {
			for _, purpose := range []string{"story_generation", "character_response"} {
				// Reviewed V2 uploads authorize playback, not model derivation.
				for _, permission := range []string{"metadata.read"} {
					g, e := r.LockGovernance(ctx, s)
					if e != nil {
						return e
					}
					if e = r.GrantSource(ctx, s, domain.SourceGrant{GrantID: ingressID("record", c.SourceID+actor+purpose+permission), SourceID: c.SourceID, SourceRevision: 1, ObserverID: actor, Purpose: purpose, Permission: permission, PermissionRevision: g.Revision.PermissionRevision, ValidUntil: state.ValidUntil}); e != nil {
						return e
					}
				}
				if e = r.GrantDisclosure(ctx, s, domain.DisclosureGrant{GrantID: ingressID("record", c.SourceID+actor+purpose+"disclosure"), SourceID: c.SourceID, SourceRevision: 1, ObserverID: actor, Purpose: purpose, AudienceKind: "PUBLIC", ValidUntil: state.ValidUntil}); e != nil {
					return e
				}
			}
			return nil
		})
		if e != nil {
			return domain.SourceManifest{}, e
		}
	}
	ref, e := r.ReadSource(ctx, s, c.SourceID)
	if e != nil {
		return domain.SourceManifest{}, e
	}
	refs := append(append([]domain.SourceRef{}, parents.Sources...), ref)
	return r.SealManifest(ctx, s, domain.ManifestCommand{ManifestID: c.ManifestID, TurnID: c.TurnID, RunID: c.RunID, ContextHash: bodyHash, Sources: refs})
}
