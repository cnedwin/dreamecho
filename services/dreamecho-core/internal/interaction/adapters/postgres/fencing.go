package postgres

import (
	"context"
	"dreamecho.local/core/internal/interaction/domain"
	"dreamecho.local/core/internal/interaction/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.UndispatchedFenceRepository = (*Repository)(nil)

func (r *Repository) BumpUndispatchedFence(ctx context.Context, scope ports.Scope, before uint64, next domain.StateSnapshot, p ports.UndispatchedFenceProof) error {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	return changed(tx.Exec(ctx, `UPDATE dreamecho_interaction.turn_controls SET execution_fence=$9 WHERE `+scoped+original+` AND control_version=$8 AND execution_fence=$10 AND authority_generation=$11 AND business_outcome='OPEN' AND active_commit_attempt_id IS NULL AND normal_calls_used=0 AND extra_calls_used=0 AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.dispatch_authorizations d WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5 AND d.turn_id=$6 AND d.run_id=$7 AND (d.consumed_at IS NOT NULL OR d.status IN ('SENT','UNKNOWN'))) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.lineage_plans l WHERE l.tenant_id=$1 AND l.principal_id=$2 AND l.region=$3 AND l.instance_id=$4 AND l.branch_id=$5 AND l.turn_id=$6 AND l.run_id=$7 AND l.state='ACTIVE') AND NOT EXISTS(SELECT 1 FROM dreamecho_interaction.runs x WHERE x.turn_id=$6 AND x.run_id=$7 AND x.execution_status='RECONCILING')`, args(scope, p.Identity.TurnID, p.Identity.RunID, before, next.Fence, p.ExpectedFence, p.AuthorityGeneration)...))
}
