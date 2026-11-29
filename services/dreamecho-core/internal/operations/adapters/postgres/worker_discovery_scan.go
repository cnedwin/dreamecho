package postgres

import (
	"context"
	"errors"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"github.com/jackc/pgx/v5"
)

const workerScanIdleTTL = 5 * time.Minute

// job_id is scoped, not globally unique. turn_id is globally unique and there
// is exactly one TURN_EXECUTION job per turn, so these form a strict total key.
type workerScanKey struct {
	availableAt   time.Time
	jobID, turnID string
}
type workerScanCursor struct {
	serviceLogin, region string
	cutoffAt             time.Time
	upper, after         workerScanKey
	progressAt           time.Time
}
type workerScanRow struct {
	locator domain.WorkerLocator
	key     workerScanKey
}

func (c workerScanCursor) matches(w domain.WorkerDiscoveryWitness) bool {
	return c.serviceLogin == w.ServiceLogin && c.region == w.Region
}

const workerScanEligible = `j.worker_service_login=$1 AND j.region=$2 AND j.job_kind='TURN_EXECUTION' AND j.available_at<=$3 AND (j.state='PENDING' OR (j.state='LEASED' AND j.lease_until<=$3))`

func openWorkerSweep(ctx context.Context, tx pgx.Tx, w domain.WorkerDiscoveryWitness) (*workerScanCursor, error) {
	c := &workerScanCursor{serviceLogin: w.ServiceLogin, region: w.Region, cutoffAt: w.ClockAt}
	err := tx.QueryRow(ctx, `SELECT j.available_at,j.job_id,j.turn_id FROM dreamecho_operations.jobs j WHERE `+workerScanEligible+` ORDER BY j.available_at DESC,j.job_id DESC,j.turn_id DESC LIMIT 1`, w.ServiceLogin, w.Region, w.ClockAt).Scan(&c.upper.availableAt, &c.upper.jobID, &c.upper.turnID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}
func readWorkerScanPage(ctx context.Context, tx pgx.Tx, c workerScanCursor, limit uint32) ([]workerScanRow, error) {
	query := `SELECT j.tenant_id,j.principal_id,j.region,j.instance_id,j.branch_id,j.turn_id,j.run_id,l.commit_key,l.input_fingerprint,j.job_id,j.available_at FROM dreamecho_operations.jobs j JOIN dreamecho_operations.resource_locators l ON l.tenant_id=j.tenant_id AND l.principal_id=j.principal_id AND l.region=j.region AND l.instance_id=j.instance_id AND l.branch_id=j.branch_id AND l.turn_id=j.turn_id AND l.run_id=j.run_id AND l.resource_kind='RUN' WHERE ` + workerScanEligible + ` AND (j.available_at,j.job_id,j.turn_id)<=($4,$5,$6)`
	values := []any{c.serviceLogin, c.region, c.cutoffAt, c.upper.availableAt, c.upper.jobID, c.upper.turnID}
	if c.after == (workerScanKey{}) {
		query += ` ORDER BY j.available_at,j.job_id,j.turn_id LIMIT $7`
	} else {
		query += ` AND (j.available_at,j.job_id,j.turn_id)>($7,$8,$9) ORDER BY j.available_at,j.job_id,j.turn_id LIMIT $10`
		values = append(values, c.after.availableAt, c.after.jobID, c.after.turnID)
	}
	values = append(values, limit)
	rows, err := tx.Query(ctx, query, values...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := make([]workerScanRow, 0, limit)
	for rows.Next() {
		var row workerScanRow
		j := &row.locator
		if err = rows.Scan(&j.Scope.TenantID, &j.Scope.PrincipalID, &j.Scope.Region, &j.Scope.InstanceID, &j.Scope.BranchID, &j.Identity.TurnID, &j.Identity.RunID, &j.Identity.CommitKey, &j.Identity.InputFingerprint, &j.JobID, &row.key.availableAt); err != nil {
			return nil, err
		}
		row.key.jobID = j.JobID
		row.key.turnID = j.Identity.TurnID
		page = append(page, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return page, nil
}
