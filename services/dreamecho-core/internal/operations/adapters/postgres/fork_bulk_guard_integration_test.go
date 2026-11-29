//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	memory "dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Component proof for actual row triggers on a set-based insert; not A14 acceptance.
func TestForkBulkGuardsActualPostgres(t *testing.T) {
	ctx := context.Background()
	a := newRecentV5HTTP(t)
	s := a.scope
	scope := platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
	ms := memory.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
	parent := a.f.author.id("source", "bulk-guard-parent")
	targets := make([]string, 33)
	for i := range targets {
		targets[i] = a.f.author.id("source", fmt.Sprintf("bulk-guard-target-%02d", i))
	}
	k, err := a.f.bootstrap.Within(ctx, scope, func(ctx context.Context) error {
		for i, id := range append([]string{parent}, targets...) {
			body := fmt.Sprintf("bulk guard source %d", i)
			if _, e := a.f.author.config.Memory.CreateInputSource(ctx, ms, memory.InputSource{SourceID: id, Kind: "message", BodyHash: digest(body), Text: body}); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil || k != platform.Committed {
		t.Fatalf("Core sources: %s %v", k, err)
	}
	insert := func(ids []string) (platform.CommitKnowledge, error) {
		return a.f.bootstrap.Within(ctx, scope, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.dependencies(tenant_id,principal_id,region,instance_id,branch_id,parent_source_id,child_source_id) SELECT $1,$2,$3,$4,$5,$6,child FROM unnest($7::text[]) AS child`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, parent, ids)
			return e
		})
	}
	assertCount := func(want int) {
		t.Helper()
		var n int
		k, e := a.f.bootstrap.Within(ctx, scope, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			return tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.dependencies WHERE (tenant_id,principal_id,region,instance_id,branch_id,parent_source_id)=($1,$2,$3,$4,$5,$6)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, parent).Scan(&n)
		})
		if e != nil || k != platform.Committed || n != want {
			t.Fatalf("dependency count=%d want=%d knowledge=%s error=%v", n, want, k, e)
		}
	}
	assertCapacity := func(k platform.CommitKnowledge, e error) {
		t.Helper()
		var pg *pgconn.PgError
		if k != platform.KnownNotCommitted || !errors.As(e, &pg) || pg.Code != "23514" || pg.ConstraintName != "dreamecho_lineage_capacity" {
			t.Fatalf("expected atomic lineage capacity rejection: knowledge=%s error=%v", k, e)
		}
	}
	assertCount(0)
	k, err = insert(targets)
	assertCapacity(k, err)
	assertCount(0)
	k, err = insert(targets[:32])
	if err != nil || k != platform.Committed {
		t.Fatalf("32 edges: %s %v", k, err)
	}
	assertCount(32)
	k, err = insert(targets[32:])
	assertCapacity(k, err)
	assertCount(32)
}
