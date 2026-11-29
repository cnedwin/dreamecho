//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestContentRevisionHTTPForeignAuthorAndPlayerCannotUseDraftAuthority(t *testing.T) {
	h, service, body := realContentHTTP(t)
	original := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_cas_role_create_01"), 201)
	id, tag := original["packageId"].(string), original["etag"].(string)
	path := "/api/dreamecho/v1/content-packages/" + id + "/draft"
	changed := editedContentRequest(t, body, "DreamEcho private revision")
	decoded, err := service.DecodeUpdate(id, tag, changed)
	if err != nil {
		t.Fatal(err)
	}
	revisionQuery, _ := json.Marshal(map[string]any{"packageId": id, "revision": 1})
	updateQuery, _ := json.Marshal(map[string]any{"packageId": id, "idempotencyKey": "dreamecho_cas_role_update_01", "requestFingerprint": decoded.RequestFingerprint})
	foreign, _, _ := realContentHTTPConfigured(t, "foreign-revision-author", nil)
	player := realHTTP(t, newScopedFixture(t, false, "revision-player-only"))
	for _, c := range []struct {
		method, path  string
		body          []byte
		key, tag      string
		foreignStatus int
	}{
		{"GET", path, nil, "", "", 404},
		{"PUT", path, changed, "dreamecho_cas_role_update_01", tag, 404},
		{"POST", "/api/dreamecho/v1/content-draft-revision-read-queries", revisionQuery, "", "", 404},
		{"POST", "/api/dreamecho/v1/content-draft-update-read-queries", updateQuery, "", "", 200},
	} {
		decodeContentHTTP(t, contentRevisionCall(player, c.method, c.path, c.body, c.key, c.tag), 403)
		value := decodeContentHTTP(t, contentRevisionCall(foreign, c.method, c.path, c.body, c.key, c.tag), c.foreignStatus)
		if c.foreignStatus == 200 && (value["kind"] != "not_located" || value["resultIsNoncommitProof"] != false) {
			t.Fatal("foreign original-update query leaked receipt or noncommit proof")
		}
	}
}

func TestContentRevisionHTTPAuthorityExpiryDuringContentLockRollsBackUpdate(t *testing.T) {
	assertRevisionLockExpiryRollsBack(t, true, 503)
}
func TestContentRevisionHTTPMembershipExpiryDuringContentLockRollsBackUpdate(t *testing.T) {
	assertRevisionLockExpiryRollsBack(t, false, 401)
}

func assertRevisionLockExpiryRollsBack(t *testing.T, authority bool, wantStatus int) {
	t.Helper()
	h, _, body := realContentHTTP(t)
	original := decodeContentHTTP(t, h.call("POST", "/api/dreamecho/v1/content-packages", string(body), "dreamecho_cas_expiry_create_01"), 201)
	id, tag := original["packageId"].(string), original["etag"].(string)
	path := "/api/dreamecho/v1/content-packages/" + id + "/draft"
	changed := editedContentRequest(t, body, "DreamEcho expired revision must not persist")
	expiryUpdate := `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '700 milliseconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='AUTHOR'`
	expiryRead := `(SELECT valid_until FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='AUTHOR')`
	if authority {
		expiryUpdate = `UPDATE dreamecho_operations.authority_continuity SET proof_expires_at=clock_timestamp()+interval '700 milliseconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
		expiryRead = `(SELECT proof_expires_at FROM dreamecho_operations.authority_continuity WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 ORDER BY generation DESC LIMIT 1)`
	}
	if _, err := h.pool.Exec(context.Background(), expiryUpdate, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region); err != nil {
		t.Fatal(err)
	}
	locker, err := h.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer locker.Rollback(context.Background())
	if _, err = locker.Exec(context.Background(), `SELECT dreamecho_content.lock_private_draft_owner($1,$2,$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		done <- contentRevisionCall(h, "PUT", path, changed, "dreamecho_cas_expiry_update_01", tag).Code
	}()
	deadline := time.Now().Add(2 * time.Second)
	waiting, expired, waitedBeforeExpiry := false, false, false
	for time.Now().Before(deadline) {
		if err = h.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND usename=$4 AND wait_event='advisory'),clock_timestamp()>`+expiryRead, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region, h.login).Scan(&waiting, &expired); err != nil {
			t.Fatal(err)
		}
		waitedBeforeExpiry = waitedBeforeExpiry || (waiting && !expired)
		if waiting && expired {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !waiting || !expired || !waitedBeforeExpiry {
		t.Fatal("actual own-login expiry barrier missing", waiting, expired, waitedBeforeExpiry)
	}
	if err = locker.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-done:
		if status != wantStatus {
			t.Fatalf("expired update HTTP=%d want=%d", status, wantStatus)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("expired writer did not finish")
	}
	var revision uint64
	var revisions, receipts, bodies int
	if err = h.pool.QueryRow(context.Background(), `SELECT (SELECT head_revision FROM dreamecho_content.draft_heads WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND package_id=$4),(SELECT count(*) FROM dreamecho_content.draft_revisions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.draft_update_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.private_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region, id).Scan(&revision, &revisions, &receipts, &bodies); err != nil {
		t.Fatal(err)
	}
	if revision != 1 || revisions != 1 || receipts != 0 || bodies != 1 {
		t.Fatalf("expired update left partial state: %d/%d/%d/%d", revision, revisions, receipts, bodies)
	}
}
