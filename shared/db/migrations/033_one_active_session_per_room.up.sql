-- =============================================================================
-- 033_one_active_session_per_room.up.sql
--
-- At most one active session per room. A session is active while it is
-- neither finished nor soft-deleted (finished_at IS NULL AND deleted_at IS
-- NULL), the predicate GetActiveSessionByRoom reads. Both start paths (the
-- owner's Start and the rematch auto-start) check that the room is waiting
-- and then insert a session; this index makes the loser of a race between
-- them fail with a unique violation, which game-server reports as "game
-- already started" (store.ErrActiveSessionExists).
--
-- Rows written before the index may hold more than one active session for a
-- room. The newest one is kept, as GetActiveSessionByRoom already returns
-- it, and the older ones are soft-deleted so no timer or query picks them up
-- again. Plain statements: golang-migrate runs the file as one implicit
-- transaction (no CREATE INDEX CONCURRENTLY), and the compose initdb runs it
-- on an empty database.
--
-- No grant: svc_game is granted per table (030_service_roles), and an index
-- needs none.
-- =============================================================================

UPDATE game_sessions gs
SET deleted_at = NOW()
FROM (
    SELECT id,
           first_value(id) OVER (PARTITION BY room_id ORDER BY started_at DESC, id DESC) AS keep_id
    FROM game_sessions
    WHERE finished_at IS NULL AND deleted_at IS NULL
) d
WHERE gs.id = d.id
  AND d.id <> d.keep_id;

CREATE UNIQUE INDEX game_sessions_one_active_per_room
    ON game_sessions (room_id)
    WHERE finished_at IS NULL AND deleted_at IS NULL;
