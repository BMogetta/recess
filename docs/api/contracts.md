# Service Contracts

This document summarizes how services communicate. The full contract map with versioning rules lives in `shared/contracts.md`.

## JSON Schema (REST DTOs)

JSON Schema is the **single source of truth** for all API request/response types shared between Go and TypeScript.

```
shared/schemas/*.json  -->  Go: embedded + validated at runtime (middleware)
                       -->  TS: Zod schemas + inferred types (generated)
```

### Schema File Conventions

- Endpoint schemas: `{verb}_{noun}.{request|response}.json` (e.g., `create_room.request.json`)
- Shared types: `defs/{type_name}.json` (e.g., `defs/game_session.json`)
- Title field: PascalCase (e.g., `"title": "CreateRoomRequest"`)
- References: `{ "$ref": "defs/game_session.json" }`
- No `DTO` suffix -- use domain names

### Adding a New Endpoint

1. Create `shared/schemas/{verb}_{noun}.request.json` and/or `.response.json`
2. Create shared types in `shared/schemas/defs/` if needed
3. Run `make gen-types` to regenerate `frontend/src/lib/schema-generated.zod.ts`
4. Backend: add `validate("{verb}_{noun}.request")` middleware in the router
5. Frontend: use `validatedRequest(schema, path, init)` for the response

### Validation Rules

- **Backend requests**: all POST/PUT/DELETE with a body must have a JSON Schema + `validate()` middleware. Returns 400 with structured errors on failure. Each service's `TestBodyRoutesAreValidated` walks its router package and fails on a write route without it; routes that read no body are listed in that test's `bodilessRoutes`.
- **Ownership**: each service's `TestPlayerRoutesCheckOwnership` calls every route with a player path parameter (`/players/{playerID}`, `/players/{id}`) as another player and fails unless it answers 403 before reading the body or the store; public routes are listed with their reason in that test's `openPlayerRoutes` (helper: `shared/middleware/ownershiptest`).
- **Frontend responses**: use `validatedRequest()` with the Zod schema. Throws `SchemaError` on mismatch (loud in dev, generic in production).
- **Frontend requests**: not validated at runtime. TypeScript enforces shape at compile time, backend validates at runtime.

### Idempotency keys

Writes a client may retry after a timeout accept an optional `Idempotency-Key` header (1 to 255 visible ASCII characters; the frontend sends a UUID): `POST /api/v1/rooms`, `POST /api/v1/rooms/join` and `POST /api/v1/sessions/{id}/move` (game-server), `POST /api/v1/players/{id}/friends/{targetId}` (user-service) and `POST /api/v1/players/{id}/dm` (chat-service).

- The first request runs; a 2xx response is stored for 24 hours, scoped to the caller from the JWT.
- A retry with the same key, method, path and body gets the stored status and body with `Idempotent-Replayed: true`, without running the write again.
- The same key with another method, path or body answers 422 `{"error":"idempotency_key_reused"}`; a retry while the first request still runs answers 409 `{"error":"idempotency_key_in_progress"}` with `Retry-After: 1`; a malformed key answers 400 `{"error":"invalid_idempotency_key"}`.
- A non-2xx answer is not stored, so a retry runs again. Without the header, or while Valkey is unavailable, the write runs as before.

`sharedmw.Idempotency` implements it; wrap a route with it last in the chain, after rate limiting and validation. Storage: `idem:` in `shared/redis-keymap.md`. The frontend adds the header with `withIdempotencyKey` (`src/lib/api.ts`), one key per user action, and `request()` sends such a write again with the same key once after a network error, a 502 or 504, and up to four times (honouring `Retry-After`, at most 2s each) while it answers 409 in progress.

## Protobuf (gRPC)

Proto definitions live in [`shared/proto/`](../../shared/proto/). Regenerate stubs with `make gen-proto`. The proto files are the source of truth; this table lists their RPCs, and [`shared/contracts.md`](../../shared/contracts.md) covers callers and versioning.

| Proto package | Service | Served by | RPCs |
|--------------|---------|-----------|------|
| [`rating.v1`](../../shared/proto/rating/v1/rating.proto) | RatingService | rating-service (`:9085`) | GetRating |
| [`user.v1`](../../shared/proto/user/v1/user.proto) | UserService | user-service (`:9082`) | CheckBan, AcceptFriendRequest, DeclineFriendRequest, GetPresenceVisibility, CanInviteToGame, CanSendDirectMessage, GetAvatars, ListActivityFriends |
| [`lobby.v1`](../../shared/proto/lobby/v1/lobby.proto) | LobbyService | game-server (`:9080`) | CreateRankedRoom, CancelRankedRoom |
| [`game.v1`](../../shared/proto/game/v1/game.proto) | GameService | game-server (`:9080`) | StartSession, IsParticipant, GetRoomPlayers |

## Async events (Streams, Asynq, Pub/Sub)

Services exchange async messages over three Redis-backed transports: Redis Streams for fan-out to consumer groups, Asynq for point-to-point tasks, and Redis Pub/Sub where every replica must see each message. Payload structs live in [`shared/events/`](../../shared/events/). Stream and channel names follow `{domain}.{entity}.{verb}`.

Every payload carries an `event_id` (UUID) for idempotency. [`shared/contracts.md`](../../shared/contracts.md) is the full map of streams, tasks, queues and channels with their producers and consumers; [architecture.md](../architecture.md) has the summary table.
