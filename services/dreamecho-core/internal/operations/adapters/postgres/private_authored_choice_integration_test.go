//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

const choicePolicyV2 = "dreamecho.private_playtest.public_projection.v2"

type authoredChoiceHTTP struct {
	f             *privatePlaytestHTTPFixture
	grant, launch map[string]any
	draft         map[string]any
	request       map[string]any
	template      map[string]any
	scope         core.Scope
	lastCommand   []byte
	lastKey       string
}

func newAuthoredChoiceHTTP(t *testing.T) *authoredChoiceHTTP {
	t.Helper()
	f := newPrivatePlaytestHTTP(t)
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "policies", "PrivateAuthoredChoiceGoldenCorpus.json"))
	if e != nil {
		t.Fatal(e)
	}
	var corpus struct {
		AuthorCreateRequest  json.RawMessage
		ExpectedProjectionV2 map[string]any
	}
	if json.Unmarshal(raw, &corpus) != nil {
		t.Fatal("independent actual authored-choice source golden")
	}
	f.draftBody = append([]byte(nil), corpus.AuthorCreateRequest...)
	draft := f.draft(t)
	grant := f.grant(t, draft, "authored_choice_actual_grant_01")
	var request map[string]any
	if json.Unmarshal(f.launchBody(t), &request) != nil {
		t.Fatal("actual client capability fixture")
	}
	var author map[string]any
	_ = json.Unmarshal(corpus.AuthorCreateRequest, &author)
	request["locale"] = author["locale"]
	caps := request["clientCapabilities"].(map[string]any)
	caps["locale"] = request["locale"]
	caps["inputModes"] = []string{"text", "choice"}
	caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture", "interaction"}
	caps["supportedPrivatePlaytestPolicies"] = []string{"dreamecho.private_playtest.public_projection.v1", choicePolicyV2}
	template := corpus.ExpectedProjectionV2["scene"].(map[string]any)["authoredChoices"].([]any)[0].(map[string]any)
	return &authoredChoiceHTTP{f: f, grant: grant, draft: draft, request: request, template: template}
}

func (a *authoredChoiceHTTP) launchWorld(t *testing.T) {
	a.launchWorldKey(t, "authored_choice_actual_launch_01")
}

func (a *authoredChoiceHTTP) launchWorldKey(t *testing.T, key string) {
	t.Helper()
	a.launch = privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(a.grant)+"/world-instances", string(privatePlaytestJSON(t, a.request)), key), 201)
	instance := a.launch["receipt"].(map[string]any)["instance"].(map[string]any)
	a.scope = a.f.playerScope
	a.scope.InstanceID, a.scope.BranchID = instance["instanceId"].(string), instance["rootBranchId"].(string)
}

func (a *authoredChoiceHTTP) seed(t *testing.T) {
	t.Helper()
	k, e := a.f.bootstrap.Within(context.Background(), platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}, func(ctx context.Context) error {
		_, e := a.f.author.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(a.scope), "CREDIT", "authored-choice-actual-test-wallet", 100)
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual fixture wallet seed", k, e)
	}
}

func (a *authoredChoiceHTTP) turn(t *testing.T, intent map[string]any, revision int, label string) *privatePlaytestHTTPTurn {
	t.Helper()
	action := map[string]any{"branchId": a.scope.BranchID, "intent": intent, "expectedWorldRevision": revision, "privatePlaytestCompilerPolicy": choicePolicyV2}
	quote := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "authored_choice_quote_"+label), 201)
	command := map[string]any{"clientMessageId": a.f.author.id("clientmsg", label), "locale": a.request["locale"], "expectedWorldRevision": revision, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": intent, "privatePlaytestCompilerPolicy": choicePolicyV2}
	a.lastCommand, a.lastKey = privatePlaytestJSON(t, command), "authored_choice_turn_"+label
	accepted := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(a.lastCommand), a.lastKey), 202)
	ctx := core.WithSubject(context.Background(), a.f.playerSubject, "PLAYER")
	location, e := a.f.coordinator.Locate(ctx, a.f.playerScope, accepted["runId"].(string))
	if e != nil {
		t.Fatal(e)
	}
	return &privatePlaytestHTTPTurn{fixture: a.f, grant: a.grant, launch: a.launch, accepted: accepted, location: location, ctx: ctx}
}

func (a *authoredChoiceHTTP) run(t *testing.T, p *privatePlaytestHTTPTurn) map[string]any {
	t.Helper()
	result, e := p.engine(t, realPythonRuntime(t, a.f.validator)).Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || result.Knowledge != core.Committed || result.Snapshot.Receipt == nil || result.Snapshot.HeldUnits != 0 || result.Snapshot.CapturedUnits != 1 {
		t.Fatalf("actual V2 fixture dispatch/World/settlement TxB failed: %+v %v", result, e)
	}
	view := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": p.location.Identity.RunID, "clientCapabilities": a.request["clientCapabilities"]})), ""), 200)
	if view["kind"] != "ready" {
		t.Fatal("actual current governed plan unavailable", view)
	}
	return view["plan"].(map[string]any)
}

func (a *authoredChoiceHTTP) assertNoFreshEffects(t *testing.T, quotes, turns int) {
	t.Helper()
	var q, r, tr, dispatches int
	if e := a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*)FROM dreamecho_commerce.action_quotes WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_commerce.reservations WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_interaction.turns WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&q, &r, &tr, &dispatches); e != nil || q != quotes || tr != turns || r != turns || dispatches != 0 {
		t.Fatal("rejection reached quote/reserve/accept/dispatch", q, r, tr, dispatches, e)
	}
}

func (a *authoredChoiceHTTP) rejectBorrowedEvent(t *testing.T, old *privatePlaytestHTTPTurn, option string, consume bool, label string) {
	t.Helper()
	returned := false
	k, e := a.f.bootstrap.Within(context.Background(), platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		id := a.f.author.id("event", label)
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id,event_sequence,event_kind,turn_id,run_id,world_revision)SELECT tenant_id,principal_id,region,instance_id,branch_id,$2,(SELECT max(event_sequence)+1 FROM dreamecho_world.events),'TURN_COMMITTED',turn_id,run_id,world_revision FROM dreamecho_world.events WHERE turn_id=$1`, old.location.Identity.TurnID, id); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO dreamecho_world.event_actions(tenant_id,principal_id,region,instance_id,branch_id,event_id,action_kind,object_id)SELECT tenant_id,principal_id,region,instance_id,branch_id,event_id,'chose',$2 FROM dreamecho_world.events WHERE event_id=$1`, id, option); e != nil {
			return e
		}
		if consume {
			if _, e := tx.Exec(ctx, `UPDATE dreamecho_world.runtime_decisions SET resolved=true`); e != nil {
				return e
			}
		}
		returned = true
		return nil
	})
	var pe *pgconn.PgError
	if !returned || k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
		t.Fatal("a late event cannot borrow old receipt, another option, or an unknown option as choice proof", label, returned, k, e)
	}
}

func TestCorePrivateAuthoredChoiceHTTPCapabilityAndChoicePreflightBeforeMoney(t *testing.T) {
	a := newAuthoredChoiceHTTP(t)
	for _, name := range []string{"missing_policy", "missing_choice", "missing_interaction"} {
		t.Run("creation_"+name, func(t *testing.T) {
			var request map[string]any
			_ = json.Unmarshal(privatePlaytestJSON(t, a.request), &request)
			caps := request["clientCapabilities"].(map[string]any)
			switch name {
			case "missing_policy":
				delete(caps, "supportedPrivatePlaytestPolicies")
			case "missing_choice":
				caps["inputModes"] = []string{"text"}
			case "missing_interaction":
				caps["supportedCueKinds"] = []string{"scene", "dialogue", "expression", "gesture"}
			}
			w := a.f.player.call("POST", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(a.grant)+"/world-instances", string(privatePlaytestJSON(t, request)), "authored_choice_denied_"+name)
			if w.Code != 422 {
				t.Fatalf("unsupported V2 client must reject before World write: %d %s", w.Code, w.Body.String())
			}
			var count int
			if e := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_world.instance_entry_bindings WHERE grant_id=$1`, privatePlaytestGrantID(a.grant)).Scan(&count); e != nil || count != 0 {
				t.Fatal("failed capability admission wrote World", count, e)
			}
		})
	}
	a.launchWorld(t)
	a.seed(t)
	for _, name := range []string{"missing_ack", "forged_decision", "forged_option"} {
		t.Run("quote_"+name, func(t *testing.T) {
			option := a.template["options"].([]any)[0].(map[string]any)["optionId"]
			intent := map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": option}
			action := map[string]any{"branchId": a.scope.BranchID, "intent": intent, "expectedWorldRevision": 0, "privatePlaytestCompilerPolicy": choicePolicyV2}
			body := map[string]any{"action": action}
			switch name {
			case "missing_ack":
				delete(action, "privatePlaytestCompilerPolicy")
			case "forged_decision":
				intent["decisionPointId"] = a.f.author.id("decisionpoint", "forged")
			case "forged_option":
				intent["optionId"] = a.f.author.id("option", "forged")
			}
			w := a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, body)), "authored_choice_denied_quote_"+name)
			if w.Code < 400 || w.Code >= 500 {
				t.Fatalf("invalid V2 fresh quote did not reject before price: %d %s", w.Code, w.Body.String())
			}
			a.assertNoFreshEffects(t, 0, 0)
		})
	}
	intent := map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": a.template["options"].([]any)[0].(map[string]any)["optionId"]}
	action := map[string]any{"branchId": a.scope.BranchID, "intent": intent, "expectedWorldRevision": 0, "privatePlaytestCompilerPolicy": choicePolicyV2}
	quote := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "authored_choice_valid_quote_01"), 201)
	for _, name := range []string{"missing_ack", "forged_option"} {
		t.Run("accept_"+name, func(t *testing.T) {
			var input map[string]any
			_ = json.Unmarshal(privatePlaytestJSON(t, intent), &input)
			body := map[string]any{"clientMessageId": a.f.author.id("clientmsg", name), "locale": a.request["locale"], "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": input, "privatePlaytestCompilerPolicy": choicePolicyV2}
			if name == "missing_ack" {
				delete(body, "privatePlaytestCompilerPolicy")
			} else {
				input["optionId"] = a.f.author.id("option", "forged_accept")
			}
			w := a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(privatePlaytestJSON(t, body)), "authored_choice_denied_turn_"+name)
			if w.Code < 400 || w.Code >= 500 {
				t.Fatalf("invalid V2 fresh accept did not reject: %d %s", w.Code, w.Body.String())
			}
			a.assertNoFreshEffects(t, 1, 0)
		})
	}
}

func TestCorePrivateAuthoredChoiceHTTPIntroChooseAndRefreshKeepOneConsumption(t *testing.T) {
	a := newAuthoredChoiceHTTP(t)
	// The real player SDK reads its current descriptor before creating a world.
	descriptorResponse := a.f.player.call("GET", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(a.grant), "", "")
	descriptor := privatePlaytestHTTPValue(t, descriptorResponse, 200)
	if descriptor["kind"] != "available" || descriptor["grant"].(map[string]any)["version"].(map[string]any)["compilerPolicy"] != choicePolicyV2 || !bytes.Equal(privatePlaytestJSON(t, descriptor["compatibilityRequirements"].(map[string]any)["requiredCueKinds"]), []byte(`["scene","dialogue","expression","gesture","interaction"]`)) || a.f.validator.Validate("#/$defs/PrivatePlaytestDescriptor", descriptorResponse.Body.Bytes()) != nil {
		t.Fatal("actual PLAYER descriptor must admit the saved V2 policy and exact five cue requirements", descriptor)
	}
	legacyBody, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted", "D1DevelopmentStory.json"))
	if e != nil {
		t.Fatal(e)
	}
	legacyDraft := privatePlaytestHTTPValue(t, a.f.author.call("POST", "/api/dreamecho/v1/content-packages", string(privatePlaytestJSON(t, map[string]any{"locale": "en-US", "definition": json.RawMessage(legacyBody)})), "authored_choice_descriptor_v1_source_01"), 201)
	legacyGrant := a.f.grant(t, legacyDraft, "authored_choice_descriptor_v1_grant_01")
	legacyResponse := a.f.player.call("GET", "/api/dreamecho/v1/private-playtests/"+privatePlaytestGrantID(legacyGrant), "", "")
	legacy := privatePlaytestHTTPValue(t, legacyResponse, 200)
	if legacy["kind"] != "available" || legacy["grant"].(map[string]any)["version"].(map[string]any)["compilerPolicy"] != "dreamecho.private_playtest.public_projection.v1" || !bytes.Equal(privatePlaytestJSON(t, legacy["compatibilityRequirements"].(map[string]any)["requiredCueKinds"]), []byte(`["scene","dialogue","expression","gesture"]`)) || a.f.validator.Validate("#/$defs/PrivatePlaytestDescriptor", legacyResponse.Body.Bytes()) != nil {
		t.Fatal("actual historical V1 PLAYER descriptor must retain exact four cue requirements", legacy)
	}
	a.launchWorld(t)
	a.seed(t)
	say := a.turn(t, map[string]any{"type": "say", "text": "Read the actual creator scene."}, 0, "intro_01")
	plan := a.run(t, say)
	entry := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", ""), 200)
	source := entry["ingressSource"].(map[string]any)
	foundSource := false
	for _, value := range plan["sourceManifest"].(map[string]any)["sources"].([]any) {
		ref := value.(map[string]any)
		if ref["sourceId"] == source["sourceId"] && ref["sourceRevision"] == source["sourceRevision"] && ref["contentHash"] == source["contentHash"] {
			foundSource = true
		}
	}
	if !foundSource {
		t.Fatal("runtime labels must be backed by the actual sealed governed ingress source")
	}
	decisions := plan["decisionPoints"].([]any)
	if len(decisions) != 1 {
		t.Fatal("intro must display exactly one runtime choice", decisions)
	}
	d := decisions[0].(map[string]any)
	var expires time.Time
	if e := a.f.author.pool.QueryRow(context.Background(), `SELECT expires_at FROM dreamecho_content.private_playtest_grants WHERE grant_id=$1`, privatePlaytestGrantID(a.grant)).Scan(&expires); e != nil {
		t.Fatal(e)
	}
	actualExpiry, e := time.Parse(time.RFC3339Nano, d["validUntil"].(string))
	if e != nil || !actualExpiry.Equal(expires) || d["decisionPointId"] != a.template["decisionPointId"] || d["expectedWorldRevision"] != float64(1) || d["state"] != "available" {
		t.Fatal("runtime display cannot mint identity/revision/deadline", d, expires, e)
	}
	if !bytes.Equal(privatePlaytestJSON(t, d["options"].([]any)[0].(map[string]any)["label"]), privatePlaytestJSON(t, a.template["options"].([]any)[0].(map[string]any)["label"])) {
		t.Fatal("governed public label was normalized/rewritten")
	}
	for i, value := range d["options"].([]any) {
		option := value.(map[string]any)
		source := a.template["options"].([]any)[i].(map[string]any)
		if option["optionId"] != source["optionId"] || option["label"] != source["label"] || option["intent"].(map[string]any)["decisionPointId"] != d["decisionPointId"] || option["intent"].(map[string]any)["optionId"] != source["optionId"] {
			t.Fatal("runtime options lost exact source array order/labels/typed intent", option, source)
		}
	}
	interactionSequence, lastDialogue := -1, -1
	for _, v := range plan["orderedCues"].([]any) {
		cue := v.(map[string]any)
		if cue["type"] == "interaction" {
			interactionSequence = int(cue["sequence"].(float64))
			if cue["interactionId"] != d["decisionPointId"] {
				t.Fatal("cue identity differs from actual decision")
			}
		}
		if cue["type"] == "dialogue" {
			lastDialogue = int(cue["sequence"].(float64))
		}
	}
	if interactionSequence <= lastDialogue || lastDialogue < 0 {
		t.Fatal("interaction must follow actual intro dialogue", interactionSequence, lastDialogue)
	}
	other := &authoredChoiceHTTP{f: a.f, draft: a.draft, request: a.request, template: a.template, grant: a.f.grant(t, a.draft, "authored_choice_other_grant_01")}
	other.launchWorldKey(t, "authored_choice_other_launch_01")
	otherTurn := other.turn(t, map[string]any{"type": "say", "text": "A separate actual scoped world."}, 0, "other_world_say_01")
	_ = other.run(t, otherTurn)
	kForeign, eForeign := a.f.bootstrap.Within(context.Background(), platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `INSERT INTO dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id,event_sequence,event_kind,turn_id,run_id,world_revision)VALUES($1,$2,$3,$4,$5,$6,2,'TURN_COMMITTED',$7,$8,1)`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID, a.f.author.id("event", "foreign_receipt"), otherTurn.location.Identity.TurnID, otherTurn.location.Identity.RunID)
		return e
	})
	var foreignPE *pgconn.PgError
	if kForeign != platform.KnownNotCommitted || !errors.As(eForeign, &foreignPE) || foreignPE.Code != "23503" {
		t.Fatal("another actually committed world's turn/receipt cannot prove this world's choice", kForeign, eForeign)
	}
	a.rejectBorrowedEvent(t, say, a.f.author.id("option", "unknown"), false, "unknown_option_old_receipt")
	a.rejectBorrowedEvent(t, say, d["options"].([]any)[0].(map[string]any)["optionId"].(string), true, "consume_borrowing_say_receipt")
	choose := a.turn(t, d["options"].([]any)[0].(map[string]any)["intent"].(map[string]any), 1, "choose_01")
	after := a.run(t, choose)
	replayed := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(a.lastCommand), a.lastKey), 202)
	if !bytes.Equal(privatePlaytestJSON(t, replayed), privatePlaytestJSON(t, choose.accepted)) {
		t.Fatal("consumed current choice must not block or recreate an exact accepted original", replayed, choose.accepted)
	}
	if len(after["decisionPoints"].([]any)) != 0 {
		t.Fatal("consumed choice returned as available", after["decisionPoints"])
	}
	for _, v := range after["orderedCues"].([]any) {
		if v.(map[string]any)["type"] == "interaction" {
			t.Fatal("consumed choice interaction reconstructed")
		}
	}
	for i := 0; i < 3; i++ {
		entry := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", ""), 200)
		if entry["worldRevision"] != float64(2) {
			t.Fatal("refresh mutated world revision", entry)
		}
	}
	var resolved bool
	var decisionsCount, optionsCount, bindings, chosen, settlements int
	if e = a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT resolved FROM dreamecho_world.runtime_decisions WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.runtime_decisions WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.runtime_options WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.private_playtest_choice_bindings WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.event_actions WHERE instance_id=$1 AND action_kind='chose'),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&resolved, &decisionsCount, &optionsCount, &bindings, &chosen, &settlements); e != nil || !resolved || decisionsCount != 1 || optionsCount != 2 || bindings != 1 || chosen != 1 || settlements != 2 {
		t.Fatal("actual choose TxB/refresh did not retain sole consumption fact", resolved, decisionsCount, optionsCount, bindings, chosen, settlements, e)
	}
	stale := map[string]any{"action": map[string]any{"branchId": a.scope.BranchID, "intent": d["options"].([]any)[0].(map[string]any)["intent"], "expectedWorldRevision": 2, "privatePlaytestCompilerPolicy": choicePolicyV2}}
	w := a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, stale)), "authored_choice_consumed_quote_01")
	if w.Code < 400 || w.Code >= 500 {
		t.Fatalf("resolved choice fresh quote allowed: %d %s", w.Code, w.Body.String())
	}
	a.rejectBorrowedEvent(t, choose, d["options"].([]any)[0].(map[string]any)["optionId"].(string), false, "duplicate_late_chose_event")
	a.rejectBorrowedEvent(t, choose, d["options"].([]any)[1].(map[string]any)["optionId"].(string), false, "other_option_late_chose_event")
	k, e := a.f.bootstrap.Within(context.Background(), platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID}, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_world.runtime_decisions SET resolved=false`)
		return e
	})
	var pe *pgconn.PgError
	if k != platform.KnownNotCommitted || !errors.As(e, &pe) || pe.Code != "23514" {
		t.Fatal("refresh/replay/raw writes cannot reset consumption", k, e)
	}
}

func TestCorePrivateAuthoredChoiceHTTPDirectChooseBeforeIntroUsesExistingTxB(t *testing.T) {
	a := newAuthoredChoiceHTTP(t)
	a.launchWorld(t)
	a.seed(t)
	intent := map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": a.template["options"].([]any)[1].(map[string]any)["optionId"]}
	p := a.turn(t, intent, 0, "direct_choose_01")
	a.positiveCommitUnknownAndRestart(t, p)
	var events, chosen, receipts, settlements int
	var resolved bool
	if e := a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*)FROM dreamecho_world.events WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_world.event_actions WHERE instance_id=$1 AND action_kind='chose'),(SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1),(SELECT resolved FROM dreamecho_world.runtime_decisions WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&events, &chosen, &receipts, &settlements, &resolved); e != nil || events != 1 || chosen != 1 || receipts != 1 || settlements != 1 || !resolved {
		t.Fatal("direct choose must retain actual original TxB financial/World closure", events, chosen, receipts, settlements, resolved, e)
	}
	t.Run("two_clients_same_key", func(t *testing.T) { a.twoClientChoiceRace(t, true) })
	t.Run("two_clients_different_keys", func(t *testing.T) { a.twoClientChoiceRace(t, false) })
}
