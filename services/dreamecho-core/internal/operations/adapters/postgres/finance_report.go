package postgres

import (
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.FinanceReportStore = (*Store)(nil)

func (s *Store) ReadFinanceReport(ctx context.Context, operator domain.InspectionOperator) (domain.FinanceReport, error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return domain.FinanceReport{}, err
	}
	var raw []byte
	if err = tx.QueryRow(ctx, `SELECT dreamecho_operations.inspect_finance_report($1,$2)`, operator.SessionEpoch, operator.AuthorizationVersion).Scan(&raw); err != nil {
		return domain.FinanceReport{}, usageStorageError(err)
	}
	var report domain.FinanceReport
	if json.Unmarshal(raw, &report) != nil {
		return report, domain.ErrInconsistent
	}
	report.IssuedAt, report.ExpiresAt = report.IssuedAt.UTC(), report.ExpiresAt.UTC()
	return report, nil
}
