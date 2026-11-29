//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"sync"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Both branches come from genuine HTTP entry and fork commands. No certificates,
// content approvals, fork commands, or source records are seeded by this test.
func TestBranchForkScopeClosureActualPostgres(t *testing.T) {
	check := func(t *testing.T, f *privatePlaytestHTTPFixture, scope core.Scope, label string) {
		t.Helper()
		financial := func() [4]int64 {
			t.Helper()
			var x [4]int64
			err := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4),(SELECT count(*) FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4),(SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID).Scan(&x[0], &x[1], &x[2], &x[3])
			if err != nil {
				t.Fatal("read financial boundaries", err)
			}
			return x
		}
		before := financial()
		body := privatePlaytestJSON(t, map[string]any{"fromBranchId": scope.BranchID, "forkAtEventSequence": 0, "expectedWorldRevision": 0})
		path := "/api/dreamecho/v1/world-instances/" + scope.InstanceID + "/timeline-branches"
		responses := make([]*httptest.ResponseRecorder, 8)
		var wg sync.WaitGroup
		for i := range responses {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				responses[i] = f.player.call("POST", path, string(body), "scope_closure_"+label+"_01")
			}(i)
		}
		wg.Wait()
		created := privatePlaytestHTTPValue(t, responses[0], 201)
		child, ok := created["branchId"].(string)
		if !ok || child == "" || child == scope.BranchID || created["parentBranchId"] != scope.BranchID || created["instanceId"] != scope.InstanceID || created["forkEventSequence"] != float64(0) || created["worldRevision"] != float64(0) {
			t.Fatal("fork receipt did not bind exact parent and child", created)
		}
		for _, response := range responses[1:] {
			if other := privatePlaytestHTTPValue(t, response, 201); other["branchId"] != child {
				t.Fatal("concurrent original produced another child", other)
			}
		}
		var parents, children, mounts int
		err := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_world.branch_fork_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND parent_branch_id=$6 AND fork_sequence=0),(SELECT count(*) FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND parent_branch_id=$6 AND revision=0),(SELECT count(*) FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready AND generation_ready)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, child, scope.BranchID).Scan(&parents, &children, &mounts)
		if err != nil || parents != 1 || children != 1 || mounts != 1 {
			t.Fatal("exact fork command, child and memory mount required", parents, children, mounts, err)
		}
		if after := financial(); after != before {
			t.Fatal("fork created turn, hold, settlement, or dispatch", before, after)
		}
		// Only SQL NULL selects the server-owned path. JSON null and an empty
		// caller object remain invalid even when the real World command exists.
		for _, payload := range []string{"null", "{}"} {
			k, e := f.bootstrap.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}, func(ctx context.Context) error {
				tx, e := platform.Session(ctx)
				if e != nil {
					return e
				}
				_, e = tx.Exec(ctx, `SELECT dreamecho_memory.mount_branch_fork($1,$2,$3,$4,$5,$6,0,(SELECT snapshot_captured_at FROM dreamecho_world.branch_fork_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),$7::jsonb)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, child, scope.BranchID, payload)
				return e
			})
			var pg *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pg) || pg.Code != "23514" || pg.Message != "Fork Memory source payload changed or incomplete" {
				t.Fatal("caller payload bypassed native authoritative export", k, e)
			}
		}
		// A subsequent parent-scoped transaction must retain the actual caller
		// scope rather than a child/observer setting left on a pooled session.
		k, e := f.bootstrap.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			var exact, childSelected bool
			if e = tx.QueryRow(ctx, `SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5),false),coalesce(dreamecho_operations.object_matches($4,$6),false)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, child).Scan(&exact, &childSelected); e != nil {
				return e
			}
			if !exact || childSelected {
				t.Fatal("subsequent parent caller scope changed", exact, childSelected)
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatal("subsequent parent scoped transaction", k, e)
		}
		replay := privatePlaytestHTTPValue(t, f.player.call("POST", path, string(body), "scope_closure_"+label+"_01"), 201)
		if replay["branchId"] != child || financial() != before {
			t.Fatal("fork original replay changed identity or money", replay)
		}
	}
	t.Run("private_world", func(t *testing.T) { a := newRecentV5HTTP(t); check(t, a.f, a.scope, "private") })
	t.Run("approved_world", func(t *testing.T) {
		approvedPublicWorldFlow(t, func(t *testing.T, f *privatePlaytestHTTPFixture, entry map[string]any) {
			instance := entry["receipt"].(map[string]any)["instance"].(map[string]any)
			scope := f.playerScope
			scope.InstanceID = instance["instanceId"].(string)
			scope.BranchID = instance["rootBranchId"].(string)
			check(t, f, scope, "approved")
		})
	})
}
