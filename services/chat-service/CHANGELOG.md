# Changelog

## [0.7.2-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.7.1-alpha.1...chat-service-v0.7.2-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** send request logs to Loki and add make mcp-setup ([#1029](https://github.com/BMogetta/recess/issues/1029)) ([572fd2b](https://github.com/BMogetta/recess/commit/572fd2b9cfadfcde18b2ebd8275d34ebdfd5bb5e))

## [0.7.1-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.7.0-alpha.1...chat-service-v0.7.1-alpha.1) (2027-01-01)


### Bug Fixes

* bound and validate chat, settings and report input ([#1016](https://github.com/BMogetta/recess/issues/1016)) ([74e53b4](https://github.com/BMogetta/recess/commit/74e53b4d0e2bc9f6b4046d944806158ab12631db))
* **game-server:** return only what the caller may see and bound room and move input ([#1003](https://github.com/BMogetta/recess/issues/1003)) ([3d77f20](https://github.com/BMogetta/recess/commit/3d77f20416014db2daadaf4eebe494d3a32be82c))
* **shared:** check request origin, gate test mode by ENV and refuse NUL text ([#1004](https://github.com/BMogetta/recess/issues/1004)) ([0a0ade4](https://github.com/BMogetta/recess/commit/0a0ade4766814de3f6ca3da2f053a725dbfe6ab2))
* **shared:** stop gRPC clients waiting on the DNS TXT lookup ([#1019](https://github.com/BMogetta/recess/issues/1019)) ([a91ec67](https://github.com/BMogetta/recess/commit/a91ec670792bc32f5d96a5ad76f995e49f7fa5cc))

## [0.7.0-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.6.0-alpha.1...chat-service-v0.7.0-alpha.1) (2027-01-01)


### Features

* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))
* **telemetry:** export each service's readiness as a metric ([#985](https://github.com/BMogetta/recess/issues/985)) ([9ec18f5](https://github.com/BMogetta/recess/commit/9ec18f5bc25b62c7e541959c75c7f027c9294a4c))


### Refactors

* **shared:** share event, channel and task names between services ([#957](https://github.com/BMogetta/recess/issues/957)) ([df2f8e6](https://github.com/BMogetta/recess/commit/df2f8e67a6c5795fbe1b3e25c6f1e5882e1ac61b))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.5.0-alpha.1...chat-service-v0.6.0-alpha.1) (2026-12-31)


### Features

* **chat-service:** add GIF search in chat through GIPHY ([#749](https://github.com/BMogetta/recess/issues/749)) ([bcd4580](https://github.com/BMogetta/recess/commit/bcd4580457de8e5dab70a09d3d4ee6070866d2f0))
* **chat-service:** load earlier direct messages and clear unread past the newest page ([#758](https://github.com/BMogetta/recess/issues/758)) ([a4c6cad](https://github.com/BMogetta/recess/commit/a4c6cad6e60b7db67bb645055628c5124f2cd54f))
* **game-server:** accept Idempotency-Key on room, move, friend request and DM writes ([#690](https://github.com/BMogetta/recess/issues/690)) ([67e6172](https://github.com/BMogetta/recess/commit/67e6172a7b7aaf2d1f25b0d329da449d777c3e18))
* serve pprof on an internal port in every service ([#711](https://github.com/BMogetta/recess/issues/711)) ([7900783](https://github.com/BMogetta/recess/commit/790078322182f8bfeac9f41ec1c70b218fc6cf25))
* **shared:** give each service its own Postgres role with least-privilege grants ([#790](https://github.com/BMogetta/recess/issues/790)) ([5890b31](https://github.com/BMogetta/recess/commit/5890b3137477d0103f2d24c698c1b8580c04d0dd))
* **shared:** reload database credentials without restarting services ([#801](https://github.com/BMogetta/recess/issues/801)) ([2f19cd9](https://github.com/BMogetta/recess/commit/2f19cd9a9900e9a32934b9a4e6c166a89159ef9b))
* **user-service:** audit every admin action with actor, target and reason ([#689](https://github.com/BMogetta/recess/issues/689)) ([74551cf](https://github.com/BMogetta/recess/commit/74551cfb148ceacc57cda52206aa662173b3149b))


### Bug Fixes

* **auth-service:** validate the bot-login body and check every body route ([#606](https://github.com/BMogetta/recess/issues/606)) ([2daac91](https://github.com/BMogetta/recess/commit/2daac91e52ed7622a7391f15e324573d2326cf39))
* **chat-service:** load the newest chat messages first ([#744](https://github.com/BMogetta/recess/issues/744)) ([aacdf35](https://github.com/BMogetta/recess/commit/aacdf35ae8e68a609ed17ea3c2d69d75ce1bc4e6))
* **deps:** upgrade Go to 1.27 across all modules ([#743](https://github.com/BMogetta/recess/issues/743)) ([02963d8](https://github.com/BMogetta/recess/commit/02963d8d0d729cc7a60bd25ccfb787607ab4cf8a))
* **game-server:** connect every service and Asynq to Redis as its own ACL user ([#792](https://github.com/BMogetta/recess/issues/792)) ([eefaa2e](https://github.com/BMogetta/recess/commit/eefaa2eaa571bd7a5bf7cedb273cce43c4e726b0))
* rate-limit every player write endpoint per caller ([#688](https://github.com/BMogetta/recess/issues/688)) ([8b1d092](https://github.com/BMogetta/recess/commit/8b1d0928d09c10df11d0ea38eeaf3ed6f07f9a97))


### Refactors

* run Go services on distroless images ([#614](https://github.com/BMogetta/recess/issues/614)) ([8754d0f](https://github.com/BMogetta/recess/commit/8754d0f5ea16e3c6fad1ce87101cabe2ba0da9a2))

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.4.0-alpha.1...chat-service-v0.5.0-alpha.1) (2026-12-30)


### Features

* add a dependency-aware /readyz to every Go service ([#543](https://github.com/BMogetta/recess/issues/543)) ([4f3b90e](https://github.com/BMogetta/recess/commit/4f3b90e7b142504392587c40479f2cb68ad597c8))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **auth-service:** sign access tokens with Ed25519 and derive auth-only keys from one seed ([#394](https://github.com/BMogetta/recess/issues/394)) ([bcae661](https://github.com/BMogetta/recess/commit/bcae66172ae7cdc075596a93441acf221ed49861))
* **user-service:** presence privacy, audited admin aborts, unified audit trail and per-admin rate limits ([#392](https://github.com/BMogetta/recess/issues/392)) ([026d377](https://github.com/BMogetta/recess/commit/026d3775503756c9ae9d2bc1a5b982575e4006bc))
* **user-service:** refund admin rate limits only before side effects and fold DM-read audits ([#393](https://github.com/BMogetta/recess/issues/393)) ([0ba45d2](https://github.com/BMogetta/recess/commit/0ba45d2993cb68dc43c18eb6567ff6e03ace4a22))
* **user-service:** ship avatars inside player lists, generate defaults on read ([#526](https://github.com/BMogetta/recess/issues/526)) ([b39ae2c](https://github.com/BMogetta/recess/commit/b39ae2c496820700b53f2fcad0eeff5b8c1914c6))


### Bug Fixes

* **user-service:** harden admin routes, role checks and moderation side effects ([#382](https://github.com/BMogetta/recess/issues/382)) ([41d416b](https://github.com/BMogetta/recess/commit/41d416b72ce59ece5ffde7f9c9aa30ef2ce17efc))


### Refactors

* **chat-service:** ask user-service whether a DM may be sent ([#523](https://github.com/BMogetta/recess/issues/523)) ([a6b8d31](https://github.com/BMogetta/recess/commit/a6b8d31ed63f3ddf43340523a1f768e4f4f15cb0)), refs [#507](https://github.com/BMogetta/recess/issues/507)

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.3.3-alpha.1...chat-service-v0.4.0-alpha.1) (2026-12-30)


### Features

* propagate traces across async hops, correlate logs and add queue metrics ([#351](https://github.com/BMogetta/recess/issues/351)) ([4355944](https://github.com/BMogetta/recess/commit/4355944f7316b2f9e02e552b29c3e2ebe1dedb7f))


### Bug Fixes

* presence, queue, chat, achievements, friends and game-server races ([#352](https://github.com/BMogetta/recess/issues/352)) ([8a8cd62](https://github.com/BMogetta/recess/commit/8a8cd62c64d3bf5e5cb50f35163dd3164bc2d36f))

## [0.3.3-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.3.2-alpha.1...chat-service-v0.3.3-alpha.1) (2026-12-30)


### Bug Fixes

* harden notifications, achievements, bans and blocks ([#334](https://github.com/BMogetta/recess/issues/334)) ([0872dd7](https://github.com/BMogetta/recess/commit/0872dd7714f4430bc2a34025e91d4deabdfcec83))
* refresh base images and Go dependencies so releases ship again ([#329](https://github.com/BMogetta/recess/issues/329)) ([3fa481a](https://github.com/BMogetta/recess/commit/3fa481a06ebe4ef46ef3766f7dbe7df01534c800))

## [0.3.2-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.3.1-alpha.1...chat-service-v0.3.2-alpha.1) (2026-07-24)


### Bug Fixes

* unblock CI govulncheck across all Go modules ([#222](https://github.com/BMogetta/recess/issues/222)) ([5acf403](https://github.com/BMogetta/recess/commit/5acf403b19862a920ab8959bf318f644c2f374bf))

## [0.3.1-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.3.0-alpha.1...chat-service-v0.3.1-alpha.1) (2026-05-16)


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-v0.2.0-alpha.1...chat-service-v0.3.0-alpha.1) (2026-04-25)


### Features

* **observability:** expose /metrics on auth, user, chat, rating, notification   services ([#83](https://github.com/BMogetta/recess/issues/83)) ([9b2c805](https://github.com/BMogetta/recess/commit/9b2c8054b5a4505fec57f70f0be3cd127b3b4bd6))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/chat-service-vv0.1.0-alpha.1...chat-service-vv0.2.0-alpha.1) (2026-04-20)


### Features

* add JSON Schema coverage for chat-service ([f863af6](https://github.com/BMogetta/recess/commit/f863af670b938ba6833813321168c941e8faf037))
* add MaxBytesReader body size limit middleware ([f577e0e](https://github.com/BMogetta/recess/commit/f577e0e368ff843527868fb133adb8b86f2dae82))
* **backend:** add lobby duplicate prevention + paginate DM history and admin players ([4d73800](https://github.com/BMogetta/recess/commit/4d73800139562cbf8828c0413984f47fa30f54d8))
* distributed turn timers, test coverage, and tech debt cleanup ([a8e2066](https://github.com/BMogetta/recess/commit/a8e2066f699f160ec87c350a6e8a65e6e1ed1034))
* enable friends-only DMs setting ([09d09d7](https://github.com/BMogetta/recess/commit/09d09d7793f72872d7bebc7a42be384f3e203ed8))
* **flags:** gate per-service flows with feature flags (3.3) ([9430375](https://github.com/BMogetta/recess/commit/94303757b76c2ced7b76326a4275da5df131eb06))
* friends system, DM inbox, and global presence ([537d358](https://github.com/BMogetta/recess/commit/537d358d1985404382e4cef56ea50b9e633f4a31))
* **k8s:** phase 5.5 rollout of 7 Go services + Trivy fix ([06ea854](https://github.com/BMogetta/recess/commit/06ea854012a04acc13800b7c31027fee24ad37f3))
* **pagination:** add limit/offset to rooms, notifications, and messages ([ae13032](https://github.com/BMogetta/recess/commit/ae13032b3b5b4070562cc2be31cb2abf2550ae14))
* **services:** init unleash client + wrap maintenance middleware (3.1+3.2) ([d696044](https://github.com/BMogetta/recess/commit/d69604400992369db085d4775466f79ca1283265))


### Bug Fixes

* add ownership and participant checks to chat-service and user-service endpoints ([b7b7879](https://github.com/BMogetta/recess/commit/b7b78793b16ef9ea7647769fed6fa759df6e7c63))
* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* **chat:** route dm_read notifications to the sender, not the reader ([1b31608](https://github.com/BMogetta/recess/commit/1b316085368031500fde5ac779d87cb00293e19f))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))


### Refactors

* move Grafana from path prefix to subdomain, remove login ([ee5d652](https://github.com/BMogetta/recess/commit/ee5d652cd71b158052f82cda9692ff1d18f3d4a5))
* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))
