-- Initial approved projection body intake precedes its immutable ingress closure.
-- Require the exact fresh authorized grant/World scope and complete granted body.
-- Existing restrictive private intake and all erasure/read policies remain.
SET ROLE dreamecho_migration_owner;
CREATE FUNCTION dreamecho_memory.approved_projection_intake_allowed(
 t text,p text,r text,i text,b text,sid text,srev bigint,raw_body text)
 RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)
  AND dreamecho_operations.object_matches(i,b)
  AND nullif(current_setting('dreamecho.observer_id',true),'') IS NULL,false)
 AND EXISTS(
 SELECT 1 FROM dreamecho_memory.sources s
 JOIN dreamecho_content.approved_experiment_access_grants g
 ON(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.projection_hash)
  =(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.content_hash)
 WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id,s.revision)
  =(t,p,r,i,b,sid,srev)
 AND s.source_kind='content_approved_experiment_projection' AND s.observer_id IS NULL AND s.lifecycle='ACTIVE'
 AND g.creation_xid=pg_current_xact_id() AND g.expires_at>clock_timestamp()
 AND g.projection_json=raw_body
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_ingress ingress
  WHERE(ingress.tenant_id,ingress.principal_id,ingress.region,ingress.instance_id,ingress.branch_id)
   =(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id))
)
$$;
GRANT CREATE ON SCHEMA dreamecho_memory TO dreamecho_publication_gate;
ALTER FUNCTION dreamecho_memory.approved_projection_intake_allowed(text,text,text,text,text,text,bigint,text) OWNER TO dreamecho_publication_gate;
REVOKE CREATE ON SCHEMA dreamecho_memory FROM dreamecho_publication_gate;
REVOKE ALL ON FUNCTION dreamecho_memory.approved_projection_intake_allowed(text,text,text,text,text,text,bigint,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.approved_projection_intake_allowed(text,text,text,text,text,text,bigint,text) TO dreamecho_core;

ALTER POLICY no_private_body_resurrection ON dreamecho_memory.source_bodies WITH CHECK(
dreamecho_memory.source_readable(tenant_id,principal_id,region,instance_id,branch_id,source_id) OR EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=source_bodies.tenant_id AND s.principal_id=source_bodies.principal_id AND s.region=source_bodies.region AND s.instance_id=source_bodies.instance_id AND s.branch_id=source_bodies.branch_id AND s.source_id=source_bodies.source_id AND s.source_kind='content_playtest_projection' AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id))
 OR dreamecho_memory.approved_projection_intake_allowed(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,body));
RESET ROLE;
