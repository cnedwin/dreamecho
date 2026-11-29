//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPerformanceOperationStorageRawCoreCannotReleasePartialOrMutateFrozenLeaves(t *testing.T) {
	x := operationActualFixture(t, 7, []domain.PerformanceQuotaSnapshot{operationHardRule()})
	seedOperationWallet(t, x)
	operationAdmit(t, x)
	cases := map[string]string{
		"money-release-without-proof":    `UPDATE dreamecho_commerce.account_money_reservations SET held_units=0,released_units=reserved_units WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`,
		"quota-release-without-terminal": `UPDATE dreamecho_commerce.performance_quota_allocations SET allocation_state='RELEASED'WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`,
		"control-abort-without-terminal": `UPDATE dreamecho_commerce.performance_operation_controls SET control_version=control_version+1,fence=fence+1,status='aborted',business_outcome='ABORTED',terminal_hash='sha256:` + strings.Repeat("a", 64) + `'WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`,
		"assignment-replacement":         `UPDATE dreamecho_commerce.performance_operation_controls SET control_version=control_version+1,writer_evidence_hash='sha256:` + strings.Repeat("b", 64) + `'WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`,
		"admission-body-replacement":     `UPDATE dreamecho_commerce.performance_admissions SET accepted_at_text='2099-01-01T00:00:00Z'WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND operation_id=$4`,
	}
	for name, query := range cases {
		t.Run(name, func(t *testing.T) {
			k, e := quoteWithin(x.f, x.quoteActor, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				_, e := tx.Exec(ctx, query, x.actor.TenantID, x.actor.PrincipalID, x.actor.Region, x.approved.OperationID)
				return e
			})
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
				t.Fatalf("raw partial/frozen bypass: %s %v", k, e)
			}
		})
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND held_units=7`); n != 1 {
		t.Fatal("rejected rawSQL changed paid hold")
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=$1 AND hard_reserved=1 AND hard_used=0`); n != 2 {
		t.Fatal("rejected rawSQL changed original quota windows")
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1`); n != 1 {
		t.Fatal("rejected rawSQL changed real ledger")
	}
}

func TestPerformanceOperationStorageFrozenMaxTagsBusinessGuard(t *testing.T) {
	f, a := quoteAuthorFixture(t)
	ad := `{"binding":{"task":{"selection":{"capability":"ugc_tags"},"parameters":{"kind":"tags","maxTags":1}}}}`
	for _, c := range []struct {
		name, body string
		valid      bool
	}{{"empty-canonical-result", `{"kind":"tags","tags":[]}`, true}, {"at-max", `{"kind":"tags","tags":["one"]}`, true}, {"above-frozen-max", `{"kind":"tags","tags":["one","two"]}`, false}, {"wrong-kind", `{"kind":"text","text":"wrong output kind"}`, false}, {"not-array", `{"kind":"tags","tags":null}`, false}, {"not-string", `{"kind":"tags","tags":[false]}`, false}, {"too-long", `{"kind":"tags","tags":["` + strings.Repeat("x", 41) + `"]}`, false}, {"duplicate", `{"kind":"tags","tags":["one","one"]}`, false}} {
		t.Run(c.name, func(t *testing.T) {
			k, e := quoteWithin(f, a, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				_, e := tx.Exec(ctx, `SELECT dreamecho_content.check_generation_result_business($1::jsonb,$2::jsonb)`, ad, c.body)
				return e
			})
			if c.valid {
				if e != nil || k != platform.Committed {
					t.Fatal(k, e)
				}
				return
			}
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
				t.Fatal("invalid accepted-business result passed rawSQL", k, e)
			}
		})
	}
}
