-- =============================================================================
-- 030_service_roles.up.sql
--
-- One group role per service that talks to Postgres, with grants limited to
-- the tables its queries use. Services log in as a login role that is a
-- member of their group role and owns nothing; the role that runs the
-- migrations owns every object and is used by nothing else.
--
--   svc_game          game-server (bot-runner reads players with it in dev)
--   svc_auth          auth-service
--   svc_user          user-service
--   svc_chat          chat-service
--   svc_rating        rating-service
--   svc_notification  notification-service
--
-- match-service and ws-gateway have no database access.
--
-- The group roles are NOLOGIN. Login roles are created outside the
-- migrations: by 998_grant_permissions.sh in docker-compose, by the secrets
-- issuer in the cluster (GRANT svc_<name> TO <login role>).
--
-- Creating a role needs CREATEROLE. Roles are cluster-wide, so an existing
-- role (created beforehand by the cluster, or by an earlier database on the
-- same server) is reused; the catch covers two sessions racing to create it.
--
-- Grants are explicit per table, with no default privileges: a migration
-- that adds a table grants it to the roles of the services that use it, in
-- the same file. Rules that shape the grants below:
--   - UPDATE and DELETE read the columns in WHERE and RETURNING, and INSERT
--     ... RETURNING or ON CONFLICT reads columns, so each also gets SELECT.
--   - SELECT ... FOR UPDATE needs UPDATE on at least one column.
--   - A BIGSERIAL default needs USAGE on its sequence.
--   - Foreign key checks and ON DELETE CASCADE run as the table owner, so a
--     referenced table needs no grant of its own.
--
-- Tables no service uses yet (room_invitations, tournaments and their
-- children) get no grant. shared/db/roles_test.go checks this list.
--
-- task_outbox is shared by game-server and chat-service (rows keyed by
-- producer), so both roles can reach each other's rows; each relay only
-- claims its own.
--
-- Additive for data. Prerequisite for deployments: the role running the
-- migrations needs CREATEROLE, or the six group roles must exist before
-- this file runs; otherwise it fails and leaves schema_migrations dirty at
-- 30. Services keep working on their current DSN until each moves to a
-- login role in its group role (shared/db/README.md).
-- =============================================================================

DO $$
DECLARE
    r TEXT;
BEGIN
    FOREACH r IN ARRAY ARRAY['svc_game', 'svc_auth', 'svc_user', 'svc_chat', 'svc_rating', 'svc_notification']
    LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r) THEN
            BEGIN
                EXECUTE format('CREATE ROLE %I NOLOGIN', r);
            EXCEPTION WHEN duplicate_object OR unique_violation THEN
                NULL;
            END;
        END IF;
    END LOOP;
END
$$;

-- No role creates objects in public. Postgres 15+ already ships it this way;
-- stating it keeps the guarantee on a cluster initialised by an older major.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;

GRANT USAGE ON SCHEMA public TO svc_game, svc_auth, svc_user, svc_chat, svc_rating, svc_notification;
GRANT USAGE ON SCHEMA users TO svc_auth, svc_user;
GRANT USAGE ON SCHEMA ratings TO svc_rating;
GRANT USAGE ON SCHEMA admin TO svc_user;

-- ── game-server ──────────────────────────────────────────────────────────────
GRANT SELECT, INSERT, UPDATE         ON players             TO svc_game;
GRANT SELECT, INSERT, UPDATE, DELETE ON rooms               TO svc_game;
GRANT SELECT, INSERT, UPDATE         ON room_settings       TO svc_game;
GRANT SELECT, INSERT, DELETE         ON room_players        TO svc_game;
GRANT SELECT                         ON game_configs        TO svc_game;
GRANT SELECT, INSERT, UPDATE         ON game_sessions       TO svc_game;
GRANT SELECT, INSERT                 ON moves               TO svc_game;
GRANT SELECT, INSERT                 ON session_events      TO svc_game;
GRANT USAGE                          ON SEQUENCE session_events_id_seq TO svc_game;
GRANT SELECT, INSERT, DELETE         ON session_pause_votes TO svc_game;
GRANT SELECT, INSERT                 ON session_withdrawals TO svc_game;
GRANT SELECT, INSERT                 ON game_results        TO svc_game;
GRANT SELECT, INSERT                 ON game_result_players TO svc_game;
GRANT SELECT, INSERT, DELETE         ON rematch_votes       TO svc_game;
GRANT SELECT, INSERT, DELETE         ON simultaneous_commits TO svc_game;
GRANT SELECT, INSERT, UPDATE, DELETE ON event_outbox        TO svc_game;
GRANT SELECT, INSERT, UPDATE, DELETE ON task_outbox         TO svc_game;

-- ── auth-service ─────────────────────────────────────────────────────────────
GRANT SELECT                         ON allowed_emails      TO svc_auth;
GRANT SELECT, INSERT, UPDATE         ON oauth_identities    TO svc_auth;
-- Players are created here; the column UPDATE only exists for the row lock
-- that RevokeAllSessions takes (SELECT ... FOR UPDATE).
GRANT SELECT, INSERT                 ON players             TO svc_auth;
GRANT UPDATE (avatar_url)            ON players             TO svc_auth;
GRANT SELECT, INSERT, UPDATE, DELETE ON player_sessions     TO svc_auth;
GRANT SELECT, INSERT, UPDATE, DELETE ON refresh_tokens      TO svc_auth;
GRANT SELECT                         ON users.bans          TO svc_auth;

-- ── user-service ─────────────────────────────────────────────────────────────
GRANT SELECT, UPDATE                 ON players                   TO svc_user;
GRANT SELECT, UPDATE                 ON player_sessions           TO svc_user;
GRANT SELECT, INSERT, UPDATE, DELETE ON allowed_emails            TO svc_user;
GRANT SELECT, INSERT, UPDATE         ON player_settings           TO svc_user;
GRANT SELECT, INSERT, UPDATE         ON users.player_profiles     TO svc_user;
GRANT SELECT, INSERT, UPDATE, DELETE ON users.friendships         TO svc_user;
GRANT SELECT, INSERT, DELETE         ON users.player_mutes        TO svc_user;
GRANT SELECT, INSERT, UPDATE         ON users.bans                TO svc_user;
GRANT SELECT, INSERT, UPDATE         ON users.player_reports      TO svc_user;
GRANT SELECT, INSERT, UPDATE         ON users.player_achievements TO svc_user;
GRANT SELECT, INSERT                 ON users.achievement_events  TO svc_user;
GRANT SELECT, INSERT, UPDATE, DELETE ON users.task_outbox         TO svc_user;
GRANT SELECT, INSERT, UPDATE         ON users.feedback            TO svc_user;
GRANT SELECT, INSERT, UPDATE         ON admin.audit_logs          TO svc_user;

-- ── chat-service ─────────────────────────────────────────────────────────────
GRANT SELECT                         ON players               TO svc_chat;
GRANT SELECT                         ON room_players          TO svc_chat;
GRANT SELECT, INSERT, UPDATE         ON room_messages         TO svc_chat;
GRANT SELECT, INSERT, UPDATE         ON direct_messages       TO svc_chat;
GRANT SELECT, INSERT, UPDATE         ON dm_read_audit_windows TO svc_chat;
GRANT SELECT, INSERT, UPDATE, DELETE ON task_outbox           TO svc_chat;

-- ── rating-service ───────────────────────────────────────────────────────────
GRANT SELECT                         ON players                TO svc_rating;
GRANT SELECT, INSERT, UPDATE         ON ratings.ratings        TO svc_rating;
GRANT SELECT, INSERT                 ON ratings.rating_history TO svc_rating;
GRANT USAGE                          ON SEQUENCE ratings.rating_history_id_seq TO svc_rating;

-- ── notification-service ─────────────────────────────────────────────────────
GRANT SELECT, INSERT, UPDATE         ON notifications TO svc_notification;
