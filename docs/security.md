# Security

## Authentication

GitHub OAuth via `auth-service`. Tokens are stored in HTTP-only cookies:

- `recess_session` -- access token: HS256 JWT, 15 min TTL, `Path=/`, `SameSite=Lax`.
  Its `sid` claim names the refresh session it was issued with.
- `recess_refresh` -- refresh token: the `player_sessions` row ID, 7 day TTL,
  `Path=/auth/refresh`, `SameSite=Strict`. Each refresh revokes the row and
  issues a new one.

Logout (`POST /auth/logout`) revokes the session named by the access token's
`sid` claim. The refresh cookie never reaches that path, so the claim is the
only way to find the session. The access token only needs a valid signature:
an expired one still logs out.

A ban revokes every refresh session of the player and disconnects their
WebSockets (`player.banned` -> auth-service -> `player.session.revoked`).
While the ban lasts, GitHub login, bot login, refresh and the WebSocket
handshake all refuse the player.
Access tokens are not checked against the database, so one issued before
the ban keeps working on REST endpoints until it expires (at most 15 min).

There is no single-active-session rule: the `session:active:{player_id}` key in
`shared/redis-keymap.md` is a design that is not implemented.

## Roles and Admin Access

`players.role` is an ordered enum: `player < manager < owner`. Bots are
players with `is_bot = true` and sign in with their stored role. The JWT
carries the role at issue time, and a refresh re-reads it from the database.

- user-service admin routes (`/api/v1/admin/*`) accept the JWT role only as a
  first filter: every request re-reads the caller's role from `players` and
  refuses a caller whose current role is too low or whose row is gone or
  soft-deleted. A demotion takes effect on the next request there.
- Elsewhere (game-server `/admin/stats` and session force-close, chat-service
  message hiding, the owner-only DM read, the manager read of another
  player's mute list) the JWT role is trusted, so a demoted manager keeps
  those for at most 15 min (the access token TTL).

What each role may do to others:

- Role changes are owner-only. Nobody can demote an owner through the API
  (only directly in the database), so owners cannot demote themselves either.
  A bot can only hold the `player` role: bot-runner signs in as the bot and
  would otherwise get an elevated token.
- Bans: the caller's role must be strictly above the target's, owners can
  never be banned and nobody can ban themselves. The ban SQL enforces this
  against the stored roles too.
- Allowed emails (the GitHub login allow-list, checked on every login):
  managers can add, rewrite and remove `player` entries only; owners can
  manage any entry. A manager cannot remove an owner's entry and so lock
  them out.

### Audit trail

user-service appends its admin actions to `admin.audit_logs` (actor, action,
target, details, time), readable by managers at `GET /api/v1/admin/audit-logs`:
`ban_issued` (reason, expiry), `ban_lifted`, `report_reviewed` (resolution),
`role_changed`, `email_added`, `email_removed` and `broadcast_sent` (message,
type). The row is written after the action; a failed write is logged and
does not undo the action.

game-server and chat-service have no audit table. A session force-close
(`DELETE /api/v1/sessions/{id}`) and a hidden room message
(`DELETE /api/v1/rooms/{roomID}/messages/{messageID}`, scoped to that room)
are recorded only as structured log lines (`admin: session force-closed`,
`admin: room message hidden`) with the actor and target. An owner reading
another player's DMs is not recorded.

## WebSocket Gateway

`ws-gateway` authenticates the handshake with the `recess_session` cookie
(never a query token) and checks the `Origin` header against
`ALLOWED_ORIGINS`. When that variable is unset it accepts only same-origin
handshakes (Origin host equal to the request Host), so a page on another site
cannot open a socket that rides the visitor's cookie. Set `ALLOWED_ORIGINS` in
every deployed environment.

Room access (participant, or spectator when the room allows it) is checked
when a socket subscribes to a room, and again when the room publishes
`player_left`, `owner_changed` or a change of `allow_spectators`. A
participant socket whose player left the room, or a spectator socket once
spectators are switched off, is dropped from the room: a player socket gets a
`room_unsubscribed` event and stays open for its player channel (watching
again means a new `subscribe_room`), a dedicated room socket is closed.

One player can hold at most 16 sockets per gateway replica
(`hub.MaxConnsPerPlayer`); further handshakes get 429. Inbound frames are
capped at 512 bytes and a client whose 64-message send buffer fills is
disconnected.

## Ownership Checks (Broken Access Control prevention)

Every endpoint that takes `{playerID}` in the URL **must** verify the caller owns the resource:

```go
callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
if callerID != playerID {
    writeError(w, http.StatusForbidden, "forbidden")
    return
}
```

Rules:
- Apply on every handler where `playerID` identifies a private resource (settings, friends, DMs, unread counts)
- For room-scoped endpoints (`{roomID}`), verify participation via `store.IsRoomParticipant`
- If a resource is intentionally public (profiles, achievements), document it with a comment
- Never trust `player_id` from the request body -- always derive from `sharedmw.PlayerIDFromContext` (JWT context)

## Store-Level Authorization

Sensitive SQL queries must scope to the authorized identity:

```sql
-- GOOD: scoped to receiver
WHERE id = $1 AND receiver_id = $2

-- BAD: trusts handler-only check
WHERE id = $1
```

## Injection Prevention

- **SQL**: always parameterized queries (`$1`, `$2`). Never `fmt.Sprintf` for SQL.
- **Redis**: build keys via helper functions (`RoomChannelKey`, `PlayerChannelKey`), never from raw user input.
- **Error responses**: generic messages ("forbidden", "not found"). Never reflect user input or internal details.

## Middleware Stack

All requests go through shared middleware (`shared/middleware/`):

| Middleware | Purpose |
|-----------|---------|
| `auth.go` | JWT verification, session denylist check (`session:revoked:{sid}`, 401 `session_revoked`, 503 when Redis is unreadable), context injection (PlayerID, Username, Role, session ID, token expiry) |
| `validate.go` | JSON Schema request validation (returns 400 with structured errors) |
| `body_limit.go` | Request size limits via `http.MaxBytesReader` |
| `recoverer.go` | Panic recovery, logs stack trace, returns generic 500 |

## Traefik Security Headers

Defined in `infra/traefik/config/security.yml`:

- Content-Security-Policy (CSP)
- HSTS with preload
- X-Frame-Options: DENY
- X-Content-Type-Options: nosniff
- Referrer-Policy: strict-origin-when-cross-origin
- Robots: noindex, nofollow

## Rate Limiting

Two layers:
1. **Traefik** -- per-service, per-IP rate limits (configured via labels in
   docker-compose). This is the only limit on `/auth/*`, including
   `/auth/bot-login`.
2. **Redis** -- sliding window rate limiter (Lua script) in game-server, global
   and for game moves. The `rl:auth:` namespace in `shared/redis-keymap.md` is
   not implemented.

See [api/routing.md](api/routing.md) for per-service rate limit values.
