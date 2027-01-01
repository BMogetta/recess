# Recess — Redis Key Map

Complete inventory of all Redis keys, structures, TTLs, and ownership, and
the ACL user each service connects as ("ACL users" below). Derived from the
code: match-service `queue/` and `consumer/`, game-server `events/`,
`ratelimit/`, `ws/` and `runtime/asynq_timer.go`, bot-runner `runner/`,
ws-gateway `presence/`, `hub/` and `consumer/`, and in `shared/`:
`streams/`, `middleware/` (denylist, admin rate limit) and `asynqx/`.

The server is Valkey 9, a Redis-compatible fork (see "Redis server: Valkey"
in docs/infrastructure/docker.md). "Redis" in this file means the protocol,
the `redis` compose service and the `REDIS_URL` it is reached at.

---

## Namespace summary

| Namespace         | Structure     | TTL          | Owner domain     |
|-------------------|---------------|--------------|------------------|
| `presence:`       | STRING        | 30s (sliding)| presence         |
| `presence:online` | ZSET          | none (members pruned after 30s) | presence |
| `presence:conns:` | ZSET          | 30s (sliding)| presence         |
| `timer:session:`  | Asynq task ID | = turn limit | runtime (queue `game`) |
| `timer:ready:`    | Asynq task ID | 60s          | runtime (queue `game`) |
| `queue:expiry:`   | Asynq task ID | 30s          | queue (queue `match`) |
| `events:session:` | STREAM        | none (manual)| events           |
| `game.session.finished`, `player.banned` | STREAM | MAXLEN ~10000 | shared/streams (see "Streams and consumer groups") |
| `{stream}.dlq`    | STREAM        | MAXLEN ~10000| shared/streams (see contracts.md, "Queue and DLQ visibility") |
| `dedup:match-service:` | STRING   | 24h          | match-service `player.banned` consumer |
| `asynq:`          | Asynq layout  | per task     | Asynq (see "Asynq keys") |
| `queue:ranked`    | ZSET          | none         | queue            |
| `queue:meta:`     | HASH          | 10m since last (re)enqueue | queue |
| `queue:pending:`  | HASH          | 30s          | queue            |
| `queue:shadow:`   | HASH          | 10m          | queue            |
| `queue:player_match:` | STRING    | 60s          | queue            |
| `queue:in_session:` | STRING      | 2h (safety)  | queue            |
| `queue:declines:` | LIST          | 1h           | queue            |
| `queue:ban:`      | STRING        | ban duration | queue            |
| `queue:noshows:`  | HASH          | 24h (sliding)| queue            |
| `queue:cooldown:` | STRING        | cooldown step| queue            |
| `queue:banned:`   | STRING        | min(ban, 15m)| queue            |
| `queue:lock`      | STRING        | 4s           | queue            |
| `queue:backfill:` | STRING        | 2m           | queue (backfill) |
| `queue:ttm:`      | LIST          | 24h (sliding)| queue            |
| `bot:known`       | SET           | none         | bot-runner (writer), match-service (reader) |
| `bot:available`   | SET           | none         | bot-runner and match-service |
| `ws:room:`        | PUB/SUB chan  | ephemeral    | ws hub           |
| `ws:player:`      | PUB/SUB chan  | ephemeral    | ws hub           |
| `player.session.revoked`, `admin.broadcast.sent`, `player.unbanned` | PUB/SUB chan | ephemeral | service events (see "Service Pub/Sub channels") |
| `asynq:cancel`    | PUB/SUB chan  | ephemeral    | Asynq            |
| `rl:ip:`          | ZSET          | sliding      | game-server ratelimit |
| `rl:caller:`      | ZSET          | sliding      | game-server ratelimit |
| `session:revoked:` | STRING       | 17m (access token TTL + 2m) | auth, user (writers); shared/middleware (reader) |
| `rl:admin:`       | HASH          | 1h           | shared/middleware (user, game, chat) |
| `rl:player:`      | HASH          | action window | shared/middleware (user, chat, game, match, notification) |
| `idem:`           | STRING (JSON) | 60s pending, 24h stored | shared/middleware (user, game, chat) |
| `gif:budget`      | ZSET          | 1h (sliding) | chat-service GIF search |
| `gif:search:`     | STRING (JSON) | `GIPHY_CACHE_TTL_SECONDS` (1h) | chat-service GIF search |
| `gif:trending:`   | STRING (JSON) | `GIPHY_CACHE_TTL_SECONDS` (1h) | chat-service GIF search |
| `gif:item:`       | STRING (JSON) | cache TTL + 24h | chat-service GIF search |

---

## Keys in detail

### `presence:{player_id}`
- **Type:** STRING
- **Value:** `"1"`
- **TTL:** 30s, refreshed every 15s by each participant connection's
  heartbeat ticker (`heartbeatPeriod`), not by ping/pong
- **Set by:** `presence.Store.Set()` when a participant (not a spectator)
  joins a room socket, and on each heartbeat
- **Deleted by:** `presence.Store.Leave()` when a participant socket
  closes or leaves its room and no other live socket of the player is left
  in `presence:conns:{player_id}`, on any replica
- **Read by:** ws-gateway `presence.Store.ListOnline()` (`MGET`, presence
  snapshots and `GET /api/v1/presence`). game-server does not read these
  keys: the admin online count uses `presence:online`.
- **Purpose:** Lightweight online indicator. Expires naturally if the server
  crashes mid-session without sending a disconnect event. The key is set
  whatever the player's "show online status" setting: ws-gateway applies the
  setting when it exposes presence (`docs/security.md`, "Presence
  privacy"), so never answer "is X online" from this key directly.
- **Example:** `presence:8026de9e-1a40-4396-ab00-0a8dca6e130d` → `"1"`

---

### `presence:online`
- **Type:** ZSET, member = player ID, score = time of the last presence
  write in Unix ms
- **TTL:** none on the key. Members older than 30s (the presence key TTL)
  are stale: `presence.Store.Set()` removes them on every write
  (`ZREMRANGEBYSCORE -inf (now-30s`), and readers count only scores inside
  the last 30s.
- **Written by:** ws-gateway `presence.Store.Set()` (`ZADD`, in the same
  pipeline as the `presence:{player_id}` `SET`) and `presence.Store.Leave()`
  (`ZREM`, with the `DEL`)
- **Read by:** game-server `countOnlinePlayers` (`ZCOUNT presence:online
  <now-30s> +inf`) for `online_players` in the admin system stats
- **Purpose:** The online count without a `SCAN`: an ACL cannot limit `SCAN`
  to a key pattern, so this key lets game-server's user read one key
  instead of listing every key name. Scores come from each ws-gateway
  replica's clock and are compared with game-server's, so clock skew
  between pods shifts the window by that much.
- **Example:** `presence:online` → `{8026de9e-1a40-4396-ab00-0a8dca6e130d:
  1767100000000}`

---

### `presence:conns:{player_id}`
- **Type:** ZSET, member = `{room_id}/{conn_id}` (one participant socket,
  `conn_id` a UUID per socket), score = the socket's last presence write in
  Unix ms
- **TTL:** 30s, refreshed by every `presence.Store.Set()`. Members older
  than 30s belong to sockets whose heartbeat stopped (a replica that died)
  and are pruned by `Leave`.
- **Written by:** ws-gateway `presence.Store.Set()` (`ZADD` and `PEXPIRE`,
  in the same pipeline as the `presence:{player_id}` `SET`), on join and on
  every heartbeat; `presence.Store.Leave()` (Lua: `ZREM` the socket,
  `ZREMRANGEBYSCORE` stale ones, `ZRANGE`, then `DEL presence:{player_id}`
  and `ZREM presence:online` when none is left)
- **Purpose:** Presence shared across ws-gateway replicas. A player who
  reconnects to another replica before the old socket closes keeps the
  presence key and gets no offline event when the old socket goes: a room
  hears "offline" only when no socket of the player is left in it on any
  replica.
- **Example:** `presence:conns:8026de9e-1a40-4396-ab00-0a8dca6e130d` →
  `{"<room_id>/<conn_id>": 1767100000000}`

---

### `timer:session:{session_id}:{move_count}`
- **Type:** Asynq task ID (task type `timer:turn`, stored by Asynq under
  `asynq:{game}:t:<task_id>`)
- **Payload:** `{"session_id": "...", "move_count": N}`
- **Delay:** Turn timeout (or the resume penalty after a pause)
- **Set by:** `AsynqTimer.Schedule()` / `ScheduleIn()` when a turn starts
- **Deleted by:** `AsynqTimer.Cancel()` when the turn ends by a move, pause,
  surrender or game over
- **Read by:** `TimerHandlers.HandleTurnTimeout()` when the task fires
- **Purpose:** One task per turn. `move_count` identifies the turn; a task
  whose `move_count` no longer matches the session is stale and ignored. The
  per-turn ID lets the timeout handler arm the next turn while its own task
  is still active (Asynq refuses to delete or reuse an active task ID).
- **Legacy:** tasks enqueued as `timer:session:{session_id}` without
  `move_count` are still honoured, but only once the turn deadline
  (`last_move_at + turn_timeout_secs`) has passed.
- **Example:** `timer:session:60bbdc66-f4df-4555-8712-8717ec81a5f8:12`

---

### `timer:ready:{session_id}`
- **Type:** Asynq task ID (task type `timer:ready`, stored under
  `asynq:{game}:t:<task_id>`)
- **Payload:** `{"session_id": "..."}`
- **Delay:** `DefaultReadyTimeout` (60s, the ready handshake timeout)
- **Set by:** `AsynqTimer.ScheduleReady()` when a session with a human player
  enters the ready wait
- **Deleted by:** `AsynqTimer.CancelReady()` once the ready vote passes or
  the session ends
- **Read by:** `TimerHandlers.HandleReadyTimeout()` when the task fires
- **Purpose:** A session whose players do not ready up in time ends as
  `ready_timeout` (aborted, never started), so a missing player does not
  hold the room indefinitely.
- **Example:** `timer:ready:a93fd47b-7d68-4df7-bbc1-ca2a2e757388`

---

### `events:session:{session_id}`
- **Type:** STREAM
- **TTL:** None. Deleted once the events are persisted to Postgres
- **Appended by:** `events.Store.Append()` → `XADD events:session:{id} * ...`
- **Read by:** `events.Store.Persist()` (`XRANGE`, then bulk insert into
  `session_events`); `events.Store.Read()` (`EXISTS`, then `XRANGE` while
  the session is live, Postgres afterwards)
- **Deleted by:** `events.Store.Persist()` after the Postgres insert
- **Fields per entry:**
  ```
  session_id   string    UUID
  type         string    e.g. "move_applied", "turn_timeout", "game_over"
  player_id    string    UUID; omitted for system events
  payload      string    JSON-encoded event payload
  occurred_at  string    RFC3339Nano timestamp
  ```
- **Purpose:** Low-latency event log while the session is live. Acts as a
  buffer between the hot write path and Postgres. The `stream_id` (Redis
  entry ID, e.g. `1700000000000-0`) becomes the idempotency key in
  `session_events.stream_id` — flush is safe to retry.
- **Example:** `events:session:05b891e1-b62b-42da-af72-41e833461fa0`

---

### `queue:ranked`
- **Type:** ZSET
- **Value:** member = `{player_id}`, score = MMR float
- **TTL:** None. An entry lives as long as its `queue:meta:` hash: the
  matchmaking tick evicts an entry whose metadata expired (see below).
- **Set by:** `Enqueue()` (Lua: refuses if already queued, confirming a
  match, in a ranked session or platform-banned) and the re-queue of a
  player whose proposal fell through
- **Deleted by:** `Dequeue()` (Lua, together with the metadata), the proposal
  script, the eviction of an expired entry, the `player.banned` consumer,
  `BackfillScan` when it releases a stale reservation whose bot is queued,
  and `ResetPlayer()` (`TEST_MODE` only)
- **Read by:** `Enqueue()` (`ZSCORE`, already queued); `proposeMatches()` →
  `ZRANGE ... WITHSCORES` snapshot fed to the in-memory matchmaker;
  `BackfillScan()`; bot-runner (`ZSCORE`, drops an activation whose human
  left the queue); the status script (`ZSCORE`, `GET /api/v1/queue/status`)
- **Purpose:** Matchmaking pool ordered by MMR.
- **Note:** A player's position can be checked with `ZRANK queue:ranked {player_id}`.

---

### `queue:meta:{player_id}`
- **Type:** HASH
- **TTL:** 10 minutes (`QueueMetaTTL`), set by the enqueue script on every
  enqueue and re-queue, so a re-queue keeps `joined_at` but restarts the TTL.
  It is the maximum wait since the last (re)enqueue: the next tick after it
  expires removes the `queue:ranked` entry and sends `queue_left` with
  reason `queue_timeout`.
  This bounds entries left by players who closed the app without leaving.
- **Fields:**
  ```
  joined_at   string    RFC3339, used to widen the MMR window over time
  mmr         string    float as string, snapshot at enqueue time
  ```
- **Set by:** `Enqueue()` and re-queues, in the same script as the `ZADD`.
  A re-queue keeps the original `joined_at`.
- **Deleted by:** `Dequeue()` and the proposal script
- **Read by:** the matchmaking tick, `BackfillScan`, and the status script
  (`joined_at` of a `queued` answer; a queue entry without metadata reads as
  `idle`)
- **Purpose:** `joined_at` drives wait-time MMR expansion and the backfill
  threshold.

---

### `queue:pending:{match_id}`
- **Type:** HASH
- **TTL:** 30s (`ConfirmationWindowSecs`)
- **Fields:**
  ```
  player_a    string    UUID
  player_b    string    UUID
  accepted_a  string    "1" once player A accepted, "0" before
  accepted_b  string    "1" once player B accepted, "0" before
  mmr_a       string    float
  mmr_b       string    float
  joined_a    string    RFC3339, player A's original join time
  joined_b    string    RFC3339, player B's original join time
  ```
- **Set by:** `proposeMatches()`, in the same Lua script that removes both
  players from `queue:ranked` (only if both are still queued and neither is
  confirming another match)
- **Read and deleted by:** the accept, decline and expiry scripts. Each one
  claims the match atomically (reads and deletes the pending and shadow
  records in one step), so exactly one path resolves it. Accept writes only
  while the record exists, so it never recreates a resolved record.
- **Read by:** the status script (`HGET` of the player fields and the
  caller's accept flag, `TTL` for `expires_in_secs`). Its key comes from
  `queue:player_match:`, read in the same script, so it is not passed in
  `KEYS` (match-service uses one Valkey node).
- **Purpose:** Match confirmation handshake. Both players must accept within
  the window. On a decline or expiry, an opponent who had accepted goes back
  to the queue with `mmr_*` and `joined_*` (a backfill bot is not re-queued);
  an opponent who had not answered gets `match_cancelled`. When neither
  accepted, both get `match_cancelled` and nobody is penalized.

---

### `queue:shadow:{match_id}`
- **Type:** HASH
- **TTL:** 10 minutes, far past the pending record, so an expiry task that
  runs late (worker restart, deploy, backlog) still finds who accepted
- **Fields:** same as `queue:pending:` (accept flags are mirrored on accept)
- **Set by:** the proposal script
- **Read and deleted by:** the expiry task (`queue:match_expiry`), which needs
  to know who accepted after the pending record expired; also deleted by the
  accept and decline scripts
- **Purpose:** Lets the expiry task re-queue the acceptor and penalize the
  player who timed out.
- **Known gaps:** if scheduling the expiry task fails (only logged) or
  match-service crashes between the accept script claiming a fully accepted
  match and `startMatch` / its recovery, nothing resolves the proposal: the
  clients get no further event, and the players can queue again once
  `queue:player_match:` expires (60s). A tick-driven sweep of overdue
  proposals would close this.

---

### `queue:player_match:{player_id}`
- **Type:** STRING
- **Value:** match ID (UUID) the player is confirming
- **TTL:** 60s (safety net only, so a player is not blocked for long if no
  resolution path runs)
- **Set by:** the proposal script, atomically with the pending record
- **Read by:** `Enqueue()`: a player with this key gets 409 instead of being
  queued a second time; the `player.banned` consumer, to find the proposal
  to cancel; the status script (`GET /api/v1/queue/status`), which reports
  `match_found` while the pending record it points at is live and names the
  caller, and `resolving` otherwise
- **Deleted by:** accept (after the match starts or fails), decline, the
  expiry task, or a platform ban. Deleted only if it still holds the
  resolved match ID.
- **Purpose:** Prevents a player from being queued, and so matched, twice
  while a proposal is pending.

---

### `queue:in_session:{player_id}`
- **Type:** STRING
- **Value:** session ID (UUID) of the ranked session match-service started
- **TTL:** 2h, a safety net for a session that ends without
  `game.session.finished`
- **Set by:** `startMatch()` after `StartSession` succeeds, before
  `match_ready` is published. Not set for bots.
- **Read by:** `Enqueue()`: a player with this key gets 409 instead of being
  queued while their ranked game runs
- **Deleted by:** the match-service `game.session.finished` consumer, only if
  it still holds that session's ID
- **Purpose:** Stops a player in an active ranked session from queueing.
- **Known gaps:**
  - The marker is cleared asynchronously (outbox relay, then the consumer
    group), so a player who presses "Find match" right after `game_over`
    can get a 409 for that lag.

---

### `queue:declines:{player_id}`
- **Type:** LIST
- **Value:** RFC3339 timestamps of recent declines and confirmation timeouts
- **TTL:** 1h (`DeclinePenaltyWindow`), refreshed on every push
- **Set by:** `recordDecline()` on a decline or a confirmation timeout
- **Deleted by:** `recordDecline()` when it issues a ban
- **Purpose:** Counts strikes in the rolling window. The third strike within
  the hour issues a `queue:ban:`.

---

### `queue:ban:{player_id}`
- **Type:** STRING
- **Value:** `"1"`
- **TTL:** Ban duration: `min(5 min * 5^(offense-1), 24h)`
- **Set by:** `recordDecline()` at the strike threshold
- **Read by:** `BanStatus()` on every enqueue attempt (429 with `Retry-After`)
- **Purpose:** Temporary matchmaking ban for players who repeatedly decline
  or ignore matches. Enforced before the player joins the queue.

---

### `queue:noshows:{player_id}`
- **Type:** HASH
- **Fields:** `count` (no-shows in a row), `last_session` (the last ranked
  session counted)
- **TTL:** 24h (`NoShowResetWindow`), refreshed on every no-show, so the
  count resets after 24h without one
- **Set by:** `RecordNoShow()` (script) from the `game.session.finished`
  consumer, for each player with a non-win outcome in a ranked
  `ready_timeout` session. A redelivered event for the session in
  `last_session` counts nothing.
- **Deleted by:** `ResetNoShows()` when the player finishes a ranked game
  that was played (not aborted); `ResetPlayer()` (test mode)
- **Purpose:** Picks the cooldown step for the next `queue:cooldown:`.

---

### `queue:cooldown:{player_id}`
- **Type:** STRING
- **Value:** the no-show count that started it
- **TTL:** the cooldown: 2m, 10m, 30m, then 2h for the 4th no-show and on
  (`NoShowCooldownSteps`)
- **Set by:** `RecordNoShow()`, with the count
- **Read by:** `Enqueue()` (429 `queue cooldown active`, reason `no_show`)
  and `CooldownStatus()` (`GET /api/v1/queue/cooldown`)
- **Deleted by:** expiry; `ResetPlayer()` (test mode). Finishing a ranked
  game resets the count but leaves a running cooldown alone.
- **Purpose:** Keeps a player who missed a ranked ready check out of the
  queue for a while.

---

### `queue:banned:{player_id}`
- **Type:** STRING
- **Value:** `"1"`
- **TTL:** the shorter of the platform ban and the access token lifetime
  (`JWTTTL`, 15 min)
- **Set by:** the `player.banned` consumer (`RemoveBanned()`)
- **Read by:** the enqueue script (403 `banned`), including re-queues
- **Purpose:** A banned player's access token stays valid until it expires
  and match-service does not call user-service, so this guard closes that
  window. After it, auth-service has revoked the session and the player can
  no longer reach the queue. A ban lifted within the window
  (`player.unbanned` has no consumer) still blocks queueing until the TTL.

---

### `queue:lock`
- **Type:** STRING
- **Value:** random token (UUID) of the holding instance
- **TTL:** 4s (short, just enough to protect FindMatches execution)
- **Set by:** `Tick()` (proposals then backfill) and `FindAndPropose()` →
  `SET NX EX queue:lock {token} 4`
- **Deleted by:** compare-and-delete Lua script after the tick, only if the
  value is still this instance's token (a tick that outlives the TTL must not
  delete another instance's lock)
- **Purpose:** Distributed lock preventing concurrent matchmaking runs.
  Ensures only one instance of `FindMatches` runs at a time across
  multiple server instances.

---

### `bot:known`
- **Type:** SET
- **Value:** member = `{player_id}` (UUID) for every bot-runner instance currently up
- **TTL:** None — bot-runner removes itself via `SREM` on graceful shutdown
- **Set by:** bot-runner at startup (`--mode=backfill`)
- **Read by:** match-service: `BackfillScan` and the matchmaking tick
  (`SMEMBERS`; anything in `queue:ranked` that is NOT in `bot:known` is
  treated as a human), and `SISMEMBER` in the re-queue path (a bot is not
  re-queued), `markInSession` (no in-session guard for bots) and the
  time-to-match sampler (bots are skipped).
- **Purpose:** Lets match-service classify queued IDs without hitting Postgres
  on every tick. A stale entry (bot-runner killed ungracefully and never
  restarted) is never activated again, since the bot is not in
  `bot:available`, but it counts as active against `BACKFILL_MAX_ACTIVE`
  (active = `SCARD(known) - SCARD(available)`), so enough of them stop
  backfill. A restarted bot re-adds itself to both sets.
- **Cleanup note:** Crash-left entries are not auto-evicted. A periodic
  `SDIFF bot:known bot:available` + presence check could age them out if the
  set grows unbounded, but at expected bot counts (<100) this is not urgent.

---

### `bot:available`
- **Type:** SET
- **Value:** member = `{player_id}` for bots currently idle and eligible for backfill
- **TTL:** None
- **Set by:**
  - bot-runner at startup (SADD alongside `bot:known`)
  - bot-runner after a match ends, or after dropping a stale activation
  - bot-runner's reconciler, every 30s: an idle bot with no activation queued
    that has been missing from the set for over a minute re-adds itself
  - match-service, putting a claimed bot back when its activation cannot be
    recorded or enqueued
- **Deleted by:**
  - `BackfillScan` (SREM when the bot is activated — doubles as an atomic claim)
  - bot-runner on graceful shutdown
- **Read by:** `BackfillScan` (`SMEMBERS`, candidate pool for the
  closest-MMR pick, and `SISMEMBER` when releasing stale reservations);
  bot-runner's reconciler (`SISMEMBER`).
- **Invariant:** `bot:available ⊆ bot:known`. A bot is never in `available`
  without also being in `known`; the scan relies on this to count active bots
  as `SCARD(known) - SCARD(available)`.

---

### `queue:ttm:{game_id}:{bracket}`
- **Type:** LIST of integers, newest first
- **Value:** recent time-to-match samples in whole seconds, from a human
  player's `joined_at` (kept across re-queues) to the start of their match.
  `bracket = floor(MMR / 200)`.
- **Bound:** the last 50 samples (`LTRIM 0 49` after each `LPUSH`)
- **TTL:** 24h, refreshed on each sample, so a quiet bracket stops
  estimating from stale waits
- **Set by:** `queue.Service.Accept` once both players accepted and the
  session started; one sample per human (bots are skipped)
- **Read by:** `queue.Service.Enqueue`: `estimated_wait_secs` in the enqueue
  response is the median of the player's bracket, or `null` with fewer than
  5 samples.
- **Example:** `queue:ttm:tictactoe:7` → `[34, 12, 51, ...]`

---

### `queue:backfill:{bot_id}`
- **Type:** STRING
- **Value:** `{human_id}` the bot is reserved for
- **TTL:** 2 minutes, the activation task's timeout (bot-runner itself drops
  an activation that waited more than 30s before it ran)
- **Set by:** `BackfillScan`, right after claiming the bot and before
  enqueueing its activation (deleted again if the enqueue fails). At most one
  bot per human: a human who holds a reservation is not targeted again.
- **Deleted by:** the matchmaking tick once it proposes that pair;
  `BackfillScan` when the reservation is stale (its human is no longer
  queued, or its bot is back in `bot:available`). A stale reservation whose
  bot is queued also dequeues the bot and sends it `queue_left`
  (`backfill_released`).
- **Read by:** the matchmaking tick, which keeps a reserved bot out of the
  matchmaker and proposes it against its human, without the spread check,
  when both are unmatched; `BackfillScan`, for the reserved humans and for
  release.

---

### `dedup:match-service:{event_id}`
- **Type:** STRING
- **Value:** `"1"`
- **TTL:** 24h
- **Set by:** match-service's `player.banned` consumer, after the player was
  removed from the queue
- **Read by:** the same consumer (`EXISTS`) before handling an event
- **Purpose:** Skips a late redelivery of a ban that was already applied, so
  it cannot dequeue a player who was unbanned and queued again since.

---

### `queue:expiry:{match_id}`
- **Type:** Asynq task ID (task type `queue:match_expiry`, queue `match`,
  stored under `asynq:{match}:t:<task_id>`)
- **Payload:** `{"match_id": "..."}`
- **Delay:** 30s (`ConfirmationWindowSecs`). `MaxRetry` 3
- **Set by:** the proposal path, once per proposal
- **Deleted by:** accept and decline, which cancel it
- **Read by:** `queue.Service.HandleMatchExpiry` when it fires
- **Purpose:** Resolves a proposal whose confirmation window passed (see
  `queue:shadow:`).

---

Bot activations are Asynq tasks (`bot:activate:<botID>` on the per-bot
queue `bot-activate:<botID>`), not a Redis key or channel owned by this map;
see `shared/contracts.md` and "Asynq keys" below.

---

### Streams and consumer groups

| Stream | Producer | Consumer groups (group name = service name) |
|---|---|---|
| `game.session.finished` | game-server | `rating-service`, `user-service`, `match-service` |
| `player.banned` | user-service | `auth-service`, `match-service`, `notification-service` |

Each consumer group writes failed entries to `{stream}.dlq` and reads
`XINFO GROUPS`, `XPENDING` and the DLQ length for its metrics
(`shared/streams`). For the admin dead-letter tools each group also reads
its entries back (`XREVRANGE`, `XRANGE`) and deletes the ones it replayed or
discarded (`XDEL`), only entries whose `group` field is its own
(`shared/deadletter`).

---

### Asynq keys

Asynq (v0.26.0, `internal/base/base.go`) stores everything under `asynq:`:

| Key | Structure | Written by |
|---|---|---|
| `asynq:{<queue>}:t:<task_id>` | HASH | producers (enqueue), the queue's server and inspector |
| `asynq:{<queue>}:pending`, `:active`, `:scheduled`, `:retry`, `:archived`, `:completed`, `:lease` | LIST / ZSET | `:pending` and `:scheduled` by producers, the rest by the queue's server |
| `asynq:{<queue>}:processed[:<date>]`, `:failed[:<date>]`, `:paused`, `:groups`, `:g:*` | STRING / SET / ZSET | the queue's server |
| `asynq:queues` | SET | every producer (`SADD` of the queue it enqueues on); read by inspectors |
| `asynq:servers`, `asynq:servers:{<host:pid:id>}`, `asynq:workers`, `asynq:workers:{<host:pid:id>}` | ZSET / STRING / HASH | every server (heartbeat) |
| `asynq:schedulers*`, `asynq:scheduler_history:*` | | the Asynq scheduler, which no service runs |

`asynq:cancel` is a Pub/Sub channel every Asynq server subscribes to;
`Inspector.CancelProcessing` publishes on it, and no service calls it.

| Queue | Server | Producers |
|---|---|---|
| `game` | game-server | game-server (turn and ready timers) |
| `match` | match-service | match-service (`queue:match_expiry`) |
| `notification` | notification-service | user-service (client and task outbox) |
| `user` | user-service | game-server and chat-service (task outbox, `audit:record`) |
| `bot-activate:{bot_id}` | bot-runner (one queue per bot) | match-service |

---

### Service Pub/Sub channels

| Channel | Publishers | Subscribers |
|---|---|---|
| `player.session.revoked` | auth-service, user-service | ws-gateway (every replica) |
| `admin.broadcast.sent` | user-service | ws-gateway (every replica) |
| `player.unbanned` | user-service | none today |

---

### `ws:room:{room_id}` (Pub/Sub channel)
- **Type:** PUB/SUB channel (no persistence, no TTL)
- **Published by:** game-server (`ws.Hub.Broadcast`, `BroadcastFiltered`,
  `BroadcastToRoom`), ws-gateway (`hub.Publish`, `PublishParticipants`) and
  chat-service (`Publisher.PublishRoomEvent`)
- **Subscribed by:** ws-gateway, one goroutine per room on the first WS
  client connect
- **Purpose:** Fan-out of game events (moves, state changes, presence) to all
  WebSocket clients connected to a room, across multiple server instances.
- **Envelope:** `{"s": bool, "p": bool, "d": <event>, "t": <trace>}`. `s`
  delivers to spectators only, `p` to participants only (presence of a
  player who hides their online status), neither to everyone.
- **Unsubscribed:** When the last WS client in the room disconnects.

---

### `ws:player:{player_id}` (Pub/Sub channel)
- **Type:** PUB/SUB channel (no persistence, no TTL)
- **Published by:** game-server (`ws.Hub.BroadcastToPlayer`), ws-gateway
  (`hub.PublishToPlayer`), match-service (queue events), notification-service
  (in-app notifications) and chat-service (`Publisher.PublishPlayerEvent`)
- **Subscribed by:** ws-gateway, one goroutine per player on WS connect
- **Purpose:** Direct messages to a specific player's WebSocket connection
  (notifications, match found alerts, DM pings) across server instances.
- **Format:** the raw client event JSON, with an optional leading `_trace`
  key that ws-gateway strips before forwarding (`ws.NewPlayerMessage`,
  `ws.DecodePlayerMessage`).

---

### `rl:ip:{ip}` / `rl:caller:{player_id}`
- **Type:** ZSET (sliding window log)
- **TTL:** Window duration (1 min), `PEXPIRE` set on each admitted request;
  a rejected request adds no entry and does not refresh it
- **Script:** Lua atomic sliding window — removes old entries, counts current,
  rejects if over limit, adds new entry.
- **Namespaces:** game-server's global limit, 100 requests per minute, with
  one budget per caller (`ratelimit.ByCaller`):
  - `rl:caller:{player_id}`: a request whose access token cookie verifies
    (signature and expiry; the auth middleware still checks the denylist),
    so players and bots that reach game-server through the same proxy have
    separate budgets
  - `rl:ip:{ip}`: any other request, keyed by client address
- **Client address:** `clientip.FromRequest` (`shared/clientip`): `Cf-Connecting-Ip` when present
  (in production only cloudflared reaches Traefik, and Cloudflare overwrites
  the header); else the rightmost `X-Forwarded-For` entry outside the
  trusted proxy networks (`TRUSTED_PROXY_CIDRS`, default the private ranges
  and loopback, which cover the compose `proxy_network` and the pod
  network), so entries a client adds on the left are ignored; else
  `RemoteAddr` (internal network).
- **Keyspaces:** `ratelimit.IPKeyspace` and `ratelimit.CallerKeyspace`. Each
  has a prefix of its own so the game-server ACL user is granted these keys
  and not the `rl:admin:` and `rl:player:` buckets of other services.
  Moves are limited per player under `rl:player:move:{player_id}`.
- **Headers set on response:** `X-RateLimit-Limit`, `X-RateLimit-Remaining`,
  `X-RateLimit-Reset`

---

### `rl:admin:{action}:{actor_id}`
- **Type:** HASH, `t` = tokens left (float), `ts` = last refill (Unix ms)
- **TTL:** 1h (the bucket window is fixed; only the per-action limit is
  configurable, `ADMIN_RATE_LIMIT_<ACTION>_PER_HOUR`), reset on every use
- **Refund:** a 5xx answer from a handler that called
  `sharedmw.MarkRefundable` (it failed before any side effect) adds the
  token back (`t + 1`, capped at the limit; `ts` unchanged). A missing hash
  is left missing.
- **Written and read by:** `sharedmw.ActorLimiter` (Lua token bucket), in
  user-service (`ban`, `unban`, `role_change`, `broadcast`), game-server
  (`force_close`) and chat-service (`message_hide`). user-service also
  keeps the player feedback budget here (`feedback`, 5 per hour per player,
  not configurable), on the same bucket and script.
- **Purpose:** Per-admin budget for moderation actions, and each player's
  feedback budget; see "Rate Limiting" in `docs/security.md`.
- **Example:** `rl:admin:ban:8026de9e-1a40-4396-ab00-0a8dca6e130d` →
  `{t: "29", ts: "1767100000000"}`

---

### `rl:player:{action}:{player_id}`
- **Type:** HASH, `t` = tokens left (float), `ts` = last refill (Unix ms),
  the same token bucket as `rl:admin:`
- **TTL:** the action's window (`sharedmw.DefaultPlayerRateLimits`: 1 min,
  10 min or 1h), reset on every use
- **Written and read by:** `sharedmw.ActorLimiter` with a player-scoped
  limit (`sharedmw.PlayerRateLimit`), keyed by the authenticated caller:
  user-service (`friend_request`, `friendship`, `block`, `mute`, `profile`,
  `settings`, `report`), chat-service (`room_message`, `dm`, `dm_read`,
  `report`, `gif_search`), game-server (`room_create`, `room`, `room_settings`,
  `session`, `move`, `reaction`), match-service (`queue`, `match_response`),
  notification-service (`notification`). `report` is shared by user-service
  and chat-service, so one budget covers every report.
- **Purpose:** Per-player budget for write endpoints; see "Rate Limiting"
  in `docs/security.md`.
- **Example:** `rl:player:friend_request:8026de9e-1a40-4396-ab00-0a8dca6e130d`
  -> `{t: "19", ts: "1767100000000"}`

---

### `idem:{service}:{caller_id}:{key_hash}`
- **Type:** STRING, JSON: `state` (`pending` | `done`), `hash` (SHA-256 of
  method, path and body of the first request), `token` while pending (the
  request holding the key), and once done `status`,
  `content_type`, `body` (the response, at most 64 KB)
- **TTL:** 60s while the first request runs (a replica that dies mid-request
  frees the key), then `sharedmw.IdempotencyTTL` (24h) once a 2xx response is
  stored. A non-2xx answer, a panic or a larger body deletes the key, so a
  retry runs the handler again.
- **Key:** `{key_hash}` is the SHA-256 of the client's `Idempotency-Key`
  header, so header text never becomes part of a key; `{caller_id}` is the
  player from the JWT context, so keys are scoped to their caller.
  Built by `sharedmw.IdempotencyRecordKey`.
- **Written and read by:** `sharedmw.Idempotency` (`SET NX EX` and `GET` to
  claim; a Lua script, `EVALSHA`/`EVAL` running `GET`, `SET PX` or `DEL`, to
  store or free the record only while the request's own pending marker is
  still there) on the write routes that take an `Idempotency-Key`:
  game-server (`POST /api/v1/rooms`, `POST /api/v1/rooms/join`,
  `POST /api/v1/sessions/{id}/move`), user-service
  (`POST /api/v1/players/{id}/friends/{targetId}`) and chat-service
  (`POST /api/v1/players/{id}/dm`).
- **Purpose:** A retried write with the same key, caller and request replays
  the stored response (`Idempotent-Replayed: true`) instead of applying the
  write twice; the same key with another request answers 422
  `idempotency_key_reused`, and a retry while the first request runs 409
  `idempotency_key_in_progress`. When Valkey is unavailable the write runs
  without the check.
- **Example:** `idem:game-server:8026de9e-1a40-4396-ab00-0a8dca6e130d:3f1c...`
  → `{"state":"done","hash":"9b2e...","status":201,"content_type":"application/json","body":"eyJpZCI6..."}`

---

### `gif:budget`
- **Type:** ZSET, one member per GIPHY call (`{unix_ms}-{uuid}`), score =
  call time (Unix ms)
- **TTL:** 1h, reset on every call
- **Written and read by:** chat-service `gif.Service` (one Lua script:
  `ZREMRANGEBYSCORE`, `ZCARD`, `ZADD`, `ZRANGE`, `PEXPIRE`) before each
  uncached GIF search or trending call
- **Purpose:** App-wide budget for the GIPHY key, shared by every player and
  replica: a sliding window that lets at most `GIPHY_HOURLY_BUDGET` (90)
  calls into any hour, under GIPHY's beta cap of 100 per hour. A refused
  call answers 429 `gif_search_busy` with `Retry-After` (when the oldest
  call leaves the window). Without Valkey the search refuses (503): the
  budget cannot be proven.
- **Example:** `gif:budget` → `{"1767100000000-4f6e...": 1767100000000}`

---

### `gif:search:{rating}:{lang}:{offset}:{query_hash}` and `gif:trending:{rating}:{offset}`
- **Type:** STRING, JSON results page (`items`, `next_offset`), the body of
  `GET /api/v1/dm/gifs`
- **TTL:** `GIPHY_CACHE_TTL_SECONDS` (default 3600); 0 turns the cache off
- **Key:** `{rating}` is always `pg`; `{lang}` is `en`, `es` or `any`;
  `{offset}` a multiple of 24 up to 96; `{query_hash}` the first 16 bytes
  (hex) of the SHA-256 of the normalized query (lowercased, trimmed,
  whitespace collapsed, at most 50 characters), so player input never
  becomes part of a key.
- **Written and read by:** chat-service `gif.Service.Search` (`GET`, then
  `SET` with TTL after a GIPHY call)
- **Purpose:** Equal searches by any player reuse one GIPHY call, so the
  hourly budget lasts. GIPHY's guidelines discourage caching API responses:
  see "GIF search" in `docs/security.md`.
- **Example:** `gif:search:pg:en:0:3f1c...` → `{"items":[{"id":"abc123",...}],"next_offset":24}`

---

### `gif:item:{gif_id}`
- **Type:** STRING, JSON GIF (`id`, `title`, `url`, `still_url`, `width`,
  `height`)
- **TTL:** cache TTL + 24h
- **Written and read by:** chat-service `gif.Service`: `SET` for each GIF in
  a page fetched from GIPHY, `GET` when a message is sent with `gif_id`
- **Purpose:** A message can only carry a GIF the search served (rated PG
  at most, media on GIPHY's CDN), and stores the server's copy of its URLs,
  never URLs from the client. An unknown or expired id answers 400.
- **Example:** `gif:item:abc123` → `{"id":"abc123","title":"Dance","url":"https://media1.giphy.com/media/.../200w.webp?...",...}`

---

### `session:revoked:{sid}`
- **Type:** STRING
- **Value:** `"1"`
- **TTL:** `middleware.RevokedSessionTTL` (17 min): the access token lifetime
  (15 min) plus a margin for a token signed while the revocation committed and
  for clock skew between Valkey and the services. A revoked family mints no new
  access token, so after that every token carrying the `sid` has expired.
- **Set by:** `middleware.RedisDenylist.Revoke()` whenever a refresh token
  family is revoked: auth-service on logout, on refresh token reuse and on
  `player.banned` (every family of the player); user-service on a role change
  (every family of the target).
- **Read by:** `middleware.Require` (`EXISTS`) on every authenticated request
  in every service, and so on every WebSocket handshake. A hit answers 401
  `{"error":"session_revoked"}`. A Redis error answers 503
  `{"error":"session_check_unavailable"}` (fail closed).
- **Purpose:** Immediate revocation. Without it an access token keeps working
  until it expires even after its family was revoked in `player_sessions`.
- **Example:** `session:revoked:2f0c6c8e-5d0a-4a43-9e57-0b1f8f7f5b11`

---

## ACL users

One Redis ACL user per service (bot-runner gets its own), limited to the
keys, channels and commands that service's code uses, plus `claude-mcp`, the
read-only user of the Redis MCP server that Claude Code runs against the
local stack (`.mcp.json`). `claude-mcp` is local only: the cluster does not
create it. Each line below is a
ready-to-use `ACL SETUSER` command (Redis 7.2 or later, or any Valkey, which
forked from Redis 7.2: selectors need 7.0 and `CLIENT SETINFO` 7.2; the stack
runs Valkey 9);
replace `$PASSWORD` with the user's secret. For an ACL file, drop the
leading `ACL SETUSER` and write `user` instead.

How to read a line:

- `reset` starts from nothing: no password, no keys, no channels, no
  commands. `on` enables the user.
- Root permissions (outside parentheses) hold the keyless commands and the
  Pub/Sub channels (`&pattern`) the service publishes to.
- Each selector `( ... )` pairs key patterns (`~pattern`, or `%R~pattern`
  for read-only) with the only commands allowed on them. A command runs if
  the root or one selector allows the command together with all its keys and
  channels, so a service that consumes a stream cannot `XADD` to it, and a
  service that only reads the session denylist cannot write it. Commands
  inside Lua scripts are checked the same way.
- Subscribe-only channels sit in their own selector (`(&channel
  +subscribe)`), so subscribing to a channel never grants publishing to it.

`shared/testutil/redisacl_test.go` and the `redis_acl_test.go` tests in
every service module (game-server for the server and bot-runner) apply
these exact lines to the Valkey 9 server the stack runs (the testcontainers
image is the one in `docker-compose.yml`), run each service's Redis code
paths as its user (the shared code in `shared/testutil`, the service's own
code in its module) and fail on any entry in the server's ACL log, then check a set of
operations each user must be refused. The test server runs with the default
user disabled, as the stack does, so a connection built without the user
name (Asynq's, in particular) fails there too. Change a line and its test
together.

How services connect. Each service reads its user and password from
`REDIS_URL` (`redis://<user>:<password>@host:6379`). The go-redis client
takes both from the URL; Asynq opens its own connections, so every service
builds its `asynq.RedisClientOpt` with `asynqx.RedisOpt(rdb.Options())`,
which carries the user name. Without it Asynq would log in with the
password alone, as the `default` user.

Compose. `infra/redis/users.acl` holds these lines with `user` in place of
`ACL SETUSER`, plus `user default reset` (the default user is off) and an
`admin` user with every permission for operators (the container
healthcheck, `valkey-cli --user admin`); no service connects as admin. `infra/redis/start.sh` fills in each user's password from
`REDIS_PASSWORD_<USER>` (`REDIS_PASSWORD` for admin) and starts the server
with the result as its `aclfile`; each compose service gets the matching
`REDIS_URL`. `shared/testutil/compose_acl_test.go` fails if the file and the
lines below differ, or if a compose service connects as anyone but its own
user. The E2E workflow fails if the server's ACL log has any entry after the
Playwright run. The cluster does not use these users yet: switching it over
is tracked in recess-deploy (phase 7 of the platform rebuild).

```text
ACL SETUSER auth-service reset on >$PASSWORD +ping +client|setinfo &player.session.revoked +publish (~session:revoked:* +exists +set) (~player.banned +xgroup|create +xreadgroup +xautoclaim +xack +xpending +xinfo|groups) (~player.banned.dlq +xadd +xlen +xrange +xrevrange +xdel)
ACL SETUSER chat-service reset on >$PASSWORD +ping +client|setinfo &ws:room:* &ws:player:* +publish (%R~session:revoked:* +exists) (~rl:admin:message_hide:* ~rl:player:room_message:* ~rl:player:dm:* ~rl:player:dm_read:* ~rl:player:report:* ~rl:player:gif_search:* +evalsha +eval +hmget +hget +hset +pexpire) (~idem:chat-service:* +set +get +del +evalsha +eval) (~gif:* +get +set +evalsha +eval +zremrangebyscore +zcard +zadd +zrange +pexpire) (~asynq:queues ~asynq:{user}:t:* ~asynq:{user}:pending +sadd +evalsha +eval +exists +hset +lpush)
ACL SETUSER game-server reset on >$PASSWORD +ping +client|setinfo &ws:room:* &ws:player:* +publish +unsubscribe (&asynq:cancel +subscribe) (%R~session:revoked:* +exists) (%R~presence:online +zcount) (~rl:ip:* ~rl:caller:* +evalsha +eval +zremrangebyscore +zcard +zadd +pexpire) (~rl:admin:force_close:* ~rl:player:room_create:* ~rl:player:room:* ~rl:player:room_settings:* ~rl:player:session:* ~rl:player:move:* ~rl:player:reaction:* +evalsha +eval +hmget +hget +hset +pexpire) (~idem:game-server:* +set +get +del +evalsha +eval) (~events:session:* +xadd +xrange +del +exists) (~game.session.finished +xadd) (~asynq:queues ~asynq:{user}:t:* ~asynq:{user}:pending +sadd +evalsha +eval +exists +hset +lpush) (~asynq:queues ~asynq:servers ~asynq:servers:* ~asynq:workers ~asynq:workers:* ~asynq:{game}:* +evalsha +eval +exists +del +get +set +setex +incr +expire +expireat +hset +hget +hmget +hdel +hvals +lpush +rpush +rpoplpush +lrem +lrange +llen +sadd +srem +sismember +smembers +zadd +zrem +zscore +zcard +zrange +zrangebyscore +zrevrange +zremrangebyscore +zremrangebyrank +memory|usage)
ACL SETUSER bot-runner reset on >$PASSWORD +ping +client|setinfo +unsubscribe (&asynq:cancel +subscribe) (~bot:known ~bot:available +sadd +srem +sismember) (%R~queue:ranked +zscore) (%R~asynq:queues ~asynq:servers ~asynq:servers:* ~asynq:workers ~asynq:workers:* ~asynq:{bot-activate:*}:* +evalsha +eval +exists +del +get +set +setex +incr +expire +expireat +hset +hget +hmget +hdel +hvals +lpush +rpush +rpoplpush +lrem +lrange +llen +sadd +srem +sismember +smembers +zadd +zrem +zscore +zcard +zrange +zrangebyscore +zrevrange +zremrangebyscore +zremrangebyrank +memory|usage)
ACL SETUSER match-service reset on >$PASSWORD +ping +client|setinfo +multi +exec &ws:player:* +publish +unsubscribe (&asynq:cancel +subscribe) (%R~session:revoked:* +exists) (~queue:* +evalsha +eval +exists +get +set +del +ttl +expire +mget +hget +hgetall +hset +lpush +rpush +ltrim +lrange +zadd +zrem +zscore +zrange) (~bot:known ~bot:available +sadd +srem +sismember +smembers) (~dedup:match-service:* +exists +set) (~rl:player:queue:* ~rl:player:match_response:* +evalsha +eval +hmget +hget +hset +pexpire) (~player.banned ~game.session.finished +xgroup|create +xreadgroup +xautoclaim +xack +xpending +xinfo|groups) (~player.banned.dlq ~game.session.finished.dlq +xadd +xlen +xrange +xrevrange +xdel) (~asynq:queues ~asynq:{bot-activate:*}:t:* ~asynq:{bot-activate:*}:pending +sadd +evalsha +eval +exists +hset +lpush) (~asynq:queues ~asynq:servers ~asynq:servers:* ~asynq:workers ~asynq:workers:* ~asynq:{match}:* +evalsha +eval +exists +del +get +set +setex +incr +expire +expireat +hset +hget +hmget +hdel +hvals +lpush +rpush +rpoplpush +lrem +lrange +llen +sadd +srem +sismember +smembers +zadd +zrem +zscore +zcard +zrange +zrangebyscore +zrevrange +zremrangebyscore +zremrangebyrank +memory|usage)
ACL SETUSER notification-service reset on >$PASSWORD +ping +client|setinfo &ws:player:* +publish +unsubscribe (&asynq:cancel +subscribe) (%R~session:revoked:* +exists) (~rl:player:notification:* +evalsha +eval +hmget +hget +hset +pexpire) (~player.banned +xgroup|create +xreadgroup +xautoclaim +xack +xpending +xinfo|groups) (~player.banned.dlq +xadd +xlen +xrange +xrevrange +xdel) (%R~asynq:queues ~asynq:servers ~asynq:servers:* ~asynq:workers ~asynq:workers:* ~asynq:{notification}:* +evalsha +eval +exists +del +get +set +setex +incr +expire +expireat +hset +hget +hmget +hdel +hvals +lpush +rpush +rpoplpush +lrem +lrange +llen +sadd +srem +sismember +smembers +zadd +zrem +zscore +zcard +zrange +zrangebyscore +zrevrange +zremrangebyscore +zremrangebyrank +memory|usage)
ACL SETUSER rating-service reset on >$PASSWORD +ping +client|setinfo (%R~session:revoked:* +exists) (~game.session.finished +xgroup|create +xreadgroup +xautoclaim +xack +xpending +xinfo|groups) (~game.session.finished.dlq +xadd +xlen +xrange +xrevrange +xdel)
ACL SETUSER user-service reset on >$PASSWORD +ping +client|setinfo &player.unbanned &player.session.revoked &admin.broadcast.sent +publish +unsubscribe (&asynq:cancel +subscribe) (~session:revoked:* +exists +set) (~rl:admin:ban:* ~rl:admin:unban:* ~rl:admin:role_change:* ~rl:admin:broadcast:* ~rl:admin:dead_letter:* ~rl:admin:report_review:* ~rl:admin:allowed_email:* ~rl:admin:feedback_review:* ~rl:admin:feedback:* ~rl:player:friend_request:* ~rl:player:friendship:* ~rl:player:block:* ~rl:player:mute:* ~rl:player:profile:* ~rl:player:settings:* ~rl:player:report:* +evalsha +eval +hmget +hget +hset +pexpire) (~idem:user-service:* +set +get +del +evalsha +eval) (~player.banned +xadd) (~game.session.finished +xgroup|create +xreadgroup +xautoclaim +xack +xpending +xinfo|groups) (~game.session.finished.dlq +xadd +xlen +xrange +xrevrange +xdel) (~asynq:queues ~asynq:{notification}:t:* ~asynq:{notification}:pending +sadd +evalsha +eval +exists +hset +lpush) (~asynq:queues ~asynq:servers ~asynq:servers:* ~asynq:workers ~asynq:workers:* ~asynq:{user}:* +evalsha +eval +exists +del +get +set +setex +incr +expire +expireat +hset +hget +hmget +hdel +hvals +lpush +rpush +rpoplpush +lrem +lrange +llen +sadd +srem +sismember +smembers +zadd +zrem +zscore +zcard +zrange +zrangebyscore +zrevrange +zremrangebyscore +zremrangebyrank +memory|usage)
ACL SETUSER ws-gateway reset on >$PASSWORD +ping +client|setinfo &ws:room:* &ws:player:* +publish +subscribe +unsubscribe (&player.session.revoked &admin.broadcast.sent +subscribe) (%R~session:revoked:* +exists) (~presence:* +set +del +exists +mget +pexpire +zadd +zrem +zrange +zremrangebyscore +evalsha +eval)
ACL SETUSER claude-mcp reset on >$PASSWORD +@read +@connection -@dangerous +keys %R~*
```

### Why each permission is there

Every user:

- `+ping`: the connection check at startup and the health endpoints.
- `+client|setinfo`: go-redis names the library on each new connection
  (`CLIENT SETINFO`). It ignores a refusal, but the refusal fills the ACL
  log, which is what alerts on a wrong line. go-redis v9.24 also sends
  `CLIENT MAINT_NOTIFICATIONS` on RESP3 connections; Valkey 9 (like Redis
  7) rejects it as an unknown subcommand before the ACL check, so it needs no
  grant today. A server that implements it (Redis 8) would log a refusal per
  connection:
  grant `+client|maint_notifications` or disable the feature in
  `shared/redis` then.
- `(%R~session:revoked:* +exists)`: `middleware.Require` checks the session
  denylist on every authenticated request (bot-runner has no HTTP API and
  skips it). auth-service and user-service also revoke, so they get
  `(~session:revoked:* +exists +set)`.
- Stream consumers: `XGROUP CREATE ... MKSTREAM`, `XREADGROUP`,
  `XAUTOCLAIM`, `XACK`, `XPENDING` and `XINFO GROUPS` on the stream, and
  `XADD` and `XLEN` on its `.dlq` only (`shared/streams`). Stream producers
  get `XADD` on their stream only.

Per service:

| User | Keys and channels | Why |
|---|---|---|
| auth-service | `player.banned` (group `auth-service`); publish `player.session.revoked` | Revokes every family of a banned player, then tells ws-gateway to close their sockets |
| chat-service | `rl:admin:message_hide:*`, `rl:player:{room_message,dm,dm_read,report,gif_search}:*`, `idem:chat-service:*`, `gif:*`; publish `ws:room:*`, `ws:player:*`; add tasks to queue `user` | Admin and player rate limits (Lua token bucket: `HMGET`, `HSET`, `PEXPIRE`, `HGET`), idempotency records (`SET`, `GET`, `DEL`, a Lua script), the GIF search budget (a Lua script: `ZREMRANGEBYSCORE`, `ZCARD`, `ZADD`, `ZRANGE`, `PEXPIRE`) and cache (`GET`, `SET` with TTL), chat events to rooms and players, `audit:record` from the task outbox |
| game-server | `rl:ip:*`, `rl:caller:*`, `rl:admin:force_close:*`, `rl:player:{room_create,room,room_settings,session,move,reaction}:*`, `idem:game-server:*`, `events:session:*`, `game.session.finished` (produce); read `presence:online`; publish `ws:room:*`, `ws:player:*`; queue `game`; add tasks to queue `user` | Global sliding windows (`rl:ip:{ip}`, `rl:caller:{player_id}`; a Lua script: `ZREMRANGEBYSCORE`, `ZCARD`, `ZADD`, `PEXPIRE`), its admin bucket and player buckets (Lua token bucket), idempotency records (`SET`, `GET`, `DEL`, a Lua script), the live session event log (`XADD`, `XRANGE`, `EXISTS`, `DEL`), game events, turn and ready timers, `audit:record`, the admin online count (`ZCOUNT`) |
| bot-runner | `bot:known`, `bot:available`; read `queue:ranked`; queues `bot-activate:*` | Registration and availability (`SADD`, `SREM`, `SISMEMBER`), the stale-activation check (`ZSCORE`), its activation server and the reconciler's queue inspection |
| match-service | `queue:*`, `bot:known`, `bot:available`, `dedup:match-service:*`, `rl:player:{queue,match_response}:*`; `player.banned` and `game.session.finished` (group `match-service`); publish `ws:player:*`; queue `match`; add tasks to queues `bot-activate:*`; `MULTI`/`EXEC` | Matchmaking state and its Lua scripts, backfill bot selection, the `player.banned` dedupe, queue events to players, the expiry task, bot activations, the player queue and match response rate limits; `MULTI`/`EXEC` for the time-to-match samples (`TxPipeline`) |
| notification-service | `rl:player:notification:*`; `player.banned` (group `notification-service`); publish `ws:player:*`; queue `notification` (read `asynq:queues`) | Player rate limit, ban notifications, real-time delivery, the notification task server and its queue metrics |
| rating-service | `game.session.finished` (group `rating-service`) | Rating updates |
| user-service | `rl:admin:{ban,unban,role_change,broadcast,report_review,allowed_email,feedback_review,feedback}:*`, `rl:player:{friend_request,friendship,block,mute,profile,settings,report}:*`, `idem:user-service:*`, `player.banned` (produce), `game.session.finished` (group `user-service`); publish `player.unbanned`, `player.session.revoked`, `admin.broadcast.sent`; queue `user`; add tasks to queue `notification` | Idempotency records (`SET`, `GET`, `DEL`, a Lua script), admin and player rate limits, bans, achievements, the role-change revocation and broadcasts, `audit:record` processing, friendship and achievement notifications |
| ws-gateway | `presence:*` (including `presence:online`); publish and subscribe `ws:room:*`, `ws:player:*`; subscribe `player.session.revoked`, `admin.broadcast.sent` | Presence (`SET` with TTL, `DEL`, `EXISTS`, `MGET`), the online set (`ZADD`, `ZREM`, `ZREMRANGEBYSCORE`) and the sockets per player (`ZADD`, `PEXPIRE`, the `Leave` Lua script: `EVAL`/`EVALSHA` with `ZREM`, `ZREMRANGEBYSCORE`, `ZRANGE`, `DEL`), the WebSocket hub, the service consumer |
| claude-mcp | read every key (`%R~*`); no channels | The Redis MCP server in `.mcp.json`, for debugging the local stack: the read commands (`+@read`) and the connection ones (`+@connection`, for `HELLO`, `CLIENT SETINFO`, `SELECT`), minus every `@dangerous` command (`INFO`, `CLIENT LIST`, `CONFIG`, `DEBUG`, ...) except `KEYS`, which the MCP server lists keys with. It can write nothing, publish nothing and run no script. Not a service: no code connects as it |

Asynq. A service that runs an Asynq server on a queue gets the keys of that
queue (`asynq:{<queue>}:*`), the server heartbeat keys (`asynq:servers*`,
`asynq:workers*`), `asynq:queues` (read-only for services that never
enqueue), and `(&asynq:cancel +subscribe)` plus `+unsubscribe`. Its command
list is every command Asynq v0.26.0 issues from `internal/rdb` (directly or
from its Lua scripts), minus the cluster commands, `INFO`, `PUBLISH` (task
cancellation) and `SETNX` (queue pause), which no service calls. Which
script runs depends on the task's state (retry, archive, lease recovery,
janitor, `DeleteTask` on a scheduled or completed task), so trimming it to
the paths one test run happens to hit would break a rare path later. The
list is scoped to the Asynq keys of that selector only. A service that only
adds tasks to another service's queue gets `SADD asynq:queues` plus, through
the enqueue script, `EXISTS`, `HSET` and `LPUSH` on `asynq:{<queue>}:t:*`
and `asynq:{<queue>}:pending`, and nothing else on that queue. Re-check the
list when the Asynq version changes.

### Limits of these users

- All bot-runner instances share one user, so any bot can read or take
  another bot's activation queue (`asynq:{bot-activate:*}:*`).
- Shared Asynq keys cannot be split per service: any Asynq server can
  rewrite another server's heartbeat entry, and every producer can add
  queue names to `asynq:queues`.
- ACL does not restrict consumer groups: a stream consumer can read or ack
  another group's entries on the same stream.
