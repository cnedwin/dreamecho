package postgres

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrQueryBudget is returned before a query reaches PostgreSQL. It is not a
// statement cancellation, rollback receipt, or evidence that COMMIT failed.
var ErrQueryBudget = errors.New("optional PostgreSQL query admission budget exhausted")

type queryBudgetKey struct{}
type queryBudget struct {
	maximum int32
	started atomic.Int32
	until   time.Time
}

// WithQueryBudget limits optional reads inside the current Core transaction.
// It never starts/retries a transaction or changes RLS, role, or observer scope.
// Exec remains available for the existing observer's mandatory scope restoration;
// a caller must not use this helper to limit a business mutation or COMMIT.
func WithQueryBudget(ctx context.Context, maximum int, admissionWindow time.Duration) (context.Context, error) {
	if ctx == nil || ctx.Value(queryBudgetKey{}) != nil || maximum < 1 || maximum > 1024 || admissionWindow <= 0 || admissionWindow > time.Second {
		return nil, errors.New("invalid optional query budget")
	}
	if _, err := Session(ctx); err != nil {
		return nil, err
	}
	return context.WithValue(ctx, queryBudgetKey{}, &queryBudget{maximum: int32(maximum), until: time.Now().Add(admissionWindow)}), nil
}

func (b *queryBudget) take() error {
	if !time.Now().Before(b.until) {
		return ErrQueryBudget
	}
	for {
		prior := b.started.Load()
		if prior >= b.maximum {
			return ErrQueryBudget
		}
		if b.started.CompareAndSwap(prior, prior+1) {
			return nil
		}
	}
}

type budgetExecutor struct {
	base   Executor
	budget *queryBudget
}

func executorWithBudget(ctx context.Context, base Executor) Executor {
	if b, ok := ctx.Value(queryBudgetKey{}).(*queryBudget); ok {
		return budgetExecutor{base: base, budget: b}
	}
	return base
}

func (b budgetExecutor) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return b.base.Exec(ctx, sql, args...)
}
func (b budgetExecutor) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := b.budget.take(); err != nil {
		return nil, err
	}
	return b.base.Query(ctx, sql, args...)
}
func (b budgetExecutor) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := b.budget.take(); err != nil {
		return failedRow{err}
	}
	return b.base.QueryRow(ctx, sql, args...)
}
