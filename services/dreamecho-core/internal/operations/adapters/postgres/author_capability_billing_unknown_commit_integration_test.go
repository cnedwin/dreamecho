//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"net"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	commercepg "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	billing "dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type billingCommitFaultUOW struct {
	normal, fault             ports.ProviderBillingUnitOfWork
	target, count, faultCalls int
}

func (u *billingCommitFaultUOW) WithinBilling(ctx context.Context, s billing.ProviderBillingScope, fn func(context.Context) error) (ports.ProviderBillingKnowledge, error) {
	u.count++
	if u.count == u.target {
		u.faultCalls++
		return u.fault.WithinBilling(ctx, s, fn)
	}
	return u.normal.WithinBilling(ctx, s, fn)
}

func TestAuthorCapabilitySupplierActualCommitReplyLoss(t *testing.T) {
	for _, tc := range []struct {
		name     string
		target   int
		phase    string
		receipts int
	}{
		{"arm", 3, "APPLYING", 0}, {"append", 4, "APPLIED", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			authorCapabilityInitialWithOptions(t, true, authorInitialOptions{playerPrice: "7", after: func(reg *productionAuthorRegistryFixture) {
				f := reg.execution
				ctx := context.Background()
				var callID string
				if err := f.admin.QueryRow(ctx, `SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&callID); err != nil {
					t.Fatal(err)
				}
				snapshot := func() string {
					t.Helper()
					var rows, held, captured string
					var captures int
					err := f.admin.QueryRow(ctx, `SELECT jsonb_build_array(
     (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.accounts x WHERE tenant_id=$1),
     (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1),
     (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.ledger_entries x WHERE tenant_id=$1),
     (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.account_money_reservations x WHERE tenant_id=$1),
     (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.performance_terminal_receipts x WHERE tenant_id=$1))::text,
     (SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1), (SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1),
     (SELECT count(*) FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND capture_transaction_id IS NOT NULL)`, f.scope.TenantID).Scan(&rows, &held, &captured, &captures)
					if err != nil || held != "0" || captured != "7" || captures != 1 {
						t.Fatalf("user settlement held=%s captured=%s captures=%d err=%v", held, captured, captures, err)
					}
					return rows
				}
				before := snapshot()
				var fault *billingCommitFaultUOW
				var dropped <-chan struct{}
				options := authorSupplierReceiptOptions{
					unitOfWork: func(pool *pgxpool.Pool, normal ports.ProviderBillingUnitOfWork) ports.ProviderBillingUnitOfWork {
						cfg := pool.Config().Copy()
						address, notice := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
						dropped = notice
						host, portText, err := net.SplitHostPort(address)
						if err != nil {
							t.Fatal(err)
						}
						port, err := strconv.ParseUint(portText, 10, 16)
						if err != nil {
							t.Fatal(err)
						}
						cfg.ConnConfig.Host, cfg.ConnConfig.Port, cfg.MaxConns = host, uint16(port), 1
						proxied, err := pgxpool.NewWithConfig(ctx, cfg)
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(proxied.Close)
						manager, err := platform.NewManager(proxied, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
						if err != nil {
							t.Fatal(err)
						}
						fault = &billingCommitFaultUOW{normal: normal, fault: commercepg.NewProviderBillingUnitOfWork(manager), target: tc.target}
						return fault
					},
					scenario: func(service *commerce.ProviderBillingService, scope commerce.ProviderBillingScope, requests *atomic.Int32) {
						original, err := service.Reconcile(ctx, scope, callID)
						if !errors.Is(err, billing.ErrProviderBillingUnknownCommit) || original.CommandID == "" || original.Result != nil || fault.faultCalls != 1 || requests.Load() != 1 {
							t.Fatalf("unknown phase=%s result=%v fault=%d requests=%d err=%v", original.Phase, original.Result, fault.faultCalls, requests.Load(), err)
						}
						select {
						case <-dropped:
						case <-time.After(time.Second):
							t.Fatal("actual COMMIT reply was not dropped")
						}
						var phase, dbID, dbCall, hash, receipt string
						var commands, receipts, evidence, billable int
						err = f.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=$1 AND provider_call_id=$2),
      (SELECT command_id FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=$1 AND provider_call_id=$2),
      (SELECT provider_call_id FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=$1 AND provider_call_id=$2),
      (SELECT phase FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=$1 AND provider_call_id=$2),
      (SELECT evidence_hash FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=$1 AND provider_call_id=$2),
      (SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),
      (SELECT count(*) FROM dreamecho_commerce.provider_billing_evidence WHERE tenant_id=$1 AND provider_call_id=$2),
      (SELECT count(*) FROM dreamecho_commerce.provider_billable_calls WHERE tenant_id=$1 AND provider_call_id=$2),
      COALESCE((SELECT receipt_record_id::text FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),'')`, scope.TenantID, callID).Scan(&commands, &dbID, &dbCall, &phase, &hash, &receipts, &evidence, &billable, &receipt)
						if err != nil || commands != 1 || dbID != original.CommandID || dbCall != callID || phase != tc.phase || hash == "" || receipts != tc.receipts || evidence != tc.receipts || billable != 1 || (tc.receipts == 1 && receipt == "") {
							t.Fatalf("durable phase=%s commands=%d receipts=%d evidence=%d billable=%d err=%v", phase, commands, receipts, evidence, billable, err)
						}
						billingSnapshot := func() string {
							t.Helper()
							var rows string
							err := f.admin.QueryRow(ctx, `SELECT jsonb_build_array(
 (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billing_commands x WHERE tenant_id=$1 AND provider_call_id=$2),
 (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_billing_evidence x WHERE tenant_id=$1 AND provider_call_id=$2),
 (SELECT COALESCE(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),'[]'::jsonb) FROM dreamecho_commerce.provider_usage_receipts x WHERE tenant_id=$1 AND provider_call_id=$2))::text`, scope.TenantID, callID).Scan(&rows)
							if err != nil {
								t.Fatal(err)
							}
							return rows
						}
						billingBefore := billingSnapshot()
						inspected, err := service.Inspect(ctx, scope, original.CommandID)
						if err != nil || inspected.CommandID != original.CommandID || inspected.Call.ProviderCallID != callID || inspected.Phase != tc.phase || inspected.EvidenceHash != hash || (inspected.Result != nil) != (tc.receipts == 1) {
							t.Fatalf("inspect phase=%s result=%v err=%v", inspected.Phase, inspected.Result, err)
						}
						if inspected.Result != nil && (inspected.Result.ProviderCallID != callID || inspected.Result.EvidenceHash != hash || inspected.Result.State != "known") {
							t.Fatalf("wrong original result: %+v", inspected.Result)
						}
						for i := 0; i < 2; i++ {
							again, e := service.Reconcile(ctx, scope, callID)
							if e != nil || again.CommandID != original.CommandID || again.Phase != tc.phase || again.Call.ProviderCallID != callID || again.EvidenceHash != hash || !reflect.DeepEqual(again.Result, inspected.Result) || requests.Load() != 1 {
								t.Fatalf("repeat phase=%s requests=%d err=%v", again.Phase, requests.Load(), e)
							}
						}
						var afterReceipt string
						var afterCommands, afterReceipts, afterEvidence int
						err = f.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=$1 AND provider_call_id=$2),(SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),(SELECT count(*) FROM dreamecho_commerce.provider_billing_evidence WHERE tenant_id=$1 AND provider_call_id=$2),COALESCE((SELECT receipt_record_id::text FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=$1 AND provider_call_id=$2),'')`, scope.TenantID, callID).Scan(&afterCommands, &afterReceipts, &afterEvidence, &afterReceipt)
						if err != nil || afterCommands != commands || afterReceipts != receipts || afterEvidence != evidence || afterReceipt != receipt || billingSnapshot() != billingBefore || snapshot() != before {
							t.Fatalf("originals or complete user ledger changed: %v", err)
						}
					},
				}
				assertAuthorSupplierReceiptWithOptions(t, reg, callID, "author", "1", options)
			}})
		})
	}
}
