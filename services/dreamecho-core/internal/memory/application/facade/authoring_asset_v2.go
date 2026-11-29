package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
)

type AuthoringAssetUse = domain.AuthoringAssetUse

func (s *Service) CreateAuthoringAssetUse(ctx context.Context, v Scope, c AuthoringAssetUse) (SourceManifest, error) {
	if !s.ready(v) || !typedID(c.SourceID, "source") || !typedID(c.ManifestID, "manifest") || !typedID(c.BindingID, "assetbinding") || !typedID(c.AssetID, "asset") || !typedID(c.TurnID, "turn") || !typedID(c.RunID, "run") || c.AssetVersion < 1 || c.AssetVersion > 9007199254740991 || !digest.MatchString(c.ContentHash) || !digest.MatchString(c.LicenseVersion) || len(c.SourceManifest) > 262144 || len(c.Audience) > 32768 {
		return SourceManifest{}, ErrInvalid
	}
	r, ok := s.repository.(ports.AuthoringAssetRepository)
	if !ok {
		return SourceManifest{}, ErrBlocked
	}
	return r.CreateAuthoringAssetUse(ctx, v, c)
}
