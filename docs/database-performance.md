# Database performance

How the hot queries are indexed, how that is proven, and how to profile
queries locally.

## Proving an index

`shared/db/indexes_test.go` applies the full migration chain to Postgres 19
(testcontainers), seeds a few thousand rows per table (3000 players, 6000
rooms and sessions, about 12000 result rows, 30000 events, room messages,
direct messages and notifications, 9000 friendships), runs `ANALYZE`, then
for each hot query:

1. runs `EXPLAIN` with sequential scans allowed and checks that the plan uses
   the expected index, so it is the planner's own choice;
2. drops that index in a rolled-back transaction, runs `EXPLAIN` again and
   checks that the indexed plan costs less than the best plan without it.

The query text in the test is copied from the store that runs it. A change to
a hot query, or a new one, should update the test case too.

```bash
go test -run TestQueryIndexesUsed -v ./shared/db/   # needs Docker
```

## Review (December 2026)

Planner total cost with and without the index, from the test above (arbitrary
planner units, lower is better):

| Query (service) | Index | With | Without |
|---|---|---|---|
| `GetPlayerStats` (game-server) | `idx_game_result_players_player` | 18 | 253 |
| `ListPlayerMatches` (game-server) | `idx_game_result_players_player` | 164 | 398 |
| `ListPlayerHistory` (game-server) | `idx_game_result_players_player` | 51 | 286 |
| `ListPlayerGameStats` results CTE (game-server) | `idx_game_result_players_player` | 51 | 315 |
| `CountPlayerMatches` (game-server) | `idx_game_result_players_player` | 18 | 253 |
| `IsPlayerInActiveRoom` (game-server) | `idx_room_players_player` | 51 | 296 |
| `ListActiveSessions` (game-server) | `idx_room_players_player` | 51 | 296 |
| `ListWaitingRooms` (game-server) | `idx_rooms_waiting_created` (partial) | 3 | 166 |
| `CountWaitingRooms` (game-server) | `idx_rooms_waiting_created` (partial) | 9 | 164 |
| `ListSessionEvents` (game-server) | `idx_session_events_session` | 23 | 685 |
| `GetRoomMessages` newest page (chat-service) | `idx_room_messages_room_created` | 166 | 753 |
| `GetRoomMessages` older page (chat-service) | `idx_room_messages_room_created` | 186 | 900 |
| `CountRoomMessages` (chat-service) | `idx_room_messages_room_created` | 340 | 747 |
| `GetDMHistory` (chat-service) | either `idx_direct_messages_*` | 13 | 1040 |
| `GetUnreadDMCount` (chat-service) | `idx_direct_messages_receiver_sender` | 40 | 783 |
| `MarkDMConversationRead` (chat-service) | either `idx_direct_messages_*` | 8 | 858 |
| `ListDMConversations` (chat-service) | both `idx_direct_messages_*` | 76 | 859 |
| `List` inbox (notification-service) | `idx_notifications_player_created` | 40 | 835 |
| `CountNotifications` (notification-service) | `idx_notifications_player_created` | 40 | 835 |
| `ListFriends` (user-service) | `idx_friendships_addressee_status` | 32 | 270 |
| `ListPendingFriendRequests` (user-service) | `idx_friendships_addressee_status` | 17 | 239 |
| `FindPlayerByUsername` (user-service) | `idx_players_username_lower` | 8 | 74 |

These indexes ship in `026_query_indexes.up.sql`, except
`idx_room_messages_room_created` (`028_room_messages_history_index.up.sql`,
which replaced `idx_room_messages_room_id`: room history pages by a
`(created_at, id)` keyset cursor, and the room-only index made every page
sort the room's messages). Without them every query above was a sequential
scan of its table, or a sort of the whole room for room history.

Checked and left as they are, because an existing index already serves them:

- Rooms and sessions by id or code, `GetActiveSessionByRoom`,
  `GetLastFinishedSession`, `CountFinishedSessions`: primary keys,
  `rooms.code` unique, `idx_game_sessions_room`.
- Moves (`ListSessionMoves`, `GetMoveAt`): unique `(session_id, move_number)`.
- Room players by room, room participant checks, room settings, pause and
  rematch votes, withdrawals: primary keys lead with the room or session.
- Ratings: leaderboard (`idx_ratings_display`, ordered by display rating),
  single rating (primary key), MMR history
  (`idx_rating_history_player_game`).
- Friendships by pair, blocks and requester side: primary key and
  `idx_friendships_requester_status`. Mutes: primary key.
- Active ban check (auth-service and user-service): `idx_bans_player_active`.
- Sessions and refresh tokens (auth-service): primary keys,
  `idx_player_sessions_player_active`, `idx_refresh_tokens_session`.
- Audit log filters: `idx_audit_logs_actor`, `idx_audit_logs_target`,
  `idx_audit_logs_service`, `idx_audit_logs_created`.
- Feedback list: `idx_feedback_status_created`. Pending reports:
  `idx_player_reports_pending`. Outboxes: their partial pending indexes.

Checked and left without an index, because they are not hot paths:

- Admin dashboard counts (`CountActiveRooms`, `CountActiveSessions`,
  `CountTotalPlayers`, `CountSessionsToday`), the admin player list, a
  player's ban and report history, and the allowed emails list: admin-only,
  rare, and small tables.
- Background jobs: orphan room cleanup, session pruning, timer recovery at
  startup. They run on a schedule or once, off the request path.

## Profiling locally with pg_stat_statements

The compose Postgres preloads `pg_stat_statements` (`command:` in
`docker-compose.yml`). The extension is not created by a migration, so the
local schema stays the same as the one the production migrator builds.
After recreating the container (`docker compose up -d --force-recreate
postgres`; the data volume is kept), create it once and query it as the
superuser:

```bash
docker exec -it postgres psql -U postgres -d recess -c \
  "CREATE EXTENSION IF NOT EXISTS pg_stat_statements"

# Play a few games, then list the most expensive statements.
docker exec -it postgres psql -U postgres -d recess -c "
  SELECT calls, round(total_exec_time::numeric, 1) AS total_ms,
         round(mean_exec_time::numeric, 2) AS mean_ms, rows,
         left(regexp_replace(query, '\s+', ' ', 'g'), 120) AS query
  FROM pg_stat_statements
  ORDER BY total_exec_time DESC
  LIMIT 20"

# Start a fresh measurement.
docker exec -it postgres psql -U postgres -d recess -c \
  "SELECT pg_stat_statements_reset()"
```

Then run `EXPLAIN (ANALYZE, BUFFERS)` on a suspicious statement with real
parameter values. Local volumes are small, so the planner may prefer a
sequential scan that is right at that size; use the seeded test above to
judge a plan at realistic volumes.

The cluster's data tier (managed in the deployment repository) should set
`shared_preload_libraries = 'pg_stat_statements'` on its Postgres and create
the extension the same way, so production statement statistics are
available.
