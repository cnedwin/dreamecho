-- DRAFT ONLY: review per-observer visibility, duplicate group identities,
-- live expiry and exact output parity before any integration.
SET ROLE dreamecho_migration_owner;

CREATE FUNCTION dreamecho_memory.export_branch_fork_part(t text,p text,r text,i text,b text,cutoff bigint,at_time timestamptz,excluded_local_ids text[],excluded_alias_ids text[])RETURNS jsonb
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE candidate_group_ids text[];emitted_local_ids text[];emitted_alias_ids text[];bulk_bodies jsonb; invalid_bodies boolean; cert_count bigint; ids text[];body_ids text[];grant_ids text[];records_json jsonb;body jsonb; n text;rows_json jsonb;groups_json jsonb;source_rows jsonb;link_rows jsonb;acquisition_rows jsonb;origin jsonb;bindings jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RAISE EXCEPTION 'Fork Memory parent denied' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_snapshots x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_sequence,x.captured_at)=(t,p,r,i,b,cutoff,at_time))THEN RAISE EXCEPTION 'Fork exact cutoff unavailable' USING ERRCODE='23514';END IF;
 records_json=dreamecho_memory.export_branch_fork_records(t,p,r,i,b,cutoff,at_time);
 WITH RECURSIVE initial(id)AS(
  SELECT a.source_id::text FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL
  UNION SELECT a.source_id::text FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)
  UNION SELECT x.source_id::text FROM dreamecho_memory.approved_experiment_ingress x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.imported_at<=at_time AND dreamecho_memory.approved_experiment_source_current(t,p,r,i,b,x.source_id)
  UNION SELECT x.configuration_source_id::text FROM dreamecho_memory.approved_experiment_bootstraps_v2 x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.expires_at>clock_timestamp() AND dreamecho_memory.approved_experiment_source_current(t,p,r,i,b,x.ingress_source_id)
  UNION SELECT x.source_id::text FROM dreamecho_memory.content_ingress_origins x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.imported_at<=at_time
  UNION SELECT x.source_id::text FROM dreamecho_memory.branch_fork_ingresses x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)
  UNION SELECT x.configuration_source_id::text FROM dreamecho_memory.character_bootstrap_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)
  UNION SELECT x.bootstrap_row->>'configuration_source_id'FROM dreamecho_memory.branch_fork_bootstraps x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)
  UNION SELECT jsonb_array_elements_text(x->'source_ids')FROM jsonb_array_elements(records_json)x
 ),closure(id)AS(SELECT id FROM initial UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN closure c ON d.child_source_id=c.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b))
 SELECT coalesce(array_agg(s.source_id::text ORDER BY s.source_id),'{}')INTO ids FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id IN(SELECT c.id FROM closure c)AND(s.recorded_at<=at_time OR s.source_id IN(SELECT jsonb_array_elements_text(x->'source_ids')FROM jsonb_array_elements(records_json)x))AND s.lifecycle='ACTIVE'AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_changes c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.source_id)=(t,p,r,i,b,s.source_id)AND c.recorded_at>at_time AND c.change_kind IN('CORRECTION','BLOCKED','ERASED'));
 IF cardinality(ids)>0 AND (cardinality(ids)>256 OR dreamecho_memory.sources_readable(t,p,r,i,b,ids) IS NOT TRUE) THEN
  SELECT coalesce(array_agg(id ORDER BY id),'{}') INTO ids FROM unnest(ids) AS id WHERE dreamecho_memory.source_readable(t,p,r,i,b,id);
 END IF;
 IF cardinality(ids)>256 THEN RAISE EXCEPTION 'Fork complete source budget exceeded' USING ERRCODE='23514';END IF;
 -- Never flatten a partially readable ancestry into an independent new source.
 IF EXISTS(SELECT 1 FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b)AND d.child_source_id=ANY(ids)AND NOT d.parent_source_id=ANY(ids))THEN RAISE EXCEPTION 'Fork complete source lineage unavailable' USING ERRCODE='42501';END IF;
 -- Keep candidate/context/private behavior ancestry as hashes and origin links.
 -- Only actual known prefix statements and the public authored ingress have
 -- copied bodies or inherited grants. Private configurations stay at origin.
 SELECT coalesce(array_agg(s.source_id::text ORDER BY s.source_id),'{}')INTO body_ids FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(ids)AND(
  (s.source_kind IN('message','event','delivery','memory')AND(EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)=(t,p,r,i,b,s.source_id)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL)OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)=(t,p,r,i,b,s.source_id))))
  OR s.source_kind='content_playtest_projection' OR (s.source_kind='content_approved_experiment_projection' AND s.observer_id IS NULL AND s.revision=1 AND EXISTS(SELECT 1 FROM dreamecho_memory.approved_experiment_ingress x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,b,s.source_id) AND x.imported_at<=at_time AND x.projection_hash=s.content_hash AND dreamecho_memory.approved_experiment_source_current(t,p,r,i,b,s.source_id))) OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)=(t,p,r,i,b,s.source_id)));
 -- Actual acquisition alone does not restore revoked reuse/body authority.
 SELECT coalesce(array_agg(s.source_id::text ORDER BY s.source_id),'{}')INTO body_ids FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(body_ids)AND(s.source_kind='content_playtest_projection'OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)=(t,p,r,i,b,s.source_id) AND f.origin_row->>'fork_origin_kind' IS DISTINCT FROM 'approved_experiment')OR EXISTS(
 SELECT 1 FROM(SELECT a.observer_id,a.purpose FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)=(t,p,r,i,b,s.source_id)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL UNION SELECT a.observer_id,a.purpose FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)=(t,p,r,i,b,s.source_id))known
 WHERE 2=(SELECT count(DISTINCT g.permission)FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.observer_id,g.purpose)=(t,p,r,i,b,s.source_id,known.observer_id,known.purpose)AND g.permission IN('metadata.read','generation.use')AND g.valid_until>clock_timestamp())AND(EXISTS(SELECT 1 FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.observer_id,g.purpose,g.permission)=(t,p,r,i,b,s.source_id,known.observer_id,known.purpose,'private_body.read')AND g.valid_until>clock_timestamp())OR(s.observer_id IS NULL AND EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.source_id,d.observer_id,d.purpose,d.audience_kind)=(t,p,r,i,b,s.source_id,known.observer_id,known.purpose,'PUBLIC')AND d.valid_until>clock_timestamp())))));

 -- One exact-scope RLS-visible materialization; retain all visible body versions
 -- as 0096 did, while verifying the matching current revision before reuse.
 WITH visible_bodies AS MATERIALIZED (
  SELECT bytes.* FROM dreamecho_memory.source_bodies bytes
  WHERE(bytes.tenant_id,bytes.principal_id,bytes.region,bytes.instance_id,bytes.branch_id)=(t,p,r,i,b)
    AND bytes.source_id=ANY(body_ids)
 ), invalid AS (
  SELECT s.source_id FROM dreamecho_memory.sources s
  LEFT JOIN visible_bodies bytes ON(bytes.tenant_id,bytes.principal_id,bytes.region,bytes.instance_id,bytes.branch_id,bytes.source_id,bytes.source_revision)=(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id,s.revision)
  WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)
    AND s.source_id=ANY(body_ids)
    AND (bytes.source_id IS NULL OR 'sha256:'||encode(sha256(convert_to(bytes.body,'UTF8')),'hex') IS DISTINCT FROM s.content_hash)
 )
 SELECT coalesce((SELECT jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text) FROM visible_bodies x),'[]'::jsonb), EXISTS(SELECT 1 FROM invalid)
 INTO bulk_bodies,invalid_bodies;
 IF invalid_bodies THEN RAISE EXCEPTION 'Exact inherited source bytes unavailable' USING ERRCODE='42501';END IF;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(records_json)m CROSS JOIN LATERAL jsonb_array_elements_text(m->'source_ids')s WHERE NOT s=ANY(ids))THEN RAISE EXCEPTION 'Exact historical cognition lineage unavailable' USING ERRCODE='42501';END IF;
 SELECT coalesce(jsonb_agg(to_jsonb(s)ORDER BY s.source_id),'[]')INTO source_rows FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(ids);
 WITH certs AS MATERIALIZED (SELECT source_id AS cert_source_id,certificate FROM dreamecho_memory.branch_fork_certificates(t,p,r,i,b,ids))
 SELECT coalesce(jsonb_agg(jsonb_build_object('source_id',s.source_id,'observer_id',s.observer_id,'parent_certificates',jsonb_build_object(coalesce(current_setting('dreamecho.observer_id',true),''),cert.certificate),'origin_source',coalesce(x.origin_source,jsonb_build_object('sourceId',s.source_id,'sourceRevision',s.revision,'contentHash',s.content_hash,'sourceKind',s.source_kind,'origin',coalesce((SELECT jsonb_build_object('turnId',o.turn_id,'runId',o.run_id)FROM dreamecho_memory.source_origins o WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)=(t,p,r,i,b,s.source_id)),'{}'))),'origin_scope',coalesce(x.origin_scope,jsonb_build_object('tenantId',t,'instanceId',i,'branchId',b)),'lineage',coalesce(x.lineage,'[]'))ORDER BY s.source_id),'[]'),count(cert.certificate) INTO link_rows,cert_count FROM dreamecho_memory.sources s JOIN certs cert ON cert.cert_source_id=s.source_id LEFT JOIN dreamecho_memory.branch_fork_sources x USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(ids);
 IF cert_count<>cardinality(ids) THEN RAISE EXCEPTION 'Fork complete source certificates unavailable' USING ERRCODE='42501';END IF;
 SELECT coalesce(jsonb_agg(v ORDER BY v->>'record_id'),'[]')INTO acquisition_rows FROM(
 SELECT jsonb_build_object('record_id',a.record_id,'source_id',a.source_id,'source_revision',a.source_revision,'observer_id',a.observer_id,'purpose',a.purpose,'origin_acquisition',to_jsonb(a),'origin_scope',jsonb_build_object('tenantId',t,'instanceId',i,'branchId',b),'lineage','[]'::jsonb)v FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)AND a.source_id=ANY(body_ids)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL
 UNION ALL SELECT to_jsonb(a)-'tenant_id'-'principal_id'-'region'-'instance_id'-'branch_id'FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)AND a.source_id=ANY(body_ids))q;
 SELECT jsonb_build_object('learning_enabled',g.learning_enabled)INTO body FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b);
 body=jsonb_build_object('sources',source_rows,'links',link_rows,'inheritedAcquisitions',acquisition_rows,'records',records_json,'governance',body);
 -- An accepted cognition primary has explicit reuse authority but no copied
 -- prose or acquisition. Preserve only its exact grants as alias metadata.
 SELECT array_agg(DISTINCT source_id ORDER BY source_id)INTO grant_ids FROM(SELECT unnest(body_ids)AS source_id UNION SELECT x->>'primary_source_id'FROM jsonb_array_elements(records_json)x)q;
 body=body||jsonb_build_object('source_bodies',bulk_bodies);
 FOREACH n IN ARRAY ARRAY['source_grants','disclosure_grants']LOOP
  EXECUTE format('SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),''[]'')FROM dreamecho_memory.%I x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)AND x.source_id=ANY($6)',n)INTO rows_json USING t,p,r,i,b,CASE WHEN n='source_grants'THEN grant_ids ELSE body_ids END;body=body||jsonb_build_object(n,rows_json);
 END LOOP;
 SELECT coalesce(jsonb_agg(to_jsonb(d)ORDER BY d.parent_source_id,d.child_source_id),'[]')INTO rows_json FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b)AND d.child_source_id=ANY(ids)AND d.parent_source_id=ANY(ids);body=body||jsonb_build_object('dependencies',rows_json);
 SELECT coalesce(array_agg(q.group_id ORDER BY q.group_id),'{}'::text[]) INTO candidate_group_ids FROM (
  SELECT a.group_id::text AS group_id FROM dreamecho_memory.evidence_group_sources a
  WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)
   AND NOT a.group_id::text=ANY(coalesce(excluded_local_ids,'{}'::text[]))
  GROUP BY a.group_id HAVING bool_and(a.source_id=ANY(body_ids))
 ) q;
 SELECT coalesce(jsonb_agg(v ORDER BY v->>'group_id'),'[]'),coalesce(array_agg(v->>'group_id' ORDER BY v->>'group_id') FILTER(WHERE kind='local'),'{}'::text[]),coalesce(array_agg(v->>'group_id' ORDER BY v->>'group_id') FILTER(WHERE kind='alias'),'{}'::text[]) INTO groups_json,emitted_local_ids,emitted_alias_ids FROM(
  SELECT jsonb_build_object('group_id',g.group_id,'observer_id',g.observer_id,'public',g.public,'purpose',g.purpose,'origin_branch_id',b,'origin_scope',jsonb_build_object('tenantId',t,'instanceId',i,'branchId',b),'components_hash','sha256:'||encode(sha256(convert_to(g.components::text,'UTF8')),'hex'),'source_ids',(SELECT jsonb_agg(a.source_id ORDER BY a.source_id)FROM dreamecho_memory.evidence_group_sources a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.group_id)=(t,p,r,i,b,g.group_id)))v,'local'::text AS kind FROM dreamecho_memory.evidence_groups g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.group_id::text=ANY(candidate_group_ids) AND g.valid_from<=at_time AND(g.valid_until IS NULL OR g.valid_until>clock_timestamp())AND EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.group_id)=(t,p,r,i,b,g.group_id))AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.group_id)=(t,p,r,i,b,g.group_id)AND NOT a.source_id=ANY(body_ids))
  UNION ALL SELECT to_jsonb(g)-'tenant_id'-'principal_id'-'region'-'instance_id'-'branch_id','alias'::text AS kind FROM dreamecho_memory.branch_fork_groups g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_ids<@body_ids AND NOT g.group_id::text=ANY(coalesce(excluded_alias_ids,'{}'::text[]))
 )q;body=body||jsonb_build_object('evidence_groups',groups_json,'dreamechoLocalGroupIds',to_jsonb(emitted_local_ids),'dreamechoAliasGroupIds',to_jsonb(emitted_alias_ids));
 SELECT to_jsonb(x)INTO origin FROM dreamecho_memory.content_ingress_origins x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids);
 IF origin IS NULL THEN SELECT to_jsonb(x)||jsonb_build_object('fork_origin_kind','approved_experiment') INTO origin FROM dreamecho_memory.approved_experiment_ingress x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b) AND x.source_id=ANY(ids) AND x.imported_at<=at_time AND dreamecho_memory.approved_experiment_source_current(t,p,r,i,b,x.source_id);END IF;
 IF origin IS NULL THEN SELECT x.origin_row INTO origin FROM dreamecho_memory.branch_fork_ingresses x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids);END IF;
 SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY x.observer_id),'[]')INTO bindings FROM dreamecho_memory.content_ingress_actor_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids);
 IF bindings='[]' AND origin->>'fork_origin_kind'='approved_experiment' THEN SELECT coalesce(jsonb_agg(to_jsonb(x)||jsonb_build_object('fork_origin_kind','approved_experiment_v2') ORDER BY x.observer_id),'[]') INTO bindings FROM dreamecho_memory.approved_experiment_actor_bindings_v2 x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b) AND x.source_id=ANY(ids); END IF;
 IF bindings='[]'THEN SELECT coalesce(x.actor_bindings,'[]')INTO bindings FROM dreamecho_memory.branch_fork_ingresses x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b);END IF;
 SELECT coalesce(jsonb_agg(v ORDER BY v->>'observer_id'),'[]')INTO rows_json FROM(SELECT to_jsonb(x)v FROM dreamecho_memory.character_bootstrap_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.configuration_source_id=ANY(ids)UNION ALL SELECT to_jsonb(x)||jsonb_build_object('fork_origin_kind','approved_experiment_v2') FROM dreamecho_memory.approved_experiment_bootstraps_v2 x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b) AND x.configuration_source_id=ANY(ids) AND x.ingress_source_id=ANY(ids) AND x.expires_at>clock_timestamp() UNION ALL SELECT x.bootstrap_row FROM dreamecho_memory.branch_fork_bootstraps x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.bootstrap_row->>'configuration_source_id'=ANY(ids))q;
 body=body||jsonb_build_object('ingress',origin,'actorBindings',coalesce(bindings,'[]'),'bootstraps',rows_json);
 IF octet_length((body-'dreamechoLocalGroupIds'-'dreamechoAliasGroupIds')::text)>4194304 THEN RAISE EXCEPTION 'Fork Memory transaction byte budget exceeded' USING ERRCODE='23514';END IF;
 RETURN body;
END $$;

REVOKE ALL ON FUNCTION dreamecho_memory.export_branch_fork_part(text,text,text,text,text,bigint,timestamptz,text[],text[]) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.export_branch_fork_part(text,text,text,text,text,bigint,timestamptz,text[],text[]) TO dreamecho_core;

CREATE OR REPLACE FUNCTION dreamecho_memory.export_branch_fork(t text,p text,r text,i text,b text,cutoff bigint,at_time timestamptz)RETURNS jsonb
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT dreamecho_memory.export_branch_fork_part($1,$2,$3,$4,$5,$6,$7,'{}'::text[],'{}'::text[])-'dreamechoLocalGroupIds'-'dreamechoAliasGroupIds'
$$;

CREATE OR REPLACE FUNCTION dreamecho_memory.export_branch_fork_all(t text,p text,r text,i text,b text,cutoff bigint,at_time timestamptz)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE result jsonb;part jsonb;actor text;key_name text;values_json jsonb;prior text=coalesce(current_setting('dreamecho.observer_id',true),'');
BEGIN
 IF prior<>''THEN RAISE EXCEPTION 'Actor-scoped fork cannot widen to another actor' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_memory.lock_branch_fork_instance(t,p,r,i,b);
 PERFORM 1 FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b) FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Fork parent governance unavailable' USING ERRCODE='42501';END IF;
 PERFORM 1 FROM dreamecho_world.branches w WHERE(w.tenant_id,w.principal_id,w.region,w.instance_id,w.branch_id)=(t,p,r,i,b) FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Fork parent branch unavailable' USING ERRCODE='42501';END IF;
 result=dreamecho_memory.export_branch_fork_part(t,p,r,i,b,cutoff,at_time,'{}'::text[],'{}'::text[]);
 FOR actor IN SELECT x->>'character_id'FROM dreamecho_world.branch_fork_snapshots s CROSS JOIN LATERAL jsonb_array_elements(s.runtime_state->'runtime_characters')x WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.event_sequence,s.captured_at)=(t,p,r,i,b,cutoff,at_time)ORDER BY x->>'character_id'LOOP
  PERFORM set_config('dreamecho.observer_id',actor,true);
  part=dreamecho_memory.export_branch_fork_part(t,p,r,i,b,cutoff,at_time,ARRAY(SELECT jsonb_array_elements_text(coalesce(result->'dreamechoLocalGroupIds','[]'::jsonb))),ARRAY(SELECT jsonb_array_elements_text(coalesce(result->'dreamechoAliasGroupIds','[]'::jsonb))));
  FOREACH key_name IN ARRAY ARRAY['sources','inheritedAcquisitions','source_bodies','source_grants','disclosure_grants','dependencies','evidence_groups','bootstraps','records','actorBindings','dreamechoLocalGroupIds','dreamechoAliasGroupIds']LOOP
   SELECT coalesce(jsonb_agg(v ORDER BY v::text),'[]')INTO values_json FROM(SELECT DISTINCT value v FROM jsonb_array_elements(coalesce(result->key_name,'[]')||coalesce(part->key_name,'[]')))q;
   result=jsonb_set(result,ARRAY[key_name],values_json,true);
  END LOOP;
  SELECT coalesce(jsonb_agg(v ORDER BY v->>'source_id'),'[]')INTO values_json FROM(
   SELECT base||jsonb_build_object('parent_certificates',jsonb_object_agg(cert.key,cert.value))v FROM(SELECT value-'parent_certificates'base,value->'parent_certificates'certificates FROM jsonb_array_elements(coalesce(result->'links','[]')||coalesce(part->'links','[]')))q CROSS JOIN LATERAL jsonb_each(q.certificates)cert GROUP BY base
  )merged;result=jsonb_set(result,ARRAY['links'],values_json,true);
 END LOOP;
 PERFORM set_config('dreamecho.observer_id',prior,true);
 result=result-'dreamechoLocalGroupIds'-'dreamechoAliasGroupIds';
 IF jsonb_array_length(result->'sources')>256 OR octet_length(result::text)>4194304 THEN RAISE EXCEPTION 'Complete actor fork budget exceeded' USING ERRCODE='23514';END IF;
 RETURN result;
END $$;

RESET ROLE;


