//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Capture the actual persisted envelope, then deliberately roll back the whole
// real transaction. No database call or persistence result is substituted.
type windowAdmissionCapture struct {
	ports.PerformanceOperationStore
	captured domain.PersistPerformanceAdmission
}

func (s *windowAdmissionCapture) AppendPerformanceAdmission(ctx context.Context, a domain.PerformanceOperationActor, p domain.PersistPerformanceAdmission) (domain.StoredPerformanceAdmissionOriginal, error) {
	s.captured = p
	return s.PerformanceOperationStore.AppendPerformanceAdmission(ctx, a, p)
}

func TestPerformanceOperationStoragePaidReviewUsesExactAcceptedQuotaWindows(t *testing.T) {
	for _, historical := range []bool{false, true} {
		t.Run(fmt.Sprint(historical), func(t *testing.T) {
			x := operationActualFixtureWithAllowance(t, 7, []domain.PerformanceQuotaSnapshot{quoteQuotaRule()}, true)
			seedOperationWallet(t, x)
			capture := &windowAdmissionCapture{PerformanceOperationStore: NewPerformanceOperationStore()}
			x.service = facade.NewPerformanceOperationService(capture, x.f.validator, facade.PerformanceOperationOptions{})
			stop := errors.New("deliberate rollback after actual persisted admission")
			knowledge, e := quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
				if e := operationAdmitInside(t, x, ctx); e != nil {
					return e
				}
				return stop
			})
			if knowledge != platform.KnownNotCommitted || !errors.Is(e, stop) || capture.captured.Record.Funding.Accepted.ChargeKind != "diamonds" {
				t.Fatal("real paid envelope preparation/rollback", knowledge, e)
			}
			if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1`); n != 0 {
				t.Fatal("fixture preparation did not fully roll back")
			}
			if _, e = x.f.admin.Exec(context.Background(), `UPDATE dreamecho_commerce.performance_quota_buckets SET free_used=0 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region); e != nil {
				t.Fatal(e)
			}
			if historical {
				if _, e = x.f.admin.Exec(context.Background(), `INSERT INTO dreamecho_commerce.performance_quota_buckets(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start,window_end,hard_used,free_used)VALUES($1,$2,$3,$4,'day',(clock_timestamp()AT TIME ZONE'UTC')::date-1,(clock_timestamp()AT TIME ZONE'UTC')::date,1,1)`, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region, quoteQuotaRule().Key); e != nil {
					t.Fatal(e)
				}
			}
			knowledge, e = quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
				if _, e := x.content.Write(ctx, generationInputActor(x), x.input); e != nil {
					return e
				}
				_, e := NewPerformanceOperationStore().AppendPerformanceAdmission(ctx, x.actor, capture.captured)
				return e
			})
			var pg *pgconn.PgError
			if knowledge != platform.KnownNotCommitted || !errors.As(e, &pg) || pg.Code != "23514" {
				t.Fatalf("historical=%v changed today's required price review: %s %v", historical, knowledge, e)
			}
		})
	}
}
