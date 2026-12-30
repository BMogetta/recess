-- =============================================================================
-- 016_refresh_token_families.up.sql
--
-- Refresh token families with reuse detection (OAuth 2.0 Security BCP,
-- RFC 9700 section 4.14.2). A player_sessions row is now one family: created
-- at login and kept across refresh rotations, so its ID (the access token's
-- sid claim) is stable. Each refresh token of the family is a refresh_tokens
-- row, stored as the SHA-256 of the token. Presenting a token that was
-- already rotated revokes the whole family, except for the immediately
-- previous token within a short grace window (in-flight requests).
--
-- Existing sessions are dropped: their refresh cookies hold the old session
-- UUID format, so every player signs in again.
-- =============================================================================

DELETE FROM player_sessions;

-- Why the family was revoked: logout, refresh_reuse, banned, role_changed.
ALTER TABLE player_sessions ADD COLUMN revoked_reason TEXT;

CREATE TABLE refresh_tokens (
    token_hash  BYTEA        PRIMARY KEY,
    session_id  UUID         NOT NULL REFERENCES player_sessions(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    -- Set when the token is exchanged; replaced_by is its successor's hash.
    rotated_at  TIMESTAMPTZ,
    replaced_by BYTEA
);

CREATE INDEX idx_refresh_tokens_session ON refresh_tokens(session_id);
