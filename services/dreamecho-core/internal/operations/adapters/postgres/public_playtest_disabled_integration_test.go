//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
	content "dreamecho.local/core/internal/content/application/facade"
	development "dreamecho.local/core/internal/identity/adapters/development"
	identityDB "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	cursor "dreamecho.local/core/internal/operations/adapters/cursor"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	transport "dreamecho.local/core/internal/operations/transport/http"
	platform "dreamecho.local/core/platform/postgres"
)

// Recompose the same real Core LOGIN, accounts, tokens and database as a
// resumed host with the private bridge disabled. No business state is replaced.
func privatePlaytestDisabledHTTP(t *testing.T, f *privatePlaytestHTTPFixture) (*httpFixture, *httpFixture, *core.Service, context.Context) {
	t.Helper()
	issuer, e := development.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	ids := identity.NewService(issuer, identityDB.NewMembershipReader())
	guard := composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(f.bootstrap), ids, time.Now)
	policy, e := composition.NewDevelopmentPricePolicy(true)
	if e != nil {
		t.Fatal(e)
	}
	cc := f.author.config
	cc.UnitOfWork, cc.EntryGate, cc.PricePolicy = guard, core.NewDisabledPrivatePlaytestGate(cc.World), policy
	cc.Store, cc.Authority = f.storeFault, f.authorityFault
	service := core.New(cc)
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	storyRaw, e := os.ReadFile(filepath.Join(root, "contracts", "examples", "accepted", "D1DevelopmentStory.json"))
	if e != nil {
		t.Fatal(e)
	}
	admitter := presentation.NewAdmitter(f.validator, time.Now)
	story, e := composition.NewDevelopmentStory(true, storyRaw, f.validator, admitter)
	if e != nil {
		t.Fatal(e)
	}
	cursors, e := cursor.NewCodec([]byte(strings.Repeat("s", 32)), f.validator)
	if e != nil {
		t.Fatal(e)
	}
	application := core.NewPublicCore(core.PublicCoreConfig{UnitOfWork: guard, Identity: ids, World: cc.World, Memory: cc.Memory, Commerce: cc.Commerce, Content: f.content, Coordinator: service, Quotes: core.NewQuoteIssuer(cc.Commerce, policy, time.Now), WorldEntries: story, PresentationAdmitter: admitter, StreamCursors: cursors, Validator: f.validator, WalletCurrency: "CREDIT", PrivatePlaytestEnabled: false, EntryGate: cc.EntryGate})
	schema, e := os.ReadFile(filepath.Join(root, "contracts", "json-schema", "dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	api, e := os.ReadFile(filepath.Join(root, "contracts", "openapi", "public.openapi.json"))
	if e != nil {
		t.Fatal(e)
	}
	handler, e := transport.New(transport.Config{SchemaJSON: schema, OpenAPIJSON: api, Authorizer: composition.NewSessionAuthorizer(f.bootstrap, ids, time.Now), Application: application})
	if e != nil {
		t.Fatal(e)
	}
	player, author := *f.player, *f.author
	player.handler, author.handler = handler, handler
	subject, e := ids.Decode(player.token, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	return &player, &author, service, core.WithSubject(context.Background(), subject, "PLAYER")
}

func privatePlaytestNextAcceptedTurn(t *testing.T, p *privatePlaytestHTTPTurn) (*privatePlaytestHTTPTurn, []byte) {
	t.Helper()
	f := p.fixture
	action := map[string]any{"branchId": p.location.Scope.BranchID, "intent": map[string]any{"type": "say", "text": "A second original accepted before disabling private playtest."}, "expectedWorldRevision": 1}
	quote := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "disabled_bridge_existing_quote_01"), 201)
	command := privatePlaytestJSON(t, map[string]any{"clientMessageId": f.author.id("clientmsg", "disabled-private-original"), "locale": "en-US", "expectedWorldRevision": 1, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": action["intent"]})
	accepted := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.location.Scope.BranchID+"/turns", string(command), "disabled_bridge_existing_turn_01"), 202)
	location, e := f.coordinator.Locate(p.ctx, f.playerScope, accepted["runId"].(string))
	if e != nil {
		t.Fatal(e)
	}
	return &privatePlaytestHTTPTurn{fixture: f, grant: p.grant, launch: p.launch, entry: p.entry, accepted: accepted, location: location, ctx: p.ctx}, command
}

func privatePlaytestAssertDisabledUnavailable(t *testing.T, response *httptest.ResponseRecorder, operation string) {
	t.Helper()
	var problem map[string]any
	if e := json.Unmarshal(response.Body.Bytes(), &problem); e != nil {
		t.Errorf("disabled private %s lacks a bounded known rejection: HTTP=%d body=%s", operation, response.Code, response.Body.String())
		return
	}
	details, ok := problem["details"].(map[string]any)
	if response.Code != 409 || problem["errorCode"] != "DREAMECHO_PRIVATE_PLAYTEST_UNAVAILABLE" || problem["retryable"] != false || !ok || len(details) != 1 || details["reason"] != "private_playtest_unavailable" {
		t.Errorf("disabled private %s became unknown or unbounded instead of known unavailable: HTTP=%d body=%s", operation, response.Code, response.Body.String())
	}
}

func TestPrivatePlaytestHTTPDisabledBridgeDeniesExistingBodyAndDispatchButPreservesOriginals(t *testing.T) {
	p := newPrivatePlaytestHTTPTurn(t)
	f := p.fixture
	committed, e := p.engine(t, realPythonRuntime(t, f.validator)).Process(p.ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || committed.Knowledge != core.Committed || committed.Snapshot.Receipt == nil {
		t.Fatal("actual committed private original required", committed, e)
	}
	oldRun := privatePlaytestHTTPValue(t, f.player.call("GET", "/api/dreamecho/v1/runs/"+p.location.Identity.RunID, "", ""), 200)
	pending, request := privatePlaytestNextAcceptedTurn(t, p)
	dispatch, builder := privatePlaytestRealDispatchCommand(t, pending)
	beforeCommitted := privatePlaytestReadReconciliationState(t, p)
	beforePending := privatePlaytestReadReconciliationState(t, pending)
	off, _, service, offctx := privatePlaytestDisabledHTTP(t, f)
	admission, e := service.AdmitDispatch(offctx, pending.location.Scope, dispatch, builder)
	if admission.Knowledge != core.KnownNotCommitted || admission.Permit != nil || !errors.Is(e, content.ErrPlaytestUnavailable) {
		t.Errorf("disabled bridge admitted a real private dispatch: knowledge=%v permit=%v error=%v", admission.Knowledge, admission.Permit != nil, e)
	}
	run := privatePlaytestHTTPValue(t, off.call("GET", "/api/dreamecho/v1/runs/"+p.location.Identity.RunID, "", ""), 200)
	result := run["result"].(map[string]any)
	if run["status"] != "committed" || result["bodyAvailability"] != "revoked" || !reflect.DeepEqual(result["receipt"], oldRun["result"].(map[string]any)["receipt"]) || !reflect.DeepEqual(run["operation"], oldRun["operation"]) {
		t.Errorf("disabled bridge exposed body or rewrote original metadata: status=%v availability=%v", run["status"], result["bodyAvailability"])
	}
	var launchRequest struct{ ClientCapabilities json.RawMessage }
	_ = json.Unmarshal(f.launchBody(t), &launchRequest)
	view := privatePlaytestHTTPValue(t, off.call("POST", "/api/dreamecho/v1/presentation-read-queries", string(privatePlaytestJSON(t, map[string]any{"runId": p.location.Identity.RunID, "clientCapabilities": launchRequest.ClientCapabilities})), ""), 200)
	if view["kind"] != "unavailable" || view["reason"] != "revoked" {
		t.Errorf("disabled bridge disclosed actual committed private plan: %v", view["kind"])
	}
	server := httptest.NewServer(off.handler)
	defer server.Close()
	stream := openStream(t, server, off, p.location.Identity.RunID, "")
	if stream.StatusCode != 409 {
		t.Errorf("disabled bridge admitted original private SSE: HTTP=%d", stream.StatusCode)
	} else {
		body, _ := io.ReadAll(io.LimitReader(stream.Body, 4096))
		var snapshot map[string]any
		if json.Unmarshal(body, &snapshot) != nil || snapshot["kind"] != "snapshot_required" || snapshot["reason"] != "governance_epoch_changed" {
			t.Errorf("disabled private SSE lacks bodyless current-scope rejection: %s", body)
		}
	}
	_ = stream.Body.Close()
	quoteBody := privatePlaytestJSON(t, map[string]any{"action": map[string]any{"branchId": pending.location.Scope.BranchID, "intent": map[string]any{"type": "say", "text": "Disabling must deny a new quote."}, "expectedWorldRevision": 1}})
	privatePlaytestAssertDisabledUnavailable(t, off.call("POST", "/api/dreamecho/v1/action-quotes", string(quoteBody), "disabled_bridge_new_quote_01"), "quote")
	privatePlaytestAssertDisabledUnavailable(t, off.call("POST", "/api/dreamecho/v1/timeline-branches/"+pending.location.Scope.BranchID+"/turns", string(request), "disabled_bridge_different_turn_01"), "Accept")
	for _, original := range []*privatePlaytestHTTPTurn{p, pending} {
		located, e := service.InspectOriginalCommit(offctx, original.location.Scope, core.Identity(original.location.Identity))
		if e != nil || located.Snapshot.Accepted.Identity != core.Identity(original.location.Identity) {
			t.Errorf("disabled original metadata lost actual identity: %v", e)
		}
		query := privatePlaytestJSON(t, map[string]any{"kind": "operation_id", "operationId": original.accepted["operationId"], "operationType": "turn.create", "targetId": original.location.Scope.BranchID, "payloadHash": original.location.Identity.InputFingerprint})
		recovery := privatePlaytestHTTPValue(t, off.call("POST", "/api/dreamecho/v1/operation-recovery-queries", string(query), ""), 200)
		if recovery["kind"] != "located" || recovery["runId"] != original.location.Identity.RunID || recovery["operation"].(map[string]any)["operationId"] != original.accepted["operationId"] {
			t.Error("disabled original operation recovery changed identity")
		}
	}
	if after := privatePlaytestReadReconciliationState(t, p); !reflect.DeepEqual(after, beforeCommitted) {
		t.Errorf("disabled private body/metadata reads changed committed procurement or wallet: before=%+v after=%+v", beforeCommitted, after)
	}
	if after := privatePlaytestReadReconciliationState(t, pending); !reflect.DeepEqual(after, beforePending) || after.Held != "1" || after.Aborts != 0 || after.Settlements != 0 {
		t.Errorf("disabled dispatch/read refunded, repurchased, or closed pending original: before=%+v after=%+v", beforePending, after)
	}
}

func TestPrivatePlaytestHTTPDisabledBridgeKeepsSevenEndpointsOffAndStarterWorking(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	draft := f.draft(t)
	grant := f.grant(t, draft, "disabled_endpoints_live_grant_01")
	grantID := privatePlaytestGrantID(grant)
	launch := f.launch(t, grantID, "disabled_endpoints_live_launch_01")
	off, author, _, _ := privatePlaytestDisabledHTTP(t, f)
	grantReceipt := grant["receipt"].(map[string]any)
	worldReceipt := launch["receipt"].(map[string]any)
	instance := worldReceipt["instance"].(map[string]any)["instanceId"].(string)
	for _, test := range []struct {
		name, path, body, key string
		caller                *httpFixture
	}{
		{"create_grant", "/api/dreamecho/v1/content-packages/" + draft["packageId"].(string) + "/private-playtest-grants", string(f.grantBody(t, draft)), "disabled_new_grant_01", author},
		{"grant_original", "/api/dreamecho/v1/private-playtest-grant-original-read-queries", string(privatePlaytestOriginalQuery(t, grantReceipt)), "", author},
		{"descriptor", "/api/dreamecho/v1/private-playtests/" + grantID, "", "", off},
		{"launch", "/api/dreamecho/v1/private-playtests/" + grantID + "/world-instances", string(f.launchBody(t)), "disabled_new_launch_01", off},
		{"world_original", "/api/dreamecho/v1/private-playtest-world-creation-read-queries", string(privatePlaytestOriginalQuery(t, worldReceipt)), "", off},
		{"entry", "/api/dreamecho/v1/world-instances/" + instance + "/entry-view", "", "", off},
	} {
		t.Run(test.name, func(t *testing.T) {
			method := "POST"
			if test.body == "" {
				method = "GET"
			}
			problem := privatePlaytestHTTPValue(t, test.caller.call(method, test.path, test.body, test.key), 503)
			if problem["errorCode"] != "DREAMECHO_PRIVATE_PLAYTEST_DEVELOPMENT_ONLY" {
				t.Fatal("disabled endpoint did not fail closed", problem)
			}
		})
	}
	t.Run("revoke", func(t *testing.T) {
		problem := privatePlaytestHTTPValue(t, contentRevisionCall(author, "POST", "/api/dreamecho/v1/private-playtest-grants/"+grantID+"/revocations", []byte(`{"reason":"owner_requested"}`), "disabled_new_revoke_01", grantReceipt["etag"].(string)), 503)
		if problem["errorCode"] != "DREAMECHO_PRIVATE_PLAYTEST_DEVELOPMENT_ONLY" {
			t.Fatal(problem)
		}
	})
	starter := privatePlaytestHTTPValue(t, off.call("POST", "/api/dreamecho/v1/world-instances", string(f.starterBody(t)), "disabled_bridge_starter_01"), 201)
	starterInstance := starter["instance"].(map[string]any)
	privatePlaytestHTTPValue(t, off.call("GET", "/api/dreamecho/v1/world-instances/"+starterInstance["instanceId"].(string), "", ""), 200)
	quote := privatePlaytestHTTPValue(t, off.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": map[string]any{"branchId": starterInstance["rootBranchId"], "intent": map[string]any{"type": "say", "text": "The independent starter remains available."}, "expectedWorldRevision": 0}})), "disabled_bridge_starter_quote_01"), 201)
	if quote["quoteId"] == "" {
		t.Fatal("disabled private bridge disabled the independent starter")
	}
}

func TestPrivatePlaytestHTTPDisabledBridgeRejectsNewAcceptWithoutCreatingTurnOrHold(t *testing.T) {
	f := newPrivatePlaytestHTTP(t)
	grant := f.grant(t, f.draft(t), "disabled_fresh_world_grant_01")
	launch := f.launch(t, privatePlaytestGrantID(grant), "disabled_fresh_world_launch_01")
	instance := launch["receipt"].(map[string]any)["instance"].(map[string]any)
	scope := f.playerScope
	scope.InstanceID, scope.BranchID = instance["instanceId"].(string), instance["rootBranchId"].(string)
	k, e := f.bootstrap.Within(context.Background(), playtestExpiryScope(scope), func(ctx context.Context) error {
		_, e := f.author.config.Commerce.SeedDevelopmentCredits(ctx, commerce.Scope(scope), "CREDIT", "disabled-fresh-private-wallet", 100)
		return e
	})
	if e != nil || k != platform.Committed {
		t.Fatal(e)
	}
	action := map[string]any{"branchId": scope.BranchID, "intent": map[string]any{"type": "say", "text": "A private original cannot start after the bridge is disabled."}, "expectedWorldRevision": 0}
	quoteBody := privatePlaytestJSON(t, map[string]any{"action": action})
	quote := privatePlaytestHTTPValue(t, f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(quoteBody), "disabled_fresh_before_quote_01"), 201)
	command := privatePlaytestJSON(t, map[string]any{"clientMessageId": f.author.id("clientmsg", "disabled-private-new-original"), "locale": "en-US", "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": action["intent"]})
	before := playtestExpiryPersistedRows(t, f, scope)
	off, _, _, _ := privatePlaytestDisabledHTTP(t, f)
	privatePlaytestAssertDisabledUnavailable(t, off.call("POST", "/api/dreamecho/v1/action-quotes", string(quoteBody), "disabled_fresh_after_quote_01"), "idle-world quote")
	privatePlaytestAssertDisabledUnavailable(t, off.call("POST", "/api/dreamecho/v1/timeline-branches/"+scope.BranchID+"/turns", string(command), "disabled_fresh_after_turn_01"), "idle-world Accept")
	playtestAssertExpiryRollback(t, before, playtestExpiryPersistedRows(t, f, scope))
	var quotes, turns, reservations, dispatches int
	if e = f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.action_quotes WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_interaction.turns WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_commerce.reservations WHERE instance_id=$1),(SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1)`, scope.InstanceID).Scan(&quotes, &turns, &reservations, &dispatches); e != nil {
		t.Fatal(e)
	}
	var balance, held uint64
	k, e = f.bootstrap.Within(context.Background(), playtestExpiryScope(scope), func(ctx context.Context) error {
		wallet, e := f.author.config.Commerce.Wallet(ctx, commerce.Scope(scope), "CREDIT")
		balance, held = uint64(wallet.Balance), uint64(wallet.Held)
		return e
	})
	if e != nil || k != platform.Committed || quotes != 1 || turns != 0 || reservations != 0 || dispatches != 0 || balance != 100 || held != 0 {
		t.Errorf("disabled private admission left actual writes/funds: quotes=%d turns=%d reservations=%d dispatches=%d balance=%d held=%d knowledge=%v error=%v", quotes, turns, reservations, dispatches, balance, held, k, e)
	}
}
