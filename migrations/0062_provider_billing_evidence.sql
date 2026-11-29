-- One supplier ledger, three real dispatch origins. Retail wallets untouched.
SET ROLE dreamecho_migration_owner;
CREATE POLICY billing_migration_receipt_identity ON dreamecho_commerce.provider_usage_receipts FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin());
CREATE POLICY billing_migration_dispute_identity ON dreamecho_commerce.cost_disputes TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin())WITH CHECK(dreamecho_operations.routing_infrastructure_admin());

-- Preserve every old World identity/FK. The additive surrogate permits account
-- calls without manufacturing a World/turn/run. Existing World lookup is unique.
ALTER TABLE dreamecho_commerce.provider_usage_receipts
 ADD COLUMN receipt_record_id bigint GENERATED ALWAYS AS IDENTITY,
 ADD COLUMN call_origin text NOT NULL DEFAULT 'world' CHECK(call_origin IN('world','author','player_media')),
 ADD COLUMN operation_id dreamecho_identity.opaque_id,
 ADD COLUMN amount_basis text NOT NULL DEFAULT 'legacy_units' CHECK(amount_basis IN('legacy_units','currency_minor')),
 ADD COLUMN minor_exponent integer CHECK(minor_exponent BETWEEN 0 AND 9),
 ADD COLUMN billing_evidence_hash dreamecho_identity.digest,
 ADD CONSTRAINT provider_receipt_world_identity UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,usage_receipt_id),
 ADD CONSTRAINT provider_receipt_record_identity UNIQUE(tenant_id,principal_id,region,receipt_record_id);
ALTER TABLE dreamecho_commerce.cost_disputes ADD COLUMN dispute_record_id bigint GENERATED ALWAYS AS IDENTITY,
 ADD COLUMN provider_receipt_record_id bigint,
 ADD COLUMN billing_command_id dreamecho_identity.opaque_id,
 ADD CONSTRAINT provider_dispute_world_identity UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,dispute_id);
UPDATE dreamecho_commerce.cost_disputes d SET provider_receipt_record_id=u.receipt_record_id
 FROM dreamecho_commerce.provider_usage_receipts u
 WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.usage_receipt_id)=(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id,u.usage_receipt_id);
DO $preserve_world_fks$
DECLARE x record;
BEGIN
 FOR x IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_commerce.cost_disputes'::regclass AND confrelid='dreamecho_commerce.provider_usage_receipts'::regclass LOOP
  EXECUTE format('ALTER TABLE dreamecho_commerce.cost_disputes DROP CONSTRAINT %I',x.conname);
 END LOOP;
 ALTER TABLE dreamecho_commerce.provider_usage_receipts DROP CONSTRAINT provider_usage_receipts_pkey;
 ALTER TABLE dreamecho_commerce.cost_disputes DROP CONSTRAINT cost_disputes_pkey;
END $preserve_world_fks$;
ALTER TABLE dreamecho_commerce.provider_usage_receipts
 ALTER COLUMN instance_id DROP NOT NULL,ALTER COLUMN branch_id DROP NOT NULL,ALTER COLUMN turn_id DROP NOT NULL,ALTER COLUMN run_id DROP NOT NULL,
 ADD PRIMARY KEY(receipt_record_id),
 ADD CHECK((call_origin='world'AND instance_id IS NOT NULL AND branch_id IS NOT NULL AND turn_id IS NOT NULL AND run_id IS NOT NULL AND operation_id IS NULL)
 OR(call_origin IN('author','player_media')AND instance_id IS NULL AND branch_id IS NULL AND turn_id IS NULL AND run_id IS NULL AND operation_id IS NOT NULL AND amount_basis='currency_minor')),
 ADD CHECK((amount_basis='legacy_units'AND minor_exponent IS NULL AND billing_evidence_hash IS NULL)
 OR(amount_basis='currency_minor'AND minor_exponent IS NOT NULL AND billing_evidence_hash IS NOT NULL AND cost_state='KNOWN'AND no_further_cost AND finality_evidence_hash IS NOT NULL)),
 ADD FOREIGN KEY(tenant_id,principal_id,region,operation_id)REFERENCES dreamecho_commerce.performance_operation_controls;
ALTER TABLE dreamecho_commerce.cost_disputes
 ALTER COLUMN instance_id DROP NOT NULL,ALTER COLUMN branch_id DROP NOT NULL,ALTER COLUMN provider_receipt_record_id SET NOT NULL,
 ADD PRIMARY KEY(dispute_record_id),
 ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,usage_receipt_id)REFERENCES dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,instance_id,branch_id,usage_receipt_id),
 ADD FOREIGN KEY(tenant_id,principal_id,region,provider_receipt_record_id)REFERENCES dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,receipt_record_id),
 ADD CHECK((instance_id IS NULL)=(branch_id IS NULL));

CREATE TABLE dreamecho_commerce.provider_billing_authorities(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 authority_id dreamecho_identity.opaque_id NOT NULL CHECK(authority_id~'^de_billingauth_[0-9a-hjkmnp-tv-z]{26}$'),revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),
 billing_login name NOT NULL,is_current boolean NOT NULL,active boolean NOT NULL,
 protocol text NOT NULL CHECK(protocol='signed_cost_lookup_v1'),configuration_hash dreamecho_identity.digest NOT NULL,endpoint_binding_hash dreamecho_identity.digest NOT NULL,
 issuer text NOT NULL CHECK(issuer~'^[A-Za-z0-9_.:/-]{1,128}$'),audience text NOT NULL CHECK(audience='dreamecho.core.supplier_cost.v1'),
 key_id text NOT NULL CHECK(key_id~'^[A-Za-z0-9_.:/-]{1,128}$'),public_key_hash dreamecho_identity.digest NOT NULL,
 supplier_key text NOT NULL CHECK(supplier_key~'^[A-Za-z0-9_.:-]{1,64}$'),billing_account_key text NOT NULL CHECK(billing_account_key~'^[A-Za-z0-9_.:/-]{1,128}$'),
 provider_identity text NOT NULL CHECK(provider_identity~'^http-(text|speech):[0-9a-f]{64}$'),
 currency text NOT NULL CHECK(currency~'^[A-Z]{3,8}$'),minor_exponent integer NOT NULL CHECK(minor_exponent BETWEEN 0 AND 9),
 origins text[] NOT NULL CHECK(cardinality(origins)BETWEEN 1 AND 3 AND origins<@ARRAY['world','author','player_media']),
 valid_from timestamptz NOT NULL,valid_until timestamptz NOT NULL CHECK(valid_until>valid_from),
 approval_operation_id dreamecho_identity.opaque_id NOT NULL,approval_hash dreamecho_identity.digest NOT NULL,
 registered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,region,authority_id,revision)
);
CREATE UNIQUE INDEX provider_billing_current ON dreamecho_commerce.provider_billing_authorities(tenant_id,region,authority_id)WHERE is_current;
CREATE UNIQUE INDEX provider_billing_supplier_identity ON dreamecho_commerce.provider_billing_authorities(tenant_id,region,provider_identity)WHERE is_current;
ALTER TABLE dreamecho_commerce.provider_billing_authorities ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_commerce.provider_billing_authorities FORCE ROW LEVEL SECURITY;
CREATE POLICY billing_authority_internal ON dreamecho_commerce.provider_billing_authorities TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin()OR(billing_login::text=session_user::text AND tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')))WITH CHECK(dreamecho_operations.routing_infrastructure_admin());
CREATE FUNCTION dreamecho_commerce.guard_billing_authority()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()OR NOT dreamecho_operations.author_execution_login_safe(NEW.billing_login,false)THEN RAISE EXCEPTION 'Audited non-runtime billing backend registration required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'AND((to_jsonb(NEW)-ARRAY['active','is_current'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['active','is_current']))THEN RAISE EXCEPTION 'Immutable billing registration revision' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER billing_authority_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_commerce.provider_billing_authorities FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_billing_authority();
CREATE FUNCTION dreamecho_commerce.billing_namespace_enabled(t text,r text,o text)RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT t=nullif(current_setting('dreamecho.tenant_id',true),'')AND r=nullif(current_setting('dreamecho.region',true),'')AND dreamecho_operations.author_execution_login_safe(session_user,false)AND EXISTS(SELECT 1 FROM dreamecho_commerce.provider_billing_authorities a WHERE a.tenant_id=t AND a.region=r AND a.billing_login::text=session_user::text AND a.is_current AND a.active AND a.valid_from<=clock_timestamp()AND clock_timestamp()<a.valid_until AND o=ANY(a.origins));
$$;
-- These are metadata-only relations behind closed security-definer outputs.
-- No Memory/Content source body, new role, Runtime grant, or user role is added.
CREATE POLICY billing_author_dispatch_metadata ON dreamecho_operations.author_runtime_dispatches FOR SELECT TO dreamecho_migration_owner USING(dreamecho_commerce.billing_namespace_enabled(tenant_id,region,'author'));
CREATE POLICY billing_world_dispatch_metadata ON dreamecho_operations.dispatch_authorizations FOR SELECT TO dreamecho_migration_owner USING(dreamecho_commerce.billing_namespace_enabled(tenant_id,region,'world'));
CREATE POLICY billing_media_dispatch_metadata ON dreamecho_operations.player_media_dispatches FOR SELECT TO dreamecho_migration_owner USING(dreamecho_commerce.billing_namespace_enabled(tenant_id,region,'player_media'));
CREATE POLICY billing_media_job_metadata ON dreamecho_operations.player_media_execution_jobs FOR SELECT TO dreamecho_migration_owner USING(dreamecho_commerce.billing_namespace_enabled(tenant_id,region,'player_media'));
CREATE POLICY billing_media_authority_metadata ON dreamecho_operations.player_media_execution_authorizations FOR SELECT TO dreamecho_migration_owner USING(dreamecho_commerce.billing_namespace_enabled(tenant_id,region,'player_media'));

CREATE VIEW dreamecho_commerce.provider_billable_call_source AS
 SELECT d.tenant_id,d.principal_id,d.region,'world'::text call_origin,NULL::text operation_id,d.instance_id::text,d.branch_id::text,d.turn_id::text,d.run_id::text,d.provider_call_id::text,
 a.provider_identity,a.provider_profile_key,a.provider_model_key,'dreamecho-provider-'||d.provider_call_id provider_idempotency_key,b.request_hash::text,b.supplier_currency,b.supplier_upper_bound_minor,d.consumed_at
 FROM dreamecho_operations.dispatch_authorizations d JOIN dreamecho_operations.player_text_dispatch_bindings b USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,dispatch_id)
 JOIN dreamecho_operations.player_text_runtime_authorizations a ON(a.tenant_id,a.region,a.authorization_id,a.revision)=(b.tenant_id,b.region,b.authorization_id,b.authorization_revision)
 WHERE d.consumed_at IS NOT NULL
 UNION ALL
 SELECT d.tenant_id,d.principal_id,d.region,'author',d.operation_id::text,NULL,NULL,NULL,NULL,d.provider_call_id::text,
 d.authorization_json::jsonb->>'providerIdentity',r.original_json::jsonb->'body'->'binding'->'selectedDeployment'->'deployment'->>'providerProfileKey',r.original_json::jsonb->'body'->'binding'->'selectedDeployment'->'deployment'->>'providerModelKey',r.provider_idempotency_key,d.request_hash::text,d.supplier_currency,d.supplier_upper_bound_minor,d.authorized_at
 FROM dreamecho_operations.author_runtime_dispatches d JOIN dreamecho_operations.performance_route_attempts r USING(tenant_id,principal_id,region,operation_id,attempt_id)
 JOIN dreamecho_operations.performance_provider_deployments a ON(a.tenant_id,a.region,a.deployment_id,a.revision)=(r.tenant_id,r.region,r.deployment_id,r.deployment_revision)WHERE a.deployment_kind='provider'
 UNION ALL
 SELECT d.tenant_id,d.principal_id,d.region,'player_media',d.operation_id::text,NULL,NULL,NULL,NULL,d.provider_call_id::text,
 a.provider_identity,a.provider_profile_key,a.provider_model_key,d.provider_idempotency_key,d.request_hash::text,a.supplier_currency,a.supplier_upper_bound_minor,d.consumed_at
 FROM dreamecho_operations.player_media_dispatches d JOIN dreamecho_operations.player_media_execution_jobs j USING(tenant_id,principal_id,region,operation_id)
 JOIN dreamecho_operations.player_media_execution_authorizations a ON(a.tenant_id,a.region,a.authorization_id,a.revision)=(j.tenant_id,j.region,j.authorization_id,j.authorization_revision);
REVOKE ALL ON dreamecho_commerce.provider_billable_call_source FROM PUBLIC,dreamecho_core,dreamecho_runtime;

-- Same-TX call provenance, not a second monetary ledger. These immutable scalar
-- columns allow receipt lookup and financial liability enumeration even when
-- billing is unconfigured, without granting a report access to source bodies.
CREATE TABLE dreamecho_commerce.provider_billable_calls(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 call_origin text NOT NULL CHECK(call_origin IN('world','author','player_media')),operation_id text,instance_id text,branch_id text,turn_id text,run_id text,
 provider_call_id text NOT NULL UNIQUE,provider_identity text NOT NULL,provider_profile_key text NOT NULL,provider_model_key text NOT NULL,
 provider_idempotency_key text NOT NULL,request_hash dreamecho_identity.digest NOT NULL,supplier_currency text NOT NULL,supplier_upper_bound_minor dreamecho_identity.safe_counter NOT NULL,consumed_at timestamptz NOT NULL,
 world_provider_call_id dreamecho_identity.opaque_id GENERATED ALWAYS AS(CASE WHEN call_origin='world'THEN provider_call_id END)STORED,
 author_provider_call_id dreamecho_identity.opaque_id GENERATED ALWAYS AS(CASE WHEN call_origin='author'THEN provider_call_id END)STORED,
 media_provider_call_id dreamecho_identity.opaque_id GENERATED ALWAYS AS(CASE WHEN call_origin='player_media'THEN provider_call_id END)STORED,
 PRIMARY KEY(tenant_id,principal_id,region,provider_call_id),
 FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(world_provider_call_id)REFERENCES dreamecho_operations.dispatch_authorizations(provider_call_id),
 FOREIGN KEY(author_provider_call_id)REFERENCES dreamecho_operations.author_runtime_dispatches(provider_call_id),
 FOREIGN KEY(media_provider_call_id)REFERENCES dreamecho_operations.player_media_dispatches(provider_call_id),
 CHECK((call_origin='world'AND operation_id IS NULL AND instance_id IS NOT NULL AND branch_id IS NOT NULL AND turn_id IS NOT NULL AND run_id IS NOT NULL)OR(call_origin<>'world'AND operation_id IS NOT NULL AND instance_id IS NULL AND branch_id IS NULL AND turn_id IS NULL AND run_id IS NULL))
);
ALTER TABLE dreamecho_commerce.provider_billable_calls ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_commerce.provider_billable_calls FORCE ROW LEVEL SECURITY;
CREATE POLICY billing_call_metadata ON dreamecho_commerce.provider_billable_calls TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin()OR dreamecho_commerce.billing_namespace_enabled(tenant_id,region,call_origin)OR(pg_trigger_depth()>0 AND dreamecho_operations.context_matches(tenant_id,principal_id,region)))WITH CHECK(dreamecho_operations.routing_infrastructure_admin()OR(pg_trigger_depth()>0 AND dreamecho_operations.context_matches(tenant_id,principal_id,region)));
CREATE TRIGGER billing_call_immutable BEFORE UPDATE OR DELETE ON dreamecho_commerce.provider_billable_calls FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
-- The capture is reachable only as a constraint trigger on a real dispatch.
-- Temporary migration reads are limited to audited infrastructure sessions.
DO $capture_metadata_policies$
DECLARE n text;pred text;
BEGIN
 FOREACH n IN ARRAY ARRAY['dispatch_authorizations','player_text_dispatch_bindings','player_text_runtime_authorizations','author_runtime_dispatches','player_media_dispatches','player_media_execution_jobs','player_media_execution_authorizations']LOOP
  pred:='dreamecho_operations.routing_infrastructure_admin()OR(pg_trigger_depth()>0 AND tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),''''))';
  IF n=ANY(ARRAY['dispatch_authorizations','player_text_dispatch_bindings','author_runtime_dispatches','player_media_dispatches','player_media_execution_jobs'])THEN pred:=pred||'AND(dreamecho_operations.routing_infrastructure_admin()OR principal_id=nullif(current_setting(''dreamecho.principal_id'',true),''''))';END IF;
  EXECUTE format('CREATE POLICY billing_capture_metadata ON dreamecho_operations.%I FOR SELECT TO dreamecho_migration_owner USING(%s)',n,pred);
 END LOOP;
END $capture_metadata_policies$;
INSERT INTO dreamecho_commerce.provider_billable_calls(tenant_id,principal_id,region,call_origin,operation_id,instance_id,branch_id,turn_id,run_id,provider_call_id,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,request_hash,supplier_currency,supplier_upper_bound_minor,consumed_at)
 SELECT * FROM dreamecho_commerce.provider_billable_call_source;
CREATE VIEW dreamecho_commerce.provider_billable_call_catalog AS SELECT tenant_id,principal_id,region,call_origin,operation_id,instance_id,branch_id,turn_id,run_id,provider_call_id,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,request_hash,supplier_currency,supplier_upper_bound_minor,consumed_at FROM dreamecho_commerce.provider_billable_calls;
REVOKE ALL ON dreamecho_commerce.provider_billable_call_catalog FROM PUBLIC,dreamecho_core,dreamecho_runtime;
CREATE FUNCTION dreamecho_commerce.capture_provider_billable_call()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.provider_billable_call_source%ROWTYPE;old dreamecho_commerce.provider_billable_calls%ROWTYPE;matches integer;
BEGIN
 SELECT count(*)INTO matches FROM dreamecho_commerce.provider_billable_call_source x WHERE x.provider_call_id=NEW.provider_call_id;
 IF matches<>1 THEN RAISE EXCEPTION 'Exactly one real committed supplier dispatch required' USING ERRCODE='23514';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.provider_billable_call_source x WHERE x.provider_call_id=NEW.provider_call_id;
 SELECT * INTO old FROM dreamecho_commerce.provider_billable_calls x WHERE x.provider_call_id=NEW.provider_call_id;
 IF old.provider_call_id IS NOT NULL THEN
  IF(to_jsonb(old)-ARRAY['world_provider_call_id','author_provider_call_id','media_provider_call_id'])IS DISTINCT FROM to_jsonb(c)THEN RAISE EXCEPTION 'Original billable call metadata cannot change' USING ERRCODE='23514';END IF;RETURN NULL;
 END IF;
 INSERT INTO dreamecho_commerce.provider_billable_calls(tenant_id,principal_id,region,call_origin,operation_id,instance_id,branch_id,turn_id,run_id,provider_call_id,provider_identity,provider_profile_key,provider_model_key,provider_idempotency_key,request_hash,supplier_currency,supplier_upper_bound_minor,consumed_at)VALUES(c.tenant_id,c.principal_id,c.region,c.call_origin,c.operation_id,c.instance_id,c.branch_id,c.turn_id,c.run_id,c.provider_call_id,c.provider_identity,c.provider_profile_key,c.provider_model_key,c.provider_idempotency_key,c.request_hash,c.supplier_currency,c.supplier_upper_bound_minor,c.consumed_at);
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER billing_capture_world AFTER INSERT ON dreamecho_operations.player_text_dispatch_bindings DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.capture_provider_billable_call();
CREATE CONSTRAINT TRIGGER billing_capture_author AFTER INSERT ON dreamecho_operations.author_runtime_dispatches DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.capture_provider_billable_call();
CREATE CONSTRAINT TRIGGER billing_capture_media AFTER INSERT ON dreamecho_operations.player_media_dispatches DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.capture_provider_billable_call();

CREATE TABLE dreamecho_commerce.provider_billing_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 command_id dreamecho_identity.opaque_id NOT NULL CHECK(command_id~'^de_billingcommand_[0-9a-hjkmnp-tv-z]{26}$'),provider_call_id dreamecho_identity.opaque_id NOT NULL,
 authority_id dreamecho_identity.opaque_id NOT NULL,authority_revision dreamecho_identity.safe_counter NOT NULL,call_json jsonb NOT NULL,authority_json jsonb NOT NULL,
 phase text NOT NULL CHECK(phase IN('FETCHING','STAGED','APPLYING','APPLIED','FETCH_FAILED')),
 envelope_json text,evidence_hash dreamecho_identity.digest,result_json jsonb,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),next_poll_at timestamptz NOT NULL DEFAULT clock_timestamp()+interval'5 minutes',
 PRIMARY KEY(tenant_id,principal_id,region,command_id),
 FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_commerce.provider_billable_calls,
 FOREIGN KEY(tenant_id,region,authority_id,authority_revision)REFERENCES dreamecho_commerce.provider_billing_authorities,
 CHECK((phase IN('STAGED','APPLYING','APPLIED'))=(envelope_json IS NOT NULL AND evidence_hash IS NOT NULL)),CHECK((phase='APPLIED')=(result_json IS NOT NULL)),
 CHECK(envelope_json IS NULL OR(octet_length(envelope_json)BETWEEN 2 AND 65536 AND evidence_hash=dreamecho_commerce.performance_account_raw_hash(envelope_json)))
);
CREATE UNIQUE INDEX billing_one_open_command ON dreamecho_commerce.provider_billing_commands(tenant_id,principal_id,region,provider_call_id)WHERE phase IN('FETCHING','STAGED','APPLYING');
CREATE INDEX billing_command_originals ON dreamecho_commerce.provider_billing_commands(tenant_id,region,principal_id,provider_call_id,created_at DESC,command_id DESC);
CREATE UNIQUE INDEX provider_billing_one_call_total ON dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,provider_call_id)WHERE amount_basis='currency_minor';
ALTER TABLE dreamecho_commerce.provider_usage_receipts ADD COLUMN billing_provider_call_id text GENERATED ALWAYS AS(CASE WHEN amount_basis='currency_minor'THEN provider_call_id::text END)STORED,
 ADD FOREIGN KEY(tenant_id,principal_id,region,billing_provider_call_id)REFERENCES dreamecho_commerce.provider_billable_calls;
CREATE UNIQUE INDEX provider_billing_one_dispute_item ON dreamecho_commerce.cost_disputes(provider_receipt_record_id,conflicting_item_hash)WHERE billing_command_id IS NOT NULL;
ALTER TABLE dreamecho_commerce.cost_disputes ADD COLUMN dispute_kind text NOT NULL DEFAULT 'receipt_original'CHECK(dispute_kind IN('receipt_original','invoice_item_collision')),
 ADD COLUMN disputed_provider_call_id text,
 ADD COLUMN invoice_binding_hash dreamecho_identity.digest,
 ALTER COLUMN usage_receipt_id DROP NOT NULL,ALTER COLUMN provider_receipt_record_id DROP NOT NULL,
 ADD FOREIGN KEY(tenant_id,principal_id,region,disputed_provider_call_id)REFERENCES dreamecho_commerce.provider_billable_calls,
 ADD FOREIGN KEY(tenant_id,principal_id,region,billing_command_id)REFERENCES dreamecho_commerce.provider_billing_commands,
 ADD CHECK((dispute_kind='receipt_original'AND usage_receipt_id IS NOT NULL AND provider_receipt_record_id IS NOT NULL)OR(dispute_kind='invoice_item_collision'AND usage_receipt_id IS NULL AND provider_receipt_record_id IS NULL AND billing_command_id IS NOT NULL AND disputed_provider_call_id IS NOT NULL AND invoice_binding_hash IS NOT NULL));
CREATE UNIQUE INDEX billing_invoice_collision_original ON dreamecho_commerce.cost_disputes(tenant_id,principal_id,region,disputed_provider_call_id,conflicting_item_hash)WHERE dispute_kind='invoice_item_collision';
CREATE TABLE dreamecho_commerce.provider_billing_invoice_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,supplier_key text NOT NULL,billing_account_key text NOT NULL,invoice_id text NOT NULL,item_id text NOT NULL,
 principal_id dreamecho_identity.opaque_id NOT NULL,provider_call_id text NOT NULL,invoice_binding_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,region,supplier_key,billing_account_key,invoice_id,item_id),
 UNIQUE(tenant_id,region,invoice_binding_hash),
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_commerce.provider_billable_calls
);
ALTER TABLE dreamecho_commerce.cost_disputes ADD FOREIGN KEY(tenant_id,region,invoice_binding_hash)REFERENCES dreamecho_commerce.provider_billing_invoice_bindings(tenant_id,region,invoice_binding_hash);
CREATE FUNCTION dreamecho_commerce.billing_invoice_key_hash(supplier text,account_key text,invoice text,item text)RETURNS text LANGUAGE sql IMMUTABLE STRICT SET search_path=pg_catalog AS $$
 SELECT dreamecho_commerce.performance_account_raw_hash(supplier||E'\n'||account_key||E'\n'||invoice||E'\n'||item);
$$;
CREATE TRIGGER billing_invoice_binding_immutable BEFORE UPDATE OR DELETE ON dreamecho_commerce.provider_billing_invoice_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE TABLE dreamecho_commerce.provider_billing_evidence(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 command_id dreamecho_identity.opaque_id NOT NULL,evidence_hash dreamecho_identity.digest NOT NULL,
 provider_call_id dreamecho_identity.opaque_id NOT NULL,receipt_record_id bigint,
 verification_basis text NOT NULL CHECK(verification_basis='independent_ed25519_supplier_receipt'),
 public_key_hash dreamecho_identity.digest NOT NULL,configuration_hash dreamecho_identity.digest NOT NULL,
 envelope_json text NOT NULL CHECK(octet_length(envelope_json)BETWEEN 2 AND 65536),verified_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,evidence_hash),
 FOREIGN KEY(tenant_id,principal_id,region,command_id)REFERENCES dreamecho_commerce.provider_billing_commands,
 FOREIGN KEY(tenant_id,principal_id,region,provider_call_id)REFERENCES dreamecho_commerce.provider_billable_calls,
 FOREIGN KEY(tenant_id,principal_id,region,receipt_record_id)REFERENCES dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,receipt_record_id),
 CHECK(evidence_hash=dreamecho_commerce.performance_account_raw_hash(envelope_json))
);
CREATE TRIGGER billing_evidence_immutable BEFORE UPDATE OR DELETE ON dreamecho_commerce.provider_billing_evidence FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
ALTER TABLE dreamecho_commerce.provider_usage_receipts ADD FOREIGN KEY(tenant_id,principal_id,region,billing_evidence_hash)REFERENCES dreamecho_commerce.provider_billing_evidence(tenant_id,principal_id,region,evidence_hash)DEFERRABLE INITIALLY DEFERRED;
DO $billing_private$
DECLARE n text;
BEGIN
 FOREACH n IN ARRAY ARRAY['provider_billing_commands','provider_billing_evidence','provider_billing_invoice_bindings']LOOP
  EXECUTE format('ALTER TABLE dreamecho_commerce.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_commerce.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY billing_internal ON dreamecho_commerce.%I TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND EXISTS(SELECT 1 FROM dreamecho_commerce.provider_billing_authorities a WHERE a.tenant_id=%I.tenant_id AND a.region=%I.region AND a.billing_login::text=session_user::text AND a.is_current AND a.active AND a.valid_from<=clock_timestamp()AND clock_timestamp()<a.valid_until))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n,n,n);
 END LOOP;
END $billing_private$;
CREATE POLICY billing_command_discovery ON dreamecho_commerce.provider_billing_commands FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_commerce.provider_billing_authorities a WHERE a.tenant_id=provider_billing_commands.tenant_id AND a.region=provider_billing_commands.region AND a.authority_id=provider_billing_commands.authority_id AND a.billing_login::text=session_user::text AND a.is_current AND a.active AND a.valid_from<=clock_timestamp()AND clock_timestamp()<a.valid_until));
CREATE POLICY billing_invoice_collision_locator ON dreamecho_commerce.provider_billing_invoice_bindings FOR SELECT TO dreamecho_migration_owner USING(tenant_id=nullif(current_setting('dreamecho.tenant_id',true),'')AND region=nullif(current_setting('dreamecho.region',true),'')AND EXISTS(SELECT 1 FROM dreamecho_commerce.provider_billing_authorities a WHERE a.tenant_id=provider_billing_invoice_bindings.tenant_id AND a.region=provider_billing_invoice_bindings.region AND a.supplier_key=provider_billing_invoice_bindings.supplier_key AND a.billing_account_key=provider_billing_invoice_bindings.billing_account_key AND a.billing_login::text=session_user::text AND a.is_current AND a.active AND a.valid_from<=clock_timestamp()AND clock_timestamp()<a.valid_until));
CREATE POLICY billing_receipt_internal ON dreamecho_commerce.provider_usage_receipts TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_commerce.billing_namespace_enabled(tenant_id,region,call_origin))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND amount_basis='currency_minor'AND dreamecho_commerce.billing_namespace_enabled(tenant_id,region,call_origin));
CREATE POLICY billing_dispute_internal ON dreamecho_commerce.cost_disputes TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND billing_command_id IS NOT NULL)WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND billing_command_id IS NOT NULL);
-- Core's original World policy remains. Account monetary rows are available
-- only to this registered backend's closed functions, never generic owner RLS.
DROP POLICY core_scope ON dreamecho_commerce.provider_usage_receipts;
CREATE POLICY core_scope ON dreamecho_commerce.provider_usage_receipts TO dreamecho_core USING(call_origin='world'AND dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(call_origin='world'AND amount_basis='legacy_units'AND dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));

CREATE FUNCTION dreamecho_commerce.require_billing_authority(t text,r text,id text)RETURNS dreamecho_commerce.provider_billing_authorities LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE a dreamecho_commerce.provider_billing_authorities%ROWTYPE;
BEGIN
 IF t IS DISTINCT FROM nullif(current_setting('dreamecho.tenant_id',true),'')OR r IS DISTINCT FROM nullif(current_setting('dreamecho.region',true),'')OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'Current actual billing service namespace required' USING ERRCODE='42501';END IF;
 SELECT * INTO a FROM dreamecho_commerce.provider_billing_authorities WHERE tenant_id=t AND region=r AND authority_id=id AND is_current AND active AND billing_login::text=session_user::text AND valid_from<=clock_timestamp()AND clock_timestamp()<valid_until FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Current registered independent billing authority required' USING ERRCODE='42501';END IF;
 RETURN a;
END $$;
CREATE FUNCTION dreamecho_commerce.billing_call_json(c dreamecho_commerce.provider_billable_call_catalog)RETURNS jsonb LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT jsonb_strip_nulls(jsonb_build_object('schemaVersion','1','tenantId',c.tenant_id,'principalId',c.principal_id,'region',c.region,'origin',c.call_origin,'operationId',c.operation_id,'instanceId',c.instance_id,'branchId',c.branch_id,'turnId',c.turn_id,'runId',c.run_id,'providerCallId',c.provider_call_id,'providerIdentity',c.provider_identity,'providerProfileKey',c.provider_profile_key,'providerModelKey',c.provider_model_key,'providerIdempotencyKey',c.provider_idempotency_key,'requestHash',c.request_hash,'supplierCurrency',c.supplier_currency,'supplierUpperBoundMinor',c.supplier_upper_bound_minor::text,'consumedAt',dreamecho_operations.routing_ns_timestamp(extract(epoch FROM c.consumed_at)*1000000000)));
$$;
CREATE FUNCTION dreamecho_commerce.billing_authority_json(a dreamecho_commerce.provider_billing_authorities)RETURNS jsonb LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('AuthorityID',a.authority_id,'Revision',a.revision,'ConfigurationHash',a.configuration_hash,'EndpointBindingHash',a.endpoint_binding_hash,'Issuer',a.issuer,'Audience',a.audience,'KeyID',a.key_id,'PublicKeyHash',a.public_key_hash,'SupplierKey',a.supplier_key,'BillingAccountKey',a.billing_account_key,'ProviderIdentity',a.provider_identity,'Currency',a.currency,'MinorExponent',a.minor_exponent,'ValidFrom',dreamecho_operations.routing_ns_timestamp(extract(epoch FROM a.valid_from)*1000000000),'ValidUntil',dreamecho_operations.routing_ns_timestamp(extract(epoch FROM a.valid_until)*1000000000));
$$;
CREATE FUNCTION dreamecho_commerce.billing_command_json(c dreamecho_commerce.provider_billing_commands)RETURNS jsonb LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('commandId',c.command_id,'call',c.call_json,'authority',c.authority_json,'phase',c.phase,'envelope',c.envelope_json,'evidenceHash',c.evidence_hash,'result',c.result_json,'createdAt',dreamecho_operations.routing_ns_timestamp(extract(epoch FROM c.created_at)*1000000000));
$$;
CREATE FUNCTION dreamecho_commerce.begin_provider_billing(t text,p text,r text,id text,call_id text,command_key text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE a dreamecho_commerce.provider_billing_authorities%ROWTYPE;c dreamecho_commerce.provider_billable_call_catalog%ROWTYPE;old dreamecho_commerce.provider_billing_commands%ROWTYPE;
BEGIN
 a:=dreamecho_commerce.require_billing_authority(t,r,id);
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR command_key!~'^de_billingcommand_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Actual account metadata scope and command required' USING ERRCODE='42501';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('supplier-billing:'||t||':'||p||':'||r||':'||call_id,0));
 SELECT * INTO old FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=t AND principal_id=p AND region=r AND provider_call_id=call_id ORDER BY created_at DESC,command_id DESC LIMIT 1 FOR UPDATE;
 IF old.command_id IS NOT NULL THEN
  IF old.phase IN('FETCHING','STAGED')AND old.created_at<clock_timestamp()-interval'15 minutes' THEN
   UPDATE dreamecho_commerce.provider_billing_commands SET phase='FETCH_FAILED',envelope_json=NULL,evidence_hash=NULL,updated_at=clock_timestamp(),next_poll_at=clock_timestamp()+interval'5 minutes'WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,old.command_id);old.phase:='FETCH_FAILED';old.envelope_json:=NULL;old.evidence_hash:=NULL;RETURN dreamecho_commerce.billing_command_json(old);
  END IF;
  IF old.phase IN('FETCHING','STAGED','APPLYING')OR old.next_poll_at>clock_timestamp()THEN RETURN dreamecho_commerce.billing_command_json(old);END IF;
 END IF;
 SELECT * INTO c FROM dreamecho_commerce.provider_billable_call_catalog WHERE tenant_id=t AND principal_id=p AND region=r AND provider_call_id=call_id;
 IF NOT FOUND OR c.provider_identity IS DISTINCT FROM a.provider_identity OR c.supplier_currency IS DISTINCT FROM a.currency OR NOT(c.call_origin=ANY(a.origins))OR c.provider_profile_key IS NULL OR c.provider_model_key IS NULL THEN RAISE EXCEPTION 'Exact actual dispatch, provider and supplier currency required' USING ERRCODE='42501';END IF;
 INSERT INTO dreamecho_commerce.provider_billing_commands(tenant_id,principal_id,region,command_id,provider_call_id,authority_id,authority_revision,call_json,authority_json,phase)
 VALUES(t,p,r,command_key,call_id,id,a.revision,dreamecho_commerce.billing_call_json(c),dreamecho_commerce.billing_authority_json(a),'FETCHING')RETURNING * INTO old;
 RETURN dreamecho_commerce.billing_command_json(old);
END $$;
CREATE FUNCTION dreamecho_commerce.read_provider_billing(t text,p text,r text,id text,command_key text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE a dreamecho_commerce.provider_billing_authorities%ROWTYPE;c dreamecho_commerce.provider_billing_commands%ROWTYPE;
BEGIN
 a:=dreamecho_commerce.require_billing_authority(t,r,id);
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual billing owner scope required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=t AND principal_id=p AND region=r AND command_id=command_key AND authority_id=id;
 RETURN dreamecho_commerce.billing_command_json(c);
END $$;
CREATE FUNCTION dreamecho_commerce.stage_provider_billing(t text,p text,r text,command_key text,raw text,expected_hash text)RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.provider_billing_commands%ROWTYPE;a dreamecho_commerce.provider_billing_authorities%ROWTYPE;j jsonb;e jsonb;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual billing owner required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.provider_billing_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,command_key)FOR UPDATE;
 a:=dreamecho_commerce.require_billing_authority(t,r,c.authority_id);
 IF c.phase<>'FETCHING'OR a.revision<>c.authority_revision OR a.configuration_hash IS DISTINCT FROM c.authority_json->>'ConfigurationHash'THEN RAISE EXCEPTION 'Original fetch and unchanged billing configuration required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(raw,65536);j:=raw::jsonb;e:=j->'evidence';
 IF expected_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(raw)OR NOT dreamecho_commerce.performance_account_closed(j,ARRAY['schemaVersion','evidence','signature'])OR j->>'schemaVersion'<>'1'OR j->>'signature'!~'^[A-Za-z0-9_-]{86}$'
 OR NOT dreamecho_commerce.performance_account_closed(e,CASE WHEN e->>'state'='final'THEN ARRAY['schemaVersion','kind','issuer','audience','keyId','issuedAt','expiresAt','binding','state','invoice']ELSE ARRAY['schemaVersion','kind','issuer','audience','keyId','issuedAt','expiresAt','binding','state']END)
 OR(e->>'schemaVersion',e->>'kind',e->>'issuer',e->>'audience',e->>'keyId')IS DISTINCT FROM('1','dreamecho.supplier_cost.lookup.v1',a.issuer,a.audience,a.key_id)
 OR e->'binding'IS DISTINCT FROM jsonb_build_object('call',c.call_json,'supplierKey',a.supplier_key,'billingAccountKey',a.billing_account_key)
 OR(e->>'issuedAt')::timestamptz>clock_timestamp()+interval'1 second'OR(e->>'expiresAt')::timestamptz<=clock_timestamp()OR(e->>'expiresAt')::timestamptz>(e->>'issuedAt')::timestamptz+interval'15 minutes'
 OR(e->>'issuedAt')::timestamptz<a.valid_from OR(e->>'expiresAt')::timestamptz>a.valid_until OR e->>'state'NOT IN('pending','final')
 THEN RAISE EXCEPTION 'Closed independent supplier signed envelope and original call required' USING ERRCODE='23514';END IF;
 IF e->>'state'='final'AND(NOT dreamecho_commerce.performance_account_closed(e->'invoice',ARRAY['invoiceId','itemId','documentHash','currency','amountMinor','minorExponent','noFurtherCost','billedAt'])OR e->'invoice'->>'currency'IS DISTINCT FROM a.currency OR(e->'invoice'->>'minorExponent')::integer IS DISTINCT FROM a.minor_exponent OR e->'invoice'->>'amountMinor'!~'^(0|[1-9][0-9]{0,17})$'OR e->'invoice'->>'noFurtherCost'IS DISTINCT FROM'true'OR e->'invoice'->>'invoiceId'!~'^[A-Za-z0-9_.:/-]{1,128}$'OR e->'invoice'->>'itemId'!~'^[A-Za-z0-9_.:/-]{1,128}$'OR e->'invoice'->>'documentHash'!~'^sha256:[0-9a-f]{64}$')THEN RAISE EXCEPTION 'Actual invoice item and complete currency minor total required' USING ERRCODE='23514';END IF;
 UPDATE dreamecho_commerce.provider_billing_commands SET phase='STAGED',envelope_json=raw,evidence_hash=expected_hash,updated_at=clock_timestamp()WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,command_key);
END $$;
CREATE FUNCTION dreamecho_commerce.arm_provider_billing(t text,p text,r text,command_key text)RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.provider_billing_commands%ROWTYPE;a dreamecho_commerce.provider_billing_authorities%ROWTYPE;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual billing owner required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.provider_billing_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,command_key)FOR UPDATE;
 a:=dreamecho_commerce.require_billing_authority(t,r,c.authority_id);
 IF c.phase<>'STAGED'OR a.revision<>c.authority_revision OR(c.envelope_json::jsonb->'evidence'->>'expiresAt')::timestamptz<=clock_timestamp()THEN RAISE EXCEPTION 'Live verified staged original required' USING ERRCODE='42501';END IF;
 UPDATE dreamecho_commerce.provider_billing_commands SET phase='APPLYING',updated_at=clock_timestamp()WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,command_key);
END $$;
CREATE FUNCTION dreamecho_commerce.fail_provider_billing(t text,p text,r text,command_key text)RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.provider_billing_commands%ROWTYPE;a dreamecho_commerce.provider_billing_authorities%ROWTYPE;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual billing owner required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.provider_billing_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,command_key)FOR UPDATE;
 a:=dreamecho_commerce.require_billing_authority(t,r,c.authority_id);
 IF c.phase NOT IN('FETCHING','STAGED')THEN RAISE EXCEPTION 'Cannot fail armed/original billing command' USING ERRCODE='42501';END IF;
 UPDATE dreamecho_commerce.provider_billing_commands SET phase='FETCH_FAILED',envelope_json=NULL,evidence_hash=NULL,updated_at=clock_timestamp(),next_poll_at=clock_timestamp()+interval'5 minutes'WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,command_key);
END $$;
CREATE FUNCTION dreamecho_commerce.guard_billing_receipt_origin()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.provider_billing_commands%ROWTYPE;e jsonb;
BEGIN
 IF NEW.amount_basis='legacy_units'THEN RETURN NEW;END IF;
 IF current_role<>'dreamecho_migration_owner'THEN RAISE EXCEPTION 'Supplier verified accounting function only' USING ERRCODE='42501';END IF;
 SELECT * INTO c FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND provider_call_id=NEW.provider_call_id AND evidence_hash=NEW.billing_evidence_hash AND phase='APPLYING';e:=c.envelope_json::jsonb->'evidence';
 IF c.command_id IS NULL OR(NEW.call_origin,NEW.operation_id,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)IS DISTINCT FROM(c.call_json->>'origin',c.call_json->>'operationId',c.call_json->>'instanceId',c.call_json->>'branchId',c.call_json->>'turnId',c.call_json->>'runId')
 OR NEW.provider_id IS DISTINCT FROM e->'binding'->>'supplierKey'OR NEW.currency IS DISTINCT FROM e->'invoice'->>'currency'OR NEW.amount_units IS DISTINCT FROM(e->'invoice'->>'amountMinor')::numeric OR NEW.minor_exponent IS DISTINCT FROM(e->'invoice'->>'minorExponent')::integer OR NEW.provider_item_id IS DISTINCT FROM'call_total_v1'OR NEW.finality_evidence_hash IS DISTINCT FROM e->'invoice'->>'documentHash'OR NEW.cost_state<>'KNOWN'OR NOT NEW.no_further_cost THEN RAISE EXCEPTION 'Exact independently verified invoice and actual dispatch origin required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER billing_receipt_origin BEFORE INSERT ON dreamecho_commerce.provider_usage_receipts FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_billing_receipt_origin();
CREATE FUNCTION dreamecho_commerce.guard_billing_dispute_identity()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE u dreamecho_commerce.provider_usage_receipts%ROWTYPE;c dreamecho_commerce.provider_billing_commands%ROWTYPE;
BEGIN
 IF NEW.billing_command_id IS NOT NULL THEN
  SELECT * INTO c FROM dreamecho_commerce.provider_billing_commands WHERE(tenant_id,principal_id,region,command_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.billing_command_id);
  IF current_role<>'dreamecho_migration_owner'OR c.phase IS DISTINCT FROM'APPLYING'OR NEW.conflicting_item_hash IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(c.envelope_json::jsonb->'evidence'->'invoice'))THEN RAISE EXCEPTION 'Actual independently verified original invoice conflict required' USING ERRCODE='42501';END IF;
  IF NEW.dispute_kind='invoice_item_collision'THEN
   IF(NEW.disputed_provider_call_id,NEW.instance_id,NEW.branch_id)IS DISTINCT FROM(c.provider_call_id,c.call_json->>'instanceId',c.call_json->>'branchId')OR NEW.invoice_binding_hash IS DISTINCT FROM dreamecho_commerce.billing_invoice_key_hash(c.envelope_json::jsonb->'evidence'->'binding'->>'supplierKey',c.envelope_json::jsonb->'evidence'->'binding'->>'billingAccountKey',c.envelope_json::jsonb->'evidence'->'invoice'->>'invoiceId',c.envelope_json::jsonb->'evidence'->'invoice'->>'itemId')THEN RAISE EXCEPTION 'Actual invoice-collision call identity required' USING ERRCODE='23514';END IF;RETURN NEW;
  END IF;
 END IF;
 IF NEW.provider_receipt_record_id IS NULL THEN
  SELECT * INTO u FROM dreamecho_commerce.provider_usage_receipts WHERE(tenant_id,principal_id,region,instance_id,branch_id,usage_receipt_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.usage_receipt_id);NEW.provider_receipt_record_id:=u.receipt_record_id;
 ELSE SELECT * INTO u FROM dreamecho_commerce.provider_usage_receipts WHERE(tenant_id,principal_id,region,receipt_record_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.provider_receipt_record_id);END IF;
 IF u.receipt_record_id IS NULL OR(u.amount_basis='currency_minor'AND NEW.billing_command_id IS NULL)OR(NEW.instance_id,NEW.branch_id,NEW.usage_receipt_id)IS DISTINCT FROM(u.instance_id,u.branch_id,u.usage_receipt_id)THEN RAISE EXCEPTION 'Preserved actual receipt identity and independent billing provenance required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER billing_dispute_identity BEFORE INSERT ON dreamecho_commerce.cost_disputes FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_billing_dispute_identity();
CREATE FUNCTION dreamecho_commerce.guard_billing_dispute_update()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF OLD.billing_command_id IS NOT NULL THEN RAISE EXCEPTION 'Billing dispute original is immutable; independently reviewed resolution is a separate future record' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE'AND(NEW.billing_command_id IS DISTINCT FROM OLD.billing_command_id OR NEW.dispute_kind IS DISTINCT FROM OLD.dispute_kind OR NEW.disputed_provider_call_id IS DISTINCT FROM OLD.disputed_provider_call_id OR NEW.invoice_binding_hash IS DISTINCT FROM OLD.invoice_binding_hash)THEN RAISE EXCEPTION 'Legacy dispute cannot acquire fabricated billing authority' USING ERRCODE='23514';END IF;
 IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
END $$;
CREATE TRIGGER billing_dispute_original BEFORE UPDATE OR DELETE ON dreamecho_commerce.cost_disputes FOR EACH ROW EXECUTE FUNCTION dreamecho_commerce.guard_billing_dispute_update();
CREATE FUNCTION dreamecho_commerce.append_provider_billing(t text,p text,r text,command_key text,expected_hash text)RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE c dreamecho_commerce.provider_billing_commands%ROWTYPE;a dreamecho_commerce.provider_billing_authorities%ROWTYPE;u dreamecho_commerce.provider_usage_receipts%ROWTYPE;e jsonb;i jsonb;outcome text;receipt_id text;dispute_id text;result jsonb;old_invoice jsonb;bound_call text;conflict_hash text;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE THEN RAISE EXCEPTION 'Actual billing owner required' USING ERRCODE='42501';END IF;
 SELECT * INTO STRICT c FROM dreamecho_commerce.provider_billing_commands WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,command_key)FOR UPDATE;
 a:=dreamecho_commerce.require_billing_authority(t,r,c.authority_id);
 IF c.phase='APPLIED'AND c.evidence_hash=expected_hash THEN RETURN c.result_json||jsonb_build_object('replayed',true);END IF;
 IF c.phase<>'APPLYING'OR c.evidence_hash IS DISTINCT FROM expected_hash OR a.revision<>c.authority_revision OR a.configuration_hash IS DISTINCT FROM c.authority_json->>'ConfigurationHash'THEN RAISE EXCEPTION 'Armed original billing command required; unknown is original-only' USING ERRCODE='42501';END IF;
 e:=c.envelope_json::jsonb->'evidence';i:=e->'invoice';
 IF(e->>'expiresAt')::timestamptz<=clock_timestamp()OR NOT EXISTS(SELECT 1 FROM dreamecho_commerce.provider_billable_call_catalog x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.provider_call_id=c.provider_call_id AND dreamecho_commerce.billing_call_json(x)=c.call_json)THEN RAISE EXCEPTION 'Current independent billing proof and unchanged actual call required' USING ERRCODE='42501';END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('supplier-billing-receipt:'||t||':'||p||':'||r||':'||c.provider_call_id,0));
 IF e->>'state'='pending'THEN outcome:='reconciling';
 ELSE
  conflict_hash:=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(i));
  INSERT INTO dreamecho_commerce.provider_billing_invoice_bindings(tenant_id,region,supplier_key,billing_account_key,invoice_id,item_id,principal_id,provider_call_id,invoice_binding_hash)VALUES(t,r,a.supplier_key,a.billing_account_key,i->>'invoiceId',i->>'itemId',p,c.provider_call_id,dreamecho_commerce.billing_invoice_key_hash(a.supplier_key,a.billing_account_key,i->>'invoiceId',i->>'itemId'))ON CONFLICT(tenant_id,region,supplier_key,billing_account_key,invoice_id,item_id)DO NOTHING;
  SELECT b.provider_call_id INTO STRICT bound_call FROM dreamecho_commerce.provider_billing_invoice_bindings b WHERE(b.tenant_id,b.region,b.supplier_key,b.billing_account_key,b.invoice_id,b.item_id)=(t,r,a.supplier_key,a.billing_account_key,i->>'invoiceId',i->>'itemId');
  IF bound_call IS DISTINCT FROM c.provider_call_id THEN
   dispute_id:='de_dispute_'||substring(command_key FROM length('de_billingcommand_')+1);
   INSERT INTO dreamecho_commerce.cost_disputes(tenant_id,principal_id,region,instance_id,branch_id,dispute_id,usage_receipt_id,conflicting_item_hash,resolution_state,provider_receipt_record_id,billing_command_id,dispute_kind,disputed_provider_call_id,invoice_binding_hash)
   VALUES(t,p,r,c.call_json->>'instanceId',c.call_json->>'branchId',dispute_id,NULL,conflict_hash,'OPEN',NULL,command_key,'invoice_item_collision',c.provider_call_id,dreamecho_commerce.billing_invoice_key_hash(a.supplier_key,a.billing_account_key,i->>'invoiceId',i->>'itemId'))ON CONFLICT(tenant_id,principal_id,region,disputed_provider_call_id,conflicting_item_hash)WHERE dispute_kind='invoice_item_collision'DO NOTHING;outcome:='disputed';
  ELSE
  SELECT * INTO u FROM dreamecho_commerce.provider_usage_receipts WHERE tenant_id=t AND principal_id=p AND region=r AND provider_call_id=c.provider_call_id AND amount_basis='currency_minor'FOR UPDATE;
  SELECT x.envelope_json::jsonb->'evidence'->'invoice'INTO old_invoice FROM dreamecho_commerce.provider_billing_evidence x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.evidence_hash=u.billing_evidence_hash;
  IF u.receipt_record_id IS NULL THEN
   receipt_id:='de_usage_'||substring(command_key FROM length('de_billingcommand_')+1);
   INSERT INTO dreamecho_commerce.provider_usage_receipts(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id,usage_receipt_id,provider_id,provider_call_id,provider_item_id,cost_state,currency,amount_units,no_further_cost,finality_evidence_hash,price_version,call_origin,operation_id,amount_basis,minor_exponent,billing_evidence_hash)
   VALUES(t,p,r,c.call_json->>'instanceId',c.call_json->>'branchId',c.call_json->>'turnId',c.call_json->>'runId',receipt_id,a.supplier_key,c.provider_call_id,'call_total_v1','KNOWN',a.currency,(i->>'amountMinor')::numeric,true,i->>'documentHash','supplier_signed_call_total_v1',c.call_json->>'origin',c.call_json->>'operationId','currency_minor',a.minor_exponent,c.evidence_hash)RETURNING * INTO u;outcome:='known';
  ELSIF u.cost_state='KNOWN'AND u.provider_id=a.supplier_key AND u.currency=a.currency AND u.minor_exponent=a.minor_exponent AND old_invoice=i THEN outcome:='known';
  ELSE
   dispute_id:='de_dispute_'||substring(command_key FROM length('de_billingcommand_')+1);
   INSERT INTO dreamecho_commerce.cost_disputes(tenant_id,principal_id,region,instance_id,branch_id,dispute_id,usage_receipt_id,conflicting_item_hash,resolution_state,provider_receipt_record_id,billing_command_id)VALUES(t,p,r,u.instance_id,u.branch_id,dispute_id,u.usage_receipt_id,conflict_hash,'OPEN',u.receipt_record_id,command_key)ON CONFLICT(provider_receipt_record_id,conflicting_item_hash)WHERE billing_command_id IS NOT NULL DO NOTHING;outcome:='disputed';
  END IF;
  END IF;
 END IF;
 INSERT INTO dreamecho_commerce.provider_billing_evidence(tenant_id,principal_id,region,command_id,evidence_hash,provider_call_id,receipt_record_id,verification_basis,public_key_hash,configuration_hash,envelope_json)
 VALUES(t,p,r,command_key,c.evidence_hash,c.provider_call_id,u.receipt_record_id,'independent_ed25519_supplier_receipt',a.public_key_hash,a.configuration_hash,c.envelope_json)ON CONFLICT(tenant_id,principal_id,region,evidence_hash)DO NOTHING;
 result:=jsonb_build_object('providerCallId',c.provider_call_id,'evidenceHash',c.evidence_hash,'state',outcome,'replayed',false);
 UPDATE dreamecho_commerce.provider_billing_commands SET phase='APPLIED',result_json=result,updated_at=clock_timestamp(),next_poll_at=clock_timestamp()+CASE WHEN outcome='reconciling'THEN interval'5 minutes'ELSE interval'24 hours'END WHERE(tenant_id,principal_id,region,command_id)=(t,p,r,command_key);
 RETURN result;
END $$;
CREATE FUNCTION dreamecho_commerce.list_provider_billing_work(t text,r text,id text,lim integer)RETURNS TABLE(principal_id text,provider_call_id text)LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE a dreamecho_commerce.provider_billing_authorities%ROWTYPE;
BEGIN
 a:=dreamecho_commerce.require_billing_authority(t,r,id);
 IF lim NOT BETWEEN 1 AND 16 THEN RAISE EXCEPTION 'Bounded billing work required' USING ERRCODE='23514';END IF;
 RETURN QUERY SELECT x.principal_id::text,x.provider_call_id FROM dreamecho_commerce.provider_billable_call_catalog x
 LEFT JOIN LATERAL(SELECT c.phase,c.next_poll_at,c.created_at FROM dreamecho_commerce.provider_billing_commands c WHERE c.tenant_id=x.tenant_id AND c.principal_id=x.principal_id AND c.region=x.region AND c.provider_call_id=x.provider_call_id ORDER BY c.created_at DESC,c.command_id DESC LIMIT 1)c ON true
 WHERE x.tenant_id=t AND x.region=r AND x.provider_identity=a.provider_identity AND x.supplier_currency=a.currency AND x.call_origin=ANY(a.origins)
 AND(c.phase IS NULL OR(c.phase IN('APPLIED','FETCH_FAILED')AND c.next_poll_at<=clock_timestamp())OR(c.phase IN('FETCHING','STAGED')AND c.created_at<clock_timestamp()-interval'15 minutes'))
 ORDER BY coalesce(c.next_poll_at,x.consumed_at),x.provider_call_id LIMIT lim;
END $$;

-- The existing independent OPERATOR financial reader receives scalar columns
-- only, under its already installed tenant/region finance purpose grant (0061).
-- Historical signed costs remain readable after execution/billing grants expire.
GRANT SELECT(tenant_id,principal_id,region,receipt_record_id,provider_call_id,call_origin,currency,cost_state,amount_units,amount_basis,minor_exponent)ON dreamecho_commerce.provider_usage_receipts TO dreamecho_interaction_inspector;
GRANT SELECT(tenant_id,principal_id,region,provider_call_id,call_origin,supplier_currency)ON dreamecho_commerce.provider_billable_calls TO dreamecho_interaction_inspector;
GRANT SELECT(tenant_id,principal_id,region,provider_call_id,phase)ON dreamecho_commerce.provider_billing_commands TO dreamecho_interaction_inspector;
GRANT SELECT(tenant_id,principal_id,region,provider_receipt_record_id,disputed_provider_call_id,invoice_binding_hash,resolution_state)ON dreamecho_commerce.cost_disputes TO dreamecho_interaction_inspector;
GRANT SELECT(tenant_id,principal_id,region,provider_call_id,invoice_binding_hash)ON dreamecho_commerce.provider_billing_invoice_bindings TO dreamecho_interaction_inspector;
CREATE POLICY finance_metadata ON dreamecho_commerce.provider_billable_calls FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.finance_report_scope(tenant_id,region));
CREATE POLICY finance_metadata ON dreamecho_commerce.provider_billing_commands FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.finance_report_scope(tenant_id,region));
CREATE POLICY finance_metadata ON dreamecho_commerce.cost_disputes FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.finance_report_scope(tenant_id,region));
CREATE POLICY finance_metadata ON dreamecho_commerce.provider_billing_invoice_bindings FOR SELECT TO dreamecho_interaction_inspector USING(dreamecho_operations.finance_report_scope(tenant_id,region));
-- STABLE uses the parent financial report statement's snapshot for this entire
-- bounded source read. Disputed known originals remain immutable in storage;
-- their amount is excluded from uncontested known-cost aggregates.
CREATE FUNCTION dreamecho_commerce.inspect_provider_cost_rows(t text,r text)RETURNS TABLE(currency text,amount_basis text,minor_exponent integer,cost_state text,amount_units numeric)LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE uc integer;cc integer;bc integer;dc integer;ic integer;pc integer;payload jsonb;
BEGIN
 IF NOT dreamecho_operations.finance_report_scope(t,r)THEN RAISE EXCEPTION 'Existing independent finance purpose grant required' USING ERRCODE='42501';END IF;
 WITH u AS MATERIALIZED(SELECT u0.principal_id,u0.receipt_record_id,u0.provider_call_id,u0.currency,u0.cost_state,u0.amount_units,u0.amount_basis,u0.minor_exponent FROM dreamecho_commerce.provider_usage_receipts u0 WHERE u0.tenant_id=t AND u0.region=r LIMIT 25001),
 c AS MATERIALIZED(SELECT principal_id,provider_call_id,supplier_currency FROM dreamecho_commerce.provider_billable_calls WHERE tenant_id=t AND region=r LIMIT 25001),
 b AS MATERIALIZED(SELECT principal_id,provider_call_id,phase FROM dreamecho_commerce.provider_billing_commands WHERE tenant_id=t AND region=r LIMIT 25001),
 d AS MATERIALIZED(SELECT principal_id,provider_receipt_record_id,disputed_provider_call_id,invoice_binding_hash,resolution_state FROM dreamecho_commerce.cost_disputes WHERE tenant_id=t AND region=r LIMIT 25001),
 i AS MATERIALIZED(SELECT principal_id,provider_call_id,invoice_binding_hash FROM dreamecho_commerce.provider_billing_invoice_bindings WHERE tenant_id=t AND region=r LIMIT 25001),
 n AS MATERIALIZED(SELECT c.supplier_currency currency,'currency_minor'::text amount_basis,u.minor_exponent,
 CASE WHEN EXISTS(SELECT 1 FROM d WHERE((d.principal_id=c.principal_id AND(d.provider_receipt_record_id=u.receipt_record_id OR d.disputed_provider_call_id=c.provider_call_id))OR EXISTS(SELECT 1 FROM i WHERE i.principal_id=c.principal_id AND i.provider_call_id=c.provider_call_id AND i.invoice_binding_hash=d.invoice_binding_hash))AND d.resolution_state IN('OPEN','CONFIRMED'))THEN 'DISPUTED'
 WHEN u.receipt_record_id IS NOT NULL THEN 'KNOWN'
 WHEN EXISTS(SELECT 1 FROM b WHERE b.principal_id=c.principal_id AND b.provider_call_id=c.provider_call_id)THEN 'RECONCILING'ELSE 'UNKNOWN'END cost_state,u.amount_units
 FROM c LEFT JOIN u ON u.principal_id=c.principal_id AND u.provider_call_id=c.provider_call_id AND u.amount_basis='currency_minor'),
 p AS MATERIALIZED(SELECT u.currency,u.amount_basis,u.minor_exponent,u.cost_state,u.amount_units FROM u WHERE u.amount_basis='legacy_units'UNION ALL SELECT n.currency,n.amount_basis,n.minor_exponent,n.cost_state,n.amount_units FROM n LIMIT 25001)
 SELECT(SELECT count(*)FROM u),(SELECT count(*)FROM c),(SELECT count(*)FROM b),(SELECT count(*)FROM d),(SELECT count(*)FROM i),(SELECT count(*)FROM p),(SELECT coalesce(jsonb_agg(to_jsonb(p)),'[]'::jsonb)FROM p)INTO uc,cc,bc,dc,ic,pc,payload;
 IF greatest(uc,cc,bc,dc,ic,pc)>25000 THEN RAISE EXCEPTION 'Complete supplier cost source budget exceeded' USING ERRCODE='54000';END IF;
 RETURN QUERY SELECT x.currency,x.amount_basis,x.minor_exponent,x.cost_state,x.amount_units FROM jsonb_to_recordset(payload)AS x(currency text,amount_basis text,minor_exponent integer,cost_state text,amount_units numeric);
END $$;
GRANT CREATE ON SCHEMA dreamecho_commerce TO dreamecho_interaction_inspector;
ALTER FUNCTION dreamecho_commerce.inspect_provider_cost_rows(text,text)OWNER TO dreamecho_interaction_inspector;
REVOKE CREATE ON SCHEMA dreamecho_commerce FROM dreamecho_interaction_inspector;
REVOKE ALL ON FUNCTION dreamecho_commerce.inspect_provider_cost_rows(text,text)FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;

REVOKE ALL ON dreamecho_commerce.provider_billable_calls,dreamecho_commerce.provider_billing_authorities,dreamecho_commerce.provider_billing_commands,dreamecho_commerce.provider_billing_evidence,dreamecho_commerce.provider_billing_invoice_bindings FROM PUBLIC,dreamecho_core,dreamecho_runtime;
GRANT USAGE ON SEQUENCE dreamecho_commerce.provider_usage_receipts_receipt_record_id_seq,dreamecho_commerce.cost_disputes_dispute_record_id_seq TO dreamecho_core;
DROP POLICY billing_migration_receipt_identity ON dreamecho_commerce.provider_usage_receipts;
DROP POLICY billing_migration_dispute_identity ON dreamecho_commerce.cost_disputes;
DO $billing_function_grants$
DECLARE x record;
BEGIN
 FOR x IN SELECT p.oid::regprocedure signature,p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_commerce'AND p.proname IN('guard_billing_authority','billing_namespace_enabled','billing_invoice_key_hash','capture_provider_billable_call','require_billing_authority','billing_call_json','billing_authority_json','billing_command_json','begin_provider_billing','read_provider_billing','stage_provider_billing','arm_provider_billing','fail_provider_billing','guard_billing_receipt_origin','guard_billing_dispute_identity','guard_billing_dispute_update','append_provider_billing','list_provider_billing_work')LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_core,dreamecho_runtime',x.signature);
  IF x.proname=ANY(ARRAY['begin_provider_billing','read_provider_billing','stage_provider_billing','arm_provider_billing','fail_provider_billing','append_provider_billing','list_provider_billing_work'])THEN EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',x.signature);END IF;
 END LOOP;
END $billing_function_grants$;
RESET ROLE;
