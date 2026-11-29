package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
)

// An empty database observer can read public rows only. Core may narrow that
// transaction to one already authorized observer, never widen an actor-scoped
// transaction or switch it to a second actor. No Runtime-facing API exposes it.
func withMemoryObserver(ctx context.Context, observer string, fn func(context.Context) error) error {
	if !domain.PreferenceID(observer, "character") || fn == nil {
		return domain.ErrInvalid
	}
	err := platform.WithinObserver(ctx, observer, fn)
	if errors.Is(err, platform.ErrObserverScope) {
		return domain.ErrBlocked
	}
	return err
}
