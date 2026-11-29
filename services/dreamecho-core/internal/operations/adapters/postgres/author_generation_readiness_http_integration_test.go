//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	"dreamecho.local/core/platform/wire"
)

func authorGenerationReadinessCounts(t *testing.T, h *httpFixture) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, table := range []string{
		"dreamecho_commerce.reservation_anchors", "dreamecho_commerce.performance_admissions", "dreamecho_commerce.performance_operation_controls", "dreamecho_commerce.account_money_reservations", "dreamecho_commerce.performance_quota_allocations", "dreamecho_commerce.performance_quota_mutations", "dreamecho_commerce.performance_terminal_receipts", "dreamecho_commerce.performance_cancellation_decisions",
		"dreamecho_content.generation_governance", "dreamecho_content.generation_sources", "dreamecho_content.generation_source_dependencies", "dreamecho_content.generation_source_suppressions",
	} {
		var count int
		if e := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table+` WHERE tenant_id=$1`, h.scope.TenantID).Scan(&count); e != nil {
			t.Fatal(e)
		}
		out[table] = count
	}
	return out
}
func TestAuthorGenerationReadinessHTTPTruthfulUnavailableAndNoReadSideWrites(t *testing.T) {
	_, author, _, _ := retailAuthorHTTP(t, "generation-readiness-no-write", nil)
	before := authorGenerationReadinessCounts(t, author)
	moneyBefore := retailFinancialCounts(t, author)
	account := decodeContentHTTP(t, author.call("GET", "/api/dreamecho/v1/authoring-performance-account", "", ""), 200)["body"].(map[string]any)
	var originalVersion string
	for i := 0; i < 3; i++ {
		response := author.call("GET", "/api/dreamecho/v1/authoring-performance-generation-readiness", "", "")
		value := decodeContentHTTP(t, response, 200)
		if response.Header().Get("ETag") != "" || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("readiness framing")
		}
		body := value["body"].(map[string]any)
		metadata := value["metadata"].(map[string]any)
		if body["ownerScopeHash"] != account["ownerScopeHash"] || body["principalId"] != account["principalId"] || body["catalogTag"] != account["catalog"].(map[string]any)["etag"] || body["preferenceTag"] != account["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"] {
			t.Fatal("readiness not bound to actualAUTHOR", body)
		}
		raw, _ := json.Marshal(body)
		hash, e := wire.CanonicalHash(raw)
		if e != nil || hash != metadata["contentHash"] {
			t.Fatal("body proof", e)
		}
		if i == 0 {
			originalVersion = body["readinessVersion"].(string)
		} else if originalVersion != body["readinessVersion"] {
			t.Fatal("read timestamp changed semanticversion")
		}
		caps := body["capabilities"].([]any)
		if len(caps) != 2 {
			t.Fatal("capabilities")
		}
		for index, item := range caps {
			cap := item.(map[string]any)
			expected := []string{"ugc_text", "ugc_tags"}[index]
			if cap["capability"] != expected || cap["available"] != false || cap["reason"] == nil {
				t.Fatal("configured offer became execution rights", cap)
			}
			for _, row := range cap["eligibleOffers"].([]any) {
				status := row.(map[string]any)["availability"].(map[string]any)
				if status["available"] != false || status["executionKind"] != nil {
					t.Fatal("uninstalled executor advertised available", status)
				}
			}
		}
	}
	after := authorGenerationReadinessCounts(t, author)
	for table, count := range before {
		if after[table] != count {
			t.Fatal("GET inserted business state", table, count, after[table])
		}
	}
	if after := retailFinancialCounts(t, author); after != moneyBefore {
		t.Fatal("readiness changed money/quota/dispatch", moneyBefore, after)
	}
}
