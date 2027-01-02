# Testing

Recess has three test layers. Each answers a different question:

| Layer | Question | Speed | Requires Docker? |
|-------|----------|-------|-------------------|
| **Unit tests** | Does this function/component behave correctly in isolation? | Seconds | No |
| **Smoke test** | Are the core API flows working end-to-end? | ~5s | Yes |
| **E2E (Playwright)** | Does the full UI flow work in a real browser? | ~5 min | Yes |

**When to use each:**

- **Unit tests** — run constantly during development. Fastest feedback loop.
  Catch logic bugs in isolated functions, hooks, and handlers.
- **Smoke test** — run after backend changes to validate API contracts before
  waiting for the full Playwright suite. Catches broken endpoints, auth issues,
  request/response shape mismatches, and integration bugs between services.
- **E2E tests** — run before merging or deploying. Catches UI regressions,
  WebSocket race conditions, navigation flows, and visual state transitions
  that the API layer can't verify.

Typical workflow after a backend change:

```
make up-test BOT_MOVE_DELAY_MIN=1200ms BOT_MOVE_DELAY_MAX=1800ms && make seed-test   # once per session
make smoke-test                  # fast: did I break an endpoint?
make test-one NAME="the flow"    # targeted: does the UI still work?
make test                        # full suite before merge
```

---

## Unit Tests

### Go (backend)

Standard `testing` package. Run from repo root (Go workspace). The root is
not a module itself, so `go test ./...` there fails; use the make target:

```bash
make test-go                                           # all modules
go test ./shared/...                                   # one module
go test ./services/game-server/internal/domain/runtime/... # specific package
go test -run TestName ./path/to/package/...            # single test
```

#### Response schema tests

The frontend validates responses with Zod schemas generated from
`shared/schemas`, so a handler whose JSON drifts from its response schema
fails in the browser with a `SchemaError`. Handler tests catch it first:
serve the request through the router, then pass the recorder to
`testutil.CheckResponseSchema(t, "<name>.response", rec)` from
`shared/testutil` (each service has a `TestResponses_MatchSchemas` that does
this for all its endpoints). It fails on a non-2xx status and validates the
body with `NewContractSchemaRegistry()` from `shared/middleware`, which
asserts `format` (`date-time`, `uuid`) like Zod does; the request validation
registry does not. Like the generated Zod schema, it accepts `null` for an
optional `$ref` property of the endpoint schema (Go writes a nil pointer as
`null`). Neither side rejects unknown extra fields. Cover the empty case: a
nil Go slice encodes as `null`, not `[]`, so mock stores return nil where the
real store does, and an empty slice where it does.

`TestEveryResponseSchemaIsCheckedAgainstAHandler` in `shared/schemas` fails
when a response schema is not named as the literal schema argument of some
`CheckResponseSchema` call in a service test. A schema the handler does not
follow yet goes in `knownMismatches` there, with the reason; there are none
today.

#### Container-backed tests

Store, queue and stream tests run against real Postgres and Valkey through
testcontainers (`shared/testutil`), so they need Docker. Each test package
starts at most one Postgres and one Valkey container, on first use, and every
test in the package shares them. Both run the exact images of
`docker-compose.yml` (Postgres 19 and Valkey 9, digest-pinned);
`TestPGImageMatchesCompose` and `TestRedisImageMatchesCompose` in
`shared/testutil` fail if they drift:

- `testutil.NewTestDB(t, migrations...)` applies each distinct migration list
  once to a template database, then gives every call its own database cloned
  from that template (`CREATE DATABASE test_N TEMPLATE tmpl_...`, a few
  milliseconds). Tests never see each other's rows and are safe to run with
  `t.Parallel()`. The database is dropped (`WITH (FORCE)`) when the test ends.
  `testutil.AllMigrations(t)` lists the whole chain, for tests that need the
  complete schema (the EXPLAIN index test in `shared/db`, see
  `docs/database-performance.md`).
- `testutil.NewServiceDSN(t, dsn, testutil.RoleGame)` returns a connection
  string to the same database that logs in as a new member of a service's
  group role (the database needs the whole chain, which creates the roles).
  Each service's store tests run the store through it and keep `dsn` for
  seeding, so a query missing a grant fails in the test, and a `role_test.go`
  asserts a few statements outside the grants are refused
  (`testutil.AssertPermissionDenied`). Tests of a data migration that need an
  earlier schema keep the superuser DSN.
- `testutil.NewTestRedisContainer(t)` returns a client selected on a logical
  database no other test in the package uses, flushed when the test ends. A
  second client for the same test, such as asynq options or an inspector, must
  copy both `rdb.Options().Addr` and `rdb.Options().DB`; with the address alone
  it lands on DB 0, which no test owns. Pub/Sub channels are server-wide, so
  parallel tests must not share channel names.
- Every package that uses either helper has a `main_test.go` with
  `func TestMain(m *testing.M) { testutil.Main(m) }`, which terminates the
  containers after the last test. A new container-backed package needs the
  same file.

Without Docker, the container helpers (`NewTestDB`, `NewTestRedisContainer`,
`NewACLRedis`, `NewOpenBao`) skip the test that calls them instead of failing
it, so the unit tests of the same package still run. `TESTUTIL_DOCKER` picks
the behaviour:

| `TESTUTIL_DOCKER` | Docker missing | Docker available |
|---|---|---|
| `auto` (default outside CI) | test skipped, message starts with `testutil: container test skipped` | test runs |
| `require` (default when `CI` is non-empty) | test fails on the container start | test runs |
| `off` | test skipped | test skipped |

GitHub Actions sets `CI=true` in every job, and the Go `Test:` jobs also set
`TESTUTIL_DOCKER=require`, so CI never passes with container tests skipped.
Locally, `TESTUTIL_DOCKER=require` makes a missing Docker fail loudly;
`go test -v` or `-json` shows which tests skipped.

Run one package the way CI does (from the repo root, workspace on):

```bash
go test -race -cover -count=1 ./services/user-service/internal/store/
```

In CI (`.github/workflows/ci.yml`) each Go module gets its own `Test:` job;
game-server is split into three shards (`games`, `containers`, `rest`) that
upload coverage under the same Codecov flag. Each job restores the newest
module and build cache of its module and shard (a rolling Actions cache key
that only `main` runs save), pulls the `shared/testutil` container images
with retries when its packages use testcontainers, and runs with Ryuk off
(`TESTCONTAINERS_RYUK_DISABLED`; the runner is discarded after the job). `CI Success` is the required
check and aggregates all of them.

CI runs only the jobs a change needs, from the groups in
`.github/paths-filters.yml`; a skipped job counts as passing in `CI Success`:

- `Lint:` (golangci-lint plus `go mod tidy -diff`) and `Test:` run for
  each module whose group matched. A
  service's group lists its own directory and every `shared/` package it
  imports (tests included), so a change in `shared/` runs the modules that
  depend on it; `go.work`, `go.work.sum`, `.golangci.yml` and the CI files
  (group `go-workspace`) run every module.
- `Vuln:` runs on pull requests for a module whose own `go.mod` or `go.sum`
  changed, and for every module when `shared/go.mod`, `shared/go.sum`, the
  workspace files, the vuln script or `ci.yml` changed. A PR that changes no
  `go.mod` or `go.sum` is not scanned: `govulncheck.yml` scans `main` on
  each Go push and daily, and reports after merge what PRs no longer block
  (a new call into an already vulnerable dependency, new advisories against
  unchanged ones).
- `Frontend` and `Frontend fit` (same group), `Schema Drift`, `Proto check`, `DB migration chain`,
  `Validate Compose`, `Paths filter coverage`, `Release scope map`,
  `Release scripts`, `Alert rules`, `Patch coverage tool` and
  `MCP game tool` (type check and tests of `tools/mcp-game`) each have
  their own group. `Alert rules` runs `make check-alerts`
  (docs/infrastructure/alerts.md).
  Besides `Detect changes` and `CI Success`, only `Gitleaks` and
  `Workflow lint` run on every change (plus `Codecov empty upload` on a PR
  without Go tests).

`scripts/check-paths-filters.py` (the `Paths filter coverage` job) fails when
a service group misses a `shared/` package the service imports, or when a
CI-only group loses a pattern its job depends on.

Patch coverage gates merges; nothing gates a deploy. Each `Test:` job
saves its profile as a `coverage-*` artifact (7-day retention), with the
module name as its Codecov flag (`shared` included). Uploads to Codecov:

- Pull requests upload straight from the `Test:` job. A PR from this
  repository fails the job when the upload fails (`fail_ci_if_error`), since
  the required `codecov/patch` would otherwise wait forever. Fork PRs have
  no access to the `CODECOV_TOKEN` secret and upload tokenless, which
  Codecov accepts for forks of a public repository; their upload errors do
  not fail the job.
- A PR that runs no `Test:` job (no Go module changed) gets the
  `Codecov empty upload` job instead, which makes Codecov report its
  statuses as passing.
- Pushes to `main` upload from a separate workflow,
  `.github/workflows/coverage.yml`, which runs after CI and uploads each
  artifact with `fail_ci_if_error: true`. A failed upload turns that run red
  in the Actions tab instead of failing silently. It is a separate workflow,
  not a job in `ci.yml`, because any failed job turns main's CI run red, and
  CD's change detection only counts a green run as built, so later pushes
  would rebuild its components. Only runs whose `CI Success` passed upload
  (a run that failed or was cancelled only in CD still does), so a failed
  test or a run cancelled before its tests finished leaves that commit
  without coverage rather than with a partial profile.
- After a Codecov outage, re-run the failed `Codecov:` jobs of that Coverage
  run within 7 days. Later re-runs find no artifacts and upload nothing.

`codecov/patch` is a required check in the `main protection` ruleset: it
fails when the lines a PR changes are covered less than the base commit's
coverage minus 1% (`target: auto`, `threshold: 1%` in `codecov.yml`). Add
tests for the changed lines to fix it; `make patch-coverage` (below) shows
them before pushing. Generated stubs, tests, the JSON
schemas, the `testutil` and `*test` helper packages (fakes only tests
import, like `openbaotest`) and each service's `cmd/server/main.go`
are left out (`ignore` in
`codecov.yml`): `main` is startup wiring no unit test runs, so put logic worth
testing in a package it calls. `codecov.yml` sets `manual_trigger`:
Codecov reports only when the `Codecov notify` job (`ci.yml` on PRs,
`coverage.yml` on main) asks, after every upload of the commit, so a status
never reflects partial coverage. The project statuses stay informational and
never block. During a Codecov outage the required check cannot report; once
it is back, re-run the failed upload jobs (they re-run `Codecov notify`), or
`Codecov empty upload` on a PR without Go tests. Re-running some other failed
job does not touch the Codecov statuses.

Bot tests shrink under `-race` or `-short` (fewer games, fewer search
iterations), which is how CI runs them. Set `BOT_FULL_TESTS=1` to run them at
full size. Bot game tests are bounded by move counts, never by wall-clock
deadlines.

Each game with an MCTS bot has a `TestAdapter_SearchFitsThinkCap` that runs
every profile's search on a representative position and fails when it does
not finish within the profile's `MaxThinkTime` (easy 1 s, medium 2 s, hard
3 s, aggressive 2 s). By default it runs 1/20 of the iterations against the
same cap, which still catches an order-of-magnitude slowdown under `-race`;
`BOT_FULL_TESTS=1` runs the full budget. Each game also has a
`TestClone_MatchesJSONAndSharesNothing` that checks, on random reachable
states, that the bot's state clones equal the JSON round-trip and share no
memory with their source (run it under `-race`). `go test -bench 'Clone|Search'`
in a game package reports the clone and per-search cost.

```bash
cd services/game-server
BOT_FULL_TESTS=1 go test ./games/...
```

Bot strength ladder: each game with a search bot (all but Containment
Protocol, whose rule-based bot plays the same for every profile, and
Bureaucracy and Forged Provenance, whose policy bots are checked against
random play instead) has a
`TestTournament_HarderProfilesWin` that plays easy vs medium, medium vs hard
and easy vs hard at full search budget (fixed deals, seats swapped) and fails
when the stronger profile does not win most decisive games. It plays dozens
of full games, so it is skipped unless `BOT_TOURNAMENT` is set:

```bash
cd services/game-server
BOT_TOURNAMENT=1 go test -run TestTournament -v ./games/centralyard/
BOT_TOURNAMENT=1 BOT_TOURNAMENT_PAIRS=5 go test -run TestTournament -v -timeout 30m ./games/rootaccess/
```

#### Patch coverage before pushing

`make patch-coverage` estimates `codecov/patch` locally, so a missing test
shows up before a push and a CI run. Run it before pushing a Go change:

```bash
git fetch origin main
make patch-coverage                  # target from Codecov, see below
make patch-coverage TARGET=80        # fixed target in percent
make patch-coverage CONTAINERS=off   # never start testcontainers
make patch-coverage BASE=origin/some-branch
```

What it does (`scripts/patchcoverage`, a small Go module outside `go.work`
with its own unit tests, run by the `Patch coverage tool` CI job):

1. Diffs HEAD and the working tree against `git merge-base origin/main HEAD`
   (untracked `.go` files count as all new lines), keeping the added and
   changed lines of Go files.
2. Drops the files `codecov.yml` `ignore` matches, read from that file and
   classified as Codecov does: an entry without `*`, `$`, `[` or `]` is a
   path prefix, `^...` (or a regex sign without `**` or `/*`) is a regex,
   anything else a glob where `*` stays in one folder and `**` is any text,
   so `**/x` needs a folder before `x`. Files outside the `go.work` modules,
   which CI uploads no coverage for, are dropped too. Both are listed in the
   output.
3. Tests only the packages holding the remaining files with `-race`, `-p 2`
   and `-coverprofile`, like CI (`GOTEST_FLAGS` adds flags; `-race` also
   builds the files behind a `race` build tag). CI runs no `-coverpkg`, so a
   file's coverage comes only from its own package's tests, as here.
4. Maps the profile blocks to lines the way Codecov's Go parser does (a
   block's end line is left out when it ends at column 1 or 2, a lone
   closing brace; a line with a covered and an uncovered block is partial
   and counts as not covered) and prints per-file patch coverage with the
   uncovered and partial line ranges.

Every changed package runs in full, with `go test -json`; the tool shows
package results, build errors and the output of failing tests. Container
tests follow `TESTUTIL_DOCKER` (see "Container-backed tests"), which the tool
sets from `CONTAINERS`: `auto` (the default) runs them when Docker answers
and skips them otherwise, `on` requires Docker (`require`, a missing Docker
fails them), `off` always skips them. A package that mixes unit tests and
container tests therefore still counts its unit tests without Docker. The
tool lists every skipped container test per package, and their lines count
as uncovered unless a unit test covers them, so it labels the result a lower
bound.

The target mirrors `target: auto, threshold: 1%`: Codecov's coverage of the
merge base minus 1%, read from the public Codecov API. When Codecov has no
report for that commit (main's latest push may not have uploaded yet) it
uses the default branch's current coverage minus 1%; when the API cannot be
reached it falls back to 80% (the top of `range` in `codecov.yml`) and says
so. `TARGET=` overrides all of that. The command fails (the tool exits 1,
`make` reports 2) below the target or when a test fails, and passes when no
changed line is coverable. The tool exits 2 on its own errors (no merge base,
an unreadable `codecov.yml`, an unsupported `!` ignore entry).

The result is an estimate: Codecov merges the uploads of every changed
module and decides partial lines per column.
Expect the same files and lines, with small differences in the percentage.

Example, a new function without tests:

```
Patch coverage of HEAD and the working tree against origin/main (merge base 66a5e5a176)
ok  	github.com/recess/shared/logsafe	0.342s	coverage: 66.7% of statements

   0.00%    0/5    shared/logsafe/logsafe.go
          uncovered: 45-46, 48-49, 51

Patch coverage 0.00% (0/5 lines)
Target         83.37% (Codecov coverage of the merge base 84.37% minus 1%)
FAIL
```

#### Bot benchmark

The ladder only says who wins. `cmd/botbench` measures how far apart bot
configurations are, and keeps that history in the repo. It is not run in CI
(a run takes minutes):

```bash
make bench-bots GAME=borderwatch                          # benchmarks/bots/configs/borderwatch.json
make bench-bots GAME=tictactoe CONFIG=my-config.json WORKERS=2
cd services/game-server && go run ./cmd/botbench report   # regenerate charts and README only
cd services/game-server && go run ./cmd/botbench analyze ../../benchmarks/bots/tictactoe/*.json
```

A run writes `benchmarks/bots/<game>/<date>-<sha>.json` (with `-dirty` when
tracked files differ from the commit) and regenerates the SVG charts and
`benchmarks/bots/README.md`. Commit the results file with the change it
measures; run from a clean tree so the file names a real commit.

`run` and `report` also regenerate
`services/game-server/internal/bot/strength/measured.json`: for each rated
game, the latest run's rating and 95% interval (relative to `random`) of
every built-in profile that ran as itself (no parameter overrides) with the
settings it has today. `GET /bots/profiles` serves it as each profile's
`strength`, and the add-bot picker shows it next to the profile name.
Commit it with the results file; a test fails when it no longer matches the
committed results. Profiles the latest run did not measure (or whose
definition changed since) show no rating.

The config file lists configurations as a base profile plus parameters:

```json
{
  "deals": 3,
  "seed": 1,
  "settings": {"game_mode": "orders"},
  "configurations": [
    {"name": "hard", "profile": "hard"},
    {"name": "budget", "profile": "medium", "params": {"iterations": [30, 100, 300]}},
    {"name": "explore", "profile": "medium", "params": {"exploration_c": {"from": 0.5, "to": 2, "step": 0.5}}},
    {"name": "geo", "profile": "medium", "params": {"iterations": {"from": 50, "to": 1600, "factor": 2}}}
  ]
}
```

- A parameter given as a list or a range is a sweep: one configuration per
  value (`budget@iterations=30`, ...), the cartesian product when several
  sweep. Each game declares which parameters it accepts in its `bench.go`
  (search parameters, personality weights, `memory` for the games whose
  determinization reads it, or none for Containment Protocol), and the run
  refuses an undeclared or out-of-range value. `memory` (0 to 1, default 1)
  is the share of the public history about hidden cards the bot uses when
  it samples worlds; the run records it as `forgetting` (1 - memory) in
  each configuration's effective settings, omitted at full memory.
- The search parameters are `iterations`, `determinizations`,
  `exploration_c`, `temperature` (0 to 1, in expected-result points; 0
  plays the most visited move) and `tilt` (0 to 1, the tilt sensitivity
  that adds to the temperature as the bot's win estimate falls during a
  game; 0 never tilts; recorded as `tilt_sensitivity`, omitted at 0). The personality parameters are
  `aggressiveness`, `risk_aversion` and `style_margin` (0 to 0.5; 0 turns
  root-level style off), declared by the games whose adapter implements
  `bot.Styler` (Borderwatch, Central Yard, Root Access). TicTacToe takes
  `temperature` and `tilt` but no style. How the bot applies them: docs/architecture.md,
  "Room bots". A style-only
  configuration sets `style_margin` with the two weights, for example
  `{"aggressiveness": 1, "risk_aversion": 0, "style_margin": 0.04}`.
- `deals` is per pairing. Head-to-head games play every pair of
  configurations on every deal twice, seats swapped, so deal luck and the
  first-move advantage cancel. A game that needs more than two players
  (Forged Provenance) seats each pairing at a table of its minimum size, the
  two configurations alternating from seat 0 (`a b a`, then `b a b` in the
  mirror game), and each game counts as a win for the winning seat's
  configuration. Containment Protocol plays each deal once per
  configuration at a table of `table_size` copies of it.
- `panel` (head-to-head only) names configurations, anchors included, that
  every other one plays, for example
  `"panel": ["random", "greedy", "neutral@iterations=500"]`: only pairs with
  a panel member meet, so a sweep of N configurations costs games in
  proportion to N rather than N squared, and every rating is measured
  against the same opponents. The results record it and the README says so.
  The profile sweeps in `benchmarks/bots/sweeps/835` and `893` use it; run
  such a sweep with `-out` pointing at its own directory, so it does not
  become a game's latest run (or touch `measured.json`).
- A configuration inherits every value its base profile has today that its
  `params` leave out. Once a profile changes, an old config no longer
  measures what it did: the 835 configs, run on the current `medium`, put
  every configuration at temperature 0.03 and tilt 0.5. Pin every axis the
  sweep holds fixed (the 893 configs set `temperature` and `tilt` to 0), and
  check each configuration's effective settings in the results.
- Every game's deal and bot seeds derive from `seed` and the game's identity,
  so the games are identical for any `WORKERS` value; only think times vary.
  `bootstrap` (default 1000) sets the resamples behind each interval.
- Every run adds two code-stable anchors: `random` (uniform random legal
  moves, pinned at rating 0) and `greedy` (one move of lookahead, eight uniform
  random playouts per move). They use the adapter's rules but not the search or
  its heuristics, so ratings stay comparable across engine changes. Changing a
  game's rules or move generation moves them too; the history chart shows it.
- Ratings are a Bradley-Terry fit with draws (Davidson) on an Elo-like scale,
  with 95% parametric bootstrap intervals (the same schedule replayed with
  outcomes drawn from the fit, then refitted; the percentiles are shifted so
  their median is the estimate, which undoes the prior shrinking the refits a
  second time). Every pair that met gets one
  virtual game split evenly, so a side that wins every game still gets a
  finite rating, but that rating then mostly reflects the number of games:
  compare runs with the same `deals`. Cooperative games report success rate
  (Wilson interval) and mean team score (bootstrap interval) instead.
- `settings` keys must be ones the game declares (they are recorded in the
  results), and `table_size` applies only to cooperative games. The history
  charts show only runs with the latest run's settings: a rating in another
  game mode is a different quantity.
- A second run on the same day and commit is saved as `<date>-<sha>-2.json`
  rather than replacing the first.
- Bots search to their full iteration budget: `MaxThinkTime` is lifted, so a
  slow machine measures the same strength as a fast one.

##### Mistake size

An optional `mistakes` block runs a reference evaluator over the bots'
decisions (head-to-head games only):

```json
"mistakes": {"profile": "medium", "iterations": 4000, "determinizations": 40, "every": 8, "game_fraction": 0.5}
```

- The reference is an IS-MCTS search of the same game with that profile and
  budget (keep it well above the strongest configuration). It starts from
  the view the bot saw, so it judges each decision with the same
  information, and its seed derives from the game and the ply.
- A first search finds the reference's best move. If the bot played it, the
  decision agrees and its mistake is 0. Otherwise the best and the chosen
  move are each valued by a search whose root may play only that move, with
  the full budget: the first search barely visits weak moves, and its value
  for the move it picked is biased upwards by the pick. The mistake is the
  best value minus the chosen value, clipped at 0 (a negative difference
  means the reference could not tell the moves apart).
- Clipping turns the noise of near ties into small positive mistakes, so the
  clipped mean is biased upwards, more for configurations that disagree
  more. The results also carry the unclipped mean (negative differences
  kept, agreements at 0); the gap between the two is roughly the noise.
- Values are the mover's expected result in [0, 1]: a win probability where
  rollouts reach the end, the adapter's evaluation where it cuts them short
  (Borderwatch, Root Access, Central Yard).
- Decisions with a single candidate are skipped. Adapters prune weak moves
  from their candidates, so a bot (or an anchor) can play a move outside the
  reference's list; it is still valued and the sample is marked `outside`.
- Biases to keep in mind: the reference's personality weights steer its
  adapter's rollouts and pruning, so configurations that share them look a
  little better (a neutral profile keeps that small), and a configuration
  close to the reference's own budget agrees with it more by construction.
  Each value carries noise of about 1 to 2 points at 4000 iterations, so
  differences below the 5% threshold are mostly noise.
- Cost: an agreeing decision costs one reference search, any other three.
  `every` evaluates one decision in N of each seat (at a per-seat offset
  drawn from the seed) and `game_fraction` that share of the games (both
  games of a mirrored pair together). With 4000 iterations, one decision in
  8 and half the games, the evaluator spends 1.2 to 1.5 times the bots' own
  thinking time on the card games. The committed card game configs sample a
  quarter of the games (a few dozen decisions per profile, so read their
  mistake shares as rough); with them the four rated games took about 30
  minutes in all with `WORKERS=2`. The README lists the reference time of
  each run.
- The results record the reference's resolved determinizations and
  exploration constant, even when the config leaves them to the profile.
- Per configuration the results list the number of decisions, the share that
  agree, the mean mistake with a 95% bootstrap interval that resamples deals
  of a pairing (decisions of one game, and the two games of a mirrored pair,
  are correlated), the unclipped mean, the median, p90 and the share of decisions at
  or above 5%, 15% and 30%. The README charts them as one stacked bar per
  configuration.

##### Behaviour metrics

Each game's `bench.go` declares `Metrics` (ratios of counters) and a `Count`
function that reads the counters of each move from the arena's move hook, for
the mover or for every seat. The run keeps the counters of every seat of
every game and the README shows the ratios per configuration: Borderwatch
(Order cards among plays, Maneuvers, Wild Troops, claims, Order deck draws),
Root Access (targeted plays, Firewall and Encrypted Key shares), Central Yard
(cards per sale, sales, exchanges and take-guards turns per round) and
Containment Protocol (clues, plays and discards among turns) and
Bureaucracy (bluffs among declarations, pass-ons among responses, correct
verdicts, rounds started) and Forged Provenance (forgeries among crates
placed, placement turns that open the bidding, raises among bidding turns,
relics among chosen reveals). TicTacToe has none.

The results file has a `schema_version` and keeps every game, so statistics
can be recomputed (`botbench analyze`) or charted elsewhere later. Version 2
added the mistake samples and behaviour counters; version 1 files still load
and read as runs without them. The run also exposes an `Observer` hook
(`bench.Runner.Observe`, fed by `arena.Options.OnMove`) that sees every move
with the state before and after, for analyses beyond outcomes.

### TypeScript (frontend)

Vitest with React Testing Library:

```bash
cd frontend
npm test          # run all tests
npm run test:ui   # interactive UI
npm run typecheck:tests   # type-check the test files too
```

`npm run build` type-checks only the app sources (`tsconfig.build.json`
excludes the tests), and Vitest strips types without checking them, so a
test could pass the wrong shape to a helper and still run.
`npm run typecheck:tests` runs `tsc` over `tsconfig.json`, which covers
`src/` with the tests. `make lint` and the CI Frontend job run it. The
jest-dom matchers (`toBeInTheDocument`, `toHaveAttribute`, ...) are typed
through `import '@testing-library/jest-dom/vitest'` in `src/test/setup.ts`;
the plain `@testing-library/jest-dom` entry declares them only for Jest.

### Contracts shared by the frontend and the Go services

Some payloads have no JSON Schema, so each side reads the other's fixtures
and a field renamed on one side fails a test:

- **Move payloads.** Each game keeps the moves its renderer sends in
  `services/game-server/games/<game>/testdata/moves.json` (builder name,
  arguments, payload). The game's `TestMoveFixtures_EngineAppliesThem`
  (`arena.CheckMoveFixtures`) plays seeded random games until the bot
  adapter lists each payload as a legal move, then applies it with
  `ValidateMove` and `ApplyMove`; a failure names a payload of the same
  shape the engine offers instead. The renderer's
  `components/__tests__/moves.contract.test.ts` calls each named builder
  with the arguments and requires exactly the payload, and fails on a
  builder the test lists that has no fixture: add every new builder there.
  Renderers build every payload with these builders, never inline. A fixture
  whose values depend on the deal (a card, a post) can drop out of the
  search after an unrelated engine change; pick a new one from the failure's
  "same shape seen" payload.
- **WebSocket events.** `TestWSGolden` in game-server
  (`internal/domain/runtime`: `move_applied`, `game_over` with a team
  result and with a winner and loser), match-service (`internal/queue`: `match_found`, `match_ready`)
  and notification-service (`internal/consumer`: `notification_received`)
  writes each event as the server encodes it to `testdata/ws/*.json`, and
  fails when the encoding changes; rewrite them with
  `go test -run TestWSGolden . -args -update` in that package. The
  consuming hook's test (`useGameSocket`, `useQueueEvents`,
  `useNotificationEvents`) feeds each file through the hook, parses it with
  the Zod schema or guard where one exists, and checks its keys against the
  frontend type (`KeyList` in `src/test/wireFixtures.ts`, which
  `npm run typecheck:tests` keeps in step with the type).

### Layout fit (frontend)

Every game renders into the `GameTable` layout (`frontend/src/ui/layout/`),
which must fit the screen without page scroll. A Playwright check keeps it
that way. It needs no backend: it starts its own Vite server and loads the
`/dev/games` preview, which puts a copy of the app header above the game
and keeps its own controls in a floating button out of the layout, so the
game gets exactly the space it has in a real session.

```bash
cd frontend
npm run test:fit   # playwright test -c playwright.fit.config.ts
```

For each game scenario it asserts:
- no page scroll at 1280x720, 1366x768, 1440x900 and 1920x1080, and no
  scroll inside the board region
- the board and the own hand on screen at 768 and 640 widths
- every skin in Spanish at 1280x720
- the same fit on the tilted table (table perspective preference) at
  1280x720, 768, 640 and 390 widths; `FIT_TABLE_TILT=tilted npm run test:fit`
  runs the whole suite tilted

`tests/fit/room.spec.ts` checks the room page from the dev page preview
(`/dev/preview?page=room`): at desktop, laptop, tablet and phone sizes the
room ends above the floating Friends button, and no seat or action shows under
the button with the room scrolled to its top, middle and end.
`tests/fit/friends-button.spec.ts` does the same for the pages that scroll the
document (lobby, profile, admin) at five sizes: at the end of the scroll no
interactive element or text is under the button, and with the friends entry in
the header nothing is reserved.

Set `FIT_PORT` to use a port other than 3417. CI runs the suite in the
`Frontend fit (N/3)` jobs, three Playwright shards, against a development
build instead of the dev server: `npm run build:fit` writes it to
`dist-fit/` (development mode keeps `/dev/games`), and `FIT_PREVIEW=1`
makes the config serve it with `vite preview`. The same works locally:

```bash
npm run build:fit && FIT_PREVIEW=1 npm run test:fit
```

The dev server transforms modules on demand for every page, which took
about half of a CI runner's CPU away from the browsers. Add new games and scenarios to
`frontend/tests/fit/fit.spec.ts`. Specs never measure after a fixed wait: they
call `waitForSettled` (`frontend/tests/fit/settle.ts`), which waits for fonts,
finished animations and element boxes that hold still for a few frames, and
fails if the page never settles.

The same run includes `frontend/tests/fit/card-text.spec.ts`, which loads the
card galleries (`/dev/games?game=gallery`: every card face and back of every
card game at every card width the app uses) in all four skins, in English and
Spanish, at desktop and phone widths, and with the OpenDyslexic font
preference (the widest face). It fails when any text on a card
overflows its box, is clipped by an ancestor (overflow or clip-path), is
hidden, or has a line clamp or ellipsis. Register a new card game's gallery in
`GAME_CARD_GALLERIES` (`frontend/src/games/registry.tsx`) to cover it.

It also runs `frontend/tests/fit/lobby.spec.ts` against the page preview
(`/dev/preview?page=lobby`), in English and Spanish: at 1280, 1024 and 768
widths the leaderboard shows all eight columns with no horizontal scroll, and
at 390 it keeps rank, player, rating and win rate instead of scrolling. It
also fails if the room list or the page scrolls sideways.

---

## Smoke Test

A curl-based script that exercises the core API flows without a browser.
Runs ~20 assertions in ~5 seconds — useful for fast validation after backend changes.

```bash
make smoke-test
```

**What it covers:**
- Auth (test-login, /auth/me)
- Room lifecycle (create, join, settings, start, leave)
- Ready check (empty body regression)
- Game moves (full TicTacToe game, 5 moves)
- Session history (finished state, move count)
- Friends (request, accept, remove)
- Lobby duplicate prevention (409 on second room)

**What it doesn't cover:**
- WebSocket flows (presence, real-time updates, spectator redirect)
- UI rendering, navigation, animations
- Browser-specific behavior (cookies, popups, redirects)

For those, use the full E2E suite.

---

## E2E Tests (Playwright)

### Setup

```bash
make up-test       # starts all services with TEST_MODE=true (HTTPS on 127.0.0.1:58443, not host 443)
make seed-test     # creates 30 test players -> frontend/tests/e2e/.players.json
```

`make up-test` keeps the normal bot pacing: against a human a bot moves 5 to
10 s into its turn (see "Bot pacing" in `docs/architecture.md`), which is
what a play-test should feel like but makes the specs that play full games
against bots (`bot.spec.ts`, `bureaucracy.spec.ts`,
`containment-protocol.spec.ts`) run into their timeouts. To run the e2e
suite, start the stack with the short range the E2E workflow uses:
`make up-test BOT_MOVE_DELAY_MIN=1200ms BOT_MOVE_DELAY_MAX=1800ms`.

To rebuild only what changed while the stack keeps running, name the
services: `make up-test SERVICES="frontend user-service"`. It recreates just
those containers with the same test-mode environment and the build metadata
(frontend version badge, OCI labels). A raw `docker compose up --build
<service>` skips that metadata and the badge reads "unknown".

`make up-test` builds the images first, at most two at a time, then starts
the stack: building all nine at once runs a Docker VM with about 8 GB out of
memory. Raise the limit on a bigger machine with `UP_TEST_BUILD_JOBS=4`. It
goes through `docker compose --parallel`, which Compose passes to `buildx bake
--jobs`; that needs Compose v5.7.0 or later and buildx v0.38.0 or later.
Older bake-based Compose versions ignore the limit.

`seed-test` does more than create players:
- Inserts 30 test players with allowed emails
- Gives the reserved admin slot the manager role and the reserved owner slot
  the owner role
- Cleans up stale rooms/sessions from previous runs
- Resets player state
- Lowers game timeouts from 30s to 5s (faster tests)

### Running

```bash
make test                          # all tests, feature flag specs last
make test-one NAME="turn timeout"  # grep by name (never the flag specs)
make test-flags                    # only the feature flag specs
make test-ui                       # interactive Playwright UI
make clean-test                    # remove auth state + fixtures
```

### Configuration

`frontend/playwright.config.ts`:
- Fully parallel, 4 workers locally, 3 per shard in CI (two shards, plus
  one job for the feature flag specs)
- Base URL: `http://localhost`
- 30s timeout per test (a spec that plays a full game with bots raises its own with `test.setTimeout`)
- Retries: 0 locally, 1 in CI
- Trace on first retry, screenshots only on failure
- Projects: `setup` (auth), then `tests` (Chrome Desktop), then `flags`
  (the feature flag specs, see below)

### Player Pool

Tests share a pool of 30 pre-authenticated players. The pool uses file-based
locking to coordinate access across parallel Playwright workers:

1. `auth.setup.ts` authenticates all 30 players and saves browser state
2. Each test fixture calls `acquirePlayers(N, testId)` to lock N players
3. On teardown, `releasePlayers(pool, testId)` unlocks them for reuse

The pool lives in `frontend/tests/e2e/player-pool.ts`. Lock files are in
`.player-pool.lock` / `.player-pool.json`. Run `make clean-test` to reset.

Some slots are reserved and never handed out by `acquirePlayers`: the ranked
pair, the admin (manager role), the owner (owner role, for the
`devtools-for-admins` flag spec), the bot accounts and the ban target. The ban
target exists because a ban revokes every session of the player, so its saved
browser state is dead for the rest of the run.

Workers share one stack, so a test must not depend on global state another
worker can change at the same time:

- Acquire players from the pool; never hardcode a pool index outside a
  reserved fixture.
- Find your own room by id or code, not by position in the lobby list
  (`.first()` may be another worker's room).
- Filter notifications, friend requests and DMs by the other player's id: pool
  players carry leftovers from earlier tests.
- `cleanupPlayer` (run by every fixture) leaves the player's waiting rooms
  across all pages of `GET /api/v1/rooms`; with only the first page, the
  lobby redirected players into rooms left behind by earlier tests.

**Fixtures** (`frontend/tests/e2e/fixtures.ts`):
- `players` — 2 players with cleanup and navigation to `/`
- `playersWithSpectator` — 3 players (2 participants + 1 spectator)
- `singlePlayer` — 1 player for solo flows

### Test Suites

| Suite | File | Tests | What it covers |
|-------|------|-------|----------------|
| Auth | `auth.spec.ts` | 3 | Error boundary, logout from the user menu (redirect, cookies cleared, the old session refused), silent refresh of an expired access token |
| Chat | `chat.spec.ts` | 5 | Room chat, DMs, message display |
| Settings | `settings.spec.ts` | 7 | User preferences, room settings |
| Game | `game.spec.ts` | 15 | Moves, turn timeout, surrender, rematch |
| Withdraw | `withdraw.spec.ts` | 1 | Two humans and a bot play Root Access; the one who forfeits lands in the lobby and creates a room at once while the game goes on |
| Spectator | `spectator.spec.ts` | 12 | Join as spectator, watch game, no interaction |
| Presence | `presence.spec.ts` | 5 | Online/offline dots, disconnect detection |
| Session History | `session-history.spec.ts` | 10 | Replay, event log, stats, navigation |
| Bot | `bot.spec.ts` | — | Playing against bot opponents |
| Containment Protocol | `containment-protocol.spec.ts` | 1 | One human and two bots play a live cooperative game to its end and see the team outcome |
| Bureaucracy | `bureaucracy.spec.ts` | 1 | One human and a bot play a live game to the match summary, which names the loser |
| Profile | `profile.spec.ts` | 4 | Profile header and stats; a finished game adds a match row and unlocks `games_played` and `games_won` |
| Ranked | `ranked.spec.ts` | 3 | Queue, match and play; the winner's rating rises, the loser's falls by about as much; leaderboard; declining a match |
| Lobby | `lobby.spec.ts` | — | Room list, game selection, join by code |
| Feature flags | `flags-*.spec.ts` | 4 | Maintenance mode, chat on/off (room chat and DMs), per-game toggle, admin devtools capability |

### Feature flag specs

The `flags-*.spec.ts` specs flip Unleash flags on the test stack and check
what the services and the browser do with them:

| Spec | Flag | Checks |
|------|------|--------|
| `flags-maintenance.spec.ts` | `maintenance-mode` on | writes answer 503 `maintenance`, reads pass, the maintenance banner shows |
| `flags-chat.spec.ts` | `chat-enabled` off | room messages and DMs answer 503 `chat_disabled`, room history still loads, the room chat and an open DM conversation show their paused state, and both inputs return once the flag is back on |
| `flags-game-toggle.spec.ts` | `game-rootaccess-enabled` off | `GET /api/v1/games` and the lobby drop Root Access |
| `flags-devtools.spec.ts` | `devtools-for-admins` on | `/auth/me/capabilities` grants devtools to the owner only, never to a player or a manager |

How they work (helpers in `frontend/tests/e2e/flags.ts`):

- `withFlag(name, value, body)` sets the flag through the Unleash admin API
  (`/api/admin/projects/default/features/...` in environment `development`,
  reached through Traefik with the `unleash.localhost` host name and the admin
  token from `INIT_ADMIN_API_TOKENS` in the compose file) and afterwards puts
  back the state `infra/unleash/environments.json` seeds, also when the body
  fails. Each spec also resets its flag to that state first (`resetFlag`), so
  a flag left flipped by an interrupted local run does not stick.
- The Go SDK and the browser SDK poll every 15 s, so a flip takes a while to
  land. Specs poll the API until the services follow (`expectEventually`),
  before and after flipping, and reload the page until the browser does
  (`expectAfterReload`). Polling the seeded state first also lets a CI retry
  start right after a failed attempt reset the flag.
- Flags are global to the stack, so the specs never run beside other specs,
  and only when `E2E_FLAG_SPECS=1` is set (CI, `make test`, `make
  test-flags`). Then the `flags` project is the teardown of `setup`:
  Playwright starts it only after every other spec of the run has finished,
  and it runs one test at a time. Each CI shard has its own stack and runs
  the teardown, so the specs skip every shard but the first. CI does not
  shard them: its two shards run without `E2E_FLAG_SPECS`, and a third job
  runs only `setup` and `flags` on its own stack, so the serial flag flips
  no longer make one shard the slowest.
- A teardown always runs in full, whatever the run selects, which is why it
  is opt-in: `make test-one`, a single file or UI mode never run the flag
  specs. Run them alone with `make test-flags`.
- The admin devtools panel itself is not covered: test-mode builds always
  render the development devtools. The spec covers the server half (role plus
  flag); `AdminDevtoolsGate` unit tests cover the panel, and the
  `auth.capabilities()` unit tests in `src/lib/__tests__/api.test.ts` pin the
  request the panel depends on to auth-service's `/auth/me/capabilities`.
- `chat-gifs-enabled` has no spec: the GIF button and GIF search also need
  `GIPHY_API_KEY`, which the test stack does not set, so the flag changes
  nothing there.

A new flag spec follows the same pattern: name it `flags-<name>.spec.ts`,
call `test.beforeEach(skipOutsideFirstShard)`, start with `resetFlag` and an
`expectEventually` on the seeded state, flip the flag with `withFlag` and wait
for the seeded state again before the test ends.

### Accessibility checks

`a11y.spec.ts` runs [axe-core](https://github.com/dequelabs/axe-core) on the
main pages and panels (login, lobby, friends, DMs, notifications, settings,
profile, room, room chat, each game view, admin tabs). It fails on
**serious** or **critical** WCAG 2.1 A/AA violations.

Violations that existed when the check was introduced live in
`frontend/tests/e2e/a11y-baseline.json` (page, rule id, normalized selector),
so the spec fails only on new ones. Treat the baseline as a to-do list:

- Fix a baselined violation, then delete its entry in the same change.
  Entries no longer seen are reported as `a11y-baseline-not-seen` test
  annotations in the HTML report.
- Never add an entry to make a new violation pass. Fix the markup or styles.
- Some pages depend on what other tests left behind (open rooms in the lobby,
  DM conversations, the dealt Root Access hand), so the baseline is the union
  of several runs. To rebuild it after a batch of fixes, run the whole suite
  once with `A11Y_UPDATE_BASELINE=replace` on a stack prepared like CI
  (`make up-test`, `make seed-test`, `make smoke-test`), then a
  few more times with `A11Y_UPDATE_BASELINE=merge` (fresh and reused stack),
  and review the diff.
- Selectors are normalized (CSS-module hashes, `:nth-child()` indexes, ids
  and numbers in attribute values), so one entry covers every row of a list.

### CI

`.github/workflows/e2e.yml` boots the stack the same way (`make up-test`,
`make seed-test`, `make smoke-test`) and runs Playwright:

1. Each image the change touches (the 8 services, the frontend and
   `seed-test`, by their `.github/paths-filters.yml` groups and
   `tools/seed-test/`) builds in its own job, and one more job builds every
   other image together. Any match of the `shared` group (`shared/`, compose
   files, `infra/redis/users.acl`) counts as touching every Go service, since
   their Dockerfiles copy all of `shared/`. Each image has its
   own GitHub Actions cache scope, so an unchanged image is a cache hit, and
   an image the filters miss still rebuilds from its real inputs. The images
   reach the test jobs as `docker save` artifacts. Only `main` writes the
   cache; pull requests read it.
2. Two shards and a flags job each load the images, boot their own stack
   with `make up-test PREBUILT=1` (no builds) and run
   `npx playwright test --shard=N/2`, or, in the flags job,
   `E2E_FLAG_SPECS=1 npx playwright test --project=setup --project=flags`.
3. On failure the blob reports of every job are merged into one HTML report.
4. The `Playwright E2E` job aggregates the result under one check name.

It runs
on pull requests that touch `services/`, `shared/`, `frontend/`, compose
files, `.env.example`, `infra/`, the seed tool, the smoke test, the
readiness script or the Makefile, Markdown files under them excepted, and on
pushes to `main` that touch the same paths, Markdown included, since it
changes image layers and the main run refreshes the cache (draft PRs only
with the label). Otherwise every job after `Detect changes` is skipped,
`Playwright E2E` included, and GitHub counts the skipped required check as
passing. On failure it uploads the merged HTML report
(`playwright-report`) and each job's traces (`playwright-test-results-1`,
`-2`, `-flags`).
`Playwright E2E` is a required check of its own in the `main protection`
ruleset, separate from `CI Success`, so a failed run blocks the merge until
it passes on a re-run.

To force a run on a pull request the filter skips:

- Run it now on the PR's head commit with workflow dispatch:
  `gh workflow run e2e.yml --ref <branch>` (or "Run workflow" on the Actions
  tab). Pick the PR's branch, not `main`. This only works for branches in
  this repository. It tests the branch as is, while pull request runs test
  the branch merged with `main`, so a dispatch can pass where the PR run
  failed on a conflict with newer `main` code; rebase first if the PR run
  failed.
- Or add the `run-e2e` label: it takes effect on the next push, reopen or
  ready-for-review, not when the label is added. This is the only option for
  fork PRs.

Adding a label does not start a run on purpose. GitHub cannot filter label
events by label name, so a `labeled` trigger would create a new run for
every label (Dependabot and release-please add labels right after opening a
PR). Required checks only evaluate the latest run of a workflow on a commit,
and a skipped `Playwright E2E` counts as passing, so such a run could hide a
failed one. Without it, the check on a commit is either a real result or a
skip because the suite does not apply to that PR, which is what makes it
safe as a required check. Two deliberate actions can still replace a
result on the same commit, and so change whether the PR can merge: a dispatch (see above), and
removing `run-e2e` from a PR that does not touch the stack and then
reopening it, which posts a skip. Dispatch runs on a branch other than
`main` read the image build cache but never write it.

Specs that fail because of a known product bug are marked with
`test.fail(true, '<reason>')`. They still run; when the bug is fixed
Playwright reports an unexpected pass, which is the cue to remove the marker.

### Test IDs

All interactive elements use `data-testid` via the `testId()` helper:

```tsx
import { testId } from '@/utils/testId'
<button {...testId('submit-btn')}>Submit</button>
<div {...testId(`player-row-${id}`)}>...</div>
```

Test IDs are conditionally rendered -- present in dev/test mode, stripped in production builds. The helper checks `import.meta.env.DEV || import.meta.env.VITE_TEST_MODE`.

There's also `testAttr(name, value)` for data attributes beyond test IDs (e.g., `data-socket-status`).

---

## Scripts

| Script | Command | Purpose |
|--------|---------|---------|
| `scripts/smoke-test.sh` | `make smoke-test` | Fast API-level validation of core flows |
| `scripts/test-routing.sh` | `make test-routing` | Verify Traefik routes reach correct services (CI: E2E workflow, development and production routing, see `docs/api/routing.md`) |
| `scripts/check-i18n.mjs` | `make check-i18n` | Compare translation keys across locale files |
| `scripts/check-css-rules.mjs` | `make lint` | Fail on `min-width` queries, `@media` widths off the page breakpoints and `outline: none` without a focus ring (tests: `node --test scripts/check-css-rules.test.mjs`) |
| `scripts/gen-schema-zod.mjs` | `make gen-types` | Generate Zod schemas from JSON Schema |
