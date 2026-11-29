//go:build integration

package postgres_test

import (
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"testing"
	"time"
)

func TestCommittedBodyRequiresOriginalPersistentGrant(t *testing.T) {
	f := newFixture(t, false)
	command := f.command("persistent-grant")
	f.accept(command)
	expires := time.Now().UTC().Add(time.Second)
	k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: f.scope.TenantID, PrincipalID: f.scope.PrincipalID, Region: f.scope.Region, InstanceID: f.scope.InstanceID, BranchID: f.scope.BranchID, ObserverID: f.id("character", "a")}, func(ctx context.Context) error {
		g, e := f.config.Memory.LockGovernance(ctx, memory.Scope(f.scope))
		if e != nil {
			return e
		}
		return f.config.Memory.GrantSource(ctx, memory.Scope(f.scope), memory.SourceGrant{GrantID: f.id("record", "persistent-grant"), SourceID: command.InputSourceID, SourceRevision: 1, ObserverID: f.id("character", "a"), Purpose: "character_response", Permission: "generation.use", PermissionRevision: g.Revision.PermissionRevision, ValidUntil: expires})
	})
	if e != nil || k != platform.Committed {
		t.Fatal("observer-scoped grant fixture failed", e)
	}
	prepared := f.prepare(command)
	committed, e := f.service.Commit(context.Background(), f.scope, f.commitCommand(command, prepared))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.service.ReadResult(context.Background(), f.scope, command.Identity); e != nil {
		t.Fatal("fresh original grant denied", e)
	}
	if remaining := time.Until(expires.Add(50 * time.Millisecond)); remaining > 0 {
		time.Sleep(remaining)
	}
	if _, e = f.service.ReadResult(context.Background(), f.scope, command.Identity); e == nil {
		t.Fatal("expired original persistent grant left committed body readable")
	}
	inspection, e := f.service.InspectOriginalCommit(context.Background(), f.scope, command.Identity)
	if e != nil || inspection.Snapshot.Receipt == nil || *inspection.Snapshot.Receipt != *committed.Snapshot.Receipt {
		t.Fatal("body revocation removed immutable business receipt", e)
	}
	metadata, e := f.service.TerminalMetadata(context.Background(), f.scope, command.Identity)
	if e != nil || metadata.Kind != "COMMITTED" {
		t.Fatal("body revocation removed terminal metadata", e)
	}
}
