-- DreamEcho fork replay: disambiguate SQL element columns from the PL/pgSQL loop value.
-- Preserve every replay predicate, function owner and invoker authority.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_world.assert_branch_fork_state(t text,p text,r text,i text,b text)RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE f dreamecho_world.branch_fork_commands%ROWTYPE;snap jsonb;w dreamecho_world.branches%ROWTYPE;n bigint;table_name text;expected_rows jsonb;actual_rows jsonb;v jsonb;base_scene text;wanted_scene text;display_scene text;ev record;metric record;replay_before_value bigint;replay_after_value bigint;metric_rev bigint;last_event text;rule record;expected_effect_count bigint=0;expected_metric_count bigint=0;baseline_revision bigint;baseline_event text;baseline_event_branch text;old_b text=current_setting('dreamecho.branch_id',true);old_i text=current_setting('dreamecho.instance_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r),false)THEN RAISE EXCEPTION 'Fork replay owner denied' USING ERRCODE='42501';END IF;
 SELECT * INTO f FROM dreamecho_world.branch_fork_commands x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b);IF f.branch_id IS NULL THEN RAISE EXCEPTION 'Fork replay command missing' USING ERRCODE='23514';END IF;
 PERFORM set_config('dreamecho.instance_id',i,true),set_config('dreamecho.branch_id',b,true);
 SELECT * INTO w FROM dreamecho_world.branches x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b);
 SELECT x.runtime_state INTO snap FROM dreamecho_world.branch_fork_snapshots x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_sequence,x.state_hash)=(t,p,r,i,f.parent_branch_id,f.fork_sequence,f.snapshot_hash);
 IF snap IS NULL OR w.revision<f.fork_sequence OR(w.parent_branch_id,w.fork_sequence)IS DISTINCT FROM(f.parent_branch_id,f.fork_sequence)THEN RAISE EXCEPTION 'Fork replay baseline mismatch' USING ERRCODE='23514';END IF;
 FOREACH table_name IN ARRAY ARRAY['runtime_options','runtime_rules','runtime_hotspots','public_scene_catalog','private_scene_transition_rules','private_playtest_choice_bindings','story_scene_catalog','story_decision_scenes','story_transition_rules']LOOP
  SELECT coalesce(jsonb_agg(x||jsonb_build_object('branch_id',b)ORDER BY(x||jsonb_build_object('branch_id',b))::text),'[]')INTO expected_rows FROM jsonb_array_elements(snap->table_name)x;
  EXECUTE format('SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),''[]'')FROM dreamecho_world.%I x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)',table_name)INTO actual_rows USING t,p,r,i,b;
  IF actual_rows IS DISTINCT FROM expected_rows THEN RAISE EXCEPTION 'Fork static catalog/rule replay mismatch in %',table_name USING ERRCODE='23514';END IF;
 END LOOP;
 SELECT count(*)INTO n FROM dreamecho_world.events e WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b);
 IF n<>w.revision-f.fork_sequence OR EXISTS(SELECT 1 FROM dreamecho_world.events e LEFT JOIN dreamecho_interaction.commit_receipts c USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)AND(e.world_revision<=f.fork_sequence OR e.world_revision>w.revision OR e.event_sequence<>e.world_revision OR c.turn_id IS NULL OR c.world_revision_after<>e.world_revision))THEN RAISE EXCEPTION 'Fork replay requires contiguous actual local commits' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.events e LEFT JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)AND a.event_id IS NULL)THEN RAISE EXCEPTION 'Fork event action missing' USING ERRCODE='23514';END IF;
 base_scene=snap#>>'{runtime_scenes,0,scene_id}';wanted_scene=base_scene;display_scene=coalesce(snap#>>'{runtime_scenes,0,last_presentation_scene_id}',base_scene);
 FOR ev IN SELECT e.*,a.action_kind,a.object_id,a.character_id FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)ORDER BY e.event_sequence LOOP
  display_scene=wanted_scene;
  IF ev.action_kind='chose'THEN
   IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_options o JOIN dreamecho_world.runtime_decisions d USING(tenant_id,principal_id,region,instance_id,branch_id,decision_id)WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.option_id)=(t,p,r,i,b,ev.object_id)AND o.available AND(o.required_item_id IS NULL OR coalesce((SELECT(inventory_row.value->>'quantity')::bigint FROM jsonb_array_elements(snap->'runtime_inventory') AS inventory_row(value) WHERE inventory_row.value->>'item_id'=o.required_item_id),0)>(SELECT count(*)FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,a.action_kind,a.object_id)=(t,p,r,i,b,'used_item',o.required_item_id)AND e.event_sequence<ev.event_sequence))AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(snap->'runtime_decisions') AS decision_row(value) WHERE decision_row.value->>'decision_id'=d.decision_id AND(decision_row.value->>'resolved')::boolean)AND(NOT EXISTS(SELECT 1 FROM dreamecho_world.story_decision_scenes s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b))OR EXISTS(SELECT 1 FROM dreamecho_world.story_decision_scenes s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.decision_id,s.scene_id)=(t,p,r,i,b,d.decision_id,wanted_scene))))THEN RAISE EXCEPTION 'Fork chose an unavailable baseline decision/scene' USING ERRCODE='23514';END IF;
   SELECT coalesce((SELECT x.to_scene_id FROM dreamecho_world.story_transition_rules x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.option_id,x.from_scene_id)=(t,p,r,i,b,ev.object_id,wanted_scene)),(SELECT x.to_scene_id FROM dreamecho_world.private_scene_transition_rules x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.option_id,x.from_scene_id)=(t,p,r,i,b,ev.object_id,wanted_scene)),wanted_scene)INTO wanted_scene;
  ELSIF ev.action_kind='observed'THEN
   IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_hotspots h WHERE(h.tenant_id,h.principal_id,h.region,h.instance_id,h.branch_id,h.hotspot_id,h.scene_id)=(t,p,r,i,b,ev.object_id,wanted_scene)AND h.visible)THEN RAISE EXCEPTION 'Fork observed an unavailable hotspot' USING ERRCODE='23514';END IF;
  ELSIF ev.action_kind='used_item'AND ev.character_id IS NOT NULL THEN
   IF NOT coalesce((SELECT ev.character_id=ANY(s.character_ids)FROM dreamecho_world.story_scene_catalog s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.scene_id)=(t,p,r,i,b,wanted_scene)),(SELECT(c->>'present')::boolean FROM jsonb_array_elements(snap->'runtime_characters')c WHERE c->>'character_id'=ev.character_id),false)THEN RAISE EXCEPTION 'Fork item target absent' USING ERRCODE='23514';END IF;
  END IF;
 END LOOP;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_scenes s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.scene_id)=(t,p,r,i,b,wanted_scene)AND coalesce(s.last_presentation_scene_id,s.scene_id)=display_scene)THEN RAISE EXCEPTION 'Fork scene replay mismatch' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.runtime_characters c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)AND c.present IS DISTINCT FROM coalesce((SELECT c.character_id=ANY(s.character_ids)FROM dreamecho_world.story_scene_catalog s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.scene_id)=(t,p,r,i,b,wanted_scene)),(SELECT(actor_row.value->>'present')::boolean FROM jsonb_array_elements(snap->'runtime_characters') AS actor_row(value) WHERE actor_row.value->>'character_id'=c.character_id)))THEN RAISE EXCEPTION 'Fork present cast replay mismatch' USING ERRCODE='23514';END IF;
 FOR v IN SELECT value FROM jsonb_array_elements(snap->'runtime_decisions')LOOP
  SELECT count(*)INTO n FROM dreamecho_world.event_actions a JOIN dreamecho_world.runtime_options o ON(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.option_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.object_id)WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)AND a.action_kind='chose'AND o.decision_id=v->>'decision_id';
  IF n>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.decision_id)=(t,p,r,i,b,v->>'decision_id')AND d.resolved=((v->>'resolved')::boolean OR n=1))THEN RAISE EXCEPTION 'Fork decision replay mismatch' USING ERRCODE='23514';END IF;
 END LOOP;
 FOR v IN SELECT value FROM jsonb_array_elements(snap->'runtime_inventory')LOOP
  SELECT count(*)INTO n FROM dreamecho_world.event_actions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.object_id,a.action_kind)=(t,p,r,i,b,v->>'item_id','used_item');
  IF n>(v->>'quantity')::bigint OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_inventory x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.item_id,x.quantity)=(t,p,r,i,b,v->>'item_id',(v->>'quantity')::bigint-n))THEN RAISE EXCEPTION 'Fork inventory replay mismatch' USING ERRCODE='23514';END IF;
 END LOOP;
 -- Replay every applicable rule in its authoritative ordinal, including rules
 -- whose expected effect is missing. A list of supplied effects is not a replay.
 FOR metric IN SELECT x->>'character_id'AS character_id,x->>'metric'AS metric FROM jsonb_array_elements(snap->'runtime_relationship_metrics')x UNION SELECT x.character_id::text,x.metric FROM dreamecho_world.runtime_rules x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)LOOP
  SELECT x INTO v FROM jsonb_array_elements(snap->'runtime_relationship_metrics')x WHERE x->>'character_id'=metric.character_id AND x->>'metric'=metric.metric;
  replay_before_value=coalesce((v->>'value')::bigint,0);baseline_revision=coalesce((v->>'revision')::bigint,0);metric_rev=baseline_revision;last_event=NULL;
  baseline_event=coalesce(v->>'rule_event_id',v->>'inherited_rule_event_id');baseline_event_branch=CASE WHEN v->>'rule_event_id'IS NOT NULL THEN f.parent_branch_id ELSE v->>'inherited_rule_event_branch_id'END;
  FOR ev IN SELECT e.event_id,e.event_sequence,a.action_kind,a.object_id,a.character_id FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)ORDER BY e.event_sequence LOOP
   FOR rule IN SELECT x.*FROM dreamecho_world.runtime_rules x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.character_id,x.metric,x.trigger_kind)=(t,p,r,i,b,metric.character_id,metric.metric,ev.action_kind)AND coalesce(x.trigger_option_id,x.trigger_item_id,x.trigger_hotspot_id)=ev.object_id AND(ev.action_kind<>'used_item'OR ev.character_id=x.character_id)ORDER BY x.rule_ordinal LOOP
    IF replay_before_value<rule.minimum OR replay_before_value>rule.maximum THEN RAISE EXCEPTION 'Fork rule input outside original bounds' USING ERRCODE='23514';END IF;
    replay_after_value=greatest(rule.minimum,least(rule.maximum,replay_before_value+rule.delta));
    IF replay_after_value=replay_before_value THEN CONTINUE;END IF;
    metric_rev=metric_rev+1;last_event=ev.event_id;expected_effect_count=expected_effect_count+1;
    IF NOT EXISTS(SELECT 1 FROM dreamecho_world.relationship_effects x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_id,x.rule_id,x.character_id,x.metric,x.before_value,x.after_value,x.delta,x.metric_revision)=(t,p,r,i,b,ev.event_id,rule.rule_id,metric.character_id,metric.metric,replay_before_value,replay_after_value,replay_after_value-replay_before_value,metric_rev))THEN RAISE EXCEPTION 'Fork deterministic metric effect missing or mismatched' USING ERRCODE='23514';END IF;
    replay_before_value=replay_after_value;
   END LOOP;
  END LOOP;
  IF v IS NOT NULL OR metric_rev>0 THEN
   expected_metric_count=expected_metric_count+1;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_relationship_metrics x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.character_id,x.metric,x.value,x.revision,x.inherited_revision)=(t,p,r,i,b,metric.character_id,metric.metric,replay_before_value,metric_rev,baseline_revision)AND x.rule_event_id IS NOT DISTINCT FROM last_event AND x.inherited_rule_event_id IS NOT DISTINCT FROM baseline_event AND x.inherited_rule_event_branch_id IS NOT DISTINCT FROM baseline_event_branch)THEN RAISE EXCEPTION 'Fork relationship/basis replay mismatch' USING ERRCODE='23514';END IF;
  END IF;
 END LOOP;
 IF(SELECT count(*)FROM dreamecho_world.relationship_effects x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b))<>expected_effect_count OR(SELECT count(*)FROM dreamecho_world.runtime_relationship_metrics x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b))<>expected_metric_count THEN RAISE EXCEPTION 'Fork has unexplained relationship facts' USING ERRCODE='23514';END IF;
 PERFORM set_config('dreamecho.instance_id',coalesce(old_i,''),true),set_config('dreamecho.branch_id',coalesce(old_b,''),true);
END $$;

RESET ROLE;
