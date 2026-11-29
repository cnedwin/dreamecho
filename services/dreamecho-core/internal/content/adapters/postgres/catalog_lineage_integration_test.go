//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
)

func TestDraftCatalogLogicalErasureKeepsIndependentSameByteOriginal(t *testing.T) {
	f := newDraftFixture(t)
	roles := characterService(f)
	directory := draftCatalogService(f)
	var role content.CharacterWrite
	cc := characterCommand(f, "catalog_lineage")
	f.tx(func(ctx context.Context) error { var e error; role, e = roles.Create(ctx, f.scope, cc); return e })
	derivedCommand := referencedDraftCommand(f, "derived_catalog", role.Snapshot)
	derived := f.create(derivedCommand)
	var request map[string]any
	json.Unmarshal(derivedCommand.RequestJSON, &request)
	delete(request["definition"].(map[string]any), "characterReferences")
	request["definition"].(map[string]any)["title"] = "Same bytes, distinct actual origins"
	raw, _ := json.Marshal(request)
	u := f.updateCommand("detach_catalog", derivedCommand.PackageID, derived.Snapshot.Metadata.ETag, "unused", "en-US")
	u.RequestJSON = raw
	detached := f.update(u)
	independentCommand := f.command("independent_catalog", "en-US")
	independentCommand.RequestJSON = raw
	independent := f.create(independentCommand)
	if independent.Receipt.Metadata.ContentHash != detached.Receipt.Metadata.ContentHash {
		t.Fatal("same-byte fixture did not deduplicate body")
	}
	f.tx(func(ctx context.Context) error {
		_, e := roles.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: cc.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "catalog_lineage")})
		return e
	})
	page := draftCatalogPage(f, directory, content.DraftListQuery{Limit: 32})
	if len(page.Items) != 1 || page.Items[0].Metadata.PackageID != independentCommand.PackageID || page.Items[0].Title != "Same bytes, distinct actual origins" {
		t.Fatal("directory missed logical suppression or erased an independent original")
	}
}
