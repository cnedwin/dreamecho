//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	commerceDB "dreamecho.local/core/internal/commerce/adapters/postgres"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	commerceDomain "dreamecho.local/core/internal/commerce/domain"
	commercePorts "dreamecho.local/core/internal/commerce/ports"
	composition "dreamecho.local/core/internal/operations/adapters/composition"
	operationsDB "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A real-store scheduling barrier: no database return value or funding decision
// is replaced. Both actual World transactions reach the owner funding prefix.
type playerRetailFundingBarrier struct {
	commercePorts.PlayerTurnStore
	entered chan int
	release <-chan struct{}
}

func (b *playerRetailFundingBarrier) LockPlayerTurnFunding(ctx context.Context, a commerceDomain.PlayerTurnActor, q string) (commerceDomain.PlayerTurnFundingLock, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return commerceDomain.PlayerTurnFundingLock{}, e
	}
	var pid int
	if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
		return commerceDomain.PlayerTurnFundingLock{}, e
	}
	select {
	case b.entered <- pid:
	case <-ctx.Done():
		return commerceDomain.PlayerTurnFundingLock{}, ctx.Err()
	}
	select {
	case <-b.release:
	case <-ctx.Done():
		return commerceDomain.PlayerTurnFundingLock{}, ctx.Err()
	}
	return b.PlayerTurnStore.LockPlayerTurnFunding(ctx, a, q)
}

func TestCorePlayerRetailConcurrentOriginalAndFinalQuotaHaveOneHold(t *testing.T) {
	t.Run("same-key-two-clients", func(t *testing.T) {
		p := newPlayerRetailFixture(t, "player-retail-same-key-race")
		raw := p.request(t, p.quote, "same-key-input")
		start := make(chan struct{})
		ready := make(chan struct{}, 2)
		replies := make(chan *httptest.ResponseRecorder, 2)
		for n := 0; n < 2; n++ {
			go func() {
				ready <- struct{}{}
				<-start
				replies <- p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(raw), "player_retail_same_key_01")
			}()
		}
		<-ready
		<-ready
		close(start)
		a, b := <-replies, <-replies
		if a.Code != 202 || b.Code != 202 || a.Body.String() != b.Body.String() {
			t.Fatal("two real same-key clients did not receive one exact original", a.Code, a.Body.String(), b.Code, b.Body.String())
		}
		assertPlayerRetailOneHold(t, p)
	})
	t.Run("different-worlds-final-owner-slot", func(t *testing.T) {
		entered := make(chan int, 2)
		release := make(chan struct{})
		defer close(release)
		p := newPlayerRetailFixture(t, "player-retail-final-slot-race", func(c *core.PublicCoreConfig, _ core.Config) {
			store := &playerRetailFundingBarrier{commercePorts.PlayerTurnStore(commerceDB.NewPlayerTurnStore()), entered, release}
			c.PlayerRetailTurns = core.NewPlayerRetailTurnService(c.CustomerPerformance, c.PerformanceQuotes, commerce.NewPlayerTurnService(store, c.PerformanceQuotes, loadHTTPValidator(t)), loadHTTPValidator(t))
		})
		other := p.newWorld(t, "player_retail_second_world")
		quote := p.issueQuote(t, other, "player_retail_second_quote_01")
		requests := [][]byte{p.request(t, p.quote, "final-slot-a"), p.request(t, quote, "final-slot-b")}
		scopes := []core.Scope{p.scope, other}
		replies := make(chan *httptest.ResponseRecorder, 2)
		for n := range requests {
			go func(n int) {
				replies <- p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+scopes[n].BranchID+"/turns", string(requests[n]), "player_retail_last_slot_0"+strconv.Itoa(n+1))
			}(n)
		}
		var pids [2]int
		for n := range pids {
			select {
			case pids[n] = <-entered:
			case w := <-replies:
				t.Fatalf("real contender returned before both World funding prefixes: %d %s", w.Code, w.Body.String())
			case <-time.After(2 * time.Second):
				t.Fatal("both actual World transactions did not reach funding prefix")
			}
		}
		if pids[0] == pids[1] {
			t.Fatal("distinct actual concurrent PostgreSQL sessions required")
		}
		// Release both real transactions without changing the source plan/counters.
		release <- struct{}{}
		release <- struct{}{}
		a, b := <-replies, <-replies
		if a.Code == 409 {
			a, b = b, a
		}
		if a.Code != 202 || b.Code != 409 || !strings.Contains(b.Body.String(), "DREAMECHO_PERFORMANCE_QUOTA_EXHAUSTED") {
			t.Fatal("last-slot loser was not the real hard-quota decision", a.Code, a.Body.String(), b.Code, b.Body.String())
		}
		assertPlayerRetailOneHold(t, p)
		t.Log("Distinct actual funding contenders", pids[0], pids[1], "one202 one409 no extra wallet hold or turn")
	})
}
func assertPlayerRetailOneHold(t *testing.T, p *playerRetailFixture) {
	t.Helper()
	var admissions, holds, turns, allocations, dispatches int
	var held string
	e := p.op.pool.QueryRow(context.Background(), `SELECT(SELECT count(*)FROM dreamecho_commerce.player_turn_admissions WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_interaction.turns WHERE tenant_id=$1),(SELECT count(*)FROM dreamecho_commerce.player_turn_quota_allocations WHERE tenant_id=$1 AND allocation_state='RESERVED'),(SELECT count(*)FROM dreamecho_operations.dispatch_bindings WHERE tenant_id=$1),(SELECT coalesce(sum(held_units),0)::text FROM dreamecho_commerce.account_holds WHERE tenant_id=$1)`, p.scope.TenantID).Scan(&admissions, &holds, &turns, &allocations, &dispatches, &held)
	if e != nil || admissions != 1 || holds != 1 || turns != 1 || allocations != 2 || dispatches != 0 || held != "7" {
		t.Fatal("one real admitted wallet hold and complete quotas required", admissions, holds, turns, allocations, dispatches, held, e)
	}
}

type playerRetailTraceUOW struct {
	inner interface {
		Within(context.Context, core.Scope, func(context.Context) error) (core.Knowledge, error)
	}
	callbacks int
	pid       int
	login     string
}

func (u *playerRetailTraceUOW) Within(ctx context.Context, s core.Scope, fn func(context.Context) error) (core.Knowledge, error) {
	return u.inner.Within(ctx, s, func(txctx context.Context) error {
		u.callbacks++
		tx, e := platform.Session(txctx)
		if e != nil {
			return e
		}
		if e = tx.QueryRow(txctx, `SELECT pg_backend_pid(),session_user`).Scan(&u.pid, &u.login); e != nil {
			return e
		}
		return fn(txctx)
	})
}

func TestCorePlayerRetailActualTxACommitReplyLossKeepsFundingUntilKnownNegative(t *testing.T) {
	var switcher *policySwitchUOW
	var saved *core.PublicCoreConfig
	p := newPlayerRetailFixture(t, "player-retail-txa-tcp-unknown", func(c *core.PublicCoreConfig, base core.Config) {
		switcher = &policySwitchUOW{inner: c.UnitOfWork}
		base.UnitOfWork = switcher
		c.Coordinator = core.New(base)
		saved = c
	})
	raw := p.request(t, p.quote, "tcp-unknown-input")
	cfg, e := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
	host, portText, e := net.SplitHostPort(address)
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.ParseUint(portText, 10, 16)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.Host, cfg.ConnConfig.Port, cfg.ConnConfig.User, cfg.ConnConfig.Password = host, uint16(port), p.player.login, p.player.loginPool.Config().ConnConfig.Password
	cfg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	observed := &playerRetailTraceUOW{inner: composition.NewGuardedUnitOfWork(operationsDB.NewUnitOfWork(manager), saved.Identity, time.Now)}
	switcher.override = observed
	switcher.calls = 0
	response := p.player.call("POST", "/api/dreamecho/v1/timeline-branches/"+p.scope.BranchID+"/turns", string(raw), "player_retail_tcp_unknown_01")
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual PostgreSQL COMMIT frame was not dropped")
	}
	if response.Code != 503 || !strings.Contains(response.Body.String(), "DREAMECHO_OPERATION_UNKNOWN_OUTCOME") || strings.Contains(response.Body.String(), "runId") || strings.Contains(response.Body.String(), "reservedCredits") {
		t.Fatal("unknown TxA leaked accepted resources/body", response.Code, response.Body.String())
	}
	if switcher.calls != 1 || observed.callbacks != 1 || observed.pid == 0 || observed.login != p.player.login {
		t.Fatal("unknown admission used successor UOW or changed actual login", switcher.calls, observed.callbacks, observed.pid, observed.login)
	}
	assertPlayerRetailOneHold(t, p)
	before := retailFinancialCounts(t, p.player)
	var run, outcome string
	if e = p.op.pool.QueryRow(context.Background(), `SELECT a.run_id,c.business_outcome FROM dreamecho_commerce.player_turn_admissions a JOIN dreamecho_interaction.turn_controls c USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)WHERE a.tenant_id=$1`, p.scope.TenantID).Scan(&run, &outcome); e != nil || outcome != "OPEN" {
		t.Fatal("unknown admission was refunded or terminalized", run, outcome, e)
	}
	// Explicit fresh read of the original is separate from the unknown TxA. It
	// cannot mint a permit, dispatch a provider or perform another reservation.
	switcher.override = nil
	fp, e := core.RequestFingerprint(p.scope, core.AcceptCommand{RequestJSON: raw})
	if e != nil {
		t.Fatal(e)
	}
	query, _ := json.Marshal(map[string]any{"kind": "idempotency_key", "operationType": "turn.create", "targetId": p.scope.BranchID, "originalIdempotencyKey": "player_retail_tcp_unknown_01", "payloadHash": fp})
	recovered := decodeContentHTTP(t, p.player.call("POST", "/api/dreamecho/v1/operation-recovery-queries", string(query), ""), 200)
	if recovered["kind"] != "located" || recovered["runId"] != run || before != retailFinancialCounts(t, p.player) {
		t.Fatal("fresh original query created funding or lost original", recovered)
	}
	assertPlayerRetailOneHold(t, p)
	closed := decodeContentHTTP(t, p.player.call("POST", "/api/dreamecho/v1/runs/"+run+"/cancellations", `{"reason":"user_requested"}`, "player_retail_after_unknown_cancel_01"), 200)
	if closed["status"] != "cancelled" {
		t.Fatal("known-negative after original read did not close")
	}
	var held, released string
	if e = p.op.pool.QueryRow(context.Background(), `SELECT held_units::text,released_units::text FROM dreamecho_commerce.reservations WHERE tenant_id=$1`, p.scope.TenantID).Scan(&held, &released); e != nil || held != "0" || released != "7" {
		t.Fatal("verified known-negative did not release original wallet hold", held, released, e)
	}
	t.Log("Actual COMMIT reply dropped; exact assigned login/PID/oneTxA/no hidden successor; fresh original precedes known-negative refund", observed.pid)
}
