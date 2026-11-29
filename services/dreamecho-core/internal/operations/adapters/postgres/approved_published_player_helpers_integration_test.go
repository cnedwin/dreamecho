//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
)

// The caller supplies the actual PLAYER entry returned by the publication
// endpoint. Existing policy, account grant and local test funds are reused.
func prepareApprovedPublishedPlayerText(t *testing.T, f *privatePlaytestHTTPFixture, entry map[string]any) *privatePlaytestHTTPTurn {
	t.Helper()
	return prepareApprovedPublishedPlayerTextWithRevision(t, f, entry, 0, "approved_published")
}

func prepareApprovedPublishedPlayerTextWithRevision(t *testing.T, f *privatePlaytestHTTPFixture, entry map[string]any, revision uint64, label string) *privatePlaytestHTTPTurn {
	t.Helper()
	receipt, ok := entry["receipt"].(map[string]any)
	if !ok {
		t.Fatal("actual approved entry receipt required")
	}
	instance, ok := receipt["instance"].(map[string]any)
	if !ok {
		t.Fatal("actual approved instance required")
	}
	instanceID, okI := instance["instanceId"].(string)
	branchID, okB := instance["rootBranchId"].(string)
	if !okI || !okB || instanceID == "" || branchID == "" {
		t.Fatal("actual approved scope required")
	}
	view, ok := entry["entryView"].(map[string]any)
	if !ok || view["kind"] != "available" {
		t.Fatal("current actual approved entry view required")
	}
	binding, ok := view["binding"].(map[string]any)
	if !ok {
		t.Fatal("actual approved binding required")
	}
	origin, ok := binding["origin"].(map[string]any)
	if !ok {
		t.Fatal("actual approved origin required")
	}
	grant, ok := origin["grant"].(map[string]any)
	if !ok || grant["viewerPrincipalId"] != f.playerScope.PrincipalID || grant["compilerPolicy"] != "dreamecho.approved_experiment.public_projection.v2" {
		t.Fatal("current exact PLAYER V2 grant required")
	}
	locale, ok := grant["locale"].(string)
	if !ok || locale == "" {
		t.Fatal("grant locale required")
	}
	state := decodeContentHTTP(t, f.player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	intent := map[string]any{"type": "say", "text": "Hello in this published World."}
	policy := "dreamecho.approved_experiment.public_projection.v2"
	input := []byte(performanceCanonical(t, map[string]any{"schemaVersion": "1", "intent": intent, "locale": locale, "approvedExperimentCompilerPolicy": policy}))
	task := map[string]any{"purpose": map[string]any{"kind": "world_turn", "branchId": branchID, "expectedWorldRevision": revision, "locale": locale}, "selection": map[string]any{"capability": "chat_text", "modeKey": "quick_chat", "offerKey": "chat_text_quick_chat_offer"}, "quantity": 1, "inputHash": digest(string(input)), "inputCanonicalBytes": len(input), "parameters": map[string]any{"kind": "text", "maxOutputTokens": 128}}
	quoteBody, _ := json.Marshal(map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": task})
	quote := decodeContentHTTP(t, f.player.call("POST", "/api/dreamecho/v1/performance-quotes", string(quoteBody), label+"_quote_01"), 201)["quote"].(map[string]any)
	meta, terms := quote["metadata"].(map[string]any), quote["terms"].(map[string]any)
	body := map[string]any{"clientMessageId": f.author.id("clientmsg", strings.ReplaceAll(label, "_", "-")), "expectedWorldRevision": revision, "locale": locale, "intent": intent, "approvedExperimentCompilerPolicy": policy, "priceAcceptance": map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": digest(performanceCanonical(t, terms["task"]))}}
	accepted := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+branchID+"/turns", string(privatePlaytestJSON(t, body)), label+"_turn_01"), 202)
	ctx := core.WithSubject(context.Background(), f.playerSubject, "PLAYER")
	location, err := f.coordinator.Locate(ctx, f.playerScope, accepted["runId"].(string))
	if err != nil || location.Scope.InstanceID != instanceID || location.Scope.BranchID != branchID {
		t.Fatal("accepted turn must retain actual approved entry scope", err)
	}
	return &privatePlaytestHTTPTurn{fixture: f, launch: entry, entry: view, accepted: accepted, location: location, ctx: ctx}
}
