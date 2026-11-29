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

	"dreamecho.local/core/internal/content/adapters/definition"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

func characterV2Command(f *draftFixture, label string) content.CharacterCreateCommand {
	f.t.Helper()
	c := characterCommand(f, label)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CreateCharacterAssetRequestV2.json"))
	if err != nil {
		f.t.Fatal(err)
	}
	c.RequestJSON = raw
	return c
}
func changeCharacterV2(t *testing.T, raw []byte, change func(map[string]any)) []byte {
	t.Helper()
	var request map[string]any
	if json.Unmarshal(raw, &request) != nil {
		t.Fatal("bad V2 fixture")
	}
	change(request["definition"].(map[string]any))
	result, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func characterV2Update(f *draftFixture, base content.CharacterCreateCommand, label, tag string) content.CharacterUpdateCommand {
	u := characterEdit(f, base, label, tag, "Mira edited")
	u.RequestJSON = changeCharacterV2(f.t, u.RequestJSON, func(v map[string]any) {
		v["portrayal"].(map[string]any)["boundaries"] = "PRIVATE_UPDATED_BOUNDARY_" + label
	})
	return u
}
func characterOperationCount(f *draftFixture) int {
	f.t.Helper()
	var count int
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		return tx.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.character_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&count)
	})
	return count
}

func TestCharacterCardV2DatabasePreservesAllFieldsAndV1History(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	old := characterCommand(f, "v1_history")
	var first content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; first, e = svc.Create(ctx, f.scope, old); return e })
	legacyBytes := append([]byte(nil), first.Snapshot.DefinitionJSON...)
	legacyReceipt := first.Receipt
	full := characterV2Command(f, "upgrade")
	update := content.CharacterUpdateCommand{OperationID: f.id("operation", "explicit_upgrade"), CharacterAssetID: old.CharacterAssetID, IdempotencyKey: "explicit_v2_upgrade", IfMatch: first.Receipt.Metadata.ETag, RequestJSON: full.RequestJSON, AuthorizationVersion: 1}
	var second content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; second, e = svc.Update(ctx, f.scope, update); return e })
	decoded, e := svc.DecodeUpdate(update.CharacterAssetID, update.IfMatch, update.RequestJSON)
	if e != nil {
		t.Fatal(e)
	}
	if second.Receipt.Metadata.Revision != 2 || !bytes.Equal(second.Snapshot.DefinitionJSON, decoded.DefinitionJSON) || second.Receipt.Metadata.ContentHash != decoded.ContentHash {
		t.Fatal("full V2 canonical author payload was changed")
	}
	thirdCommand := characterV2Update(f, full, "private_next", second.Receipt.Metadata.ETag)
	thirdCommand.CharacterAssetID = old.CharacterAssetID
	var third content.CharacterWrite
	f.tx(func(ctx context.Context) error {
		var e error
		third, e = svc.Update(ctx, f.scope, thirdCommand)
		return e
	})
	f.tx(func(ctx context.Context) error {
		for revision, want := range map[uint64]content.CharacterSnapshot{1: first.Snapshot, 2: second.Snapshot, 3: third.Snapshot} {
			got, e := svc.GetVersion(ctx, f.scope, old.CharacterAssetID, revision)
			if e != nil {
				return e
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("revision %d was rewritten by latest body", revision)
			}
		}
		replay, e := svc.Create(ctx, f.scope, old)
		if e != nil {
			return e
		}
		if !replay.Replayed || !reflect.DeepEqual(replay.Receipt, legacyReceipt) || !bytes.Equal(replay.Snapshot.DefinitionJSON, legacyBytes) {
			t.Fatal("explicit V2 upgrade modified original V1 bytes/hash/receipt")
		}
		u, e := svc.Update(ctx, f.scope, update)
		if e != nil {
			return e
		}
		if !u.Replayed || !reflect.DeepEqual(u.Receipt, second.Receipt) || !bytes.Equal(u.Snapshot.DefinitionJSON, second.Snapshot.DefinitionJSON) {
			t.Fatal("past original update used latest head/CAS instead of frozen V2 result")
		}
		return nil
	})
	if characterOperationCount(f) != 3 {
		t.Fatal("history/replay added another command")
	}
}

func TestCharacterCardV2DirectoryAndWorldAdoptionKeepPrivateFieldsOut(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterV2Command(f, "privacy")
	var role content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; role, e = svc.Create(ctx, f.scope, c); return e })
	page := characterPage(f, svc, content.CharacterListQuery{Status: "all", Limit: 32})
	if len(page.Items) != 1 {
		t.Fatal("V2 missing public author directory summary")
	}
	pageJSON, _ := json.Marshal(page)
	for _, private := range []string{"backgroundStory", "boundaries", "knowledge", "materials", "creation", "https://example.invalid/author-material/portrait.png", "Keeps a private journal"} {
		if bytes.Contains(pageJSON, []byte(private)) {
			t.Fatal("private author field leaked through directory", private)
		}
	}
	world := referencedDraftCommand(f, "v2_public_world", role.Snapshot)
	stored := f.create(world)
	var definitionBody map[string]any
	if json.Unmarshal(stored.Snapshot.DefinitionJSON, &definitionBody) != nil {
		t.Fatal("bad persisted world")
	}
	actor := definitionBody["characters"].([]any)[0].(map[string]any)
	if len(actor) != 4 || actor["displayName"] != page.Items[0].DisplayName || actor["publicDescription"] != page.Items[0].PublicDescription {
		t.Fatal("world adoption copied more than public identity and authorized references")
	}
	for _, private := range []string{"backgroundStory", "boundaries", "knowledge", "materials", "creation", "https://example.invalid/author-material/portrait.png", "Keeps a private journal"} {
		if bytes.Contains(stored.Snapshot.DefinitionJSON, []byte(private)) {
			t.Fatal("world adopted private V2 data", private)
		}
	}
	f.tx(func(ctx context.Context) error {
		_, e := svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: c.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "v2_source")})
		return e
	})
	f.tx(func(ctx context.Context) error {
		got, e := f.service.GetSnapshot(ctx, f.scope, world.PackageID)
		if e == nil && (got.Availability != "erased" || len(got.DefinitionJSON) != 0) {
			t.Fatal("V2 exact reference did not retain source erasure lineage")
		}
		return e
	})
	if len(characterPage(f, svc, content.CharacterListQuery{Status: "all", Limit: 32}).Items) != 0 {
		t.Fatal("erased private body left directory display fields")
	}
}

func TestCharacterCardV2TwentySameKeyAndTwoDeviceCAS(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	base := characterV2Command(f, "concurrency")
	type answer struct {
		write content.CharacterWrite
		err   error
	}
	done := make(chan answer, 20)
	var wg sync.WaitGroup
	for n := 0; n < 20; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			c := base
			c.OperationID = f.id("operation", fmt.Sprint(n))
			c.CharacterAssetID = f.id("characterasset", fmt.Sprint(n))
			var out content.CharacterWrite
			k, e := f.within(context.Background(), func(ctx context.Context) error { var e error; out, e = svc.Create(ctx, f.scope, c); return e })
			if e == nil && k != platform.Committed {
				e = fmt.Errorf("unexpected knowledge %s", k)
			}
			done <- answer{out, e}
		}(n)
	}
	wg.Wait()
	close(done)
	var original *content.CharacterWrite
	for result := range done {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if original == nil {
			v := result.write
			original = &v
		}
		if !reflect.DeepEqual(result.write.Receipt, original.Receipt) || !bytes.Equal(result.write.Snapshot.DefinitionJSON, original.Snapshot.DefinitionJSON) {
			t.Fatal("same V2 original wrote distinct identities/body")
		}
	}
	base.CharacterAssetID = original.Receipt.Metadata.CharacterAssetID
	start := make(chan struct{})
	outcomes := make(chan error, 2)
	for n := 0; n < 2; n++ {
		go func(n int) {
			<-start
			u := characterV2Update(f, base, fmt.Sprintf("device_%d", n), original.Receipt.Metadata.ETag)
			_, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Update(ctx, f.scope, u); return e })
			outcomes <- e
		}(n)
	}
	close(start)
	wins, conflicts := 0, 0
	for n := 0; n < 2; n++ {
		e := <-outcomes
		if e == nil {
			wins++
		} else if errors.Is(e, content.ErrETagConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if wins != 1 || conflicts != 1 || characterOperationCount(f) != 2 {
		t.Fatal("V2 CAS/replay did not linearize", wins, conflicts)
	}
}

func TestCharacterCardV2OriginalRecoveryAfterRealCommitKnowledgeLoss(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterV2Command(f, "ack_unknown")
	var original content.CharacterWrite
	within := func(fn func(context.Context) error) (platform.CommitKnowledge, error) {
		k, e := f.within(context.Background(), fn)
		if k == platform.Committed && e == nil {
			return platform.UnknownCommit, errors.New("discarded local ACK after real database COMMIT")
		}
		return k, e
	}
	k, e := within(func(ctx context.Context) error { var e error; original, e = svc.Create(ctx, f.scope, c); return e })
	if k != platform.UnknownCommit || e == nil {
		t.Fatal("actual commit knowledge-loss seam failed", k, e)
	}
	decoded, e := svc.DecodeCreate(c.RequestJSON)
	if e != nil {
		t.Fatal(e)
	}
	f.tx(func(ctx context.Context) error {
		got, e := svc.Inspect(ctx, f.scope, content.CharacterOriginalQuery{OperationType: domain.CharacterCreate, TargetID: "character-assets", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: decoded.RequestFingerprint})
		if e == nil && (!reflect.DeepEqual(got.Receipt, original.Receipt) || !bytes.Equal(got.Snapshot.DefinitionJSON, decoded.DefinitionJSON)) {
			t.Fatal("readonly original did not recover full exact V2 result")
		}
		return e
	})
	if characterOperationCount(f) != 1 {
		t.Fatal("recovery wrote another command")
	}
}

func TestCharacterCardV2OwnerRLSAndSuppressionCannotRestorePrivateBody(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterV2Command(f, "rls_erasure")
	var original content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; original, e = svc.Create(ctx, f.scope, c); return e })
	for _, field := range []string{"tenant", "principal", "region"} {
		t.Run(field, func(t *testing.T) {
			other := f.scope
			switch field {
			case "tenant":
				other.TenantID = f.id("tenant", "foreign")
			case "principal":
				other.PrincipalID = f.id("principal", "foreign")
			case "region":
				other.Region = "v2-foreign"
			}
			k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: other.TenantID, PrincipalID: other.PrincipalID, Region: other.Region}, func(ctx context.Context) error {
				got, e := svc.GetVersion(ctx, f.scope, c.CharacterAssetID, 1)
				if !errors.Is(e, content.ErrNotFound) || len(got.DefinitionJSON) != 0 {
					return errors.New("actual foreign RLS returned private V2 body")
				}
				return nil
			})
			if e != nil || k != platform.Committed {
				t.Fatal(k, e)
			}
		})
	}
	f.tx(func(ctx context.Context) error {
		got, e := svc.GetHead(ctx, f.scope, c.CharacterAssetID)
		if e == nil && !bytes.Equal(got.Snapshot.DefinitionJSON, original.Snapshot.DefinitionJSON) {
			t.Fatal("pool retained foreign scope")
		}
		return e
	})
	f.tx(func(ctx context.Context) error {
		_, e := svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: c.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "v2_private")})
		return e
	})
	f.tx(func(ctx context.Context) error {
		got, e := svc.Create(ctx, f.scope, c)
		if e == nil && (!reflect.DeepEqual(got.Receipt, original.Receipt) || got.Snapshot.Availability != "erased" || len(got.Snapshot.DefinitionJSON) != 0) {
			t.Fatal("erasure changed receipt or resurrected private author body")
		}
		tx, _ := platform.Session(ctx)
		var nullBody bool
		if e != nil {
			return e
		}
		e = tx.QueryRow(ctx, `SELECT definition_json IS NULL AND body_state='ERASED' FROM dreamecho_content.character_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND content_hash=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, original.Receipt.Metadata.ContentHash).Scan(&nullBody)
		if e == nil && !nullBody {
			t.Fatal("private body survived erasure in PostgreSQL")
		}
		return e
	})
	fresh := characterV2Command(f, "new_key_after_erase")
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Create(ctx, f.scope, fresh); return e }); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrSuppressed) {
		t.Fatal("fresh V2 key revived suppressed body", k, e)
	}
}

func TestCharacterCardV2InvalidAuthorSemanticsCannotLeaveAnyRows(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	base := characterV2Command(f, "invalid")
	changes := []func(map[string]any){func(v map[string]any) { v["media"].(map[string]any)["portraitMaterialKey"] = "missing" }, func(v map[string]any) { v["media"].(map[string]any)["portraitMaterialKey"] = "voice" }, func(v map[string]any) { v["portrayal"].(map[string]any)["defaultOpeningKey"] = nil }, func(v map[string]any) {
		m := v["media"].(map[string]any)
		m["materials"] = append(m["materials"].([]any), m["materials"].([]any)[0])
	}}
	for n, change := range changes {
		c := base
		c.OperationID = f.id("operation", fmt.Sprint(n))
		c.IdempotencyKey = fmt.Sprintf("invalid_v2_%d", n)
		c.RequestJSON = changeCharacterV2(t, base.RequestJSON, change)
		if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Create(ctx, f.scope, c); return e }); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrInvalid) {
			t.Fatal("invalid V2 left a committed partial operation", n, k, e)
		}
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		for _, table := range []string{"character_catalogs", "character_heads", "character_revisions", "character_commands", "character_definition_bodies"} {
			var n int
			if e := tx.QueryRow(ctx, "SELECT count(*) FROM dreamecho_content."+table+" WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&n); e != nil {
				return e
			}
			if n != 0 {
				t.Fatal("rejected V2 left rows", table, n)
			}
		}
		return nil
	})
}

func TestCharacterWorldCastingDatabaseRoundtripAndCompilerPrivacy(t *testing.T) {
	f := newDraftFixture(t)
	c := f.command("casting_base", "en-US")
	var request map[string]any
	json.Unmarshal(c.RequestJSON, &request)
	d := request["definition"].(map[string]any)
	actors := []any{}
	ids := []any{}
	for n := 0; n < 2; n++ {
		id := f.id("character", fmt.Sprint(n))
		actors = append(actors, map[string]any{"characterId": id, "displayName": fmt.Sprintf("Public actor %d", n), "publicDescription": "Only public identity.", "initialKnowledgeSources": []any{}})
		ids = append(ids, id)
	}
	d["characters"] = actors
	d["scenes"] = []any{map[string]any{"sceneId": f.id("scene", ""), "title": "Public scene", "characterIds": ids, "decisionPoints": []any{}}}
	d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []any{"scene", "dialogue", "expression", "gesture"}
	c.RequestJSON, _ = json.Marshal(request)
	first := f.create(c)
	schema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	compiler := definition.NewDecoder(v)
	if _, err = compiler.CompilePrivatePlaytest(first.Snapshot.DefinitionJSON); err != nil {
		t.Fatal("old world without casting stopped compiling", err)
	}
	castRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CharacterCastingV1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cast map[string]any
	json.Unmarshal(castRaw, &cast)
	cast["secret"] = "PRIVATE_STORED_WORLD_SECRET"
	actors[0].(map[string]any)["casting"] = cast
	c.RequestJSON, _ = json.Marshal(request)
	u := content.UpdateCommand{OperationID: f.id("operation", "add_casting"), PackageID: c.PackageID, IdempotencyKey: "world_local_casting_original", IfMatch: first.Receipt.Metadata.ETag, RequestJSON: c.RequestJSON, AuthorizationVersion: 1}
	second := f.update(u)
	if !bytes.Contains(second.Snapshot.DefinitionJSON, []byte("PRIVATE_STORED_WORLD_SECRET")) {
		t.Fatal("author world body dropped casting")
	}
	projection, e := compiler.CompilePrivatePlaytest(second.Snapshot.DefinitionJSON)
	if !errors.Is(e, domain.ErrUnsupportedDraft) || len(projection.JSON) > 0 {
		t.Fatal("private world casting was silently ignored by public playtest", e)
	}
	f.tx(func(ctx context.Context) error {
		history, e := f.service.ReadRevision(ctx, f.scope, c.PackageID, 1)
		if e == nil && !bytes.Equal(history.DefinitionJSON, first.Snapshot.DefinitionJSON) {
			t.Fatal("optional casting rewrote old world bytes/hash")
		}
		return e
	})
}
