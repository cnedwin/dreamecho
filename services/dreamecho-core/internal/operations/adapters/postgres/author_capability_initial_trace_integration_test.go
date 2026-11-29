//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"strings"
	"sync/atomic"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
)

// Trace the real transaction result before application error normalization.
type initialTracingUOW struct {
	base    ports.UnitOfWork
	t       *testing.T
	ordinal atomic.Int64
}

func (u *initialTracingUOW) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	n := u.ordinal.Add(1)
	knowledge, outer := u.base.Within(ctx, scope, func(tx context.Context) error {
		err := fn(tx)
		if err != nil {
			u.t.Logf("initial transaction %d: %T: %v", n, err, err)
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				u.t.Logf("initial SQL state=%s message=%s", pgErr.Code, pgErr.Message)
				for _, frame := range strings.Split(pgErr.Where, "\n") {
					if strings.HasPrefix(frame, "PL/pgSQL function ") {
						u.t.Log(frame)
					}
				}
			}
		}
		return err
	})
	if outer != nil {
		var pgErr *pgconn.PgError
		if errors.As(outer, &pgErr) {
			u.t.Logf("initial transaction %d outer SQL state=%s message=%s", n, pgErr.Code, pgErr.Message)
		}
	}
	return knowledge, outer
}
