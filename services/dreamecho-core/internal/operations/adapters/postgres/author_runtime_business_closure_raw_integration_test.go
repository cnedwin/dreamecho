//go:build integration

package postgres_test

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"strings"
	"testing"
	"time"
)

func businessUserCause(t *testing.T, x *actualAuthorExecution) []byte {
	_, subject, command := businessCancelCommand(t, x)
	return []byte(performanceCanonical(t, map[string]any{"kind": "user_cancelled", "cancellationCommandKey": command.IdempotencyKey, "cancellationRequestFingerprint": command.RequestFingerprint, "expectedControlVersion": command.Request.ExpectedControlVersion, "authorizationVersion": subject.AuthorizationVersion, "sessionEpoch": subject.SessionEpoch, "subjectExpiresAt": subject.ExpiresAt.UTC().Format(time.RFC3339Nano)}))
}
func businessRawDenied(t *testing.T, x *actualAuthorExecution, before string, expectedStage bool, fn func(context.Context) (bool, error)) {
	t.Helper()
	stage := false
	k, e := x.f.within(func(ctx context.Context) error { var e error; stage, e = fn(ctx); return e })
	var pg *pgconn.PgError
	if k != platform.KnownNotCommitted || e == nil || !errors.As(e, &pg) || stage != expectedStage || completionProbeFinancial(t, x) != before {
		t.Fatal("raw denial was not actual rollback or changed money", k, e, stage, expectedStage)
	}
	var proofs, terminals int
	if e = x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_operations.author_runtime_business_exclusions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1)`, x.f.scope.TenantID).Scan(&proofs, &terminals); e != nil || proofs+terminals != 0 {
		t.Fatal("partial raw proof/terminal survived", proofs, terminals, e)
	}
}
func TestCoreAuthorRuntimeBusinessRawProofCannotRefundOrInventSupplierFinality(t *testing.T) {
	x, _, _, _, calls := completionFixture(t, "7", false)
	before := completionProbeFinancial(t, x)
	user := businessUserCause(t, x)
	stage := func(ctx context.Context, raw []byte, task string) (bool, error) {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `SELECT dreamecho_operations.stage_author_runtime_business_exclusion($1,$2,$3,$4,$5,$6,$7)`, x.f.scope.TenantID, x.f.scope.PrincipalID, x.f.scope.Region, x.locator.OperationID, task, typed("decision", t.Name()+string(raw)), string(raw))
		return e == nil, e
	}
	t.Run("stage_without_terminal_and_DONE", func(t *testing.T) {
		businessRawDenied(t, x, before, true, func(ctx context.Context) (bool, error) { return stage(ctx, user, x.locator.TaskID) })
	})
	t.Run("wrong_actual_task", func(t *testing.T) {
		businessRawDenied(t, x, before, false, func(ctx context.Context) (bool, error) { return stage(ctx, user, typed("job", t.Name()+"foreign")) })
	})
	bads := map[string][]byte{"null": []byte(`null`), "boolean": []byte(`false`), "array": []byte(`[]`), "missing": []byte(`{}`), "unknown_cause": []byte(`{"kind":"http_timeout"}`), "fake_source_ref": []byte(`{"inputSource":{},"kind":"source_erased"}`)}
	for _, key := range []string{"sessionEpoch", "authorizationVersion", "expectedControlVersion"} {
		var v map[string]any
		json.Unmarshal(user, &v)
		v[key] = "19"
		bads["string_"+key] = []byte(performanceCanonical(t, v))
	}
	var body map[string]any
	json.Unmarshal(user, &body)
	body["LOCAL_AUTHORIZED"] = true
	bads["extra_local"] = []byte(performanceCanonical(t, body))
	bads["duplicate_key"] = append(append([]byte{}, user[:len(user)-1]...), []byte(`,"kind":"user_cancelled"}`)...)
	for name, raw := range bads {
		t.Run(name, func(t *testing.T) {
			businessRawDenied(t, x, before, false, func(ctx context.Context) (bool, error) { return stage(ctx, raw, x.locator.TaskID) })
		})
	}
	t.Run("fake_same_operation_GUC_hash", func(t *testing.T) {
		businessRawDenied(t, x, before, false, func(ctx context.Context) (bool, error) {
			tx, _ := platform.Session(ctx)
			if _, e := tx.Exec(ctx, `SELECT set_config('dreamecho.author_runtime.business_exclusion','{"kind":"not_committed","verified":true}',true)`); e != nil {
				return false, e
			}
			task, e := x.f.store.ReadTask(ctx, x.locator)
			if e != nil {
				return false, e
			}
			actor := commerce.PerformanceTerminalActor{TenantID: task.Scope.TenantID, PrincipalID: task.Scope.PrincipalID, Region: task.Scope.Region, OperationID: task.OperationID, WorkerID: task.WorkerID, AssignmentID: task.AssignmentID, WriterID: task.WriterID, AssignedServiceLogin: task.AssignedServiceLogin, ControlVersion: task.ControlVersion, Fence: task.Fence, AuthorityGeneration: task.AuthorityGeneration, WriterEvidenceHash: task.WriterEvidenceHash}
			current, e := x.config.PerformanceOperations.ReadWorkerCurrent(ctx, actor, task.OperationID)
			if e != nil {
				return false, e
			}
			n := commerce.PerformanceNegativeEvidence{PerformanceFundingEvidence: commerce.PerformanceFundingEvidence{OperationID: task.OperationID, AdmissionHash: task.AdmissionHash, ControlVersion: task.ControlVersion + 1, Fence: task.Fence, AuthorityGeneration: task.AuthorityGeneration}, ClosedFence: task.Fence, NextFence: task.Fence + 1, Reason: "user_cancelled", ExclusionHash: "sha256:" + strings.Repeat("a", 64)}
			n.EvidenceHash, e = commerce.PerformanceNegativeEvidenceHash(n)
			if e != nil {
				return false, e
			}
			_, e = x.config.PerformanceOperations.AbortKnown(ctx, actor, commerce.ApprovedPerformanceTerminal{Kind: "aborted", Negative: &n, Current: current, Admission: current.Admission})
			return e == nil, e
		})
	})
	t.Run("terminal_hash_without_actual_terminal", func(t *testing.T) {
		businessRawDenied(t, x, before, true, func(ctx context.Context) (bool, error) {
			ok, e := stage(ctx, user, x.locator.TaskID)
			if e != nil {
				return false, e
			}
			tx, _ := platform.Session(ctx)
			_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.author_runtime_business_exclusions SET terminal_hash=$4 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, x.f.scope.TenantID, x.f.scope.PrincipalID, x.f.scope.Region, "sha256:"+strings.Repeat("a", 64))
			return ok, e
		})
	})
	t.Run("actual_other_core_LOGIN", func(t *testing.T) {
		ctx, _, _ := businessCancelCommand(t, x)
		var actual string
		k, e := x.config.UnitOfWork.Within(ctx, x.f.scope, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			if e := tx.QueryRow(ctx, `SELECT session_user::text`).Scan(&actual); e != nil {
				return e
			}
			_, e := stage(ctx, user, x.locator.TaskID)
			return e
		})
		if e == nil || k != domain.KnownNotCommitted || actual == x.f.registration.ExecutionLogin || actual == "" || completionProbeFinancial(t, x) != before {
			t.Fatal("different actual core LOGIN was allowed", k, e, actual)
		}
	})
	t.Run("runtime_discovery_and_public_have_no_new_write_or_stage_grants", func(t *testing.T) {
		for _, role := range []string{"dreamecho_runtime", "dreamecho_job_discovery"} {
			var writes, execute bool
			e := x.f.admin.QueryRow(context.Background(), `SELECT has_table_privilege($1,'dreamecho_operations.author_runtime_business_exclusions','INSERT,UPDATE,DELETE'),has_function_privilege($1,'dreamecho_operations.stage_author_runtime_business_exclusion(text,text,text,text,text,text,text)','EXECUTE')`, role).Scan(&writes, &execute)
			if e != nil || writes || execute {
				t.Fatal("restricted role granted business closure", role, writes, execute, e)
			}
		}
		var publicWrite, publicExecute bool
		e := x.f.admin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_class c,aclexplode(coalesce(c.relacl,acldefault('r',c.relowner)))a WHERE c.oid='dreamecho_operations.author_runtime_business_exclusions'::regclass AND a.grantee=0 AND a.privilege_type IN('INSERT','UPDATE','DELETE')),EXISTS(SELECT 1 FROM pg_proc p,aclexplode(coalesce(p.proacl,acldefault('f',p.proowner)))a WHERE p.oid='dreamecho_operations.stage_author_runtime_business_exclusion(text,text,text,text,text,text,text)'::regprocedure AND a.grantee=0 AND a.privilege_type='EXECUTE')`).Scan(&publicWrite, &publicExecute)
		if e != nil || publicWrite || publicExecute {
			t.Fatal("PUBLIC granted business closure", publicWrite, publicExecute, e)
		}
	})
	if calls.Load() != 0 {
		t.Fatal("raw denial dispatched HTTP", calls.Load())
	}
}

// Scope of the privilege subcase is actual DB catalog ACL, not a claimed
// Runtime network connection. Different-Core-login subcase uses actual LOGIN.
func TestCoreAuthorRuntimeBusinessZeroPriceClosureCreatesNoWalletLedgerOrRebuy(t *testing.T) {
	x, _, _, _, calls := completionFixture(t, "0", false)
	businessErase(t, x)
	var before string
	e := x.f.admin.QueryRow(context.Background(), `SELECT jsonb_build_object('wallets',(SELECT jsonb_agg(to_jsonb(a))FROM dreamecho_commerce.accounts a WHERE tenant_id=$1),'ledger',(SELECT jsonb_agg(to_jsonb(a))FROM dreamecho_commerce.ledger_transactions a WHERE tenant_id=$1))::text`, x.f.scope.TenantID).Scan(&before)
	if e != nil {
		t.Fatal(e)
	}
	service := businessClosureService(t, x, nil, nil)
	v, e := service.CloseUnavailable(context.Background(), x.locator, "source_erased")
	if e != nil || v.Terminal == nil || v.Outcome != "aborted" || calls.Load() != 0 {
		t.Fatal("zero-price known business closure", v, e, calls.Load())
	}
	businessAssertReleased(t, x, "0")
	var after string
	var linked int
	e = x.f.admin.QueryRow(context.Background(), `SELECT jsonb_build_object('wallets',(SELECT jsonb_agg(to_jsonb(a))FROM dreamecho_commerce.accounts a WHERE tenant_id=$1),'ledger',(SELECT jsonb_agg(to_jsonb(a))FROM dreamecho_commerce.ledger_transactions a WHERE tenant_id=$1))::text,(SELECT count(*)FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND account_id IS NOT NULL)`, x.f.scope.TenantID).Scan(&after, &linked)
	if e != nil || after != before || linked != 0 {
		t.Fatal("zero price created/mutated wallet or ledger", linked, e)
	}
}
