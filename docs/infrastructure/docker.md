# Docker Infrastructure

Everything runs in Docker Compose. Services are organized into profiles so you can start only what you need.

## Profiles

| Command | What starts |
|---------|-------------|
| `make up` | postgres + redis + all eight Go services |
| `make up-app` | + traefik + frontend + unleash |
| `make up-all` | + observability stack (OTel, Tempo, Loki, Prometheus, Grafana) |
| `make up-prod` | + PgBouncer + pg-backup + cloudflared |
| `make up-openbao` | `make up-app` + OpenBao, with auth-service signing in OpenBao transit |

| Profile | Services |
|---------|----------|
| (none) | postgres, redis, game-server, auth-service, user-service, chat-service, ws-gateway, rating-service, match-service, notification-service |
| `app` | traefik, frontend, unleash, unleash-seeder |
| `monitoring` | otel-collector, tempo, loki, prometheus, grafana |
| `production` | pgbouncer, pg-backup, cloudflared |
| `openbao` | openbao, openbao-init (only with `docker-compose.openbao.yml`, which also switches auth-service to `JWT_SIGNER=openbao-transit`) |

The base profile starts every Go service on purpose: game-server alone is not
usable without auth-service (login) and user-service (profiles). `make up` is
the whole backend without the proxy and frontend, not a light stack. Without
the `app` profile nothing is reachable through Traefik, and the services run
with feature flags at their defaults because Unleash is not up.

## Compose Files

| File | Purpose |
|------|---------|
| `docker-compose.yml` | Core data layer (postgres, redis) + game-server + traefik + frontend |
| `docker-compose.services.yml` | All backend microservices + unleash + production services |
| `docker-compose.monitoring.yml` | Full observability stack + network definitions |
| `docker-compose.override.yml` | Development overrides |
| `docker-compose.openbao.yml` | Opt-in OpenBao transit signer for auth-service (`make up-openbao`; docs/security.md, "Trying it locally") |

## Base images

| Image | Build stage | Runtime stage |
|-------|-------------|---------------|
| Go services (`services/*/Dockerfile`) | `golang:<minor>-alpine`, pinned by the digest of its multi-arch index | `gcr.io/distroless/static-debian13:nonroot`, pinned by the digest of its multi-arch index |
| E2E seed tool (`tools/seed-test`) | `golang:<minor>-alpine` (tag only, not pinned) | `gcr.io/distroless/static-debian13:nonroot`, pinned by the digest of its multi-arch index |
| Frontend | `node:<major>-alpine` | `nginx:alpine` (nginx runs its own workers and needs writable cache dirs) |
| Migrations (`shared/db`) | `migrate/migrate` (binary only) | `alpine` (the entrypoint is a shell script that runs `migrate` and `psql`) |

Digest-pinned images (`<image>:<tag>@sha256:<digest>`) are bumped by the
Dependabot `docker` entries in `.github/dependabot.yml`, one per Dockerfile
directory, checked weekly (new versions also wait out a 7-day cooldown).
When the tag is republished (for example `golang:1.27-alpine` after a Go
patch release or an Alpine base rebuild) Dependabot moves the digest; when a
newer tag exists (`1.28-alpine`) it moves the tag and the digest together.
The Go builder therefore follows the latest patch of the pinned minor, up to
a week or two behind the upstream release, which is why CI's govulncheck
jobs scan with the latest patch of `go.work`'s minor. Nothing ties a new
minor tag to `go.work`: land a `golang:<next minor>` Dependabot PR together
with the `go.work` bump, not on its own.

The Go runtime base is distroless static because:

- the binaries are built with `CGO_ENABLED=0`, so they need no libc, only CA
  certificates and tzdata, which the image ships;
- there is no shell, package manager, `wget` or BusyBox, so an attacker with
  code execution has no tools to work with and image scans report almost no
  OS packages (Alpine images needed an `apk upgrade` on every build to keep
  Trivy green);
- the `nonroot` variant runs as uid/gid 65532. The Dockerfiles set
  `USER 65532:65532` numerically, so Kubernetes `runAsNonRoot` can verify it.
  The cluster's pod security context may still pin another uid; the binary is
  world-executable, so any non-root uid works.

Consequences:

- Compose healthchecks cannot run a shell or `wget`. Each service binary has a
  `healthcheck` mode (`shared/health.ExitIfHealthcheck`): `<binary path>
  healthcheck` GETs `/healthz` on its own listen address (the same
  `ADDR`/`HTTP_ADDR` variable the server uses) and exits 0 on 200, 1
  otherwise. Compose calls it in exec form with the path the Dockerfile
  copies the binary to (`/bin/...` for most services, `/app/...` for
  rating-service, match-service and notification-service):
  `test: ["CMD", "/bin/auth-service", "healthcheck"]`. Kubernetes probes use
  `httpGet` and are unaffected.
- `docker compose exec <service> sh` (or `env`, `ls`) does not work. Inspect
  configuration with `docker compose config <service>` or `docker inspect`,
  and debug a running container with a sidecar that shares its namespaces,
  for example
  `docker run --rm -it --pid container:<id> --network container:<id> busybox`.
  In Kubernetes, use `kubectl debug -it <pod> --image=busybox --target=<container>`
  (an ephemeral container) instead of `kubectl exec`.

## Image builds

The Go service images build from the repository root (context `.`), the
frontend from `frontend/`.

- `go mod download` stays a normal layer, so the CI layer caches (`type=gha`
  in `cd.yml`, `release.yml` and `e2e.yml`) keep the downloaded modules. A
  cache mount there would not be exported and every CI build would download
  them again.
- `go build` runs with a BuildKit cache mount on the Go build cache, with the
  same id (`recess-go-build`) in every service Dockerfile. One builder
  compiles the shared dependencies once and every other service reuses them;
  a code change recompiles only the packages it touches. Cache mounts live in
  the local builder only and are not part of the CI layer cache.
- Binaries are built with `-trimpath -ldflags="-s -w"`: no build-host paths,
  no symbol table or DWARF. Stack traces, pprof profiles and the module build
  info that image scanners read still work (they use the pclntab and the
  build info section, which stay).
- The root `.dockerignore` keeps tests (`*_test.go`, `testdata`), Markdown,
  `docs/`, `frontend/` and `shared/db/migrations` / `seeds` out of the Go
  build context. Nothing in a service build reads them (no `go:embed` or
  `COPY` names them), so a test, doc or migration change in `shared/` does
  not rebuild the service images. A new `go:embed` of one of those paths
  needs its exclusion removed. The migration image builds from `shared/db`
  with its own `.dockerignore`.
- The frontend `npm ci` runs with a cache mount on npm's download cache
  (`recess-npm`), so a lockfile change only fetches the packages that changed.

## Networks

Three isolated networks control which services can communicate:

```
data_network         postgres, redis, game-server, all services needing DB/cache
                     Isolated from external traffic.

app_network          traefik, all services, frontend, otel-collector, grafana
                     Traefik routes to any service on this network.

monitoring_network   otel-collector, tempo, loki, prometheus, grafana, traefik
                     Internal observability wiring.
```

Services that need both DB access and Traefik routing (most backend services) are on both `data_network` and `app_network`.

## Volumes

| Volume | Purpose |
|--------|---------|
| `postgres_data` | PostgreSQL data, mounted at `/var/lib/postgresql` (PGDATA is `19/docker` inside it) |
| `valkey_data` | Valkey append-only file (the `redis` service) |
| `traefik_certs` | TLS certificates |
| `pg_backups` | Daily Postgres backups (production only) |
| `tempo-data` | Trace storage |
| `loki-data` | Log storage |
| `prometheus-data` | Metrics storage |
| `grafana-data` | Grafana dashboards and config |
| `openbao_state` | Local OpenBao init output (unseal key, root token), `openbao` profile only |
| `openbao_token` | auth-service's OpenBao token, `openbao` profile only |

## PostgreSQL version

Postgres 19 (`postgres:19-alpine`, pinned by multi-arch index digest), the newest stable major. The rebuilt cluster's data tier is planned on the latest major, so the code is tested on 19 first: local compose, testcontainers (`shared/testutil/pgtest.go`) and CI all run it. Until the cluster runs 19 too, a migration that passes here can still fail on an older cluster server; `PG_IMAGE=postgres:<major>-alpine make check-migrations` checks the chain against another major. All of them use one image: `TestPGImageMatchesCompose` in `shared/testutil` fails if testcontainers drifts from `docker-compose.yml`, and `make check-migrations` reads the image from `docker-compose.yml`. The migrator image installs the matching `postgresql19-client`, and `pg-backup` uses the `:19` tag because `pg_dump` must be at least the server major.

Since Postgres 18 the official image keeps PGDATA in a per-major subdirectory (`/var/lib/postgresql/19/docker`), so the volume mounts at `/var/lib/postgresql`. A `postgres_data` volume created by an older major makes the container exit at startup ("Error: in 18+, these Docker images are configured to store database data in a format..."), so services waiting on its healthcheck never start. Run `make reset` once (alpha data is disposable).

The digests do not move on their own (Dependabot does not watch compose files or the Go constant). To take a 19.x patch release, resolve the new `19-alpine` index digest, update `docker-compose.yml` and `pgImage` together, and bump the `pg-backup` digest for `:19`.

## Redis server: Valkey

The `redis` service runs Valkey 9 (`valkey/valkey:9-alpine`, pinned by multi-arch index digest), the newest stable major, instead of `redis:7-alpine`. The rebuilt cluster plans Valkey for its Redis tier, so the code is tested on it first. Local compose, testcontainers (`shared/testutil/redistest.go` and the ACL server in `redisacl.go`) and CI (the Go test jobs and the E2E stack) all run the same image; `TestRedisImageMatchesCompose` in `shared/testutil` fails if testcontainers drifts from `docker-compose.yml`. The service name, `REDIS_URL`, and the `shared/redis` package keep the Redis name (the docs call the server Valkey): Valkey speaks the same protocol and go-redis, Asynq and the services connect to it unchanged.

What was checked against Valkey 9.2:

- go-redis v9.24 (RESP3 `HELLO`, `CLIENT SETINFO`) and Asynq v0.26 (its Lua scripts, the server heartbeat, the inspector) work unchanged; neither checks the server name or version.
- Redis Streams (`XGROUP CREATE ... MKSTREAM`, `XREADGROUP`, `XAUTOCLAIM`, `XACK`, `XPENDING`, `XINFO GROUPS`) and the Lua scripts (rate limiter token bucket, matchmaking queue) behave the same.
- The ACL users in `shared/redis-keymap.md` apply as written: selectors and `%R~` work, and `reset` still grants every database (`alldbs`), so the database-level ACL rules Valkey 9 added change nothing. Valkey 9 does not implement `CLIENT MAINT_NOTIFICATIONS`, which go-redis sends on RESP3 connections, and answers it as an unknown subcommand before the ACL check, as Redis 7 did, so it needs no grant.
- The server runs with `--appendonly yes`, `--maxmemory 200mb` and `--maxmemory-policy noeviction`, as the cluster does. It holds Asynq queues (turn timers, match expiry, audit tasks, bot activations), stream consumer groups, the session denylist and idempotency records, and an evicting policy drops any of them under memory pressure: a turn timer disappears and the game stalls, a stream loses its consumer group, a revoked session is accepted again. Asynq requires `noeviction`. At the cap the server refuses writes with an OOM error that the caller sees, instead of losing data silently. Every key is capped or expires (streams and their DLQs at `MAXLEN ~10000`, Asynq archives at 10k tasks per queue, everything else on a TTL, see `shared/redis-keymap.md`), which bounds the dataset near 100mb at worst, so the 200mb cap leaves twice that. The container limit (320M) sits above the cap by the AOF rewrite fork's copy-on-write pages, client buffers and fragmentation, so a full dataset gets refused writes rather than an OOM kill. The local Prometheus has no Redis exporter, so there is no memory alert; `valkey-cli --user admin --pass "$REDIS_PASSWORD" info memory` shows `used_memory` against `maxmemory`. The healthcheck runs `valkey-cli` as the `admin` user.
- Every service connects as its own ACL user and the default user is off. The compose entrypoint is `infra/redis/start.sh` (under the image's `tini`): it renders `infra/redis/users.acl` (mounted read-only) to `/tmp/valkey-users.acl` with each user's password from `REDIS_PASSWORD_<USER>` filled in, then hands over to the image entrypoint with `valkey-server --aclfile ...`, so the server still drops root (the image entrypoint only does that for a command named `valkey-server`). `REDIS_PASSWORD` is the `admin` user's, for operators only (`valkey-cli --user admin --pass "$REDIS_PASSWORD"`). The Redis MCP server in `.mcp.json` connects as the read-only `claude-mcp` user (`REDIS_PASSWORD_CLAUDE_MCP`). Users, permissions and the test that keeps the file equal to the documented lines: "ACL users" in `shared/redis-keymap.md`. The aclfile is rendered on every start, so changed rules need only a restart of the `redis` container. A restart of the existing container (`docker restart redis`, or Docker or Colima restarting) is supported: start.sh deletes the previous rendered file first, because root cannot reopen a file owned by `valkey` in the sticky `/tmp` on hosts with `fs.protected_regular` set. `make check-redis-restart` (CI job Validate Compose) restarts a standalone container of the pinned image and checks it answers. A new user also needs its `REDIS_PASSWORD_<USER>` in the `redis` service `environment` (and `.env`) and a recreate (`docker compose up -d redis`): without it start.sh stops the container.
- Valkey 9 refuses RDB format 12, which Redis 7.4 writes, under its default `rdb-version-check strict`, so the data volume is a new one (`valkey_data`). The old `redis_data` volume is no longer declared, so `make reset` leaves it behind; `docker volume rm recess_redis_data` removes it.

The digest does not move on its own (Dependabot does not watch compose files or the Go constant). To take a 9.x release, resolve the new `9-alpine` index digest and update `docker-compose.yml` and `redisImage` together. The digest is the `docker-content-digest` header of the tag's manifest, requested as an OCI index:

```bash
TOKEN=$(curl -s "https://auth.docker.io/token?service=registry.docker.io&scope=repository:valkey/valkey:pull" | jq -r .token)
curl -sI -H "Authorization: Bearer $TOKEN" \
  -H "Accept: application/vnd.oci.image.index.v1+json" \
  https://registry-1.docker.io/v2/valkey/valkey/manifests/9-alpine | grep -i docker-content-digest
```

## Database Initialization

On first startup, PostgreSQL runs everything in `shared/db/migrations/` (mounted as `/docker-entrypoint-initdb.d`) in alphabetical order:

1. `000_init-databases.sh` -- creates the `unleash` user and database (`recess` comes from `POSTGRES_DB`)
2. `001_*.up.sql` onwards -- schema migrations
3. `997_record_migrations.sh` -- records the newest applied version in `schema_migrations`, golang-migrate's table
4. `998_grant_permissions.sh` -- creates the service login roles
5. `999_apply_dev_seed.sh` -- test seed data (only with `TEST_MODE=true`)

This only runs once, on an empty volume. Two ways to bring the database up to date afterwards:

- `make migrate` applies the migrations added since the volume was created, keeping your data. It builds the `recess-db-migrate` image (the one the cluster's migrations Job runs) and runs it against the running `postgres` container as the superuser, like the init scripts. It is safe to run twice. A volume created before `997_record_migrations.sh` has the schema but no history: the script finds its version by applying the migrations one at a time to a throwaway Postgres and comparing schemas, marks that version as applied and then runs `migrate up`. Some migrations change no schema, so a schema can match several versions (for example 035 and 036): the script then lists them and stops, and you rerun with `BASELINE=<version>` (the version the database is at). No match stops it too. It refuses a stack started with `ENV=production` unless `CONFIRM_PRODUCTION=1`, exits with instructions on a dirty or empty `schema_migrations`, and prints the target, current version and versions to apply before changing anything.
- `make reset` wipes all volumes and starts over. Use it when the volume predates a change to the init scripts themselves (new roles, a new Postgres major) or when `make migrate` cannot place the schema.

## Production Profile

When running with `--profile production`:

- **PgBouncer** -- connection pooler sitting between services and Postgres. Set `DB_HOST=pgbouncer` in `.env` to route through it (200 max connections, pool size 20). It logs in as the superuser only to look up each service role's password (`auth_user`); every service still reaches Postgres as its own role.
- **pg-backup** -- daily automated Postgres backups, taken as the superuser that owns the schema. Retention: 14 days, 4 weeks, 6 months.
- **cloudflared** -- Cloudflare Tunnel connector. Egress-only (outbound 443 to Cloudflare) so the host never needs an open port or public IP. Configure the tunnel in the Cloudflare dashboard to route the public hostname to `http://traefik:80`. The container resolves `traefik` over `proxy_network`, the only network it joins, so a compromised tunnel cannot reach the app or data networks. Set `CLOUDFLARE_TUNNEL_TOKEN` in `.env`; `make up-prod` fails fast if the token is empty.

### Published ports and hosts

Every host port the compose files publish is bound to loopback. Traefik's ports 80 and 443 default to `127.0.0.1` (`TRAEFIK_HTTP_BIND` and `TRAEFIK_HTTPS_BIND` take an `address:port`, for example `0.0.0.0:80`, for anyone who publishes them on purpose; `make up-test` sets the HTTPS one to `127.0.0.1:58443`). The tunnel needs none of them: cloudflared reaches Traefik over `proxy_network`, so with the defaults nothing on the LAN can reach the app around Cloudflare. The dev-only Traefik dashboard, Postgres, Valkey, Grafana, Alertmanager and the auth-service debug port are loopback too. `make check-compose-ports` (part of `make lint` and the CI "Validate Compose" job) resolves every compose file set with all profiles and fails on a published port without `127.0.0.1` or `::1`.

`infra/traefik/config/unleash.yml` is a file-provider template rendered with Traefik's environment (`ENV`, `UNLEASH_HOST`, set on the traefik service). With `ENV=production` it routes only `UNLEASH_HOST`; in any other environment it also routes `unleash.localhost`, which the E2E flag specs use. The `/flags` frontend API route is on every host in both.

### Bringing up production

```bash
cp .env.example .env
# fill in at minimum: ENV=production, DOMAIN, ALLOWED_ORIGINS=https://<domain>,
# GITHUB_*, OWNER_EMAIL, all DB + REDIS passwords,
# DB_HOST=pgbouncer, GRAFANA_ADMIN_PASSWORD, CLOUDFLARE_TUNNEL_TOKEN
make gen-keys      # JWT_SIGNING_KEY, JWT_PUBLIC_KEYS, AUTH_KEY_SEED (ENV_FILE=.env.prod if you use one)
make up-prod
```

Verify:

```bash
docker compose ps cloudflared                       # running
docker compose logs cloudflared | grep 'Registered' # 4 edge connections
curl -sI https://<domain>/api/v1/health             # 200 via Cloudflare
```

Cloudflare proxies WebSockets by default on the orange-cloud proxy — no tunnel-side flag needed. SSL/TLS mode on the zone should be **Full** (not Flexible, not Full strict): Cloudflare terminates TLS at the edge and speaks HTTP to `traefik:80` over the encrypted tunnel.

GitHub OAuth callback for prod: set Homepage URL to `https://<domain>` and Callback URL to `https://<domain>/auth/github/callback` on the OAuth app at `github.com/settings/developers`.

## Build Metadata

The Makefile derives build metadata from git and exports it to every
`docker compose` call it runs:

| Variable | Value |
|----------|-------|
| `VITE_APP_VERSION` | frontend version: nearest `frontend-v*` tag + commits ahead + short sha, `-dirty` for uncommitted changes. Baked into the bundle and shown by VersionBadge (also passed to the dev container) |
| `OCI_VERSION_<SERVICE>` | the same per Go service, from its `<service>-v*` tags |
| `OCI_REVISION` | full commit sha |
| `OCI_CREATED` | build time (UTC) |

`make version` prints the frontend version. Compose turns these into the
standard OCI labels on each locally built image (`x-oci-labels` in
`docker-compose.yml` and `docker-compose.services.yml`); CI sets the same
labels on published images (see RELEASING.md). Running `docker compose build`
directly, without make, leaves them as `unknown`. Read them with:

```bash
docker image inspect recess-frontend \
  --format '{{ index .Config.Labels "org.opencontainers.image.version" }} {{ index .Config.Labels "org.opencontainers.image.revision" }}'
```

## Resource Limits

Every service has CPU and memory limits defined in `deploy.resources.limits`. Default allocations:

| Service | Memory | CPU |
|---------|--------|-----|
| postgres | 512M | 1.0 |
| redis | 320M | 0.5 |
| game-server | 256M | 0.5 |
| frontend | 512M | 0.5 |
| backend services | 256M | 0.5 |
| unleash | 512M | 0.5 |
| pgbouncer | 128M | 0.25 |
| cloudflared | 128M | 0.25 |
