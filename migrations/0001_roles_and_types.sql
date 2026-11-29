-- Bootstrap only NOLOGIN groups; deployment login identities are deliberately external.
DO $roles$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='dreamecho_migration_owner') THEN
    CREATE ROLE dreamecho_migration_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='dreamecho_core') THEN
    CREATE ROLE dreamecho_core NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='dreamecho_runtime') THEN
    CREATE ROLE dreamecho_runtime NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname IN ('dreamecho_migration_owner','dreamecho_core','dreamecho_runtime') AND (rolcanlogin OR rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication)) THEN
    RAISE EXCEPTION 'Unsafe existing DreamEcho group role attributes';
  END IF;
  IF pg_has_role('dreamecho_core','dreamecho_migration_owner','MEMBER') OR pg_has_role('dreamecho_runtime','dreamecho_core','MEMBER') OR pg_has_role('dreamecho_runtime','dreamecho_migration_owner','MEMBER') THEN
    RAISE EXCEPTION 'Unsafe existing DreamEcho group role memberships';
  END IF;
END $roles$;
DO $database_grant$
BEGIN
 EXECUTE format('GRANT CREATE ON DATABASE %I TO dreamecho_migration_owner',current_database());
END $database_grant$;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
SET ROLE dreamecho_migration_owner;
CREATE SCHEMA dreamecho_identity;
CREATE SCHEMA dreamecho_content;
CREATE SCHEMA dreamecho_world;
CREATE SCHEMA dreamecho_interaction;
CREATE SCHEMA dreamecho_memory;
CREATE SCHEMA dreamecho_commerce;
CREATE SCHEMA dreamecho_asset;
CREATE SCHEMA dreamecho_operations;
ALTER DEFAULT PRIVILEGES REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
CREATE DOMAIN dreamecho_identity.opaque_id AS text CHECK (VALUE ~ '^de_[a-z][a-z0-9]*_[0-9a-hjkmnp-tv-z]{26}$');
CREATE DOMAIN dreamecho_identity.digest AS text CHECK (VALUE ~ '^sha256:[0-9a-f]{64}$');
CREATE DOMAIN dreamecho_identity.safe_counter AS bigint CHECK (VALUE BETWEEN 0 AND 9007199254740991);
-- No typmod rounding: reject fractional input BEFORE it can be coerced to scale zero.
CREATE DOMAIN dreamecho_commerce.credit_units AS numeric CHECK (VALUE=trunc(VALUE) AND VALUE BETWEEN 0 AND 999999999999999999);
CREATE DOMAIN dreamecho_commerce.signed_units AS numeric CHECK (VALUE=trunc(VALUE) AND abs(VALUE)<=999999999999999999);
CREATE FUNCTION dreamecho_operations.context_matches(t text,p text,r text) RETURNS boolean
LANGUAGE sql STABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT t=nullif(current_setting('dreamecho.tenant_id',true),'')
 AND p=nullif(current_setting('dreamecho.principal_id',true),'')
 AND r=nullif(current_setting('dreamecho.region',true),'')
$$;
CREATE FUNCTION dreamecho_operations.object_matches(i text,b text) RETURNS boolean
LANGUAGE sql STABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT i=nullif(current_setting('dreamecho.instance_id',true),'')
 AND b=nullif(current_setting('dreamecho.branch_id',true),'')
$$;
CREATE FUNCTION dreamecho_operations.observer_matches(o text) RETURNS boolean
LANGUAGE sql STABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT o IS NULL OR o=nullif(current_setting('dreamecho.observer_id',true),'')
$$;
CREATE FUNCTION dreamecho_operations.rich_envelope(j jsonb) RETURNS boolean
LANGUAGE sql IMMUTABLE PARALLEL SAFE SET search_path=pg_catalog AS $$
 SELECT coalesce(jsonb_typeof(j)='object' AND j->>'schemaVersion'='1' AND jsonb_typeof(j->'schemaVersion')='string'
 AND jsonb_typeof(j->'body')='object' AND (j - ARRAY['schemaVersion','body'])='{}'::jsonb
 AND octet_length(j::text)<=262144,false)
$$;
CREATE FUNCTION dreamecho_operations.immutable_row() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 RAISE EXCEPTION 'Append-only relation cannot be updated or deleted' USING ERRCODE='23514';
END $$;
CREATE FUNCTION dreamecho_operations.immutable_except() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='DELETE' OR (to_jsonb(OLD)-TG_ARGV) IS DISTINCT FROM (to_jsonb(NEW)-TG_ARGV) THEN
  RAISE EXCEPTION 'Stable identity or semantic fields are immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
RESET ROLE;
