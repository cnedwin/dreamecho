//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func emptyPerformancePreferenceRequest(t *testing.T, h *httpFixture) ([]byte, string) {
	t.Helper()
	state := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	prefs := state["preferences"].(map[string]any)
	raw, err := json.Marshal(map[string]any{"catalogTag": state["catalog"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "ownerScopeHash": state["ownerScopeHash"], "definition": prefs["definition"]})
	if err != nil {
		t.Fatal(err)
	}
	return raw, prefs["metadata"].(map[string]any)["etag"].(string)
}

func TestCustomerPerformanceHTTPRealLostCommitReplyRecoversWithoutNewPreference(t *testing.T) {
	var switcher *policySwitchUOW
	var saved *core.PublicCoreConfig
	h := realPerformanceAccountHTTP(t, "performance-pref-real-unknown", func(c *core.PublicCoreConfig) {
		switcher = &policySwitchUOW{inner: c.UnitOfWork}
		c.UnitOfWork = switcher
		saved = c
	})
	raw, tag := emptyPerformancePreferenceRequest(t, h)
	cfg, err := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Host, cfg.ConnConfig.Port, cfg.ConnConfig.User, cfg.ConnConfig.Password = host, uint16(port), h.login, h.loginPool.Config().ConnConfig.Password
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	manager, err := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	switcher.override = composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(manager), saved.Identity, time.Now)
	switcher.calls = 0
	key := "performance_pref_real_unknown_01"
	unknown := contentRevisionCall(h, "PUT", "/api/dreamecho/v1/performance-preferences", raw, key, tag)
	if unknown.Code != 503 || !strings.Contains(unknown.Body.String(), "DREAMECHO_OPERATION_UNKNOWN_OUTCOME") || switcher.calls != 1 {
		t.Fatal("unknown was retried or probed", unknown.Code, switcher.calls, unknown.Body.String())
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("real COMMIT acknowledgment not dropped")
	}
	switcher.override = nil
	command, err := saved.PerformanceAccounts.DecodePreferences(raw, key, tag)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"operationType": "performance_preferences.replace", "targetId": "performance-preferences", "idempotencyKey": key, "requestFingerprint": command.RequestFingerprint, "ownerScopeHash": command.Request.OwnerScopeHash})
	first := h.call("POST", "/api/dreamecho/v1/performance-preference-original-read-queries", string(query), "")
	decodeContentHTTP(t, first, 200)
	second := h.call("POST", "/api/dreamecho/v1/performance-preference-original-read-queries", string(query), "")
	if second.Code != 200 || first.Body.String() != second.Body.String() {
		t.Fatal("original read recomputed committed preference")
	}
	replay := contentRevisionCall(h, "PUT", "/api/dreamecho/v1/performance-preferences", raw, key, tag)
	if replay.Code != 200 || replay.Body.String() != first.Body.String() {
		t.Fatal("original replay created a new preference")
	}
	var commands, revisions int
	if err = h.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_account_commands WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=$1)`, h.scope.TenantID).Scan(&commands, &revisions); err != nil || commands != 1 || revisions != 1 {
		t.Fatal(commands, revisions, err)
	}
}

func TestCustomerPerformanceHTTPConcurrentPreferenceCASHasOneWinner(t *testing.T) {
	h := realPerformanceAccountHTTP(t, "performance-pref-two-device", nil)
	raw, tag := emptyPerformancePreferenceRequest(t, h)
	statuses := make(chan int, 2)
	var group sync.WaitGroup
	for _, key := range []string{"performance_device_clear_a_01", "performance_device_clear_b_02"} {
		group.Add(1)
		go func(key string) {
			defer group.Done()
			statuses <- contentRevisionCall(h, "PUT", "/api/dreamecho/v1/performance-preferences", raw, key, tag).Code
		}(key)
	}
	group.Wait()
	close(statuses)
	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[200] != 1 || counts[412] != 1 {
		t.Fatal("CAS lost update", counts)
	}
}

func TestCustomerPerformanceHTTPPrivatePolicyChangeLeavesPublicCatalogIdentical(t *testing.T) {
	op, player, body := performanceDualRoleHTTP(t, "performance-public-projection")
	created := policyProof(t, op.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_privacy_policy_01"), 201)
	before := player.call("GET", "/api/dreamecho/v1/performance-capability-catalog", "", "")
	decodeContentHTTP(t, before, 200)
	meta := policyMetadata(created)
	updated := contentRevisionCall(op, "PUT", "/api/dreamecho/v1/performance-policies/"+meta["policyId"].(string), policyChanged(t, body, "private deployment label not public"), "performance_privacy_update_02", meta["etag"].(string))
	policyProof(t, updated, 200)
	after := player.call("GET", "/api/dreamecho/v1/performance-capability-catalog", "", "")
	if after.Code != 200 || before.Body.String() != after.Body.String() || before.Header().Get("ETag") != after.Header().Get("ETag") {
		t.Fatal("private deployment update leaked through public catalog hash", after.Code, after.Body.String())
	}
	for _, forbidden := range []string{"providerModelKey", "providerProfileKey", "backupModelKeys", "providerCostUpperBound", "publishedBy", "policyId", "director_text", "memory_extract", "embedding", "moderation"} {
		if strings.Contains(after.Body.String(), "\""+forbidden+"\"") {
			t.Fatal("private field/capability leaked", forbidden)
		}
	}
}

func TestCustomerPerformanceHTTPScheduledGrantPreservesExactTransitionInstant(t *testing.T) {
	op, player, body := performanceDualRoleHTTP(t, "performance-transition-precision")
	created := policyProof(t, op.call("POST", "/api/dreamecho/v1/performance-policies", string(body), "performance_time_policy_01"), 201)
	issuer := decodeContentHTTP(t, op.call("GET", "/api/dreamecho/v1/performance-account-issuer-context", "", ""), 200)
	from := time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format("2006-01-02T15:04:05") + ".123456789Z"
	until := time.Now().UTC().Add(2*time.Hour).Truncate(time.Second).Format("2006-01-02T15:04:05") + ".987654321Z"
	raw, _ := json.Marshal(map[string]any{"targetPrincipalId": op.scope.PrincipalID, "subscriptionOfferKey": "all_modes_monthly", "validFrom": from, "validUntil": until, "origin": "operations_grant", "issuerScopeHash": issuer["issuerScopeHash"]})
	grant := contentRevisionCall(op, "POST", "/api/dreamecho/v1/account-entitlement-grants", raw, "performance_time_grant_02", policyMetadata(created)["etag"].(string))
	decodeContentHTTP(t, grant, 201)
	state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	if state["nextTransitionAt"] != from || len(state["activeModeKeys"].([]any)) != 0 {
		t.Fatal("derived transition changed exact scheduled instant", state["nextTransitionAt"])
	}
	period := state["periods"].([]any)[0].(map[string]any)
	if period["validFrom"] != from || period["validUntil"] != until || period["state"] != "scheduled" || period["benefitsAvailable"] != false {
		t.Fatal("literal scheduled interval was normalized or activated early")
	}
}

func TestCustomerPerformanceHTTPDeferredActorExpiryIsKnownRollbackUnauthorized(t *testing.T) {
	var observed *policyObservedRollback
	h := realPerformanceAccountHTTP(t, "performance-pref-deferred-expiry", func(c *core.PublicCoreConfig) {
		observed = &policyObservedRollback{inner: c.UnitOfWork}
		c.UnitOfWork = observed
	})
	raw, tag := emptyPerformancePreferenceRequest(t, h)
	name := "account_expiry_" + strings.TrimPrefix(h.id("trigger", "account-expiry"), "de_trigger_")
	function := "dreamecho_commerce." + name
	ddl := `CREATE FUNCTION ` + function + `() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.tenant_id='` + h.scope.TenantID + `' THEN PERFORM pg_sleep(2.2); END IF; RETURN NEW; END $$; CREATE CONSTRAINT TRIGGER ` + name + ` AFTER INSERT ON dreamecho_commerce.performance_account_commands DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION ` + function + `() `
	if _, err := h.pool.Exec(context.Background(), ddl); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = h.pool.Exec(context.Background(), `DROP TRIGGER `+name+` ON dreamecho_commerce.performance_account_commands; DROP FUNCTION `+function+`()`)
	})
	if _, err := h.pool.Exec(context.Background(), `UPDATE dreamecho_identity.memberships SET valid_until=clock_timestamp()+interval '2 seconds' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, h.scope.TenantID, h.scope.PrincipalID, h.scope.Region); err != nil {
		t.Fatal(err)
	}
	observed.transactions = 0
	response := contentRevisionCall(h, "PUT", "/api/dreamecho/v1/performance-preferences", raw, "performance_expiry_clear_01", tag)
	if response.Code != 401 || observed.sqlCode != "23514" || observed.transactions != 2 {
		t.Fatal("known expiry rollback classification", response.Code, observed.sqlCode, observed.transactions, response.Body.String())
	}
	var count int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_commerce.performance_account_commands WHERE tenant_id=$1`, h.scope.TenantID).Scan(&count); err != nil || count != 0 {
		t.Fatal("expired command committed", count, err)
	}
}
