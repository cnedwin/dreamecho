-- Link accepted logical routing to actual immutable physical dispatch evidence.
-- Keep distinct hashes and all source, context, actor and committed coverage checks.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_content.publication_coverage_probe_v2(t text,p text,r text,src jsonb,ids text[],required jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE points jsonb:='[]';req jsonb;proof jsonb;g dreamecho_content.private_playtest_grants%ROWTYPE;o dreamecho_memory.content_ingress_origins%ROWTYPE;ev record;root jsonb;before_scene text;after_scene text;accepted_route_hash text;dispatch_route_hash text;all_ok boolean:=true;BEGIN
 FOR req IN SELECT value FROM jsonb_array_elements(required)LOOP
  proof:=NULL;
  FOR g IN SELECT q.*FROM dreamecho_content.private_playtest_grants q WHERE(q.tenant_id,q.principal_id,q.region)=(t,p,r)AND q.grant_id::text=ANY(ids)ORDER BY q.grant_id LOOP
   IF NOT dreamecho_content.private_playtest_active(t,p,r,g.grant_id,g.viewer_principal_id)THEN CONTINUE;END IF;
   FOR o IN SELECT q.*FROM dreamecho_memory.content_ingress_origins q WHERE(q.tenant_id,q.principal_id,q.region,q.grant_author_principal_id,q.grant_id,q.projection_hash)=(t,g.viewer_principal_id,r,p,g.grant_id,g.projection_hash)ORDER BY q.imported_at DESC,q.instance_id,q.branch_id LIMIT 128 LOOP
   FOR ev IN SELECT e.*,m.actual_manifest,a.action_kind,a.object_id FROM dreamecho_operations.interaction_evidence e JOIN dreamecho_interaction.commit_receipts cr USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)JOIN dreamecho_world.events we ON(we.tenant_id,we.principal_id,we.region,we.instance_id,we.branch_id,we.event_id,we.turn_id,we.run_id,we.world_revision)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.world_event_id,e.turn_id,e.run_id,cr.world_revision_after)JOIN dreamecho_world.event_actions a ON(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.event_id)=(we.tenant_id,we.principal_id,we.region,we.instance_id,we.branch_id,we.event_id)JOIN dreamecho_memory.manifests m ON(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.turn_id,m.run_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.turn_id,e.run_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.world_version_id,e.business_outcome,e.execution_status)=(t,g.viewer_principal_id,r,o.instance_id,o.branch_id,g.world_version_id,'COMMITTED','COMMITTED')AND e.accepted_at>=g.created_at AND e.business_terminal_at>=o.imported_at AND e.business_terminal_at>=clock_timestamp()-interval'10 minutes'AND m.sealed AND m.actual_manifest->>'manifestHash'=e.source_manifest_hash ORDER BY e.business_terminal_at DESC,e.turn_id LIMIT 2048 LOOP
    SELECT x INTO root FROM jsonb_array_elements(ev.actual_manifest->'sources')x WHERE x->>'sourceId'=o.source_id;
    IF root IS NULL OR NOT dreamecho_content.publication_rehearsal_root_current(g,o,root)OR NOT dreamecho_content.publication_rehearsal_manifest_current(g,o,ev.actual_manifest)THEN CONTINUE;END IF;
    SELECT coalesce((SELECT tr.to_scene_id::text FROM dreamecho_world.story_scene_transitions tr JOIN dreamecho_world.events e USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(tr.tenant_id,tr.principal_id,tr.region,tr.instance_id,tr.branch_id)=(t,g.viewer_principal_id,r,o.instance_id,o.branch_id)AND e.world_revision<(SELECT world_revision FROM dreamecho_world.events x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_id)=(t,g.viewer_principal_id,r,o.instance_id,o.branch_id,ev.world_event_id))ORDER BY e.world_revision DESC LIMIT 1),src#>>'{scene,sceneId}')INTO before_scene;
    SELECT coalesce((SELECT tr.to_scene_id::text FROM dreamecho_world.story_scene_transitions tr WHERE(tr.tenant_id,tr.principal_id,tr.region,tr.instance_id,tr.branch_id,tr.event_id)=(t,g.viewer_principal_id,r,o.instance_id,o.branch_id,ev.world_event_id)),before_scene)INTO after_scene;
    SELECT a.route_hash INTO accepted_route_hash FROM dreamecho_commerce.player_turn_admissions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.turn_id,a.run_id)=(t,g.viewer_principal_id,r,o.instance_id,o.branch_id,ev.turn_id,ev.run_id);
    SELECT da.route_hash INTO dispatch_route_hash
     FROM dreamecho_operations.player_text_dispatch_bindings physical
     JOIN dreamecho_operations.dispatch_authorizations da USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
     WHERE(physical.tenant_id,physical.principal_id,physical.region,physical.instance_id,physical.branch_id,physical.turn_id,physical.run_id)
      =(t,g.viewer_principal_id,r,o.instance_id,o.branch_id,ev.turn_id,ev.run_id)
     AND da.status='SUCCEEDED' AND da.route_hash=physical.factory_route_hash
     AND physical.binding_json::jsonb#>>'{budget,body,acceptedRouteHash}'=accepted_route_hash
     ORDER BY physical.actor_character_id,physical.dispatch_id LIMIT 1;
    IF accepted_route_hash IS NULL OR dispatch_route_hash IS NULL THEN CONTINUE;END IF;
    IF req->>'kind'<>'item'AND before_scene IS DISTINCT FROM req->>'sceneId'THEN CONTINUE;END IF;
    CASE req->>'kind'
     WHEN'scene'THEN NULL;
     WHEN'choice'THEN IF ev.action_kind<>'chose'OR ev.object_id IS DISTINCT FROM req->>'objectId'OR after_scene IS DISTINCT FROM req->>'targetSceneId'OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_options option_row WHERE(option_row.tenant_id,option_row.principal_id,option_row.region,option_row.instance_id,option_row.branch_id,option_row.option_id,option_row.decision_id)=(t,g.viewer_principal_id,r,o.instance_id,o.branch_id,ev.object_id,req->>'decisionPointId'))THEN CONTINUE;END IF;
     WHEN'item'THEN IF ev.action_kind<>'used_item'OR ev.object_id IS DISTINCT FROM req->>'objectId'THEN CONTINUE;END IF;
     WHEN'hotspot'THEN IF ev.action_kind<>'observed'OR ev.object_id IS DISTINCT FROM req->>'objectId'THEN CONTINUE;END IF;
     WHEN'actor'THEN
      SELECT (SELECT da.route_hash FROM dreamecho_operations.player_text_dispatch_bindings physical JOIN dreamecho_operations.dispatch_authorizations da USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)JOIN dreamecho_operations.dispatch_bindings db USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)JOIN dreamecho_memory.context_receipts receipt ON(receipt.tenant_id,receipt.principal_id,receipt.region,receipt.instance_id,receipt.branch_id,receipt.turn_id,receipt.run_id,receipt.context_hash)=(db.tenant_id,db.principal_id,db.region,db.instance_id,db.branch_id,db.turn_id,db.run_id,db.context_hash)WHERE(physical.tenant_id,physical.principal_id,physical.region,physical.instance_id,physical.branch_id,physical.turn_id,physical.run_id,physical.actor_character_id,da.status)=(t,g.viewer_principal_id,r,o.instance_id,o.branch_id,ev.turn_id,ev.run_id,req->>'objectId','SUCCEEDED')AND da.route_hash=physical.factory_route_hash AND physical.binding_json::jsonb#>>'{budget,body,acceptedRouteHash}'=accepted_route_hash AND receipt.receipt#>'{sourceManifest,sources}'@>jsonb_build_array(root)AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.character_bootstrap_bindings bootstrap JOIN LATERAL jsonb_array_elements(receipt.receipt#>'{sourceManifest,sources}')ref ON ref->>'sourceId'=bootstrap.configuration_source_id WHERE(bootstrap.tenant_id,bootstrap.principal_id,bootstrap.region,bootstrap.instance_id,bootstrap.branch_id)=(t,g.viewer_principal_id,r,o.instance_id,o.branch_id)) ORDER BY physical.dispatch_id LIMIT 1)INTO dispatch_route_hash;
      IF dispatch_route_hash IS NULL THEN CONTINUE;END IF;
     WHEN'private_planner'THEN CONTINUE; -- A later separate finite-plan boundary supplies real two-stage proofs; never infer them from public dialogue.
     ELSE RAISE EXCEPTION 'Unknown exact source coverage kind' USING ERRCODE='23514';
    END CASE;
    proof:=jsonb_build_object('grantId',g.grant_id,'instanceId',o.instance_id,'branchId',o.branch_id,'turnId',ev.turn_id,'runId',ev.run_id,'worldEventId',ev.world_event_id,'sourceManifestHash',ev.source_manifest_hash,'initialSource',root,'beforeSceneId',before_scene,'afterSceneId',after_scene,'actionKind',ev.action_kind,'objectId',ev.object_id,'acceptedRouteHash',accepted_route_hash,'dispatchRouteHash',dispatch_route_hash);EXIT;
   END LOOP;
   IF proof IS NOT NULL THEN EXIT;END IF;
   END LOOP;
   IF proof IS NOT NULL THEN EXIT;END IF;
  END LOOP;
  IF proof IS NULL THEN all_ok:=false;END IF;
  points:=points||jsonb_build_array(jsonb_build_object('requirement',req,'result',CASE WHEN proof IS NULL THEN'NOT_RUN'ELSE'PASS'END,'proof',proof));
 END LOOP;
 RETURN jsonb_build_object('schemaVersion','2','status',CASE WHEN all_ok THEN'PASS'ELSE'NOT_RUN'END,'points',points);
END $$;

RESET ROLE;
