//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

// Exercise SQL guards as the real narrowed Core role, not the migration owner.
func privatePersonaStageSQLGuards(t *testing.T, a *authoredChoiceHTTP, actor string, _ []string, snapshot func() string, calls *atomic.Int64) {
	t.Helper()
	scope := platform.Scope{TenantID: a.scope.TenantID, PrincipalID: a.scope.PrincipalID, Region: a.scope.Region, InstanceID: a.scope.InstanceID, BranchID: a.scope.BranchID, ObserverID: actor}
	before := snapshot()
	attempts := []struct{ name, sql string }{
		{"immutable context hash", `UPDATE dreamecho_memory.private_persona_stages SET context_hash='sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`},
		{"no source reassignment", `UPDATE dreamecho_memory.private_persona_stages SET source_id=public_candidate_source_id WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`},
		{"no completed stage rewind", `UPDATE dreamecho_memory.private_persona_stages SET state='STAGED' WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`},
		{"no late staging", `INSERT INTO dreamecho_memory.private_persona_stages(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,public_candidate_source_id,fence,authority_generation,plan_revision,observer_id,source_id,context_id,context_hash,body_hash,state) SELECT tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,public_candidate_source_id,fence,authority_generation,plan_revision,observer_id,source_id,context_id,context_hash,body_hash,'STAGED' FROM dreamecho_memory.private_persona_stages WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 LIMIT 1`},
	}
	for _, attempt := range attempts {
		t.Run(attempt.name, func(t *testing.T) {
			k, e := a.f.bootstrap.Within(context.Background(), scope, func(ctx context.Context) error {
				tx, e := platform.Session(ctx)
				if e != nil {
					return e
				}
				_, e = tx.Exec(ctx, attempt.sql, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID)
				return e
			})
			var pg *pgconn.PgError
			if k != platform.KnownNotCommitted || !errors.As(e, &pg) || pg.Code != "23514" {
				t.Fatalf("SQL guard did not reject: knowledge=%v error=%v", k, e)
			}
		})
	}
	if snapshot() != before || calls.Load() != 3 {
		t.Fatal("rejected metadata mutations changed original task or ledgers")
	}
	var stages, committed int
	e := a.f.author.pool.QueryRow(context.Background(), `SELECT count(*),count(*)FILTER(WHERE state='COMMITTED') FROM dreamecho_memory.private_persona_stages WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5`, a.scope.TenantID, a.scope.PrincipalID, a.scope.Region, a.scope.InstanceID, a.scope.BranchID).Scan(&stages, &committed)
	if e != nil || stages != 3 || committed != 3 {
		t.Fatal("private stage mutation survived", stages, committed, e)
	}
}

func TestPrivatePersonaStageSQLGuardsActualPostgres(t *testing.T) {
	privatePersonaLearningFlow(t, 3, privatePersonaStageSQLGuards)
}

func TestPrivatePersonaAndMemoryAcceptanceActualPostgres(t *testing.T) {
	t.Run("private_persona_controls", TestPrivatePersonaAcceptanceActualPostgres)
	t.Run("private_stage_sql", TestPrivatePersonaStageSQLGuardsActualPostgres)
	t.Run("prior_memory_and_revocation", TestApprovedMemoryLearningAcceptanceActualPostgres)
}
