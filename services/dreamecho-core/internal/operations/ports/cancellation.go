package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type CancellationStore interface {
	ClaimCancellation(context.Context, domain.CancellationClaim) (domain.CancellationClaim, error)
	FindCancellation(context.Context, domain.Scope, string, string) (domain.CancellationClaim, error)
}
