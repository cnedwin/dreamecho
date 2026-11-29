package ports

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
)

type PlaytestCharacterBootstrapStore interface {
	ReadPrivatePlaytestCharacterBootstraps(context.Context, domain.Scope, string, domain.PlaytestViewerBinding) ([]domain.PlaytestCharacterBootstrap, error)
}
