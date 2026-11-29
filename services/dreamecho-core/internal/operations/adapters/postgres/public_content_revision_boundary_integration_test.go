//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

func TestContentRevisionHTTPReadWrongTargetCannotBorrowOriginalReceipt(t *testing.T) {
	h, service, body := realContentHTTP(t)
	a := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_cas_target_create_01"), 201)
	b := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_cas_target_create_02"), 201)
	id, tag := a["packageId"].(string), a["etag"].(string)
	changed := editedContentRequest(t, body, "DreamEcho original target")
	key := "dreamecho_cas_target_update_01"
	decodeContentHTTP(t, contentRevisionCall(h, "PUT", "/api/dreamecho/v1/content-packages/"+id+"/draft", changed, key, tag), 200)
	decoded, err := service.DecodeUpdate(id, tag, changed)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"packageId": b["packageId"], "idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	value := decodeContentHTTP(t, contentRevisionCall(h, "POST", "/api/dreamecho/v1/content-draft-update-read-queries", query, "", ""), 200)
	if value["kind"] != "not_located" || value["resultIsNoncommitProof"] != false {
		t.Fatal("wrong target borrowed original receipt")
	}
	query, _ = json.Marshal(map[string]any{"packageId": id, "idempotencyKey": key, "requestFingerprint": "sha256:" + strings.Repeat("0", 64)})
	decodeContentHTTP(t, contentRevisionCall(h, "POST", "/api/dreamecho/v1/content-draft-update-read-queries", query, "", ""), 409)
	decodeContentHTTP(t, contentRevisionCall(h, "PUT", "/api/dreamecho/v1/content-packages/"+b["packageId"].(string)+"/draft", changed, key, tag), 409)
}

func TestContentRevisionHTTPDuplicateWriteHeadersAreInvalid(t *testing.T) {
	h, _, body := realContentHTTP(t)
	original := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_cas_duplicate_create_01"), 201)
	for _, duplicate := range []string{"If-Match", "Idempotency-Key"} {
		r := httptest.NewRequest("PUT", "/api/dreamecho/v1/content-packages/"+original["packageId"].(string)+"/draft", strings.NewReader(string(body)))
		r.Header.Set("Authorization", "Bearer "+h.token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("If-Match", original["etag"].(string))
		r.Header.Set("Idempotency-Key", "dreamecho_cas_duplicate_update_01")
		r.Header.Add(duplicate, r.Header.Get(duplicate))
		w := httptest.NewRecorder()
		h.handler.ServeHTTP(w, r)
		problem := decodeContentHTTP(t, w, 400)
		if problem["errorCode"] != "DREAMECHO_REQUEST_INVALID" {
			t.Fatal("duplicate header was reported as missing")
		}
	}
}

func TestContentRevisionHTTPRejectsMissingStaleAndRetargetedWrites(t *testing.T) {
	h, _, body := realContentHTTP(t)
	original := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_cas_headers_create_01"), 201)
	other := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_cas_headers_create_02"), 201)
	id, tag := original["packageId"].(string), original["etag"].(string)
	path := "/api/dreamecho/v1/content-packages/" + id + "/draft"
	changed := editedContentRequest(t, body, "DreamEcho controlled update")
	for _, c := range []struct {
		key, tag string
		want     int
	}{
		{"", tag, 428}, {"dreamecho_cas_no_tag_01", "", 428}, {"dreamecho_cas_weak_tag_01", "W/" + tag, 400}, {"dreamecho_cas_star_tag_01", "*", 400},
	} {
		decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, changed, c.key, c.tag), c.want)
	}
	key := "dreamecho_cas_original_update_01"
	accepted := decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, changed, key, tag), 200)
	newTag := accepted["receipt"].(map[string]any)["metadata"].(map[string]any)["etag"].(string)
	stale := decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, changed, "dreamecho_cas_second_window_01", tag), 412)
	if stale["errorCode"] != "DREAMECHO_CONTENT_ETAG_CONFLICT" || stale["details"].(map[string]any)["reason"] != "etag_conflict" {
		t.Fatal("stale save lost its finite conflict error")
	}
	decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, editedContentRequest(t, body, "Changed after accepted"), key, tag), 409)
	decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, changed, key, newTag), 409)
	decodeContentHTTP(t, contentRevisionCall(h, "PUT", "/api/dreamecho/v1/content-packages/"+other["packageId"].(string)+"/draft", changed, key, tag), 409)
	for _, revision := range []uint64{0, 9007199254740992} {
		query, _ := json.Marshal(map[string]any{"packageId": id, "revision": revision})
		decodeContentHTTP(t, contentRevisionCall(h, "POST", "/api/dreamecho/v1/content-draft-revision-read-queries", query, "", ""), 400)
	}
	latest := decodeContentHTTP(t, contentRevisionCall(h, "GET", path, nil, "", ""), 200)
	if latest["metadata"].(map[string]any)["revision"] != float64(2) {
		t.Fatal("rejected writes advanced head")
	}
}

type unknownContentUpdateCommit struct {
	inner ports.UnitOfWork
	key   string
	fired atomic.Bool
}

func (u *unknownContentUpdateCommit) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	inserted := false
	knowledge, err := u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, err := platform.Session(txctx)
		if err != nil {
			return err
		}
		var before, after int
		query := `SELECT count(*) FROM dreamecho_content.draft_update_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND idempotency_key=$4`
		if err = tx.QueryRow(txctx, query, scope.TenantID, scope.PrincipalID, scope.Region, u.key).Scan(&before); err != nil {
			return err
		}
		if err = fn(txctx); err != nil {
			return err
		}
		if err = tx.QueryRow(txctx, query, scope.TenantID, scope.PrincipalID, scope.Region, u.key).Scan(&after); err != nil {
			return err
		}
		inserted = after > before
		return nil
	})
	// This changes only the caller's knowledge after actual SQL COMMIT. It is
	// not a mocked database, TCP fault, new operation or callback replay.
	if err == nil && knowledge == domain.Committed && inserted && u.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, core.ErrReconciliationRequired
	}
	return knowledge, err
}

func TestContentRevisionHTTPUnknownCommitRecoversOriginalAndErasureCannotResurrect(t *testing.T) {
	key := "dreamecho_cas_unknown_update_01"
	h, service, body := realContentHTTPConfigured(t, "", func(c *core.PublicCoreConfig) {
		c.UnitOfWork = &unknownContentUpdateCommit{inner: c.UnitOfWork, key: key}
	})
	original := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_cas_unknown_create_01"), 201)
	id, tag := original["packageId"].(string), original["etag"].(string)
	path := "/api/dreamecho/v1/content-packages/" + id + "/draft"
	changed := editedContentRequest(t, body, "DreamEcho unknown original update")
	unknown := decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, changed, key, tag), 503)
	if unknown["errorCode"] != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || unknown["retryable"] != false {
		t.Fatal("unknown update advertised a retry or failure")
	}
	decoded, err := service.DecodeUpdate(id, tag, changed)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"packageId": id, "idempotencyKey": key, "requestFingerprint": decoded.RequestFingerprint})
	first := contentRevisionCall(h, "POST", "/api/dreamecho/v1/content-draft-update-read-queries", query, "", "")
	second := contentRevisionCall(h, "POST", "/api/dreamecho/v1/content-draft-update-read-queries", query, "", "")
	located := decodeContentHTTP(t, first, 200)
	decodeContentHTTP(t, second, 200)
	if first.Body.String() != second.Body.String() || located["kind"] != "located" || located["receipt"].(map[string]any)["metadata"].(map[string]any)["revision"] != float64(2) {
		t.Fatal("original update was replaced or recomputed")
	}
	h.tx(func(ctx context.Context) error {
		_, err := service.EraseRevision(ctx, content.Scope{TenantID: h.scope.TenantID, PrincipalID: h.scope.PrincipalID, Region: h.scope.Region}, content.RevisionErasureCommand{PackageID: id, Revision: 2, ErasureID: h.id("erasure", "updated-revision")})
		return err
	})
	erased := decodeContentHTTP(t, contentRevisionCall(h, "POST", "/api/dreamecho/v1/content-draft-update-read-queries", query, "", ""), 200)
	priorReceipt, _ := json.Marshal(located["receipt"])
	newReceipt, _ := json.Marshal(erased["receipt"])
	if string(priorReceipt) != string(newReceipt) || erased["snapshot"].(map[string]any)["availability"] != "erased" {
		t.Fatal("erasure changed the immutable original update")
	}
	decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, changed, key, tag), 410)
	head := decodeContentHTTP(t, contentRevisionCall(h, "GET", path, nil, "", ""), 200)
	if head["snapshot"].(map[string]any)["availability"] != "erased" {
		t.Fatal("head leaked erased body")
	}
	decodeContentHTTP(t, contentRevisionCall(h, "PUT", path, changed, "dreamecho_cas_resurrection_update_01", head["metadata"].(map[string]any)["etag"].(string)), 422)
	originalRead := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/content-packages/"+id, "", ""), 200)
	if originalRead["availability"] != "available" {
		t.Fatal("erasing another hash deleted original revision")
	}
	var revisions, receipts, bodies, redacted int
	if err := h.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_content.draft_revisions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.draft_update_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.private_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.private_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND definition_json IS NULL)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&revisions, &receipts, &bodies, &redacted); err != nil {
		t.Fatal(err)
	}
	if revisions != 2 || receipts != 1 || bodies != 2 || redacted != 1 {
		t.Fatalf("unknown/erasure rewrote state: %d/%d/%d/%d", revisions, receipts, bodies, redacted)
	}
}
