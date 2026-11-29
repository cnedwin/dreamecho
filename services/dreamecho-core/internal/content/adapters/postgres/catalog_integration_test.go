//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/adapters/definition"
	adapter "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func draftCatalogService(f *draftFixture) *content.DraftCatalogService {
	f.t.Helper()
	cursor, e := definition.NewDraftCatalogCursorCodec(bytes.Repeat([]byte{19}, 32), time.Minute)
	if e != nil {
		f.t.Fatal(e)
	}
	return content.NewDraftCatalogService(adapter.NewStore(), cursor)
}

func TestDraftCatalogFreezesMembershipWhileReturningCurrentHeadMetadata(t *testing.T) {
	f := newDraftFixture(t)
	svc := draftCatalogService(f)
	a := f.command("head_a", "en-US")
	b := f.command("head_b", "en-US")
	f.create(a)
	f.create(b)
	first := draftCatalogPage(f, svc, content.DraftListQuery{Limit: 1})
	newVersion := f.update(f.updateCommand("current_title", b.PackageID, f.head(b.PackageID).Metadata.ETag, "Updated while paging", "ja-JP"))
	f.create(f.command("after_cutoff", "en-US"))
	next := draftCatalogPage(f, svc, content.DraftListQuery{Limit: 1, Cursor: first.NextCursor})
	if next.Watermark != 2 || len(next.Items) != 1 || next.Items[0].Metadata != newVersion.Receipt.Metadata || next.Items[0].Title != "Updated while paging" || next.NextCursor != "" {
		t.Fatal("page mixed creation membership with frozen or unrelated heads")
	}
	var actual time.Time
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT created_at FROM dreamecho_content.draft_revisions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4 AND revision=2`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, b.PackageID).Scan(&actual)
	})
	if !next.Items[0].UpdatedAt.Equal(actual) {
		t.Fatal("catalog update time was guessed from list time or original creation")
	}
}

func TestDraftCatalogCurrentErasureHidesTitlesBeforeContinuation(t *testing.T) {
	f := newDraftFixture(t)
	svc := draftCatalogService(f)
	a := f.command("visible_first", "en-US")
	b := f.command("erased_next", "en-US")
	var raw map[string]any
	json.Unmarshal(b.RequestJSON, &raw)
	raw["definition"].(map[string]any)["title"] = "Private second title"
	b.RequestJSON, _ = json.Marshal(raw)
	f.create(a)
	f.create(b)
	first := draftCatalogPage(f, svc, content.DraftListQuery{Limit: 1})
	f.tx(func(ctx context.Context) error {
		_, e := f.service.EraseSnapshot(ctx, f.scope, content.ErasureCommand{PackageID: b.PackageID, ErasureID: f.id("erasure", "catalog")})
		return e
	})
	next := draftCatalogPage(f, svc, content.DraftListQuery{Limit: 1, Cursor: first.NextCursor})
	if len(next.Items) != 0 || next.Watermark != 2 || next.NextCursor != "" {
		t.Fatal("erased title or creation metadata leaked through continuation")
	}
}

func TestDraftCatalogRejectsBorrowedCursorsAndForeignOwnerPoolContext(t *testing.T) {
	f := newDraftFixture(t)
	svc := draftCatalogService(f)
	f.create(f.command("scope_a", "en-US"))
	f.create(f.command("scope_b", "en-US"))
	first := draftCatalogPage(f, svc, content.DraftListQuery{Limit: 1})
	if k, e := f.within(context.Background(), func(ctx context.Context) error {
		_, e := svc.ListDrafts(ctx, f.scope, content.DraftListQuery{Limit: 2, Cursor: first.NextCursor})
		return e
	}); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrDraftCatalogCursor) {
		t.Fatal("cursor query was changed", k, e)
	}
	other := f.scope
	other.PrincipalID = f.id("principal", "foreign_catalog")
	k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: other.TenantID, PrincipalID: other.PrincipalID, Region: other.Region}, func(ctx context.Context) error {
		page, e := svc.ListDrafts(ctx, other, content.DraftListQuery{Limit: 32})
		if e != nil {
			return e
		}
		if len(page.Items) != 0 || page.Watermark != 0 {
			return errors.New("foreign owner saw a directory")
		}
		_, e = svc.ListDrafts(ctx, other, content.DraftListQuery{Limit: 1, Cursor: first.NextCursor})
		return e
	})
	if k != platform.KnownNotCommitted || !errors.Is(e, content.ErrDraftCatalogCursor) {
		t.Fatal("cursor crossed owners", k, e)
	}
	if own := draftCatalogPage(f, svc, content.DraftListQuery{Limit: 32}); len(own.Items) != 2 || own.Watermark != 2 {
		t.Fatal("pool context did not return to original owner")
	}
}

func TestDraftCatalogDirectSQLCannotForgeOrAdvanceCreationOrdinal(t *testing.T) {
	f := newDraftFixture(t)
	f.create(f.command("ordinal", "en-US"))
	for _, query := range []string{
		`UPDATE dreamecho_content.private_draft_catalogs SET sequence=sequence+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`,
		`UPDATE dreamecho_content.private_draft_catalog_entries SET creation_ordinal=2 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`,
		`DELETE FROM dreamecho_content.private_draft_catalog_entries WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`,
	} {
		if k, e := f.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, query, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
			return e
		}); k != platform.KnownNotCommitted || e == nil {
			t.Fatal("raw SQL forged creation membership", k, e)
		}
	}
	var forced, grants int
	e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='dreamecho_content' AND c.relname=ANY($1) AND c.relrowsecurity AND c.relforcerowsecurity),(SELECT count(*) FROM unnest($1::text[])t(n) WHERE has_table_privilege('dreamecho_runtime','dreamecho_content.'||t.n,'SELECT') OR has_table_privilege('dreamecho_job_discovery','dreamecho_content.'||t.n,'SELECT'))`, []string{"private_draft_catalogs", "private_draft_catalog_entries"}).Scan(&forced, &grants)
	if e != nil || forced != 2 || grants != 0 {
		t.Fatal("catalog broadened RLS/service grants", forced, grants, e)
	}
}
func draftCatalogPage(f *draftFixture, svc *content.DraftCatalogService, q content.DraftListQuery) content.DraftPage {
	f.t.Helper()
	var page content.DraftPage
	f.tx(func(ctx context.Context) error { var e error; page, e = svc.ListDrafts(ctx, f.scope, q); return e })
	return page
}
func TestDraftCatalogListsCurrentHeadsUsingRealCreationOrdinals(t *testing.T) {
	f := newDraftFixture(t)
	svc := draftCatalogService(f)
	empty := draftCatalogPage(f, svc, content.DraftListQuery{Limit: 1})
	if empty.Watermark != 0 || len(empty.Items) != 0 || empty.Items == nil {
		t.Fatal("empty catalog fabricated creation history")
	}
	a := f.command("catalog_a", "en-US")
	b := f.command("catalog_b", "en-US")
	f.create(a)
	f.create(b)
	page := draftCatalogPage(f, svc, content.DraftListQuery{Limit: 1})
	if page.Watermark != 2 || len(page.Items) != 1 || page.NextCursor == "" || page.Items[0].Metadata.PackageID != a.PackageID {
		t.Fatal("directory has no stable bounded creation order")
	}
}
