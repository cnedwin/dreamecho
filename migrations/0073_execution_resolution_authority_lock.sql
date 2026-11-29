SET ROLE dreamecho_migration_owner;

-- PostgreSQL FOR SHARE needs UPDATE permission on at least one column.
-- Revision remains immutable: the existing authority guard rejects ordinary
-- Core mutations, and RLS still scopes the lock to its tenant and region.
-- No key/configuration update, INSERT, DELETE, or Runtime grant is added.
GRANT UPDATE(revision) ON dreamecho_operations.capability_resolution_authorities TO dreamecho_core;

RESET ROLE;
