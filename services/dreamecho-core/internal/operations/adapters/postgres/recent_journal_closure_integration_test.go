//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type recentJournalClosureProbe struct {
	inner    ports.UnitOfWork
	observer string
	fired    atomic.Bool
}

func (u *recentJournalClosureProbe) Within(ctx context.Context, s domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	return u.inner.Within(ctx, s, func(ctx context.Context) error {
		if err := fn(ctx); err != nil {
			return err
		}
		if u.fired.Load() {
			return nil
		}
		tx, err := platform.Session(ctx)
		if err != nil {
			return err
		}
		var prior string
		if err = tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&prior); err != nil {
			return err
		}
		if prior != "" {
			return nil
		}
		var marker string
		err = platform.WithinObserver(ctx, u.observer, func(inner context.Context) error {
			return tx.QueryRow(inner, `SELECT generation_grant_id FROM dreamecho_memory.recent_first_acquisitions WHERE creation_xid=pg_current_xact_id() AND observer_id=$1 ORDER BY observation_id,purpose LIMIT 1`, u.observer).Scan(&marker)
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// Run deferred closures in their public scope: 0076 intentionally refuses
		// switching from one bound actor while closing other actors' markers.
		if _, err = tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			return err
		}
		err = platform.WithinObserver(ctx, u.observer, func(inner context.Context) error {
			var raw []byte
			var head int64
			if e := tx.QueryRow(inner, `SELECT to_jsonb(g) FROM dreamecho_memory.source_grants g WHERE g.record_id=$1`, marker).Scan(&raw); e != nil {
				return e
			}
			if e := tx.QueryRow(inner, `SELECT head FROM dreamecho_memory.projection_clocks WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&head); e != nil {
				return e
			}
			if _, e := tx.Exec(inner, `SAVEPOINT journal_revoke_probe`); e != nil {
				return e
			}
			tag, e := tx.Exec(inner, `DELETE FROM dreamecho_memory.source_grants WHERE record_id=$1`, marker)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return errors.New("real generation grant not deleted")
			}
			_, probe := tx.Exec(inner, `INSERT INTO dreamecho_memory.source_grants SELECT * FROM jsonb_populate_record(NULL::dreamecho_memory.source_grants,$1::jsonb)`, raw)
			var pe *pgconn.PgError
			if !errors.As(probe, &pe) || pe.Code != "23514" || pe.Message != "Recent first permission/acquisition cannot be recreated or widened" {
				return fmt.Errorf("same-Tx restored grant was not rejected: %v", probe)
			}
			if _, e = tx.Exec(inner, `ROLLBACK TO SAVEPOINT journal_revoke_probe`); e != nil {
				return e
			}
			var count int
			var after int64
			var complete bool
			e = tx.QueryRow(inner, `SELECT (SELECT count(*) FROM dreamecho_memory.source_grants WHERE record_id=$1),(SELECT head FROM dreamecho_memory.projection_clocks WHERE tenant_id=$2 AND principal_id=$3 AND region=$4 AND instance_id=$5 AND branch_id=$6),(SELECT dreamecho_memory.recent_first_acquisition_complete(a) FROM dreamecho_memory.recent_first_acquisitions a WHERE a.generation_grant_id=$1 AND a.creation_xid=pg_current_xact_id())`, marker, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&count, &after, &complete)
			if e != nil {
				return e
			}
			if count != 1 || after != head || !complete {
				return fmt.Errorf("probe rollback changed grant/clock/closure: %d %d %d %v", count, head, after, complete)
			}
			return nil
		})
		if err != nil {
			return err
		}
		var restored string
		if err = tx.QueryRow(ctx, `SELECT coalesce(current_setting('dreamecho.observer_id',true),'')`).Scan(&restored); err != nil {
			return err
		}
		if restored != prior {
			return errors.New("observer not restored")
		}
		u.fired.Store(true)
		return nil
	})
}

func TestRecentFirstJournalImmediateClosureActualPostgres(t *testing.T) {
	a := newRecentV5HTTP(t)
	entry := privatePlaytestHTTPValue(t, a.f.player.call("GET", "/api/dreamecho/v1/world-instances/"+a.scope.InstanceID+"/entry-view", "", ""), 200)
	audience := entry["outputAudience"].(map[string]any)["participantCharacterIds"].([]any)
	if len(audience) == 0 {
		t.Fatal("actual entry has no observer")
	}
	turn := recentV5Turn(t, a)
	probe := &recentJournalClosureProbe{inner: a.f.fault.inner, observer: audience[0].(string)}
	a.f.fault.inner = probe
	a.run(t, turn)
	if !probe.fired.Load() {
		t.Fatal("actual current-XID first marker was not exercised")
	}
	_, admissions, permissions := recentCounts(t, a)
	if admissions == 0 || permissions != 0 {
		t.Fatalf("actual admissions=%d initial PERMISSION journal=%d", admissions, permissions)
	}
}
