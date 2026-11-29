-- Recheck the inherited ingress once per committed experience evaluation.
-- Source 0108 SHA-256 d00a0bf5bac12f91e1099e9c3a12c9f2050f886128a807ad311f2e5b0dacf7ba
-- Preserve original same-transaction certificate, historical audience and observer checks.
-- Also admit a current inherited binding only for a new actual same-transaction World observation.
-- No direct grant-table access, new grants, policies, definer rights or replay-based acquisition.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_world.committed_experience_is_current(t text,p text,r text,i text,b text,ob text,actor text,s text,rev bigint,h text)RETURNS boolean
LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)AND dreamecho_operations.observer_matches(actor),false)
 AND EXISTS(SELECT 1 FROM dreamecho_world.committed_experience_observations x JOIN dreamecho_world.committed_experience_snapshots snap USING(tenant_id,principal_id,region,instance_id,branch_id,world_revision)
 WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.observation_id,x.observer_id,x.source_id,x.source_revision,x.content_hash)=(t,p,r,i,b,ob,actor,s,rev,h)
 AND x.creation_xid=pg_current_xact_id()AND snap.creation_xid=pg_current_xact_id()AND x.scene_id=snap.scene_id AND actor=ANY(snap.present_character_ids)
 AND (
 EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings entry
  WHERE(entry.tenant_id,entry.principal_id,entry.region,entry.instance_id,entry.branch_id)=(t,p,r,i,b)
  AND entry.entry_kind='private_playtest'AND entry.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5')
 OR EXISTS(
  SELECT 1 FROM dreamecho_world.approved_experiment_entries approved
  JOIN dreamecho_memory.approved_experiment_ingress ingress
   ON(ingress.tenant_id,ingress.principal_id,ingress.region,ingress.instance_id,ingress.branch_id,ingress.source_id,ingress.grant_id,ingress.projection_hash)
    =(approved.tenant_id,approved.principal_id,approved.region,approved.instance_id,approved.branch_id,approved.ingress_source_id,approved.grant_id,approved.projection_hash)
  WHERE(approved.tenant_id,approved.principal_id,approved.region,approved.instance_id,approved.branch_id)=(t,p,r,i,b)
  AND approved.origin_json#>>'{grant,compilerPolicy}'='dreamecho.approved_experiment.public_projection.v2'
  AND approved.origin_json#>>'{grant,viewerPrincipalId}'=p
  AND approved.origin_json#>>'{grant,grantId}'=approved.grant_id
  AND approved.origin_json#>>'{grant,projectionHash}'=approved.projection_hash
  AND approved.origin_json#>>'{grant,contentVersion}'=approved.content_version
  AND approved.origin_json=ingress.origin_json
  AND dreamecho_memory.approved_experiment_source_current(t,p,r,i,b,approved.ingress_source_id)
 )
 OR EXISTS(
  SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f
  JOIN dreamecho_memory.branch_fork_sources link USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
  JOIN dreamecho_memory.sources checkpoint USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)
  JOIN dreamecho_world.branch_fork_commands command ON(command.tenant_id,command.principal_id,command.region,command.instance_id,command.branch_id,command.parent_branch_id)=(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,link.parent_branch_id)
  CROSS JOIN LATERAL(SELECT dreamecho_world.branch_fork_entry_binding(t,p,r,i,b) AS value) original
  WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(t,p,r,i,b)
  AND checkpoint.source_kind='checkpoint' AND checkpoint.observer_id IS NULL AND checkpoint.revision=1 AND checkpoint.lifecycle='ACTIVE'
  AND original.value->>'IngressSourceID'=f.source_id AND original.value->>'IngressContentHash'=checkpoint.content_hash
  AND convert_from(decode(original.value->>'OriginJSON','base64'),'UTF8')::jsonb=f.origin_row->'origin_json'
  AND f.origin_row->>'source_id'=f.source_id AND f.origin_row->>'projection_hash'=checkpoint.content_hash
  AND f.origin_row->>'tenant_id'=t AND f.origin_row->>'principal_id'=p AND f.origin_row->>'region'=r AND f.origin_row->>'instance_id'=i
  AND link.origin_scope->>'tenantId'=t AND link.origin_scope->>'instanceId'=i AND link.origin_scope->>'branchId'=f.origin_row->>'branch_id'
  AND link.origin_source->>'sourceId'=f.source_id AND link.origin_source->>'sourceRevision'='1' AND link.origin_source->>'contentHash'=checkpoint.content_hash
  AND (
   (original.value->>'Kind'='private_playtest' AND f.origin_row->>'fork_origin_kind' IS NULL
    AND link.origin_source->>'sourceKind'='content_playtest_projection'
    AND f.origin_row#>>'{origin_json,version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5')
   OR(original.value->>'Kind'='approved_experiment' AND f.origin_row->>'fork_origin_kind'='approved_experiment'
    AND link.origin_source->>'sourceKind'='content_approved_experiment_projection'
    AND f.origin_row#>>'{origin_json,grant,compilerPolicy}'='dreamecho.approved_experiment.public_projection.v2'
    AND f.origin_row#>>'{origin_json,grant,viewerPrincipalId}'=p)
  )
  AND EXISTS(SELECT 1 FROM jsonb_array_elements(f.actor_bindings) a WHERE a->>'observer_id'=actor AND a->>'source_id'=f.source_id
   AND a->>'tenant_id'=t AND a->>'principal_id'=p AND a->>'region'=r AND a->>'instance_id'=i AND a->>'branch_id'=link.origin_scope->>'branchId')
  -- The exact actor row above and the scoped source read below establish
  -- the live ingress checks. The source read locks and verifies its parent
  -- certificate with the rest of the ingress ancestry in one evaluation.
  AND dreamecho_memory.source_readable(t,p,r,i,b,f.source_id)
 )
))
$$;

RESET ROLE;
