-- Owner/role filtered seek pagination; existing forced RLS and privileges unchanged.
SET ROLE dreamecho_migration_owner;
CREATE INDEX image_video_player_original_recovery_seek ON dreamecho_operations.image_video_execution_jobs
 (tenant_id,principal_id,region,required_role,operation_id COLLATE "C" DESC);
RESET ROLE;
