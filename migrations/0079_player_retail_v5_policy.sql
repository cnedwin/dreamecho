-- V5 is already a supported immutable private World/input acknowledgement.
-- Extend only the retail admission's older closed policy vocabulary.
SET ROLE dreamecho_migration_owner;
ALTER TABLE dreamecho_commerce.player_turn_admissions
 DROP CONSTRAINT player_turn_admissions_private_compiler_policy_check,
 ADD CONSTRAINT player_turn_admissions_private_compiler_policy_check CHECK(
  private_compiler_policy IS NULL OR private_compiler_policy IN(
   'dreamecho.private_playtest.public_projection.v1',
   'dreamecho.private_playtest.public_projection.v2',
   'dreamecho.private_playtest.public_projection.v3',
   'dreamecho.private_playtest.public_projection.v4',
   'dreamecho.private_playtest.public_projection.v5'));
RESET ROLE;
