//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Real V5 originals and RLS-visible roots. Suppression rows below are a
// rollback-only SQL fault fixture, not a genuine player-forget workflow.
func TestForkCertificateSetActualPostgres(t *testing.T) {
	ctx := context.Background()
	a := newRecentV5HTTP(t)
	entry := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", ""), 200)
	actors := entry["outputAudience"].(map[string]any)["participantCharacterIds"].([]any)
	if len(actors) == 0 {
		t.Fatal("actual actor unavailable")
	}
	actor := actors[0].(string)
	a.run(t, recentV5Turn(t, a))
	manager, err := platform.NewManager(a.f.author.loginPool, platform.Options{LockTimeout: 3 * time.Second, StatementTimeout: 20 * time.Second, TransactionTimeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	s := a.scope
	scopeFor := func(observer string) platform.Scope {
		return platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID, ObserverID: observer}
	}
	do := func(scope platform.Scope, fn func(context.Context) error) {
		t.Helper()
		k, e := manager.Within(ctx, scope, fn)
		if e != nil || k != platform.Committed {
			t.Fatalf("certificate fixture transaction: %s %v", k, e)
		}
	}
	collect := func(scope platform.Scope) ([]string, bool) {
		t.Helper()
		var ids []string
		var overlap bool
		do(scope, func(ctx context.Context) error {
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			rows, e := tx.Query(ctx, `SELECT s.source_id::text FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=($1,$2,$3,$4,$5) AND dreamecho_memory.source_readable($1,$2,$3,$4,$5,s.source_id) ORDER BY s.source_id DESC LIMIT 256`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID)
			if e != nil {
				return e
			}
			for rows.Next() {
				var id string
				if e = rows.Scan(&id); e != nil {
					rows.Close()
					return e
				}
				ids = append(ids, id)
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
			if len(ids) == 0 {
				return nil
			}
			return tx.QueryRow(ctx, `WITH RECURSIVE a(root,id) AS (SELECT x,x FROM unnest($6::text[]) x UNION SELECT a.root,d.parent_source_id::text FROM a JOIN dreamecho_memory.dependencies d ON d.child_source_id=a.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=($1,$2,$3,$4,$5)) SELECT EXISTS(SELECT 1 FROM a GROUP BY id HAVING count(DISTINCT root)>1)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, ids).Scan(&overlap)
		})
		return ids, overlap
	}
	publicIDs, publicOverlap := collect(scopeFor(""))
	actorIDs, actorOverlap := collect(scopeFor(actor))
	if len(publicIDs) < 2 || !publicOverlap || len(actorIDs) < 2 || !actorOverlap {
		for n := 1; n < 3; n++ {
			a.run(t, twoSceneTurnWithPolicy(t, a, recentV5Policy, map[string]any{"type": "say", "text": fmt.Sprintf("Certificate continuity turn %d", n+1)}, n, fmt.Sprintf("certificate_set_%d", n)))
		}
		publicIDs, publicOverlap = collect(scopeFor(""))
		actorIDs, actorOverlap = collect(scopeFor(actor))
	}
	if len(publicIDs) < 2 || !publicOverlap || len(actorIDs) < 2 || !actorOverlap {
		t.Fatal("actual multi-root overlapping lineage unavailable")
	}
	compare := func(ctx context.Context, scope platform.Scope, ids []string) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var beforeBranch, beforeObserver, afterBranch, afterObserver string
		if e = tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.branch_id',true),''),coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&beforeBranch, &beforeObserver); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT c.source_id,c.certificate,dreamecho_memory.branch_fork_certificate($1,$2,$3,$4,$5,c.source_id) FROM dreamecho_memory.branch_fork_certificates($1,$2,$3,$4,$5,$6::text[]) WITH ORDINALITY c ORDER BY c.ordinality`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, ids)
		if e != nil {
			return e
		}
		count := 0
		for rows.Next() {
			var id string
			var batch, scalar *string
			if e = rows.Scan(&id, &batch, &scalar); e != nil {
				rows.Close()
				return e
			}
			if count >= len(ids) || id != ids[count] || batch == nil || scalar == nil || *batch != *scalar {
				rows.Close()
				return fmt.Errorf("certificate order/hash mismatch at row %d", count)
			}
			count++
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if count != len(ids) {
			return fmt.Errorf("certificate count=%d expected=%d", count, len(ids))
		}
		if e = tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.branch_id',true),''),coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&afterBranch, &afterObserver); e != nil {
			return e
		}
		if beforeBranch != afterBranch || beforeObserver != afterObserver || afterBranch != scope.BranchID || afterObserver != scope.ObserverID {
			return errors.New("certificate scope changed")
		}
		return nil
	}
	for _, p := range []struct {
		scope platform.Scope
		ids   []string
	}{{scopeFor(""), publicIDs}, {scopeFor(actor), actorIDs}} {
		p := p
		do(p.scope, func(ctx context.Context) error {
			if err := compare(ctx, p.scope, p.ids); err != nil {
				return err
			}
			return compare(ctx, p.scope, p.ids[:1])
		})
	}
	do(scopeFor(""), func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `SAVEPOINT certificate_tied_suppressions`); e != nil {
			return e
		}
		// Explicit fault-only fixture: actual scope, two purposes, same epoch; no
		// source/observation/grant provenance is fabricated and all rows roll back.
		id1 := a.f.author.id("suppression", "certificate-tie-story")
		id2 := a.f.author.id("suppression", "certificate-tie-character")
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_memory.profile_suppressions(tenant_id,principal_id,region,instance_id,branch_id,suppression_id,observer_id,facet,purpose,source_id,policy_version,suppression_epoch) VALUES($1,$2,$3,$4,$5,$6,NULL,'*','story_generation',NULL,1,123456),($1,$2,$3,$4,$5,$7,NULL,'*','character_response',NULL,1,123456)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id1, id2)
		if e != nil {
			return e
		}
		var tied int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.profile_suppressions WHERE (tenant_id,principal_id,region,instance_id,branch_id)=($1,$2,$3,$4,$5) AND suppression_epoch=123456 AND active AND facet='*'`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&tied); e != nil {
			return e
		}
		if tied < 2 {
			return errors.New("same-epoch fixture not visible")
		}
		if e = compare(ctx, scopeFor(""), publicIDs); e != nil {
			return e
		}
		if e = compare(ctx, scopeFor(""), publicIDs[:1]); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT certificate_tied_suppressions`)
		return e
	})
	do(scopeFor(""), func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		one := publicIDs[0]
		tooMany := make([]string, 257)
		for i := range tooMany {
			tooMany[i] = one
		}
		invalid := []struct {
			name string
			v    any
		}{{"null", []string(nil)}, {"duplicate", []string{one, one}}, {"null-member", []*string{&one, nil}}, {"multidimensional", [][]string{{one, one}}}, {"oversize", tooMany}}
		var empty int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.branch_fork_certificates($1,$2,$3,$4,$5,$6::text[])`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, []string{}).Scan(&empty); e != nil || empty != 0 {
			return fmt.Errorf("empty input count=%d error=%v", empty, e)
		}
		for _, q := range invalid {
			if _, e = tx.Exec(ctx, `SAVEPOINT certificate_invalid`); e != nil {
				return e
			}
			var count int
			e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.branch_fork_certificates($1,$2,$3,$4,$5,$6::text[])`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, q.v).Scan(&count)
			var pg *pgconn.PgError
			if !errors.As(e, &pg) || pg.Code != "42501" {
				return fmt.Errorf("%s expected 42501, got %v", q.name, e)
			}
			if _, e = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT certificate_invalid`); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `RELEASE SAVEPOINT certificate_invalid`); e != nil {
				return e
			}
		}
		var runtimeAllowed, publicAllowed bool
		e = tx.QueryRow(ctx, `SELECT pg_catalog.has_function_privilege('dreamecho_runtime','dreamecho_memory.branch_fork_certificates(text,text,text,text,text,text[])','EXECUTE'),EXISTS(SELECT 1 FROM pg_catalog.pg_proc p CROSS JOIN LATERAL pg_catalog.aclexplode(coalesce(p.proacl,pg_catalog.acldefault('f',p.proowner))) x WHERE p.oid='dreamecho_memory.branch_fork_certificates(text,text,text,text,text,text[])'::pg_catalog.regprocedure AND x.grantee=0 AND x.privilege_type='EXECUTE')`).Scan(&runtimeAllowed, &publicAllowed)
		if e != nil {
			return e
		}
		if runtimeAllowed || publicAllowed {
			return errors.New("certificate EXECUTE exposed")
		}
		return nil
	})
}
