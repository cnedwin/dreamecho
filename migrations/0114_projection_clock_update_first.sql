-- Increment an existing scoped clock directly; retain the original initialization fallback.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_memory.assign_projection_sequence() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.sequence IS NOT NULL THEN RAISE EXCEPTION 'Projection sequence is assigned by the scoped clock' USING ERRCODE='23514'; END IF;
 UPDATE dreamecho_memory.projection_clocks SET head=head+1 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id RETURNING head INTO NEW.sequence;
 IF NOT FOUND THEN
  INSERT INTO dreamecho_memory.projection_clocks(tenant_id,principal_id,region,instance_id,branch_id) VALUES(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id) ON CONFLICT DO NOTHING;
  UPDATE dreamecho_memory.projection_clocks SET head=head+1 WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id RETURNING head INTO NEW.sequence;
 END IF;
 RETURN NEW;
END $$;
RESET ROLE;
