# API Routing

All traffic from the frontend goes through **Traefik** (reverse proxy) on port 80. Services are never called directly -- Traefik routes requests based on path patterns and priorities.

## Route Table

Routes are evaluated by priority (highest wins). When multiple routes match, the highest priority takes precedence.

| Priority | Path Pattern | Service | Port |
|----------|-------------|---------|------|
| 200 | `/otlp/*` | otel-collector | 4318 |
| 150 | `/ws/*` | ws-gateway | 8084 |
| 100 | `/auth/*` except `/auth/bot-login` | auth-service | 8081 |
| 100 | `/flags`, `/flags/*`, rewritten to `/api/frontend/*` (read-only frontend API, file provider) | Unleash | 4242 |
| 50 | `/api/v1/players/search`, `/api/v1/players/{id}/{profile,friends,block,blocks,mute,mutes,achievements,report,feedback,settings}` (prefix match, so `profile/avatar` too), `/api/v1/admin/{players,allowed-emails,bans,reports,feedback,broadcast,audit-logs}` | user-service | 8082 |
| 50 | `/api/v1/rooms/{id}/messages`, `/api/v1/players/{id}/dm`, `/api/v1/dm/*` | chat-service | 8083 |
| 50 | `/api/v1/ratings/*`, `/api/v1/players/{id}/ratings/*` | rating-service | 8085 |
| 50 | `/api/v1/players/{id}/notifications`, `/api/v1/notifications/*` | notification-service | 8086 |
| 50 | `/api/v1/queue/*` | match-service | 8087 |
| 50 | `/api/v1/presence/*` | ws-gateway | 8084 |
| 10 | `/api/*` (catchall) | game-server | 8080 |
| 1 | `/` (catchall) | frontend | 3000 |

Host-based routes:

| Host | Service |
|------|---------|
| `${GRAFANA_HOST}` (default: `grafana.localhost`) | Grafana |
| `${UNLEASH_HOST}` (default: `unleash.localhost`) | Unleash (`unleash.localhost` also routes unless `ENV=production`) |

## Middleware

All HTTP routes go through:

- **security-headers** -- CSP, HSTS, X-Frame-Options, nosniff (defined in `infra/traefik/config/security.yml`)
- **Per-service rate limits** -- configured via Traefik labels in `docker-compose.services.yml`, one budget per visitor: each keys on `Cf-Connecting-Ip` (`sourceCriterion.requestHeaderName`), which Cloudflare sets behind the tunnel. Requests without the header (local runs) share one budget per route. `make test-routing` fails on a rate limit without it.

| Service | Rate Limit (avg/burst) |
|---------|----------------------|
| auth-service | 20 / 20 |
| game-server | 100 / 50 |
| user-service | 60 / 30 |
| chat-service | 60 / 30 |
| rating-service | 60 / 30 |
| notification-service | 60 / 30 |
| match-service | 20 / 30 |
| ws-gateway (`/ws`) | 30 / 50 |
| ws-gateway (`/api/v1/presence`) | 30 / 30 |
| Unleash (`/flags`) | 20 / 30 |
| otel-collector (`/otlp`) | 10 / 30, fixed |

`/otlp` (monitoring profile) also caps request bodies at 2 MiB with a
`buffering` middleware (larger bodies get 413); `make test-routing` checks it
when the collector runs.

Limits are per client IP, overridable with `RATE_LIMIT_AVG` / `RATE_LIMIT_BURST`.

## Internal Endpoints

Service `/metrics`, `/healthz` and `/readyz` endpoints have no Traefik route
(a request for them on port 80 falls through to the frontend catchall).
`/auth/bot-login` is left out of the auth-service route: bot-runner calls
auth-service directly on the internal network (`AUTH_SERVICE_URL`), and
auth-service answers 404 to any bot-login request that carries proxy headers
(`X-Forwarded-For` and friends), so it stays internal even if a route is
published by mistake. `make test-routing` asserts it is not reachable on
port 80. Traefik's
own Prometheus metrics are served on the internal `metrics` entrypoint
(`:8082`), which is not published; Prometheus scrapes it over the monitoring
network. `make test-routing` asserts that `/metrics` on port 80 does not
return them.

## WebSocket Routes

WebSocket connections use sticky sessions for multi-instance deployments:

- `/ws/rooms/{roomId}` -- game events broadcast to a room
- `/ws/players/{playerId}` -- direct player notifications (queue status, DMs, friend requests)

## Verifying Routes

```bash
make up-app
make test-routing    # hits each route and checks it reaches the right service
```

CI runs the same script in the E2E workflow (`Playwright E2E (1/2)` job), against
the test stack that job already starts: once before Playwright with the
development routing rules, and once after it with the production ones. The
second run recreates only traefik and unleash with `ENV=production` and a custom
`UNLEASH_HOST`, so it checks that `unleash.localhost` no longer reaches Unleash and that
only `UNLEASH_HOST` reaches Unleash. The script reads both values from the
running traefik container. The script also checks the response headers on `/`, `/lobby` and an API route: `X-XSS-Protection: 0`, a single `Cache-Control` and no `Expires` on the app page, and long-lived caching on a hashed asset. The production step runs only when the steps before it passed, because recreating traefik and unleash drops their logs. Changing `scripts/test-routing.sh` starts the E2E
workflow like any other stack input.

## Adding a New Route

When adding or modifying Traefik routes:

1. Add labels in the service definition (`docker-compose.services.yml`)
2. Update `scripts/test-routing.sh` with the new route
3. Run `make test-routing` to verify
