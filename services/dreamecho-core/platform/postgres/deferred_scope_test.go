package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
)

func TestDeferredScopeStageValidation(t *testing.T) {
	p := Scope{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "test", InstanceID: "de_instance_00000000000000000000000000", BranchID: "de_branch_00000000000000000000000000"}
	c := p
	c.BranchID = "de_branch_00000000000000000000000001"
	s := &transactionSession{scope: p}
	s.active.Store(true)
	ctx := context.WithValue(context.Background(), sessionKey{}, s)
	if err := StageDeferredScope(ctx, p, c); err != nil {
		t.Fatal(err)
	}
	if err := StageDeferredScope(ctx, p, c); err == nil {
		t.Fatal("duplicate staging accepted")
	}
	s.active.Store(false)
	if err := StageDeferredScope(ctx, p, c); err == nil {
		t.Fatal("expired session accepted")
	}
}

func TestDeferredScopeRejectsInvalidAndOutstanding(t *testing.T) {
	p := Scope{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "test", InstanceID: "de_instance_00000000000000000000000000", BranchID: "de_branch_00000000000000000000000000"}
	c := p
	c.BranchID = "de_branch_00000000000000000000000001"
	for _, bad := range []Scope{p, {TenantID: p.TenantID, PrincipalID: p.PrincipalID, Region: p.Region, InstanceID: p.InstanceID, BranchID: c.BranchID, ObserverID: "de_character_00000000000000000000000000"}, {TenantID: p.TenantID, PrincipalID: p.PrincipalID, Region: "other", InstanceID: p.InstanceID, BranchID: c.BranchID}} {
		s := &transactionSession{scope: p}
		s.active.Store(true)
		if err := StageDeferredScope(context.WithValue(context.Background(), sessionKey{}, s), p, bad); err == nil {
			t.Fatal("invalid target accepted", bad)
		}
	}
	s := &transactionSession{scope: p}
	s.active.Store(true)
	ctx := context.WithValue(context.Background(), sessionKey{}, s)
	if err := StageDeferredScope(ctx, p, c); err != nil {
		t.Fatal(err)
	}
	if !s.begin() {
		t.Fatal("active operation rejected")
	}
	if _, err := s.finish(); err != errOutstandingSQL {
		t.Fatalf("pending operation: %v", err)
	}
	if s.begin() {
		t.Fatal("operation accepted after finish")
	}
	s.end()
}

type blockedExecTx struct {
	pgx.Tx
	entered chan struct{}
	release chan struct{}
}

func (x *blockedExecTx) Exec(ctx context.Context, q string, args ...any) (pgconn.CommandTag, error) {
	close(x.entered)
	<-x.release
	return pgconn.CommandTag{}, nil
}

type blockedScanRow struct {
	entered chan struct{}
	release chan struct{}
}

func (x *blockedScanRow) Scan(...any) error { close(x.entered); <-x.release; return nil }

type blockedScanTx struct {
	pgx.Tx
	row *blockedScanRow
}

func (x *blockedScanTx) QueryRow(context.Context, string, ...any) pgx.Row { return x.row }
func TestDeferredScopeRejectsInflightExecAndScan(t *testing.T) {
	p := Scope{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "test", InstanceID: "de_instance_00000000000000000000000000", BranchID: "de_branch_00000000000000000000000000"}
	c := p
	c.BranchID = "de_branch_00000000000000000000000001"
	for _, mode := range []string{"exec", "scan"} {
		t.Run(mode, func(t *testing.T) {
			entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			s := &transactionSession{scope: p}
			s.active.Store(true)
			if mode == "exec" {
				s.tx = &blockedExecTx{entered: entered, release: release}
			} else {
				s.tx = &blockedScanTx{row: &blockedScanRow{entered: entered, release: release}}
			}
			ctx := context.WithValue(context.Background(), sessionKey{}, s)
			if e := StageDeferredScope(ctx, p, c); e != nil {
				t.Fatal(e)
			}
			go func() {
				defer close(done)
				if mode == "exec" {
					_, _ = s.Exec(ctx, "blocked")
				} else {
					_ = s.QueryRow(ctx, "blocked").Scan()
				}
			}()
			<-entered
			if _, e := s.finish(); e != errOutstandingSQL {
				t.Errorf("inflight %s accepted: %v", mode, e)
			}
			close(release)
			<-done
		})
	}
}
func TestTrackedRowsNeverExposeConnection(t *testing.T) {
	r := &trackedRows{}
	if r.Conn() != nil {
		t.Fatal("raw connection exposed")
	}
}
