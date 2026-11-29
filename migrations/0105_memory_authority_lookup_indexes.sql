-- Exact source/observer lookups must not rescan every event in a governed branch.
-- Indexes only: RLS, live certificates, validity, triggers and journal semantics are unchanged.
SET ROLE dreamecho_migration_owner;
CREATE INDEX source_change_authority_lookup ON dreamecho_memory.source_changes
 (tenant_id,principal_id,region,instance_id,branch_id,source_id,sequence);
CREATE INDEX source_grant_authority_lookup ON dreamecho_memory.source_grants
 (tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,purpose,permission);
CREATE INDEX disclosure_authority_lookup ON dreamecho_memory.disclosure_grants
 (tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,purpose);
CREATE INDEX acquisition_source_observer_lookup ON dreamecho_memory.acquisitions
 (tenant_id,principal_id,region,instance_id,branch_id,source_id,observer_id,purpose);
CREATE INDEX dependency_ancestor_lookup ON dreamecho_memory.dependencies
 (tenant_id,principal_id,region,instance_id,branch_id,child_source_id,parent_source_id);
RESET ROLE;
