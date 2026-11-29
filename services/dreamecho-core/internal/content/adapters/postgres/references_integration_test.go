//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
)

func TestPrivateDraftUnownedCharacterReferenceCannotCommit(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("unowned_reference", "en-US")
	var request map[string]any
	if err := json.Unmarshal(c.RequestJSON, &request); err != nil {
		t.Fatal(err)
	}
	d := request["definition"].(map[string]any)
	characterID := f.id("character", "slot")
	d["characters"] = []any{map[string]any{"characterId": characterID, "displayName": "Unowned", "publicDescription": "Must not be adopted.", "initialKnowledgeSources": []any{}}}
	d["characterReferences"] = []any{map[string]any{"characterId": characterID, "characterAssetId": f.id("characterasset", "missing"), "revision": 1, "contentHash": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}
	c.RequestJSON, _ = json.Marshal(request)
	knowledge, err := f.within(context.Background(), func(ctx context.Context) error { _, e := f.service.Create(ctx, f.scope, c); return e })
	if err == nil || knowledge != platform.KnownNotCommitted {
		t.Fatalf("unowned library reference committed: %v %v", knowledge, err)
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var n int
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_content.packages WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			t.Fatalf("rejected reference left %d package writes", n)
		}
		return nil
	})
}

func referencedDraftCommand(f *draftFixture, label string, asset content.CharacterSnapshot) content.CreateCommand {
	c := f.command(label, "en-US")
	var r map[string]any
	json.Unmarshal(c.RequestJSON, &r)
	var a map[string]any
	json.Unmarshal(asset.DefinitionJSON, &a)
	d := r["definition"].(map[string]any)
	slot := f.id("character", "library_slot")
	d["characters"] = []any{map[string]any{"characterId": slot, "displayName": a["displayName"], "publicDescription": a["publicDescription"], "initialKnowledgeSources": []any{}}}
	d["characterReferences"] = []any{map[string]any{"characterId": slot, "characterAssetId": asset.Metadata.CharacterAssetID, "revision": asset.Metadata.Revision, "contentHash": asset.Metadata.ContentHash}}
	c.RequestJSON, _ = json.Marshal(r)
	return c
}
func TestPrivateDraftCharacterLineageSurvivesArchiveAndDetachmentThenErases(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	cc := characterCommand(f, "referenced")
	var asset content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; asset, e = svc.Create(ctx, f.scope, cc); return e })
	c := referencedDraftCommand(f, "adopt", asset.Snapshot)
	first := f.create(c)
	archive := content.CharacterArchiveCommand{OperationID: f.id("operation", "archive_ref"), CharacterAssetID: cc.CharacterAssetID, IdempotencyKey: "character_archive_ref_original", IfMatch: asset.Receipt.Metadata.ETag, RequestJSON: []byte(`{"reason":"owner_requested"}`), AuthorizationVersion: 1}
	f.tx(func(ctx context.Context) error { _, e := svc.Archive(ctx, f.scope, archive); return e })
	// Existing immutable content remains unchanged and readable after archive.
	if got := f.head(c.PackageID); got.Snapshot.Availability != "available" || !bytes.Equal(got.Snapshot.DefinitionJSON, first.Snapshot.DefinitionJSON) {
		t.Fatal("archive changed an already adopted world")
	}
	denied := referencedDraftCommand(f, "after_archive", asset.Snapshot)
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := f.service.Create(ctx, f.scope, denied); return e }); e == nil || k != platform.KnownNotCommitted {
		t.Fatal("archived asset allowed a new adoption", k, e)
	}
	var request map[string]any
	json.Unmarshal(c.RequestJSON, &request)
	d := request["definition"].(map[string]any)
	d["title"] = "An unrelated revision after archive"
	raw, _ := json.Marshal(request)
	u := content.UpdateCommand{OperationID: f.id("operation", "archive_unchanged"), PackageID: c.PackageID, IdempotencyKey: "unchanged_archived_reference_key", IfMatch: first.Receipt.Metadata.ETag, RequestJSON: raw, AuthorizationVersion: 1}
	second := f.update(u)
	// Even deliberate detachment inherits deletion lineage; it is not a laundering path.
	delete(d, "characterReferences")
	d["title"] = "Detached visible reference retains provenance"
	raw, _ = json.Marshal(request)
	u.OperationID = f.id("operation", "detach")
	u.IdempotencyKey = "detached_character_reference_key"
	u.IfMatch = second.Receipt.Metadata.ETag
	u.RequestJSON = raw
	third := f.update(u)
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var n int
		e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_content.draft_character_dependencies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND character_content_hash=$4", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, asset.Receipt.Metadata.ContentHash).Scan(&n)
		if e == nil && n != 3 {
			t.Fatalf("reference inheritance lost a revision: %d", n)
		}
		return e
	})
	f.tx(func(ctx context.Context) error {
		_, e := svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: cc.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "library_lineage")})
		return e
	})
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var sources, descendants, erased int
		e := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.character_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.draft_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.private_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND body_state='ERASED')`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&sources, &descendants, &erased)
		t.Logf("erase boundary markers=%d descendants=%d redacted=%d", sources, descendants, erased)
		return e
	})
	for revision := uint64(1); revision <= 3; revision++ {
		f.tx(func(ctx context.Context) error {
			s, e := f.service.ReadRevision(ctx, f.scope, c.PackageID, revision)
			if e == nil && (s.Availability != "erased" || s.ErasureScope != "owner_body_hash" || len(s.DefinitionJSON) != 0 || s.ErasedAt.IsZero()) {
				t.Fatalf("revision %d survived source erase", revision)
			}
			return e
		})
	}
	if got := f.create(c); got.Receipt != first.Receipt || got.Snapshot.Availability != "erased" {
		t.Fatal("erasure changed original creation receipt")
	}
	f.tx(func(ctx context.Context) error {
		d, e := f.service.DecodeUpdate(c.PackageID, u.IfMatch, u.RequestJSON)
		if e != nil {
			return e
		}
		got, e := f.service.InspectUpdate(ctx, f.scope, c.PackageID, u.IdempotencyKey, d.RequestFingerprint)
		if e == nil && (got.Receipt != third.Receipt || got.Snapshot.Availability != "erased") {
			t.Fatal("detached receipt rewritten or body resurrected")
		}
		return e
	})
}

func TestPrivateDraftCharacterProjectionCannotBeSpoofed(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	var a content.CharacterWrite
	f.tx(func(ctx context.Context) error {
		var e error
		a, e = svc.Create(ctx, f.scope, characterCommand(f, "projection"))
		return e
	})
	c := referencedDraftCommand(f, "spoof", a.Snapshot)
	var r map[string]any
	json.Unmarshal(c.RequestJSON, &r)
	r["definition"].(map[string]any)["characters"].([]any)[0].(map[string]any)["publicDescription"] = "Forged description under a valid library reference"
	c.RequestJSON, _ = json.Marshal(r)
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := f.service.Create(ctx, f.scope, c); return e }); !errors.Is(e, content.ErrInvalid) || k != platform.KnownNotCommitted {
		t.Fatal("forged immutable library projection committed", k, e)
	}
}

func TestPrivateDraftCharacterDependencyCannotAttachUnrelatedOwnedBody(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "unrelated")
	var role content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; role, e = svc.Create(ctx, f.scope, c); return e })
	independent := f.create(f.command("independent", "en-US"))
	k, e := f.within(context.Background(), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.draft_character_dependencies(tenant_id,principal_id,region,package_id,revision,content_hash,character_asset_id,character_revision,character_content_hash,parent_revision)VALUES($1,$2,$3,$4,1,$5,$6,1,$7,NULL)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, independent.Receipt.Metadata.PackageID, independent.Receipt.Metadata.ContentHash, c.CharacterAssetID, role.Receipt.Metadata.ContentHash)
		return e
	})
	var postgresError *pgconn.PgError
	if !errors.As(e, &postgresError) || postgresError.Code != "23514" || postgresError.ConstraintName != "draft_character_reference_invalid" || k != platform.KnownNotCommitted {
		t.Fatal("false lineage was not rejected by its actual provenance guard", k, e)
	}
}

func TestPrivateDraftCharacterErasurePreservesIndependentSameByteOriginal(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	cc := characterCommand(f, "same_bytes")
	var role content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; role, e = svc.Create(ctx, f.scope, cc); return e })
	dependentCommand := referencedDraftCommand(f, "derived", role.Snapshot)
	dependent := f.create(dependentCommand)
	var request map[string]any
	json.Unmarshal(dependentCommand.RequestJSON, &request)
	definition := request["definition"].(map[string]any)
	delete(definition, "characterReferences")
	definition["title"] = "Independent original with identical final bytes"
	raw, _ := json.Marshal(request)
	independentCommand := f.command("independent_same_bytes", "en-US")
	independentCommand.RequestJSON = raw
	independent := f.create(independentCommand)
	update := content.UpdateCommand{OperationID: f.id("operation", "same_bytes_update"), PackageID: dependentCommand.PackageID, IdempotencyKey: "same_bytes_derived_update_key", IfMatch: dependent.Receipt.Metadata.ETag, RequestJSON: raw, AuthorizationVersion: 1}
	derived := f.update(update)
	if independent.Receipt.Metadata.ContentHash != derived.Receipt.Metadata.ContentHash {
		t.Fatal("fixture does not exercise identical bytes with distinct provenance")
	}
	f.tx(func(ctx context.Context) error {
		_, e := svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: cc.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "same_bytes")})
		return e
	})
	f.tx(func(ctx context.Context) error {
		s, e := f.service.GetSnapshot(ctx, f.scope, independentCommand.PackageID)
		if e == nil && (s.Availability != "available" || !bytes.Equal(s.DefinitionJSON, independent.Snapshot.DefinitionJSON)) {
			t.Fatal("character lineage erased independent same-byte original")
		}
		return e
	})
	f.tx(func(ctx context.Context) error {
		s, e := f.service.ReadRevision(ctx, f.scope, dependentCommand.PackageID, 2)
		if e == nil && (s.Availability != "erased" || s.ErasureScope != "logical_revision" || len(s.DefinitionJSON) != 0) {
			t.Fatal("derived logical revision needs an exact logical erasure proof")
		}
		return e
	})
	definition["title"] = "Attempt to continue an erased logical predecessor"
	fresh, _ := json.Marshal(request)
	blocked := content.UpdateCommand{OperationID: f.id("operation", "logical_erased_update"), PackageID: dependentCommand.PackageID, IdempotencyKey: "logical_erased_update_key", IfMatch: derived.Receipt.Metadata.ETag, RequestJSON: fresh, AuthorizationVersion: 1}
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := f.service.Update(ctx, f.scope, blocked); return e }); !errors.Is(e, content.ErrSuppressed) || k != platform.KnownNotCommitted {
		t.Fatal("erased logical head must be rejected before successor generation", k, e)
	}

}
