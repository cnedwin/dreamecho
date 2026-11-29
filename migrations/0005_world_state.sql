-- D1 private-instance runtime state. Only world-owned facts are stored here.
-- Player input and generated private prose remain in Interaction/Memory.
SET ROLE dreamecho_migration_owner;
-- The D0 table had one trust-only score and cannot represent domain metrics.
-- Fail closed for installations needing an explicit data migration; never retain
-- two independent authoritative trust stores or silently discard their rows.
-- Hold the table DDL lock and let its owner inspect every legacy row. FORCE is restored before any grant changes.
ALTER TABLE dreamecho_world.relationship_states NO FORCE ROW LEVEL SECURITY;
DO $retire$ BEGIN
 IF EXISTS (SELECT 1 FROM dreamecho_world.relationship_states) THEN
  RAISE EXCEPTION 'D0 relationship_states data requires explicit migration before D1 world metrics';
 END IF;
END $retire$;
ALTER TABLE dreamecho_world.relationship_states FORCE ROW LEVEL SECURITY;
REVOKE ALL ON dreamecho_world.relationship_states FROM dreamecho_core;
COMMENT ON TABLE dreamecho_world.relationship_states IS 'Retired D0 authority; D1 runtime_relationship_metrics is the sole relationship authority. Existing rows block D1 migration.';
CREATE TABLE dreamecho_world.runtime_scenes (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  scene_id dreamecho_identity.opaque_id NOT NULL CHECK(scene_id ~ '^de_scene_'),
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
  UNIQUE (tenant_id,principal_id,region,instance_id,branch_id,scene_id)
);
CREATE TABLE dreamecho_world.runtime_characters (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  character_id dreamecho_identity.opaque_id NOT NULL CHECK(character_id ~ '^de_character_'),
  present boolean NOT NULL,
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,character_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id)
);
CREATE TABLE dreamecho_world.runtime_inventory (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  item_id dreamecho_identity.opaque_id NOT NULL CHECK(item_id ~ '^de_item_'),
  quantity dreamecho_identity.safe_counter NOT NULL,
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,item_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id)
);
CREATE TABLE dreamecho_world.runtime_decisions (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  decision_id dreamecho_identity.opaque_id NOT NULL CHECK(decision_id ~ '^de_decisionpoint_'),
  resolved boolean NOT NULL,
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,decision_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id)
);
CREATE TABLE dreamecho_world.runtime_options (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  option_id dreamecho_identity.opaque_id NOT NULL CHECK(option_id ~ '^de_option_'),
  decision_id dreamecho_identity.opaque_id NOT NULL,
  available boolean NOT NULL,
  required_item_id dreamecho_identity.opaque_id,
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,option_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,decision_id) REFERENCES dreamecho_world.runtime_decisions(tenant_id,principal_id,region,instance_id,branch_id,decision_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,required_item_id) REFERENCES dreamecho_world.runtime_inventory(tenant_id,principal_id,region,instance_id,branch_id,item_id)
);
CREATE TABLE dreamecho_world.runtime_hotspots (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  hotspot_id dreamecho_identity.opaque_id NOT NULL CHECK(hotspot_id ~ '^de_item_'),
  scene_id dreamecho_identity.opaque_id NOT NULL,
  visible boolean NOT NULL,
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,hotspot_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,scene_id) REFERENCES dreamecho_world.runtime_scenes(tenant_id,principal_id,region,instance_id,branch_id,scene_id)
);
CREATE TABLE dreamecho_world.runtime_rules (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  rule_id dreamecho_identity.opaque_id NOT NULL CHECK(rule_id ~ '^de_rule_'),
  rule_ordinal dreamecho_identity.safe_counter NOT NULL CHECK(rule_ordinal<128),
  trigger_kind text NOT NULL CHECK(trigger_kind IN ('chose','used_item','observed')),
  trigger_option_id dreamecho_identity.opaque_id,
  trigger_item_id dreamecho_identity.opaque_id,
  trigger_hotspot_id dreamecho_identity.opaque_id,
  character_id dreamecho_identity.opaque_id NOT NULL,
  metric text NOT NULL CHECK(metric IN ('trust','affinity','tension')),
  delta bigint NOT NULL CHECK(abs(delta::numeric)<=9007199254740991),
  minimum bigint NOT NULL CHECK(abs(minimum::numeric)<=9007199254740991),
  maximum bigint NOT NULL CHECK(abs(maximum::numeric)<=9007199254740991),
  CHECK(minimum<=maximum),
  CHECK(metric<>'trust' OR (minimum>=-10000 AND maximum<=10000)),
  CHECK((trigger_kind='chose' AND trigger_option_id IS NOT NULL AND trigger_item_id IS NULL AND trigger_hotspot_id IS NULL) OR (trigger_kind='used_item' AND trigger_option_id IS NULL AND trigger_item_id IS NOT NULL AND trigger_hotspot_id IS NULL) OR (trigger_kind='observed' AND trigger_option_id IS NULL AND trigger_item_id IS NULL AND trigger_hotspot_id IS NOT NULL)),
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,rule_id),
  UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,rule_ordinal),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,character_id) REFERENCES dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,trigger_option_id) REFERENCES dreamecho_world.runtime_options(tenant_id,principal_id,region,instance_id,branch_id,option_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,trigger_item_id) REFERENCES dreamecho_world.runtime_inventory(tenant_id,principal_id,region,instance_id,branch_id,item_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,trigger_hotspot_id) REFERENCES dreamecho_world.runtime_hotspots(tenant_id,principal_id,region,instance_id,branch_id,hotspot_id)
);
CREATE TABLE dreamecho_world.runtime_relationship_metrics (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  character_id dreamecho_identity.opaque_id NOT NULL,
  metric text NOT NULL CHECK(metric IN ('trust','affinity','tension')),
  value bigint NOT NULL CHECK(abs(value::numeric)<=9007199254740991),
  revision dreamecho_identity.safe_counter NOT NULL,
  rule_event_id dreamecho_identity.opaque_id,
  CHECK(metric<>'trust' OR value BETWEEN -10000 AND 10000),
  CHECK(revision=0 OR rule_event_id IS NOT NULL),
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,character_id,metric),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,character_id) REFERENCES dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,rule_event_id) REFERENCES dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id)
);
COMMENT ON TABLE dreamecho_world.runtime_relationship_metrics IS 'Sole D1 relationship authority. Trust retains D0 bounds [-10000,10000]; affinity/tension use safe signed domain values. Initial revision zero has no event basis.';
CREATE TABLE dreamecho_world.event_actions (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  event_id dreamecho_identity.opaque_id NOT NULL,
  action_kind text NOT NULL CHECK(action_kind IN ('said','chose','used_item','observed')),
  object_id dreamecho_identity.opaque_id,
  character_id dreamecho_identity.opaque_id,
  CHECK((action_kind='said' AND object_id IS NULL AND character_id IS NULL) OR (action_kind='chose' AND object_id IS NOT NULL AND object_id ~ '^de_option_' AND character_id IS NULL) OR (action_kind='used_item' AND object_id IS NOT NULL AND object_id ~ '^de_item_') OR (action_kind='observed' AND object_id IS NOT NULL AND object_id ~ '^de_item_' AND character_id IS NULL)),
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,event_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,event_id) REFERENCES dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,character_id) REFERENCES dreamecho_world.runtime_characters(tenant_id,principal_id,region,instance_id,branch_id,character_id)
);
CREATE TABLE dreamecho_world.relationship_effects (
  tenant_id dreamecho_identity.opaque_id NOT NULL,
  principal_id dreamecho_identity.opaque_id NOT NULL,
  region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
  instance_id dreamecho_identity.opaque_id NOT NULL,
  branch_id dreamecho_identity.opaque_id NOT NULL,
  event_id dreamecho_identity.opaque_id NOT NULL,
  rule_id dreamecho_identity.opaque_id NOT NULL,
  character_id dreamecho_identity.opaque_id NOT NULL,
  metric text NOT NULL CHECK(metric IN ('trust','affinity','tension')),
  before_value bigint NOT NULL CHECK(abs(before_value::numeric)<=9007199254740991),
  after_value bigint NOT NULL CHECK(abs(after_value::numeric)<=9007199254740991),
  delta bigint NOT NULL CHECK(delta=after_value-before_value),
  metric_revision dreamecho_identity.safe_counter NOT NULL CHECK(metric_revision>0),
  CHECK(metric<>'trust' OR (before_value BETWEEN -10000 AND 10000 AND after_value BETWEEN -10000 AND 10000)),
  PRIMARY KEY (tenant_id,principal_id,region,instance_id,branch_id,event_id,rule_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,event_id) REFERENCES dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,rule_id) REFERENCES dreamecho_world.runtime_rules(tenant_id,principal_id,region,instance_id,branch_id,rule_id),
  FOREIGN KEY (tenant_id,principal_id,region,instance_id,branch_id,character_id,metric) REFERENCES dreamecho_world.runtime_relationship_metrics(tenant_id,principal_id,region,instance_id,branch_id,character_id,metric)
);
-- Every new runtime row requires all five authenticated private-instance keys.
DO $policies$
DECLARE relation_name text;
BEGIN
 FOREACH relation_name IN ARRAY ARRAY['runtime_scenes','runtime_characters','runtime_inventory','runtime_decisions','runtime_options','runtime_hotspots','runtime_rules','runtime_relationship_metrics','event_actions','relationship_effects'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_world.%I ENABLE ROW LEVEL SECURITY',relation_name);
  EXECUTE format('ALTER TABLE dreamecho_world.%I FORCE ROW LEVEL SECURITY',relation_name);
  EXECUTE format('CREATE POLICY core_scope ON dreamecho_world.%I TO dreamecho_core USING (dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id)) WITH CHECK (dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))',relation_name);
  EXECUTE format('REVOKE ALL ON dreamecho_world.%I FROM PUBLIC,dreamecho_runtime',relation_name);
  EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON dreamecho_world.%I TO dreamecho_core',relation_name);
 END LOOP;
END $policies$;
CREATE TRIGGER immutable_action BEFORE UPDATE OR DELETE ON dreamecho_world.event_actions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER immutable_relationship_effect BEFORE UPDATE OR DELETE ON dreamecho_world.relationship_effects FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
RESET ROLE;


