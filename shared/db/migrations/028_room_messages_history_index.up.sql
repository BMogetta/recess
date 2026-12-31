-- =============================================================================
-- 028_room_messages_history_index.up.sql
--
-- chat-service: room chat history pages from the newest message back with a
-- (created_at, id) keyset cursor (GetRoomMessages, newest page and older
-- pages). The only index led with room_id alone, so every page sorted all of
-- the room's messages. This index returns a page in order, read backwards.
--
-- room_id leads, so it also serves CountRoomMessages and the ON DELETE
-- CASCADE from rooms, and replaces idx_room_messages_room_id instead of
-- sitting next to it. shared/db/indexes_test.go proves it with EXPLAIN at
-- seeded volumes.
--
-- Plain CREATE INDEX (not CONCURRENTLY), as in 026: golang-migrate runs each
-- file as one multi-statement Exec, which CONCURRENTLY refuses.
--
-- Additive for data: no table or row changes.
-- =============================================================================

CREATE INDEX IF NOT EXISTS idx_room_messages_room_created
    ON room_messages (room_id, created_at, id);

DROP INDEX IF EXISTS idx_room_messages_room_id;
