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

func realCatalogHTTP(t *testing.T, namespace string, configure func(*core.PublicCoreConfig)) (*httpFixture, *content.Service, []byte) {
	t.Helper()
	cursor, err := definition.NewDraftCatalogCursorCodec(make([]byte, 32), 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	catalog := content.NewDraftCatalogService(contentDB.NewStore(), cursor)
	return realContentHTTPConfigured(t, namespace, func(c *core.PublicCoreConfig) {
		c.DraftCatalog = catalog
		if configure != nil {
			configure(c)
		}
	})
}

func TestContentCatalogHTTPListsOnlyCurrentPrivateWorldSummaries(t *testing.T) {
	h, _, body := realCatalogHTTP(t, "catalog-http-current", nil)
	decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "catalog_http_create_01"), 201)
	page := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-package-list-queries", `{"limit":16,"cursor":null}`, ""), 200)
	if len(page["items"].([]any)) != 1 || page["watermark"] != float64(1) || page["nextCursor"] != nil {
		t.Fatal("directory did not return bounded actual owner catalog")
	}
	if loadHTTPValidator(t).Validate("#/$defs/ContentPackageList", h.call("POST", "/api/dreamecho/v1/content-package-list-queries", `{"limit":16,"cursor":null}`, "").Body.Bytes()) != nil {
		t.Fatal("directory response violates canonical schema")
	}
}

func catalogHTTPQuery(t *testing.T, limit int, cursor any) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"limit": limit, "cursor": cursor})
	return string(raw)
}
func catalogCreate(t *testing.T, h *httpFixture, body []byte, key, title string) map[string]any {
	t.Helper()
	return decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(editedContentRequest(t, body, title)), key), 201)
}
func TestContentCatalogHTTPFrozenCreationSetUsesCurrentHeadAndCurrentErasure(t *testing.T) {
	h, service, body := realCatalogHTTP(t, "catalog-http-watermark", nil)
	empty := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 1, nil), ""), 200)
	if empty["watermark"] != float64(0) || len(empty["items"].([]any)) != 0 {
		t.Fatal("empty catalog fabricated creation history")
	}
	original := []map[string]any{}
	for i, name := range []string{"First private world", "Second private world", "Third private world", "Fourth private world"} {
		original = append(original, catalogCreate(t, h, body, []string{"catalog_cutoff_create_01", "catalog_cutoff_create_02", "catalog_cutoff_create_03", "catalog_cutoff_create_04"}[i], name))
	}
	first := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 1, nil), ""), 200)
	if first["watermark"] != float64(4) || first["nextCursor"] == nil {
		t.Fatal("missing creation cutoff/cursor")
	}
	firstID := first["items"].([]any)[0].(map[string]any)["metadata"].(map[string]any)["packageId"].(string)
	catalogCreate(t, h, body, "catalog_after_cutoff_05", "After cutoff world")
	second := original[1]
	id := second["packageId"].(string)
	headPath := "/api/dreamecho/v1/content-packages/" + id + "/draft"
	head := decodeContentHTTP(t, h.call("GET", headPath, "", ""), 200)
	tag := head["metadata"].(map[string]any)["etag"].(string)
	updated := decodeContentHTTP(t, contentRevisionCall(h, "PUT", headPath, editedContentRequest(t, body, "Current revised second world"), "catalog_current_head_update", tag), 200)
	updatedMeta := updated["receipt"].(map[string]any)["metadata"].(map[string]any)
	erasedID := original[2]["packageId"].(string)
	h.tx(func(ctx context.Context) error {
		_, err := service.EraseSnapshot(ctx, content.Scope{TenantID: h.scope.TenantID, PrincipalID: h.scope.PrincipalID, Region: h.scope.Region}, content.ErasureCommand{PackageID: erasedID, ErasureID: h.id("erasure", "catalog-current")})
		return err
	})
	seen := map[string]bool{firstID: true}
	sawUpdated := false
	for cursor := first["nextCursor"]; cursor != nil; {
		page := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 1, cursor), ""), 200)
		if page["watermark"] != float64(4) {
			t.Fatal("cursor changed frozen creation set")
		}
		for _, raw := range page["items"].([]any) {
			item := raw.(map[string]any)
			meta := item["metadata"].(map[string]any)
			packageID := meta["packageId"].(string)
			if seen[packageID] || packageID == erasedID {
				t.Fatal("cursor duplicated or revealed erased title")
			}
			seen[packageID] = true
			if packageID == id {
				if item["title"] != "Current revised second world" || meta["revision"] != updatedMeta["revision"] || meta["etag"] != updatedMeta["etag"] {
					t.Fatal("directory advertised historical instead of current head")
				}
				sawUpdated = true
			}
		}
		cursor = page["nextCursor"]
	}
	if len(seen) != 3 || !sawUpdated {
		t.Fatalf("directory did not preserve available creation membership: %d/%v", len(seen), sawUpdated)
	}
	changed := h.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 2, first["nextCursor"]), "")
	if changed.Code != 409 || !strings.Contains(changed.Body.String(), "DREAMECHO_CONTENT_CURSOR_INVALID") {
		t.Fatalf("changed cursor query %d %s", changed.Code, changed.Body.String())
	}
}
func TestContentCatalogHTTPOwnerRoleAndQueryScopeAreIndependent(t *testing.T) {
	h, _, body := realCatalogHTTP(t, "catalog-http-owner", nil)
	catalogCreate(t, h, body, "catalog_owner_create_01", "Owner-only world")
	catalogCreate(t, h, body, "catalog_owner_create_02", "Owner-only second world")
	first := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 1, nil), ""), 200)
	foreign, _, _ := realCatalogHTTP(t, "catalog-http-foreign", nil)
	empty := decodeContentHTTP(t, foreign.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 16, nil), ""), 200)
	if len(empty["items"].([]any)) != 0 || empty["watermark"] != float64(0) {
		t.Fatal("foreign scope borrowed directory metadata")
	}
	borrowed := foreign.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 1, first["nextCursor"]), "")
	if borrowed.Code != 409 {
		t.Fatalf("foreign cursor became authorization %d", borrowed.Code)
	}
	injected := h.call("POST", "/api/dreamecho/v1/content-package-list-queries", `{"limit":16,"cursor":null,"principalId":"foreign"}`, "")
	if injected.Code != 400 {
		t.Fatalf("client scope accepted %d", injected.Code)
	}
	player := realHTTP(t, newScopedFixture(t, false, "catalog-http-player"))
	w := player.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 16, nil), "")
	if w.Code != 403 {
		t.Fatalf("valid PLAYER promoted/invalidated %d", w.Code)
	}
}
func TestContentCatalogHTTPReadUnknownCommitDoesNotReleasePreparedTitles(t *testing.T) {
	var wrapper *unknownCharacterHTTP
	h, _, body := realCatalogHTTP(t, "catalog-http-unknown", func(c *core.PublicCoreConfig) {
		wrapper = &unknownCharacterHTTP{inner: c.UnitOfWork, key: "catalog_unused_character_key"}
		c.UnitOfWork = wrapper
	})
	catalogCreate(t, h, body, "catalog_unknown_create_01", "Private title must be withheld")
	wrapper.read = true
	w := h.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 16, nil), "")
	if w.Code != 503 || !strings.Contains(w.Body.String(), "DREAMECHO_OPERATION_UNKNOWN_OUTCOME") || strings.Contains(w.Body.String(), "Private title") {
		t.Fatalf("unknown read sent private projection %d %s", w.Code, w.Body.String())
	}
}

func TestContentCatalogHTTPDerivedErasureDoesNotHideIndependentSameByteWorld(t *testing.T) {
	h, _, body := realCatalogHTTP(t, "catalog-http-independent", nil)
	characters := content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(loadHTTPValidator(t)), nil)
	characterBody, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CreateCharacterAssetRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var asset content.CharacterWrite
	h.tx(func(ctx context.Context) error {
		var err error
		asset, err = characters.Create(ctx, content.Scope{TenantID: h.scope.TenantID, PrincipalID: h.scope.PrincipalID, Region: h.scope.Region}, content.CharacterCreateCommand{OperationID: h.id("operation", "catalog-source"), CharacterAssetID: h.id("characterasset", "catalog-source"), IdempotencyKey: "catalog_source_character_01", RequestJSON: characterBody, SessionEpoch: 17, AuthorizationVersion: 1})
		return err
	})
	var request map[string]any
	var characterRequest struct {
		Definition struct{ DisplayName, PublicDescription string }
	}
	if json.Unmarshal(body, &request) != nil || json.Unmarshal(characterBody, &characterRequest) != nil {
		t.Fatal("invalid source fixtures")
	}
	draft := request["definition"].(map[string]any)
	draft["title"] = "Independent same-byte directory world"
	slot := draft["characters"].([]any)[0].(map[string]any)
	slot["displayName"], slot["publicDescription"] = characterRequest.Definition.DisplayName, characterRequest.Definition.PublicDescription
	plain, _ := json.Marshal(request)
	independent := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(plain), "catalog_independent_world_01"), 201)
	draft["characterReferences"] = []any{map[string]any{"characterId": slot["characterId"], "characterAssetId": asset.Receipt.Metadata.CharacterAssetID, "revision": 1, "contentHash": asset.Receipt.Metadata.ContentHash}}
	referenced, _ := json.Marshal(request)
	derived := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(referenced), "catalog_derived_world_02"), 201)
	path := "/api/dreamecho/v1/content-packages/" + derived["packageId"].(string) + "/draft"
	updated := decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, plain, "catalog_derived_same_bytes_03", derived["etag"].(string)), 200)
	if updated["receipt"].(map[string]any)["metadata"].(map[string]any)["contentHash"] != independent["contentHash"] {
		t.Fatal("fixture did not create independent identical definition bytes")
	}
	h.tx(func(ctx context.Context) error {
		_, err := characters.EraseVersion(ctx, content.Scope{TenantID: h.scope.TenantID, PrincipalID: h.scope.PrincipalID, Region: h.scope.Region}, content.CharacterErasureCommand{CharacterAssetID: asset.Receipt.Metadata.CharacterAssetID, Revision: 1, ErasureID: h.id("erasure", "catalog-lineage")})
		return err
	})
	logicalQuery, _ := json.Marshal(map[string]any{"packageId": derived["packageId"], "revision": 2})
	logical := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-draft-revision-read-queries", string(logicalQuery), ""), 200)
	if logical["availability"] != "erased" || logical["erasureScope"] != "logical_revision" {
		t.Fatal("logical source withdrawal was not explicitly scoped to its revision")
	}
	head := decodeContentHTTP(t, h.call("GET", path, "", ""), 200)
	if head["snapshot"].(map[string]any)["erasureScope"] != "logical_revision" {
		t.Fatal("current head widened a logical erasure")
	}
	originalUpdate := updated["receipt"].(map[string]any)
	query, _ := json.Marshal(map[string]any{"packageId": derived["packageId"], "idempotencyKey": originalUpdate["idempotencyKey"], "requestFingerprint": originalUpdate["requestFingerprint"]})
	originalRead := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-draft-update-read-queries", string(query), ""), 200)
	if originalRead["snapshot"].(map[string]any)["erasureScope"] != "logical_revision" {
		t.Fatal("original update widened a logical erasure")
	}
	replayed := decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, plain, "catalog_derived_same_bytes_03", derived["etag"].(string)), 410)
	if replayed["snapshot"].(map[string]any)["erasureScope"] != "logical_revision" {
		t.Fatal("committed-erased replay omitted its logical scope")
	}
	independentRead := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/content-packages/"+independent["packageId"].(string), "", ""), 200)
	if independentRead["availability"] != "available" {
		t.Fatal("independent same-byte original became unavailable")
	}
	page := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-package-list-queries", catalogHTTPQuery(t, 16, nil), ""), 200)
	items := page["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["metadata"].(map[string]any)["packageId"] != independent["packageId"] {
		t.Fatal("directory leaked a suppressed derivative or hid independent same-byte content")
	}
}
