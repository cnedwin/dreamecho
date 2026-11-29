package postgres

import (
	"context"

	"dreamecho.local/core/internal/world/ports"
	platform "dreamecho.local/core/platform/postgres"
)

var _ ports.ForkValidationRepository = (*Repository)(nil)

func (r *Repository) StageBranchForkValidation(ctx context.Context, parent ports.Scope, receipt ports.BranchForkReceipt) (result error) {
	tx, err := platform.Session(ctx)
	if err != nil {
		return err
	}
	var exact bool
	err = tx.QueryRow(ctx, `SELECT coalesce(
 dreamecho_operations.context_matches($1,$2,$3) AND dreamecho_operations.object_matches($4,$5)
 AND current_setting('dreamecho.observer_id',true)='' AND EXISTS(
 SELECT 1 FROM dreamecho_world.branch_fork_commands c
 JOIN dreamecho_world.branch_fork_snapshots s ON(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.event_sequence,s.state_hash,s.captured_at)=(c.tenant_id,c.principal_id,c.region,c.instance_id,c.parent_branch_id,c.fork_sequence,c.snapshot_hash,c.snapshot_captured_at)
 JOIN dreamecho_world.branch_snapshot_provenance p ON(p.tenant_id,p.principal_id,p.region,p.instance_id,p.branch_id,p.event_sequence,p.state_hash,p.snapshot_captured_at)=(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.event_sequence,s.state_hash,s.captured_at)
 WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.parent_branch_id,c.branch_id,c.idempotency_key,c.request_fingerprint,c.fork_sequence,c.created_at)=($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
 ),false)`, parent.TenantID, parent.PrincipalID, parent.Region, parent.InstanceID, parent.BranchID, receipt.BranchID, receipt.IdempotencyKey, receipt.RequestFingerprint, receipt.ForkEventSequence, receipt.CreatedAt).Scan(&exact)
	if err != nil {
		return storageError(err)
	}
	if !exact {
		return ports.ErrConflict
	}
	// Child rows remain protected by exact object RLS. Narrow the read to that
	// already bound command, then restore the parent before returning to Core.
	if _, err = tx.Exec(ctx, `SELECT set_config('dreamecho.branch_id',$1,true)`, receipt.BranchID); err != nil {
		return err
	}
	defer func() {
		if _, restoreErr := tx.Exec(ctx, `SELECT set_config('dreamecho.branch_id',$1,true)`, parent.BranchID); restoreErr != nil && result == nil {
			result = restoreErr
		}
	}()
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_world.branches w WHERE(w.tenant_id,w.principal_id,w.region,w.instance_id,w.branch_id,w.parent_branch_id,w.fork_sequence,w.revision)=($1,$2,$3,$4,$5,$6,$7,$7) AND w.active_turn_id IS NULL)`, parent.TenantID, parent.PrincipalID, parent.Region, parent.InstanceID, receipt.BranchID, parent.BranchID, receipt.ForkEventSequence).Scan(&exact); err != nil {
		return storageError(err)
	}
	if !exact {
		return ports.ErrConflict
	}
	from := platform.Scope{TenantID: parent.TenantID, PrincipalID: parent.PrincipalID, Region: parent.Region, InstanceID: parent.InstanceID, BranchID: parent.BranchID}
	to := from
	to.BranchID = receipt.BranchID
	return platform.StageDeferredScope(ctx, from, to)
}
