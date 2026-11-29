//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
)

func TestCharacterAssetArchivePreservesBodiesAndPrivacyErasureCannotRevive(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	a := characterCommand(f, "erase_a")
	b := characterCommand(f, "erase_b")
	var first, second, archived content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; first, e = svc.Create(ctx, f.scope, a); return e })
	f.tx(func(ctx context.Context) error { var e error; second, e = svc.Create(ctx, f.scope, b); return e })
	f.tx(func(ctx context.Context) error {
		var e error
		archived, e = svc.Archive(ctx, f.scope, characterArchive(f, a, "before_erase", first.Receipt.Metadata.ETag))
		return e
	})
	if archived.Snapshot.Availability != "available" || first.Receipt.Metadata.ContentHash != second.Receipt.Metadata.ContentHash {
		t.Fatal("ordinary archive erased body or fixture is not shared")
	}
	f.tx(func(ctx context.Context) error {
		_, e := svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: a.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "character")})
		return e
	})
	for _, id := range []string{a.CharacterAssetID, b.CharacterAssetID} {
		f.tx(func(ctx context.Context) error {
			h, e := svc.GetHead(ctx, f.scope, id)
			if e == nil && (h.Snapshot.Availability != "erased" || len(h.Snapshot.DefinitionJSON) != 0) {
				t.Fatal("shared erased character body survived", id)
			}
			return e
		})
	}
	decoded, e := svc.DecodeCreate(a.RequestJSON)
	if e != nil {
		t.Fatal(e)
	}
	f.tx(func(ctx context.Context) error {
		got, e := svc.Inspect(ctx, f.scope, content.CharacterOriginalQuery{OperationType: "character.create", TargetID: "character-assets", IdempotencyKey: a.IdempotencyKey, RequestFingerprint: decoded.RequestFingerprint})
		if e == nil && (!reflect.DeepEqual(got.Receipt, first.Receipt) || got.Snapshot.Availability != "erased") {
			t.Fatal("erasure destroyed or replaced original receipt")
		}
		return e
	})
	if got := characterPage(f, svc, content.CharacterListQuery{Status: "all", Limit: 32}); len(got.Items) != 0 {
		t.Fatal("erased directory search leaked old public fields")
	}
	fresh := characterCommand(f, "new_key_same_body")
	if k, e := f.within(context.Background(), func(ctx context.Context) error { _, e := svc.Create(ctx, f.scope, fresh); return e }); k != platform.KnownNotCommitted || !errors.Is(e, content.ErrSuppressed) {
		t.Fatal("new key revived erased definition", k, e)
	}
	if k, e := f.within(context.Background(), func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_content.character_definition_bodies SET body_state='ACTIVE',definition_json=$4,erased_at=NULL WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, string(first.Snapshot.DefinitionJSON))
		return e
	}); k != platform.KnownNotCommitted || e == nil {
		t.Fatal("direct body resurrection committed", k, e)
	}
}

func TestCharacterAssetOwnerRLSIsolatesReadsWritesAndPoolReuse(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	c := characterCommand(f, "owner")
	var own content.CharacterWrite
	f.tx(func(ctx context.Context) error { var e error; own, e = svc.Create(ctx, f.scope, c); return e })
	for _, field := range []string{"tenant", "principal", "region"} {
		t.Run(field, func(t *testing.T) {
			other := f.scope
			switch field {
			case "tenant":
				other.TenantID = f.id("tenant", "foreign")
			case "principal":
				other.PrincipalID = f.id("principal", "foreign")
			case "region":
				other.Region = "foreign-character-region"
			}
			k, e := f.manager.Within(context.Background(), platform.Scope{TenantID: other.TenantID, PrincipalID: other.PrincipalID, Region: other.Region}, func(ctx context.Context) error {
				// Even supplying the original owner DTO cannot replace actual UOW RLS.
				if _, err := svc.GetHead(ctx, f.scope, c.CharacterAssetID); !errors.Is(err, content.ErrNotFound) {
					return fmt.Errorf("foreign transaction saw original head: %v", err)
				}
				if _, err := svc.GetVersion(ctx, f.scope, c.CharacterAssetID, 1); !errors.Is(err, content.ErrNotFound) {
					return fmt.Errorf("foreign transaction saw original history: %v", err)
				}
				page, err := svc.List(ctx, other, content.CharacterListQuery{Status: "all", Limit: 32})
				if err != nil {
					return err
				}
				if len(page.Items) != 0 || page.Watermark != 0 {
					return errors.New("foreign scope borrowed catalog")
				}
				tx, _ := platform.Session(ctx)
				_, err = tx.Exec(ctx, `INSERT INTO dreamecho_content.character_catalogs(tenant_id,principal_id,region)VALUES($1,$2,$3)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region)
				return err
			})
			if e == nil || k != platform.KnownNotCommitted {
				t.Fatal("cross-scope catalog insert succeeded", k, e)
			}
		})
	}
	f.tx(func(ctx context.Context) error {
		h, e := svc.GetHead(ctx, f.scope, c.CharacterAssetID)
		if e == nil && h.Metadata != own.Receipt.Metadata {
			t.Fatal("pool retained foreign scope or changed head")
		}
		return e
	})
	var force, grants int
	e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='dreamecho_content' AND c.relname=ANY($1) AND c.relrowsecurity AND c.relforcerowsecurity),(SELECT count(*) FROM unnest($1::text[])t(n) WHERE has_table_privilege('dreamecho_runtime','dreamecho_content.'||t.n,'SELECT') OR has_table_privilege('dreamecho_job_discovery','dreamecho_content.'||t.n,'SELECT'))`, []string{"character_catalogs", "character_heads", "character_revisions", "character_commands", "character_definition_bodies", "character_suppressions"}).Scan(&force, &grants)
	if e != nil || force != 6 || grants != 0 {
		t.Fatal("character RLS/Runtime/Discovery grants widened", force, grants, e)
	}
}

func TestCharacterAssetDirectSQLCannotCommitOrphanBodyRevisionOrForgedTag(t *testing.T) {
	for _, scenario := range []string{"body", "sequence", "revision", "etag"} {
		t.Run(scenario, func(t *testing.T) {
			f := newDraftFixture(t)
			svc := characterService(f)
			c := characterCommand(f, "constraint")
			var first content.CharacterWrite
			f.tx(func(ctx context.Context) error { var e error; first, e = svc.Create(ctx, f.scope, c); return e })
			k, e := f.within(context.Background(), func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				if scenario == "body" {
					next := characterEdit(f, c, "orphan", first.Receipt.Metadata.ETag, "Orphan definition")
					d, e := svc.DecodeUpdate(c.CharacterAssetID, next.IfMatch, next.RequestJSON)
					if e != nil {
						return e
					}
					_, e = tx.Exec(ctx, `INSERT INTO dreamecho_content.character_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json,body_state)VALUES($1,$2,$3,$4,$5,'ACTIVE')`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, d.ContentHash, string(d.DefinitionJSON))
					return e
				}
				if _, e := tx.Exec(ctx, `UPDATE dreamecho_content.character_catalogs SET sequence=sequence+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); e != nil {
					return e
				}
				if scenario == "sequence" {
					return nil
				}
				m := first.Receipt.Metadata
				m.Revision = 2
				m.ETag = domain.CharacterETag(m)
				if scenario == "etag" {
					m.ETag = `"de-character-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"`
				}
				_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.character_revisions(tenant_id,principal_id,region,character_asset_id,revision,content_hash,status,etag,catalog_sequence,operation_id,operation_kind,created_at)VALUES($1,$2,$3,$4,2,$5,'active',$6,2,$7,'character.update',clock_timestamp())`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.CharacterAssetID, m.ContentHash, m.ETag, f.id("operation", "orphan_revision"))
				return e
			})
			if e == nil || k != platform.KnownNotCommitted {
				t.Fatal("raw SQL committed incomplete or forged aggregate", scenario, k, e)
			}
		})
	}
}
