-- Account-scoped author origins: no invented World/Memory source or run.
-- Scratch until Root installs the exact frozen source. No remote URL fetching.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_asset.authoring_asset_versions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL CHECK(asset_version BETWEEN 1 AND 256),
 origin_id dreamecho_identity.opaque_id NOT NULL CHECK(origin_id~'^de_assetorigin_'),origin_hash dreamecho_identity.digest NOT NULL,command_id dreamecho_identity.opaque_id NOT NULL,
 license_id dreamecho_identity.opaque_id NOT NULL,license_version dreamecho_identity.digest NOT NULL,
 object_version_id text NOT NULL UNIQUE CHECK(object_version_id~'^media_[0-9a-f]{64}$'),content_hash dreamecho_identity.digest NOT NULL,
 content_type text NOT NULL CHECK(content_type IN('image/png','image/jpeg','audio/mpeg','audio/wav','audio/ogg','audio/flac','audio/mp4','video/mp4','video/webm','video/ogg')),media_type text NOT NULL CHECK(media_type IN('IMAGE','AUDIO','VIDEO')),
 byte_count bigint NOT NULL CHECK(byte_count BETWEEN 1 AND 67108864),chunk_hashes text[]NOT NULL,private_metadata jsonb,
 created_at timestamptz NOT NULL,valid_until timestamptz NOT NULL CHECK(valid_until>created_at),
 PRIMARY KEY(tenant_id,principal_id,region,asset_id,asset_version),UNIQUE(tenant_id,principal_id,region,origin_id),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id)REFERENCES dreamecho_asset.assets,
 CHECK(private_metadata IS NULL OR(jsonb_typeof(private_metadata)='object'AND octet_length(private_metadata::text)<=40000)),
 CHECK(cardinality(chunk_hashes)=((byte_count+262143)/262144)::integer AND array_to_string(chunk_hashes,',')~'^sha256:[0-9a-f]{64}(,sha256:[0-9a-f]{64})*$')
);
CREATE TABLE dreamecho_asset.authoring_asset_states(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,
 origin_id dreamecho_identity.opaque_id NOT NULL,origin_hash dreamecho_identity.digest NOT NULL,
 license_id dreamecho_identity.opaque_id NOT NULL,license_version dreamecho_identity.digest NOT NULL,
 object_version_id text NOT NULL,content_hash dreamecho_identity.digest NOT NULL,content_type text NOT NULL,media_type text NOT NULL,byte_count bigint NOT NULL,chunk_hashes text[]NOT NULL,
 valid_until timestamptz NOT NULL,reviewed_until timestamptz,review_state text NOT NULL CHECK(review_state IN('unreviewed','approved','rejected','revoked')),
 lifecycle text NOT NULL CHECK(lifecycle IN('ACTIVE','BLOCKED','ERASED')),governance_epoch dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 PRIMARY KEY(tenant_id,principal_id,region,asset_id,asset_version),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version)REFERENCES dreamecho_asset.authoring_asset_versions,
 CHECK((review_state='approved')=(reviewed_until IS NOT NULL))
);
CREATE TABLE dreamecho_asset.authoring_upload_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 command_id dreamecho_identity.opaque_id NOT NULL,idempotency_key text NOT NULL CHECK(idempotency_key~'^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,command_id),UNIQUE(tenant_id,principal_id,region,idempotency_key),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version)REFERENCES dreamecho_asset.authoring_asset_versions
);
CREATE TABLE dreamecho_asset.authoring_asset_bindings(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 binding_id dreamecho_identity.opaque_id NOT NULL CHECK(binding_id~'^de_assetbinding_'),asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,origin_hash dreamecho_identity.digest NOT NULL,
 target_json jsonb NOT NULL,binding_json jsonb NOT NULL CHECK(jsonb_typeof(binding_json)='object'AND octet_length(binding_json::text)<=8192),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,binding_id),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version)REFERENCES dreamecho_asset.authoring_asset_versions,
 CHECK(binding_json->'target'=target_json AND binding_json->>'bindingId'=binding_id AND binding_json->>'assetId'=asset_id AND(binding_json->>'assetVersion')::bigint=asset_version AND binding_json->>'originHash'=origin_hash)
);
CREATE TABLE dreamecho_asset.authoring_review_tickets(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 ticket_id dreamecho_identity.opaque_id NOT NULL CHECK(ticket_id~'^de_reviewticket_'),reviewer_principal_id dreamecho_identity.opaque_id NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,origin_hash dreamecho_identity.digest NOT NULL,license_version dreamecho_identity.digest NOT NULL,
 submitted_session_epoch dreamecho_identity.safe_counter NOT NULL,submitted_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(submitted_authorization_version>0),
 ticket_json jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,ticket_id),UNIQUE(tenant_id,region,ticket_id),
 FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version)REFERENCES dreamecho_asset.authoring_asset_versions,
 FOREIGN KEY(tenant_id,reviewer_principal_id,region)REFERENCES dreamecho_identity.principals,
 CHECK(ticket_json->>'ticketId'=ticket_id AND ticket_json->>'reviewerPrincipalId'=reviewer_principal_id AND ticket_json->>'originHash'=origin_hash AND ticket_json->>'licenseVersion'=license_version AND ticket_json->'consent'='true'::jsonb)
);
CREATE TABLE dreamecho_asset.authoring_review_decisions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,ticket_id dreamecho_identity.opaque_id NOT NULL,
 reviewer_principal_id dreamecho_identity.opaque_id NOT NULL,reviewer_session_epoch dreamecho_identity.safe_counter NOT NULL,reviewer_authorization_version dreamecho_identity.safe_counter NOT NULL CHECK(reviewer_authorization_version>0),
 decision text NOT NULL CHECK(decision IN('approve','reject','revoke')),evidence_hash dreamecho_identity.digest NOT NULL,valid_until timestamptz NOT NULL,decision_json jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,ticket_id,decision),
 FOREIGN KEY(tenant_id,principal_id,region,ticket_id)REFERENCES dreamecho_asset.authoring_review_tickets
);
CREATE TABLE dreamecho_asset.authoring_playtest_shares(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,binding_id dreamecho_identity.opaque_id NOT NULL,
 grant_id dreamecho_identity.opaque_id NOT NULL,viewer_principal_id dreamecho_identity.opaque_id NOT NULL,expires_at timestamptz NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,binding_id,grant_id),
 FOREIGN KEY(tenant_id,principal_id,region,binding_id)REFERENCES dreamecho_asset.authoring_asset_bindings,
 FOREIGN KEY(tenant_id,principal_id,region,grant_id)REFERENCES dreamecho_content.private_playtest_grants,
 FOREIGN KEY(tenant_id,viewer_principal_id,region)REFERENCES dreamecho_identity.principals
);
CREATE TABLE dreamecho_asset.authoring_asset_erasures(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,
 object_version_id text NOT NULL,physical_state text NOT NULL CHECK(physical_state IN('PENDING','ERASED')),acknowledged_at timestamptz,
 PRIMARY KEY(tenant_id,principal_id,region,asset_id,asset_version),FOREIGN KEY(tenant_id,principal_id,region,asset_id,asset_version)REFERENCES dreamecho_asset.authoring_asset_versions,
 CHECK((physical_state='ERASED')=(acknowledged_at IS NOT NULL))
);
DO $owner$DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['authoring_asset_versions','authoring_asset_states','authoring_upload_commands','authoring_asset_bindings','authoring_review_tickets','authoring_review_decisions','authoring_playtest_shares','authoring_asset_erasures']LOOP
 EXECUTE format('ALTER TABLE dreamecho_asset.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_asset.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY authoring_owner ON dreamecho_asset.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
 EXECUTE format('REVOKE ALL ON dreamecho_asset.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_asset.%I TO dreamecho_core',n);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['authoring_upload_commands','authoring_asset_bindings','authoring_review_tickets','authoring_review_decisions','authoring_playtest_shares']LOOP EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_asset.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);END LOOP;
END $owner$;
GRANT UPDATE ON dreamecho_asset.authoring_asset_states,dreamecho_asset.authoring_asset_versions,dreamecho_asset.authoring_asset_erasures TO dreamecho_core;
-- FOR SHARE in the actual AUTHOR share command needs one UPDATE column.
-- The immutable binding trigger rejects every real UPDATE/DELETE.
GRANT UPDATE(binding_id) ON dreamecho_asset.authoring_asset_bindings TO dreamecho_core;
CREATE POLICY authoring_ticket_reviewer ON dreamecho_asset.authoring_review_tickets FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));
CREATE POLICY authoring_decision_reviewer ON dreamecho_asset.authoring_review_decisions FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));
CREATE POLICY authoring_decision_writer ON dreamecho_asset.authoring_review_decisions FOR INSERT TO dreamecho_core WITH CHECK(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));

CREATE FUNCTION dreamecho_content.authoring_asset_target_current(t text,p text,r text,target jsonb)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r),false)THEN RETURN false;END IF;
 IF target->>'kind'='character'THEN RETURN EXISTS(SELECT 1 FROM dreamecho_content.character_revisions v JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash)WHERE(v.tenant_id,v.principal_id,v.region,v.character_asset_id,v.revision,v.content_hash,v.status,b.body_state)=(t,p,r,target->>'id',(target->>'revision')::bigint,target->>'contentHash','active','ACTIVE')AND NOT EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions s WHERE(s.tenant_id,s.principal_id,s.region,s.content_hash)=(t,p,r,v.content_hash))AND dreamecho_content.generation_revision_erased_at(t,p,r,'character_revision',v.character_asset_id,v.revision)IS NULL);END IF;
 IF target->>'kind'='world'THEN RETURN EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions v JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash)WHERE(v.tenant_id,v.principal_id,v.region,v.package_id,v.revision,v.content_hash,b.body_state)=(t,p,r,target->>'id',(target->>'revision')::bigint,target->>'contentHash','ACTIVE')AND EXISTS(SELECT 1 FROM jsonb_array_elements(b.definition_json::jsonb->'scenes')s WHERE s->>'sceneId'=target->>'sceneId')AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions s WHERE(s.tenant_id,s.principal_id,s.region,s.content_hash)=(t,p,r,v.content_hash))AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions s WHERE(s.tenant_id,s.principal_id,s.region,s.package_id,s.revision)=(t,p,r,v.package_id,v.revision))AND dreamecho_content.generation_revision_erased_at(t,p,r,'world_draft_revision',v.package_id,v.revision)IS NULL);END IF;RETURN false;
END $$;
CREATE FUNCTION dreamecho_asset.guard_authoring_asset_binding_v2()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF dreamecho_content.authoring_asset_target_current(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.target_json)IS NOT TRUE OR NOT EXISTS(SELECT 1 FROM dreamecho_asset.authoring_asset_states s WHERE(s.tenant_id,s.principal_id,s.region,s.asset_id,s.asset_version,s.origin_hash,s.lifecycle)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id,NEW.asset_version,NEW.origin_hash,'ACTIVE'))THEN RAISE EXCEPTION 'Real saved Content revision and owned origin required' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_binding_guard BEFORE INSERT ON dreamecho_asset.authoring_asset_bindings FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_authoring_asset_binding_v2();

-- Author consent is an immutable ticket to one actual reviewer, never a target
-- owner credential or permission to SET the current principal to that author.
CREATE FUNCTION dreamecho_asset.authoring_subject_current_v2(t text,p text,r text,required_role text,epoch bigint,auth bigint)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.principal_id,c.region,c.session_epoch,c.authorization_version,c.active,m.role_name)=(t,p,r,epoch,auth,true,required_role)AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp())
$$;
CREATE FUNCTION dreamecho_asset.submit_authoring_review_v2(t text,p text,r text,ticket jsonb,epoch bigint,auth bigint)RETURNS void LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE existing jsonb;n integer;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r),false)OR NOT dreamecho_asset.authoring_subject_current_v2(t,p,r,'AUTHOR',epoch,auth)OR ticket->'consent'IS DISTINCT FROM 'true'::jsonb THEN RAISE EXCEPTION 'Actual consenting author required' USING ERRCODE='42501';END IF;
 PERFORM 1 FROM dreamecho_asset.authoring_asset_states s WHERE(s.tenant_id,s.principal_id,s.region,s.asset_id,s.asset_version,s.origin_hash,s.license_version,s.lifecycle)=(t,p,r,ticket->>'assetId',(ticket->>'assetVersion')::bigint,ticket->>'originHash',ticket->>'licenseVersion','ACTIVE')FOR SHARE;IF NOT FOUND THEN RAISE EXCEPTION 'Exact current author origin required' USING ERRCODE='42501';END IF;
 SELECT x.ticket_json INTO existing FROM dreamecho_asset.authoring_review_tickets x WHERE(x.tenant_id,x.principal_id,x.region,x.ticket_id)=(t,p,r,ticket->>'ticketId');IF FOUND THEN IF existing IS DISTINCT FROM ticket THEN RAISE EXCEPTION 'Review original conflict' USING ERRCODE='23505';END IF;RETURN;END IF;
 SELECT count(*)INTO n FROM dreamecho_asset.authoring_review_tickets x WHERE(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)=(t,p,r,ticket->>'assetId',(ticket->>'assetVersion')::bigint);IF n>=32 THEN RAISE EXCEPTION 'Author review ticket budget exceeded' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_asset.authoring_review_tickets(tenant_id,principal_id,region,ticket_id,reviewer_principal_id,asset_id,asset_version,origin_hash,license_version,submitted_session_epoch,submitted_authorization_version,ticket_json)VALUES(t,p,r,ticket->>'ticketId',ticket->>'reviewerPrincipalId',ticket->>'assetId',(ticket->>'assetVersion')::bigint,ticket->>'originHash',ticket->>'licenseVersion',epoch,auth,ticket);
END $$;

-- Narrow metadata/body access is granted only while the actual current reviewer
-- holds this author's exact explicit ticket. Runtime/PLAYER gets no evidence.
CREATE POLICY authoring_ticket_function ON dreamecho_asset.authoring_review_tickets FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));
CREATE POLICY authoring_review_body_function ON dreamecho_asset.authoring_asset_versions FOR SELECT TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_asset.authoring_review_tickets t WHERE(t.tenant_id,t.principal_id,t.region,t.asset_id,t.asset_version)=(authoring_asset_versions.tenant_id,authoring_asset_versions.principal_id,authoring_asset_versions.region,authoring_asset_versions.asset_id,authoring_asset_versions.asset_version)AND dreamecho_operations.context_matches(t.tenant_id,t.reviewer_principal_id,t.region)));
CREATE POLICY authoring_review_state_function ON dreamecho_asset.authoring_asset_states TO dreamecho_migration_owner USING(EXISTS(SELECT 1 FROM dreamecho_asset.authoring_review_tickets t WHERE(t.tenant_id,t.principal_id,t.region,t.asset_id,t.asset_version)=(authoring_asset_states.tenant_id,authoring_asset_states.principal_id,authoring_asset_states.region,authoring_asset_states.asset_id,authoring_asset_states.asset_version)AND dreamecho_operations.context_matches(t.tenant_id,t.reviewer_principal_id,t.region)))WITH CHECK(EXISTS(SELECT 1 FROM dreamecho_asset.authoring_review_tickets t WHERE(t.tenant_id,t.principal_id,t.region,t.asset_id,t.asset_version)=(authoring_asset_states.tenant_id,authoring_asset_states.principal_id,authoring_asset_states.region,authoring_asset_states.asset_id,authoring_asset_states.asset_version)AND dreamecho_operations.context_matches(t.tenant_id,t.reviewer_principal_id,t.region)));
CREATE POLICY authoring_review_decision_function ON dreamecho_asset.authoring_review_decisions TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,reviewer_principal_id,region));
CREATE POLICY authoring_review_identity_session ON dreamecho_identity.session_controls FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR EXISTS(SELECT 1 FROM dreamecho_asset.authoring_review_tickets t WHERE(t.tenant_id,t.principal_id,t.region)=(session_controls.tenant_id,session_controls.principal_id,session_controls.region)AND dreamecho_operations.context_matches(t.tenant_id,t.reviewer_principal_id,t.region)));
CREATE POLICY authoring_review_identity_member ON dreamecho_identity.memberships FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)OR EXISTS(SELECT 1 FROM dreamecho_asset.authoring_review_tickets t WHERE(t.tenant_id,t.principal_id,t.region)=(memberships.tenant_id,memberships.principal_id,memberships.region)AND dreamecho_operations.context_matches(t.tenant_id,t.reviewer_principal_id,t.region)));

CREATE FUNCTION dreamecho_asset.read_authoring_review_v2(t text,reviewer text,r text,id text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE ticket dreamecho_asset.authoring_review_tickets%ROWTYPE;v dreamecho_asset.authoring_asset_versions%ROWTYPE;state_name text;issued timestamptz=clock_timestamp();expiry timestamptz;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,reviewer,r),false)OR NOT EXISTS(SELECT 1 FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.principal_id,c.region,c.active,m.role_name)=(t,reviewer,r,true,'OPERATOR')AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp())THEN RAISE EXCEPTION 'Actual current OPERATOR reviewer required' USING ERRCODE='42501';END IF;
 SELECT *INTO ticket FROM dreamecho_asset.authoring_review_tickets x WHERE(x.tenant_id,x.reviewer_principal_id,x.region,x.ticket_id)=(t,reviewer,r,id);IF NOT FOUND THEN RAISE EXCEPTION 'Explicit author ticket unavailable' USING ERRCODE='42501';END IF;
 -- Retain both real identities in deterministic principal order. Neither row
 -- changes the caller's actor, tenant, principal or authorization subject.
 PERFORM c.principal_id FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)WHERE(c.tenant_id,c.region)=(t,r)AND c.principal_id IN(reviewer,ticket.principal_id)AND c.active AND m.authorization_version=c.authorization_version AND m.valid_until>clock_timestamp()AND((c.principal_id=reviewer AND m.role_name='OPERATOR')OR(c.principal_id=ticket.principal_id AND m.role_name='AUTHOR'))ORDER BY c.principal_id,m.role_name FOR SHARE OF c,m;
 SELECT *INTO v FROM dreamecho_asset.authoring_asset_versions x WHERE(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version,x.origin_hash,x.license_version)=(t,ticket.principal_id,r,ticket.asset_id,ticket.asset_version,ticket.origin_hash,ticket.license_version)AND x.private_metadata IS NOT NULL;
 SELECT s.review_state INTO state_name FROM dreamecho_asset.authoring_asset_states s WHERE(s.tenant_id,s.principal_id,s.region,s.asset_id,s.asset_version,s.lifecycle)=(t,ticket.principal_id,r,ticket.asset_id,ticket.asset_version,'ACTIVE');
 IF v.asset_id IS NULL OR state_name IS NULL OR NOT dreamecho_asset.authoring_subject_current_v2(t,ticket.principal_id,r,'AUTHOR',ticket.submitted_session_epoch,ticket.submitted_authorization_version)THEN RAISE EXCEPTION 'Current consenting author origin unavailable' USING ERRCODE='42501';END IF;
 SELECT least(issued+interval '15 seconds',v.valid_until,min(m.valid_until))INTO expiry FROM dreamecho_identity.memberships m WHERE(m.tenant_id,m.region)=(t,r)AND((m.principal_id=reviewer AND m.role_name='OPERATOR')OR(m.principal_id=ticket.principal_id AND m.role_name='AUTHOR'));IF expiry<=clock_timestamp()THEN RAISE EXCEPTION 'Review metadata lease unavailable' USING ERRCODE='42501';END IF;
 RETURN jsonb_build_object('ticket',ticket.ticket_json,'ownerPrincipalId',ticket.principal_id,'contentHash',v.content_hash,'rights',v.private_metadata->'rights','state',state_name,'lease',jsonb_build_object('issuedAt',issued,'expiresAt',expiry,'maxAgeMs',floor(extract(epoch FROM expiry-issued)*1000)::bigint));
END $$;
CREATE FUNCTION dreamecho_asset.decide_authoring_review_v2(t text,reviewer text,r text,decision jsonb,epoch bigint,auth bigint)RETURNS void LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE ticket dreamecho_asset.authoring_review_tickets%ROWTYPE;state dreamecho_asset.authoring_asset_states%ROWTYPE;record jsonb;old jsonb;wanted text;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,reviewer,r),false)OR NOT dreamecho_asset.authoring_subject_current_v2(t,reviewer,r,'OPERATOR',epoch,auth)THEN RAISE EXCEPTION 'Actual current OPERATOR required' USING ERRCODE='42501';END IF;
 SELECT *INTO ticket FROM dreamecho_asset.authoring_review_tickets x WHERE(x.tenant_id,x.reviewer_principal_id,x.region,x.ticket_id)=(t,reviewer,r,decision->>'ticketId')FOR SHARE;
 IF NOT FOUND OR ticket.principal_id IS DISTINCT FROM decision->>'targetOwnerPrincipalId'THEN RAISE EXCEPTION 'Exact explicitly submitted target owner required' USING ERRCODE='42501';END IF;
 record=dreamecho_asset.read_authoring_review_v2(t,reviewer,r,ticket.ticket_id);
 IF decision->>'evidenceHash'IS DISTINCT FROM 'sha256:'||encode(sha256(convert_to(record#>>'{rights,evidence}','UTF8')),'hex')OR(decision->>'validUntil')::timestamptz> (record#>>'{rights,validUntil}')::timestamptz OR(decision->>'validUntil')::timestamptz<=clock_timestamp()THEN RAISE EXCEPTION 'Exact original evidence and bounded rights expiry required' USING ERRCODE='23514';END IF;
 SELECT d.decision_json INTO old FROM dreamecho_asset.authoring_review_decisions d WHERE(d.tenant_id,d.principal_id,d.region,d.ticket_id,d.decision)=(t,ticket.principal_id,r,ticket.ticket_id,decision->>'decision');IF FOUND THEN IF old IS DISTINCT FROM decision THEN RAISE EXCEPTION 'Review decision original conflict' USING ERRCODE='23505';END IF;RETURN;END IF;
 SELECT *INTO state FROM dreamecho_asset.authoring_asset_states s WHERE(s.tenant_id,s.principal_id,s.region,s.asset_id,s.asset_version)=(t,ticket.principal_id,r,ticket.asset_id,ticket.asset_version)FOR UPDATE;
 wanted=CASE decision->>'decision'WHEN'approve'THEN'approved'WHEN'reject'THEN'rejected'WHEN'revoke'THEN'revoked'END;
 IF wanted IS NULL OR state.lifecycle<>'ACTIVE'OR(wanted IN('approved','rejected')AND state.review_state<>'unreviewed')OR(wanted='revoked'AND state.review_state<>'approved')THEN RAISE EXCEPTION 'Review state cannot be revived or silently extended' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_asset.authoring_review_decisions(tenant_id,principal_id,region,ticket_id,reviewer_principal_id,reviewer_session_epoch,reviewer_authorization_version,decision,evidence_hash,valid_until,decision_json)VALUES(t,ticket.principal_id,r,ticket.ticket_id,reviewer,epoch,auth,decision->>'decision',decision->>'evidenceHash',(decision->>'validUntil')::timestamptz,decision);
 UPDATE dreamecho_asset.authoring_asset_states SET review_state=wanted,reviewed_until=CASE WHEN wanted='approved'THEN(decision->>'validUntil')::timestamptz END,governance_epoch=governance_epoch+1 WHERE(tenant_id,principal_id,region,asset_id,asset_version)=(t,ticket.principal_id,r,ticket.asset_id,ticket.asset_version);
END $$;

CREATE FUNCTION dreamecho_asset.share_authoring_asset_v2(t text,p text,r text,binding text,gid text,until_time timestamptz)RETURNS void LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE b dreamecho_asset.authoring_asset_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;old timestamptz;n integer;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r),false)THEN RAISE EXCEPTION 'Author share required' USING ERRCODE='42501';END IF;
 SELECT *INTO b FROM dreamecho_asset.authoring_asset_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.binding_id)=(t,p,r,binding)FOR SHARE;
 SELECT *INTO g FROM dreamecho_content.private_playtest_grants x WHERE(x.tenant_id,x.principal_id,x.region,x.grant_id)=(t,p,r,gid)AND dreamecho_content.private_playtest_active(t,p,r,gid,x.viewer_principal_id)FOR SHARE;
 IF b.binding_id IS NULL OR g.grant_id IS NULL OR until_time<=clock_timestamp()OR until_time>g.expires_at OR dreamecho_content.authoring_asset_target_current(t,p,r,b.target_json)IS NOT TRUE THEN RAISE EXCEPTION 'Real current author target/grant required' USING ERRCODE='42501';END IF;
 IF NOT((b.target_json->>'kind'='world'AND(b.target_json->>'id',(b.target_json->>'revision')::bigint,b.target_json->>'contentHash')=(g.package_id,g.revision,g.content_hash))OR(b.target_json->>'kind'='character'AND EXISTS(SELECT 1 FROM jsonb_array_elements(g.character_ancestors)a WHERE(a->>'CharacterAssetID',(a->>'Revision')::bigint,a->>'ContentHash')=(b.target_json->>'id',(b.target_json->>'revision')::bigint,b.target_json->>'contentHash'))))THEN RAISE EXCEPTION 'Binding is outside this exact Content grant' USING ERRCODE='42501';END IF;
 PERFORM 1 FROM dreamecho_asset.authoring_asset_states s WHERE(s.tenant_id,s.principal_id,s.region,s.asset_id,s.asset_version,s.origin_hash,s.lifecycle,s.review_state)=(t,p,r,b.asset_id,b.asset_version,b.origin_hash,'ACTIVE','approved')AND least(s.valid_until,s.reviewed_until)>=until_time FOR SHARE;IF NOT FOUND THEN RAISE EXCEPTION 'Reviewed exact author license required' USING ERRCODE='42501';END IF;
 SELECT x.expires_at INTO old FROM dreamecho_asset.authoring_playtest_shares x WHERE(x.tenant_id,x.principal_id,x.region,x.binding_id,x.grant_id)=(t,p,r,binding,gid);IF FOUND THEN IF old IS DISTINCT FROM until_time THEN RAISE EXCEPTION 'Share original conflict' USING ERRCODE='23505';END IF;RETURN;END IF;
 SELECT count(*)INTO n FROM dreamecho_asset.authoring_playtest_shares x JOIN dreamecho_asset.authoring_asset_bindings v USING(tenant_id,principal_id,region,binding_id)WHERE(x.tenant_id,x.principal_id,x.region,x.grant_id,v.target_json->>'sceneId')=(t,p,r,gid,b.target_json->>'sceneId');IF n>=64 THEN RAISE EXCEPTION 'Scene media share history budget exceeded' USING ERRCODE='23514';END IF;
 INSERT INTO dreamecho_asset.authoring_playtest_shares(tenant_id,principal_id,region,binding_id,grant_id,viewer_principal_id,expires_at)VALUES(t,p,r,binding,gid,g.viewer_principal_id,until_time);
END $$;

CREATE FUNCTION dreamecho_asset.sync_authoring_asset_lifecycle_v2()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.lifecycle IS NOT DISTINCT FROM OLD.lifecycle THEN RETURN NEW;END IF;
 UPDATE dreamecho_asset.authoring_asset_states SET lifecycle=NEW.lifecycle,governance_epoch=governance_epoch+1 WHERE(tenant_id,principal_id,region,asset_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id)AND lifecycle<>'ERASED';
 IF NEW.lifecycle='ERASED'THEN
  UPDATE dreamecho_asset.authoring_asset_versions SET private_metadata=NULL WHERE(tenant_id,principal_id,region,asset_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id);
  INSERT INTO dreamecho_asset.authoring_asset_erasures(tenant_id,principal_id,region,asset_id,asset_version,object_version_id,physical_state)SELECT tenant_id,principal_id,region,asset_id,asset_version,object_version_id,'PENDING'FROM dreamecho_asset.authoring_asset_versions WHERE(tenant_id,principal_id,region,asset_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id)ON CONFLICT DO NOTHING;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_lifecycle_sync AFTER UPDATE OF lifecycle ON dreamecho_asset.assets FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.sync_authoring_asset_lifecycle_v2();
CREATE TRIGGER authoring_version_immutable BEFORE UPDATE OR DELETE ON dreamecho_asset.authoring_asset_versions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('private_metadata');
CREATE FUNCTION dreamecho_asset.guard_authoring_metadata_erasure_v2()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.private_metadata IS DISTINCT FROM OLD.private_metadata AND(NEW.private_metadata IS NOT NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_asset.assets a WHERE(a.tenant_id,a.principal_id,a.region,a.asset_id,a.lifecycle)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id,'ERASED')))THEN RAISE EXCEPTION 'Private author evidence only clears under its actual asset erase' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_metadata_erase_guard BEFORE UPDATE ON dreamecho_asset.authoring_asset_versions FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_authoring_metadata_erasure_v2();

-- Runtime bridge and independent Asset-use lineage are appended below before
-- final freeze. Cosmetic revocation never revokes the World/text ingress.


-- Account origin and World-derived versions cannot reuse one logical identity.
CREATE FUNCTION dreamecho_asset.guard_authoring_version_kind_v2()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_TABLE_NAME='media_versions'THEN
  IF EXISTS(SELECT 1 FROM dreamecho_asset.authoring_asset_versions v WHERE(v.tenant_id,v.principal_id,v.region,v.asset_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id))THEN RAISE EXCEPTION 'Author account origin is distinct from World-derived media' USING ERRCODE='23514';END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM dreamecho_asset.media_versions v WHERE(v.tenant_id,v.principal_id,v.region,v.asset_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id))THEN RAISE EXCEPTION 'World-derived media cannot become an account origin' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_version_kind_guard BEFORE INSERT ON dreamecho_asset.media_versions FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_authoring_version_kind_v2();
CREATE TRIGGER authoring_origin_kind_guard BEFORE INSERT ON dreamecho_asset.authoring_asset_versions FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_authoring_version_kind_v2();
CREATE FUNCTION dreamecho_asset.guard_authoring_review_decision_v2()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE ticket dreamecho_asset.authoring_review_tickets%ROWTYPE;review jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.reviewer_principal_id,NEW.region),false)OR NEW.creation_xid IS DISTINCT FROM pg_current_xact_id()OR NOT dreamecho_asset.authoring_subject_current_v2(NEW.tenant_id,NEW.reviewer_principal_id,NEW.region,'OPERATOR',NEW.reviewer_session_epoch,NEW.reviewer_authorization_version)THEN RAISE EXCEPTION 'Actual current reviewer proof required' USING ERRCODE='42501';END IF;
 SELECT *INTO ticket FROM dreamecho_asset.authoring_review_tickets t WHERE(t.tenant_id,t.principal_id,t.region,t.ticket_id,t.reviewer_principal_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.ticket_id,NEW.reviewer_principal_id);
 IF NOT FOUND OR(NEW.decision_json->>'ticketId',NEW.decision_json->>'targetOwnerPrincipalId',NEW.decision_json->>'decision',NEW.decision_json->>'evidenceHash',(NEW.decision_json->>'validUntil')::timestamptz)IS DISTINCT FROM(NEW.ticket_id,NEW.principal_id,NEW.decision,NEW.evidence_hash,NEW.valid_until)THEN RAISE EXCEPTION 'Exact submitted author target and immutable decision required' USING ERRCODE='23514';END IF;
 review=dreamecho_asset.read_authoring_review_v2(NEW.tenant_id,NEW.reviewer_principal_id,NEW.region,NEW.ticket_id);
 IF NEW.evidence_hash IS DISTINCT FROM 'sha256:'||encode(sha256(convert_to(review#>>'{rights,evidence}','UTF8')),'hex')OR NEW.valid_until>(review#>>'{rights,validUntil}')::timestamptz OR NEW.valid_until<=clock_timestamp()THEN RAISE EXCEPTION 'Exact real evidence and bounded current rights required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_review_decision_guard BEFORE INSERT ON dreamecho_asset.authoring_review_decisions FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_authoring_review_decision_v2();
CREATE FUNCTION dreamecho_asset.guard_authoring_asset_state_v2()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE v dreamecho_asset.authoring_asset_versions%ROWTYPE;wanted text;
BEGIN
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Author origin audit state cannot disappear' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT'THEN
  SELECT *INTO v FROM dreamecho_asset.authoring_asset_versions x WHERE(x.tenant_id,x.principal_id,x.region,x.asset_id,x.asset_version)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id,NEW.asset_version);
  IF NEW.lifecycle<>'ACTIVE'OR NEW.governance_epoch<>0 OR NEW.review_state<>'unreviewed'OR NEW.reviewed_until IS NOT NULL OR(NEW.origin_id,NEW.origin_hash,NEW.license_id,NEW.license_version,NEW.object_version_id,NEW.content_hash,NEW.content_type,NEW.media_type,NEW.byte_count,NEW.chunk_hashes,NEW.valid_until)IS DISTINCT FROM(v.origin_id,v.origin_hash,v.license_id,v.license_version,v.object_version_id,v.content_hash,v.content_type,v.media_type,v.byte_count,v.chunk_hashes,v.valid_until)THEN RAISE EXCEPTION 'Initial account origin must mirror real uploaded metadata without playback approval' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 IF(to_jsonb(NEW)-ARRAY['lifecycle','review_state','reviewed_until','governance_epoch'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['lifecycle','review_state','reviewed_until','governance_epoch'])OR NEW.governance_epoch<>OLD.governance_epoch+1 OR(OLD.lifecycle='ERASED'AND NEW.lifecycle<>'ERASED')OR(OLD.lifecycle='BLOCKED'AND NEW.lifecycle='ACTIVE')THEN RAISE EXCEPTION 'Author origin identity and irreversible lifecycle required' USING ERRCODE='23514';END IF;
 IF NEW.lifecycle IS DISTINCT FROM OLD.lifecycle THEN
  IF(NEW.review_state,NEW.reviewed_until)IS DISTINCT FROM(OLD.review_state,OLD.reviewed_until)OR NOT EXISTS(SELECT 1 FROM dreamecho_asset.assets a WHERE(a.tenant_id,a.principal_id,a.region,a.asset_id,a.lifecycle)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id,NEW.lifecycle))THEN RAISE EXCEPTION 'Origin lifecycle follows the original Asset command' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 wanted=CASE NEW.review_state WHEN'approved'THEN'approve'WHEN'rejected'THEN'reject'WHEN'revoked'THEN'revoke'END;
 IF wanted IS NULL OR(NEW.review_state IN('approved','rejected')AND OLD.review_state<>'unreviewed')OR(NEW.review_state='revoked'AND OLD.review_state<>'approved')OR NOT EXISTS(SELECT 1 FROM dreamecho_asset.authoring_review_decisions d JOIN dreamecho_asset.authoring_review_tickets t USING(tenant_id,principal_id,region,ticket_id)WHERE(d.tenant_id,d.principal_id,d.region,t.asset_id,t.asset_version,d.decision,d.creation_xid)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id,NEW.asset_version,wanted,pg_current_xact_id())AND dreamecho_operations.context_matches(d.tenant_id,d.reviewer_principal_id,d.region)AND(NEW.review_state<>'approved'OR d.valid_until=NEW.reviewed_until))THEN RAISE EXCEPTION 'Actual same-transaction OPERATOR ticket decision required' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_asset_state_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_asset.authoring_asset_states FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_authoring_asset_state_v2();
CREATE TRIGGER authoring_erasure_identity BEFORE UPDATE OR DELETE ON dreamecho_asset.authoring_asset_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except('physical_state','acknowledged_at');
CREATE FUNCTION dreamecho_asset.guard_authoring_erasure_ack_v2()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.physical_state IS DISTINCT FROM OLD.physical_state AND(OLD.physical_state<>'PENDING'OR NEW.physical_state<>'ERASED'OR NEW.acknowledged_at IS NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_asset.assets a WHERE(a.tenant_id,a.principal_id,a.region,a.asset_id,a.lifecycle)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.asset_id,'ERASED')))THEN RAISE EXCEPTION 'Only original logically erased objects can acknowledge physical erasure' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_erasure_ack_guard BEFORE UPDATE ON dreamecho_asset.authoring_asset_erasures FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_authoring_erasure_ack_v2();


-- Natural operation IDs are owner-scoped original keys. Their exact RAW JSON
-- (including timestamp strings) is fingerprinted, never a re-marshaled struct.
CREATE TABLE dreamecho_asset.authoring_mutation_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 mutation_kind text NOT NULL CHECK(mutation_kind IN('binding','share','review_ticket','review_decision')),original_key text NOT NULL CHECK(length(original_key)BETWEEN 1 AND 256),
 request_fingerprint dreamecho_identity.digest NOT NULL,request_json jsonb NOT NULL CHECK(jsonb_typeof(request_json)='object'AND octet_length(request_json::text)<=16384),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,mutation_kind,original_key)
);
ALTER TABLE dreamecho_asset.authoring_mutation_commands ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_asset.authoring_mutation_commands FORCE ROW LEVEL SECURITY;
CREATE POLICY authoring_mutation_owner ON dreamecho_asset.authoring_mutation_commands TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region));
REVOKE ALL ON dreamecho_asset.authoring_mutation_commands FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;GRANT SELECT,INSERT ON dreamecho_asset.authoring_mutation_commands TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_asset.authoring_mutation_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_asset.guard_authoring_mutation_original_v2()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE exact boolean=false;fp text;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region),false)THEN RAISE EXCEPTION 'Original authoring actor required' USING ERRCODE='42501';END IF;
 fp='sha256:'||encode(sha256(convert_to(dreamecho_operations.routing_jcs_value(jsonb_build_object('kind','dreamecho.asset.authoring.mutation.v2','mutationKind',NEW.mutation_kind,'originalKey',NEW.original_key,'request',NEW.request_json)),'UTF8')),'hex');
 IF fp IS DISTINCT FROM NEW.request_fingerprint THEN RAISE EXCEPTION 'Exact complete original raw payload fingerprint required' USING ERRCODE='23514';END IF;
 IF NEW.mutation_kind='binding'THEN SELECT EXISTS(SELECT 1 FROM dreamecho_asset.authoring_asset_bindings b WHERE(b.tenant_id,b.principal_id,b.region,b.binding_id,b.binding_json)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.original_key,NEW.request_json)AND b.xmin=pg_current_xact_id()::text::xid)INTO exact;
 ELSIF NEW.mutation_kind='review_ticket'THEN SELECT EXISTS(SELECT 1 FROM dreamecho_asset.authoring_review_tickets t WHERE(t.tenant_id,t.principal_id,t.region,t.ticket_id,t.ticket_json)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.original_key,NEW.request_json)AND t.xmin=pg_current_xact_id()::text::xid)INTO exact;
 ELSIF NEW.mutation_kind='share'THEN SELECT EXISTS(SELECT 1 FROM dreamecho_asset.authoring_playtest_shares s WHERE(s.tenant_id,s.principal_id,s.region,s.binding_id::text||':'||s.grant_id::text,s.binding_id,s.grant_id,s.expires_at)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.original_key,NEW.request_json->>'bindingId',NEW.request_json->>'grantId',(NEW.request_json->>'expiresAt')::timestamptz)AND s.xmin=pg_current_xact_id()::text::xid AND NEW.request_json-ARRAY['bindingId','grantId','expiresAt']='{}'::jsonb)INTO exact;
 ELSIF NEW.mutation_kind='review_decision'THEN SELECT EXISTS(SELECT 1 FROM dreamecho_asset.authoring_review_decisions d WHERE(d.tenant_id,d.reviewer_principal_id,d.region,d.ticket_id::text||':'||d.decision,d.decision_json)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.original_key,NEW.request_json)AND d.creation_xid=pg_current_xact_id())INTO exact;
 END IF;
 IF NOT exact THEN RAISE EXCEPTION 'Original ack requires its actual same-transaction immutable mutation' USING ERRCODE='23514';END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_mutation_original_guard BEFORE INSERT ON dreamecho_asset.authoring_mutation_commands FOR EACH ROW EXECUTE FUNCTION dreamecho_asset.guard_authoring_mutation_original_v2();


-- Exact previous published authority, preserved before additive external-origin gating.
CREATE FUNCTION dreamecho_memory.source_readable_before_authoring_asset_v2(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id)AS(SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 external_ancestors(id)AS(SELECT $6 UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e JOIN external_ancestors a ON e.child_id=a.id)
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT dreamecho_memory.playtest_source_retired($1,$2,$3,$4,$5,$6)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection'AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp()AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.branch_fork_copy_current($1,$2,$3,$4,$5,a.id))
$$;

-- Exact previous published authority, preserved before additive external-origin gating.
CREATE FUNCTION dreamecho_memory.player_memory_sources_view_lease_before_authoring_asset_v2(t text,p text,r text,i text,b text,source_ids text[])
RETURNS TABLE(issued_at timestamptz,expires_at timestamptz)LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE started timestamptz=clock_timestamp();expiry timestamptz;parent_expiry timestamptz;scope_group record;ids text[];old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 PERFORM dreamecho_memory.lock_branch_fork_instance(t,p,r,i,b);
 SELECT l.expires_at INTO expiry FROM dreamecho_memory.player_memory_sources_view_lease_local_v1(t,p,r,i,b,source_ids)l;
 IF expiry IS NULL THEN RETURN;END IF;
 IF EXISTS(SELECT 1 FROM unnest(source_ids)s WHERE NOT dreamecho_memory.source_readable(t,p,r,i,b,s))THEN RETURN;END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT unnest(source_ids)UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph(t,p,r,i,b)e JOIN ancestors a ON e.child_id=a.id)SELECT array_agg(id ORDER BY id)INTO ids FROM ancestors;
 -- Stable actual source-scope ordering, with one bounded union lease per parent
 -- scope rather than extending the expiry for each individual source/roundtrip.
 FOR scope_group IN SELECT x.parent_branch_id,array_agg(x.source_id::text ORDER BY x.source_id)AS sources FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids)GROUP BY x.parent_branch_id ORDER BY x.parent_branch_id LOOP
  PERFORM set_config('dreamecho.branch_id',scope_group.parent_branch_id,true);
  SELECT l.expires_at INTO parent_expiry FROM dreamecho_memory.player_memory_sources_view_lease(t,p,r,i,scope_group.parent_branch_id,scope_group.sources)l;
  PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
  IF parent_expiry IS NULL THEN RETURN;END IF;expiry=least(expiry,parent_expiry);
 END LOOP;
 expiry=least(expiry,started+interval '30 seconds');
 IF expiry<=clock_timestamp()THEN RETURN;END IF;
 RETURN QUERY SELECT started,expiry;
END $$;


-- Published World metadata port resolves a genuine root or fork entry. It
-- returns only source/grant identity, never a creation receipt or private body.
CREATE FUNCTION dreamecho_world.authoring_asset_entry_v2(t text,p text,r text,i text,b text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE e dreamecho_world.instance_entry_bindings%ROWTYPE;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN NULL;END IF;
 WITH RECURSIVE path(branch_id,n)AS(SELECT b,0 UNION ALL SELECT f.parent_branch_id,x.n+1 FROM dreamecho_world.branch_fork_commands f JOIN path x ON f.branch_id=x.branch_id WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id)=(t,p,r,i)AND x.n<16)SELECT v.*INTO e FROM path x JOIN dreamecho_world.instance_entry_bindings v ON v.branch_id=x.branch_id WHERE(v.tenant_id,v.principal_id,v.region,v.instance_id,v.entry_kind)=(t,p,r,i,'private_playtest')ORDER BY x.n LIMIT 1;
 IF e.branch_id IS NULL THEN RETURN NULL;END IF;RETURN jsonb_build_object('authorPrincipalId',e.grant_author_principal_id,'grantId',e.grant_id,'sourceId',e.ingress_source_id,'projectionHash',e.projection_hash);
END $$;
CREATE POLICY authoring_asset_entry_metadata ON dreamecho_world.instance_entry_bindings FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE FUNCTION dreamecho_asset.authoring_share_viewer_v2(t text,a text,r text,g text,v text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,v,r),false)AND dreamecho_world.authoring_asset_entry_v2(t,v,r,current_setting('dreamecho.instance_id',true),current_setting('dreamecho.branch_id',true))#>>'{authorPrincipalId}'=a AND dreamecho_world.authoring_asset_entry_v2(t,v,r,current_setting('dreamecho.instance_id',true),current_setting('dreamecho.branch_id',true))#>>'{grantId}'=g AND dreamecho_content.private_playtest_active(t,a,r,g,v)
$$;
CREATE POLICY authoring_share_viewer ON dreamecho_asset.authoring_playtest_shares FOR SELECT TO dreamecho_core USING(expires_at>clock_timestamp()AND dreamecho_asset.authoring_share_viewer_v2(tenant_id,principal_id,region,grant_id,viewer_principal_id));
CREATE POLICY authoring_share_viewer_lock ON dreamecho_asset.authoring_playtest_shares FOR UPDATE TO dreamecho_core USING(expires_at>clock_timestamp()AND dreamecho_asset.authoring_share_viewer_v2(tenant_id,principal_id,region,grant_id,viewer_principal_id))WITH CHECK(false);
GRANT UPDATE ON dreamecho_asset.authoring_playtest_shares TO dreamecho_core;
CREATE FUNCTION dreamecho_asset.authoring_shared_origin_v2(t text,a text,r text,id text,n bigint)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_asset.authoring_playtest_shares x JOIN dreamecho_asset.authoring_asset_bindings b USING(tenant_id,principal_id,region,binding_id)WHERE(x.tenant_id,x.principal_id,x.region,b.asset_id,b.asset_version)=(t,a,r,id,n)AND x.expires_at>clock_timestamp()AND dreamecho_asset.authoring_share_viewer_v2(t,a,r,x.grant_id,x.viewer_principal_id))
$$;
CREATE POLICY authoring_binding_viewer ON dreamecho_asset.authoring_asset_bindings FOR SELECT TO dreamecho_core USING(EXISTS(SELECT 1 FROM dreamecho_asset.authoring_playtest_shares x WHERE(x.tenant_id,x.principal_id,x.region,x.binding_id)=(authoring_asset_bindings.tenant_id,authoring_asset_bindings.principal_id,authoring_asset_bindings.region,authoring_asset_bindings.binding_id)AND x.expires_at>clock_timestamp()AND dreamecho_asset.authoring_share_viewer_v2(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id)));
CREATE POLICY authoring_state_viewer ON dreamecho_asset.authoring_asset_states FOR SELECT TO dreamecho_core USING(dreamecho_asset.authoring_shared_origin_v2(tenant_id,principal_id,region,asset_id,asset_version));
CREATE POLICY authoring_state_viewer_lock ON dreamecho_asset.authoring_asset_states FOR UPDATE TO dreamecho_core USING(dreamecho_asset.authoring_shared_origin_v2(tenant_id,principal_id,region,asset_id,asset_version))WITH CHECK(false);

CREATE FUNCTION dreamecho_asset.authoring_asset_use_state_v2(t text,p text,r text,i text,b text,binding text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE entry jsonb;out jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN NULL;END IF;
 entry=dreamecho_world.authoring_asset_entry_v2(t,p,r,i,b);IF entry IS NULL THEN RETURN NULL;END IF;
 SELECT jsonb_build_object('authorPrincipalId',s.principal_id,'grantId',x.grant_id,'binding',a.binding_json,'assetId',s.asset_id,'assetVersion',s.asset_version,'originHash',s.origin_hash,'objectVersionId',s.object_version_id,'contentHash',s.content_hash,'licenseId',s.license_id,'licenseVersion',s.license_version,'contentType',s.content_type,'mediaType',s.media_type,'totalBytes',s.byte_count,'chunkHashes',s.chunk_hashes,'epoch',s.governance_epoch,'validUntil',least(s.valid_until,s.reviewed_until,x.expires_at,g.expires_at,issuer.membership_valid_until,issuer.proof_expires_at,viewer.membership_valid_until,viewer.proof_expires_at))INTO out
 FROM dreamecho_asset.authoring_asset_states s JOIN dreamecho_asset.authoring_asset_bindings a USING(tenant_id,principal_id,region,asset_id,asset_version)JOIN dreamecho_asset.authoring_playtest_shares x USING(tenant_id,principal_id,region,binding_id)
 JOIN dreamecho_content.private_playtest_grants g ON(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(x.tenant_id,x.principal_id,x.region,x.grant_id,x.viewer_principal_id)
 JOIN dreamecho_identity.playtest_participant_witnesses issuer ON(issuer.tenant_id,issuer.principal_id,issuer.region)=(g.tenant_id,g.principal_id,g.region)JOIN dreamecho_identity.playtest_participant_witnesses viewer ON(viewer.tenant_id,viewer.principal_id,viewer.region)=(g.tenant_id,g.viewer_principal_id,g.region)
 WHERE(s.tenant_id,x.viewer_principal_id,s.region,x.binding_id,s.principal_id,x.grant_id,s.lifecycle,s.review_state)=(t,p,r,binding,entry->>'authorPrincipalId',entry->>'grantId','ACTIVE','approved')AND s.origin_hash=a.origin_hash AND a.target_json->>'kind'='world'AND x.expires_at>clock_timestamp()AND s.valid_until>clock_timestamp()AND s.reviewed_until>clock_timestamp()AND dreamecho_content.private_playtest_active(t,s.principal_id,r,x.grant_id,p)
 FOR SHARE OF s,x,g;
 RETURN out;
END $$;
CREATE FUNCTION dreamecho_asset.authoring_presentation_media_v2(t text,p text,r text,i text,b text,scene text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE entry jsonb;binding text;state jsonb;result jsonb='[]';n integer=0;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN result;END IF;entry=dreamecho_world.authoring_asset_entry_v2(t,p,r,i,b);IF entry IS NULL THEN RETURN result;END IF;
 FOR binding IN SELECT chosen.binding_id FROM(SELECT DISTINCT ON(a.binding_json->>'slot')a.binding_id::text AS binding_id,a.binding_json->>'slot'AS slot FROM dreamecho_asset.authoring_asset_bindings a JOIN dreamecho_asset.authoring_playtest_shares x USING(tenant_id,principal_id,region,binding_id)WHERE(a.tenant_id,x.viewer_principal_id,a.region,a.principal_id,x.grant_id,a.target_json->>'kind',a.target_json->>'sceneId')=(t,p,r,entry->>'authorPrincipalId',entry->>'grantId','world',scene)AND x.expires_at>clock_timestamp()ORDER BY a.binding_json->>'slot',x.created_at DESC,a.binding_id DESC)chosen ORDER BY chosen.slot LIMIT 9 LOOP
  state=dreamecho_asset.authoring_asset_use_state_v2(t,p,r,i,b,binding);IF state IS NOT NULL THEN n=n+1;IF n>8 THEN RAISE EXCEPTION 'Whole scene asset budget exceeded' USING ERRCODE='23514';END IF;result=result||jsonb_build_array(state);END IF;
 END LOOP;RETURN result;
END $$;

CREATE TABLE dreamecho_memory.authoring_asset_use_origins(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,manifest_id dreamecho_identity.opaque_id NOT NULL,turn_id dreamecho_identity.opaque_id NOT NULL,run_id dreamecho_identity.opaque_id NOT NULL,
 binding_id dreamecho_identity.opaque_id NOT NULL,author_principal_id dreamecho_identity.opaque_id NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,
 asset_id dreamecho_identity.opaque_id NOT NULL,asset_version dreamecho_identity.safe_counter NOT NULL,origin_hash dreamecho_identity.digest NOT NULL,
 object_version_id text NOT NULL,content_hash dreamecho_identity.digest NOT NULL,license_version dreamecho_identity.digest NOT NULL,body_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id),UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,manifest_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id)REFERENCES dreamecho_memory.sources DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,manifest_id)REFERENCES dreamecho_memory.manifests DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)REFERENCES dreamecho_interaction.commit_receipts DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,author_principal_id,region,binding_id)REFERENCES dreamecho_asset.authoring_asset_bindings
);
ALTER TABLE dreamecho_memory.authoring_asset_use_origins ENABLE ROW LEVEL SECURITY;ALTER TABLE dreamecho_memory.authoring_asset_use_origins FORCE ROW LEVEL SECURITY;
CREATE POLICY authoring_asset_use_scope ON dreamecho_memory.authoring_asset_use_origins TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
REVOKE ALL ON dreamecho_memory.authoring_asset_use_origins FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;GRANT SELECT,INSERT ON dreamecho_memory.authoring_asset_use_origins TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.authoring_asset_use_origins FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();
CREATE FUNCTION dreamecho_memory.authoring_asset_use_current_v2(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE u dreamecho_memory.authoring_asset_use_origins%ROWTYPE;state jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN false;END IF;
 SELECT *INTO u FROM dreamecho_memory.authoring_asset_use_origins x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,b,id);IF NOT FOUND THEN RETURN true;END IF;
 state=dreamecho_asset.authoring_asset_use_state_v2(t,p,r,i,b,u.binding_id);RETURN state IS NOT NULL AND(state->>'authorPrincipalId',state->>'grantId',state->>'assetId',(state->>'assetVersion')::bigint,state->>'originHash',state->>'objectVersionId',state->>'contentHash',state->>'licenseVersion')=(u.author_principal_id,u.grant_id,u.asset_id,u.asset_version,u.origin_hash,u.object_version_id,u.content_hash,u.license_version);
END $$;
CREATE FUNCTION dreamecho_memory.guard_authoring_asset_use_v2()RETURNS trigger LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE state jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)THEN RAISE EXCEPTION 'Actual viewer material source required' USING ERRCODE='42501';END IF;
 state=dreamecho_asset.authoring_asset_use_state_v2(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.binding_id);
 IF state IS NULL OR(state->>'authorPrincipalId',state->>'grantId',state->>'assetId',(state->>'assetVersion')::bigint,state->>'originHash',state->>'objectVersionId',state->>'contentHash',state->>'licenseVersion')IS DISTINCT FROM(NEW.author_principal_id,NEW.grant_id,NEW.asset_id,NEW.asset_version,NEW.origin_hash,NEW.object_version_id,NEW.content_hash,NEW.license_version)THEN RAISE EXCEPTION 'Actual explicitly shared reviewed origin required' USING ERRCODE='42501';END IF;RETURN NEW;
END $$;
CREATE TRIGGER authoring_asset_use_origin_guard BEFORE INSERT ON dreamecho_memory.authoring_asset_use_origins FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.guard_authoring_asset_use_v2();
CREATE POLICY authoring_asset_manifest_closure ON dreamecho_memory.manifests FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY authoring_asset_origin_closure ON dreamecho_memory.source_origins FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY authoring_asset_receipt_closure ON dreamecho_interaction.commit_receipts FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE FUNCTION dreamecho_memory.close_authoring_asset_use_v2()RETURNS trigger LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE src dreamecho_memory.sources%ROWTYPE;origin dreamecho_memory.source_origins%ROWTYPE;m dreamecho_memory.manifests%ROWTYPE;body jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)OR NOT EXISTS(SELECT 1 FROM dreamecho_interaction.commit_receipts c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.turn_id,c.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)AND c.xmin=pg_current_xact_id()::text::xid)THEN RAISE EXCEPTION 'Material reference requires its actual same-transaction committed turn' USING ERRCODE='23514';END IF;
 SELECT *INTO src FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id);
 SELECT *INTO origin FROM dreamecho_memory.source_origins x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id);
 SELECT *INTO m FROM dreamecho_memory.manifests x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.manifest_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.manifest_id);
 SELECT x.body::jsonb INTO body FROM dreamecho_memory.source_bodies x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id,1);
 IF src.source_kind IS DISTINCT FROM'asset'OR src.observer_id IS NOT NULL OR src.revision<>1 OR src.content_hash IS DISTINCT FROM NEW.body_hash OR(origin.turn_id,origin.run_id)IS DISTINCT FROM(NEW.turn_id,NEW.run_id)OR(m.turn_id,m.run_id)IS DISTINCT FROM(NEW.turn_id,NEW.run_id)OR NOT m.sealed OR body->>'schemaVersion'IS DISTINCT FROM'2'OR body->>'kind'IS DISTINCT FROM'authoring_asset_use'OR(body#>>'{scope,tenantId}',body#>>'{scope,instanceId}',body#>>'{scope,branchId}')IS DISTINCT FROM(NEW.tenant_id,NEW.instance_id,NEW.branch_id)OR(body->>'assetOwnerPrincipalId',body->>'grantId',body->>'bindingId',body->>'assetId',(body->>'assetVersion')::bigint,body->>'originHash',body->>'objectVersionId',body->>'contentHash',body->>'licenseVersion')IS DISTINCT FROM(NEW.author_principal_id,NEW.grant_id,NEW.binding_id,NEW.asset_id,NEW.asset_version,NEW.origin_hash,NEW.object_version_id,NEW.content_hash,NEW.license_version)OR coalesce(jsonb_array_length(body#>'{sourceManifest,sources}'),0)NOT BETWEEN 1 AND 255 OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.manifests original WHERE(original.tenant_id,original.principal_id,original.region,original.instance_id,original.branch_id,original.turn_id,original.run_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.turn_id,NEW.run_id)AND original.sealed AND original.actual_manifest=body->'sourceManifest')OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(m.actual_manifest->'sources')s WHERE s->>'sourceId'=NEW.source_id AND s->>'contentHash'=NEW.body_hash)OR EXISTS(SELECT 1 FROM jsonb_array_elements(body#>'{sourceManifest,sources}')p WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.parent_source_id,d.child_source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,p->>'sourceId',NEW.source_id)))THEN RAISE EXCEPTION 'Closed actual material-reference artifact required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER authoring_asset_use_closed AFTER INSERT ON dreamecho_memory.authoring_asset_use_origins DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.close_authoring_asset_use_v2();

CREATE FUNCTION dreamecho_memory.authoring_asset_plan_manifest_v2(t text,p text,r text,i text,b text,ref jsonb,text_manifest jsonb,turn_name text,run_name text)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE u dreamecho_memory.authoring_asset_use_origins%ROWTYPE;body jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN false;END IF;
 SELECT x.*INTO u FROM dreamecho_memory.authoring_asset_use_origins x JOIN dreamecho_memory.manifests m ON(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.manifest_id)=(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.manifest_id)WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.asset_id,x.asset_version,x.object_version_id,x.content_hash,x.license_version,x.turn_id,x.run_id)=(t,p,r,i,b,ref->>'assetId',(ref->>'assetVersion')::bigint,ref->>'objectVersionId',ref->>'contentHash',ref->>'licenseVersion',turn_name,run_name)AND m.actual_manifest=ref->'sourceManifest'AND m.sealed;
 IF u.source_id IS NULL OR NOT dreamecho_memory.authoring_asset_use_current_v2(t,p,r,i,b,u.source_id)THEN RETURN false;END IF;
 SELECT x.body::jsonb INTO body FROM dreamecho_memory.source_bodies x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision)=(t,p,r,i,b,u.source_id,1);
 RETURN body->'sourceManifest'=text_manifest AND body->'audience'=ref->'audience'AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(ref#>'{sourceManifest,sources}')s WHERE s->>'sourceId'<>u.source_id AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(text_manifest->'sources')q WHERE q=s));
END $$;
CREATE FUNCTION dreamecho_asset.lock_authoring_asset_read_v2(t text,p text,r text,i text,b text,ref jsonb)RETURNS void LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE entry jsonb;n integer;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RAISE EXCEPTION 'Actual viewer scope required' USING ERRCODE='42501';END IF;
 entry=dreamecho_world.authoring_asset_entry_v2(t,p,r,i,b);IF entry IS NULL THEN RAISE EXCEPTION 'Actual Content entry required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_identity.lock_playtest_read_scope(t,p,r);
 PERFORM w.principal_id FROM dreamecho_identity.playtest_participant_witnesses w JOIN dreamecho_identity.playtest_pair_assignments a USING(tenant_id,region,author_principal_id,viewer_principal_id)WHERE(a.tenant_id,a.region,a.author_principal_id,a.viewer_principal_id)=(t,r,entry->>'authorPrincipalId',p)AND a.core_login=session_user ORDER BY w.principal_id FOR SHARE OF w;
 GET DIAGNOSTICS n=ROW_COUNT;IF n<>2 THEN RAISE EXCEPTION 'Both actual Content participants required' USING ERRCODE='42501';END IF;
 PERFORM 1 FROM dreamecho_content.private_playtest_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id)=(t,entry->>'authorPrincipalId',r,entry->>'grantId',p)AND dreamecho_content.private_playtest_active(t,g.principal_id,r,g.grant_id,p)FOR SHARE;IF NOT FOUND THEN RAISE EXCEPTION 'Current actual Content grant required' USING ERRCODE='42501';END IF;
END $$;

-- Independent external authority applies ONLY to these material nodes and their
-- real descendants. It does not block the World ingress or pure text parents.
CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestry(id)AS(SELECT $6 UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e JOIN ancestry x ON e.child_id=x.id)
 SELECT dreamecho_memory.source_readable_before_authoring_asset_v2($1,$2,$3,$4,$5,$6)AND NOT EXISTS(SELECT 1 FROM ancestry x WHERE NOT dreamecho_memory.authoring_asset_use_current_v2($1,$2,$3,$4,$5,x.id))
$$;
CREATE OR REPLACE FUNCTION dreamecho_memory.player_memory_sources_view_lease(t text,p text,r text,i text,b text,source_ids text[])RETURNS TABLE(issued_at timestamptz,expires_at timestamptz)LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE issued timestamptz;expiry timestamptz;state jsonb;binding text;
BEGIN
 SELECT x.issued_at,x.expires_at INTO issued,expiry FROM dreamecho_memory.player_memory_sources_view_lease_before_authoring_asset_v2(t,p,r,i,b,source_ids)x;IF expiry IS NULL THEN RETURN;END IF;
 FOR binding IN WITH RECURSIVE ancestry(id)AS(SELECT unnest(source_ids)UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph(t,p,r,i,b)e JOIN ancestry x ON e.child_id=x.id)SELECT DISTINCT u.binding_id::text FROM dreamecho_memory.authoring_asset_use_origins u JOIN ancestry a ON a.id=u.source_id WHERE(u.tenant_id,u.principal_id,u.region,u.instance_id,u.branch_id)=(t,p,r,i,b)ORDER BY 1 LOOP
  state=dreamecho_asset.authoring_asset_use_state_v2(t,p,r,i,b,binding);IF state IS NULL THEN RETURN;END IF;expiry=least(expiry,(state->>'validUntil')::timestamptz);
 END LOOP;IF expiry<=clock_timestamp()THEN RETURN;END IF;RETURN QUERY SELECT issued,expiry;
END $$;

-- No Runtime/discovery origin authority; Core still supplies its actual authenticated actor.
REVOKE ALL ON FUNCTION dreamecho_content.authoring_asset_target_current(text,text,text,jsonb) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.authoring_asset_target_current(text,text,text,jsonb) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.guard_authoring_asset_binding_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.guard_authoring_asset_binding_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.authoring_subject_current_v2(text,text,text,text,bigint,bigint) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.authoring_subject_current_v2(text,text,text,text,bigint,bigint) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.submit_authoring_review_v2(text,text,text,jsonb,bigint,bigint) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.submit_authoring_review_v2(text,text,text,jsonb,bigint,bigint) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.read_authoring_review_v2(text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.read_authoring_review_v2(text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.decide_authoring_review_v2(text,text,text,jsonb,bigint,bigint) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.decide_authoring_review_v2(text,text,text,jsonb,bigint,bigint) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.share_authoring_asset_v2(text,text,text,text,text,timestamptz) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.share_authoring_asset_v2(text,text,text,text,text,timestamptz) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.sync_authoring_asset_lifecycle_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.sync_authoring_asset_lifecycle_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.guard_authoring_metadata_erasure_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.guard_authoring_metadata_erasure_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.guard_authoring_version_kind_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.guard_authoring_version_kind_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.guard_authoring_review_decision_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.guard_authoring_review_decision_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.guard_authoring_asset_state_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.guard_authoring_asset_state_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.guard_authoring_erasure_ack_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.guard_authoring_erasure_ack_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.guard_authoring_mutation_original_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.guard_authoring_mutation_original_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.source_readable_before_authoring_asset_v2(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.source_readable_before_authoring_asset_v2(text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.player_memory_sources_view_lease_before_authoring_asset_v2(text,text,text,text,text,text[]) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.player_memory_sources_view_lease_before_authoring_asset_v2(text,text,text,text,text,text[]) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_world.authoring_asset_entry_v2(text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_world.authoring_asset_entry_v2(text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.authoring_share_viewer_v2(text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.authoring_share_viewer_v2(text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.authoring_shared_origin_v2(text,text,text,text,bigint) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.authoring_shared_origin_v2(text,text,text,text,bigint) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.authoring_asset_use_state_v2(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.authoring_asset_use_state_v2(text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.authoring_presentation_media_v2(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.authoring_presentation_media_v2(text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.authoring_asset_use_current_v2(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.authoring_asset_use_current_v2(text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.guard_authoring_asset_use_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.guard_authoring_asset_use_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.close_authoring_asset_use_v2() FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.close_authoring_asset_use_v2() TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.authoring_asset_plan_manifest_v2(text,text,text,text,text,jsonb,jsonb,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.authoring_asset_plan_manifest_v2(text,text,text,text,text,jsonb,jsonb,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_asset.lock_authoring_asset_read_v2(text,text,text,text,text,jsonb) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_asset.lock_authoring_asset_read_v2(text,text,text,text,text,jsonb) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.source_readable(text,text,text,text,text,text) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.source_readable(text,text,text,text,text,text) TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.player_memory_sources_view_lease(text,text,text,text,text,text[]) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.player_memory_sources_view_lease(text,text,text,text,text,text[]) TO dreamecho_core;
RESET ROLE;
