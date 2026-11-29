package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// A separate read port keeps existing execution stores and their write surface
// unchanged. Unsupported installations fail closed.
type ImageVideoOriginalRecoveryReader interface {
	ReadOriginalRecoveryPage(context.Context, domain.Scope, domain.ImageVideoOriginalRecoveryQuery) (domain.ImageVideoOriginalRecoveryPage, error)
}
