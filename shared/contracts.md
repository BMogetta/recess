# Recess — Service Contracts

Complete map of inter-service communication: what's gRPC, what's async,
and what stays internal to each service.

---

## Communication model

```
Frontend  <---- REST/JSON ---->  Traefik  ---->  every service's HTTP port

gRPC (caller -> server)
  match-service         -> rating-service :9085   (RatingService)
  match-service         -> game-server    :9080   (LobbyService, GameService)
  ws-gateway            -> game-server    :9080   (GameService)
  ws-gateway, chat-service, notification-service,
  game-server, rating-service
                        -> user-service   :9082   (UserService)
  user-service          -> auth-service :9081, game-server :9180,
                           match-service :9087, notification-service :9086,
                           rating-service :9185   (DeadLetterService)

Async (Redis)
  Streams  game-server, user-service   -> rating, user, match, auth, notification
  Asynq    game-server, match-service, user-service, chat-service
                                       -> game-server, match-service, bot-runner,
                                          notification-service, user-service
  Pub/Sub  auth-service, user-service  -> ws-gateway (service consumer)
           game-server, ws-gateway, match-service, chat-service,
           notification-service        -> ws-gateway hub (ws:room:*, ws:player:*)
```

**Communication layers:**

1. **REST/JSON over HTTP** — frontend ↔ services via Traefik. Never between services.
2. **gRPC + Protobuf** — synchronous calls where the caller needs a response to continue.
3. **Async events** — three transports, picked per use case (see "Async event contracts" below):
   - **Redis Streams** — fan-out events (one publisher → multiple consuming services), each service uses its own consumer group, each event consumed once across the group's replicas.
   - **Asynq** — point-to-point tasks (one publisher → one consuming service), with built-in retry, scheduling, DLQ.
   - **Redis Pub/Sub** — fan-out where every consumer **replica** needs the message (per-connection WS hubs, ws-gateway service consumer); also legacy / unwired channels.

---

## Traefik routing

Rules are the `traefik.http.routers.*` labels in `docker-compose*.yml`;
`scripts/test-routing.sh` checks them.

| Priority | Path pattern | Service |
|----------|-------------|---------|
| 200 | `/otlp` | otel-collector (browser telemetry) |
| 150 | `/ws` | ws-gateway |
| 100 | `/auth` (except `/auth/bot-login`, internal only) | auth-service |
| 50 | `/api/v1/players/search`, `/api/v1/players/{id}/(profile\|friends\|block\|mute\|mutes\|achievements\|report\|feedback\|settings)`, `/api/v1/achievements/definitions` | user-service |
| 50 | `/api/v1/admin/(players\|allowed-emails\|bans\|reports\|feedback\|broadcast\|audit-logs)` | user-service |
| 50 | `/api/v1/rooms/...` paths containing `messages`, `/api/v1/players/{id}/dm`, `/api/v1/dm` | chat-service |
| 50 | `/api/v1/presence` | ws-gateway |
| 50 | `/api/v1/ratings/*`, `/api/v1/players/{id}/ratings/*` | rating-service |
| 50 | `/api/v1/players/{id}/notifications`, `/api/v1/notifications/*` | notification-service |
| 50 | `/api/v1/queue` | match-service |
| 10 | `/api` (catchall) | game-server (includes `/api/v1/players/{id}/friend-games`, named so it does not match the user-service `friends` rule) |
| 1 | `/` (catchall) | frontend |

Grafana and Unleash are routed by host (`GRAFANA_HOST`, `UNLEASH_HOST`), not
by path.

### Health probes (HTTP, every service)

Consumed by the orchestrator (Kubernetes `httpGet` probes in recess-deploy,
Docker Compose healthchecks), never routed through Traefik. Compose runs
`<binary> healthcheck` in exec form, which GETs `/healthz` on the service's
own `ADDR`/`HTTP_ADDR` and exits 0 on 200 (the images have no shell).

| Path | Meaning | Response |
|------|---------|----------|
| `GET /healthz` | Liveness: the process is up. Never checks dependencies. | 200 `ok` |
| `GET /readyz` | Readiness: every required dependency answered within 2s. | 200 `{"status":"ready"}` or 503 `{"status":"not_ready","failing":["<dependency>"]}` |

Dependency names in `failing` are `postgres`, `redis` and the gRPC peer's
service name (`user-service`, `rating-service`, `game-server`). Only GET is
served. Probe timeouts must exceed the 2s check budget. What each
service checks: `docs/architecture.md`, "Health and readiness probes".

The same checks run on every scrape of the service's `/metrics` and are
exported as gauges (`shared/health.Collector`; the names are a monitoring
contract, referenced by the `ServiceNotReady` alert):

| Metric | Type | Meaning |
|--------|------|---------|
| `recess_readiness_check{dependency}` | gauge | 1 when that check passes, 0 when it fails or times out; `dependency` as in `failing` (plus `draining` on ws-gateway) |
| `recess_ready` | gauge | 1 when every check passes (what `/readyz` answers with 200), 0 otherwise |

### Public profile and avatar (REST, user-service)

`GET /api/v1/players/{id}/profile` is readable by any signed-in player and returns `defs/player_profile.json`:
identity (`username`, `is_bot`, `bot_profile`), the profile fields
(`display_name`, `pronouns`, `bio`, `country`, `favorite_game`, `title`,
`banner_color`) and `avatar`. It never carries player settings. An unknown or
deleted player id answers 404 with `{"error": "not_found"}`.

- `avatar` is always present: the stored spec, or the default generated from
  the player id when none is stored (or the stored one no longer validates).
  The spec (`defs/avatar_spec.json`) is `{version: 1, style: "lorelei",
  options}` where every option is an enum, so no free-form string reaches the
  client's SVG renderer. Clients render it with DiceBear; it is never an image.
  The default is `avatar.Default` in `shared/avatar` and `defaultAvatarSpec` in
  the frontend; `shared/avatar/testdata/defaults.json` pins both.
- `PUT /api/v1/players/{id}/profile` (`upsert_profile.request.json`) replaces
  every editable field; an omitted field is cleared (free-text fields also
  clear when empty; the enum and title fields reject `""`, so omit them). Length limits are
  in the schema and in the `users.player_profiles` CHECKs. `display_name`,
  `pronouns` and `bio` refuse control characters, bidi controls and other
  invisible format characters (400); the zero-width joiner and non-joiner
  (emoji sequences, Persian and Indic text) and the tags of a flag sequence
  (U+1F3F4, tags, U+E007F) are allowed. `favorite_game` is
  `defs/game_id.json` (a game-server test keeps it equal to the registry),
  `banner_color` is `defs/banner_color.json` (theme token names), and `title`
  must name an achievement the caller has unlocked (tier 1 or more), else 422.
- `PUT /api/v1/players/{id}/profile/avatar` (`update_avatar.request.json`)
  stores a spec; anything outside the enums is a 400. Saving the spec equal
  to the player's generated default stores NULL.

Both writes require the caller to be `{id}` (403 otherwise). Default avatars
are generated on read, never stored: `users.player_profiles.avatar` holds
only avatars a player customised, NULL means "use the default", and creating
a profile row writes no avatar. Migration `021_generated_default_avatars`
cleared the defaults stored before.

### Avatars in player lists (REST)

Every list of players the frontend shows carries each player's avatar spec
(`defs/avatar_spec.json`), so showing a list costs no avatar request. The
frontend renders the spec a list item carries and only fetches a profile
where no list provides one (a profile page, the own header avatar).

| List | Endpoint | Field | Source |
|---|---|---|---|
| Friends, pending requests | `GET /api/v1/players/{id}/friends`, `.../friends/pending` (user-service) | `friend_avatar` (required) | own join |
| Admin players | `GET /api/v1/admin/players` (user-service) | `avatar` | own join |
| Room players and seats | `GET /api/v1/rooms/{id}`, `POST /api/v1/rooms`, `POST /api/v1/rooms/join`, `player_joined` WS payload (game-server) | `players[].avatar` | `GetAvatars` |
| Room chat history | `GET /api/v1/rooms/{id}/messages` (chat-service) | `items[].avatar` | `GetAvatars` |
| DM conversations | `GET /api/v1/players/{id}/dm/conversations` (chat-service) | `other_avatar` | `GetAvatars` |
| Leaderboard | `GET /api/v1/ratings/{game_id}/leaderboard` (rating-service) | `entries[].avatar` | `GetAvatars` |

user-service owns avatars. Lists it serves join its own table; lists other
services serve get the specs with one `user.v1.UserService.GetAvatars` call
per list and never read user-service tables. When that call fails (or takes
longer than `avatar.LookupTimeout`, 1 s) the list is served without the
field, and the frontend shows the default generated from the player id, the
same face user-service would have returned. The lobby's waiting-room list
(`GET /api/v1/rooms`) carries no avatars: it shows none. Live room chat
messages (`chat_message` WS events) carry none either; their authors are in
the room's player list.

### Chat history pages (REST, chat-service)

Room chat history (`GET /api/v1/rooms/{id}/messages`) and DM history
(`GET /api/v1/players/{id}/dm/{otherId}`) return the **newest** page of
messages, ordered oldest to newest, so a busy room or long conversation
shows its latest messages on load. They page back with a cursor:

- `limit`: page size, 1 to 200 (default 50; an out-of-range value falls back
  to the default).
- `before`: the `message_id` of the oldest message the client holds. The
  page holds the messages just older than it. The cursor must be a message
  of that room or conversation, otherwise the request is a 400
  (`invalid cursor`). Ties on the timestamp break by message id, so pages
  never overlap or skip a message.

Room history answers `{items, total, has_more}`: `has_more` says older
messages exist before `items[0]` and `total` counts every message of the
room. `has_more` is optional in the schema so a client tolerates an older
server during a rollout. DM history answers a bare array; a page shorter
than `limit` is the oldest one. There is no `offset` parameter.

Both clients keep older pages across refetches of the newest page (the DM
view polls every 10 s): a refetch merges into the loaded messages instead of
replacing them, and drops the older pages only when the new newest page no
longer reaches them (more than a page arrived meanwhile), so a gap never
stays hidden. The DM client treats a full page as having more behind it.

### DM read marking (REST, chat-service)

- `POST /api/v1/players/{id}/dm/{otherId}/read` (no body, 204): marks every
  unread message from `otherId` to `id` read, however many there are. Only
  `id` may call it (an owner gets 403, so reading someone's conversation
  never clears their unread count). The DM view calls it once the
  conversation's history has loaded and again when a new unread message
  from the other player loads, so the unread badge clears even past the
  newest history page.
- `POST /api/v1/dm/{messageID}/read` (204) still marks one message; the
  frontend no longer calls it.

Both publish one `dm_read` (`{message_id}`) per message they marked to the
sender's `ws:player:{senderId}` channel, and nothing when no row changed.
Both share the `dm_read` rate limit.

### Rate-limited writes (REST)

Every POST, PUT, PATCH and DELETE endpoint with an authenticated caller has a
per-player (or, on admin routes, per-admin) budget. Past it the endpoint
answers `429` with body `{"error": "rate_limited"}` and `Retry-After` (whole
seconds until the next request is allowed). The frontend shows a toast and
stays on the page. The proxy's per-IP limit also answers 429, without that
body, and match-service's queue ban answers 429 `queue ban active`. Limits
and the exempt routes: "Rate Limiting" in `docs/security.md`.

### GIF messages and GIF search (REST + WS, chat-service)

Room chat and DMs carry GIFs from GIPHY, behind the `chat-gifs-enabled`
Unleash flag (default on) and `GIPHY_API_KEY` on chat-service (empty = off).
The routes sit under `/api/v1/dm` because both ingresses (compose and k8s)
already send that prefix to chat-service; they serve room chat too.

| Endpoint | Schema | Notes |
|---|---|---|
| `GET /api/v1/dm/gifs/config` | `get_gif_config.response.json` | `enabled` false without a key or with the flag off: the client hides the GIF button. Not rate limited. |
| `GET /api/v1/dm/gifs?q=&offset=&lang=` | `search_gifs.response.json` | Trending when `q` is empty. `offset` is a multiple of 24 up to 96 (else 400), `lang` is `en` or `es`. Rated PG at most. Player budget `gif_search`. `Cache-Control: no-store`. |

Errors: 503 `gif_search_disabled` (no key or flag off), 429
`gif_search_busy` with `Retry-After` (app-wide GIPHY budget spent), 503
`gif_search_unavailable` (GIPHY or Valkey failed), 429 `rate_limited` (player
budget), 503 `chat_disabled` (`chat-enabled` off).

Sending: `POST /api/v1/rooms/{id}/messages` and `POST /api/v1/players/{id}/dm`
take `content` or `gif_id`, exactly one (400 otherwise). `gif_id` must be a
GIF the search served in the last day (`gif:item:{id}`), else 400
`unknown gif`; the server stores its own copy of that GIF. Messages
(`defs/room_message.json`, `defs/direct_message.json`) then carry `gif`
(`defs/gif.json`: `id`, `title`, `url`, `still_url`, `width`, `height`,
URLs on GIPHY's CDN) and an empty `content`. The `chat_message` and
`dm_received` WS payloads carry the same `gif` field (absent on text
messages). DM conversations (`defs/dm_conversation.json`) carry
`last_message_gif`. Additive: clients that ignore `gif` see an empty
message.

---

## gRPC contracts

### `rating.v1.RatingService`
**Owner:** rating-service
**Callers:** match-service (`GetRating`). The leaderboard and per-player
ratings reach the frontend through rating-service's REST API.

```protobuf
rpc GetRating(GetRatingRequest)           returns (GetRatingResponse)
```

A player with no rated games in that game gets the default rating (MMR
1500, 0 games), not an error. Database failures return `Internal`.

**When:** A player joins the ranked queue in match-service. The queue needs
current MMR to assign a score in `queue:ranked` ZSET. Synchronous because
the player cannot be queued without it, and the enqueue response's
estimated wait is read from the MMR bracket.

`GetRating` answers the default MMR (1500) for a player with no rated games,
so an error means rating-service is failing. match-service then refuses the
enqueue with 503 `rating unavailable` instead of queueing at a guessed MMR.
Re-queues after a proposal falls through reuse the MMR stored with the
proposal and make no call.

**Proto file:** `shared/proto/rating/v1/rating.proto`

---

### `user.v1.UserService`
**Owner:** user-service
**Callers:**

| RPC | Callers |
|---|---|
| `CheckBan` | ws-gateway |
| `AcceptFriendRequest` | notification-service |
| `DeclineFriendRequest` | notification-service |
| `GetPresenceVisibility` | ws-gateway |
| `CanInviteToGame` | none yet, reserved (see below) |
| `CanSendDirectMessage` | chat-service |
| `GetAvatars` | game-server, chat-service, rating-service (through `avatar.Lookup`) |
| `ListActivityFriends` | game-server |

```protobuf
rpc CheckBan(CheckBanRequest)       returns (CheckBanResponse)
rpc AcceptFriendRequest(AcceptFriendRequestRequest) returns (AcceptFriendRequestResponse)
rpc DeclineFriendRequest(DeclineFriendRequestRequest) returns (DeclineFriendRequestResponse)
rpc GetPresenceVisibility(GetPresenceVisibilityRequest) returns (GetPresenceVisibilityResponse)
rpc CanInviteToGame(CanInviteToGameRequest) returns (CanInviteToGameResponse)
rpc CanSendDirectMessage(CanSendDirectMessageRequest) returns (CanSendDirectMessageResponse)
rpc GetAvatars(GetAvatarsRequest)   returns (GetAvatarsResponse)
rpc ListActivityFriends(ListActivityFriendsRequest) returns (ListActivityFriendsResponse)
```

**AcceptFriendRequest / DeclineFriendRequest.** Called by notification-service
when the addressee accepts or declines a `friend_request` notification, with
`requester_id` from the notification payload and the notification's owner as
`addressee_id` (an invalid UUID is `InvalidArgument`). Accept marks the
pending request accepted and publishes `friendship.accepted`; decline deletes
it. Both answer `NotFound` when no pending request exists and `Internal` on a
database failure. The notification claims the action before the call, so
each notification triggers at most one call; a failed call is logged and the
action stays recorded, and the player can still answer from the friends
panel.

**ListActivityFriends.** Called by game-server for
`GET /api/v1/players/{id}/friend-games` (the friends panel's "Playing" line
and Watch action) and for the spectator checks in `IsParticipant` (see
below), with a 2 s deadline. Request: `player_id` (invalid UUID
is `InvalidArgument`). Response: `friend_ids`, the accepted friends whose
game activity the player may see: friends who stored
`show_online_status: false` and friends in a block with the player (either
direction) are left out; and `blocked_ids`, every player in a block with
the player in either direction, so game-server withholds Watch from a room
that seats one. Database failures return `Internal`. game-server answers
503 when the call fails, so the panel shows nobody as playing rather than
guessing. game-server never reads `users.friendships` or
`player_settings` itself.

**GetAvatars.** Called by game-server (room views), chat-service (room chat
history, DM conversations) and rating-service (leaderboard) to put avatars
in the player lists they serve, once per list (see "Avatars in player
lists"). Request: `player_ids` (UUIDs, at most 500, else
`InvalidArgument`; duplicates are fine; an invalid UUID is
`InvalidArgument`). Response: `avatars` map, player ID to `AvatarSpec`
(`version`, `style`, `options` map), mirroring `defs/avatar_spec.json`.
Every requested ID is in the map: the stored spec, or the default generated
from the ID (also for an unknown ID, and for a stored spec that no longer
validates). Database failures return `Internal`. Callers use
`avatar.Lookup` in `shared/avatar`, which deduplicates, applies a 1 s
timeout, drops specs that fail validation and splits above 500 IDs.

**CheckBan, when:** ws-gateway checks ban status before upgrading a
WebSocket connection (room and player sockets). Synchronous because an upgrade cannot proceed for
a banned player.

**GetPresenceVisibility.** Called when ws-gateway is about to show a player
online to someone else (`GET /api/v1/presence`, room `presence_update`
events). Request: `player_ids` (at most 200, else `InvalidArgument`).
Response: `visible` map, player ID to `show_online_status` (true unless
the player stored false; unknown IDs are true). Database failures return
`Internal`. ws-gateway caches answers for a few seconds and hides a player
whose visibility it cannot determine (see "WebSocket Gateway" in
`docs/security.md`).

**CanInviteToGame.** The server-side gate for game invites, owned by
user-service because it holds both inputs: friendships and the invitee's
`allow_game_invites` setting (`anyone` by default, or `friends_only`;
any other stored value behaves as `friends_only`).
Request: `inviter_id`, `invitee_id` (invalid or equal IDs return
`InvalidArgument`). Response: `allowed`, and `reason` when refused:
`blocked` (a block in either direction, whatever the setting) or
`friends_only` (the invitee only takes invites from accepted friends; a
pending request does not count). No service creates game invites yet (the Settings control stays hidden
behind the `game-invites-enabled` flag until one does):
the first one that does must call this RPC before it stores or delivers
the invite and drop the invite when `allowed` is false, never read
`player_settings` or `users.friendships` itself. It is the only RPC
served without a caller, on purpose: the gate the setting promises exists
before the first invite does.

**CanSendDirectMessage.** The server-side gate for direct messages, owned
by user-service because it holds every input: friendships, blocks and the
recipient's `allow_dms` setting (`anyone` by default, `friends_only` or
`nobody`; any other stored value behaves as `nobody`). Request:
`sender_id`, `recipient_id` (invalid or equal IDs return
`InvalidArgument`). Response: `allowed`, and `reason` when refused:
`blocked` (a block in either direction, whatever the setting), `nobody`
(the recipient takes no DMs, friends included) or `friends_only` (the
recipient only takes DMs from accepted friends; a pending request does not
count). Database failures return `Internal`. chat-service calls it with a
2 s deadline before storing every DM (`POST /api/v1/players/{id}/dm`) and
answers 403 when `allowed` is false. It fails closed: when the call errors
or times out, or no client is configured, the DM is not stored and the
sender gets 503 `dm permission check unavailable`, the same stance as the
session denylist (see "Revocation" in `docs/security.md`). chat-service
never reads `player_settings` or `users.friendships` itself.

**Proto file:** `shared/proto/user/v1/user.proto`

---

### `lobby.v1.LobbyService`
**Owner:** game-server
**Callers:** match-service

```protobuf
rpc CreateRankedRoom(CreateRankedRoomRequest) returns (CreateRankedRoomResponse)
rpc CancelRankedRoom(CancelRankedRoomRequest) returns (CancelRankedRoomResponse)
```

**CreateRankedRoom, when:** match-service finds two compatible players and
both accept. Synchronous because the room_id and join code must be in the
`match_ready` WS event payload. The room is created with its
`session_mode = ranked` setting in the same transaction, so from its first
moment it is left out of the open rooms list (`GET /rooms`) and only a
ranked `StartSession` starts it: the owner's `POST /rooms/{id}/start`
answers `409 ranked rooms are started by matchmaking`. A rematch vote on a
ranked session is refused earlier (`403`), and the rematch auto-start
refuses a ranked room as well.

**CancelRankedRoom, when:** `StartSession` failed after `CreateRankedRoom`.
match-service calls it on its own 3 s deadline (the start deadline is often
what ran out), retrying once if the call fails, before it re-queues both
players, so the room stops
keeping them busy at once. game-server deletes the room only if it is a
ranked room still waiting with no session; `cancelled` says whether this call
deleted it. Anything else (room already gone, session started, not ranked)
answers `cancelled: false` with no error, so a retried call is safe. A
malformed `room_id` is `InvalidArgument`, a database failure `Internal`. It
is best effort: when the call fails, the reaper removes the room after
`RankedRoomStartGrace` (2 min), and the next `CreateRankedRoom` for either
player clears it after 10 s.

When the room was not cancelled because its ranked session did start and is
still active, `session_id` carries that session. This happens when
`StartSession` failed on match-service's side (its deadline) but game-server
finished the start, which it does even after the caller gave up. The delete
and the session insert cannot both succeed, so the answer is final:
match-service then marks both players in that session and sends
`match_ready` instead of re-queueing them. If both calls fail, the players
are re-queued: match-service cannot tell then whether the session started.

**Proto file:** `shared/proto/lobby/v1/lobby.proto`

---

### `game.v1.GameService`
**Owner:** game-server
**Callers:** match-service (`StartSession`), ws-gateway (`IsParticipant`,
`GetRoomPlayers`).

```protobuf
rpc StartSession(StartSessionRequest)         returns (StartSessionResponse)
rpc IsParticipant(IsParticipantRequest)       returns (IsParticipantResponse)
rpc GetRoomPlayers(GetRoomPlayersRequest)     returns (GetRoomPlayersResponse)
```

**StartSession — when:** Both players accept a match. match-service calls
this after `CreateRankedRoom` to get the session_id for the `match_ready`
WS event. Synchronous. game-server writes the session row and marks the room
in progress in one transaction, and runs the start detached from the
caller's cancellation (bounded at 10 s), so neither a caller that gives up
nor a failed start leaves an active session whose runtime never started.
A session that finished starting after the caller gave up is reported by
`CancelRankedRoom`.

Error codes: a missing or malformed `room_id` is `InvalidArgument`, an
unknown room `NotFound`, a ranked start of a cooperative or solo game or a
casual start of a ranked room `FailedPrecondition` (it can never succeed),
and any other failure
`Internal`. A room whose game is already running (a repeated or late start,
or one that lost the race to another start; one active session per room) is
`AlreadyExists`: the room's one session exists, so the start is not a
failure. The error carries no session id. match-service then calls
`CancelRankedRoom`, which never deletes a started room and answers its
session only when it is ranked: it hands that session to the players as on
the deadline path above, and re-queues them when none is reported.

**IsParticipant — when:** ws-gateway upgrades a room WebSocket connection.
Determines participant vs spectator status without querying Postgres
directly. Synchronous because the upgrade decision depends on it.
`spectators_allowed` answers for the calling player: true only when the
room's `allow_spectators` setting is `yes`, the room is not ranked
(`session_mode` setting or session mode `ranked`; ranked games are never
watched while they run), no seated player is in a block with the caller in
either direction, and the room is public or the caller is a friend of a
seated player. The block and friend checks use
`user.v1.UserService/ListActivityFriends` and run only for non-participants;
when user-service cannot answer, the call fails with `Unavailable` and
ws-gateway refuses the socket with 503. ws-gateway re-checks spectators when
`allow_spectators` or `room_visibility` changes and when a player joins or
leaves (rules in `docs/security.md`, "Spectator rules").

The REST session reads (`GET /api/v1/sessions/{id}`, `/events`, `/history`)
apply the same check while a session runs: seated players always, anyone
else only when `spectators_allowed` would be true for them (403 otherwise,
503 when user-service cannot answer, 500 when the room cannot be read). A
finished session stays readable by every signed-in player, as replays are
public (`docs/security.md`, "Session read routes"). A finished session's
`/history` and `/events` serve every `state_after` and move payload as
stored, and `GET /api/v1/sessions/{id}` the caller's filtered state, except
for a game that implements `engine.FinishedRedactor`: every finished state
and move payload of the three routes then goes through its redaction, for
every reader. Forged Provenance uses it so a replay never says which crate a
dealer lost (`last_appraisal.lost_tile` is empty, the hand and stack of a
dealer who owns fewer than four crates are empty, every `tile` is removed
from move payloads). No state a route or a broadcast serves, live or
finished, carries a game's deal secret (`deal_secret`).

**GetRoomPlayers, when:** ws-gateway builds the initial presence snapshot
of a room on connect. Returns the seated player IDs ordered by seat.

**Proto file:** `shared/proto/game/v1/game.proto`

---

### `deadletter.v1.DeadLetterService`
**Owners:** every service with a Streams consumer group or an Asynq server,
each for its own dead letters only: auth-service (`player.banned`),
game-server (queue `game`), match-service (`player.banned`,
`game.session.finished`, queue `match`), notification-service
(`player.banned`, queue `notification`), rating-service
(`game.session.finished`), user-service (`game.session.finished`, queue
`user`; served in process, no gRPC call).
**Callers:** user-service (admin dead-letter endpoints).
**Ports:** a listener of its own in every owner, never shared with another
gRPC service, so a network policy can admit only user-service: auth-service
:9081, game-server :9180, match-service :9087, notification-service :9086,
rating-service :9185 (`GRPC_ADDR` or `DEADLETTER_GRPC_ADDR`).

```protobuf
rpc ListDeadLetters(ListDeadLettersRequest)     returns (ListDeadLettersResponse)
rpc ReplayDeadLetter(ReplayDeadLetterRequest)   returns (ReplayDeadLetterResponse)
rpc DiscardDeadLetter(DiscardDeadLetterRequest) returns (DiscardDeadLetterResponse)
```

Each owner acts with its own Redis ACL user, so no service reads or changes
another's queues (`shared/deadletter`). A stream dead letter is replayed by
running the owner's own handler on the payload and deleted from
`{stream}.dlq` when it succeeds: the other groups of the stream never see the
replay. An archived task goes back to its queue's pending list. Only entries
written by the owner's group, and only archived tasks, are reachable: other
IDs answer `NOT_FOUND`. A replay whose handler fails again answers
`FAILED_PRECONDITION` and the entry stays; one whose handler succeeded but
whose entry could not be deleted answers `DATA_LOSS` (discard it rather
than replaying it again); Valkey failures answer `UNAVAILABLE`. Archived
tasks are listed newest first, also past the first page. Two admins
replaying the same stream entry at once run the handler twice: replay
relies on consumers being idempotent on `event_id`, like redelivery does. user-service records every replay
and discard in the audit log (`dead_letter_replayed`,
`dead_letter_discarded`) with its outcome. bot-runner's per-bot
`bot-activate:<botID>` queues are not covered.

**Proto file:** `shared/proto/deadletter/v1/deadletter.proto`

---

## Async event contracts

All event payloads carry `event_id` (UUID) for idempotency, `occurred_at`, and `version`.
Transport is chosen per event based on the consumer topology — see the legend
above and the per-event tables below.

### Redis Streams (fan-out events)

Stream name = event name. Each consuming service uses a consumer group whose
name equals the service name (e.g., `rating-service`). Each event is delivered
once across the group's replicas; each group sees every event independently.
Producer + Worker helpers live in `shared/streams/`.

#### `game.session.finished`
**Publisher:** game-server
**Stream:** `game.session.finished`
**Consumer groups:**

| Group | Action |
|---|---|
| `rating-service` | Update `ratings` + `rating_history` (ranked only), one history row per player keyed by `session_id` |
| `user-service` | Evaluate achievement progress, persist it and enqueue `notification:achievement-unlocked` through `users.task_outbox` |
| `match-service` | Clear the players' `queue:in_session:` guard so they can queue again |

rating-service stores the event's `session_id` on every `rating_history`
row it writes, and `GET /api/v1/players/{id}/ratings/{game_id}/history`
returns it as `points[].session_id` (required, `defs/rating_point.json`).
The end of match summary finds the finished session's point by that id
instead of by time, so a game rated late is never shown as another game's
change.

**Payload:** session_id, result_id, room_id, game_id, mode, ended_by
(`win` | `draw` | `forfeit` | `timeout` | `ready_timeout` | `admin`),
winner_id, is_draw, duration_secs, move_count, players[] (player_id, seat,
outcome: `win` | `loss` | `draw` | `forfeit` | `cooperative` | `aborted`,
rank), surrendered_player_ids, and for sessions against the game only
(cooperative games and solo sessions): cooperative (`true`) and team
(outcome, score, max_score), plus solo (`true`) for a solo session

**Surrenders and placements.** `surrendered_player_ids` lists the players
who surrendered, earliest first (omitted when nobody did), and each of them
has the `forfeit` outcome (`aborted` in an aborted session). In a
competitive game of three or more players (`engine.Withdrawer`) a surrender
does not end the session: the player leaves, the others play on and the
game ends by its own rule, so a session that ends with a normal `win` can
still list surrendered players. `ended_by` is `forfeit` only when the
surrenders left a single player, or left only bots: a session whose last
human withdraws ends at once with no winner and `is_draw` true, the bots
still in it `draw` (rank 1) and every withdrawn player `forfeit` below them
(ranked too: rating-service rates the bots as a draw among themselves). If
the last human withdraws during the ready check, or a withdrawal during the
ready check ends the game by its own rule, the game never started: the
session ends as a ready timeout instead (`ended_by` `ready_timeout`,
aborted, no ranks, the ready players still in it `win`, the withdrawn
players `forfeit` and never `winner_id`, ready or not), and match-service
counts a `forfeit` in a ranked `ready_timeout` session as a no-show, like
`loss` and `draw`.
In a
two-player game the surrender ends the session (`ended_by` `forfeit`), and
a cooperative game keeps its team defeat. `rank` is each player's final
placement, 1 for the best, ties sharing a rank: winners and draws first,
then the other players still in the game, then the surrendered ones, the
earliest surrender last. It is omitted for cooperative and aborted
sessions. Both fields are additive within version 1. rating-service uses
`rank` when present and falls back to the outcome; user-service only reads
`outcome`, which keeps its values.

**One loser, several winners.** A game that ends with one loser and no
single winner (`engine.Result.LoserID`, for example Bureaucracy) leaves
`winner_id` empty (it names the other player only on a table of two) and
`is_draw` false: the loser has the `loss` outcome and rank 2, every other
player still in the game `win` and rank 1, surrendered players `forfeit`
below them. No new field: consumers read `outcome` and `rank` as for any
competitive game. The `game_over` session event and WS result carry
`loser_id` next to `winner_id`, and the stored result keeps it
(`game_results.loser_id`), so `GET /api/v1/sessions/{id}` serves it in
`result.loser_id` (`defs/game_result_record.json`) once the session ended:
a reload or a replay reads the same result as the live end. It is omitted
for every other result.

**Cooperative sessions.** A cooperative game (one team of every player
against the game, `engine.CooperativeGame`) sets `cooperative: true` and a
`team` object: `outcome` is `victory`, `defeat` or `completed` (normal end,
the score is the result), plus `score` and `max_score`. `winner_id` is empty,
`is_draw` is false, and each player's `outcome` is `cooperative`, or
`forfeit` for a player who surrendered (a surrender abandons the session for
the whole team as a `defeat`). Both fields are omitted for competitive
games, so the change is additive within version 1: a consumer that predates
it only sees an unknown `outcome` string. rating-service never rates a
cooperative session (they are casual-only anyway: game-server refuses to
start a cooperative game in ranked mode). user-service counts it as played
for achievements; a session against the game is not a win, a loss or a
draw, so win counts are left alone, and so is the win streak for every
outcome of it, a surrender (`forfeit`) included.

**Solo sessions.** A solo session (one player alone against the game, under
the game's solo rules, `engine.SoloGame`, started from a solo room) sets
`solo: true` together with `cooperative: true` and `team`, exactly as a
cooperative session with one player: the player's `outcome` is
`cooperative`, or `forfeit` after a surrender (listed in
`surrendered_player_ids`), and the team outcome of a surrender or a ready
timeout is the game's abandoned result (`defeat`). A solo session that goes
`SOLO_IDLE_EXPIRY` (default 24 hours) without a move is ended by game-server
with `ended_by` `timeout`, the `cooperative` outcome and the same abandoned
result: a finished run, not an aborted one. After an admin
force-close it is aborted like any session: `solo: true`, no `team`, no
`cooperative`. `solo` is omitted for every other session, so the field is
additive within version 1 and consumers that only know cooperative sessions
handle it unchanged: rating-service skips it (casual, cooperative, a single
player), user-service counts a game played and nothing else, match-service
clears a queue guard the player never had. `GameSessionFinished.IsCooperative()`
is also true when only `solo` is set. A solo session is never ranked:
game-server refuses a ranked start of a solo room and the database refuses
a session that is both solo and ranked.

Published exactly once for every session that ends with a `game_results`
row (at most one per session: `UNIQUE (session_id)`): normal end (`win` / `draw`), surrender (`forfeit`), turn timeout
(`timeout`), ready-handshake timeout (`ready_timeout`) and admin
force-close (`admin`), in every mode. Both `ready_timeout` and `admin` are
aborted sessions (`GameSessionFinished.Aborted()`): rating-service and
user-service skip them, so they are not rated and earn no achievement
progress. A `ready_timeout` session never started, whoever failed to ready
up. An `admin` session was force-closed by a manager
(`DELETE /api/v1/sessions/{id}` with a required reason): `winner_id` is
empty and every player's `outcome` is `aborted`, also for a cooperative
game (no `team`). match-service clears its queue guard for both. See
"Ratings" in `docs/architecture.md` for which sessions rating-service
rates and how.

Delivery goes through a transactional outbox (`event_outbox` table, owned
by game-server): the event row commits with the session finish, is
XADDed right after commit, and a relay loop retries anything left
pending. Delivery is at least once with a stable `event_id`, so consumers
must stay idempotent.

#### `player.banned`
**Publisher:** user-service
**Stream:** `player.banned`
**Consumer groups:**

| Group | Action |
|---|---|
| `auth-service` | Revoke every refresh token family of the player, denylist them (`session:revoked:{sid}`), then publish `player.session.revoked` without session_id (Pub/Sub) |
| `match-service` | Remove the player from the queue, cancel a proposal they are confirming (an opponent who had accepted is re-queued, no decline strike), and block enqueue (403) for the shorter of the ban and the access token lifetime |
| `notification-service` | Create `ban_issued` in-app notification |

**Payload:** player_id, ban_id, banned_by, reason, expires_at

---

### Asynq (point-to-point tasks)

Task type identifies the work; queue scopes the worker pool. Asynq provides
retry with exponential backoff, scheduling, retention, and a DLQ — Asynqmon
exposes operational visibility.

#### `bot:activate:<botID>`
**Publisher:** match-service (backfill detector, for each human who has
waited past `BACKFILL_THRESHOLD_SECS` with no acceptable human opponent in
the queue; one bot per human).
**Queue:** `bot-activate:<bot-uuid>` (per-bot). **Task type:**
`bot:activate:<bot-uuid>`.
**Consumer:** bot-runner in `--mode=backfill`. Each bot runs an Asynq server
that serves only its own queue. Routing must be by queue: a server dequeues
every task in its queues whatever the type, so a shared queue let one bot
take another bot's task and archive it as "handler not found".
**Timeout:** 2 minutes. **Retention:** 2 minutes. **Retry:** 0 (one-shot: a
retry could queue a second copy of the bot or replay an activation that
already reached its game).
**Payload:** `{"player_id": "<bot-uuid>", "human_id": "<human-uuid>", "issued_at": "<RFC3339>"}`

The task covers only the activation: log in, join the queue, accept the
proposal and join the room. The handler returns, and the task completes,
once the bot is in its game; the game runs in bot-runner's own lifecycle
and does not hold the task. An activation that does not reach a game
leaves the queue and returns the bot to `bot:available`. The handler
acknowledges every task whose payload parses, so a failure never archives
one.

bot-runner drops (acks without playing) an activation older than 30s or
whose human is no longer in `queue:ranked`, and returns the bot to
`bot:available`. It also acks and ignores an activation that arrives while
the bot is still playing. `human_id` and `issued_at` are optional for older
tasks.

match-service also records the reservation `queue:backfill:<bot-uuid>` →
human ID (TTL 2 minutes) when it activates a bot, keeps the reserved bot out
of the matchmaker, and proposes that human and bot together without the
spread check once both are queued. If the human is paired with a human first
(or leaves), the reservation is released and a queued bot is dequeued with
`queue_left` (`backfill_released`); bot-runner ends the activation on it.
See `shared/redis-keymap.md`.

#### `notification:friendship-requested`
**Publisher:** user-service (on friend request created).
**Queue:** `notification`. **Consumer:** notification-service.
**Action:** create `friend_request` notification + WS push to addressee.
**Payload:** requester_id, requester_username, addressee_id

#### `notification:friendship-accepted`
**Publisher:** user-service (on friend request accepted).
**Queue:** `notification`. **Consumer:** notification-service.
**Action:** create `friend_request_accepted` notification + WS push to requester.
**Payload:** requester_id, addressee_id, addressee_username

> `addressee_username` is in the payload so notification-service doesn't
> need a gRPC round-trip to user-service to compose the message.

#### `notification:achievement-unlocked`
**Publisher:** user-service (after evaluating achievement progress).
**Queue:** `notification`. **Consumer:** notification-service.
**Action:** create `achievement_unlocked` notification + WS push to player.
**Payload:** player_id, achievement_key, tier, tier_name

Delivery goes through a transactional outbox (`users.task_outbox`, owned by
user-service): the task row commits with the achievement progress, is
enqueued right after commit, and a relay loop retries anything left
pending. The Asynq task ID is the `event_id`, so a replay within the 24h
retention is rejected as a duplicate; notification-service also dedupes on
`event_id`.

#### `audit:record`
**Publisher:** game-server (session force-close) and chat-service (room
message hidden, an owner reading another player's DMs).
**Queue:** `user`. **Consumer:** user-service.
**Action:** append one row to `admin.audit_logs` with the producer in
`service`, so the admin panel shows a single trail for every admin action.
**Payload:** event_id, occurred_at, version, service (`game-server` |
`chat-service`), actor_id, action, target_type, target_id, reason (string,
optional: the admin's stated reason, stored in `admin.audit_logs.reason`),
details (object, optional)

| Producer | action | target_type / target_id | reason | details |
|---|---|---|---|---|
| game-server | `session_force_closed` | `session` / session ID | required | reason (copy, see below), room_id, game_id, mode |
| chat-service | `message_hidden` | `room_message` / message ID | none | room_id |
| chat-service | `dm_read` | `dm_conversation` / the two player IDs, sorted, joined by `:` | none | player_a, player_b |

Older producers put the force-close reason only in `details.reason`, and an
older user-service ignores the top-level `reason`, so game-server writes
both for now. The admin panel falls back to `details.reason` for rows
without `reason`.

`dm_read` is one row per owner access, not per page. chat-service sends a
task for every page, but every page read within 10 minutes of the access's
first page (`audit.DMReadWindow`, per owner and conversation, tracked in
chat-service's `dm_read_audit_windows` table on the database clock) carries
the same payload `event_id`, and its `occurred_at` is that database time. Each task keeps its own outbox row and Asynq
task ID. user-service folds a repeat `event_id` into the existing `dm_read`
row: `created_at` is the earliest page, `last_page_read_at` the latest
(NULL while one page is known), regardless of arrival order. For every other
action a repeat `event_id` is ignored.

Delivery goes through a transactional outbox: the `task_outbox` table
(default schema, one `producer` column; `shared/taskoutbox`). The task row
commits with the admin action (or, for a DM read, before the messages are
returned), is enqueued right after commit, and a relay loop in each
producer retries its own pending rows. The Asynq task ID is the outbox
row's ID, which is the payload `event_id` except for `dm_read` (above), and
`admin.audit_logs.event_id` is unique, so a replay never writes a second
row. user-service drops a malformed task without retry
(`asynq.SkipRetry`, archived) and retries store failures (MaxRetry 5). The
row's `created_at` is the payload's `occurred_at`.

#### Other Asynq tasks
- `queue:match_expiry` (queue `match`): match-service internal, resolves a
  proposal whose 30s confirmation window passed. Payload `{"match_id"}`,
  task ID `queue:expiry:<match_id>`, MaxRetry 3; cancelled when the match is
  accepted or declined.
- `timer:turn` and `timer:ready` (queue `game`): game-server internal turn
  and ready-handshake timers. Payload `{"session_id", "move_count"}`
  (`move_count` only on turn timers). Task IDs
  `timer:session:<session_id>:<move_count>` (one per turn, so the next
  turn's timer can be enqueued from the expiring one's handler) and
  `timer:ready:<session_id>`. In a simultaneous phase the turn timer is the
  phase deadline: a commit does not change `move_count`, and the handler
  commits the game's default move for every player still pending, then
  reveals (docs/engine/simultaneous-turns.md). A solo session has no turn
  timeout, so it never gets a `timer:turn` task; it still gets `timer:ready`.

---

### Redis Pub/Sub (fan-out across consumer replicas, or per-connection)

Pub/Sub is at-most-once and broadcasts to every subscriber. Used in two cases:

1. **ws-gateway service consumer** — each replica owns local WebSocket connections,
   so every replica must see each event (only the right one acts).
2. **Per-connection delivery** (`ws:room:{roomID}`, `ws:player:{playerID}`) — each pod
   subscribes per active connection; messages reach the pod hosting that
   connection.

Pub/Sub consumers in this repo MUST be naturally idempotent or fan-out-safe.
A global SETNX dedupe across replicas would break the fan-out semantic.

#### `player.session.revoked`
**Publisher:** auth-service, whenever it revokes a refresh token family:
logout (reason "logout") and refresh token reuse (reason "refresh_reuse"),
one event per family with that family's session_id (the access token's
`sid`); and downstream of `player.banned` (reason "banned", empty
session_id, meaning every family of the player). user-service, after a role
change (reason "role_changed"), one event per revoked family of the target,
and after an allow-list entry is removed (reason "invite_removed"), one event
per revoked family of the players signed in with that email.
The family is already on the session denylist when the event is published.
**Consumer:** ws-gateway service consumer → close the sockets opened with
that family (session_id), or every socket of the player when session_id is
empty, with close code 4003 `session_revoked`. Every ws-gateway replica
subscribes; only the pods hosting the affected sockets have anything to close.
**Payload:** player_id, session_id (refresh token family, empty for a ban),
reason ("logout" | "refresh_reuse" | "banned" | "role_changed" | "invite_removed")

#### `admin.broadcast.sent`
**Publisher:** user-service (admin sends a broadcast).
**Consumer:** ws-gateway service consumer → broadcast to all clients connected
to that replica. Every ws-gateway replica must broadcast independently.
**Payload:** message, broadcast_type ("info" | "warning"), sent_by

Pub/Sub is at most once and reaches only sockets connected at publish time:
a player who connects a second later never sees the broadcast, and there is
no replay. When Valkey refuses the publish, `POST /api/v1/admin/broadcast`
answers 503 `broadcast unavailable` and the audit row records
`delivery: "failed"` (`"delivered"` otherwise). "Delivered" means Valkey
accepted the message, not that any client received it.

#### `player.unbanned`
**Publisher:** user-service. **Consumer:** none currently. Reserved for future.

#### Per-connection channels (`ws:room:{roomID}`, `ws:player:{playerID}`)
**Publishers:** game-server hub (game events, quick reactions), ws-gateway hub, match-service queue
(see below), chat-service publisher (room messages, DMs),
notification-service publisher (notification pushes).
**Consumer:** ws-gateway hub — per-active-connection subscriptions only.
The gateway answers a socket's handshake only after Valkey confirmed the
SUBSCRIBE to its player channel (and room channel for a room socket), and
sends `room_subscribed` only after the room channel's SUBSCRIBE is
confirmed, so an event published once the client sees the socket open, or
after the ack, is delivered. The wait is bounded (5 seconds, or a Redis
error): past it the socket is served anyway and events published before the
subscription lands can still be missed.
Room events published before the ack (a chat message sent the moment a
player joins) never reach that socket, so the client treats the ack as a
resync point: the room page refetches the room view and the chat refetches
its history on `room_subscribed`, merging live messages that arrive while
that fetch is in flight.

##### Ranked queue events (match-service → `ws:player:{playerID}`)

Consumed by the frontend (`useQueueEvents`, mounted app-wide) and by
bot-runner. Every event about a proposal carries its `match_id`.

| Event | Payload | When |
|---|---|---|
| `match_found` | match_id, quality, timeout (s) | A proposal was created; accept or decline within `timeout` |
| `match_ready` | room_id, session_id | Both accepted and the session started |
| `queue_joined` | match_id, reason | Back in the queue with the original wait time: `opponent_declined`, `opponent_timeout`, `opponent_left` (opponent banned), `match_start_failed` |
| `queue_left` | reason (+ match_id) | `declined` (own decline), `queue_timeout` (waited past the 10 min max), `banned` (platform ban), `backfill_released` (backfill bot only: its human was paired or left) |
| `match_cancelled` | match_id, reason | Proposal over and the player is not queued: `opponent_declined` / `opponent_left` (had not accepted yet), `timeout` (neither accepted), `timeout_penalty` (did not answer; decline strike), `banned`, or, for a backfill bot that is never re-queued, `opponent_timeout` / `opponent_declined` / `server_error` |

Accept answers 404 once the proposal is resolved and 503 when both accepted
but the room or session could not be created (both players are then back in
the queue, `queue_joined` with `match_start_failed`). A start that failed on
match-service's side but whose session game-server did create (reported by
`CancelRankedRoom`) counts as started: Accept answers 204 and both players
get `match_ready`.

These events are not replayed: one published while the player's socket is
down is lost. `GET /api/v1/queue/status` (`get_queue_status.response.json`)
returns the caller's own state instead: `idle`, `queued` with `joined_at`,
`match_found` with `match_id`, `accepted` and `expires_in_secs`, or
`resolving`. The frontend
reads it on every `ws_connected` (first connect and each reconnect) and
applies it unless a queue event arrived while the read was in flight, so a
proposal made while it was offline shows its prompt again. `resolving` means
the proposal is over but not resolved yet (both accepted and the game is
starting, or the window passed and the expiry task has not run); the client
keeps what it shows, and the outcome event (`match_ready`, `queue_joined` or
`match_cancelled`) follows.

##### Quick reactions (game-server → `ws:room:{roomID}`)

`POST /api/v1/sessions/{sessionID}/reactions` (body
`send_reaction.request.json`, player budget `reaction`) lets a player seated
in the session, and not withdrawn from it, send one of the preset reactions
in `defs/quick_reaction_kind.json`. Finished sessions still take reactions
(the result screen). game-server stores nothing: it answers 201 with the
reaction and publishes it to the room as `quick_reaction`, to players and
spectators alike.

| Event | Payload | When |
|---|---|---|
| `quick_reaction` | `defs/quick_reaction.json`: reaction_id, session_id, player_id, reaction, sent_at | A seated player sent a reaction |

The server does not filter by mutes or blocks (one room fan-out for
everyone): each client drops reactions from players it muted or blocked
(user-service lists) and shows nothing from others until those lists have
loaded. The sender shows its own reaction from the 201 and drops the WS echo
by `reaction_id`.

##### Simultaneous phases (game-server → `ws:room:{roomID}`)

Games that implement `engine.SimultaneousGame` have phases where every
listed player commits one move against the same state and the moves are
revealed together (design: `docs/engine/simultaneous-turns.md`). A committed
move is never sent to anyone before the reveal: not in an event, the state,
the move log or the session events.

| Event | Payload | When |
|---|---|---|
| `simultaneous_commit` | `defs/simultaneous_commit_event.json`: session_id, player_id, phase | A player committed and the phase still waits for others. Room fan-out, spectators included. |
| `move_applied` / `game_over` | the move result, plus `phase` (`defs/simultaneous_phase.json`: phase_id, players, committed, pending) when the new state is a phase | A move, a reveal or a deadline. `phase` is absent for turn-based states, so existing games' payloads do not change. |

`phase_id` is the session's `move_count` while the phase collects moves.
`POST /api/v1/sessions/{id}/move` takes an optional `phase`
(`apply_move.request.json`): the `phase_id` the commit was made for. With
it, the move is refused with 409 unless that phase is still open (revealed
meanwhile, a withdrawal moved the phase to a new id, or the session is on a
turn-based step), so a commit sent as the
deadline reveals is never taken for the next phase. Without it a commit goes
to whatever phase is open, as before. Clients that commit in phases send it
(bot-runner does). The endpoint answers `committed: true`
(`apply_move.response.json`) for a commit that is held, and 409 for a second
commit in the same phase (a commit is final). `GET /api/v1/sessions/{id}`
(`get_session.response.json`) returns `phase` while the session is in one,
with `own_move`: the caller's own committed move and nobody else's, so a
client that reconnects mid-phase restores its choice.

### Trace context on async hops

HTTP requests start the trace: every service router mounts
`sharedmw.Tracing`, whose server span is the child of the incoming
`traceparent` header (the browser sends it on API calls) and is named
`<METHOD> <route pattern>`. `/healthz`, `/readyz`, `/metrics` and WebSocket
upgrades get no span. A request without the header starts a new trace.

The async transports carry the publisher's W3C trace context so a trace
started by an HTTP or gRPC request continues through its consumers. Helpers
live in `shared/tracing` (`Inject`, `StartConsumer`); all fields are
optional and consumers MUST accept messages without them (older builds,
untraced callers). Consumers then start a new root trace.

| Transport | Where the context travels | Producer helper | Consumer side |
|---|---|---|---|
| Redis Streams | extra entry fields `traceparent`, `tracestate` next to `payload` | `streams.Producer.Publish` | `streams.Worker` (span `process <stream>`) |
| Asynq | task headers `traceparent`, `tracestate` (payload unchanged) | `asynqx.NewTask(ctx, ...)` | `mux.Use(asynqx.Middleware())` (span `process <queue>`) |
| Pub/Sub service events | `trace` object in the event `Meta` (`events.Meta.Trace`) | set `Meta.Trace = tracing.Inject(ctx)` | ws-gateway consumer |
| Room channels `ws:room:*` | envelope field `t` (`ws.FilteredEnvelope.Trace`) | `ws.NewRoomMessage` | ws-gateway hub (span `process ws:room`) |
| Player channels `ws:player:*` | leading `_trace` key in the event JSON | `ws.NewPlayerMessage` | ws-gateway hub strips it (`ws.DecodePlayerMessage`), span `process ws:player` |

The current ws-gateway never forwards trace fields to browsers. A gateway
build older than the publisher forwards `_trace` as an unknown key, which
clients ignore.

Known gaps (producers that do not inject yet, so their consumers start a new
trace): game-server turn/ready timers and match-service match expiry (the
enqueue sites and the timer handlers have no request context to pass),
match-service `bot:activate:*` (enqueued from a background tick; bot-runner
runs no tracing), and the ws-gateway `ws.connection` span, which is not
linked to the upgrade request.

### Queue and DLQ visibility

Every service that runs a `streams.Worker` or owns an Asynq queue exposes
these on its `/metrics` endpoint. Names are stable: dashboards and alert
rules depend on them.

**Redis Streams** (labels `stream`, `group`; gauges refreshed every 15s):

| Metric | Type | Meaning |
|---|---|---|
| `recess_stream_messages_processed_total{result}` | counter | entries handled; `result` = `ok`, `retry`, `dlq`, `skipped`, `malformed` |
| `recess_stream_handler_duration_seconds` | histogram | handler time per entry |
| `recess_stream_group_pending` | gauge | delivered but not acked (XINFO GROUPS `pending`) |
| `recess_stream_group_lag` | gauge | not yet delivered to the group (XINFO GROUPS `lag`; -1 when Valkey cannot compute it) |
| `recess_stream_group_oldest_pending_age_seconds` | gauge | seconds since the oldest pending entry was produced (ID timestamp, not delivery time) |
| `recess_stream_dlq_length{stream,dlq}` | gauge | XLEN of `{stream}.dlq` |

**Asynq** (label `queue`; read from Valkey at scrape time by the service that
runs the queue's server: game-server `game`, match-service `match`,
notification-service `notification`, user-service `user`):

| Metric | Type | Meaning |
|---|---|---|
| `recess_asynq_queue_size{state}` | gauge | tasks by state: `pending`, `active`, `scheduled`, `retry`, `archived`, `completed`, `aggregating` |
| `recess_asynq_queue_latency_seconds` | gauge | age of the oldest pending task |
| `recess_asynq_tasks_processed_total` | counter | processed tasks (cumulative, stored in Valkey) |
| `recess_asynq_tasks_failed_total` | counter | failed handler runs (cumulative, stored in Valkey) |
| `recess_asynq_queue_paused` | gauge | 1 when the queue is paused |

Asynq values come from Valkey, so every replica reports the same
cluster-wide numbers: aggregate with `max by (queue)`, never `sum`. The
same applies to the Streams gauges. The per-bot `bot-activate:<botID>`
queues are not collected (one queue per bot, short retention).

**Inspecting by hand** (`valkey-cli`, or `redis-cli`, against the shared server, as the operators' `admin` user: `valkey-cli --user admin --pass "$REDIS_PASSWORD"`; the default user is disabled):

```bash
# Streams: group state, pending entries, DLQ contents
XINFO GROUPS game.session.finished
XPENDING game.session.finished rating-service - + 10
XRANGE game.session.finished.dlq - + COUNT 10
```

A DLQ entry has fields `payload`, `original_id`, `group` (the consumer
group that gave up), `error`, `attempts` (deliveries before it was moved;
missing on entries written before it was recorded), `failed_at`, and the
original `traceparent` when the event was traced, so the failed trace can
be opened in Tempo. Replay and discard them from the admin panel (Dead
letters tab, `deadletter.v1.DeadLetterService` above): a replay there runs
only the group that gave up and is audited. Replaying by hand (XADD the
`payload` back to the source stream) reaches every consumer group on that
stream and relies on each consumer being idempotent on `event_id`. Asynq
archived tasks are in the same admin tab, or the `asynq` CLI
(`asynq task ls --queue=<queue> --state=archived`) and Asynqmon.

---

### Redis keys read across services

A key one service writes and another reads is a contract like an event
payload: keep its name, type and meaning, or change both sides together.
Full details and ACL grants in `shared/redis-keymap.md`.

| Key | Writer | Reader | Shape |
|---|---|---|---|
| `presence:online` | ws-gateway (`presence.Store.Set` / `Del`) | game-server admin system stats (`online_players`, `ZCOUNT` over the last 30s) | ZSET, member = player ID, score = last presence write in Unix ms; members older than 30s are stale |

The 30s window is defined on both sides (ws-gateway `presence.ttl`,
game-server `presenceWindow`): change them together.

---

## What stays internal (no contract needed)

| Call | Service | Why internal |
|---|---|---|
| Apply a move to game state | game-server | pure in-process logic |
| Flush session_events to Postgres | game-server | internal cleanup on session end |
| Validate JWT on every request | all services | shared middleware, not cross-service |
| Calculate ELO delta | rating-service | triggered by `game.session.finished` |

---

## Monorepo structure

```
recess/
  shared/
    proto/
      rating/v1/   rating.proto + rating.pb.go + rating_grpc.pb.go
      user/v1/     user.proto   + user.pb.go   + user_grpc.pb.go
      lobby/v1/    lobby.proto  + lobby.pb.go  + lobby_grpc.pb.go
      game/v1/     game.proto   + game.pb.go   + game_grpc.pb.go
    events/
      events.go          ← async event structs (used as Streams payloads,
                            Asynq task payloads, and Pub/Sub messages)
      names.go           ← stream, channel, queue and task names and the bot
                            activation payload, used by both sides; a test
                            fails on a service that spells one as a literal
    streams/
      *.go               ← Redis Streams Producer + Worker (fan-out events)
    taskoutbox/
      taskoutbox.go      ← transactional outbox for Asynq tasks (task_outbox)
    audit/
      audit.go           ← audit:record task builder
    ws/
      ws.go              ← client-facing WS event types
    middleware/
      auth.go            ← JWT validator (shared by all services)
      audit_route.go     ← Audited admin route declaration + route test helper
    errors/
      apierrors.go       ← standard API error string constants
    domain/
      rating/            ← ELO engine
      matchmaking/       ← matchmaker algorithm
  services/
    game-server/         :8080  gRPC :9080, :9180 (DeadLetterService)
    auth-service/        :8081  gRPC :9081 (DeadLetterService only)
    user-service/        :8082  gRPC :9082
    chat-service/        :8083
    ws-gateway/          :8084
    rating-service/      :8085  gRPC :9085, :9185 (DeadLetterService)
    notification-service/:8086  gRPC :9086 (DeadLetterService only)
    match-service/       :8087  gRPC :9087 (DeadLetterService only)
```

Stubs are committed alongside `.proto` files. Regenerate with:

```bash
protoc \
  --go_out=shared/proto/{service}/v1 --go_opt=paths=source_relative \
  --go-grpc_out=shared/proto/{service}/v1 --go-grpc_opt=paths=source_relative \
  -I shared/proto/{service}/v1 \
  shared/proto/{service}/v1/{service}.proto
```

---

## Event versioning rules

1. **Adding a field** — safe. Consumers that don't know the field ignore it.
2. **Renaming a field** — breaking. Add a new stream/queue version
   (`game.session.finished.v2` for Streams; new task type for Asynq), run
   both in parallel until all consumers migrate, then retire v1.
3. **Removing a field** — breaking. Same process as rename.
4. **Never reuse a field name with a different type.**
5. **Changing the transport** (Pub/Sub → Streams → Asynq) — coordinated
   migration, lockstep across publisher and all consumers in a single PR
   per channel.

For Protobuf: field numbers are the contract, not names. Never reuse a
field number. Adding fields with new numbers is always safe.

### Protobuf compatibility check

The `Proto check` job in `ci.yml` (part of `CI Success`) runs when
`shared/proto/` or `ci.yml` changes (paths-filter group `proto`), on PRs and
on pushes to `main`. It runs buf with the rules in `shared/proto/buf.yaml`:

- `buf lint` (the `STANDARD` rules): naming, package layout and
  request/response conventions.
- `buf breaking` (the `PACKAGE` rules, PRs only) against the base branch the
  PR merges into. It fails on anything that breaks an existing caller on the wire, in
  JSON or in the generated Go code: a deleted or renumbered field, a changed
  field type or name, a deleted RPC or service, a changed request or
  response type. Findings are annotated on the PR (GitHub shows up to 10 per
  step; the job log has all of them). Adding
  fields with new numbers, new messages and new RPCs passes.

To accept an intentional break (every caller changes in the same PR, or the
RPC has no caller left), mark the PR title with `!`
(`refactor(proto)!: ...`) or add the `breaking-change` label; the job then
reports the findings as warnings instead of failing. A title with `!` when
the PR is pushed is enough; a title edit or a label added later needs a
re-run of the `Proto check` job. `pr-labels.yml` adds the label from the
title, except on fork PRs, where a maintainer adds it by hand. The label also
flags the change for release notes, as for any other breaking contract
change. Use `reserved` for a removed field's number and name so the number
is never reused; reserving does not make buf pass under the `PACKAGE` rules,
so the break still has to be marked.

Run the same checks locally from the repo root (install buf with
`brew install bufbuild/buf/buf`; CI pins the version in `ci.yml`):

```bash
buf lint shared/proto
buf breaking shared/proto \
  --against 'https://github.com/BMogetta/recess.git#branch=main,subdir=shared/proto'
```

The remote URL compares with the current `main` on GitHub; a local
`.git#branch=main` input compares with whatever the local `main` points at,
which may be stale.
