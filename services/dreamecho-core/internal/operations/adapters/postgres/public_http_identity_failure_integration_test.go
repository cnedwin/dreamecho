//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIdentityExpiryLockHTTPStorageTimeoutIs503AndOriginalTokenSurvives(t *testing.T) {
	f := newFixture(t, true)
	h := realHTTP(t, f)
	before := h.call("GET", "/api/dreamecho/v1/wallets/current", "", "")
	if before.Code != 200 {
		t.Fatalf("initial real nonowner wallet read: %d %s", before.Code, before.Body.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	counts := func() [2]int64 {
		var value [2]int64
		if err := f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1 AND principal_id=$2 AND region=$3),(SELECT count(*) FROM dreamecho_commerce.ledger_entries WHERE tenant_id=$1 AND principal_id=$2 AND region=$3)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region).Scan(&value[0], &value[1]); err != nil {
			t.Fatal(err)
		}
		return value
	}
	initialCounts := counts()
	holder, err := f.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback(context.Background())
	if _, err = holder.Exec(ctx, `SELECT 1 FROM dreamecho_identity.session_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 FOR UPDATE`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region); err != nil {
		t.Fatal(err)
	}
	var database string
	if err = f.pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	login := "dreamecho_http_" + strings.TrimPrefix(f.id("role", database), "de_role_")
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- h.call("GET", "/api/dreamecho/v1/wallets/current", "", "") }()
	for {
		var waiting bool
		if err = f.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND usename=$1 AND wait_event_type='Lock')`, login).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			t.Log("confirmed real nonowner HTTP authorization is waiting on the identity row lock")
			break
		}
		select {
		case response := <-result:
			t.Fatalf("HTTP did not wait for the held identity lock: %d", response.Code)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	var response *httptest.ResponseRecorder
	select {
	case response = <-result:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var problem struct {
		Status    int
		ErrorCode string
	}
	if json.Unmarshal(response.Body.Bytes(), &problem) != nil || response.Code != 503 || problem.Status != 503 || problem.ErrorCode != "DREAMECHO_SERVICE_UNAVAILABLE" {
		t.Fatalf("transient real identity lock timeout became logout: %d %s", response.Code, response.Body.String())
	}
	if counts() != initialCounts {
		t.Fatal("identity storage failure performed a business write")
	}
	if err = holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	after := h.call("GET", "/api/dreamecho/v1/wallets/current", "", "")
	if after.Code != 200 || after.Body.String() != before.Body.String() || counts() != initialCounts {
		t.Fatalf("original token or wallet changed after transient identity failure: %d %s", after.Code, after.Body.String())
	}
}
