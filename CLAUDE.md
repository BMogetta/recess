# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

### Docker (primary development workflow)

```bash
make up          # Start data layer + every Go service (postgres, redis, all 8 services)
make up-app      # Add traefik + frontend + unleash
make up-all      # Add full observability stack (OTel, Tempo, Loki, Prometheus, Grafana)
make up-prod     # Start with production profile (adds PgBouncer + pg-backup + cloudflared)
make up-openbao  # make up-app with auth-service signing in a local OpenBao (transit)
make up-test     # Start with TEST_MODE=true for e2e tests
make up-test SERVICES="frontend user-service"  # Rebuild and restart only these (keeps build metadata)
make down        # Stop all services
make migrate     # Apply pending migrations to the running local Postgres (keeps data)
make reset       # Hard reset — wipes volumes, images, and networks
```

The base profile (no `--profile`) starts all eight Go services on purpose:
game-server alone is not usable without auth-service and user-service.

### Backend (Go)

The monorepo uses a Go workspace (`go.work`) with 9 modules (8 services +
`shared`). Package paths under a module work from the repo root, but the root
itself is not a module, so `go test ./...` there fails.

```bash
# Run all Go tests across all modules (container tests skip without Docker,
# fail under CI; TESTUTIL_DOCKER in docs/testing.md)
make test-go
make test-go GOTEST_FLAGS="-race -count=1"   # as CI runs them

# Run tests for one module
go test ./shared/...

# Run tests for a specific package
go test ./services/game-server/internal/domain/runtime/...

# Run a single test
go test -run TestName ./path/to/package/...

# Run the game server locally (outside Docker)
cd services/game-server && go run ./cmd/server

# Lint like CI: golangci-lint (pinned version) in every module + Biome check
# + frontend test type check.
# Exits non-zero on any finding. The root .golangci.yml (shared by every
# module) adds gosec, bodyclose, noctx, errorlint, contextcheck,
# sqlclosecheck, rowserrcheck and sloglint to the defaults; suppress a finding only
# with `//nolint:<linter> // <reason>`. It also runs `make check-compose-ports`
# (published compose ports must bind to loopback).
make lint

# Apply the full DB migration chain on fresh Postgres (needs Docker)
make check-migrations

# Check the Prometheus alert rules, run their promtool unit tests and check
# the Alertmanager config (needs Docker; pinned images)
make check-alerts
```

Before pushing a Go change, run `make patch-coverage` (local estimate of the required `codecov/patch` check; docs/testing.md, "Patch coverage before pushing").

### Frontend

```bash
cd frontend
npm run dev       # Vite dev server
npm run build     # TypeScript check + Vite production build
npm test          # Vitest unit tests
npm run test:ui   # Vitest with UI
npm run typecheck:tests  # tsc over src/ including test files (build skips them)
```

### E2E Tests (Playwright)

```bash
make up-test           # Start in test mode
make seed-test         # Create test players → frontend/tests/e2e/.players.json
make smoke-test        # Fast API smoke test with curl (~5s, no browser)
make test              # Run all Playwright tests
make test-one NAME="partial test name"  # Run single test
make test-flags        # Only the feature flag specs (flip Unleash flags)
make test-ui           # Interactive Playwright UI
make clean-test        # Remove auth state and player fixtures
```

`PREBUILT=1` on `make up-test` / `make seed-test` skips every image build and
uses the `recess-*` images already loaded; the E2E workflow builds them in
parallel jobs first. Specs share one stack across workers: use the player pool
fixtures and find rooms by id or code (see docs/testing.md). Specs that flip
Unleash flags are named `flags-*.spec.ts` and run in the `flags` project, after
every other spec and one at a time, because a flag is global to the stack. They
run only with `E2E_FLAG_SPECS=1` (CI, `make test`, `make test-flags`).

### Setup

```bash
make setup    # Check required tools + install frontend deps
```

### Code Generation

```bash
# Regenerate frontend/src/lib/schema-generated.zod.ts from JSON Schema definitions
# Generates Zod schemas + inferred TypeScript types
make gen-types

# Regenerate protobuf Go stubs from .proto definitions
# Requires: protoc, protoc-gen-go, protoc-gen-go-grpc
make gen-proto
```

### Adding dependencies

When adding a new external tool or dependency that is required to build or run
the project, also add it to `make setup` in the Makefile so it is checked
during environment verification.

### Changing Traefik routes

When adding, removing, or modifying Traefik routing rules in `docker-compose*.yml`,
also update `scripts/test-routing.sh` to match. Run `make test-routing` to verify.

## Architecture

Recess is a **microservices monorepo**. All services live under `services/` and share code via `shared/` through a Go workspace.

### Services

| Service | Purpose | HTTP | gRPC |
|---------|---------|------|------|
| `services/game-server` | Game engine, lobby, sessions, bots | 8080 | 9080, 9180 (dead letters) |
| `services/auth-service` | GitHub OAuth, JWT issuance/validation | 8081 | 9081 (dead letters only) |
| `services/user-service` | Profiles, friends, bans, mutes, reports, admin, settings | 8082 | 9082 |
| `services/chat-service` | Room messages, DMs | 8083 | — |
| `services/ws-gateway` | WebSocket hub, real-time fan-out | 8084 | — |
| `services/rating-service` | ELO/MMR calculations, leaderboards | 8085 | 9085, 9185 (dead letters) |
| `services/notification-service` | In-app notifications, Redis consumer | 8086 | 9086 (dead letters only) |
| `services/match-service` | Ranked matchmaking queue | 8087 | 9087 (dead letters only) |

Each service also serves `net/http/pprof` on an internal port, its HTTP port
minus 2000 (6080 to 6087), through `shared/profiling`, on loopback unless
`PPROF_ADDR` opens it (`PPROF_ENABLED=false` disables it). Never route it through Traefik, publish it in Compose or mount
it on a main router; see "Profiling (pprof)" in `docs/architecture.md`.

game-server exposes gRPC on `:9080` implementing `lobby.v1.LobbyService` (CreateRankedRoom, CancelRankedRoom) and `game.v1.GameService` (StartSession, IsParticipant, GetRoomPlayers). match-service calls CreateRankedRoom and StartSession, and CancelRankedRoom when StartSession fails; ws-gateway calls IsParticipant and GetRoomPlayers.

Dead letters: every service with a Streams consumer group or an Asynq server serves `deadletter.v1.DeadLetterService` (`shared/deadletter`) for its own DLQ entries and archived tasks, with its own Redis ACL user. user-service is the only caller: its admin endpoints (`/api/v1/admin/dead-letters`) list, replay and discard them and audit every action.

bot-runner (`services/game-server/cmd/bot-runner`) is not a service: it is a separate command, built from the game-server module but not into its image, that plays ranked matches as an external API client with game-server's bot engine. Bots sign in on auth-service's internal `/auth/bot-login` and play over the public HTTP and WebSocket routes. In backfill mode each bot serves its own Asynq queue and waits for match-service to activate it.

All traffic from the frontend goes through **Traefik** (reverse proxy). There is no direct service-to-service HTTP — inter-service calls use gRPC (synchronous) or one of three async transports.

### Communication Patterns

- **gRPC + Protobuf** — synchronous calls where the caller needs a response (e.g., match-service → rating-service to fetch a player's MMR when they join the ranked queue). Proto definitions live in `shared/proto/`.

- **Redis Streams** — async fan-out events: one publisher, multiple consuming services, each service consumes once across its replicas via a consumer group. Used for `game.session.finished` (rating + user + match) and `player.banned` (auth + match + notification). Stream name = event name; one consumer group per consuming service. Producer + consumer helpers in `shared/streams/`.

- **Asynq** — async point-to-point tasks: one producer, one consuming service. Used for game-server timers (turn timeouts), match-service expiry, `bot:activate:{botID}` (match → bot-runner), `notification:friendship-*` / `notification:achievement-unlocked` (user → notification), `audit:record` (game-server and chat-service → user-service, enqueued from a transactional outbox in `shared/taskoutbox`). Built-in retry, scheduling, DLQ. Tasks live on per-service queues (`game`, `match`, `notification`, `user`), except bot activations, which use one queue per bot (`bot-activate:{botID}`) because an Asynq server consumes every task in the queues it serves.

- **Redis Pub/Sub** — async fan-out where every consumer **replica** must see every message:
  - Per-connection WS hubs (`ws:room:{roomID}`, `ws:player:{playerID}`) — only the pod hosting the connection has a relevant subscription, so fan-out is naturally targeted.
  - ws-gateway service consumer (`player.session.revoked`, `admin.broadcast.sent`) — every ws-gateway replica must receive each event so the right pod can disconnect a player or each pod can broadcast to its own clients. Streams or Asynq with a single consumer group/queue would deliver to only one pod, which is wrong here.
  - Other channels still on Pub/Sub for legacy reasons (`player.unbanned`, no consumer wired today): no functional need to migrate.

  Pub/Sub consumers in this repo MUST be naturally idempotent or fan-out-safe — a global SETNX dedupe across replicas breaks the fan-out semantic.

- **REST/JSON** — frontend ↔ services only, never service-to-service.

All async events carry an `event_id` UUID for idempotency. Event structs live in `shared/events/`, and so do the stream, channel, queue and task names (`names.go`): producers and consumers both use those constants (or the `shared/ws` key helpers), never a literal; `TestNamesAreNotSpelledAsLiterals` fails otherwise. See `shared/contracts.md` for the complete contract map and versioning rules.

### Shared Module (`shared/`)

- `shared/proto/` — Protobuf definitions + generated Go stubs (rating, user, lobby, game)
- `shared/events/` — Async event structs (Streams payloads, Asynq task payloads, Pub/Sub messages)
- `shared/streams/` — Redis Streams Producer + Worker (consumer group + claim loop + DLQ)
- `shared/grpcclient/`: every gRPC client connection is `grpcclient.New(addr)`, never `grpc.NewClient`: it adds otelgrpc, turns off the DNS TXT service config lookup (a hanging lookup held the first call past its deadline) and records calls that fail before name resolution
- `shared/domain/rating/` — ELO/MMR engine (shared between game-server and rating-service)
- `shared/domain/matchmaking/` — matchmaker algorithm (shared between match-service and the `services/game-server/cmd/simulate` tool)
- `shared/middleware/` — JWT auth, OpenTelemetry HTTP middleware, JSON Schema request validation
- `shared/clientip/`: the visitor address behind Cloudflare and Traefik (`Cf-Connecting-Ip`, else the rightmost untrusted `X-Forwarded-For` entry per `TRUSTED_PROXY_CIDRS`, else the peer), for game-server's rate limit and auth-service's session address
- `shared/schemas/` — JSON Schema definitions (single source of truth for API DTOs)
  - `shared/schemas/defs/` — reusable type definitions (`$ref` targets)
  - Root-level `*.request.json` / `*.response.json` — endpoint-specific schemas
- `shared/redis/` — Redis client wrapper
- `shared/health/`: `/readyz` readiness handler and dependency checks. Every service serves a static `/healthz` (liveness) and a `/readyz` that probes only the dependencies it cannot serve without (listed in its `cmd/server/readiness.go`, and exported on `/metrics` as `recess_readiness_check` / `recess_ready` through `health.NewCollector` with the same checks); optional ones (Unleash, OTel) never fail readiness. Service images are distroless (no shell), so every `cmd/server` main calls `health.ExitIfHealthcheck` first and Compose healthchecks run `["CMD", "<binary path>", "healthcheck"]` with the path from the Dockerfile (`/bin/...` or `/app/...`) (base image choice: `docs/infrastructure/docker.md`)
- `shared/telemetry/` — OTel setup (traces, metrics, logs)
- `shared/logsafe/`: `logsafe.Value(s)` / `logsafe.Err(err)` escape line breaks and control characters. Wrap every request- or peer-derived value (URL path, body fields, URL params, a peer's reply or an error that embeds one) before it goes into a log call; CodeQL's `go/log-injection` recognises it as a sanitizer
- `shared/profiling/`: internal pprof listener (`profiling.Start(ctx, config.LoadProfiling("127.0.0.1:608x"))` in each `main`) for Pyroscope to scrape
- `shared/config/` — Environment variable loader
- `shared/db/migrations/` — SQL migrations as `NNN_name.up.sql` (golang-migrate format, up only). In k8s the `db-migrations` ArgoCD Job applies them with `migrate up` from the `recess-db-migrate` image. In docker-compose the directory is mounted as the postgres `/docker-entrypoint-initdb.d`, which runs only on the first boot of an empty volume, so a new migration on an existing volume is applied with `make migrate` (`make reset` only when the init scripts themselves changed); the `000_init-databases.sh`, `997_record_migrations.sh`, `998_grant_permissions.sh` and `999_apply_dev_seed.sh` scripts there run only in that compose path. `shared/db/seeds/dev.sql` (test fixtures) and `prod.sql` (real owners) are split. Each service has a Postgres group role (`svc_game`, `svc_auth`, ...) granted only the tables it uses; services never own objects. A migration that adds a table grants it to the services that use it, and a query that needs a new table or verb needs a grant migration; both update the grants table in `shared/db/README.md` (`shared/db/roles_test.go` compares it with the database). Store tests run as the service role (`testutil.NewServiceDSN`).
- `shared/errors/` — Shared API error types

### Frontend (`frontend/`)

React 19 + TypeScript app served via Nginx in Docker.

- **Routing:** TanStack Router (file-based, `src/routes/`)
- **Server state:** TanStack Query
- **Client state:** Zustand (`src/stores/`)
- **Linting:** Biome
- **Testing:** Vitest (unit), Playwright (e2e in `tests/e2e/`)

Feature modules in `src/features/`: `admin`, `auth`, `devtools`, `errors`, `friends`, `game`, `lobby`, `notifications`, `profile`, `room`, `system-status`.
Game renderers (pluggable) in `src/games/`: `borderwatch`, `bureaucracy`, `centralyard`, `containmentprotocol`, `forgedprovenance`, `rootaccess`, `tictactoe`.

#### Game Package Boundaries

Each game directory (`src/games/{game}/`) is a self-contained package with a
barrel `index.ts` that exposes its public API: main component, state type,
rules component, card types, and assets.

- All exports in internal files **must** have `/** @package */` JSDoc.
  This marks them as package-private — only importable within the same game
  directory. External code must import from the barrel (`@/games/{game}`).
- Biome's `noPrivateImports` rule enforces this for relative-path imports.
  Aliased `@/` imports are not yet resolved by Biome (known limitation).
- When adding a new game: create `src/games/{game}/index.ts`, annotate all
  internal exports with `/** @package */`, and register in `registry.tsx`
  importing from the barrel (renderer, rules, shortcuts and the rest).

Card UI kit in `src/ui/cards/` — game-agnostic animated card components (Card, CardHand, CardPile, CardZone) powered by Framer Motion (`motion` package). Each game provides its own face content via render props (e.g., `CardFace` in rootaccess). The kit handles flip, hand cards that stand upright and grow toward the viewer on hover or keyboard focus (instantly with reduced motion), fan layout, fly animations, and AnimatePresence transitions.

Hand sorting: a card game orders the local hand with `useHandOrder(gameId, entries, keys, modes)` and passes its `cards` and `reorder` to `CardHand` (`onReorder`, plus a `HandSortMenu` in the `toolbar` slot). Modes are `drawn`, `value`, `suit`, `type` and `manual`; each game offers only the ones that mean something for it, with its own sort keys. The chosen sort is remembered per game in the `hand_sort` player setting; dragging a card along the hand or Alt + Left / Right on a focused card switches that table to `manual`, which is never stored (card ids are per session) and is dropped when the player picks a sort again. Reordering works on the opponent's turn (cards stay focusable, marked `aria-disabled`) and on blocked cards; a drag released away from the hand springs back. Selection is by card id, so it follows the card.

Avatars: render a player with `Avatar` from `src/ui/avatar` (`playerId`, `size` `xs`..`xl` or `fill`, optional `label`, `spec`), never the GitHub `avatar_url` or an initial in a circle. It draws the DiceBear Lorelei SVG from an avatar spec. Player lists carry each player's spec (`avatar`, `friend_avatar`, `other_avatar`; see "Avatars in player lists" in `shared/contracts.md`), so a list passes `spec={item.avatar ?? null}` (`avatarFromList(entry)` for a roster lookup) and sends no request: `null` means the list has none and shows the deterministic default from the player id. Only where no list provides one (a profile page, the own header avatar) leave `spec` out: the stored spec is then fetched through the shared profile query, with the default shown until then, so nobody has an empty circle. A new player list must carry the spec too: user-service joins its own table, other services call `user.v1.UserService.GetAvatars` once per list through `avatar.Lookup` and serve the list without avatars when it fails. In a game renderer, wrap each seat's avatar in `SeatReaction` (`src/ui/reactions`) so quick reactions show beside it. Specs are only ever built from the `defs/avatar_spec.json` enums; `AvatarBuilder` edits one and `defaultAvatarSpec` must stay in step with `avatar.Default` in `shared/avatar` (shared fixture).

Card sizes come from the `--card-w-sm/md/lg` and `--card-ratio` tokens in `global.css`, so a container can scale cards by overriding them, and each card is an inline-size container named `card` that faces can query.

Card faces: card text always renders in full, never truncated, clamped, clipped or hidden because a card is small. Put every text block of a face in `FitText` (`src/ui/cards`): its class gives the box and the largest font size, and it steps the size down (binary search in the unit-tested `fitMath.ts`, floor `FIT_MIN_PX`) until the text fits, re-fitting on resize and font load; words break only at real break points. Root faces and backs in `CardFaceFrame` (marks `data-card-face`, clips the art to the card, is a `card-face` inline-size container) and lay them out in card units: `cqw` (the card is 100cqw by 140cqw), font sizes as `calc(N * var(--card-text-unit))`, line height `var(--card-line-height)`, plus the `--card-*` geometry tokens and `--color-suit-*` hues in `global.css`. The only face without rules text is an explicit thumbnail variant (Root Access `compact`). Build faces from data, not per card: each card is a record (`cardData.ts` in the game) resolved to glyphs and shapes kept in lookup maps, rendered by one face per card kind out of small primitives with their own module CSS (Borderwatch: `Pennant`, `Shield`, `Ribbon`, `SealedScroll`, `WaxSeal`; Bureaucracy: `FolderSheet`, `CaseStamp`, `DossierGlyph`; Central Yard: `PaperSheet`, `Tape`/`HangTag`, `InkDrawing`, `TallyMarks`, `Stamp`; Containment Protocol: `BlueprintSheet`, `WarningBand`, `HazardPlacard`, `BuildDiagram`, `ClueChips`, `RedactionBars`). Per-card variation goes through custom properties or data attributes on the primitive, never a CSS rule per card, and cards that differ by hue also differ by shape or pattern. Each card game exports a gallery built on the kit's `CardGallery` (every card at every app size, `/dev/games?game=gallery`); `tests/fit/card-text.spec.ts`, part of `npm run test:fit`, fails if any face text overflows, is clipped, hidden or clamped there.

Game pieces: tokens, counters and other non-card pieces that carry meaning get a themed drawing, not a bare number or a plain dot. Build them like faces: an SVG primitive per game with its own module CSS, whose states (earned or locked, charged or spent) come from a lookup map and differ by outline or glyph as well as hue (Root Access `AccessToken` / `AccessTokenTrack`: hex chips with a key or a padlock; Containment Protocol `SupplyToken`: scanner lenses and cartridge fuses; Bureaucracy `TrayToken`: Liability Tray stacks of folder edges with the type glyph, a heavy outline and warning notch one away from a sanction, crossed out at four; Forged Provenance `Crate` / `CrateStack` / `SealTrack` / `TileTrack`: nailed crates with a wax seal face down, a solid framed intact vessel for a relic and a dashed cracked frame for the forgery, stacks drawn as the top crate over one edge per further crate, wax rosette seals against dashed empty rings, and crates owned out of four with lost ones as slashed dashed slots; Borderwatch `CampaignToken`: the seat's post flags, sealed and broken order letters, and ribbon `PileTag` captions; Central Yard `YardToken`: Respect Seal stamps, goods chits cut to a shape per good, bonus tickets and hang-tag `PileTag` captions, plus the supply's goods stacks and face-down bonus piles, drawn as the top piece over one edge per further token and as a slashed dashed outline once empty, and the yard control medallion, solid with a star while someone leads and dashed with an equals sign while tied). Counts without a fixed total show one piece and a short count (`TokenTally`); `useSettledCount` (`src/hooks`) tells which pieces were just gained. The pieces are `aria-hidden`; the row that holds them carries one accessible name with the count ("Access Tokens: 3 of 7"), and a short visible count may sit beside them. A flourish on a change (a token just earned) plays only when `useReducedMotionPreference()` is false and its CSS duration uses `--motion-scale`.

Game layout: every game renderer renders into `GameTable` (`src/ui/layout/`), which fits the space below the app header so a game never scrolls the page. Render fixed overlays (modals, round and match summaries) outside the table or through a portal: a size container is the containing block of its fixed descendants. `npm run test:fit` checks every game scenario of `/dev/games` at desktop, tablet and phone sizes for page scroll and for the board and own hand staying on screen; run it after changing a game layout. CI runs it in the `Frontend fit` jobs (three shards, against a development build served by `vite preview`).

Game table: `GameTable` composes a game like a real table instead of a page grid. A felt dominates the screen; the `top` seat (opponent's hidden hand and compact counters) and the `bottom` seat (own hand) overlap the felt's edges, `objects` (decks, discard) lie on the felt beside the board, and `overlay` floats over the board cell without taking layout space. The felt pads by `--gt-top-in` / `--gt-bottom-in`, the same amounts the seats reach over it, so a seat never covers the board; a game whose seats hold plates instead of cards sets `--gt-top-reach` / `--gt-bottom-reach` on the root (TicTacToe). The root is the `game-table` size container and keeps the `gv-board` / `gv-hand` test ids, so `test:fit` covers it. Its look comes from tokens per theme in `global.css`: the live game page around a table is a plain room with a vignette (`--color-room`, `--color-room-edge`, painted by `Game.module.css`), the felt (`--color-felt`, shaded edge `--color-felt-edge`) sits in a rail with depth (`--color-rail`, `-hi`, `-lo`, the felt's border, so it takes inner space) dropping a shadow onto the room (`--color-table-drop`), with a pool of light on the centre (`--color-table-light`) and card shadows on the felt; high contrast zeroes the vignette, edge shade and light in `preferences.css`, and `preferences-contrast.test.ts` checks text tokens on the room and felt. The far seat and the felt share one plane (`data-table-plane`, a subgrid over the parent's rows) that the table perspective preference tilts with `--table-plane-transform`; flat it has no transform, so it changes nothing; tilted it is a stacking context, so the seats stay above a card flying onto the board. Code that turns client coordinates into positions on the table goes through `readPlane` (`src/ui/plane/`): it reads the plane's corner probes and maps screen points back onto the tilted plane (BoardStage pointer math, card kit flights, `useFloatingHeight`), and returns null on a flat table, where plain client offsets are exact. Guidance: use overlap and z-order on purpose (hands straddle the rail, a fanned stack draws over its neighbours), keep status and actions in a slim bar (in a seat column on wide tables, floating over the board on compact ones; `useFloatingHeight` measures how far the bar reaches over the board and feeds the board stage's `insets`), and put secondary text (legends, limits, reminders) behind `TableNotes`, the shared disclosure, instead of a permanent panel. Each game can lay a table material from its own world on the felt (`material` prop; class in the game's folder, `tableMaterial.ts` plus `TableMaterial.module.css`): quieter than the cards, tokens per theme checked by `TABLE_MATERIALS` in `styles/__tests__/preferences-contrast.test.ts`; the Appearance preference "Table style" (`table_style`, `data-table-style="felt"`) and high contrast show plain felt instead. Every table card gets a rim (`--card-rim` from `--color-card-rim`) so it separates from the surface under it.

Sound: never call `sfx.play` with a file key from feature or game code. Games play events from their sound map (`src/games/{game}/components/sounds.ts`, `defineGameSounds`, exported through the barrel and listed in `GAME_SOUNDS`), which declares every event of the game with a catalog key or `null`; `playSound(game, event)` is silent for `null` or a missing file, and its delays scale with the animation speed. UI sounds go through `playUiSound(event)` with one of the ten `UI_SOUND_EVENTS`, which follows the player's `ui_sound_profile` (events, trigger points and files per profile: `docs/frontend/ui-sounds.md`). A new game event goes into the map first. See `docs/frontend/sound.md`; background music will be a sound map on the `music` category.

Round and match summaries: every game ends on the shared `SummaryDialog` (`src/ui/summary/`, on `ModalOverlay`): kicker, headline with the result in words, reason line, a game body, the ranked rating line and the actions, with the headline and reason in a polite live region. Focus starts on the headline, never on an action, so a key meant for the board cannot leave the room. The end of the match is the platform's `GameOverPanel` (`features/game`): it adds the headline (you won, a player wins, draw or team outcome), the rating change read from the player's rating history and matched by session id (`useRatingChange`, ranked participants only) and the game over actions (rematch, back to queue, back to lobby, replay); it opens a moment after the game ends so the final move shows, and closing it leaves those actions under the board with a Show summary button. Bodies take the platform result (`SummaryResult`) over the game state when the state never reached its own end (surrender, abandoned cooperative game). A game supplies its part as a `GameMatchSummary` (`reason` and `Body`) registered in `GAME_SUMMARIES` in `registry.tsx`. Games with rounds render their own round summary on the same shell and leave the last round of a match to the match summary. `test:fit` checks every summary at desktop, tablet and phone sizes in English and Spanish.

Emoji picker: message inputs get emoji through `EmojiPickerButton` plus `useInsertAtCaret` (`src/ui/emoji/`), never a new picker. It is frimousse in a `Popover`, with the sender's `emoji_skin_tone` applied on insert (only to emoji that take a modifier; received emoji are never re-toned). The picker body (`EmojiPickerPanel`, with frimousse) is a lazy chunk, so keep frimousse imports out of the button and other eager modules. Emojibase data is served from our own origin by `vite-plugins/emojibase.ts` (`/emojibase/<version>/`); never point frimousse at a CDN.

GIF picker: message inputs get GIFs through `GifPickerButton` (`src/ui/gif/`), next to the emoji button; it hides itself when `GET /api/v1/dm/gifs/config` says GIFs are off. Render a message's `gif` with `GifImage interactive` (a play/pause toggle; still frame under reduce motion until hovered or tapped; no referrer). GIPHY is only called by chat-service with the server-side `GIPHY_API_KEY`, never from the browser, and never with retries (one app-wide hourly budget, `gif:budget`); GIFs load from GIPHY's CDN and are never rehosted.

Board stage: put the board inside `BoardStage` (`src/ui/stage/`), never in a scrolling box. The content keeps a fixed natural layout size and is scaled to fit (`maxFitScale` lets big screens enlarge it); players zoom with pinch, Ctrl/Cmd + wheel, `+` / `-` or the controls, pan by dragging or with the arrow keys when zoomed, and `0` fits again. A press becomes a pan only after a few pixels, so board buttons keep working; elements with their own drag opt out with `data-stage-nopan`. The zoom controls sit in the top-left corner of the stage in every game (away from the hand, actions and status at the bottom), and the fit view keeps them clear on its own. `insets` keeps other floating overlays clear at fit, `controls={false}` plus `BoardStageControls` is only for a game that must place the zoom buttons elsewhere, and the `ref` handle (`zoomIn`, `zoomOut`, `fit`, `zoomTo`, `panBy`, `reveal`, `getView`) drives it from game code. The view math is pure (`stageMath.ts`) and unit tested. Card kit flights compensate for the stage scale, so cards fly into a zoomed board correctly.

Move hints: a game shows hints only through `useHintsEnabled()` (`src/ui/hints/`), which is the player's `show_move_hints` setting and is always false inside `HintsAllowed allowed={false}`, which the game screen wraps around ranked sessions. A hinted move (a legal hand card, target or cell) gets the dashed `hintTargetClass` outline plus a `HintMarker` glyph badge, never colour alone, and its accessible name says it in words (a board target's name already names the action); hand and zone cards take `hint: true` on their `CardEntry`, and the kit draws both on the card's pose so the mark follows it through flights and hover growth. Hints point out legal moves and one-move facts (a sale that is possible now, a cell that wins or blocks a win at once), never deeper bot strategy.

Keyboard shortcuts: one action catalog built on `@tanstack/react-hotkeys` (`APP_HOTKEYS` in `src/features/shortcuts/catalog.ts`; never add a raw `keydown` listener for a shortcut). Each action is a `defineAppHotkeys` entry with a stable id (saved bindings are keyed by it), a default binding, a scope (`global`, `hand`, `stage` or the game id) and i18n keys in `meta` (`name`, plus `group` to share one overlay row). Global actions live in `GLOBAL_HOTKEYS` (`src/ui/shortcuts/`), hand keys in `HAND_HOTKEYS` (`src/ui/cards/`), zoom keys in `STAGE_HOTKEYS` (`src/ui/stage/`), and each game declares a `GameShortcuts` record in `src/games/{game}/shortcuts.ts` (`boardStage`, `hand`, its `hotkeys` scoped to the game id, and `fixed` keys that cannot be rebound, such as hand navigation from `CARD_HAND_NAV_SHORTCUTS`), exported through its barrel and registered in `GAME_SHORTCUTS`. Register an action where it lives with `useGameHotkeys(gameId, bindings)` (activates the game scope), `useHandHotkeys` or `useActionHotkeys`, passing `enabled` for when it can run; they keep TanStack's `ignoreInputs: 'auto'` and skip every action while a modal is open. `?` (or the top bar keyboard button) opens the one `ShortcutsOverlay`, which reads the catalog with the player's bindings; Settings > Keyboard rebinds, detects conflicts (`scopesOverlap`: two games never overlap, hand and stage overlap the games that show them) and resets, and `HotkeysRoot` saves the differences from the defaults in the `hotkeys` player setting (`single_key_shortcuts` turns single character keys off). Defaults and the full flow: docs/frontend/overview.md, "Keyboard shortcuts". `Shortcuts.test.tsx` fails on conflicting defaults, missing locale keys, or a game whose `boardStage` or `hand` disagrees with whether it renders `BoardStage` or a hand.

#### Styling Guidelines

##### Typography & Units

- `--font-scale` is a **unitless multiplier** (default `1`) for the viewport
  steps (see Responsive). The player's font size preference scales the root
  font size instead (`data-font-size` on `<html>`), so the two compose.
- All `--text-*` tokens are already pre-multiplied: `calc(Nrem * var(--font-scale))`.
  Never multiply by `--font-scale` again at the usage site.
- Text and form controls use `--font-body` (the house face, JetBrains Mono, by
  default); the font family preference swaps it. `--font-mono` is only for
  text that must stay monospace.
- Typography → always `rem`-based tokens (`--text-sm`, `--text-base`, etc.)
- Component spacing → `--space-N` tokens (px internally, scale with layout not font,
  and multiplied by `--density` for the density preference)
- Borders, radius, shadows → raw `px` values, they do not scale with font
- Never hardcode color values in component rules — always use semantic tokens
  (`--color-interactive-glow`, not `rgba(212, 168, 83, 0.2)`)

##### Tokens

- Always use semantic variables (`--color-bg-surface`, not primitives like `--slate-900`)
- Spacing only via `--space-N` tokens, never hardcoded pixel values
- Z-index only via `--z-*` scale tokens (`--z-dropdown`, `--z-modal`, `--z-toast`, etc.)
- Cursors only via `--cursor-*` tokens (`cursor: var(--cursor-pointer)`, never
  `cursor: pointer`), so the cursor style preference reaches them;
  `scripts/check-css-rules.mjs` fails on the bare keyword
- For themes, the accent color is always `--color-interactive`
- CSS durations: `calc(<time> * var(--motion-scale))` or `var(--transition)`, so the
  animation speed preference (1, 0.5, 0) reaches them

##### Player preferences

Settings > Appearance preferences (font family and size, accent, density,
hand card size, table style, table perspective, cursor style, high contrast, colour vision palette, animation speed) apply through tokens
only: `applyPreferences` (`src/lib/preferences.ts`) mirrors each one onto a
`data-*` attribute of `<html>`, and `src/styles/preferences.css` (loaded after
`global.css`) maps the attributes to token values for each of the four themes.
Components never read these settings.

- A token one of these preferences should move gets a value in
  `preferences.css` for every theme. `styles/__tests__/preferences-contrast.test.ts`
  checks every accent (text and fills 4.5:1, focus ring 3:1), high contrast
  (secondary and muted text 7:1, opaque borders 3:1) and colour vision palette
  (4.5:1, and apart under a simulated deficiency) in every theme.
- Colour is never the only cue: factions, cable colours and other colour-coded
  pieces also differ by glyph, letter, shape or pattern.
- Motion (the `motion` package): use `useReducedMotionPreference()` instead of
  `useReducedMotion()` (it adds the player's reduce motion and speed none;
  Biome `noRestrictedImports` enforces it), and
  `scaleTransition(t, useMotionScale())` for the fast speed. Speed none sets
  `MotionGlobalConfig.skipAnimations`. Timings that gate game logic keep their
  speed.
- Preference fonts are self-hosted under `public/fonts/<family>/` with their
  OFL licence file and declared in `styles/fonts.css` without preloading, so
  only the chosen face downloads. No third-party font host.
- Cursor sets follow the same pattern: static 32px PNGs with a 64px `@2x`
  copy under `public/cursors/<set>/` with the set's licence file, wired to
  the `--cursor-*` tokens in `preferences.css` with the keyword as fallback.
  No animated cursors; high contrast always resets to the system cursor.
  Source, licence and hotspots of every set: `docs/credits.md`.

##### Components

- Buttons: `.btn` + `.btn-{variant}` classes from global.css, never inline styles for buttons
- Cards: `.card` class from global.css, overrides in `.module.css`
- Do not create new utility classes without updating `global.css`
- Dropdowns, popovers and menus overlay content in a z-layer anchored to their
  trigger; they never displace layout. Build them with `src/ui/popover`
  (`Popover` + `usePopover` for panels, `Menu` / `MenuItem` for action menus):
  portaled at `--z-popover`, flip/shift inside the viewport, Escape,
  outside-click and focus-out to close, `aria-expanded` / `aria-controls` on
  the trigger. Full dialogs stay on `ModalOverlay`.
- Destructive row and panel actions (remove a friend, block a player) sit
  behind an options menu and ask first with `ConfirmDialog`
  (`src/ui/confirm`), never `window.confirm` (Biome enforces it). Render it
  inside the component that opens it, so a confirmation opened from a popover
  keeps that popover open behind it.

##### Icons

- Every UI icon comes from the shared set in `src/ui/icons`:
  `<Icon name='settings' />`. Never draw a UI icon as inline `<svg>` or keep
  a local icon helper in a component. Game art (card emblems, heraldry,
  placards, ink drawings, dice and coin faces, board graphics, avatar art) is
  illustration, not a UI icon, and stays in the game's own components.
- The set is backed by `lucide-react` (pinned exact version). Icons are
  imported by name in `src/ui/icons/icons.ts`; the package has no side
  effects, so production builds tree-shake it to the icons listed there.
- Sizes are fixed: `size='xs' | 'sm' | 'md' | 'lg' | 'xl'` (default `md`),
  mapped to the `--size-icon-*` tokens in `global.css` (10, 14, 16, 20, 24px).
  They are px, not scaled by `--font-scale`, so icons keep their size on
  phones. Stroke width comes from the `--icon-stroke*` tokens (heavier at
  `xs` and `sm`). Do not set an icon's stroke from a component's CSS, and
  pick a `size` rather than a custom width; a wrapper with its own fixed box
  may make the icon fill it (`width: 100%`).
- Icons draw in `currentColor`: colour them by setting `color` on the icon
  (`className`) or its parent, with semantic tokens.
- Icons are `aria-hidden` by default. A button with only an icon keeps its
  `aria-label` (and `title`) on the button. Pass `label` only when the icon
  itself carries meaning with nothing labelling it; it then renders as
  `role='img'` with that name.
- Adding an icon: pick it on lucide.dev, import it by name in
  `src/ui/icons/icons.ts` and add it to `ICONS` under a kebab-case name that
  says what it means in the UI (`close`, `fit`), not what it draws. A mark
  Lucide does not have (brand logos) is added in `src/ui/icons` with
  `createLucideIcon`, like `GithubMark`.

##### Conventions

- CSS Modules for all page and component styles
- Local variables at the top of the module or in `:local` scope
- Never use `!important` (Biome `noImportantStyles`)

#### Responsive

Desktop-first strategy. Default styles target desktop (1280px+).
Use `max-width` media queries to adapt down:
- `1024px` — small desktop / laptop adjustments
- `768px`  — tablet: collapse sidebars, simplify navigation
- `640px`  — mobile: single column, hide secondary panels

No `min-width` in CSS `@media` or `@container` queries. Page breakpoints:
`@media` queries with 640 / 768 / 1024 / 1280px only.
`scripts/check-css-rules.mjs` (`make lint`, CI Frontend job) enforces both in
CSS files.
Component thresholds are a different tool: `@container` queries on a named
container (for example `card`, `game-table`, `cp-slot`), defined in the
component's own CSS module with a comment saying what the container measures
and why the threshold sits where it does. They may use any value the component
needs (a card face dropping its rules text below 84px), but still `max-width`.
For global font scaling on small screens, adjust `--font-scale` on `:root`,
never override individual `--text-*` tokens.

#### Accessibility

Target: WCAG 2.1 AA compliance.

- Interactive elements must be semantic: `<button>` for actions, `<a>` for navigation
- Every `<input>` must have an associated `<label>` via `htmlFor` or `aria-label`
- Never use `outline: none` without replacing with `box-shadow` focus ring
  using `var(--color-focus-ring)`, in the same rule or in a `:focus-visible`
  (or `:focus`) rule for the same selector in the same file. A background
  change or an accent bar is not a substitute. `scripts/check-css-rules.mjs`
  enforces it.
- Dynamic content that updates (game state, chat messages, turn changes)
  must use `aria-live="polite"`
- Game board elements without native HTML equivalent must have `role` + `aria-label`
- Modals/panels must have `role="dialog"`, `aria-modal="true"`, and `aria-labelledby`
  linking to their heading
- Build modal dialogs on `ModalOverlay`: it traps focus (Tab and Shift+Tab wrap,
  focus moves in on open and back to the opener on close), so the dialog needs
  no focus trap of its own. Popovers opened inside it count as inside.
- Escape closes only the topmost overlay. `ModalOverlay`, `Popover` and
  `RoomPanel` share one stack (`useEscapeLayer` in `src/ui/escapeStack.ts`);
  a new overlay that closes on Escape registers there instead of adding its
  own document listener.
- Avoid `div`/`span` with `onClick` — always use `button` or anchor

#### JSON Schema & Zod

JSON Schema is the **single source of truth** for all API DTOs shared between
Go and TypeScript. The pipeline:

```
shared/schemas/*.json  →  Go: embedded + validated at runtime (middleware)
                       →  TS: Zod schemas + inferred types (generated)
```

##### Schema file conventions

- Endpoint schemas: `{verb}_{noun}.{request|response}.json` (e.g., `create_room.request.json`)
- Shared types: `defs/{type_name}.json` (e.g., `defs/game_session.json`)
- Title field → PascalCase type name (e.g., `"title": "CreateRoomRequest"`)
- Use `$ref` to reference defs: `{ "$ref": "defs/game_session.json" }`; inside `defs/`, refer to a sibling def by file name (`{ "$ref": "avatar_spec.json" }`)
- No `DTO` suffix — use domain names (`GameSession`, not `GameSessionDTO`)

##### Adding a new endpoint

1. Create `shared/schemas/{verb}_{noun}.request.json` and/or `.response.json`
2. If the response uses new types, create them in `shared/schemas/defs/`
3. Run `make gen-types` to regenerate `frontend/src/lib/schema-generated.zod.ts`
4. In the game-server router, add `validate("{verb}_{noun}.request")` middleware
5. In the frontend API layer, use `validatedRequest(schema, path, init)` for the response
6. Validate the real handler's response with `testutil.CheckResponseSchema` in the service's `TestResponses_MatchSchemas`; `shared/schemas` fails on a response schema no test names (docs/testing.md, "Response schema tests")

##### Validation rules

- **Backend request validation**: all POST/PUT/DELETE endpoints with a body
  MUST have a JSON Schema and the `validate()` middleware wired in the router.
  The middleware returns 400 with structured error details on failure. A
  `TestBodyRoutesAreValidated` next to each service's routes (all but
  ws-gateway, which has only GET routes) walks the router and fails on a
  POST/PUT/PATCH/DELETE route without it; a route that reads no body goes in
  that test's `bodilessRoutes` list instead. The test sees only the routes the
  service's router package builds, so register API routes there, not in
  `cmd/server/main.go`.
- **Frontend response validation**: use `validatedRequest()` with the Zod schema
  for all endpoints that have a response schema. This validates the server
  response at runtime. `SchemaError` is thrown on mismatch — loud in dev/test
  (console.error + full details), generic message in production.
- **Frontend request validation**: NOT needed. TypeScript types enforce request
  shape at compile time, and the backend validates at runtime. Only validate
  user input with Zod when building request bodies from form data or dynamic
  sources where TypeScript alone can't guarantee correctness (e.g., `minLength`,
  numeric ranges).
- Endpoints without a response schema (void, other services) use `request<T>()`
  without Zod validation.

#### Test IDs

All interactive and assertable elements must have a `data-testid` attribute for
Playwright e2e tests. Test IDs are **conditionally rendered** — they appear in
dev and test mode but are stripped from production builds.

- Use the `testId()` helper from `@/utils/testId`:
  ```tsx
  import { testId } from '@/utils/testId'
  <button {...testId('submit-btn')}>Submit</button>
  ```
- Dynamic IDs use template literals: `{...testId(\`player-row-${id}\`)}`
- Never write a `data-testid` attribute in app code, always use the helper
  (Biome plugin `biome-plugins/no-literal-testid.grit`; test files are exempt)
- The helper checks `import.meta.env.DEV || import.meta.env.VITE_TEST_MODE`
- Vitest runs with `DEV=true`, Playwright runs with `VITE_TEST_MODE=true`
- When adding new interactive elements, include a `testId` — e2e tests depend on
  stable selectors to avoid fragile CSS/text-based queries

### Database

PostgreSQL 19 (`postgres:19-alpine`, digest-pinned; one image for compose, testcontainers and CI, see docs/infrastructure/docker.md) with schema separation:
- Default schema — rooms, sessions, moves, events, notifications, chat (owned by game-server)
- `users` schema — profiles, friendships, bans, mutes, reports (owned by user-service)
- `ratings` schema — ratings and rating history (owned by rating-service)

### Redis Key Inventory

The Redis-compatible server is Valkey 9 (`valkey/valkey:9-alpine`, digest-pinned; one image for compose, testcontainers and CI, see docs/infrastructure/docker.md). The compose service, `REDIS_URL` and the code keep the Redis name. See `shared/redis-keymap.md` for the full key map with TTLs and owners.

In compose every service connects as its own Redis ACL user (`redis://<user>:<password>@redis:6379`) and the default user is disabled (the cluster switch is tracked in recess-deploy). The users are the "ACL users" lines of `shared/redis-keymap.md`; compose loads them from `infra/redis/users.acl`, which a test keeps identical. A new Redis key, command, channel or Asynq queue in a service needs its ACL line, its `redis_acl_test.go` and `users.acl` changed together, or it is refused at runtime. Build Asynq options with `asynqx.RedisOpt(rdb.Options())`, never from the address and password alone (that logs in as the disabled default user).

### Observability

When running `make up-all`:
- **Tempo** — distributed traces (gRPC from all Go services + HTTP from frontend)
- **Loki**: logs from every Go service (slog, plus one `http request` line per request from `sharedmw.RequestLog`, with route, status and `trace_id`), the frontend and Traefik's access log (`service_name=traefik`), all sent over OTLP through the collector. There is no stdout scraping locally, so other containers (Postgres, Redis, Valkey, the collector, Grafana and the rest) are not in Loki
- **Prometheus** — metrics scraped from `/metrics` endpoints
- **Grafana** — dashboards at `http://grafana.localhost`
- **Alertmanager**: local alerts at `http://127.0.0.1:59093`; Prometheus loads rules from `infra/prometheus-rules/`. Every alert has a promtool unit test in `infra/prometheus-rules/tests/` and summary, description and runbook annotations; `make check-alerts` (CI job `Alert rules`) checks the rules, runs the tests and checks the Alertmanager config. Alert list, thresholds and how to add one: `docs/infrastructure/alerts.md`

Async hops propagate W3C trace context (see `shared/contracts.md` for what is
covered and the known gaps), and text logs carry `trace_id`/`span_id` when logged with a
context (`slog.InfoContext(ctx, ...)`). Prefer the `*Context` slog variants
in request and consumer paths. Trace fields and queue/DLQ metric names are
listed in `shared/contracts.md`.

### Turn Timers & Match Expiry

Turn timers (game-server) and match confirmation expiry (match-service) use **Asynq** — a distributed task queue backed by Redis. Tasks are persisted and each one is handed to a single worker at a time, so multi-instance horizontal scaling is safe. Delivery is at-least-once: a task is retried after a handler error, a timeout or a crash before the ack, so every task handler must be idempotent (applying the same task twice has the same effect as once).

### Simultaneous phases

A game that implements `engine.SimultaneousGame` can have phases where several players each commit one move against the same state (design: `docs/engine/simultaneous-turns.md`). The phase id is the session's `move_count`, which commits do not change, so the turn timer for that `move_count` is the phase deadline. Commits live in `simultaneous_commits`, never in the game state, and a commit is final. The last commit reveals in the same transaction: every move applied in `SimultaneousPlayers` order, one `moves` row each, then `IsOver`. Every phase write starts with `store.LockSessionTurn` (session row lock plus `move_count` check), which serializes commits, the reveal, the deadline and withdrawals. Never put a committed move in game state, an event or a log line before the reveal. Games without the interface never reach this code; after a move, wake bots with `FireBots(result)` rather than parsing `CurrentPlayerID`, so phase bots are woken too.

### Security

#### Ownership checks (Broken Access Control prevention)

Every endpoint that takes `{playerID}` in the URL **must** verify the caller
owns the resource before proceeding. The canonical pattern:

```go
callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
if callerID != playerID {
    writeError(w, http.StatusForbidden, "forbidden")
    return
}
```

Rules:
- Apply this check in every handler where `playerID` identifies a private
  resource (settings, friends, DMs, unread counts, conversations).
- For room-scoped endpoints (`{roomID}`), verify the caller is a room
  participant via `store.IsRoomParticipant` before reading or mutating data.
- If a resource is intentionally public (profiles, achievements), document it
  with a comment above the handler explaining why no ownership check is needed.
- A `TestPlayerRoutesCheckOwnership` next to each service's routes calls every
  route with a player path parameter (`/players/{playerID}`, `/players/{id}`)
  as another player and fails unless it answers 403, so the check must run
  before the body is decoded or the store is read. Any 403 passes (admin
  routes pass on the role gate). Public routes go in that test's
  `openPlayerRoutes` with the reason.
- Never trust a `player_id` from the request body — always derive identity from
  `sharedmw.PlayerIDFromContext` (JWT context). Request body fields named
  `player_id` should not exist; if they do, the handler must ignore them.

#### Store-level authorization

When a store operation is sensitive (mark-as-read, report, hide), the SQL query
itself must scope to the authorized identity — don't rely only on the handler
check. Example: `WHERE id = $1 AND receiver_id = $2` instead of `WHERE id = $1`.

#### Injection prevention

- SQL: always use parameterized queries (`$1`, `$2`). Never use `fmt.Sprintf`
  or string concatenation for SQL (gosec G201/G202 in golangci-lint).
- Redis: build keys via helper functions (`RoomChannelKey`, `PlayerChannelKey`),
  never from raw user input.
- Errors: return generic messages ("forbidden", "not found"). Never reflect
  user input or internal details (query text, stack traces) in responses.

## Work tracking

Work is tracked in GitHub issues on the user-level Project "Recess"
(Status: Needs owner, Ready, In progress, In review, Done, Parked). Setup,
labels and the scripts that recreate them: `docs/github-setup.md` and
`scripts/github/`.

- Every change is tracked by an issue. Code lives in `BMogetta/recess`;
  cluster, manifests, Helm, ArgoCD and sealed secrets in
  `BMogetta/recess-deploy`. Issues carry one `type:*` label and one or more
  `area:*` labels.
- Do not start an issue labeled `needs-decision`, `blocked` or `parked`.
- When starting an issue, set it to In progress
  (`bash scripts/github/issue-status.sh <N> "In progress"`) and name the
  branch `<type>/<N>-<slug>`. Agent sessions cannot move cards of
  `BMogetta/recess-deploy` issues (private repo; the script exits 3): put the
  command it prints in the final report so the owner runs it.
- PR bodies start with `Closes #N` (`Closes BMogetta/recess-deploy#N` across
  repos), then summary, scope, test plan and contract changes, following
  `.github/pull_request_template.md`. Set the issue to In review once the PR
  is open; merging moves it to Done.
- PRs carry the same labels as issues: one `type:*`, one or more `area:*`,
  plus `breaking-change` for a non-backward-compatible contract change (API
  shape, event payload, env var, token format, a migration that drops or
  renames). `.github/workflows/pr-labels.yml` adds `type:*` from the title's
  Conventional Commit type (`!` adds `breaking-change`) and `area:*` from the
  changed paths (`.github/labeler.yml`). After `gh pr create`, check them
  with `gh pr view <N> --json labels` and fix what automation cannot infer:
  `breaking-change` without `!` in the title, `type:security` for hardening
  (`gh pr edit <N> --add-label type:security --remove-label type:bug`), or a
  missing area. Never remove release-please's `autorelease: *` or
  Dependabot's labels.
- Decisions are recorded as a comment on the issue, then `needs-decision`
  is removed.
- Out-of-scope findings become new issues, not extra commits on the branch.
- Security findings that describe an open, exploitable weakness are never
  public issues, PR text or commit messages. They go to a private security
  advisory (Security tab > Report a vulnerability); the fix PR describes the
  change neutrally.
- Slash commands in `.claude/commands/`: `/new-issue`, `/start-issue`,
  `/pr-for-issue`.

## Repository conventions

Workflow conventions: CONTRIBUTING.md

- Persisted text (code, comments, docs, commits, PRs, issues) is English only
  and never uses the em dash (U+2014); use a period, colon, comma, parentheses
  or a hyphen. The project hook `.claude/hooks/no-em-dash.py` blocks it in
  Claude Code tool calls. Leave existing ones alone.
- Game and theme names are English everywhere in code (ids, packages, types,
  files, tests, comments, docs). Spanish names appear only in the `es` locale
  strings.
- Recess is in alpha and its data is disposable: no backfills and no
  compatibility work for old rows or tokens. Migrations must still apply on a
  fresh database.
- A change updates the docs that describe it in the same PR.
- Codecov ignores (`codecov.yml`) are only for test helpers, generated code and
  `main` wiring, each with a comment saying why. Logic gets tests instead.
- Never rewrite a rule in this file to fit a change. If a change needs a rule
  changed, say so in the issue or PR and let the owner decide.
- Subagents never start the compose stack (`make up*`). E2E, smoke and routing
  tests run in CI.

## Authorship attribution (mandatory)

**Never add Claude/Anthropic attribution to anything.** This is a hard rule with
no exceptions:

- No `Co-Authored-By: Claude ...` (or any AI tool) trailers in commit messages.
- No "Generated with Claude Code" / "🤖 Generated with ..." footers in commit
  messages, PR descriptions, or PR comments.
- No `Claude-Session:` / session-link trailers anywhere.
- No AI-attribution lines in code comments, changelogs, docs, or issue text.

Commits and PRs must read as if authored directly by the repo owner. If a
harness or template injects such a footer, strip it before committing or
opening the PR.

## Release flow (conventional commits)

Releases are automated via [release-please](https://github.com/googleapis/release-please-action),
configured by the root `release-please-config.json` and
`.release-please-manifest.json`. Each deployable (8 services + frontend) has
its own version, its own `CHANGELOG.md` in its directory and its own tag, but
they share **one combined release PR** (`separate-pull-requests: false`).
See `RELEASING.md` for the full flow.

### What triggers a release (path-based)

Release-please assigns a commit to every component whose package path
(`services/<name>/` or `frontend/`) contains a file the commit changed. The
commit scope does not decide which component is bumped; the touched paths do.
A commit that only touches `shared/`, `docs/`, `.github/` or other non-package
paths releases nothing. A component is released only when at least one of its
commits is a changelog type (`feat`, `fix`, `perf`, `refactor`, `docs`) or a
breaking change.

A fix in `shared/` therefore reaches the cluster only through the services
that consume it. The required `PR release scope` check (`pr-title.yml`) fails
a PR whose title type is `feat`, `fix` or `perf` when it changes Go code under
`shared/` that ships in services (files other than tests, `testdata/` and
`shared/testutil/`) and no file under `services/`, or when it changes a
`shared/schemas` file a service reads at run time and no file under that
service (it names them). Every image embeds the whole schema directory, so an
unreleased service keeps the old copy (a new id in `defs/game_id.json` with
only game-server released leaves user-service refusing it). Which service
reads which schema is `.github/schema-consumers.json`, generated by
`TestSchemaConsumers` in `shared/schemas` from the schema names written as
string literals in each `cmd/server`'s packages plus their `$ref`s; regenerate
it with `go test ./shared/schemas -run TestSchemaConsumers -update` (CI fails
on drift), and always name a schema with a literal. Fix a failure by changing
a file under `services/<name>/` of each service that needs the change
(usually the code that uses it), so release-please releases those services.
When no service needs a release (for example code no service calls yet), add
the `shared-no-release` label instead; the check re-runs on label changes.

Still use a **component scope** matching the directory you changed, so the
changelog reads well:

| Scope | Package path |
|---|---|
| `game-server`, `auth-service`, `user-service`, `chat-service`, `rating-service`, `match-service`, `notification-service`, `ws-gateway` | `services/<scope>/` |
| `frontend` | `frontend/` |

Examples:

```
feat(game-server): add ranked tiebreaker rule
fix(chat-service): dedupe dm_read notifications
refactor(rating-service): move ELO to shared/domain
```

Scopes outside the table (`ci`, `build`, `shared`, ad-hoc scopes) are fine
for commits that do not touch a package path. A commit scoped to one component
that also edits another component's directory shows up in both changelogs.

### Breaking changes

Add `!` after the type to mark a breaking change:

```
feat(game-server)!: remove deprecated /v1/rooms endpoint
```

This bumps major even for `0.x` components (treating the component as "post-v1" for
semver purposes).

### Combined release PR and parallel releases

Release-please keeps one PR, `chore: release main`, listing every component
with unreleased changes. Merging it creates one `<component>-v<version>` tag
per component (via a GitHub App token, so the tags fire `release.yml`), and
the per-tag `release.yml` runs proceed in parallel: the recess-deploy
image.tag push rebases and retries when another release pushed first.

The combined PR is all or nothing. To cut a partial release, close it,
temporarily set `"separate-pull-requests": true` in
`release-please-config.json`, merge only the per-component PRs you want, then
set it back to `false` and close the leftovers (steps in `RELEASING.md`).

### Tag format

Release-please creates tags like `<component>-v<version>` (e.g., `game-server-v1.2.3`).
The release workflow parses this tag and builds/publishes
`ghcr.io/<owner>/recess-<component>:v<version>` (+ `vX.Y` + `latest` tags)
on a native arm64 runner (`ubuntu-24.04-arm`, no QEMU),
then mints a GitHub App install token and pins `v<version>@sha256:<digest>` in
[`BMogetta/recess-deploy`](https://github.com/BMogetta/recess-deploy) through a
pull request it merges once that repo's checks pass
(`scripts/deploy-bump-pr.sh`; `db-migrate-image.yml` does the same for the
migrations Job), so ArgoCD syncs the new image onto the cluster.

## Deployment

This repo holds **source code only**. All k8s manifests, Helm charts,
ArgoCD Applications, sealed secrets, and cluster bootstrap docs live in
[`BMogetta/recess-deploy`](https://github.com/BMogetta/recess-deploy).
The two-repo split keeps GitOps (what the cluster runs) separate from
source (what the app does).
