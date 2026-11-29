//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	adapter "dreamecho.local/core/internal/operations/adapters/postgres"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func routingServiceLostAck(t *testing.T, f *routingServiceFixture) (*routingServiceFixture, *routingServiceTracedUOW, <-chan struct{}) {
	t.Helper()
	cfg := f.actual.x.f.execution.Config().Copy()
	address, dropped := policyDropCommitReply(t, cfg.ConnConfig.Host, cfg.ConnConfig.Port)
	host, portText, e := net.SplitHostPort(address)
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.ParseUint(portText, 10, 16)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.Host, cfg.ConnConfig.Port = host, uint16(port)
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
	trace := &routingServiceTracedUOW{inner: adapter.NewUnitOfWork(manager)}
	return routingServiceForActual(t, f.actual, trace), trace, dropped
}

func routingServiceAssertLostAck(t *testing.T, u *routingServiceTracedUOW, dropped <-chan struct{}, k domain.Knowledge, e error) {
	t.Helper()
	if k != domain.Reconciling || !errors.Is(e, core.ErrReconciliationRequired) {
		t.Fatal("actual lost COMMIT reply must remain finite reconciliation", k, e)
	}
	select {
	case <-dropped:
	case <-time.After(time.Second):
		t.Fatal("proxy did not observe and discard the actual PostgreSQL COMMIT acknowledgement")
	}
	if u.calls.Load() != 1 || len(u.backends) != 1 || u.backends[0] <= 0 {
		t.Fatal("unknown acknowledgement started a successor caller UOW", u.calls.Load(), u.backends)
	}
}

func TestCoreRoutingServiceCommitAcknowledgementLossWithholdsBodiesAndStartsNoSuccessor(t *testing.T) {
	for _, kind := range []string{"admission", "evidence"} {
		t.Run(kind, func(t *testing.T) {
			f := newRoutingServiceFixture(t, "0")
			var q domain.RoutingAttemptOriginalQuery
			if kind == "evidence" {
				q = f.admit(t).OriginalQuery
			}
			before := f.protectedSnapshot(t)
			uncertain, trace, dropped := routingServiceLostAck(t, f)
			if kind == "admission" {
				out, e := uncertain.service.Admit(context.Background(), uncertain.authority, uncertain.raw)
				routingServiceAssertLostAck(t, trace, dropped, out.Knowledge, e)
				if out.Original != nil || out.CreatedInThisTransaction || out.OriginalQuery.AttemptID != f.request.AttemptID || out.OriginalQuery.RequestFingerprint == "" {
					t.Fatal("unknown admission exposed callback body/creation fact or lost exact locator")
				}
				q = out.OriginalQuery
			} else {
				command := core.RoutingFixtureEvidenceCommand{OriginalQuery: q, EvidenceID: typed("operation", t.Name()+"evidence"), EventID: typed("operation", t.Name()+"event"), Scenario: "executed_complete"}
				out, e := uncertain.service.RecordFixtureEvidence(context.Background(), uncertain.authority, command)
				routingServiceAssertLostAck(t, trace, dropped, out.Knowledge, e)
				if out.Receipt != nil || out.Health != nil || out.EvidenceID != command.EvidenceID || out.EventID != command.EventID || out.OriginalQuery != q {
					t.Fatal("unknown evidence exposed actual body or discarded reconciliation locators")
				}
				var outcomes, events int
				if e := f.actual.x.f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_operations.performance_attempt_outcomes WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_operations.performance_circuit_events WHERE tenant_id=$1)`, f.authority.Scope.TenantID).Scan(&outcomes, &events); e != nil || outcomes != 1 || events != 1 {
					t.Fatal("lost acknowledgement did not preserve exactly one actually committed evidence/event", outcomes, events, e)
				}
			}
			f.assertRoutingRows(t, 1, 1)
			if !routingServiceSameJSON(t, before, f.protectedSnapshot(t)) {
				t.Fatal("lost reply changed protected customer/task/source state")
			}
			// Recovery is an explicit caller action on the independent healthy service.
			recovered, e := f.service.InspectOriginal(context.Background(), f.authority, q)
			if e != nil || recovered.Knowledge != domain.Committed || recovered.Result == nil || recovered.Result.Kind != "located" {
				t.Fatal("explicit readonly reconciliation lost durable original", e)
			}
			if trace.calls.Load() != 1 {
				t.Fatal("recovery silently reused uncertain service")
			}
		})
	}
}

func TestCoreRoutingServiceReadAcknowledgementLossWithholdsPreparedBodies(t *testing.T) {
	for _, kind := range []string{"original", "current"} {
		t.Run(kind, func(t *testing.T) {
			f := newRoutingServiceFixture(t, "0")
			q := f.admit(t).OriginalQuery
			uncertain, trace, dropped := routingServiceLostAck(t, f)
			if kind == "original" {
				out, e := uncertain.service.InspectOriginal(context.Background(), uncertain.authority, q)
				routingServiceAssertLostAck(t, trace, dropped, out.Knowledge, e)
				if out.Result != nil {
					t.Fatal("read acknowledgement loss exposed prepared original")
				}
			} else {
				out, e := uncertain.service.ReadCurrent(context.Background(), uncertain.authority, q)
				routingServiceAssertLostAck(t, trace, dropped, out.Knowledge, e)
				if out.Current != nil {
					t.Fatal("read acknowledgement loss exposed prepared current")
				}
			}
			f.assertRoutingRows(t, 1, 1)
		})
	}
}
