-- Real account preferences exist without any story, persona, observer or sentinel branch.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_memory.profile_facts DROP CONSTRAINT profile_facts_view_kind_check;
ALTER TABLE dreamecho_memory.profile_facts ADD CHECK(view_kind IN ('STORY_PERSONA','CHARACTER_PERSPECTIVE'));
ALTER TABLE dreamecho_memory.profile_views DROP CONSTRAINT profile_views_view_kind_check;
ALTER TABLE dreamecho_memory.profile_views ADD CHECK(view_kind IN ('STORY_PERSONA','CHARACTER_PERSPECTIVE'));
CREATE TABLE dreamecho_memory.account_governance (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 learning_enabled boolean NOT NULL DEFAULT false,
 read_ready boolean NOT NULL DEFAULT false,
 suppression_epoch dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 journal_head dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 journal_digest dreamecho_identity.digest NOT NULL DEFAULT ('sha256:'||repeat('0',64)),
 PRIMARY KEY(tenant_id,principal_id,region),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals
);
CREATE TABLE dreamecho_memory.account_sources (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 revision dreamecho_identity.safe_counter NOT NULL DEFAULT 1 CHECK(revision>0),
 source_kind text NOT NULL CHECK(source_kind IN ('ACCOUNT_INPUT','EXPLICIT_SETTING')),
 content_hash dreamecho_identity.digest NOT NULL,
 private_body text CHECK(octet_length(private_body)<=262144),
 lifecycle text NOT NULL DEFAULT 'ACTIVE' CHECK(lifecycle IN ('ACTIVE','BLOCKED','ERASED')),
 PRIMARY KEY(tenant_id,principal_id,region,source_id),
 UNIQUE(tenant_id,principal_id,region,source_id,revision),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals
);
CREATE TABLE dreamecho_memory.account_preference_facts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 fact_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,
 source_revision dreamecho_identity.safe_counter NOT NULL,
 facet text NOT NULL CHECK(length(facet) BETWEEN 1 AND 128),
 purpose text NOT NULL CHECK(length(purpose) BETWEEN 1 AND 64),
 value_kind text NOT NULL CHECK(value_kind IN ('TEXT','BOOLEAN','INTEGER')),
 text_value text CHECK(length(text_value)<=4096),
 boolean_value boolean,
 integer_value bigint CHECK(abs(integer_value::numeric)<=9007199254740991),
 evidence_status text NOT NULL CHECK(evidence_status IN ('EXPLICIT_SETTING','USER_CLAIMED','MODEL_INFERRED','DISPUTED')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 valid_until timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,fact_id),
 FOREIGN KEY(tenant_id,principal_id,region,source_id,source_revision) REFERENCES dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,revision),
 CHECK((value_kind='TEXT' AND text_value IS NOT NULL AND boolean_value IS NULL AND integer_value IS NULL) OR (value_kind='BOOLEAN' AND boolean_value IS NOT NULL AND text_value IS NULL AND integer_value IS NULL) OR (value_kind='INTEGER' AND integer_value IS NOT NULL AND text_value IS NULL AND boolean_value IS NULL))
);
CREATE TABLE dreamecho_memory.account_preference_views (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 view_id dreamecho_identity.opaque_id NOT NULL,
 purpose text NOT NULL CHECK(length(purpose) BETWEEN 1 AND 64),
 suppression_epoch dreamecho_identity.safe_counter NOT NULL,
 profile_revision dreamecho_identity.safe_counter NOT NULL,
 sealed boolean NOT NULL DEFAULT false,
 projection jsonb CHECK(projection IS NULL OR dreamecho_operations.rich_envelope(projection)),
 PRIMARY KEY(tenant_id,principal_id,region,view_id),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_memory.account_governance,
 CHECK((sealed AND projection IS NOT NULL) OR (NOT sealed AND projection IS NULL))
);
CREATE TABLE dreamecho_memory.account_view_facts (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 view_id dreamecho_identity.opaque_id NOT NULL,
 fact_id dreamecho_identity.opaque_id NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,view_id,fact_id),
 FOREIGN KEY(tenant_id,principal_id,region,view_id) REFERENCES dreamecho_memory.account_preference_views,
 FOREIGN KEY(tenant_id,principal_id,region,fact_id) REFERENCES dreamecho_memory.account_preference_facts
);
CREATE TABLE dreamecho_memory.account_suppressions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 suppression_id dreamecho_identity.opaque_id NOT NULL,
 facet text NOT NULL CHECK(length(facet) BETWEEN 1 AND 128),
 purpose text NOT NULL CHECK(length(purpose) BETWEEN 1 AND 64),
 source_id dreamecho_identity.opaque_id,
 active boolean NOT NULL DEFAULT true CHECK(active),
 PRIMARY KEY(tenant_id,principal_id,region,suppression_id),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_memory.account_governance,
 FOREIGN KEY(tenant_id,principal_id,region,source_id) REFERENCES dreamecho_memory.account_sources
);
CREATE TABLE dreamecho_memory.account_governance_journal (
 tenant_id dreamecho_identity.opaque_id NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,
 region text NOT NULL,
 sequence dreamecho_identity.safe_counter NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,
 suppression_epoch dreamecho_identity.safe_counter NOT NULL,
 previous_digest dreamecho_identity.digest NOT NULL,
 effect_digest dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,sequence),
 UNIQUE(tenant_id,principal_id,region,operation_id),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_memory.account_suppressions(tenant_id,principal_id,region,suppression_id)
);
CREATE FUNCTION dreamecho_memory.account_fact_allowed(t text,p text,r text,id text,purpose_name text) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts f JOIN dreamecho_memory.account_sources s ON s.tenant_id=f.tenant_id AND s.principal_id=f.principal_id AND s.region=f.region AND s.source_id=f.source_id AND s.revision=f.source_revision WHERE f.tenant_id=$1 AND f.principal_id=$2 AND f.region=$3 AND f.fact_id=$4 AND f.purpose=$5 AND s.lifecycle='ACTIVE' AND (f.valid_until IS NULL OR f.valid_until>statement_timestamp()) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_suppressions x WHERE x.tenant_id=f.tenant_id AND x.principal_id=f.principal_id AND x.region=f.region AND x.purpose=f.purpose AND x.active AND (x.facet=f.facet OR x.facet='*' OR x.source_id=f.source_id)))
$$;
-- Function reads raw typed facts under their base principal policy, with suppression
-- applied in a separate security-barrier view below to avoid recursive RLS policies.
CREATE VIEW dreamecho_memory.current_account_preference_facts WITH(security_invoker=true,security_barrier=true) AS SELECT f.* FROM dreamecho_memory.account_preference_facts f WHERE dreamecho_memory.account_fact_allowed(f.tenant_id,f.principal_id,f.region,f.fact_id,f.purpose);
CREATE FUNCTION dreamecho_memory.guard_account_view() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_memory.account_governance%ROWTYPE; v dreamecho_memory.account_preference_views%ROWTYPE; fact_purpose text;
BEGIN
 SELECT * INTO g FROM dreamecho_memory.account_governance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region FOR UPDATE;
 IF TG_TABLE_NAME='account_view_facts' THEN
  SELECT * INTO v FROM dreamecho_memory.account_preference_views WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND view_id=NEW.view_id FOR UPDATE;
  IF NOT FOUND OR v.sealed OR NOT dreamecho_memory.account_fact_allowed(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.fact_id,v.purpose) THEN RAISE EXCEPTION 'View membership requires current unsuppressed account evidence and an unsealed view' USING ERRCODE='23514'; END IF;
 ELSE
  IF TG_OP='UPDATE' AND OLD.sealed THEN RAISE EXCEPTION 'Sealed account profile is immutable' USING ERRCODE='23514'; END IF;
  IF NEW.sealed AND (NOT g.learning_enabled OR NOT g.read_ready OR NEW.suppression_epoch<>g.suppression_epoch OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_view_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND view_id=NEW.view_id) OR EXISTS(SELECT 1 FROM dreamecho_memory.account_view_facts f WHERE f.tenant_id=NEW.tenant_id AND f.principal_id=NEW.principal_id AND f.region=NEW.region AND f.view_id=NEW.view_id AND NOT dreamecho_memory.account_fact_allowed(f.tenant_id,f.principal_id,f.region,f.fact_id,NEW.purpose))) THEN RAISE EXCEPTION 'Account profile sealing requires current governance and complete legal fact manifest' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_view_guard BEFORE INSERT OR UPDATE ON dreamecho_memory.account_preference_views FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_account_view();
CREATE TRIGGER account_members_guard BEFORE INSERT ON dreamecho_memory.account_view_facts FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_account_view();
CREATE FUNCTION dreamecho_memory.account_suppression_journal() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_memory.account_governance%ROWTYPE; digest text;
BEGIN
 SELECT * INTO g FROM dreamecho_memory.account_governance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Account governance must exist' USING ERRCODE='23514'; END IF;
 digest='sha256:'||encode(sha256(convert_to(concat_ws('|',NEW.suppression_id,NEW.facet,NEW.purpose,NEW.source_id,g.journal_digest),'UTF8')),'hex');
 INSERT INTO dreamecho_memory.account_governance_journal(tenant_id,principal_id,region,sequence,operation_id,suppression_epoch,previous_digest,effect_digest) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,g.journal_head+1,NEW.suppression_id,g.suppression_epoch+1,g.journal_digest,digest);
 RETURN NEW;
END $$;
CREATE TRIGGER account_suppression_journal AFTER INSERT ON dreamecho_memory.account_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_suppression_journal();
CREATE FUNCTION dreamecho_memory.account_journal_chain() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE g dreamecho_memory.account_governance%ROWTYPE;
BEGIN
 SELECT * INTO g FROM dreamecho_memory.account_governance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region FOR UPDATE;
 IF pg_trigger_depth()<2 OR NEW.sequence<>g.journal_head+1 OR NEW.previous_digest<>g.journal_digest OR NEW.suppression_epoch<>g.suppression_epoch+1 THEN RAISE EXCEPTION 'Account governance journal must extend current locked chain through suppression command' USING ERRCODE='23514'; END IF;
 UPDATE dreamecho_memory.account_governance SET suppression_epoch=NEW.suppression_epoch,journal_head=NEW.sequence,journal_digest=NEW.effect_digest WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
 RETURN NEW;
END $$;
CREATE TRIGGER account_journal_chain BEFORE INSERT ON dreamecho_memory.account_governance_journal FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_journal_chain();
CREATE FUNCTION dreamecho_memory.account_governance_guard() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.suppression_epoch<OLD.suppression_epoch OR NEW.journal_head<OLD.journal_head OR (pg_trigger_depth()<2 AND (NEW.suppression_epoch<>OLD.suppression_epoch OR NEW.journal_head<>OLD.journal_head OR NEW.journal_digest<>OLD.journal_digest)) THEN RAISE EXCEPTION 'Account suppression epoch/head cannot reset or bypass journal' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER account_governance_guard BEFORE UPDATE ON dreamecho_memory.account_governance FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.account_governance_guard();
DO $account_rls$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['account_governance','account_sources','account_preference_facts','account_preference_views','account_view_facts','account_suppressions','account_governance_journal'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_memory.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_memory.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY account_scope ON dreamecho_memory.%I TO dreamecho_core USING (dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK (dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['account_preference_facts','account_view_facts','account_suppressions','account_governance_journal'] LOOP
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;
END $account_rls$;
CREATE TRIGGER account_source_identity BEFORE UPDATE OR DELETE ON dreamecho_memory.account_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('lifecycle','private_body');
CREATE TRIGGER account_source_lifecycle BEFORE UPDATE ON dreamecho_memory.account_sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_source_lifecycle();
CREATE TRIGGER account_view_identity BEFORE UPDATE OR DELETE ON dreamecho_memory.account_preference_views FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('sealed','projection');
CREATE POLICY account_view_current ON dreamecho_memory.account_preference_views AS RESTRICTIVE FOR SELECT TO dreamecho_core USING (NOT sealed OR EXISTS(SELECT 1 FROM dreamecho_memory.account_governance g WHERE g.tenant_id=account_preference_views.tenant_id AND g.principal_id=account_preference_views.principal_id AND g.region=account_preference_views.region AND g.learning_enabled AND g.read_ready AND g.suppression_epoch=account_preference_views.suppression_epoch));
CREATE POLICY account_source_current ON dreamecho_memory.account_sources AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(lifecycle='ACTIVE');
CREATE POLICY account_fact_current ON dreamecho_memory.account_preference_facts AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_memory.account_sources s WHERE s.tenant_id=account_preference_facts.tenant_id AND s.principal_id=account_preference_facts.principal_id AND s.region=account_preference_facts.region AND s.source_id=account_preference_facts.source_id AND s.revision=account_preference_facts.source_revision AND s.lifecycle='ACTIVE') AND (valid_until IS NULL OR valid_until>statement_timestamp()) AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_suppressions x WHERE x.tenant_id=account_preference_facts.tenant_id AND x.principal_id=account_preference_facts.principal_id AND x.region=account_preference_facts.region AND x.purpose=account_preference_facts.purpose AND x.active AND (x.facet=account_preference_facts.facet OR x.facet='*' OR x.source_id=account_preference_facts.source_id)));
CREATE POLICY account_view_sources_current ON dreamecho_memory.account_preference_views AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(NOT sealed OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_view_facts f WHERE f.tenant_id=account_preference_views.tenant_id AND f.principal_id=account_preference_views.principal_id AND f.region=account_preference_views.region AND f.view_id=account_preference_views.view_id AND NOT dreamecho_memory.account_fact_allowed(f.tenant_id,f.principal_id,f.region,f.fact_id,account_preference_views.purpose)));
CREATE POLICY account_source_governance ON dreamecho_memory.account_sources AS RESTRICTIVE FOR SELECT TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_memory.account_governance g WHERE g.tenant_id=account_sources.tenant_id AND g.principal_id=account_sources.principal_id AND g.region=account_sources.region AND g.read_ready));
GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA dreamecho_memory TO dreamecho_core;
GRANT SELECT ON dreamecho_memory.current_account_preference_facts TO dreamecho_core;
REVOKE EXECUTE ON ALL FUNCTIONS IN SCHEMA dreamecho_memory FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA dreamecho_memory TO dreamecho_core;
RESET ROLE;
