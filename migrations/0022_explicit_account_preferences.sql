-- Account-only explicit preference commands. Existing source/fact bodies remain authoritative.
SET ROLE dreamecho_migration_owner;

CREATE TABLE dreamecho_memory.account_preference_residencies (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text,
 metadata_state text NOT NULL CHECK(metadata_state IN('BOUND','PROVEN_EMPTY','UNPROVEN_METADATA')),
 PRIMARY KEY(tenant_id,principal_id),
 CHECK(metadata_state='UNPROVEN_METADATA' OR region IS NOT NULL)
);
CREATE TABLE dreamecho_memory.account_preference_heads (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 profile_id dreamecho_identity.opaque_id NOT NULL CHECK(profile_id ~ '^de_profile_'),
 profile_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 current_operation_id dreamecho_identity.opaque_id,
 PRIMARY KEY(tenant_id,principal_id,region),
 UNIQUE(tenant_id,principal_id,region,profile_id),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_memory.account_governance,
 FOREIGN KEY(tenant_id,principal_id) REFERENCES dreamecho_memory.account_preference_residencies
);
CREATE TABLE dreamecho_memory.account_preference_commands (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_'),
 operation_type text NOT NULL CHECK(operation_type IN('profile.preference.set','profile.correct')),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,
 profile_id dreamecho_identity.opaque_id NOT NULL CHECK(profile_id ~ '^de_profile_'),
 previous_profile_revision dreamecho_identity.safe_counter NOT NULL,
 profile_revision dreamecho_identity.safe_counter NOT NULL CHECK(profile_revision>0),
 previous_operation_id dreamecho_identity.opaque_id,
 fact_id dreamecho_identity.opaque_id NOT NULL CHECK(fact_id ~ '^de_fact_'),
 source_id dreamecho_identity.opaque_id NOT NULL CHECK(source_id ~ '^de_source_'),
 source_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 1 CHECK(source_revision=1),
 content_hash dreamecho_identity.digest NOT NULL,
 superseded_fact_id dreamecho_identity.opaque_id,
 suppressed_source_id dreamecho_identity.opaque_id,
 suppression_id dreamecho_identity.opaque_id CHECK(suppression_id IS NULL OR suppression_id ~ '^de_suppression_'),
 correction_reason text CHECK(correction_reason IN('inaccurate','outdated')),
 source_sequence dreamecho_identity.safe_counter NOT NULL,
 scope_revision dreamecho_identity.safe_counter NOT NULL,
 source_epoch dreamecho_identity.safe_counter NOT NULL,
 deletion_epoch dreamecho_identity.safe_counter NOT NULL,
 suppression_epoch dreamecho_identity.safe_counter NOT NULL,
 purpose_control_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 0 CHECK(purpose_control_revision=0),
 permission_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 0 CHECK(permission_revision=0),
 session_epoch dreamecho_identity.safe_counter NOT NULL,
 authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(authorization_version>0),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 UNIQUE(tenant_id,principal_id,operation_id),
 UNIQUE(tenant_id,principal_id,operation_type,idempotency_key),
 UNIQUE(tenant_id,principal_id,region,profile_id,profile_revision),
 UNIQUE(tenant_id,principal_id,region,profile_id,operation_id,profile_revision),
 UNIQUE(tenant_id,principal_id,region,source_id),
 UNIQUE(tenant_id,principal_id,region,fact_id),
 FOREIGN KEY(tenant_id,principal_id,region,profile_id) REFERENCES dreamecho_memory.account_preference_heads(tenant_id,principal_id,region,profile_id),
 FOREIGN KEY(tenant_id,principal_id,region,fact_id) REFERENCES dreamecho_memory.account_preference_facts,
 FOREIGN KEY(tenant_id,principal_id,region,source_id,source_revision) REFERENCES dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region,profile_id,previous_operation_id,previous_profile_revision) REFERENCES dreamecho_memory.account_preference_commands(tenant_id,principal_id,region,profile_id,operation_id,profile_revision) DEFERRABLE INITIALLY DEFERRED,
 CHECK(profile_revision=previous_profile_revision+1 AND source_sequence=profile_revision AND scope_revision=profile_revision AND source_epoch=profile_revision AND deletion_epoch=previous_profile_revision AND suppression_epoch=previous_profile_revision),
 CHECK((previous_profile_revision=0 AND previous_operation_id IS NULL AND superseded_fact_id IS NULL AND suppressed_source_id IS NULL AND suppression_id IS NULL) OR (previous_profile_revision>0 AND previous_operation_id IS NOT NULL AND superseded_fact_id IS NOT NULL AND suppressed_source_id IS NOT NULL AND suppression_id IS NOT NULL)),
 CHECK((operation_type='profile.preference.set' AND correction_reason IS NULL) OR (operation_type='profile.correct' AND previous_profile_revision>0 AND correction_reason IS NOT NULL))
);
ALTER TABLE dreamecho_memory.account_preference_heads ADD CONSTRAINT account_preference_head_command_reference
 FOREIGN KEY(tenant_id,principal_id,region,profile_id,current_operation_id,profile_revision)
 REFERENCES dreamecho_memory.account_preference_commands(tenant_id,principal_id,region,profile_id,operation_id,profile_revision) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE dreamecho_memory.account_preference_facts ADD COLUMN body_state text NOT NULL DEFAULT 'ACTIVE' CHECK(body_state IN('ACTIVE','ERASED'));
-- PostgreSQL also checks source SELECT policies on the updated row. Permit only
-- the owner's physically empty erased metadata; blocked/private bodies stay hidden.
DROP POLICY account_source_current ON dreamecho_memory.account_sources;
CREATE POLICY account_source_current ON dreamecho_memory.account_sources AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(lifecycle='ACTIVE' OR (lifecycle='ERASED' AND private_body IS NULL));
ALTER TABLE dreamecho_memory.account_sources ADD CONSTRAINT account_erased_body_is_empty CHECK(lifecycle<>'ERASED' OR private_body IS NULL);
CREATE FUNCTION dreamecho_memory.account_preference_source_redaction() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.lifecycle='ERASED' AND NEW.private_body IS NOT NULL AND NEW.private_body IS DISTINCT FROM OLD.private_body THEN RAISE EXCEPTION 'An erased account source cannot receive a replacement body' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_preference_source_redaction BEFORE UPDATE ON dreamecho_memory.account_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_source_redaction();
ALTER TABLE dreamecho_memory.account_preference_facts DROP CONSTRAINT account_preference_facts_check;
ALTER TABLE dreamecho_memory.account_preference_facts ADD CHECK(
 (body_state='ERASED' AND facet='address' AND value_kind='TEXT' AND text_value IS NULL AND boolean_value IS NULL AND integer_value IS NULL)
 OR (body_state='ACTIVE' AND ((value_kind='TEXT' AND text_value IS NOT NULL AND boolean_value IS NULL AND integer_value IS NULL) OR (value_kind='BOOLEAN' AND boolean_value IS NOT NULL AND text_value IS NULL AND integer_value IS NULL) OR (value_kind='INTEGER' AND integer_value IS NOT NULL AND text_value IS NULL AND boolean_value IS NULL)))
);
DROP TRIGGER immutable_row ON dreamecho_memory.account_preference_facts;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.account_preference_facts FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('text_value','body_state');
CREATE FUNCTION dreamecho_memory.account_preference_fact_redaction() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT (OLD.facet='address' AND OLD.body_state='ACTIVE' AND NEW.body_state='ERASED' AND NEW.text_value IS NULL) THEN
  RAISE EXCEPTION 'Account fact body can only be irreversibly redacted' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_preference_fact_redaction BEFORE UPDATE ON dreamecho_memory.account_preference_facts FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_fact_redaction();

DO $policies$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['account_preference_heads','account_preference_commands','account_preference_residencies'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_memory.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_memory.%I FORCE ROW LEVEL SECURITY',n);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['account_preference_heads','account_preference_commands'] LOOP
  EXECUTE format('CREATE POLICY account_scope ON dreamecho_memory.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['account_governance','account_sources','account_preference_facts','account_suppressions','account_governance_journal','account_preference_views','account_view_facts','account_preference_heads','account_preference_commands'] LOOP
  EXECUTE format('CREATE POLICY account_constraint_owner ON dreamecho_memory.%I FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 END LOOP;
END $policies$;
CREATE POLICY residency_owner_read ON dreamecho_memory.account_preference_residencies FOR SELECT TO dreamecho_core,dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'') AND principal_id=nullif(current_setting('dreamecho.principal_id',true),''));
CREATE POLICY residency_owner_insert ON dreamecho_memory.account_preference_residencies FOR INSERT TO dreamecho_core,dreamecho_migration_owner WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY residency_owner_update ON dreamecho_memory.account_preference_residencies FOR UPDATE TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));

CREATE FUNCTION dreamecho_memory.account_preference_provably_empty(t text,p text,r text) RETURNS boolean LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT dreamecho_operations.context_matches(t,p,r)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.account_governance WHERE tenant_id=t AND principal_id=p AND region=r AND suppression_epoch=0 AND journal_head=0 AND journal_digest='sha256:'||repeat('0',64))
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=t AND principal_id=p AND region=r)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=t AND principal_id=p AND region=r)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_suppressions WHERE tenant_id=t AND principal_id=p AND region=r)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_governance_journal WHERE tenant_id=t AND principal_id=p AND region=r)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_views WHERE tenant_id=t AND principal_id=p AND region=r)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_view_facts WHERE tenant_id=t AND principal_id=p AND region=r)
$$;

-- Historical rows get only an explicit lack-of-proof marker, never a fabricated clock or receipt.
CREATE POLICY account_metadata_upgrade_read ON dreamecho_memory.account_governance FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY account_metadata_upgrade_read ON dreamecho_memory.account_sources FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY account_metadata_upgrade_read ON dreamecho_memory.account_preference_facts FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY account_metadata_upgrade_read ON dreamecho_memory.account_suppressions FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY account_metadata_upgrade_read ON dreamecho_memory.account_governance_journal FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY account_metadata_upgrade_read ON dreamecho_memory.account_preference_views FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY account_metadata_upgrade_read ON dreamecho_memory.account_view_facts FOR SELECT TO dreamecho_migration_owner USING(true);
CREATE POLICY account_metadata_upgrade_marker ON dreamecho_memory.account_preference_residencies FOR INSERT TO dreamecho_migration_owner WITH CHECK(metadata_state IN('UNPROVEN_METADATA','PROVEN_EMPTY'));
INSERT INTO dreamecho_memory.account_preference_residencies(tenant_id,principal_id,region,metadata_state)
 SELECT owners.tenant_id,owners.principal_id,CASE WHEN empty_account.proven THEN empty_account.region ELSE NULL END,CASE WHEN empty_account.proven THEN 'PROVEN_EMPTY' ELSE 'UNPROVEN_METADATA' END
 FROM (SELECT tenant_id,principal_id FROM dreamecho_memory.account_governance UNION SELECT tenant_id,principal_id FROM dreamecho_memory.account_sources UNION SELECT tenant_id,principal_id FROM dreamecho_memory.account_preference_facts) owners
 CROSS JOIN LATERAL(SELECT min(g.region) AS region,count(*)=1 AND bool_and(g.suppression_epoch=0 AND g.journal_head=0 AND g.journal_digest='sha256:'||repeat('0',64))
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=owners.tenant_id AND principal_id=owners.principal_id)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=owners.tenant_id AND principal_id=owners.principal_id)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_suppressions WHERE tenant_id=owners.tenant_id AND principal_id=owners.principal_id)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_governance_journal WHERE tenant_id=owners.tenant_id AND principal_id=owners.principal_id)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_views WHERE tenant_id=owners.tenant_id AND principal_id=owners.principal_id)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_view_facts WHERE tenant_id=owners.tenant_id AND principal_id=owners.principal_id) AS proven
 FROM dreamecho_memory.account_governance g WHERE g.tenant_id=owners.tenant_id AND g.principal_id=owners.principal_id) empty_account;
DROP POLICY account_metadata_upgrade_read ON dreamecho_memory.account_governance;
DROP POLICY account_metadata_upgrade_read ON dreamecho_memory.account_sources;
DROP POLICY account_metadata_upgrade_read ON dreamecho_memory.account_preference_facts;
DROP POLICY account_metadata_upgrade_read ON dreamecho_memory.account_suppressions;
DROP POLICY account_metadata_upgrade_read ON dreamecho_memory.account_governance_journal;
DROP POLICY account_metadata_upgrade_read ON dreamecho_memory.account_preference_views;
DROP POLICY account_metadata_upgrade_read ON dreamecho_memory.account_view_facts;
DROP POLICY account_metadata_upgrade_marker ON dreamecho_memory.account_preference_residencies;

CREATE FUNCTION dreamecho_memory.account_preference_governance_intake() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE bound_region text; state text;
BEGIN
 IF TG_TABLE_SCHEMA<>'dreamecho_memory' OR TG_TABLE_NAME NOT IN('account_governance','account_sources','account_preference_facts','account_preference_views','account_view_facts') OR NOT dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) THEN RAISE EXCEPTION 'Account intake scope mismatch' USING ERRCODE='23514'; END IF;
 SELECT region,metadata_state INTO bound_region,state FROM dreamecho_memory.account_preference_residencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id;
 IF FOUND THEN
  IF state IN('BOUND','PROVEN_EMPTY') AND bound_region<>NEW.region THEN RAISE EXCEPTION 'Account metadata residency conflict' USING ERRCODE='23514'; END IF;
  IF state='PROVEN_EMPTY' AND TG_TABLE_NAME<>'account_governance' THEN UPDATE dreamecho_memory.account_preference_residencies SET metadata_state='UNPROVEN_METADATA' WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id; END IF;
 ELSE
  INSERT INTO dreamecho_memory.account_preference_residencies VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,CASE WHEN TG_TABLE_NAME='account_governance' AND dreamecho_memory.account_preference_provably_empty(NEW.tenant_id,NEW.principal_id,NEW.region) THEN 'PROVEN_EMPTY' ELSE 'UNPROVEN_METADATA' END);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_preference_governance_intake AFTER INSERT ON dreamecho_memory.account_governance FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_governance_intake();
CREATE TRIGGER account_preference_source_intake AFTER INSERT ON dreamecho_memory.account_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_governance_intake();
CREATE TRIGGER account_preference_fact_intake AFTER INSERT ON dreamecho_memory.account_preference_facts FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_governance_intake();
CREATE TRIGGER account_preference_view_intake AFTER INSERT ON dreamecho_memory.account_preference_views FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_governance_intake();
CREATE TRIGGER account_preference_view_fact_intake AFTER INSERT ON dreamecho_memory.account_view_facts FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_governance_intake();

CREATE FUNCTION dreamecho_memory.valid_explicit_address(v text) RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$
 SELECT v IS NOT NULL AND char_length(v) BETWEEN 1 AND 80 AND octet_length(v)<=320
 AND v !~ ('['||chr(1)||'-'||chr(31)||chr(127)||']')
 AND btrim(v,chr(9)||chr(10)||chr(11)||chr(12)||chr(13)||chr(32)||chr(133)||chr(160)||chr(5760)||chr(8192)||chr(8193)||chr(8194)||chr(8195)||chr(8196)||chr(8197)||chr(8198)||chr(8199)||chr(8200)||chr(8201)||chr(8202)||chr(8232)||chr(8233)||chr(8239)||chr(8287)||chr(12288))<>''
$$;
CREATE FUNCTION dreamecho_memory.account_preference_command_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE h dreamecho_memory.account_preference_heads%ROWTYPE; p dreamecho_memory.account_preference_commands%ROWTYPE; s dreamecho_memory.account_sources%ROWTYPE; f dreamecho_memory.account_preference_facts%ROWTYPE; g dreamecho_memory.account_governance%ROWTYPE; envelope text;
BEGIN
 IF TG_TABLE_SCHEMA<>'dreamecho_memory' OR TG_TABLE_NAME<>'account_preference_commands' OR NOT dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) THEN RAISE EXCEPTION 'Account command scope mismatch' USING ERRCODE='23514'; END IF;
 SELECT * INTO g FROM dreamecho_memory.account_governance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
 SELECT * INTO h FROM dreamecho_memory.account_preference_heads WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
 IF NOT FOUND THEN RAISE EXCEPTION 'Account command head is unavailable' USING ERRCODE='23514'; END IF;
 IF h.profile_id<>NEW.profile_id OR h.profile_revision<>NEW.previous_profile_revision OR h.current_operation_id IS DISTINCT FROM NEW.previous_operation_id THEN RAISE EXCEPTION 'Account command predecessor differs from head' USING ERRCODE='23514'; END IF;
 IF NOT g.learning_enabled OR NOT g.read_ready OR g.suppression_epoch<>NEW.suppression_epoch THEN RAISE EXCEPTION 'Account command governance is unavailable' USING ERRCODE='23514'; END IF;
 SELECT * INTO s FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.source_id;
 IF NOT FOUND OR s.lifecycle<>'ACTIVE' OR s.source_kind<>'EXPLICIT_SETTING' OR s.revision<>1 OR s.content_hash<>NEW.content_hash OR NOT dreamecho_memory.valid_explicit_address(s.private_body) OR NEW.content_hash<>'sha256:'||encode(sha256(convert_to(s.private_body,'UTF8')),'hex') THEN RAISE EXCEPTION 'Account source is not exact explicit evidence' USING ERRCODE='23514'; END IF;
 SELECT * INTO f FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id=NEW.fact_id;
 IF NOT FOUND OR f.source_id<>NEW.source_id OR f.source_revision<>1 OR f.facet<>'address' OR f.purpose<>'profile_personalization' OR f.value_kind<>'TEXT' OR f.text_value IS DISTINCT FROM s.private_body OR f.body_state<>'ACTIVE' OR f.evidence_status<>'EXPLICIT_SETTING' OR f.recorded_at<>NEW.created_at OR f.valid_until IS NOT NULL THEN RAISE EXCEPTION 'Account fact is not the exact admitted source' USING ERRCODE='23514'; END IF;
 IF NEW.previous_profile_revision>0 THEN
  SELECT * INTO p FROM dreamecho_memory.account_preference_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.previous_operation_id;
  IF NOT FOUND OR p.fact_id<>NEW.superseded_fact_id OR p.source_id<>NEW.suppressed_source_id OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=p.source_id AND lifecycle='ERASED' AND private_body IS NULL) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id=p.fact_id AND body_state='ERASED' AND text_value IS NULL) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_suppressions x JOIN dreamecho_memory.account_governance_journal j ON j.tenant_id=x.tenant_id AND j.principal_id=x.principal_id AND j.region=x.region AND j.operation_id=x.suppression_id WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.suppression_id=NEW.operation_id AND x.source_id=p.source_id AND x.purpose='profile_personalization' AND x.active AND j.suppression_epoch=NEW.suppression_epoch) THEN RAISE EXCEPTION 'Account correction must retire both bodies and journal the old source' USING ERRCODE='23514'; END IF;
 END IF;
 IF NEW.operation_type='profile.preference.set' THEN
  envelope='{"kind":"dreamecho.profile.explicit_preference.set.v1","request":{"expectedProfileRevision":'||NEW.previous_profile_revision||',"facet":"address","value":{"kind":"text","text":'||to_json(s.private_body)::text||'}}}';
 ELSE
  envelope='{"kind":"dreamecho.profile.explicit_preference.correct.v1","request":{"expectedProfileRevision":'||NEW.previous_profile_revision||',"factId":'||to_json(NEW.superseded_fact_id::text)::text||',"reason":'||to_json(NEW.correction_reason)::text||',"replacementValue":{"kind":"text","text":'||to_json(s.private_body)::text||'}}}';
 END IF;
 IF NEW.request_fingerprint<>'sha256:'||encode(sha256(convert_to(envelope,'UTF8')),'hex') THEN RAISE EXCEPTION 'Account command fingerprint differs from exact input' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_preference_command_guard BEFORE INSERT ON dreamecho_memory.account_preference_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_command_guard();
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.account_preference_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.account_preference_residencies FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('metadata_state');
CREATE FUNCTION dreamecho_memory.account_preference_residency_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_TABLE_SCHEMA<>'dreamecho_memory' OR TG_TABLE_NAME<>'account_preference_residencies' OR NOT dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) OR OLD.metadata_state<>'PROVEN_EMPTY' OR NEW.metadata_state NOT IN('BOUND','UNPROVEN_METADATA') OR (NEW.metadata_state='BOUND' AND NOT dreamecho_memory.account_preference_provably_empty(NEW.tenant_id,NEW.principal_id,NEW.region)) THEN RAISE EXCEPTION 'Account residency proof cannot be forged or repaired implicitly' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_preference_residency_guard BEFORE UPDATE ON dreamecho_memory.account_preference_residencies FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_residency_guard();

CREATE FUNCTION dreamecho_memory.account_preference_head_guard() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_residencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND metadata_state='BOUND') THEN RAISE EXCEPTION 'Account head requires a proven residency binding' USING ERRCODE='23514'; END IF;
 IF TG_OP='DELETE' OR (TG_OP='UPDATE' AND ((to_jsonb(NEW)-ARRAY['profile_revision','current_operation_id']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['profile_revision','current_operation_id']) OR NEW.profile_revision<>OLD.profile_revision+1)) OR (TG_OP='INSERT' AND (NEW.profile_revision<>0 OR NEW.current_operation_id IS NOT NULL)) THEN RAISE EXCEPTION 'Account preference head must advance one original command' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_preference_head_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.account_preference_heads FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_head_guard();

CREATE FUNCTION dreamecho_memory.account_preference_closure() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE h dreamecho_memory.account_preference_heads%ROWTYPE; c dreamecho_memory.account_preference_commands%ROWTYPE; state text; region_bound text;
BEGIN
 IF TG_TABLE_SCHEMA<>'dreamecho_memory' OR TG_TABLE_NAME NOT IN('account_preference_heads','account_preference_commands','account_preference_residencies','account_sources','account_preference_facts','account_suppressions','account_governance','account_preference_views','account_view_facts') OR NOT dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) THEN RAISE EXCEPTION 'Account closure scope mismatch' USING ERRCODE='23514'; END IF;
 SELECT metadata_state,region INTO state,region_bound FROM dreamecho_memory.account_preference_residencies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id;
 IF state='PROVEN_EMPTY' THEN
  IF NOT dreamecho_memory.account_preference_provably_empty(NEW.tenant_id,NEW.principal_id,NEW.region) THEN RAISE EXCEPTION 'Empty account marker requires actual zero evidence state' USING ERRCODE='23514'; END IF;
  RETURN NULL;
 END IF;
 IF state IS DISTINCT FROM 'BOUND' THEN RETURN NULL; END IF;
 IF region_bound<>NEW.region THEN RAISE EXCEPTION 'Account metadata residency mismatch' USING ERRCODE='23514'; END IF;
 SELECT * INTO h FROM dreamecho_memory.account_preference_heads WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
 IF NOT FOUND OR h.profile_revision<1 OR h.current_operation_id IS NULL THEN RAISE EXCEPTION 'Bound account requires complete original head' USING ERRCODE='23514'; END IF;
 SELECT * INTO c FROM dreamecho_memory.account_preference_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=h.current_operation_id;
 IF NOT FOUND OR c.profile_id<>h.profile_id OR c.profile_revision<>h.profile_revision OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=c.source_id AND lifecycle='ACTIVE' AND private_body IS NOT NULL) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id=c.fact_id AND body_state='ACTIVE' AND text_value IS NOT NULL) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_governance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND suppression_epoch=c.suppression_epoch) THEN RAISE EXCEPTION 'Account head source, fact, clock and receipt must close together' USING ERRCODE='23514'; END IF;
 IF TG_TABLE_NAME='account_preference_commands' THEN
  IF NEW.profile_revision>h.profile_revision OR (NEW.profile_revision<h.profile_revision AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND previous_operation_id=NEW.operation_id)) THEN RAISE EXCEPTION 'Account command cannot be orphaned from head chain' USING ERRCODE='23514'; END IF;
 ELSIF TG_TABLE_NAME='account_sources' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.source_id) THEN RAISE EXCEPTION 'Untracked source cannot enter a proven account' USING ERRCODE='23514'; END IF;
 ELSIF TG_TABLE_NAME='account_preference_facts' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id=NEW.fact_id) THEN RAISE EXCEPTION 'Untracked fact cannot enter a proven account' USING ERRCODE='23514'; END IF;
 ELSIF TG_TABLE_NAME='account_suppressions' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.suppression_id AND suppressed_source_id=NEW.source_id) THEN RAISE EXCEPTION 'Untracked suppression cannot alter a proven account' USING ERRCODE='23514'; END IF;
 ELSIF TG_TABLE_NAME IN('account_preference_views','account_view_facts') THEN
  RAISE EXCEPTION 'Untracked account projection cannot duplicate a proven preference body' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
DO $closure_triggers$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['account_preference_heads','account_preference_commands','account_preference_residencies','account_sources','account_preference_facts','account_suppressions','account_governance','account_preference_views','account_view_facts'] LOOP
  EXECUTE format('CREATE CONSTRAINT TRIGGER account_preference_closed AFTER INSERT OR UPDATE ON dreamecho_memory.%I DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_preference_closure()',n);
 END LOOP;
END $closure_triggers$;
GRANT SELECT,INSERT ON dreamecho_memory.account_preference_residencies,dreamecho_memory.account_preference_commands TO dreamecho_core;
GRANT UPDATE(metadata_state) ON dreamecho_memory.account_preference_residencies TO dreamecho_core;
GRANT SELECT,INSERT,UPDATE ON dreamecho_memory.account_preference_heads TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.account_preference_governance_intake(),dreamecho_memory.account_preference_command_guard(),dreamecho_memory.account_preference_closure() FROM PUBLIC,dreamecho_core,dreamecho_runtime;
REVOKE ALL ON FUNCTION dreamecho_memory.account_preference_provably_empty(text,text,text),dreamecho_memory.account_preference_residency_guard() FROM PUBLIC,dreamecho_core,dreamecho_runtime;
REVOKE ALL ON FUNCTION dreamecho_memory.account_preference_head_guard(),dreamecho_memory.account_preference_fact_redaction(),dreamecho_memory.account_preference_source_redaction(),dreamecho_memory.valid_explicit_address(text) FROM PUBLIC,dreamecho_runtime;
RESET ROLE;
