package postgres

import (
	"context"
	"dreamecho.local/core/internal/memory/domain"
	platform "dreamecho.local/core/platform/postgres"
	"encoding/json"
)

// readForkApprovedOrigin reads only metadata tied to a current child alias.
func (r *Repository) readForkApprovedOrigin(ctx context.Context, s domain.Scope) (string, []byte, string, error) {
	tx, e := platform.Session(ctx)
	if e != nil {
		return "", nil, "", e
	}
	var id, scene string
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT f.source_id,f.origin_row->'origin_json',f.origin_row->>'scene_id'
 FROM dreamecho_memory.branch_fork_ingresses f
 JOIN dreamecho_memory.branch_fork_sources l USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
 JOIN dreamecho_memory.sources a USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
 WHERE (f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=($1,$2,$3,$4,$5)
 AND f.origin_row->>'fork_origin_kind'='approved_experiment'
 AND f.origin_row->>'source_id'=f.source_id
 AND l.origin_source->>'sourceKind'='content_approved_experiment_projection'
 AND l.origin_source->>'sourceId'=f.source_id
 AND l.origin_scope->>'tenantId'=f.tenant_id AND l.origin_scope->>'instanceId'=f.instance_id
 AND f.origin_row->>'tenant_id'=f.tenant_id AND f.origin_row->>'principal_id'=f.principal_id
 AND f.origin_row->>'region'=f.region AND f.origin_row->>'instance_id'=f.instance_id
 AND f.origin_row->>'branch_id'=l.origin_scope->>'branchId'
 AND a.source_kind='checkpoint' AND a.observer_id IS NULL AND a.revision=1
 AND l.origin_source->>'sourceRevision'='1' AND a.content_hash=l.origin_source->>'contentHash'
 AND a.content_hash=f.origin_row->>'projection_hash'
 AND dreamecho_memory.source_readable(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)`, args(s)...).Scan(&id, &raw, &scene)
	if e != nil {
		return "", nil, "", storageError(e)
	}
	if id == "" || scene == "" || !json.Valid(raw) {
		return "", nil, "", domain.ErrConflict
	}
	return id, raw, scene, nil
}
