# recess-mcp-game

Local MCP server that exposes the recess HTTP API as tools for Claude Code.
An agent can create a room, add bots, start and play any game to the end
(simultaneous phases included), read history and stats, use the ranked
queue, load scenario fixtures and switch between seeded players, all
against the local test stack and without a browser.

## Prereqs

- Dev stack running with `TEST_MODE=true` (`make up-test`):
  - `auth-service` exposes `/auth/test-login`.
  - `game-server` has `ALLOW_DEBUG_SCENARIOS=true` (automatic under the dev
    override), for the scenario tools.
- `make seed-test` has been run at least once: the MCP reads
  `frontend/tests/e2e/.players.json` to find the player to sign in as.
- Node 20+ (the MCP SDK needs it).

Neither has to be true when Claude Code starts: the server connects first
and signs in on the first tool call, so a stack started (or seeded) later
needs no restart. Until then tools answer an error that says what is
missing; `status` shows it.

## Install

```bash
cd tools/mcp-game
npm install
```

## Configure Claude Code

The MCP config ships committed in `.mcp.json` at the repo root (alongside
the Grafana, Postgres and Redis MCPs), so any collaborator who clones the
repo and runs `make setup` + seed gets it for free. It runs
`tools/mcp-game/node_modules/.bin/tsx`, the version pinned in this
package's lockfile, so `npm install` here (part of `make setup`) must have
run. The player is resolved from the seeded JSON: no per-user setup.

On first launch of Claude Code in the repo, you'll be prompted to approve
the new MCP servers — tick `recess-game` to enable it.

Restart Claude Code from inside the repo directory; the tools below become
available in the next session.

### Choosing the player

By default the MCP signs in as `player1_id` from the seed. `login_as`
switches at runtime (a UUID, a seed key such as `player2_id`, or `player2`
for short), for example to play a second seat of the same room. To change
the default:

- `RECESS_PLAYER_KEY=player28_id` → pick a different seeded player by key
  (e.g. `player28_id` for the admin slot, `player24_id` for `bot_easy_1`).
- `RECESS_PLAYER_ID=<uuid>` → explicit UUID, bypasses the seed file
  entirely.

Put the override in `.claude/settings.local.json` (gitignored) so it
doesn't leak into shared config:

```json
{
  "mcpServers": {
    "recess-game": {
      "env": {
        "RECESS_PLAYER_KEY": "player28_id"
      }
    }
  }
}
```

## Tools

| Tool | Purpose |
|------|---------|
| `status` | Base URL, the player the tools act as, whether it is signed in, and `/auth/me`. |
| `login_as` | Switch to another seeded player (UUID or seed key). |
| `list_games` | All games registered on the server. |
| `describe_moves` | Move payloads of a game, the "Legal actions" section of its `docs/games` file and its state schema (`shared/schemas/defs/<game>_state.json`). |
| `list_bot_profiles` | Bot profiles `add_bot` accepts. |
| `create_room` | Create a room (`solo` for one seat, for games with solo support). |
| `get_room` | A room: players, settings, `active_session_id`. |
| `join_room` / `leave_room` | Join a room by code, leave a room. |
| `add_bot` | Add a bot to your room, with an optional profile. |
| `start_game` | Start your room's game; answers the session. |
| `ready` | Mark yourself ready; the first turn starts once every human is ready. |
| `get_session` | Session, state as you see it, result, and `phase` in a simultaneous phase. |
| `apply_move` | Submit a move, with the optional simultaneous `phase`. |
| `surrender` | End a session immediately. |
| `rematch` | Vote for a rematch of a finished session. |
| `get_session_history` / `get_session_events` | Moves and event log of a session. |
| `list_player_sessions` | Active sessions for a player (defaults to you; another player needs a manager or owner account). |
| `list_player_matches` / `get_player_stats` | Finished matches and stats (totals, or per game with `by_game`). |
| `queue_join` / `queue_leave` / `queue_status` / `queue_accept` / `queue_decline` | Ranked matchmaking (match-service). |
| `list_scenarios` / `load_scenario` / `load_state` | Debug fixtures and raw state overrides (`ALLOW_DEBUG_SCENARIOS`). |

### How the client behaves

- Sessions: the first call signs in through `/auth/test-login`. A 401 (the
  15-minute access token expired, or the session was revoked) refreshes
  through `/auth/refresh`, or signs in again when the refresh is refused,
  then retries the request once. Concurrent calls share one refresh, since
  presenting the same refresh token twice reads as token reuse and revokes
  the session.
- Errors come back as `{ status, retry_after_secs?, body }`.
  `retry_after_secs` is the `Retry-After` of a 429 (rate limits, queue
  cooldowns) or of a 409 from an idempotency key still in progress.
- `apply_move`, `create_room` and `join_room` send an `Idempotency-Key`. A
  failed `apply_move` returns its key; pass it back as `idempotency_key` to
  retry a move whose answer was lost without playing it twice.
- Simultaneous phases: `get_session` answers `phase` (`phase_id`,
  `players`, `committed`, `pending`). Each pending player sends one move
  with `phase: phase.phase_id`; use `login_as` to commit for a second human
  seat.

## Development

```bash
npm run typecheck   # tsc --noEmit (TypeScript 7)
npm test            # node:test via tsx, fetch mocked, no stack needed
```

`src/index.ts` boots over stdio, `src/player.ts` resolves the player from
the environment or the seed, `src/client.ts` is the cookie-backed HTTP
client (sign-in, refresh, errors), `src/moves.ts` holds the per-game move
reference and `src/server.ts` registers the tools. The tests drive the
tools through an in-memory MCP client with a fake `fetch` and assert the
HTTP requests they build; the `describe_moves` tests read the real
`docs/games` files and state schemas, and fail when a game in
`shared/schemas/defs/game_id.json` has no move reference. CI runs both
commands in the `MCP game tool` job whenever `tools/mcp-game` changes.

A new game needs an entry in `GAME_MOVES` (`src/moves.ts`) with the
payload shapes from its engine's `parseAction` comment.

## Typical flow

1. "Play a game of borderwatch against a hard bot and tell me how it went."
2. Claude runs `describe_moves` → `create_room` → `add_bot` → `start_game`
   → `ready`, then loops `get_session` → `apply_move` until
   `session.finished_at` is set, and reads `get_session_history`.
3. For a specific position: `list_player_sessions` → `load_scenario` →
   `get_session` → `apply_move`.

## Security

- Auth uses `/auth/test-login`, which is 404 when `TEST_MODE=false`. Pointed
  at production, every tool fails on its first call.
- `ALLOW_DEBUG_SCENARIOS` gates the state-override routes on game-server and
  is similarly dev-only. Production images built via `make up-prod` never
  set it.
- The MCP runs locally, speaks to your local stack; no external exposure.

## Troubleshooting

- `test-login failed (404)` — auth-service isn't in TEST_MODE. Check
  `docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' $(docker compose ps -q auth-service) | grep TEST_MODE`
  (the image has no shell, so `docker compose exec` cannot run `env`).
- `404` on `/games/:id/scenarios` — game-server doesn't have
  `ALLOW_DEBUG_SCENARIOS=true`. Bounce it with
  `docker compose up -d --no-deps game-server` after verifying the override
  sets it.
- `No seed file`: run `make seed-test` (after `make up-test`); no restart
  is needed.
- Empty session list: create one with `create_room` and `start_game`.
