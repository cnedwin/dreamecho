//go:build integration

package postgres_test

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const twoScenePolicy = "dreamecho.private_playtest.public_projection.v4"

func newTwoPublicSceneHTTP(t *testing.T, configure ...func(*core.Config)) *authoredChoiceHTTP {
	return newTwoPublicSceneHTTPWithPolicy(t, twoScenePolicy, configure...)
}

func newTwoPublicSceneHTTPWithPolicy(t *testing.T, policy string, configure ...func(*core.Config)) *authoredChoiceHTTP {
	t.Helper()
	f := newPrivatePlaytestHTTP(t, configure...)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/policies/PrivateAuthoredChoiceGoldenCorpus.json"))
	if e != nil {
		t.Fatal(e)
	}
	var corpus struct{ AuthorCreateRequest map[string]any }
	if json.Unmarshal(raw, &corpus) != nil {
		t.Fatal("golden")
	}
	d := corpus.AuthorCreateRequest["definition"].(map[string]any)
	first := d["scenes"].([]any)[0].(map[string]any)
	choice := first["authoredChoices"].([]any)[0].(map[string]any)
	options := choice["options"].([]any)
	next := f.author.id("scene", "next_public_scene")
	targets := []any{}
	effects := []any{}
	for n, o := range options {
		option := o.(map[string]any)["optionId"]
		targets = append(targets, map[string]any{"optionId": option, "targetSceneId": next})
		delta := 0
		if n == 0 {
			delta = 5
		}
		effects = append(effects, map[string]any{"optionId": option, "delta": delta})
	}
	first["authoredChoiceConsequences"] = []any{map[string]any{"schemaVersion": "1", "decisionPointId": choice["decisionPointId"], "characterId": first["characterIds"].([]any)[0], "metric": "trust", "initialValue": 50, "minimum": 0, "maximum": 100, "optionEffects": effects}}
	first["authoredSceneTransitions"] = []any{map[string]any{"schemaVersion": "1", "decisionPointId": choice["decisionPointId"], "optionTargets": targets}}
	d["entrySceneId"] = first["sceneId"]
	d["scenes"] = []any{first, map[string]any{"sceneId": next, "title": "The garden at dawn", "characterIds": first["characterIds"], "decisionPoints": []any{}}}
	if policy == recentV5Policy {
		d["worldAuthoring"] = map[string]any{"schemaVersion": "1", "source": nil, "background": "A public place.", "playerIdentity": "A visitor.", "rules": "Do not infer real account facts.", "opening": map[string]any{"narration": "At the beginning.", "lines": []any{}, "suggestions": []any{}}, "statusItems": []any{}, "locationDetails": []any{}, "mediaDeclarations": []any{}}
	} else if policy != twoScenePolicy {
		t.Fatal("unsupported two-scene fixture policy")
	}
	f.draftBody = privatePlaytestJSON(t, corpus.AuthorCreateRequest)
	draft := f.draft(t)
	grant := f.grant(t, draft, "two_public_scene_grant_01")
	var request map[string]any
	json.Unmarshal(f.launchBody(t), &request)
	request["locale"] = corpus.AuthorCreateRequest["locale"]
	caps := request["clientCapabilities"].(map[string]any)
	caps["locale"] = request["locale"]
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy}
	if policy == recentV5Policy {
		caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy, twoScenePolicy, recentV5Policy}
	}
	return &authoredChoiceHTTP{f: f, draft: draft, grant: grant, request: request, template: choice}
}
func twoSceneTurn(t *testing.T, a *authoredChoiceHTTP, intent map[string]any, revision int, label string) *privatePlaytestHTTPTurn {
	return twoSceneTurnWithPolicy(t, a, twoScenePolicy, intent, revision, label)
}

func twoSceneTurnWithPolicy(t *testing.T, a *authoredChoiceHTTP, policy string, intent map[string]any, revision int, label string) *privatePlaytestHTTPTurn {
	t.Helper()
	action := map[string]any{"branchId": a.scope.BranchID, "intent": intent, "expectedWorldRevision": revision, "privatePlaytestCompilerPolicy": policy}
	quote := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "two_scene_quote_"+label), 201)
	cmd := map[string]any{"clientMessageId": a.f.author.id("clientmsg", label), "locale": a.request["locale"], "expectedWorldRevision": revision, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": intent, "privatePlaytestCompilerPolicy": policy}
	a.lastCommand, a.lastKey = privatePlaytestJSON(t, cmd), "two_scene_turn_"+label
	accepted := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(a.lastCommand), a.lastKey), 202)
	ctx := core.WithSubject(context.Background(), a.f.playerSubject, "PLAYER")
	loc, e := a.f.coordinator.Locate(ctx, a.f.playerScope, accepted["runId"].(string))
	if e != nil {
		t.Fatal(e)
	}
	return &privatePlaytestHTTPTurn{fixture: a.f, grant: a.grant, launch: a.launch, accepted: accepted, location: loc, ctx: ctx}
}
func twoSceneEntry(t *testing.T, a *authoredChoiceHTTP, scene, presentation string, revision int) map[string]any {
	t.Helper()
	r := a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", "")
	v := privatePlaytestHTTPValue(t, r, 200)
	state, ok := v["publicSceneState"].(map[string]any)
	if !ok || state["sceneId"] != scene || state["presentationSceneId"] != presentation || state["worldRevision"] != float64(revision) || a.f.validator.Validate("#/$defs/WorldEntryView", r.Body.Bytes()) != nil {
		t.Fatal("actual current/historical public scene not bound", v)
	}
	return v
}
func TestCorePrivateTwoScenesChoiceCommitsThenContinuesInActualNextScene(t *testing.T) {
	a := newTwoPublicSceneHTTP(t)
	a.launchWorld(t)
	a.seed(t)
	initial := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", ""), 200)
	p := initial["projection"].(map[string]any)
	entry := p["scene"].(map[string]any)["sceneId"].(string)
	next := p["nextScene"].(map[string]any)["sceneId"].(string)
	twoSceneEntry(t, a, entry, entry, 0)
	ingress := initial["binding"].(map[string]any)["ingress"].(map[string]any)["sourceId"]
	var initialAcquisitions int
	if err := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_memory.acquisitions WHERE instance_id=$1 AND source_id=$2`, a.scope.InstanceID, ingress).Scan(&initialAcquisitions); err != nil || initialAcquisitions != 4 {
		t.Fatal("whole public ingress must retain its exact existing authorization", initialAcquisitions, err)
	}
	option := a.template["options"].([]any)[0].(map[string]any)["optionId"]
	turn := twoSceneTurn(t, a, map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": option}, 0, "choose_01")
	a.run(t, turn)
	twoSceneEntry(t, a, next, entry, 1)
	replay := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(a.lastCommand), a.lastKey), 202)
	if replay["runId"] != turn.accepted["runId"] {
		t.Fatal("original replay created successor")
	}
	twoSceneEntry(t, a, next, entry, 1)
	following := twoSceneTurn(t, a, map[string]any{"type": "say", "text": "Continue in the public garden"}, 1, "continue_01")
	a.run(t, following)
	twoSceneEntry(t, a, next, next, 2)
	var current, pres string
	var moves, effects, chosen, settlements int
	var trust, metricRevision int
	e := a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT scene_id FROM dreamecho_world.runtime_scenes WHERE instance_id=$1),(SELECT last_presentation_scene_id FROM dreamecho_world.runtime_scenes WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.public_scene_transitions WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.relationship_effects WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.event_actions WHERE instance_id=$1 AND action_kind='chose'),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1),(SELECT value FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1),(SELECT revision FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&current, &pres, &moves, &effects, &chosen, &settlements, &trust, &metricRevision)
	if e != nil || current != next || pres != next || moves != 1 || effects != 1 || chosen != 1 || settlements != 2 || trust != 55 || metricRevision != 1 {
		t.Fatal("two-scene same-TxB closure", current, pres, moves, effects, chosen, settlements, trust, metricRevision, e)
	}
	t.Run("source_bound_current_scene_cannot_be_reset", func(t *testing.T) {
		k, e := a.f.bootstrap.Within(context.Background(), platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			_, e := tx.Exec(ctx, `UPDATE dreamecho_world.runtime_scenes SET scene_id=$1`, entry)
			return e
		})
		var pe *pgconn.PgError
		if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
			t.Fatal("raw reset committed", k, e)
		}
	})
	twoSceneEntry(t, a, next, next, 2)
	var finalAcquisitions, nonInitial int
	if err := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*),count(*)FILTER(WHERE acquisition_kind<>'INITIAL')FROM dreamecho_memory.acquisitions WHERE instance_id=$1 AND source_id=$2`, a.scope.InstanceID, ingress).Scan(&finalAcquisitions, &nonInitial); err != nil || finalAcquisitions != initialAcquisitions || nonInitial != 0 {
		t.Fatal("static destination catalog became a new arrival acquisition", initialAcquisitions, finalAcquisitions, nonInitial, err)
	}
}

func TestCorePrivateTwoScenesCapabilitiesAckAndConsumedChoiceFailBeforeAnotherReservation(t *testing.T) {
	a := newTwoPublicSceneHTTP(t)
	t.Run("missing_v4_capability_no_world", func(t *testing.T) {
		var req map[string]any
		json.Unmarshal(privatePlaytestJSON(t, a.request), &req)
		req["clientCapabilities"].(map[string]any)["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2, publicConsequencePolicy}
		response := a.f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(a.grant)+"/world-instances", string(privatePlaytestJSON(t, req)), "two_scene_missing_v4_cap_01")
		if response.Code != 422 {
			t.Fatal("V4 inferred without explicit capability", response.Code, response.Body.String())
		}
		var n int
		if err := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_world.instance_entry_bindings WHERE grant_id=$1`, privatePlaytestGrantID(a.grant)).Scan(&n); err != nil || n != 0 {
			t.Fatal("unsupported client wrote world", n, err)
		}
	})
	a.launchWorld(t)
	a.seed(t)
	t.Run("old_policy_ack_no_hold", func(t *testing.T) {
		for n, policy := range []string{"", choicePolicyV2, publicConsequencePolicy} {
			action := map[string]any{"branchId": a.scope.BranchID, "intent": map[string]any{"type": "say", "text": "No implicit V4 support"}, "expectedWorldRevision": 0}
			if policy != "" {
				action["privatePlaytestCompilerPolicy"] = policy
			}
			response := a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "two_scene_wrong_ack_0"+string(rune('1'+n)))
			if response.Code != 422 {
				t.Fatal("old or omitted ACK admitted V4", policy, response.Code, response.Body.String())
			}
		}
		a.assertNoFreshEffects(t, 0, 0)
	})
	intent := map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": a.template["options"].([]any)[0].(map[string]any)["optionId"]}
	turn := twoSceneTurn(t, a, intent, 0, "negative_choose_01")
	a.run(t, turn)
	t.Run("consumed_choice_new_key_no_quote_no_hold", func(t *testing.T) {
		action := map[string]any{"branchId": a.scope.BranchID, "intent": intent, "expectedWorldRevision": 1, "privatePlaytestCompilerPolicy": twoScenePolicy}
		response := a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "two_scene_rechoose_new_01")
		if response.Code != 409 {
			t.Fatal("consumed choice did not require current refresh", response.Code, response.Body.String())
		}
		var reservations, settlements, moves int
		var held string
		err := a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*)FROM dreamecho_commerce.reservations WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.public_scene_transitions WHERE instance_id=$1),(SELECT coalesce(sum(held_units),0)::text FROM dreamecho_commerce.reservations WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&reservations, &settlements, &moves, &held)
		if err != nil || reservations != 1 || settlements != 1 || moves != 1 || held != "0" {
			t.Fatal("duplicate choice changed funds or scene", reservations, settlements, moves, held, err)
		}
	})
}

func TestPrivateTwoScenesActualTCPCommitReplyLossRecoversTheSingleTransition(t *testing.T) {
	a := newTwoPublicSceneHTTP(t)
	a.launchWorld(t)
	a.seed(t)
	intent := map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": a.template["options"].([]any)[0].(map[string]any)["optionId"]}
	turn := twoSceneTurn(t, a, intent, 0, "actual_tcp_scene_01")
	proxy, dropped := privateChoiceActualTCPManager(t, a)
	service, ctx, switcher := privateChoiceTCPService(t, a, proxy, turn.location.Identity.TurnID)
	fixture := *a.f
	fixture.coordinator = service
	uncertain := *turn
	uncertain.fixture, uncertain.ctx = &fixture, ctx
	runtime := &privatePlaytestCountingRuntime{inner: realPythonRuntime(t, a.f.validator)}
	result, err := uncertain.engine(t, runtime).Process(ctx, turn.location.Scope, core.Identity(turn.location.Identity))
	if err == nil || result.Knowledge != core.Reconciling || result.Snapshot.Receipt != nil || result.Permit != nil {
		t.Fatal("actual uncertain scene TxB leaked a known result/body", result, err)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual server COMMIT frame was not discarded")
	}
	if !switcher.used.Load() || switcher.proxyCalls.Load() != 1 || switcher.successors.Load() != 0 || switcher.backendPID == 0 || !switcher.callbackCommitted || runtime.calls != 2 {
		t.Fatal("unexpected successor or missing actual prepared positive TxB")
	}
	before := privateChoiceTCPFacts(t, a, turn.location.Identity.TurnID)
	var facts map[string]any
	if json.Unmarshal([]byte(before), &facts) != nil || facts["resolved"] != true || facts["receipts"] != float64(1) || facts["settlements"] != float64(1) || facts["captured"] != "1" || facts["released"] != "0" {
		t.Fatal("one positive settlement was not durably closed", before)
	}
	var recovery *privateChoiceTCPReadTrace
	fresh, freshctx := choiceRestartedService(t, a, func(inner ports.UnitOfWork) ports.UnitOfWork {
		recovery = &privateChoiceTCPReadTrace{inner: inner}
		return recovery
	})
	original, err := fresh.InspectOriginalCommit(freshctx, turn.location.Scope, core.Identity(turn.location.Identity))
	if err != nil || original.Knowledge != core.Committed || original.Snapshot.Receipt == nil || original.Snapshot.Receipt.WorldRevisionAfter != 1 || original.Snapshot.CapturedUnits != 1 || original.Snapshot.HeldUnits != 0 || original.Snapshot.ReleasedUnits != 0 || recovery.calls != 1 {
		t.Fatal("readonly original did not recover the single scene commit", original, err)
	}
	if privateChoiceTCPFacts(t, a, turn.location.Identity.TurnID) != before || runtime.calls != 2 || switcher.successors.Load() != 0 {
		t.Fatal("recovery repurchased or changed terminal facts")
	}
	entry := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", ""), 200)
	p := entry["projection"].(map[string]any)
	twoSceneEntry(t, a, p["nextScene"].(map[string]any)["sceneId"].(string), p["scene"].(map[string]any)["sceneId"].(string), 1)
	var moves, trust int
	if err = a.f.author.pool.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_world.public_scene_transitions WHERE instance_id=$1),(SELECT value FROM dreamecho_world.runtime_relationship_metrics WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&moves, &trust); err != nil || moves != 1 || trust != 55 {
		t.Fatal("unknown read lost/repeated scene or trust consequence", moves, trust, err)
	}
}
