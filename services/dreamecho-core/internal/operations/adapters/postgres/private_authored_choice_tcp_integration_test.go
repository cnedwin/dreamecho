//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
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
	"github.com/jackc/pgx/v5/pgxpool"
)

// Route the existing Core transaction, without replacing its result/knowledge.
// The independent fixture connection observes durable PREPARED before selecting
// the next (TxB) connection. The actual proxy then discards its server COMMIT
// frame; no normal committed result is relabelled as unknown by this wrapper.
type privateChoiceTCPCommitUOW struct {
	inner, throughProxy ports.UnitOfWork
	observe             *pgxpool.Pool
	turn, login         string
	used                atomic.Bool
	proxyCalls          atomic.Int32
	successors          atomic.Int32
	backendPID          uint32
	callbackCommitted   bool
}

func (u *privateChoiceTCPCommitUOW) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	if u.used.Load() {
		u.successors.Add(1)
		return domain.KnownNotCommitted, errors.New("unexpected successor after uncertain TCP commit")
	}
	var prepared, committed bool
	if err := u.observe.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_interaction.prepared_commits WHERE turn_id=$1 AND status='PREPARED'),EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1)`, u.turn).Scan(&prepared, &committed); err != nil {
		return domain.KnownNotCommitted, err
	}
	if !prepared {
		return u.inner.Within(ctx, scope, fn)
	}
	if committed || !u.used.CompareAndSwap(false, true) {
		return domain.KnownNotCommitted, errors.New("TCP fault requires one actual uncommitted prepared turn")
	}
	u.proxyCalls.Add(1)
	return u.throughProxy.Within(ctx, scope, func(txctx context.Context) error {
		tx, err := platform.Session(txctx)
		if err != nil {
			return err
		}
		var sessionUser, currentRole string
		if err = tx.QueryRow(txctx, `SELECT session_user,current_user,pg_backend_pid()`).Scan(&sessionUser, &currentRole, &u.backendPID); err != nil {
			return err
		}
		if sessionUser != u.login || currentRole != "dreamecho_core" {
			return errors.New("TCP TxB did not use the actual assigned Core login and ordinary Core role")
		}
		if err = fn(txctx); err != nil {
			return err
		}
		if err = tx.QueryRow(txctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts WHERE turn_id=$1)`, u.turn).Scan(&u.callbackCommitted); err != nil {
			return err
		}
		if !u.callbackCommitted {
			return errors.New("proxy selected a readonly transaction instead of positive TxB")
		}
		return nil
	})
}

type privateChoiceTCPReadTrace struct {
	inner ports.UnitOfWork
	calls int
}

func (u *privateChoiceTCPReadTrace) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	return u.inner.Within(ctx, scope, fn)
}

func privateChoiceActualTCPManager(t *testing.T, a *authoredChoiceHTTP) (ports.UnitOfWork, <-chan struct{}) {
	t.Helper()
	cfg := a.f.author.pool.Config().Copy()
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Host, cfg.ConnConfig.Port = host, uint16(port)
	cfg.ConnConfig.User, cfg.ConnConfig.Password = a.f.author.login, a.f.author.loginPool.Config().ConnConfig.Password
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	manager, err := platform.NewManager(pool, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 4 * time.Second, TransactionTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return adapter.NewUnitOfWork(manager), dropped
}

// Both managers use one real verifier/decoded subject. A Subject decoded by a
// different Identity service is deliberately rejected by the ordinary guard.
func privateChoiceTCPService(t *testing.T, a *authoredChoiceHTTP, proxyUOW ports.UnitOfWork, turn string) (*core.Service, context.Context, *privateChoiceTCPCommitUOW) {
	t.Helper()
	issuer, err := development.NewIssuer([]byte(strings.Repeat("h", 32)), true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ids := identity.NewService(issuer, identitydb.NewMembershipReader())
	subject, err := ids.Decode(a.f.player.token, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	guarded := composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(a.f.bootstrap), ids, time.Now)
	faulty := composition.NewGuardedUnitOfWork(proxyUOW, ids, time.Now)
	switcher := &privateChoiceTCPCommitUOW{inner: guarded, throughProxy: faulty, observe: a.f.author.pool, turn: turn, login: a.f.author.login}
	cfg := a.f.author.fixture.config
	cfg.UnitOfWork, cfg.Store, cfg.Authority = switcher, a.f.storeFault, a.f.authorityFault
	cfg.EntryGate = core.NewPrivatePlaytestGate(ids, a.f.content, cfg.World, a.f.storeFault, a.f.authorityFault)
	cfg.PricePolicy, err = composition.NewDevelopmentPricePolicy(true)
	if err != nil {
		t.Fatal(err)
	}
	cfg.CandidateDecoder = candidates.NewDecoder(a.f.validator)
	cfg.PresentationCompiler = presentation.NewCompiler(a.f.validator, presentation.Config{DevelopmentFixture: true, ContentVersion: digest("forbidden-global-starter-version")})
	return core.New(cfg), core.WithSubject(context.Background(), subject, "PLAYER"), switcher
}

func privateChoiceTCPFacts(t *testing.T, a *authoredChoiceHTTP, turn string) string {
	t.Helper()
	var facts []byte
	err := a.f.author.pool.QueryRow(context.Background(), `SELECT jsonb_build_object(
 'resolved',(SELECT resolved FROM dreamecho_world.runtime_decisions WHERE instance_id=$1),
 'revision',(SELECT revision FROM dreamecho_world.branches WHERE instance_id=$1),
 'activeTurn',(SELECT active_turn_id FROM dreamecho_world.branches WHERE instance_id=$1),
 'events',(SELECT count(*)FROM dreamecho_world.events WHERE turn_id=$2),
 'chosen',(SELECT count(*)FROM dreamecho_world.event_actions WHERE instance_id=$1 AND action_kind='chose'),
 'receipts',(SELECT count(*)FROM dreamecho_interaction.commit_receipts WHERE turn_id=$2),
 'settlements',(SELECT count(*)FROM dreamecho_commerce.user_settlements WHERE turn_id=$2),
 'dispatches',(SELECT count(*)FROM dreamecho_operations.dispatch_authorizations WHERE turn_id=$2),
 'abortDecisions',(SELECT count(*)FROM dreamecho_interaction.abort_decision_receipts WHERE turn_id=$2),
 'reserved',(SELECT reserved_units::text FROM dreamecho_commerce.reservations WHERE turn_id=$2),
 'captured',(SELECT captured_units::text FROM dreamecho_commerce.reservations WHERE turn_id=$2),
 'released',(SELECT released_units::text FROM dreamecho_commerce.reservations WHERE turn_id=$2))`, a.scope.InstanceID, turn).Scan(&facts)
	if err != nil {
		t.Fatal(err)
	}
	return string(facts)
}

func TestPrivateAuthoredChoiceActualTCPPositiveCommitReplyLossRecoversOneConsumption(t *testing.T) {
	a := newAuthoredChoiceHTTP(t)
	a.launchWorld(t)
	a.seed(t)
	intent := map[string]any{"type": "choose", "decisionPointId": a.template["decisionPointId"], "optionId": a.template["options"].([]any)[0].(map[string]any)["optionId"]}
	p := a.turn(t, intent, 0, "actual_tcp_01")
	proxyUOW, dropped := privateChoiceActualTCPManager(t, a)
	service, ctx, switcher := privateChoiceTCPService(t, a, proxyUOW, p.location.Identity.TurnID)
	fixture := *a.f
	fixture.coordinator = service
	uncertain := *p
	uncertain.fixture, uncertain.ctx = &fixture, ctx
	runtime := &privatePlaytestCountingRuntime{inner: realPythonRuntime(t, a.f.validator)}
	result, err := uncertain.engine(t, runtime).Process(ctx, p.location.Scope, core.Identity(p.location.Identity))
	if err == nil || result.Knowledge != core.Reconciling || result.Snapshot.Receipt != nil || result.Permit != nil {
		t.Fatalf("actual lost TxB TCP COMMIT reply leaked a known result/body/permit: %+v %v", result, err)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("real proxy did not observe and discard the actual server COMMIT frame")
	}
	if !switcher.used.Load() || switcher.proxyCalls.Load() != 1 || switcher.successors.Load() != 0 || switcher.backendPID == 0 || !switcher.callbackCommitted || runtime.calls != 2 {
		t.Fatal("uncertain positive started a successor/probe or missed the actual prepared TxB", switcher.proxyCalls.Load(), switcher.successors.Load(), switcher.backendPID, switcher.callbackCommitted, runtime.calls)
	}
	before := privateChoiceTCPFacts(t, a, p.location.Identity.TurnID)
	var actual map[string]any
	if json.Unmarshal([]byte(before), &actual) != nil || actual["resolved"] != true || actual["revision"] != float64(1) || actual["activeTurn"] != nil || actual["events"] != float64(1) || actual["chosen"] != float64(1) || actual["receipts"] != float64(1) || actual["settlements"] != float64(1) || actual["dispatches"] != float64(2) || actual["abortDecisions"] != float64(0) || actual["reserved"] != "1" || actual["captured"] != "1" || actual["released"] != "0" {
		t.Fatal("actual lost reply must preserve one full choice/World/receipt/capture and no release", before)
	}
	var recovery *privateChoiceTCPReadTrace
	restarted, restartedCtx := choiceRestartedService(t, a, func(inner ports.UnitOfWork) ports.UnitOfWork {
		recovery = &privateChoiceTCPReadTrace{inner: inner}
		return recovery
	})
	original, err := restarted.InspectOriginalCommit(restartedCtx, p.location.Scope, core.Identity(p.location.Identity))
	if err != nil || original.Knowledge != core.Committed || original.Snapshot.Receipt == nil || original.Snapshot.Receipt.WorldRevisionAfter != 1 || original.Snapshot.CapturedUnits != 1 || original.Snapshot.HeldUnits != 0 || original.Snapshot.ReleasedUnits != 0 || recovery.calls != 1 {
		t.Fatalf("fresh normal service failed one readonly exact original recovery: %+v %v calls=%d", original, err, recovery.calls)
	}
	if after := privateChoiceTCPFacts(t, a, p.location.Identity.TurnID); after != before || switcher.successors.Load() != 0 || runtime.calls != 2 {
		t.Fatal("readonly recovery changed the choice/World/settlement or invoked successor work", before, after)
	}
}
