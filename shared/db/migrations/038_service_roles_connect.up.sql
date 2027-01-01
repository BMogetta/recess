-- =============================================================================
-- 038_service_roles_connect.up.sql
--
-- The service group roles (030_service_roles) get CONNECT on the database
-- the migrations run in, so their login roles can connect even where the
-- database was created without CONNECT for PUBLIC (as the cluster's Postgres
-- operator does). Where PUBLIC already has it, this changes nothing.
--
-- The database name differs per environment, hence current_database().
-- Database privileges belong to the database itself: a database created
-- from a template does not inherit them, so each database runs this.
--
-- Additive: a grant only, so the running releases are unaffected.
-- =============================================================================

DO $$
BEGIN
    EXECUTE format(
        'GRANT CONNECT ON DATABASE %I TO svc_game, svc_auth, svc_user, svc_chat, svc_rating, svc_notification',
        current_database()
    );
END
$$;
