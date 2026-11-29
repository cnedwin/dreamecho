package composition

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"strconv"
	"time"
)

// This UOW accepts only an actual database lease locator. Scope is reread from
// immutable job/entry metadata; caller-provided principals or Subjects do not exist.
type PlaytestCleanupUnitOfWork struct {
	pool    *pgxpool.Pool
	manager *platform.Manager
}

func NewPlaytestCleanupUnitOfWork(ctx context.Context, p *pgxpool.Pool) (*PlaytestCleanupUnitOfWork, error) {
	if e := ValidateApplicationConnection(ctx, p); e != nil {
		return nil, e
	}
	m, e := platform.NewManager(p, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 5 * time.Second, TransactionTimeout: 6 * time.Second})
	if e != nil {
		return nil, e
	}
	return &PlaytestCleanupUnitOfWork{p, m}, nil
}

var _ ports.CleanupUnitOfWork = (*PlaytestCleanupUnitOfWork)(nil)

func (u *PlaytestCleanupUnitOfWork) WithinCleanup(ctx context.Context, w domain.CleanupWork, fn func(context.Context) error) (domain.Knowledge, error) {
	if u == nil || u.pool == nil || fn == nil {
		return domain.KnownNotCommitted, domain.ErrCleanupLease
	}
	tx, e := u.pool.Begin(ctx)
	if e != nil {
		return domain.KnownNotCommitted, e
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(ctx, `SET LOCAL ROLE dreamecho_core`); e != nil {
		return domain.KnownNotCommitted, e
	}
	var scope platform.Scope
	e = tx.QueryRow(ctx, `SELECT j.tenant_id,j.viewer_principal_id,j.region,coalesce(b.instance_id,''),coalesce(b.branch_id,'') FROM dreamecho_operations.playtest_cleanup_jobs j LEFT JOIN dreamecho_world.instance_entry_bindings b ON b.tenant_id=j.tenant_id AND b.principal_id=j.viewer_principal_id AND b.region=j.region AND b.grant_id=j.grant_id AND b.grant_author_principal_id=j.author_principal_id WHERE j.job_id=$1 AND j.lease_id=$2 AND j.fence=$3 AND j.state='LEASED' AND j.service_login=session_user AND j.lease_until>clock_timestamp()`, w.JobID, w.LeaseID, w.Fence).Scan(&scope.TenantID, &scope.PrincipalID, &scope.Region, &scope.InstanceID, &scope.BranchID)
	if e != nil {
		return domain.KnownNotCommitted, domain.ErrCleanupLease
	}
	if e = tx.Commit(ctx); e != nil {
		return domain.Knowledge(platform.ClassifyCommitError(e)), e
	}
	k, e := u.manager.Within(ctx, scope, func(c context.Context) error {
		st, _ := platform.Session(c)
		// Shared pair precedes job/content/branch locks even after account expiry.
		if _, e := st.Exec(c, `SELECT dreamecho_identity.lock_playtest_read_scope($1,$2,$3)`, scope.TenantID, scope.PrincipalID, scope.Region); e != nil {
			return e
		}
		var matched bool
		e := st.QueryRow(c, `SELECT true FROM dreamecho_operations.playtest_cleanup_jobs WHERE job_id=$1 AND lease_id=$2 AND fence=$3 AND state='LEASED' AND service_login=session_user AND lease_until>clock_timestamp() FOR UPDATE`, w.JobID, w.LeaseID, w.Fence).Scan(&matched)
		if e != nil || !matched {
			return domain.ErrCleanupLease
		}
		if _, e = st.Exec(c, `SELECT set_config('dreamecho.cleanup_job_id',$1,true),set_config('dreamecho.cleanup_lease_id',$2,true),set_config('dreamecho.cleanup_fence',$3,true)`, w.JobID, w.LeaseID, strconv.FormatUint(w.Fence, 10)); e != nil {
			return e
		}
		if e = fn(c); e != nil {
			return e
		}
		return nil
	})
	return domain.Knowledge(k), e
}
