-- DreamEcho scope predicates retain their exact three-valued, transaction-local semantics.
-- Fully qualified operators/types/functions permit inlining without caller search_path influence.
SET ROLE dreamecho_migration_owner;
SET search_path=pg_catalog;
DO $expected_scope_configuration$
BEGIN
 IF (SELECT count(*) FROM pg_catalog.pg_proc p WHERE p.oid IN (
  'dreamecho_operations.context_matches(text,text,text)'::pg_catalog.regprocedure,
  'dreamecho_operations.object_matches(text,text)'::pg_catalog.regprocedure)
  AND p.provolatile='s' AND p.proparallel='s' AND NOT p.prosecdef
  AND p.proconfig=ARRAY['search_path=pg_catalog']::pg_catalog.text[]) <> 2
 THEN RAISE EXCEPTION 'Expected original fixed-path stable scope predicates' USING ERRCODE='23514';END IF;
END $expected_scope_configuration$;
CREATE OR REPLACE FUNCTION dreamecho_operations.context_matches(t pg_catalog.text,p pg_catalog.text,r pg_catalog.text) RETURNS pg_catalog.bool
LANGUAGE sql STABLE PARALLEL SAFE SECURITY INVOKER AS $$
 SELECT t OPERATOR(pg_catalog.=) (CASE WHEN pg_catalog.current_setting('dreamecho.tenant_id',true) OPERATOR(pg_catalog.=) ''::pg_catalog.text THEN NULL::pg_catalog.text ELSE pg_catalog.current_setting('dreamecho.tenant_id',true) END)
 AND p OPERATOR(pg_catalog.=) (CASE WHEN pg_catalog.current_setting('dreamecho.principal_id',true) OPERATOR(pg_catalog.=) ''::pg_catalog.text THEN NULL::pg_catalog.text ELSE pg_catalog.current_setting('dreamecho.principal_id',true) END)
 AND r OPERATOR(pg_catalog.=) (CASE WHEN pg_catalog.current_setting('dreamecho.region',true) OPERATOR(pg_catalog.=) ''::pg_catalog.text THEN NULL::pg_catalog.text ELSE pg_catalog.current_setting('dreamecho.region',true) END)
$$;
ALTER FUNCTION dreamecho_operations.context_matches(pg_catalog.text,pg_catalog.text,pg_catalog.text) RESET ALL;
CREATE OR REPLACE FUNCTION dreamecho_operations.object_matches(i pg_catalog.text,b pg_catalog.text) RETURNS pg_catalog.bool
LANGUAGE sql STABLE PARALLEL SAFE SECURITY INVOKER AS $$
 SELECT i OPERATOR(pg_catalog.=) (CASE WHEN pg_catalog.current_setting('dreamecho.instance_id',true) OPERATOR(pg_catalog.=) ''::pg_catalog.text THEN NULL::pg_catalog.text ELSE pg_catalog.current_setting('dreamecho.instance_id',true) END)
 AND b OPERATOR(pg_catalog.=) (CASE WHEN pg_catalog.current_setting('dreamecho.branch_id',true) OPERATOR(pg_catalog.=) ''::pg_catalog.text THEN NULL::pg_catalog.text ELSE pg_catalog.current_setting('dreamecho.branch_id',true) END)
$$;
ALTER FUNCTION dreamecho_operations.object_matches(pg_catalog.text,pg_catalog.text) RESET ALL;
RESET search_path;
RESET ROLE;
