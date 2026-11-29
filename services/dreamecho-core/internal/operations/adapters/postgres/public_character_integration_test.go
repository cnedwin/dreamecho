//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

func realCharacterHTTP(t *testing.T, namespace string, configure func(*core.PublicCoreConfig)) (*httpFixture, *content.CharacterService, []byte) {
	t.Helper()
	validator := loadHTTPValidator(t)
	cursor, err := definition.NewCharacterCursorCodec(make([]byte, 32), 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	characters := content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(validator), cursor)
	h, _, _ := realContentHTTPConfigured(t, namespace, func(c *core.PublicCoreConfig) {
		c.Characters = characters
		if configure != nil {
			configure(c)
		}
	})
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CreateCharacterAssetRequest.json"))
	if err != nil {
		t.Fatal(err)
	}
	return h, characters, body
}

func characterHTTPReceipt(t *testing.T, w *httptest.ResponseRecorder, want int) map[string]any {
	t.Helper()
	v := decodeContentHTTP(t, w, want)
	if loadHTTPValidator(t).Validate("#/$defs/CharacterAssetWriteResult", w.Body.Bytes()) != nil {
		t.Fatal("invalid character proof")
	}
	return v["receipt"].(map[string]any)
}
func characterMeta(r map[string]any) map[string]any { return r["metadata"].(map[string]any) }
func characterHTTPBody(t *testing.T, body []byte, name string) []byte {
	t.Helper()
	var v map[string]any
	if json.Unmarshal(body, &v) != nil {
		t.Fatal("bad fixture")
	}
	v["definition"].(map[string]any)["displayName"] = name
	raw, _ := json.Marshal(v)
	return raw
}
func characterOriginalJSON(t *testing.T, r map[string]any) []byte {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"operationType": r["operationType"], "targetId": r["targetId"], "idempotencyKey": r["idempotencyKey"], "requestFingerprint": r["requestFingerprint"]})
	return raw
}
func TestCharacterHTTPUpdatesArchivesAndKeepsHistoricalOriginals(t *testing.T) {
	h, _, body := realCharacterHTTP(t, "character-http-lifecycle", nil)
	first := characterHTTPReceipt(t, h.call("POST", "/api/dreamecho/v1/character-assets", string(body), "character_http_create_01"), 201)
	id := characterMeta(first)["characterAssetId"].(string)
	path := "/api/dreamecho/v1/character-assets/" + id
	updateBody := characterHTTPBody(t, body, "Mira revised")
	secondResponse := contentRevisionCall(h, "PUT", path, updateBody, "character_http_update_02", characterMeta(first)["etag"].(string))
	second := characterHTTPReceipt(t, secondResponse, 200)
	if characterMeta(second)["revision"] != float64(2) || second["previousMetadata"].(map[string]any)["etag"] != characterMeta(first)["etag"] {
		t.Fatal("update lost predecessor")
	}
	archiveBody := []byte(`{"reason":"owner_requested"}`)
	third := characterHTTPReceipt(t, contentRevisionCall(h, "POST", path+"/archives", archiveBody, "character_http_archive_03", characterMeta(second)["etag"].(string)), 200)
	if characterMeta(third)["revision"] != float64(3) || characterMeta(third)["status"] != "archived" || characterMeta(third)["contentHash"] != characterMeta(second)["contentHash"] {
		t.Fatal("archive changed body or failed lifecycle")
	}
	replay := contentRevisionCall(h, "PUT", path, updateBody, "character_http_update_02", characterMeta(first)["etag"].(string))
	if replay.Code != 200 || replay.Body.String() != secondResponse.Body.String() {
		t.Fatal("old update replay was replaced by latest")
	}
	head := decodeContentHTTP(t, h.call("GET", path, "", ""), 200)
	if head["metadata"].(map[string]any)["revision"] != float64(3) || head["snapshot"].(map[string]any)["availability"] != "available" {
		t.Fatal("archive erased body or replay regressed head")
	}
	blocked := contentRevisionCall(h, "PUT", path, updateBody, "character_http_update_archived", characterMeta(third)["etag"].(string))
	if blocked.Code != 409 || !strings.Contains(blocked.Body.String(), "DREAMECHO_CHARACTER_ASSET_ARCHIVED") {
		t.Fatalf("archived update: %d %s", blocked.Code, blocked.Body.String())
	}
	for revision, name := range map[int]string{1: "Mira", 2: "Mira revised", 3: "Mira revised"} {
		q, _ := json.Marshal(map[string]any{"characterAssetId": id, "revision": revision})
		v := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/character-asset-revision-read-queries", string(q), ""), 200)
		if v["definition"].(map[string]any)["displayName"] != name {
			t.Fatal("history substituted latest body")
		}
	}
}
func TestCharacterHTTPOriginalKeyIsSharedAndCASHeadersFailClosed(t *testing.T) {
	h, _, body := realCharacterHTTP(t, "character-http-cas", nil)
	key := "character_http_original_01"
	first := characterHTTPReceipt(t, h.call("POST", "/api/dreamecho/v1/character-assets", string(body), key), 201)
	id := characterMeta(first)["characterAssetId"].(string)
	path := "/api/dreamecho/v1/character-assets/" + id
	tag := characterMeta(first)["etag"].(string)
	for _, row := range []struct {
		name, key, tag string
		body           []byte
		want           int
	}{{"missing", "character_http_missing_01", "", body, 428}, {"malformed", "character_http_malformed_01", "weak", body, 400}, {"stale", "character_http_stale_01", `"de-character-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"`, body, 412}, {"cross_operation", key, tag, body, 409}, {"changed_body", key, tag, characterHTTPBody(t, body, "Changed"), 409}} {
		t.Run(row.name, func(t *testing.T) {
			w := contentRevisionCall(h, "PUT", path, row.body, row.key, row.tag)
			if w.Code != row.want {
				t.Fatalf("%d want %d %s", w.Code, row.want, w.Body.String())
			}
		})
	}
	r := httptest.NewRequest("PUT", path, strings.NewReader(string(body)))
	r.Header.Set("Authorization", "Bearer "+h.token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "character_http_duplicate_01")
	r.Header.Add("If-Match", tag)
	r.Header.Add("If-Match", tag)
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("duplicate tag %d", w.Code)
	}
}
func TestCharacterHTTPForeignOwnerAndPlayerCannotBorrowBodiesOrReceipts(t *testing.T) {
	h, _, body := realCharacterHTTP(t, "character-http-owner", nil)
	first := characterHTTPReceipt(t, h.call("POST", "/api/dreamecho/v1/character-assets", string(body), "character_http_owner_key_01"), 201)
	id := characterMeta(first)["characterAssetId"].(string)
	query := characterOriginalJSON(t, first)
	other, _, _ := realCharacterHTTP(t, "character-http-other-owner", nil)
	if w := other.call("GET", "/api/dreamecho/v1/character-assets/"+id, "", ""); w.Code != 404 {
		t.Fatalf("foreign character body %d", w.Code)
	}
	missing := decodeContentHTTP(t, other.call("POST", "/api/dreamecho/v1/character-asset-original-read-queries", string(query), ""), 200)
	if missing["kind"] != "not_located" || missing["resultIsNoncommitProof"] != false {
		t.Fatal("foreign original disclosure")
	}
	player := realHTTP(t, newScopedFixture(t, false, "character-http-player"))
	for _, w := range []*httptest.ResponseRecorder{player.call("POST", "/api/dreamecho/v1/character-assets", string(body), "character_player_key_01"), player.call("GET", "/api/dreamecho/v1/character-assets/"+id, "", ""), player.call("POST", "/api/dreamecho/v1/character-asset-original-read-queries", string(query), "")} {
		if w.Code != 403 {
			t.Fatalf("valid PLAYER promoted/invalidated %d", w.Code)
		}
	}
}

type unknownCharacterHTTP struct {
	inner ports.UnitOfWork
	key   string
	read  bool
	fired atomic.Bool
}

func (u *unknownCharacterHTTP) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	inserted := false
	knowledge, err := u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, _ := platform.Session(txctx)
		var before, after int
		if err := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_content.character_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`, scope.TenantID, scope.PrincipalID, scope.Region, u.key).Scan(&before); err != nil {
			return err
		}
		if err := fn(txctx); err != nil {
			return err
		}
		if err := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_content.character_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`, scope.TenantID, scope.PrincipalID, scope.Region, u.key).Scan(&after); err != nil {
			return err
		}
		inserted = after > before
		return nil
	})
	if err == nil && knowledge == domain.Committed && (inserted || u.read) && u.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, core.ErrReconciliationRequired
	}
	return knowledge, err
}
func TestCharacterHTTPUnknownCommitRecoversOriginalWithoutAnotherWrite(t *testing.T) {
	key := "character_http_unknown_01"
	h, service, body := realCharacterHTTP(t, "character-http-unknown", func(c *core.PublicCoreConfig) { c.UnitOfWork = &unknownCharacterHTTP{inner: c.UnitOfWork, key: key} })
	w := h.call("POST", "/api/dreamecho/v1/character-assets", string(body), key)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "DREAMECHO_OPERATION_UNKNOWN_OUTCOME") {
		t.Fatalf("unknown commitment %d %s", w.Code, w.Body.String())
	}
	decoded, _ := service.DecodeCreate(body)
	q, _ := json.Marshal(map[string]any{"operationType": "character.create", "targetId": "character-assets", "idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	first := h.call("POST", "/api/dreamecho/v1/character-asset-original-read-queries", string(q), "")
	second := h.call("POST", "/api/dreamecho/v1/character-asset-original-read-queries", string(q), "")
	if first.Code != 200 || second.Code != 200 || first.Body.String() != second.Body.String() {
		t.Fatal("readonly unknown recovery changed original")
	}
	h.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		var receipts, versions int
		err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_content.character_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.character_revisions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&receipts, &versions)
		if err == nil && (receipts != 1 || versions != 1) {
			t.Fatalf("unknown duplicated writes %d/%d", receipts, versions)
		}
		return err
	})
}
func TestCharacterHTTPReadCommitUnknownWithholdsPreparedPrivateBody(t *testing.T) {
	var wrapper *unknownCharacterHTTP
	h, _, body := realCharacterHTTP(t, "character-http-read-unknown", func(c *core.PublicCoreConfig) {
		wrapper = &unknownCharacterHTTP{inner: c.UnitOfWork, key: "unused_character_key_01"}
		c.UnitOfWork = wrapper
	})
	r := characterHTTPReceipt(t, h.call("POST", "/api/dreamecho/v1/character-assets", string(body), "character_read_unknown_create"), 201)
	wrapper.read = true
	w := h.call("GET", "/api/dreamecho/v1/character-assets/"+characterMeta(r)["characterAssetId"].(string), "", "")
	if w.Code != 503 || strings.Contains(w.Body.String(), "Mira") || !strings.Contains(w.Body.String(), "DREAMECHO_OPERATION_UNKNOWN_OUTCOME") {
		t.Fatalf("unknown read disclosed result %d %s", w.Code, w.Body.String())
	}
}
func TestCharacterHTTPErasureKeepsReceiptAndSuppressesSameOwnerHash(t *testing.T) {
	h, service, body := realCharacterHTTP(t, "character-http-erasure", nil)
	key := "character_http_erase_01"
	first := characterHTTPReceipt(t, h.call("POST", "/api/dreamecho/v1/character-assets", string(body), key), 201)
	id := characterMeta(first)["characterAssetId"].(string)
	query := characterOriginalJSON(t, first)
	h.tx(func(ctx context.Context) error {
		_, err := service.EraseVersion(ctx, content.Scope{TenantID: h.scope.TenantID, PrincipalID: h.scope.PrincipalID, Region: h.scope.Region}, content.CharacterErasureCommand{CharacterAssetID: id, Revision: 1, ErasureID: h.id("erasure", "character-http")})
		return err
	})
	for _, mode := range []string{"original", "replay"} {
		w := h.call("POST", "/api/dreamecho/v1/character-asset-original-read-queries", string(query), "")
		want := 200
		if mode == "replay" {
			w = h.call("POST", "/api/dreamecho/v1/character-assets", string(body), key)
			want = 410
		}
		r := characterHTTPReceipt(t, w, want)
		a, _ := json.Marshal(r)
		b, _ := json.Marshal(first)
		if string(a) != string(b) || strings.Contains(w.Body.String(), "An observatory guide.") || !strings.Contains(w.Body.String(), `"availability":"erased"`) {
			t.Fatal("erasure changed receipt or revived body")
		}
	}
	rejected := h.call("POST", "/api/dreamecho/v1/character-assets", string(body), "character_http_erased_new_02")
	if rejected.Code != 422 || !strings.Contains(rejected.Body.String(), "DREAMECHO_CONTENT_SUPPRESSED") {
		t.Fatalf("erased body reintroduced %d %s", rejected.Code, rejected.Body.String())
	}
}
func TestCharacterHTTPListHasFrozenWatermarkAndOpaqueBoundCursor(t *testing.T) {
	h, _, body := realCharacterHTTP(t, "character-http-list", nil)
	for i, name := range []string{"Mira first", "Mira second", "Mira third"} {
		hkey := []string{"character_list_create_01", "character_list_create_02", "character_list_create_03"}[i]
		characterHTTPReceipt(t, h.call("POST", "/api/dreamecho/v1/character-assets", string(characterHTTPBody(t, body, name)), hkey), 201)
	}
	q := map[string]any{"search": "Mira", "tags": []string{"observatory"}, "status": "active", "limit": 1, "cursor": nil}
	raw, _ := json.Marshal(q)
	first := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/character-asset-list-queries", string(raw), ""), 200)
	if len(first["items"].([]any)) != 1 || first["nextCursor"] == nil {
		t.Fatal("list not bounded or cursor missing")
	}
	characterHTTPReceipt(t, h.call("POST", "/api/dreamecho/v1/character-assets", string(characterHTTPBody(t, body, "Mira after watermark")), "character_list_create_04"), 201)
	q["cursor"] = first["nextCursor"]
	raw, _ = json.Marshal(q)
	next := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/character-asset-list-queries", string(raw), ""), 200)
	if next["watermark"] != first["watermark"] {
		t.Fatal("cursor changed frozen watermark")
	}
	q["search"] = "Changed query"
	raw, _ = json.Marshal(q)
	invalid := h.call("POST", "/api/dreamecho/v1/character-asset-list-queries", string(raw), "")
	if invalid.Code != 409 || !strings.Contains(invalid.Body.String(), "DREAMECHO_CHARACTER_CURSOR_INVALID") {
		t.Fatalf("cursor rebound %d %s", invalid.Code, invalid.Body.String())
	}
}

func TestCharacterHTTPCreatesAndReadsAnExactOriginalCharacterAsset(t *testing.T) {
	h, service, body := realCharacterHTTP(t, "character-http-basic", nil)
	created := h.call(http.MethodPost, "/api/dreamecho/v1/character-assets", string(body), "dreamecho_character_create_01")
	if created.Code != 201 {
		t.Fatalf("author character create: %d %s", created.Code, created.Body.String())
	}
	if loadHTTPValidator(t).Validate("#/$defs/CharacterAssetWriteResult", created.Body.Bytes()) != nil {
		t.Fatal("character response is not canonical")
	}
	var result struct {
		Kind    string
		Receipt struct {
			OperationID, OperationType, TargetID, IdempotencyKey, RequestFingerprint string
			Metadata                                                                 struct {
				CharacterAssetID, ETag string
				Revision               uint64
			}
		}
	}
	if json.Unmarshal(created.Body.Bytes(), &result) != nil || result.Kind != "located" || result.Receipt.OperationType != "character.create" || result.Receipt.Metadata.Revision != 1 || created.Header().Get("ETag") != result.Receipt.Metadata.ETag {
		t.Fatal("incorrect original character receipt")
	}
	decoded, err := service.DecodeCreate(body)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"operationType": "character.create", "targetId": "character-assets", "idempotencyKey": result.Receipt.IdempotencyKey, "requestFingerprint": decoded.RequestFingerprint})
	read := h.call(http.MethodPost, "/api/dreamecho/v1/character-asset-original-read-queries", string(query), "")
	if read.Code != 200 || read.Body.String() != created.Body.String() {
		t.Fatalf("original character inspection: %d %s", read.Code, read.Body.String())
	}
	head := h.call(http.MethodGet, "/api/dreamecho/v1/character-assets/"+result.Receipt.Metadata.CharacterAssetID, "", "")
	if head.Code != 200 || loadHTTPValidator(t).Validate("#/$defs/CharacterAssetHead", head.Body.Bytes()) != nil {
		t.Fatalf("current character head: %d %s", head.Code, head.Body.String())
	}
	replay := h.call(http.MethodPost, "/api/dreamecho/v1/character-assets", string(body), result.Receipt.IdempotencyKey)
	if replay.Code != 201 || replay.Body.String() != created.Body.String() {
		t.Fatal("same original character request created a new identity")
	}
}
