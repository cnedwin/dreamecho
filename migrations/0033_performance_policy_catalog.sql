-- S1 policy persistence only. Core supplies fully validated RFC8785/JCS bytes.
-- PostgreSQL verifies valid object JSON, UTF8 byte budget, raw byte SHA and the
-- fixed canonical metadata/fingerprint envelopes below. jsonb::text is NOT JCS
-- and is never used as a policy content hash or request fingerprint.
SET ROLE dreamecho_migration_owner;

CREATE FUNCTION dreamecho_operations.performance_policy_entity_tag(i text,n bigint,h text)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT '"dreamecho-performance-policy-'||encode(sha256(convert_to('{"contentHash":'||to_json(h)::text||',"policyId":'||to_json(i)::text||',"revision":'||n::text||'}','UTF8')),'hex')||'"';
$$;
CREATE FUNCTION dreamecho_operations.performance_policy_fingerprint(k text,i text,t text,b text)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT 'sha256:'||encode(sha256(convert_to(CASE
  WHEN k='performance_policy.create' THEN '{"kind":"dreamecho.operations.performance_policy.create.v1","request":{"definition":'||b||'}}'
  WHEN k='performance_policy.update' THEN '{"ifMatch":'||to_json(t)::text||',"kind":"dreamecho.operations.performance_policy.update.v1","policyId":'||to_json(i)::text||',"request":{"definition":'||b||'}}'
  ELSE NULL END,'UTF8')),'hex');
$$;

CREATE FUNCTION dreamecho_operations.performance_policy_operator(t text,r text)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT t=nullif(current_setting('dreamecho.tenant_id',true),'') AND r=nullif(current_setting('dreamecho.region',true),'')
 AND EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c
 JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)
 WHERE c.tenant_id=t AND c.region=r AND c.principal_id=nullif(current_setting('dreamecho.principal_id',true),'')
 AND c.active AND m.role_name='OPERATOR' AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp());
$$;
CREATE FUNCTION dreamecho_operations.lock_performance_policy_operator(t text,r text,e bigint DEFAULT NULL,v bigint DEFAULT NULL)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_identity.session_controls%ROWTYPE;
BEGIN
 IF t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'') OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'') THEN
  RAISE EXCEPTION 'Current tenant/region policy authority required' USING ERRCODE='42501';
 END IF;
 SELECT * INTO c FROM dreamecho_identity.session_controls
 WHERE tenant_id=t AND principal_id=nullif(current_setting('dreamecho.principal_id',true),'') AND region=r FOR SHARE;
 IF NOT FOUND OR NOT c.active OR (e IS NOT NULL AND c.session_epoch<>e) OR (v IS NOT NULL AND c.authorization_version<>v) THEN
  RAISE EXCEPTION 'Current active policy session required' USING ERRCODE='42501';
 END IF;
 PERFORM 1 FROM dreamecho_identity.memberships WHERE tenant_id=t AND principal_id=c.principal_id AND region=r
 AND role_name='OPERATOR' AND authorization_version=c.authorization_version AND valid_until>clock_timestamp()
 ORDER BY membership_id LIMIT 1 FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Current unexpired OPERATOR membership required' USING ERRCODE='42501'; END IF;
 -- This is only a lock namespace, not canonical policy identity or a JCS hash.
 PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.performance.policy.catalog.v1',t,r)::text,0));
END $$;

CREATE TABLE dreamecho_operations.performance_policy_bodies (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 content_hash dreamecho_identity.digest NOT NULL,
 definition_json text NOT NULL,
 PRIMARY KEY(tenant_id,region,content_hash),
 CHECK(octet_length(definition_json)<=262144 AND jsonb_typeof(definition_json::jsonb)='object'
 AND content_hash='sha256:'||encode(sha256(convert_to(definition_json,'UTF8')),'hex'))
);
CREATE TABLE dreamecho_operations.performance_policy_revisions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 policy_id dreamecho_identity.opaque_id NOT NULL CHECK(policy_id ~ '^de_policy_[0-9a-hjkmnp-tv-z]{26}$'),
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 content_hash dreamecho_identity.digest NOT NULL,
 etag text NOT NULL,
 published_by dreamecho_identity.opaque_id NOT NULL,
 published_at timestamptz NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE CHECK(operation_id ~ '^de_operation_[0-9a-hjkmnp-tv-z]{26}$'),
 operation_kind text NOT NULL CHECK(operation_kind IN ('performance_policy.create','performance_policy.update')),
 PRIMARY KEY(tenant_id,region,policy_id,revision),
 UNIQUE(tenant_id,region,policy_id,revision,operation_id),
 UNIQUE(tenant_id,region,policy_id,revision,operation_id,operation_kind,published_by,published_at),
 CHECK(etag=dreamecho_operations.performance_policy_entity_tag(policy_id,revision,content_hash)),
 CHECK((revision=1 AND operation_kind='performance_policy.create') OR (revision>1 AND operation_kind='performance_policy.update')),
 FOREIGN KEY(tenant_id,published_by,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,region,content_hash) REFERENCES dreamecho_operations.performance_policy_bodies(tenant_id,region,content_hash)
);
CREATE TABLE dreamecho_operations.performance_policy_heads (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 policy_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 operation_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,region),
 FOREIGN KEY(tenant_id,region,policy_id,revision,operation_id) REFERENCES dreamecho_operations.performance_policy_revisions(tenant_id,region,policy_id,revision,operation_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE dreamecho_operations.performance_policy_commands (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 principal_id dreamecho_identity.opaque_id NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE,
 operation_kind text NOT NULL CHECK(operation_kind IN ('performance_policy.create','performance_policy.update')),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 policy_id dreamecho_identity.opaque_id NOT NULL,
 previous_revision dreamecho_identity.safe_counter,
 previous_etag text,
 revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL,
 accepted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(accepted_authorization_version>0),
 published_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,region,operation_id),
 UNIQUE(tenant_id,region,principal_id,idempotency_key),
 CHECK((operation_kind='performance_policy.create' AND revision=1 AND previous_revision IS NULL AND previous_etag IS NULL)
 OR (operation_kind='performance_policy.update' AND previous_revision IS NOT NULL AND previous_revision>0 AND revision=previous_revision+1 AND previous_etag IS NOT NULL)),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,region,policy_id,previous_revision) REFERENCES dreamecho_operations.performance_policy_revisions(tenant_id,region,policy_id,revision),
 FOREIGN KEY(tenant_id,region,policy_id,revision,operation_id,operation_kind,principal_id,published_at)
 REFERENCES dreamecho_operations.performance_policy_revisions(tenant_id,region,policy_id,revision,operation_id,operation_kind,published_by,published_at) DEFERRABLE INITIALLY DEFERRED
);

CREATE FUNCTION dreamecho_operations.guard_performance_policy_body()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Published policy bodies are immutable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_operations.lock_performance_policy_operator(NEW.tenant_id,NEW.region);
 RETURN NEW;
END $$;
CREATE TRIGGER performance_policy_body_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.performance_policy_bodies
FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_performance_policy_body();

CREATE FUNCTION dreamecho_operations.guard_performance_policy_revision()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE h dreamecho_operations.performance_policy_heads%ROWTYPE;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Published policy revisions are immutable' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_operations.lock_performance_policy_operator(NEW.tenant_id,NEW.region);
 IF NEW.published_by IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'') THEN
  RAISE EXCEPTION 'Publisher must be current OPERATOR' USING ERRCODE='42501';
 END IF;
 SELECT * INTO h FROM dreamecho_operations.performance_policy_heads WHERE tenant_id=NEW.tenant_id AND region=NEW.region FOR UPDATE;
 IF NEW.revision=1 THEN
  IF FOUND THEN RAISE EXCEPTION 'Tenant region already has a policy' USING ERRCODE='23514'; END IF;
 ELSIF NOT FOUND OR h.policy_id<>NEW.policy_id OR NEW.revision<>h.revision+1 THEN
  RAISE EXCEPTION 'Policy revision requires the exact locked predecessor' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_policy_revision_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.performance_policy_revisions
FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_performance_policy_revision();

CREATE FUNCTION dreamecho_operations.guard_performance_policy_head()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Policy head cannot be removed' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_operations.lock_performance_policy_operator(NEW.tenant_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.revision<>1 THEN RAISE EXCEPTION 'Policy head starts at one' USING ERRCODE='23514'; END IF;
 ELSIF (NEW.tenant_id,NEW.region,NEW.policy_id) IS DISTINCT FROM (OLD.tenant_id,OLD.region,OLD.policy_id)
 OR NEW.revision<>OLD.revision+1 OR NEW.operation_id=OLD.operation_id THEN
  RAISE EXCEPTION 'Policy head advances one immutable identity' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_policy_head_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.performance_policy_heads
FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_performance_policy_head();

CREATE FUNCTION dreamecho_operations.guard_performance_policy_command()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Original policy commands are immutable' USING ERRCODE='23514'; END IF;
 IF NEW.principal_id IS DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'') THEN
  RAISE EXCEPTION 'Original policy operator mismatch' USING ERRCODE='42501';
 END IF;
 PERFORM dreamecho_operations.lock_performance_policy_operator(NEW.tenant_id,NEW.region,NEW.accepted_session_epoch,NEW.accepted_authorization_version);
 RETURN NEW;
END $$;
CREATE TRIGGER performance_policy_command_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_operations.performance_policy_commands
FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.guard_performance_policy_command();

CREATE FUNCTION dreamecho_operations.close_performance_policy_revision()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_operations.performance_policy_commands%ROWTYPE; b text; p text;
BEGIN
 SELECT * INTO c FROM dreamecho_operations.performance_policy_commands WHERE tenant_id=NEW.tenant_id AND region=NEW.region
 AND policy_id=NEW.policy_id AND revision=NEW.revision AND operation_id=NEW.operation_id AND principal_id=NEW.published_by
 AND operation_kind=NEW.operation_kind AND published_at=NEW.published_at;
 IF NOT FOUND OR NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_policy_heads WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND policy_id=NEW.policy_id AND revision>=NEW.revision) THEN
  RAISE EXCEPTION 'Policy revision requires exact original command and published head' USING ERRCODE='23514';
 END IF;
 PERFORM dreamecho_operations.lock_performance_policy_operator(c.tenant_id,c.region,c.accepted_session_epoch,c.accepted_authorization_version);
 SELECT definition_json INTO b FROM dreamecho_operations.performance_policy_bodies WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND content_hash=NEW.content_hash;
 IF NEW.revision>1 THEN
  SELECT etag INTO p FROM dreamecho_operations.performance_policy_revisions WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND policy_id=NEW.policy_id AND revision=NEW.revision-1;
 END IF;
 IF b IS NULL OR c.previous_etag IS DISTINCT FROM p OR c.request_fingerprint IS DISTINCT FROM dreamecho_operations.performance_policy_fingerprint(c.operation_kind,NEW.policy_id,p,b) THEN
  RAISE EXCEPTION 'Policy command requires exact canonical request and predecessor tag' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_policy_revision_closed AFTER INSERT ON dreamecho_operations.performance_policy_revisions
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_performance_policy_revision();
CREATE FUNCTION dreamecho_operations.close_performance_policy_body()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_policy_revisions WHERE tenant_id=NEW.tenant_id AND region=NEW.region AND content_hash=NEW.content_hash) THEN
  RAISE EXCEPTION 'Policy body requires immutable published revision' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_policy_body_closed AFTER INSERT ON dreamecho_operations.performance_policy_bodies
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_performance_policy_body();
CREATE FUNCTION dreamecho_operations.close_performance_policy_head()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_operations.performance_policy_heads h WHERE h.tenant_id=NEW.tenant_id AND h.region=NEW.region
 AND h.revision=(SELECT max(r.revision) FROM dreamecho_operations.performance_policy_revisions r WHERE r.tenant_id=h.tenant_id AND r.region=h.region AND r.policy_id=h.policy_id)) THEN
  RAISE EXCEPTION 'Policy head must be exact latest published revision' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_policy_head_closed AFTER INSERT OR UPDATE ON dreamecho_operations.performance_policy_heads
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.close_performance_policy_head();

DO $policy_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['bodies','revisions','heads','commands'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_operations.%I ENABLE ROW LEVEL SECURITY','performance_policy_'||n);
  EXECUTE format('ALTER TABLE dreamecho_operations.%I FORCE ROW LEVEL SECURITY','performance_policy_'||n);
  IF n='commands' THEN
   EXECUTE format('CREATE POLICY policy_read ON dreamecho_operations.%I FOR SELECT TO dreamecho_core USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''') AND region=nullif(current_setting(''dreamecho.region'',true),'''') AND principal_id=nullif(current_setting(''dreamecho.principal_id'',true),'''') AND dreamecho_operations.performance_policy_operator(tenant_id,region))','performance_policy_'||n);
  ELSE
   EXECUTE format('CREATE POLICY policy_read ON dreamecho_operations.%I FOR SELECT TO dreamecho_core USING(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''') AND region=nullif(current_setting(''dreamecho.region'',true),''''))','performance_policy_'||n);
  END IF;
  EXECUTE format('CREATE POLICY policy_insert ON dreamecho_operations.%I FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.performance_policy_operator(tenant_id,region))','performance_policy_'||n);
  EXECUTE format('REVOKE ALL ON dreamecho_operations.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery','performance_policy_'||n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_operations.%I TO dreamecho_core','performance_policy_'||n);
 END LOOP;
END $policy_rls$;
CREATE POLICY policy_head_update ON dreamecho_operations.performance_policy_heads FOR UPDATE TO dreamecho_core
USING(dreamecho_operations.performance_policy_operator(tenant_id,region)) WITH CHECK(dreamecho_operations.performance_policy_operator(tenant_id,region));
GRANT UPDATE(revision,operation_id) ON dreamecho_operations.performance_policy_heads TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_operations.performance_policy_entity_tag(text,bigint,text),dreamecho_operations.performance_policy_fingerprint(text,text,text,text),dreamecho_operations.performance_policy_operator(text,text),dreamecho_operations.lock_performance_policy_operator(text,text,bigint,bigint),dreamecho_operations.guard_performance_policy_body(),dreamecho_operations.guard_performance_policy_revision(),dreamecho_operations.guard_performance_policy_head(),dreamecho_operations.guard_performance_policy_command(),dreamecho_operations.close_performance_policy_revision(),dreamecho_operations.close_performance_policy_body(),dreamecho_operations.close_performance_policy_head() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_operations.performance_policy_entity_tag(text,bigint,text),dreamecho_operations.performance_policy_fingerprint(text,text,text,text),dreamecho_operations.performance_policy_operator(text,text),dreamecho_operations.lock_performance_policy_operator(text,text,bigint,bigint) TO dreamecho_core;
RESET ROLE;
