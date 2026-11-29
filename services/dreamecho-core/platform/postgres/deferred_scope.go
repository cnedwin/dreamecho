package postgres

import (
	"context"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5"
)

var errDeferredScope = errors.New("invalid deferred transaction scope")
var errOutstandingSQL = errors.New("transaction callback left SQL or rows outstanding")

// StageDeferredScope selects one final constraint-validation scope for this session.
// The caller must establish the target's authorization before invoking it.
func StageDeferredScope(ctx context.Context, expected, target Scope) error {
	s, ok := ctx.Value(sessionKey{}).(*transactionSession)
	if !ok {
		return errExpiredSession
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active.Load() {
		return errExpiredSession
	}
	if s.staged != nil || expected != s.scope || expected.Validate() != nil || target.Validate() != nil || expected.InstanceID == "" || expected.ObserverID != "" || target.ObserverID != "" || expected.TenantID != target.TenantID || expected.PrincipalID != target.PrincipalID || expected.Region != target.Region || expected.InstanceID != target.InstanceID || expected.BranchID == target.BranchID {
		return errDeferredScope
	}
	s.staged = &target
	return nil
}
func (s *transactionSession) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active.Load() {
		return false
	}
	s.pending++
	return true
}
func (s *transactionSession) end() { s.mu.Lock(); s.pending--; s.mu.Unlock() }
func (s *transactionSession) finish() (*Scope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active.Store(false)
	if s.staged != nil && s.pending != 0 {
		return nil, errOutstandingSQL
	}
	return s.staged, nil
}

type trackedRows struct {
	pgx.Rows
	once sync.Once
	done func()
}

// Conn must not expose the transaction's underlying connection outside the
// session lifetime or bypass outstanding-operation tracking.
func (r *trackedRows) Conn() *pgx.Conn { return nil }

func (r *trackedRows) Close() { r.Rows.Close(); r.once.Do(r.done) }
func (r *trackedRows) Next() bool {
	ok := r.Rows.Next()
	if !ok {
		r.once.Do(r.done)
	}
	return ok
}

type trackedRow struct {
	row  pgx.Row
	once sync.Once
	done func()
}

func (r *trackedRow) Scan(dest ...any) error {
	err := r.row.Scan(dest...)
	r.once.Do(r.done)
	return err
}

func currentDeferredScope(ctx context.Context, tx pgx.Tx) (Scope, error) {
	var t, p, r, i, b, o string
	if err := tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.tenant_id',true),''),coalesce(current_setting('dreamecho.principal_id',true),''),coalesce(current_setting('dreamecho.region',true),''),coalesce(current_setting('dreamecho.instance_id',true),''),coalesce(current_setting('dreamecho.branch_id',true),''),coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&t, &p, &r, &i, &b, &o); err != nil {
		return Scope{}, err
	}
	return Scope{t, p, r, i, b, o}, nil
}

func deferredBarrier(ctx context.Context, tx pgx.Tx, parent, target Scope) error {
	current, err := currentDeferredScope(ctx, tx)
	if err != nil {
		return err
	}
	if current != parent {
		return errDeferredScope
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('dreamecho.branch_id',$1,true)`, target.BranchID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
		return err
	}
	current, err = currentDeferredScope(ctx, tx)
	if err != nil {
		return err
	}
	if current != target {
		return errDeferredScope
	}
	_, err = tx.Exec(ctx, `SELECT set_config('dreamecho.branch_id',$1,true)`, parent.BranchID)
	return err
}
