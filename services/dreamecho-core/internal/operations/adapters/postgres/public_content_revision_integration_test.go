//go:build integration

package postgres_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func contentRevisionCall(h *httpFixture, method, path string, body []byte, key, tag string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(string(body)))
	r.Header.Set("Authorization", "Bearer "+h.token)
	if len(body) > 0 {
		r.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	if tag != "" {
		r.Header.Set("If-Match", tag)
	}
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	return w
}
func decodeContentHTTP(t *testing.T, w *httptest.ResponseRecorder, want int) map[string]any {
	t.Helper()
	var value map[string]any
	if w.Code != want || json.Unmarshal(w.Body.Bytes(), &value) != nil {
		t.Fatalf("content HTTP %d want %d: %s", w.Code, want, w.Body.String())
	}
	return value
}
func editedContentRequest(t *testing.T, body []byte, title string) []byte {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatal(err)
	}
	value["definition"].(map[string]any)["title"] = title
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestContentRevisionHTTPUpdatesAndPreservesOriginalCreation(t *testing.T) {
	h, _, body := realContentHTTP(t)
	original := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_revision_create_01"), 201)
	id := original["packageId"].(string)
	path := "/api/dreamecho/v1/content-packages/" + id + "/draft"
	head := decodeContentHTTP(t, contentRevisionCall(h, "GET", path, nil, "", ""), 200)
	meta := head["metadata"].(map[string]any)
	if meta["revision"] != float64(1) || meta["etag"] != original["etag"] {
		t.Fatal("initial head differs from original snapshot")
	}
	secondBody := editedContentRequest(t, body, "DreamEcho revision two")
	secondResponse := contentRevisionCall(h, "PUT", path, secondBody, "dreamecho_revision_update_02", meta["etag"].(string))
	second := decodeContentHTTP(t, secondResponse, 200)
	receipt := second["receipt"].(map[string]any)
	result := receipt["metadata"].(map[string]any)
	if receipt["previousMetadata"].(map[string]any)["revision"] != float64(1) || result["revision"] != float64(2) || result["etag"] == meta["etag"] || secondResponse.Header().Get("ETag") != result["etag"] {
		t.Fatal("update receipt predecessor/result differs")
	}
	thirdBody := editedContentRequest(t, body, "DreamEcho revision three")
	third := decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, thirdBody, "dreamecho_revision_update_03", result["etag"].(string)), 200)
	if third["receipt"].(map[string]any)["metadata"].(map[string]any)["revision"] != float64(3) {
		t.Fatal("head did not advance to three")
	}
	replay := decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, secondBody, "dreamecho_revision_update_02", meta["etag"].(string)), 200)
	a, _ := json.Marshal(replay)
	b, _ := json.Marshal(second)
	if string(a) != string(b) {
		t.Fatal("old successful update was replaced by latest head")
	}
	latest := decodeContentHTTP(t, contentRevisionCall(h, "GET", path, nil, "", ""), 200)
	if latest["metadata"].(map[string]any)["revision"] != float64(3) {
		t.Fatal("old update replay regressed head")
	}
	old := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/content-packages/"+id, "", ""), 200)
	if old["package"].(map[string]any)["contentHash"] != original["contentHash"] || old["package"].(map[string]any)["revision"] != float64(1) {
		t.Fatal("editing modified original create snapshot")
	}
	for revision, title := range map[uint64]string{1: original["definition"].(map[string]any)["title"].(string), 2: "DreamEcho revision two", 3: "DreamEcho revision three"} {
		query, _ := json.Marshal(map[string]any{"packageId": id, "revision": revision})
		snapshot := decodeContentHTTP(t, contentRevisionCall(h, "POST", "/api/dreamecho/v1/content-draft-revision-read-queries", query, "", ""), 200)
		if snapshot["metadata"].(map[string]any)["revision"] != float64(revision) || snapshot["definition"].(map[string]any)["title"] != title {
			t.Fatalf("history read %d used another revision", revision)
		}
	}
}
