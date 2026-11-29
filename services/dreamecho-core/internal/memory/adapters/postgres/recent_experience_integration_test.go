//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// This intentionally uses the real Core role and real trigger, without a World
// certificate. A caller-controlled XID/GUC must never certify positive grants.
func TestRecentFirstAcquisitionRejectsForgedWorldCertificate(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "recent-forged-certificate")
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, err := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "message", Text: "actual governed input", BodyHash: hash("actual governed input")})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	knowledge, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `SELECT set_config('dreamecho.recent_first_acquisition','true',true)`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO dreamecho_memory.recent_first_acquisitions(tenant_id,principal_id,region,instance_id,branch_id,observation_id,observer_id,purpose,source_id,source_revision,content_hash,event_sequence,occurred_at,acquisition_id,metadata_grant_id,generation_grant_id,private_grant_id,disclosure_grant_id,permission_epoch)VALUES($1,$2,$3,$4,$5,$6,$7,'story_generation',$8,1,$9,1,clock_timestamp(),$10,$11,$12,$13,$14,0)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID, id("observation"), scope.ObserverID, id("source"), hash("actual governed input"), id("acquisition"), id("record"), "de_record_"+strings.Repeat("1", 26), "de_record_"+strings.Repeat("2", 26), "de_record_"+strings.Repeat("3", 26))
		return err
	})
	var pe *pgconn.PgError
	if knowledge != platform.KnownNotCommitted || !errors.As(err, &pe) || pe.Code != "23514" || !strings.Contains(pe.Message, "actual current World") {
		t.Fatalf("forged additive marker was not rejected by its certificate guard: %s %v", knowledge, err)
	}
}

// The narrow additive exception must leave ordinary permission changes and
// revocations visible to strict, original manifest reads.
func TestRecentClassificationKeepsLegacyPermissionInvalidation(t *testing.T) {
	manager, service, scope, s := memoryFixture(t, "recent-legacy-permission")
	turn, run := id("turn"), id("run")
	_, err := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if err := seedRun(ctx, s, turn, run); err != nil {
			return err
		}
		ref, err := service.CreateInputSource(ctx, s, facade.InputSource{SourceID: id("source"), Kind: "message", Text: "sealed original", BodyHash: hash("sealed original")})
		if err != nil {
			return err
		}
		g, err := service.LockGovernance(ctx, s)
		if err != nil {
			return err
		}
		_, err = service.SealManifest(ctx, s, facade.ManifestCommand{ManifestID: id("manifest"), TurnID: turn, RunID: run, ContextHash: hash("context"), Sources: []facade.SourceRef{ref}, GovernanceRevision: &g.Revision})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if _, err := service.ReadManifest(ctx, s, id("manifest")); err != nil {
			return err
		}
		g, err := service.LockGovernance(ctx, s)
		if err != nil {
			return err
		}
		return service.GrantSource(ctx, s, facade.SourceGrant{GrantID: id("record"), SourceID: id("source"), SourceRevision: 1, ObserverID: scope.ObserverID, Purpose: "story_generation", Permission: "generation.use", PermissionRevision: g.Revision.PermissionRevision, ValidUntil: time.Now().UTC().Add(time.Hour)})
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, err := service.ReadManifest(ctx, s, id("manifest"))
		if !errors.Is(err, facade.ErrConflict) {
			t.Fatalf("ordinary permission INSERT did not invalidate the original manifest: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
