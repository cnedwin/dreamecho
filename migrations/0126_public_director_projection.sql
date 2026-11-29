-- Preserve the existing V5 projection and exact saved-source comparison.
-- Only the closed, public Director declaration is admitted to the projection.
SET ROLE dreamecho_migration_owner;

CREATE FUNCTION dreamecho_content.private_director_configuration_valid_v1(b jsonb) RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE c jsonb; m jsonb; prompt jsonb; seen text[]:=ARRAY[]::text[]; n text;
BEGIN
 c:=b->'directorConfiguration';
 IF jsonb_typeof(c) IS DISTINCT FROM 'object' OR NOT (c ?& ARRAY['schemaVersion','protocol','method','prompts']) OR c-ARRAY['schemaVersion','protocol','method','prompts']<>'{}'::jsonb OR c->'schemaVersion' IS DISTINCT FROM '"1"'::jsonb OR c->'protocol' IS DISTINCT FROM '"dreamecho.director_method.v1"'::jsonb THEN RETURN false; END IF;
 m:=c->'method';
 IF jsonb_typeof(m) IS DISTINCT FROM 'object' OR NOT (m ?& ARRAY['methodId','mode','focus','maxSuggestions','maxDepth','deadlineMs','failurePolicy','expression','gesture','intensity']) OR m-ARRAY['methodId','mode','focus','maxSuggestions','maxDepth','deadlineMs','failurePolicy','expression','gesture','intensity']<>'{}'::jsonb THEN RETURN false; END IF;
 FOR n IN SELECT unnest(ARRAY['methodId','mode','focus','failurePolicy','expression','gesture']) LOOP
  IF jsonb_typeof(m->n) IS DISTINCT FROM 'string' THEN RETURN false; END IF;
 END LOOP;
 IF m->'methodId' IS DISTINCT FROM '"builtin.public_scene_guidance"'::jsonb OR m->>'mode' NOT IN ('deterministic_local','requires_model_dispatch') OR m->>'focus' NOT IN ('dialogue','exploration','decision') OR m->>'failurePolicy' NOT IN ('reject','controlled_fallback') OR m->>'expression' NOT IN ('neutral','smile','sad','surprised','concerned','angry') OR m->>'gesture' NOT IN ('none','nod','shake_head','wave','point') THEN RETURN false; END IF;
 FOR n IN SELECT unnest(ARRAY['maxSuggestions','maxDepth','deadlineMs','intensity']) LOOP
  IF jsonb_typeof(m->n) IS DISTINCT FROM 'number' OR m->>n !~ '^(0|[1-9][0-9]{0,3})$' THEN RETURN false; END IF;
 END LOOP;
 IF (m->>'maxSuggestions')::integer NOT BETWEEN 1 AND 4 OR (m->>'maxDepth')::integer NOT BETWEEN 1 AND 2 OR (m->>'deadlineMs')::integer NOT BETWEEN 1 AND 1000 OR (m->>'intensity')::integer NOT BETWEEN 0 AND 100 THEN RETURN false; END IF;
 IF jsonb_typeof(c->'prompts') IS DISTINCT FROM 'array' THEN RETURN false; END IF;
 IF jsonb_array_length(c->'prompts')>16 THEN RETURN false; END IF;
 FOR prompt IN SELECT value FROM jsonb_array_elements(c->'prompts') LOOP
  IF jsonb_typeof(prompt) IS DISTINCT FROM 'object' OR NOT (prompt ?& ARRAY['promptId','category','sceneId','title','message']) OR prompt-ARRAY['promptId','category','sceneId','title','message']<>'{}'::jsonb THEN RETURN false; END IF;
  IF jsonb_typeof(prompt->'promptId') IS DISTINCT FROM 'string' OR prompt->>'promptId' !~ '^de_record_[0-9a-hjkmnp-tv-z]{26}$' OR prompt->>'promptId'=ANY(seen) OR jsonb_typeof(prompt->'sceneId') IS DISTINCT FROM 'string' OR NOT EXISTS(SELECT 1 FROM jsonb_array_elements(b->'scenes') AS s(value) WHERE s.value->>'sceneId'=prompt->>'sceneId') THEN RETURN false; END IF;
  IF jsonb_typeof(prompt->'category') IS DISTINCT FROM 'string' OR prompt->>'category' NOT IN ('event_prompt','campaign_prompt') OR jsonb_typeof(prompt->'title') IS DISTINCT FROM 'string' OR char_length(prompt->>'title') NOT BETWEEN 1 AND 128 OR jsonb_typeof(prompt->'message') IS DISTINCT FROM 'string' OR char_length(prompt->>'message') NOT BETWEEN 1 AND 1000 THEN RETURN false; END IF;
  seen:=array_append(seen,prompt->>'promptId');
 END LOOP;
 RETURN true;
END $$;
REVOKE ALL ON FUNCTION dreamecho_content.private_director_configuration_valid_v1(jsonb) FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_content.private_director_configuration_valid_v1(jsonb) TO dreamecho_core;

CREATE OR REPLACE FUNCTION dreamecho_content.private_story_projection_v5(b jsonb) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog AS $$
DECLARE p jsonb;
BEGIN
 IF dreamecho_content.world_gameplay_source_valid(b) IS NOT TRUE THEN RETURN NULL; END IF;
 p:=dreamecho_content.private_story_projection_v5_base(b);
 IF p IS NULL THEN RETURN NULL; END IF;
 IF b->'worldAuthoring'?'gameplay' THEN p:=jsonb_set(p,'{worldStory,gameplay}',b->'worldAuthoring'->'gameplay'); END IF;
 IF b?'directorConfiguration' THEN
  IF dreamecho_content.private_director_configuration_valid_v1(b) IS NOT TRUE THEN RETURN NULL; END IF;
  p:=jsonb_set(p,'{worldStory,directorConfiguration}',b->'directorConfiguration');
 END IF;
 RETURN p;
END $$;
RESET ROLE;
