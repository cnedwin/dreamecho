-- A corrected record must become invisible without broadening Core SELECT RLS.
-- Reuse the bounded NOLOGIN owner-function pattern of 0008 erase_source.
SET ROLE dreamecho_migration_owner;

CREATE POLICY correction_retirement_command ON dreamecho_memory.player_memory_commands
 FOR SELECT TO dreamecho_migration_owner USING(
  dreamecho_operations.context_matches(tenant_id,principal_id,region)
  AND dreamecho_operations.object_matches(instance_id,branch_id)
  AND dreamecho_operations.observer_matches(observer_id)
  AND creation_xid=pg_current_xact_id() AND command_kind='correct'
  AND story_profile_request IS NULL AND NOT conclusion_only
  AND subject_expires_at>clock_timestamp());

CREATE FUNCTION dreamecho_memory.correction_retirement_matches(
 t text,p text,r text,i text,b text,mem text,actor text,src text,src_rev bigint,rev bigint)
 RETURNS boolean LANGUAGE sql VOLATILE SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)
  AND dreamecho_operations.object_matches(i,b)
  AND dreamecho_operations.observer_matches(actor),false)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.player_memory_commands c
  WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.previous_memory_id,c.observer_id,c.primary_source_id,c.primary_source_revision,c.previous_revision)
   =(t,p,r,i,b,mem,actor,src,src_rev,rev)
  AND c.creation_xid=pg_current_xact_id() AND c.command_kind='correct'
  AND c.story_profile_request IS NULL AND NOT c.conclusion_only
  AND c.subject_expires_at>clock_timestamp())
$$;
REVOKE ALL ON FUNCTION dreamecho_memory.correction_retirement_matches(text,text,text,text,text,text,text,text,bigint,bigint)
 FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;

CREATE POLICY correction_retirement_read ON dreamecho_memory.records
 FOR SELECT TO dreamecho_migration_owner USING(
  layer='L3' AND lifecycle IN('ACTIVE','BLOCKED')
  AND dreamecho_memory.correction_retirement_matches(tenant_id,principal_id,region,instance_id,branch_id,memory_id,observer_id,source_id,source_revision,revision));
CREATE POLICY correction_retirement_update ON dreamecho_memory.records
 FOR UPDATE TO dreamecho_migration_owner USING(
  layer='L3' AND lifecycle='ACTIVE'
  AND dreamecho_memory.correction_retirement_matches(tenant_id,principal_id,region,instance_id,branch_id,memory_id,observer_id,source_id,source_revision,revision))
 WITH CHECK(layer='L3' AND lifecycle='BLOCKED'
  AND dreamecho_memory.correction_retirement_matches(tenant_id,principal_id,region,instance_id,branch_id,memory_id,observer_id,source_id,source_revision,revision));

CREATE FUNCTION dreamecho_memory.retire_player_corrected_memory(
 t text,p text,r text,i text,b text,operation_arg text,actor text)
 RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE command dreamecho_memory.player_memory_commands%ROWTYPE; affected bigint;
BEGIN
 IF (dreamecho_operations.context_matches(t,p,r)
  AND dreamecho_operations.object_matches(i,b)
  AND dreamecho_operations.observer_matches(actor)) IS DISTINCT FROM true THEN
  RETURN false;
 END IF;
 SELECT c.* INTO command FROM dreamecho_memory.player_memory_commands c
 WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.operation_id,c.observer_id)
  =(t,p,r,i,b,operation_arg,actor)
 AND c.creation_xid=pg_current_xact_id() AND c.command_kind='correct'
 AND c.story_profile_request IS NULL AND NOT c.conclusion_only
 AND c.subject_expires_at>clock_timestamp();
 IF NOT FOUND THEN RETURN false;END IF;
 UPDATE dreamecho_memory.records SET lifecycle='BLOCKED'
 WHERE tenant_id=t AND principal_id=p AND region=r AND instance_id=i AND branch_id=b
 AND memory_id=command.previous_memory_id AND observer_id=actor
 AND source_id=command.primary_source_id AND source_revision=command.primary_source_revision
 AND revision=command.previous_revision AND layer='L3' AND lifecycle='ACTIVE';
 GET DIAGNOSTICS affected=ROW_COUNT;
 RETURN affected=1;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.retire_player_corrected_memory(text,text,text,text,text,text,text)
 FROM PUBLIC,dreamecho_runtime,dreamecho_job_discovery;
GRANT EXECUTE ON FUNCTION dreamecho_memory.retire_player_corrected_memory(text,text,text,text,text,text,text)
 TO dreamecho_core;

RESET ROLE;
