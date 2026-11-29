-- The application checks the same budget under its branch lock. This independent
-- invoker guard also rejects an omitted or incorrect application-side counter.
SET ROLE dreamecho_migration_owner;

CREATE FUNCTION dreamecho_interaction.guard_private_playtest_turn_budget()
RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE entry record; accepted bigint;
BEGIN
 SELECT grant_author_principal_id,grant_id INTO entry
 FROM dreamecho_world.instance_entry_bindings
 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region
 AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id AND entry_kind='private_playtest';
 IF NOT FOUND THEN RETURN NEW; END IF;
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)
 AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false) THEN
  RAISE EXCEPTION 'Exact private turn scope required' USING ERRCODE='42501';
 END IF;
 -- The grant is admitted before Memory locks by Core. Do not take a grant lock
 -- here: this is a plain MVCC live predicate, after the real branch mutex wait.
 PERFORM 1 FROM dreamecho_world.branches
 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region
 AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'Private entry branch unavailable' USING ERRCODE='23514',CONSTRAINT='private_playtest_turn_unavailable'; END IF;
 IF NOT coalesce(dreamecho_content.private_playtest_active(NEW.tenant_id,entry.grant_author_principal_id,
 NEW.region,entry.grant_id,NEW.principal_id),false) THEN
  RAISE EXCEPTION 'Private entry grant unavailable' USING ERRCODE='23514',CONSTRAINT='private_playtest_turn_unavailable';
 END IF;
 SELECT count(*) INTO accepted FROM dreamecho_interaction.turns
 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region
 AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 IF accepted>=16 THEN
  RAISE EXCEPTION 'Private accepted turn budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_turn_limit';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER private_playtest_turn_budget BEFORE INSERT ON dreamecho_interaction.turns
FOR EACH ROW EXECUTE FUNCTION dreamecho_interaction.guard_private_playtest_turn_budget();
REVOKE ALL ON FUNCTION dreamecho_interaction.guard_private_playtest_turn_budget()
FROM PUBLIC,dreamecho_core,dreamecho_runtime,dreamecho_job_discovery;

RESET ROLE;
