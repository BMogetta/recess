# Changelog

## [0.8.2-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.8.1-alpha.1...notification-service-v0.8.2-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** send request logs to Loki and add make mcp-setup ([#1029](https://github.com/BMogetta/recess/issues/1029)) ([572fd2b](https://github.com/BMogetta/recess/commit/572fd2b9cfadfcde18b2ebd8275d34ebdfd5bb5e))

## [0.8.1-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.8.0-alpha.1...notification-service-v0.8.1-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** check request origin, gate test mode by ENV and refuse NUL text ([#1004](https://github.com/BMogetta/recess/issues/1004)) ([0a0ade4](https://github.com/BMogetta/recess/commit/0a0ade4766814de3f6ca3da2f053a725dbfe6ab2))
* **shared:** stop gRPC clients waiting on the DNS TXT lookup ([#1019](https://github.com/BMogetta/recess/issues/1019)) ([a91ec67](https://github.com/BMogetta/recess/commit/a91ec670792bc32f5d96a5ad76f995e49f7fa5cc))

## [0.8.0-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.7.1-alpha.1...notification-service-v0.8.0-alpha.1) (2027-01-01)


### Features

* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))
* **telemetry:** export each service's readiness as a metric ([#985](https://github.com/BMogetta/recess/issues/985)) ([9ec18f5](https://github.com/BMogetta/recess/commit/9ec18f5bc25b62c7e541959c75c7f027c9294a4c))


### Refactors

* **shared:** share event, channel and task names between services ([#957](https://github.com/BMogetta/recess/issues/957)) ([df2f8e6](https://github.com/BMogetta/recess/commit/df2f8e67a6c5795fbe1b3e25c6f1e5882e1ac61b))

## [0.7.1-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.7.0-alpha.1...notification-service-v0.7.1-alpha.1) (2027-01-01)


### Bug Fixes

* **notification-service:** decline the friend request from its notification ([#908](https://github.com/BMogetta/recess/issues/908)) ([ce0bd5a](https://github.com/BMogetta/recess/commit/ce0bd5a65d1202d9c3a4a90c994f13fa5fe76c08))

## [0.7.0-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.6.0-alpha.1...notification-service-v0.7.0-alpha.1) (2026-12-31)


### Features

* serve pprof on an internal port in every service ([#711](https://github.com/BMogetta/recess/issues/711)) ([7900783](https://github.com/BMogetta/recess/commit/790078322182f8bfeac9f41ec1c70b218fc6cf25))
* **shared:** give each service its own Postgres role with least-privilege grants ([#790](https://github.com/BMogetta/recess/issues/790)) ([5890b31](https://github.com/BMogetta/recess/commit/5890b3137477d0103f2d24c698c1b8580c04d0dd))
* **shared:** reload database credentials without restarting services ([#801](https://github.com/BMogetta/recess/issues/801)) ([2f19cd9](https://github.com/BMogetta/recess/commit/2f19cd9a9900e9a32934b9a4e6c166a89159ef9b))
* **user-service:** add admin tools to inspect, replay and discard dead letters ([#698](https://github.com/BMogetta/recess/issues/698)) ([277e414](https://github.com/BMogetta/recess/commit/277e41439f2870cb5ef8bdd80ef45fd08561d5f9))
* **user-service:** audit every admin action with actor, target and reason ([#689](https://github.com/BMogetta/recess/issues/689)) ([74551cf](https://github.com/BMogetta/recess/commit/74551cfb148ceacc57cda52206aa662173b3149b))


### Bug Fixes

* **auth-service:** validate the bot-login body and check every body route ([#606](https://github.com/BMogetta/recess/issues/606)) ([2daac91](https://github.com/BMogetta/recess/commit/2daac91e52ed7622a7391f15e324573d2326cf39))
* **deps:** upgrade Go to 1.27 across all modules ([#743](https://github.com/BMogetta/recess/issues/743)) ([02963d8](https://github.com/BMogetta/recess/commit/02963d8d0d729cc7a60bd25ccfb787607ab4cf8a))
* **game-server:** connect every service and Asynq to Redis as its own ACL user ([#792](https://github.com/BMogetta/recess/issues/792)) ([eefaa2e](https://github.com/BMogetta/recess/commit/eefaa2eaa571bd7a5bf7cedb273cce43c4e726b0))
* rate-limit every player write endpoint per caller ([#688](https://github.com/BMogetta/recess/issues/688)) ([8b1d092](https://github.com/BMogetta/recess/commit/8b1d0928d09c10df11d0ea38eeaf3ed6f07f9a97))


### Refactors

* run Go services on distroless images ([#614](https://github.com/BMogetta/recess/issues/614)) ([8754d0f](https://github.com/BMogetta/recess/commit/8754d0f5ea16e3c6fad1ce87101cabe2ba0da9a2))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.5.0-alpha.1...notification-service-v0.6.0-alpha.1) (2026-12-30)


### Features

* add a dependency-aware /readyz to every Go service ([#543](https://github.com/BMogetta/recess/issues/543)) ([4f3b90e](https://github.com/BMogetta/recess/commit/4f3b90e7b142504392587c40479f2cb68ad597c8))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **auth-service:** sign access tokens with Ed25519 and derive auth-only keys from one seed ([#394](https://github.com/BMogetta/recess/issues/394)) ([bcae661](https://github.com/BMogetta/recess/commit/bcae66172ae7cdc075596a93441acf221ed49861))

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.4.3-alpha.1...notification-service-v0.5.0-alpha.1) (2026-12-30)


### Features

* propagate traces across async hops, correlate logs and add queue metrics ([#351](https://github.com/BMogetta/recess/issues/351)) ([4355944](https://github.com/BMogetta/recess/commit/4355944f7316b2f9e02e552b29c3e2ebe1dedb7f))

## [0.4.3-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.4.2-alpha.1...notification-service-v0.4.3-alpha.1) (2026-12-30)


### Bug Fixes

* harden notifications, achievements, bans and blocks ([#334](https://github.com/BMogetta/recess/issues/334)) ([0872dd7](https://github.com/BMogetta/recess/commit/0872dd7714f4430bc2a34025e91d4deabdfcec83))
* refresh base images and Go dependencies so releases ship again ([#329](https://github.com/BMogetta/recess/issues/329)) ([3fa481a](https://github.com/BMogetta/recess/commit/3fa481a06ebe4ef46ef3766f7dbe7df01534c800))

## [0.4.2-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.4.1-alpha.1...notification-service-v0.4.2-alpha.1) (2026-07-24)


### Bug Fixes

* unblock CI govulncheck across all Go modules ([#222](https://github.com/BMogetta/recess/issues/222)) ([5acf403](https://github.com/BMogetta/recess/commit/5acf403b19862a920ab8959bf318f644c2f374bf))

## [0.4.1-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.4.0-alpha.1...notification-service-v0.4.1-alpha.1) (2026-05-16)


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.3.0-alpha.1...notification-service-v0.4.0-alpha.1) (2026-05-16)


### Features

* **asynq:** migrate notification channels to Asynq (P3.6 Phase 3b) ([#131](https://github.com/BMogetta/recess/issues/131)) ([7430c8a](https://github.com/BMogetta/recess/commit/7430c8a0a0343a985c282ee0b4b5a2b3f7965e06))
* **db:** golang-migrate Job + dev/prod seed split ([#101](https://github.com/BMogetta/recess/issues/101)) ([4551387](https://github.com/BMogetta/recess/commit/4551387cd6f2cc9353d968f4cc1a1b7951e1e88b))
* **streams:** migrate player.banned to Streams (P3.6 Phase 2) ([#127](https://github.com/BMogetta/recess/issues/127)) ([71a5598](https://github.com/BMogetta/recess/commit/71a5598639432e01b6b5ab00b9175be282e22a3d))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-v0.2.0-alpha.1...notification-service-v0.3.0-alpha.1) (2026-04-25)


### Features

* **observability:** expose /metrics on auth, user, chat, rating, notification   services ([#83](https://github.com/BMogetta/recess/issues/83)) ([9b2c805](https://github.com/BMogetta/recess/commit/9b2c8054b5a4505fec57f70f0be3cd127b3b4bd6))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/notification-service-vv0.1.0-alpha.1...notification-service-vv0.2.0-alpha.1) (2026-04-20)


### Features

* **achievements:** add achievement system with tracking and UI ([679e8cf](https://github.com/BMogetta/recess/commit/679e8cf57dd693ffe438688bc99ae024c3ff8b2b))
* add MaxBytesReader body size limit middleware ([f577e0e](https://github.com/BMogetta/recess/commit/f577e0e368ff843527868fb133adb8b86f2dae82))
* add test coverage, routing validation, and bug fixes ([8f92532](https://github.com/BMogetta/recess/commit/8f925329d876d632d2b95f39374df5ce3c28a7e8))
* distributed turn timers, test coverage, and tech debt cleanup ([a8e2066](https://github.com/BMogetta/recess/commit/a8e2066f699f160ec87c350a6e8a65e6e1ed1034))
* friends system, DM inbox, and global presence ([537d358](https://github.com/BMogetta/recess/commit/537d358d1985404382e4cef56ea50b9e633f4a31))
* **k8s:** phase 5.5 rollout of 7 Go services + Trivy fix ([06ea854](https://github.com/BMogetta/recess/commit/06ea854012a04acc13800b7c31027fee24ad37f3))
* **pagination:** add limit/offset to rooms, notifications, and messages ([ae13032](https://github.com/BMogetta/recess/commit/ae13032b3b5b4070562cc2be31cb2abf2550ae14))
* **services:** init unleash client + wrap maintenance middleware (3.1+3.2) ([d696044](https://github.com/BMogetta/recess/commit/d69604400992369db085d4775466f79ca1283265))
* ws-gateway tests, shadow key pattern, and infra cleanup ([f7d0b6e](https://github.com/BMogetta/recess/commit/f7d0b6ef58d2a27ff56812ed4b00f1f618e257bc))


### Bug Fixes

* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* **game-server:** use isBot() store fallback in ready and rematch flows ([33f037a](https://github.com/BMogetta/recess/commit/33f037a6dbd64260ff764524e580c03c05ee5815))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* notification accept creates friendship + panel auto-clear bug ([feda800](https://github.com/BMogetta/recess/commit/feda800ac7f203bfeb3eef82a045d1b2090405de))
* **notifications:** collapse takeAction expiry+claim into a single UPDATE ([31b37da](https://github.com/BMogetta/recess/commit/31b37da67791d835409b5631554e362f460164ff))
* **notifications:** dedupe consumer events via source_event_id ([77af7d1](https://github.com/BMogetta/recess/commit/77af7d179d9c1bc65fdd0788ccc541b40650d866))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* return empty array instead of null for empty notification list ([9eb7598](https://github.com/BMogetta/recess/commit/9eb7598b29f0145bef031bca3278b5349975d4ea))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))


### Refactors

* move Grafana from path prefix to subdomain, remove login ([ee5d652](https://github.com/BMogetta/recess/commit/ee5d652cd71b158052f82cda9692ff1d18f3d4a5))
* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))
