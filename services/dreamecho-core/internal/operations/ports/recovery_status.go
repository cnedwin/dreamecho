package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// RecoveryStatusReader is an optional read capability on Store. Implementations
// reuse the caller's scoped transaction and read only operations metadata.
type RecoveryStatusReader interface {
	ReadRecoveryStatus(context.Context, domain.Scope, domain.Identity) (domain.RecoveryStatus, error)
}
