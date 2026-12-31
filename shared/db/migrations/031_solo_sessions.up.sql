-- =============================================================================
-- 031_solo_sessions.up.sql
--
-- Solo sessions (engine.SoloGame): one player alone against the game, under
-- the game's solo rules, started from a solo room (rooms.max_players = 1).
-- The flag is a fact of the session, read by the runtime (surrender, finish,
-- pause) and the finished event without going back to the room, which the
-- reaper soft-deletes.
--
-- A solo session is never ranked: ranked play pairs opponents by MMR, and a
-- solo run has none. game-server refuses it (lobby.ErrSoloRanked); the CHECK
-- keeps it true for any other writer.
--
-- Additive: existing rows are table sessions (solo = false).
-- =============================================================================

ALTER TABLE game_sessions
    ADD COLUMN solo BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CONSTRAINT game_sessions_solo_not_ranked CHECK (NOT (solo AND mode = 'ranked'));
