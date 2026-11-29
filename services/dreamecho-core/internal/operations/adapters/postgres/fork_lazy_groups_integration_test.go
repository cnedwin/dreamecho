//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Real V5 turn, fork and Core authorization; no seeded actor or source grants.
func TestForkLazyGroupsActualPostgres(t *testing.T) {
	ctx := context.Background()
	a := newRecentV5HTTP(t)
	turn := recentV5Turn(t, a)
	a.run(t, turn)
	cert := recentCertificate(t, a)
	k, err := a.f.bootstrap.Within(ctx, recentScoped(a, cert.ObserverID), func(ctx context.Context) error {
		result, e := a.f.author.config.Memory.ProjectCommittedExperience(ctx, recentMemoryScope(a), cert.ObserverID, cert)
		if e == nil && result.Disposition != "complete" {
			return fmt.Errorf("real committed experience projection: %s", result.Disposition)
		}
		return e
	})
	if err != nil || k != platform.Committed {
		t.Fatalf("actual projection: %s %v", k, err)
	}
	s := a.scope
	path := "/api/dreamecho/v1/world-instances/" + s.InstanceID + "/timeline-branches"
	request := privatePlaytestJSON(t, map[string]any{"fromBranchId": s.BranchID, "forkAtEventSequence": 1, "expectedWorldRevision": 1})
	fork := privatePlaytestHTTPValue(t, a.f.player.call("POST", path, string(request), "lazy_group_fork_01"), 201)
	child, ok := fork["branchId"].(string)
	if !ok || child == "" || child == s.BranchID {
		t.Fatal("actual child missing", fork)
	}
	// Require a genuine inherited group with an actual revocable root grant.
	var gid, purpose, actor, source, permission string
	err = a.f.author.pool.QueryRow(ctx, `SELECT f.group_id,f.purpose,coalesce(f.observer_id,g.observer_id),g.source_id,g.permission FROM dreamecho_memory.branch_fork_groups f JOIN dreamecho_memory.source_grants g ON (g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=($1,$2,$3,$4,$5) AND g.source_id=ANY(f.source_ids) AND (f.observer_id IS NULL OR g.observer_id=f.observer_id) WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=($1,$2,$3,$4,$6) AND g.source_id=$7 AND g.observer_id=$8 AND g.valid_until>clock_timestamp() AND g.permission='generation.use' AND g.purpose=f.purpose ORDER BY f.group_id,g.record_id LIMIT 1`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, child, cert.Source.SourceID, cert.ObserverID).Scan(&gid, &purpose, &actor, &source, &permission)
	if err != nil {
		t.Fatal("no genuine inherited group with real root grant", err)
	}
	childScope := platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: child, ObserverID: actor}
	checkBulk := func(want bool) {
		t.Helper()
		k, e := a.f.bootstrap.Within(ctx, childScope, func(ctx context.Context) error {
			ids := actualForkGroupSourceIDs(t, ctx, childScope, gid)
			if got := assertBulkSources(t, ctx, childScope, ids); got != want {
				t.Errorf("child bulk authority=%v want=%v", got, want)
			}
			assertBulkSourcesInvalidAndACL(t, ctx, childScope, ids[0])
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatalf("actual bulk authority: %s %v", k, e)
		}
	}
	read := func(callBranch, callPurpose, projection, callObserver string, denied bool, want int) {
		t.Helper()
		k, e := a.f.bootstrap.Within(ctx, childScope, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, "SAVEPOINT lazy_group_probe"); e != nil {
				return e
			}
			var count int
			e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.read_branch_fork_group($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, callBranch, callPurpose, projection, callObserver, gid).Scan(&count)
			if denied {
				var pg *pgconn.PgError
				if !errors.As(e, &pg) || pg.Code != "42501" {
					return fmt.Errorf("expected scope denial, count=%d error=%v", count, e)
				}
				if _, e = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT lazy_group_probe"); e != nil {
					return e
				}
			} else if e != nil {
				return e
			} else if count != want {
				return fmt.Errorf("group count=%d want=%d", count, want)
			}
			var restored bool
			if e = tx.QueryRow(ctx, `SELECT current_setting('dreamecho.branch_id',true)=$1`, child).Scan(&restored); e != nil {
				return e
			}
			if !restored {
				return fmt.Errorf("fork group leaked original branch scope")
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatalf("group read: %s %v", k, e)
		}
	}
	read(child, purpose, "private", actor, false, 1)
	checkBulk(true)
	foreignScope := childScope
	foreignScope.ObserverID = a.f.author.id("character", "lazy-no-original-certificate")
	k, err = a.f.bootstrap.Within(ctx, foreignScope, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var visible, readable, copies bool
		e = tx.QueryRow(ctx, `SELECT
		 EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_sources WHERE(tenant_id,principal_id,region,instance_id,branch_id,source_id)=($1,$2,$3,$4,$5,$6) AND NOT(parent_certificates ? $7)),
		 dreamecho_memory.source_readable($1,$2,$3,$4,$5,$6),
		 dreamecho_memory.branch_fork_copies_current($1,$2,$3,$4,$5,ARRAY[$6::text])`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, child, source, foreignScope.ObserverID).Scan(&visible, &readable, &copies)
		if e != nil {
			return e
		}
		if !visible || readable || copies {
			return fmt.Errorf("missing observer certificate was accepted: visible=%v readable=%v copies=%v", visible, readable, copies)
		}
		return nil
	})
	if err != nil || k != platform.Committed {
		t.Fatalf("missing observer certificate: %s %v", k, err)
	}
	otherPurpose := "story_generation"
	if purpose == otherPurpose {
		otherPurpose = "character_response"
	}
	read(child, otherPurpose, "private", actor, false, 0)
	read(child, purpose, "private", a.f.author.id("character", "lazy-foreign-observer"), true, 0)
	read(s.BranchID, purpose, "private", actor, true, 0)
	// Withdraw the actual root source grant through Core; do not replace it.
	rootScope := childScope
	rootScope.BranchID = s.BranchID
	k, err = a.f.bootstrap.Within(ctx, rootScope, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		tag, e := tx.Exec(ctx, `DELETE FROM dreamecho_memory.source_grants WHERE (tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,purpose,permission)=($1,$2,$3,$4,$5,$6,$7,$8,$9)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, source, actor, purpose, permission)
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("selected root grant not withdrawn")
		}
		return nil
	})
	if err != nil || k != platform.Committed {
		t.Fatalf("root grant withdrawal: %s %v", k, err)
	}
	read(child, purpose, "private", actor, false, 0)
	checkBulk(false)
}
