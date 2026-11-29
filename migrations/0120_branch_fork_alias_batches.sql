-- DRAFT ONLY: 0118 with inherited acquisition/group/record loops replaced.
-- DRAFT ONLY: 0116 with only links/sources loops replaced; review current columns and execution.
-- DRAFT ONLY: derived from 0101; current column lists require migration-order review.
-- Use static typed recordset batches; every original observer and row guard remains enabled.
-- DreamEcho mounts an exact current-authorized historical snapshot with one server-side export.
-- Copying a source never creates a new public admission, grant or acquisition.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_memory.mount_branch_fork(t text,p text,r text,i text,child text,parent text,cutoff bigint,at_time timestamptz,payload jsonb)RETURNS void
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE command dreamecho_world.branch_fork_commands%ROWTYPE;expected jsonb;scope_row jsonb;edge jsonb;x jsonb;rows_json jsonb;n text;actor_scope text;batch record;prior_observer text=coalesce(current_setting('dreamecho.observer_id',true),'');old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,parent),false)THEN RAISE EXCEPTION 'Fork Memory parent scope denied' USING ERRCODE='42501';END IF;
 SELECT * INTO command FROM dreamecho_world.branch_fork_commands c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.parent_branch_id,c.fork_sequence,c.snapshot_captured_at)=(t,p,r,i,child,parent,cutoff,at_time);
 IF command.branch_id IS NULL THEN RAISE EXCEPTION 'Fork Memory requires exact World command' USING ERRCODE='23514';END IF;
 expected=dreamecho_memory.export_branch_fork_all(t,p,r,i,parent,cutoff,at_time);
 IF payload IS NOT NULL AND payload IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Fork Memory source payload changed or incomplete' USING ERRCODE='23514';END IF;
 -- NULL requests the authoritative in-database export, never caller assertions.
 payload=expected;
 edge=jsonb_build_object('fromBranchId',parent,'toBranchId',child,'forkAtEventSequence',cutoff,'snapshotHash',command.snapshot_hash,'snapshotCapturedAt',at_time);
 scope_row=jsonb_build_object('tenant_id',t,'principal_id',p,'region',r,'instance_id',i,'branch_id',child);
 PERFORM set_config('dreamecho.branch_id',child,true);
 INSERT INTO dreamecho_memory.governance_controls(tenant_id,principal_id,region,instance_id,branch_id,learning_enabled,read_ready,generation_ready,journal_digest)VALUES(t,p,r,i,child,(payload#>>'{governance,learning_enabled}')::boolean,true,true,'sha256:'||repeat('0',64));
 -- Bind every alias before inserting its bytes; the deferred FK permits this
 -- ordering while the live origin gate already applies to the body INSERT.
 FOR batch IN
  SELECT coalesce(item.value->>'observer_id','') AS observer_scope,
   jsonb_agg(item.value||scope_row||jsonb_build_object('parent_branch_id',parent,'lineage',(item.value->'lineage')||jsonb_build_array(edge)) ORDER BY item.ord) AS batch_rows,
   min(item.ord) AS first_ord
  FROM jsonb_array_elements(payload->'links') WITH ORDINALITY AS item(value,ord)
  GROUP BY coalesce(item.value->>'observer_id','') ORDER BY first_ord
 LOOP
  PERFORM set_config('dreamecho.observer_id',batch.observer_scope,true);
  INSERT INTO dreamecho_memory.branch_fork_sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,parent_branch_id,observer_id,parent_certificates,origin_source,origin_scope,lineage)
  SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.source_id,row_data.parent_branch_id,row_data.observer_id,row_data.parent_certificates,row_data.origin_source,row_data.origin_scope,row_data.lineage
  FROM jsonb_populate_recordset(NULL::dreamecho_memory.branch_fork_sources,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
 END LOOP;
 -- All original links are inserted before any child source, as before.
 FOR batch IN
  SELECT coalesce(item.value->>'observer_id','') AS observer_scope,
   jsonb_agg(CASE WHEN (item.value||scope_row)->>'source_kind' IN ('content_playtest_projection','content_approved_experiment_projection') THEN (item.value||scope_row)||jsonb_build_object('source_kind','checkpoint') ELSE item.value||scope_row END ORDER BY item.ord) AS batch_rows,
   min(item.ord) AS first_ord
  FROM jsonb_array_elements(payload->'sources') WITH ORDINALITY AS item(value,ord)
  GROUP BY coalesce(item.value->>'observer_id','') ORDER BY first_ord
 LOOP
  PERFORM set_config('dreamecho.observer_id',batch.observer_scope,true);
  INSERT INTO dreamecho_memory.sources(tenant_id,principal_id,region,instance_id,branch_id,source_id,revision,observer_id,source_kind,content_hash,lifecycle,deletion_epoch,recorded_at)
  SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.source_id,row_data.revision,row_data.observer_id,row_data.source_kind,row_data.content_hash,row_data.lifecycle,row_data.deletion_epoch,row_data.recorded_at
  FROM jsonb_populate_recordset(NULL::dreamecho_memory.sources,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
 END LOOP;
 FOREACH n IN ARRAY ARRAY['source_bodies','dependencies','source_grants','disclosure_grants']LOOP
  FOR batch IN
   WITH items AS (
    SELECT item.value AS row_json,item.ord,
     CASE WHEN n='dependencies' THEN
      (SELECT coalesce(src.value->>'observer_id','') FROM jsonb_array_elements(payload->'sources') WITH ORDINALITY AS src(value,ord) WHERE src.value->>'source_id'=item.value->>'child_source_id' ORDER BY src.ord LIMIT 1)
     ELSE coalesce(item.value->>'observer_id','') END AS observer_scope
    FROM jsonb_array_elements(payload->n) WITH ORDINALITY AS item(value,ord)
   )
   SELECT observer_scope,jsonb_agg(row_json||scope_row ORDER BY ord) AS batch_rows,min(ord) AS first_ord
   FROM items GROUP BY observer_scope ORDER BY first_ord
  LOOP
   PERFORM set_config('dreamecho.observer_id',batch.observer_scope,true);
   -- Explicit ordinality preserves original order within each observer group.
   CASE n
    WHEN 'source_bodies' THEN
     INSERT INTO dreamecho_memory.source_bodies(tenant_id,principal_id,region,instance_id,branch_id,source_id,source_revision,observer_id,body) SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.source_id,row_data.source_revision,row_data.observer_id,row_data.body FROM jsonb_populate_recordset(NULL::dreamecho_memory.source_bodies,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
    WHEN 'dependencies' THEN
     INSERT INTO dreamecho_memory.dependencies(tenant_id,principal_id,region,instance_id,branch_id,parent_source_id,child_source_id) SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.parent_source_id,row_data.child_source_id FROM jsonb_populate_recordset(NULL::dreamecho_memory.dependencies,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
    WHEN 'source_grants' THEN
     INSERT INTO dreamecho_memory.source_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,permission,valid_until,permission_epoch) SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.record_id,row_data.source_id,row_data.source_revision,row_data.observer_id,row_data.purpose,row_data.permission,row_data.valid_until,row_data.permission_epoch FROM jsonb_populate_recordset(NULL::dreamecho_memory.source_grants,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
    WHEN 'disclosure_grants' THEN
     INSERT INTO dreamecho_memory.disclosure_grants(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,audience_kind,audience_id,valid_until) SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.record_id,row_data.source_id,row_data.source_revision,row_data.observer_id,row_data.purpose,row_data.audience_kind,row_data.audience_id,row_data.valid_until FROM jsonb_populate_recordset(NULL::dreamecho_memory.disclosure_grants,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
    ELSE RAISE EXCEPTION 'Unexpected fork mount table' USING ERRCODE='23514';
   END CASE;
  END LOOP;
 END LOOP;
 -- These records preserve original acquisitions without creating observations,
 -- acquisition rows, independent evidence counts, events or committed turns.
 FOR batch IN
  SELECT item.value->>'observer_id' AS observer_scope,
   jsonb_agg(item.value||scope_row||jsonb_build_object('lineage',(item.value->'lineage')||jsonb_build_array(edge)) ORDER BY item.ord) AS batch_rows,min(item.ord) AS first_ord
  FROM jsonb_array_elements(payload->'inheritedAcquisitions') WITH ORDINALITY AS item(value,ord)
  GROUP BY item.value->>'observer_id' ORDER BY first_ord
 LOOP
  PERFORM set_config('dreamecho.observer_id',batch.observer_scope,true);
  INSERT INTO dreamecho_memory.branch_fork_acquisitions(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,origin_acquisition,origin_scope,lineage)
  SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.record_id,row_data.source_id,row_data.source_revision,row_data.observer_id,row_data.purpose,row_data.origin_acquisition,row_data.origin_scope,row_data.lineage
  FROM jsonb_populate_recordset(NULL::dreamecho_memory.branch_fork_acquisitions,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
 END LOOP;
 IF payload->'ingress'<>'null'::jsonb THEN
  PERFORM set_config('dreamecho.observer_id','',true);
  INSERT INTO dreamecho_memory.branch_fork_ingresses(tenant_id,principal_id,region,instance_id,branch_id,source_id,origin_row,actor_bindings)VALUES(t,p,r,i,child,payload#>>'{ingress,source_id}',payload->'ingress',payload->'actorBindings');
 END IF;
 FOR x IN SELECT value FROM jsonb_array_elements(payload->'bootstraps')LOOP
  PERFORM set_config('dreamecho.observer_id',x->>'observer_id',true);
  INSERT INTO dreamecho_memory.branch_fork_bootstraps(tenant_id,principal_id,region,instance_id,branch_id,observer_id,bootstrap_row)VALUES(t,p,r,i,child,x->>'observer_id',x);
 END LOOP;
 FOR batch IN
  SELECT coalesce(item.value->>'observer_id','') AS observer_scope,
   jsonb_agg(scope_row||jsonb_build_object('group_id',item.value->>'group_id','origin_scope',item.value->'origin_scope','origin_branch_id',item.value->>'origin_branch_id','components_hash',item.value->>'components_hash','source_ids',to_jsonb(ARRAY(SELECT jsonb_array_elements_text(item.value->'source_ids'))),'observer_id',item.value->>'observer_id','public',(item.value->>'public')::boolean,'purpose',item.value->>'purpose') ORDER BY item.ord) AS batch_rows,min(item.ord) AS first_ord
  FROM jsonb_array_elements(payload->'evidence_groups') WITH ORDINALITY AS item(value,ord)
  GROUP BY coalesce(item.value->>'observer_id','') ORDER BY first_ord
 LOOP
  PERFORM set_config('dreamecho.observer_id',batch.observer_scope,true);
  INSERT INTO dreamecho_memory.branch_fork_groups(tenant_id,principal_id,region,instance_id,branch_id,group_id,origin_scope,origin_branch_id,components_hash,source_ids,observer_id,public,purpose)
  SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.group_id,row_data.origin_scope,row_data.origin_branch_id,row_data.components_hash,row_data.source_ids,row_data.observer_id,row_data.public,row_data.purpose
  FROM jsonb_populate_recordset(NULL::dreamecho_memory.branch_fork_groups,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
 END LOOP;
 FOR batch IN
  SELECT item.value->>'observer_id' AS observer_scope,
   jsonb_agg(item.value||scope_row||jsonb_build_object('lineage',(item.value->'lineage')||jsonb_build_array(edge)) ORDER BY item.ord) AS batch_rows,min(item.ord) AS first_ord
  FROM jsonb_array_elements(payload->'records') WITH ORDINALITY AS item(value,ord)
  GROUP BY item.value->>'observer_id' ORDER BY first_ord
 LOOP
  PERFORM set_config('dreamecho.observer_id',batch.observer_scope,true);
  INSERT INTO dreamecho_memory.branch_fork_records(tenant_id,principal_id,region,instance_id,branch_id,memory_id,observer_id,origin_branch_id,origin_scope,primary_source_id,source_ids,projection_hash,layer,purpose,facet,evidence_status,lineage)
  SELECT row_data.tenant_id,row_data.principal_id,row_data.region,row_data.instance_id,row_data.branch_id,row_data.memory_id,row_data.observer_id,row_data.origin_branch_id,row_data.origin_scope,row_data.primary_source_id,row_data.source_ids,row_data.projection_hash,row_data.layer,row_data.purpose,row_data.facet,row_data.evidence_status,row_data.lineage
  FROM jsonb_populate_recordset(NULL::dreamecho_memory.branch_fork_records,batch.batch_rows) WITH ORDINALITY AS row_data ORDER BY row_data.ordinality;
 END LOOP;
 PERFORM set_config('dreamecho.observer_id',prior_observer,true);
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
END $$;

RESET ROLE;





