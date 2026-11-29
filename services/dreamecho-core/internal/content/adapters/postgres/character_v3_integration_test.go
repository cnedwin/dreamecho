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
	"testing"

	"dreamecho.local/core/internal/content/adapters/definition"
	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
)

// Build V3 from the frozen accepted V2 fixture so this test also exercises the
// persisted JSON path without rebuilding a card through generated Go models.
func characterV3Command(f *draftFixture, label string) content.CharacterCreateCommand {
	c := characterV2Command(f, label)
	c.RequestJSON = changeCharacterV2(f.t, c.RequestJSON, func(v map[string]any) {
		v["schemaVersion"] = "3"
		profile := v["profile"].(map[string]any)
		profile["apparentAge"], profile["isHuman"] = -2147483648, false
		profile["occupationEnglish"] = " PRIVATE_OCCUPATION_EN\n星际领航员😀\t "
		portrayal := v["portrayal"].(map[string]any)
		portrayal["intimacyLevel"] = "PRIVATE_INTIMACY\n原声明"
		portrayal["relationshipMode"] = ""
		portrayal["narrativeMode"] = nil
		voice := v["media"].(map[string]any)["voice"].(map[string]any)
		voice["binding"] = map[string]any{"kind": "clone_material", "materialKey": "clone_source", "label": "PRIVATE_CLONE_BINDING"}
		// The existing fixture's clone source is discovered rather than assuming
		// a provider binding or connecting to a media service.
		clone := v["creation"].(map[string]any)["voiceClone"].(map[string]any)
		voice["binding"].(map[string]any)["materialKey"] = clone["sourceMaterialKeys"].([]any)[0]
		voice["auditionLanguageKey"] = " PRIVATE_AUDITION_LANGUAGE/zh-Hans "
		v["creation"].(map[string]any)["image"].(map[string]any)["stylePromptVariants"] = []any{
			map[string]any{"styleKey": "", "prompt": "PRIVATE_EMPTY_STYLE"},
			map[string]any{"styleKey": " ", "prompt": "PRIVATE_SPACE_STYLE"},
			map[string]any{"styleKey": "é", "prompt": "PRIVATE_COMPOSED_STYLE"},
			map[string]any{"styleKey": "e\u0301", "prompt": "PRIVATE_DECOMPOSED_STYLE"},
		}
	})
	return c
}

func assertCharacterV3Snapshot(t *testing.T, svc *content.CharacterService, raw []byte, got content.CharacterSnapshot) {
	t.Helper()
	want, err := svc.DecodeCreate(raw)
	if err != nil {
		t.Fatal("V3 author payload is not admitted", err)
	}
	if !bytes.Equal(got.DefinitionJSON, want.DefinitionJSON) || got.Metadata.ContentHash != want.ContentHash || got.Availability != "available" {
		t.Fatal("PostgreSQL changed, dropped or coerced V3 author declarations")
	}
}

func TestCharacterCardV3DatabasePreservesEightFieldsHistoryAndOriginalAfterCommitKnowledgeLoss(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	legacy := characterV2Command(f, "unchanged_v2")
	var old content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; old, e = svc.Create(ctx, f.scope, legacy); return e })
	c := characterV3Command(f, "v3_original")
	var original content.CharacterWrite
	// The database commits normally; only the local caller loses its ACK.
	k, err := f.within(context.Background(), func(ctx context.Context) error { var e error; original, e = svc.Create(ctx, f.scope, c); return e })
	if k == platform.Committed && err == nil {
		k, err = platform.UnknownCommit, errors.New("discarded V3 create ACK after actual COMMIT")
	}
	if k != platform.UnknownCommit || err == nil {
		t.Fatal("V3 real create did not reach commit knowledge-loss seam", k, err)
	}
	assertCharacterV3Snapshot(t, svc, c.RequestJSON, original.Snapshot)
	versions := []content.CharacterWrite{original}
	commands := []content.CharacterUpdateCommand{}
	for n := 0; n < 2; n++ {
		u := characterEdit(f, c, fmt.Sprintf("v3_revision_%d", n), versions[len(versions)-1].Receipt.Metadata.ETag, fmt.Sprintf("V3 public %d", n))
		u.RequestJSON = changeCharacterV2(t, u.RequestJSON, func(v map[string]any) {
			p := v["profile"].(map[string]any)
			if n == 0 {
				p["apparentAge"], p["isHuman"], p["occupationEnglish"] = 0, nil, ""
			} else {
				p["apparentAge"], p["isHuman"], p["occupationEnglish"] = 2147483647, true, nil
			}
			p = v["portrayal"].(map[string]any)
			p["intimacyLevel"], p["relationshipMode"], p["narrativeMode"] = nil, " PRIVATE_RELATIONSHIP\n\t ", "PRIVATE_NARRATIVE"
			voice := v["media"].(map[string]any)["voice"].(map[string]any)
			voice["binding"], voice["auditionLanguageKey"] = nil, nil
			v["creation"].(map[string]any)["image"].(map[string]any)["stylePromptVariants"] = []any{}
		})
		var next content.CharacterWrite
		f.tx(func(ctx context.Context) error { var e error; next, e = svc.Update(ctx, f.scope, u); return e })
		assertCharacterV3Snapshot(t, svc, u.RequestJSON, next.Snapshot)
		if next.Receipt.Metadata.Revision != uint64(n+2) || next.Receipt.Metadata.ContentHash == versions[len(versions)-1].Receipt.Metadata.ContentHash || next.Receipt.Metadata.ETag == versions[len(versions)-1].Receipt.Metadata.ETag {
			t.Fatal("changed V3 declarations did not participate in immutable revision/hash/CAS")
		}
		versions, commands = append(versions, next), append(commands, u)
	}
	decoded, err := svc.DecodeCreate(c.RequestJSON)
	if err != nil {
		t.Fatal(err)
	}
	f.tx(func(ctx context.Context) error {
		for n, want := range versions {
			got, e := svc.GetVersion(ctx, f.scope, c.CharacterAssetID, uint64(n+1))
			if e != nil {
				return e
			}
			if !reflect.DeepEqual(got, want.Snapshot) {
				t.Fatalf("V3 history revision %d changed", n+1)
			}
		}
		got, e := svc.Inspect(ctx, f.scope, content.CharacterOriginalQuery{OperationType: domain.CharacterCreate, TargetID: "character-assets", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: decoded.RequestFingerprint})
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(got.Receipt, original.Receipt) || !bytes.Equal(got.Snapshot.DefinitionJSON, original.Snapshot.DefinitionJSON) {
			t.Fatal("readonly original recovery used latest V3 body")
		}
		replay, e := svc.Create(ctx, f.scope, c)
		if e != nil {
			return e
		}
		if !replay.Replayed || !reflect.DeepEqual(replay.Receipt, original.Receipt) {
			t.Fatal("V3 same-key replay lost original identity")
		}
		past, e := svc.Update(ctx, f.scope, commands[0])
		if e != nil {
			return e
		}
		if !past.Replayed || !reflect.DeepEqual(past.Receipt, versions[1].Receipt) || !bytes.Equal(past.Snapshot.DefinitionJSON, versions[1].Snapshot.DefinitionJSON) {
			t.Fatal("V3 original update reran current CAS")
		}
		v2, e := svc.Create(ctx, f.scope, legacy)
		if e == nil && (!v2.Replayed || !reflect.DeepEqual(v2.Receipt, old.Receipt) || !bytes.Equal(v2.Snapshot.DefinitionJSON, old.Snapshot.DefinitionJSON)) {
			t.Fatal("new V3 writes changed V2 bytes/receipt")
		}
		return e
	})
	if characterOperationCount(f) != 4 {
		t.Fatal("original/history reads or replays wrote a new V3 command")
	}
}

func TestCharacterCardV3SameKeyFingerprintAndTwoDeviceCASPreserveDeclarations(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterV3Command(f, "v3_cas")
	var first content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; first, e = svc.Create(ctx, f.scope, c); return e })
	changed := c
	changed.OperationID, changed.CharacterAssetID = f.id("operation", "changed_original"), f.id("characterasset", "changed_original")
	changed.RequestJSON = changeCharacterV2(t, c.RequestJSON, func(v map[string]any) { v["profile"].(map[string]any)["isHuman"] = true })
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Create(ctx, f.scope, changed); return e }); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrConflict) {
		t.Fatal("V3 source change borrowed original fingerprint", k, e)
	}
	start, results := make(chan struct{}), make(chan error, 2)
	for n := 0; n < 2; n++ {
		go func(n int) {
			<-start
			u := characterEdit(f, c, fmt.Sprintf("v3_device_%d", n), first.Receipt.Metadata.ETag, fmt.Sprintf("Device %d", n))
			_, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Update(ctx, f.scope, u); return e })
			results <- e
		}(n)
	}
	close(start)
	wins, conflicts := 0, 0
	for n := 0; n < 2; n++ {
		if e := <-results; e == nil {
			wins++
		} else if errors.Is(e, content.ErrETagConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if wins != 1 || conflicts != 1 || characterOperationCount(f) != 2 {
		t.Fatal("V3 CAS did not have exactly one committed winner", wins, conflicts)
	}
	f.tx(func(ctx context.Context) error {
		head, e := svc.GetHead(ctx, f.scope, c.CharacterAssetID)
		if e != nil {
			return e
		}
		var got, want map[string]any
		json.Unmarshal(head.Snapshot.DefinitionJSON, &got)
		json.Unmarshal(first.Snapshot.DefinitionJSON, &want)
		delete(got, "displayName")
		delete(want, "displayName")
		if !reflect.DeepEqual(got, want) {
			t.Fatal("editing public name lost private V3 declarations")
		}
		return nil
	})
}

func TestCharacterCardV3OwnerRLSAndErasureCannotRestoreSourceDeclarations(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterV3Command(f, "v3_rls")
	var original content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; original, e = svc.Create(ctx, f.scope, c); return e })
	for _, dimension := range []string{"tenant", "principal", "region"} {
		t.Run(dimension, func(t *testing.T) {
			other := f.scope
			switch dimension {
			case "tenant":
				other.TenantID = f.id("tenant", "foreign_v3")
			case "principal":
				other.PrincipalID = f.id("principal", "foreign_v3")
			case "region":
				other.Region = "foreign-v3"
			}
			k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: other.TenantID, PrincipalID: other.PrincipalID, Region: other.Region}, func(ctx context.Context) error {
				got, e := svc.GetVersion(ctx, f.scope, c.CharacterAssetID, 1)
				if !errors.Is(e, content.ErrNotFound) || len(got.DefinitionJSON) != 0 {
					return errors.New("foreign actual login RLS exposed V3 author body")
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
		if e == nil {
			assertCharacterV3Snapshot(t, svc, c.RequestJSON, got.Snapshot)
		}
		return e
	})
	f.tx(func(ctx context.Context) error {
		_, e := svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: c.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "v3")})
		return e
	})
	f.tx(func(ctx context.Context) error {
		got, e := svc.Create(ctx, f.scope, c)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(got.Receipt, original.Receipt) || got.Snapshot.Availability != "erased" || len(got.Snapshot.DefinitionJSON) != 0 {
			t.Fatal("V3 replay resurrected erased source declarations")
		}
		tx, _ := platform.Session(ctx)
		var erased bool
		e = tx.QueryRow(ctx, `SELECT definition_json IS NULL AND body_state='ERASED' FROM dreamecho_content.character_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND content_hash=$4`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, original.Receipt.Metadata.ContentHash).Scan(&erased)
		if e == nil && !erased {
			t.Fatal("private V3 body survived physical erasure")
		}
		return e
	})
	fresh := characterV3Command(f, "v3_fresh_after_erase")
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Create(ctx, f.scope, fresh); return e }); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrSuppressed) {
		t.Fatal("new key resurrected suppressed V3 body", k, e)
	}
}

func TestCharacterCardV3WorldAdoptionAndPlaytestCompilerExposeOnlyPublicIdentity(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	roles := []content.CharacterWrite{}
	for n := 0; n < 2; n++ {
		c := characterV3Command(f, fmt.Sprintf("v3_public_%d", n))
		c.RequestJSON = changeCharacterV2(t, c.RequestJSON, func(v map[string]any) { v["displayName"] = fmt.Sprintf("Public V3 actor %d", n) })
		var role content.CharacterWrite
		f.tx(func(ctx context.Context) error { var e error; role, e = svc.Create(ctx, f.scope, c); return e })
		roles = append(roles, role)
	}
	world := referencedDraftCommand(f, "v3_world", roles[0].Snapshot)
	var request map[string]any
	json.Unmarshal(world.RequestJSON, &request)
	d := request["definition"].(map[string]any)
	slot := f.id("character", "second_v3_slot")
	var second map[string]any
	json.Unmarshal(roles[1].Snapshot.DefinitionJSON, &second)
	d["characters"] = append(d["characters"].([]any), map[string]any{"characterId": slot, "displayName": second["displayName"], "publicDescription": second["publicDescription"], "initialKnowledgeSources": []any{}})
	d["characterReferences"] = append(d["characterReferences"].([]any), map[string]any{"characterId": slot, "characterAssetId": roles[1].Receipt.Metadata.CharacterAssetID, "revision": 1, "contentHash": roles[1].Receipt.Metadata.ContentHash})
	d["scenes"] = []any{map[string]any{"sceneId": f.id("scene", "v3"), "title": "Public scene", "characterIds": []any{d["characters"].([]any)[0].(map[string]any)["characterId"], slot}, "decisionPoints": []any{}}}
	d["compatibilityRequirements"].(map[string]any)["requiredCueKinds"] = []any{"scene", "dialogue", "expression", "gesture"}
	world.RequestJSON, _ = json.Marshal(request)
	stored := f.create(world)
	schema, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	validator, e := wire.NewValidator(schema)
	if e != nil {
		t.Fatal(e)
	}
	projection, e := definition.NewDecoder(validator).CompilePrivatePlaytest(stored.Snapshot.DefinitionJSON)
	if e != nil {
		t.Fatal("V3 exact public references stopped compiling", e)
	}
	var adopted map[string]any
	json.Unmarshal(stored.Snapshot.DefinitionJSON, &adopted)
	for _, a := range adopted["characters"].([]any) {
		if len(a.(map[string]any)) != 4 {
			t.Fatal("world adopted private source groups or auto casting")
		}
	}
	pageJSON, _ := json.Marshal(characterPage(f, svc, content.CharacterListQuery{Status: "all", Limit: 32}))
	for _, surface := range [][]byte{pageJSON, stored.Snapshot.DefinitionJSON, projection.JSON} {
		for _, private := range []string{"apparentAge", "isHuman", "occupationEnglish", "intimacyLevel", "relationshipMode", "narrativeMode", "auditionLanguageKey", "stylePromptVariants", "PRIVATE_", "backgroundStory", "casting"} {
			if bytes.Contains(surface, []byte(private)) {
				t.Fatal("author declaration crossed public/compiler allowlist", private)
			}
		}
	}
	f.tx(func(ctx context.Context) error {
		_, e := svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: roles[0].Receipt.Metadata.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "v3_public_lineage")})
		return e
	})
	f.tx(func(ctx context.Context) error {
		got, e := f.service.GetSnapshot(ctx, f.scope, world.PackageID)
		if e == nil && (got.Availability != "erased" || len(got.DefinitionJSON) != 0) {
			t.Fatal("V3 public-only adoption dropped source erasure lineage")
		}
		return e
	})
}

func TestCharacterCardV3InvalidNewFieldsCannotLeavePartialDatabaseRows(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	base := characterV3Command(f, "v3_invalid")
	changes := []func(map[string]any){
		func(v map[string]any) { v["schemaVersion"] = "2" },
		func(v map[string]any) { v["profile"].(map[string]any)["isHuman"] = "false" },
		func(v map[string]any) { v["profile"].(map[string]any)["apparentAge"] = 2147483648 },
		func(v map[string]any) { v["profile"].(map[string]any)["apparentAge"] = -2147483649 },
		func(v map[string]any) { v["profile"].(map[string]any)["apparentAge"] = 0.5 },
		func(v map[string]any) { delete(v["portrayal"].(map[string]any), "relationshipMode") },
		func(v map[string]any) {
			v["media"].(map[string]any)["voice"].(map[string]any)["auditionLanguageKey"] = "zh\nHans"
		},
		func(v map[string]any) {
			v["creation"].(map[string]any)["image"].(map[string]any)["stylePromptVariants"] = []any{map[string]any{"styleKey": "", "prompt": "one"}, map[string]any{"styleKey": "", "prompt": "different"}}
		},
	}
	for n, change := range changes {
		c := base
		c.OperationID, c.IdempotencyKey = f.id("operation", fmt.Sprintf("invalid_v3_%d", n)), fmt.Sprintf("invalid_v3_%d", n)
		c.RequestJSON = changeCharacterV2(t, base.RequestJSON, change)
		if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Create(ctx, f.scope, c); return e }); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrInvalid) {
			t.Fatal("invalid V3 partially committed", n, k, e)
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
				t.Fatal("rejected V3 left database rows", table, n)
			}
		}
		return nil
	})
}
