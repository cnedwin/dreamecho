//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"dreamecho.local/core/internal/memory/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// NOT_RUN. Uses the actual migrated PostgreSQL/RLS and existing lease authority.
// This checks no-certificate compatibility and fail-closed scope/read behavior;
// full positive actor-stage certificate expiry needs the integrated 71 fixture.
func TestActorPrivateLeaseExtensionDoesNotGrantPrivateRead(t *testing.T) {
	manager, service, scope, owner := memoryFixture(t, "actor-private-lease")
	_, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		_, e := service.CreateInputSource(ctx, owner, facade.InputSource{SourceID: id("source"), Kind: "message", ObserverID: id("character"), BodyHash: hash("private lease fixture"), Text: "private lease fixture"})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	scope.ObserverID = ""
	k, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var issued int
		e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_memory.player_memory_sources_view_lease($1,$2,$3,$4,$5,ARRAY[$6]::text[])`, owner.TenantID, owner.PrincipalID, owner.Region, owner.InstanceID, owner.BranchID, id("source")).Scan(&issued)
		if e == nil && issued != 0 {
			t.Fatal("public observer obtained a private-source display lease")
		}
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatalf("private read must remain unavailable: %s %v", k, e)
	}
}

func TestActorPrivateLeaseExtensionPreservesOrdinaryPublicLease(t *testing.T) {
	manager, service, scope, owner := memoryFixture(t, "actor-public-ordinary-lease")
	scope.ObserverID = ""
	k, e := manager.Within(context.Background(), scope, func(ctx context.Context) error {
		if _, e := service.CreateInputSource(ctx, owner, facade.InputSource{SourceID: id("source"), Kind: "message", BodyHash: hash("public lease fixture"), Text: "public lease fixture"}); e != nil {
			return e
		}
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var issued, until time.Time
		e = tx.QueryRow(ctx, `SELECT issued_at,expires_at FROM dreamecho_memory.player_memory_sources_view_lease($1,$2,$3,$4,$5,ARRAY[$6]::text[])`, owner.TenantID, owner.PrincipalID, owner.Region, owner.InstanceID, owner.BranchID, id("source")).Scan(&issued, &until)
		if e != nil {
			return e
		}
		if !until.After(issued) || until.Sub(issued) > 30*time.Second {
			t.Fatal("actor metadata extension changed the bounded ordinary public lease")
		}
		var denied bool
		e = tx.QueryRow(ctx, `SELECT dreamecho_memory.actor_public_sources_until_v1($1,$2,$3,$4,$5,ARRAY[$6]::text[])='-infinity'::timestamptz`, owner.TenantID, alternate("principal"), owner.Region, owner.InstanceID, owner.BranchID, id("source")).Scan(&denied)
		if e == nil && !denied {
			t.Fatal("cross-owner metadata request must not obtain an unbounded expiry")
		}
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatalf("actual ordinary source lease: %s %v", k, e)
	}
}
