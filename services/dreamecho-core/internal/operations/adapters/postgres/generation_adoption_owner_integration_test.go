//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	contentDomain "dreamecho.local/core/internal/content/domain"
	platform "dreamecho.local/core/platform/postgres"
)

type adoptionOwnerFixture struct {
	x           *actualAuthorExecution
	h           *httpFixture
	raw         []byte
	request     content.GenerationAdoptionRequest
	fingerprint string
	source      content.GenerationSourceReference
}

// Existing real accepted task/local computation fixture, not a database mock.
func actualAdoptionOwnerFixture(t *testing.T, world bool) adoptionOwnerFixture {
	t.Helper()
	x := newActualAuthorExecution(t)
	if world {
		terms := x.quote["quote"].(map[string]any)["terms"].(map[string]any)
		raw, _ := json.Marshal(terms["task"])
		var task map[string]any
		json.Unmarshal(raw, &task)
		story, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/D1DevelopmentStory.json"))
		if e != nil {
			t.Fatal(e)
		}
		create, _ := json.Marshal(map[string]any{"definition": json.RawMessage(story), "locale": "en"})
		saved := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/content-packages", string(create), "reviewer_world_baseline_01"), 201)
		task["purpose"] = map[string]any{"kind": "account_generation", "editor": map[string]any{"kind": "world_draft", "packageId": saved["packageId"], "revision": 1, "contentHash": saved["contentHash"], "editorDraftKey": "reviewer_world_editor_01", "editGeneration": 0}, "locale": "en"}
		quoteRequest := map[string]any{"ownerScopeHash": terms["ownerScopeHash"], "catalogTag": terms["catalogTag"], "preferenceTag": terms["preferenceTag"], "entitlementRevision": terms["entitlement"].(map[string]any)["entitlementRevision"], "task": task}
		raw, _ = json.Marshal(quoteRequest)
		written := decodeContentHTTP(t, x.http.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "reviewer_world_quote_01"), 201)
		q := written["quote"].(map[string]any)
		m := q["metadata"].(map[string]any)
		qt := q["terms"].(map[string]any)
		var accept map[string]any
		json.Unmarshal(x.accept, &accept)
		accept["acceptance"] = map[string]any{"kind": "performance_quote", "quoteId": m["quoteId"], "quoteTag": m["etag"], "priceVersion": qt["price"].(map[string]any)["priceVersion"], "taskHash": performanceHash(performanceCanonical(t, qt["task"]))}
		x.accept, _ = json.Marshal(accept)
	}
	x.admit(t)
	claim, e := x.service.Claim(context.Background(), x.locator)
	if e != nil || claim.Capability == nil {
		t.Fatal(e)
	}
	result, e := x.service.ExecuteLocal(context.Background(), claim.Capability)
	if e != nil || result.Terminal == nil {
		t.Fatal(e)
	}
	var terminal map[string]any
	json.Unmarshal(result.Terminal.Body, &terminal)
	generated := terminal["result"].(map[string]any)
	admission := x.write["admission"].(map[string]any)
	ab := admission["body"].(map[string]any)
	editor := ab["binding"].(map[string]any)["task"].(map[string]any)["purpose"].(map[string]any)["editor"].(map[string]any)
	h := generationAdoptionHTTP(t, x)
	field, path := "publicDescription", ""
	if world {
		field = "synopsis"
		path = "/api/dreamecho/v1/content-packages/" + editor["packageId"].(string) + "/draft"
	} else {
		path = "/api/dreamecho/v1/character-assets/" + editor["characterAssetId"].(string)
	}
	head := decodeContentHTTP(t, h.call("GET", path, "", ""), 200)
	m := head["metadata"].(map[string]any)
	target := map[string]any{"kind": "character_asset", "characterAssetId": editor["characterAssetId"], "revision": m["revision"], "contentHash": m["contentHash"], "etag": m["etag"]}
	if world {
		target = map[string]any{"kind": "world_draft", "packageId": editor["packageId"], "draftId": m["draftId"], "revision": m["revision"], "contentHash": m["contentHash"], "etag": m["etag"], "locale": m["locale"]}
	}
	source := map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "operationId": x.locator.OperationID, "admissionContentHash": admission["metadata"].(map[string]any)["contentHash"], "terminalContentHash": result.Terminal.Metadata.ContentHash, "resultId": generated["resultId"], "resultContentHash": generated["contentHash"]}
	raw, _ := json.Marshal(map[string]any{"ownerScopeHash": ab["ownerScopeHash"], "source": source, "target": target, "field": field, "definition": head["snapshot"].(map[string]any)["definition"]})
	codec := content.NewGenerationAdoptionService(nil, loadHTTPValidator(t), nil, nil, nil)
	request, fp, e := codec.Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	var ref content.GenerationSourceReference
	refJSON, _ := json.Marshal(generated["source"])
	json.Unmarshal(refJSON, &ref)
	return adoptionOwnerFixture{x, h, raw, request, fp, ref}
}

func TestGenerationAdoptionActualReceiptMustMatchOwnerAfterStageCleared(t *testing.T) {
	own := actualAdoptionOwnerFixture(t, false)
	t.Run("foreign_world_receipt_for_own_character", func(t *testing.T) {
		other := actualAdoptionOwnerFixture(t, true)
		adopted := decodeContentHTTP(t, other.h.call("POST", "/api/dreamecho/v1/generated-content-adoptions", string(other.raw), "reviewer_foreign_receipt_01"), 201)
		borrowed := adopted["receipt"].(map[string]any)["operationId"].(string)
		if own.x.f.scope == other.x.f.scope {
			t.Fatal("independent actual owner required")
		}
		actor := content.GenerationSourceActor{Scope: content.Scope{TenantID: own.x.f.scope.TenantID, PrincipalID: own.x.f.scope.PrincipalID, Region: own.x.f.scope.Region}, Purpose: "author_result_read", SessionEpoch: 19, AuthorizationVersion: 1, SubjectExpiresAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)}
		command := content.GenerationAdoptionCommand{Actor: actor, OperationID: borrowed, IdempotencyKey: "reviewer_borrowed_receipt_01", RequestFingerprint: own.fingerprint, Request: own.request, ResultSource: own.source}
		k, e := own.x.f.within(func(ctx context.Context) error {
			st := contentDB.NewStore()
			if e := st.PrepareGenerationAdoption(ctx, contentDomain.PreparedGenerationAdoption{Command: command, CanonicalDefinitionJSON: own.request.Definition, DefinitionHash: performanceHash(string(own.request.Definition))}); e != nil {
				return e
			}
			generated, e := own.x.config.GenerationSources.Read(ctx, actor, own.source)
			if e != nil {
				return e
			}
			next, e := content.ApplyGenerationAdoptionField(own.request.Field, own.request.Definition, generated.CanonicalBody)
			if e != nil {
				return e
			}
			raw, _ := json.Marshal(map[string]any{"definition": json.RawMessage(next)})
			_, e = own.x.config.Characters.Update(ctx, actor.Scope, content.CharacterUpdateCommand{OperationID: borrowed, CharacterAssetID: own.request.Target.CharacterAssetID, IdempotencyKey: "generation_adopt_" + borrowed[len("de_operation_"):], IfMatch: own.request.Target.ETag, RequestJSON: raw, SessionEpoch: 19, AuthorizationVersion: 1})
			if e != nil {
				return e
			}
			tx, e := platform.Session(ctx)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `SELECT set_config('dreamecho.content.adoption','',true)`)
			return e
		})
		var ownReceipts, ownWrites, ownRoots, otherReceipts int
		err := own.x.f.admin.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_content.generation_adoptions WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_content.generation_adoption_writes WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=$1 AND principal_id=$2),(SELECT count(*)FROM dreamecho_content.generation_adoptions WHERE tenant_id=$3 AND principal_id=$4)`, own.x.f.scope.TenantID, own.x.f.scope.PrincipalID, other.x.f.scope.TenantID, other.x.f.scope.PrincipalID).Scan(&ownReceipts, &ownWrites, &ownRoots, &otherReceipts)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("Actual COMMIT knowledge", k, "own receipts/writes/roots", ownReceipts, ownWrites, ownRoots, "foreign receipts", otherReceipts)
		if e == nil && k == platform.Committed {
			t.Fatal("foreign owner receipt closed own adoption revision after clearing stage")
		}
		if ownReceipts != 0 || ownWrites != 0 || ownRoots != 0 || otherReceipts != 1 {
			t.Fatal("cross-owner rejection did not rollback atomically", ownReceipts, ownWrites, ownRoots, otherReceipts)
		}
	})
}
