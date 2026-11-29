-- Asynchronous BI projects bodyless source metadata for provisioned realms.
-- Receipt projections never assert known costs without dispute and invoice linkage.
SET ROLE dreamecho_migration_owner;
CREATE SCHEMA dreamecho_bi_async;
REVOKE ALL ON SCHEMA dreamecho_bi_async FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
GRANT USAGE ON SCHEMA dreamecho_bi_async TO dreamecho_core;
CREATE TABLE dreamecho_bi_async.grants_v1(tenant_id text NOT NULL,region text NOT NULL,principal_id text NOT NULL,purpose text NOT NULL CHECK(purpose IN('worker','operational_reporting','financial_reporting')),service_login name NOT NULL,valid_until timestamptz NOT NULL,revoked_at timestamptz,approval_hash dreamecho_identity.digest NOT NULL,PRIMARY KEY(tenant_id,region,principal_id,purpose,service_login));
CREATE TABLE dreamecho_bi_async.owner_lifecycle_v1(tenant_id text NOT NULL,region text NOT NULL,principal_id text NOT NULL,active boolean NOT NULL DEFAULT true,epoch bigint NOT NULL DEFAULT 1 CHECK(epoch>0),PRIMARY KEY(tenant_id,region,principal_id));
CREATE TABLE dreamecho_bi_async.outbox_v1(seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,tenant_id text NOT NULL,region text NOT NULL,principal_id text NOT NULL,source_kind text NOT NULL CHECK(source_kind IN('observation','interaction','provider_cost','retail_receipt','wallet_change')),source_id text NOT NULL,bucket date NOT NULL,dimension text NOT NULL,currency text NOT NULL DEFAULT '',basis text NOT NULL DEFAULT '',amount numeric(38,0),enqueued_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE INDEX bi_async_queue_realm_v1 ON dreamecho_bi_async.outbox_v1(tenant_id,region,seq);
CREATE INDEX bi_async_queue_owner_v1 ON dreamecho_bi_async.outbox_v1(tenant_id,region,principal_id);
CREATE TABLE dreamecho_bi_async.contribution_v1(tenant_id text NOT NULL,region text NOT NULL,principal_id text NOT NULL,source_kind text NOT NULL,source_id text NOT NULL,bucket date NOT NULL,dimension text NOT NULL,currency text NOT NULL,basis text NOT NULL,amount numeric(38,0),seq bigint NOT NULL,PRIMARY KEY(tenant_id,region,principal_id,source_kind,source_id));
CREATE INDEX bi_async_contribution_owner_v1 ON dreamecho_bi_async.contribution_v1(tenant_id,region,principal_id);
CREATE TABLE dreamecho_bi_async.buckets_v1(tenant_id text NOT NULL,region text NOT NULL,bucket date NOT NULL,source_kind text NOT NULL,dimension text NOT NULL,currency text NOT NULL,basis text NOT NULL,observed bigint NOT NULL CHECK(observed>0),amount numeric(38,0),PRIMARY KEY(tenant_id,region,bucket,source_kind,dimension,currency,basis));
CREATE TABLE dreamecho_bi_async.watermarks_v1(tenant_id text NOT NULL,region text NOT NULL,purpose text NOT NULL CHECK(purpose IN('operational_reporting','financial_reporting')),last_seq bigint NOT NULL DEFAULT 0,last_processed_at timestamptz,PRIMARY KEY(tenant_id,region,purpose));
DO $rls$DECLARE n text;BEGIN FOREACH n IN ARRAY ARRAY['grants_v1','owner_lifecycle_v1','outbox_v1','contribution_v1','buckets_v1','watermarks_v1'] LOOP
 EXECUTE format('ALTER TABLE dreamecho_bi_async.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_bi_async.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY bi_async_realm_v1 ON dreamecho_bi_async.%I TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin() OR (tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''') AND region=nullif(current_setting(''dreamecho.region'',true),''''))) WITH CHECK(dreamecho_operations.routing_infrastructure_admin() OR (tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''') AND region=nullif(current_setting(''dreamecho.region'',true),'''')))',n);
 EXECUTE format('REVOKE ALL ON dreamecho_bi_async.%I FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery',n);
END LOOP;END $rls$;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA dreamecho_bi_async FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
CREATE POLICY bi_async_member_read_v1 ON dreamecho_identity.memberships FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY bi_async_member_lock_v1 ON dreamecho_identity.memberships FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(false);
CREATE POLICY bi_async_session_read_v1 ON dreamecho_identity.session_controls FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY bi_async_session_lock_v1 ON dreamecho_identity.session_controls FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(false);
CREATE POLICY bi_async_writer_read_v1 ON dreamecho_operations.authority_continuity FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY bi_async_writer_lock_v1 ON dreamecho_operations.authority_continuity FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(false);
CREATE FUNCTION dreamecho_bi_async.capture_v1() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE src text; sid text; dt date; dim text; curr text='';bs text='';amt numeric;active boolean;
BEGIN
 IF TG_TABLE_SCHEMA='dreamecho_operations' AND TG_TABLE_NAME='usage_client_events' THEN src='observation';sid=NEW.event_id;dt=(NEW.recorded_at AT TIME ZONE 'UTC')::date;dim=NEW.event_type;
 ELSIF TG_TABLE_SCHEMA='dreamecho_operations' AND TG_TABLE_NAME='interaction_evidence' THEN src='interaction';sid=NEW.turn_id;dt=(NEW.accepted_at AT TIME ZONE 'UTC')::date;dim=NEW.business_outcome||':'||NEW.execution_status;
 ELSIF TG_TABLE_SCHEMA='dreamecho_commerce' AND TG_TABLE_NAME='provider_usage_receipts' THEN src='provider_cost';sid=NEW.receipt_record_id::text;dt=(clock_timestamp() AT TIME ZONE 'UTC')::date;dim=CASE WHEN NEW.cost_state='KNOWN' THEN 'NOT_MEASURED' ELSE NEW.cost_state END;curr=coalesce(NEW.currency,'');bs=coalesce(NEW.amount_basis,'')||':'||coalesce(NEW.minor_exponent::text,'');amt=NULL; -- 0062 disputes can invalidate a receipt independently; never assert known cost before dispute/invoice projection is connected.
 ELSIF TG_TABLE_SCHEMA='dreamecho_commerce' AND TG_TABLE_NAME='ledger_entries' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.accounts a WHERE(a.tenant_id,a.principal_id,a.region,a.account_id,a.currency)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.account_id,NEW.currency) AND NOT a.allow_negative) THEN RETURN NEW;END IF;
  src='wallet_change';sid=NEW.entry_id;SELECT (v.occurred_at AT TIME ZONE 'UTC')::date INTO STRICT dt FROM dreamecho_commerce.ledger_transactions v WHERE(v.tenant_id,v.principal_id,v.region,v.transaction_id,v.currency)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.transaction_id,NEW.currency);dim=CASE WHEN NEW.units<0 THEN 'debit' ELSE 'credit' END;curr=NEW.currency;bs='wallet_units';amt=NEW.units;
 ELSIF TG_TABLE_SCHEMA='dreamecho_commerce' AND TG_TABLE_NAME='retail_receipts_v1' THEN src='retail_receipt';sid=NEW.authority_id||':'||NEW.event_id;dt=(NEW.recorded_at AT TIME ZONE 'UTC')::date;dim=NEW.event_kind;
 ELSE RAISE EXCEPTION 'unsupported BI source' USING ERRCODE='42501';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.bi.async.v1',NEW.tenant_id,NEW.region)::text,0));
 SELECT c.active INTO active FROM dreamecho_bi_async.owner_lifecycle_v1 c WHERE(c.tenant_id,c.region,c.principal_id)=(NEW.tenant_id,NEW.region,NEW.principal_id);
 IF active IS FALSE AND src='observation' THEN RAISE EXCEPTION 'analytics source is erased' USING ERRCODE='42501';END IF;
 -- A current worker-purpose grant enables capture for this realm.
 -- Keep the tombstone check above this guard so revocation cannot restore an erased source.
 IF NOT EXISTS (SELECT 1 FROM dreamecho_bi_async.grants_v1 g
    WHERE (g.tenant_id,g.region,g.purpose)=(NEW.tenant_id,NEW.region,'worker')
      AND g.revoked_at IS NULL AND g.valid_until>clock_timestamp()) THEN
  RETURN NEW;
 END IF;
 IF coalesce(active,true) THEN INSERT INTO dreamecho_bi_async.outbox_v1(tenant_id,region,principal_id,source_kind,source_id,bucket,dimension,currency,basis,amount)VALUES(NEW.tenant_id,NEW.region,NEW.principal_id,src,sid,dt,dim,curr,bs,amt);END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER bi_async_observation_v1 AFTER INSERT ON dreamecho_operations.usage_client_events FOR EACH ROW EXECUTE FUNCTION dreamecho_bi_async.capture_v1();
CREATE TRIGGER bi_async_interaction_v1 AFTER INSERT OR UPDATE OF business_outcome,execution_status ON dreamecho_operations.interaction_evidence FOR EACH ROW EXECUTE FUNCTION dreamecho_bi_async.capture_v1();
CREATE TRIGGER bi_async_provider_v1 AFTER INSERT OR UPDATE OF cost_state,amount_units,no_further_cost ON dreamecho_commerce.provider_usage_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_bi_async.capture_v1();
CREATE POLICY bi_async_account_read_v1 ON dreamecho_commerce.accounts FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY bi_async_ledger_tx_read_v1 ON dreamecho_commerce.ledger_transactions FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE TRIGGER bi_async_wallet_v1 AFTER INSERT ON dreamecho_commerce.ledger_entries FOR EACH ROW EXECUTE FUNCTION dreamecho_bi_async.capture_v1();
CREATE TRIGGER bi_async_retail_v1 AFTER INSERT ON dreamecho_commerce.retail_receipts_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_bi_async.capture_v1();
-- Replace the old universal immutable guard with an equally immutable update
-- guard and a narrow owner-erasure-only delete guard. Core still has no DELETE.
DROP TRIGGER immutable_event ON dreamecho_operations.usage_client_events;
CREATE TRIGGER bi_async_immutable_event_update BEFORE UPDATE ON dreamecho_operations.usage_client_events FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_bi_async.worker_allowed_v1(t text,r text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT t=nullif(current_setting('dreamecho.tenant_id',true),'') AND r=nullif(current_setting('dreamecho.region',true),'') AND dreamecho_commerce.performance_account_has_role(t,r,'OPERATOR') AND EXISTS(SELECT 1 FROM dreamecho_bi_async.grants_v1 g WHERE(g.tenant_id,g.region,g.principal_id,g.purpose,g.service_login)=(t,r,nullif(current_setting('dreamecho.principal_id',true),''),'worker',session_user) AND g.revoked_at IS NULL AND g.valid_until>clock_timestamp())
$$;
CREATE INDEX bi_async_observation_expiry_v1 ON dreamecho_operations.usage_client_events(tenant_id,region,expires_at,event_id);
CREATE POLICY bi_async_expired_select_v1 ON dreamecho_operations.usage_client_events FOR SELECT TO dreamecho_migration_owner USING(expires_at<=clock_timestamp() AND dreamecho_bi_async.worker_allowed_v1(tenant_id,region));
CREATE POLICY bi_async_expired_delete_v1 ON dreamecho_operations.usage_client_events FOR DELETE TO dreamecho_migration_owner USING(expires_at<=clock_timestamp() AND dreamecho_bi_async.worker_allowed_v1(tenant_id,region));
CREATE POLICY bi_async_erasure_select_v1 ON dreamecho_operations.usage_client_events FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY bi_async_erasure_delete_v1 ON dreamecho_operations.usage_client_events FOR DELETE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND EXISTS(SELECT 1 FROM dreamecho_bi_async.owner_lifecycle_v1 x WHERE(x.tenant_id,x.region,x.principal_id,x.active)=(usage_client_events.tenant_id,usage_client_events.region,usage_client_events.principal_id,false)));
CREATE FUNCTION dreamecho_bi_async.source_delete_guard_v1() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF current_user<>'dreamecho_migration_owner' OR NOT ((dreamecho_operations.context_matches(OLD.tenant_id,OLD.principal_id,OLD.region) AND EXISTS(SELECT 1 FROM dreamecho_bi_async.owner_lifecycle_v1 x WHERE(x.tenant_id,x.region,x.principal_id,x.active)=(OLD.tenant_id,OLD.region,OLD.principal_id,false))) OR (OLD.expires_at<=clock_timestamp() AND dreamecho_bi_async.worker_allowed_v1(OLD.tenant_id,OLD.region))) THEN RAISE EXCEPTION 'only erased owner or expired telemetry can be deleted' USING ERRCODE='42501';END IF;RETURN OLD;
END $$;
CREATE TRIGGER bi_async_source_delete_guard_v1 BEFORE DELETE ON dreamecho_operations.usage_client_events FOR EACH ROW EXECUTE FUNCTION dreamecho_bi_async.source_delete_guard_v1();
CREATE FUNCTION dreamecho_bi_async.gate_v1(t text,p text,r text,epoch bigint,actor_authorization bigint,purpose_name text)RETURNS void LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r) OR NOT dreamecho_operations.author_execution_login_safe(session_user,false) OR purpose_name NOT IN('worker','operational_reporting','financial_reporting') THEN RAISE EXCEPTION 'actual scoped BI identity required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,'OPERATOR',epoch,actor_authorization);
 IF NOT EXISTS(SELECT 1 FROM dreamecho_bi_async.grants_v1 g WHERE(g.tenant_id,g.region,g.principal_id,g.purpose,g.service_login)=(t,r,p,purpose_name,session_user) AND g.revoked_at IS NULL AND g.valid_until>clock_timestamp())THEN RAISE EXCEPTION 'independent BI purpose grant required' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_bi_async.remove_contribution_v1(c dreamecho_bi_async.contribution_v1)RETURNS void LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
BEGIN
 DELETE FROM dreamecho_bi_async.buckets_v1 b WHERE(b.tenant_id,b.region,b.bucket,b.source_kind,b.dimension,b.currency,b.basis,b.observed)=(c.tenant_id,c.region,c.bucket,c.source_kind,c.dimension,c.currency,c.basis,1);
 IF NOT FOUND THEN UPDATE dreamecho_bi_async.buckets_v1 b SET observed=b.observed-1,amount=CASE WHEN c.amount IS NULL THEN b.amount ELSE b.amount-c.amount END WHERE(b.tenant_id,b.region,b.bucket,b.source_kind,b.dimension,b.currency,b.basis)=(c.tenant_id,c.region,c.bucket,c.source_kind,c.dimension,c.currency,c.basis)AND b.observed>1;IF NOT FOUND THEN RAISE EXCEPTION 'BI projection inconsistent' USING ERRCODE='23514';END IF;END IF;
END $$;
CREATE FUNCTION dreamecho_bi_async.prune_expired_v1(t text,p text,r text,epoch bigint,actor_authorization bigint,budget integer)RETURNS integer LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE v record;c dreamecho_bi_async.contribution_v1%ROWTYPE;n integer=0;
BEGIN
 IF budget NOT BETWEEN 1 AND 128 THEN RAISE EXCEPTION 'bounded retention cleanup required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_bi_async.gate_v1(t,p,r,epoch,actor_authorization,'worker');
 FOR v IN SELECT e.tenant_id,e.region,e.principal_id,e.event_id FROM dreamecho_operations.usage_client_events e WHERE(e.tenant_id,e.region)=(t,r)AND e.expires_at<=clock_timestamp()ORDER BY e.expires_at,e.event_id LIMIT budget LOOP
  SELECT * INTO c FROM dreamecho_bi_async.contribution_v1 WHERE(tenant_id,region,principal_id,source_kind,source_id)=(t,r,v.principal_id,'observation',v.event_id)FOR UPDATE;
  IF FOUND THEN PERFORM dreamecho_bi_async.remove_contribution_v1(c);DELETE FROM dreamecho_bi_async.contribution_v1 WHERE(tenant_id,region,principal_id,source_kind,source_id)=(t,r,v.principal_id,'observation',v.event_id);END IF;
  DELETE FROM dreamecho_bi_async.outbox_v1 WHERE(tenant_id,region,principal_id,source_kind,source_id)=(t,r,v.principal_id,'observation',v.event_id);
  DELETE FROM dreamecho_operations.usage_client_events WHERE(tenant_id,region,principal_id,event_id)=(t,r,v.principal_id,v.event_id);n=n+1;
 END LOOP;
 PERFORM dreamecho_bi_async.gate_v1(t,p,r,epoch,actor_authorization,'worker');RETURN n;
END $$;
CREATE FUNCTION dreamecho_bi_async.process_v1(t text,p text,r text,epoch bigint,actor_authorization bigint,budget integer)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE x dreamecho_bi_async.outbox_v1%ROWTYPE;old dreamecho_bi_async.contribution_v1%ROWTYPE;n integer=0;pruned integer=0;last_seq bigint=0;op_seq bigint=0;financial_seq bigint=0;
BEGIN
 IF budget NOT BETWEEN 1 AND 128 THEN RAISE EXCEPTION 'bounded BI worker budget required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_bi_async.gate_v1(t,p,r,epoch,actor_authorization,'worker');
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.bi.async.v1',t,r)::text,0));
 PERFORM dreamecho_bi_async.gate_v1(t,p,r,epoch,actor_authorization,'worker');
 FOR x IN SELECT * FROM dreamecho_bi_async.outbox_v1 WHERE(tenant_id,region)=(t,r)ORDER BY seq LIMIT budget FOR UPDATE LOOP
  IF EXISTS(SELECT 1 FROM dreamecho_bi_async.owner_lifecycle_v1 z WHERE(z.tenant_id,z.region,z.principal_id,z.active)=(t,r,x.principal_id,false))THEN DELETE FROM dreamecho_bi_async.outbox_v1 WHERE seq=x.seq;n=n+1;CONTINUE;END IF;
  SELECT * INTO old FROM dreamecho_bi_async.contribution_v1 WHERE(tenant_id,region,principal_id,source_kind,source_id)=(t,r,x.principal_id,x.source_kind,x.source_id)FOR UPDATE;
  IF FOUND AND old.seq<x.seq THEN PERFORM dreamecho_bi_async.remove_contribution_v1(old);DELETE FROM dreamecho_bi_async.contribution_v1 WHERE(tenant_id,region,principal_id,source_kind,source_id)=(t,r,x.principal_id,x.source_kind,x.source_id);ELSIF FOUND THEN DELETE FROM dreamecho_bi_async.outbox_v1 WHERE seq=x.seq;n=n+1;CONTINUE;END IF;
  INSERT INTO dreamecho_bi_async.contribution_v1 VALUES(t,r,x.principal_id,x.source_kind,x.source_id,x.bucket,x.dimension,x.currency,x.basis,x.amount,x.seq);
  INSERT INTO dreamecho_bi_async.buckets_v1 VALUES(t,r,x.bucket,x.source_kind,x.dimension,x.currency,x.basis,1,x.amount)ON CONFLICT(tenant_id,region,bucket,source_kind,dimension,currency,basis)DO UPDATE SET observed=dreamecho_bi_async.buckets_v1.observed+1,amount=CASE WHEN EXCLUDED.amount IS NULL THEN dreamecho_bi_async.buckets_v1.amount ELSE coalesce(dreamecho_bi_async.buckets_v1.amount,0)+EXCLUDED.amount END;
  DELETE FROM dreamecho_bi_async.outbox_v1 WHERE seq=x.seq;n=n+1;last_seq=x.seq;IF x.source_kind IN('observation','interaction') THEN op_seq=x.seq;ELSE financial_seq=x.seq;END IF;
 END LOOP;
 IF op_seq>0 THEN INSERT INTO dreamecho_bi_async.watermarks_v1 VALUES(t,r,'operational_reporting',op_seq,clock_timestamp())ON CONFLICT(tenant_id,region,purpose)DO UPDATE SET last_seq=greatest(dreamecho_bi_async.watermarks_v1.last_seq,EXCLUDED.last_seq),last_processed_at=EXCLUDED.last_processed_at;END IF;
 IF financial_seq>0 THEN INSERT INTO dreamecho_bi_async.watermarks_v1 VALUES(t,r,'financial_reporting',financial_seq,clock_timestamp())ON CONFLICT(tenant_id,region,purpose)DO UPDATE SET last_seq=greatest(dreamecho_bi_async.watermarks_v1.last_seq,EXCLUDED.last_seq),last_processed_at=EXCLUDED.last_processed_at;END IF;
 pruned=dreamecho_bi_async.prune_expired_v1(t,p,r,epoch,actor_authorization,budget);
 PERFORM dreamecho_bi_async.gate_v1(t,p,r,epoch,actor_authorization,'worker');
 RETURN jsonb_build_object('schemaVersion','1','prunedExpired',pruned,'processed',n,'lastSequenceObserved',last_seq,'coverage','live_only','eventTimeWatermark','NOT_MEASURED');
END $$;
CREATE FUNCTION dreamecho_bi_async.erase_owner_v1(t text,p text,r text,epoch bigint,actor_authorization bigint)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_bi_async.contribution_v1%ROWTYPE;n integer=0;next_epoch bigint;pending boolean;
BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r)OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'actual BI owner required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,'PLAYER',epoch,actor_authorization);
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.bi.async.v1',t,r)::text,0));
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,'PLAYER',epoch,actor_authorization);
 INSERT INTO dreamecho_bi_async.owner_lifecycle_v1 VALUES(t,r,p,false,2)ON CONFLICT(tenant_id,region,principal_id)DO UPDATE SET active=false,epoch=CASE WHEN dreamecho_bi_async.owner_lifecycle_v1.active THEN dreamecho_bi_async.owner_lifecycle_v1.epoch+1 ELSE dreamecho_bi_async.owner_lifecycle_v1.epoch END RETURNING owner_lifecycle_v1.epoch INTO next_epoch;
 FOR c IN SELECT * FROM dreamecho_bi_async.contribution_v1 WHERE(tenant_id,region,principal_id)=(t,r,p)ORDER BY source_kind,source_id LIMIT 128 FOR UPDATE LOOP
  PERFORM dreamecho_bi_async.remove_contribution_v1(c);
  DELETE FROM dreamecho_bi_async.contribution_v1 WHERE(tenant_id,region,principal_id,source_kind,source_id)=(t,r,p,c.source_kind,c.source_id);n=n+1;
 END LOOP;
 DELETE FROM dreamecho_bi_async.outbox_v1 WHERE seq IN(SELECT seq FROM dreamecho_bi_async.outbox_v1 WHERE(tenant_id,region,principal_id)=(t,r,p)ORDER BY seq LIMIT 128);
 DELETE FROM dreamecho_operations.usage_client_events WHERE(tenant_id,principal_id,region,event_id) IN(SELECT tenant_id,principal_id,region,event_id FROM dreamecho_operations.usage_client_events WHERE(tenant_id,principal_id,region)=(t,p,r)ORDER BY recorded_at,event_id LIMIT 128);
 pending=EXISTS(SELECT 1 FROM dreamecho_bi_async.contribution_v1 WHERE(tenant_id,region,principal_id)=(t,r,p))OR EXISTS(SELECT 1 FROM dreamecho_bi_async.outbox_v1 WHERE(tenant_id,region,principal_id)=(t,r,p))OR EXISTS(SELECT 1 FROM dreamecho_operations.usage_client_events WHERE(tenant_id,principal_id,region)=(t,p,r));
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,'PLAYER',epoch,actor_authorization);
 RETURN jsonb_build_object('schemaVersion','1','status',CASE WHEN pending THEN 'in_progress' ELSE 'live_observation_and_derived_rows_removed' END,'privacyEpoch',next_epoch,'removedContributions',n);
END $$;
CREATE FUNCTION dreamecho_bi_async.report_v1(t text,p text,r text,epoch bigint,actor_authorization bigint,subject_until timestamptz,purpose_name text,from_day date,to_day date)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE rows_count integer;rows_json jsonb;last_seq bigint;processed_at timestamptz;oldest timestamptz;issued timestamptz=clock_timestamp();expiry timestamptz;grant_until timestamptz;membership_until timestamptz;proof_until timestamptz;
BEGIN
 IF purpose_name NOT IN('operational_reporting','financial_reporting')OR from_day IS NULL OR to_day IS NULL OR from_day>=to_day OR to_day-from_day>31 THEN RAISE EXCEPTION 'bounded purpose-specific BI period required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_bi_async.gate_v1(t,p,r,epoch,actor_authorization,purpose_name);
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.bi.async.v1',t,r)::text,0));
 IF EXISTS(SELECT 1 FROM dreamecho_bi_async.owner_lifecycle_v1 z WHERE(z.tenant_id,z.region,z.active)=(t,r,false)AND EXISTS(SELECT 1 FROM dreamecho_bi_async.contribution_v1 c WHERE(c.tenant_id,c.region,c.principal_id)=(z.tenant_id,z.region,z.principal_id)AND CASE WHEN purpose_name='financial_reporting'THEN c.source_kind IN('provider_cost','retail_receipt','wallet_change')ELSE c.source_kind IN('observation','interaction')END))THEN RAISE EXCEPTION 'BI owner erasure in progress' USING ERRCODE='42501';END IF;
 SELECT valid_until INTO grant_until FROM dreamecho_bi_async.grants_v1 WHERE(tenant_id,region,principal_id,purpose,service_login)=(t,r,p,purpose_name,session_user)AND revoked_at IS NULL AND valid_until>clock_timestamp();
 SELECT max(m.valid_until)INTO membership_until FROM dreamecho_identity.memberships m JOIN dreamecho_identity.session_controls c USING(tenant_id,principal_id,region)WHERE(m.tenant_id,m.principal_id,m.region,m.role_name,c.session_epoch,c.authorization_version,c.active)=(t,p,r,'OPERATOR',epoch,actor_authorization,true)AND m.authorization_version=c.authorization_version;
 SELECT a.proof_expires_at INTO proof_until FROM dreamecho_operations.authority_continuity a WHERE(a.tenant_id,a.principal_id,a.region)=(t,p,r)ORDER BY generation DESC LIMIT 1;
 IF subject_until IS NULL OR membership_until IS NULL OR proof_until IS NULL THEN RAISE EXCEPTION 'current finite BI lease required' USING ERRCODE='42501';END IF;
 expiry=least(issued+interval '15 seconds',grant_until,subject_until,membership_until,proof_until);IF expiry<=clock_timestamp() THEN RAISE EXCEPTION 'current BI grant required' USING ERRCODE='42501';END IF;
 WITH source AS MATERIALIZED(SELECT bucket,source_kind,dimension,currency,basis,observed,amount FROM dreamecho_bi_async.buckets_v1 WHERE(tenant_id,region)=(t,r)AND bucket>=from_day AND bucket<to_day AND CASE WHEN purpose_name='financial_reporting'THEN source_kind IN('provider_cost','retail_receipt','wallet_change')ELSE source_kind IN('observation','interaction')END ORDER BY bucket,source_kind,dimension,currency,basis LIMIT 257)
 SELECT count(*),coalesce(jsonb_agg(jsonb_build_object('day',bucket,'source',source_kind,'dimension',dimension,'currency',nullif(currency,''),'basis',nullif(basis,''),'observed',observed,'amount',amount::text)ORDER BY bucket,source_kind,dimension,currency,basis),'[]'::jsonb)INTO rows_count,rows_json FROM source;
 IF EXISTS(SELECT 1 FROM dreamecho_bi_async.buckets_v1 WHERE(tenant_id,region)=(t,r)AND bucket>=from_day AND bucket<to_day AND observed>9007199254740991) THEN RAISE EXCEPTION 'BI safe count exceeded' USING ERRCODE='54000';END IF;
 IF rows_count>256 THEN RAISE EXCEPTION 'BI result budget exceeded' USING ERRCODE='54000';END IF;
 SELECT w.last_seq,w.last_processed_at INTO last_seq,processed_at FROM dreamecho_bi_async.watermarks_v1 w WHERE(w.tenant_id,w.region,w.purpose)=(t,r,purpose_name);
 SELECT min(enqueued_at)INTO oldest FROM dreamecho_bi_async.outbox_v1 WHERE(tenant_id,region)=(t,r)AND CASE WHEN purpose_name='financial_reporting'THEN source_kind IN('provider_cost','retail_receipt','wallet_change')ELSE source_kind IN('observation','interaction')END;
 PERFORM dreamecho_bi_async.gate_v1(t,p,r,epoch,actor_authorization,purpose_name);
 IF expiry<=clock_timestamp()THEN RAISE EXCEPTION 'BI grant expired during read' USING ERRCODE='42501';END IF;
 RETURN jsonb_build_object('schemaVersion','1','purpose',purpose_name,'fromDay',from_day,'toDay',to_day,'coverage','live_only','eventTimeWatermark','NOT_MEASURED','lastProcessedSequence',NULL,'lastProcessedAt',processed_at,'oldestCommittedQueuedAt',oldest,'lag',CASE WHEN oldest IS NULL THEN 'NOT_MEASURED' ELSE 'pending_observed' END,'issuedAt',issued,'expiresAt',expiry,'rows',rows_json);
END $$;
CREATE FUNCTION dreamecho_bi_async.registry_guard_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()OR NOT dreamecho_operations.author_execution_login_safe(NEW.service_login,false)THEN RAISE EXCEPTION 'independent BI purpose registration required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'AND ((to_jsonb(NEW)-'revoked_at')IS DISTINCT FROM(to_jsonb(OLD)-'revoked_at')OR OLD.revoked_at IS NOT NULL OR NEW.revoked_at IS NULL)THEN RAISE EXCEPTION 'BI purpose grant cannot be reactivated' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER bi_async_registry_guard_v1 BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_bi_async.grants_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_bi_async.registry_guard_v1();
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA dreamecho_bi_async FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_bi_async.process_v1(text,text,text,bigint,bigint,integer)TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_bi_async.erase_owner_v1(text,text,text,bigint,bigint)TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_bi_async.report_v1(text,text,text,bigint,bigint,timestamptz,text,date,date)TO dreamecho_core;
RESET ROLE;
