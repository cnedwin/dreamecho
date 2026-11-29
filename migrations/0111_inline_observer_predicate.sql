-- Preserve public-NULL observer semantics and live transaction-local matching.
-- Fully qualified dependencies allow inlining without caller path influence.
SET ROLE dreamecho_migration_owner;
SET search_path=pg_catalog;
DO $expected_observer_configuration$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_catalog.pg_proc p WHERE p.oid='dreamecho_operations.observer_matches(text)'::pg_catalog.regprocedure
 AND p.provolatile='s' AND p.proparallel='s' AND NOT p.prosecdef AND p.proconfig=ARRAY['search_path=pg_catalog']::pg_catalog.text[])
 THEN RAISE EXCEPTION 'Expected original fixed-path observer predicate' USING ERRCODE='23514';END IF;
END $expected_observer_configuration$;
CREATE OR REPLACE FUNCTION dreamecho_operations.observer_matches(o pg_catalog.text) RETURNS pg_catalog.bool
LANGUAGE sql STABLE PARALLEL SAFE SECURITY INVOKER AS $$
 SELECT o IS NULL OR o OPERATOR(pg_catalog.=)
 (CASE WHEN pg_catalog.current_setting('dreamecho.observer_id',true) OPERATOR(pg_catalog.=) ''::pg_catalog.text
 THEN NULL::pg_catalog.text ELSE pg_catalog.current_setting('dreamecho.observer_id',true) END)
$$;
ALTER FUNCTION dreamecho_operations.observer_matches(pg_catalog.text) RESET ALL;
RESET search_path;
RESET ROLE;
