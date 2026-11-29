-- Purpose-limited, bodyless client observations. Business facts remain in R65.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_operations.usage_client_events(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 event_id dreamecho_identity.opaque_id NOT NULL CHECK(event_id ~ '^de_usageevent_[0-9a-hjkmnp-tv-z]{26}$'),
 event_type text NOT NULL CHECK(event_type IN('character_library_opened','story_library_opened','mode_picker_opened','memory_panel_opened','quote_reviewed','story_presented','ugc_editor_opened')),
 client_occurred_at timestamptz NOT NULL,idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 request_json jsonb NOT NULL CHECK(jsonb_typeof(request_json)='object' AND octet_length(request_json::text)<=2048),
 session_epoch dreamecho_identity.safe_counter NOT NULL CHECK(session_epoch>0),authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(authorization_version>0),subject_expires_at timestamptz NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),expires_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,event_id),UNIQUE(tenant_id,principal_id,region,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals,
 CHECK(expires_at=recorded_at+interval '720 hours')
);
ALTER TABLE dreamecho_operations.usage_client_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.usage_client_events FORCE ROW LEVEL SECURITY;
CREATE POLICY owner_intake ON dreamecho_operations.usage_client_events TO dreamecho_core
 USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY report_metadata ON dreamecho_operations.usage_client_events FOR SELECT TO dreamecho_interaction_inspector
 USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'') AND region=nullif(current_setting('dreamecho.region',true),'') AND expires_at>clock_timestamp());
GRANT SELECT,INSERT ON dreamecho_operations.usage_client_events TO dreamecho_core;
GRANT SELECT(tenant_id,principal_id,region,event_type,recorded_at,expires_at) ON dreamecho_operations.usage_client_events TO dreamecho_interaction_inspector;
REVOKE ALL ON dreamecho_operations.usage_client_events FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
CREATE INDEX usage_owner_time ON dreamecho_operations.usage_client_events(tenant_id,principal_id,region,recorded_at DESC);
CREATE INDEX usage_report_time ON dreamecho_operations.usage_client_events(tenant_id,region,recorded_at DESC);
CREATE TRIGGER immutable_event BEFORE UPDATE OR DELETE ON dreamecho_operations.usage_client_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_operations.guard_usage_event() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE now_at timestamptz:=clock_timestamp();j jsonb:=NEW.request_json;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region),false)
 OR NOT EXISTS(SELECT 1 FROM dreamecho_identity.session_controls s JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region) WHERE s.tenant_id=NEW.tenant_id AND s.principal_id=NEW.principal_id AND s.region=NEW.region AND s.active AND s.session_epoch=NEW.session_epoch AND s.authorization_version=NEW.authorization_version AND m.role_name='PLAYER' AND m.authorization_version=s.authorization_version AND m.valid_until>now_at)
 OR NEW.subject_expires_at<=now_at THEN RAISE EXCEPTION 'Actual current PLAYER analytics intake required' USING ERRCODE='42501';END IF;
 -- Serialize only this account's low-volume intake; bounded existing lock timeout.
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array(NEW.tenant_id::text,NEW.principal_id::text,NEW.region,'usage_intake')::text,58));
 IF (SELECT count(*) FROM (SELECT 1 FROM dreamecho_operations.usage_client_events WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND recorded_at>now_at-interval '1 minute' LIMIT 31)x)>=30 THEN RAISE EXCEPTION 'Analytics intake minute budget exceeded' USING ERRCODE='54000';END IF;
 IF (j?&ARRAY['schemaVersion','eventId','eventType','clientOccurredAt']) IS DISTINCT FROM true OR j-ARRAY['schemaVersion','eventId','eventType','clientOccurredAt']<>'{}'::jsonb
 OR j->'schemaVersion' IS DISTINCT FROM '"1"'::jsonb OR j->>'eventId' IS DISTINCT FROM NEW.event_id OR j->>'eventType' IS DISTINCT FROM NEW.event_type OR jsonb_typeof(j->'clientOccurredAt') IS DISTINCT FROM 'string'
 OR (j->>'clientOccurredAt')::timestamptz IS DISTINCT FROM NEW.client_occurred_at OR NEW.client_occurred_at<now_at-interval '24 hours' OR NEW.client_occurred_at>now_at+interval '5 minutes'
 OR 'sha256:'||encode(sha256(convert_to(dreamecho_operations.routing_jcs_value(j),'UTF8')),'hex') IS DISTINCT FROM NEW.request_fingerprint THEN RAISE EXCEPTION 'Closed exact client observation required' USING ERRCODE='23514';END IF;
 NEW.recorded_at=now_at;NEW.expires_at=now_at+interval '720 hours';RETURN NEW;
END $$;
CREATE TRIGGER usage_event_guard BEFORE INSERT ON dreamecho_operations.usage_client_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_usage_event();
REVOKE ALL ON FUNCTION dreamecho_operations.guard_usage_event() FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_operations.guard_usage_event() TO dreamecho_core;

CREATE TABLE dreamecho_operations.usage_report_audit(
 report_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id text NOT NULL,operator_id text NOT NULL,region text NOT NULL,
 session_epoch bigint NOT NULL,authorization_version bigint NOT NULL,purpose text NOT NULL CHECK(purpose='operational_analytics'),from_at timestamptz NOT NULL,to_at timestamptz NOT NULL,
 business_rows integer NOT NULL CHECK(business_rows BETWEEN 0 AND 25000),client_rows integer NOT NULL CHECK(client_rows BETWEEN 0 AND 25000),recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
ALTER TABLE dreamecho_operations.usage_report_audit ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_operations.usage_report_audit FORCE ROW LEVEL SECURITY;
CREATE POLICY report_audit ON dreamecho_operations.usage_report_audit FOR INSERT TO dreamecho_interaction_inspector
 WITH CHECK(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'') AND operator_id=nullif(current_setting('dreamecho.principal_id',true),'') AND region=nullif(current_setting('dreamecho.region',true),''));
GRANT INSERT ON dreamecho_operations.usage_report_audit TO dreamecho_interaction_inspector;
REVOKE ALL ON dreamecho_operations.usage_report_audit FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
CREATE TRIGGER immutable_report_audit BEFORE UPDATE OR DELETE ON dreamecho_operations.usage_report_audit FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_operations.inspect_usage_report(epoch bigint,authorization_version_arg bigint,from_at timestamptz,to_at timestamptz) RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE started timestamptz:=clock_timestamp();client_count integer;business_count integer;business jsonb;features jsonb;coverage text;
BEGIN
 PERFORM dreamecho_operations.inspection_operator(epoch,authorization_version_arg);
 IF from_at IS NULL OR to_at IS NULL OR from_at>=to_at OR to_at-from_at>interval '744 hours' OR from_at<started-interval '744 hours' OR to_at>started+interval '1 minute' THEN RAISE EXCEPTION 'Bounded analytics period required' USING ERRCODE='22023';END IF;
 WITH clients AS MATERIALIZED(SELECT principal_id,event_type FROM dreamecho_operations.usage_client_events WHERE tenant_id=current_setting('dreamecho.tenant_id') AND region=current_setting('dreamecho.region') AND recorded_at>=from_at AND recorded_at<to_at AND expires_at>started LIMIT 25001),
 business_rows AS MATERIALIZED(SELECT principal_id,business_outcome,execution_status,business_terminal_at,accepted_at FROM dreamecho_operations.interaction_evidence WHERE tenant_id=current_setting('dreamecho.tenant_id') AND region=current_setting('dreamecho.region') AND accepted_at>=from_at AND accepted_at<to_at LIMIT 25001)
 SELECT(SELECT count(*)FROM clients),(SELECT count(*)FROM business_rows),
 (SELECT coalesce(jsonb_agg(jsonb_build_object('eventType',x.event_type,'events',x.events,'distinctPlayers',x.players) ORDER BY x.event_type),'[]'::jsonb)FROM(SELECT event_type,count(*) events,count(DISTINCT principal_id)players FROM clients GROUP BY event_type)x),
 (SELECT jsonb_build_object('accepted',count(*),'committed',count(*)FILTER(WHERE business_outcome='COMMITTED'),'aborted',count(*)FILTER(WHERE business_outcome='ABORTED'),'reconciling',count(*)FILTER(WHERE execution_status='RECONCILING'),'open',count(*)FILTER(WHERE business_outcome='OPEN'),'distinctPlayers',count(DISTINCT principal_id),'p95KnownTerminalMs',ceil(percentile_cont(0.95)WITHIN GROUP(ORDER BY greatest(0,extract(epoch FROM business_terminal_at-accepted_at)*1000))FILTER(WHERE business_terminal_at IS NOT NULL))) FROM business_rows)
 INTO client_count,business_count,features,business;
 IF client_count>25000 OR business_count>25000 THEN RAISE EXCEPTION 'Analytics row budget exceeded; narrow the time range' USING ERRCODE='54000';END IF;
 SELECT status INTO coverage FROM dreamecho_operations.interaction_evidence_coverage WHERE tenant_id=current_setting('dreamecho.tenant_id') AND region=current_setting('dreamecho.region');
 INSERT INTO dreamecho_operations.usage_report_audit(tenant_id,operator_id,region,session_epoch,authorization_version,purpose,from_at,to_at,business_rows,client_rows)VALUES(current_setting('dreamecho.tenant_id'),current_setting('dreamecho.principal_id'),current_setting('dreamecho.region'),epoch,authorization_version_arg,'operational_analytics',from_at,to_at,business_count,client_count);
 PERFORM dreamecho_operations.inspection_operator(epoch,authorization_version_arg);
 RETURN jsonb_build_object('schemaVersion','1','purpose','operational_analytics','from',from_at,'to',to_at,'issuedAt',started,'expiresAt',started+interval '30 seconds','coverage',coalesce(coverage,'backfill_pending'),'clientTrust','client_reported','clientRetentionStartsAt',started-interval '720 hours','features',features,'business',business,'financeAvailability','not_connected');
END $$;
GRANT CREATE ON SCHEMA dreamecho_operations TO dreamecho_interaction_inspector;
ALTER FUNCTION dreamecho_operations.inspect_usage_report(bigint,bigint,timestamptz,timestamptz) OWNER TO dreamecho_interaction_inspector;
REVOKE CREATE ON SCHEMA dreamecho_operations FROM dreamecho_interaction_inspector;
REVOKE ALL ON FUNCTION dreamecho_operations.inspect_usage_report(bigint,bigint,timestamptz,timestamptz) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.inspect_usage_report(bigint,bigint,timestamptz,timestamptz) TO dreamecho_core;
RESET ROLE;
