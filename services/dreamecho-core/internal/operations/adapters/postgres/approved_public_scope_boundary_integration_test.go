//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Checks only the existing committed entry; the caller supplies the exact
// PLAYER World created through the normal approved release flow.
func approvedPublicScopedBoundaryChecks(t *testing.T, f *privatePlaytestHTTPFixture, instance, branch string) {
	t.Helper()
	ctx := context.Background()
	scope := platform.Scope{TenantID: f.playerScope.TenantID, PrincipalID: f.playerScope.PrincipalID, Region: f.playerScope.Region, InstanceID: instance, BranchID: branch}
	var source, projection string
	var revision int64
	err := f.author.pool.QueryRow(ctx, `SELECT s.source_id,s.revision,g.projection_json FROM dreamecho_memory.approved_experiment_ingress x JOIN dreamecho_memory.sources s USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) JOIN dreamecho_content.approved_experiment_access_grants g USING(tenant_id,principal_id,region,instance_id,branch_id,grant_id) WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)`, scope.TenantID, scope.PrincipalID, scope.Region, instance, branch).Scan(&source, &revision, &projection)
	if err != nil {
		t.Fatal("existing approved ingress and granted body required", err)
	}
	counts := func() [3]int64 {
		var n [3]int64
		e := f.author.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.approved_experiment_access_grants WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_memory.approved_experiment_ingress WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_memory.source_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5)`, scope.TenantID, scope.PrincipalID, scope.Region, instance, branch).Scan(&n[0], &n[1], &n[2])
		if e != nil {
			t.Fatal("read-only boundary counts", e)
		}
		return n
	}
	before := counts()
	unscoped := scope
	unscoped.InstanceID, unscoped.BranchID = "", ""
	for _, tc := range []struct {
		name                        string
		session                     platform.Scope
		principal, instance, branch string
	}{
		{"unscoped", unscoped, scope.PrincipalID, instance, branch},
		{"wrong object", scope, scope.PrincipalID, f.author.id("instance", "wrong-boundary"), branch},
		{"wrong principal", scope, f.author.scope.PrincipalID, instance, branch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, e := f.bootstrap.Within(ctx, tc.session, func(txctx context.Context) error {
				tx, _ := platform.Session(txctx)
				var sessionUser, currentUser string
				if e := tx.QueryRow(txctx, `SELECT session_user,current_user`).Scan(&sessionUser, &currentUser); e != nil {
					return e
				}
				if sessionUser != f.author.login || currentUser != "dreamecho_core" {
					t.Fatalf("unexpected database identity: %s %s", sessionUser, currentUser)
				}
				_, e := tx.Exec(txctx, `SELECT dreamecho_world.assert_approved_experiment_state($1,$2,$3,$4,$5,false)`, scope.TenantID, tc.principal, scope.Region, tc.instance, tc.branch)
				return e
			})
			var pgerr *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pgerr) || pgerr.Code != "42501" {
				t.Fatalf("wrong scope not rejected with rollback: knowledge=%v err=%v", k, e)
			}
		})
	}
	for _, body := range []string{projection, `{"arbitrary":"not the granted projection"}`} {
		k, e := f.bootstrap.Within(ctx, scope, func(txctx context.Context) error {
			tx, _ := platform.Session(txctx)
			var sessionUser, currentUser string
			var allowed bool
			if e := tx.QueryRow(txctx, `SELECT session_user,current_user`).Scan(&sessionUser, &currentUser); e != nil {
				return e
			}
			if sessionUser != f.author.login || currentUser != "dreamecho_core" {
				t.Fatalf("unexpected database identity: %s %s", sessionUser, currentUser)
			}
			if e := tx.QueryRow(txctx, `SELECT dreamecho_memory.approved_projection_intake_allowed($1,$2,$3,$4,$5,$6,$7,$8)`, scope.TenantID, scope.PrincipalID, scope.Region, instance, branch, source, revision, body).Scan(&allowed); e != nil {
				return e
			}
			if allowed {
				t.Fatal("committed grant/ingress allowed a later body intake")
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatalf("intake check failed: knowledge=%v err=%v", k, e)
		}
	}
	if after := counts(); after != before {
		t.Fatalf("boundary checks changed grant, ingress or bodies: before=%v after=%v", before, after)
	}
}
