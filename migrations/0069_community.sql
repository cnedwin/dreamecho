-- Native account community. No World, story, memory or account-preference source.
SET ROLE dreamecho_migration_owner;
CREATE SCHEMA dreamecho_community;
REVOKE ALL ON SCHEMA dreamecho_community FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT USAGE ON SCHEMA dreamecho_community TO dreamecho_core;
CREATE TABLE dreamecho_community.purpose_grants_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,moderator_principal_id dreamecho_identity.opaque_id NOT NULL,purpose text NOT NULL CHECK(purpose IN('community_text_review','community_safety_reports')),service_login name NOT NULL,valid_until timestamptz NOT NULL,revoked_at timestamptz,approval_operation_id dreamecho_identity.opaque_id NOT NULL,approval_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,region,grant_id),FOREIGN KEY(tenant_id,moderator_principal_id,region)REFERENCES dreamecho_identity.principals
);
CREATE FUNCTION dreamecho_community.registry_guard_v1()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN IF TG_OP='DELETE'OR NOT dreamecho_operations.routing_infrastructure_admin()OR NOT dreamecho_operations.author_execution_login_safe(NEW.service_login,false)THEN RAISE EXCEPTION 'Independent community purpose registration required' USING ERRCODE='42501';END IF;
 IF TG_OP='UPDATE'AND(to_jsonb(NEW)-'revoked_at')IS DISTINCT FROM(to_jsonb(OLD)-'revoked_at')THEN RAISE EXCEPTION 'Immutable purpose grant provenance' USING ERRCODE='23514';END IF;IF TG_OP='UPDATE'AND OLD.revoked_at IS NOT NULL THEN RAISE EXCEPTION 'Revoked moderator purpose cannot reactivate' USING ERRCODE='23514';END IF;RETURN NEW;END $$;
CREATE TRIGGER registry_guard_v1 BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_community.purpose_grants_v1 FOR EACH ROW EXECUTE FUNCTION dreamecho_community.registry_guard_v1();
CREATE TABLE dreamecho_community.realm_controls_v1(tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,visibility_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 1,PRIMARY KEY(tenant_id,region));
CREATE TABLE dreamecho_community.owner_controls_v1(tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,privacy_epoch dreamecho_identity.safe_counter NOT NULL DEFAULT 1,active boolean NOT NULL DEFAULT true,PRIMARY KEY(tenant_id,principal_id,region),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals);
CREATE TABLE dreamecho_community.items_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,item_id dreamecho_identity.opaque_id NOT NULL CHECK(item_id~'^de_community_[0-9a-hjkmnp-tv-z]{26}$'),ordinal bigint GENERATED ALWAYS AS IDENTITY,
 kind text NOT NULL CHECK(kind IN('profile','post','reply')),parent_id dreamecho_identity.opaque_id,depth integer NOT NULL CHECK(depth BETWEEN 0 AND 4),revision dreamecho_identity.safe_counter NOT NULL CHECK(revision>0),body_hash dreamecho_identity.digest NOT NULL,body_json jsonb,status text NOT NULL CHECK(status IN('DRAFT','PENDING','APPROVED','REJECTED','REMOVED','DELETED')),
 owner_privacy_epoch dreamecho_identity.safe_counter NOT NULL,submitted_revision bigint,submitted_hash text,approved_revision bigint,approved_hash text,moderation_grant_id dreamecho_identity.opaque_id,moderator_principal_id dreamecho_identity.opaque_id,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(tenant_id,region,item_id),UNIQUE(tenant_id,region,ordinal),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,FOREIGN KEY(tenant_id,region,parent_id)REFERENCES dreamecho_community.items_v1,FOREIGN KEY(tenant_id,region,moderation_grant_id)REFERENCES dreamecho_community.purpose_grants_v1,
 CHECK((kind='reply')=(parent_id IS NOT NULL)),CHECK((kind='reply')=(depth>0)),CHECK((status='DELETED')=(body_json IS NULL)),CHECK(body_json IS NULL OR octet_length(body_json::text)<=16384)
);
CREATE UNIQUE INDEX community_current_profile_v1 ON dreamecho_community.items_v1(tenant_id,principal_id,region)WHERE kind='profile'AND status<>'DELETED';
CREATE INDEX community_feed_v1 ON dreamecho_community.items_v1(tenant_id,region,parent_id,ordinal DESC);
CREATE INDEX community_owner_v1 ON dreamecho_community.items_v1(tenant_id,principal_id,region,ordinal DESC);
CREATE TABLE dreamecho_community.sources_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,source_id dreamecho_identity.opaque_id NOT NULL,revision dreamecho_identity.safe_counter NOT NULL,content_hash dreamecho_identity.digest NOT NULL,owner_privacy_epoch dreamecho_identity.safe_counter NOT NULL,lifecycle text NOT NULL CHECK(lifecycle IN('ACTIVE','ERASED')),
 PRIMARY KEY(tenant_id,region,source_id),FOREIGN KEY(tenant_id,region,source_id)REFERENCES dreamecho_community.items_v1
);
CREATE TABLE dreamecho_community.commands_v1(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,original_key text NOT NULL CHECK(original_key~'^[A-Za-z0-9_-]{16,128}$'),operation_id dreamecho_identity.opaque_id NOT NULL,request_fingerprint dreamecho_identity.digest NOT NULL,action text NOT NULL,target_id text,expected_revision bigint,expected_hash text,session_epoch bigint NOT NULL,authorization_version bigint NOT NULL,role_name text NOT NULL CHECK(role_name IN('PLAYER','OPERATOR')),receipt_json jsonb NOT NULL,creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),committed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,original_key),UNIQUE(tenant_id,region,operation_id),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,
 CHECK(octet_length(receipt_json::text)<=4096 AND dreamecho_commerce.performance_account_closed(receipt_json,ARRAY['schemaVersion','operationId','originalKey','requestFingerprint','action','itemId','revision','bodyHash','erasure','committedAt']))
);
CREATE TABLE dreamecho_community.tombstones_v1(tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,item_id dreamecho_identity.opaque_id NOT NULL,privacy_epoch bigint NOT NULL,body_hash dreamecho_identity.digest NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,erased_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(tenant_id,region,item_id),FOREIGN KEY(tenant_id,region,item_id)REFERENCES dreamecho_community.items_v1);
CREATE TABLE dreamecho_community.decisions_v1(tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,item_id dreamecho_identity.opaque_id NOT NULL,revision bigint NOT NULL,body_hash dreamecho_identity.digest NOT NULL,decision text NOT NULL CHECK(decision IN('approve','reject','remove')),reason text NOT NULL,moderator_principal_id dreamecho_identity.opaque_id NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(tenant_id,region,operation_id),FOREIGN KEY(tenant_id,region,item_id)REFERENCES dreamecho_community.items_v1,FOREIGN KEY(tenant_id,region,grant_id)REFERENCES dreamecho_community.purpose_grants_v1);
CREATE TABLE dreamecho_community.likes_v1(tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,item_id dreamecho_identity.opaque_id NOT NULL,PRIMARY KEY(tenant_id,region,principal_id,item_id),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,FOREIGN KEY(tenant_id,region,item_id)REFERENCES dreamecho_community.items_v1);
CREATE TABLE dreamecho_community.follows_v1(tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,target_principal_id dreamecho_identity.opaque_id NOT NULL,CHECK(principal_id<>target_principal_id),PRIMARY KEY(tenant_id,region,principal_id,target_principal_id),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,FOREIGN KEY(tenant_id,target_principal_id,region)REFERENCES dreamecho_identity.principals);
CREATE TABLE dreamecho_community.blocks_v1(LIKE dreamecho_community.follows_v1 INCLUDING ALL);
CREATE INDEX community_like_target_v1 ON dreamecho_community.likes_v1(tenant_id,region,item_id,principal_id);
CREATE INDEX community_follow_target_v1 ON dreamecho_community.follows_v1(tenant_id,region,target_principal_id,principal_id);
CREATE INDEX community_block_target_v1 ON dreamecho_community.blocks_v1(tenant_id,region,target_principal_id,principal_id);
CREATE TABLE dreamecho_community.reports_v1(tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,report_id dreamecho_identity.opaque_id NOT NULL,item_id dreamecho_identity.opaque_id NOT NULL,reported_revision bigint NOT NULL,reported_hash dreamecho_identity.digest NOT NULL,reason text NOT NULL CHECK(reason IN('spam','harassment','unsafe_content','privacy','other')),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(tenant_id,region,report_id),UNIQUE(tenant_id,region,principal_id,item_id,reported_revision,reported_hash,reason),FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,FOREIGN KEY(tenant_id,region,item_id)REFERENCES dreamecho_community.items_v1);
CREATE TABLE dreamecho_community.report_resolutions_v1(tenant_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,report_id dreamecho_identity.opaque_id NOT NULL,operation_id dreamecho_identity.opaque_id NOT NULL,resolution text NOT NULL CHECK(resolution IN('dismiss','action_taken')),reason text NOT NULL CHECK(reason IN('spam','harassment','unsafe_content','privacy','other')),moderator_principal_id dreamecho_identity.opaque_id NOT NULL,grant_id dreamecho_identity.opaque_id NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(tenant_id,region,report_id),FOREIGN KEY(tenant_id,region,report_id)REFERENCES dreamecho_community.reports_v1,FOREIGN KEY(tenant_id,region,grant_id)REFERENCES dreamecho_community.purpose_grants_v1,FOREIGN KEY(tenant_id,region,operation_id)REFERENCES dreamecho_community.commands_v1(tenant_id,region,operation_id)DEFERRABLE INITIALLY DEFERRED);
ALTER TABLE dreamecho_community.decisions_v1 ADD FOREIGN KEY(tenant_id,region,operation_id)REFERENCES dreamecho_community.commands_v1(tenant_id,region,operation_id)DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_community.tombstones_v1 ADD FOREIGN KEY(tenant_id,region,operation_id)REFERENCES dreamecho_community.commands_v1(tenant_id,region,operation_id)DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE dreamecho_community.blocks_v1 ADD FOREIGN KEY(tenant_id,principal_id,region)REFERENCES dreamecho_identity.principals,ADD FOREIGN KEY(tenant_id,target_principal_id,region)REFERENCES dreamecho_identity.principals;
CREATE INDEX community_reports_queue_v1 ON dreamecho_community.reports_v1(tenant_id,region,created_at DESC,report_id);
-- Tables are never generic Core capabilities. Only the closed entry functions
-- below are executable by Core; definer rows remain FORCE-RLS realm scoped.
DO $rls$DECLARE n text;BEGIN FOREACH n IN ARRAY ARRAY['purpose_grants_v1','realm_controls_v1','owner_controls_v1','items_v1','sources_v1','commands_v1','tombstones_v1','decisions_v1','likes_v1','follows_v1','blocks_v1','reports_v1','report_resolutions_v1']LOOP
 EXECUTE format('ALTER TABLE dreamecho_community.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_community.%I FORCE ROW LEVEL SECURITY',n);
 EXECUTE format('CREATE POLICY community_realm_v1 ON dreamecho_community.%I TO dreamecho_migration_owner USING(dreamecho_operations.routing_infrastructure_admin()OR(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),'''')))WITH CHECK(dreamecho_operations.routing_infrastructure_admin()OR(tenant_id=nullif(current_setting(''dreamecho.tenant_id'',true),'''')AND region=nullif(current_setting(''dreamecho.region'',true),'''')))',n);
 EXECUTE format('REVOKE ALL ON TABLE dreamecho_community.%I FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery',n);
 IF n IN('commands_v1','tombstones_v1','decisions_v1','reports_v1','report_resolutions_v1')THEN EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_community.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);END IF;
END LOOP;END $rls$;
-- Definer entry points may lock only the actual caller's identity/writer rows.
CREATE POLICY community_identity_member_read_v1 ON dreamecho_identity.memberships FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY community_identity_member_lock_v1 ON dreamecho_identity.memberships FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
CREATE POLICY community_identity_session_read_v1 ON dreamecho_identity.session_controls FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY community_identity_session_lock_v1 ON dreamecho_identity.session_controls FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
CREATE POLICY community_identity_writer_read_v1 ON dreamecho_operations.authority_continuity FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region));
CREATE POLICY community_identity_writer_lock_v1 ON dreamecho_operations.authority_continuity FOR UPDATE TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))WITH CHECK(false);
CREATE FUNCTION dreamecho_community.actual_purpose_v1(t text,r text,purpose_name text)RETURNS dreamecho_community.purpose_grants_v1 LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT g FROM dreamecho_community.purpose_grants_v1 g WHERE(g.tenant_id,g.region,g.moderator_principal_id,g.purpose,g.service_login)=(t,r,nullif(current_setting('dreamecho.principal_id',true),''),purpose_name,session_user)AND g.revoked_at IS NULL AND g.valid_until>clock_timestamp()ORDER BY valid_until DESC,grant_id LIMIT 1
$$;
CREATE FUNCTION dreamecho_community.gate_v1(t text,p text,r text,role_name text,epoch bigint,authorization_arg bigint,purpose_name text,write_lock boolean)RETURNS void LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r)OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)OR role_name NOT IN('PLAYER','OPERATOR')OR(role_name='PLAYER'AND purpose_name<>'player')OR(role_name='OPERATOR'AND purpose_name NOT IN('community_text_review','community_safety_reports'))THEN RAISE EXCEPTION 'Actual scoped community identity required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,role_name,epoch,authorization_arg);
 IF role_name='OPERATOR'AND(dreamecho_community.actual_purpose_v1(t,r,purpose_name)).grant_id IS NULL THEN RAISE EXCEPTION 'Independent actual community purpose grant required' USING ERRCODE='42501';END IF;
 IF write_lock THEN PERFORM pg_advisory_xact_lock(hashtextextended(jsonb_build_array('dreamecho.community.realm.v1',t,r)::text,0));ELSE PERFORM pg_advisory_xact_lock_shared(hashtextextended(jsonb_build_array('dreamecho.community.realm.v1',t,r)::text,0));END IF;
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,role_name,epoch,authorization_arg);
 IF role_name='OPERATOR'AND(dreamecho_community.actual_purpose_v1(t,r,purpose_name)).grant_id IS NULL THEN RAISE EXCEPTION 'Community purpose expired during lock wait' USING ERRCODE='42501';END IF;
END $$;
CREATE FUNCTION dreamecho_community.blocked_v1(t text,r text,a text,b text)RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$ SELECT a<>b AND EXISTS(SELECT 1 FROM dreamecho_community.blocks_v1 x WHERE x.tenant_id=t AND x.region=r AND((x.principal_id,x.target_principal_id)=(a,b)OR(x.principal_id,x.target_principal_id)=(b,a))) $$;
CREATE FUNCTION dreamecho_community.active_owner_v1(t text,r text,p text)RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$ SELECT EXISTS(SELECT 1 FROM dreamecho_community.owner_controls_v1 c WHERE(c.tenant_id,c.principal_id,c.region,c.active)=(t,p,r,true)) $$;
CREATE FUNCTION dreamecho_community.ancestry_unblocked_v1(t text,r text,viewer text,id text)RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestry AS(SELECT i.item_id,i.parent_id,i.principal_id,0 distance FROM dreamecho_community.items_v1 i WHERE(i.tenant_id,i.region,i.item_id)=(t,r,id)UNION ALL SELECT parent.item_id,parent.parent_id,parent.principal_id,a.distance+1 FROM ancestry a JOIN dreamecho_community.items_v1 parent ON(parent.tenant_id,parent.region,parent.item_id)=(t,r,a.parent_id)WHERE a.distance<4)
 SELECT count(*)>0 AND bool_and(NOT dreamecho_community.blocked_v1(t,r,viewer,a.principal_id)AND(a.parent_id IS NULL OR EXISTS(SELECT 1 FROM ancestry parent WHERE parent.item_id=a.parent_id)))FROM ancestry a
$$;
CREATE FUNCTION dreamecho_community.public_visible_v1(t text,r text,viewer text,id text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestry AS(SELECT i.*,0 distance FROM dreamecho_community.items_v1 i WHERE(i.tenant_id,i.region,i.item_id)=(t,r,id)UNION ALL SELECT parent.*,a.distance+1 FROM ancestry a JOIN dreamecho_community.items_v1 parent ON(parent.tenant_id,parent.region,parent.item_id)=(t,r,a.parent_id)WHERE a.distance<4)
 SELECT count(*)>0 AND bool_and(a.distance<=4 AND a.status='APPROVED'AND a.body_json IS NOT NULL AND a.approved_revision=a.revision AND a.approved_hash=a.body_hash AND NOT dreamecho_community.blocked_v1(t,r,viewer,a.principal_id)
 AND EXISTS(SELECT 1 FROM dreamecho_community.owner_controls_v1 c JOIN dreamecho_community.sources_v1 s ON(s.tenant_id,s.principal_id,s.region)=(c.tenant_id,c.principal_id,c.region)WHERE(c.tenant_id,c.principal_id,c.region,c.active,c.privacy_epoch,s.source_id,s.revision,s.content_hash,s.lifecycle)=(t,a.principal_id,r,true,a.owner_privacy_epoch,a.item_id,a.revision,a.body_hash,'ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM dreamecho_community.tombstones_v1 z WHERE(z.tenant_id,z.region,z.item_id)=(t,r,a.item_id))
 AND EXISTS(SELECT 1 FROM dreamecho_community.purpose_grants_v1 g WHERE(g.tenant_id,g.region,g.grant_id,g.moderator_principal_id,g.purpose)=(t,r,a.moderation_grant_id,a.moderator_principal_id,'community_text_review')AND g.revoked_at IS NULL AND g.valid_until>clock_timestamp())
 AND(a.parent_id IS NULL OR EXISTS(SELECT 1 FROM ancestry parent WHERE parent.item_id=a.parent_id)))FROM ancestry a
$$;
CREATE FUNCTION dreamecho_community.body_valid_v1(body jsonb,k text)RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path=pg_catalog AS $$ SELECT coalesce(dreamecho_commerce.performance_account_closed(body,ARRAY['text','displayName'])AND jsonb_typeof(body->'text')='string'AND jsonb_typeof(body->'displayName')='string'AND length(body->>'text')BETWEEN 1 AND 4000 AND octet_length(body->>'text')<=8192 AND btrim(body->>'text')<>''AND body->>'text'!~chr(127)AND length(body->>'displayName')<=80 AND octet_length(body->>'displayName')<=240 AND body->>'displayName'!~'[[:cntrl:]]'AND CASE WHEN k='profile'THEN btrim(body->>'displayName')<>''ELSE body->>'displayName'=''END,false) $$;
CREATE FUNCTION dreamecho_community.lease_v1(t text,p text,r text,role_name text,epoch bigint,authorization_arg bigint,subject_until timestamptz,purpose_name text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE issued timestamptz=clock_timestamp();expiry timestamptz;m_until timestamptz;proof_until timestamptz;g dreamecho_community.purpose_grants_v1;privacy bigint;visibility bigint;
BEGIN
 PERFORM dreamecho_community.gate_v1(t,p,r,role_name,epoch,authorization_arg,purpose_name,false);
 SELECT max(m.valid_until)INTO m_until FROM dreamecho_identity.memberships m JOIN dreamecho_identity.session_controls c USING(tenant_id,principal_id,region)WHERE(m.tenant_id,m.principal_id,m.region,m.role_name,c.session_epoch,c.authorization_version,c.active)=(t,p,r,role_name,epoch,authorization_arg,true)AND m.authorization_version=c.authorization_version;
 SELECT a.proof_expires_at INTO proof_until FROM dreamecho_operations.authority_continuity a WHERE(a.tenant_id,a.principal_id,a.region)=(t,p,r)ORDER BY generation DESC LIMIT 1;
 expiry=least(issued+interval '15 seconds',subject_until,m_until,proof_until);IF role_name='OPERATOR'THEN g=dreamecho_community.actual_purpose_v1(t,r,purpose_name);expiry=least(expiry,g.valid_until);END IF;
 IF subject_until IS NULL OR m_until IS NULL OR proof_until IS NULL OR expiry<=clock_timestamp()OR floor(extract(epoch FROM(expiry-issued))*1000)<1 THEN RAISE EXCEPTION 'Current finite community display lease required' USING ERRCODE='42501';END IF;
 SELECT coalesce((SELECT privacy_epoch FROM dreamecho_community.owner_controls_v1 WHERE(tenant_id,principal_id,region)=(t,p,r)),1),coalesce((SELECT visibility_revision FROM dreamecho_community.realm_controls_v1 WHERE(tenant_id,region)=(t,r)),1)INTO privacy,visibility;
 RETURN jsonb_build_object('schemaVersion','1','tenantId',t,'viewerPrincipalId',p,'region',r,'role',role_name,'sessionEpoch',epoch,'authorizationVersion',authorization_arg,'privacyEpoch',privacy,'visibilityRevision',visibility,'issuedAt',issued,'expiresAt',expiry,'maxAgeMs',floor(extract(epoch FROM(expiry-issued))*1000));
END $$;
CREATE FUNCTION dreamecho_community.item_view_v1(t text,p text,r text,id text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE i dreamecho_community.items_v1%ROWTYPE;likes bigint;replies bigint;followers bigint;
BEGIN
 SELECT *INTO STRICT i FROM dreamecho_community.items_v1 WHERE(tenant_id,region,item_id)=(t,r,id)AND body_json IS NOT NULL;
 -- Actual fanout limits below bound each aggregate; no hidden-candidate total.
 SELECT count(*)INTO likes FROM dreamecho_community.likes_v1 l WHERE(l.tenant_id,l.region,l.item_id)=(t,r,id)AND dreamecho_community.active_owner_v1(t,r,l.principal_id)AND NOT dreamecho_community.blocked_v1(t,r,p,l.principal_id)AND NOT dreamecho_community.blocked_v1(t,r,i.principal_id,l.principal_id);
 SELECT count(*)INTO replies FROM dreamecho_community.items_v1 child WHERE(child.tenant_id,child.region,child.parent_id)=(t,r,id)AND dreamecho_community.public_visible_v1(t,r,p,child.item_id);
 SELECT count(*)INTO followers FROM dreamecho_community.follows_v1 f WHERE(f.tenant_id,f.region,f.target_principal_id)=(t,r,i.principal_id)AND dreamecho_community.active_owner_v1(t,r,f.principal_id)AND NOT dreamecho_community.blocked_v1(t,r,p,f.principal_id)AND NOT dreamecho_community.blocked_v1(t,r,i.principal_id,f.principal_id);
 RETURN jsonb_build_object('itemId',i.item_id,'ownerPrincipalId',i.principal_id,'kind',i.kind,'parentId',i.parent_id,'depth',i.depth,'revision',i.revision,'bodyHash',i.body_hash,'status',i.status,'publiclyVisible',dreamecho_community.public_visible_v1(t,r,p,i.item_id),'body',i.body_json,'source',jsonb_build_object('kind','community_account','sourceId',i.item_id,'ownerPrivacyEpoch',i.owner_privacy_epoch,'revision',i.revision,'contentHash',i.body_hash),'counts',jsonb_build_object('likes',jsonb_build_object('value',likes,'truncated',false),'replies',jsonb_build_object('value',replies,'truncated',false),'followers',jsonb_build_object('value',followers,'truncated',false)),'viewerLiked',EXISTS(SELECT 1 FROM dreamecho_community.likes_v1 l WHERE(l.tenant_id,l.region,l.principal_id,l.item_id)=(t,r,p,id)),'viewerFollows',EXISTS(SELECT 1 FROM dreamecho_community.follows_v1 f WHERE(f.tenant_id,f.region,f.principal_id,f.target_principal_id)=(t,r,p,i.principal_id)),'createdAt',i.created_at,'updatedAt',i.updated_at);
END $$;
-- Remaining closed execute/read/original functions are assembled from owned
-- SQL components; no table or internal-helper grants are exposed to Core.

CREATE FUNCTION dreamecho_community.execute_v1(t text,p text,r text,role_name text,epoch bigint,authorization_arg bigint,subject_until timestamptz,key text,fp text,operation text,c jsonb)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE action_name text=c->>'action';purpose_name text;expected jsonb;old dreamecho_community.commands_v1%ROWTYPE;i dreamecho_community.items_v1%ROWTYPE;parent dreamecho_community.items_v1%ROWTYPE;g dreamecho_community.purpose_grants_v1;owner_epoch bigint;id text=c->>'itemId';target text=c->>'targetPrincipalId';k text=c->>'kind';body jsonb=c->'body';bodyhash text;receipt jsonb;items jsonb='[]';erasure text;rev bigint;total_bytes bigint;at_time timestamptz;current_item text;result_hash text;
BEGIN
 purpose_name=CASE WHEN role_name='PLAYER'THEN'player'WHEN action_name='resolve_report'THEN'community_safety_reports'ELSE'community_text_review'END;PERFORM dreamecho_community.gate_v1(t,p,r,role_name,epoch,authorization_arg,purpose_name,true);
 IF key!~'^[A-Za-z0-9_-]{16,128}$'OR operation!~'^de_communityop_[0-9a-hjkmnp-tv-z]{26}$'OR NOT dreamecho_commerce.performance_account_closed(c,ARRAY['schemaVersion','action','itemId','parentId','kind','expectedRevision','expectedHash','body','targetPrincipalId','desired','reason','decision','reportId'])OR c->>'schemaVersion'<>'1'THEN RAISE EXCEPTION 'Closed original community command required' USING ERRCODE='23514';END IF;
 expected=jsonb_build_object('schemaVersion','1','action',action_name,'itemId',NULL,'parentId',NULL,'kind',NULL,'expectedRevision',NULL,'expectedHash',NULL,'body',NULL,'targetPrincipalId',NULL,'desired',NULL,'reason',NULL,'decision',NULL,'reportId',NULL);
 IF role_name='PLAYER'AND action_name='create'THEN expected=expected||jsonb_build_object('parentId',c->'parentId','kind',c->'kind','body',c->'body');
 ELSIF role_name='PLAYER'AND action_name='edit'THEN expected=expected||jsonb_build_object('itemId',c->'itemId','kind',c->'kind','expectedRevision',c->'expectedRevision','expectedHash',c->'expectedHash','body',c->'body');
 ELSIF role_name='PLAYER'AND action_name IN('submit','delete')THEN expected=expected||jsonb_build_object('itemId',c->'itemId','expectedRevision',c->'expectedRevision','expectedHash',c->'expectedHash');
 ELSIF role_name='PLAYER'AND action_name='like'THEN expected=expected||jsonb_build_object('itemId',c->'itemId','desired',c->'desired');
 ELSIF role_name='PLAYER'AND action_name IN('follow','block')THEN expected=expected||jsonb_build_object('targetPrincipalId',c->'targetPrincipalId','desired',c->'desired');
 ELSIF role_name='PLAYER'AND action_name='report'THEN expected=expected||jsonb_build_object('itemId',c->'itemId','expectedRevision',c->'expectedRevision','expectedHash',c->'expectedHash','reason',c->'reason');
 ELSIF role_name='PLAYER'AND action_name='erase_account'THEN NULL;
 ELSIF role_name='OPERATOR'AND action_name='resolve_report'THEN expected=expected||jsonb_build_object('reportId',c->'reportId','decision',c->'decision','reason',c->'reason');
 ELSIF role_name='OPERATOR'AND action_name='moderate'THEN expected=expected||jsonb_build_object('itemId',c->'itemId','expectedRevision',c->'expectedRevision','expectedHash',c->'expectedHash','decision',c->'decision','reason',c->'reason');
 ELSE RAISE EXCEPTION 'Actual role cannot execute this community action' USING ERRCODE='42501';END IF;
 IF c IS DISTINCT FROM expected OR fp IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(jsonb_build_object('tenantId',t,'principalId',p,'region',r,'role',role_name,'command',c)))THEN RAISE EXCEPTION 'Exact closed command fingerprint required' USING ERRCODE='23514';END IF;
 SELECT *INTO old FROM dreamecho_community.commands_v1 WHERE(tenant_id,principal_id,region,original_key)=(t,p,r,key);
 IF FOUND THEN IF old.request_fingerprint<>fp OR old.role_name<>role_name THEN RAISE EXCEPTION 'Original community command conflict' USING ERRCODE='23505';END IF;RETURN jsonb_build_object('schemaVersion','1','kind','community_result','items','[]'::jsonb,'reports','[]'::jsonb,'relations','[]'::jsonb,'command',old.receipt_json,'nextCursor',NULL,'lease',dreamecho_community.lease_v1(t,p,r,role_name,epoch,authorization_arg,subject_until,purpose_name));END IF;
 INSERT INTO dreamecho_community.realm_controls_v1(tenant_id,region)VALUES(t,r)ON CONFLICT DO NOTHING;
 INSERT INTO dreamecho_community.owner_controls_v1(tenant_id,principal_id,region)VALUES(t,p,r)ON CONFLICT DO NOTHING;
 SELECT privacy_epoch INTO STRICT owner_epoch FROM dreamecho_community.owner_controls_v1 WHERE(tenant_id,principal_id,region,active)=(t,p,r,true)FOR UPDATE;
 IF action_name NOT IN('delete','erase_account')AND(SELECT count(*)FROM(SELECT 1 FROM dreamecho_community.commands_v1 WHERE(tenant_id,principal_id,region)=(t,p,r)AND action NOT IN('delete','erase_account')LIMIT 513)x)>=512 THEN RAISE EXCEPTION 'Preserve bounded original commands; erasure capacity is reserved' USING ERRCODE='23514';END IF;
 IF id IS NOT NULL THEN
  IF id!~'^de_community_[0-9a-hjkmnp-tv-z]{26}$'THEN RAISE EXCEPTION 'Actual native item identity required' USING ERRCODE='23514';END IF;
  SELECT *INTO i FROM dreamecho_community.items_v1 WHERE(tenant_id,region,item_id)=(t,r,id)FOR UPDATE;
  IF NOT FOUND OR i.status='DELETED'THEN RAISE EXCEPTION 'Unavailable item' USING ERRCODE='P0002';END IF;
 END IF;
 IF action_name IN('edit','submit','delete','moderate','report')AND((c->>'expectedRevision')::bigint,i.body_hash)IS DISTINCT FROM(i.revision,c->>'expectedHash')THEN RAISE EXCEPTION 'Exact current community revision/hash CAS required' USING ERRCODE='23505';END IF;
 IF action_name IN('edit','submit','delete')AND i.principal_id<>p THEN RAISE EXCEPTION 'Only real owner may change current draft' USING ERRCODE='42501';END IF;
 IF action_name IN('create','edit')THEN
  IF k NOT IN('profile','post','reply')OR dreamecho_community.body_valid_v1(body,k)IS NOT TRUE THEN RAISE EXCEPTION 'Bounded explicit plain-text body required' USING ERRCODE='23514';END IF;bodyhash=dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(body));
  SELECT coalesce(sum(octet_length(body_json::text)),0)INTO total_bytes FROM dreamecho_community.items_v1 WHERE(tenant_id,principal_id,region)=(t,p,r)AND item_id IS DISTINCT FROM id;
  IF total_bytes+octet_length(body::text)>1048576 THEN RAISE EXCEPTION 'Actual current owner body byte limit exceeded' USING ERRCODE='23514';END IF;
  IF action_name='create'THEN
   IF(SELECT count(*)FROM(SELECT 1 FROM dreamecho_community.items_v1 WHERE(tenant_id,principal_id,region)=(t,p,r)LIMIT 257)x)>=256 OR(SELECT count(*)FROM(SELECT 1 FROM dreamecho_community.items_v1 WHERE(tenant_id,region)=(t,r)LIMIT 16385)x)>=16384 THEN RAISE EXCEPTION 'Native source row capacity exhausted; erasure remains available' USING ERRCODE='23514';END IF;
   id='de_community_'||substr(encode(sha256(convert_to(dreamecho_operations.routing_jcs_value(jsonb_build_array('dreamecho.community.item.v1',t,p,r,key)),'UTF8')),'hex'),1,26);
   IF k='reply'THEN SELECT *INTO parent FROM dreamecho_community.items_v1 WHERE(tenant_id,region,item_id)=(t,r,c->>'parentId');IF NOT FOUND OR parent.depth>=4 OR parent.kind='profile'OR NOT dreamecho_community.public_visible_v1(t,r,p,parent.item_id)OR(SELECT count(*)FROM dreamecho_community.items_v1 WHERE(tenant_id,region,parent_id)=(t,r,parent.item_id))>=64 THEN RAISE EXCEPTION 'Actual visible bounded parent required' USING ERRCODE='42501';END IF;ELSIF c->'parentId'<>'null'::jsonb THEN RAISE EXCEPTION 'Only replies have a parent' USING ERRCODE='23514';END IF;
   INSERT INTO dreamecho_community.items_v1(tenant_id,principal_id,region,item_id,kind,parent_id,depth,revision,body_hash,body_json,status,owner_privacy_epoch)VALUES(t,p,r,id,k,CASE WHEN k='reply'THEN parent.item_id ELSE NULL END,CASE WHEN k='reply'THEN parent.depth+1 ELSE 0 END,1,bodyhash,body,'DRAFT',owner_epoch)RETURNING *INTO i;
   INSERT INTO dreamecho_community.sources_v1(tenant_id,principal_id,region,source_id,revision,content_hash,owner_privacy_epoch,lifecycle)VALUES(t,p,r,id,1,bodyhash,owner_epoch,'ACTIVE');
  ELSE
   IF i.kind<>k OR EXISTS(SELECT 1 FROM dreamecho_community.tombstones_v1 WHERE(tenant_id,region,item_id)=(t,r,id))THEN RAISE EXCEPTION 'Exact live native source kind required' USING ERRCODE='23514';END IF;
   UPDATE dreamecho_community.items_v1 SET body_json=body,body_hash=bodyhash,revision=revision+1,status='DRAFT',submitted_revision=NULL,submitted_hash=NULL,approved_revision=NULL,approved_hash=NULL,moderation_grant_id=NULL,moderator_principal_id=NULL,updated_at=clock_timestamp()WHERE(tenant_id,region,item_id)=(t,r,id)RETURNING *INTO i;
   UPDATE dreamecho_community.sources_v1 SET revision=i.revision,content_hash=i.body_hash WHERE(tenant_id,region,source_id,lifecycle)=(t,r,id,'ACTIVE');
  END IF;
 ELSIF action_name='submit'THEN
  IF i.status NOT IN('DRAFT','REJECTED')OR(i.parent_id IS NOT NULL AND NOT dreamecho_community.public_visible_v1(t,r,p,i.parent_id))THEN RAISE EXCEPTION 'Only explicit current draft with a visible parent may be submitted' USING ERRCODE='23514';END IF;
  UPDATE dreamecho_community.items_v1 SET status='PENDING',submitted_revision=revision,submitted_hash=body_hash,updated_at=clock_timestamp()WHERE(tenant_id,region,item_id)=(t,r,id)RETURNING *INTO i;
 ELSIF action_name='delete'THEN
  INSERT INTO dreamecho_community.tombstones_v1(tenant_id,principal_id,region,item_id,privacy_epoch,body_hash,operation_id)VALUES(t,p,r,id,owner_epoch,i.body_hash,operation);
  UPDATE dreamecho_community.items_v1 SET body_json=NULL,status='DELETED',revision=revision+1,submitted_revision=NULL,submitted_hash=NULL,approved_revision=NULL,approved_hash=NULL,moderation_grant_id=NULL,moderator_principal_id=NULL,updated_at=clock_timestamp()WHERE(tenant_id,region,item_id)=(t,r,id)RETURNING *INTO i;
  UPDATE dreamecho_community.sources_v1 SET lifecycle='ERASED',revision=i.revision WHERE(tenant_id,region,source_id)=(t,r,id);erasure='live_body_removed';
 ELSIF action_name='erase_account'THEN
  INSERT INTO dreamecho_community.tombstones_v1(tenant_id,principal_id,region,item_id,privacy_epoch,body_hash,operation_id)SELECT t,p,r,item_id,owner_epoch,body_hash,operation FROM dreamecho_community.items_v1 WHERE(tenant_id,principal_id,region)=(t,p,r)AND status<>'DELETED'ON CONFLICT DO NOTHING;
  UPDATE dreamecho_community.items_v1 SET body_json=NULL,status='DELETED',revision=revision+1,submitted_revision=NULL,submitted_hash=NULL,approved_revision=NULL,approved_hash=NULL,moderation_grant_id=NULL,moderator_principal_id=NULL,updated_at=clock_timestamp()WHERE(tenant_id,principal_id,region)=(t,p,r)AND status<>'DELETED';
  UPDATE dreamecho_community.sources_v1 SET lifecycle='ERASED'WHERE(tenant_id,principal_id,region)=(t,p,r);
  UPDATE dreamecho_community.owner_controls_v1 SET privacy_epoch=privacy_epoch+1,active=false WHERE(tenant_id,principal_id,region)=(t,p,r);
  DELETE FROM dreamecho_community.likes_v1 WHERE(tenant_id,region,principal_id)=(t,r,p);DELETE FROM dreamecho_community.follows_v1 WHERE tenant_id=t AND region=r AND(principal_id=p OR target_principal_id=p);
  IF EXISTS(SELECT 1 FROM dreamecho_community.items_v1 WHERE(tenant_id,principal_id,region)=(t,p,r)AND body_json IS NOT NULL)THEN RAISE EXCEPTION 'Physical community body purge incomplete' USING ERRCODE='23514';END IF;erasure='live_body_removed';
 ELSIF action_name='moderate'THEN
  g=dreamecho_community.actual_purpose_v1(t,r,'community_text_review');
  IF i.principal_id=p OR c->>'decision'NOT IN('approve','reject','remove')OR c->>'reason'NOT IN('spam','harassment','unsafe_content','privacy','other')OR(c->>'decision'IN('approve','reject')AND(i.status<>'PENDING'OR(i.submitted_revision,i.submitted_hash)IS DISTINCT FROM(i.revision,i.body_hash)))OR(c->>'decision'='remove'AND i.status<>'APPROVED')OR(i.parent_id IS NOT NULL AND NOT dreamecho_community.public_visible_v1(t,r,i.principal_id,i.parent_id))THEN RAISE EXCEPTION 'Exact explicitly submitted revision and independent reviewer required' USING ERRCODE='42501';END IF;
  INSERT INTO dreamecho_community.decisions_v1(tenant_id,region,operation_id,item_id,revision,body_hash,decision,reason,moderator_principal_id,grant_id)VALUES(t,r,operation,id,i.revision,i.body_hash,c->>'decision',c->>'reason',p,g.grant_id);
  UPDATE dreamecho_community.items_v1 SET status=CASE c->>'decision'WHEN'approve'THEN'APPROVED'WHEN'reject'THEN'REJECTED'ELSE'REMOVED'END,approved_revision=CASE WHEN c->>'decision'='approve'THEN revision ELSE NULL END,approved_hash=CASE WHEN c->>'decision'='approve'THEN body_hash ELSE NULL END,moderation_grant_id=g.grant_id,moderator_principal_id=p,updated_at=clock_timestamp()WHERE(tenant_id,region,item_id)=(t,r,id)RETURNING *INTO i;
 ELSIF action_name='resolve_report'THEN
  IF c->>'reportId'!~'^de_communityreport_[0-9a-hjkmnp-tv-z]{26}$'OR c->>'decision'NOT IN('dismiss','action_taken')OR c->>'reason'NOT IN('spam','harassment','unsafe_content','privacy','other')OR NOT EXISTS(SELECT 1 FROM dreamecho_community.reports_v1 report WHERE(report.tenant_id,report.region,report.report_id)=(t,r,c->>'reportId'))THEN RAISE EXCEPTION 'Actual immutable safety report and explicit resolution required' USING ERRCODE='23514';END IF;
  IF c->>'decision'='action_taken'AND NOT EXISTS(SELECT 1 FROM dreamecho_community.reports_v1 report JOIN dreamecho_community.items_v1 item ON(item.tenant_id,item.region,item.item_id)=(report.tenant_id,report.region,report.item_id)WHERE(report.tenant_id,report.region,report.report_id)=(t,r,c->>'reportId')AND(item.status IN('DELETED','REMOVED')OR item.revision<>report.reported_revision))THEN RAISE EXCEPTION 'Action-taken resolution needs actual removal or supersession of the reported exact body' USING ERRCODE='23514';END IF;
  g=dreamecho_community.actual_purpose_v1(t,r,'community_safety_reports');INSERT INTO dreamecho_community.report_resolutions_v1(tenant_id,region,report_id,operation_id,resolution,reason,moderator_principal_id,grant_id)VALUES(t,r,c->>'reportId',operation,c->>'decision',c->>'reason',p,g.grant_id);
 ELSIF action_name IN('like','report')THEN
  IF NOT dreamecho_community.public_visible_v1(t,r,p,id)THEN RAISE EXCEPTION 'Only current bilaterally visible public content is interactive' USING ERRCODE='42501';END IF;
  IF action_name='like'THEN
   IF jsonb_typeof(c->'desired')<>'boolean'THEN RAISE EXCEPTION 'Explicit like state required' USING ERRCODE='23514';END IF;
   IF(c->>'desired')::boolean THEN IF NOT EXISTS(SELECT 1 FROM dreamecho_community.likes_v1 WHERE(tenant_id,region,principal_id,item_id)=(t,r,p,id))AND(SELECT count(*)FROM dreamecho_community.likes_v1 WHERE(tenant_id,region,item_id)=(t,r,id))>=64 THEN RAISE EXCEPTION 'Bounded actual likes reached' USING ERRCODE='23514';END IF;INSERT INTO dreamecho_community.likes_v1 VALUES(t,r,p,id)ON CONFLICT DO NOTHING;ELSE DELETE FROM dreamecho_community.likes_v1 WHERE(tenant_id,region,principal_id,item_id)=(t,r,p,id);END IF;
  ELSE IF c->>'reason'NOT IN('spam','harassment','unsafe_content','privacy','other')THEN RAISE EXCEPTION 'Closed safety reason required' USING ERRCODE='23514';END IF;
   INSERT INTO dreamecho_community.reports_v1(tenant_id,region,principal_id,report_id,item_id,reported_revision,reported_hash,reason)VALUES(t,r,p,'de_communityreport_'||substr(encode(sha256(convert_to(operation,'UTF8')),'hex'),1,26),id,i.revision,i.body_hash,c->>'reason')ON CONFLICT DO NOTHING;
  END IF;
 ELSIF action_name IN('follow','block')THEN
  IF target IS NULL OR target=p OR target!~'^de_principal_[0-9a-hjkmnp-tv-z]{26}$'OR jsonb_typeof(c->'desired')<>'boolean'OR NOT EXISTS(SELECT 1 FROM dreamecho_community.owner_controls_v1 actual WHERE(actual.tenant_id,actual.principal_id,actual.region)=(t,target,r))THEN RAISE EXCEPTION 'Actual distinct same-realm target and explicit relation state required' USING ERRCODE='23514';END IF;
  IF action_name='follow'THEN
   IF (c->>'desired')::boolean AND NOT EXISTS(SELECT 1 FROM dreamecho_community.items_v1 profile WHERE(profile.tenant_id,profile.principal_id,profile.region,profile.kind)=(t,target,r,'profile')AND dreamecho_community.public_visible_v1(t,r,p,profile.item_id))THEN RAISE EXCEPTION 'Current bilaterally visible actual profile required' USING ERRCODE='42501';END IF;
   IF(c->>'desired')::boolean THEN IF(SELECT count(*)FROM dreamecho_community.follows_v1 WHERE tenant_id=t AND region=r AND(principal_id=p OR target_principal_id=target))>=128 THEN RAISE EXCEPTION 'Bounded actual follow fanout reached' USING ERRCODE='23514';END IF;INSERT INTO dreamecho_community.follows_v1 VALUES(t,r,p,target)ON CONFLICT DO NOTHING;ELSE DELETE FROM dreamecho_community.follows_v1 WHERE(tenant_id,region,principal_id,target_principal_id)=(t,r,p,target);END IF;
  ELSE
   IF(c->>'desired')::boolean THEN IF(SELECT count(*)FROM dreamecho_community.blocks_v1 WHERE(tenant_id,region,principal_id)=(t,r,p))>=128 THEN RAISE EXCEPTION 'Bounded actual block fanout reached' USING ERRCODE='23514';END IF;INSERT INTO dreamecho_community.blocks_v1 VALUES(t,r,p,target)ON CONFLICT DO NOTHING;DELETE FROM dreamecho_community.follows_v1 WHERE tenant_id=t AND region=r AND((principal_id,target_principal_id)=(p,target)OR(principal_id,target_principal_id)=(target,p));ELSE DELETE FROM dreamecho_community.blocks_v1 WHERE(tenant_id,region,principal_id,target_principal_id)=(t,r,p,target);END IF;
  END IF;
 END IF;
 UPDATE dreamecho_community.realm_controls_v1 SET visibility_revision=visibility_revision+1 WHERE(tenant_id,region)=(t,r);
 current_item=CASE WHEN action_name IN('create','edit','submit','delete','like','report','moderate')THEN id ELSE NULL END;rev=CASE WHEN current_item IS NOT NULL THEN i.revision ELSE NULL END;result_hash=CASE WHEN current_item IS NOT NULL THEN i.body_hash ELSE NULL END;at_time=clock_timestamp();
 receipt=jsonb_build_object('schemaVersion','1','operationId',operation,'originalKey',key,'requestFingerprint',fp,'action',action_name,'itemId',current_item,'revision',rev,'bodyHash',result_hash,'erasure',erasure,'committedAt',at_time);
 INSERT INTO dreamecho_community.commands_v1(tenant_id,principal_id,region,original_key,operation_id,request_fingerprint,action,target_id,expected_revision,expected_hash,session_epoch,authorization_version,role_name,receipt_json)VALUES(t,p,r,key,operation,fp,action_name,coalesce(current_item,c->>'reportId',target),(c->>'expectedRevision')::bigint,c->>'expectedHash',epoch,authorization_arg,role_name,receipt);
 IF current_item IS NOT NULL AND i.body_json IS NOT NULL AND(action_name IN('create','edit','submit','moderate')OR dreamecho_community.public_visible_v1(t,r,p,id))THEN items=jsonb_build_array(dreamecho_community.item_view_v1(t,p,r,id));END IF;
 RETURN jsonb_build_object('schemaVersion','1','kind','community_result','items',items,'reports','[]'::jsonb,'relations','[]'::jsonb,'command',receipt,'nextCursor',NULL,'lease',dreamecho_community.lease_v1(t,p,r,role_name,epoch,authorization_arg,subject_until,purpose_name));
END $$;

CREATE INDEX community_queue_v1 ON dreamecho_community.items_v1(tenant_id,region,status,ordinal DESC);
CREATE FUNCTION dreamecho_community.read_v1(t text,p text,r text,role_name text,epoch bigint,authorization_arg bigint,subject_until timestamptz,q jsonb,cursor_position jsonb)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE view_name text=q->>'view';purpose_name text;row dreamecho_community.items_v1%ROWTYPE;report dreamecho_community.reports_v1%ROWTYPE;result_items jsonb='[]';result_reports jsonb='[]';result_relations jsonb='[]';entry jsonb;next_position jsonb;lease jsonb;watermark bigint;last_ordinal bigint;visibility bigint;privacy bigint;page_limit integer;page_count integer=0;last_visible bigint;has_continuation boolean=false;body_bytes bigint=0;allowed boolean;cursor_expiry timestamptz;
BEGIN
 purpose_name=CASE WHEN role_name='PLAYER'THEN'player'WHEN view_name='moderation_reports'THEN'community_safety_reports'ELSE'community_text_review'END;
 PERFORM dreamecho_community.gate_v1(t,p,r,role_name,epoch,authorization_arg,purpose_name,false);
 IF NOT dreamecho_commerce.performance_account_closed(q,ARRAY['schemaVersion','view','itemId','targetPrincipalId','parentId','filter','cursor','limit'])OR q->>'schemaVersion'<>'1'OR(q->>'limit')::integer NOT BETWEEN 1 AND 64 OR q->>'filter'NOT IN('all','following')OR(role_name='PLAYER'AND view_name NOT IN('feed','own','detail','profile'))OR(role_name='OPERATOR'AND view_name NOT IN('moderation_pending','moderation_detail','moderation_reports'))THEN RAISE EXCEPTION 'Closed current community read required' USING ERRCODE='23514';END IF;
 page_limit=(q->>'limit')::integer;lease=dreamecho_community.lease_v1(t,p,r,role_name,epoch,authorization_arg,subject_until,purpose_name);visibility=(lease->>'visibilityRevision')::bigint;privacy=(lease->>'privacyEpoch')::bigint;cursor_expiry=(lease->>'expiresAt')::timestamptz;
 IF cursor_position IS NOT NULL AND cursor_position<>'null'::jsonb THEN
  IF NOT dreamecho_commerce.performance_account_closed(cursor_position,ARRAY['watermark','lastOrdinal','visibilityRevision','privacyEpoch','expiresAt'])OR(cursor_position->>'visibilityRevision')::bigint<>visibility OR(cursor_position->>'privacyEpoch')::bigint<>privacy OR(cursor_position->>'expiresAt')::timestamptz<=clock_timestamp()THEN RAISE EXCEPTION 'Community cursor privacy/session visibility invalidated' USING ERRCODE='23505';END IF;
  watermark=(cursor_position->>'watermark')::bigint;last_ordinal=(cursor_position->>'lastOrdinal')::bigint;cursor_expiry=least(cursor_expiry,(cursor_position->>'expiresAt')::timestamptz);
 ELSE SELECT coalesce(max(ordinal),0)INTO watermark FROM dreamecho_community.items_v1 WHERE(tenant_id,region)=(t,r);last_ordinal=watermark+1;END IF;
 IF view_name='moderation_reports'THEN
  -- Reports contain only enum purpose metadata, never a text snapshot. This
  -- explicit safety projection is independently authorized from text review.
  IF q->'cursor'<>'null'::jsonb THEN RAISE EXCEPTION 'Report window does not expose hidden continuation positions' USING ERRCODE='23514';END IF;
  FOR report IN SELECT *FROM dreamecho_community.reports_v1 WHERE(tenant_id,region)=(t,r)AND NOT EXISTS(SELECT 1 FROM dreamecho_community.report_resolutions_v1 resolution WHERE(resolution.tenant_id,resolution.region,resolution.report_id)=(t,r,reports_v1.report_id))ORDER BY created_at DESC,report_id LIMIT page_limit LOOP
   result_reports=result_reports||jsonb_build_array(jsonb_build_object('status','pending','reportId',report.report_id,'itemId',report.item_id,'revision',report.reported_revision,'bodyHash',report.reported_hash,'reporterPrincipalId',report.principal_id,'reason',report.reason,'createdAt',report.created_at));
  END LOOP;
 ELSE
  IF view_name='feed'AND q->>'parentId'IS NOT NULL AND NOT dreamecho_community.public_visible_v1(t,r,p,q->>'parentId')THEN RAISE EXCEPTION 'Unavailable visible ancestor' USING ERRCODE='P0002';END IF;
  -- The fixed256 candidate window is an intentional finite product window.
  -- A continuation is based on an actually returned visible item only. Hidden
  -- ancestors/blocked rows never produce empty-page cursors or public totals.
  FOR row IN SELECT i.*FROM dreamecho_community.items_v1 i WHERE(i.tenant_id,i.region)=(t,r)AND i.ordinal<=watermark AND i.ordinal<last_ordinal AND i.body_json IS NOT NULL AND
   CASE view_name WHEN'own'THEN i.principal_id=p
    WHEN'detail'THEN i.item_id=q->>'itemId'
    WHEN'profile'THEN i.principal_id=q->>'targetPrincipalId'AND i.kind='profile'
    WHEN'moderation_detail'THEN i.item_id=q->>'itemId'AND i.status IN('PENDING','APPROVED')
    WHEN'moderation_pending'THEN i.status='PENDING'
    ELSE i.kind IN('post','reply')AND i.parent_id IS NOT DISTINCT FROM q->>'parentId'AND(q->>'filter'='all'OR EXISTS(SELECT 1 FROM dreamecho_community.follows_v1 f WHERE(f.tenant_id,f.region,f.principal_id,f.target_principal_id)=(t,r,p,i.principal_id)))END
   ORDER BY i.ordinal DESC LIMIT 256 LOOP
   allowed=CASE WHEN role_name='OPERATOR'THEN row.status IN('PENDING','APPROVED')AND row.submitted_revision=row.revision AND row.submitted_hash=row.body_hash AND dreamecho_community.active_owner_v1(t,r,row.principal_id)
     WHEN row.principal_id=p THEN dreamecho_community.active_owner_v1(t,r,p)AND dreamecho_community.ancestry_unblocked_v1(t,r,p,row.item_id)AND(view_name IN('own','detail','profile')OR dreamecho_community.public_visible_v1(t,r,p,row.item_id))
     ELSE dreamecho_community.public_visible_v1(t,r,p,row.item_id)END;
   IF NOT coalesce(allowed,false)THEN CONTINUE;END IF;
   IF page_count>=page_limit THEN has_continuation=true;EXIT;END IF;
   entry=dreamecho_community.item_view_v1(t,p,r,row.item_id);
   IF body_bytes+octet_length(entry::text)>700000 THEN has_continuation=true;EXIT;END IF;
   result_items=result_items||jsonb_build_array(entry);body_bytes=body_bytes+octet_length(entry::text);page_count=page_count+1;last_visible=row.ordinal;
  END LOOP;
  IF view_name IN('detail','profile','moderation_detail')AND page_count=0 THEN RAISE EXCEPTION 'Unavailable community item' USING ERRCODE='P0002';END IF;
 END IF;
 IF has_continuation AND last_visible IS NOT NULL AND view_name IN('feed','own','moderation_pending')THEN next_position=jsonb_build_object('watermark',watermark,'lastOrdinal',last_visible,'visibilityRevision',visibility,'privacyEpoch',privacy,'expiresAt',cursor_expiry);END IF;
 IF view_name='own'THEN SELECT coalesce(jsonb_agg(jsonb_build_object('kind',links.kind,'targetPrincipalId',links.target_principal_id)ORDER BY links.kind,links.target_principal_id),'[]'::jsonb)INTO result_relations FROM(SELECT 'block'kind,target_principal_id FROM dreamecho_community.blocks_v1 WHERE(tenant_id,region,principal_id)=(t,r,p)UNION ALL SELECT 'follow'kind,target_principal_id FROM dreamecho_community.follows_v1 WHERE(tenant_id,region,principal_id)=(t,r,p))links;END IF;
 lease=dreamecho_community.lease_v1(t,p,r,role_name,epoch,authorization_arg,subject_until,purpose_name);
 RETURN jsonb_build_object('result',jsonb_build_object('schemaVersion','1','kind','community_result','items',result_items,'reports',result_reports,'relations',result_relations,'command',NULL,'nextCursor',NULL,'lease',lease),'nextPosition',next_position);
END $$;
CREATE FUNCTION dreamecho_community.original_v1(t text,p text,r text,role_name text,epoch bigint,authorization_arg bigint,subject_until timestamptz,key text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE receipt jsonb;purpose_name text=CASE WHEN role_name='PLAYER'THEN'player'ELSE'community_text_review'END;
BEGIN
 IF role_name='OPERATOR'THEN PERFORM dreamecho_community.original_check_v1(t,p,r,epoch,authorization_arg,key);SELECT CASE WHEN action='resolve_report'THEN'community_safety_reports'ELSE'community_text_review'END INTO purpose_name FROM dreamecho_community.commands_v1 WHERE(tenant_id,principal_id,region,original_key,commands_v1.role_name)=(t,p,r,key,'OPERATOR');END IF;
 PERFORM dreamecho_community.gate_v1(t,p,r,role_name,epoch,authorization_arg,purpose_name,false);
 IF key!~'^[A-Za-z0-9_-]{16,128}$'THEN RAISE EXCEPTION 'Actual original community key required' USING ERRCODE='23514';END IF;
 SELECT receipt_json INTO receipt FROM dreamecho_community.commands_v1 WHERE(tenant_id,principal_id,region,original_key,commands_v1.role_name)=(t,p,r,key,role_name);
 IF receipt IS NULL THEN RAISE EXCEPTION 'Original unavailable; absence never authorizes automatic resubmission' USING ERRCODE='P0002';END IF;
 RETURN jsonb_build_object('schemaVersion','1','kind','community_result','items','[]'::jsonb,'reports','[]'::jsonb,'relations','[]'::jsonb,'command',receipt,'nextCursor',NULL,'lease',dreamecho_community.lease_v1(t,p,r,role_name,epoch,authorization_arg,subject_until,purpose_name));
END $$;
CREATE FUNCTION dreamecho_community.purpose_check_v1(t text,p text,r text,epoch bigint,authorization_arg bigint,purpose_name text)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN PERFORM dreamecho_community.gate_v1(t,p,r,'OPERATOR',epoch,authorization_arg,purpose_name,false);RETURN true;END $$;

CREATE FUNCTION dreamecho_community.original_check_v1(t text,p text,r text,epoch bigint,authorization_arg bigint,key text)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE purpose_name text;BEGIN
 IF NOT dreamecho_operations.context_matches(t,p,r)OR key!~'^[A-Za-z0-9_-]{16,128}$'OR NOT dreamecho_operations.author_execution_login_safe(session_user,false)THEN RAISE EXCEPTION 'Exact original moderator identity required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_commerce.lock_performance_account_actor(t,r,'OPERATOR',epoch,authorization_arg);
 SELECT CASE WHEN action='resolve_report'THEN'community_safety_reports'ELSE'community_text_review'END INTO purpose_name FROM dreamecho_community.commands_v1 WHERE(tenant_id,principal_id,region,original_key,role_name)=(t,p,r,key,'OPERATOR');IF purpose_name IS NULL THEN RAISE EXCEPTION 'Original metadata unavailable' USING ERRCODE='P0002';END IF;
 PERFORM dreamecho_community.gate_v1(t,p,r,'OPERATOR',epoch,authorization_arg,purpose_name,false);RETURN true;
END $$;

REVOKE ALL ON ALL FUNCTIONS IN SCHEMA dreamecho_community FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_community.execute_v1(text,text,text,text,bigint,bigint,timestamptz,text,text,text,jsonb) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_community.read_v1(text,text,text,text,bigint,bigint,timestamptz,jsonb,jsonb) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_community.original_v1(text,text,text,text,bigint,bigint,timestamptz,text) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_community.purpose_check_v1(text,text,text,bigint,bigint,text) TO dreamecho_core;
GRANT EXECUTE ON FUNCTION dreamecho_community.original_check_v1(text,text,text,bigint,bigint,text) TO dreamecho_core;
RESET ROLE;
