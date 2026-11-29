//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
)

func legacySceneSourceHash(t *testing.T, v any) string {
	s := sha256.Sum256(choiceCanonical(t, v))
	return "sha256:" + hex.EncodeToString(s[:])
}
func TestPrivateTwoScenesLegacyPoliciesRejectSourceTransitionsWithoutV4(t *testing.T) {
	f := newAuthoredChoiceSQLFixture(t)
	for _, version := range []string{"1", "2", "3"} {
		for _, shape := range []string{"omitted", "empty", "entry", "transitions"} {
			t.Run("v"+version+"_"+shape, func(t *testing.T) {
				var body, projection map[string]any
				if json.Unmarshal(f.source.Snapshot.DefinitionJSON, &body) != nil || json.Unmarshal(f.projection, &projection) != nil {
					t.Fatal("real actual source")
				}
				scene := body["scenes"].([]any)[0].(map[string]any)
				ps := projection["scene"].(map[string]any)
				template := scene["authoredChoices"].([]any)[0].(map[string]any)
				policy := "dreamecho.private_playtest.public_projection.v" + version
				projection["schemaVersion"], projection["compilerPolicy"] = version, policy
				if version == "1" {
					delete(scene, "authoredChoices")
					delete(ps, "authoredChoices")
					for _, node := range []map[string]any{body["compatibilityRequirements"].(map[string]any), projection["compatibilityRequirements"].(map[string]any)} {
						node["requiredCueKinds"] = []string{"scene", "dialogue", "expression", "gesture"}
					}
				}
				if version == "3" {
					effects := []any{}
					for _, option := range template["options"].([]any) {
						effects = append(effects, map[string]any{"optionId": option.(map[string]any)["optionId"], "delta": 5})
					}
					c := map[string]any{"schemaVersion": "1", "decisionPointId": template["decisionPointId"], "characterId": scene["characterIds"].([]any)[0], "metric": "trust", "initialValue": 50, "minimum": 0, "maximum": 100, "optionEffects": effects}
					scene["authoredChoiceConsequences"], ps["authoredChoiceConsequences"] = []any{c}, []any{c}
				}
				switch shape {
				case "entry":
					body["entrySceneId"] = scene["sceneId"]
				case "empty":
					scene["authoredSceneTransitions"] = []any{}
				case "transitions":
					targets := []any{}
					for _, option := range template["options"].([]any) {
						targets = append(targets, map[string]any{"optionId": option.(map[string]any)["optionId"], "targetSceneId": scene["sceneId"]})
					}
					scene["authoredSceneTransitions"] = []any{map[string]any{"schemaVersion": "1", "decisionPointId": template["decisionPointId"], "optionTargets": targets}}
				}
				label := "legacy_" + version + "_" + shape
				pkg, draft, op := f.base.id("package", label), f.base.id("draft", label), f.base.id("operation", label)
				h := legacySceneSourceHash(t, body)
				locale := f.source.Receipt.Metadata.Locale
				var tag string
				if e := f.base.admin.QueryRow(context.Background(), `SELECT dreamecho_content.revision_entity_tag($1,$2,1,$3,$4)`, pkg, draft, h, locale).Scan(&tag); e != nil {
					t.Fatal(e)
				}
				fp := legacySceneSourceHash(t, map[string]any{"kind": "dreamecho.content.package.create.v1", "request": map[string]any{"definition": body, "locale": locale}})
				f.base.tx(f.base.author, func(ctx context.Context) error {
					tx, _ := platform.Session(ctx)
					for _, q := range []struct {
						sql  string
						args []any
					}{
						{`INSERT INTO dreamecho_content.private_definition_bodies(tenant_id,principal_id,region,content_hash,definition_json)VALUES($1,$2,$3,$4,$5)ON CONFLICT DO NOTHING`, []any{f.base.author.TenantID, f.base.author.PrincipalID, f.base.author.Region, h, string(choiceCanonical(t, body))}},
						{`INSERT INTO dreamecho_content.packages(tenant_id,principal_id,region,package_id,revision,content_hash)VALUES($1,$2,$3,$4,1,$5)`, []any{f.base.author.TenantID, f.base.author.PrincipalID, f.base.author.Region, pkg, h}},
						{`INSERT INTO dreamecho_content.private_draft_snapshots(tenant_id,principal_id,region,package_id,draft_id,operation_id,revision,content_hash,etag,locale)VALUES($1,$2,$3,$4,$5,$6,1,$7,$8,$9)`, []any{f.base.author.TenantID, f.base.author.PrincipalID, f.base.author.Region, pkg, draft, op, h, tag, locale}},
						{`INSERT INTO dreamecho_content.package_creation_receipts(tenant_id,principal_id,region,operation_id,operation_kind,idempotency_key,request_fingerprint,package_id,draft_id,revision,content_hash,etag,locale,accepted_session_epoch,accepted_authorization_version)VALUES($1,$2,$3,$4,'package.create',$5,$6,$7,$8,1,$9,$10,$11,0,1)`, []any{f.base.author.TenantID, f.base.author.PrincipalID, f.base.author.Region, op, "review_source_" + label, fp, pkg, draft, h, tag, locale}},
					} {
						if _, e := tx.Exec(ctx, q.sql, q.args...); e != nil {
							return e
						}
					}
					return nil
				})
				row := f.sealedGrant(t, func(g map[string]any) {
					g["package_id"], g["draft_id"], g["content_hash"], g["source_etag"], g["compiler_policy"] = pkg, draft, h, tag, policy
					g["grant_id"], g["world_version_id"], g["create_operation_id"] = f.base.id("playtestgrant", label), f.base.id("worldversion", label), f.base.id("operation", label+"_grant")
					g["projection_json"] = string(choiceCanonical(t, projection))
					g["projection_hash"], g["cast_hash"], g["capability_hash"] = legacySceneSourceHash(t, projection), legacySceneSourceHash(t, projection["characters"]), legacySceneSourceHash(t, projection["compatibilityRequirements"])
				})
				grantFP := legacySceneSourceHash(t, map[string]any{"kind": "dreamecho.private_playtest.grant.create.v1", "packageId": pkg, "request": map[string]any{"revision": 1, "contentHash": h, "viewer": "paired_development_player", "validForSeconds": 600}})
				bodyReturned := false
				k, e := f.base.manager.Within(context.Background(), f.base.author, func(ctx context.Context) error {
					if e := choiceRawGrantInsert(ctx, row); e != nil {
						return e
					}
					tx, _ := platform.Session(ctx)
					_, e := tx.Exec(ctx, `INSERT INTO dreamecho_content.private_playtest_operation_receipts(tenant_id,principal_id,region,operation_id,operation_kind,target_id,idempotency_key,request_fingerprint,if_match,grant_id,grant_metadata,grant_revision,etag,created_at)SELECT tenant_id,principal_id,region,create_operation_id,'playtest.grant.create',package_id,$2,$3,NULL,grant_id,grant_metadata,1,grant_etag,created_at FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, f.base.id("playtestgrant", label), "review_grant_"+label, grantFP)
					bodyReturned = e == nil
					return e
				})
				if shape == "omitted" || shape == "empty" {
					if k != platform.Committed || e != nil {
						t.Fatal("legacy omission/empty source failed full commit", k, e)
					}
					return
				}
				var pe *pgconn.PgError
				if k == platform.Committed && e == nil {
					t.Error("ACTUAL FULL COMMIT silently discarded new source game field", version, shape, "callbackReturned", bodyReturned)
					return
				}
				if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
					t.Fatal("new game field failed for unrelated reason", k, e)
				}
			})
		}
	}
}
