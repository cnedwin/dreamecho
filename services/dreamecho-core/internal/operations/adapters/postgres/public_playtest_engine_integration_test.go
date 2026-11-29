//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
)

type privatePlaytestHTTPTurn struct {
	fixture                        *privatePlaytestHTTPFixture
	grant, launch, entry, accepted map[string]any
	location                       core.Location
	ctx                            context.Context
}

func newPrivatePlaytestHTTPTurn(t *testing.T) *privatePlaytestHTTPTurn {
	t.Helper()
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grant := f.grant(t, draft, "private_playtest_http_grant_01")
	launch := f.launch(t, privatePlaytestGrantID(grant), "private_playtest_http_launch_01")
	return privatePlaytestHTTPTurnFromLaunch(t, f, grant, launch)
}
func privatePlaytestHTTPTurnFromLaunch(t *testing.T, f *privatePlaytestHTTPFixture, grant, launch map[string]any) *privatePlaytestHTTPTurn {
	t.Helper()
	receipt := launch["receipt"].(map[string]any)
	instance := receipt["instance"].(map[string]any)
	scope := f.playerScope
	scope.InstanceID = instance["instanceId"].(string)
	scope.BranchID = instance["rootBranchId"].(string)
	k, e := f.bootstrap.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}, func(ctx context.Context) error {
		_, e := f.author.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(scope), "CREDIT", "private-playtest-test-wallet", 100)
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual test wallet seed", k, e)
	}
	entry := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+scope.InstanceID+"/entry-view", "", ""), 200)
	action := map[string]any{"branchId": scope.BranchID, "intent": map[string]any{"type": "say", "text": "A true independent PLAYER turn."}, "expectedWorldRevision": 0}
	quote := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "private_playtest_http_turn_quote_01"), 201)
	var quoteTenant, quotePrincipal, quoteRegion, quoteInstance, quoteBranch string
	if e := f.author.pool.QueryRow(context.Background(), `SELECT tenant_id,principal_id,region,instance_id,branch_id FROM dreamecho_commerce.action_quotes WHERE quote_id=$1`, quote["quoteId"]).Scan(&quoteTenant, &quotePrincipal, &quoteRegion, &quoteInstance, &quoteBranch); e != nil {
		t.Fatal("HTTP quote did not commit actual quoted row", e)
	}
	if quoteTenant != scope.TenantID || quotePrincipal != scope.PrincipalID || quoteRegion != scope.Region || quoteInstance != scope.InstanceID || quoteBranch != scope.BranchID {
		t.Fatal("HTTP quote escaped actual launch scope", quoteTenant, quotePrincipal, quoteRegion, quoteInstance, quoteBranch, scope)
	}
	k, e = f.bootstrap.Within(context.Background(), platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region, InstanceID: scope.InstanceID, BranchID: scope.BranchID}, func(ctx context.Context) error {
		wallet, e := f.author.config.Commerce.Wallet(ctx, commerce.Scope(scope), "CREDIT")
		if e != nil {
			return e
		}
		if wallet.Balance != 100 || wallet.Held != 0 {
			t.Fatal("test wallet seed did not establish actual funds", wallet)
		}
		_, e = f.author.config.Commerce.ValidateQuote(ctx, commerce.Scope(scope), quote["quoteId"].(string), commerce.ActionBinding{ActionType: "TURN", TargetID: scope.BranchID, ActionFingerprint: quote["actionFingerprint"].(string)}, "CREDIT", quote["priceVersion"].(string), time.Now())
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal("actual Core login cannot read its quoted wallet/action", k, e)
	}
	command := map[string]any{"clientMessageId": f.author.id("clientmsg", "private-playtest"), "locale": "en-US", "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": action["intent"]}
	accepted := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+scope.BranchID+"/turns", string(privatePlaytestJSON(t, command)), "private_playtest_http_turn_01"), 202)
	ctx := core.WithSubject(context.Background(), f.playerSubject, "PLAYER")
	location, e := f.coordinator.Locate(ctx, f.playerScope, accepted["runId"].(string))
	if e != nil {
		t.Fatal("actual accepted original location", e)
	}
	return &privatePlaytestHTTPTurn{fixture: f, grant: grant, launch: launch, entry: entry, accepted: accepted, location: location, ctx: ctx}
}
func (p *privatePlaytestHTTPTurn) engine(t *testing.T, runtime core.RuntimeInvoker) *core.TurnEngine {
	copy := *p.fixture.author.fixture
	copy.service = p.fixture.coordinator
	return newNativeEngine(t, &copy, runtime, p.fixture.validator)
}
func (p *privatePlaytestHTTPTurn) revoke(t *testing.T) {
	t.Helper()
	f := p.fixture
	r := p.grant["receipt"].(map[string]any)
	privatePlaytestHTTPValue(t, contentRevisionCall(f.author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+privatePlaytestGrantID(p.grant)+"/revocations", []byte(`{"reason":"owner_requested"}`), "private_playtest_http_turn_revoke_01", r["etag"].(string)), 200)
}

func TestPrivatePlaytestHTTPActualFixtureTurnUsesBoundVersionAndOneSettlement(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	runtime := realPythonRuntime(t, f.validator)
	engine := p.engine(t, runtime)
	if p.entry["worldRevision"] != float64(0) || p.entry["outputAudience"].(map[string]any)["audienceRevision"] != float64(0) {
		t.Fatal("initial entry fabricated world progress")
	}
	result, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || result.Knowledge != core.Committed || result.Snapshot.Receipt == nil || result.Snapshot.Receipt.CapturedUnits != 1 || result.Snapshot.HeldUnits != 0 || result.Snapshot.Receipt.WorldRevisionAfter != 1 {
		t.Fatalf("actual private fixture pipeline %+v %v", result, e)
	}
	var launchRequest struct{ ClientCapabilities json.RawMessage }
	_ = json.Unmarshal(f.launchBody(t), &launchRequest)
	view := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": p.location.Identity.RunID, "clientCapabilities": launchRequest.ClientCapabilities})), ""), 200)
	if view["kind"] != "ready" {
		t.Fatal("actual committed private plan was unavailable", view)
	}
	plan := view["plan"].(map[string]any)
	receipt := p.launch["receipt"].(map[string]any)
	instance := receipt["instance"].(map[string]any)
	if plan["contentVersion"] != instance["contentVersion"] || plan["contentVersion"] == digest("forbidden-global-starter-version") {
		t.Fatal("private plan borrowed global starter version")
	}
	kinds := plan["compatibilityRequirements"].(map[string]any)["requiredCueKinds"]
	if string(privatePlaytestJSON(t, kinds)) != `["scene","dialogue","expression","gesture"]` {
		t.Fatal("private plan lost exact loaded four-cue capability policy", kinds)
	}
	ingress := p.entry["ingressSource"].(map[string]any)
	found := false
	for _, value := range plan["sourceManifest"].(map[string]any)["sources"].([]any) {
		ref := value.(map[string]any)
		if ref["sourceId"] == ingress["sourceId"] && ref["sourceRevision"] == ingress["sourceRevision"] && ref["contentHash"] == ingress["contentHash"] {
			found = true
		}
	}
	if !found {
		t.Fatal("committed private plan omitted actual creator ingress root")
	}
	current := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/world-instances/"+p.location.Scope.InstanceID+"/entry-view", "", ""), 200)
	if current["worldRevision"] != float64(1) || current["outputAudience"].(map[string]any)["audienceRevision"] != float64(1) || plan["worldRevision"] != float64(1) {
		t.Fatal("entry/plan did not follow authoritative world revision")
	}
	original := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestOriginalQuery(t, receipt)), ""), 200)
	if string(privatePlaytestJSON(t, original["receipt"])) != string(privatePlaytestJSON(t, receipt)) || original["entryView"].(map[string]any)["worldRevision"] != float64(1) {
		t.Fatal("original receipt was advanced or current entry was reset")
	}
	again, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || again.Snapshot.Receipt == nil || *again.Snapshot.Receipt != *result.Snapshot.Receipt {
		t.Fatal("duplicate engine changed exact original settlement", e)
	}
	var calls, commits, settlements, events int
	if e = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_world.events WHERE turn_id=$1)`, p.location.Identity.TurnID).Scan(&calls, &commits, &settlements, &events); e != nil || calls != 2 || commits != 1 || settlements != 1 || events != 1 {
		t.Fatal("actual fixture turn repeated procurement or commit", calls, commits, settlements, events, e)
	}
	p.revoke(t)
	after := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": p.location.Identity.RunID, "clientCapabilities": launchRequest.ClientCapabilities})), ""), 200)
	if after["kind"] != "unavailable" || after["reason"] != "revoked" {
		t.Fatal("revoked actual committed plan remained public", after)
	}
}

func TestPrivatePlaytestHTTPRevokedAcceptedOriginalClosesKnownUncommittedHold(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	p.revoke(t)
	engine := p.engine(t, realPythonRuntime(t, f.validator))
	result, e := engine.Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e == nil || result.Knowledge != core.Committed || result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.AbortReceipt == nil || result.Snapshot.HeldUnits != 0 || result.Snapshot.ReleasedUnits != 1 || result.Snapshot.CapturedUnits != 0 {
		t.Fatalf("revoked accepted original did not perform known-uncommitted closure %+v %v", result, e)
	}
	var calls int
	if e = f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1`, p.location.Identity.TurnID).Scan(&calls); e != nil || calls != 0 {
		t.Fatal("revoked accepted original purchased work", calls, e)
	}
	run := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/runs/"+p.location.Identity.RunID, "", ""), 200)
	if run["businessOutcome"] != "aborted" || run["result"].(map[string]any)["receipt"].(map[string]any)["heldUnits"] != "0" {
		t.Fatal("actual abort metadata could not be recovered after revocation", run)
	}
}

type privatePlaytestCountingRuntime struct {
	inner core.RuntimeInvoker
	calls int
}

func (r *privatePlaytestCountingRuntime) Execute(ctx context.Context, p *core.DispatchPermit) (core.RuntimeExecution, error) {
	r.calls++
	return r.inner.Execute(ctx, p)
}

func TestPrivatePlaytestHTTPRevokeAfterFirstDurableDispatchStopsSecondActor(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	runtime := &privatePlaytestCountingRuntime{inner: realPythonRuntime(t, f.validator)}
	f.fault.afterSuccessfulDispatch = func() {
		var actual int
		if e := f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_operations.dispatch_authorizations d JOIN dreamecho_operations.dispatch_outcomes o USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id) WHERE d.turn_id=$1 AND d.status='SUCCEEDED' AND o.outcome='SUCCEEDED' AND o.response_hash IS NOT NULL`, p.location.Identity.TurnID).Scan(&actual); e != nil || actual != 1 {
			t.Fatal("scheduled revocation before actual dispatch SUCCESS was committed", actual, e)
		}
		p.revoke(t)
	}
	result, e := p.engine(t, runtime).Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e == nil || result.Knowledge != core.Committed || result.Snapshot.BusinessOutcome != "ABORTED" || result.Snapshot.AbortReceipt == nil || result.Snapshot.HeldUnits != 0 || result.Snapshot.CapturedUnits != 0 || result.Snapshot.ReleasedUnits != 1 {
		t.Fatalf("revocation after real actor reply lost known closure %+v %v", result, e)
	}
	var dispatches, outcomes, receipts int
	if e = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_outcomes WHERE turn_id=$1 AND outcome='SUCCEEDED' AND response_hash IS NOT NULL),(SELECT count(*) FROM dreamecho_commerce.provider_usage_receipts WHERE turn_id=$1)`, p.location.Identity.TurnID).Scan(&dispatches, &outcomes, &receipts); e != nil || dispatches != 1 || outcomes != 1 || receipts != 0 || runtime.calls != 1 {
		t.Fatal("second actor purchased, actual dispatch evidence lost, or provider cost evidence fabricated", dispatches, outcomes, receipts, runtime.calls, e)
	}
}
