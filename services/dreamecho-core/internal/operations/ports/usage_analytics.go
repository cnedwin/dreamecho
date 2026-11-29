package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

type UsageAnalyticsStore interface {
	RecordUsageEvent(context.Context, domain.Scope, domain.UsageEventCommand) (domain.UsageEventReceipt, error)
	ReadUsageReport(context.Context, domain.InspectionOperator, domain.UsageReportQuery) (domain.UsageReport, error)
}
