//go:build integration

package postgres_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	development "dreamecho.local/core/internal/identity/adapters/development"
	identitydb "dreamecho.local/core/internal/identity/adapters/postgres"
	identity "dreamecho.local/core/internal/identity/application/facade"
	interactiondb "dreamecho.local/core/internal/interaction/adapters/postgres"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	interactionports "dreamecho.local/core/internal/interaction/ports"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	worlddb "dreamecho.local/core/internal/world/adapters/postgres"
	world "dreamecho.local/core/internal/world/application/facade"
	worldports "dreamecho.local/core/internal/world/ports"
)

// Only schedules a real negative database SELECT. Every returned value and
// every write still comes from the ordinary PostgreSQL repository.
type choiceOriginalBarrier struct {
	*interactiondb.Repository
	negative, resume chan struct{}
	calls            atomic.Int32
}

type choiceObservedBranch struct {
	*worlddb.Repository
	calls atomic.Int32
}

func (r *choiceObservedBranch) LockBranch(ctx context.Context, s worldports.Scope) (worldports.BranchSnapshot, error) {
	got, e := r.Repository.LockBranch(ctx, s)
	if e == nil {
		r.calls.Add(1)
	}
	return got, e
}

func (r *choiceOriginalBarrier) FindOriginal(ctx context.Context, s interactionports.Scope, key, fp string) (*interactionports.Accepted, error) {
	got, e := r.Repository.FindOriginal(ctx, s, key, fp)
	if r.calls.Add(1) == 1 {
		if e != nil || got != nil {
			return got, e
		}
		close(r.negative)
		select {
		case <-r.resume:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return got, e
}

func TestCorePrivateAuthoredChoiceHTTPPeerOriginalAfterActualNegativeAndBarrier(t *testing.T) {
	a := newAuthoredChoiceHTTP(t)
	a.launchWorld(t)
	a.seed(t)
	intent := map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": a.template["options"].([]any)[0].(map[string]any)["optionId"]}
	action := map[string]any{"branchId": a.scope.BranchID, "intent": intent, "expectedWorldRevision": 0, "privatePlaytestCompilerPolicy": choicePolicyV2}
	quote := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/action-quotes", string(privatePlaytestJSON(t, map[string]any{"action": action})), "authored_choice_peer_quote_01"), 201)
	key := "authored_choice_peer_turn_01"
	request := privatePlaytestJSON(t, map[string]any{"clientMessageId": a.f.author.id("clientmsg", "peer"), "locale": a.request["locale"], "expectedWorldRevision": 0, "priceAcceptance": map[string]any{"kind": "quote", "acceptedQuoteId": quote["quoteId"]}, "intent": intent, "privatePlaytestCompilerPolicy": choicePolicyV2})
	c := core.AcceptCommand{Identity: core.Identity{TurnID: a.f.author.id("turn", "barrier"), RunID: a.f.author.id("run", "barrier"), CommitKey: a.f.author.id("commit", "barrier")}, OperationID: a.f.author.id("operation", "barrier"), ClientMessageID: a.f.author.id("clientmsg", "peer"), IdempotencyKey: key, InputSourceID: a.f.author.id("source", "barrier"), Locale: a.request["locale"].(string), JobID: a.f.author.id("job", "barrier"), AcceptedEventID: a.f.author.id("event", "barrier"), Fence: 1, SessionEpoch: 23, AuthorizationVersion: 1, QuoteID: quote["quoteId"].(string), IntentJSON: privatePlaytestJSON(t, intent), RequestJSON: request}
	fp, e := core.RequestFingerprint(a.scope, c)
	if e != nil {
		t.Fatal(e)
	}
	c.Identity.InputFingerprint = fp
	barrier := &choiceOriginalBarrier{Repository: interactiondb.NewRepository(), negative: make(chan struct{}), resume: make(chan struct{})}
	cfg := a.f.author.fixture.config
	issuer, e := development.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	ids := identity.NewService(issuer, identitydb.NewMembershipReader())
	subject, e := ids.Decode(a.f.player.token, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	cfg.UnitOfWork = composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(a.f.bootstrap), ids, time.Now)
	cfg.Store, cfg.Authority = a.f.storeFault, a.f.authorityFault
	cfg.Interaction = interaction.NewService(barrier)
	branch := &choiceObservedBranch{Repository: worlddb.NewRepository()}
	cfg.World = world.NewService(branch)
	cfg.EntryGate = core.NewPrivatePlaytestGate(ids, a.f.content, cfg.World, a.f.storeFault, a.f.authorityFault)
	cfg.PricePolicy, e = composition.NewDevelopmentPricePolicy(true)
	if e != nil {
		t.Fatal(e)
	}
	service := core.New(cfg)
	ctx, cancel := context.WithTimeout(core.WithSubject(context.Background(), subject, "PLAYER"), 3*time.Second)
	defer cancel()
	type outcome struct {
		result core.AcceptResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() { result, e := service.Accept(ctx, a.scope, c); done <- outcome{result, e} }()
	select {
	case <-barrier.negative:
	case result := <-done:
		t.Fatal("first actual read did not reach negative barrier", result)
	case <-ctx.Done():
		t.Fatal("negative SELECT barrier timed out")
	}
	peer := privatePlaytestHTTPValue(t, a.f.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+a.scope.BranchID+"/turns", string(request), key), 202)
	close(barrier.resume)
	var first outcome
	select {
	case first = <-done:
	case <-ctx.Done():
		t.Fatal("original recovery waited past real peer commit")
	}
	if first.err != nil || first.result.Knowledge != core.Committed || first.result.Accepted.Identity.RunID != peer["runId"] || barrier.calls.Load() < 2 || branch.calls.Load() != 1 {
		t.Fatal("peer original must win after actual branch barrier before fresh choice/active-turn checks", first, peer, barrier.calls.Load(), branch.calls.Load())
	}
	var turns, holds, dispatches int
	if e = a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*)FROM dreamecho_interaction.turns WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_commerce.reservations WHERE instance_id=$1),(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE instance_id=$1)`, a.scope.InstanceID).Scan(&turns, &holds, &dispatches); e != nil || turns != 1 || holds != 1 || dispatches != 0 {
		t.Fatal("peer original replay duplicated acceptance/hold or dispatched work", turns, holds, dispatches, e)
	}
}
