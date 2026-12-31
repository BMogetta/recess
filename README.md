# Recess

[![CI](https://github.com/BMogetta/recess/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/BMogetta/recess/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/BMogetta/recess/branch/main/graph/badge.svg)](https://app.codecov.io/gh/BMogetta/recess)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/BMogetta/recess/badge)](https://scorecard.dev/viewer/?uri=github.com/BMogetta/recess)
[![License: MIT](https://img.shields.io/github/license/BMogetta/recess)](LICENSE)

Recess is a public multiplayer platform for board and card games. It hosts
original games, bots to play against, ranked matchmaking and ELO ratings,
plus friends, chat and spectating. It runs at
[recess.bmogetta.com](https://recess.bmogetta.com).

![The Recess lobby](docs/images/lobby.webp)

## Games

| Game | Players | In one line | Rules |
|------|---------|-------------|-------|
| Borderwatch | 2 | Build troop formations along nine border posts. Secure three in a row or any five. | [rules](docs/games/borderwatch.md) |
| Bureaucracy | 2-6 | Slip dossiers across the desk and declare what they are, truthfully or not. Four of a kind in your tray and you take the blame. | [rules](docs/games/bureaucracy.md) |
| Central Yard | 2 | Trade contraband in the prison yard, sell in sets and earn Respect Seals. | [rules](docs/games/central-yard.md) |
| Containment Protocol | 2-5, co-op | Play as one team: clue each other about cards you cannot see and build every cable system from 1 to 5. | [rules](docs/games/containment-protocol.md) |
| Forged Provenance | 3-6 | Stack sealed crates, bid on how many you can open, and bluff rivals into opening your Cursed Forgery. Two Authentication Seals win. | [rules](docs/games/forged-provenance.md) |
| Root Access | 2-5 | Hold the highest process or be the last connection standing. Scan, bluff and swap your way to root. | [rules](docs/games/root-access.md) |
| TicTacToe | 2 | Three in a row on a 3x3 grid. The quick duel behind ranked play. | |

To add one, see [Adding a game](docs/adding-a-game.md).

## Quick start

Needs Make, Docker with `docker compose`, Go, Node.js, jq and OpenSSL 3
(versions in [Getting started](docs/getting-started.md)).

```bash
git clone https://github.com/BMogetta/recess.git && cd recess
make setup             # check tools, install frontend deps
cp .env.example .env
make gen-keys          # write the token signing keys into .env
make up-test           # start the stack in test mode (no GitHub OAuth needed)
make seed-test         # create test players in frontend/tests/e2e/.players.json
```

Test mode lets you sign in as any seeded player. Take an id from the seed
output, open `http://localhost/auth/test-login?player_id=<id>` in the
browser, then go to `http://localhost`.

To sign in with GitHub instead, fill in the OAuth values in `.env` and run
`make up-app`; see [Getting started](docs/getting-started.md).
[Testing](docs/testing.md) covers the unit, smoke and Playwright suites.

## Architecture at a glance

- Go microservices in one monorepo (`services/`), sharing code through a Go
  workspace and `shared/`: game server and bots, auth, users, chat,
  WebSocket gateway, ratings, notifications and matchmaking.
- React 19 + TypeScript frontend (`frontend/`), behind Traefik.
- gRPC between services; Redis Streams, Asynq and Pub/Sub for async events.
- PostgreSQL and Valkey; OpenTelemetry with Tempo, Loki, Prometheus and
  Grafana.
- Valkey 9, Redis-compatible; the code and configuration keep the Redis name.
- Kubernetes manifests and ArgoCD live in a separate deploy repository.

Details: [Architecture](docs/architecture.md),
[service contracts](shared/contracts.md), [security](docs/security.md),
[API routing](docs/api/routing.md),
[frontend](docs/frontend/overview.md),
[Docker setup](docs/infrastructure/docker.md).

## Development workflow

- Every change starts from a GitHub issue, tracked on the
  [Recess Project](https://github.com/users/BMogetta/projects/1) board. The
  backlog and plans live there as issues; there is no roadmap file.
  Branches are named `<type>/<issue>-<slug>`.
- Pull requests are squash-merged, start with `Closes #N` and carry one
  `type:*` label and one or more `area:*` labels.
- Commits and PR titles follow
  [Conventional Commits](https://www.conventionalcommits.org/) with a
  component scope (`fix(game-server): ...`).
- [release-please](https://github.com/googleapis/release-please-action)
  versions each service and the frontend from those commits and publishes
  the images.

Details: [GitHub setup and work flow](docs/github-setup.md),
[Releasing](RELEASING.md). Report vulnerabilities as described in
[SECURITY.md](SECURITY.md).

## Credits

- [Cinzel](https://fonts.google.com/specimen/Cinzel) and
  [JetBrains Mono](https://fonts.google.com/specimen/JetBrains+Mono),
  self-hosted, under the [SIL Open Font License 1.1](https://openfontlicense.org).
- Card, chip and dice sound effects from
  [Kenney's Casino Audio](https://kenney.nl/assets/casino-audio), under
  [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/).
- Player avatars use the
  [Lorelei](https://www.figma.com/community/file/1198749693280469639) style by
  Lisa Wischofsky, under [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/),
  rendered with [DiceBear](https://www.dicebear.com) (MIT).
- Background music: tracks by RandomMind, Tsorthan Grove, MintoDog,
  vitalezzz, iamoneabe, cinameng, Zane Little Music, Joth, Holizna, TAD and
  yorgen (AustralWaves) from [OpenGameArt](https://opengameart.org), under
  [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/), by
  cynicmusic, under CC BY 3.0, and by Kevin MacLeod, under CC BY 4.0 (full
  list in [docs/credits.md](docs/credits.md#background-music)):
  - "Crystal Cave + Mysterious Ambience (seamless loop)" by cynicmusic, pixelsphere.org / The Cynic Project (https://opengameart.org/content/crystal-cave-mysterious-ambience-seamless-loop), licensed under CC BY 3.0 (https://creativecommons.org/licenses/by/3.0/)
  - "Dances and Dames" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
  - "Deadly Roulette" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
  - "Lobby Time" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
  - "Midnight Tale" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
  - "Suonatore di Liuto" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
  - "Teller of the Tales" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/

## License

[MIT](LICENSE)
