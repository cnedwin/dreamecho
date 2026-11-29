-- Classify only explicit role-version/purpose consent denials, retaining all checks.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_content.validate_owned_role_consents_v2(t text,p text,r text,body jsonb,requested jsonb,private_use text,planning text)RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE needed jsonb:=dreamecho_content.required_owned_roles_v2(t,p,r,body);result jsonb:='[]';ref jsonb;consent jsonb;BEGIN
 IF jsonb_typeof(requested)IS DISTINCT FROM'array'OR jsonb_array_length(requested)<>jsonb_array_length(needed)THEN RAISE EXCEPTION 'Each actual same-owner role version needs its own explicit purpose consent' USING ERRCODE='P6306';END IF;
 FOR ref IN SELECT value FROM jsonb_array_elements(needed)LOOP
  IF 1<>(SELECT count(*)FROM jsonb_array_elements(requested)x WHERE(x->>'characterAssetId',(x->>'revision')::bigint,x->>'contentHash')=(ref->>'characterAssetId',(ref->>'revision')::bigint,ref->>'contentHash'))THEN RAISE EXCEPTION 'Exact actual role consent version required' USING ERRCODE='P6306';END IF;
  SELECT x INTO consent FROM jsonb_array_elements(requested)x WHERE(x->>'characterAssetId',(x->>'revision')::bigint,x->>'contentHash')=(ref->>'characterAssetId',(ref->>'revision')::bigint,ref->>'contentHash');
  IF NOT(consent?&ARRAY['characterAssetId','revision','contentHash','declaration','privateConfigurationUse','privatePlanning'])OR EXISTS(SELECT 1 FROM jsonb_object_keys(consent)k WHERE k<>ALL(ARRAY['characterAssetId','revision','contentHash','declaration','privateConfigurationUse','privatePlanning']))OR consent->>'declaration'IS DISTINCT FROM'i_authorize_this_role_for_world_use'OR consent->>'privateConfigurationUse'IS DISTINCT FROM private_use OR consent->>'privatePlanning'IS DISTINCT FROM planning THEN RAISE EXCEPTION 'Actual role owner must explicitly agree to each requested World/private purpose' USING ERRCODE='P6306';END IF;
  result:=result||jsonb_build_array(consent||jsonb_build_object('ownerPrincipalId',p));
 END LOOP;RETURN result;
END $$;

RESET ROLE;
