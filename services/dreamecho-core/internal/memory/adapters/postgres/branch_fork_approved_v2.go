package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
)

// approvedForkV2Alias selects only the tagged child alias of this exact source.
func (r *Repository) approvedForkV2Alias(ctx context.Context, s domain.Scope, ref domain.SourceRef) (bool, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return false, e
	}
	var ok bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f JOIN dreamecho_memory.branch_fork_sources l USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) JOIN dreamecho_memory.sources a USING(tenant_id,principal_id,region,instance_id,branch_id,source_id) WHERE (f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)=($1,$2,$3,$4,$5,$6) AND f.origin_row->>'fork_origin_kind'='approved_experiment' AND f.origin_row->>'source_id'=f.source_id AND f.origin_row->>'branch_id'=l.origin_scope->>'branchId' AND l.origin_scope->>'tenantId'=f.tenant_id AND l.origin_scope->>'instanceId'=f.instance_id AND l.origin_source->>'sourceKind'='content_approved_experiment_projection' AND l.origin_source->>'sourceId'=f.source_id AND l.origin_source->>'sourceRevision'='1' AND l.origin_source->>'contentHash'=$7 AND f.origin_row->>'projection_hash'=$7 AND a.source_kind='checkpoint' AND a.observer_id IS NULL AND a.revision=1 AND a.content_hash=$7 AND dreamecho_memory.source_readable(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id))`, args(s, ref.SourceID, ref.ContentHash)...).Scan(&ok)
	return ok, storageError(e)
}

const approvedForkV2ActorQuery = `SELECT EXISTS(
 SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f JOIN dreamecho_memory.branch_fork_sources l USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
 CROSS JOIN LATERAL jsonb_array_elements(f.actor_bindings) actor
 WHERE (f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)=($1,$2,$3,$4,$5,$6)
 AND f.origin_row->>'fork_origin_kind'='approved_experiment'
 AND actor->>'fork_origin_kind'='approved_experiment_v2' AND actor->>'source_id'=f.source_id AND actor->>'initially_present'='true'
 AND actor->>'observer_id'=$7 AND actor->>'tenant_id'=f.tenant_id AND actor->>'principal_id'=f.principal_id
 AND actor->>'region'=f.region AND actor->>'instance_id'=f.instance_id AND actor->>'branch_id'=l.origin_scope->>'branchId'
 AND dreamecho_memory.branch_fork_ingress_actor($1,$2,$3,$4,$5,$6,$7)
 AND dreamecho_memory.source_readable($1,$2,$3,$4,$5,$6))
 AND 2=(SELECT count(DISTINCT permission) FROM dreamecho_memory.source_grants WHERE ` + whereScope + ` AND source_id=$6 AND source_revision=1 AND observer_id=$7 AND purpose=$8 AND permission IN('metadata.read','generation.use') AND valid_until>clock_timestamp())`
