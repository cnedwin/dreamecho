-- Classify exact, current-transaction initial grants after the unchanged BEFORE authorization.
-- The source journal remains security-relevant; all current-use and closure guards stay enabled.
SET ROLE dreamecho_migration_owner;
DO $precondition$
DECLARE missing_count integer;
BEGIN
 SELECT count(*) INTO missing_count FROM (VALUES
  ('dreamecho_memory.source_grants'::regclass,'recent_first_permission'::text),
  ('dreamecho_memory.disclosure_grants'::regclass,'recent_first_disclosure'::text)
 ) AS required(rel,trigger_name)
 WHERE NOT EXISTS(SELECT 1 FROM pg_catalog.pg_trigger tr
  WHERE tr.tgrelid=required.rel AND tr.tgname=required.trigger_name
    AND NOT tr.tgisinternal AND tr.tgenabled IN('O','A')
    AND tr.tgtype=7 AND tr.tgfoid='dreamecho_memory.guard_recent_permission_insert()'::regprocedure);
 IF missing_count<>0 THEN RAISE EXCEPTION 'Recent permission BEFORE INSERT row guards required' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM pg_catalog.pg_trigger tr
  WHERE tr.tgrelid='dreamecho_memory.recent_first_acquisitions'::regclass
    AND tr.tgname='first_acquisition_closed' AND NOT tr.tgisinternal
    AND tr.tgenabled IN('O','A') AND tr.tgtype=5
    AND tr.tgconstraint<>0 AND tr.tgdeferrable AND tr.tginitdeferred
    AND tr.tgfoid='dreamecho_memory.close_recent_first_acquisition()'::regprocedure)
 THEN RAISE EXCEPTION 'Recent first-acquisition deferred closure required' USING ERRCODE='23514';END IF;
END $precondition$;

CREATE OR REPLACE FUNCTION dreamecho_memory.track_source_change()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE item record;kind text;observer_key text;a dreamecho_memory.recent_first_acquisitions%ROWTYPE;
BEGIN
 IF TG_OP='DELETE'THEN item=OLD;ELSE item=NEW;END IF;
 IF TG_TABLE_NAME='sources'THEN kind=item.lifecycle;observer_key=item.observer_id;
 ELSE
  CASE TG_TABLE_NAME WHEN 'acquisitions'THEN kind='ACQUISITION';WHEN 'records'THEN kind='MEMORY';WHEN 'evidence_group_sources'THEN kind='MEMORY';WHEN 'profile_facts'THEN kind='PROFILE';ELSE kind='PERMISSION';END CASE;
  IF TG_OP='INSERT'AND TG_TABLE_NAME IN('source_grants','disclosure_grants')THEN
   SELECT * INTO a FROM dreamecho_memory.recent_first_acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision,x.observer_id,x.purpose)=(item.tenant_id,item.principal_id,item.region,item.instance_id,item.branch_id,item.source_id,item.source_revision,item.observer_id,item.purpose);
   IF FOUND AND a.creation_xid=pg_current_xact_id()AND EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.record_id,x.source_id,x.source_revision,x.observer_id,x.purpose,x.observation_id,x.event_sequence,x.acquired_at)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.acquisition_id,a.source_id,a.source_revision,a.observer_id,a.purpose,a.observation_id,a.event_sequence,a.occurred_at)AND x.acquisition_kind='OBSERVED')THEN
    IF TG_TABLE_NAME='source_grants'THEN
     IF item.valid_until='infinity'::timestamptz AND item.permission_epoch=a.permission_epoch AND((item.record_id=a.metadata_grant_id AND item.permission='metadata.read')OR(item.record_id=a.generation_grant_id AND item.permission='generation.use')OR(item.record_id=a.private_grant_id AND item.permission='private_body.read'))THEN kind='ACQUISITION';END IF;
    ELSIF item.record_id=a.disclosure_grant_id AND item.valid_until='infinity'::timestamptz AND item.audience_kind='PUBLIC'AND item.audience_id IS NULL THEN kind='ACQUISITION';END IF;
   END IF;
  END IF;
  SELECT observer_id INTO observer_key FROM dreamecho_memory.sources s WHERE s.tenant_id=item.tenant_id AND s.principal_id=item.principal_id AND s.region=item.region AND s.instance_id=item.instance_id AND s.branch_id=item.branch_id AND s.source_id=item.source_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'Source is unavailable in the current scope' USING ERRCODE='42501';END IF;
 END IF;
 INSERT INTO dreamecho_memory.source_changes(tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,change_kind)VALUES(item.tenant_id,item.principal_id,item.region,item.instance_id,item.branch_id,item.source_id,observer_key,kind);
 IF TG_OP='DELETE'THEN RETURN OLD;ELSE RETURN NEW;END IF;
END $$;

RESET ROLE;
