-- D0 quotes only. Core owns full closed-schema/JCS/projection admission.
-- SQL checks exact raw hashes, fixed envelopes, real actor/source identity and
-- atomic quote/original closure. No funding, quota counter or provider writer.
SET ROLE dreamecho_migration_owner;

CREATE FUNCTION dreamecho_commerce.performance_quote_actor_allowed(t text,p text,r text,k text,e bigint DEFAULT NULL,v bigint DEFAULT NULL)
RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT k IN ('PLAYER','AUTHOR')
 AND t IS NOT DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')
 AND p IS NOT DISTINCT FROM nullif(current_setting('dreamecho.principal_id',true),'')
 AND r IS NOT DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')
 AND EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c
 JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)
 WHERE c.tenant_id=t AND c.principal_id=p AND c.region=r AND c.active
 AND (e IS NULL OR c.session_epoch=e) AND (v IS NULL OR c.authorization_version=v)
 AND m.role_name=k AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp());
$$;
CREATE FUNCTION dreamecho_commerce.require_performance_quote_actor(t text,p text,r text,k text,e bigint,v bigint)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_commerce.performance_quote_actor_allowed(t,p,r,k,e,v) IS NOT TRUE THEN
  RAISE EXCEPTION 'Actual current quote read actor required' USING ERRCODE='42501';
 END IF;
END $$;
CREATE FUNCTION dreamecho_commerce.lock_performance_quote_identity(t text,p text,r text,k text,e bigint,v bigint)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_identity.session_controls%ROWTYPE; m dreamecho_identity.memberships%ROWTYPE; a dreamecho_operations.authority_continuity%ROWTYPE;
BEGIN
 IF dreamecho_commerce.performance_quote_actor_allowed(t,p,r,k,e,v) IS NOT TRUE THEN
  RAISE EXCEPTION 'Current actual quote actor required' USING ERRCODE='42501';
 END IF;
 SELECT * INTO c FROM dreamecho_identity.session_controls WHERE tenant_id=t AND principal_id=p AND region=r FOR SHARE;
 SELECT * INTO m FROM dreamecho_identity.memberships WHERE tenant_id=t AND principal_id=p AND region=r
 AND role_name=k AND authorization_version=c.authorization_version ORDER BY valid_until DESC,membership_id LIMIT 1 FOR SHARE;
 SELECT * INTO a FROM dreamecho_operations.authority_continuity WHERE tenant_id=t AND principal_id=p AND region=r ORDER BY generation DESC LIMIT 1 FOR SHARE;
 IF c.active IS NOT TRUE OR c.session_epoch IS DISTINCT FROM e OR c.authorization_version IS DISTINCT FROM v
 OR m.membership_id IS NULL OR m.valid_until<=clock_timestamp() OR a.generation IS NULL
 OR a.ready IS NOT TRUE OR a.old_writer_fenced IS NOT TRUE OR a.proof_expires_at IS NULL OR a.proof_expires_at<=clock_timestamp() THEN
  RAISE EXCEPTION 'Current quote session role and writer continuity required' USING ERRCODE='42501';
 END IF;
END $$;
CREATE FUNCTION dreamecho_commerce.check_performance_quote_context(k text,n text,u text,i text,b text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF n IS NULL OR n NOT IN ('quote_create','quote_original','account_view') OR k IS NULL OR k NOT IN ('PLAYER','AUTHOR')
 OR nullif(i,'') IS DISTINCT FROM nullif(current_setting('dreamecho.instance_id',true),'')
 OR nullif(b,'') IS DISTINCT FROM nullif(current_setting('dreamecho.branch_id',true),'')
 OR (nullif(i,'') IS NULL)<>(nullif(b,'') IS NULL) THEN
  RAISE EXCEPTION 'Actual complete quote context required' USING ERRCODE='42501';
 END IF;
 IF (k='AUTHOR' AND nullif(i,'') IS NOT NULL)
 OR (n='quote_create' AND NOT((k='AUTHOR' AND u='account_generation' AND nullif(i,'') IS NULL)
 OR (k='PLAYER' AND u IN ('world_turn','world_derivative') AND nullif(i,'') IS NOT NULL)))
 OR (n='account_view' AND (k<>'AUTHOR' OR nullif(i,'') IS NOT NULL)) THEN
  RAISE EXCEPTION 'Purpose and authenticated quote role differ' USING ERRCODE='42501';
 END IF;
END $$;
CREATE FUNCTION dreamecho_commerce.lock_performance_quote_source(t text,p text,r text,k text,e bigint,v bigint,n text,u text,i text,b text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_commerce.check_performance_quote_context(k,n,u,i,b);
 IF n='quote_original' THEN RAISE EXCEPTION 'Original lookup never takes fresh source locks' USING ERRCODE='42501'; END IF;
 PERFORM dreamecho_commerce.lock_performance_quote_identity(t,p,r,k,e,v);
 -- EXACT existing 0033 and 0034 namespaces. Never clear real world context.
 PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.performance.policy.catalog.v1',t,r)::text,0));
 PERFORM 1 FROM dreamecho_operations.performance_policy_heads WHERE tenant_id=t AND region=r FOR SHARE;
 PERFORM pg_advisory_xact_lock_shared(hashtextextended('dreamecho.performance.account.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
 PERFORM 1 FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=t AND principal_id=p AND region=r FOR SHARE;
END $$;

-- New actual AUTHOR self-read is internal SELECT only. Old PLAYER/OPERATOR HTTP
-- routes and validators, and all entitlement/preference write policies, stay put.
DO $author_reads$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['performance_account_controls','performance_entitlement_events','performance_preference_revisions'] LOOP
  EXECUTE format('CREATE POLICY quote_author_self_read ON dreamecho_commerce.%I FOR SELECT TO dreamecho_core USING(dreamecho_commerce.performance_quote_actor_allowed(tenant_id,principal_id,region,''AUTHOR''))',n);
 END LOOP;
END $author_reads$;

CREATE TABLE dreamecho_commerce.performance_quota_buckets (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),logical_quota_key text NOT NULL CHECK(logical_quota_key ~ '^[a-z][a-z0-9_]{0,63}$'),
 calendar_kind text NOT NULL CHECK(calendar_kind IN ('day','month')),window_start date NOT NULL,window_end date NOT NULL,
 hard_used dreamecho_identity.safe_counter NOT NULL DEFAULT 0,hard_reserved dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 free_used dreamecho_identity.safe_counter NOT NULL DEFAULT 0,free_reserved dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 PRIMARY KEY(tenant_id,principal_id,region,logical_quota_key,calendar_kind,window_start),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 CHECK(isfinite(window_start) AND isfinite(window_end) AND window_start>=date '0001-01-01' AND window_end<=date '9999-12-31'),
 CHECK(CASE WHEN calendar_kind='day' THEN window_end=window_start+1 ELSE extract(day FROM window_start)=1 AND window_end=(window_start+interval '1 month')::date END)
);
ALTER TABLE dreamecho_commerce.performance_quota_buckets ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_commerce.performance_quota_buckets FORCE ROW LEVEL SECURITY;
CREATE POLICY quote_quota_self_read ON dreamecho_commerce.performance_quota_buckets FOR SELECT TO dreamecho_core
 USING(dreamecho_commerce.performance_quote_actor_allowed(tenant_id,principal_id,region,'PLAYER') OR dreamecho_commerce.performance_quote_actor_allowed(tenant_id,principal_id,region,'AUTHOR'));
REVOKE ALL ON dreamecho_commerce.performance_quota_buckets FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery,dreamecho_core;
GRANT SELECT ON dreamecho_commerce.performance_quota_buckets TO dreamecho_core;

CREATE FUNCTION dreamecho_commerce.performance_quote_fingerprint(k text,b text)
RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
 SELECT dreamecho_commerce.performance_account_raw_hash('{"kind":'||to_json(CASE k WHEN 'performance_quote.create' THEN 'dreamecho.commerce.performance_quote.create.v1' WHEN 'authoring_performance_quote.create' THEN 'dreamecho.commerce.authoring_performance_quote.create.v1' END)::text||',"request":'||b||'}');
$$;
CREATE FUNCTION dreamecho_commerce.performance_quote_etag(q text,h text,i text,e text)
RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
 SELECT '"dreamecho-performance-quote-'||substr(dreamecho_commerce.performance_account_raw_hash('{"contentHash":'||to_json(h)::text||',"expiresAt":'||to_json(e)::text||',"issuedAt":'||to_json(i)::text||',"quoteId":'||to_json(q)::text||'}'),8)||'"';
$$;
-- The selected candidate has a fixed nine-field rule shape, ASCII identifiers,
-- and safe integer/null limits. Construct its sorted JCS object explicitly;
-- jsonb::text is never a canonical hashing input.
CREATE FUNCTION dreamecho_commerce.performance_quote_free_basis_hash(b jsonb)
RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
 SELECT CASE WHEN b='null'::jsonb THEN NULL ELSE dreamecho_commerce.performance_account_raw_hash(
 '{"grantOperationId":'||to_json(b->>'grantOperationId')::text||',"periodId":'||to_json(b->>'periodId')::text||',"rule":{'
 ||'"capability":'||to_json(b->'rule'->>'capability')::text
 ||',"dailyFreeLimit":'||coalesce((b->'rule'->>'dailyFreeLimit')::bigint::text,'null')
 ||',"dailyHardLimit":'||coalesce((b->'rule'->>'dailyHardLimit')::bigint::text,'null')
 ||',"key":'||to_json(b->'rule'->>'key')::text
 ||',"modeKey":'||coalesce(to_json(b->'rule'->>'modeKey')::text,'null')
 ||',"monthlyFreeLimit":'||coalesce((b->'rule'->>'monthlyFreeLimit')::bigint::text,'null')
 ||',"monthlyHardLimit":'||coalesce((b->'rule'->>'monthlyHardLimit')::bigint::text,'null')
 ||',"offerKey":'||coalesce(to_json(b->'rule'->>'offerKey')::text,'null')
 ||',"scope":'||to_json(b->'rule'->>'scope')::text||'}}') END;
$$;

CREATE TABLE dreamecho_commerce.performance_retail_quotes (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL CHECK(length(region) BETWEEN 1 AND 64),
 quote_id dreamecho_identity.opaque_id NOT NULL CHECK(quote_id ~ '^de_perfquote_[0-9a-hjkmnp-tv-z]{26}$'),
 operation_id dreamecho_identity.opaque_id NOT NULL UNIQUE CHECK(operation_id ~ '^de_operation_[0-9a-hjkmnp-tv-z]{26}$'),
 required_role text NOT NULL CHECK(required_role IN ('PLAYER','AUTHOR')),purpose_kind text NOT NULL CHECK(purpose_kind IN ('world_turn','world_derivative','account_generation')),
 instance_id dreamecho_identity.opaque_id,branch_id dreamecho_identity.opaque_id,owner_scope_hash dreamecho_identity.digest NOT NULL,
 source_policy_id dreamecho_identity.opaque_id NOT NULL,source_policy_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_policy_revision>0),source_policy_hash dreamecho_identity.digest NOT NULL,source_policy_etag text NOT NULL,
 entitlement_revision dreamecho_identity.safe_counter NOT NULL,preference_revision dreamecho_identity.safe_counter NOT NULL,preference_tag text NOT NULL,catalog_tag text NOT NULL,
 accepted_session_epoch dreamecho_identity.safe_counter NOT NULL,accepted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(accepted_authorization_version>0),
 terms_json text NOT NULL,terms_hash dreamecho_identity.digest NOT NULL,private_json text NOT NULL,private_hash dreamecho_identity.digest NOT NULL,
 issued_at_text text NOT NULL,expires_at_text text NOT NULL,
 issued_at_ns numeric GENERATED ALWAYS AS(dreamecho_commerce.performance_account_timestamp_ns(issued_at_text)) STORED,
 expires_at_ns numeric GENERATED ALWAYS AS(dreamecho_commerce.performance_account_timestamp_ns(expires_at_text)) STORED,
 etag text NOT NULL,allow_development_fixture_benefits boolean NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,quote_id),UNIQUE(tenant_id,principal_id,region,quote_id,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,region,source_policy_id,source_policy_revision) REFERENCES dreamecho_operations.performance_policy_revisions(tenant_id,region,policy_id,revision),
 CHECK(owner_scope_hash=dreamecho_commerce.performance_owner_scope_hash(tenant_id,principal_id,region)),
 CHECK(source_policy_etag=dreamecho_operations.performance_policy_entity_tag(source_policy_id,source_policy_revision,source_policy_hash)),
 CHECK((required_role='AUTHOR' AND purpose_kind='account_generation' AND instance_id IS NULL AND branch_id IS NULL) OR (required_role='PLAYER' AND purpose_kind IN ('world_turn','world_derivative') AND instance_id IS NOT NULL AND branch_id IS NOT NULL)),
 CHECK(octet_length(terms_json) BETWEEN 2 AND 65536 AND jsonb_typeof(terms_json::jsonb)='object' AND terms_hash=dreamecho_commerce.performance_account_raw_hash(terms_json)),
 CHECK(octet_length(private_json) BETWEEN 2 AND 262144 AND jsonb_typeof(private_json::jsonb)='object' AND private_hash=dreamecho_commerce.performance_account_raw_hash(private_json)),
 CHECK(expires_at_ns>issued_at_ns AND expires_at_ns<=issued_at_ns+120000000000),
 CHECK(etag=dreamecho_commerce.performance_quote_etag(quote_id,terms_hash,issued_at_text,expires_at_text))
);
CREATE INDEX performance_quote_live_owner ON dreamecho_commerce.performance_retail_quotes(tenant_id,principal_id,region,expires_at_ns);
CREATE TABLE dreamecho_commerce.performance_retail_quote_commands (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_[0-9a-hjkmnp-tv-z]{26}$'),
 operation_family text NOT NULL DEFAULT 'performance_retail_quote' CHECK(operation_family='performance_retail_quote'),
 operation_type text NOT NULL CHECK(operation_type IN ('performance_quote.create','authoring_performance_quote.create')),
 target_id text NOT NULL,idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 quote_id dreamecho_identity.opaque_id NOT NULL,request_json text NOT NULL,response_json text NOT NULL,response_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),CONSTRAINT performance_quote_original_key UNIQUE(tenant_id,principal_id,region,operation_family,idempotency_key),
 UNIQUE(tenant_id,principal_id,region,quote_id),
 CHECK((operation_type='performance_quote.create' AND target_id='performance-quotes') OR (operation_type='authoring_performance_quote.create' AND target_id='authoring-performance-quotes')),
 CHECK(octet_length(request_json) BETWEEN 2 AND 16384 AND jsonb_typeof(request_json::jsonb)='object' AND request_fingerprint=dreamecho_commerce.performance_quote_fingerprint(operation_type,request_json)),
 CHECK(octet_length(response_json) BETWEEN 2 AND 65536 AND jsonb_typeof(response_json::jsonb)='object' AND response_hash=dreamecho_commerce.performance_account_raw_hash(response_json)),
 FOREIGN KEY(tenant_id,principal_id,region,quote_id,operation_id) REFERENCES dreamecho_commerce.performance_retail_quotes(tenant_id,principal_id,region,quote_id,operation_id) DEFERRABLE INITIALLY DEFERRED
);
ALTER TABLE dreamecho_commerce.performance_retail_quotes ADD FOREIGN KEY(tenant_id,principal_id,region,operation_id)
 REFERENCES dreamecho_commerce.performance_retail_quote_commands(tenant_id,principal_id,region,operation_id) DEFERRABLE INITIALLY DEFERRED;

CREATE FUNCTION dreamecho_commerce.lock_performance_quote_owner(t text,p text,r text,k text,e bigint,v bigint,u text,i text,b text)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_commerce.check_performance_quote_context(k,'quote_create',u,i,b);
 IF dreamecho_commerce.performance_quote_actor_allowed(t,p,r,k,e,v) IS NOT TRUE THEN RAISE EXCEPTION 'Current quote owner required' USING ERRCODE='42501'; END IF;
 -- Caller already holds actual purpose controls. A direct SQL create follows
 -- the same governance->Branch prefix, never funding G or synthetic world IDs.
 IF k='PLAYER' THEN
  PERFORM 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b FOR SHARE;
  PERFORM 1 FROM dreamecho_world.branches WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'Real quote branch required' USING ERRCODE='42501'; END IF;
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.quote.owner.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r),0));
END $$;

CREATE FUNCTION dreamecho_commerce.performance_quote_source_rows(t text,p text,r text,k text,i text,b text,task jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE u jsonb; ed jsonb; found_revision bigint; found_hash text; available text;
BEGIN
 u:=task->'purpose';
 IF task->'quantity' IS DISTINCT FROM to_jsonb(1) OR jsonb_typeof(u) IS DISTINCT FROM 'object'
 OR task->'parameters'->>'kind' IN ('speech','voice_clone') OR u->>'kind'='world_derivative' THEN
  RAISE EXCEPTION 'Purpose voice cue or derivative validator unavailable' USING ERRCODE='0A000';
 END IF;
 IF k='PLAYER' THEN
  IF u->>'kind' IS DISTINCT FROM 'world_turn' OR u->>'branchId' IS DISTINCT FROM b
  OR task->'selection'->>'capability' IS DISTINCT FROM 'chat_text'
  OR task->'parameters'->>'kind' IS DISTINCT FROM 'text' THEN
   RAISE EXCEPTION 'Actual PLAYER world text purpose required' USING ERRCODE='23514';
  END IF;
  PERFORM 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b FOR SHARE;
  SELECT revision INTO found_revision FROM dreamecho_world.branches WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b AND active_turn_id IS NULL FOR UPDATE;
  IF NOT FOUND OR (u->>'expectedWorldRevision')::bigint IS DISTINCT FROM found_revision THEN
   RAISE EXCEPTION 'Current actual branch revision and free control required' USING ERRCODE='23514';
  END IF;
 ELSE
  IF u->>'kind' IS DISTINCT FROM 'account_generation' OR (task->'selection'->>'capability' IN ('ugc_text','ugc_tags','ugc_image','ugc_video')) IS NOT TRUE
  OR nullif(i,'') IS NOT NULL OR nullif(b,'') IS NOT NULL THEN
   RAISE EXCEPTION 'Actual AUTHOR account purpose required' USING ERRCODE='23514';
  END IF;
  ed:=u->'editor';
  IF jsonb_typeof(ed) IS DISTINCT FROM 'object' OR coalesce(ed->>'editorDraftKey','') !~ '^[A-Za-z0-9_-]{16,128}$'
  OR (ed->>'editGeneration')::numeric IS NULL OR (ed->>'editGeneration')::numeric<0 OR (ed->>'editGeneration')::numeric>9007199254740991
  OR coalesce(ed->>'contentHash','') !~ '^sha256:[0-9a-f]{64}$' THEN
   RAISE EXCEPTION 'Bounded exact editor metadata required' USING ERRCODE='23514';
  END IF;
  IF ed->>'kind'='scratch' THEN
   IF dreamecho_commerce.performance_account_closed(ed,ARRAY['kind','editorDraftKey','editGeneration','contentHash']) IS NOT TRUE THEN
    RAISE EXCEPTION 'Scratch is bounded metadata, not a fake saved source' USING ERRCODE='23514';
   END IF;
  ELSIF ed->>'kind'='character_asset' THEN
   PERFORM dreamecho_content.lock_private_draft_owner(t,p,r);
   SELECT v.revision,v.content_hash,d.body_state INTO found_revision,found_hash,available
   FROM dreamecho_content.character_heads h JOIN dreamecho_content.character_revisions v USING(tenant_id,principal_id,region,character_asset_id,revision,operation_id)
   JOIN dreamecho_content.character_definition_bodies d USING(tenant_id,principal_id,region,content_hash)
   WHERE h.tenant_id=t AND h.principal_id=p AND h.region=r AND h.character_asset_id=ed->>'characterAssetId' AND v.status='active'
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.content_hash=d.content_hash)
   FOR SHARE OF h,d;
   IF NOT FOUND OR found_revision IS DISTINCT FROM (ed->>'revision')::bigint OR found_hash IS DISTINCT FROM ed->>'contentHash' OR available IS DISTINCT FROM 'ACTIVE' THEN
    RAISE EXCEPTION 'Exact current active character source required' USING ERRCODE='23514';
   END IF;
  ELSIF ed->>'kind'='world_draft' THEN
   PERFORM dreamecho_content.lock_private_draft_owner(t,p,r);
   SELECT v.revision,v.content_hash,d.body_state INTO found_revision,found_hash,available
   FROM dreamecho_content.draft_heads h JOIN dreamecho_content.draft_revisions v ON v.tenant_id=h.tenant_id AND v.principal_id=h.principal_id AND v.region=h.region AND v.package_id=h.package_id AND v.draft_id=h.draft_id AND v.revision=h.head_revision AND v.operation_id=h.head_operation_id
    JOIN dreamecho_content.private_definition_bodies d ON d.tenant_id=v.tenant_id AND d.principal_id=v.principal_id AND d.region=v.region AND d.content_hash=v.content_hash
   WHERE h.tenant_id=t AND h.principal_id=p AND h.region=r AND h.package_id=ed->>'packageId'
   AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.content_hash=d.content_hash)
   FOR SHARE OF h,d;
   IF NOT FOUND OR found_revision IS DISTINCT FROM (ed->>'revision')::bigint OR found_hash IS DISTINCT FROM ed->>'contentHash' OR available IS DISTINCT FROM 'ACTIVE' THEN
    RAISE EXCEPTION 'Exact current available world draft required' USING ERRCODE='23514';
   END IF;
  ELSE RAISE EXCEPTION 'Unknown saved editor target' USING ERRCODE='23514'; END IF;
 END IF;
END $$;

CREATE FUNCTION dreamecho_commerce.guard_performance_quote()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE now_ns numeric;
BEGIN
 -- Fresh raw SQL callers acquire the same source prefix before any purpose
 -- Branch/content or quote-owner control. Core reenters its retained guards.
 PERFORM dreamecho_commerce.lock_performance_quote_source(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.required_role,NEW.accepted_session_epoch,NEW.accepted_authorization_version,'quote_create',NEW.purpose_kind,NEW.instance_id,NEW.branch_id);
 PERFORM dreamecho_commerce.performance_quote_source_rows(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.required_role,NEW.instance_id,NEW.branch_id,NEW.terms_json::jsonb->'task');
 PERFORM dreamecho_commerce.lock_performance_quote_owner(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.required_role,NEW.accepted_session_epoch,NEW.accepted_authorization_version,NEW.purpose_kind,NEW.instance_id,NEW.branch_id);
 now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 IF dreamecho_commerce.performance_account_timestamp_ns(NEW.expires_at_text)<=now_ns OR dreamecho_commerce.performance_account_timestamp_ns(NEW.issued_at_text)>now_ns THEN
  RAISE EXCEPTION 'Quote must be live at actual database time' USING ERRCODE='23514';
 END IF;
 IF (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND expires_at_ns>now_ns)>=64 THEN
  RAISE EXCEPTION 'At most64 live quotes per owner' USING ERRCODE='54000';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER performance_quote_guard BEFORE INSERT ON dreamecho_commerce.performance_retail_quotes FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_quote();
CREATE FUNCTION dreamecho_commerce.guard_performance_quote_command()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_commerce.require_performance_quote_actor(NEW.tenant_id,NEW.principal_id,NEW.region,CASE WHEN NEW.operation_type='performance_quote.create' THEN 'PLAYER' ELSE 'AUTHOR' END,NULL,NULL);
 RETURN NEW;
END $$;
CREATE TRIGGER performance_quote_command_guard BEFORE INSERT ON dreamecho_commerce.performance_retail_quote_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_performance_quote_command();

CREATE FUNCTION dreamecho_commerce.performance_quote_rule_applies(v jsonb,s jsonb)
RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 SELECT v->>'capability'=s->>'capability' AND CASE v->>'scope'
 WHEN 'account_capability' THEN true WHEN 'account_mode' THEN v->>'modeKey'=s->>'modeKey'
 WHEN 'account_offer' THEN v->>'offerKey'=s->>'offerKey' ELSE false END;
$$;
CREATE FUNCTION dreamecho_commerce.check_performance_quote_quota(q dreamecho_commerce.performance_retail_quotes,policy jsonb,offer jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE pri jsonb;plan jsonb;us jsonb;terms jsonb;selection jsonb;rule jsonb;src jsonb;g jsonb;wanted jsonb;u jsonb;found_rule jsonb;
 expected jsonb;actual jsonb;free_rule jsonb;free_period text:='';free_op text:='';basis jsonb;
 now_ns numeric;issued_day date;issued_month date;start_day date;end_day date;kind text;key text;n bigint;cnt bigint;
 hu bigint;hr bigint;fu bigint;fr bigint;limit_value bigint;hard_left bigint[]:=ARRAY[NULL,NULL]::bigint[];free_left bigint[]:=ARRAY[NULL,NULL]::bigint[];
 remaining bigint;free_ok boolean:=true;expected_kind text;actual_kind text;amount numeric;
BEGIN
 pri:=q.private_json::jsonb;plan:=pri->'plan';us:=pri->'usage';terms:=q.terms_json::jsonb;selection:=terms->'task'->'selection';now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 IF dreamecho_commerce.performance_account_closed(plan,ARRAY['rules','sources','windows','freeBasis','validUntil','variantCount']) IS NOT TRUE
 OR jsonb_typeof(plan->'rules') IS DISTINCT FROM 'array' OR jsonb_typeof(plan->'sources') IS DISTINCT FROM 'array'
 OR jsonb_typeof(plan->'windows') IS DISTINCT FROM 'array' OR jsonb_typeof(us) IS DISTINCT FROM 'array'
 OR jsonb_array_length(plan->'rules')>4112 OR jsonb_array_length(plan->'sources')<>jsonb_array_length(plan->'rules')
 OR (plan->>'variantCount')::bigint IS NULL OR (plan->>'variantCount')::bigint<jsonb_array_length(plan->'rules') OR (plan->>'variantCount')::bigint>4112
 OR jsonb_array_length(plan->'windows')>512 OR jsonb_array_length(us)<>jsonb_array_length(plan->'windows') THEN
  RAISE EXCEPTION 'Complete bounded quota plan required' USING ERRCODE='23514';
 END IF;
 -- Exact applicable source multiset: explicit current-offer references and
 -- each retained, active, unrevoked, origin-allowed immutable period only.
 WITH expected_rows AS(
  SELECT jsonb_build_object('rule',v,'kind','current_offer','periodId','','grantOperationId','') AS item
  FROM jsonb_array_elements(policy->'quotaPolicies') v
  WHERE offer->'quotaPolicyKeys' ? (v->>'key') AND dreamecho_commerce.performance_quote_rule_applies(v,selection)
  UNION ALL
  SELECT jsonb_build_object('rule',v,'kind','period','periodId',e.grant_period_id,'grantOperationId',e.operation_id)
  FROM dreamecho_commerce.performance_account_controls c
  JOIN dreamecho_commerce.performance_entitlement_events e ON e.tenant_id=c.tenant_id AND e.principal_id=c.principal_id AND e.region=c.region AND e.operation_id=ANY(c.retained_period_operation_ids) AND e.event_kind='grant'
  CROSS JOIN LATERAL jsonb_array_elements(e.benefits_json::jsonb->'quotaPolicies')v
  WHERE c.tenant_id=q.tenant_id AND c.principal_id=q.principal_id AND c.region=q.region
  AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validFrom')<=now_ns AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validUntil')>now_ns
  AND (e.grant_origin='operations_grant' OR q.allow_development_fixture_benefits)
  AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z WHERE z.tenant_id=e.tenant_id AND z.principal_id=e.principal_id AND z.region=e.region AND z.revoked_grant_operation_id=e.operation_id)
  AND dreamecho_commerce.performance_quote_rule_applies(v,selection)
 ) SELECT coalesce(jsonb_agg(item),'[]'::jsonb) INTO expected FROM expected_rows;
 actual:='[]'::jsonb;
 FOR rule,n IN SELECT value,ordinality FROM jsonb_array_elements(plan->'rules')WITH ORDINALITY LOOP
  src:=plan->'sources'->(n::integer-1);
  IF (src->>'ruleIndex')::bigint IS DISTINCT FROM n-1 OR dreamecho_commerce.performance_quote_rule_applies(rule,selection) IS NOT TRUE THEN
   RAISE EXCEPTION 'Exact quota source index and applicability required' USING ERRCODE='23514';
  END IF;
  actual:=actual||jsonb_build_array(jsonb_build_object('rule',rule,'kind',src->>'kind','periodId',coalesce(src->>'periodId',''),'grantOperationId',coalesce(src->>'grantOperationId','')));
  IF src->>'kind'='period' THEN
   SELECT e.event_json::jsonb INTO g FROM dreamecho_commerce.performance_entitlement_events e WHERE e.tenant_id=q.tenant_id AND e.principal_id=q.principal_id AND e.region=q.region AND e.operation_id=src->>'grantOperationId' AND e.grant_period_id=src->>'periodId';
   IF NOT FOUND OR src->'sourcePolicy' IS DISTINCT FROM g->'benefits'->'sourcePolicy' THEN RAISE EXCEPTION 'Quota freezes exact original benefit source' USING ERRCODE='23514'; END IF;
  ELSIF src->>'kind' IS DISTINCT FROM 'current_offer' OR src->'sourcePolicy' IS DISTINCT FROM 'null'::jsonb THEN
   RAISE EXCEPTION 'Unknown current quota source' USING ERRCODE='23514';
  END IF;
 END LOOP;
 IF EXISTS((SELECT value FROM jsonb_array_elements(expected) EXCEPT ALL SELECT value FROM jsonb_array_elements(actual)) UNION ALL (SELECT value FROM jsonb_array_elements(actual) EXCEPT ALL SELECT value FROM jsonb_array_elements(expected))) THEN
  RAISE EXCEPTION 'No applicable hard quota source can be dropped or invented' USING ERRCODE='23514';
 END IF;
 SELECT count(DISTINCT value->>'key') INTO cnt FROM jsonb_array_elements(plan->'rules');
 IF cnt>256 OR jsonb_array_length(plan->'windows')<>cnt*2 THEN RAISE EXCEPTION 'Exactly two UTC windows per logical quota key required' USING ERRCODE='23514'; END IF;
 issued_day:=substr(q.issued_at_text,1,10)::date;issued_month:=date_trunc('month',issued_day::timestamp)::date;
 FOR wanted,n IN SELECT value,ordinality FROM jsonb_array_elements(plan->'windows')WITH ORDINALITY LOOP
  key:=wanted->>'logicalKey';kind:=wanted->>'kind';u:=us->(n::integer-1);
  IF coalesce(key,'') !~ '^[a-z][a-z0-9_]{0,63}$' OR (kind IN ('day','month')) IS NOT TRUE
  OR u->'window' IS DISTINCT FROM wanted OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(plan->'rules')v WHERE v->>'key'=key)
  OR (SELECT count(*) FROM jsonb_array_elements(plan->'windows')v WHERE v->>'logicalKey'=key AND v->>'kind'=kind)<>1 THEN
   RAISE EXCEPTION 'Complete unique quota window usage required' USING ERRCODE='23514';
  END IF;
  start_day:=CASE kind WHEN 'day' THEN issued_day ELSE issued_month END;end_day:=CASE kind WHEN 'day' THEN start_day+1 ELSE (start_day+interval '1 month')::date END;
  IF dreamecho_commerce.performance_account_timestamp_ns(wanted->>'startsAt') IS DISTINCT FROM extract(epoch FROM start_day::timestamp AT TIME ZONE 'UTC')*1000000000
  OR dreamecho_commerce.performance_account_timestamp_ns(wanted->>'endsAt') IS DISTINCT FROM extract(epoch FROM end_day::timestamp AT TIME ZONE 'UTC')*1000000000
  OR q.expires_at_ns>extract(epoch FROM end_day::timestamp AT TIME ZONE 'UTC')*1000000000 THEN
   RAISE EXCEPTION 'Exact original UTC calendar windows required' USING ERRCODE='23514';
  END IF;
  SELECT hard_used,hard_reserved,free_used,free_reserved INTO hu,hr,fu,fr FROM dreamecho_commerce.performance_quota_buckets WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region AND logical_quota_key=key AND calendar_kind=kind AND window_start=start_day;
  hu:=coalesce(hu,0);hr:=coalesce(hr,0);fu:=coalesce(fu,0);fr:=coalesce(fr,0);
  IF (u->>'hardUsed')::bigint IS DISTINCT FROM hu OR (u->>'hardReserved')::bigint IS DISTINCT FROM hr OR (u->>'freeUsed')::bigint IS DISTINCT FROM fu OR (u->>'freeReserved')::bigint IS DISTINCT FROM fr
  OR hu+hr>9007199254740991 OR fu+fr>9007199254740991 OR fu>hu OR fr>hr THEN
   RAISE EXCEPTION 'Quote reads actual installed counter namespace' USING ERRCODE='23514';
  END IF;
 END LOOP;
 -- Free precedence is temporal period ASC tie, then its declared list order;
 -- current offer order is a fallback only when no period declares free.
 SELECT v,e.grant_period_id,e.operation_id INTO free_rule,free_period,free_op
 FROM dreamecho_commerce.performance_account_controls c JOIN dreamecho_commerce.performance_entitlement_events e ON e.tenant_id=c.tenant_id AND e.principal_id=c.principal_id AND e.region=c.region AND e.operation_id=ANY(c.retained_period_operation_ids) AND e.event_kind='grant'
 CROSS JOIN LATERAL jsonb_array_elements(e.benefits_json::jsonb->'quotaPolicies')WITH ORDINALITY a(v,ord)
 WHERE c.tenant_id=q.tenant_id AND c.principal_id=q.principal_id AND c.region=q.region
 AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validFrom')<=now_ns AND dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validUntil')>now_ns
 AND (e.grant_origin='operations_grant' OR q.allow_development_fixture_benefits)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_entitlement_events z WHERE z.tenant_id=e.tenant_id AND z.principal_id=e.principal_id AND z.region=e.region AND z.revoked_grant_operation_id=e.operation_id)
 AND dreamecho_commerce.performance_quote_rule_applies(v,selection) AND (v->'dailyFreeLimit'<>'null'::jsonb OR v->'monthlyFreeLimit'<>'null'::jsonb)
 ORDER BY dreamecho_commerce.performance_account_timestamp_ns(e.event_json::jsonb->>'validFrom') DESC,e.grant_period_id,a.ord LIMIT 1;
 IF free_rule IS NULL THEN
  free_period:='';free_op:='';
  SELECT v INTO free_rule FROM jsonb_array_elements_text(offer->'quotaPolicyKeys')WITH ORDINALITY a(key,ord)
  JOIN LATERAL (SELECT value v FROM jsonb_array_elements(policy->'quotaPolicies') WHERE value->>'key'=a.key)x ON true
  WHERE dreamecho_commerce.performance_quote_rule_applies(v,selection) AND (v->'dailyFreeLimit'<>'null'::jsonb OR v->'monthlyFreeLimit'<>'null'::jsonb) ORDER BY a.ord LIMIT 1;
 END IF;
 basis:=CASE WHEN free_rule IS NULL THEN 'null'::jsonb ELSE jsonb_build_object('periodId',free_period,'grantOperationId',free_op,'rule',free_rule) END;
 IF plan->'freeBasis' IS DISTINCT FROM basis THEN RAISE EXCEPTION 'Exactly one declared whole free candidate required' USING ERRCODE='23514'; END IF;
 FOR rule IN SELECT value FROM jsonb_array_elements(plan->'rules') LOOP
  FOR n IN 1..2 LOOP
   kind:=CASE n WHEN 1 THEN 'day' ELSE 'month' END;SELECT value INTO u FROM jsonb_array_elements(us) WHERE value->'window'->>'logicalKey'=rule->>'key' AND value->'window'->>'kind'=kind;
   limit_value:=(rule->>CASE n WHEN 1 THEN 'dailyHardLimit' ELSE 'monthlyHardLimit' END)::bigint;
   IF limit_value IS NOT NULL THEN remaining:=greatest(limit_value-(u->>'hardUsed')::bigint-(u->>'hardReserved')::bigint,0);IF remaining=0 THEN RAISE EXCEPTION 'Current hard quota exhausted' USING ERRCODE='23514'; END IF;hard_left[n]:=CASE WHEN hard_left[n] IS NULL THEN remaining ELSE least(hard_left[n],remaining) END;END IF;
  END LOOP;
 END LOOP;
 amount:=(offer->>'fixedDiamondUnits')::numeric;expected_kind:=CASE WHEN amount=0 THEN 'retail_zero' ELSE 'diamonds' END;
 IF amount>0 AND free_rule IS NOT NULL THEN
  FOR n IN 1..2 LOOP
   kind:=CASE n WHEN 1 THEN 'day' ELSE 'month' END;SELECT value INTO u FROM jsonb_array_elements(us) WHERE value->'window'->>'logicalKey'=free_rule->>'key' AND value->'window'->>'kind'=kind;
   limit_value:=(free_rule->>CASE n WHEN 1 THEN 'dailyFreeLimit' ELSE 'monthlyFreeLimit' END)::bigint;
   IF limit_value IS NOT NULL THEN free_left[n]:=greatest(limit_value-(u->>'freeUsed')::bigint-(u->>'freeReserved')::bigint,0);IF free_left[n]=0 THEN free_ok:=false;END IF;END IF;
  END LOOP;
  IF free_ok THEN expected_kind:='free_allowance';END IF;
 END IF;
 IF terms->'price'->>'chargeKind' IS DISTINCT FROM expected_kind OR jsonb_array_length(terms->'quota'->'windows')<>2
 OR terms->'quota'->'freeBasisVersion' IS DISTINCT FROM (CASE WHEN amount>0 AND free_rule IS NOT NULL THEN to_jsonb(dreamecho_commerce.performance_quote_free_basis_hash(basis)) ELSE 'null'::jsonb END)
 OR dreamecho_commerce.performance_account_timestamp_ns(terms->'quota'->>'evaluatedAt') IS DISTINCT FROM q.issued_at_ns THEN
  RAISE EXCEPTION 'Quote cannot change free/paid retail decision or evaluation instant' USING ERRCODE='23514';
 END IF;
 FOR n IN 1..2 LOOP
  u:=terms->'quota'->'windows'->(n::integer-1);
  start_day:=CASE n WHEN 1 THEN issued_day ELSE issued_month END;
  end_day:=CASE n WHEN 1 THEN start_day+1 ELSE (start_day+interval '1 month')::date END;
  IF u->>'kind' IS DISTINCT FROM (CASE n WHEN 1 THEN 'day' ELSE 'month' END)
  OR dreamecho_commerce.performance_account_timestamp_ns(u->>'startsAt') IS DISTINCT FROM extract(epoch FROM start_day::timestamp AT TIME ZONE 'UTC')*1000000000
  OR dreamecho_commerce.performance_account_timestamp_ns(u->>'endsAt') IS DISTINCT FROM extract(epoch FROM end_day::timestamp AT TIME ZONE 'UTC')*1000000000
  OR u->'hardRemaining' IS DISTINCT FROM coalesce(to_jsonb(hard_left[n]),'null'::jsonb)
  OR u->'freeRemaining' IS DISTINCT FROM coalesce(to_jsonb(free_left[n]),'null'::jsonb) THEN RAISE EXCEPTION 'Exact public quota remaining projection required' USING ERRCODE='23514';END IF;
 END LOOP;
END $$;

CREATE FUNCTION dreamecho_commerce.close_performance_quote()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE q dreamecho_commerce.performance_retail_quotes%ROWTYPE; c dreamecho_commerce.performance_retail_quote_commands%ROWTYPE;
 req jsonb; terms jsonb; pri jsonb; response jsonb; rec jsonb; meta jsonb; actual_policy jsonb; offer jsonb; modes text[];
 er bigint; pr bigint; ph text; pt text; now_ns numeric; deadline text; authority_generation bigint;
BEGIN
 SELECT * INTO q FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND quote_id=NEW.quote_id;
 SELECT * INTO c FROM dreamecho_commerce.performance_retail_quote_commands WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region AND quote_id=q.quote_id AND operation_id=q.operation_id;
 IF q.quote_id IS NULL OR NOT FOUND OR (CASE WHEN c.operation_type='performance_quote.create' THEN 'PLAYER' ELSE 'AUTHOR' END) IS DISTINCT FROM q.required_role THEN
  RAISE EXCEPTION 'Quote and exact original command must close atomically' USING ERRCODE='23514';
 END IF;
 PERFORM dreamecho_commerce.lock_performance_quote_identity(q.tenant_id,q.principal_id,q.region,q.required_role,q.accepted_session_epoch,q.accepted_authorization_version);
 -- These same immutable purpose IDs/rows were already locked before quote-owner.
 PERFORM dreamecho_commerce.performance_quote_source_rows(q.tenant_id,q.principal_id,q.region,q.required_role,q.instance_id,q.branch_id,q.terms_json::jsonb->'task');
 now_ns:=extract(epoch FROM clock_timestamp())*1000000000;
 IF q.expires_at_ns<=now_ns OR (SELECT count(*) FROM dreamecho_commerce.performance_retail_quotes WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region AND expires_at_ns>now_ns)>64 THEN
  RAISE EXCEPTION 'Live quote expiry/capacity must hold at commit tail' USING ERRCODE='23514';
 END IF;
 req:=c.request_json::jsonb;terms:=q.terms_json::jsonb;pri:=q.private_json::jsonb;response:=c.response_json::jsonb;rec:=response->'receipt';meta:=response->'quote'->'metadata';
 IF dreamecho_commerce.performance_account_closed(req,ARRAY['ownerScopeHash','catalogTag','preferenceTag','entitlementRevision','task']) IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(terms,ARRAY['ownerScopeHash','catalogTag','preferenceTag','task','entitlement','price','quota']) IS NOT TRUE
 OR req->>'ownerScopeHash' IS DISTINCT FROM q.owner_scope_hash OR terms->>'ownerScopeHash' IS DISTINCT FROM q.owner_scope_hash
 OR req->>'catalogTag' IS DISTINCT FROM q.catalog_tag OR terms->>'catalogTag' IS DISTINCT FROM q.catalog_tag
 OR req->>'preferenceTag' IS DISTINCT FROM q.preference_tag OR terms->>'preferenceTag' IS DISTINCT FROM q.preference_tag
 OR (req->>'entitlementRevision')::bigint IS DISTINCT FROM q.entitlement_revision OR (terms->'entitlement'->>'entitlementRevision')::bigint IS DISTINCT FROM q.entitlement_revision
 OR req->'task' IS DISTINCT FROM terms->'task' OR terms->'task'->'purpose'->>'kind' IS DISTINCT FROM q.purpose_kind
 OR terms->'task'->'quantity' IS DISTINCT FROM to_jsonb(1)
 OR dreamecho_commerce.performance_account_closed(pri,ARRAY['schemaVersion','actor','approval','plan','usage']) IS NOT TRUE OR pri->>'schemaVersion' IS DISTINCT FROM '1'
 OR pri->'actor' IS DISTINCT FROM jsonb_build_object('tenantId',q.tenant_id,'principalId',q.principal_id,'region',q.region,'requiredRole',q.required_role,'sessionEpoch',q.accepted_session_epoch,'authorizationVersion',q.accepted_authorization_version,'intent','quote_create','purposeKind',q.purpose_kind,'instanceId',coalesce(q.instance_id::text,''),'branchId',coalesce(q.branch_id::text,''))
 OR pri->'approval'->'sourcePolicy' IS DISTINCT FROM jsonb_build_object('policyId',q.source_policy_id,'revision',q.source_policy_revision,'contentHash',q.source_policy_hash)
 OR pri->'approval'->>'policyETag' IS DISTINCT FROM q.source_policy_etag OR pri->'approval'->>'ownerScopeHash' IS DISTINCT FROM q.owner_scope_hash
 OR pri->'approval'->>'catalogTag' IS DISTINCT FROM q.catalog_tag OR pri->'approval'->>'preferenceTag' IS DISTINCT FROM q.preference_tag
 OR (pri->'approval'->>'entitlementRevision')::bigint IS DISTINCT FROM q.entitlement_revision OR (pri->'approval'->>'preferenceRevision')::bigint IS DISTINCT FROM q.preference_revision
 OR pri->'approval'->'selection' IS DISTINCT FROM terms->'task'->'selection'
 OR pri->'approval'->'allowDevelopmentFixtureBenefits' IS DISTINCT FROM to_jsonb(q.allow_development_fixture_benefits)
 OR q.allow_development_fixture_benefits IS DISTINCT FROM (coalesce(current_setting('dreamecho.performance_fixture_origin_enabled',true),'off')='on') THEN
  RAISE EXCEPTION 'Exact current owner request/private/terms binding required' USING ERRCODE='23514';
 END IF;
 IF dreamecho_commerce.performance_account_closed(response,ARRAY['kind','receipt','quote']) IS NOT TRUE OR response->>'kind' IS DISTINCT FROM 'located'
 OR dreamecho_commerce.performance_account_closed(rec,ARRAY['operationType','targetId','operationId','idempotencyKey','requestFingerprint','ownerScopeHash','quoteId','quoteContentHash']) IS NOT TRUE
 OR rec->>'operationType' IS DISTINCT FROM c.operation_type OR rec->>'targetId' IS DISTINCT FROM c.target_id OR rec->>'operationId' IS DISTINCT FROM c.operation_id
 OR rec->>'idempotencyKey' IS DISTINCT FROM c.idempotency_key OR rec->>'requestFingerprint' IS DISTINCT FROM c.request_fingerprint
 OR rec->>'ownerScopeHash' IS DISTINCT FROM q.owner_scope_hash OR rec->>'quoteId' IS DISTINCT FROM q.quote_id OR rec->>'quoteContentHash' IS DISTINCT FROM q.terms_hash
 OR dreamecho_commerce.performance_account_closed(response->'quote',ARRAY['metadata','terms','reservesFunds','reservesQuota','authorizesExecution']) IS NOT TRUE
 OR response->'quote'->'reservesFunds' IS DISTINCT FROM 'false'::jsonb OR response->'quote'->'reservesQuota' IS DISTINCT FROM 'false'::jsonb OR response->'quote'->'authorizesExecution' IS DISTINCT FROM 'false'::jsonb
 OR response->'quote'->'terms' IS DISTINCT FROM terms OR dreamecho_commerce.performance_account_closed(meta,ARRAY['quoteId','issuedAt','expiresAt','contentHash','etag']) IS NOT TRUE
 OR meta->>'quoteId' IS DISTINCT FROM q.quote_id OR meta->>'issuedAt' IS DISTINCT FROM q.issued_at_text OR meta->>'expiresAt' IS DISTINCT FROM q.expires_at_text OR meta->>'contentHash' IS DISTINCT FROM q.terms_hash OR meta->>'etag' IS DISTINCT FROM q.etag THEN
  RAISE EXCEPTION 'Exact immutable response metadata and receipt required' USING ERRCODE='23514';
 END IF;
 SELECT b.definition_json::jsonb INTO actual_policy FROM dreamecho_operations.performance_policy_heads h
 JOIN dreamecho_operations.performance_policy_revisions v USING(tenant_id,region,policy_id,revision,operation_id)
 JOIN dreamecho_operations.performance_policy_bodies b USING(tenant_id,region,content_hash)
 WHERE h.tenant_id=q.tenant_id AND h.region=q.region AND v.policy_id=q.source_policy_id AND v.revision=q.source_policy_revision AND v.content_hash=q.source_policy_hash;
 IF NOT FOUND THEN RAISE EXCEPTION 'Quote pins the actual current private policy' USING ERRCODE='23514'; END IF;
 SELECT value INTO offer FROM jsonb_array_elements(actual_policy->'offers') WHERE value->>'key'=terms->'task'->'selection'->>'offerKey'
 AND value->>'capability'=terms->'task'->'selection'->>'capability' AND value->'enabled'='true'::jsonb AND value->'userSelectable'='true'::jsonb;
 IF offer IS NULL OR offer->>'fixedDiamondUnits' IS DISTINCT FROM terms->'price'->>'retailBaseUnits'
 OR pri->'approval'->>'retailBaseUnits' IS DISTINCT FROM offer->>'fixedDiamondUnits'
 OR pri->'approval'->'offerQuotaPolicyKeys' IS DISTINCT FROM offer->'quotaPolicyKeys' THEN
  RAISE EXCEPTION 'Quote uses the actual selectable fixed retail offer' USING ERRCODE='23514';
 END IF;
 SELECT entitlement_revision,preference_revision INTO er,pr FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region;
 er:=coalesce(er,0);pr:=coalesce(pr,0);
 IF er IS DISTINCT FROM q.entitlement_revision OR pr IS DISTINCT FROM q.preference_revision THEN RAISE EXCEPTION 'Quote pins current account revisions' USING ERRCODE='23514'; END IF;
 IF pr=0 THEN ph:=dreamecho_commerce.performance_account_raw_hash('{"offerSelections":[],"schemaVersion":"1","selectedModeKey":null}');pt:=dreamecho_commerce.performance_preference_etag(q.principal_id,q.owner_scope_hash,0,ph);
 ELSE SELECT etag INTO pt FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region AND revision=pr; END IF;
 IF pt IS DISTINCT FROM q.preference_tag THEN RAISE EXCEPTION 'Current preference tag required' USING ERRCODE='23514'; END IF;
 modes:=dreamecho_commerce.performance_account_active_modes(q.tenant_id,q.principal_id,q.region,q.allow_development_fixture_benefits);
 SELECT coalesce(array_agg(m->>'key'),ARRAY[]::text[]) INTO modes FROM jsonb_array_elements(actual_policy->'modes') m
 WHERE m->'enabled'='true'::jsonb AND m->>'key'=ANY(modes);
 IF jsonb_array_length(offer->'requiredModeKeys')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(offer->'requiredModeKeys') x WHERE x=ANY(modes)) THEN RAISE EXCEPTION 'Current actual offer mode eligibility required' USING ERRCODE='23514'; END IF;
 IF jsonb_typeof(terms->'entitlement'->'requiredModeKeys') IS DISTINCT FROM 'array'
 OR jsonb_array_length(terms->'entitlement'->'requiredModeKeys')>2
 OR terms->'entitlement'->'requiredModeKeys' IS DISTINCT FROM pri->'approval'->'requiredModeKeys'
 OR EXISTS(SELECT 1 FROM jsonb_array_elements_text(terms->'entitlement'->'requiredModeKeys') x WHERE NOT(x=ANY(modes)))
 OR (jsonb_array_length(offer->'requiredModeKeys')>0 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements_text(terms->'entitlement'->'requiredModeKeys') x WHERE offer->'requiredModeKeys' ? x))
 OR (terms->'task'->'selection'->'modeKey'<>'null'::jsonb AND NOT(terms->'entitlement'->'requiredModeKeys' ? (terms->'task'->'selection'->>'modeKey'))) THEN
  RAISE EXCEPTION 'Public/private mode witness must be currently enabled and granted' USING ERRCODE='23514';
 END IF;
 IF terms->'task'->'selection'->'modeKey'<>'null'::jsonb AND (NOT((terms->'task'->'selection'->>'modeKey')=ANY(modes)) OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(actual_policy->'modes') m WHERE m->>'key'=terms->'task'->'selection'->>'modeKey' AND m->'enabled'='true'::jsonb AND m->'textOfferKeys' ? (terms->'task'->'selection'->>'offerKey'))) THEN RAISE EXCEPTION 'Current explicit chat mode offer required' USING ERRCODE='23514'; END IF;
 SELECT generation INTO authority_generation FROM dreamecho_operations.authority_continuity WHERE tenant_id=q.tenant_id AND principal_id=q.principal_id AND region=q.region ORDER BY generation DESC LIMIT 1;
 IF (pri->'approval'->>'authorityGeneration')::bigint IS DISTINCT FROM authority_generation THEN RAISE EXCEPTION 'Original quote authority generation required' USING ERRCODE='23514'; END IF;
 FOREACH deadline IN ARRAY ARRAY[pri->'approval'->>'admissionValidUntil',pri->'plan'->>'validUntil',terms->'entitlement'->>'validUntil'] LOOP
  IF deadline IS NOT NULL AND q.expires_at_ns>dreamecho_commerce.performance_account_timestamp_ns(deadline) THEN RAISE EXCEPTION 'Quote cannot outlive admitted rights' USING ERRCODE='23514'; END IF;
 END LOOP;
 IF terms->'price'->>'creditUnit' IS DISTINCT FROM 'dreamecho_credit' OR terms->'price'->>'displayUnit' IS DISTINCT FROM 'diamond' OR terms->'price'->>'creditUnitsPerDisplayUnit' IS DISTINCT FROM '1'
 OR ((offer->>'fixedDiamondUnits')::numeric=0 AND (terms->'price'->>'chargeKind' IS DISTINCT FROM 'retail_zero' OR terms->'price'->>'chargeUnits' IS DISTINCT FROM '0'))
 OR ((offer->>'fixedDiamondUnits')::numeric>0 AND ((terms->'price'->>'chargeKind' IN ('diamonds','free_allowance')) IS NOT TRUE OR (terms->'price'->>'chargeKind'='diamonds' AND terms->'price'->>'chargeUnits' IS DISTINCT FROM offer->>'fixedDiamondUnits') OR (terms->'price'->>'chargeKind'='free_allowance' AND terms->'price'->>'chargeUnits' IS DISTINCT FROM '0'))) THEN
  RAISE EXCEPTION 'Exact CREDIT retail terms required' USING ERRCODE='23514';
 END IF;
 PERFORM dreamecho_commerce.check_performance_quote_quota(q,actual_policy,offer);
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER performance_quote_closed AFTER INSERT ON dreamecho_commerce.performance_retail_quotes DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_quote();
CREATE CONSTRAINT TRIGGER performance_quote_command_closed AFTER INSERT ON dreamecho_commerce.performance_retail_quote_commands DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.close_performance_quote();


DO $quote_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['performance_retail_quotes','performance_retail_quote_commands'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_commerce.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_commerce.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY quote_owner ON dreamecho_commerce.%I TO dreamecho_core USING(dreamecho_commerce.performance_quote_actor_allowed(tenant_id,principal_id,region,''PLAYER'') OR dreamecho_commerce.performance_quote_actor_allowed(tenant_id,principal_id,region,''AUTHOR'')) WITH CHECK(dreamecho_commerce.performance_quote_actor_allowed(tenant_id,principal_id,region,''PLAYER'') OR dreamecho_commerce.performance_quote_actor_allowed(tenant_id,principal_id,region,''AUTHOR''))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_commerce.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_commerce.%I TO dreamecho_core',n);
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_commerce.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;
END $quote_rls$;

DO $quote_functions$
DECLARE f record;
BEGIN
 FOR f IN SELECT p.oid::regprocedure AS signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
  WHERE n.nspname='dreamecho_commerce' AND p.proname IN ('performance_quote_actor_allowed','require_performance_quote_actor','lock_performance_quote_identity','check_performance_quote_context','lock_performance_quote_source','performance_quote_fingerprint','performance_quote_etag','performance_quote_free_basis_hash','lock_performance_quote_owner','performance_quote_source_rows','guard_performance_quote','guard_performance_quote_command','performance_quote_rule_applies','check_performance_quote_quota','close_performance_quote') LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);
  EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);
 END LOOP;
END $quote_functions$;
RESET ROLE;
