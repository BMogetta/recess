# Changelog

## [0.7.2-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.7.1-alpha.1...match-service-v0.7.2-alpha.1) (2027-01-01)


### Bug Fixes

* **game-server:** free a withdrawn player from the room and end bot-only sessions ([#1034](https://github.com/BMogetta/recess/issues/1034)) ([fd632d0](https://github.com/BMogetta/recess/commit/fd632d032dc02f5caa411675b714d4d73f30a190))
* **shared:** send request logs to Loki and add make mcp-setup ([#1029](https://github.com/BMogetta/recess/issues/1029)) ([572fd2b](https://github.com/BMogetta/recess/commit/572fd2b9cfadfcde18b2ebd8275d34ebdfd5bb5e))

## [0.7.1-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.7.0-alpha.1...match-service-v0.7.1-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** check request origin, gate test mode by ENV and refuse NUL text ([#1004](https://github.com/BMogetta/recess/issues/1004)) ([0a0ade4](https://github.com/BMogetta/recess/commit/0a0ade4766814de3f6ca3da2f053a725dbfe6ab2))
* **shared:** stop gRPC clients waiting on the DNS TXT lookup ([#1019](https://github.com/BMogetta/recess/issues/1019)) ([a91ec67](https://github.com/BMogetta/recess/commit/a91ec670792bc32f5d96a5ad76f995e49f7fa5cc))

## [0.7.0-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.6.1-alpha.1...match-service-v0.7.0-alpha.1) (2027-01-01)


### Features

* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))
* **telemetry:** export each service's readiness as a metric ([#985](https://github.com/BMogetta/recess/issues/985)) ([9ec18f5](https://github.com/BMogetta/recess/commit/9ec18f5bc25b62c7e541959c75c7f027c9294a4c))


### Refactors

* **shared:** share event, channel and task names between services ([#957](https://github.com/BMogetta/recess/issues/957)) ([df2f8e6](https://github.com/BMogetta/recess/commit/df2f8e67a6c5795fbe1b3e25c6f1e5882e1ac61b))

## [0.6.1-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.6.0-alpha.1...match-service-v0.6.1-alpha.1) (2026-12-31)


### Bug Fixes

* **game-server:** report an already started room as AlreadyExists in StartSession ([#855](https://github.com/BMogetta/recess/issues/855)) ([69116a4](https://github.com/BMogetta/recess/commit/69116a4cb1655741f61fa1a99a3f9a0645e32635))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.5.0-alpha.1...match-service-v0.6.0-alpha.1) (2026-12-31)


### Features

* **game-server:** cancel the ranked room of a failed match start ([#736](https://github.com/BMogetta/recess/issues/736)) ([4b25c15](https://github.com/BMogetta/recess/commit/4b25c156c8d7072a35a70e6247f3147c2ff4bbaf))
* **match-service:** add a queue status endpoint and resync the queue on reconnect ([#742](https://github.com/BMogetta/recess/issues/742)) ([e5cd485](https://github.com/BMogetta/recess/commit/e5cd485ccc643c20ad320665ee3c7136a93db1f4))
* **match-service:** add an escalating queue cooldown for ranked no-shows ([#651](https://github.com/BMogetta/recess/issues/651)) ([4bc1d66](https://github.com/BMogetta/recess/commit/4bc1d66970f64db3e96638848e555af26b1b1226))
* serve pprof on an internal port in every service ([#711](https://github.com/BMogetta/recess/issues/711)) ([7900783](https://github.com/BMogetta/recess/commit/790078322182f8bfeac9f41ec1c70b218fc6cf25))
* **user-service:** add admin tools to inspect, replay and discard dead letters ([#698](https://github.com/BMogetta/recess/issues/698)) ([277e414](https://github.com/BMogetta/recess/commit/277e41439f2870cb5ef8bdd80ef45fd08561d5f9))
* **user-service:** audit every admin action with actor, target and reason ([#689](https://github.com/BMogetta/recess/issues/689)) ([74551cf](https://github.com/BMogetta/recess/commit/74551cfb148ceacc57cda52206aa662173b3149b))


### Bug Fixes

* **auth-service:** validate the bot-login body and check every body route ([#606](https://github.com/BMogetta/recess/issues/606)) ([2daac91](https://github.com/BMogetta/recess/commit/2daac91e52ed7622a7391f15e324573d2326cf39))
* **deps:** upgrade Go to 1.27 across all modules ([#743](https://github.com/BMogetta/recess/issues/743)) ([02963d8](https://github.com/BMogetta/recess/commit/02963d8d0d729cc7a60bd25ccfb787607ab4cf8a))
* **game-server:** connect every service and Asynq to Redis as its own ACL user ([#792](https://github.com/BMogetta/recess/issues/792)) ([eefaa2e](https://github.com/BMogetta/recess/commit/eefaa2eaa571bd7a5bf7cedb273cce43c4e726b0))
* **match-service:** hand a late-started ranked session to its players instead of re-queueing them ([#759](https://github.com/BMogetta/recess/issues/759)) ([bda284c](https://github.com/BMogetta/recess/commit/bda284cc39fb84b971a1196d7cf14e312fb993e8))
* rate-limit every player write endpoint per caller ([#688](https://github.com/BMogetta/recess/issues/688)) ([8b1d092](https://github.com/BMogetta/recess/commit/8b1d0928d09c10df11d0ea38eeaf3ed6f07f9a97))


### Refactors

* run Go services on distroless images ([#614](https://github.com/BMogetta/recess/issues/614)) ([8754d0f](https://github.com/BMogetta/recess/commit/8754d0f5ea16e3c6fad1ce87101cabe2ba0da9a2))

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.4.0-alpha.1...match-service-v0.5.0-alpha.1) (2026-12-30)


### Features

* add a dependency-aware /readyz to every Go service ([#543](https://github.com/BMogetta/recess/issues/543)) ([4f3b90e](https://github.com/BMogetta/recess/commit/4f3b90e7b142504392587c40479f2cb68ad597c8))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **auth-service:** sign access tokens with Ed25519 and derive auth-only keys from one seed ([#394](https://github.com/BMogetta/recess/issues/394)) ([bcae661](https://github.com/BMogetta/recess/commit/bcae66172ae7cdc075596a93441acf221ed49861))
* **match-service:** shortest-waiter spread, backfill for stranded humans and real queue estimates ([#386](https://github.com/BMogetta/recess/issues/386)) ([f1a5d36](https://github.com/BMogetta/recess/commit/f1a5d361a40bb2840f99b033f52a81972587f3ee))
* **user-service:** presence privacy, audited admin aborts, unified audit trail and per-admin rate limits ([#392](https://github.com/BMogetta/recess/issues/392)) ([026d377](https://github.com/BMogetta/recess/commit/026d3775503756c9ae9d2bc1a5b982575e4006bc))

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.3.2-alpha.1...match-service-v0.4.0-alpha.1) (2026-12-30)


### Features

* propagate traces across async hops, correlate logs and add queue metrics ([#351](https://github.com/BMogetta/recess/issues/351)) ([4355944](https://github.com/BMogetta/recess/commit/4355944f7316b2f9e02e552b29c3e2ebe1dedb7f))


### Bug Fixes

* **match-service:** make the ranked queue atomic, ban-aware and fully notified ([#365](https://github.com/BMogetta/recess/issues/365)) ([a73a5ec](https://github.com/BMogetta/recess/commit/a73a5ecc6cec6fe86bca4bed29aaa62619e111d5))
* **match-service:** serve the longest waiter first and refresh the leaderboard ([#366](https://github.com/BMogetta/recess/issues/366)) ([1adbbe8](https://github.com/BMogetta/recess/commit/1adbbe8c531970f9ddfeb93ffa7be543683cb170))
* presence, queue, chat, achievements, friends and game-server races ([#352](https://github.com/BMogetta/recess/issues/352)) ([8a8cd62](https://github.com/BMogetta/recess/commit/8a8cd62c64d3bf5e5cb50f35163dd3164bc2d36f))

## [0.3.2-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.3.1-alpha.1...match-service-v0.3.2-alpha.1) (2026-12-30)


### Bug Fixes

* make matchmaking, rating and lobby seats race-free ([#335](https://github.com/BMogetta/recess/issues/335)) ([074d9c4](https://github.com/BMogetta/recess/commit/074d9c4f2f5df458198c5675d4f0cec6a7c9f956))
* refresh base images and Go dependencies so releases ship again ([#329](https://github.com/BMogetta/recess/issues/329)) ([3fa481a](https://github.com/BMogetta/recess/commit/3fa481a06ebe4ef46ef3766f7dbe7df01534c800))

## [0.3.1-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.3.0-alpha.1...match-service-v0.3.1-alpha.1) (2026-07-24)


### Bug Fixes

* unblock CI govulncheck across all Go modules ([#222](https://github.com/BMogetta/recess/issues/222)) ([5acf403](https://github.com/BMogetta/recess/commit/5acf403b19862a920ab8959bf318f644c2f374bf))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.2.1-alpha.1...match-service-v0.3.0-alpha.1) (2026-05-16)


### Features

* **asynq:** migrate bot.activate to Asynq (P3.6 Phase 3a) ([#130](https://github.com/BMogetta/recess/issues/130)) ([2ddf92d](https://github.com/BMogetta/recess/commit/2ddf92dbaf9b94d3630c05a746536047785867af))
* **streams:** migrate player.banned to Streams (P3.6 Phase 2) ([#127](https://github.com/BMogetta/recess/issues/127)) ([71a5598](https://github.com/BMogetta/recess/commit/71a5598639432e01b6b5ab00b9175be282e22a3d))


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.2.1-alpha.1](https://github.com/BMogetta/recess/compare/match-service-v0.2.0-alpha.1...match-service-v0.2.1-alpha.1) (2026-04-26)


### Bug Fixes

* **match-service:** bump otelgrpc 0.60 to 0.68 and clear lint ([a5759eb](https://github.com/BMogetta/recess/commit/a5759ebd0668dda416e47943b28555f497301138))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/match-service-vv0.1.0-alpha.1...match-service-vv0.2.0-alpha.1) (2026-04-20)


### Features

* add JSON Schema coverage for match-service ([3c946f4](https://github.com/BMogetta/recess/commit/3c946f4c517368ff9cb0a43e3b2b28c4e6ece4d2))
* add MaxBytesReader body size limit middleware ([f577e0e](https://github.com/BMogetta/recess/commit/f577e0e368ff843527868fb133adb8b86f2dae82))
* add test coverage, routing validation, and bug fixes ([8f92532](https://github.com/BMogetta/recess/commit/8f925329d876d632d2b95f39374df5ce3c28a7e8))
* **flags:** gate per-service flows with feature flags (3.3) ([9430375](https://github.com/BMogetta/recess/commit/94303757b76c2ced7b76326a4275da5df131eb06))
* **game:** rebrand Love Letter to Root Access ([b49db78](https://github.com/BMogetta/recess/commit/b49db78a5a02e8b0e9da0873aca0978b29aa6a90))
* **match-service:** make matchmaker tick and spread configurable ([4af5d3c](https://github.com/BMogetta/recess/commit/4af5d3c37352cf6f59e60e88d78c18b923618868))
* migrate match-service to Asynq and implement GetMoveLog RPC ([963eed6](https://github.com/BMogetta/recess/commit/963eed6aab01a0423b079ec8b2c7d1a463f391e3))
* **ranked-bots:** phase 3 backfill — inject bots when humans wait alone ([74e3f92](https://github.com/BMogetta/recess/commit/74e3f921d48e7f6c4022e4a90c1974ee6fe80b3e))
* **services:** init unleash client + wrap maintenance middleware (3.1+3.2) ([d696044](https://github.com/BMogetta/recess/commit/d69604400992369db085d4775466f79ca1283265))
* ws-gateway tests, shadow key pattern, and infra cleanup ([f7d0b6e](https://github.com/BMogetta/recess/commit/f7d0b6ef58d2a27ff56812ed4b00f1f618e257bc))


### Bug Fixes

* **asynq:** pass redis password to asynq client connections ([abc721d](https://github.com/BMogetta/recess/commit/abc721ddffed8803b417940125255c2bbb5235e7))
* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* **match:** dedupe player.banned consumer by event_id ([f050aa0](https://github.com/BMogetta/recess/commit/f050aa02992d5da9fff288896c907307ad6641de))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* **rating:** add ResultID to GameSessionFinished event ([667d7fc](https://github.com/BMogetta/recess/commit/667d7fc2c145c3e9574940963f27f107189ebb07))
* resolve e2e test failures (9/55 → 36/36 passing) ([627d39e](https://github.com/BMogetta/recess/commit/627d39ef8f406ce38669b48c1197a9d2c1bd386f))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))


### Refactors

* **flags:** rename ranked-matchmaking-disabled → ranked-matchmaking-enabled ([6f1e99b](https://github.com/BMogetta/recess/commit/6f1e99b955905909cd5ad7fb68ce24c1daba067e))
* move Grafana from path prefix to subdomain, remove login ([ee5d652](https://github.com/BMogetta/recess/commit/ee5d652cd71b158052f82cda9692ff1d18f3d4a5))
* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))
* **test:** add shared NewTestRedis helper, deduplicate miniredis setup ([2cbd541](https://github.com/BMogetta/recess/commit/2cbd541b0de54f4241f865f7401fc524f4fa87e5))
