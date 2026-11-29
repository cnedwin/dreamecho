-- An event's publication time is persisted once; GET/SSE never invent it.
SET ROLE dreamecho_migration_owner;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_operations.outbox LIMIT 1) THEN
  RAISE EXCEPTION 'Existing outbox rows require an explicit verified timestamp migration; do not fabricate historical event times';
 END IF;
END $$;
ALTER TABLE dreamecho_operations.outbox ADD COLUMN occurred_at timestamptz NOT NULL DEFAULT clock_timestamp();
RESET ROLE;
