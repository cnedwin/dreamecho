package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// Every method uses the caller's existing scoped Core transaction.
type PerformancePolicyCatalogStore interface {
	LockCatalog(context.Context, domain.Scope, uint64, uint64) error
	InspectOriginal(context.Context, domain.Scope, domain.PerformancePolicyOriginalQuery) (domain.PerformancePolicyWrite, error)
	GetCurrent(context.Context, domain.Scope) (domain.PerformancePolicySnapshot, error)
	Write(context.Context, domain.Scope, domain.PersistPerformancePolicy) (domain.PerformancePolicyWrite, error)
}
