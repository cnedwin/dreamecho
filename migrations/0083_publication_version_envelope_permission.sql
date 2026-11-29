-- Publication already owns narrowly scoped version inserts. Their existing
-- CHECK requires this pure envelope validator; grant no additional table write.
SET ROLE dreamecho_migration_owner;
GRANT EXECUTE ON FUNCTION dreamecho_operations.rich_envelope(jsonb)
 TO dreamecho_publication_gate;
-- Approved entry derives its immutable UTF-8 content identity with this pure
-- hash helper. It provides no account, price, wallet or provider authority.
GRANT EXECUTE ON FUNCTION dreamecho_commerce.performance_account_raw_hash(text)
 TO dreamecho_publication_gate;
-- The existing approved-state assertion calls this deterministic rule-ID hash.
GRANT EXECUTE ON FUNCTION dreamecho_world.public_choice_rule_id(text,text)
 TO dreamecho_publication_gate;
RESET ROLE;
