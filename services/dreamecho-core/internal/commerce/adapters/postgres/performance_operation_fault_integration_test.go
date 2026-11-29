//go:build integration

package postgres

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync/atomic"
	"testing"

	"dreamecho.local/core/internal/commerce/domain"
	content "dreamecho.local/core/internal/content/application/facade"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Real wire fault: PostgreSQL executes COMMIT, then its actual reply is lost.
// This wrapper supplies no query result and performs no transaction itself.
type operationCommitAckConn struct {
	net.Conn
	armed, fired  *atomic.Bool
	input, output []byte
	terminal      error
}

func (c *operationCommitAckConn) Read(dst []byte) (int, error) {
	for len(c.output) == 0 {
		for len(c.input) >= 5 {
			size := int(binary.BigEndian.Uint32(c.input[1:5]))
			if size < 4 || size > 4*1024*1024 {
				return 0, io.ErrUnexpectedEOF
			}
			total := size + 1
			if len(c.input) < total {
				break
			}
			if c.input[0] == 'C' && string(c.input[5:total]) == "COMMIT\x00" && c.armed.CompareAndSwap(true, false) {
				c.fired.Store(true)
				c.input = nil
				c.terminal = io.EOF
				_ = c.Conn.Close()
				break
			}
			c.output = append(c.output, c.input[:total]...)
			c.input = c.input[total:]
		}
		if len(c.output) > 0 {
			break
		}
		if c.terminal != nil {
			return 0, c.terminal
		}
		buffer := make([]byte, 8192)
		n, e := c.Conn.Read(buffer)
		if n > 0 {
			c.input = append(c.input, buffer[:n]...)
		}
		if e != nil {
			c.terminal = e
		}
	}
	n := copy(dst, c.output)
	c.output = c.output[n:]
	return n, nil
}
func operationUnknownManager(t *testing.T, x *operationFixture) (*platform.Manager, *atomic.Bool, *atomic.Bool) {
	t.Helper()
	armed, fired := new(atomic.Bool), new(atomic.Bool)
	config := x.f.core.Config().Copy()
	config.ConnConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		connection, e := (&net.Dialer{}).DialContext(ctx, network, address)
		if e != nil {
			return nil, e
		}
		return &operationCommitAckConn{Conn: connection, armed: armed, fired: fired}, nil
	}
	pool, e := pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	manager, e := platform.NewManager(pool, platform.DefaultOptions())
	if e != nil {
		t.Fatal(e)
	}
	return manager, armed, fired
}
func operationPGScope(x *operationFixture) platform.Scope {
	return platform.Scope{TenantID: x.actor.TenantID, PrincipalID: x.actor.PrincipalID, Region: x.actor.Region}
}

func TestPerformanceOperationStorageRealCommitAckLossNeverReprocuresAdmission(t *testing.T) {
	performanceIsolateSchemaMutation(t)
	x := operationActualFixture(t, 7, []domain.PerformanceQuotaSnapshot{operationHardRule()})
	seedOperationWallet(t, x)
	manager, armed, fired := operationUnknownManager(t, x)
	calls := 0
	k, e := manager.Within(context.Background(), operationPGScope(x), func(ctx context.Context) error {
		calls++
		if e := operationAdmitInside(t, x, ctx); e != nil {
			return e
		}
		armed.Store(true)
		return nil
	})
	if e == nil || k != platform.UnknownCommit || !fired.Load() || calls != 1 {
		t.Fatalf("real lost acknowledgement was treated as known: %s %v fired%v calls%d", k, e, fired.Load(), calls)
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1`); n != 1 {
		t.Fatal("actual server did not commit original")
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND held_units=7`); n != 1 {
		t.Fatal("unknown admission released its paid hold")
	}
	// Immutable recovery/replay is independent of fresh policy/account/usage
	// availability. All relation renames are only this owned disposable DB.
	for _, table := range []string{"dreamecho_operations.performance_policy_heads", "dreamecho_commerce.performance_account_controls", "dreamecho_commerce.performance_quota_buckets"} {
		if _, e := x.f.admin.Exec(context.Background(), `ALTER TABLE `+table+` RENAME TO `+table[stringsLastDot(table)+1:]+`_offline`); e != nil {
			t.Fatal(e)
		}
		defer func(table string) {
			if _, e := x.f.admin.Exec(context.Background(), `ALTER TABLE `+table+`_offline RENAME TO `+table[stringsLastDot(table)+1:]); e != nil {
				t.Error(e)
			}
		}(table)
	}
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		before, e := NewPerformanceOperationStore().FindPerformanceAdmissionByKey(ctx, x.actor, x.command.IdempotencyKey)
		if e != nil {
			return e
		}
		if !before.Located {
			t.Fatal("unknown original not located")
		}
		again, e := x.service.Accept(ctx, x.actor, x.command, x.approved)
		if e != nil {
			return e
		}
		if again.Receipt.OperationID != before.Record.Write.Receipt.OperationID {
			t.Fatal("unknown exact replay procured a new operation")
		}
		return nil
	})
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1`); n != 1 {
		t.Fatal("unknown admission duplicated reservation")
	}
}
func stringsLastDot(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '.' {
			return i
		}
	}
	return -1
}

func TestPerformanceOperationStorageRealTerminalCommitAckLossRecoversBodylessOriginal(t *testing.T) {
	x := operationActualFixture(t, 7, []domain.PerformanceQuotaSnapshot{operationHardRule()})
	seedOperationWallet(t, x)
	operationAdmit(t, x)
	worker := operationWorker(x)
	var result domain.PerformanceGeneratedResultReference
	var manifest string
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		r, _, h, e := operationResultSource(t, x, ctx)
		if e != nil {
			return e
		}
		result, manifest = r, h
		c, e := x.service.PrepareResult(ctx, worker, r, h)
		if e == nil {
			worker.ControlVersion = c.ControlVersion
		}
		return e
	})
	manager, armed, fired := operationUnknownManager(t, x)
	var prepared domain.PersistPerformanceTerminal
	calls := 0
	k, e := manager.Within(context.Background(), operationPGScope(x), func(ctx context.Context) error {
		calls++
		inputRef := x.admission.Admission.Body.InputSource
		input, e := x.content.Read(ctx, sourceWorkerActor(worker, "worker_input"), content.GenerationSourceReference{OwnerScopeHash: inputRef.OwnerScopeHash, SourceID: inputRef.SourceID, SourceRevision: inputRef.SourceRevision, ContentHash: inputRef.ContentHash})
		if e != nil {
			return e
		}
		r := result.Source
		output, e := x.content.Read(ctx, sourceWorkerActor(worker, "worker_result"), content.GenerationSourceReference{OwnerScopeHash: r.OwnerScopeHash, SourceID: r.SourceID, SourceRevision: r.SourceRevision, ContentHash: r.ContentHash})
		if e != nil {
			return e
		}
		iw, rw := sourceCommerceWitness(input), sourceCommerceWitness(output)
		prepared, e = x.service.PrepareTerminal(ctx, worker, domain.ApprovedPerformanceTerminal{Kind: "committed", Input: iw, Result: &result, ResultWitness: &rw, GenerationManifestHash: manifest, CanonicalResultJSON: output.CanonicalBody})
		if e != nil {
			return e
		}
		if _, e = x.service.CommitPrepared(ctx, worker, prepared); e != nil {
			return e
		}
		armed.Store(true)
		return nil
	})
	if e == nil || k != platform.UnknownCommit || !fired.Load() || calls != 1 {
		t.Fatalf("terminal lost real COMMIT reply was not unknown: %s %v", k, e)
	}
	if _, e = x.f.admin.Exec(context.Background(), `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`, worker.TenantID, worker.PrincipalID, worker.Region); e != nil {
		t.Fatal(e)
	}
	prepared.Approved.CanonicalResultJSON = nil // Original recovery never needs raw candidate bytes.
	quoteCommit(t, x.f, x.quoteActor, func(ctx context.Context) error {
		query := domain.PerformanceTerminalOriginalQuery{OwnerScopeHash: x.admission.Receipt.OwnerScopeHash, OperationID: worker.OperationID, AdmissionContentHash: x.admission.Receipt.AdmissionContentHash, AdmissionRequestFingerprint: x.admission.Receipt.RequestFingerprint}
		original, e := x.service.InspectWorkerTerminal(ctx, worker, query)
		if e != nil {
			return e
		}
		if !original.Located || original.Record.TerminalHash != prepared.Record.TerminalHash {
			t.Fatal("unknown terminal original lost")
		}
		replay, e := x.service.CommitPrepared(ctx, worker, prepared)
		if e != nil {
			return e
		}
		if replay.Metadata.ContentHash != original.Record.TerminalHash {
			t.Fatal("terminal replay changed immutable receipt")
		}
		return nil
	})
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.ledger_transactions WHERE tenant_id=$1`); n != 2 {
		t.Fatalf("unknown terminal capture repeated: %d transactions", n)
	}
	if n := operationCount(t, x, `SELECT count(*)FROM dreamecho_commerce.account_holds WHERE tenant_id=$1 AND held_units<>0`); n != 0 {
		t.Fatal("durably captured unknown terminal still held money")
	}
}
