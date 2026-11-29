//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
)

func TestPerformanceRetailQuoteHTTPSavedSourcesStayBoundAndErasureDoesNotRestoreBodies(t *testing.T) {
	var contentService *content.Service
	_, author, _, _ := retailAuthorHTTP(t, "retail-saved-sources", func(c *core.PublicCoreConfig) {
		validator := loadHTTPValidator(t)
		contentService = content.NewService(contentDB.NewStore(), definition.NewDecoder(validator))
		c.Content = contentService
		cursor, err := definition.NewCharacterCursorCodec(make([]byte, 32), 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		c.Characters = content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(validator), cursor)
	})
	root := filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted")
	characterBody, err := os.ReadFile(filepath.Join(root, "CreateCharacterAssetRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	characterReceipt := characterHTTPReceipt(t, author.call("POST", "/api/dreamecho/v1/character-assets", string(characterBody), "retail_source_character_01"), 201)
	character := characterMeta(characterReceipt)
	story, err := os.ReadFile(filepath.Join(root, "D1DevelopmentStory.json"))
	if err != nil {
		t.Fatal(err)
	}
	worldBody, _ := json.Marshal(map[string]any{"definition": json.RawMessage(story), "locale": "en"})
	world := decodeContentHTTP(t, author.call("POST", "/api/dreamecho/v1/content-packages", string(worldBody), "retail_source_world_02"), 201)
	missingRaw := retailScratchRequest(t, author)
	var missingRequest map[string]any
	_ = json.Unmarshal(missingRaw, &missingRequest)
	missingRequest["task"].(map[string]any)["purpose"].(map[string]any)["editor"] = map[string]any{"kind": "character_asset", "characterAssetId": author.id("characterasset", "not-owned"), "revision": 1, "contentHash": digest("missing source"), "editorDraftKey": "retail_missing_source_01", "editGeneration": 0}
	missingRaw, _ = json.Marshal(missingRequest)
	missing := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(missingRaw), "retail_missing_source_03")
	if missing.Code != 404 {
		t.Fatal("missing owner source was not a finite not-found", missing.Code, missing.Body.String())
	}
	for _, kind := range []string{"character_asset", "world_draft"} {
		t.Run(kind, func(t *testing.T) {
			raw := retailScratchRequest(t, author)
			var request map[string]any
			if json.Unmarshal(raw, &request) != nil {
				t.Fatal("quote request")
			}
			editor := map[string]any{"kind": kind, "editorDraftKey": "retail_saved_editor_01", "editGeneration": 0}
			if kind == "character_asset" {
				editor["characterAssetId"] = character["characterAssetId"]
				editor["revision"] = character["revision"]
				editor["contentHash"] = character["contentHash"]
			} else {
				editor["packageId"] = world["packageId"]
				editor["revision"] = world["revision"]
				editor["contentHash"] = world["contentHash"]
			}
			request["task"].(map[string]any)["purpose"].(map[string]any)["editor"] = editor
			raw, _ = json.Marshal(request)
			first := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "retail_saved_quote_"+kind)
			value := decodeContentHTTP(t, first, 201)
			if strings.Contains(first.Body.String(), `"definition"`) || strings.Contains(first.Body.String(), `"authoringInstructions"`) {
				t.Fatal("private source body persisted in public quote")
			}
			if kind == "character_asset" {
				characterHTTPReceipt(t, contentRevisionCall(author, "POST", "/api/dreamecho/v1/character-assets/"+character["characterAssetId"].(string)+"/archives", []byte(`{"reason":"owner_requested"}`), "retail_archive_source_03", character["etag"].(string)), 200)
			} else {
				author.tx(func(ctx context.Context) error {
					_, e := contentService.EraseRevision(ctx, content.Scope{TenantID: author.scope.TenantID, PrincipalID: author.scope.PrincipalID, Region: author.scope.Region}, content.RevisionErasureCommand{PackageID: world["packageId"].(string), Revision: 1, ErasureID: author.id("erasure", "retail-source")})
					return e
				})
				current := decodeContentHTTP(t, author.call("GET", "/api/dreamecho/v1/content-packages/"+world["packageId"].(string), "", ""), 200)
				if current["availability"] != "erased" {
					t.Fatal("test source erasure did not happen", current)
				}
			}
			query := retailOriginalQuery(t, value)
			original := author.call("POST", "/api/dreamecho/v1/authoring-performance-quote-original-read-queries", string(query), "")
			if original.Code != 200 || original.Body.String() != first.Body.String() {
				t.Fatal("metadata original depended on live source body", original.Code, original.Body.String())
			}
			fresh := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), "retail_stale_source_"+kind)
			if fresh.Code != 409 || !strings.Contains(fresh.Body.String(), "DREAMECHO_PERFORMANCE_QUOTE_REVIEW_REQUIRED") {
				t.Fatal("stale/erased target used for new quote", fresh.Code, fresh.Body.String())
			}
		})
	}
}
