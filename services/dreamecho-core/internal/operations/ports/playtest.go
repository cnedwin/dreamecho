package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// Counts real accepted turns under the caller's branch lock. A replay is
// resolved before this check and does not consume the budget again.
type PlaytestTurnCounter interface {
	CountPlaytestAcceptedTurns(context.Context, domain.Scope) (uint64, error)
}
