-- Preserve original same-transaction certificate, historical audience and observer checks.
-- Add only an exact immutable approvedV2 binding whose current Content/Memory authority still holds.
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
))
$$;

RESET ROLE;
