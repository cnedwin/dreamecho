//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	composition "dreamecho.local/core/internal/operations/adapters/composition"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type retailNthUOW struct {
	inner, override ports.UnitOfWork
	calls, target   int
}

func (u *retailNthUOW) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	if u.override != nil && u.calls == u.target {
		return u.override.Within(ctx, scope, fn)
	}
	return u.inner.Within(ctx, scope, fn)
}

func TestPerformanceRetailQuoteHTTPRealLostCommitReplyIsUnknownWithoutProbeOrResend(t *testing.T) {
	var nth *retailNthUOW
	var config *core.PublicCoreConfig
	_, author, _, _ := retailAuthorHTTP(t, "retail-real-unknown", func(c *core.PublicCoreConfig) {
		nth = &retailNthUOW{inner: c.UnitOfWork}
		c.UnitOfWork = nth
		config = c
	})
	raw := retailScratchRequest(t, author)
	before := retailFinancialCounts(t, author)
	pg, err := pgxpool.ParseConfig(os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	address, dropped := policyDropCommitReply(t, pg.ConnConfig.Host, pg.ConnConfig.Port)
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	pg.ConnConfig.Host, pg.ConnConfig.Port, pg.ConnConfig.User, pg.ConnConfig.Password = host, uint16(port), author.login, author.loginPool.Config().ConnConfig.Password
	pg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), pg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	manager, err := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	nth.override = composition.NewGuardedUnitOfWork(adapter.NewUnitOfWork(manager), config.Identity, time.Now)
	nth.calls, nth.target = 0, 2
	key := "retail_real_unknown_original_01"
	unknown := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), key)
	if unknown.Code != 503 || !strings.Contains(unknown.Body.String(), "DREAMECHO_OPERATION_UNKNOWN_OUTCOME") || nth.calls != 2 {
		t.Fatal("unknown triggered probe/retry", unknown.Code, nth.calls, unknown.Body.String())
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("actual PostgreSQL COMMIT reply was not dropped")
	}
	nth.override = nil
	command, err := config.PerformanceQuotes.DecodeCreate(raw, key, "authoring_performance_quote.create")
	if err != nil {
		t.Fatal(err)
	}
	query, _ := json.Marshal(map[string]any{"operationType": command.OperationType, "targetId": command.TargetID, "idempotencyKey": key, "requestFingerprint": command.RequestFingerprint, "ownerScopeHash": command.Request.OwnerScopeHash})
	read := author.call("POST", "/api/dreamecho/v1/authoring-performance-quote-original-read-queries", string(query), "")
	decodeContentHTTP(t, read, 200)
	replay := author.call("POST", "/api/dreamecho/v1/authoring-performance-quotes", string(raw), key)
	if replay.Code != 201 || replay.Body.String() != read.Body.String() {
		t.Fatal("replay changed durable unknown quote", replay.Code, replay.Body.String())
	}
	var quotes, commands int
	if err = author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_retail_quote_commands WHERE tenant_id=$1)`, author.scope.TenantID).Scan(&quotes, &commands); err != nil || quotes != 1 || commands != 1 {
		t.Fatal(quotes, commands, err)
	}
	if after := retailFinancialCounts(t, author); after != before {
		t.Fatal("unknown quote changed money/usage/dispatch", before, after)
	}
}
