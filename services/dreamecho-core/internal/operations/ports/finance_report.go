package ports

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
)

// Separate permissioned report. An OPERATOR role alone is insufficient.
type FinanceReportStore interface {
	ReadFinanceReport(context.Context, domain.InspectionOperator) (domain.FinanceReport, error)
}
