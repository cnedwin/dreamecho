-- Retain deferred closure and every original current/complete check.
-- Re-enter only the row observer within its original transaction scope.
-- Invoker rights, RLS, immutable provenance and existing ACL are retained.
SET ROLE dreamecho_migration_owner;

CREATE OR REPLACE FUNCTION dreamecho_memory.close_recent_first_acquisition()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE prior_observer text;
BEGIN
 -- Deferred execution follows the normal restoration of the public observer.
 -- Validate the original transaction scope before narrowing to the inserted row.
 IF (dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)
     AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id)
     AND NEW.creation_xid=pg_current_xact_id()) IS DISTINCT FROM true THEN
  RAISE EXCEPTION 'Deferred acquisition requires its original transaction scope' USING ERRCODE='42501';
 END IF;
 prior_observer=coalesce(current_setting('dreamecho.observer_id',true),'');
 IF prior_observer<>'' AND prior_observer<>NEW.observer_id THEN
  RAISE EXCEPTION 'Deferred acquisition cannot switch a bound observer' USING ERRCODE='42501';
 END IF;
 PERFORM set_config('dreamecho.observer_id',NEW.observer_id,true);
 BEGIN
 IF dreamecho_memory.recent_first_acquisition_current(NEW::dreamecho_memory.recent_first_acquisitions)IS DISTINCT FROM true OR dreamecho_memory.recent_first_acquisition_complete(NEW::dreamecho_memory.recent_first_acquisitions)IS DISTINCT FROM true THEN RAISE EXCEPTION 'First acquisition requires its exact complete four permission rows and actual acquisition' USING ERRCODE='23514';END IF;
 EXCEPTION WHEN OTHERS THEN
  PERFORM set_config('dreamecho.observer_id',prior_observer,true);
  RAISE;
 END;
 PERFORM set_config('dreamecho.observer_id',prior_observer,true);
 RETURN NEW;
END $$;

RESET ROLE;
