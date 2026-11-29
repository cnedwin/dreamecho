//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func createCharacterNamed(f *draftFixture, svc *content.CharacterService, label, name string, tags []string) (content.CharacterCreateCommand, content.CharacterWrite) {
	f.t.Helper()
	c := characterCommand(f, label)
	var body map[string]any
	json.Unmarshal(c.RequestJSON, &body)
	d := body["definition"].(map[string]any)
	d["displayName"] = name
	d["tags"] = tags
	c.RequestJSON, _ = json.Marshal(body)
	var result content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; result, e = svc.Create(ctx, f.scope, c); return e })
	return c, result
}
func characterPage(f *draftFixture, svc *content.CharacterService, q content.CharacterListQuery) content.CharacterPage {
	f.t.Helper()
	var page content.CharacterPage
	f.tx(func(ctx context.Context) error { var e error; page, e = svc.List(ctx, f.scope, q); return e })
	return page
}

func TestCharacterAssetDirectoryFreezesRevisionFiltersAndExcludesNewWrites(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	q := content.CharacterListQuery{Search: "Mira", Status: "active", Limit: 1}
	empty := characterPage(f, svc, q)
	if empty.Watermark != 0 || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != "" {
		t.Fatal("empty owner catalog fabricated history")
	}
	commands := []content.CharacterCreateCommand{}
	writes := []content.CharacterWrite{}
	for n := 0; n < 4; n++ {
		c, v := createCharacterNamed(f, svc, fmt.Sprint(n), fmt.Sprintf("Mira %d", n), []string{"blue"})
		commands = append(commands, c)
		writes = append(writes, v)
	}
	first := characterPage(f, svc, q)
	if len(first.Items) != 1 || first.Watermark != 4 || first.NextCursor == "" {
		t.Fatal("initial bounded directory page missing", len(first.Items), first.Watermark)
	}
	createCharacterNamed(f, svc, "later", "Mira later", []string{"blue"})
	f.tx(func(ctx context.Context) error {
		_, e := svc.Update(ctx, f.scope, characterEdit(f, commands[1], "rename_later", writes[1].Receipt.Metadata.ETag, "No longer matches"))
		return e
	})
	f.tx(func(ctx context.Context) error {
		_, e := svc.Archive(ctx, f.scope, characterArchive(f, commands[2], "archive_later", writes[2].Receipt.Metadata.ETag))
		return e
	})
	seen := map[string]bool{first.Items[0].Metadata.CharacterAssetID: true}
	for cursor := first.NextCursor; cursor != ""; {
		q.Cursor = cursor
		page := characterPage(f, svc, q)
		if page.Watermark != 4 {
			t.Fatal("cursor silently changed directory watermark")
		}
		for _, item := range page.Items {
			if seen[item.Metadata.CharacterAssetID] || item.Metadata.Revision != 1 || item.Metadata.Status != "active" {
				t.Fatal("frozen page duplicated or used current mutable head")
			}
			seen[item.Metadata.CharacterAssetID] = true
		}
		cursor = page.NextCursor
	}
	if len(seen) != 4 {
		t.Fatal("concurrent editing/archive changed historical search membership", len(seen))
	}
}

func TestCharacterAssetDirectorySearchIsLiteralAllTagsAndCursorBound(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	_, special := createCharacterNamed(f, svc, "literal", "Ärin%_ keeper", []string{"blue", "Blue"})
	createCharacterNamed(f, svc, "wildcard", "ArinABC keeper", []string{"blue"})
	q := content.CharacterListQuery{Search: "%_", Tags: []string{"blue", "Blue"}, Status: "all", Limit: 32}
	page := characterPage(f, svc, q)
	if len(page.Items) != 1 || page.Items[0].Metadata != special.Receipt.Metadata {
		t.Fatal("search treated %/_ as wildcard or tags as OR")
	}
	q.Search = "ärin"
	q.Tags = []string{"blue"}
	if got := characterPage(f, svc, q); len(got.Items) != 1 {
		t.Fatal("literal Unicode lowercase search lost authorized match", len(got.Items))
	}
	q.Search = ""
	q.Limit = 1
	page = characterPage(f, svc, q)
	if page.NextCursor == "" {
		t.Fatal("missing second-page cursor")
	}
	q.Cursor = page.NextCursor
	q.Limit = 2
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.List(ctx, f.scope, q); return e }); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrCharacterCursor) {
		t.Fatal("changed query borrowed cursor", k, e)
	}
}

func TestCharacterAssetOriginalReadAfterRealCommitKnowledgeLossIsBodylessProof(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "unknown")
	var original content.CharacterWrite
	// PostgreSQL really commits. Only this caller's ACK knowledge is discarded.
	within := func(ctx context.Context, fn func(context.Context) error) (platform.CommitKnowledge, error) {
		k, e := f.within(ctx, fn)
		if k == platform.Committed && e == nil {
			return platform.UnknownCommit, errors.New("lost local acknowledgement after actual COMMIT")
		}
		return k, e
	}
	k, e := within(context.Background(), func(ctx context.Context) error { var e error; original, e = svc.Create(ctx, f.scope, c); return e })
	if k != platform.UnknownCommit || e == nil {
		t.Fatal("fault seam did not retain unknown outcome", k, e)
	}
	decoded, e := svc.DecodeCreate(c.RequestJSON)
	if e != nil {
		t.Fatal(e)
	}
	f.tx(func(ctx context.Context) error {
		got, e := svc.Inspect(ctx, f.scope, content.CharacterOriginalQuery{OperationType: "character.create", TargetID: "character-assets", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: decoded.RequestFingerprint})
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(got.Receipt, original.Receipt) {
			t.Fatal("original-only read substituted a receipt")
		}
		tx, _ := platform.Session(ctx)
		var count int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.character_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&count); e == nil && count != 1 {
			t.Fatal("read-only recovery created another operation", count)
		}
		return e
	})
}
