package ports

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
)

// PrivatePlaytestChoiceRepository reads within the caller's existing unit of work.
// It is optional for repositories serving only the original V1 entry lane.
type PrivatePlaytestChoiceRepository interface {
	ReadPrivatePlaytestChoiceBindings(context.Context, Scope) ([]domain.PrivatePlaytestChoiceBinding, error)
}
