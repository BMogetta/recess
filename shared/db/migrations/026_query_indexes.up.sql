-- =============================================================================
-- 026_query_indexes.up.sql
--
-- Indexes for hot queries that filtered on a column no index led with, so
-- they scanned the whole table as it grew. Each index names the queries it
-- serves; docs/database-performance.md has the full review, and
-- shared/db/indexes_test.go proves each one with EXPLAIN at seeded volumes.
--
-- Plain CREATE INDEX (not CONCURRENTLY): golang-migrate runs each file as
-- one multi-statement Exec, which CONCURRENTLY refuses, and alpha data is
-- small enough that the short write lock does not matter.
--
-- Additive: no table or row changes.
-- =============================================================================

-- game-server: profile totals, per game stats, match history and its count
-- (GetPlayerStats, ListPlayerGameStats, ListPlayerHistory, ListPlayerMatches,
-- CountPlayerMatches). The primary key leads with result_id.
CREATE INDEX IF NOT EXISTS idx_game_result_players_player
    ON game_result_players (player_id);

-- game-server: "is this player already in a room" on join and create, the
-- player's active sessions, and the ranked room reaper's per player filter
-- (IsPlayerInActiveRoom, ListActiveSessions, DeleteUnstartedRankedRooms).
-- The primary key leads with room_id.
CREATE INDEX IF NOT EXISTS idx_room_players_player
    ON room_players (player_id);

-- game-server: the lobby list and its count (ListWaitingRooms,
-- CountWaitingRooms). Finished rooms stay in the table, so the partial index
-- holds only the few open ones, already in display order.
CREATE INDEX IF NOT EXISTS idx_rooms_waiting_created
    ON rooms (created_at DESC)
    WHERE status = 'waiting' AND deleted_at IS NULL;

-- game-server: event replay of a session (ListSessionEvents).
CREATE INDEX IF NOT EXISTS idx_session_events_session
    ON session_events (session_id, occurred_at, id);

-- chat-service: direct_messages had no index but its primary key. One index
-- per direction serves the conversation history (an OR of both directions,
-- read as a BitmapOr), the conversation list (sender_id = $1 OR
-- receiver_id = $1) and the unread count (receiver_id = $1).
CREATE INDEX IF NOT EXISTS idx_direct_messages_sender_receiver
    ON direct_messages (sender_id, receiver_id, created_at);
CREATE INDEX IF NOT EXISTS idx_direct_messages_receiver_sender
    ON direct_messages (receiver_id, sender_id, created_at);

-- notification-service: the inbox list and count include recently read
-- rows, so the partial unread index cannot serve them (List,
-- CountNotifications).
CREATE INDEX IF NOT EXISTS idx_notifications_player_created
    ON notifications (player_id, created_at DESC);

-- user-service: the addressee side of friendships: incoming requests and
-- the friend list's "requester_id = $1 OR addressee_id = $1"
-- (ListPendingFriendRequests, ListFriends). The requester side already has
-- idx_friendships_requester_status.
CREATE INDEX IF NOT EXISTS idx_friendships_addressee_status
    ON users.friendships (addressee_id, status);

-- user-service: add a friend by username, matched case-insensitively
-- (FindPlayerByUsername). The UNIQUE constraint on username cannot serve
-- LOWER(username).
CREATE INDEX IF NOT EXISTS idx_players_username_lower
    ON players (LOWER(username));
