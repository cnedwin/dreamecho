//go:build integration

package postgres_test

import (
	"context"
	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"net"
	"strconv"
	"testing"
	"time"
)

func TestCoreAuthorRuntimeBusinessClosureActualCommitReplyLossRecoversOnlyReadonly(t *testing.T) {
	x, _, _, sender, b, done, calls := completionProbeStart(t)
	businessErase(t, x)
	cfg := x.f.execution.Config().Copy()
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
	host, pText, e := net.SplitHostPort(address)
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.ParseUint(pText, 10, 16)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.Host = host
	cfg.ConnConfig.Port = uint16(port)
	cfg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	manager, e := platform.NewManager(pool, platform.Options{LockTimeout: time.Second, StatementTimeout: 3 * time.Second, TransactionTimeout: 4 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	actual := &authorRuntimeConsumeUOW{normal: adapter.NewUnitOfWork(x.f.manager), fault: adapter.NewUnitOfWork(manager), armed: true}
	s := businessClosureService(t, x, actual, nil)
	v, e := s.CloseUnavailable(context.Background(), x.locator, "source_erased")
	if e == nil || v.Knowledge != domain.Reconciling || v.Terminal != nil || v.ExclusionHash != "" || v.Outcome != "unknown" || actual.faultCalls != 1 {
		t.Fatal("unknown COMMIT disclosed or followed up", v, e, actual.faultCalls)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("real server COMMIT reply was not withheld")
	}
	businessWaitResponse(t, b, done, sender, calls)
	businessAssertReleased(t, x, "7")
	before := completionProbeFinancial(t, x)
	actual.armed = false
	fresh := businessClosureService(t, x, actual, nil)
	stored, e := fresh.InspectOriginal(context.Background(), x.locator)
	if e != nil || stored.Knowledge != domain.Committed || stored.Terminal == nil || stored.Outcome != "already_terminal" || completionProbeFinancial(t, x) != before || actual.faultCalls != 1 || calls() != 1 {
		t.Fatal("explicit original read changed/rebought closed operation", stored, e, actual.faultCalls, calls())
	}
}
