//go:build integration

package postgres_test

import (
	"context"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuthorGenerationReadinessHTTPRealLostCommitReplyStopsBeforeAnyProbe(t *testing.T) {
	var nth *retailNthUOW
	var config *core.PublicCoreConfig
	_, author, _, _ := retailAuthorHTTP(t, "generation-readiness-real-wire-loss", func(c *core.PublicCoreConfig) {
		configureAuthorGenerationHTTP(t, c)
		nth = &retailNthUOW{inner: c.UnitOfWork}
		c.UnitOfWork = nth
		config = c
	})
	before := authorGenerationReadinessCounts(t, author)
	moneyBefore := retailFinancialCounts(t, author)
	pg, e := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	address, dropped := policyDropCommitReply(t, pg.ConnConfig.Host, pg.ConnConfig.Port)
	host, portText, e := net.SplitHostPort(address)
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.ParseUint(portText, 10, 16)
	if e != nil {
		t.Fatal(e)
	}
	pg.ConnConfig.Host, pg.ConnConfig.Port, pg.ConnConfig.User, pg.ConnConfig.Password = host, uint16(port), author.login, author.loginPool.Config().ConnConfig.Password
	pg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(context.Background(), pg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	nth.override = composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(manager), config.Identity, time.Now)
	nth.calls, nth.target = 0, 1
	response := author.call("GET", "/api/dreamecho/v1/authoring-performance-generation-readiness", "", "")
	problem := decodeContentHTTP(t, response, 503)
	if problem["errorCode"] != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || problem["retryable"] != false || nth.calls != 1 {
		t.Fatal("real COMMIT loss triggered retry, probe or knownfailure", problem, nth.calls)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual PostgreSQL COMMIT response was not dropped")
	}
	nth.override = nil
	decodeContentHTTP(t, author.call("GET", "/api/dreamecho/v1/authoring-performance-generation-readiness", "", ""), 200)
	after := authorGenerationReadinessCounts(t, author)
	for table, count := range before {
		if after[table] != count {
			t.Fatal("unknown readonly knowledge changed businessstate", table, count, after[table])
		}
	}
	if after := retailFinancialCounts(t, author); after != moneyBefore {
		t.Fatal("readonly unknown changed money/quota/dispatch", moneyBefore, after)
	}
}
