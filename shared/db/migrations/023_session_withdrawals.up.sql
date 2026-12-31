-- =============================================================================
-- 023_session_withdrawals.up.sql
--
-- A player who surrenders a game of three or more players leaves it and the
-- others play on (engine.Withdrawer). Each such surrender is one row here,
-- owned by game-server:
--
--   - the final result places withdrawn players last among those still
--     playing, the earliest surrender last of all (ordered by move_number,
--     the session move the surrender was recorded as);
--   - a withdrawn player no longer sees the session as active.
--
-- Additive: a new table, no existing rows change.
-- =============================================================================

CREATE TABLE session_withdrawals (
    session_id   UUID         NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE,
    player_id    UUID         NOT NULL REFERENCES players(id),
    move_number  INT          NOT NULL,
    withdrawn_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (session_id, player_id),
    UNIQUE (session_id, move_number)
);
