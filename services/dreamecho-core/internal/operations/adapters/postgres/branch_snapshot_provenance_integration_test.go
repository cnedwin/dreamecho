//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Real World entry and canonical event-0 snapshot; no provenance is test-seeded.
func TestBranchSnapshotProvenanceActualPostgres(t *testing.T) {
	a := newRecentV5HTTP(t)
	s := a.scope
	scope := platform.Scope{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Region: s.Region, InstanceID: s.InstanceID, BranchID: s.BranchID}
	// This must run before consulting the proposed table: the current actual
	// security defect is acceptance of a forged future snapshot, not a missing table.
	t.Run("raw_core_future_snapshot_denied", func(t *testing.T) {
		var attempted error
		var affected int64
		k, e := a.f.bootstrap.Within(context.Background(), scope, func(ctx context.Context) error {
			tx, err := platform.Session(ctx)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "SAVEPOINT forge_snapshot"); err != nil {
				return err
			}
			tag, probeErr := tx.Exec(ctx, `INSERT INTO dreamecho_world.branch_fork_snapshots(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash,runtime_state) SELECT tenant_id,principal_id,region,instance_id,branch_id,1,state_hash,runtime_state FROM dreamecho_world.branch_fork_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID)
			attempted = probeErr
			affected = tag.RowsAffected()
			if _, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT forge_snapshot"); err != nil {
				return err
			}
			return nil
		})
		if e != nil || k != platform.Committed {
			t.Fatal("forge probe transaction", k, e)
		}
		var pg *pgconn.PgError
		if !errors.As(attempted, &pg) || pg.Code != "42501" {
			t.Fatalf("direct future snapshot must be denied with 42501; error=%v rows=%d", attempted, affected)
		}
		var count int
		if e = a.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_world.branch_fork_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=1`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&count); e != nil || count != 0 {
			t.Fatal("forge rollback must leave no future snapshot", count, e)
		}
	})
	t.Run("canonical_capture_has_protected_same_identity_provenance", func(t *testing.T) {
		k, e := a.f.bootstrap.Within(context.Background(), scope, func(ctx context.Context) error {
			tx, err := platform.Session(ctx)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `SELECT dreamecho_world.capture_branch_fork_snapshot($1,$2,$3,$4,$5)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID)
			return err
		})
		if e != nil || k != platform.Committed {
			t.Fatal("legitimate Core capture", k, e)
		}
		var snapshots, proofs, matching int
		e = a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_world.branch_fork_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0),(SELECT count(*) FROM dreamecho_world.branch_snapshot_provenance WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0 AND captured_xid IS NOT NULL),(SELECT count(*) FROM dreamecho_world.branch_fork_snapshots s JOIN dreamecho_world.branch_snapshot_provenance p USING(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.event_sequence=0 AND p.captured_xid::text=s.xmin::text)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&snapshots, &proofs, &matching)
		if e != nil || snapshots != 1 || proofs != 1 || matching != 1 {
			t.Fatal("canonical snapshot and protected provenance must match", snapshots, proofs, matching, e)
		}
	})
	t.Run("scope_capture_rejects_other_branch", func(t *testing.T) {
		var probe error
		k, e := a.f.bootstrap.Within(context.Background(), scope, func(ctx context.Context) error {
			tx, err := platform.Session(ctx)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "SAVEPOINT wrong_capture"); err != nil {
				return err
			}
			_, probe = tx.Exec(ctx, `SELECT dreamecho_world.capture_branch_fork_snapshot($1,$2,$3,$4,$5)`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, a.f.author.id("branch", "foreign-snapshot"))
			_, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT wrong_capture")
			return err
		})
		var pg *pgconn.PgError
		if e != nil || k != platform.Committed || !errors.As(probe, &pg) || pg.Code != "42501" {
			t.Fatal("wrong scope capture must be denied", k, e, probe)
		}
	})
	t.Run("owner_and_unprivileged_role_boundary", func(t *testing.T) {
		var owner string
		var canLogin, privileged, forced bool
		e := a.f.author.pool.QueryRow(context.Background(), `SELECT r.rolname,r.rolcanlogin,r.rolsuper OR r.rolbypassrls OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication,c.relrowsecurity AND c.relforcerowsecurity FROM pg_class c JOIN pg_roles r ON r.oid=c.relowner WHERE c.oid=to_regclass('dreamecho_world.branch_snapshot_provenance')`).Scan(&owner, &canLogin, &privileged, &forced)
		if e != nil || owner != "dreamecho_branch_snapshot_gate" || canLogin || privileged || !forced {
			t.Fatal("protected no-login owner and forced RLS required", owner, canLogin, privileged, forced, e)
		}
		for _, role := range []string{"dreamecho_core", "dreamecho_runtime", "dreamecho_job_discovery"} {
			var insert, member bool
			e = a.f.author.pool.QueryRow(context.Background(), `SELECT has_table_privilege($1,'dreamecho_world.branch_snapshot_provenance','INSERT'),pg_has_role($1,'dreamecho_branch_snapshot_gate','MEMBER')`, role).Scan(&insert, &member)
			if e != nil || insert || member {
				t.Errorf("%s can insert provenance or assume gate: insert=%v member=%v error=%v", role, insert, member, e)
			}
		}
		var probe error
		k, e := a.f.bootstrap.Within(context.Background(), scope, func(ctx context.Context) error {
			tx, err := platform.Session(ctx)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "SAVEPOINT assume_gate"); err != nil {
				return err
			}
			_, probe = tx.Exec(ctx, "SET LOCAL ROLE dreamecho_branch_snapshot_gate")
			_, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT assume_gate")
			return err
		})
		var pg *pgconn.PgError
		if e != nil || k != platform.Committed || !errors.As(probe, &pg) || pg.Code != "42501" {
			t.Fatal(fmt.Sprintf("Core SET ROLE gate must fail 42501: knowledge=%v err=%v roleErr=%v", k, e, probe))
		}
	})
	t.Run("core_cannot_modify_provenance", func(t *testing.T) {
		var present int
		if err := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_world.branch_snapshot_provenance WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0`, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID).Scan(&present); err != nil || present != 1 {
			t.Fatal("actual protected proof required", present, err)
		}
		queries := []struct{ name, sql string }{
			{"insert", `INSERT INTO dreamecho_world.branch_snapshot_provenance(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash,captured_xid) SELECT tenant_id,principal_id,region,instance_id,branch_id,1,state_hash,pg_current_xact_id() FROM dreamecho_world.branch_fork_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0`},
			{"update", `UPDATE dreamecho_world.branch_snapshot_provenance SET state_hash=state_hash WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0`},
			{"delete", `DELETE FROM dreamecho_world.branch_snapshot_provenance WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0`},
		}
		for _, q := range queries {
			t.Run(q.name, func(t *testing.T) {
				var probe error
				k, e := a.f.bootstrap.Within(context.Background(), scope, func(ctx context.Context) error {
					tx, err := platform.Session(ctx)
					if err != nil {
						return err
					}
					if _, err = tx.Exec(ctx, "SAVEPOINT proof_write"); err != nil {
						return err
					}
					_, probe = tx.Exec(ctx, q.sql, s.TenantID, s.PrincipalID, s.Region, s.InstanceID, s.BranchID)
					_, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT proof_write")
					return err
				})
				var pg *pgconn.PgError
				if e != nil || k != platform.Committed || !errors.As(probe, &pg) || pg.Code != "42501" {
					t.Fatal("Core provenance mutation must fail 42501", q.name, k, e, probe)
				}
			})
		}
	})
	t.Run("historical_snapshot_without_proof_is_not_retroactively_attested", func(t *testing.T) {
		historical := newRecentV5HTTP(t)
		h := historical.scope
		admin, e := historical.f.author.pool.Begin(context.Background())
		if e != nil {
			t.Fatal(e)
		}
		defer admin.Rollback(context.Background())
		// Isolated disposable DB only: represent an old pre-provenance row.
		// Trigger bypass is transaction-local, used solely by test admin setup.
		if _, e = admin.Exec(context.Background(), `SET LOCAL session_replication_role = replica`); e != nil {
			t.Fatal("historical fixture admin setup", e)
		}
		tag, e := admin.Exec(context.Background(), `DELETE FROM dreamecho_world.branch_snapshot_provenance WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0`, h.TenantID, h.PrincipalID, h.Region, h.InstanceID, h.BranchID)
		if e != nil || tag.RowsAffected() != 1 {
			t.Fatal("historical fixture requires exactly one current provenance", tag.RowsAffected(), e)
		}
		if e = admin.Commit(context.Background()); e != nil {
			t.Fatal("historical fixture commit", e)
		}
		hs := platform.Scope{TenantID: h.TenantID, PrincipalID: h.PrincipalID, Region: h.Region, InstanceID: h.InstanceID, BranchID: h.BranchID}
		k, e := historical.f.bootstrap.Within(context.Background(), hs, func(ctx context.Context) error {
			tx, err := platform.Session(ctx)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `SELECT dreamecho_world.capture_branch_fork_snapshot($1,$2,$3,$4,$5)`, h.TenantID, h.PrincipalID, h.Region, h.InstanceID, h.BranchID)
			return err
		})
		if e == nil || k != platform.KnownNotCommitted {
			t.Fatal("existing unproven legacy snapshot must not be re-attested", k, e)
		}
		var snapshots, proofs int
		e = historical.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_world.branch_fork_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0),(SELECT count(*) FROM dreamecho_world.branch_snapshot_provenance WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0)`, h.TenantID, h.PrincipalID, h.Region, h.InstanceID, h.BranchID).Scan(&snapshots, &proofs)
		if e != nil || snapshots != 1 || proofs != 0 {
			t.Fatal("legacy original snapshot/proof changed", snapshots, proofs, e)
		}
	})
	t.Run("early_constraint_check_does_not_authorize_later_world_change", func(t *testing.T) {
		fresh := newRecentV5HTTP(t)
		h := fresh.scope
		admin, err := fresh.f.author.pool.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer admin.Rollback(context.Background())
		if _, err = admin.Exec(context.Background(), `SET LOCAL session_replication_role = replica`); err != nil {
			t.Fatal("isolated fixture setup", err)
		}
		for _, table := range []string{"dreamecho_world.branch_snapshot_provenance", "dreamecho_world.branch_fork_snapshots"} {
			tag, e := admin.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND event_sequence=0`, h.TenantID, h.PrincipalID, h.Region, h.InstanceID, h.BranchID)
			if e != nil || tag.RowsAffected() != 1 {
				t.Fatal("expected one isolated original", table, tag.RowsAffected(), e)
			}
		}
		if err = admin.Commit(context.Background()); err != nil {
			t.Fatal("fixture setup commit", err)
		}
		hs := platform.Scope{TenantID: h.TenantID, PrincipalID: h.PrincipalID, Region: h.Region, InstanceID: h.InstanceID, BranchID: h.BranchID}
		captured, flushed, wrote := false, false, false
		k, e := fresh.f.bootstrap.Within(context.Background(), hs, func(ctx context.Context) error {
			tx, err := platform.Session(ctx)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `SELECT dreamecho_world.capture_branch_fork_snapshot($1,$2,$3,$4,$5)`, h.TenantID, h.PrincipalID, h.Region, h.InstanceID, h.BranchID); err != nil {
				return err
			}
			var exact bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_snapshots s JOIN dreamecho_world.branch_snapshot_provenance p USING(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash) WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.event_sequence=0 AND p.captured_xid::text=pg_current_xact_id()::text)`, h.TenantID, h.PrincipalID, h.Region, h.InstanceID, h.BranchID).Scan(&exact)
			if err != nil {
				return err
			}
			if !exact {
				return errors.New("same-transaction snapshot provenance not present")
			}
			captured = true
			if _, err = tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
				return err
			}
			flushed = true
			if _, err = tx.Exec(ctx, `SET CONSTRAINTS ALL DEFERRED`); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `UPDATE dreamecho_world.branches SET revision=revision+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND revision=0`, h.TenantID, h.PrincipalID, h.Region, h.InstanceID, h.BranchID)
			wrote = err == nil && tag.RowsAffected() == 1
			return err
		})
		var pg *pgconn.PgError
		if !captured || !flushed || !wrote || k != platform.KnownNotCommitted || !errors.As(e, &pg) || pg.Code != "23514" {
			t.Fatal("same-XID capture, flush, later change must reach deferred rejection", captured, flushed, wrote, k, e)
		}
		t.Logf("deferred rejection constraint=%q message=%q", pg.ConstraintName, pg.Message)
		var revision, snapshots, proofs int
		e = fresh.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT revision FROM dreamecho_world.branches WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_world.branch_fork_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_world.branch_snapshot_provenance WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5)`, h.TenantID, h.PrincipalID, h.Region, h.InstanceID, h.BranchID).Scan(&revision, &snapshots, &proofs)
		if e != nil || revision != 0 || snapshots != 0 || proofs != 0 {
			t.Fatal("deferred failure did not roll back World and new proof", revision, snapshots, proofs, e)
		}
	})
	t.Run("empty_world_capture_creates_no_snapshot_or_proof", func(t *testing.T) {
		empty := scope
		empty.BranchID = a.f.author.id("branch", "snapshot-empty")
		k, e := a.f.bootstrap.Within(context.Background(), empty, func(ctx context.Context) error {
			tx, err := platform.Session(ctx)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id) VALUES($1,$2,$3,$4,$5)`, empty.TenantID, empty.PrincipalID, empty.Region, empty.InstanceID, empty.BranchID); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `SELECT dreamecho_world.capture_branch_fork_snapshot($1,$2,$3,$4,$5)`, empty.TenantID, empty.PrincipalID, empty.Region, empty.InstanceID, empty.BranchID)
			return err
		})
		if e != nil || k != platform.Committed {
			t.Fatal("empty World fixture and capture", k, e)
		}
		var snapshots, proofs int
		e = a.f.author.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_world.branch_fork_snapshots WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5),(SELECT count(*) FROM dreamecho_world.branch_snapshot_provenance WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5)`, empty.TenantID, empty.PrincipalID, empty.Region, empty.InstanceID, empty.BranchID).Scan(&snapshots, &proofs)
		if e != nil || snapshots != 0 || proofs != 0 {
			t.Fatal("empty World gained snapshot or proof", snapshots, proofs, e)
		}
	})
}
