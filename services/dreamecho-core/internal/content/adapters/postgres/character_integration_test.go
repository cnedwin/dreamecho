//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/adapters/definition"
	adapter "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

func characterService(f *draftFixture) *content.CharacterService {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		f.t.Fatal(err)
	}
	v, err := wire.NewValidator(raw)
	if err != nil {
		f.t.Fatal(err)
	}
	cursor, err := definition.NewCharacterCursorCodec(bytes.Repeat([]byte{7}, 32), time.Minute)
	if err != nil {
		f.t.Fatal(err)
	}
	return content.NewCharacterService(adapter.NewStore(), definition.NewDecoder(v), cursor)
}

func characterCommand(f *draftFixture, label string) content.CharacterCreateCommand {
	raw, _ := json.Marshal(map[string]any{"definition": map[string]any{"displayName": "DreamEcho original character", "publicDescription": "A new private original.", "tags": []string{"adventure"}, "extensions": []any{}}})
	return content.CharacterCreateCommand{OperationID: f.id("operation", "character_"+label), CharacterAssetID: f.id("characterasset", label), IdempotencyKey: "character_original_" + label, RequestJSON: raw, AuthorizationVersion: 1}
}

func TestCharacterAssetCreateUpdateArchiveAndOriginalRecovery(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "lifecycle")
	var original content.CharacterWrite
	f.tx(func(ctx context.Context) error {
		var err error
		original, err = svc.Create(ctx, f.scope, c)
		return err
	})
	if original.Receipt.Metadata.Revision != 1 || original.Receipt.Metadata.Status != "active" || original.Snapshot.Availability != "available" {
		t.Fatal("missing immutable first role version")
	}
	update := characterEdit(f, c, "update", original.Receipt.Metadata.ETag, "Edited original")
	var second content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; second, e = svc.Update(ctx, f.scope, update); return e })
	if second.Receipt.Metadata.Revision != 2 || second.Receipt.PreviousMetadata == nil || *second.Receipt.PreviousMetadata != original.Receipt.Metadata {
		t.Fatal("update did not freeze predecessor")
	}
	archive := characterArchive(f, c, "archive", second.Receipt.Metadata.ETag)
	var archived content.CharacterWrite
	f.tx(func(ctx context.Context) error {
		var e error
		archived, e = svc.Archive(ctx, f.scope, archive)
		return e
	})
	if archived.Receipt.Metadata.Revision != 3 || archived.Receipt.Metadata.Status != "archived" || archived.Receipt.Metadata.ContentHash != second.Receipt.Metadata.ContentHash {
		t.Fatal("archive is not a new metadata revision")
	}
	f.tx(func(ctx context.Context) error {
		replay, e := svc.Update(ctx, f.scope, update)
		if e != nil {
			return e
		}
		if !replay.Replayed || !reflect.DeepEqual(replay.Receipt, second.Receipt) {
			t.Fatal("original update replaced by latest archived head")
		}
		head, e := svc.GetHead(ctx, f.scope, c.CharacterAssetID)
		if e != nil {
			return e
		}
		if head.Metadata != archived.Receipt.Metadata || head.HeadOperationID != archive.OperationID {
			t.Fatal("replay changed archived head")
		}
		first, e := svc.Create(ctx, f.scope, c)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(first.Receipt, original.Receipt) || !bytes.Equal(first.Snapshot.DefinitionJSON, original.Snapshot.DefinitionJSON) {
			t.Fatal("create replay changed after later revisions")
		}
		return nil
	})
	late := characterEdit(f, c, "after_archive", archived.Receipt.Metadata.ETag, "Cannot edit")
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Update(ctx, f.scope, late); return e }); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrCharacterArchived) {
		t.Fatal("archived role accepted new edit", k, e)
	}
}

func characterEdit(f *draftFixture, base content.CharacterCreateCommand, label, tag, name string) content.CharacterUpdateCommand {
	var raw map[string]any
	json.Unmarshal(base.RequestJSON, &raw)
	raw["definition"].(map[string]any)["displayName"] = name
	body, _ := json.Marshal(raw)
	return content.CharacterUpdateCommand{OperationID: f.id("operation", "edit_"+label), CharacterAssetID: base.CharacterAssetID, IdempotencyKey: "character_update_" + label, IfMatch: tag, RequestJSON: body, AuthorizationVersion: 1}
}
func characterArchive(f *draftFixture, base content.CharacterCreateCommand, label, tag string) content.CharacterArchiveCommand {
	return content.CharacterArchiveCommand{OperationID: f.id("operation", "archive_"+label), CharacterAssetID: base.CharacterAssetID, IdempotencyKey: "character_archive_" + label, IfMatch: tag, RequestJSON: []byte(`{"reason":"owner_requested"}`), AuthorizationVersion: 1}
}

func TestCharacterAssetTwentySameKeyCreatesOneIdentity(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	base := characterCommand(f, "samekey")
	type result struct {
		v content.CharacterWrite
		e error
	}
	done := make(chan result, 20)
	var group sync.WaitGroup
	for n := 0; n < 20; n++ {
		group.Add(1)
		go func(n int) {
			defer group.Done()
			c := base
			c.CharacterAssetID = f.id("characterasset", fmt.Sprint(n))
			c.OperationID = f.id("operation", fmt.Sprint(n))
			var v content.CharacterWrite
			k, e := f.within(context.Background(), func(ctx context.Context) error { var e error; v, e = svc.Create(ctx, f.scope, c); return e })
			if e == nil && k != platform.Committed {
				e = fmt.Errorf("unexpected commit %s", k)
			}
			done <- result{v, e}
		}(n)
	}
	group.Wait()
	close(done)
	var first *content.CharacterReceipt
	for got := range done {
		if got.e != nil {
			t.Fatal(got.e)
		}
		if first == nil {
			v := got.v.Receipt
			first = &v
		}
		if !reflect.DeepEqual(got.v.Receipt, *first) {
			t.Fatal("same key created a second character identity")
		}
	}
	var count, sequence int
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.character_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),sequence FROM dreamecho_content.character_catalogs WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&count, &sequence)
	})
	if count != 1 || sequence != 1 {
		t.Fatal("same key advanced catalog repeatedly", count, sequence)
	}
}

func TestCharacterAssetDifferentKeysCASAndArchiveHaveOneWinner(t *testing.T) {
	for _, archiveRace := range []bool{false, true} {
		t.Run(fmt.Sprint(archiveRace), func(t *testing.T) {
			f := newDraftFixture(t)
			svc := characterService(f)
			c := characterCommand(f, "cas")
			var first content.CharacterWrite
			f.tx(func(ctx context.Context) error { var e error; first, e = svc.Create(ctx, f.scope, c); return e })
			start := make(chan struct{})
			done := make(chan error, 2)
			for n := 0; n < 2; n++ {
				go func(n int) {
					<-start
					_, e := f.within(context.Background(), func(ctx context.Context) error {
						if archiveRace && n == 1 {
							_, e := svc.Archive(ctx, f.scope, characterArchive(f, c, "race", first.Receipt.Metadata.ETag))
							return e
						}
						_, e := svc.Update(ctx, f.scope, characterEdit(f, c, fmt.Sprint(n), first.Receipt.Metadata.ETag, fmt.Sprintf("Version %d", n)))
						return e
					})
					done <- e
				}(n)
			}
			close(start)
			wins, conflicts := 0, 0
			for n := 0; n < 2; n++ {
				e := <-done
				if e == nil {
					wins++
				} else if errors.Is(e, content.ErrETagConflict) {
					conflicts++
				} else {
					t.Fatal(e)
				}
			}
			if wins != 1 || conflicts != 1 {
				t.Fatal("CAS did not linearize", wins, conflicts)
			}
		})
	}
}

func TestCharacterAssetSameKeyAcrossOperationsCannotBorrowOriginal(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "crosskind")
	var first content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; first, e = svc.Create(ctx, f.scope, c); return e })
	update := characterEdit(f, c, "other", first.Receipt.Metadata.ETag, "Different")
	update.IdempotencyKey = c.IdempotencyKey
	archive := characterArchive(f, c, "other", first.Receipt.Metadata.ETag)
	archive.IdempotencyKey = c.IdempotencyKey
	for _, run := range []func(context.Context) error{func(ctx context.Context) error { _, e := svc.Update(ctx, f.scope, update); return e }, func(ctx context.Context) error { _, e := svc.Archive(ctx, f.scope, archive); return e }} {
		if k, e := f.within(context.Background(), run); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrConflict) {
			t.Fatal("original key borrowed across operation", k, e)
		}
	}
}

func TestCharacterAssetDirectSQLCannotOmitUpdatePredecessor(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "null_previous")
	var first content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; first, e = svc.Create(ctx, f.scope, c); return e })
	decoded, err := svc.DecodeUpdate(c.CharacterAssetID, first.Receipt.Metadata.ETag, c.RequestJSON)
	if err != nil {
		t.Fatal(err)
	}
	k, err := f.within(context.Background(), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		m := first.Receipt.Metadata
		m.Revision = 2
		m.ETag = domain.CharacterETag(m)
		var sequence uint64
		if e := tx.QueryRow(ctx, `UPDATE dreamecho_content.character_catalogs SET sequence=sequence+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 RETURNING sequence,clock_timestamp()`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&sequence, &m.CreatedAt); e != nil {
			return e
		}
		op := f.id("operation", "missing_predecessor")
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,revision,content_hash,status,etag,catalog_sequence,operation_id,operation_kind,created_at)VALUES($1,$2,$3,$4,2,$5,'active',$6,$7,$8,'character.update',$9)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.CharacterAssetID, m.ContentHash, m.ETag, sequence, op, m.CreatedAt); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `UPDATE dreamecho_content.character_heads SET revision=2,operation_id=$5 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND character_asset_id=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.CharacterAssetID, op); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.character_commands(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,character_asset_id,previous_revision,revision,catalog_sequence,accepted_session_epoch,accepted_authorization_version,created_at)VALUES($1,$2,$3,$4,'character.update','missing_previous_original',$5,$6,NULL,2,$7,0,1,$8)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, op, decoded.RequestFingerprint, c.CharacterAssetID, sequence, m.CreatedAt)
		return e
	})
	if err == nil || k != platform.KnownNotCommitted {
		t.Fatal("raw update omitted immutable predecessor but committed", k, err)
	}
}
