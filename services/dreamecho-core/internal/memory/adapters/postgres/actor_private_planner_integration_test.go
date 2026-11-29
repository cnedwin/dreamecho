//go:build integration

package postgres_test

import (
	"context"
	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"errors"
	"testing"
)

// These require the actual disposable migrated PostgreSQL instance. No fake
// database or SQL-string assertion can satisfy this test. NOT_RUN by worker.
func TestActorPrivateNoReleaseNeverCreatesPrivateBootstrap(t *testing.T) {
	manager, service, scope, owner := memoryFixture(t, "actor-private-no-release")
	k, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		c := makeCompile(owner, id("context"))
		c.Purpose = "character_response"
		_, err := service.CompileActorPrivatePlanning(ctx, owner, facade.ActorPrivateContextCommand{Compile: c, ReleaseHash: hash("ungranted-release")})
		if !errors.Is(err, facade.ErrBlocked) {
			t.Fatalf("private planning without current release: %v", err)
		}
		tx, err := platform.Session(ctx)
		if err != nil {
			return err
		}
		var count int
		if err = tx.QueryRow(ctx, `SELECT count(*)FROM dreamecho_memory.approved_experiment_bootstraps_v2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, owner.TenantID, owner.PrincipalID, owner.Region, owner.InstanceID, owner.BranchID).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			t.Fatal("denied private planning created a bootstrap")
		}
		return nil
	})
	if e != nil || k != platform.Committed {
		t.Fatalf("known authorization denial/readback transaction: %s %v", k, e)
	}
}
func TestActorPrivateCurrentObserverCannotSwitchToOtherRole(t *testing.T) {
	manager, service, scope, owner := memoryFixture(t, "actor-private-other-role")
	k, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		c := makeCompile(owner, id("context"))
		c.ObserverID = alternate("character")
		c.Purpose = "character_response"
		_, err := service.CompileActorPrivatePlanning(ctx, owner, facade.ActorPrivateContextCommand{Compile: c, ReleaseHash: hash("ungranted-release")})
		if !errors.Is(err, facade.ErrBlocked) {
			t.Fatalf("private actor switch was not refused: %v", err)
		}
		return nil
	})
	if e != nil || k != platform.Committed {
		t.Fatalf("observer denial damaged transaction: %s %v", k, e)
	}
}
func TestActorPrivateCertificatePolicyDoesNotWidenOrdinaryPublicSources(t *testing.T) {
	manager, service, scope, owner := memoryFixture(t, "actor-public-separate-rls")
	_, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, err := service.CreateInputSource(ctx, owner, facade.InputSource{SourceID: id("source"), Kind: "message", ObserverID: id("character"), BodyHash: hash("private actor body"), Text: "private actor body"})
		return err
	})
	if e != nil {
		t.Fatal(e)
	}
	scope.ObserverID = ""
	k, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if _, err := service.ReadSourceBody(ctx, owner, id("source")); !errors.Is(err, facade.ErrNotFound) {
			t.Fatalf("public observer accessed private original: %v", err)
		}
		tx, err := platform.Session(ctx)
		if err != nil {
			return err
		}
		var visible int
		if err = tx.QueryRow(ctx, `SELECT count(*)FROM dreamecho_memory.source_bodies WHERE source_id=$1`, id("source")).Scan(&visible); err != nil {
			return err
		}
		if visible != 0 {
			t.Fatal("new declassification code widened private-body RLS")
		}
		return nil
	})
	if e != nil || k != platform.Committed {
		t.Fatalf("public scope read failed: %s %v", k, e)
	}
}
