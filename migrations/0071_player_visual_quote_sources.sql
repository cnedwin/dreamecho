-- Install the existing PLAYER visual derivative source path without changing
-- the licensed TTS guard or any original quote/operation identity.
SET ROLE dreamecho_migration_owner;
-- The existing approved-source expiry function runs as publication_gate.
-- Its scope predicate is read-only; keep all data privileges and RLS intact.
GRANT EXECUTE ON FUNCTION dreamecho_operations.object_matches(text,text) TO dreamecho_publication_gate;
ALTER FUNCTION dreamecho_commerce.performance_quote_source_rows(text,text,text,text,text,text,jsonb)
  RENAME TO performance_quote_source_rows_before_visual_v2;

CREATE FUNCTION dreamecho_commerce.performance_quote_source_rows(
  t text, p text, r text, k text, i text, b text, task jsonb
) RETURNS void LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
  capability text := task->'selection'->>'capability';
  mode_key text := task->'selection'->>'modeKey';
  parameters jsonb := task->'parameters';
  numeric_keys text[];
  field text;
  width_value numeric;
  height_value numeric;
  duration_value numeric;
  fps_value numeric;
  body jsonb;
  dialogue_candidates jsonb;
  cue jsonb;
  world_delivery jsonb;
  approved_input jsonb;
  canonical_input text;
BEGIN
  IF k IS DISTINCT FROM 'PLAYER'
     OR task->'purpose'->>'kind' IS DISTINCT FROM 'world_derivative'
     OR coalesce(capability, '') NOT IN ('story_image', 'story_video') THEN
    PERFORM dreamecho_commerce.performance_quote_source_rows_before_visual_v2(t,p,r,k,i,b,task);
    RETURN;
  END IF;

  -- Retains current writer/object scope and the existing memory-governance lock.
  PERFORM dreamecho_operations.lock_player_media_generation(t,p,r,i,b);
  IF task->'quantity' IS DISTINCT FROM to_jsonb(1)
     OR task->'purpose'->>'branchId' IS DISTINCT FROM b
     OR jsonb_typeof(task->'selection'->'modeKey') IS DISTINCT FROM 'string'
     OR mode_key IS NULL OR mode_key NOT IN ('quick_chat','deep_story','soul_mate')
     OR jsonb_typeof(parameters) IS DISTINCT FROM 'object' THEN
    RAISE EXCEPTION 'Exact PLAYER visual task and selected mode required' USING ERRCODE='23514';
  END IF;

  IF capability = 'story_image' THEN
    IF parameters->>'kind' IS DISTINCT FROM 'image'
       OR NOT parameters ?& ARRAY['kind','width','height']
       OR parameters - ARRAY['kind','width','height'] IS DISTINCT FROM '{}'::jsonb THEN
      RAISE EXCEPTION 'Closed image parameters required' USING ERRCODE='23514';
    END IF;
    numeric_keys := ARRAY['width','height'];
  ELSE
    IF parameters->>'kind' IS DISTINCT FROM 'video'
       OR NOT parameters ?& ARRAY['kind','width','height','durationMs','framesPerSecond','mimeType']
       OR parameters - ARRAY['kind','width','height','durationMs','framesPerSecond','mimeType'] IS DISTINCT FROM '{}'::jsonb
       OR parameters->>'mimeType' IS NULL
       OR parameters->>'mimeType' NOT IN ('video/mp4','video/webm') THEN
      RAISE EXCEPTION 'Closed video parameters required' USING ERRCODE='23514';
    END IF;
    numeric_keys := ARRAY['width','height','durationMs','framesPerSecond'];
  END IF;
  FOREACH field IN ARRAY numeric_keys LOOP
    IF jsonb_typeof(parameters->field) IS DISTINCT FROM 'number' THEN
      RAISE EXCEPTION 'Numeric visual parameter required' USING ERRCODE='23514';
    END IF;
    IF (parameters->>field)::numeric <> trunc((parameters->>field)::numeric) THEN
      RAISE EXCEPTION 'Integral visual parameter required' USING ERRCODE='23514';
    END IF;
  END LOOP;
  width_value := (parameters->>'width')::numeric;
  height_value := (parameters->>'height')::numeric;
  IF capability = 'story_image' THEN
    IF width_value NOT BETWEEN 256 AND 2048 OR height_value NOT BETWEEN 256 AND 2048
       OR mod(width_value,64) <> 0 OR mod(height_value,64) <> 0 THEN
      RAISE EXCEPTION 'Image dimensions outside V2 budget' USING ERRCODE='23514';
    END IF;
  ELSE
    duration_value := (parameters->>'durationMs')::numeric;
    fps_value := (parameters->>'framesPerSecond')::numeric;
    IF width_value NOT BETWEEN 256 AND 1280 OR height_value NOT BETWEEN 256 AND 720
       OR mod(width_value,16) <> 0 OR mod(height_value,16) <> 0
       OR duration_value NOT BETWEEN 1000 AND 8000 OR fps_value NOT IN (24,30)
       OR duration_value * fps_value > 240000 THEN
      RAISE EXCEPTION 'Video parameters outside V2 budget' USING ERRCODE='23514';
    END IF;
  END IF;

  SELECT sb.body::jsonb INTO body
  FROM dreamecho_operations.terminal_artifacts a
  JOIN dreamecho_memory.source_bodies sb
    ON (sb.tenant_id,sb.principal_id,sb.region,sb.instance_id,sb.branch_id,sb.source_id)
     = (a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.result_source_id)
  WHERE a.tenant_id=t AND a.principal_id=p AND a.region=r AND a.instance_id=i AND a.branch_id=b
    AND a.run_id=task->'purpose'->>'sourceRunId' AND a.kind='COMMITTED'
    AND a.result_source_id=task->'purpose'->'source'->>'sourceId'
    AND sb.source_revision=(task->'purpose'->'source'->>'sourceRevision')::bigint;
  IF body IS NULL OR jsonb_typeof(body->'orderedCues') IS DISTINCT FROM 'array' THEN
    RAISE EXCEPTION 'Current committed delivery required' USING ERRCODE='42501';
  END IF;
  SELECT jsonb_agg(x) INTO dialogue_candidates FROM jsonb_array_elements(body->'orderedCues') x
    WHERE x->>'type'='dialogue' AND x->>'cueId'=task->'purpose'->>'approvedCueId';
  IF dialogue_candidates IS NULL OR jsonb_array_length(dialogue_candidates) <> 1 THEN
    RAISE EXCEPTION 'One exact approved dialogue required' USING ERRCODE='42501';
  END IF;
  cue := dialogue_candidates->0;
  world_delivery := jsonb_build_object(
    'instanceId',i,'branchId',b,'source',task->'purpose'->'source',
    'sourceManifest',body->'sourceManifest','sourceRunId',body->>'runId',
    'turnId',body->>'turnId','planId',body->>'planId',
    'deliveryHash',task->'purpose'->'source'->>'contentHash',
    'approvedCueId',cue->>'cueId','speakerCharacterId',cue->>'speakerCharacterId',
    'textHash',dreamecho_commerce.performance_account_raw_hash(cue->>'approvedText'));
  approved_input := jsonb_build_object('kind','approved_dialogue','instruction',cue->>'approvedText','referenceSources','[]'::jsonb);
  canonical_input := dreamecho_operations.routing_jcs_value(approved_input);
  IF dreamecho_content.player_media_world_delivery_current(t,p,r,world_delivery) IS NOT TRUE
     OR task->>'inputHash' IS DISTINCT FROM dreamecho_commerce.performance_account_raw_hash(canonical_input)
     OR jsonb_typeof(task->'inputCanonicalBytes') IS DISTINCT FROM 'number'
     OR (task->>'inputCanonicalBytes')::numeric IS DISTINCT FROM octet_length(canonical_input)::numeric
     OR octet_length(canonical_input) NOT BETWEEN 1 AND 65536 THEN
    RAISE EXCEPTION 'Current exact approved dialogue and complete source rights required' USING ERRCODE='42501';
  END IF;
END $$;

REVOKE ALL ON FUNCTION dreamecho_commerce.performance_quote_source_rows(text,text,text,text,text,text,jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION dreamecho_commerce.performance_quote_source_rows(text,text,text,text,text,text,jsonb) TO dreamecho_core;
-- Preserve all existing quote closure checks and original identities.
CREATE OR REPLACE FUNCTION dreamecho_commerce.close_performance_quote()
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
 OR (
   (NOT (terms ? 'schemaVersion') AND NOT (terms ? 'procurement') AND
    dreamecho_commerce.performance_account_closed(terms,ARRAY['ownerScopeHash','catalogTag','preferenceTag','task','entitlement','price','quota']) IS TRUE)
   OR
   (dreamecho_commerce.performance_account_closed(terms,ARRAY['ownerScopeHash','catalogTag','preferenceTag','task','entitlement','price','quota','schemaVersion','procurement']) IS TRUE
    AND jsonb_typeof(terms->'schemaVersion')='string' AND terms->>'schemaVersion'='2'
    AND terms->'procurement'->>'kind'='capability_execution'
    AND dreamecho_commerce.valid_quote_procurement_v2(terms->'procurement') IS TRUE
    AND terms->'procurement' IS NOT DISTINCT FROM pri->'approval'->'procurement')
  ) IS NOT TRUE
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
 IF terms->'task'->'selection'->'modeKey'<>'null'::jsonb AND (
   NOT coalesce((terms->'task'->'selection'->>'modeKey')=ANY(modes),false)
   OR NOT EXISTS(
     SELECT 1 FROM jsonb_array_elements(actual_policy->'modes') m
     WHERE m->>'key'=terms->'task'->'selection'->>'modeKey'
       AND m->'enabled'='true'::jsonb
       AND (
         (terms->'task'->'selection'->>'capability'='chat_text' AND m->'textOfferKeys' ? (terms->'task'->'selection'->>'offerKey'))
         OR (terms->'task'->'selection'->>'capability'='chat_tts' AND m->'ttsOfferKeys' ? (terms->'task'->'selection'->>'offerKey'))
         OR terms->'task'->'selection'->>'capability' IN ('story_image','story_video')
       )
   )
 ) THEN RAISE EXCEPTION 'Current explicit capability mode and offer required' USING ERRCODE='23514'; END IF;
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
RESET ROLE;

-- The immutable terminal actor remains exact; PLAYER original reads also bind
-- the admitted World and branch, without depending on current user grants.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_commerce.require_performance_terminal_read(t text,p text,r text,a jsonb)
RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE private jsonb;
BEGIN
 IF dreamecho_operations.context_matches(t,p,r)IS NOT TRUE OR a->>'assignedServiceLogin'IS DISTINCT FROM session_user::text THEN RAISE EXCEPTION 'Actual original worker owner and service required' USING ERRCODE='42501';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad WHERE(ad.tenant_id,ad.principal_id,ad.region,ad.operation_id)=(t,p,r,a->>'operationId')AND ad.operation_type='player_media_operation.create')THEN
  IF NOT EXISTS(SELECT 1 FROM dreamecho_commerce.performance_admissions ad WHERE(ad.tenant_id,ad.principal_id,ad.region,ad.operation_id)=(t,p,r,a->>'operationId')AND ad.operation_type='player_media_operation.create'AND ad.private_json::jsonb->'actor'->>'requiredRole'='PLAYER'AND ad.private_json::jsonb->'actor'->>'instanceId'=nullif(current_setting('dreamecho.instance_id',true),'')AND ad.private_json::jsonb->'actor'->>'branchId'=nullif(current_setting('dreamecho.branch_id',true),''))THEN RAISE EXCEPTION 'Exact original admitted PLAYER World scope required' USING ERRCODE='42501';END IF;
 ELSIF nullif(current_setting('dreamecho.instance_id',true),'')IS NOT NULL OR nullif(current_setting('dreamecho.branch_id',true),'')IS NOT NULL THEN RAISE EXCEPTION 'Account original terminal scope differs' USING ERRCODE='42501';END IF;
 SELECT private_json::jsonb INTO private FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=t AND principal_id=p AND region=r AND operation_id=a->>'operationId';
 IF FOUND THEN IF private->'actor'IS DISTINCT FROM a THEN RAISE EXCEPTION 'Exact recorded terminal assignment/writer/fence required' USING ERRCODE='42501';END IF;
 ELSE
  PERFORM dreamecho_commerce.require_performance_operation_worker(t,p,r,jsonb_build_object('operationId',a->'operationId','workerId',a->'workerId','assignmentId',a->'assignmentId','writerId',a->'writerId','serviceLogin',a->'assignedServiceLogin','controlVersion',a->'controlVersion','fence',a->'fence','authorityGeneration',a->'authorityGeneration','authorityEvidenceHash',a->'writerEvidenceHash'),false);
 END IF;
END $$;
RESET ROLE;
