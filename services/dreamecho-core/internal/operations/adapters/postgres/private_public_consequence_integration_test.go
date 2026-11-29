//go:build integration

package postgres_test

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"os"
	"path/filepath"
	"testing"
)

const publicConsequencePolicy = "dreamecho.private_playtest.public_projection.v3"

func newPublicConsequenceHTTP(t *testing.T) *authoredChoiceHTTP {
	t.Helper()
	f := newPrivatePlaytestHTTP(t)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/policies/PrivateAuthoredChoiceGoldenCorpus.json"))
	if e != nil {
		t.Fatal(e)
	}
	var corpus struct{ AuthorCreateRequest map[string]any }
	if json.Unmarshal(raw, &corpus) != nil {
		t.Fatal("golden")
	}
	def := corpus.AuthorCreateRequest["definition"].(map[string]any)
	scene := def["scenes"].([]any)[0].(map[string]any)
	choice := scene["authoredChoices"].([]any)[0].(map[string]any)
	options := choice["options"].([]any)
	scene["authoredChoiceConsequences"] = []any{map[string]any{"schemaVersion": "1", "decisionPointId": choice["decisionPointId"], "characterId": scene["characterIds"].([]any)[0], "metric": "trust", "initialValue": 50, "minimum": 0, "maximum": 100, "optionEffects": []any{map[string]any{"optionId": options[0].(map[string]any)["optionId"], "delta": 5}, map[string]any{"optionId": options[1].(map[string]any)["optionId"], "delta": -10}}}}
	f.draftBody = privatePlaytestJSON(t, corpus.AuthorCreateRequest)
	draft := f.draft(t)
	grant := f.grant(t, draft, "public_consequence_grant_01")
	var request map[string]any
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("caps")
	}
	request["locale"] = corpus.AuthorCreateRequest["locale"]
	caps := request["clientCapabilities"].(map[string]any)
	caps["locale"] = request["locale"]
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy}
	return &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request, template: choice}
}
func publicConsequenceTurn(t *testing.T, a *authoredChoiceHTTP, intent map[string]any, revision int, label string) *privatePlaytestHTTPTurn {
	t.Helper()
	action := map[string]any{"branchId": a.scope.BranchID, "intent": intent, "expectedWorldRevision": revision, "privatePlaytestCompilerPolicy": publicConsequencePolicy}
	quote := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "public_consequence_quote_"+label), 201)
	command := map[string]any{"clientMessageId": a.f.author.id("clientmsg", label), "locale": a.request["locale"], "expectedWorldRevision": revision, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": intent, "privatePlaytestCompilerPolicy": publicConsequencePolicy}
	a.lastCommand, a.lastKey = privatePlaytestJSON(t, command), "public_consequence_turn_"+label
	accepted := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(a.lastCommand), a.lastKey), 202)
	ctx := core.WithSubject(context.Background(), a.f.playerSubject, "PLAYER")
	loc, e := a.f.coordinator.Locate(ctx, a.f.playerScope, accepted["runId"].(string))
	if e != nil {
		t.Fatal(e)
	}
	return &privatePlaytestHTTPTurn{fixture: a.f, grant: a.grant, launch: a.launch, accepted: accepted, location: loc, ctx: ctx}
}
func publicConsequenceEntry(t *testing.T, a *authoredChoiceHTTP, want float64, resolved bool) {
	t.Helper()
	raw := a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", "")
	entry := privatePlaytestHTTPValue(t, raw, 200)
	v, ok := entry["publicChoiceState"].(map[string]any)
	if !ok || v["value"] != want || v["resolved"] != resolved || v["decisionPointId"] != a.template["decisionPointId"] || a.f.validator.Validate("#/$defs/WorldEntryView", raw.Body.Bytes()) != nil {
		t.Fatal("current authorized source-bound public state missing/wrong", entry)
	}
}
func TestCorePrivatePublicChoiceConsequenceClosesSourceRuleEffectAndOriginal(t *testing.T) {
	a := newPublicConsequenceHTTP(t)
	descriptor := a.f.player.call("GET", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(a.grant), "", "")
	privatePlaytestHTTPValue(t, descriptor, 200)
	if a.f.validator.Validate("#/$defs/PrivatePlaytestDescriptor", descriptor.Body.Bytes()) != nil {
		t.Fatal("V3 current descriptor violates canonical contract")
	}
	t.Run("missing_v3_capability_no_world", func(t *testing.T) {
		var request map[string]any
		json.Unmarshal(privatePlaytestJSON(t, a.request), &request)
		request["clientCapabilities"].(map[string]any)["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2}
		response := a.f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(a.grant)+"/world-instances", string(privatePlaytestJSON(t, request)), "public_consequence_missing_capability_01")
		if response.Code != 422 {
			t.Fatal("unsupported client did not fail closed", response.Code, response.Body.String())
		}
		var n int
		if e := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_world.instance_entry_bindings WHERE grant_id=$1`, privatePlaytestGrantID(a.grant)).Scan(&n); e != nil || n != 0 {
			t.Fatal("unsupported capability wrote world", n, e)
		}
	})
	a.launchWorld(t)
	a.seed(t)
	publicConsequenceEntry(t, a, 50, false)
	t.Run("wrong_policy_ack_before_money", func(t *testing.T) {
		action := map[string]any{"branchId": a.scope.BranchID, "intent": map[string]any{"type": "say", "text": "wrong acknowledged policy"}, "expectedWorldRevision": 0, "privatePlaytestCompilerPolicy": choicePolicyV2}
		response := a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "public_consequence_wrong_ack_01")
		if response.Code != 422 {
			t.Fatal("V2 claim accepted for V3", response.Code, response.Body.String())
		}
		a.assertNoFreshEffects(t, 0, 0)
	})
	option := a.template["options"].([]any)[0].(map[string]any)
	intent := map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": option["optionId"]}
	turn := publicConsequenceTurn(t, a, intent, 0, "choose_01")
	a.run(t, turn)
	publicConsequenceEntry(t, a, 55, true)
	replay := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(a.lastCommand), a.lastKey), 202)
	if replay["runId"] != turn.accepted["runId"] {
		t.Fatal("exact original changed")
	}
	publicConsequenceEntry(t, a, 55, true)
	var value, revision, rules, effects, chosen, captures int
	e := a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT value FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1),(SELECT revision FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.runtime_rules WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.relationship_effects WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.event_actions WHERE instance_id=$1 AND action_kind='chose'),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&value, &revision, &rules, &effects, &chosen, &captures)
	if e != nil || value != 55 || revision != 1 || rules != 2 || effects != 1 || chosen != 1 || captures != 1 {
		t.Fatal("one TxB numeric/choice/receipt/money closure", value, revision, rules, effects, chosen, captures, e)
	}
	for _, mutation := range []string{"reset_metric", "edit_rule", "fake_effect"} {
		t.Run(mutation, func(t *testing.T) {
			k, e := a.f.bootstrap.Within(context.Background(), platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}, func(ctx context.Context) error {
				tx, _ := platform.Session(ctx)
				sql := `UPDATE dreamecho_world.runtime_relationship_metrics SET value=50,revision=0,rule_event_id=NULL`
				if mutation == "edit_rule" {
					sql = `UPDATE dreamecho_world.runtime_rules SET delta=9`
				}
				if mutation == "fake_effect" {
					sql = `UPDATE dreamecho_world.runtime_relationship_metrics SET value=99,revision=2`
				}
				_, err := tx.Exec(ctx, sql)
				return err
			})
			var pe *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pe) || (pe.Code != "23514" && pe.Code != "42501") {
				t.Fatal("raw source-bound public fact mutation accepted", mutation, k, e)
			}
		})
	}
	publicConsequenceEntry(t, a, 55, true)
}
