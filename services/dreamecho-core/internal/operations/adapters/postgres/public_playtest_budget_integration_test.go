//go:build integration

package postgres_test

import (
	"context"
	"strconv"
	"testing"
)

func privatePlaytestSixteenCanceledTurns(t *testing.T) *privatePlaytestHTTPTurn {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	scope := p.location.Scope
	currentRun := p.location.Identity.RunID
	for n := 1; n <= 16; n++ {
		closed := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/runs/"+currentRun+"/cancellations", `{"reason":"user_requested"}`, "private_playtest_budget_cancel_"+strconv.Itoa(n)), 200)
		if closed["status"] != "cancelled" {
			t.Fatal("actual accepted original did not cancel", n, closed)
		}
		if n == 16 {
			break
		}
		action := map[string]any{"branchId": scope.BranchID, "intent": map[string]any{"type": "say", "text": "Count every real accepted original, including cancellation."}, "expectedWorldRevision": 0}
		quote := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "private_playtest_budget_quote_"+strconv.Itoa(n+1)), 201)
		command := map[string]any{"clientMessageId": f.author.id("clientmsg", "budget-"+strconv.Itoa(n+1)), "locale": "en-US", "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": action["intent"]}
		accepted := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+scope.BranchID+"/turns", string(privatePlaytestJSON(t, command)), "private_playtest_budget_turn_"+strconv.Itoa(n+1)), 202)
		currentRun = accepted["runId"].(string)
	}
	return p
}
func TestPrivatePlaytestHTTPCanceledAcceptedTurnsStillConsumeSixteenTurnBudget(t *testing.T) {
	p := privatePlaytestSixteenCanceledTurns(t)
	f := p.fixture
	scope := p.location.Scope
	before := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/wallets/current", "", ""), 200)
	if before["postedBalance"] != "100" || before["heldUnits"] != "0" || before["availableUnits"] != "100" {
		t.Fatal("known cancellations did not release actual fixture holds", before)
	}
	action := map[string]any{"branchId": scope.BranchID, "intent": map[string]any{"type": "say", "text": "Seventeenth acceptance must be rejected before another hold."}, "expectedWorldRevision": 0}
	quote := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "private_playtest_budget_quote_17"), 201)
	command := map[string]any{"clientMessageId": f.author.id("clientmsg", "budget-17"), "locale": "en-US", "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": action["intent"]}
	denied := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+scope.BranchID+"/turns", string(privatePlaytestJSON(t, command)), "private_playtest_budget_turn_17"), 409)
	if denied["errorCode"] != "DREAMECHO_PRIVATE_PLAYTEST_LIMIT" {
		t.Fatal("seventeenth real acceptance did not produce typed budget rejection", denied)
	}
	details := denied["details"].(map[string]any)
	if details["limit"] != "accepted_turns" || details["maximum"] != float64(16) {
		t.Fatal("turn budget was not the fixed actual admission limit", details)
	}
	after := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/wallets/current", "", ""), 200)
	for _, key := range []string{"postedBalance", "heldUnits", "availableUnits", "revision"} {
		if after[key] != before[key] {
			t.Fatal("rejected seventeenth acceptance changed wallet/hold", key, before, after)
		}
	}
	var accepted, aborted, dispatches, messages int
	if e := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_interaction.turns WHERE instance_id=$1 AND branch_id=$2),(SELECT count(*) FROM dreamecho_interaction.abort_decision_receipts WHERE instance_id=$1 AND branch_id=$2),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1 AND branch_id=$2),(SELECT count(*) FROM dreamecho_memory.sources WHERE instance_id=$1 AND branch_id=$2 AND source_kind='message')`, scope.InstanceID, scope.BranchID).Scan(&accepted, &aborted, &dispatches, &messages); e != nil || accepted != 16 || aborted != 16 || dispatches != 0 || messages != 16 {
		t.Fatal("budget ignored real accepted originals or leaked a rejected effect", accepted, aborted, dispatches, messages, e)
	}
}

func TestPrivatePlaytestHTTPDatabaseTurnGuardSurvivesLostApplicationCounter(t *testing.T) {
	p := privatePlaytestSixteenCanceledTurns(t)
	f := p.fixture
	scope := p.location.Scope
	before := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/wallets/current", "", ""), 200)
	f.storeFault.forgetTurnCount = true
	action := map[string]any{"branchId": scope.BranchID, "intent": map[string]any{"type": "say", "text": "Database must bound real accepted turns despite a lost application counter."}, "expectedWorldRevision": 0}
	quote := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "private_playtest_database_budget_quote_17"), 201)
	command := map[string]any{"clientMessageId": f.author.id("clientmsg", "database-budget-17"), "locale": "en-US", "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": action["intent"]}
	denied := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+scope.BranchID+"/turns", string(privatePlaytestJSON(t, command)), "private_playtest_database_budget_turn_17"), 409)
	if denied["errorCode"] != "DREAMECHO_PRIVATE_PLAYTEST_LIMIT" {
		t.Fatal("database guard did not map to bounded turn-limit result", denied)
	}
	details := denied["details"].(map[string]any)
	if details["limit"] != "accepted_turns" || details["maximum"] != float64(16) {
		t.Fatal("database guard lost actual fixed budget identity", details)
	}
	after := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/wallets/current", "", ""), 200)
	for _, key := range []string{"postedBalance", "availableUnits", "heldUnits", "revision"} {
		if before[key] != after[key] {
			t.Fatal("failed database admission left a wallet effect", key, before, after)
		}
	}
	var turns, messages, jobs int
	if e := f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_interaction.turns WHERE instance_id=$1 AND branch_id=$2),(SELECT count(*) FROM dreamecho_memory.sources WHERE instance_id=$1 AND branch_id=$2 AND source_kind='message'),(SELECT count(*) FROM dreamecho_operations.jobs WHERE instance_id=$1 AND branch_id=$2)`, scope.InstanceID, scope.BranchID).Scan(&turns, &messages, &jobs); e != nil || turns != 16 || messages != 16 || jobs != 16 {
		t.Fatal("database rejection left a turn, source, or job", turns, messages, jobs, e)
	}
}
