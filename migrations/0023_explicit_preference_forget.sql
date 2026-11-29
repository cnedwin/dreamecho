-- Address.v2: real withdrawal events, with no replacement value/fact/source.
-- Earlier migration bytes and all prior original receipts remain unchanged.
SET ROLE dreamecho_migration_owner;

ALTER TABLE dreamecho_memory.account_preference_commands
 DROP CONSTRAINT account_preference_commands_operation_type_check,
 DROP CONSTRAINT account_preference_commands_source_revision_check,
 DROP CONSTRAINT account_preference_commands_check,
 DROP CONSTRAINT account_preference_commands_check1,
 DROP CONSTRAINT account_preference_commands_check2,
 ALTER COLUMN fact_id DROP NOT NULL,
 ALTER COLUMN source_id DROP NOT NULL,
 ALTER COLUMN source_revision DROP NOT NULL,
 ALTER COLUMN content_hash DROP NOT NULL,
 ADD COLUMN erased_source_revision dreamecho_identity.safe_counter,
 ADD CONSTRAINT account_preference_operation_kind CHECK(operation_type IN('profile.preference.set','profile.correct','profile.preference.forget')),
 ADD CONSTRAINT account_preference_event_clock CHECK(profile_revision=previous_profile_revision+1 AND source_sequence>0 AND source_sequence<=profile_revision AND scope_revision=profile_revision AND source_epoch=profile_revision AND deletion_epoch=suppression_epoch AND ((operation_type='profile.preference.forget' AND suppression_epoch=source_sequence) OR (operation_type<>'profile.preference.forget' AND suppression_epoch=source_sequence-1))),
 ADD CONSTRAINT account_preference_event_history CHECK((operation_type='profile.preference.forget' AND profile_revision-source_sequence BETWEEN 1 AND source_sequence) OR (operation_type<>'profile.preference.forget' AND profile_revision-source_sequence BETWEEN 0 AND source_sequence-1)),
 ADD CONSTRAINT account_preference_event_shape CHECK(
  (operation_type IN('profile.preference.set','profile.correct') AND fact_id IS NOT NULL AND source_id IS NOT NULL AND source_revision IS NOT NULL AND source_revision=1 AND content_hash IS NOT NULL AND erased_source_revision IS NULL AND ((operation_type='profile.preference.set' AND correction_reason IS NULL) OR (operation_type='profile.correct' AND previous_profile_revision>0 AND correction_reason IS NOT NULL)))
  OR (operation_type='profile.preference.forget' AND previous_profile_revision>0 AND fact_id IS NULL AND source_id IS NULL AND source_revision IS NULL AND content_hash IS NULL AND correction_reason IS NULL AND superseded_fact_id IS NOT NULL AND suppressed_source_id IS NOT NULL AND suppression_id IS NOT NULL AND erased_source_revision IS NOT NULL AND erased_source_revision=1)),
 ADD CONSTRAINT account_preference_predecessor_shape CHECK(
  ((previous_profile_revision=0 AND previous_operation_id IS NULL) OR (previous_profile_revision>0 AND previous_operation_id IS NOT NULL))
  AND ((superseded_fact_id IS NULL AND suppressed_source_id IS NULL AND suppression_id IS NULL) OR (superseded_fact_id IS NOT NULL AND suppressed_source_id IS NOT NULL AND suppression_id IS NOT NULL))),
 ADD CONSTRAINT account_preference_erased_source_reference FOREIGN KEY(tenant_id,principal_id,region,suppressed_source_id,erased_source_revision) REFERENCES dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id,revision);

-- Public suppression identity maps to one immutable command, whose operation_id
-- is the existing internal suppression/journal identity. Never rewrite old IDs.
ALTER TABLE dreamecho_memory.account_preference_commands ADD CONSTRAINT account_preference_public_suppression_identity UNIQUE(tenant_id,principal_id,suppression_id);

CREATE INDEX account_preference_active_sources ON dreamecho_memory.account_sources(tenant_id,principal_id,region,source_id) WHERE lifecycle='ACTIVE';
CREATE INDEX account_preference_active_facts ON dreamecho_memory.account_preference_facts(tenant_id,principal_id,region,fact_id) WHERE body_state='ACTIVE';
CREATE INDEX account_preference_predecessor ON dreamecho_memory.account_preference_commands(tenant_id,principal_id,region,previous_operation_id) WHERE previous_operation_id IS NOT NULL;

CREATE OR REPLACE FUNCTION dreamecho_memory.account_preference_command_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE h dreamecho_memory.account_preference_heads%ROWTYPE; p dreamecho_memory.account_preference_commands%ROWTYPE; s dreamecho_memory.account_sources%ROWTYPE; f dreamecho_memory.account_preference_facts%ROWTYPE; g dreamecho_memory.account_governance%ROWTYPE; envelope text; retiring boolean=false; old_sequence bigint=0; old_deletion bigint=0;
BEGIN
 IF TG_TABLE_SCHEMA<>'dreamecho_memory' OR TG_TABLE_NAME<>'account_preference_commands' OR NOT dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) THEN RAISE EXCEPTION 'Account command scope mismatch' USING ERRCODE='23514'; END IF;
 SELECT * INTO g FROM dreamecho_memory.account_governance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
 IF NOT FOUND OR NOT g.learning_enabled OR NOT g.read_ready OR g.suppression_epoch<>NEW.suppression_epoch THEN RAISE EXCEPTION 'Account command governance is unavailable' USING ERRCODE='23514'; END IF;
 SELECT * INTO h FROM dreamecho_memory.account_preference_heads WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region;
 IF NOT FOUND OR h.profile_id<>NEW.profile_id OR h.profile_revision<>NEW.previous_profile_revision OR h.current_operation_id IS DISTINCT FROM NEW.previous_operation_id THEN RAISE EXCEPTION 'Account command predecessor differs from head' USING ERRCODE='23514'; END IF;
 IF NEW.previous_profile_revision>0 THEN
  SELECT * INTO p FROM dreamecho_memory.account_preference_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.previous_operation_id;
  IF NOT FOUND OR p.profile_revision<>NEW.previous_profile_revision OR p.profile_id<>NEW.profile_id THEN RAISE EXCEPTION 'Account predecessor is not proven' USING ERRCODE='23514'; END IF;
  retiring=p.operation_type<>'profile.preference.forget';
  old_sequence=p.source_sequence;
  old_deletion=p.deletion_epoch;
 END IF;
 IF NEW.source_sequence<>old_sequence+(CASE WHEN NEW.operation_type='profile.preference.forget' THEN 0 ELSE 1 END) OR NEW.deletion_epoch<>old_deletion+(CASE WHEN retiring THEN 1 ELSE 0 END) OR (NEW.operation_type IN('profile.correct','profile.preference.forget') AND NOT retiring) THEN RAISE EXCEPTION 'Account clocks must reflect actual source and retirement effects' USING ERRCODE='23514'; END IF;
 IF retiring THEN
  IF p.fact_id IS DISTINCT FROM NEW.superseded_fact_id OR p.source_id IS DISTINCT FROM NEW.suppressed_source_id OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=p.source_id AND lifecycle='ERASED' AND private_body IS NULL) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id=p.fact_id AND body_state='ERASED' AND text_value IS NULL) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_suppressions x JOIN dreamecho_memory.account_governance_journal j ON j.tenant_id=x.tenant_id AND j.principal_id=x.principal_id AND j.region=x.region AND j.operation_id=x.suppression_id WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.suppression_id=NEW.operation_id AND x.source_id=p.source_id AND x.facet='__source_correction__' AND x.purpose='profile_personalization' AND x.active AND j.suppression_epoch=NEW.suppression_epoch) THEN RAISE EXCEPTION 'Account retirement requires two NULL bodies and its original journal' USING ERRCODE='23514'; END IF;
 ELSE
  IF NEW.superseded_fact_id IS NOT NULL OR NEW.suppressed_source_id IS NOT NULL OR NEW.suppression_id IS NOT NULL THEN RAISE EXCEPTION 'A new setting cannot fabricate a previous active source' USING ERRCODE='23514'; END IF;
 END IF;
 IF NEW.operation_type='profile.preference.forget' THEN
  IF NEW.erased_source_revision IS DISTINCT FROM p.source_revision THEN RAISE EXCEPTION 'Withdrawal must bind the exact retired revision' USING ERRCODE='23514'; END IF;
  envelope='{"kind":"dreamecho.profile.explicit_preference.forget.v1","request":{"expectedProfileRevision":'||NEW.previous_profile_revision||',"factId":'||to_json(NEW.superseded_fact_id::text)::text||',"reason":"user_requested"}}';
 ELSE
  SELECT * INTO s FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=NEW.source_id;
  IF NOT FOUND OR s.lifecycle<>'ACTIVE' OR s.source_kind<>'EXPLICIT_SETTING' OR s.revision<>1 OR s.content_hash<>NEW.content_hash OR NOT dreamecho_memory.valid_explicit_address(s.private_body) OR NEW.content_hash<>'sha256:'||encode(sha256(convert_to(s.private_body,'UTF8')),'hex') THEN RAISE EXCEPTION 'Account source is not exact explicit evidence' USING ERRCODE='23514'; END IF;
  SELECT * INTO f FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id=NEW.fact_id;
  IF NOT FOUND OR f.source_id<>NEW.source_id OR f.source_revision<>1 OR f.facet<>'address' OR f.purpose<>'profile_personalization' OR f.value_kind<>'TEXT' OR f.text_value IS DISTINCT FROM s.private_body OR f.body_state<>'ACTIVE' OR f.evidence_status<>'EXPLICIT_SETTING' OR f.recorded_at<>NEW.created_at OR f.valid_until IS NOT NULL THEN RAISE EXCEPTION 'Account fact is not the exact admitted source' USING ERRCODE='23514'; END IF;
  IF NEW.operation_type='profile.preference.set' THEN
   envelope='{"kind":"dreamecho.profile.explicit_preference.set.v1","request":{"expectedProfileRevision":'||NEW.previous_profile_revision||',"facet":"address","value":{"kind":"text","text":'||to_json(s.private_body)::text||'}}}';
  ELSE
   envelope='{"kind":"dreamecho.profile.explicit_preference.correct.v1","request":{"expectedProfileRevision":'||NEW.previous_profile_revision||',"factId":'||to_json(NEW.superseded_fact_id::text)::text||',"reason":'||to_json(NEW.correction_reason)::text||',"replacementValue":{"kind":"text","text":'||to_json(s.private_body)::text||'}}}';
  END IF;
 END IF;
 IF NEW.request_fingerprint<>'sha256:'||encode(sha256(convert_to(envelope,'UTF8')),'hex') THEN RAISE EXCEPTION 'Account command fingerprint differs from exact input' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION dreamecho_memory.account_preference_closure() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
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
 IF NOT FOUND OR c.profile_id<>h.profile_id OR c.profile_revision<>h.profile_revision OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_governance WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND suppression_epoch=c.suppression_epoch) THEN RAISE EXCEPTION 'Account head clock and original receipt must close together' USING ERRCODE='23514'; END IF;
 IF c.operation_type='profile.preference.forget' THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=c.suppressed_source_id AND revision=c.erased_source_revision AND lifecycle='ERASED' AND private_body IS NULL) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id=c.superseded_fact_id AND body_state='ERASED' AND text_value IS NULL) OR EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND lifecycle='ACTIVE') OR EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND body_state='ACTIVE') THEN RAISE EXCEPTION 'Cleared account cannot retain a private active preference' USING ERRCODE='23514'; END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=c.source_id AND lifecycle='ACTIVE' AND private_body IS NOT NULL) OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id=c.fact_id AND body_state='ACTIVE' AND text_value IS NOT NULL) OR EXISTS(SELECT 1 FROM dreamecho_memory.account_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id<>c.source_id AND lifecycle='ACTIVE') OR EXISTS(SELECT 1 FROM dreamecho_memory.account_preference_facts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND fact_id<>c.fact_id AND body_state='ACTIVE') THEN RAISE EXCEPTION 'Available account requires one exact current source and fact' USING ERRCODE='23514'; END IF;
 END IF;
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

REVOKE ALL ON FUNCTION dreamecho_memory.account_preference_command_guard(),dreamecho_memory.account_preference_closure() FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
RESET ROLE;
