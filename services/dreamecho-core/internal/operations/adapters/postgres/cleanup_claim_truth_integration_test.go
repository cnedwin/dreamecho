//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Real claimed cleanup job; no cleanup capability or mutable job is fabricated.
func TestCleanupClaimTruthActualPostgres(t *testing.T) {
	ctx := context.Background()
	c := newCleanupFixture(t, true)
	c.claim(t)
	status, err := c.service.Inspect(ctx, c.job)
	if err != nil {
		t.Fatal(err)
	}
	values := []string{c.job, status.LeaseID, fmt.Sprint(status.Fence)}
	keys := []string{"dreamecho.cleanup_job_id", "dreamecho.cleanup_lease_id", "dreamecho.cleanup_fence"}
	check := func(manager *platform.Manager, scope platform.Scope, inputs []string, omit int, expected bool) {
		t.Helper()
		k, e := manager.Within(ctx, scope, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			if omit >= 0 {
				var before *string
				if e = tx.QueryRow(ctx, `SELECT current_setting($1,true)`, keys[omit]).Scan(&before); e != nil {
					return e
				}
				if before != nil {
					return fmt.Errorf("fresh missing setting already initialized")
				}
			}
			for i := range keys {
				if i != omit {
					if _, e = tx.Exec(ctx, `SELECT set_config($1,$2,true)`, keys[i], inputs[i]); e != nil {
						return e
					}
				}
			}
			var actual *string
			if e = tx.QueryRow(ctx, `SELECT (dreamecho_operations.cleanup_current_job()).job_id::text`).Scan(&actual); e != nil {
				return e
			}
			if expected {
				if actual == nil || *actual != c.job {
					return fmt.Errorf("live exact claim not returned")
				}
			} else if actual != nil {
				return fmt.Errorf("unmatched cleanup claim returned job")
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatalf("cleanup claim truth: %s %v", k, e)
		}
	}
	// Dedicated fresh connections distinguish absent settings from empty strings.
	for missing := range keys {
		p, e := pgxpool.NewWithConfig(ctx, c.pool.Config().Copy())
		if e != nil {
			t.Fatal(e)
		}
		m, e := platform.NewManager(p, platform.DefaultOptions())
		if e != nil {
			p.Close()
			t.Fatal(e)
		}
		check(m, c.scope, values, missing, false)
		p.Close()
	}
	for i := range keys {
		bad := append([]string(nil), values...)
		bad[i] = ""
		check(c.manager, c.scope, bad, -1, false)
	}
	check(c.manager, c.scope, values, -1, true)
	bad := append([]string(nil), values...)
	bad[1] = c.f.author.id("cleanuplease", "stale-lease")
	check(c.manager, c.scope, bad, -1, false)
	bad = append([]string(nil), values...)
	bad[2] = fmt.Sprint(status.Fence + 1)
	check(c.manager, c.scope, bad, -1, false)
	foreign := c.scope
	foreign.PrincipalID = c.f.author.id("principal", "cleanup-claim-foreign")
	check(c.manager, foreign, values, -1, false)
	foreign = c.scope
	foreign.BranchID = c.f.author.id("branch", "cleanup-claim-foreign")
	// A freshly claimed job has not yet been bound to the entry's branch by
	// cleanup completion. Metadata is visible in either same-owner branch, but
	// the unbound lease must not authorize even the genuine root source.
	for _, scoped := range []platform.Scope{c.scope, foreign} {
		k, e := c.manager.Within(ctx, scoped, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `SELECT set_config('dreamecho.cleanup_job_id',$1,true),set_config('dreamecho.cleanup_lease_id',$2,true),set_config('dreamecho.cleanup_fence',$3,true)`, values[0], values[1], values[2]); e != nil {
				return e
			}
			var job *string
			var unbound, sourceAllowed bool
			e = tx.QueryRow(ctx, `SELECT (dreamecho_operations.cleanup_current_job()).job_id::text,(dreamecho_operations.cleanup_current_job()).instance_id IS NULL,dreamecho_operations.cleanup_source_matches($1,$2,$3,$4,$5,$6)`, scoped.TenantID, scoped.PrincipalID, scoped.Region, scoped.InstanceID, scoped.BranchID, c.root).Scan(&job, &unbound, &sourceAllowed)
			if e != nil {
				return e
			}
			if job == nil || *job != c.job || !unbound || sourceAllowed {
				return fmt.Errorf("unbound cleanup metadata/source mismatch: unbound=%v sourceAllowed=%v", unbound, sourceAllowed)
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatalf("unbound cleanup scope: %s %v", k, e)
		}
	}
	// Branch isolation after receipt-time binding is a separate untested case.
	// Wait for the actual lease to expire, as in TestCleanupForgedForeignAndExpiredLeaseCannotDelete.
	var remaining float64
	if err = c.f.author.pool.QueryRow(ctx, `SELECT greatest(extract(epoch FROM lease_until-clock_timestamp()),0)::float8 FROM dreamecho_operations.playtest_cleanup_jobs WHERE job_id=$1`, c.job).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Duration(remaining*float64(time.Second)) + 30*time.Millisecond)
	check(c.manager, c.scope, values, -1, false)
}
