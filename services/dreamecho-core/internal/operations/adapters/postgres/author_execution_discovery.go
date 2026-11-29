package postgres

import (
	"context"
	"sync"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuthorExecutionDiscovery struct {
	pool      *pgxpool.Pool
	gate      sync.Mutex
	afterTime time.Time
	afterID   string
}

func NewAuthorExecutionDiscovery(pool *pgxpool.Pool) *AuthorExecutionDiscovery {
	return &AuthorExecutionDiscovery{pool: pool}
}

var _ ports.AuthorExecutionDiscovery = (*AuthorExecutionDiscovery)(nil)

const authorDiscoveryWitness = `SELECT discovery_login::text,execution_login::text,service_key,region,service_version,clock_timestamp()FROM dreamecho_operations.author_execution_services WHERE discovery_login::text=session_user::text AND is_current AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_roles r WHERE(r.rolsuper OR r.rolbypassrls OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication)AND pg_has_role(session_user,r.oid,'MEMBER'))AND NOT pg_has_role(session_user,'dreamecho_core','MEMBER')AND NOT pg_has_role(session_user,'dreamecho_migration_owner','MEMBER')AND NOT pg_has_role(session_user,'dreamecho_runtime','MEMBER')ORDER BY region,service_key LIMIT 1`

func authorDiscoveryRead(ctx context.Context, tx pgx.Tx) (domain.AuthorExecutionDiscoveryWitness, error) {
	var w domain.AuthorExecutionDiscoveryWitness
	e := tx.QueryRow(ctx, authorDiscoveryWitness).Scan(&w.DiscoveryLogin, &w.ExecutionLogin, &w.ServiceKey, &w.Region, &w.ServiceVersion, &w.ClockAt)
	return w, authorExecutionMissing(e)
}
func (d *AuthorExecutionDiscovery) DiscoveryWitness(ctx context.Context) (domain.AuthorExecutionDiscoveryWitness, error) {
	if d == nil || d.pool == nil {
		return domain.AuthorExecutionDiscoveryWitness{}, domain.ErrAuthorExecutionUnavailable
	}
	tx, e := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return domain.AuthorExecutionDiscoveryWitness{}, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SET LOCAL ROLE dreamecho_job_discovery`); e != nil {
		return domain.AuthorExecutionDiscoveryWitness{}, e
	}
	w, e := authorDiscoveryRead(ctx, tx)
	if e != nil {
		return w, e
	}
	if e = tx.Commit(ctx); e != nil {
		return domain.AuthorExecutionDiscoveryWitness{}, e
	}
	return w, nil
}
func (d *AuthorExecutionDiscovery) Discover(ctx context.Context, limit uint32) ([]domain.AuthorExecutionLocator, error) {
	if d == nil || d.pool == nil || limit < 1 || limit > 32 {
		return nil, domain.ErrAuthorExecutionInvalid
	}
	d.gate.Lock()
	defer d.gate.Unlock()
	tx, e := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SET LOCAL ROLE dreamecho_job_discovery`); e != nil {
		return nil, e
	}
	w, e := authorDiscoveryRead(ctx, tx)
	if e != nil {
		return nil, e
	}
	read := func(after time.Time, id string) ([]domain.AuthorExecutionLocator, time.Time, string, error) {
		rows, e := tx.Query(ctx, `SELECT tenant_id,principal_id,region,task_id,operation_id,available_at FROM dreamecho_operations.author_execution_tasks WHERE region=$1 AND service_key=$2 AND state IN('PENDING','LEASED','RECONCILING')AND available_at<=clock_timestamp()AND(state IN('PENDING','RECONCILING') OR lease_until<=clock_timestamp() OR deadline_at<=clock_timestamp())AND(available_at,task_id)>($3::timestamptz,$4::text)ORDER BY available_at,task_id LIMIT $5`, w.Region, w.ServiceKey, after, id, limit)
		if e != nil {
			return nil, time.Time{}, "", e
		}
		defer rows.Close()
		out := []domain.AuthorExecutionLocator{}
		lastTime, lastID := after, id
		for rows.Next() {
			var l domain.AuthorExecutionLocator
			if e = rows.Scan(&l.Scope.TenantID, &l.Scope.PrincipalID, &l.Scope.Region, &l.TaskID, &l.OperationID, &lastTime); e != nil {
				return nil, time.Time{}, "", e
			}
			lastID = l.TaskID
			out = append(out, l)
		}
		return out, lastTime, lastID, rows.Err()
	}
	after := d.afterTime
	if after.IsZero() {
		after = time.Unix(0, 0).UTC()
	}
	out, next, id, e := read(after, d.afterID)
	if e != nil {
		return nil, e
	}
	if len(out) == 0 && d.afterID != "" {
		out, next, id, e = read(time.Unix(0, 0).UTC(), "")
		if e != nil {
			return nil, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	d.afterTime, d.afterID = next, id
	return out, nil
}
