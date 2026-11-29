package ports

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"time"
)

// This port only uses the caller's guarded UOW. Fresh funding/source reads
// precede world controls. Quote-owner control follows ALL actual purpose
// controls and never uses the future funding G. No method reserves funds/quota.
type PerformanceQuoteStore interface {
	ReadFundingInputs(context.Context, ChargeActor) (domain.PerformanceAccountRows, error)
	InspectOriginalPerformanceQuote(context.Context, ChargeActor, domain.PerformanceQuoteOriginalQuery) (domain.PerformanceQuoteOriginal, error)
	LockPerformanceQuoteOwner(context.Context, ChargeActor) error
	ReadPerformanceQuoteClock(context.Context) (time.Time, error)
	// Installed authorized namespace + absent row is zero. Missing namespace,
	// unavailable reader or malformed evidence is an error, never zero success.
	ReadPerformanceQuotaUsage(context.Context, ChargeActor, []domain.PerformanceQuotaWindowKey) ([]domain.PerformanceQuotaUsage, error)
	AppendPerformanceQuote(context.Context, ChargeActor, domain.PersistPerformanceQuote) (domain.PerformanceQuoteOriginal, error)
}
