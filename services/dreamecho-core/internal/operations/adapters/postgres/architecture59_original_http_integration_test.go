//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"

	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
)

// Exercises the real HTTP admission and database, with a local synthetic sender.
// It deliberately does not claim failover or cross-generation recovery coverage.
func TestArchitecture59OriginalHTTPActualPostgres(t *testing.T) {
	f := newPrivatePlaytestHTTPWithPublicConfig(t, func(c *core.Config) {
		c.CommittedExperienceCaptureEnabled = true
		c.PresentationCompiler = presentation.NewCompiler(loadHTTPValidator(t), presentation.Config{DevelopmentFixture: true, ContentVersion: digest("forbidden-global-starter-version"), TextPolicy: textFixtureApproval{}})
	}, func(c *core.PublicCoreConfig) { configurePlayerRetailTurnHTTP(t, c) })
	var author map[string]any
	if err := json.Unmarshal(f.draftBody, &author); err != nil {
		t.Fatal("V5 fixture", err)
	}
	definition := author["definition"].(map[string]any)
	actor := definition["characters"].([]any)[0].(map[string]any)["characterId"].(string)
	definition["scenes"].([]any)[0].(map[string]any)["characterIds"] = []any{actor}
	definition["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A public place.", "playerIdentity": "A visitor.", "rules": "Do not infer real account facts.", "opening": map[string]any{"narration": "At the beginning.", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	f.draftBody = privatePlaytestJSON(t, author)
	draft := f.draft(t)
	grant := f.grant(t, draft, "architecture59_grant_01")
	var request map[string]any
	if err := json.Unmarshal(f.launchBody(t), &request); err != nil {
		t.Fatal("V5 capabilities", err)
	}
	caps := request["clientCapabilities"].(map[string]any)
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	a := &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request}
	a.launchWorld(t)
	a.seed(t)
	initializeApprovedRehearsalPlayerPolicy(t, a, approvedPlayerTextOptions{MaxOutputTokens: 128, QuotaLimit: 3})
	state := decodeContentHTTP(t, a.f.player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
	intent := map[string]any{"type": "say", "text": "Hello in this World."}
	input := []byte(performanceCanonical(t, map[string]any{"schemaVersion": "1", "intent": intent, "locale": a.request["locale"], "privatePlaytestCompilerPolicy": recentV5Policy}))
	task := map[string]any{"purpose": map[string]any{"kind": "world_turn", "branchId": a.scope.BranchID, "expectedWorldRevision": 0, "locale": a.request["locale"]}, "selection": map[string]any{"capability": "chat_text", "modeKey": "quick_chat", "offerKey": "chat_text_quick_chat_offer"}, "quantity": 1, "inputHash": digest(string(input)), "inputCanonicalBytes": len(input), "parameters": map[string]any{"kind": "text", "maxOutputTokens": 128}}
	quoteBody := string(privatePlaytestJSON(t, map[string]any{"ownerScopeHash": state["ownerScopeHash"], "catalogTag": state["catalog"].(map[string]any)["etag"], "preferenceTag": state["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": state["entitlementRevision"], "task": task}))
	concurrent := func(t *testing.T, path, body, key string, status int) []map[string]any {
		t.Helper()
		out := make([]*httptest.ResponseRecorder, 20)
		var wg sync.WaitGroup
		for i := range out {
			wg.Add(1)
			go func(i int) { defer wg.Done(); out[i] = a.f.player.call("POST", path, body, key) }(i)
		}
		wg.Wait()
		results := make([]map[string]any, len(out))
		for i, response := range out {
			results[i] = privatePlaytestHTTPValue(t, response, status)
		}
		return results
	}
	var quote map[string]any
	t.Run("twenty_same_original_quotes", func(t *testing.T) {
		results := concurrent(t, "/api/dreamecho/v1/performance-quotes", quoteBody, "architecture59_quote_01", 201)
		quote = results[0]["quote"].(map[string]any)
		first := quote["metadata"].(map[string]any)["quoteId"]
		for _, r := range results {
			if r["quote"].(map[string]any)["metadata"].(map[string]any)["quoteId"] != first {
				t.Fatal("same quote original returned different identity")
			}
		}
	})
	if quote == nil {
		return
	}
	meta, terms := quote["metadata"].(map[string]any), quote["terms"].(map[string]any)
	body := map[string]any{"clientMessageId": a.f.author.id("clientmsg", "architecture59"), "expectedWorldRevision": 0, "locale": a.request["locale"], "intent": intent, "privatePlaytestCompilerPolicy": recentV5Policy, "priceAcceptance": map[string]any{"kind": "performance_quote", "quoteId": meta["quoteId"], "quoteTag": meta["etag"], "priceVersion": terms["price"].(map[string]any)["priceVersion"], "taskHash": digest(performanceCanonical(t, terms["task"]))}}
	raw := string(privatePlaytestJSON(t, body))
	path := "/api/dreamecho/v1/timeline-branches/" + a.scope.BranchID + "/turns"
	var accepted map[string]any
	t.Run("twenty_same_original_turns", func(t *testing.T) {
		results := concurrent(t, path, raw, "architecture59_turn_01", 202)
		accepted = results[0]
		for _, r := range results {
			if r["runId"] != accepted["runId"] || r["turnId"] != accepted["turnId"] {
				t.Fatal("same original returned different turn or run")
			}
		}
	})
	if accepted == nil {
		return
	}
	counts := func() [4]int64 {
		t.Helper()
		var x [4]int64
		err := a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_interaction.turns WHERE instance_id=$1), (SELECT count(*) FROM dreamecho_commerce.reservations WHERE instance_id=$1), (SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE instance_id=$1), (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&x[0], &x[1], &x[2], &x[3])
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	t.Run("changed_original_conflicts_without_admission", func(t *testing.T) {
		before := counts()
		for _, change := range []struct {
			name  string
			apply func(map[string]any)
		}{
			{"text", func(b map[string]any) { b["intent"] = map[string]any{"type": "say", "text": "Different text."} }},
			{"locale", func(b map[string]any) { b["locale"] = "fr-FR" }},
			{"use_item_target_one", func(b map[string]any) {
				b["intent"] = map[string]any{"type": "use_item", "itemId": a.f.author.id("item", "architecture59-item"), "targetCharacterId": actor}
			}},
			{"use_item_target_two", func(b map[string]any) {
				b["intent"] = map[string]any{"type": "use_item", "itemId": a.f.author.id("item", "architecture59-item"), "targetCharacterId": a.f.author.id("character", "architecture59-other")}
			}},
		} {
			var changed map[string]any
			if err := json.Unmarshal([]byte(raw), &changed); err != nil {
				t.Fatal(err)
			}
			change.apply(changed)
			if err := a.f.validator.Validate("#/$defs/CreateTurnRequest", privatePlaytestJSON(t, changed)); err != nil {
				t.Fatalf("%s is not a typed CreateTurnRequest: %v", change.name, err)
			}
			w := a.f.player.call("POST", path, string(privatePlaytestJSON(t, changed)), "architecture59_turn_01")
			if w.Code != 409 {
				t.Errorf("%s: expected 409, got %d: %s", change.name, w.Code, w.Body.String())
			}
		}
		if after := counts(); after != before {
			t.Fatalf("conflicts changed turn/financial/dispatch rows: before=%v after=%v", before, after)
		}
	})
	t.Run("one_execution_settlement_and_original_recovery", func(t *testing.T) {
		ctx := core.WithSubject(context.Background(), a.f.playerSubject, "PLAYER")
		location, err := a.f.coordinator.Locate(ctx, a.f.playerScope, accepted["runId"].(string))
		if err != nil {
			t.Fatal(err)
		}
		turn := &privatePlaytestHTTPTurn{fixture: a.f, grant: a.grant, launch: a.launch, accepted: accepted, location: location, ctx: ctx}
		execution := runApprovedRehearsalPlayerText(t, turn)
		if execution.providerCalls.Load() != 1 {
			t.Fatalf("synthetic HTTP provider calls=%d", execution.providerCalls.Load())
		}
		id, scope := core.Identity(location.Identity), location.Scope
		var facts [5]int64
		err = a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT revision FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5), (SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7), (SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7 AND captured_units=7 AND transaction_id IS NOT NULL), (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND turn_id=$6 AND run_id=$7 AND status='SUCCEEDED'), (SELECT count(*) FROM dreamecho_commerce.ledger_transactions l JOIN dreamecho_commerce.user_settlements s ON(s.tenant_id,s.principal_id,s.region,s.transaction_id)=(l.tenant_id,l.principal_id,l.region,l.transaction_id) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.turn_id=$6 AND s.run_id=$7)`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, id.TurnID, id.RunID).Scan(&facts[0], &facts[1], &facts[2], &facts[3], &facts[4])
		if err != nil || facts != [5]int64{1, 1, 1, 1, 1} {
			t.Fatalf("world/receipt/settlement/dispatch/ledger: %v %v", facts, err)
		}
		original, err := a.f.coordinator.InspectOriginalCommit(ctx, scope, id)
		if err != nil || original.Snapshot.Receipt == nil || original.Snapshot.BusinessOutcome != "COMMITTED" || original.Snapshot.HeldUnits != 0 {
			t.Fatalf("original inspect: %+v %v", original, err)
		}
		before := counts()
		recovered := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/runs/"+id.RunID, "", ""), 200)
		replay := privatePlaytestHTTPValue(t, a.f.player.call("POST", path, raw, "architecture59_turn_01"), 202)
		if replay["runId"] != id.RunID || recovered["businessOutcome"] != "committed" || counts() != before || execution.providerCalls.Load() != 1 {
			t.Fatal(fmt.Sprintf("original recovery changed identity or side effects: %v", replay))
		}
	})
	t.Run("same_key_different_existing_branch_conflicts_without_admission", func(t *testing.T) {
		beforeFork := counts()
		forkBody := privatePlaytestJSON(t, map[string]any{"fromBranchId": a.scope.BranchID, "forkAtEventSequence": 0, "expectedWorldRevision": 1})
		created := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/timeline-branches", string(forkBody), "architecture59_branch_fork_01"), 201)
		child, ok := created["branchId"].(string)
		if !ok || child == "" || child == a.scope.BranchID || created["parentBranchId"] != a.scope.BranchID || created["forkEventSequence"] != float64(0) {
			t.Fatal("expected real distinct child branch", created)
		}
		if after := counts(); after != beforeFork {
			t.Fatalf("fork changed financial/admission rows: %v %v", beforeFork, after)
		}
		current := decodeContentHTTP(t, a.f.player.call("GET", "/api/dreamecho/v1/performance-account", "", ""), 200)["body"].(map[string]any)
		var childTask map[string]any
		if err := json.Unmarshal(privatePlaytestJSON(t, task), &childTask); err != nil {
			t.Fatal(err)
		}
		purpose := childTask["purpose"].(map[string]any)
		purpose["branchId"], purpose["expectedWorldRevision"] = child, 0
		quoteRequest := map[string]any{"ownerScopeHash": current["ownerScopeHash"], "catalogTag": current["catalog"].(map[string]any)["etag"], "preferenceTag": current["preferences"].(map[string]any)["metadata"].(map[string]any)["etag"], "entitlementRevision": current["entitlementRevision"], "task": childTask}
		childQuote := decodeContentHTTP(t, a.f.player.call("POST", "/api/dreamecho/v1/performance-quotes", string(privatePlaytestJSON(t, quoteRequest)), "architecture59_child_quote_01"), 201)["quote"].(map[string]any)
		childMeta, childTerms := childQuote["metadata"].(map[string]any), childQuote["terms"].(map[string]any)
		var childBody map[string]any
		if err := json.Unmarshal([]byte(raw), &childBody); err != nil {
			t.Fatal(err)
		}
		childBody["priceAcceptance"] = map[string]any{"kind": "performance_quote", "quoteId": childMeta["quoteId"], "quoteTag": childMeta["etag"], "priceVersion": childTerms["price"].(map[string]any)["priceVersion"], "taskHash": digest(performanceCanonical(t, childTerms["task"]))}
		if after := counts(); after != beforeFork {
			t.Fatalf("independent child quote changed financial/admission rows: %v %v", beforeFork, after)
		}
		response := a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+child+"/turns", string(privatePlaytestJSON(t, childBody)), "architecture59_turn_01")
		var problem struct {
			ErrorCode string `json:"errorCode"`
		}
		if response.Code != 409 || json.Unmarshal(response.Body.Bytes(), &problem) != nil || problem.ErrorCode != "DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT" {
			t.Errorf("same original key on another valid branch with its own quote: expected idempotency conflict, got %d: %s", response.Code, response.Body.String())
		}
		if after := counts(); after != beforeFork {
			t.Fatalf("cross-branch original changed admission/financial/dispatch rows: %v %v", beforeFork, after)
		}
	})
}
