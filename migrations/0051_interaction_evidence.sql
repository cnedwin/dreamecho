-- Bodyless operational evidence. No Runtime/PLAYER role gains cross-owner reads.
DO $role_check$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='dreamecho_interaction_inspector') THEN
  CREATE ROLE dreamecho_interaction_inspector NOLOGIN NOINHERIT NOBYPASSRLS;
 ELSIF NOT EXISTS(SELECT 1 FROM pg_roles r WHERE r.rolname='dreamecho_interaction_inspector' AND NOT(r.rolcanlogin OR r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls OR r.rolinherit) AND NOT EXISTS(SELECT 1 FROM pg_auth_members m JOIN pg_roles member ON member.oid=m.member WHERE m.roleid=r.oid AND member.rolname<>'dreamecho_migration_owner')) THEN
  RAISE EXCEPTION 'Existing dedicated role is not a safe migration role';
 END IF;
END $role_check$;
GRANT dreamecho_interaction_inspector TO dreamecho_migration_owner;
SET ROLE dreamecho_migration_owner;
GRANT USAGE ON SCHEMA dreamecho_operations,dreamecho_identity,dreamecho_interaction,dreamecho_world,dreamecho_memory,dreamecho_content TO dreamecho_interaction_inspector;
CREATE TABLE dreamecho_operations.interaction_evidence_coverage(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 status text NOT NULL CHECK(status IN('backfill_pending','live_only','complete')),
 cutoff_at timestamptz,completed_at timestamptz,backfill_watermark bigint NOT NULL DEFAULT 0,
 PRIMARY KEY(tenant_id,region),CHECK(status<>'complete'OR(cutoff_at IS NOT NULL AND completed_at IS NOT NULL))
);
ALTER TABLE dreamecho_operations.interaction_evidence_coverage ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.interaction_evidence_coverage FORCE ROW LEVEL SECURITY;
CREATE POLICY migration_coverage ON dreamecho_operations.interaction_evidence_coverage TO dreamecho_migration_owner USING(true)WITH CHECK(true);
CREATE POLICY inspection_coverage ON dreamecho_operations.interaction_evidence_coverage FOR SELECT TO dreamecho_interaction_inspector USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
GRANT SELECT ON dreamecho_operations.interaction_evidence_coverage TO dreamecho_interaction_inspector;
REVOKE ALL ON dreamecho_operations.interaction_evidence_coverage FROM PUBLIC,dreamecho_core,dreamecho_runtime;
CREATE SEQUENCE dreamecho_operations.interaction_evidence_sequence;
CREATE TABLE dreamecho_operations.interaction_evidence (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 evidence_sequence bigint NOT NULL DEFAULT nextval('dreamecho_operations.interaction_evidence_sequence'),
 commit_key dreamecho_identity.opaque_id NOT NULL,input_fingerprint dreamecho_identity.digest NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,interaction_event_id dreamecho_identity.opaque_id,
 world_version_id dreamecho_identity.opaque_id,world_event_id dreamecho_identity.opaque_id,
 input_source_id dreamecho_identity.opaque_id,input_source_revision bigint,input_hash dreamecho_identity.digest,
 delivery_source_id dreamecho_identity.opaque_id,delivery_source_revision bigint,delivery_hash dreamecho_identity.digest,
 candidate_source_id dreamecho_identity.opaque_id,source_manifest_hash dreamecho_identity.digest,
 execution_status text NOT NULL CHECK(execution_status IN('ACCEPTED','RUNNING','RECONCILING','COMMITTED','FAILED','CONFLICTED','CANCELED','EXPIRED','REJECTED')),
 business_outcome text NOT NULL CHECK(business_outcome IN('OPEN','COMMITTED','ABORTED')),
 accepted_at timestamptz NOT NULL,business_terminal_at timestamptz,
 facts jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(facts)='object' AND octet_length(facts::text)<=32768),
 projected_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id),UNIQUE(turn_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_interaction.runs,
 CHECK((world_event_id IS NOT NULL)=(business_outcome='COMMITTED')),
 CHECK(business_terminal_at IS NULL OR business_terminal_at>=accepted_at)
);
CREATE INDEX interaction_evidence_time ON dreamecho_operations.interaction_evidence(tenant_id,region,accepted_at DESC,turn_id DESC);
CREATE INDEX interaction_evidence_player ON dreamecho_operations.interaction_evidence(tenant_id,region,principal_id,accepted_at DESC,turn_id DESC);
CREATE INDEX interaction_evidence_world ON dreamecho_operations.interaction_evidence(tenant_id,region,instance_id,branch_id,accepted_at DESC,turn_id DESC);
CREATE INDEX interaction_evidence_content ON dreamecho_operations.interaction_evidence(tenant_id,region,world_version_id,accepted_at DESC,turn_id DESC);
CREATE INDEX interaction_evidence_cast ON dreamecho_operations.interaction_evidence USING gin(facts jsonb_path_ops);
CREATE TABLE dreamecho_operations.interaction_inspection_audit (
 audit_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id text NOT NULL,operator_id text NOT NULL,region text NOT NULL,
 session_epoch bigint NOT NULL,authorization_version bigint NOT NULL,purpose text NOT NULL CHECK(purpose='operations_inspection'),
 access_kind text NOT NULL CHECK(access_kind IN('list','detail')),query_hash text NOT NULL,target_turn_id text,
 result_count integer NOT NULL CHECK(result_count BETWEEN 0 AND 100),body_source_ids text[] NOT NULL DEFAULT '{}',redacted_source_ids text[] NOT NULL DEFAULT '{}',
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE dreamecho_operations.interaction_inspection_tickets (
 ticket_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),transaction_id xid8 NOT NULL DEFAULT pg_current_xact_id(),
 tenant_id text NOT NULL,operator_id text NOT NULL,region text NOT NULL,purpose text NOT NULL CHECK(purpose='operations_inspection'),
 session_epoch bigint NOT NULL,authorization_version bigint NOT NULL,target_principal_id text NOT NULL,instance_id text NOT NULL,branch_id text NOT NULL,turn_id text NOT NULL,run_id text NOT NULL,
 input_source_id text,delivery_source_id text,ancestor_source_ids text[] NOT NULL DEFAULT '{}',expires_at timestamptz NOT NULL
);
CREATE INDEX interaction_ticket_xid ON dreamecho_operations.interaction_inspection_tickets(transaction_id,tenant_id,operator_id,region);
ALTER TABLE dreamecho_operations.interaction_evidence ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.interaction_evidence FORCE ROW LEVEL SECURITY;
CREATE POLICY core_evidence ON dreamecho_operations.interaction_evidence TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY migration_evidence ON dreamecho_operations.interaction_evidence TO dreamecho_migration_owner USING(true)WITH CHECK(true);
CREATE POLICY inspection_evidence ON dreamecho_operations.interaction_evidence FOR SELECT TO dreamecho_interaction_inspector USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
GRANT SELECT,INSERT,UPDATE ON dreamecho_operations.interaction_evidence TO dreamecho_core;
GRANT USAGE ON SEQUENCE dreamecho_operations.interaction_evidence_sequence TO dreamecho_core;
GRANT SELECT ON dreamecho_operations.interaction_evidence TO dreamecho_interaction_inspector;
REVOKE ALL ON dreamecho_operations.interaction_evidence,dreamecho_operations.interaction_inspection_audit,dreamecho_operations.interaction_inspection_tickets FROM PUBLIC,dreamecho_runtime;
ALTER TABLE dreamecho_operations.interaction_inspection_audit ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.interaction_inspection_audit FORCE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.interaction_inspection_tickets ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.interaction_inspection_tickets FORCE ROW LEVEL SECURITY;
CREATE POLICY audit_internal ON dreamecho_operations.interaction_inspection_audit TO dreamecho_interaction_inspector USING(true)WITH CHECK(true);
CREATE POLICY ticket_internal ON dreamecho_operations.interaction_inspection_tickets TO dreamecho_interaction_inspector USING(true)WITH CHECK(true);
GRANT SELECT,INSERT,UPDATE,DELETE ON dreamecho_operations.interaction_inspection_tickets TO dreamecho_interaction_inspector;
GRANT INSERT ON dreamecho_operations.interaction_inspection_audit TO dreamecho_interaction_inspector;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_operations.interaction_inspection_audit FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

-- Rebuildable metadata: canonical accepted/run/control/terminal/outbox rows own
-- state and time. Historical scene snapshots remain absent when not collected.
CREATE FUNCTION dreamecho_operations.refresh_interaction_evidence(t text,p text,r text,i text,b text,tr text,rn text)RETURNS void LANGUAGE sql SET search_path=pg_catalog AS $$
 INSERT INTO dreamecho_operations.interaction_evidence(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,commit_key,input_fingerprint,operation_id,world_version_id,interaction_event_id,input_source_id,input_source_revision,input_hash,delivery_source_id,delivery_source_revision,delivery_hash,candidate_source_id,source_manifest_hash,world_event_id,execution_status,business_outcome,accepted_at,business_terminal_at)
 SELECT l.tenant_id,l.principal_id,l.region,l.instance_id,l.branch_id,l.turn_id,l.run_id,l.commit_key,l.input_fingerprint,l.operation_id,w.world_version_id,
 (SELECT o.event_id FROM dreamecho_operations.outbox o WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.turn_id,o.run_id)=(l.tenant_id,l.principal_id,l.region,l.instance_id,l.branch_id,l.turn_id,l.run_id)AND o.event_type='dreamecho.interaction.turn_accepted.v1' LIMIT 1),
 a.input_source_id,si.revision,si.content_hash,x.result_source_id,sd.revision,sd.content_hash,
 (SELECT z.source_id FROM dreamecho_operations.prepared_source_refs z WHERE(z.tenant_id,z.principal_id,z.region,z.instance_id,z.branch_id,z.turn_id,z.run_id)=(l.tenant_id,l.principal_id,l.region,l.instance_id,l.branch_id,l.turn_id,l.run_id)AND((x.kind='COMMITTED'AND EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id,c.commit_attempt_id)=(z.tenant_id,z.principal_id,z.region,z.instance_id,z.branch_id,z.turn_id,z.run_id,z.commit_attempt_id)))OR(x.kind IS DISTINCT FROM 'COMMITTED'AND EXISTS(SELECT 1 FROM dreamecho_interaction.prepared_commits p WHERE(p.tenant_id,p.principal_id,p.region,p.instance_id,p.branch_id,p.turn_id,p.run_id,p.commit_attempt_id)=(z.tenant_id,z.principal_id,z.region,z.instance_id,z.branch_id,z.turn_id,z.run_id,z.commit_attempt_id)AND p.status='PREPARED')))ORDER BY z.commit_attempt_id LIMIT 1),x.source_manifest_hash,x.event_id,
 CASE WHEN x.kind='COMMITTED'THEN 'COMMITTED' ELSE u.execution_status END,CASE WHEN x.kind='COMMITTED'THEN 'COMMITTED' WHEN x.kind='ABORTED'THEN 'ABORTED' ELSE 'OPEN' END,l.admitted_at,x.occurred_at
 FROM dreamecho_operations.resource_locators l JOIN dreamecho_interaction.runs u USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
 JOIN dreamecho_world.instances w USING(tenant_id,principal_id,region,instance_id)
 LEFT JOIN dreamecho_interaction.turn_admissions a USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
 LEFT JOIN dreamecho_operations.terminal_artifacts x USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)
 LEFT JOIN dreamecho_memory.sources si ON(si.tenant_id,si.principal_id,si.region,si.instance_id,si.branch_id,si.source_id)=(l.tenant_id,l.principal_id,l.region,l.instance_id,l.branch_id,a.input_source_id)
 LEFT JOIN dreamecho_memory.sources sd ON(sd.tenant_id,sd.principal_id,sd.region,sd.instance_id,sd.branch_id,sd.source_id)=(l.tenant_id,l.principal_id,l.region,l.instance_id,l.branch_id,x.result_source_id)
 WHERE l.tenant_id=t AND l.principal_id=p AND l.region=r AND l.instance_id=i AND l.branch_id=b AND l.turn_id=tr AND l.run_id=rn AND l.resource_kind='RUN'
 ON CONFLICT(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)DO UPDATE SET
 interaction_event_id=coalesce(EXCLUDED.interaction_event_id,interaction_evidence.interaction_event_id),input_source_id=coalesce(interaction_evidence.input_source_id,EXCLUDED.input_source_id),input_source_revision=coalesce(interaction_evidence.input_source_revision,EXCLUDED.input_source_revision),input_hash=coalesce(interaction_evidence.input_hash,EXCLUDED.input_hash),
 delivery_source_id=coalesce(interaction_evidence.delivery_source_id,EXCLUDED.delivery_source_id),delivery_source_revision=coalesce(interaction_evidence.delivery_source_revision,EXCLUDED.delivery_source_revision),delivery_hash=coalesce(interaction_evidence.delivery_hash,EXCLUDED.delivery_hash),candidate_source_id=CASE WHEN EXCLUDED.business_outcome='COMMITTED'THEN EXCLUDED.candidate_source_id ELSE coalesce(EXCLUDED.candidate_source_id,interaction_evidence.candidate_source_id)END,source_manifest_hash=coalesce(interaction_evidence.source_manifest_hash,EXCLUDED.source_manifest_hash),world_event_id=EXCLUDED.world_event_id,execution_status=EXCLUDED.execution_status,business_outcome=EXCLUDED.business_outcome,business_terminal_at=EXCLUDED.business_terminal_at,projected_at=clock_timestamp()
$$;
CREATE FUNCTION dreamecho_operations.track_interaction_evidence()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN PERFORM dreamecho_operations.refresh_interaction_evidence(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id);RETURN NEW;END $$;
CREATE TRIGGER evidence_accepted AFTER INSERT ON dreamecho_operations.resource_locators FOR EACH ROW WHEN(NEW.resource_kind='RUN')EXECUTE FUNCTION dreamecho_operations.track_interaction_evidence();
CREATE TRIGGER evidence_status AFTER INSERT OR UPDATE OF execution_status ON dreamecho_interaction.runs FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.track_interaction_evidence();
CREATE TRIGGER evidence_terminal AFTER INSERT ON dreamecho_operations.terminal_artifacts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.track_interaction_evidence();
CREATE TRIGGER evidence_event AFTER INSERT ON dreamecho_operations.outbox FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.track_interaction_evidence();
-- Rebuild uses the same original scoped facts, with no source bodies.
-- Temporary owner-only metadata policies for this one migration backfill.
CREATE POLICY interaction_migration_backfill ON dreamecho_operations.resource_locators FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_operations.terminal_artifacts FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_operations.outbox FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_operations.prepared_source_refs FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_interaction.runs FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_interaction.turn_admissions FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_interaction.commit_receipts FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_interaction.prepared_commits FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_world.instances FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY interaction_migration_backfill ON dreamecho_memory.sources FOR SELECT TO dreamecho_migration_owner USING(true);
INSERT INTO dreamecho_operations.interaction_evidence_coverage(tenant_id,region,status,cutoff_at)
 SELECT DISTINCT tenant_id,region,'backfill_pending',clock_timestamp()FROM dreamecho_operations.resource_locators WHERE resource_kind='RUN';
DO $rebuild$ DECLARE row record;BEGIN FOR row IN SELECT * FROM dreamecho_operations.resource_locators WHERE resource_kind='RUN' LOOP PERFORM dreamecho_operations.refresh_interaction_evidence(row.tenant_id,row.principal_id,row.region,row.instance_id,row.branch_id,row.turn_id,row.run_id);END LOOP;END $rebuild$;
-- Only exact original RUN locator counts can certify this metadata backfill.
UPDATE dreamecho_operations.interaction_evidence_coverage c SET
 status=CASE WHEN(SELECT count(*)FROM dreamecho_operations.resource_locators l WHERE l.resource_kind='RUN'AND(l.tenant_id,l.region)=(c.tenant_id,c.region))=(SELECT count(*)FROM dreamecho_operations.interaction_evidence e WHERE(e.tenant_id,e.region)=(c.tenant_id,c.region))THEN 'complete'ELSE 'backfill_pending'END,
 completed_at=clock_timestamp(),backfill_watermark=(SELECT coalesce(max(evidence_sequence),0)FROM dreamecho_operations.interaction_evidence e WHERE(e.tenant_id,e.region)=(c.tenant_id,c.region));
DROP POLICY interaction_migration_backfill ON dreamecho_operations.resource_locators;
DROP POLICY interaction_migration_backfill ON dreamecho_operations.terminal_artifacts;
DROP POLICY interaction_migration_backfill ON dreamecho_operations.outbox;
DROP POLICY interaction_migration_backfill ON dreamecho_operations.prepared_source_refs;
DROP POLICY interaction_migration_backfill ON dreamecho_interaction.runs;
DROP POLICY interaction_migration_backfill ON dreamecho_interaction.turn_admissions;
DROP POLICY interaction_migration_backfill ON dreamecho_interaction.commit_receipts;
DROP POLICY interaction_migration_backfill ON dreamecho_interaction.prepared_commits;
DROP POLICY interaction_migration_backfill ON dreamecho_world.instances;
DROP POLICY interaction_migration_backfill ON dreamecho_memory.sources;


CREATE FUNCTION dreamecho_operations.register_interaction_evidence_fact(t text,p text,r text,i text,b text,tr text,rn text,f jsonb)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE k text;v jsonb;item text;
BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r)OR NOT dreamecho_operations.object_matches(i,b)OR jsonb_typeof(f)<>'object'OR octet_length(f::text)>32768 THEN RAISE EXCEPTION 'Exact Core fact scope required' USING ERRCODE='42501';END IF;
 FOR k,v IN SELECT * FROM jsonb_each(f)LOOP
  IF k=ANY(ARRAY['presentBefore','presentAfter','approvedSpeakers','privateAudience','observedEventRefs','knowledgeAcquisitionRefs'])THEN
   IF jsonb_typeof(v)<>'array'OR jsonb_array_length(v)>64 THEN RAISE EXCEPTION 'Bounded evidence references required';END IF;
   FOR item IN SELECT jsonb_array_elements_text(v)LOOP IF item!~'^de_(character|observation|event|acquisition)_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Only typed references allowed';END IF;END LOOP;
  ELSIF k=ANY(ARRAY['contentWorldVersionId','beforeSceneId','afterSceneId','presentationSceneId','decisionPointId','choiceId','itemId'])THEN IF jsonb_typeof(v)<>'string'OR v#>>'{}'!~'^de_[a-z]+_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Only typed metadata allowed';END IF;
  ELSIF k='preparedBindingHash'THEN IF v#>>'{}'!~'^sha256:[0-9a-f]{64}$'THEN RAISE EXCEPTION 'Binding hash required';END IF;
  ELSIF k='quantity'THEN IF jsonb_typeof(v)<>'number'OR v::text!~'^[0-9]{1,9}$'THEN RAISE EXCEPTION 'Finite quantity required';END IF;
  ELSIF k='actionType'THEN IF v#>>'{}'NOT IN('TEXT','CHOICE','EXPLORE','USE_ITEM')THEN RAISE EXCEPTION 'Known action type required';END IF;
  ELSIF k='knowledgeAcquisitionState'THEN IF v#>>'{}'NOT IN('pending','complete','held','skipped','erased')THEN RAISE EXCEPTION 'Known acquisition state required';END IF;
  ELSE RAISE EXCEPTION 'Unexpected evidence field';END IF;
 END LOOP;
 UPDATE dreamecho_operations.interaction_evidence SET facts=facts||f,projected_at=clock_timestamp()WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND turn_id=tr AND run_id=rn;
 IF NOT FOUND THEN RAISE EXCEPTION 'Original accepted evidence required';END IF;
END $$;

CREATE FUNCTION dreamecho_operations.inspection_operator(epoch bigint,authorization_version_arg bigint)RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE c.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND c.principal_id=nullif(current_setting('dreamecho.principal_id',true),'')AND c.region=nullif(current_setting('dreamecho.region',true),'')AND c.active AND c.session_epoch=epoch AND c.authorization_version=authorization_version_arg AND m.role_name='OPERATOR'AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp())THEN RAISE EXCEPTION 'Current OPERATOR membership required' USING ERRCODE='42501';END IF;
END $$;
CREATE POLICY inspection_self ON dreamecho_identity.session_controls FOR SELECT TO dreamecho_interaction_inspector USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND principal_id=nullif(current_setting('dreamecho.principal_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
CREATE POLICY inspection_self ON dreamecho_identity.memberships FOR SELECT TO dreamecho_interaction_inspector USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND principal_id=nullif(current_setting('dreamecho.principal_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),''));
GRANT SELECT ON dreamecho_identity.session_controls,dreamecho_identity.memberships TO dreamecho_interaction_inspector;
CREATE FUNCTION dreamecho_operations.inspection_ticket_scope(t text,p text,r text,i text,b text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_operations.interaction_inspection_tickets x WHERE x.transaction_id=pg_current_xact_id()AND x.tenant_id=t AND x.target_principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND x.operator_id=nullif(current_setting('dreamecho.principal_id',true),'')AND x.region=nullif(current_setting('dreamecho.region',true),'')AND x.purpose='operations_inspection'AND x.expires_at>clock_timestamp())
$$;
CREATE FUNCTION dreamecho_operations.inspection_ticket_source(t text,p text,r text,i text,b text,s text,body boolean DEFAULT false)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT dreamecho_operations.inspection_ticket_scope(t,p,r,i,b)AND EXISTS(SELECT 1 FROM dreamecho_operations.interaction_inspection_tickets x WHERE x.transaction_id=pg_current_xact_id()AND x.tenant_id=t AND x.target_principal_id=p AND x.region=r AND x.instance_id=i AND x.branch_id=b AND x.operator_id=nullif(current_setting('dreamecho.principal_id',true),'')AND x.purpose='operations_inspection'AND x.expires_at>clock_timestamp()AND CASE WHEN body THEN s=x.input_source_id OR s=x.delivery_source_id ELSE s=ANY(x.ancestor_source_ids)END)
$$;
CREATE FUNCTION dreamecho_operations.interaction_evidence_json(e dreamecho_operations.interaction_evidence)RETURNS jsonb LANGUAGE sql SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('turnId',e.turn_id,'runId',e.run_id,'playerId',e.principal_id,'instanceId',e.instance_id,'branchId',e.branch_id,'contentWorldVersionId',e.world_version_id,'operationId',e.operation_id,'commitKey',e.commit_key,'requestFingerprint',e.input_fingerprint,'candidateSourceId',e.candidate_source_id,'sourceManifestHash',e.source_manifest_hash,'interactionEventId',e.interaction_event_id,'worldEventId',e.world_event_id,'executionStatus',e.execution_status,'businessOutcome',e.business_outcome,'acceptedAt',e.accepted_at,'businessTerminalAt',e.business_terminal_at,'coreTotalDurationMs',CASE WHEN e.business_terminal_at IS NOT NULL THEN floor(extract(epoch FROM(e.business_terminal_at-e.accepted_at))*1000)::bigint END,'projectedAt',e.projected_at,'facts',e.facts)
$$;
CREATE FUNCTION dreamecho_operations.inspect_interaction_list(epoch bigint,authorization_version_arg bigint,q jsonb)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE result jsonb;watermark bigint;page jsonb;take integer;from_at timestamptz;to_at timestamptz;count_rows integer;
BEGIN
 PERFORM dreamecho_operations.inspection_operator(epoch,authorization_version_arg);
 take=(q->>'limit')::integer;from_at=(q->>'from')::timestamptz;to_at=(q->>'to')::timestamptz;
 IF take NOT BETWEEN 1 AND 100 OR from_at>=to_at OR to_at-from_at>interval '31 days'OR to_at>clock_timestamp()+interval '1 minute'THEN RAISE EXCEPTION 'Bounded inspection window required';END IF;
 SELECT coalesce(max(evidence_sequence),0)INTO watermark FROM dreamecho_operations.interaction_evidence;
 IF(q->>'watermark')::bigint>0 THEN watermark=least(watermark,(q->>'watermark')::bigint);END IF;
 SELECT coalesce(jsonb_agg(row_json ORDER BY accepted_at DESC,turn_id DESC),'[]')INTO page FROM(
 SELECT e.accepted_at,e.turn_id,dreamecho_operations.interaction_evidence_json(e)row_json FROM dreamecho_operations.interaction_evidence e
 WHERE e.accepted_at>=from_at AND e.accepted_at<to_at AND e.evidence_sequence<=watermark
 AND(nullif(q->>'playerId','')IS NULL OR e.principal_id=q->>'playerId')AND(nullif(q->>'contentWorldVersionId','')IS NULL OR e.world_version_id=q->>'contentWorldVersionId')
 AND(nullif(q->>'instanceId','')IS NULL OR e.instance_id=q->>'instanceId')AND(nullif(q->>'branchId','')IS NULL OR e.branch_id=q->>'branchId')
 AND(nullif(q->>'turnId','')IS NULL OR e.turn_id=q->>'turnId')AND(nullif(q->>'runId','')IS NULL OR e.run_id=q->>'runId')
 AND(nullif(q->>'eventId','')IS NULL OR e.world_event_id=q->>'eventId'OR e.interaction_event_id=q->>'eventId')AND(nullif(q->>'status','')IS NULL OR e.execution_status=q->>'status')
 AND(nullif(q->>'characterId','')IS NULL OR e.facts@>jsonb_build_object('presentBefore',jsonb_build_array(q->>'characterId'))OR e.facts@>jsonb_build_object('presentAfter',jsonb_build_array(q->>'characterId'))OR e.facts@>jsonb_build_object('approvedSpeakers',jsonb_build_array(q->>'characterId'))OR e.facts@>jsonb_build_object('privateAudience',jsonb_build_array(q->>'characterId')))
 AND(nullif(q->>'beforeTurnId','')IS NULL OR(e.accepted_at,e.turn_id::text)<((q->>'beforeAt')::timestamptz,q->>'beforeTurnId'))
 ORDER BY e.accepted_at DESC,e.turn_id DESC LIMIT take+1)rows;
 count_rows=jsonb_array_length(page);IF count_rows>take THEN page=page-(count_rows-1);END IF;
 INSERT INTO dreamecho_operations.interaction_inspection_audit(tenant_id,operator_id,region,session_epoch,authorization_version,purpose,access_kind,query_hash,result_count)VALUES(current_setting('dreamecho.tenant_id'),current_setting('dreamecho.principal_id'),current_setting('dreamecho.region'),epoch,authorization_version_arg,'operations_inspection','list',encode(public.digest(q::text,'sha256'),'hex'),jsonb_array_length(page));
 PERFORM dreamecho_operations.inspection_operator(epoch,authorization_version_arg);
 RETURN jsonb_build_object('coverage',coalesce((SELECT jsonb_build_object('status',c.status,'cutoffAt',c.cutoff_at,'completedAt',c.completed_at,'backfillWatermark',c.backfill_watermark)FROM dreamecho_operations.interaction_evidence_coverage c WHERE c.tenant_id=current_setting('dreamecho.tenant_id')AND c.region=current_setting('dreamecho.region')),jsonb_build_object('status','live_only','cutoffAt',NULL,'completedAt',NULL,'backfillWatermark',0)),'records',page,'projectionWatermark',watermark,'hasMore',count_rows>take,'lastAt',page->-1->'acceptedAt','lastTurnId',page->-1->>'turnId');
END $$;

GRANT SELECT ON dreamecho_memory.dependencies TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.dependencies FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_memory.lineage_plans TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.lineage_plans FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_memory.governance_controls TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.governance_controls FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_memory.tombstones TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.tombstones FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_memory.profile_suppressions TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.profile_suppressions FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_memory.content_ingress_origins TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.content_ingress_origins FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_memory.content_ingress_retirements TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.content_ingress_retirements FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_world.branches TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_world.branches FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_world.event_actions TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_world.event_actions FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));
GRANT SELECT ON dreamecho_world.relationship_effects TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_world.relationship_effects FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));
GRANT SELECT(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,job_id,state,reason,retry_count,next_candidate,next_experience,lease_until,created_at,policy_version)ON dreamecho_memory.learning_jobs TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.learning_jobs FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));
GRANT SELECT(tenant_id,principal_id,region,instance_id,branch_id,observation_id,event_id,observer_id,source_id,source_revision)ON dreamecho_world.observations TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_world.observations FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_source(tenant_id,principal_id,region,instance_id,branch_id,source_id,true));
GRANT SELECT(tenant_id,principal_id,region,instance_id,branch_id,record_id,source_id,source_revision,observer_id,purpose,acquisition_kind,observation_id,acquired_at)ON dreamecho_memory.acquisitions TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.acquisitions FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_source(tenant_id,principal_id,region,instance_id,branch_id,source_id,true));
GRANT SELECT ON dreamecho_operations.outbox TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_operations.outbox FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_operations.dispatch_bindings TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_operations.dispatch_bindings FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_operations.dispatch_authorizations TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_operations.dispatch_authorizations FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT ON dreamecho_operations.dispatch_outcomes TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_operations.dispatch_outcomes FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,provider_call_id,actor_character_id,expected_fence,claim_id)ON dreamecho_operations.player_text_dispatch_bindings TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_operations.player_text_dispatch_bindings FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));

GRANT SELECT(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id,observed_at)ON dreamecho_operations.player_text_runtime_observations TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_operations.player_text_runtime_observations FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id));
GRANT SELECT ON dreamecho_memory.sources TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.sources FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_source(tenant_id,principal_id,region,instance_id,branch_id,source_id,false));
GRANT SELECT ON dreamecho_memory.source_bodies TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection ON dreamecho_memory.source_bodies FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_source(tenant_id,principal_id,region,instance_id,branch_id,source_id,true));
GRANT UPDATE(read_ready)ON dreamecho_memory.governance_controls TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection_lock ON dreamecho_memory.governance_controls FOR UPDATE TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id))WITH CHECK(false);
GRANT UPDATE(revision)ON dreamecho_world.branches TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection_lock ON dreamecho_world.branches FOR UPDATE TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_ticket_scope(tenant_id,principal_id,region,instance_id,branch_id))WITH CHECK(false);

-- External Content gates are inspected as exact metadata witnesses only. The
-- projection_json column is deliberately not granted to this role.
GRANT SELECT(tenant_id,principal_id,region,grant_id,viewer_principal_id,world_version_id,projection_hash,content_version,created_at,expires_at,core_login,pairing_configuration_hash,issuer_membership_id,viewer_membership_id,issuer_control_revision,viewer_control_revision,issuer_session_epoch,viewer_session_epoch,issuer_authorization_version,viewer_authorization_version,issuer_authority_generation,viewer_authority_generation)ON dreamecho_content.private_playtest_grants TO dreamecho_interaction_inspector;
GRANT SELECT ON dreamecho_content.private_playtest_revocations,dreamecho_identity.playtest_pair_assignments,dreamecho_identity.playtest_participant_witnesses TO dreamecho_interaction_inspector;
CREATE FUNCTION dreamecho_operations.inspection_grant(t text,p text,r text,g text,v text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=t AND o.grant_author_principal_id=p AND o.region=r AND o.grant_id=g AND o.principal_id=v AND dreamecho_operations.inspection_ticket_scope(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id))
$$;
CREATE POLICY interaction_inspection ON dreamecho_content.private_playtest_grants FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_grant(tenant_id,principal_id,region,grant_id,viewer_principal_id));
CREATE POLICY interaction_inspection ON dreamecho_content.private_playtest_revocations FOR SELECT TO dreamecho_interaction_inspector USING(EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=private_playtest_revocations.tenant_id AND o.region=private_playtest_revocations.region AND o.grant_author_principal_id=private_playtest_revocations.principal_id AND o.grant_id=private_playtest_revocations.grant_id AND dreamecho_operations.inspection_ticket_scope(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)));
CREATE POLICY interaction_inspection ON dreamecho_identity.playtest_pair_assignments FOR SELECT TO dreamecho_interaction_inspector USING(EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=playtest_pair_assignments.tenant_id AND o.region=playtest_pair_assignments.region AND o.grant_author_principal_id=playtest_pair_assignments.author_principal_id AND o.principal_id=playtest_pair_assignments.viewer_principal_id AND dreamecho_operations.inspection_ticket_scope(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)));
CREATE POLICY interaction_inspection ON dreamecho_identity.playtest_participant_witnesses FOR SELECT TO dreamecho_interaction_inspector USING(EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=playtest_participant_witnesses.tenant_id AND o.region=playtest_participant_witnesses.region AND playtest_participant_witnesses.principal_id IN(o.grant_author_principal_id,o.principal_id)AND dreamecho_operations.inspection_ticket_scope(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)));


-- Row-share capability only: every actual UPDATE fails WITH CHECK(false).
GRANT UPDATE(grant_id) ON dreamecho_content.private_playtest_grants TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection_lock ON dreamecho_content.private_playtest_grants FOR UPDATE TO dreamecho_interaction_inspector USING(dreamecho_operations.inspection_grant(tenant_id,principal_id,region,grant_id,viewer_principal_id)) WITH CHECK(false);
GRANT UPDATE(principal_id) ON dreamecho_identity.playtest_participant_witnesses TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection_lock ON dreamecho_identity.playtest_participant_witnesses FOR UPDATE TO dreamecho_interaction_inspector USING(EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=playtest_participant_witnesses.tenant_id AND o.region=playtest_participant_witnesses.region AND playtest_participant_witnesses.principal_id IN(o.grant_author_principal_id,o.principal_id) AND dreamecho_operations.inspection_ticket_scope(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id))) WITH CHECK(false);
GRANT UPDATE(author_principal_id) ON dreamecho_identity.playtest_pair_assignments TO dreamecho_interaction_inspector;
CREATE POLICY interaction_inspection_lock ON dreamecho_identity.playtest_pair_assignments FOR UPDATE TO dreamecho_interaction_inspector USING(EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=playtest_pair_assignments.tenant_id AND o.region=playtest_pair_assignments.region AND o.grant_author_principal_id=playtest_pair_assignments.author_principal_id AND o.principal_id=playtest_pair_assignments.viewer_principal_id AND dreamecho_operations.inspection_ticket_scope(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id))) WITH CHECK(false);

-- Internal function: inaccessible to Core. It exposes only the two root body
-- kinds selected from an original accepted/terminal record, never ancestors.
CREATE FUNCTION dreamecho_operations.inspection_body(e dreamecho_operations.interaction_evidence,sid text,rev bigint,h text,body_kind text)RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE seen text[]=ARRAY[sid];frontier text[]=ARRAY[sid];parents text[];depth integer=0;edges integer=0;n integer;source_row record;body_text text;bad boolean=false;reason text='source_unavailable';
BEGIN
 IF sid IS NULL THEN RETURN jsonb_build_object('kind',body_kind,'status','not_collected','sourceRef',NULL,'body',NULL,'reason','not_collected');END IF;
 IF(body_kind='input'AND sid IS DISTINCT FROM e.input_source_id)OR(body_kind='approved_delivery'AND(sid IS DISTINCT FROM e.delivery_source_id OR e.business_outcome<>'COMMITTED'))OR body_kind NOT IN('input','approved_delivery')THEN RAISE EXCEPTION 'Original user-visible body roots only' USING ERRCODE='42501';END IF;
 LOOP
  SELECT coalesce(array_agg(DISTINCT parent_id),'{}'),count(*)INTO parents,n FROM(
   SELECT d.parent_source_id::text parent_id FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND d.child_source_id::text=ANY(frontier)
   UNION ALL SELECT src->>'sourceId'FROM dreamecho_memory.lineage_plans l CROSS JOIN LATERAL jsonb_array_elements(l.sources)src WHERE(l.tenant_id,l.principal_id,l.region,l.instance_id,l.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND l.state='ACTIVE'AND(l.candidate_source_id::text=ANY(frontier)OR l.delivery_source_id::text=ANY(frontier))
   UNION ALL SELECT l.candidate_source_id::text FROM dreamecho_memory.lineage_plans l WHERE(l.tenant_id,l.principal_id,l.region,l.instance_id,l.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND l.state='ACTIVE'AND l.delivery_source_id::text=ANY(frontier)
   LIMIT 1025)bounded;
  edges=edges+n;IF edges>1024 THEN bad=true;reason='lineage_budget';EXIT;END IF;
  SELECT coalesce(array_agg(x),'{}')INTO frontier FROM unnest(parents)x WHERE NOT x=ANY(seen);
  EXIT WHEN cardinality(frontier)=0;
  depth=depth+1;seen=seen||frontier;IF depth>32 OR cardinality(seen)>256 THEN bad=true;reason='lineage_budget';EXIT;END IF;
 END LOOP;
 UPDATE dreamecho_operations.interaction_inspection_tickets SET ancestor_source_ids=ARRAY(SELECT DISTINCT x FROM unnest(ancestor_source_ids||seen)x) WHERE transaction_id=pg_current_xact_id()AND turn_id=e.turn_id AND operator_id=current_setting('dreamecho.principal_id');
 IF NOT bad THEN
  SELECT count(*)INTO n FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND s.source_id::text=ANY(seen)AND s.lifecycle='ACTIVE';
  IF n<>cardinality(seen)THEN bad=true;END IF;
  IF EXISTS(SELECT 1 FROM dreamecho_memory.tombstones t WHERE(t.tenant_id,t.principal_id,t.region,t.instance_id,t.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND t.source_id::text=ANY(seen))THEN bad=true;reason='source_erased';END IF;
  IF EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_retirements t WHERE(t.tenant_id,t.principal_id,t.region,t.instance_id,t.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND t.source_ids&&seen)THEN bad=true;reason='source_retired';END IF;
  IF EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions t WHERE(t.tenant_id,t.principal_id,t.region,t.instance_id,t.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND t.active AND(t.source_id IS NULL OR t.source_id::text=ANY(seen)))THEN bad=true;reason='source_suppressed';END IF;
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND g.read_ready)THEN bad=true;reason='read_gate_closed';END IF;
  -- Acquire metadata row locks before the separate current-gate statement.
  -- Grant revocation and witness changes either precede this read or wait for
  -- its transaction; no foreign principal scope or body privilege is borrowed.
  PERFORM g.grant_id FROM dreamecho_content.private_playtest_grants g JOIN dreamecho_memory.content_ingress_origins o ON(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id) WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id) AND o.source_id::text=ANY(seen) ORDER BY g.tenant_id,g.principal_id,g.region,g.grant_id FOR SHARE OF g;
  PERFORM w.principal_id FROM dreamecho_identity.playtest_participant_witnesses w WHERE EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id) AND o.source_id::text=ANY(seen) AND w.tenant_id=o.tenant_id AND w.region=o.region AND w.principal_id IN(o.grant_author_principal_id,o.principal_id)) ORDER BY w.tenant_id,w.principal_id,w.region FOR SHARE OF w;
  PERFORM a.author_principal_id FROM dreamecho_identity.playtest_pair_assignments a WHERE EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id) AND o.source_id::text=ANY(seen) AND(a.tenant_id,a.region,a.author_principal_id,a.viewer_principal_id)=(o.tenant_id,o.region,o.grant_author_principal_id,o.principal_id)) ORDER BY a.tenant_id,a.author_principal_id,a.viewer_principal_id,a.region FOR SHARE OF a;
  -- Validate every external ancestor against the live issuer/viewer witnesses
  -- and original grant. No author/player identity is impersonated.
  IF EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)AND s.source_id::text=ANY(seen)AND s.source_kind='content_playtest_projection'AND NOT EXISTS(
   SELECT 1 FROM dreamecho_memory.content_ingress_origins o JOIN dreamecho_content.private_playtest_grants g ON(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)
   JOIN dreamecho_identity.playtest_pair_assignments a ON(a.tenant_id,a.region,a.author_principal_id,a.viewer_principal_id)=(o.tenant_id,o.region,o.grant_author_principal_id,o.principal_id)
   JOIN dreamecho_identity.playtest_participant_witnesses issuer ON(issuer.tenant_id,issuer.region,issuer.principal_id)=(o.tenant_id,o.region,o.grant_author_principal_id)
   JOIN dreamecho_identity.playtest_participant_witnesses viewer ON(viewer.tenant_id,viewer.region,viewer.principal_id)=(o.tenant_id,o.region,o.principal_id)
   WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id,o.source_revision,o.projection_hash)=(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id,s.revision,s.content_hash)
   AND o.expires_at>clock_timestamp()AND g.expires_at>clock_timestamp()AND g.created_at<=clock_timestamp()AND g.world_version_id=o.world_version_id AND g.projection_hash=o.projection_hash AND g.content_version=o.content_version
   AND a.core_login=g.core_login AND a.configuration_hash=g.pairing_configuration_hash AND a.author_membership_id=g.issuer_membership_id AND a.viewer_membership_id=g.viewer_membership_id
   AND issuer.participant_role='AUTHOR'AND viewer.participant_role='PLAYER'AND issuer.control_revision=g.issuer_control_revision AND viewer.control_revision=g.viewer_control_revision
   AND issuer.session_present AND viewer.session_present AND issuer.session_active AND viewer.session_active AND issuer.session_epoch=g.issuer_session_epoch AND viewer.session_epoch=g.viewer_session_epoch AND issuer.authorization_version=g.issuer_authorization_version AND viewer.authorization_version=g.viewer_authorization_version
   AND issuer.membership_present AND viewer.membership_present AND issuer.membership_id=g.issuer_membership_id AND viewer.membership_id=g.viewer_membership_id AND issuer.membership_authorization_version=g.issuer_authorization_version AND viewer.membership_authorization_version=g.viewer_authorization_version AND issuer.membership_valid_until>clock_timestamp()AND viewer.membership_valid_until>clock_timestamp()
   AND issuer.authority_present AND viewer.authority_present AND issuer.authority_ready AND viewer.authority_ready AND issuer.old_writer_fenced AND viewer.old_writer_fenced AND issuer.authority_generation=g.issuer_authority_generation AND viewer.authority_generation=g.viewer_authority_generation AND issuer.continuity_class IN('SAME_AUTHORITY_CONTINUOUS','NEW_AUTHORITY_PRESERVED')AND viewer.continuity_class IN('SAME_AUTHORITY_CONTINUOUS','NEW_AUTHORITY_PRESERVED')AND issuer.proof_expires_at>clock_timestamp()AND viewer.proof_expires_at>clock_timestamp()
   AND issuer.proof_hash IS NOT NULL AND viewer.proof_hash IS NOT NULL AND issuer.history_scope_hash IS NOT NULL AND viewer.history_scope_hash IS NOT NULL AND issuer.dispatch_budget_scope_hash IS NOT NULL AND viewer.dispatch_budget_scope_hash IS NOT NULL AND issuer.cluster_identity IS NOT NULL AND viewer.cluster_identity IS NOT NULL AND issuer.database_identity IS NOT NULL AND viewer.database_identity IS NOT NULL AND issuer.writer_identity IS NOT NULL AND viewer.writer_identity IS NOT NULL
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.private_playtest_revocations z WHERE(z.tenant_id,z.principal_id,z.region,z.grant_id)=(g.tenant_id,g.principal_id,g.region,g.grant_id))))THEN bad=true;reason='content_gate_closed';END IF;
  SELECT s.*INTO source_row FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,sid);
  IF NOT FOUND OR source_row.revision IS DISTINCT FROM rev OR source_row.content_hash IS DISTINCT FROM h OR source_row.source_kind IS DISTINCT FROM (CASE WHEN body_kind='input'THEN 'message'ELSE 'delivery'END) THEN bad=true;reason='source_certificate_changed';END IF;
 END IF;
 IF NOT bad THEN SELECT body INTO body_text FROM dreamecho_memory.source_bodies sb WHERE(sb.tenant_id,sb.principal_id,sb.region,sb.instance_id,sb.branch_id,sb.source_id,sb.source_revision)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,sid,rev);IF NOT FOUND OR octet_length(body_text)>262144 OR 'sha256:'||encode(public.digest(body_text,'sha256'),'hex')<>h THEN bad=true;reason='source_body_unavailable';END IF;END IF;
 RETURN jsonb_build_object('kind',body_kind,'status',CASE WHEN bad THEN 'redacted'ELSE 'available'END,'sourceRef',jsonb_build_object('sourceId',sid,'sourceRevision',rev,'contentHash',h),'body',CASE WHEN NOT bad THEN body_text END,'reason',CASE WHEN bad THEN reason END);
END $$;

CREATE FUNCTION dreamecho_operations.inspect_interaction_detail(epoch bigint,authorization_version_arg bigint,tr text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE e dreamecho_operations.interaction_evidence;input jsonb;delivery jsonb;attempts jsonb;events jsonb;actions jsonb;effects jsonb;learning jsonb;observations jsonb;acquisitions jsonb;ticket uuid;result jsonb;readable text[]='{}';redacted text[]='{}';gate boolean;lease_issued_at timestamptz=clock_timestamp();lease_until timestamptz;
BEGIN
 PERFORM dreamecho_operations.inspection_operator(epoch,authorization_version_arg);
 SELECT *INTO e FROM dreamecho_operations.interaction_evidence WHERE turn_id=tr;
 IF NOT FOUND THEN
  INSERT INTO dreamecho_operations.interaction_inspection_audit(tenant_id,operator_id,region,session_epoch,authorization_version,purpose,access_kind,query_hash,target_turn_id,result_count)VALUES(current_setting('dreamecho.tenant_id'),current_setting('dreamecho.principal_id'),current_setting('dreamecho.region'),epoch,authorization_version_arg,'operations_inspection','detail',encode(public.digest(tr,'sha256'),'hex'),tr,0);
  RETURN NULL;
 END IF;
 INSERT INTO dreamecho_operations.interaction_inspection_tickets(tenant_id,operator_id,region,purpose,session_epoch,authorization_version,target_principal_id,instance_id,branch_id,turn_id,run_id,input_source_id,delivery_source_id,expires_at)VALUES(e.tenant_id,current_setting('dreamecho.principal_id'),e.region,'operations_inspection',epoch,authorization_version_arg,e.principal_id,e.instance_id,e.branch_id,e.turn_id,e.run_id,e.input_source_id,e.delivery_source_id,clock_timestamp()+interval '15 seconds')RETURNING ticket_id INTO ticket;
 -- Same global order as governed writers: governance -> branch -> sources.
 SELECT read_ready INTO gate FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)FOR SHARE;
 PERFORM 1 FROM dreamecho_world.branches b WHERE(b.tenant_id,b.principal_id,b.region,b.instance_id,b.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)FOR SHARE;
 input=dreamecho_operations.inspection_body(e,e.input_source_id,e.input_source_revision,e.input_hash,'input');
 delivery=dreamecho_operations.inspection_body(e,e.delivery_source_id,e.delivery_source_revision,e.delivery_hash,'approved_delivery');
 SELECT coalesce(jsonb_agg(jsonb_build_object('dispatchId',d.dispatch_id,'providerCallId',p.provider_call_id,'stepId',d.step_id,'actorCharacterId',p.actor_character_id,'callAttempt',d.call_attempt,'executionFence',p.expected_fence,'claimId',p.claim_id,'dispatchAuthorizationConsumedAt',a.consumed_at,'transportOutcome',o.outcome,'transportOutcomeRecordedAt',o.recorded_at,'runtimeObservationRecordedAt',v.observed_at,'providerDurationMs',NULL,'firstTokenDurationMs',NULL)ORDER BY a.consumed_at,d.dispatch_id),'[]')INTO attempts
 FROM dreamecho_operations.dispatch_bindings d JOIN dreamecho_operations.dispatch_authorizations a USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 LEFT JOIN dreamecho_operations.player_text_dispatch_bindings p USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 LEFT JOIN dreamecho_operations.dispatch_outcomes o USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 LEFT JOIN dreamecho_operations.player_text_runtime_observations v USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.turn_id,d.run_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.turn_id,e.run_id);
 SELECT coalesce(jsonb_agg(jsonb_build_object('eventId',o.event_id,'type',o.event_type,'sequence',o.sequence,'occurredAt',o.occurred_at)ORDER BY o.sequence),'[]')INTO events FROM dreamecho_operations.outbox o WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.turn_id,o.run_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.turn_id,e.run_id);
 SELECT coalesce(jsonb_agg(jsonb_build_object('kind',a.action_kind,'objectId',a.object_id,'characterId',a.character_id)),'[]')INTO actions FROM dreamecho_world.event_actions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.event_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.world_event_id);
 SELECT coalesce(jsonb_agg(jsonb_build_object('ruleId',x.rule_id,'characterId',x.character_id,'metric',x.metric,'before',x.before_value,'after',x.after_value,'delta',x.delta,'revision',x.metric_revision)ORDER BY x.rule_id,x.character_id,x.metric),'[]')INTO effects FROM dreamecho_world.relationship_effects x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.world_event_id);
 IF jsonb_array_length(attempts)>128 OR jsonb_array_length(events)>128 OR jsonb_array_length(actions)>64 OR jsonb_array_length(effects)>64 THEN RAISE EXCEPTION 'Interaction detail metadata budget exceeded';END IF;
 SELECT jsonb_build_object('jobId',j.job_id,'state',CASE WHEN j.state='LEASED'THEN 'running'ELSE lower(j.state)END,'reason',CASE WHEN j.reason=''THEN NULL WHEN j.reason IN('processed','current_account_unavailable','learning_disabled','source_unavailable','experience_projector_unavailable','evidence_budget_exceeded','experience_projection_pending','candidate_budget_yield','no_memory_candidates','retry_exhausted','source_erased','insufficient_evidence','counterevidence_requires_resolution')THEN j.reason ELSE 'reason_unavailable'END,'retryCount',j.retry_count,'nextCandidate',j.next_candidate,'nextExperience',j.next_experience,'leaseUntil',j.lease_until,'createdAt',j.created_at,'policyVersion',j.policy_version)INTO learning FROM dreamecho_memory.learning_jobs j WHERE(j.tenant_id,j.principal_id,j.region,j.instance_id,j.branch_id,j.turn_id,j.run_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.turn_id,e.run_id);
 SELECT coalesce(jsonb_agg(jsonb_build_object('observationId',o.observation_id,'observerCharacterId',o.observer_id,'sourceId',o.source_id,'sourceRevision',o.source_revision)ORDER BY o.observation_id),'[]')INTO observations FROM(SELECT o.observation_id,o.observer_id,o.source_id,o.source_revision FROM dreamecho_world.observations o WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.event_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.world_event_id)AND o.source_id IN(e.input_source_id,e.delivery_source_id)ORDER BY o.observation_id LIMIT 65)o;
 SELECT coalesce(jsonb_agg(jsonb_build_object('acquisitionId',a.record_id,'observerCharacterId',a.observer_id,'sourceId',a.source_id,'observationId',a.observation_id,'purpose',a.purpose,'kind',a.acquisition_kind,'acquiredAt',a.acquired_at)ORDER BY a.record_id),'[]')INTO acquisitions FROM(SELECT a.record_id,a.observer_id,a.source_id,a.observation_id,a.purpose,a.acquisition_kind,a.acquired_at FROM dreamecho_memory.acquisitions a JOIN dreamecho_world.observations o ON(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.observation_id,o.observer_id,o.source_id,o.source_revision)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.observation_id,a.observer_id,a.source_id,a.source_revision)WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.event_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,e.world_event_id)AND a.source_id IN(e.input_source_id,e.delivery_source_id)ORDER BY a.record_id LIMIT 193)a;
 IF jsonb_array_length(observations)>64 OR jsonb_array_length(acquisitions)>192 THEN RAISE EXCEPTION 'Observation metadata budget exceeded';END IF;
 IF input->>'status'='available'THEN readable=array_append(readable,e.input_source_id::text);ELSIF e.input_source_id IS NOT NULL THEN redacted=array_append(redacted,e.input_source_id::text);END IF;
 IF delivery->>'status'='available'THEN readable=array_append(readable,e.delivery_source_id::text);ELSIF e.delivery_source_id IS NOT NULL THEN redacted=array_append(redacted,e.delivery_source_id::text);END IF;
 INSERT INTO dreamecho_operations.interaction_inspection_audit(tenant_id,operator_id,region,session_epoch,authorization_version,purpose,access_kind,query_hash,target_turn_id,result_count,body_source_ids,redacted_source_ids)VALUES(e.tenant_id,current_setting('dreamecho.principal_id'),e.region,epoch,authorization_version_arg,'operations_inspection','detail',encode(public.digest(tr,'sha256'),'hex'),tr,1,readable,redacted);
 PERFORM dreamecho_operations.inspection_operator(epoch,authorization_version_arg);
 lease_until=lease_issued_at+interval '15 seconds';
 SELECT least(lease_until,min(least(o.expires_at,g.expires_at,issuer.proof_expires_at,viewer.proof_expires_at,issuer.membership_valid_until,viewer.membership_valid_until))) INTO lease_until
 FROM dreamecho_memory.content_ingress_origins o
 JOIN dreamecho_content.private_playtest_grants g ON(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)
 JOIN dreamecho_identity.playtest_participant_witnesses issuer ON(issuer.tenant_id,issuer.region,issuer.principal_id)=(o.tenant_id,o.region,o.grant_author_principal_id)
 JOIN dreamecho_identity.playtest_participant_witnesses viewer ON(viewer.tenant_id,viewer.region,viewer.principal_id)=(o.tenant_id,o.region,o.principal_id)
 WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id)=(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id) AND o.source_id::text IN(SELECT unnest(ancestor_source_ids) FROM dreamecho_operations.interaction_inspection_tickets WHERE ticket_id=ticket);
 result=jsonb_build_object('record',dreamecho_operations.interaction_evidence_json(e),'input',input,'delivery',delivery,'attempts',attempts,'events',events,'worldActions',actions,'ruleEffects',effects,'memoryProcessing',learning,'observations',observations,'acquisitions',acquisitions,'bodyIssuedAt',lease_issued_at,'bodyReadableUntil',lease_until);
 DELETE FROM dreamecho_operations.interaction_inspection_tickets WHERE ticket_id=ticket;
 RETURN result;
END $$;

-- Only these guarded entry points are callable by Core. None of the internal
-- metadata/body helpers are granted, and the reader role has no Core membership.
GRANT CREATE ON SCHEMA dreamecho_operations TO dreamecho_interaction_inspector;
ALTER FUNCTION dreamecho_operations.inspect_interaction_list(bigint,bigint,jsonb)OWNER TO dreamecho_interaction_inspector;
ALTER FUNCTION dreamecho_operations.inspect_interaction_detail(bigint,bigint,text)OWNER TO dreamecho_interaction_inspector;
REVOKE CREATE ON SCHEMA dreamecho_operations FROM dreamecho_interaction_inspector;
REVOKE ALL ON FUNCTION dreamecho_operations.inspect_interaction_list(bigint,bigint,jsonb),dreamecho_operations.inspect_interaction_detail(bigint,bigint,text),dreamecho_operations.inspection_body(dreamecho_operations.interaction_evidence,text,bigint,text,text),dreamecho_operations.inspection_operator(bigint,bigint),dreamecho_operations.inspection_ticket_scope(text,text,text,text,text),dreamecho_operations.inspection_ticket_source(text,text,text,text,text,text,boolean),dreamecho_operations.inspection_grant(text,text,text,text,text),dreamecho_operations.interaction_evidence_json(dreamecho_operations.interaction_evidence)FROM PUBLIC,dreamecho_runtime,dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_operations.inspect_interaction_list(bigint,bigint,jsonb),dreamecho_operations.inspect_interaction_detail(bigint,bigint,text)TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_operations.inspection_body(dreamecho_operations.interaction_evidence,text,bigint,text,text),dreamecho_operations.inspection_operator(bigint,bigint),dreamecho_operations.inspection_ticket_scope(text,text,text,text,text),dreamecho_operations.inspection_ticket_source(text,text,text,text,text,text,boolean),dreamecho_operations.inspection_grant(text,text,text,text,text),dreamecho_operations.interaction_evidence_json(dreamecho_operations.interaction_evidence)TO dreamecho_interaction_inspector;
REVOKE ALL ON FUNCTION dreamecho_operations.register_interaction_evidence_fact(text,text,text,text,text,text,text,jsonb),dreamecho_operations.refresh_interaction_evidence(text,text,text,text,text,text,text),dreamecho_operations.track_interaction_evidence()FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_operations.register_interaction_evidence_fact(text,text,text,text,text,text,text,jsonb),dreamecho_operations.refresh_interaction_evidence(text,text,text,text,text,text,text),dreamecho_operations.track_interaction_evidence()TO dreamecho_core;
RESET ROLE;
