// Package postgres provides transaction plumbing to module adapters. Business
// rules and lock-rank orchestration belong to application facades, not this package.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CommitKnowledge string

const (
	Committed         CommitKnowledge = "COMMITTED"
	KnownNotCommitted CommitKnowledge = "KNOWN_NOT_COMMITTED"
	UnknownCommit     CommitKnowledge = "RECONCILING"
)

// Scope comes from an authenticated, object-authorized Core application command.
// It is not a public request body or a Runtime-supplied permission assertion.
type Scope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID, ObserverID string }

var opaqueSuffix = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)

func typedID(id, kind string) bool {
	prefix := "de_" + kind + "_"
	return len(id) == len(prefix)+26 && id[:len(prefix)] == prefix && opaqueSuffix.MatchString(id[len(prefix):])
}
func (s Scope) Validate() error {
	if !typedID(s.TenantID, "tenant") || !typedID(s.PrincipalID, "principal") || len(s.Region) < 1 || len(s.Region) > 64 {
		return errors.New("invalid authenticated scope")
	}
	if (s.InstanceID == "") != (s.BranchID == "") {
		return errors.New("instance and branch scope must be paired")
	}
	if s.InstanceID != "" && (!typedID(s.InstanceID, "instance") || !typedID(s.BranchID, "branch")) {
		return errors.New("invalid object scope")
	}
	if s.ObserverID != "" && (s.InstanceID == "" || !typedID(s.ObserverID, "character")) {
		return errors.New("invalid observer scope")
	}
	return nil
}

type Options struct{ LockTimeout, StatementTimeout, TransactionTimeout time.Duration }

func DefaultOptions() Options {
	return Options{250 * time.Millisecond, 1500 * time.Millisecond, 2 * time.Second}
}

type Manager struct {
	pool    *pgxpool.Pool
	options Options
}

func NewManager(pool *pgxpool.Pool, options Options) (*Manager, error) {
	if pool == nil || options.LockTimeout <= 0 || options.StatementTimeout < options.LockTimeout || options.TransactionTimeout < options.StatementTimeout {
		return nil, errors.New("invalid PostgreSQL transaction options")
	}
	return &Manager{pool, options}, nil
}

// ClassifyCommitError is conservative: once Commit has been invoked, only an
// acknowledged success or an actual server rollback/error response is definitive.
// A deadline, lost connection or unreadable response never releases reservations.
func ClassifyCommitError(err error) CommitKnowledge {
	if err == nil {
		return Committed
	}
	if errors.Is(err, pgx.ErrTxCommitRollback) {
		return KnownNotCommitted
	}
	var server *pgconn.PgError
	if errors.As(err, &server) {
		return KnownNotCommitted
	}
	return UnknownCommit
}

type sessionKey struct{}
type transactionSession struct {
	tx      pgx.Tx
	active  atomic.Bool
	mu      sync.Mutex
	pending int
	scope   Scope
	staged  *Scope
}
type Executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

var errExpiredSession = errors.New("transaction session unavailable or already closed")

func Session(ctx context.Context) (Executor, error) {
	session, ok := ctx.Value(sessionKey{}).(*transactionSession)
	if !ok || !session.active.Load() {
		return nil, errExpiredSession
	}
	return executorWithBudget(ctx, session), nil
}
func (s *transactionSession) Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	if !s.begin() {
		return pgconn.CommandTag{}, errExpiredSession
	}
	defer s.end()
	return s.tx.Exec(ctx, query, args...)
}
func (s *transactionSession) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	if !s.begin() {
		return nil, errExpiredSession
	}
	rows, err := s.tx.Query(ctx, query, args...)
	if err != nil {
		s.end()
		return nil, err
	}
	return &trackedRows{Rows: rows, done: s.end}, nil
}

type failedRow struct{ err error }

func (r failedRow) Scan(...any) error { return r.err }
func (s *transactionSession) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	if !s.begin() {
		return failedRow{errExpiredSession}
	}
	return &trackedRow{row: s.tx.QueryRow(ctx, query, args...), done: s.end}
}

// Within never retries a callback or a COMMIT. Module adapters share its scoped
// transaction through context, so their application facades expose no SQL API.
func (m *Manager) Within(ctx context.Context, scope Scope, fn func(context.Context) error) (CommitKnowledge, error) {
	if err := scope.Validate(); err != nil {
		return KnownNotCommitted, err
	}
	if fn == nil {
		return KnownNotCommitted, errors.New("transaction callback is required")
	}
	if ctx.Value(sessionKey{}) != nil {
		return KnownNotCommitted, errors.New("nested unit of work is forbidden")
	}
	if err := ctx.Err(); err != nil {
		return KnownNotCommitted, err
	}
	txctx, cancel := context.WithTimeout(ctx, m.options.TransactionTimeout)
	defer cancel()
	tx, err := m.pool.BeginTx(txctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return KnownNotCommitted, err
	}
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(txctx, "SET LOCAL ROLE dreamecho_core"); err != nil {
		return KnownNotCommitted, err
	}
	lockms := m.options.LockTimeout.Milliseconds()
	statementms := m.options.StatementTimeout.Milliseconds()
	if deadline, ok := txctx.Deadline(); ok {
		remaining := time.Until(deadline).Milliseconds()
		if remaining < 1 {
			return KnownNotCommitted, context.DeadlineExceeded
		}
		if statementms > remaining {
			statementms = remaining
		}
		if lockms > statementms {
			lockms = statementms
		}
	}
	_, err = tx.Exec(txctx, `SELECT set_config('dreamecho.tenant_id',$1,true),set_config('dreamecho.principal_id',$2,true),set_config('dreamecho.region',$3,true),set_config('dreamecho.instance_id',$4,true),set_config('dreamecho.branch_id',$5,true),set_config('dreamecho.observer_id',$6,true),set_config('lock_timeout',$7,true),set_config('statement_timeout',$8,true)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, scope.ObserverID, strconv.FormatInt(lockms, 10)+"ms", strconv.FormatInt(statementms, 10)+"ms")
	if err != nil {
		return KnownNotCommitted, err
	}
	session := &transactionSession{tx: tx, scope: scope}
	session.active.Store(true)
	defer session.active.Store(false)
	err = fn(context.WithValue(txctx, sessionKey{}, session))
	target, finishErr := session.finish()
	if err != nil {
		return KnownNotCommitted, err
	}
	if finishErr != nil {
		return KnownNotCommitted, finishErr
	}
	if target != nil {
		if err = deferredBarrier(txctx, tx, scope, *target); err != nil {
			return KnownNotCommitted, err
		}
	}
	err = tx.Commit(txctx)
	knowledge := ClassifyCommitError(err)
	if err != nil {
		return knowledge, fmt.Errorf("transaction commit %s: %w", knowledge, err)
	}
	return knowledge, nil
}
