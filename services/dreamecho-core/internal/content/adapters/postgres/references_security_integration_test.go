//go:build integration

package postgres_test

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
)

func TestIndependentReferenceReviewMultipleParentsKeepOneLogicalMarkerAndBothEdges(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	ca, a := createCharacterNamed(f, svc, "review_parent_a", "Parent A", []string{"A"})
	cb, b := createCharacterNamed(f, svc, "review_parent_b", "Parent B", []string{"B"})
	c := referencedDraftCommand(f, "review_two_parents", a.Snapshot)
	var request map[string]any
	json.Unmarshal(c.RequestJSON, &request)
	d := request["definition"].(map[string]any)
	slot := f.id("character", "review_b_slot")
	var bodyB map[string]any
	json.Unmarshal(b.Snapshot.DefinitionJSON, &bodyB)
	d["characters"] = append(d["characters"].([]any), map[string]any{"characterId": slot, "displayName": bodyB["displayName"], "publicDescription": bodyB["publicDescription"], "initialKnowledgeSources": []any{}})
	d["characterReferences"] = append(d["characterReferences"].([]any), map[string]any{"characterId": slot, "characterAssetId": b.Receipt.Metadata.CharacterAssetID, "revision": 1, "contentHash": b.Receipt.Metadata.ContentHash})
	c.RequestJSON, _ = json.Marshal(request)
	first := f.create(c)
	delete(d, "characterReferences")
	d["title"] = "Detached descendant of two sources"
	raw, _ := json.Marshal(request)
	f.update(content.UpdateCommand{OperationID: f.id("operation", "review_detach"), PackageID: c.PackageID, IdempotencyKey: "review_two_parents_detach_01", IfMatch: first.Receipt.Metadata.ETag, RequestJSON: raw, AuthorizationVersion: 1})
	for i, id := range []string{ca.CharacterAssetID, cb.CharacterAssetID} {
		erasure := f.id("erasure", []string{"review_erase_a", "review_erase_b"}[i])
		f.tx(func(ctx context.Context) error {
			_, e := svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: id, Revision: 1, ErasureID: erasure})
			return e
		})
	}
	f.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var marks, edges int
		e := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.draft_revision_suppressions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4),(SELECT count(*) FROM dreamecho_content.draft_character_erasure_edges WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.PackageID).Scan(&marks, &edges)
		if e == nil && (marks != 2 || edges != 4) {
			t.Fatalf("multi-parent closure lost or duplicated evidence %d/%d", marks, edges)
		}
		return e
	})
}

func TestIndependentReferenceReviewFalseSuppressionAndWrongTargetEdgeAreRejected(t *testing.T) {
	f := newDraftFixture(t)
	svc := characterService(f)
	cc, role := createCharacterNamed(f, svc, "review_source", "Review source", []string{"source"})
	derived := f.create(referencedDraftCommand(f, "review_actual_derived", role.Snapshot))
	independent := f.create(f.command("review_independent", "en-US"))
	var erasure content.ErasureResult
	f.tx(func(ctx context.Context) error {
		var e error
		erasure, e = svc.EraseVersion(ctx, f.scope, content.CharacterErasureCommand{CharacterAssetID: cc.CharacterAssetID, Revision: 1, ErasureID: f.id("erasure", "review_source")})
		return e
	})
	queries := []struct {
		sql  string
		args []any
	}{{`INSERT INTO dreamecho_content.draft_revision_suppressions(tenant_id,principal_id,region,package_id,revision,content_hash,erasure_id,source_content_hash,source_erasure_id,erased_at)VALUES($1,$2,$3,$4,1,$5,$6,$7,$8,$9)`, []any{f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, independent.Receipt.Metadata.PackageID, independent.Receipt.Metadata.ContentHash, f.id("erasure", "review_false_marker"), role.Receipt.Metadata.ContentHash, erasure.ErasureID, erasure.ErasedAt}}, {`INSERT INTO dreamecho_content.draft_character_erasure_edges(tenant_id,principal_id,region,source_content_hash,source_erasure_id,package_id,revision,target_erasure_id)VALUES($1,$2,$3,$4,$5,$6,1,$7)`, []any{f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, role.Receipt.Metadata.ContentHash, erasure.ErasureID, derived.Receipt.Metadata.PackageID, f.id("erasure", "review_false_target")}}}
	for _, q := range queries {
		k, e := f.within(context.Background(), func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, q.sql, q.args...)
			return e
		})
		var pg *pgconn.PgError
		if k != platform.KnownNotCommitted || !errors.As(e, &pg) || pg.Code != "23514" || pg.ConstraintName != "draft_character_reference_invalid" {
			t.Fatalf("forged lineage proof was not rejected by its exact guard: %s %v", k, e)
		}
	}
	f.tx(func(ctx context.Context) error {
		s, e := f.service.GetSnapshot(ctx, f.scope, independent.Receipt.Metadata.PackageID)
		if e == nil && s.Availability != "available" {
			t.Fatal("false marker affected independent source")
		}
		return e
	})
}
