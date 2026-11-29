package postgres

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	platform "dreamecho.local/core/platform/postgres"
)

func (s *Store) ReadActorPrivateOriginalRecovery(ctx context.Context, v domain.Scope, id domain.Identity) (ports.ActorPrivateOriginalRecoveryStatus, error) {
	var out ports.ActorPrivateOriginalRecoveryStatus
	tx, e := platform.Session(ctx)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT
 EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_cast_admissions_v1 WHERE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,request_fingerprint)=($1,$2,$3,$4,$5,$6,$7,$8,$9)),
 EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 WHERE(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)=($1,$2,$3,$4,$5,$6,$7)),
 EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_dispatch_consumptions_v1 d LEFT JOIN dreamecho_operations.actor_private_dispatch_observations_v1 o USING(dispatch_id)WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id)=($1,$2,$3,$4,$5,$6,$7)AND(o.dispatch_id IS NULL OR o.status='unknown')AND NOT EXISTS(SELECT 1 FROM dreamecho_operations.actor_private_execution_resolutions_v1 x WHERE x.provider_call_id=d.provider_call_id))`, args(v, id.TurnID, id.RunID, id.CommitKey, id.InputFingerprint)...).Scan(&out.HasAcceptedCast, &out.HasConsumedCalls, &out.HasUnresolvedCalls)
	return out, e
}
