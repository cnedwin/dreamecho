-- Qualify the evidence column independently from the immutable target-id parameter.
-- Preserve existing role, signature, INVOKER security and all scope/source checks.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_memory.read_story_profile_command_target(t text,p text,r text,i text,b text,o text,purpose_name text,id text,origin jsonb)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE body jsonb;primary_id text;origin_kind text;groups jsonb='[]';g record;wrapper jsonb;ids text[];
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)AND dreamecho_operations.observer_matches(o),false)OR origin->>'tenantId'IS DISTINCT FROM t OR origin->>'instanceId'IS DISTINCT FROM i THEN RAISE EXCEPTION 'Exact current story target scope required' USING ERRCODE='42501';END IF;
 IF origin->>'branchId'=b THEN
  SELECT m.projection->'body',m.source_id,CASE WHEN pr.memory_id IS NOT NULL THEN'native_world'ELSE'native_command'END INTO body,primary_id,origin_kind FROM dreamecho_memory.records m LEFT JOIN dreamecho_memory.committed_memory_provenance pr USING(tenant_id,principal_id,region,instance_id,branch_id,memory_id)WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.memory_id,m.observer_id)=(t,p,r,i,b,id,o)AND m.layer IN('L4','L5')AND m.lifecycle='ACTIVE'AND m.valid_from<=clock_timestamp()AND(m.valid_until IS NULL OR m.valid_until>clock_timestamp())AND(pr.memory_id IS NOT NULL OR dreamecho_memory.story_profile_command_record_admitted(t,p,r,i,b,id,o));
  IF body IS NULL OR NOT dreamecho_memory.branch_fork_original_manifest_current(t,p,r,i,b,body->'sourceManifest')THEN RETURN NULL;END IF;
  SELECT array_agg(ref->>'sourceId')INTO ids FROM jsonb_array_elements(body#>'{sourceManifest,sources}')ref;
  IF NOT dreamecho_memory.branch_fork_record_profile_current(t,p,r,i,b,o,CASE body->>'layer'WHEN'l4_semantic'THEN'L4'ELSE'L5'END,body,primary_id,ids,NULL,purpose_name)THEN RETURN NULL;END IF;
  IF body->>'layer'='l4_semantic'AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.profile_facts f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.memory_id,f.observer_id,f.purpose,f.fact_id)=(t,p,r,i,b,id,o,purpose_name,body#>>'{fact,factId}'))THEN RETURN NULL;END IF;
  FOR g IN SELECT x.*FROM dreamecho_memory.evidence_groups x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.purpose)=(t,p,r,i,b,purpose_name)AND(x.public OR x.observer_id=o)AND x.valid_from<=clock_timestamp()AND(x.valid_until IS NULL OR x.valid_until>clock_timestamp())AND(body->>'layer'='l4_semantic'AND(body->'evidenceGroups'||coalesce(body#>'{fact,supportingEvidence}','[]')||coalesce(body#>'{fact,counterEvidence}','[]'))@>jsonb_build_array(x.group_id)OR body->>'layer'='l5_relationship'AND EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.observer_id,a.purpose,a.source_id)=(t,p,r,i,b,o,purpose_name,x.components#>>'{claim,source,sourceId}')AND body->'basisObservationIds'@>jsonb_build_array(a.observation_id))AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources es WHERE(es.tenant_id,es.principal_id,es.region,es.instance_id,es.branch_id,es.group_id)=(t,p,r,i,b,x.group_id)AND NOT es.source_id=ANY(ids)))LOOP
   groups=groups||jsonb_build_array(jsonb_build_object('groupId',g.group_id,'originScope',origin,'groupHash','sha256:'||encode(sha256(convert_to(g.components::text,'UTF8')),'hex'),'components',g.components));
  END LOOP;
 ELSE
  SELECT x INTO wrapper FROM jsonb_array_elements(dreamecho_memory.read_branch_fork_records(t,p,r,i,b,o,purpose_name))x WHERE x#>>'{memory,memoryId}'=id AND x->'originScope'=origin;
  body=wrapper->'memory';primary_id=wrapper->>'primarySourceId';origin_kind='inherited';
  FOR g IN SELECT *FROM dreamecho_memory.read_branch_fork_groups(t,p,r,i,b,purpose_name,'private',o)LOOP
   IF(body->>'layer'='l4_semantic'AND(body->'evidenceGroups'||coalesce(body#>'{fact,supportingEvidence}','[]')||coalesce(body#>'{fact,counterEvidence}','[]'))@>jsonb_build_array(g.group_id))OR(body->>'layer'='l5_relationship'AND EXISTS(SELECT 1 FROM jsonb_array_elements(body#>'{sourceManifest,sources}')ref WHERE ref->>'sourceId'=g.components#>>'{claim,source,sourceId}'))THEN
    groups=groups||jsonb_build_array(jsonb_build_object('groupId',g.group_id,'originScope',origin,'groupHash','sha256:'||encode(sha256(convert_to(g.components::text,'UTF8')),'hex'),'components',g.components));
   END IF;
  END LOOP;
 END IF;
 IF body IS NULL OR body->>'observerCharacterId'IS DISTINCT FROM o OR body->>'ownerPrincipalId'IS DISTINCT FROM p OR jsonb_array_length(groups)NOT BETWEEN 1 AND 96 THEN RETURN NULL;END IF;
 IF body->>'layer'='l4_semantic'AND(jsonb_array_length(groups)IS DISTINCT FROM(SELECT count(DISTINCT evidence_id.value)::integer FROM jsonb_array_elements_text(body->'evidenceGroups'||coalesce(body#>'{fact,supportingEvidence}','[]')||coalesce(body#>'{fact,counterEvidence}','[]')) AS evidence_id(value))OR body#>>'{fact,purpose}'IS DISTINCT FROM purpose_name OR body#>>'{fact,subjectKind}'NOT IN('player_persona','character_perspective'))THEN RETURN NULL;END IF;
 RETURN jsonb_build_object('body',body,'primary',primary_id,'originKind',origin_kind,'groups',groups);
END $$;
RESET ROLE;
