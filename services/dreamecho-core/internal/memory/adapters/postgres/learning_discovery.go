package postgres

import (
	"context"
	"errors"
	"time"

	"dreamecho.local/core/internal/memory/domain"
	"dreamecho.local/core/internal/memory/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// This connection has column-only assigned metadata access. It cannot read the
// command, any dialogue body, an actor profile, or produce an execution permit.
type LearningDiscovery struct {
	pool   *pgxpool.Pool
	gate   chan struct{}
	cursor *learningDiscoveryCursor
}
type learningDiscoveryKey struct {
	at            time.Time
	jobID, turnID string
}
type learningDiscoveryCursor struct {
	login, region string
	cutoff        time.Time
	upper, after  learningDiscoveryKey
	progress      time.Time
}

var _ ports.LearningJobDiscovery = (*LearningDiscovery)(nil)

func NewLearningDiscovery(pool *pgxpool.Pool) *LearningDiscovery {
	return &LearningDiscovery{pool: pool, gate: make(chan struct{}, 1)}
}

func (d *LearningDiscovery) DiscoverLearning(ctx context.Context, login, region string, limit uint32) ([]domain.LearningJobLocator, error) {
	if d == nil || d.pool == nil || d.gate == nil || login == "" || region == "" || limit < 1 || limit > 32 {
		return nil, domain.ErrInvalid
	}
	select {
	case d.gate <- struct{}{}:
		defer func() { <-d.gate }()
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
	if _, err = tx.Exec(ctx, "SET LOCAL ROLE dreamecho_job_discovery"); err != nil {
		return nil, err
	}
	var actual string
	var safe bool
	var now time.Time
	err = tx.QueryRow(ctx, `SELECT session_user::text,NOT EXISTS(SELECT 1 FROM pg_catalog.pg_roles r WHERE (r.rolsuper OR r.rolbypassrls OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication) AND pg_has_role(session_user,r.oid,'MEMBER')) AND NOT pg_has_role(session_user,'dreamecho_core','MEMBER') AND NOT pg_has_role(session_user,'dreamecho_migration_owner','MEMBER') AND NOT pg_has_role(session_user,'dreamecho_runtime','MEMBER'),clock_timestamp()`).Scan(&actual, &safe, &now)
	if err != nil {
		return nil, err
	}
	if !safe || actual != login {
		return nil, domain.ErrBlocked
	}
	c := d.cursor
	if c != nil {
		copy := *c
		c = &copy
	}
	const eligible = "service_login=$1 AND region=$2 AND available_at<=$3 AND (state='PENDING' OR(state='LEASED' AND lease_until<=$3))"
	open := func() error {
		c = &learningDiscoveryCursor{login: login, region: region, cutoff: now, progress: now}
		e := tx.QueryRow(ctx, "SELECT available_at,job_id,turn_id FROM dreamecho_memory.learning_jobs WHERE "+eligible+" ORDER BY available_at DESC,job_id DESC,turn_id DESC LIMIT 1", login, region, now).Scan(&c.upper.at, &c.upper.jobID, &c.upper.turnID)
		if errors.Is(e, pgx.ErrNoRows) {
			c = nil
			return nil
		}
		return e
	}
	if c == nil || c.login != login || c.region != region || now.Sub(c.progress) >= 5*time.Minute {
		if err = open(); err != nil {
			return nil, err
		}
	}
	out := []domain.LearningJobLocator{}
	if c != nil {
		query := "SELECT tenant_id,principal_id,region,instance_id,branch_id,job_id,turn_id,run_id,commit_key,input_fingerprint,available_at FROM dreamecho_memory.learning_jobs WHERE " + eligible + " AND(available_at,job_id,turn_id)<=($4,$5,$6)"
		values := []any{login, region, c.cutoff, c.upper.at, c.upper.jobID, c.upper.turnID}
		if c.after != (learningDiscoveryKey{}) {
			query += " AND(available_at,job_id,turn_id)>($7,$8,$9)"
			values = append(values, c.after.at, c.after.jobID, c.after.turnID)
		}
		if len(values) == 6 {
			query += " ORDER BY available_at,job_id,turn_id LIMIT $7"
		} else {
			query += " ORDER BY available_at,job_id,turn_id LIMIT $10"
		}
		values = append(values, limit)
		rows, e := tx.Query(ctx, query, values...)
		if e != nil {
			return nil, e
		}
		for rows.Next() {
			var x domain.LearningJobLocator
			var at time.Time
			if e = rows.Scan(&x.Scope.TenantID, &x.Scope.PrincipalID, &x.Scope.Region, &x.Scope.InstanceID, &x.Scope.BranchID, &x.JobID, &x.TurnID, &x.RunID, &x.CommitKey, &x.InputFingerprint, &at); e != nil {
				rows.Close()
				return nil, e
			}
			out = append(out, x)
			c.after = learningDiscoveryKey{at, x.JobID, x.TurnID}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		if len(out) == 0 || len(out) < int(limit) || c.after == c.upper {
			c = nil
		} else {
			c.progress = now
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	d.cursor = c
	return out, nil
}
