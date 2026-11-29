//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	memory "dreamecho.local/core/internal/memory/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

// The approved world, fork, quote, turn and local sender all use their actual
// HTTP/Core/owned-PostgreSQL paths. Rehearsal only supplies publication evidence.
func TestApprovedForkPlayerJourneyActualPostgres(t *testing.T) {
	approvedPublicWorldFlow(t, func(t *testing.T, f *privatePlaytestHTTPFixture, entry map[string]any) {
		instance := entry["receipt"].(map[string]any)["instance"].(map[string]any)
		instanceID, parent := instance["instanceId"].(string), instance["rootBranchId"].(string)
		scope := f.playerScope
		snapshot := func(branch string) [6]int64 {
			var x [6]int64
			e := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT revision FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_interaction.turns WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_world.committed_experience_observations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5)`, scope.TenantID, scope.PrincipalID, scope.Region, instanceID, branch).Scan(&x[0], &x[1], &x[2], &x[3], &x[4], &x[5])
			if e != nil {
				t.Fatal(e)
			}
			return x
		}
		parentBefore := snapshot(parent)
		forkPath := "/api/dreamecho/v1/world-instances/" + instanceID + "/timeline-branches"
		forkBody := privatePlaytestJSON(t, map[string]any{"fromBranchId": parent, "forkAtEventSequence": 0, "expectedWorldRevision": 0})
		fork := privatePlaytestHTTPValue(t, f.player.call("POST", forkPath, string(forkBody), "approved_fork_journey_01"), 201)
		child, ok := fork["branchId"].(string)
		if !ok || child == "" || child == parent || fork["parentBranchId"] != parent {
			t.Fatal("actual child binding", fork)
		}
		descendantBody := privatePlaytestJSON(t, map[string]any{"fromBranchId": child, "forkAtEventSequence": 0, "expectedWorldRevision": 0})
		descendant := privatePlaytestHTTPValue(t, f.player.call("POST", forkPath, string(descendantBody), "approved_fork_journey_02"), 201)["branchId"].(string)
		descendantView := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+instanceID+"/approved-experiment-entry-view?branchId="+descendant, "", ""), 200)
		if descendantView["kind"] != "available" || descendantView["binding"].(map[string]any)["scope"].(map[string]any)["branchId"] != descendant {
			t.Fatal("approved descendant did not retain its own binding")
		}
		view := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+instanceID+"/approved-experiment-entry-view?branchId="+child, "", ""), 200)
		if view["kind"] != "available" || view["worldRevision"] != float64(0) {
			t.Fatal("child entry unavailable", view)
		}
		binding, ok := view["binding"].(map[string]any)
		if !ok {
			t.Fatal("child binding absent")
		}
		if binding["scope"].(map[string]any)["branchId"] != child {
			t.Fatal("approved endpoint returned parent instead of selected child")
		}
		origin, ok := binding["origin"].(map[string]any)
		if !ok {
			t.Fatal("approved origin absent")
		}
		grant, ok := origin["grant"].(map[string]any)
		if !ok || grant["viewerPrincipalId"] != scope.PrincipalID || grant["compilerPolicy"] != "dreamecho.approved_experiment.public_projection.v2" {
			t.Fatal("actual PLAYER grant missing", origin)
		}
		locale, ok := grant["locale"].(string)
		if !ok || locale == "" {
			t.Fatal("grant locale missing")
		}
		projection, ok := view["projection"].(map[string]any)
		if !ok {
			t.Fatal("child projection missing")
		}
		chars, ok := projection["characters"].([]any)
		if !ok || len(chars) == 0 {
			t.Fatal("child actors missing")
		}
		beforeChild := snapshot(child)
		if beforeChild != [6]int64{} {
			t.Fatal("fork manufactured child work", beforeChild)
		}
		state := decodeContentHTTP(t, f.player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
		intent := map[string]any{"type": "say", "text": "Hello in this published child World."}
		policy := "dreamecho.approved_experiment.public_projection.v2"
		input := []byte(performanceCanonical(t, map[string]any{"schemaVersion": "1", "intent": intent, "locale": locale, "approvedExperimentCompilerPolicy": policy}))
		task := map[string]any{"purpose": map[string]any{"kind": "world_turn", "branchId": child, "expectedWorldRevision": 0, "locale": locale}, "selection": map[string]any{"capability": "chat_text", "modeKey": "quick_chat", "offerKey": "chat_text_quick_chat_offer"}, "quantity": 1, "inputHash": digest(string(input)), "inputCanonicalBytes": len(input), "parameters": map[string]any{"kind": "text", "maxOutputTokens": 128}}
		quoteBody, _ := json.Marshal(map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": task})
		quote := decodeContentHTTP(t, f.player.call("POST", "/api/dreamecho/v1/performance-quotes", string(quoteBody), "approved_fork_journey_quote_01"), 201)["quote"].(map[string]any)
		meta, terms := quote["metadata"].(map[string]any), quote["terms"].(map[string]any)
		body := map[string]any{"clientMessageId": f.author.id("clientmsg", "approved-fork-journey"), "expectedWorldRevision": 0, "locale": locale, "intent": intent, "approvedExperimentCompilerPolicy": policy, "priceAcceptance": map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": digest(performanceCanonical(t, terms["task"]))}}
		accepted := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+child+"/turns", string(privatePlaytestJSON(t, body)), "approved_fork_journey_turn_01"), 202)
		ctx := core.WithSubject(context.Background(), f.playerSubject, "PLAYER")
		location, e := f.coordinator.Locate(ctx, f.playerScope, accepted["runId"].(string))
		if e != nil || location.Scope.InstanceID != instanceID || location.Scope.BranchID != child {
			t.Fatal("child turn scope", e)
		}
		turn := &privatePlaytestHTTPTurn{fixture: f, launch: entry, entry: view, accepted: accepted, location: location, ctx: ctx}
		run := runApprovedRehearsalPlayerText(t, turn)
		if run.providerCalls.Load() != 1 {
			t.Fatal("local sender count", run.providerCalls.Load())
		}
		after := snapshot(child)
		if after[0] != 1 || after[1] != 1 || after[2] != 1 || after[3] != 1 || after[4] != 1 || after[5] < 1 {
			t.Fatal("child turn not committed once", after)
		}
		if snapshot(parent) != parentBefore {
			t.Fatal("child changed parent")
		}
		replay := privatePlaytestHTTPValue(t, f.player.call("POST", forkPath, string(forkBody), "approved_fork_journey_01"), 201)
		if replay["branchId"] != child || snapshot(child) != after || snapshot(parent) != parentBefore || run.providerCalls.Load() != 1 {
			t.Fatal("fork replay changed original or produced effects", replay)
		}
		// Erase the genuine original source through Core, including alias lineage.
		// Existing receipts must not restore either descendant's current body.
		k, e := f.bootstrap.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: instanceID, BranchID: parent}, func(ctx context.Context) error {
			return f.author.config.Memory.EraseSource(ctx, memory.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: instanceID, BranchID: parent}, binding["ingress"].(map[string]any)["sourceId"].(string))
		})
		if e != nil || k != platform.Committed {
			t.Fatal("original Core erasure", k, e)
		}
		for _, branch := range []string{child, descendant} {
			withdrawn := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+instanceID+"/approved-experiment-entry-view?branchId="+branch, "", ""), 200)
			if withdrawn["kind"] != "unavailable" {
				t.Fatal("original source erasure left derived entry readable")
			}
		}
		if run.providerCalls.Load() != 1 || snapshot(child) != after || snapshot(parent) != parentBefore {
			t.Fatal("erasure or readonly entry made new player work")
		}
	})
}
