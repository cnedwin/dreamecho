//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	memory "dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// Controlled predicate fault injection on real Core/World/Memory PG paths. This
// is not a real asset-origin, asset-revocation, or validUntil acceptance test.
func TestAssetAuthorityGuardCompositionActualPostgres(t *testing.T) {
	ctx := context.Background()
	a := newRecentV5HTTP(t)
	s := a.scope
	scope := platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
	ms := memory.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
	descendant := a.f.author.id("source", "asset-guard-descendant")
	unrelated := a.f.author.id("source", "asset-guard-unrelated")
	var root string
	within := func(fn func(context.Context) error) {
		t.Helper()
		k, err := a.f.bootstrap.Within(ctx, scope, fn)
		if err != nil || k != platform.Committed {
			t.Fatalf("Core scoped transaction: %s %v", k, err)
		}
	}
	within(func(ctx context.Context) error {
		tx, err := platform.Session(ctx)
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT source_id FROM dreamecho_memory.content_ingress_origins WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&root); err != nil {
			return err
		}
		for _, x := range []struct{ id, text string }{{descendant, "guard descendant"}, {unrelated, "independent text"}} {
			if _, err = a.f.author.config.Memory.CreateInputSource(ctx, ms, memory.InputSource{SourceID: x.id, Kind: "message", BodyHash: digest(x.text), Text: x.text}); err != nil {
				return err
			}
		}
		return a.f.author.config.Memory.AddDependency(ctx, ms, root, descendant)
	})
	check := func(id string, want bool) {
		t.Helper()
		within(func(ctx context.Context) error {
			tx, err := platform.Session(ctx)
			if err != nil {
				return err
			}
			var readable bool
			var bodies, leases int
			err = tx.QueryRow(ctx, `SELECT dreamecho_memory.source_readable($1,$2,$3,$4,$5,$6), (SELECT count(*) FROM dreamecho_memory.source_bodies WHERE (tenant_id,principal_id,region,instance_id,branch_id,source_id)=($1,$2,$3,$4,$5,$6)), (SELECT count(*) FROM dreamecho_memory.player_memory_sources_view_lease($1,$2,$3,$4,$5,ARRAY[$6]::text[]))`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id).Scan(&readable, &bodies, &leases)
			if err != nil {
				return err
			}
			if readable != want || (bodies > 0) != want || (leases > 0) != want {
				return fmt.Errorf("authority visibility source=%s readable=%v bodies=%d leases=%d expected=%v", id, readable, bodies, leases, want)
			}
			return nil
		})
	}
	for _, id := range []string{root, descendant, unrelated} {
		check(id, true)
	}
	// Clone the genuine implementation, preserve its invoker/search_path, and
	// inject denial only for this exact six-part source identity. No table or RLS is changed.
	const signature = "dreamecho_memory.authoring_asset_use_current_v2(text,text,text,text,text,text)"
	var original string
	if err := a.f.author.pool.QueryRow(ctx, `SELECT pg_catalog.pg_get_functiondef($1::pg_catalog.regprocedure)`, signature).Scan(&original); err != nil {
		t.Fatal(err)
	}
	oldName := "FUNCTION dreamecho_memory.authoring_asset_use_current_v2("
	cloneName := "FUNCTION dreamecho_memory.a14_original_asset_current("
	if strings.Count(original, oldName) != 1 {
		t.Fatal("unexpected authority definition")
	}
	clone := strings.Replace(original, oldName, cloneName, 1)
	// Generate SQL literals using the server, not concatenated input text.
	var replacement string
	err := a.f.author.pool.QueryRow(ctx, `SELECT format($fmt$CREATE OR REPLACE FUNCTION dreamecho_memory.authoring_asset_use_current_v2(t text,p text,r text,i text,b text,id text) RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $body$ SELECT dreamecho_memory.a14_original_asset_current($1,$2,$3,$4,$5,$6) AND NOT (($1,$2,$3,$4,$5,$6)=(%L,%L,%L,%L,%L,%L)) $body$$fmt$,$1::text,$2::text,$3::text,$4::text,$5::text,$6::text)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, root).Scan(&replacement)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := a.f.author.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Rollback(ctx)
	if _, err = owner.Exec(ctx, `SET LOCAL ROLE dreamecho_migration_owner`); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, clone); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, `REVOKE ALL ON FUNCTION dreamecho_memory.a14_original_asset_current(text,text,text,text,text,text) FROM PUBLIC; GRANT EXECUTE ON FUNCTION dreamecho_memory.a14_original_asset_current(text,text,text,text,text,text) TO dreamecho_core`); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, replacement); err != nil {
		t.Fatal(err)
	}
	if err = owner.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		tx, e := a.f.author.pool.Begin(context.Background())
		if e != nil {
			t.Errorf("restore authority: %v", e)
			return
		}
		defer tx.Rollback(context.Background())
		if _, e = tx.Exec(context.Background(), `SET LOCAL ROLE dreamecho_migration_owner`); e == nil {
			_, e = tx.Exec(context.Background(), original)
		}
		if e == nil {
			_, e = tx.Exec(context.Background(), `DROP FUNCTION dreamecho_memory.a14_original_asset_current(text,text,text,text,text,text)`)
		}
		if e == nil {
			e = tx.Commit(context.Background())
		}
		if e != nil {
			t.Errorf("restore authority: %v", e)
		}
	})
	check(root, false)
	check(descendant, false)
	check(unrelated, true)
}
