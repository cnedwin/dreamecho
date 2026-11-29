//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

type stageCandidateCommitFault struct {
	inner    ports.UnitOfWork
	identity core.Identity
	fired    atomic.Bool
}

func (u *stageCandidateCommitFault) Within(ctx context.Context, scope domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	inserted := false
	knowledge, err := u.inner.Within(ctx, scope, func(txctx context.Context) error {
		tx, _ := platform.Session(txctx)
		count := func() (int, error) {
			var n int
			err := tx.QueryRow(txctx, `SELECT count(*) FROM dreamecho_memory.lineage_plans p JOIN dreamecho_memory.sources s ON (s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(p.tenant_id,p.principal_id,p.region,p.instance_id,p.branch_id,p.candidate_source_id) WHERE p.tenant_id=$1 AND p.principal_id=$2 AND p.region=$3 AND p.instance_id=$4 AND p.branch_id=$5 AND p.turn_id=$6 AND p.run_id=$7`, scope.TenantID, scope.PrincipalID, scope.Region, scope.InstanceID, scope.BranchID, u.identity.TurnID, u.identity.RunID).Scan(&n)
			return n, err
		}
		before, err := count()
		if err != nil {
			return err
		}
		if err = fn(txctx); err != nil {
			return err
		}
		after, err := count()
		inserted = after > before
		return err
	})
	// PostgreSQL really committed the candidate and its lineage. Only the local
	// acknowledgement is removed; this is not a mock database or TCP experiment.
	if err == nil && knowledge == domain.Committed && inserted && u.fired.CompareAndSwap(false, true) {
		return domain.Reconciling, errors.New("candidate transaction acknowledgement deliberately lost")
	}
	return knowledge, err
}

type countedStageCompiler struct {
	inner core.PresentationCompiler
	calls atomic.Int32
}

func (c *countedStageCompiler) ValidatePresentation(raw []byte) error {
	return c.inner.ValidatePresentation(raw)
}
func (c *countedStageCompiler) CompilePresentation(cmd core.PresentationCommand) (core.PresentationArtifact, error) {
	c.calls.Add(1)
	return c.inner.CompilePresentation(cmd)
}

func TestNativeEngineStageCandidatePersistenceUnknownNeverPreparesRefundsOrRecompiles(t *testing.T) {
	f, c, v := nativeBase(t)
	fault := &stageCandidateCommitFault{inner: f.config.UnitOfWork, identity: c.Identity}
	compiler := &countedStageCompiler{inner: f.config.PresentationCompiler}
	f.config.UnitOfWork = fault
	f.config.PresentationCompiler = compiler
	f.service = core.New(f.config)
	engine := newNativeEngine(t, f, realPythonRuntimeWithFailure(t, v, 0), v)
	first, err := engine.Process(context.Background(), f.scope, c.Identity)
	if !fault.fired.Load() || first.Knowledge != core.Reconciling || !errors.Is(err, core.ErrReconciliationRequired) || first.Snapshot.Prepared != nil || compiler.calls.Load() != 1 {
		t.Fatal("unknown candidate COMMIT was treated as a negative or prepared proof", first.Knowledge, compiler.calls.Load(), err)
	}
	second, err := engine.Process(context.Background(), f.scope, c.Identity)
	if second.Knowledge != core.Reconciling || !errors.Is(err, core.ErrReconciliationRequired) || second.Snapshot.Prepared != nil || compiler.calls.Load() != 1 {
		t.Fatal("original recovery recomputed the presentation or continued Prepare", second.Knowledge, compiler.calls.Load(), err)
	}
	var candidates, prepared, dispatches, events, settlements int
	var held, captured, released uint64
	var lineageState string
	err = f.pool.QueryRow(context.Background(), `SELECT
 (SELECT count(*) FROM dreamecho_memory.lineage_plans p JOIN dreamecho_memory.sources s ON (s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(p.tenant_id,p.principal_id,p.region,p.instance_id,p.branch_id,p.candidate_source_id) WHERE p.tenant_id=$1 AND p.principal_id=$2 AND p.region=$3 AND p.turn_id=$4),
 (SELECT count(*) FROM dreamecho_interaction.prepared_commits WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),
 (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),
 (SELECT count(*) FROM dreamecho_world.events WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),
 (SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),
 (SELECT held_units FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),
 (SELECT captured_units FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),
 (SELECT released_units FROM dreamecho_commerce.reservations WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4),
 (SELECT state FROM dreamecho_memory.lineage_plans WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND turn_id=$4)`, f.scope.TenantID, f.scope.PrincipalID, f.scope.Region, c.Identity.TurnID).Scan(&candidates, &prepared, &dispatches, &events, &settlements, &held, &captured, &released, &lineageState)
	if err != nil || candidates != 1 || prepared != 0 || dispatches != 2 || events != 0 || settlements != 0 || held != 25 || captured != 0 || released != 0 || lineageState != "ACTIVE" {
		t.Fatal("unknown candidate transaction lost original funds, lineage or call count", candidates, prepared, dispatches, events, settlements, held, captured, released, lineageState, err)
	}
}
