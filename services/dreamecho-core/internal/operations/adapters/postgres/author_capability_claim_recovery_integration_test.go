//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestAuthorCapabilityConsumedUnknownExpiredClaimRecovery(t *testing.T) {
	authorCapabilityInitialWithOptions(t, false, authorInitialOptions{afterInitial: func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, first core.AuthorCapabilityInitialResult, initialErr error, locator domain.AuthorExecutionLocator) {
		if !first.Consumed || !errors.Is(initialErr, errInitialStopped) || first.Result.Outcome != "unknown" || first.Result.Terminal != nil || first.Lease.AuthorExecutionLocator != locator {
			t.Fatalf("initial unknown: consumed=%v outcome=%s terminal=%v err=%v", first.Consumed, first.Result.Outcome, first.Result.Terminal != nil, initialErr)
		}
		ctx := context.Background()
		admin := reg.execution.admin
		_, err := admin.Exec(ctx, `CREATE SEQUENCE public.author_claim_recovery_probe;
CREATE FUNCTION public.author_claim_recovery_probe() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$ BEGIN PERFORM nextval('public.author_claim_recovery_probe'); RETURN NEW; END $$;
CREATE TRIGGER a_author_claim_recovery_probe BEFORE INSERT ON dreamecho_operations.author_execution_exclusions FOR EACH ROW EXECUTE FUNCTION public.author_claim_recovery_probe()`)
		if err != nil {
			t.Fatal("install exclusion probe", err)
		}
		defer func() {
			_, err := admin.Exec(ctx, `DROP TRIGGER a_author_claim_recovery_probe ON dreamecho_operations.author_execution_exclusions; DROP FUNCTION public.author_claim_recovery_probe(); DROP SEQUENCE public.author_claim_recovery_probe`)
			if err != nil {
				t.Error("remove exclusion probe", err)
			}
		}()
		type original struct {
			claim, runner                             string
			epoch, version, fence, control            int64
			dispatches, follow, exclusions, terminals int
		}
		read := func() original {
			var v original
			err := admin.QueryRow(ctx, `SELECT j.claim_id,j.runner_id,j.lease_epoch,j.task_version,c.fence,c.control_version,
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches d WHERE d.tenant_id=j.tenant_id AND d.principal_id=j.principal_id AND d.region=j.region AND d.operation_id=j.operation_id),
(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches d WHERE d.tenant_id=j.tenant_id AND d.principal_id=j.principal_id AND d.region=j.region AND d.operation_id=j.operation_id),
(SELECT count(*) FROM dreamecho_operations.author_execution_exclusions x WHERE x.tenant_id=j.tenant_id AND x.principal_id=j.principal_id AND x.region=j.region AND x.operation_id=j.operation_id),
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts x WHERE x.tenant_id=j.tenant_id AND x.principal_id=j.principal_id AND x.region=j.region AND x.operation_id=j.operation_id)
FROM dreamecho_operations.author_execution_tasks j JOIN dreamecho_commerce.performance_operation_controls c USING(tenant_id,principal_id,region,operation_id) WHERE j.tenant_id=$1 AND j.principal_id=$2 AND j.region=$3 AND j.operation_id=$4 AND j.task_id=$5`, locator.Scope.TenantID, locator.Scope.PrincipalID, locator.Scope.Region, locator.OperationID, locator.TaskID).Scan(&v.claim, &v.runner, &v.epoch, &v.version, &v.fence, &v.control, &v.dispatches, &v.follow, &v.exclusions, &v.terminals)
			if err != nil {
				t.Fatal("read original", err)
			}
			return v
		}
		before := read()
		if before.claim != first.Lease.ClaimID || before.runner != first.Lease.RunnerID || before.epoch != int64(first.Lease.LeaseEpoch) || before.dispatches != 1 || before.follow != 0 || before.exclusions != 0 || before.terminals != 0 {
			t.Fatalf("unexpected original: %+v", before)
		}
		if delay := time.Until(first.Lease.LeaseUntil.Add(25 * time.Millisecond)); delay > 0 {
			time.Sleep(delay)
		}
		for i := 0; i < 2; i++ {
			claim, err := execution.Claim(ctx, locator)
			if err != nil || claim.Knowledge != domain.Committed || claim.Disposition != "reconciling" || claim.Capability != nil || claim.Task.ClaimID != before.claim || claim.Task.LeaseEpoch != uint64(before.epoch) || claim.Task.Fence != uint64(before.fence) || claim.Task.TerminalHash != nil {
				t.Fatalf("recovery %d: knowledge=%v disposition=%s capability=%v err=%v", i, claim.Knowledge, claim.Disposition, claim.Capability != nil, err)
			}
			if after := read(); after != before {
				t.Fatalf("recovery %d changed original: before=%+v after=%+v", i, before, after)
			}
		}
		var attempted bool
		if err = admin.QueryRow(ctx, `SELECT is_called FROM public.author_claim_recovery_probe`).Scan(&attempted); err != nil || attempted {
			t.Fatal("recovery attempted exclusion", attempted, err)
		}
	}})
}
