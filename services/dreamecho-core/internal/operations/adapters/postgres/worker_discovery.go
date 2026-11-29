package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type WorkerDiscovery struct {
	pool     *pgxpool.Pool
	scanGate chan struct{}
	cursor   *workerScanCursor
}

// A safe login can still reach a privileged group through SET ROLE. Inspect
// the entire membership closure, independently of the currently selected role.
const workerDiscoveryWitnessQuery = `SELECT service_login,region,clock_timestamp()
 FROM dreamecho_operations.worker_services
 WHERE service_login=session_user AND active
 AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_roles r
  WHERE (r.rolsuper OR r.rolbypassrls OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication)
  AND pg_has_role(session_user,r.oid,'MEMBER'))
 AND NOT pg_has_role(session_user,'dreamecho_core','MEMBER')
 AND NOT pg_has_role(session_user,'dreamecho_migration_owner','MEMBER')
 AND NOT pg_has_role(session_user,'dreamecho_runtime','MEMBER')`

var _ ports.WorkerDiscovery = (*WorkerDiscovery)(nil)

func NewWorkerDiscovery(pool *pgxpool.Pool) *WorkerDiscovery {
	return &WorkerDiscovery{pool: pool, scanGate: make(chan struct{}, 1)}
}
func (d *WorkerDiscovery) DiscoveryWitness(ctx context.Context) (domain.WorkerDiscoveryWitness, error) {
	if d == nil || d.pool == nil {
		return domain.WorkerDiscoveryWitness{}, domain.ErrInvalid
	}
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.WorkerDiscoveryWitness{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SET LOCAL ROLE dreamecho_job_discovery`); err != nil {
		return domain.WorkerDiscoveryWitness{}, err
	}
	var out domain.WorkerDiscoveryWitness
	err = tx.QueryRow(ctx, workerDiscoveryWitnessQuery).Scan(&out.ServiceLogin, &out.Region, &out.ClockAt)
	if err != nil {
		return domain.WorkerDiscoveryWitness{}, missing(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.WorkerDiscoveryWitness{}, err
	}
	return out, nil
}
func (d *WorkerDiscovery) Discover(ctx context.Context, limit uint32) ([]domain.WorkerLocator, error) {
	if d == nil || d.pool == nil || d.scanGate == nil || limit < 1 || limit > 32 {
		return nil, domain.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Only scan metadata is serialized. Waiting does not consume a connection,
	// hold a row lock or outlive the caller's cancellation.
	select {
	case d.scanGate <- struct{}{}:
		defer func() { <-d.scanGate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, `SET LOCAL ROLE dreamecho_job_discovery`); err != nil {
		return nil, err
	}
	var witness domain.WorkerDiscoveryWitness
	if err = tx.QueryRow(ctx, workerDiscoveryWitnessQuery).Scan(&witness.ServiceLogin, &witness.Region, &witness.ClockAt); err != nil {
		return nil, missing(err)
	}
	next := d.cursor
	if next != nil {
		copy := *next
		next = &copy
	}
	if next == nil || !next.matches(witness) || time.Since(next.progressAt) >= workerScanIdleTTL {
		next, err = openWorkerSweep(ctx, tx, witness)
		if err != nil {
			return nil, err
		}
	}
	page := []workerScanRow{}
	if next != nil {
		page, err = readWorkerScanPage(ctx, tx, *next, limit)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 && next.after != (workerScanKey{}) {
			// One bounded wrap only. New arrivals cannot move the old sweep's
			// frozen upper edge and postpone returning to its head forever.
			next, err = openWorkerSweep(ctx, tx, witness)
			if err != nil {
				return nil, err
			}
			if next != nil {
				page, err = readWorkerScanPage(ctx, tx, *next, limit)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	// No cursor or page escapes an unconfirmed COMMIT, including a real lost
	// server acknowledgement. Retrying a read can repeat metadata, never a send.
	out := make([]domain.WorkerLocator, 0, len(page))
	if len(page) == 0 {
		d.cursor = nil
	} else {
		next.after = page[len(page)-1].key
		next.progressAt = time.Now()
		d.cursor = next
		for _, row := range page {
			out = append(out, row.locator)
		}
	}
	return out, nil
}
