# Getting Started

## Prerequisites

- [Make](https://www.gnu.org/software/make/)
- [Docker](https://docs.docker.com/get-docker/) with `docker compose`
- [Go](https://go.dev/dl/) 1.25+
- [Node.js](https://nodejs.org/) 22+
- [jq](https://jqlang.github.io/jq/download/)

For code generation (`make gen-types`, `make gen-proto`):
- [protoc](https://grpc.io/docs/protoc-installation/) + `protoc-gen-go` + `protoc-gen-go-grpc`

## Setup

```bash
git clone <repo-url> && cd recess
make setup                 # verify tools + install frontend deps
cp .env.example .env       # then fill in required values
```

### Environment Variables

The `.env` file controls all secrets and configuration. Required values:

| Variable | How to get it |
|----------|---------------|
| `GITHUB_CLIENT_ID` | [GitHub OAuth App](https://github.com/settings/developers) (not needed in test mode, see below) |
| `GITHUB_CLIENT_SECRET` | Same OAuth app (not needed in test mode) |
| `JWT_SIGNING_KEY`, `JWT_PUBLIC_KEYS`, `AUTH_KEY_SEED` | `make gen-keys` (writes a local keypair and seed into `.env`) |
| `OWNER_EMAIL` | Your GitHub primary email (first-run allowlist) |

The GitHub OAuth pair is optional in test mode (`make up-test`, or
`TEST_MODE=true`): auth-service starts without it, GitHub login answers 503
and players sign in through `/auth/test-login`. Test mode needs `ENV` set to
`development` (the `.env.example` value) or `test`: with any other `ENV`,
every service refuses to start.

All other variables have sensible defaults for local development. See `.env.example` for the full list with comments.

### Database Passwords

| Variable | Purpose |
|----------|---------|
| `POSTGRES_PASSWORD` | Superuser (`postgres`): runs the migrations and owns the schema; admin tooling only (`make seed-test`, pg-backup, pgbouncer's auth lookup) |
| `RECESS_DB_PASSWORD` | Default password of the six service login roles (`game_server`, `auth_service`, `user_service`, `chat_service`, `rating_service`, `notification_service`) |
| `<SERVICE>_DB_PASSWORD` | Optional own password for one service role, e.g. `GAME_SERVER_DB_PASSWORD` |
| `UNLEASH_DB_PASSWORD` | Feature flags user, owns the `unleash` database |

Each service connects as its own login role, a member of the service's group role, which reaches only the tables that service uses (`shared/db/README.md`). The roles are created on first Postgres startup: the unleash user by `shared/db/migrations/000_init-databases.sh`, the service login roles by `998_grant_permissions.sh` after the migrations. A volume created before the per-service roles has none of them: run `make reset` once. A migration added after a volume was created is applied with `make migrate` (keeps the data); `make reset` is the fallback (`docs/infrastructure/docker.md`, "Database Initialization").

## Running the Project

```bash
make up          # postgres + redis + all eight Go services (no proxy, no frontend)
make up-app      # + traefik + frontend + unleash
make up-all      # + full observability stack (Grafana, Tempo, Loki, Prometheus)
make up-prod     # + PgBouncer + pg-backup + cloudflared (production profile)
```

Everything goes through Traefik on port 80. Open `http://localhost` to access the frontend.

## MCP servers for Claude Code

`.mcp.json` declares four MCP servers for Claude Code: `grafana` (dashboards, Prometheus, Loki, Tempo), `postgres` (read-only `claude_mcp_ro` role), `redis` (read-only `claude-mcp` ACL user, `redis-mcp-server`) and `recess-game` (`tools/mcp-game`). Claude Code expands `${VAR}` in `.mcp.json` only from its own process environment, so start it with `make claude`, which loads `.env` first. A plain `claude` works only for the servers that rely on defaults (Postgres and Redis dev passwords).

```bash
make setup               # once: installs tools/mcp-game and pre-fetches the uvx/npx servers
make up-all              # the stack with Grafana
make mcp-setup           # prepares .env and checks every backend
make claude              # Claude Code with .env loaded
```

- `make mcp-setup` works against the running stack. It runs `make grafana-mcp-token`, adds `CLAUDE_MCP_RO_PASSWORD` and `REDIS_PASSWORD_CLAUDE_MCP` to `.env` with the dev defaults when they are missing (existing values are never changed), runs `npm install` in `tools/mcp-game` when `node_modules` is missing, and then reports `ok` or `missing` for Grafana (API with the token), Postgres (login as `claude_mcp_ro` on `127.0.0.1:55432`), Redis (AUTH as `claude-mcp` on `127.0.0.1:56379`) and the app (`http://localhost`). Without a local `psql` or `redis-cli` it runs them inside the `postgres` and `redis` containers. It never prints a secret, exits non-zero while a backend is missing and ends by pointing you to `make claude`.
- `make setup` also downloads the servers once. Without it the first `uvx`/`npx` download can outlast Claude Code's 30 s connect timeout and the server shows as failed until the next start. It needs `uvx` (`brew install uv`).
- `make grafana-mcp-token` (run by `make mcp-setup`, or alone) uses `GRAFANA_ADMIN_PASSWORD` from `.env` (Grafana's dev default `admin` when unset), writes `GRAFANA_MCP_TOKEN` without printing it and keeps a working token on re-runs (`FORCE=1` mints a new one). Restart Claude Code afterwards.
- Postgres and Redis passwords default to the dev values of `.env.example` (`CLAUDE_MCP_RO_PASSWORD`, `REDIS_PASSWORD_CLAUDE_MCP`); set them in `.env` when you changed them.
- The Redis server reads its credentials from the environment, so the password is neither in its arguments nor in its logs.

## Production Deploy

Production goes online behind a Cloudflare Tunnel: no open ports (Traefik's 80 and 443 bind to loopback), no public IP. `make up-prod` starts the `cloudflared` connector alongside the rest of the stack; the connector dials Cloudflare over outbound 443 and routes your configured public hostname to `traefik:80`.

Setup is a one-time Cloudflare dashboard step (tunnel + public hostname pointing at `http://traefik:80`) plus setting `CLOUDFLARE_TUNNEL_TOKEN` in `.env`. The Makefile fails fast if the token is empty. Full walkthrough: [`docs/infrastructure/docker.md`](infrastructure/docker.md#production-profile).

### Useful Commands

```bash
make down        # stop all services
make reset       # hard reset (wipes volumes, images, networks)
make migrate     # apply new DB migrations to the running local database
make ps          # show running containers
make logs        # tail logs for all services
make lint        # golangci-lint (every Go module) + Biome check, same as CI
```

## Running Tests

### Unit Tests

```bash
# All Go tests (every go.work module; the repo root is not a module)
make test-go

# Specific package
go test ./services/game-server/internal/domain/runtime/...

# Frontend (Vitest)
cd frontend && npm test
```

### E2E Tests (Playwright)

```bash
make up-test           # start in test mode (TEST_MODE=true)
make seed-test         # create 30 test players -> frontend/tests/e2e/.players.json
make test              # run all Playwright tests
make test-one NAME="partial test name"
make test-ui           # interactive Playwright UI
make clean-test        # remove auth state + player fixtures
```

See [testing.md](testing.md) for details on test architecture and conventions.

## Code Generation

```bash
make gen-types    # JSON Schema -> Zod schemas + TypeScript types
make gen-proto    # .proto -> Go stubs (gRPC)
```

Run `make gen-types` after modifying `shared/schemas/*.json`.
Run `make gen-proto` after modifying `shared/proto/*/v1/*.proto`.
