package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type CleanupStore interface {
	DiscoverCleanup(context.Context, int) ([]string, error)
	ClaimCleanup(context.Context, string, string) (domain.CleanupWork, domain.Knowledge, error)
	InspectCleanup(context.Context, string) (domain.CleanupStatus, error)
	CompleteCleanup(context.Context, domain.CleanupWork) (domain.CleanupReceipt, error)
}
type CleanupUnitOfWork interface {
	WithinCleanup(context.Context, domain.CleanupWork, func(context.Context) error) (domain.Knowledge, error)
}
