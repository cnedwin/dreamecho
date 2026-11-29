-- R30: explicit governed RESULT adoption, no new generation or financial write.
-- Receipt bodies contain metadata only. Full editor input is transaction-local.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_content.generation_adoptions (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL CHECK(operation_id ~ '^de_operation_[0-9a-hjkmnp-tv-z]{26}$'),
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),request_fingerprint dreamecho_identity.digest NOT NULL,
 receipt_json text NOT NULL CHECK(octet_length(receipt_json) BETWEEN 2 AND 16384 AND jsonb_typeof(receipt_json::jsonb)='object'),
 creation_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,principal_id,region,idempotency_key),UNIQUE(operation_id),UNIQUE(tenant_id,principal_id,region,operation_id),
 UNIQUE(tenant_id,principal_id,region,creation_xid),
 FOREIGN KEY(tenant_id,principal_id,region) REFERENCES dreamecho_identity.principals
);
-- Target roots are carried by database revision triggers, independently of UI
-- flags or request shape. A generation result is a parent, never body authority.
CREATE TABLE dreamecho_content.generation_adoption_roots (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 target_kind text NOT NULL CHECK(target_kind IN('character_revision','world_draft_revision')),
 target_id dreamecho_identity.opaque_id NOT NULL,target_revision dreamecho_identity.safe_counter NOT NULL CHECK(target_revision>0),
 source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL CHECK(source_revision>0),source_hash dreamecho_identity.digest NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,target_kind,target_id,target_revision,source_id,source_revision),
 FOREIGN KEY(tenant_id,principal_id,region,source_id,source_revision) REFERENCES dreamecho_content.generation_sources
);
-- A persisted metadata obligation closes the write even if a caller clears or
-- replaces transaction-local settings before deferred constraints run.
CREATE TABLE dreamecho_content.generation_adoption_writes (
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 operation_id dreamecho_identity.opaque_id NOT NULL,target_kind text NOT NULL,target_id dreamecho_identity.opaque_id NOT NULL,target_revision dreamecho_identity.safe_counter NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,operation_id),
 UNIQUE(tenant_id,principal_id,region,target_kind,target_id,target_revision),
 FOREIGN KEY(tenant_id,principal_id,region,operation_id) REFERENCES dreamecho_content.generation_adoptions(tenant_id,principal_id,region,operation_id) DEFERRABLE INITIALLY DEFERRED
);

-- A generation dependency erases logical versions, never independent equal bytes.
CREATE TABLE dreamecho_content.generation_revision_suppressions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 target_kind text NOT NULL CHECK(target_kind IN('character_revision','world_draft_revision')),target_id dreamecho_identity.opaque_id NOT NULL,target_revision dreamecho_identity.safe_counter NOT NULL CHECK(target_revision>0),content_hash dreamecho_identity.digest NOT NULL,
 erasure_id dreamecho_identity.opaque_id NOT NULL UNIQUE,erased_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,target_kind,target_id,target_revision)
);
CREATE INDEX generation_revision_suppression_body ON dreamecho_content.generation_revision_suppressions(tenant_id,principal_id,region,target_kind,content_hash);
CREATE TRIGGER generation_revision_suppression_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.generation_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE FUNCTION dreamecho_content.generation_revision_erased_at(t text,p text,r text,k text,i text,v bigint)RETURNS timestamptz LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$ SELECT z.erased_at FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.target_kind=k AND z.target_id=i AND z.target_revision=v $$;
CREATE FUNCTION dreamecho_content.all_generation_body_references_erased(t text,p text,r text,k text,h text)RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT CASE k WHEN 'character_revision'THEN
 EXISTS(SELECT 1 FROM dreamecho_content.character_revisions q WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.content_hash=h)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.character_revisions q WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.content_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.target_kind=k AND z.target_id=q.character_asset_id AND z.target_revision=q.revision AND z.content_hash=q.content_hash))
 WHEN 'world_draft_revision'THEN
 EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions q WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.content_hash=h)
 AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions q WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.content_hash=h AND NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.target_kind=k AND z.target_id=q.package_id AND z.target_revision=q.revision AND z.content_hash=q.content_hash)AND NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions z WHERE z.tenant_id=t AND z.principal_id=p AND z.region=r AND z.package_id=q.package_id AND z.revision=q.revision))
 ELSE false END
$$;

CREATE FUNCTION dreamecho_content.require_generation_adoption(t text,p text,r text)
RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s jsonb:=nullif(current_setting('dreamecho.content.adoption',true),'')::jsonb;q jsonb;target jsonb;a jsonb;ed jsonb;g dreamecho_content.generation_sources%ROWTYPE;ad dreamecho_commerce.performance_admissions%ROWTYPE;term dreamecho_commerce.performance_terminal_receipts%ROWTYPE;descriptor jsonb;
BEGIN
 IF dreamecho_commerce.performance_account_closed(s,ARRAY['operationId','idempotencyKey','requestFingerprint','actor','request','resultSource','definitionHash','definitionJSON']) IS NOT TRUE
 OR dreamecho_commerce.performance_account_closed(s->'request',ARRAY['ownerScopeHash','source','target','field','definition']) IS NOT TRUE
 OR s->'actor'->>'purpose' IS DISTINCT FROM 'author_result_read' THEN RAISE EXCEPTION 'Closed actual adoption stage required' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_content.lock_generation_governance(t,p,r,s->'actor','EXCLUSIVE');
 a:=s->'request';q:=a->'source';target:=a->'target';
 IF a->>'ownerScopeHash' IS DISTINCT FROM dreamecho_commerce.performance_owner_scope_hash(t,p,r)
 OR q->>'ownerScopeHash' IS DISTINCT FROM a->>'ownerScopeHash'
 OR dreamecho_commerce.performance_account_closed(q,ARRAY['ownerScopeHash','operationId','admissionContentHash','terminalContentHash','resultId','resultContentHash']) IS NOT TRUE
 OR (a->>'field' IN('publicDescription','tags','synopsis')) IS NOT TRUE
 OR jsonb_typeof(a->'definition') IS DISTINCT FROM 'object'
 OR jsonb_typeof(s->'definitionJSON') IS DISTINCT FROM 'string' OR octet_length(s->>'definitionJSON')>983040
 OR (s->>'definitionJSON')::jsonb IS DISTINCT FROM a->'definition' OR s->>'definitionHash' IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(s->>'definitionJSON')
 OR jsonb_typeof(s->'operationId') IS DISTINCT FROM 'string' OR (s->>'operationId' ~ '^de_operation_[0-9a-hjkmnp-tv-z]{26}$') IS NOT TRUE
 OR jsonb_typeof(s->'idempotencyKey') IS DISTINCT FROM 'string' OR (s->>'idempotencyKey' ~ '^[A-Za-z0-9_-]{16,128}$') IS NOT TRUE THEN RAISE EXCEPTION 'Actual owner and closed adoption target required' USING ERRCODE='23514';END IF;
 descriptor:=jsonb_build_object('kind','dreamecho.content_generation.adopt.v1','ownerScopeHash',a->'ownerScopeHash','source',q,'target',target,'field',a->'field','definitionHash',s->'definitionHash');
 IF s->>'requestFingerprint' IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(dreamecho_operations.routing_jcs_value(descriptor)) THEN RAISE EXCEPTION 'Exact adoption request fingerprint required' USING ERRCODE='23514';END IF;
 -- Retained governance precedes operation control; no fresh policy or executor.
 PERFORM pg_advisory_xact_lock(hashtextextended('dreamecho.performance.operation.v1:'||dreamecho_commerce.performance_owner_scope_hash(t,p,r)||':'||(q->>'operationId'),0));
 PERFORM 1 FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=q->>'operationId' FOR SHARE;
 SELECT * INTO ad FROM dreamecho_commerce.performance_admissions WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=q->>'operationId';
 SELECT * INTO term FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=q->>'operationId';
 IF ad.operation_id IS NULL OR term.terminal_kind IS DISTINCT FROM 'committed' OR ad.content_hash IS DISTINCT FROM q->>'admissionContentHash' OR term.content_hash IS DISTINCT FROM q->>'terminalContentHash'
 OR term.terminal_json::jsonb->'result'->>'resultId' IS DISTINCT FROM q->>'resultId'
 OR term.result_source_hash IS DISTINCT FROM q->>'resultContentHash'
 OR s->'resultSource' IS DISTINCT FROM jsonb_build_object('ownerScopeHash',ad.owner_scope_hash,'sourceId',term.result_source_id,'sourceRevision',term.result_source_revision,'contentHash',term.result_source_hash) THEN RAISE EXCEPTION 'Actual immutable committed result required' USING ERRCODE='23514';END IF;
 ed:=ad.admission_json::jsonb->'binding'->'task'->'purpose'->'editor';
 IF target->>'kind'='character_asset' THEN
  IF dreamecho_commerce.performance_account_closed(target,ARRAY['kind','characterAssetId','revision','contentHash','etag']) IS NOT TRUE OR ed->>'kind' IS DISTINCT FROM 'character_asset' OR ed->>'characterAssetId' IS DISTINCT FROM target->>'characterAssetId' OR a->>'field' NOT IN('publicDescription','tags') THEN RAISE EXCEPTION 'Exact saved character target required' USING ERRCODE='23514';END IF;
 ELSIF target->>'kind'='world_draft' THEN
  IF dreamecho_commerce.performance_account_closed(target,ARRAY['kind','packageId','draftId','revision','contentHash','etag','locale']) IS NOT TRUE OR ed->>'kind' IS DISTINCT FROM 'world_draft' OR ed->>'packageId' IS DISTINCT FROM target->>'packageId' OR a->>'field' IS DISTINCT FROM 'synopsis' THEN RAISE EXCEPTION 'Exact saved world target required' USING ERRCODE='23514';END IF;
 ELSE RAISE EXCEPTION 'Closed saved target required' USING ERRCODE='23514';END IF;
 IF jsonb_typeof(target->'revision') IS DISTINCT FROM 'number' OR target->'revision' IS DISTINCT FROM to_jsonb((target->>'revision')::bigint) OR (target->>'revision')::bigint NOT BETWEEN 1 AND 9007199254740990 THEN RAISE EXCEPTION 'Exact positive nonexhausted target revision required' USING ERRCODE='23514';END IF;
 SELECT * INTO g FROM dreamecho_content.generation_sources WHERE tenant_id=t AND principal_id=p AND region=r AND source_id=term.result_source_id AND source_revision=term.result_source_revision AND content_hash=term.result_source_hash;
 PERFORM dreamecho_content.check_generation_source_access(t,p,r,g.source_id,g.source_revision,s->'actor');
 IF g.source_kind IS DISTINCT FROM 'RESULT' OR g.body_state IS DISTINCT FROM 'AVAILABLE' OR g.body_json IS NULL OR dreamecho_content.generation_source_resolved_state(t,p,r,g.source_id,g.source_revision) IS DISTINCT FROM 'AVAILABLE' THEN RAISE EXCEPTION 'Current governed result body required' USING ERRCODE='23514';END IF;
 IF (a->>'field'='tags' AND g.body_json::jsonb->>'kind' IS DISTINCT FROM 'tags') OR (a->>'field'<>'tags' AND g.body_json::jsonb->>'kind' IS DISTINCT FROM 'text') THEN RAISE EXCEPTION 'Exact result kind and field required' USING ERRCODE='23514';END IF;
 RETURN s;
END $$;
CREATE FUNCTION dreamecho_content.carry_generation_adoption_roots()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE k text;i text;s jsonb;target jsonb;previous jsonb;body jsonb;payload jsonb;node text;resolved jsonb;stage text:=nullif(current_setting('dreamecho.content.adoption',true),'');count_roots integer;
BEGIN
 IF TG_TABLE_NAME='character_revisions' THEN k:='character_revision';i:=NEW.character_asset_id;ELSE k:='world_draft_revision';i:=NEW.package_id;END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF NEW.revision>1 THEN
  INSERT INTO dreamecho_content.generation_adoption_roots SELECT tenant_id,principal_id,region,target_kind,target_id,NEW.revision,source_id,source_revision,source_hash FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND target_kind=k AND target_id=i AND target_revision=NEW.revision-1;
 END IF;
 IF stage IS NOT NULL AND (stage::jsonb->>'operationId')=NEW.operation_id THEN
  s:=dreamecho_content.require_generation_adoption(NEW.tenant_id,NEW.principal_id,NEW.region);target:=s->'request'->'target';previous:=s->'request'->'definition';
  IF NEW.revision IS DISTINCT FROM (target->>'revision')::bigint+1 OR NEW.revision<2 THEN RAISE EXCEPTION 'Exact target CAS required' USING ERRCODE='23514';END IF;
  IF k='character_revision' THEN
   IF target->>'kind' IS DISTINCT FROM 'character_asset' OR target->>'characterAssetId' IS DISTINCT FROM i OR NOT EXISTS(SELECT 1 FROM dreamecho_content.character_revisions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND character_asset_id=i AND revision=NEW.revision-1 AND content_hash=target->>'contentHash' AND etag=target->>'etag') THEN RAISE EXCEPTION 'Exact character predecessor required' USING ERRCODE='23514';END IF;
   SELECT definition_json::jsonb INTO body FROM dreamecho_content.character_definition_bodies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND body_state='ACTIVE';
  ELSE
   IF target->>'kind' IS DISTINCT FROM 'world_draft' OR target->>'packageId' IS DISTINCT FROM i OR target->>'draftId' IS DISTINCT FROM NEW.draft_id OR target->>'locale' IS DISTINCT FROM NEW.locale OR NOT EXISTS(SELECT 1 FROM dreamecho_content.draft_revisions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND package_id=i AND revision=NEW.revision-1 AND content_hash=target->>'contentHash' AND etag=target->>'etag') THEN RAISE EXCEPTION 'Exact draft predecessor required' USING ERRCODE='23514';END IF;
   SELECT definition_json::jsonb INTO body FROM dreamecho_content.private_definition_bodies WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND body_state='ACTIVE';
  END IF;
  SELECT body_json::jsonb INTO payload FROM dreamecho_content.generation_sources WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND source_id=s->'resultSource'->>'sourceId' AND source_revision=(s->'resultSource'->>'sourceRevision')::bigint;
  IF body IS NULL OR NOT previous ? (s->'request'->>'field') OR body IS DISTINCT FROM jsonb_set(previous,ARRAY[s->'request'->>'field'],CASE WHEN s->'request'->>'field'='tags' THEN payload->'tags' ELSE payload->'text' END,false) THEN RAISE EXCEPTION 'Only exact selected result field may replace the captured editor value' USING ERRCODE='23514';END IF;
  INSERT INTO dreamecho_content.generation_adoption_roots VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,k,i,NEW.revision,s->'resultSource'->>'sourceId',(s->'resultSource'->>'sourceRevision')::bigint,s->'resultSource'->>'contentHash') ON CONFLICT DO NOTHING;
  INSERT INTO dreamecho_content.generation_adoption_writes VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.operation_id,k,i,NEW.revision);
 END IF;
 SELECT count(*) INTO count_roots FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND target_kind=k AND target_id=i AND target_revision=NEW.revision;
 IF count_roots>64 THEN RAISE EXCEPTION 'Complete adoption roots budget exceeded' USING ERRCODE='54000';END IF;
 FOR node IN SELECT 'generation_source|'||source_id||'||'||source_revision||'|'||substr(source_hash,8) FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND target_kind=k AND target_id=i AND target_revision=NEW.revision LOOP
  resolved:=dreamecho_content.visit_generation_source(NEW.tenant_id,NEW.principal_id,NEW.region,node,ARRAY[]::text[],'{}'::jsonb,0);
  IF (resolved->>'erased')::boolean THEN RAISE EXCEPTION 'Erased generation ancestor cannot be resaved' USING ERRCODE='23514';END IF;
 END LOOP;
 RETURN NEW;
END $$;
CREATE TRIGGER character_generation_roots AFTER INSERT ON dreamecho_content.character_revisions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.carry_generation_adoption_roots();
CREATE TRIGGER draft_generation_roots AFTER INSERT ON dreamecho_content.draft_revisions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.carry_generation_adoption_roots();
-- Extend only parent discovery; the existing bounded/cycle-checked resolver is
-- reused for transitive saved revisions and body erasure propagation.
ALTER FUNCTION dreamecho_content.generation_parent_keys(text,text,text,text) RENAME TO generation_parent_keys_before_adoption;
CREATE FUNCTION dreamecho_content.generation_parent_keys(t text,p text,r text,k text)RETURNS text[] LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE out_keys text[];extra text[];
BEGIN
 out_keys:=dreamecho_content.generation_parent_keys_before_adoption(t,p,r,k);
 IF split_part(k,'|',1) IN('character_revision','world_draft_revision') THEN
  SELECT coalesce(array_agg('generation_source|'||source_id||'||'||source_revision||'|'||substr(source_hash,8) ORDER BY source_id,source_revision),ARRAY[]::text[]) INTO extra FROM dreamecho_content.generation_adoption_roots WHERE tenant_id=t AND principal_id=p AND region=r AND target_kind=split_part(k,'|',1) AND target_id=split_part(k,'|',2) AND target_revision=split_part(k,'|',4)::bigint;
  out_keys:=out_keys||extra;
 END IF;RETURN out_keys;
END $$;
CREATE FUNCTION dreamecho_content.guard_generation_adoption_receipt()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s jsonb;j jsonb:=NEW.receipt_json::jsonb;m jsonb;actual jsonb;at timestamptz;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Adoption original immutable' USING ERRCODE='23514';END IF;
 PERFORM dreamecho_operations.routing_canonical_json(NEW.receipt_json,16384);
 s:=dreamecho_content.require_generation_adoption(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF j->'previous'->>'kind'='character_asset' THEN
  SELECT jsonb_build_object('kind','character_asset','characterAssetId',character_asset_id,'revision',revision,'contentHash',content_hash,'etag',etag),created_at INTO m,at FROM dreamecho_content.character_revisions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND operation_kind='character.update';
 ELSE
  SELECT jsonb_build_object('kind','world_draft','packageId',package_id,'draftId',draft_id,'revision',revision,'contentHash',content_hash,'etag',etag,'locale',locale),created_at INTO m,at FROM dreamecho_content.draft_revisions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND operation_kind='package.update';
 END IF;
 IF dreamecho_commerce.performance_account_closed(j,ARRAY['operationId','ownerScopeHash','idempotencyKey','requestFingerprint','source','resultSource','field','previous','metadata','definitionHash','createdAt']) IS NOT TRUE OR m IS NULL
 OR NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_adoption_writes w WHERE w.tenant_id=NEW.tenant_id AND w.principal_id=NEW.principal_id AND w.region=NEW.region AND w.operation_id=NEW.operation_id AND w.target_revision=(m->>'revision')::bigint AND ((m->>'kind'='character_asset' AND w.target_kind='character_revision' AND w.target_id=m->>'characterAssetId') OR(m->>'kind'='world_draft' AND w.target_kind='world_draft_revision' AND w.target_id=m->>'packageId')))
 OR j->>'operationId' IS DISTINCT FROM NEW.operation_id OR j->>'idempotencyKey' IS DISTINCT FROM NEW.idempotency_key OR j->>'requestFingerprint' IS DISTINCT FROM NEW.request_fingerprint
 OR NEW.operation_id IS DISTINCT FROM s->>'operationId' OR NEW.idempotency_key IS DISTINCT FROM s->>'idempotencyKey' OR NEW.request_fingerprint IS DISTINCT FROM s->>'requestFingerprint'
 OR j->'metadata' IS DISTINCT FROM m OR j->'previous' IS DISTINCT FROM s->'request'->'target' OR j->'source' IS DISTINCT FROM s->'request'->'source' OR j->'resultSource' IS DISTINCT FROM s->'resultSource'
 OR j->'ownerScopeHash' IS DISTINCT FROM s->'request'->'ownerScopeHash' OR j->'field' IS DISTINCT FROM s->'request'->'field' OR j->'definitionHash' IS DISTINCT FROM s->'definitionHash'
 OR dreamecho_commerce.performance_account_timestamp_ns(j->>'createdAt') IS DISTINCT FROM extract(epoch FROM at)*1000000000 THEN RAISE EXCEPTION 'Exact atomic saved revision and metadata original required' USING ERRCODE='23514';END IF;
 NEW.creation_xid:=pg_current_xact_id();RETURN NEW;
END $$;
CREATE TRIGGER adoption_receipt_guard BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_content.generation_adoptions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_adoption_receipt();
CREATE FUNCTION dreamecho_content.close_generation_adoption_revision()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s jsonb:=nullif(current_setting('dreamecho.content.adoption',true),'')::jsonb;
BEGIN
 IF s->>'operationId'=NEW.operation_id AND NOT EXISTS(SELECT 1 FROM dreamecho_content.generation_adoptions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND operation_id=NEW.operation_id AND creation_xid=pg_current_xact_id()) THEN RAISE EXCEPTION 'Adoption revision requires same-transaction receipt' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER character_adoption_closed AFTER INSERT ON dreamecho_content.character_revisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_generation_adoption_revision();
CREATE CONSTRAINT TRIGGER draft_adoption_closed AFTER INSERT ON dreamecho_content.draft_revisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_generation_adoption_revision();
CREATE TRIGGER adoption_root_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.generation_adoption_roots FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE TRIGGER adoption_write_immutable BEFORE UPDATE OR DELETE ON dreamecho_content.generation_adoption_writes FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_except();
CREATE FUNCTION dreamecho_content.guard_generation_adoption_root()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 -- Only the retained immutable revision trigger can create/carry these edges.
 -- An owner cannot attach an arbitrary source by issuing raw INSERT.
 IF pg_trigger_depth()<2 OR dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region) IS NOT TRUE THEN RAISE EXCEPTION 'Actual Content revision lineage writer required' USING ERRCODE='42501';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER adoption_root_guard BEFORE INSERT ON dreamecho_content.generation_adoption_roots FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_adoption_root();
CREATE TRIGGER adoption_write_guard BEFORE INSERT ON dreamecho_content.generation_adoption_writes FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_adoption_root();
CREATE OR REPLACE FUNCTION dreamecho_content.visit_generation_source(t text,p text,r text,k text,trail text[],memo jsonb,nodes integer,edges integer DEFAULT 0)
RETURNS jsonb LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE kind text:=split_part(k,'|',1);i text:=split_part(k,'|',2);j text:=split_part(k,'|',3);v bigint:=split_part(k,'|',4)::bigint;h text:='sha256:'||split_part(k,'|',5);
 state text;erased boolean:=false;depth integer:=0;child text;result jsonb;entry jsonb;count_nodes integer:=nodes;count_edges integer:=edges;parent_keys text[];available text;
BEGIN
 IF k=ANY(trail) THEN RAISE EXCEPTION 'Generation dependency cycle' USING ERRCODE='23514'; END IF;
 IF memo ? k THEN RETURN jsonb_build_object('memo',memo,'depth',(memo->k->>'depth')::integer,'erased',(memo->k->>'erased')::boolean,'nodes',nodes,'edges',edges); END IF;
 IF cardinality(trail)>64 OR nodes>=4096 THEN RAISE EXCEPTION 'Complete generation DAG budget exceeded' USING ERRCODE='54000'; END IF;
 count_nodes:=count_nodes+1;
 IF kind='generation_source' THEN
  SELECT g.body_state INTO state FROM dreamecho_content.generation_sources g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.source_id=i AND g.source_revision=v AND g.content_hash=h;
  IF NOT FOUND THEN RAISE EXCEPTION 'Exact generation dependency missing' USING ERRCODE='23514'; END IF;
  erased:=state='ERASED' OR EXISTS(SELECT 1 FROM dreamecho_content.generation_source_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.source_id=i AND x.source_revision=v);
 ELSIF kind='character_revision' THEN
  erased:=EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.content_hash=h)OR EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.target_kind='character_revision'AND x.target_id=i AND x.target_revision=v AND x.content_hash=h);
  IF NOT erased THEN
   SELECT b.body_state INTO available FROM dreamecho_content.character_revisions q JOIN dreamecho_content.character_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.character_asset_id=i AND q.revision=v AND q.content_hash=h;
   IF NOT FOUND THEN RAISE EXCEPTION 'Exact frozen character dependency missing' USING ERRCODE='23514'; END IF;
   erased:=available<>'ACTIVE';
  END IF;
 ELSIF kind='world_draft_revision' THEN
  erased:=EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.content_hash=h) OR EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.package_id=i AND x.revision=v)OR EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions x WHERE x.tenant_id=t AND x.principal_id=p AND x.region=r AND x.target_kind='world_draft_revision'AND x.target_id=i AND x.target_revision=v AND x.content_hash=h);
  IF NOT erased THEN
   SELECT b.body_state INTO available FROM dreamecho_content.draft_revisions q JOIN dreamecho_content.private_definition_bodies b USING(tenant_id,principal_id,region,content_hash) WHERE q.tenant_id=t AND q.principal_id=p AND q.region=r AND q.package_id=i AND q.draft_id=j AND q.revision=v AND q.content_hash=h;
   IF NOT FOUND THEN RAISE EXCEPTION 'Exact frozen saved world dependency missing' USING ERRCODE='23514'; END IF;
   erased:=available<>'ACTIVE';
  END IF;
 ELSE RAISE EXCEPTION 'Closed generation dependency kind required' USING ERRCODE='23514';END IF;
 parent_keys:=dreamecho_content.generation_parent_keys(t,p,r,k);count_edges:=count_edges+cardinality(parent_keys);
 IF count_edges>65536 THEN RAISE EXCEPTION 'Complete generation edge budget exceeded' USING ERRCODE='54000';END IF;
 FOREACH child IN ARRAY parent_keys LOOP
  result:=dreamecho_content.visit_generation_source(t,p,r,child,trail||k,memo,count_nodes,count_edges);
  memo:=result->'memo';count_nodes:=(result->>'nodes')::integer;count_edges:=(result->>'edges')::integer;depth:=greatest(depth,1+(result->>'depth')::integer);erased:=erased OR (result->>'erased')::boolean;
  IF depth>64 THEN RAISE EXCEPTION 'Generation DAG depth exceeded' USING ERRCODE='54000';END IF;
 END LOOP;
 entry:=jsonb_build_object('depth',depth,'erased',erased,'parents',to_jsonb(parent_keys));memo:=jsonb_set(memo,ARRAY[k],entry,true);
 IF octet_length(memo::text)>16777216 THEN RAISE EXCEPTION 'Complete generation closure byte budget exceeded' USING ERRCODE='54000';END IF;
  RETURN jsonb_build_object('memo',memo,'depth',depth,'erased',erased,'nodes',count_nodes,'edges',count_edges);
END $$;
CREATE OR REPLACE FUNCTION dreamecho_content.guard_character_body() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Character body identity is retained' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.body_state<>'ACTIVE' OR EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash) THEN RAISE EXCEPTION 'New character body must be unsuppressed' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-ARRAY['definition_json','body_state','erased_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['definition_json','body_state','erased_at']) OR OLD.body_state<>'ACTIVE' OR NEW.body_state<>'ERASED' OR NEW.definition_json IS NOT NULL OR NEW.erased_at IS NULL OR NOT(EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND erased_at=NEW.erased_at)OR(dreamecho_content.all_generation_body_references_erased(NEW.tenant_id,NEW.principal_id,NEW.region,'character_revision',NEW.content_hash)AND EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.target_kind='character_revision'AND z.content_hash=NEW.content_hash AND z.erased_at=NEW.erased_at))) THEN
  RAISE EXCEPTION 'Only irreversible suppressed character redaction is allowed' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_content.guard_private_body() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'Private content metadata cannot be removed' USING ERRCODE='23514'; END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF TG_OP='INSERT' THEN
  IF NEW.body_state<>'ACTIVE' OR EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash) THEN RAISE EXCEPTION 'Suppressed private content cannot be recreated' USING ERRCODE='23514'; END IF;
 ELSIF (to_jsonb(NEW)-ARRAY['definition_json','body_state','erased_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['definition_json','body_state','erased_at']) OR OLD.body_state<>'ACTIVE' OR NEW.body_state<>'ERASED' OR NEW.definition_json IS NOT NULL OR NOT(EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND content_hash=NEW.content_hash AND erased_at=NEW.erased_at)OR(dreamecho_content.all_generation_body_references_erased(NEW.tenant_id,NEW.principal_id,NEW.region,'world_draft_revision',NEW.content_hash)AND EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.target_kind='world_draft_revision'AND z.content_hash=NEW.content_hash AND z.erased_at=NEW.erased_at))) THEN
  RAISE EXCEPTION 'Private content body permits only tombstoned irreversible erasure' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION dreamecho_content.guard_generation_revision_suppression()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE h text;d text:='';proof jsonb;
BEGIN
 IF pg_trigger_depth()<2 OR dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)IS NOT TRUE THEN RAISE EXCEPTION 'Actual logical dependency erasure trigger required' USING ERRCODE='42501';END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF NEW.target_kind='character_revision'THEN SELECT q.content_hash INTO h FROM dreamecho_content.character_revisions q WHERE q.tenant_id=NEW.tenant_id AND q.principal_id=NEW.principal_id AND q.region=NEW.region AND q.character_asset_id=NEW.target_id AND q.revision=NEW.target_revision;
 ELSE SELECT q.content_hash,q.draft_id INTO h,d FROM dreamecho_content.draft_revisions q WHERE q.tenant_id=NEW.tenant_id AND q.principal_id=NEW.principal_id AND q.region=NEW.region AND q.package_id=NEW.target_id AND q.revision=NEW.target_revision;END IF;
 IF h IS NULL OR h IS DISTINCT FROM NEW.content_hash THEN RAISE EXCEPTION 'Exact actual logical revision required' USING ERRCODE='23514';END IF;
 proof:=dreamecho_content.visit_generation_source(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.target_kind||'|'||NEW.target_id||'|'||d||'|'||NEW.target_revision||'|'||substr(h,8),ARRAY[]::text[],'{}'::jsonb,0);
 IF(proof->>'erased')::boolean IS NOT TRUE THEN RAISE EXCEPTION 'Independent equal bytes are not an erased ancestor' USING ERRCODE='23514';END IF;
 NEW.erased_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER generation_revision_suppression_guard BEFORE INSERT ON dreamecho_content.generation_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_revision_suppression();
-- A new reference cannot read through a suppressed logical character revision.
CREATE FUNCTION dreamecho_content.guard_generation_logical_dependency()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE proof jsonb;
BEGIN
 IF TG_TABLE_NAME='draft_character_dependencies'THEN
  IF EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.target_kind='character_revision'AND z.target_id=NEW.character_asset_id AND z.target_revision=NEW.character_revision)THEN RAISE EXCEPTION 'Suppressed logical character reference' USING ERRCODE='23514';END IF;
 ELSE
  proof:=dreamecho_content.visit_generation_source(NEW.tenant_id,NEW.principal_id,NEW.region,'world_draft_revision|'||NEW.package_id||'|'||NEW.draft_id||'|'||NEW.revision||'|'||substr(NEW.content_hash,8),ARRAY[]::text[],'{}'::jsonb,0);
  IF(proof->>'erased')::boolean THEN RAISE EXCEPTION 'Suppressed logical playtest source' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE TRIGGER generation_logical_character_reference BEFORE INSERT ON dreamecho_content.draft_character_dependencies FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_logical_dependency();
CREATE TRIGGER generation_logical_playtest_source BEFORE INSERT ON dreamecho_content.private_playtest_grants FOR EACH ROW EXECUTE FUNCTION dreamecho_content.guard_generation_logical_dependency();

CREATE FUNCTION dreamecho_content.propagate_adoption_erasure()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE candidate record;proof jsonb;eid text;changed integer;progress integer;
BEGIN
 IF pg_trigger_depth()>1 AND current_setting('dreamecho.content.adoption_erasure_active',true)='true'THEN RETURN NEW;END IF;
 PERFORM dreamecho_content.lock_private_draft_owner(NEW.tenant_id,NEW.principal_id,NEW.region);
 IF dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)IS NOT TRUE THEN RAISE EXCEPTION 'Actual erasure owner required' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.content.adoption_erasure_active','true',true);
 LOOP
  progress:=0;
  FOR candidate IN
   SELECT DISTINCT ar.target_kind,ar.target_id,ar.target_revision,c.content_hash,''::text draft_id FROM dreamecho_content.generation_adoption_roots ar JOIN dreamecho_content.character_revisions c ON c.tenant_id=ar.tenant_id AND c.principal_id=ar.principal_id AND c.region=ar.region AND c.character_asset_id=ar.target_id AND c.revision=ar.target_revision WHERE ar.tenant_id=NEW.tenant_id AND ar.principal_id=NEW.principal_id AND ar.region=NEW.region AND ar.target_kind='character_revision'
   UNION
   SELECT DISTINCT ar.target_kind,ar.target_id,ar.target_revision,c.content_hash,c.draft_id::text FROM dreamecho_content.generation_adoption_roots ar JOIN dreamecho_content.draft_revisions c ON c.tenant_id=ar.tenant_id AND c.principal_id=ar.principal_id AND c.region=ar.region AND c.package_id=ar.target_id AND c.revision=ar.target_revision WHERE ar.tenant_id=NEW.tenant_id AND ar.principal_id=NEW.principal_id AND ar.region=NEW.region AND ar.target_kind='world_draft_revision'
   UNION
   SELECT DISTINCT 'world_draft_revision',d.package_id,d.revision,q.content_hash,q.draft_id::text FROM dreamecho_content.draft_character_dependencies d JOIN dreamecho_content.generation_revision_suppressions z ON z.tenant_id=d.tenant_id AND z.principal_id=d.principal_id AND z.region=d.region AND z.target_kind='character_revision'AND z.target_id=d.character_asset_id AND z.target_revision=d.character_revision JOIN dreamecho_content.draft_revisions q ON q.tenant_id=d.tenant_id AND q.principal_id=d.principal_id AND q.region=d.region AND q.package_id=d.package_id AND q.revision=d.revision WHERE d.tenant_id=NEW.tenant_id AND d.principal_id=NEW.principal_id AND d.region=NEW.region
  LOOP
   IF EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=NEW.tenant_id AND z.principal_id=NEW.principal_id AND z.region=NEW.region AND z.target_kind=candidate.target_kind AND z.target_id=candidate.target_id AND z.target_revision=candidate.target_revision)THEN CONTINUE;END IF;
   proof:=dreamecho_content.visit_generation_source(NEW.tenant_id,NEW.principal_id,NEW.region,candidate.target_kind||'|'||candidate.target_id||'|'||candidate.draft_id||'|'||candidate.target_revision||'|'||substr(candidate.content_hash,8),ARRAY[]::text[],'{}'::jsonb,0);
   IF(proof->>'erased')::boolean THEN
    eid:='de_erasure_'||substr(encode(sha256(convert_to(NEW.tenant_id::text||':'||NEW.principal_id::text||':'||NEW.region||':'||NEW.erasure_id::text||':'||candidate.target_kind||':'||candidate.target_id||':'||candidate.target_revision,'UTF8')),'hex'),1,26);
    INSERT INTO dreamecho_content.generation_revision_suppressions(tenant_id,principal_id,region,target_kind,target_id,target_revision,content_hash,erasure_id)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,candidate.target_kind,candidate.target_id,candidate.target_revision,candidate.content_hash,eid)ON CONFLICT DO NOTHING;
    GET DIAGNOSTICS changed=ROW_COUNT;progress:=progress+changed;
   END IF;
  END LOOP;
  EXIT WHEN progress=0;
 END LOOP;
 -- Shared bytes are retained while ANY independent historical revision lives.
 UPDATE dreamecho_content.character_definition_bodies b SET body_state='ERASED',definition_json=NULL,erased_at=z.erased_at FROM(SELECT content_hash,min(erased_at)erased_at FROM dreamecho_content.generation_revision_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND target_kind='character_revision'GROUP BY content_hash)z WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.content_hash=z.content_hash AND b.body_state='ACTIVE'AND dreamecho_content.all_generation_body_references_erased(b.tenant_id,b.principal_id,b.region,'character_revision',b.content_hash);
 UPDATE dreamecho_content.private_definition_bodies b SET body_state='ERASED',definition_json=NULL,erased_at=z.erased_at FROM(SELECT content_hash,min(erased_at)erased_at FROM dreamecho_content.generation_revision_suppressions WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND target_kind='world_draft_revision'GROUP BY content_hash)z WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.content_hash=z.content_hash AND b.body_state='ACTIVE'AND dreamecho_content.all_generation_body_references_erased(b.tenant_id,b.principal_id,b.region,'world_draft_revision',b.content_hash);
 PERFORM set_config('dreamecho.content.adoption_erasure_active','false',true);RETURN NEW;
END $$;
CREATE TRIGGER generation_adoption_erasure AFTER INSERT ON dreamecho_content.generation_source_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.propagate_adoption_erasure();
CREATE TRIGGER character_adoption_erasure AFTER INSERT ON dreamecho_content.character_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.propagate_adoption_erasure();
CREATE TRIGGER draft_adoption_erasure AFTER INSERT ON dreamecho_content.draft_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.propagate_adoption_erasure();
CREATE TRIGGER draft_revision_adoption_erasure AFTER INSERT ON dreamecho_content.draft_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.propagate_adoption_erasure();
CREATE TRIGGER generation_revision_adoption_erasure AFTER INSERT ON dreamecho_content.generation_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.propagate_adoption_erasure();
CREATE OR REPLACE FUNCTION dreamecho_content.guard_private_playtest_revocation() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE g dreamecho_content.private_playtest_grants%ROWTYPE;j dreamecho_operations.playtest_cleanup_jobs%ROWTYPE;k text;
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Playtest terminal causes are immutable' USING ERRCODE='23514';END IF;
 IF dreamecho_operations.cleanup_grant_matches(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.grant_id) THEN
  j=dreamecho_operations.cleanup_current_job();k=dreamecho_operations.cleanup_terminal(j);
  IF k IN('expired_cleanup','issuer_invalidated') AND NEW.kind=k AND NEW.cause_scope=(CASE WHEN k='expired_cleanup' THEN 'expiry' ELSE 'issuer_witness' END) AND NEW.cause_id=dreamecho_operations.cleanup_cause_id(j,k) THEN RETURN NEW;END IF;
  RAISE EXCEPTION 'Cleanup terminal cause differs from the real DB event' USING ERRCODE='23514';
 END IF;
 SELECT * INTO STRICT g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND grant_id=NEW.grant_id FOR UPDATE;
 IF NEW.kind='explicit_revocation' AND NEW.public_etag<>dreamecho_content.private_playtest_etag(g,2) THEN RAISE EXCEPTION 'Explicit revoke seal mismatch' USING ERRCODE='23514';END IF;
 IF NEW.kind='source_erasure' AND NOT((NEW.cause_scope='world_owner_hash' AND NEW.cause_hash=g.content_hash AND EXISTS(SELECT 1 FROM dreamecho_content.draft_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.content_hash=g.content_hash AND z.erasure_id=NEW.cause_id)) OR(NEW.cause_scope='logical_revision' AND (EXISTS(SELECT 1 FROM dreamecho_content.draft_revision_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.package_id=g.package_id AND z.revision=g.revision AND z.erasure_id=NEW.cause_id)OR EXISTS(SELECT 1 FROM dreamecho_content.generation_revision_suppressions z WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.target_kind='world_draft_revision'AND z.target_id=g.package_id AND z.target_revision=g.revision AND z.content_hash=g.content_hash AND z.erasure_id=NEW.cause_id))) OR(NEW.cause_scope='character_owner_hash' AND EXISTS(SELECT 1 FROM dreamecho_content.character_suppressions z JOIN dreamecho_content.draft_character_dependencies d ON d.tenant_id=z.tenant_id AND d.principal_id=z.principal_id AND d.region=z.region AND d.character_content_hash=z.content_hash WHERE z.tenant_id=g.tenant_id AND z.principal_id=g.principal_id AND z.region=g.region AND z.content_hash=NEW.cause_hash AND z.erasure_id=NEW.cause_id AND d.package_id=g.package_id AND d.revision=g.revision))) THEN RAISE EXCEPTION 'Source cause lacks exact logical provenance' USING ERRCODE='23514';END IF;
 IF NEW.kind='issuer_invalidated' AND dreamecho_content.private_playtest_witness_matches(g) THEN RAISE EXCEPTION 'Issuer is still valid' USING ERRCODE='23514';END IF;
 IF NEW.kind='expired_cleanup' AND g.expires_at>clock_timestamp() THEN RAISE EXCEPTION 'Grant is not expired' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;

CREATE FUNCTION dreamecho_content.invalidate_generation_logical_playtests()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE ids text[];i text;
BEGIN
 IF NEW.target_kind<>'world_draft_revision'THEN RETURN NEW;END IF;
 SELECT array_agg(grant_id ORDER BY grant_id)INTO ids FROM(SELECT g.grant_id FROM dreamecho_content.private_playtest_grants g WHERE g.tenant_id=NEW.tenant_id AND g.principal_id=NEW.principal_id AND g.region=NEW.region AND g.package_id=NEW.target_id AND g.revision=NEW.target_revision AND NOT dreamecho_content.playtest_cleanup_completed(g.tenant_id,g.principal_id,g.region,g.grant_id)LIMIT 33)q;
 IF coalesce(array_length(ids,1),0)>32 THEN RAISE EXCEPTION 'Playtest erasure fanout exceeded hard bound' USING ERRCODE='23514';END IF;
 FOREACH i IN ARRAY coalesce(ids,ARRAY[]::text[])LOOP INSERT INTO dreamecho_content.private_playtest_revocations(tenant_id,principal_id,region,grant_id,kind,cause_scope,cause_id,cause_hash,created_at)VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,i,'source_erasure','logical_revision',NEW.erasure_id,NEW.content_hash,clock_timestamp())ON CONFLICT DO NOTHING;END LOOP;
 RETURN NEW;
END $$;
CREATE TRIGGER generation_revision_playtest_erasure AFTER INSERT ON dreamecho_content.generation_revision_suppressions FOR EACH ROW EXECUTE FUNCTION dreamecho_content.invalidate_generation_logical_playtests();

CREATE FUNCTION dreamecho_content.close_generation_adoption_actor()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE s jsonb:=nullif(current_setting('dreamecho.content.adoption',true),'')::jsonb;
BEGIN
 PERFORM dreamecho_content.require_generation_actor(NEW.tenant_id,NEW.principal_id,NEW.region,s->'actor',false);RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER adoption_actor_closed AFTER INSERT ON dreamecho_content.generation_adoptions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_content.close_generation_adoption_actor();
DO $acl$
DECLARE n text;f record;
BEGIN
 FOREACH n IN ARRAY ARRAY['generation_adoptions','generation_adoption_roots','generation_adoption_writes','generation_revision_suppressions'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_content.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_content.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY owner ON dreamecho_content.%I TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_content.%I FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',n);
 END LOOP;
 GRANT SELECT,INSERT ON dreamecho_content.generation_adoptions,dreamecho_content.generation_adoption_roots,dreamecho_content.generation_adoption_writes,dreamecho_content.generation_revision_suppressions TO dreamecho_core;
 FOR f IN SELECT p.oid::regprocedure AS signature FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='dreamecho_content' AND p.proname IN('require_generation_adoption','carry_generation_adoption_roots','generation_parent_keys','generation_parent_keys_before_adoption','guard_generation_adoption_receipt','close_generation_adoption_revision','guard_generation_adoption_root','propagate_adoption_erasure','close_generation_adoption_actor','generation_revision_erased_at','all_generation_body_references_erased','guard_generation_revision_suppression','guard_generation_logical_dependency','invalidate_generation_logical_playtests') LOOP
  EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery',f.signature);EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO dreamecho_core',f.signature);
 END LOOP;
END $acl$;
RESET ROLE;
