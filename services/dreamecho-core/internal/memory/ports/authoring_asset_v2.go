package ports

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
)

type AuthoringAssetRepository interface {
	CreateAuthoringAssetUse(context.Context, domain.Scope, domain.AuthoringAssetUse) (domain.SourceManifest, error)
}
