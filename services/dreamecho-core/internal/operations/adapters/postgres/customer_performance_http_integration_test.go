//go:build integration

package postgres_test

import (
	"context"
	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"encoding/json"
	"strings"
	"testing"
)

func realPerformanceAccountHTTP(t *testing.T, namespace string, configure func(*core.PublicCoreConfig)) *httpFixture {
	t.Helper()
	return realHTTPConfigured(t, newScopedFixture(t, false, namespace), func(c *core.PublicCoreConfig) {
		v := loadHTTPValidator(t)
		c.CustomerPerformance = core.NewCustomerPerformanceService(adapter.NewCustomerPerformancePolicyStore(), v)
		c.PerformanceAccounts = commerce.NewPerformanceAccountService(commerceDB.NewPerformanceAccountStore(), v, commerce.PerformanceAccountOptions{})
		if configure != nil {
			configure(c)
		}
	})
}
func TestCustomerPerformanceHTTPEmptyCatalogReadOnlyAndExactClearRecovery(t *testing.T) {
	h := realPerformanceAccountHTTP(t, "performance-empty-clear", nil)
	catalog := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/performance-capability-catalog", "", ""), 200)
	if catalog["definition"].(map[string]any)["kind"] != "not_configured" {
		t.Fatal("invented customer catalog")
	}
	state := decodeContentHTTP(t, h.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	prefs := state["preferences"].(map[string]any)
	meta := prefs["metadata"].(map[string]any)
	if state["entitlementRevision"] != float64(0) || meta["revision"] != float64(0) || len(state["offerResolutions"].([]any)) != 13 {
		t.Fatal("virtual empty state lost")
	}
	var controls int
	if err := h.pool.QueryRow(context.Background(), "SELECT count(*) FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3", h.scope.TenantID, h.scope.PrincipalID, h.scope.Region).Scan(&controls); err != nil || controls != 0 {
		t.Fatal("GET inserted account", controls, err)
	}
	request := map[string]any{"catalogTag": catalog["etag"], "entitlementRevision": 0, "definition": prefs["definition"], "ownerScopeHash": state["ownerScopeHash"]}
	raw, _ := json.Marshal(request)
	first := contentRevisionCall(h, "PUT", "/api/dreamecho/v1/performance-preferences", raw, "performance_clear_original_01", meta["etag"].(string))
	located := decodeContentHTTP(t, first, 200)
	receipt := located["receipt"].(map[string]any)
	if receipt["metadata"].(map[string]any)["revision"] != float64(1) {
		t.Fatal("clear not durably versioned")
	}
	replay := contentRevisionCall(h, "PUT", "/api/dreamecho/v1/performance-preferences", raw, "performance_clear_original_01", meta["etag"].(string))
	if replay.Code != 200 || replay.Body.String() != first.Body.String() {
		t.Fatal("original was recomputed", replay.Code, replay.Body.String())
	}
	q := map[string]any{}
	for _, key := range []string{"operationType", "targetId", "idempotencyKey", "requestFingerprint", "ownerScopeHash"} {
		q[key] = receipt[key]
	}
	qr, _ := json.Marshal(q)
	original := h.call("POST", "/api/dreamecho/v1/performance-preference-original-read-queries", string(qr), "")
	if original.Code != 200 || original.Body.String() != first.Body.String() {
		t.Fatal("readonly original differs", original.Code, original.Body.String())
	}
	stale := contentRevisionCall(h, "PUT", "/api/dreamecho/v1/performance-preferences", raw, "performance_clear_stale_02", meta["etag"].(string))
	if stale.Code != 412 || !strings.Contains(stale.Body.String(), "DREAMECHO_PERFORMANCE_PREFERENCE_ETAG_CONFLICT") {
		t.Fatal("stale CAS not rejected", stale.Code, stale.Body.String())
	}
}
