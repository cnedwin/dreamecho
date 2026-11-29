-- Preserve actual actor binding metadata gathered under each observer; never fabricate acquisitions.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_memory.export_branch_fork_all(t text,p text,r text,i text,b text,cutoff bigint,at_time timestamptz)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE result jsonb;part jsonb;actor text;key_name text;values_json jsonb;prior text=coalesce(current_setting('dreamecho.observer_id',true),'');
BEGIN
 IF prior<>''THEN RAISE EXCEPTION 'Actor-scoped fork cannot widen to another actor' USING ERRCODE='42501';END IF;
 result=dreamecho_memory.export_branch_fork(t,p,r,i,b,cutoff,at_time);
 FOR actor IN SELECT x->>'character_id'FROM dreamecho_world.branch_fork_snapshots s CROSS JOIN LATERAL jsonb_array_elements(s.runtime_state->'runtime_characters')x WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.event_sequence,s.captured_at)=(t,p,r,i,b,cutoff,at_time)ORDER BY x->>'character_id'LOOP
  PERFORM set_config('dreamecho.observer_id',actor,true);
  part=dreamecho_memory.export_branch_fork(t,p,r,i,b,cutoff,at_time);
  FOREACH key_name IN ARRAY ARRAY['sources','inheritedAcquisitions','source_bodies','source_grants','disclosure_grants','dependencies','evidence_groups','bootstraps','records','actorBindings']LOOP
   SELECT coalesce(jsonb_agg(v ORDER BY v::text),'[]')INTO values_json FROM(SELECT DISTINCT value v FROM jsonb_array_elements(coalesce(result->key_name,'[]')||coalesce(part->key_name,'[]')))q;
   result=jsonb_set(result,ARRAY[key_name],values_json,true);
  END LOOP;
  SELECT coalesce(jsonb_agg(v ORDER BY v->>'source_id'),'[]')INTO values_json FROM(
   SELECT base||jsonb_build_object('parent_certificates',jsonb_object_agg(cert.key,cert.value))v FROM(SELECT value-'parent_certificates'base,value->'parent_certificates'certificates FROM jsonb_array_elements(coalesce(result->'links','[]')||coalesce(part->'links','[]')))q CROSS JOIN LATERAL jsonb_each(q.certificates)cert GROUP BY base
  )merged;result=jsonb_set(result,ARRAY['links'],values_json,true);
 END LOOP;
 PERFORM set_config('dreamecho.observer_id',prior,true);
 IF jsonb_array_length(result->'sources')>256 OR octet_length(result::text)>4194304 THEN RAISE EXCEPTION 'Complete actor fork budget exceeded' USING ERRCODE='23514';END IF;
 RETURN result;
END $$;
RESET ROLE;
