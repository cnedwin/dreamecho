//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
)

func TestApprovedPublishedPlayerTextActualPostgres(t *testing.T) {
	approvedPublicWorldFlow(t, func(t *testing.T, f *privatePlaytestHTTPFixture, entry map[string]any) {
		turn := prepareApprovedPublishedPlayerText(t, f, entry)
		execution := runApprovedRehearsalPlayerText(t, turn)
		id := core.Identity(turn.location.Identity)
		scope := turn.location.Scope
		if execution.providerCalls.Load() != 1 {
			t.Fatalf("actual local sender calls=%d", execution.providerCalls.Load())
		}
		inspect := func() core.InspectResult {
			result, err := f.coordinator.InspectOriginalCommit(turn.ctx, scope, id)
			if err != nil || result.Snapshot.BusinessOutcome != "COMMITTED" || result.Snapshot.Receipt == nil || result.Snapshot.Receipt.WorldRevisionAfter != 1 || result.Snapshot.Receipt.CapturedUnits != 7 || result.Snapshot.HeldUnits != 0 {
				t.Fatalf("original published turn not once committed: %+v %v", result, err)
			}
			return result
		}
		first := inspect()
		counts := func() [5]int64 {
			var v [5]int64
			err := f.author.pool.QueryRow(context.Background(), `SELECT
    (SELECT revision FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),
    (SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7),
    (SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7 AND captured_units=7 AND transaction_id IS NOT NULL),
    (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7 AND status='SUCCEEDED'),
    (SELECT count(*) FROM dreamecho_commerce.ledger_transactions l JOIN dreamecho_commerce.user_settlements s ON(s.tenant_id,s.principal_id,s.region,s.transaction_id)=(l.tenant_id,l.principal_id,l.region,l.transaction_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.turn_id=$6 AND s.run_id=$7)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, id.TurnID, id.RunID).Scan(&v[0], &v[1], &v[2], &v[3], &v[4])
			if err != nil {
				t.Fatal("read-only published turn facts", err)
			}
			return v
		}
		before := counts()
		if before != [5]int64{1, 1, 1, 1, 1} {
			t.Fatal("published turn did not settle once", before)
		}
		originalReceipt, _ := json.Marshal(first.Snapshot.Receipt)
		again := inspect()
		replayReceipt, _ := json.Marshal(again.Snapshot.Receipt)
		if string(originalReceipt) != string(replayReceipt) || counts() != before || execution.providerCalls.Load() != 1 {
			t.Fatal("read original resent or changed turn/charge")
		}
	})
}
