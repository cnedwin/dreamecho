//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	platform "dreamecho.local/core/platform/postgres"
)

// A presentation reads entry ingress and later another source; a learning writer
// must wait at the shared branch barrier before it can hold any source rows.
func TestPresentationReadLineageAcceptanceActualPostgres(t *testing.T) {
	t.Run("parallel_reader_learning", TestPresentationReadLineageSerializesLearningSources)
	t.Run("generation_paused", TestReadLineageDoesNotRequireGenerationReady)
}

func TestPresentationReadLineageSerializesLearningSources(t *testing.T) {
	f := newLineageFixture(t)
	var first, second string
	f.within(func(ctx context.Context) error {
		a, e := f.source(ctx, "read-lineage-ingress")
		if e != nil {
			return e
		}
		b, e := f.source(ctx, "read-lineage-delivery")
		first, second = a.SourceID, b.SourceID
		return e
	})
	done := make(chan error, 1)
	pid := make(chan int, 1)
	f.within(func(ctx context.Context) error {
		if _, e := f.service.LockReadLineage(ctx, f.owner); e != nil {
			return e
		}
		if _, e := f.service.ReadSource(ctx, f.owner, first); e != nil {
			return e
		}
		go func() {
			_, e := f.manager.Within(context.Background(), f.scope, func(w context.Context) error {
				tx, _ := platform.Session(w)
				var p int
				if e := tx.QueryRow(w, `SELECT pg_backend_pid()`).Scan(&p); e != nil {
					return e
				}
				pid <- p
				if _, e := f.service.LockGovernance(w, f.owner); e != nil {
					return e
				}
				_, e := tx.Exec(w, `SELECT source_id FROM dreamecho_memory.sources WHERE source_id=ANY($1::text[]) ORDER BY source_id FOR UPDATE`, []string{first, second})
				return e
			})
			done <- e
		}()
		p := <-pid
		tx, _ := platform.Session(ctx)
		deadline := time.Now().Add(2 * time.Second)
		blocked := false
		for time.Now().Before(deadline) {
			if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=$1 AND NOT granted)`, p).Scan(&blocked); e != nil {
				return e
			}
			if blocked {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if !blocked {
			return errors.New("learning writer did not wait for read branch barrier")
		}
		if _, e := tx.Exec(ctx, `SELECT source_id FROM dreamecho_memory.sources WHERE source_id=ANY($1::text[]) ORDER BY source_id FOR UPDATE NOWAIT`, []string{first, second}); e != nil {
			return e
		}
		_, e := f.service.ReadSource(ctx, f.owner, second)
		return e
	})
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("learning writer did not finish after reader committed")
	}
}

func TestReadLineageDoesNotRequireGenerationReady(t *testing.T) {
	f := newLineageFixture(t)
	f.within(func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `UPDATE dreamecho_memory.governance_controls SET generation_ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, f.owner.TenantID, f.owner.PrincipalID, f.owner.Region, f.owner.InstanceID, f.owner.BranchID)
		return e
	})
	f.within(func(ctx context.Context) error { _, e := f.service.LockReadLineage(ctx, f.owner); return e })
}
