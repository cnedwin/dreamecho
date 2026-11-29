//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	identityDomain "dreamecho.local/core/internal/identity/domain"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

func configurePerformanceAccountHTTP(t *testing.T, c *core.PublicCoreConfig) {
	t.Helper()
	v := loadHTTPValidator(t)
	c.CustomerPerformance = core.NewCustomerPerformanceService(adapter.NewCustomerPerformancePolicyStore(), v)
	c.PerformanceAccounts = commerce.NewPerformanceAccountService(commerceDB.NewPerformanceAccountStore(), v, commerce.PerformanceAccountOptions{})
}

// Independently authenticated roles use one existing principal without changing
// the actual database actor to a target account or creating a paid identity.
func performanceDualRoleHTTP(t *testing.T, namespace string) (*httpFixture, *httpFixture, []byte) {
	t.Helper()
	op, _, body := realPolicyHTTP(t, namespace, func(c *core.PublicCoreConfig) { configurePerformanceAccountHTTP(t, c) })
	op.tx(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, err := tx.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,'PLAYER',1,$5)`, op.scope.TenantID, op.scope.PrincipalID, op.scope.Region, op.id("membership", "performance-player"), time.Now().Add(time.Hour))
		return err
	})
	player := realHTTPUsingRole(t, op.fixture, 19, identityDomain.Player, func(c *core.PublicCoreConfig) { configurePerformanceAccountHTTP(t, c) })
	return op, player, body
}

func TestCustomerPerformanceHTTPGrantSwitchRevokeAndHistoricalRecovery(t *testing.T) {
	op, player, policyBody := performanceDualRoleHTTP(t, "performance-grant-switch-revoke")
	policy := policyProof(t, op.call("POST", "/api/dreamecho/v1/performance-policies", string(policyBody), "performance_full_policy_01"), 201)
	policyTag := policyMetadata(policy)["etag"].(string)
	issuer := decodeContentHTTP(t, op.call("GET", "/api/dreamecho/v1/performance-account-issuer-context", "", ""), 200)
	var moneyBefore [5]int
	moneySQL := `SELECT (SELECT count(*) FROM dreamecho_commerce.accounts WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.ledger_entries WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.account_holds WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.action_quotes WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.reservations WHERE tenant_id=$1)`
	if err := op.pool.QueryRow(context.Background(), moneySQL, op.scope.TenantID).Scan(&moneyBefore[0], &moneyBefore[1], &moneyBefore[2], &moneyBefore[3], &moneyBefore[4]); err != nil {
		t.Fatal(err)
	}
	before := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	if len(before["activeModeKeys"].([]any)) != 0 {
		t.Fatal("mode invented before grant")
	}
	now := time.Now().UTC()
	grantRaw, _ := json.Marshal(map[string]any{"targetPrincipalId": op.scope.PrincipalID, "subscriptionOfferKey": "all_modes_monthly", "validFrom": now.Add(-time.Second).Format(time.RFC3339Nano), "validUntil": now.Add(time.Hour).Format(time.RFC3339Nano), "origin": "operations_grant", "issuerScopeHash": issuer["issuerScopeHash"]})
	grantResponse := contentRevisionCall(op, "POST", "/api/dreamecho/v1/account-entitlement-grants", grantRaw, "performance_grant_original_02", policyTag)
	grant := decodeContentHTTP(t, grantResponse, 201)
	period := grant["event"].(map[string]any)["periodId"].(string)
	var firstRaw []byte
	var firstTag, firstResponse string
	for i, mode := range []string{"quick_chat", "deep_story", "soul_mate"} {
		state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
		if len(state["activeModeKeys"].([]any)) != 3 || state["entitlementRevision"] != float64(1) {
			t.Fatal("explicit grant union not active")
		}
		catalog := state["catalog"].(map[string]any)
		availability := catalog["definition"].(map[string]any)["availability"].(map[string]any)
		for _, key := range []string{"execution", "payments", "quotaEnforcement"} {
			if availability[key] != "not_configured" {
				t.Fatal("configuration advertised as real execution")
			}
		}
		tag := state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"].(string)
		raw, _ := json.Marshal(map[string]any{"catalogTag": catalog["etag"], "entitlementRevision": 1, "ownerScopeHash": state["ownerScopeHash"], "definition": map[string]any{"schemaVersion": "1", "selectedModeKey": mode, "offerSelections": []any{}}})
		result := contentRevisionCall(player, "PUT", "/api/dreamecho/v1/performance-preferences", raw, "performance_mode_"+mode+"_03", tag)
		decoded := decodeContentHTTP(t, result, 200)
		if decoded["snapshot"].(map[string]any)["definition"].(map[string]any)["selectedModeKey"] != mode {
			t.Fatal("selected mode not persisted")
		}
		if i == 0 {
			firstRaw, firstTag, firstResponse = raw, tag, result.Body.String()
		}
	}
	revokeRaw, _ := json.Marshal(map[string]any{"targetPrincipalId": op.scope.PrincipalID, "reason": "support_request", "issuerScopeHash": issuer["issuerScopeHash"]})
	decodeContentHTTP(t, op.call("POST", "/api/dreamecho/v1/account-entitlement-grants/"+period+"/revocations", string(revokeRaw), "performance_revoke_original_04"), 200)
	state := decodeContentHTTP(t, player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	if len(state["activeModeKeys"].([]any)) != 0 || state["entitlementRevision"] != float64(2) || state["preferences"].(map[string]any)["definition"].(map[string]any)["selectedModeKey"] != "soul_mate" {
		t.Fatal("revocation repaired history or retained access")
	}
	replay := contentRevisionCall(player, "PUT", "/api/dreamecho/v1/performance-preferences", firstRaw, "performance_mode_quick_chat_03", firstTag)
	if replay.Code != 200 || replay.Body.String() != firstResponse || replay.Header().Get("ETag") == "" {
		t.Fatal("historical preference rechecked against current rights", replay.Code, replay.Body.String())
	}
	grantReplay := contentRevisionCall(op, "POST", "/api/dreamecho/v1/account-entitlement-grants", grantRaw, "performance_grant_original_02", policyTag)
	if grantReplay.Code != 201 || grantReplay.Body.String() != grantResponse.Body.String() {
		t.Fatal("grant replay issued another period", grantReplay.Code, grantReplay.Body.String())
	}
	prefs := state["preferences"].(map[string]any)
	tag := prefs["metadata"].(map[string]any)["etag"].(string)
	request := map[string]any{"catalogTag": state["catalog"].(map[string]any)["etag"], "entitlementRevision": 2, "ownerScopeHash": state["ownerScopeHash"], "definition": prefs["definition"]}
	blocked, _ := json.Marshal(request)
	denied := contentRevisionCall(player, "PUT", "/api/dreamecho/v1/performance-preferences", blocked, "performance_revoked_new_05", tag)
	if denied.Code != 409 || !strings.Contains(denied.Body.String(), "DREAMECHO_PERFORMANCE_SELECTION_UNAVAILABLE") {
		t.Fatal("revoked entitlement used", denied.Code, denied.Body.String())
	}
	request["definition"] = map[string]any{"schemaVersion": "1", "selectedModeKey": nil, "offerSelections": []any{}}
	clear, _ := json.Marshal(request)
	decodeContentHTTP(t, contentRevisionCall(player, "PUT", "/api/dreamecho/v1/performance-preferences", clear, "performance_revoked_clear_06", tag), 200)
	var moneyAfter [5]int
	if err := op.pool.QueryRow(context.Background(), moneySQL, op.scope.TenantID).Scan(&moneyAfter[0], &moneyAfter[1], &moneyAfter[2], &moneyAfter[3], &moneyAfter[4]); err != nil || moneyAfter != moneyBefore {
		t.Fatal("account changes affected money", moneyBefore, moneyAfter, err)
	}
	var events, commands, dispatches int
	err := op.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_entitlement_events WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_account_commands WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_bindings WHERE tenant_id=$1)`, op.scope.TenantID).Scan(&events, &commands, &dispatches)
	if err != nil || events != 2 || commands != 6 || dispatches != 0 {
		t.Fatal("unexpected effects", events, commands, dispatches, err)
	}
}
