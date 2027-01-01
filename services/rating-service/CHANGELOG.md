# Changelog

## [0.9.2-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.9.1-alpha.1...rating-service-v0.9.2-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** send request logs to Loki and add make mcp-setup ([#1029](https://github.com/BMogetta/recess/issues/1029)) ([572fd2b](https://github.com/BMogetta/recess/commit/572fd2b9cfadfcde18b2ebd8275d34ebdfd5bb5e))

## [0.9.1-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.9.0-alpha.1...rating-service-v0.9.1-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** check request origin, gate test mode by ENV and refuse NUL text ([#1004](https://github.com/BMogetta/recess/issues/1004)) ([0a0ade4](https://github.com/BMogetta/recess/commit/0a0ade4766814de3f6ca3da2f053a725dbfe6ab2))
* **shared:** stop gRPC clients waiting on the DNS TXT lookup ([#1019](https://github.com/BMogetta/recess/issues/1019)) ([a91ec67](https://github.com/BMogetta/recess/commit/a91ec670792bc32f5d96a5ad76f995e49f7fa5cc))

## [0.9.0-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.8.0-alpha.1...rating-service-v0.9.0-alpha.1) (2027-01-01)


### Features

* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))
* **telemetry:** export each service's readiness as a metric ([#985](https://github.com/BMogetta/recess/issues/985)) ([9ec18f5](https://github.com/BMogetta/recess/commit/9ec18f5bc25b62c7e541959c75c7f027c9294a4c))


### Refactors

* **shared:** share event, channel and task names between services ([#957](https://github.com/BMogetta/recess/issues/957)) ([df2f8e6](https://github.com/BMogetta/recess/commit/df2f8e67a6c5795fbe1b3e25c6f1e5882e1ac61b))

## [0.8.0-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.7.0-alpha.1...rating-service-v0.8.0-alpha.1) (2026-12-31)


### Features

* **game-server:** serve per game player stats and rating history ([#675](https://github.com/BMogetta/recess/issues/675)) ([04b6b71](https://github.com/BMogetta/recess/commit/04b6b718811801047477bbc2ea6186c1a5ec0945))
* **game-server:** support solo sessions in the game engine and lobby ([#799](https://github.com/BMogetta/recess/issues/799)) ([5b4a2ec](https://github.com/BMogetta/recess/commit/5b4a2ecee080e7ce4e1c8f6f7a4592067468723f))
* **rating-service:** tie rating history points to their game session ([#733](https://github.com/BMogetta/recess/issues/733)) ([d83bafe](https://github.com/BMogetta/recess/commit/d83bafeaea3391359f6c6048359580e577dd3cab))
* serve pprof on an internal port in every service ([#711](https://github.com/BMogetta/recess/issues/711)) ([7900783](https://github.com/BMogetta/recess/commit/790078322182f8bfeac9f41ec1c70b218fc6cf25))
* **shared:** give each service its own Postgres role with least-privilege grants ([#790](https://github.com/BMogetta/recess/issues/790)) ([5890b31](https://github.com/BMogetta/recess/commit/5890b3137477d0103f2d24c698c1b8580c04d0dd))
* **shared:** reload database credentials without restarting services ([#801](https://github.com/BMogetta/recess/issues/801)) ([2f19cd9](https://github.com/BMogetta/recess/commit/2f19cd9a9900e9a32934b9a4e6c166a89159ef9b))
* **user-service:** add admin tools to inspect, replay and discard dead letters ([#698](https://github.com/BMogetta/recess/issues/698)) ([277e414](https://github.com/BMogetta/recess/commit/277e41439f2870cb5ef8bdd80ef45fd08561d5f9))
* **user-service:** audit every admin action with actor, target and reason ([#689](https://github.com/BMogetta/recess/issues/689)) ([74551cf](https://github.com/BMogetta/recess/commit/74551cfb148ceacc57cda52206aa662173b3149b))


### Bug Fixes

* **auth-service:** validate the bot-login body and check every body route ([#606](https://github.com/BMogetta/recess/issues/606)) ([2daac91](https://github.com/BMogetta/recess/commit/2daac91e52ed7622a7391f15e324573d2326cf39))
* **deps:** upgrade Go to 1.27 across all modules ([#743](https://github.com/BMogetta/recess/issues/743)) ([02963d8](https://github.com/BMogetta/recess/commit/02963d8d0d729cc7a60bd25ccfb787607ab4cf8a))
* **game-server:** connect every service and Asynq to Redis as its own ACL user ([#792](https://github.com/BMogetta/recess/issues/792)) ([eefaa2e](https://github.com/BMogetta/recess/commit/eefaa2eaa571bd7a5bf7cedb273cce43c4e726b0))
* **game-server:** let the others play on after a surrender in 3+ player games ([#634](https://github.com/BMogetta/recess/issues/634)) ([35e5c14](https://github.com/BMogetta/recess/commit/35e5c1463a6e71edc215ddfc71a61a16c9a027d9))
* rate-limit every player write endpoint per caller ([#688](https://github.com/BMogetta/recess/issues/688)) ([8b1d092](https://github.com/BMogetta/recess/commit/8b1d0928d09c10df11d0ea38eeaf3ed6f07f9a97))


### Refactors

* run Go services on distroless images ([#614](https://github.com/BMogetta/recess/issues/614)) ([8754d0f](https://github.com/BMogetta/recess/commit/8754d0f5ea16e3c6fad1ce87101cabe2ba0da9a2))

## [0.7.0-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.6.0-alpha.1...rating-service-v0.7.0-alpha.1) (2026-12-30)


### Features

* add a dependency-aware /readyz to every Go service ([#543](https://github.com/BMogetta/recess/issues/543)) ([4f3b90e](https://github.com/BMogetta/recess/commit/4f3b90e7b142504392587c40479f2cb68ad597c8))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **auth-service:** sign access tokens with Ed25519 and derive auth-only keys from one seed ([#394](https://github.com/BMogetta/recess/issues/394)) ([bcae661](https://github.com/BMogetta/recess/commit/bcae66172ae7cdc075596a93441acf221ed49861))
* **match-service:** shortest-waiter spread, backfill for stranded humans and real queue estimates ([#386](https://github.com/BMogetta/recess/issues/386)) ([f1a5d36](https://github.com/BMogetta/recess/commit/f1a5d361a40bb2840f99b033f52a81972587f3ee))
* **user-service:** presence privacy, audited admin aborts, unified audit trail and per-admin rate limits ([#392](https://github.com/BMogetta/recess/issues/392)) ([026d377](https://github.com/BMogetta/recess/commit/026d3775503756c9ae9d2bc1a5b982575e4006bc))
* **user-service:** ship avatars inside player lists, generate defaults on read ([#526](https://github.com/BMogetta/recess/issues/526)) ([b39ae2c](https://github.com/BMogetta/recess/commit/b39ae2c496820700b53f2fcad0eeff5b8c1914c6))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.5.0-alpha.1...rating-service-v0.6.0-alpha.1) (2026-12-30)


### Features

* add cooperative play and the Containment Protocol game ([#370](https://github.com/BMogetta/recess/issues/370)) ([ccbd5c1](https://github.com/BMogetta/recess/commit/ccbd5c14f55b41924ff997a4d52e777df5a8796c))

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.4.4-alpha.1...rating-service-v0.5.0-alpha.1) (2026-12-30)


### Features

* propagate traces across async hops, correlate logs and add queue metrics ([#351](https://github.com/BMogetta/recess/issues/351)) ([4355944](https://github.com/BMogetta/recess/commit/4355944f7316b2f9e02e552b29c3e2ebe1dedb7f))


### Bug Fixes

* **rating-service:** streaks by placement, zero-sum multiplayer, stable leaderboard ties ([#363](https://github.com/BMogetta/recess/issues/363)) ([548f852](https://github.com/BMogetta/recess/commit/548f8522d41a43a684c9102de1e81580c9b08b56))

## [0.4.4-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.4.3-alpha.1...rating-service-v0.4.4-alpha.1) (2026-12-30)


### Bug Fixes

* **game-server:** re-arm turn timers, finish sessions once, add an event outbox ([#333](https://github.com/BMogetta/recess/issues/333)) ([2a3534c](https://github.com/BMogetta/recess/commit/2a3534c6f4427db6fc9461affe2eec9430375bbd))
* make matchmaking, rating and lobby seats race-free ([#335](https://github.com/BMogetta/recess/issues/335)) ([074d9c4](https://github.com/BMogetta/recess/commit/074d9c4f2f5df458198c5675d4f0cec6a7c9f956))
* refresh base images and Go dependencies so releases ship again ([#329](https://github.com/BMogetta/recess/issues/329)) ([3fa481a](https://github.com/BMogetta/recess/commit/3fa481a06ebe4ef46ef3766f7dbe7df01534c800))

## [0.4.3-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.4.2-alpha.1...rating-service-v0.4.3-alpha.1) (2026-07-27)


### Bug Fixes

* **rating-service:** synchronize mockProcessor.last in consumer test ([#252](https://github.com/BMogetta/recess/issues/252)) ([78cebfe](https://github.com/BMogetta/recess/commit/78cebfe5a070b0151e0b682a16a8b3a3c29a7455))

## [0.4.2-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.4.1-alpha.1...rating-service-v0.4.2-alpha.1) (2026-07-24)


### Bug Fixes

* unblock CI govulncheck across all Go modules ([#222](https://github.com/BMogetta/recess/issues/222)) ([5acf403](https://github.com/BMogetta/recess/commit/5acf403b19862a920ab8959bf318f644c2f374bf))

## [0.4.1-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.4.0-alpha.1...rating-service-v0.4.1-alpha.1) (2026-05-16)


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.3.0-alpha.1...rating-service-v0.4.0-alpha.1) (2026-05-16)


### Features

* **db:** golang-migrate Job + dev/prod seed split ([#101](https://github.com/BMogetta/recess/issues/101)) ([4551387](https://github.com/BMogetta/recess/commit/4551387cd6f2cc9353d968f4cc1a1b7951e1e88b))
* **streams:** migrate game.session.finished to Streams (P3.6 Phase 1) ([#125](https://github.com/BMogetta/recess/issues/125)) ([6900806](https://github.com/BMogetta/recess/commit/69008068252adc646a474be33b8d25fcb048d893))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-v0.2.0-alpha.1...rating-service-v0.3.0-alpha.1) (2026-04-26)


### Features

* **observability:** expose /metrics on auth, user, chat, rating, notification   services ([#83](https://github.com/BMogetta/recess/issues/83)) ([9b2c805](https://github.com/BMogetta/recess/commit/9b2c8054b5a4505fec57f70f0be3cd127b3b4bd6))


### Bug Fixes

* **rating-service:** bump pgx v5.9.1 to v5.9.2 (CVE GHSA-j88v-2chj-qfwx) ([dd78a82](https://github.com/BMogetta/recess/commit/dd78a82f2bed7be41580d600fe2c9aab6981155e))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/rating-service-vv0.1.0-alpha.1...rating-service-vv0.2.0-alpha.1) (2026-04-20)


### Features

* add MaxBytesReader body size limit middleware ([f577e0e](https://github.com/BMogetta/recess/commit/f577e0e368ff843527868fb133adb8b86f2dae82))
* distributed turn timers, test coverage, and tech debt cleanup ([a8e2066](https://github.com/BMogetta/recess/commit/a8e2066f699f160ec87c350a6e8a65e6e1ed1034))
* **leaderboard:** filter bots by default, opt-in toggle + BOT badges ([beb4638](https://github.com/BMogetta/recess/commit/beb4638c2c3a191781efe4b86046a6ed675df99e))
* **services:** init unleash client + wrap maintenance middleware (3.1+3.2) ([d696044](https://github.com/BMogetta/recess/commit/d69604400992369db085d4775466f79ca1283265))
* ws-gateway tests, shadow key pattern, and infra cleanup ([f7d0b6e](https://github.com/BMogetta/recess/commit/f7d0b6ef58d2a27ff56812ed4b00f1f618e257bc))


### Bug Fixes

* add auth middleware to rating-service + document public endpoints ([6e294a8](https://github.com/BMogetta/recess/commit/6e294a874863732600179dbcfaee6276be585b0f))
* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* CSP inline scripts, otel strip prefix, rating schema, leaderboard API ([0bbcad8](https://github.com/BMogetta/recess/commit/0bbcad848e607db6d24f8d35316901c8c23a7714))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* **rating:** add ResultID to GameSessionFinished event ([667d7fc](https://github.com/BMogetta/recess/commit/667d7fc2c145c3e9574940963f27f107189ebb07))
* **rating:** dedupe session.finished delivery via unique (session_id, player_id) on rating_history ([54ffeee](https://github.com/BMogetta/recess/commit/54ffeee77b782a09c5946478eac7eb9090ba73bf))
* **rating:** keep dedupe test within rating-service scope ([3ee7bc0](https://github.com/BMogetta/recess/commit/3ee7bc0f5b5b61f1320bfac092e94e9f75251300))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))


### Refactors

* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))


### Documentation

* update e2e results (34/55) + fix go.mod for shared middleware ([a9f534a](https://github.com/BMogetta/recess/commit/a9f534a188730bb71353d6609aa4c5add7f50012))
