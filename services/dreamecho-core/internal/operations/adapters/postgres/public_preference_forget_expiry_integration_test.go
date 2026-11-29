//go:build integration

package postgres_test

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestPreferenceForgetHTTPAuthorityExpiryWhileWaitingPreservesCurrentBody(t *testing.T) {
	assertPreferenceForgetLockExpiryRollsBack(t, true, 503)
}

func TestPreferenceForgetHTTPMembershipExpiryWhileWaitingPreservesCurrentBody(t *testing.T) {
	assertPreferenceForgetLockExpiryRollsBack(t, false, 401)
}

func assertPreferenceForgetLockExpiryRollsBack(t *testing.T, authority bool, wantStatus int) {
	t.Helper()
	h, body, _ := seededPreferenceForgetHTTP(t, "", nil)
	expiryUpdate := `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '700 milliseconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='PLAYER'`
	expiryRead := `(SELECT valid_until FROM dreamecho_identity.memberships WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND role_name='PLAYER')`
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
	if _, err = locker.Exec(context.Background(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "dreamecho.account.preference.owner:"+h.scope.TenantID+":"+h.scope.PrincipalID); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		done <- h.call(http.MethodPost, "/api/dreamecho/v1/explicit-preference-erasures", string(body), "dreamecho_authority_expiry_probe").Code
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
		t.Fatal("account preference writer did not finish after releasing its lock")
	}
	var snapshots, receipts, bodies int
	if err = h.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_memory.account_preference_facts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND body_state='ACTIVE' AND text_value IS NOT NULL),(SELECT count(*) FROM dreamecho_memory.account_preference_commands WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_memory.account_sources WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND lifecycle='ACTIVE' AND private_body IS NOT NULL)`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&snapshots, &receipts, &bodies); err != nil {
		t.Fatal(err)
	}
	if status != wantStatus || snapshots != 1 || receipts != 1 || bodies != 1 {
		t.Fatalf("expired admission admitted account preference write: HTTP %d snapshots=%d receipts=%d bodies=%d", status, snapshots, receipts, bodies)
	}
}
