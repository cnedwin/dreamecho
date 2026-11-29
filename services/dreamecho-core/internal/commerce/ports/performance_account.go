package ports

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"time"
)

// All methods share the caller-owned actual-actor transaction. No nested commit,
// principal impersonation, provider call, clock supplied by HTTP or wallet effect.
type PerformanceAccountStore interface {
	LockAccount(context.Context, domain.PerformanceActor, string, domain.AccountLockMode) error
	ReadAccount(context.Context, domain.PerformanceActor, string) (domain.PerformanceAccountRows, error)
	ReadPeriod(context.Context, domain.PerformanceActor, string, string) (domain.PerformanceEntitlementPeriod, error)
	ReadClock(context.Context) (time.Time, error)
	InspectOriginal(context.Context, domain.PerformanceActor, domain.PerformanceAccountOriginalQuery) (domain.PerformanceAccountOriginal, error)
	WriteGrant(context.Context, domain.PerformanceActor, domain.PersistEntitlementGrant) (domain.AccountEntitlementWrite, error)
	WriteRevocation(context.Context, domain.PerformanceActor, domain.PersistEntitlementRevocation) (domain.AccountEntitlementWrite, error)
	WritePreferences(context.Context, domain.PerformanceActor, domain.PersistPerformancePreferences) (domain.PerformancePreferenceWrite, error)
}
