-- =============================================================================
-- 011_achievement_events.up.sql
--
-- Record which (session, player) pairs the user-service achievement consumer
-- has already applied, so a re-delivered or duplicated game.session.finished
-- cannot increment achievement progress twice. The marker is inserted in the
-- same transaction as the progress writes.
-- =============================================================================

CREATE TABLE users.achievement_events (
    session_id   UUID         NOT NULL,
    player_id    UUID         NOT NULL REFERENCES public.players(id) ON DELETE CASCADE,
    processed_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (session_id, player_id)
);
