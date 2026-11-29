-- Source-kind access belongs only to the sources trigger row type.
-- Preserve every V1/V2 ingress, initial cognition, permission and disclosure check.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_memory.close_approved_experiment_ingress()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE o dreamecho_memory.approved_experiment_ingress%ROWTYPE;src dreamecho_memory.sources%ROWTYPE;body text;expected jsonb;actual jsonb;a record;purpose_name text;permission_name text;BEGIN
 IF TG_TABLE_NAME='sources'THEN
  IF NEW.source_kind<>'content_approved_experiment_projection'THEN RETURN NEW;END IF;
 END IF;
 SELECT * INTO o FROM dreamecho_memory.approved_experiment_ingress q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id,q.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id);IF NOT FOUND THEN RAISE EXCEPTION 'Real approved source origin required' USING ERRCODE='23514';END IF;
 IF o.origin_json#>>'{grant,compilerPolicy}'='dreamecho.approved_experiment.public_projection.v2' THEN PERFORM dreamecho_memory.check_approved_ingress_v2(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id);RETURN NEW;END IF;
 SELECT * INTO src FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id);SELECT b.body INTO body FROM dreamecho_memory.source_bodies b WHERE(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id,b.source_id,b.source_revision)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1);
 IF src.source_kind<>'content_approved_experiment_projection'OR src.observer_id IS NOT NULL OR src.revision<>1 OR src.content_hash<>o.projection_hash OR body IS NULL OR octet_length(body)>131072 OR dreamecho_commerce.performance_account_raw_hash(body)<>o.projection_hash OR NOT dreamecho_memory.approved_experiment_source_current(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)THEN RAISE EXCEPTION 'Exact independently approved public source bytes required' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(x->'characterId'ORDER BY x->>'characterId')INTO expected FROM jsonb_array_elements(body::jsonb->'characters')x;SELECT jsonb_agg(x.observer_id ORDER BY x.observer_id)INTO actual FROM dreamecho_memory.approved_experiment_initial_observers x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id);
 IF jsonb_array_length(expected)<>2 OR actual IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Only complete actual initial roster can acquire this source' USING ERRCODE='23514';END IF;
 FOR a IN SELECT * FROM dreamecho_memory.approved_experiment_initial_observers x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)LOOP
  IF a.imported_at<>o.imported_at OR a.scene_id<>o.scene_id OR a.scene_id IS DISTINCT FROM body::jsonb#>>'{scene,sceneId}'OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_characters c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.character_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,a.observer_id)AND c.present)THEN RAISE EXCEPTION 'Actual initial scene/presence observation required' USING ERRCODE='23514';END IF;
  FOREACH purpose_name IN ARRAY ARRAY['story_generation','character_response']LOOP
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.acquisition_kind,x.event_sequence,x.acquired_at,x.observation_id)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,a.observer_id,purpose_name,'INITIAL',0,a.imported_at,a.observation_id))THEN RAISE EXCEPTION 'Persisted actual INITIAL certificate required' USING ERRCODE='23514';END IF;
   FOREACH permission_name IN ARRAY ARRAY['metadata.read','generation.use']LOOP IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_grants x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.permission,x.valid_until)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,a.observer_id,purpose_name,permission_name,o.expires_at))THEN RAISE EXCEPTION 'Separate actual metadata/generation rights required' USING ERRCODE='23514';END IF;END LOOP;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.audience_kind,x.valid_until)=(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,1,a.observer_id,purpose_name,'PUBLIC',o.expires_at)AND x.audience_id IS NULL)THEN RAISE EXCEPTION 'Actual public disclosure required' USING ERRCODE='23514';END IF;
  END LOOP;
 END LOOP;RETURN NEW;
END $$;

RESET ROLE;
