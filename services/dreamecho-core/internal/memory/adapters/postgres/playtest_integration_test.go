//go:build integration

package postgres_test

import (
	"context"
	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"strings"
	"testing"
)

func TestPlaytestIngressMissingOriginDeniesBodyAndCommit(t *testing.T) {
	manager, _, scope, s := memoryFixture(t, "entry-orphan-ingress")
	body := `{"projection":"orphaned private projection"}`
	checkedBody := false
	knowledge, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_kind,content_hash)VALUES($1,$2,$3,$4,$5,$6,'content_playtest_projection',$7)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id("source"), hash(body)); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,body)VALUES($1,$2,$3,$4,$5,$6,1,$7)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id("source"), body); e != nil {
			return e
		}
		var readable bool
		if e := tx.QueryRow(ctx, `SELECT dreamecho_memory.source_readable($1,$2,$3,$4,$5,$6)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id("source")).Scan(&readable); e != nil {
			return e
		}
		if readable {
			t.Fatal("unbound private ingress became an ordinary source")
		}
		var bodies int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.source_bodies WHERE source_id=$1`, id("source")).Scan(&bodies); e != nil {
			return e
		}
		if bodies != 0 {
			t.Fatal("orphan ingress body passed RLS")
		}
		checkedBody = true
		return nil
	})
	if !checkedBody || e == nil || knowledge != platform.KnownNotCommitted || !strings.Contains(e.Error(), "requires a real ingress origin") {
		t.Fatalf("orphan origin missing intended RLS/closure check: checked=%v %s %v", checkedBody, knowledge, e)
	}
}
func TestPlaytestIngressWrongBodyHashRejectedBeforeCommit(t *testing.T) {
	manager, _, scope, s := memoryFixture(t, "entry-body-hash")
	sourceInserted := false
	_, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_kind,content_hash)VALUES($1,$2,$3,$4,$5,$6,'content_playtest_projection',$7)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id("source"), hash("one exact public projection")); e != nil {
			return e
		}
		sourceInserted = true
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,body)VALUES($1,$2,$3,$4,$5,$6,1,$7)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id("source"), `{"projection":"other bytes"}`)
		return e
	})
	if !sourceInserted || e == nil || !strings.Contains(e.Error(), "Content ingress bytes cannot change identity") {
		t.Fatalf("missing intended exact-byte check: source=%v %v", sourceInserted, e)
	}
}
func TestPlaytestIngressLegacySourceReadabilityStillWorks(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "entry-legacy-plain-source")
	_, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		ref, e := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "event", Text: "ordinary event", BodyHash: hash("ordinary event")})
		if e != nil {
			return e
		}
		got, e := service.ReadSourceBody(ctx, s, ref.SourceID)
		if e != nil {
			return e
		}
		if got.Text != "ordinary event" {
			return errors.New("old source changed")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
