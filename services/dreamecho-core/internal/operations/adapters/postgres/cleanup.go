package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PlaytestCleanupStore struct{ pool *pgxpool.Pool }

func NewPlaytestCleanupStore(p *pgxpool.Pool) *PlaytestCleanupStore { return &PlaytestCleanupStore{p} }

var _ ports.CleanupStore = (*PlaytestCleanupStore)(nil)

func cleanupStorageError(e error) error {
	var p *pgconn.PgError
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.ErrCleanupLease
	}
	if errors.As(e, &p) && p.ConstraintName == "cleanup_not_eligible" {
		return errors.Join(domain.ErrCleanupNotEligible, e)
	}
	if errors.As(e, &p) && p.ConstraintName == "cleanup_scope_changed" {
		return errors.Join(domain.ErrCleanupScopeChanged, e)
	}
	return e
}
func (s *PlaytestCleanupStore) begin(ctx context.Context) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, domain.ErrCleanupLease
	}
	tx, e := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, `SET LOCAL ROLE dreamecho_core`); e != nil {
		tx.Rollback(ctx)
		return nil, e
	}
	return tx, nil
}
func (s *PlaytestCleanupStore) DiscoverCleanup(ctx context.Context, n int) ([]string, error) {
	if n < 1 || n > 32 {
		return nil, domain.ErrInvalid
	}
	tx, e := s.begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(context.Background())
	rows, e := tx.Query(ctx, `SELECT job_id FROM dreamecho_operations.playtest_cleanup_jobs WHERE service_login=session_user AND state<>'COMPLETE' AND(state='WAITING' OR lease_until<=clock_timestamp()) ORDER BY last_probed_at NULLS FIRST,job_id LIMIT $1`, n)
	if e != nil {
		return nil, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return nil, e
		}
		ids = append(ids, id)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return ids, nil
}
func (s *PlaytestCleanupStore) ClaimCleanup(ctx context.Context, id, lease string) (domain.CleanupWork, domain.Knowledge, error) {
	tx, e := s.begin(ctx)
	if e != nil {
		return domain.CleanupWork{}, domain.KnownNotCommitted, e
	}
	defer tx.Rollback(context.Background())
	var w domain.CleanupWork
	e = tx.QueryRow(ctx, `UPDATE dreamecho_operations.playtest_cleanup_jobs SET state='LEASED',fence=fence+1,lease_id=$2,lease_until=clock_timestamp()+interval '15 seconds',last_probed_at=clock_timestamp() WHERE job_id=$1 AND service_login=session_user AND state<>'COMPLETE' AND(state='WAITING' OR lease_until<=clock_timestamp()) RETURNING job_id,lease_id,fence`, id, lease).Scan(&w.JobID, &w.LeaseID, &w.Fence)
	if e != nil {
		return domain.CleanupWork{}, domain.KnownNotCommitted, cleanupStorageError(e)
	}
	e = tx.Commit(ctx)
	k := domain.Knowledge(platform.ClassifyCommitError(e))
	if e != nil || k != domain.Committed {
		return domain.CleanupWork{}, k, e
	}
	return w, k, nil
}

const cleanupReceiptColumns = `job_id,grant_id,coalesce(instance_id,''),coalesce(branch_id,''),coalesce(ingress_source_id,''),cause_kind,cause_id,source_ids_hash,fence,source_count,body_rows_deleted,record_rows_cleared,view_rows_cleared,evidence_rows_cleared,completed_at`

func scanCleanupReceipt(row pgx.Row) (domain.CleanupReceipt, error) {
	var r domain.CleanupReceipt
	e := row.Scan(&r.JobID, &r.GrantID, &r.InstanceID, &r.BranchID, &r.IngressSourceID, &r.CauseKind, &r.CauseID, &r.SourceIDsHash, &r.Fence, &r.SourceCount, &r.BodyRowsDeleted, &r.RecordRowsCleared, &r.ViewRowsCleared, &r.EvidenceRowsCleared, &r.CompletedAt)
	r.CompletedAt = r.CompletedAt.UTC()
	return r, e
}
func (s *PlaytestCleanupStore) InspectCleanup(ctx context.Context, id string) (domain.CleanupStatus, error) {
	tx, e := s.begin(ctx)
	if e != nil {
		return domain.CleanupStatus{}, e
	}
	defer tx.Rollback(context.Background())
	var r domain.CleanupStatus
	var lease *string
	e = tx.QueryRow(ctx, `SELECT job_id,state,lease_id,fence,lease_until FROM dreamecho_operations.playtest_cleanup_jobs WHERE job_id=$1 AND service_login=session_user`, id).Scan(&r.JobID, &r.State, &lease, &r.Fence, &r.LeaseUntil)
	if e != nil {
		return domain.CleanupStatus{}, cleanupStorageError(e)
	}
	if lease != nil {
		r.LeaseID = *lease
	}
	if r.LeaseUntil != nil {
		u := r.LeaseUntil.UTC()
		r.LeaseUntil = &u
	}
	if r.State == "COMPLETE" {
		receipt, e := scanCleanupReceipt(tx.QueryRow(ctx, `SELECT `+cleanupReceiptColumns+` FROM dreamecho_operations.playtest_cleanup_receipts WHERE job_id=$1 AND service_login=session_user`, id))
		if e != nil {
			return domain.CleanupStatus{}, e
		}
		r.Receipt = &receipt
	}
	if e = tx.Commit(ctx); e != nil {
		return domain.CleanupStatus{}, e
	}
	return r, nil
}
func (s *PlaytestCleanupStore) CompleteCleanup(ctx context.Context, w domain.CleanupWork) (domain.CleanupReceipt, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return domain.CleanupReceipt{}, e
	}
	r, e := scanCleanupReceipt(tx.QueryRow(ctx, `INSERT INTO dreamecho_operations.playtest_cleanup_receipts(job_id) VALUES($1) RETURNING `+cleanupReceiptColumns, w.JobID))
	return r, cleanupStorageError(e)
}
