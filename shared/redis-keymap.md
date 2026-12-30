# Recess — Redis Key Map

Complete inventory of all Redis keys, structures, TTLs, and ownership.
Derived from source code audit (queue.go, backfill.go, turn_timer.go, presence.go,
hub.go, hub_player.go, events/events.go, ratelimit/script_runner.go).

---

## Namespace summary

| Namespace         | Structure     | TTL          | Owner domain     |
|-------------------|---------------|--------------|------------------|
| `presence:`       | STRING        | 30s (sliding)| presence         |
| `timer:session:`  | STRING        | = turn limit | runtime          |
| `timer:ready:`    | STRING        | 60s          | runtime          |
| `events:session:` | STREAM        | none (manual)| events           |
| `game.session.finished`, `player.banned` | STREAM | MAXLEN ~10000 | shared/streams |
| `{stream}.dlq`    | STREAM        | MAXLEN ~10000| shared/streams (see contracts.md, "Queue and DLQ visibility") |
| `queue:ranked`    | ZSET          | none         | queue            |
| `queue:meta:`     | HASH          | 10m (max wait) | queue          |
| `queue:pending:`  | HASH          | 30s          | queue            |
| `queue:shadow:`   | HASH          | 10m          | queue            |
| `queue:player_match:` | STRING    | 60s          | queue            |
| `queue:in_session:` | STRING      | 2h (safety)  | queue            |
| `queue:declines:` | LIST          | 1h           | queue            |
| `queue:ban:`      | STRING        | ban duration | queue            |
| `queue:banned:`   | STRING        | min(ban, 15m)| queue            |
| `queue:lock`      | STRING        | 4s           | queue            |
| `queue:backfill:` | STRING       | 2m           | bot backfill     |
| `queue:ttm:`      | LIST          | 24h (sliding)| queue            |
| `bot:known`       | SET           | none         | bot backfill     |
| `bot:available`   | SET           | none         | bot backfill     |
| `ws:room:`        | PUB/SUB chan  | ephemeral    | ws hub           |
| `ws:player:`      | PUB/SUB chan  | ephemeral    | ws hub           |
| `rl:`             | ZSET          | sliding      | ratelimit        |
| `rl:auth:`        | ZSET          | sliding      | ratelimit        |
| `rl:move:`        | ZSET          | sliding      | ratelimit        |
| `session:revoked:` | STRING       | 17m (access token TTL + 2m) | auth, user (writers); shared/middleware (reader) |
| `rl:admin:`       | HASH          | the action's window (1h) | shared/middleware (user, game, chat) |

---

## Keys in detail

### `presence:{player_id}`
- **Type:** STRING
- **Value:** `"1"`
- **TTL:** 30s, refreshed on every WebSocket ping/pong cycle
- **Set by:** `presence.Store.Set()` on WS connect and each pong
- **Deleted by:** `presence.Store.Delete()` on WS disconnect
- **Read by:** `presence.Store.IsOnline()`, `presence.Store.ListOnline()`
- **Purpose:** Lightweight online indicator. Expires naturally if the server
  crashes mid-session without sending a disconnect event. The key is set
  whatever the player's "show online status" setting: ws-gateway applies the
  setting when it exposes presence (`docs/security.md`, "Presence
  privacy"), so never answer "is X online" from this key directly.
- **Example:** `presence:8026de9e-1a40-4396-ab00-0a8dca6e130d` → `"1"`

---

### `timer:session:{session_id}:{move_count}`
- **Type:** Asynq task ID (stored by Asynq under `asynq:{game}:t:<task_id>`)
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
- **Type:** STRING
- **Value:** `"{session_id}"`
- **TTL:** 60s (ready handshake timeout)
- **Set by:** `TurnTimer.ScheduleReady()` when session enters ready-wait state
- **Deleted by:** `TurnTimer.CancelReady()` when all players send `player_ready`
- **Purpose:** If not all players confirm asset load within 60s, the game
  starts anyway (bots/slow clients don't block the room indefinitely).
- **Example:** `timer:ready:a93fd47b-7d68-4df7-bbc1-ca2a2e757388`

---

### `events:session:{session_id}`
- **Type:** STREAM
- **TTL:** None — deleted manually after bulk-flush to Postgres
- **Appended by:** `events.Store.Append()` → `XADD events:session:{id} * ...`
- **Read by:** `events.Store.Flush()` → bulk-inserts to `session_events` table
- **Deleted by:** `events.Store.Flush()` after successful Postgres insert
- **Fields per entry:**
  ```
  event_type   string    e.g. "move_made", "turn_timeout", "game_finished"
  player_id    string    UUID or empty string for system events
  payload      string    JSON-encoded event payload
  occurred_at  string    RFC3339 timestamp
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
  script, the eviction of an expired entry, and the `player.banned` consumer
- **Read by:** `proposeMatches()` → `ZRANGE ... WITHSCORES` snapshot fed to the
  in-memory matchmaker; `BackfillScan()`
- **Purpose:** Matchmaking pool ordered by MMR.
- **Note:** A player's position can be checked with `ZRANK queue:ranked {player_id}`.

---

### `queue:meta:{player_id}`
- **Type:** HASH
- **TTL:** 10 minutes (`QueueMetaTTL`), set at enqueue and not refreshed. It
  is the maximum wait: the next tick after it expires removes the
  `queue:ranked` entry and sends `queue_left` with reason `queue_timeout`.
  This bounds entries left by players who closed the app without leaving.
- **Fields:**
  ```
  joined_at   string    RFC3339, used to widen the MMR window over time
  mmr         string    float as string, snapshot at enqueue time
  ```
- **Set by:** `Enqueue()` and re-queues, in the same script as the `ZADD`.
  A re-queue keeps the original `joined_at`.
- **Deleted by:** `Dequeue()` and the proposal script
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
  to cancel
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
- **Read by:** `queue.Service.BackfillScan` — anything in `queue:ranked` that
  is NOT in `bot:known` is treated as a human.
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
- **Deleted by:**
  - `BackfillScan` (SREM when the bot is activated — doubles as an atomic claim)
  - bot-runner on graceful shutdown
- **Read by:** `BackfillScan` — candidate pool for closest-MMR pick.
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

Bot activations are Asynq tasks (`bot:activate:<botID>` on the per-bot
queue `bot-activate:<botID>`), not a Redis key or channel owned by this map;
see `shared/contracts.md`.

---

## `ws:room:{room_id}` (Pub/Sub channel)
- **Type:** PUB/SUB channel (no persistence, no TTL)
- **Published by:** `hub.Broadcast()`, `hub.BroadcastToRoom()`
- **Subscribed by:** Hub goroutine per room on first WS client connect
- **Purpose:** Fan-out of game events (moves, state changes, presence) to all
  WebSocket clients connected to a room, across multiple server instances.
- **Envelope:** `{"s": bool, "p": bool, "d": <event>, "t": <trace>}`. `s`
  delivers to spectators only, `p` to participants only (presence of a
  player who hides their online status), neither to everyone.
- **Unsubscribed:** When the last WS client in the room disconnects.

---

### `ws:player:{player_id}` (Pub/Sub channel)
- **Type:** PUB/SUB channel (no persistence, no TTL)
- **Published by:** `hub.SendToPlayer()`, `hub_player.go`
- **Subscribed by:** Hub goroutine per player on WS connect
- **Purpose:** Direct messages to a specific player's WebSocket connection
  (notifications, match found alerts, DM pings) across server instances.

---

### `rl:{ip}` / `rl:auth:{ip}` / `rl:move:{ip}`
- **Type:** ZSET (sliding window log)
- **TTL:** Window duration (`PEXPIRE` set on each request)
- **Script:** Lua atomic sliding window — removes old entries, counts current,
  rejects if over limit, adds new entry.
- **Namespaces:**
  - `rl:{ip}` — global per-IP rate limit
  - `rl:auth:{ip}`: reserved for a stricter limit on auth endpoints; not
    implemented (auth-service relies on the Traefik rate limit)
  - `rl:move:{ip}` — per-IP limit on game move submissions
- **Headers set on response:** `X-RateLimit-Limit`, `X-RateLimit-Remaining`,
  `X-RateLimit-Reset`

---

### `rl:admin:{action}:{actor_id}`
- **Type:** HASH, `t` = tokens left (float), `ts` = last refill (Unix ms)
- **TTL:** the action's window (1h by default), reset on every use
- **Refund:** a 5xx answer from a handler that called
  `sharedmw.MarkRefundable` (it failed before any side effect) adds the
  token back (`t + 1`, capped at the limit; `ts` unchanged). A missing hash
  is left missing.
- **Written and read by:** `sharedmw.ActorLimiter` (Lua token bucket), in
  user-service (`ban`, `unban`, `role_change`, `broadcast`), game-server
  (`force_close`) and chat-service (`message_hide`)
- **Purpose:** Per-admin budget for moderation actions; see "Rate Limiting"
  in `docs/security.md`.
- **Example:** `rl:admin:ban:8026de9e-1a40-4396-ab00-0a8dca6e130d` →
  `{t: "29", ts: "1767100000000"}`

---

### `session:revoked:{sid}`
- **Type:** STRING
- **Value:** `"1"`
- **TTL:** `middleware.RevokedSessionTTL` (17 min): the access token lifetime
  (15 min) plus a margin for a token signed while the revocation committed and
  for clock skew between Redis and the services. A revoked family mints no new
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

## Keys to add for new features

These keys don't exist yet but will be needed as you implement the new
schema domains.

### `queue:tournament:{tournament_id}` — future
- **Type:** ZSET or LIST depending on tournament format
- **Purpose:** Tournament bracket queue, separate from ranked queue.

### `leaderboard:{game_id}` — future
- **Type:** ZSET
- **Value:** member = `{player_id}`, score = `display_rating`
- **TTL:** None, updated on each ranked game end
- **Purpose:** `ZREVRANGE leaderboard:tictactoe 0 9` for instant top-10.
  Currently the leaderboard reads from Postgres `ratings` table directly.
  Fine for now, but a Redis mirror is the standard approach at scale.

### `unread:dm:{player_id}` — future (optional)
- **Type:** STRING (counter) or HASH (per-sender counts)
- **Purpose:** Fast unread DM badge count without a Postgres COUNT query
  on every page load. Currently served from DB.

---

## Keyspace notifications requirement

Turn timers rely on Redis keyspace notifications for expiry events.
Ensure this is enabled in your Redis config or Docker Compose:

```yaml
redis:
  image: redis:7-alpine
  command: redis-server --notify-keyspace-events Ex
```

`E` = keyevent events, `x` = expired events.
Without this, `timer:session:*` and `timer:ready:*` keys expire silently
and turn timeouts never fire.

---

## Stateless assessment summary

| Component          | Stateless? | Notes                                        |
|--------------------|------------|----------------------------------------------|
| HTTP handlers      | ✓ Yes      | JWT auth, no in-memory state                 |
| WebSocket hub      | ✓ Yes      | Redis Pub/Sub fan-out, multi-instance safe   |
| Presence           | ✓ Yes      | Redis with sliding TTL                       |
| Rate limiter       | ✓ Yes      | Redis sliding window with Lua                |
| Matchmaking queue  | ✓ Yes      | Distributed lock via SetNX                   |
| Turn timer         | ✗ Partial  | Goroutine lives in-process — single instance |
| Ready timer        | ✗ Partial  | Same as turn timer                           |

**Verdict:** Safe for single-instance deployment (current setup). To scale
horizontally, the timer goroutines need to move to a dedicated worker or
use a distributed job queue (e.g. Asynq with Redis backend).
