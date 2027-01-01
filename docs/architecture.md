# Architecture

Recess is a **microservices monorepo**. All services live under `services/`, share code via `shared/`, and communicate through gRPC (sync) or Redis Streams, Asynq and Pub/Sub (async). The frontend is a React SPA that talks to services exclusively through Traefik (reverse proxy).

## Service Map

| Service | Purpose | HTTP | gRPC |
|---------|---------|------|------|
| `game-server` | Game engine, lobby, sessions, bots, turn timers | 8080 | 9080, 9180 (dead letters) |
| `auth-service` | GitHub OAuth, JWT issuance (sole signer), token refresh | 8081 | 9081 (dead letters only) |
| `user-service` | Profiles, friends, bans, mutes, reports, settings | 8082 | 9082 |
| `chat-service` | Room messages, direct messages | 8083 | -- |
| `ws-gateway` | WebSocket hub, real-time fan-out (room + player channels) | 8084 | -- |
| `rating-service` | ELO/MMR calculations, leaderboards | 8085 | 9085, 9185 (dead letters) |
| `notification-service` | In-app notifications, Redis event consumer | 8086 | 9086 (dead letters only) |
| `match-service` | Ranked matchmaking queue, match confirmation | 8087 | 9087 (dead letters only) |

### Access tokens

auth-service is the only service that can mint access tokens: it signs them
with an Ed25519 key (EdDSA, `kid` header), held in memory (`JWT_SIGNING_KEY`)
or kept in OpenBao's transit engine (`JWT_SIGNER=openbao-transit`, where
sign-in and refresh then depend on OpenBao at runtime and answer 503
`signing_unavailable` while it is down; every other route keeps working). Every service
verifies them locally in the shared auth middleware with the public keys in
`JWT_PUBLIC_KEYS` (one, or two during a rotation), so authentication needs no
call to auth-service. auth-service also derives its refresh token and OAuth
state keys from `AUTH_KEY_SEED`; no other service holds either secret. Key
model and rotation: [security.md](security.md), "Token keys".

### Health and readiness probes

Every service serves two probes on its HTTP port, with no Traefik route:

- `GET /healthz`: liveness. Static `ok`, never looks at dependencies, so a
  Postgres or Valkey outage does not restart every pod.
- `GET /readyz`: readiness. Probes the dependencies the service cannot serve
  without, all concurrently within 2 seconds, and answers 200
  `{"status":"ready"}`, or 503 `{"status":"not_ready","failing":["redis"]}`
  naming each failing dependency (error details go to the service log). A gRPC
  peer counts as up once the client connection reaches READY. A Postgres
  check acquires a pool connection, so a pool saturated for the whole 2
  seconds also reads as not ready. Probe timeouts in the orchestrator must
  exceed 2 seconds (Kubernetes `timeoutSeconds: 3` or more), or a hanging
  dependency shows up as a probe timeout instead of a 503 naming it.

| Service | `/readyz` checks | Left out, and why |
|---------|------------------|-------------------|
| `game-server` | Postgres, Valkey | user-service: no request path waits on it |
| `auth-service` | Postgres, Valkey | OpenBao (transit signer): only sign-in and refresh sign, and they answer 503 `signing_unavailable` while it is down; failing readiness would also stop `/auth/me`, logout and the JWKS. Watched by `recess_auth_token_signings_total` and the `AuthTokenSigningFailing` alert |
| `user-service` | Postgres, Valkey | the dead-letter owners: only the admin dead-letter view needs them, and it lists an owner that does not answer as unavailable |
| `chat-service` | Postgres, Valkey | user-service: only DM permission checks, which fail closed |
| `ws-gateway` | Valkey, user-service | game-server: only room sockets need it, and the game is down with it anyway |
| `rating-service` | Postgres, Valkey | |
| `notification-service` | Postgres, Valkey | user-service: only friend-request actions |
| `match-service` | Valkey | rating-service and game-server, on purpose: joining and accepting fail per request when a peer is down, while leaving and declining (Valkey only) keep working. Probing downstream peers would cascade their outages into this service |

Unleash and the OTel exporter are optional everywhere and never fail
readiness. The gRPC checks form no cycle (user-service, rating-service and
game-server check no peer), so replicas cannot wait on each other to become
ready. Each service lists its checks in `cmd/server/readiness.go`; the handler
is `shared/health`. Docker Compose healthchecks still call `/healthz`, so
`depends_on: service_healthy` waits for the process, not its dependencies.
The same checks also run on every `/metrics` scrape and are exported as
`recess_readiness_check{dependency}` and `recess_ready` (registered in each
`cmd/server/main.go` with `health.NewCollector`), so a replica that is up
but not ready shows in Prometheus and fires `ServiceNotReady`
([infrastructure/alerts.md](infrastructure/alerts.md)).
The images have no shell or `wget`, so the healthcheck runs the service
binary itself: `<binary path> healthcheck` GETs its own `/healthz` and exits
0 or 1 (see [infrastructure/docker.md](infrastructure/docker.md), "Base
images").

### Profiling (pprof)

Every service serves Go's `net/http/pprof` on an internal listener of its
own, apart from the main router, for continuous profiling with Pyroscope.
The port is the HTTP port minus 2000:

| Service | pprof port |
|---------|------------|
| `game-server` | 6080 |
| `auth-service` | 6081 |
| `user-service` | 6082 |
| `chat-service` | 6083 |
| `ws-gateway` | 6084 |
| `rating-service` | 6085 |
| `notification-service` | 6086 |
| `match-service` | 6087 |

- Configured through `config.LoadProfiling` and started by
  `profiling.Start` (`shared/profiling`), one line in each `main` right after
  telemetry setup. `PPROF_ENABLED=false` turns it off (default on). A bind
  failure is logged and the service keeps running.
- Loopback by default: each service listens on `127.0.0.1:<pprof port>`, so
  pprof is reachable only from inside its own container (or with
  `kubectl port-forward`). A deployment that runs a profiler sets
  `PPROF_ADDR=:<pprof port>` and must, in the same change, add a
  NetworkPolicy that lets only the profiler reach that port.
- Endpoints, under `/debug/pprof/`: the index, every named runtime profile
  (`heap`, `allocs`, `goroutine`, `mutex`, `block`, `threadcreate`),
  `profile` (CPU, `?seconds=N`, under 65 seconds, the listener's write
  timeout), `symbol` and `trace`. `cmdline` answers 404: it would print the
  process arguments and no profiler needs it. The `mutex` and `block`
  profiles stay empty because no service sets a sampling rate for them.
- Never public. No Traefik router targets the port (each Traefik service
  names its HTTP port explicitly), Docker Compose does not publish it, and
  the main routers never mount pprof: a `cmd/server` test per service checks
  that the handler the HTTP server serves answers `/debug/pprof/*` with 404.
  `scripts/test-routing.sh` also checks that no routed prefix serves a
  profile through Traefik and that no 608x port answers on the host.
- Pyroscope pulls the profiles: Grafana Alloy's `pyroscope.scrape` (or the
  Pyroscope agent) targets `<pod IP>:<pprof port>` with the default Go
  profile set (`process_cpu` from `/debug/pprof/profile`, `memory` from
  `/debug/pprof/allocs`, `goroutine`, `mutex`, `block`), labelled with the
  service name. The scrape config lives in the deploy repository.
- No profiler runs in Docker Compose. To profile one pod by hand, use
  `kubectl port-forward pod/<pod> 6080` and then
  `go tool pprof http://localhost:6080/debug/pprof/profile`; locally, run the
  service outside Docker (it listens on host loopback).

### Telemetry (traces, logs, resource)

`shared/telemetry.Setup` wires traces, metrics and logs to the OTel collector
in every service; requests are traced by `sharedmw.Tracing`
(`shared/middleware/tracing.go`, otelhttp), mounted on every service's root
router right after the panic recoverer:

- The server span continues the trace in the incoming `traceparent` header,
  which the browser sends on API calls, so the handler, its database queries
  and the events it publishes join the browser's trace. It is named
  `<METHOD> <route pattern>` (`POST /api/v1/rooms/{roomID}/leave`, with
  `http.route`), or the method alone when no route matched. `/healthz`,
  `/readyz`, `/metrics` and WebSocket upgrades are not traced.
- Sampling follows the standard `OTEL_TRACES_SAMPLER` and
  `OTEL_TRACES_SAMPLER_ARG` variables (for example
  `parentbased_traceidratio` and `0.1`). Unset, every trace is kept
  (`parentbased_always_on`).
- `LOG_LEVEL` (`debug`, `info`, `warn`, `error`; read by
  `config.LogLevel`) sets the minimum level for stdout and the OTLP logs.
  Unset, services log at `debug`.
- Every span, metric and log carries `service.name`, `service.version` (the
  binary's build info: module version or VCS revision, `unknown` when the
  build recorded neither, as in the images) and `deployment.environment`
  (the `ENV` variable, left out when unset). `OTEL_RESOURCE_ATTRIBUTES`
  overrides any of them, for example `service.version=v1.4.0`. The browser
  telemetry (`recess-frontend`) sends the build's `VITE_APP_VERSION` as
  `service.version`.
- Log calls made where a `context.Context` is in scope use the `*Context`
  slog variants (`slog.InfoContext(ctx, ...)`), so the line carries
  `trace_id` and `span_id`; `sloglint` in `.golangci.yml` enforces it
  outside tests.
- `sharedmw.RequestLog` (`shared/middleware/request_log.go`), mounted right
  after `Tracing` on every service's root router, logs one `http request`
  line per finished request through `slog.Log(ctx, ...)`: `method`, `route`
  (the pattern, never the raw path), `status`, `bytes` and `duration_ms`, at
  `error` for 5xx and `info` otherwise. The line carries `trace_id` and
  `span_id`, so in Grafana a player's requests are a LogQL query per service
  (`{service_name="game-server"} | msg="http request"`) that links to the
  trace. `/healthz`, `/readyz` and `/metrics` are skipped; a WebSocket upgrade
  is logged when the connection ends, with status 101. It replaces chi's
  stdout-only logger, which game-server used.

#### Which container logs are in Loki

Locally nothing scrapes container stdout: Loki holds only what is sent over
OTLP to the collector.

| In Loki | Not in Loki (`docker logs <container>`) |
|---------|------------------------------------------|
| The eight Go services (slog and request lines) | Postgres, PgBouncer, Valkey |
| The frontend (browser telemetry, `recess-frontend`) | Unleash, Grafana, Loki, Tempo, Prometheus, collector |
| Traefik's access log (`service_name=traefik`, through `--accesslog.otlp`, which needs `--experimental.otlplogs` in Traefik 3.6) | Traefik's own diagnostic log (its JSON access log still goes to stdout as well) |

Shipping those would need a log-shipping container or the Docker logging
driver; the cluster has its own shipping (recess-deploy).

#### Grafana dashboards

Grafana provisions every JSON file in `infra/grafana/provisioning/dashboards`
(same folder, `prometheus`, `postgres` and `loki` datasource UIDs). Metrics
reach Prometheus two ways: scraped from each service's `/metrics` (the
`recess_*` and `go_*` series, label `job`) and pushed through the collector
(the `otel_*` series, label `service_name`).

| Dashboard (uid) | Charts |
|-----------------|--------|
| Backend (`recess-backend`) | Traefik rate, errors and latency per router, plus Go runtime for the services picked in the `job` variable |
| Services RED (`recess-service-red`) | Rate, 5xx ratio, p50/p95/p99 per service and per route from `otel_http_server_request_duration_seconds`; game-server's `recess_http_*` |
| Games (`recess-games`) | `recess_moves_total` by game; sessions started and finished, active and per mode read from the `game_sessions` table (no counter exists for them) |
| Queues and DLQ (`recess-queues`) | Asynq queue size by state, processed, failed, paused, latency; stream processed by result, handler duration, pending, lag, oldest pending age and DLQ length |
| WebSocket (`recess-websocket`) | Active connections, presence visibility failures, throttled messages and rate-limit closes |
| Readiness (`recess-readiness`) | `recess_ready` per service and `recess_readiness_check` per dependency |
| Auth and Rate Limits (`recess-auth-ratelimits`) | Token signings by result, player and admin rate-limited actions |
| DB Pool and gRPC (`recess-db-grpc`) | `otel_pgxpool_*` pool state, DB operation latency, gRPC client rate, latency and failures |
| Collector Pipeline (`recess-otel-collector`) | `otelcol_*` receiver, processor and exporter throughput, refusals, exporter queue, collector memory |
| Go Runtime (`recess-go-runtime`) | Goroutines, heap, GC, CPU, memory and file descriptors for every service (`job` variable) |
| Bot Analytics, Web Vitals, JS Errors, Service Logs | Bot MMR, browser vitals and errors, Loki logs |

Panels for failure counters (5xx, failed tasks, DLQ length, refusals, rate
limits) legitimately read zero on a healthy stack. When adding a metric,
chart it in the matching dashboard in the same change.

## Communication Patterns

### REST/JSON (frontend <-> services)

All frontend requests go through Traefik. Services never call each other over HTTP. See [api/routing.md](api/routing.md) for the full route map.

### gRPC + Protobuf (service <-> service)

Synchronous calls where the caller needs a response. Proto definitions live in `shared/proto/`.

| Caller | Callee | Service | Purpose |
|--------|--------|---------|---------|
| match-service | rating-service | `rating.v1.RatingService` | Fetch player MMR for matchmaking |
| match-service | game-server | `lobby.v1.LobbyService` | Create ranked rooms, cancel one whose session failed to start |
| match-service | game-server | `game.v1.GameService` | Start ranked sessions |
| game-server | user-service | `user.v1.UserService` | Fetch profiles, check bans |
| ws-gateway | user-service | `user.v1.UserService` | Fetch profiles |
| chat-service | user-service | `user.v1.UserService` | Decide whether a DM may be sent |
| ws-gateway | game-server | `game.v1.GameService` | Check game participation |

Every client connection is built with `grpcclient.New(addr)` (`shared/grpcclient`),
never `grpc.NewClient` directly. It connects lazily (a peer that is down fails
calls, not startup), traces and measures calls with otelgrpc, and turns off DNS
service config: grpc-go otherwise looks up a `_grpc_config.<host>` TXT record
before it reports the first addresses, every call waits for that report, and a
DNS server that forwards the query upstream (Docker's embedded DNS) can leave it
hanging for seconds, so the first call after startup or after an idle period
missed its deadline. Calls that fail before gRPC starts tracking them (still
waiting for name resolution) get a client span and an
`rpc.client.call.duration` point from the helper, so no failed call is missing
from traces and metrics.

### Async events

Three transports, chosen by delivery semantics (see `CLAUDE.md`): Redis
Streams for fan-out to consumer groups, Asynq for point-to-point tasks, and
Redis Pub/Sub where every replica or connection must see each message. All
events carry an `event_id` UUID for idempotency. Event structs live in
`shared/events/`.

| Event | Transport | Publishers | Consumers |
|-------|-----------|-----------|-----------|
| `game.session.finished` | Stream | game-server | rating-service, user-service, match-service |
| `player.banned` | Stream | user-service | auth-service, match-service, notification-service |
| `bot:activate:<botID>` | Asynq (queue `bot-activate:<botID>`) | match-service | bot-runner |
| `queue:match_expiry` | Asynq (queue `match`) | match-service | match-service |
| `notification:*` | Asynq (queue `notification`) | user-service | notification-service |
| `audit:record` | Asynq (queue `user`) | game-server, chat-service | user-service |
| `player.session.revoked` | Pub/Sub | auth-service | ws-gateway |
| `admin.broadcast.sent` | Pub/Sub | user-service | ws-gateway |
| Queue events (`match_found`, `match_ready`, `match_cancelled`, `queue_joined`, `queue_left`) | Pub/Sub `ws:player:{playerID}` | match-service | ws-gateway → frontend, bot-runner |

Full contract map: `shared/contracts.md`.

## Ranked matchmaking

Players join `queue:ranked` (score = MMR from rating-service). Every
`MATCHMAKER_TICK_INTERVAL` each match-service instance tries `queue:lock`;
the holder snapshots the queue, evicts entries whose metadata expired (10
minutes after the last enqueue), and runs the matchmaker in
`shared/domain/matchmaking/` on the rest.

Pairing rule (ranked is 1v1):

- A pair is acceptable when their MMR gap is at most
  `(1 - MinQuality) * (BaseSpread + SpreadPerSecond * shortest wait)`, where
  the shortest wait is the newer of the two players' `joined_at` (a re-queue
  after a cancelled proposal keeps it; leaving and joining again resets it).
  Defaults: `BaseSpread` 200, `SpreadPerSecond` 2
  (`MATCHMAKER_SPREAD_PER_SEC`), `MinQuality` 0.4, so 120 MMR at zero wait
  plus 1.2 MMR per second. There is no cap; the 10-minute queue limit is the
  ceiling in practice (840 MMR with the defaults).
- Candidates are MMR neighbours in the sorted queue. The longest waiter is
  served first, then the closest pair, then the lowest MMR; equal MMR and
  join time fall back to player ID, so a tick is deterministic.
- Players left without a partner when their neighbours are taken are
  re-evaluated against their new neighbours in the same tick.
- A player is never queued twice, so nobody is paired with themselves. A
  single player or the odd one out stays queued.

Driving the spread from the shortest wait means both players have waited
long enough to accept the gap: a player who just joined is never pulled
into a wide match because their opponent waited a long time. Two players who
both wait are paired once the newer one's allowed gap reaches theirs, and a
fresh pair cannot take a neighbour that a longer waiter could already be
matched with. A long waiter whose neighbours are fresh, or whose only other
waiters are far away in MMR (two humans 1000 MMR apart would only meet
after about 12 minutes, past the queue limit), does not get a wider match
from them; the bot backfill below covers every such human.
Each proposal claims both players atomically and re-checks that they
are still queued and not confirming another match, so a player who left,
was banned or is still in a ranked session is never proposed.

The enqueue response (`POST /api/v1/queue`) carries only
`estimated_wait_secs`: the median real time-to-match of recent matches for
the ranked game and the player's MMR bracket (200 MMR wide), or `null` while
that bracket has fewer than 5 samples. Each started match adds one sample
per human, from `joined_at` to the session start, to
`queue:ttm:{game_id}:{bracket}` (last 50 samples, 24h TTL). The queue shows
the elapsed time, plus the estimate when there is one. There is no queue
position: matching is by MMR and wait, not first come first served.

No-show cooldown: a ranked session where a player does not ready up ends
as `ready_timeout`, aborted and unrated, so a no-show costs queue time
instead of rating. The match-service `game.session.finished` consumer
counts a no-show for every player with a non-win outcome in a ranked
`ready_timeout` session (loss, draw, or forfeit for a player who
surrendered during the ready check; a redelivery of the latest counted
session counts nothing) and
starts a cooldown: 2 minutes for the first no-show, 10 for the second, 30
for the third and 2 hours for the fourth and every later one. The count
resets after 24 hours without a no-show, or when the player finishes a
ranked game that was played (not aborted). During the cooldown
`POST /api/v1/queue` answers 429 with `reason` `no_show` and
`retry_after_secs` (a decline ban answers the same shape with `declines`),
and `GET /api/v1/queue/cooldown` returns the longer of the two waits, which
the ranked panel shows as a countdown instead of the Find Match button.

Reconnects: queue events go out once over the player channel, so a client
whose socket was down when `match_found` was published would never see the
prompt and the proposal would expire as a timeout. On every `ws_connected`
the frontend reads `GET /api/v1/queue/status`, the caller's own state read
in one Lua script from `queue:player_match:`, the pending record and its TTL,
and `queue:ranked` with `queue:meta:`, and applies it to the queue store
(`syncStatus`, dropped if a queue event arrived meanwhile).

| Variable | Default | Purpose |
|----------|---------|---------|
| `MATCHMAKER_TICK_INTERVAL` | `5s` | How often each instance runs a tick (Go duration, must be positive) |
| `MATCHMAKER_SPREAD_PER_SEC` | `2` | MMR added to the spread per second waited (must be >= 0) |

Invalid values are logged and ignored. `make up-test` uses `1s` and `20` so
e2e matches form quickly.

## Room bots

The owner of a casual room can seat bots with `POST /rooms/{id}/bots`
(profile `easy`, `medium`, `hard` or `aggressive`). game-server plays them
itself: after every move, ready, resume or turn timeout it fires the bot whose
turn it is, which runs IS-MCTS on the full state (the adapter's Determinize
hides what the bot may not see) and moves after its pacing delay (see "Bot
pacing"). Bots never block ready, pause, resume or rematch votes. Like humans
leaving, bots can be removed only while the room is waiting. Bots never
own a room: when its owner leaves, ownership passes to a human, and a
waiting room left with only bots closes.

Profiles differ in search budget and in the axes below, chosen by a
benchmark sweep (see "Bot profiles"): easy runs 100 iterations over 10
sampled worlds, medium 500 over 10, hard 2000 over 10 and aggressive 1000
over 20. Profiles also carry two personality
weights, Aggressiveness and RiskAversion. The search engine reads them only
at the final move choice, and only with a style margin (below); in their
heuristics each game adapter decides what they mean, and each game's page under
`docs/games/` says so. Root Access, Central Yard and Borderwatch bias their
rollout heuristics with them (Borderwatch also its move pruning); Bureaucracy,
whose policy bot does not search, reads them as its bluff and pass rates;
Forged Provenance, whose policy bot does not search either, reads them as its
bid threshold and its trap, bluff and keep-the-forgery rates;
TicTacToe and Containment Protocol ignore them, so there the aggressive profile
differs from the others only in search budget and exploration constant
(TicTacToe) or not in how it plays at all (Containment Protocol, whose
rule-based bot does not search).

Two more profile fields act on the final move choice, after the search
(`internal/bot/mcts/choose.go`). At 0 both play the most visited root move;
easy (T 0.05) and medium (T 0.03) use a temperature, and only aggressive
uses a style margin:

- `Temperature` samples the move instead of always playing the best one:
  a root move whose value is d below the best is picked exp(-d / T) times as
  often. The softmax runs over root values (in expected-result points), not
  visit counts, so a temperature means the same mistake size at every search
  budget; a move's value is capped at the most visited move's, and moves
  with under a tenth of its visits (values that are mostly rollout noise)
  never take part. The draw comes from the adapter's own random source
  (`bot.RandomSource`), so a seeded benchmark bot replays identically.
  `BotConfig.MoveTemperature` is the single place the search reads it;
  tilt (below) adds to it there.
- `StyleMargin` lets Aggressiveness and RiskAversion choose among near-best
  moves. Adapters that implement `bot.Styler` rate each root move's attack
  and risk in [0, 1]; the personality turns them into a preference in
  [-1, 1] (0.5 is neutral on both axes: above it favours attacking or safe
  moves, below it building or risky ones), and a move gains margin times its
  preference. A move can therefore beat a better one only by less than the
  margin, and only on style. `bot.DefaultStyleMargin` (0.04) is the
  suggested value. With a temperature, the sampling runs over these
  style-adjusted values.

The personality weights still bias the adapters' rollout and pruning
heuristics as described per game: in Borderwatch and Central Yard the same
heuristic that reads the weights also decides which moves the search sees
and how well rollouts play. easy, medium and hard all keep both weights at
0.5, so their rollouts are biased alike and only aggressive's differ; its
style shows mainly at the final choice.

Profiles also carry `Forgetting`, the memory and inference axis (0.5 in
easy, 0, full memory, in the others): each world a card game's Determinize
samples drops each fact the public history gives about hidden cards (played
and discarded cards, cards an opponent is known to hold, deck tops the bot
put back itself) with that probability, and samples the hidden cards as if
those facts were unknown. Root Access, Central Yard and Borderwatch read it,
each game's page says what it forgets; TicTacToe has no hidden information
and Containment Protocol, Bureaucracy and Forged Provenance do not search. The bot benchmark sets it as
`memory` (1 - Forgetting).

`TiltSensitivity` (0 to 1; 0.5 in easy, medium and hard, 0 in aggressive) is the tilt axis
(`internal/bot/tilt.go`). Each search feeds the bot's win estimate (the
value of its most visited root move) to a tilt level in [0, 1] before the
final choice: a drop raises the level by the drop times the sensitivity
over `TiltFullDrop` (0.3), an improvement lowers it by the rise over
`TiltFullDrop`. Changes are measured from the estimate that last moved the
level and count from `TiltNoise` (2 points, root-value noise), so noise does
not pile up but a slow slide does; a search whose best move has fewer than
`TiltMinVisits` (16) visits, cut short by its deadline, is not observed. The
level times `TiltMaxTemperature` (0.05) adds to the move temperature, so a
fully tilted bot strays more often but never plays at random. Sensitivity 0
never moves the level, exactly as a bot without the axis. The tilt lives on
the `BotPlayer`, in memory: room bots and bot-runner bots call `BindSession`
before each move, which starts it calm in every new session (a rematch, the
next ranked match). It is per replica: a restart or a bot's first turn on a
replica starts calm, and a replica sees only the decisions it played, so
with several replicas tilt is measured across the gaps. Direct
`mcts.Search` calls carry no tilt. The bot benchmark sets it as `tilt`, with
a fresh bot, and so a calm tilt, per game.

Each
profile also has a `MaxThinkTime` cap (easy 1 s, medium 2 s, hard 3 s,
aggressive 2 s). It is a UX limit, not a strength knob: every game's
think-budget test checks the budget fits the cap (1/20 of it by default,
all of it with `BOT_FULL_TESTS=1`), so the cap only cuts a search short on
a slow or overloaded host. `BOT_MAX_THINK_TIME` overrides it for every
profile, and `GET /bots/profiles` lists it as `max_think_ms`, along with
each profile's measured strength per game (see docs/testing.md, "Bot
benchmark").

The bot is a player row with `is_bot` and `bot_profile`. The in-memory
registry is only a cache: a replica that never saw the add (a restart, or
another replica handling the move) rebuilds the bot from that row. A room's
bots leave the registry when its game ends (any finish path) or the room
closes, and a rematch in the same room rebuilds them on their first turn. Ranked
sessions are never played this way; their bots are bot-runner clients.

A game survives a game-server restart: state, moves, pause and ready votes
live in Postgres and timers in Asynq. On startup `ReschedulePending` re-arms
each started session's turn timer with the time left (sessions still in the
ready check keep only their ready timer), and `ResumeBotTurns` wakes the bot
on the move in every started casual session (in a simultaneous phase, every
bot without a commit), since a bot turn is a goroutine that a restart loses.
"Started" means every human seat has confirmed ready, the same rule the ready
vote uses (bot confirmations never stand in for a human). A bot or timer move
applies only on the turn it was computed for, so a turn picked up twice (two
replicas, or a timer and a restart) lands once. A bot turn that fails on a
transient error (a store call, a refused move) is played again after a short
delay, at most five times.
The restart tests (`restart_pg_test.go` and `restart_phase_pg_test.go` in the
runtime package) stop one service mid-game and check every kind of game on a
fresh one.

### Bot pacing

When at least one human plays in the session, a bot's move lands a uniform
random 5 to 10 s after the bot's turn starts, search time included, so
people can follow it. When every player is a bot (bot-only sessions,
bot-runner against bot-runner) the move goes as soon as it is decided; the
`simulate` and `botbench` tools never go through this code. The same rule
(`bot.Pacing` in `internal/bot/pacing.go`) applies to room bots in
game-server and to ranked bots in bot-runner, and it runs on the server in
the bot's own turn, never in the UI, so it never takes time from a human's
turn.

- The turn start is the first time the bot was fired for that turn (its
  move count and the `last_move_at` that started its clock). The bots of one
  simultaneous phase share it, since a commit changes neither, so every
  pending bot commits 5 to 10 s after the phase opened rather than one after
  the other. A turn played again after a failure keeps its start; a resume,
  which moves `last_move_at`, starts it again.
- The wait never runs into the bot's own turn timer: the move lands at least
  2 s (`bot.PacingDeadlineMargin`) before the deadline, `last_move_at` plus
  `turn_timeout_secs`. With the shortest turn a game allows (10 s) a draw
  above 8 s is cut to 8 s; after a resume, which leaves 40% of the turn, the
  cut is sharper.
- The wait holds no lock and no transaction, only the session's in-memory
  bot turn guard (`botTurns`), so other sessions' bots go on; each bot turn
  is its own goroutine, one per session at a time. A turn timer that fires,
  a pause, or the game ending during the wait drops the move (the stale turn
  check on the move count, or the finished or suspended session).
- game-server asks the store whether any room player is human; bot-runner
  reads the room's players (`GET /rooms/{id}`, `is_bot`) once per game. A
  failed lookup paces as if a human played.

| Variable | Consumer | Purpose |
|----------|----------|---------|
| `BOT_MOVE_DELAY_MIN` | game-server, bot-runner | Shortest paced move (Go duration, default `5s`) |
| `BOT_MOVE_DELAY_MAX` | game-server, bot-runner | Longest paced move (Go duration, default `10s`) |

`make up-test` keeps the defaults; the E2E workflow starts it with `1200ms`
and `1800ms` so specs that play full games against bots stay within their
timeouts (running them locally: `docs/testing.md`).

### Bot profiles

The built-in profiles are points picked from a sampled sweep of the axes
(issue #835; results, configs and charts in `benchmarks/bots/sweeps/835`),
checked by a second round (issue #893, `benchmarks/bots/sweeps/893`) that
swept Root Access and measured the chosen points with more deals.

**Method.** 34 configurations per card game (20 for TicTacToe, which has no
memory or style axes), seed 835, `WORKERS=2`, run with the benchmark's
`panel` schedule: each configuration played only `random`, `greedy` and
the old medium profile (500 iterations, best move), 4 deals x 2 seats each
(20 deals for TicTacToe), so every rating is measured against the same
three opponents. Search budget is iterations (100, 500, 2000) at 10
worlds and exploration constant 1.41, with neutral weights; on top of it
the sweep varies temperature (0, 0.03, 0.05, 0.1, 0.2), memory (1, 0.5,
0), tilt (0, 0.5, 1), root-level style (attack or safe at margin 0.04)
and a few combinations, plus the old easy and hard profiles. Root Access
was swept in the second round (below).

**What the sweep showed** (ratings with random = 0; 95% intervals are
about 150 points either side at 24 games per configuration):

- Temperature is the strongest lever. Central Yard: 500 iterations rate 713
  at T 0, 572 at 0.03, 481 at 0.05, 394 at 0.1 and 178 at 0.2; Borderwatch
  and TicTacToe fall the same way. At 0.1 and above a bot drops to the
  `greedy` anchor or below.
- Budget above 500 iterations adds little at T 0 (Central Yard 713 to 720,
  Borderwatch 621 to 652, TicTacToe 1145 to 1208); 100 iterations costs
  140 to 230 points.
- Memory and tilt move ratings by less than the interval at 500 and 2000
  iterations; memory 0 at 100 iterations costs most (Central Yard 394,
  Borderwatch 318). They are character, not strength.
- Root-level style changes behaviour without a measurable strength cost:
  Central Yard exchanges per round 11.9 (attack) and 3.0 (safe) against 5.1
  neutral; Borderwatch Maneuvers per game 1.5 and 0.5 against 1.1.
- TicTacToe mistakes: easy-style temperatures make large mistakes (T 0.05
  at 100 iterations: 22% of decisions lose 15% or more), the budget alone
  makes fewer.

**Choice.** easy: 100 iterations, T 0.05, memory 0.5, tilt 0.5 (a beginner
that slips and forgets, about level with `greedy`). medium: 500
iterations, T 0.03, tilt 0.5. hard: 2000 iterations, T 0, full memory,
tilt 0.5; at T 0 the sweep found nothing clearly stronger, and tilt only
loosens its play once it is losing, which keeps the game winnable. The
strongest point (2000 iterations, T 0, no tilt) is left for a named boss
bot. aggressive: 1000 iterations over 20 worlds, Aggressiveness 1,
RiskAversion 0.2, style margin 0.04, T 0. The ratings of the chosen
profiles are the latest run per game in `benchmarks/bots/README.md` (and
`measured.json`). Root Access separates the profiles weakly there (2
deals per pairing; intervals overlap).

**Second round (#893).** Same seed (835), panel and `WORKERS=2`. The 835
configs leave out every axis they hold fixed, so run on today's profiles
they inherit medium's temperature 0.03 and tilt 0.5; the 893 configs pin
`temperature` and `tilt` to 0 so each configuration means what it meant in
835.

- Root Access sweep (the 835 config, pinned; 36 configurations, 816
  games): no trend in budget, temperature up to 0.1, memory, tilt or style.
  Everything from 100 to 2000 iterations rates between about 110 and 500
  (`greedy` 129, the 500 iteration panel member 289), with intervals of
  about 140 points either side; only temperature 0.2 falls to `greedy` or
  below (21 at 100 iterations, 81 at 500). Style changes behaviour (plays
  that target an opponent: 64% attack, 54% safe, 59% neutral). Hidden
  hands and the draw leave search little to gain over 24 games per
  configuration.
- Near the chosen points (`sweeps/893/near`): the four profiles, memory 0.5
  and 0.75 on medium, and the panel's 500 and 2000 iteration points at T 0,
  against the same panel, with more deals (Root Access 12, Central Yard 8,
  Borderwatch 4, since its games are the slowest) and a mistake sample on a
  quarter of the games (35 to 76 decisions per profile in Root Access and
  Central Yard, 2 to 10 times the rating runs; about the same as the rating
  run in Borderwatch).

| Profile | Root Access | Central Yard | Borderwatch |
|---|---|---|---|
| greedy (anchor) | 209 [138, 286] | 401 [304, 500] | 281 [166, 389] |
| easy | 261 [162, 366] | 426 [302, 553] | 352 [202, 513] |
| medium | 344 [242, 458] | 738 [598, 897] | 532 [379, 695] |
| medium, memory 0.75 | 308 [212, 412] | 629 [499, 771] | 310 [156, 454] |
| medium, memory 0.5 | 369 [273, 470] | 656 [515, 797] | 485 [335, 661] |
| hard | 436 [333, 550] | 890 [738, 1087] | 685 [528, 876] |
| aggressive | 344 [250, 443] | 825 [679, 1008] | 632 [473, 817] |
| 500 it, T 0 (panel) | 402 [328, 482] | 804 [699, 925] | 687 [586, 807] |
| 2000 it, T 0 | 369 [269, 468] | 825 [683, 990] | 685 [525, 882] |

Mean mistake (share of decisions that agree with the reference): Root
Access easy 2.3% (42%), medium 1.0% (45%), hard 1.1% (66%); Central Yard
easy 3.0% (27%), medium 1.9% (23%), hard 0.6% (48%); Borderwatch easy 2.6%,
medium 1.3%, hard 1.4% (28 to 32 decisions each, too few to rank medium and
hard).

**Result.** The ladder is confirmed in all three games: easy below medium
below hard in every one, with easy and hard apart by more than their
intervals in Central Yard and Borderwatch and by nearly so in Root Access
(in the 835 rating run, with 2 deals, medium had rated below easy there).
Medium sits below the 500 iteration T 0 point, as its temperature intends.
Memory 0.75 is not stronger than 0.5 or full memory at medium in any game
(all within the intervals), so memory stays a character axis and the
profiles are unchanged. Root Access stays the game where the profiles
differ least: its sweep shows the budget and temperature below 0.2 do not
separate configurations at this sample size.

## Rematch votes

Players of a finished casual session vote with
`POST /sessions/{id}/rematch`; bots vote with the first human. The last vote
resets the room to waiting and starts the next session at once, whoever cast
it. That start acts for the room, not for the voter (`lobby.StartRematch`):
it has no owner check, but it only starts the next casual game of a room that
has finished one, so the owner-only start from the room page is unchanged.
If the start fails, every client gets `rematch_ready` and goes back to the
room. A session finishes in two steps: the transaction that sets
`finished_at`, then the room status update to `finished`. A vote between the
two gets `409 game is not finished yet` with `Retry-After: 1` (the frontend
retries it), because resetting the room then would be overwritten by the
pending `finished` status. Past a 5 second grace after `finished_at` the
room status update is taken as lost and the vote goes through, so the
rematch still resets a stranded room. A vote on a session whose room already
started its rematch gets `409 rematch already decided`. When two last votes
land together, deleting the votes is the claim: the deletion takes the
session row lock, and only the request that removed rows resets the room and
starts the rematch, owner or not. Only votes of players still seated count,
so a vote left by someone who has since left never completes the set.
Players who withdrew from the finished session (a surrender in a game of
three or more, see "Leaving a game that goes on") take no part: their vote
is refused as not a participant, the set is complete without them, and the
claim frees their seats in the same transaction that resets the room to
waiting. If the owner withdrew, the first remaining human by seat becomes
the owner, and the rematch request broadcasts `owner_changed` as a leave
does. The claim also renumbers the seats left 0..n-1 in seat order (under
the room row lock), so the room view, the fixed first mover setting, the
engine order, `game_results.seat` and the `seat` in `game.session.finished`
agree. A start still numbers the seated players by position, for a room
whose seats have a gap for another reason (a player who left a waiting
room and whose seat no join filled).

The room setting `rematch_first_mover_policy` picks who starts the next game
(`resolveRematchFirstMover` in the lobby package), from the stored result of
the last finished session. `winner_first` starts with the winner and
`loser_first` with the first other seat. After a game with one loser and no
single winner (`game_results.loser_id`, for example Bureaucracy with three or
more players), `loser_first` starts with the loser and `winner_first` with the
seat after the loser, wrapping past the last seat: every other player won, and
the next seat keeps the order deterministic (first-mover randomness is
unseeded, so there is no room seed to draw from). A draw, or a loser who is no
longer seated, falls back to a random seat. `winner_chooses` and
`loser_chooses` are not implemented yet and also pick at random.

A room has at most one active session (not finished, not deleted): a partial
unique index on `game_sessions (room_id)` backs it
(`033_one_active_session_per_room.up.sql`). Both starts, the owner's Start
and the rematch auto-start, check that the room is waiting before inserting
the session, so the owner pressing Start while the last vote starts the
rematch can pass both checks; the index makes the second insert fail. The
losing request gets `409 game already started`, as does any start of a room
already in progress. A last vote that loses this way gets the same 409 and
no `rematch_ready`, because the players are already on the winner's session.
The ranked gRPC `StartSession` answers the same case with `AlreadyExists`
(see `shared/contracts.md`).

## Leaving a game that goes on

In a competitive game of three or more players (`engine.Withdrawer`) a
surrender withdraws the player: the game goes on without them and the
withdrawal is a row in `session_withdrawals`. The player's `room_players`
row stays while the session runs, because it is the session's roster: the
final result and `game.session.finished` still list the player (`forfeit`,
placed below everyone still playing), and the player may still read the
session and its room. The seat no longer holds the player, though:

- `IsPlayerInActiveRoom` (the "already in a room" check of `POST /rooms` and
  `POST /rooms/join`) skips a seat whose player withdrew from the room's
  latest session after taking it, as `ListActiveSessions` and
  `ListPlayersInGame` skip it for the running one, so the player can create
  or join another room at once. It reads the latest session, finished or
  not, so the seat stays free between the finish and the room's `finished`
  status update. A seat taken again later (the room reopened for a rematch
  and the player joined it) holds the player as usual, so nobody sits in two
  rooms.
- `GET /rooms/{id}` marks that player `withdrawn: true` while the session
  runs and after it finishes, until a rematch frees the seat. The room page
  treats a withdrawn viewer as a spectator, so opening the room again shows
  the game read-only instead of putting the player back into it.
- The player gets no more moves of that game, has no pause vote and no
  rematch vote, and the rematch claim frees the seat (see "Rematch votes").

When a withdrawal leaves only bots in the session (every human seated at
the table has withdrawn), the session ends at once in the same transaction
as the withdrawal. The check reads the withdrawals after the session row
lock, so two humans leaving at once are serialized and the second one ends
the session exactly once; a bot move or a turn timer racing the last
withdrawal fails on the same lock and finds the session finished. The room
is `finished`, the turn timer (or the ready timer) cancelled and the room's
bots released. How it ends depends on whether the game started:

- After the ready check: through the normal end path, `ended_by` `forfeit`,
  no winner and `is_draw` true, the bots still in the game `draw` (rank 1),
  each withdrawn player `forfeit` below them. This holds for ranked sessions
  too: a ranked table whose humans all withdrew ends with the bot-runner
  bots in a draw, rated as such, instead of the bots playing it out.
- During the ready check: the game never started, so it ends as the ready
  timeout would have ended it, `ended_by` `ready_timeout` (aborted, never
  rated, no ranks). The same holds for a withdrawal during the ready check
  that ends the game by its own rule (one player left): the start never
  happened, so it is not a rated forfeit. The players still in the game who
  readied up win; a withdrawn player is `forfeit` in the stored result and
  the event and is never the winner, even if they had readied up before
  leaving. match-service counts that forfeit as a no-show (see "No-show
  cooldown"). The ready timer scores withdrawn players the same way.

## Solo rooms

A game that implements `engine.SoloGame` can be played alone against the
game, under its solo rules (design: `docs/design/single-player-rooms.md`).
`GET /games` lists it with `solo: true`; `min_players` stays the minimum for
a table (every game returns 2 or more, which a `cmd/server` test checks).

- `POST /rooms` with `solo: true` creates a solo room: `max_players = 1`, so
  joining by code and adding a bot fail as a full room, `room_visibility`
  `private` and `allow_spectators` `no` by default (the owner may open both;
  the spectator rules apply unchanged), and no turn timeout. A game without
  `SoloGame` gets 400. Solo rooms never appear in the open rooms list or its
  count.
- Starting a solo room with its one seat creates a session with
  `game_sessions.solo` set, in casual mode and with no turn timeout, so no
  turn timer or phase deadline is ever armed. A ranked start is refused
  (`lobby.ErrSoloRanked`, `FailedPrecondition` over gRPC), and the database
  refuses a session that is both solo and ranked. Any other room is a table
  and needs the game's `MinPlayers()`.
- A solo session always ends with a team result (`team_outcome`,
  `team_score`, `team_max_score`) and the player's `cooperative` outcome:
  the game's own at a normal end, `SoloAbandonedResult` (a defeat) on a
  surrender (`forfeit` outcome, never through `Withdrawer`) and on a ready
  timeout. A solo game whose `IsOver` returns no team result is recorded as
  abandoned and the error is logged.
- An idle run is ended by the platform. Every game-server replica runs a
  loop (`RunSoloIdleExpiry`, every 5 minutes) that ends each unfinished solo
  session whose last move is older than `SOLO_IDLE_EXPIRY` (Go duration,
  default `24h`): `SoloAbandonedResult` (a defeat), `ended_by` `timeout`,
  the player's `cooperative` outcome, `game.session.finished` through the
  outbox, the room finished and `game_over` broadcast, like the other finish
  paths. The finish is one compare-and-set on the session row (unfinished,
  solo, last move still older than the cutoff) in the same transaction as
  the result, so two replicas end a run once, and a move that lands first
  keeps it open. A suspended solo session is ended too (solo sessions cannot
  be paused).
- A pause vote is refused (`409`): there is no turn timer to stop.
- Rematch works as for any casual room: the one vote is every vote, and
  `StartRematch` starts the next solo session at once.
- `game.session.finished` carries `solo: true` with `cooperative: true` and
  `team` (see `shared/contracts.md`). It is never rated, and user-service
  counts it as a game played, never as a win, and leaves the win streak
  alone.
- Player stats count solo runs apart from table play (game-server reaches
  `game_sessions.solo` through `game_results.session_id`):
  `GET /players/{id}/stats` counts them in `total_games` only, and
  `GET /players/{id}/stats/games` in `games_played`, `solo` and
  `best_solo_score`, never in wins, losses, draws, forfeits, cooperative, the
  win rate or the streaks, so a solo surrender is not a decided table game.
  Match history marks a solo run with `solo: true` (no opponent), and the
  profile shows it as "Solo". The profile header's win rate divides wins by
  decided games (wins, losses, draws, forfeits), so solo runs and
  cooperative games do not lower it; its losses count includes forfeits,
  as the per game record does.

## Ranked bot backfill

On each matchmaking tick, the match-service instance holding `queue:lock`
runs the backfill detector right after the pairing pass. It reserves a bot
for every queued human who:

- has waited past `BACKFILL_THRESHOLD_SECS` (measured from `joined_at`, which
  a re-queue keeps),
- has no acceptable human opponent in the queue: no other queued human within
  the pair's allowed gap (the spread above, from the newer join), and
- holds no reservation yet.

Targets are served longest waiter first. Each gets the bot from
`bot:available` (set populated by bot-runner) whose MMR is closest, one bot
per human, while fewer than `BACKFILL_MAX_ACTIVE` bots are busy. The bot is
claimed with `SREM`, so no bot goes to two humans. The detector records the
reservation in `queue:backfill:<botID>` = human ID (TTL 2 minutes, the
activation timeout) and enqueues an Asynq task `bot:activate:<botID>` on that
bot's own queue `bot-activate:<botID>` (payload `player_id`, `human_id`,
`issued_at`).

bot-runner, running with `--mode=backfill`, drops an activation older than
30s or whose human is no longer queued. Otherwise the bot authenticates via
`POST /auth/bot-login` (header `X-Bot-Secret: $BOT_SERVICE_SECRET`) on
auth-service directly (`AUTH_SERVICE_URL`, the route is not published through
Traefik), joins the ranked queue and accepts its proposal. A reserved bot is kept out of the
matchmaker; after the matchmaker pass the tick proposes it with its human,
without the spread check, since the bot was already the closest MMR
available. Human-human pairs go through the matchmaker first and keep the
normal spread.

A reservation is released on the next scan when its human is no longer
queued (paired with a human meanwhile, left, banned or evicted) or its bot is
back in `bot:available` (its activation was dropped or failed). A released
bot that already joined the queue is removed from it and gets `queue_left`
with reason `backfill_released`, which ends its activation. The regular
accept / session flow takes over once the pair is proposed. A bot is never
re-queued by match-service: if its proposal falls through it gets
`match_cancelled` and bot-runner returns it to `bot:available`.

How bot-runner plays an activation:

- The activation task covers only the activation: log in, join the queue,
  accept the proposal and join the room. It completes once the bot is in its
  game, within its 2 minute Asynq timeout and with no retries (a retry could
  put a second copy of the bot in the queue). The game then runs in
  bot-runner's own lifecycle, which plays it to the end however long it
  takes and returns the bot to `bot:available` afterwards. A stray
  activation that arrives while the bot plays is acknowledged and ignored.
- It logs in again for every activation, and again on any 401 mid-game: the
  access token lives 15 minutes and a resident bot idles far longer.
- It waits at most 45s from joining the queue to `match_ready`. An activation
  that does not reach a game (that wait, `match_cancelled`, or the task
  timeout) leaves the queue and returns the bot to `bot:available`.
- A failed turn is retried three times, then left to the turn timer; the bot
  keeps playing the next turns instead of abandoning the game.
- Against a human it paces its moves 5 to 10 s, against another bot not at
  all (see "Bot pacing"); it reads the room's players once per game.
- In a simultaneous phase it commits once while it is pending (the `phase`
  field of the session and of move events, or a `simultaneous_commit`
  event), and a 409 on a commit ends its attempts for that phase unless the
  game is paused (see `docs/engine/simultaneous-turns.md`).
- It does not rely on room events alone. game-server auto-confirms bots, so a
  human who readies before the bot's room socket is subscribed starts the
  game unseen: the bot treats a ready vote that lists every player as the
  start, and polls the session every 3s for a missed `game_ready` or
  `move_applied`. If the room socket drops (ws-gateway closes it with 4001
  when its access token expires and 4003 when its session is revoked, or the
  gateway restarts) it logs in again and redials it with bounded backoff
  (6 attempts, 250ms doubling to 8s), playing on by polling meanwhile and
  alone if the redial gives up. Every socket dial logs in first, so a socket
  starts with a full token lifetime.
- In autonomous mode (`--mode autonomous`) the player socket is dialed per
  game rather than once per process; a game whose socket drops before its
  match leaves the queue and the next game starts on a new socket.
- A session that ends before it starts (the ready timeout sends `game_over`
  instead of `game_ready`) ends the game, and the bot goes back to
  `bot:available` either way. On shutdown bot-runner cancels running games
  and waits for them before deregistering.

Relevant env vars (see `.env.example`):

| Variable | Consumer | Purpose |
|----------|----------|---------|
| `BACKFILL_ENABLED` | match-service | Toggle backfill detector (default off) |
| `BACKFILL_THRESHOLD_SECS` | match-service | Wait after which a human with no human opponent in reach gets a bot (default 15) |
| `BACKFILL_MAX_ACTIVE` | match-service | Cap on bots queued or playing at once, `SCARD(bot:known) - SCARD(bot:available)` (default 3) |
| `RANKED_GAME_ID` | match-service | Game id used for ranked rooms. Must be a competitive game: game-server refuses a cooperative one with `FailedPrecondition` |
| `BOT_SERVICE_SECRET` | auth-service + bot-runner | Shared secret for `/auth/bot-login` |
| `AUTH_SERVICE_URL` | bot-runner | auth-service origin on the internal network for `/auth/bot-login` (default `http://auth-service:8081`) |

## Ratings

rating-service consumes `game.session.finished` and keeps one rating per
`(player_id, game_id)` in `ratings.ratings`, plus one `ratings.rating_history`
row per rated player and session. The engine lives in `shared/domain/rating/`
(full derivation in `engine.go` and `kfactor.go`).

Which sessions are rated:

- Only `mode = "ranked"`. Ranked rooms are created by match-service, which
  pairs two players, so ranked games are 1v1 today. A ranked room is marked
  by its `session_mode = ranked` setting from creation: it never appears in
  the open rooms list or its count, and only match-service's ranked
  `StartSession` starts it. The owner's Start answers
  `409 ranked rooms are started by matchmaking` and the rematch auto-start
  refuses it too (a rematch vote on a ranked session is already refused with
  403), so a ranked match cannot become an unrated casual game.
- `ended_by = "ready_timeout"` (nobody, or not everybody, readied up) and
  `ended_by = "admin"` (a manager force-closed the session) are aborted
  sessions and are skipped.
- Cooperative sessions (`cooperative: true`) are skipped: the team wins or
  loses together against the game, so there is no opponent to rate against.
  game-server never starts a cooperative game in ranked mode anyway. Solo
  sessions (`solo: true`, which also carry `cooperative: true`) are skipped
  the same way, and are never ranked.
- Forfeit and turn timeout are rated from the per-player outcome: the player
  with `forfeit` or `loss` takes a loss.
- Bots are rated like humans (backfill needs their MMR to pick the closest
  bot). Leaderboards hide them unless `include_bots=true`.
- Redelivery is safe: `UNIQUE(session_id, player_id)` on `rating_history`
  makes a repeated event a no-op, and rows are locked while a session is
  applied so concurrent sessions for one player do not overwrite each other.

How a session becomes an update:

- Each player's placement is the event's `rank` (1 for the best, a
  surrendered player below everyone still playing). An event without
  `rank` falls back to the outcome: `win` is rank 1, `draw` is rank 1 for
  everyone, `loss` and `forfeit` are rank 2. A table of N players becomes C(N,2)
  pairwise Elo games, averaged over the N-1 opponents, so a multi-player
  winner gains about what a 1v1 winner gains.
- Expected score uses the 400-point logistic curve. K is 48 while fewer
  than 31 games have been played, then falls linearly from 24 to 10 at 200
  games. A streak of 3+ wins or losses scales K by up to 1.5, and an
  upset multiplier `1 + max |S - E|` (one value per match) by up to 2.
  There is no floor or ceiling and no rounding; the frontend rounds for
  display.
- With equal K for every player the match is zero-sum. A calibrating player
  facing a veteran is not, by design.
- Streaks follow placement: a win extends the win streak, a loss the loss
  streak, and a draw resets both. In a multi-player table this uses the
  mean pairwise score: above 0.5 is a win, below a loss, exactly 0.5 a draw.
- MMR is hidden (gRPC only). The public `display_rating` moves 15% of the
  way toward MMR each game.
- Each rated session also adds one to the player's `wins`, `losses` or
  `draws` in `ratings.ratings`, from the per-player outcome (`forfeit` counts
  as a loss), in the same transaction as the MMR, so a redelivered event does
  not count twice. Cooperative and unrated sessions never count. The
  leaderboard and `GET /api/v1/players/{id}/ratings/{game_id}` return the
  three counts; the frontend leaderboard shows games, W, L, D and win rate
  (wins over W + L + D).
- `GET /api/v1/players/{id}/ratings/{game_id}/history` (public, like the
  current rating) returns the display rating after each of the latest rated
  games (`limit`, default 50, max 200) plus the rating before the first of
  them. `rating_history` stores MMR only, so the service replays the display
  rule from 1500 over the player's whole history and serves the display
  values rounded to whole points; MMR is never returned. Consecutive display
  values bound the MMR behind them (the rule is invertible), so the rounding
  keeps that estimate to about 7 points; the current `display_rating` is
  already public at full precision, so a client polling after every game
  could already do the same. The replay matches what the engine stored as
  long as the convergence rate has not changed since those games. Point
  times are when rating-service processed the game, not when it ended.
  Each point carries the `session_id` of the game that produced it (stored
  on every `rating_history` row since migration 008), which the end of
  match summary uses to show the change of exactly the finished session.

Per game player stats come from game-server, which owns the results:
`GET /api/v1/players/{id}/stats/games` (public, like the profile) returns,
for every game the player finished, games played (aborted results excluded,
cooperative ones and solo runs included), wins, losses, draws, forfeits, the
win rate (wins over competitive table results, so a forfeit counts as a loss;
absent with none), the current and best win streaks (a loss, draw or forfeit
ends a streak; aborted and cooperative results and solo runs are skipped),
and `solo` (solo runs) with `best_solo_score` (highest team score of a solo
run, absent without one). These cover casual and ranked sessions; the rating
counts above cover ranked ones only.

Ratings are keyed by `game_id` with no allowlist: a new game is rated as soon
as a ranked session for it finishes, starting from 1500. Leaderboards are per
game, list players with at least 5 rated games, order by `display_rating`
descending with ties broken by `player_id`, and number rows `offset + index + 1`.

## Database

PostgreSQL with schema separation. All schemas live in the same `recess` database:

| Schema | Owner Service | Tables |
|--------|---------------|--------|
| `public` | game-server | players, rooms, game_sessions, game_results, game_configs, notifications, rooms_messages |
| `users` | user-service | player_profiles, friendships, player_mutes, bans, player_reports, player_achievements, achievement_events |
| `ratings` | rating-service | ratings, rating_history |
| `admin` | user-service | audit_logs |

Migrations are in `shared/db/migrations/`. In docker-compose the directory is mounted as the postgres `docker-entrypoint-initdb.d`, which runs only when the data volume is empty (first boot): a migration added later is not applied to an existing volume by the init path: run `make migrate` (golang-migrate from the same `recess-db-migrate` image, keeps the data; `scripts/migrate-local.sh`) or `make reset` (wipes volumes) to apply it locally. In k8s the `db-migrations` Job applies pending migrations with golang-migrate (`migrate up`) from the `recess-db-migrate` image. Every build of that image from `main` (`db-migrate-image.yml`, on changes under `shared/db/`) pins `sha-<short>@<digest>` in the Job through a recess-deploy pull request that merges once its checks pass, so a new migration reaches the cluster without a manual bump and before the services that need it are released: it must keep working with the release already running ("Deploy pull requests" in `RELEASING.md`).

Each service that talks to Postgres has its own group role (`svc_game`, `svc_auth`, `svc_user`, `svc_chat`, `svc_rating`, `svc_notification`) with grants on the tables its queries use and nothing else; services log in as a member of that role and never own objects. Every object belongs to the role that runs the migrations (the `postgres` superuser in docker-compose, the database owner in the cluster, which needs `CREATEROLE` unless the group roles exist already). match-service and ws-gateway have no database access. The grant table, the rules for adding a table or a query, and the tests that enforce them: `shared/db/README.md`.

Services read their connection string from `DATABASE_URL`, or from the file named by `DATABASE_URL_FILE` when that is set (`config.LoadDatabase`). With the file, the pool reads it again before every new connection and logs in with the user and password it holds (`pgpool.WithDSNFile`), so a credential the secrets manager rotates into a mounted Secret takes effect without a restart. Connections already open keep their credential until the pool retires them (`MaxConnLifetime`, one hour by default), so a replaced credential must stay valid at least that long. Only the user and password come from later reads; every other setting stays that of the first read. A file that cannot be read or parsed fails new connections rather than reusing an older credential. Behind PgBouncer a rotated credential works only when PgBouncer looks credentials up in Postgres (`auth_user` / `auth_query`, as the compose production profile does), not from a static `auth_file`. Compose uses `DATABASE_URL`.

Hot query indexes, the EXPLAIN test that proves them and local profiling with `pg_stat_statements`: `docs/database-performance.md`.

A separate `unleash` database exists for the feature flag service (Unleash), with its own user and credentials.

### Valkey

Valkey 9, Redis-compatible; the code and configuration keep the Redis name.

Used for caching, Pub/Sub, rate limiting, presence tracking, matchmaking queues, and turn timers (via Asynq).

Full key inventory with TTLs and owners: `shared/redis-keymap.md`.

## Shared Module

The `shared/` directory contains code used by multiple services:

| Path | Purpose |
|------|---------|
| `shared/proto/` | Protobuf definitions + generated Go stubs |
| `shared/grpcclient/` | gRPC client connections (otelgrpc, no DNS service config, spans for calls that fail before resolution) |
| `shared/events/` | Async event structs: Redis Streams payloads, Asynq task payloads and Pub/Sub messages |
| `shared/domain/rating/` | ELO/MMR engine |
| `shared/domain/matchmaking/` | Matchmaker algorithm |
| `shared/middleware/` | JWT auth, OpenTelemetry, JSON Schema validation, body limits, panic recovery |
| `shared/schemas/` | JSON Schema definitions (source of truth for API DTOs) |
| `shared/redis/` | Redis client wrapper |
| `shared/health/` | `/readyz` handler and dependency checks (Postgres, Valkey, gRPC peers) |
| `shared/telemetry/` | OpenTelemetry setup (traces, metrics, logs) |
| `shared/profiling/` | Internal pprof listener for Pyroscope (see "Profiling (pprof)") |
| `shared/config/` | Environment variable loader |
| `shared/db/migrations/` | SQL migrations |
| `shared/errors/` | Shared API error types |

The monorepo uses a Go workspace (`go.work`). The repo root is not a module, so run all Go tests with `make test-go`; package paths such as `go test ./shared/...` work from the root.

## Turn Timers & Match Expiry

Both use **Asynq**, a distributed task queue backed by Redis. Tasks are persisted and each one is handed to a single worker at a time, so horizontal scaling is safe. Delivery is at-least-once: a task is retried after a handler error, a timeout or a crash before the ack, so every task handler must be idempotent.

- **Turn timers** (game-server): scheduled when a turn starts, cancelled on move or pause. A session without a turn timeout (every solo session) never schedules one. The turn and ready timeout handlers return an error on a transient failure (a store call), so Asynq retries the task (up to 3 times); a session that is gone, finished or paused, and a turn that already ended, complete the task as a no-op. A session's event log (`events:session:*`) is appended and persisted detached from the request context, so a client that disconnects after the final move does not lose the `game_over` event or the replay.
- **Match expiry** (match-service): scheduled when a match is proposed, cancelled when it is accepted or declined.
