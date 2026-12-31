-- =============================================================================
-- 028_simultaneous_commits.up.sql
--
-- Simultaneous phases (engine.SimultaneousGame): every listed player commits
-- one move against the same state and the moves are revealed together. Until
-- the reveal, each committed move is one row here, owned by game-server:
--
--   - server-only: no endpoint or WebSocket event returns a payload from
--     this table, except GET /sessions/{id} returning the caller's own move;
--   - phase_id is the session's move_count while the phase collects moves,
--     so a row left from an earlier phase never matches the current one;
--   - one commit per player per phase (the primary key): a commit is final;
--   - the reveal records the moves in moves and deletes the session's rows
--     in the same transaction. A session that ends otherwise (surrender,
--     force close) leaves its rows unread until the session row goes.
--
-- Additive: a new table, no existing rows change.
-- =============================================================================

CREATE TABLE simultaneous_commits (
    session_id   UUID         NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE,
    phase_id     INT          NOT NULL,
    player_id    UUID         NOT NULL REFERENCES players(id),
    payload      JSONB        NOT NULL,
    from_timer   BOOLEAN      NOT NULL DEFAULT FALSE,
    committed_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (session_id, phase_id, player_id)
);
