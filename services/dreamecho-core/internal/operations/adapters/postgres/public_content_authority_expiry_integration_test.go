//go:build integration

package postgres_test

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestContentHTTPAuthorityExpiryDuringContentLockRollsBackSnapshot(t *testing.T) {
	assertContentLockExpiryRollsBack(t, true, 503)
}

func TestContentHTTPMembershipExpiryDuringContentLockRollsBackSnapshot(t *testing.T) {
	assertContentLockExpiryRollsBack(t, false, 401)
}

func assertContentLockExpiryRollsBack(t *testing.T, authority bool, wantStatus int) {
	t.Helper()
	h, _, body := realContentHTTP(t)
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
		done <- h.call(http.MethodPost, "/api/dreamecho/v1/content-packages", string(body), "dreamecho_authority_expiry_probe").Code
	}()
	deadline := time.Now().Add(2 * time.Second)
	waiting := false
	waitedBeforeExpiry := false
	expired := false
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
		t.Fatal("actual expiry/own-login lock barrier not reached", waiting, expired, waitedBeforeExpiry)
	}
	if err = locker.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	var status int
	select {
	case status = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("content writer did not finish after releasing its lock")
	}
	var snapshots, receipts, bodies int
	if err = h.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_content.private_draft_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.package_creation_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_content.private_definition_bodies WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&snapshots, &receipts, &bodies); err != nil {
		t.Fatal(err)
	}
	if status != wantStatus || snapshots != 0 || receipts != 0 || bodies != 0 {
		t.Fatalf("expired admission admitted content write: HTTP %d snapshots=%d receipts=%d bodies=%d", status, snapshots, receipts, bodies)
	}
}
