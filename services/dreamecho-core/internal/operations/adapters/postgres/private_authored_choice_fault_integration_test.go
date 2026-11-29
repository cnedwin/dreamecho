//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	development "dreamecho.local/core/internal/identity/adapters/development"
	identitydb "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	candidates "dreamecho.local/core/internal/operations/adapters/candidate"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	presentation "dreamecho.local/core/internal/operations/adapters/presentation"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

// This fault changes only knowledge after the real guarded transaction commits.
// It never substitutes database facts, runtime responses, or authority evidence.
type choicePositiveCommitAckLoss struct {
	inner          ports.UnitOfWork
	turn           string
	fired          atomic.Bool
	callsAfterLoss atomic.Int32
}

func (u *choicePositiveCommitAckLoss) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	if u.fired.Load() {
		u.callsAfterLoss.Add(1)
	}
	inserted := false
	k, e := u.inner.Within(ctx, s, func(txctx context.Context) error {
		tx, e := platform.Session(txctx)
		if e != nil {
			return e
		}
		count := func() (int, error) {
			var n int
			e := tx.QueryRow(txctx, `SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1`, u.turn).Scan(&n)
			return n, e
		}
		before, e := count()
		if e != nil {
			return e
		}
		if e = fn(txctx); e != nil {
			return e
		}
		after, e := count()
		inserted = after > before
		return e
	})
	if e == nil && k == domain.Committed && inserted && u.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, core.ErrReconciliationRequired
	}
	return k, e
}

func choiceRestartedService(t *testing.T, a *authoredChoiceHTTP, wrap func(ports.UnitOfWork) ports.UnitOfWork) (*core.Service, context.Context) {
	t.Helper()
	issuer, e := development.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	ids := identity.NewService(issuer, identitydb.NewMembershipReader())
	subject, e := ids.Decode(a.f.player.token, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	cfg := a.f.author.fixture.config
	cfg.UnitOfWork = composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(a.f.bootstrap), ids, time.Now)
	if wrap != nil {
		cfg.UnitOfWork = wrap(cfg.UnitOfWork)
	}
	cfg.Store, cfg.Authority = a.f.storeFault, a.f.authorityFault
	cfg.EntryGate = core.NewPrivatePlaytestGate(ids, a.f.content, cfg.World, a.f.storeFault, a.f.authorityFault)
	cfg.PricePolicy, e = composition.NewDevelopmentPricePolicy(true)
	if e != nil {
		t.Fatal(e)
	}
	cfg.CandidateDecoder = candidates.NewDecoder(a.f.validator)
	cfg.PresentationCompiler = presentation.NewCompiler(a.f.validator, presentation.Config{DevelopmentFixture: true, ContentVersion: digest("forbidden-global-starter-version")})
	return core.New(cfg), core.WithSubject(context.Background(), subject, "PLAYER")
}

func (a *authoredChoiceHTTP) positiveCommitUnknownAndRestart(t *testing.T, p *privatePlaytestHTTPTurn) {
	t.Helper()
	var loss *choicePositiveCommitAckLoss
	svc, ctx := choiceRestartedService(t, a, func(inner ports.UnitOfWork) ports.UnitOfWork {
		loss = &choicePositiveCommitAckLoss{inner: inner, turn: p.location.Identity.TurnID}
		return loss
	})
	fixture := *a.f
	fixture.coordinator = svc
	unknown := *p
	unknown.fixture, unknown.ctx = &fixture, ctx
	runtime := &privatePlaytestCountingRuntime{inner: realPythonRuntime(t, a.f.validator)}
	result, e := unknown.engine(t, runtime).Process(ctx, p.location.Scope, core.Identity(p.location.Identity))
	if e == nil || result.Knowledge != core.Reconciling || !loss.fired.Load() || result.Snapshot.Receipt != nil || loss.callsAfterLoss.Load() != 0 {
		t.Fatalf("positive actual choose COMMIT acknowledgement loss must withhold result and start no followup UOW: %+v %v fired=%v laterUOW=%d", result, e, loss.fired.Load(), loss.callsAfterLoss.Load())
	}
	var resolved bool
	var receipts, captures, actions, dispatches int
	if e = a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT resolved FROM dreamecho_world.runtime_decisions WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE turn_id=$2),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE turn_id=$2),(SELECT count(*)FROM dreamecho_world.event_actions WHERE instance_id=$1 AND action_kind='chose'),(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$2)`, a.scope.InstanceID, p.location.Identity.TurnID).Scan(&resolved, &receipts, &captures, &actions, &dispatches); e != nil || !resolved || receipts != 1 || captures != 1 || actions != 1 || dispatches != 2 || runtime.calls != 2 {
		t.Fatal("unknown must follow one actual closed paid fixture choose, not a declaration", resolved, receipts, captures, actions, dispatches, runtime.calls, e)
	}
	p.revoke(t)
	cleanup := cleanupExistingWorld(t, a.f, privatePlaytestGrantID(a.grant))
	completed, e := cleanup.service.Complete(context.Background(), cleanup.claim(t))
	if e != nil || completed.Knowledge != core.Committed || completed.Receipt == nil {
		t.Fatal("actual V2 source retirement/erasure failed", completed, e)
	}
	var bodies int
	if e = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_memory.source_bodies WHERE source_id=$1`, cleanup.root).Scan(&bodies); e != nil || bodies != 0 {
		t.Fatal("actual governed choice source body was not physically erased", bodies, e)
	}
	restarted, restartedCtx := choiceRestartedService(t, a, nil)
	fixture.coordinator = restarted
	unknown.ctx = restartedCtx
	noNewWork := &privatePlaytestCountingRuntime{inner: realPythonRuntime(t, a.f.validator)}
	recovered, e := unknown.engine(t, noNewWork).Process(restartedCtx, p.location.Scope, core.Identity(p.location.Identity))
	if e != nil || recovered.Knowledge != core.Committed || recovered.Snapshot.Receipt == nil || recovered.Snapshot.Receipt.WorldRevisionAfter != 1 || recovered.Snapshot.CapturedUnits != 1 || noNewWork.calls != 0 {
		t.Fatalf("fresh service/engine must recover exact terminal original after source erasure without successor runtime work: %+v %v calls=%d", recovered, e, noNewWork.calls)
	}
	for i := 0; i < 3; i++ {
		view := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", ""), 200)
		if view["kind"] != "unavailable" {
			t.Fatal("revoked/erased choice source refreshed into availability", view)
		}
	}
	action := map[string]any{"branchId": a.scope.BranchID, "intent": map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": a.template["options"].([]any)[0].(map[string]any)["optionId"]}, "expectedWorldRevision": 1, "privatePlaytestCompilerPolicy": choicePolicyV2}
	denied := a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "authored_choice_erased_fresh_quote_01")
	if denied.Code < 400 || denied.Code >= 500 {
		t.Fatalf("erased source accepted a fresh choice/quote: %d %s", denied.Code, denied.Body.String())
	}
	var quoteCount int
	if e = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*)FROM dreamecho_commerce.action_quotes WHERE instance_id=$1`, a.scope.InstanceID).Scan(&quoteCount); e != nil || quoteCount != 1 {
		t.Fatal("erased-source fresh quote created new financial facts", quoteCount, e)
	}
	var held string
	if e = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*),(SELECT reserved_units-captured_units-released_units FROM dreamecho_commerce.reservations WHERE turn_id=$2)::text FROM dreamecho_world.runtime_decisions WHERE instance_id=$1 AND resolved`, a.scope.InstanceID, p.location.Identity.TurnID).Scan(&actions, &held); e != nil || actions != 1 || held != "0" {
		t.Fatal("erased-source recovery repaired/reset choice or held more money", actions, held, e)
	}
}

func (a *authoredChoiceHTTP) twoClientChoiceRace(t *testing.T, sameKey bool) {
	t.Helper()
	label := "different_keys"
	if sameKey {
		label = "same_key"
	}
	b := &authoredChoiceHTTP{f: a.f, draft: a.draft, request: a.request, template: a.template, grant: a.f.grant(t, a.draft, "authored_choice_race_grant_"+label)}
	b.launchWorldKey(t, "authored_choice_race_launch_"+label)
	intent := func(i int) map[string]any {
		return map[string]any{"type": "choose", "decisionPointId": b.template["decisionPointId"], "optionId": b.template["options"].([]any)[i].(map[string]any)["optionId"]}
	}
	bodies, keys := make([]string, 2), make([]string, 2)
	for i := 0; i < 2; i++ {
		if sameKey && i == 1 {
			bodies[i], keys[i] = bodies[0], keys[0]
			break
		}
		device := "one"
		if i == 1 {
			device = "two"
		}
		action := map[string]any{"branchId": b.scope.BranchID, "intent": intent(i), "expectedWorldRevision": 0, "privatePlaytestCompilerPolicy": choicePolicyV2}
		quote := privatePlaytestHTTPValue(t, b.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "authored_choice_race_quote_"+label+device), 201)
		bodies[i] = string(privatePlaytestJSON(t, map[string]any{"clientMessageId": b.f.author.id("clientmsg", label+device), "locale": b.request["locale"], "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": intent(i), "privatePlaytestCompilerPolicy": choicePolicyV2}))
		keys[i] = "authored_choice_race_turn_" + label + device
	}
	one, two := *b.f.player, *b.f.player
	start := make(chan struct{})
	type response struct {
		code int
		body []byte
	}
	results := make(chan response, 2)
	for i, device := range []*httpFixture{&one, &two} {
		go func(i int, device *httpFixture) {
			<-start
			r := device.call("POST", "/api/dreamecho/v1/timeline-branches/"+b.scope.BranchID+"/turns", bodies[i], keys[i])
			results <- response{r.Code, r.Body.Bytes()}
		}(i, device)
	}
	close(start)
	accepted, conflicts := 0, 0
	var winner map[string]any
	for i := 0; i < 2; i++ {
		r := <-results
		switch r.code {
		case 202:
			var value map[string]any
			if json.Unmarshal(r.body, &value) != nil {
				t.Fatal("actual race response JSON")
			}
			if winner != nil && value["runId"] != winner["runId"] {
				t.Fatal("same-key devices allocated separate actual runs")
			}
			winner = value
			accepted++
		case 409:
			conflicts++
		default:
			t.Fatalf("unexpected actual two-client result %d: %s", r.code, r.body)
		}
	}
	if sameKey && (accepted != 2 || conflicts != 0) || !sameKey && (accepted != 1 || conflicts != 1) {
		t.Fatal("two simultaneous client choices did not arbitrate exactly once", label, accepted, conflicts)
	}
	b.assertNoFreshEffects(t, map[bool]int{true: 1, false: 2}[sameKey], 1)
	ctx := core.WithSubject(context.Background(), b.f.playerSubject, "PLAYER")
	location, e := b.f.coordinator.Locate(ctx, b.f.playerScope, winner["runId"].(string))
	if e != nil {
		t.Fatal(e)
	}
	p := &privatePlaytestHTTPTurn{fixture: b.f, grant: b.grant, launch: b.launch, accepted: winner, location: location, ctx: ctx}
	_ = b.run(t, p)
	var events, settlements int
	if e = b.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*)FROM dreamecho_world.event_actions WHERE instance_id=$1 AND action_kind='chose'),(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE instance_id=$1)`, b.scope.InstanceID).Scan(&events, &settlements); e != nil || events != 1 || settlements != 1 {
		t.Fatal("race winners produced more than one actual choice/capture", label, events, settlements, e)
	}
}
