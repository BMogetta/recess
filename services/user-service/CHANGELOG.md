# Changelog

## [0.10.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.9.1-alpha.1...user-service-v0.10.0-alpha.1) (2027-01-01)


### Features

* **frontend:** add per-game settings with one-click play in Root Access, run the routing check in CI and tidy response headers ([#1041](https://github.com/BMogetta/recess/issues/1041)) ([c4b7fcb](https://github.com/BMogetta/recess/commit/c4b7fcb80eb4032d0edfacdb8865d985585ad860))


### Bug Fixes

* **shared:** send request logs to Loki and add make mcp-setup ([#1029](https://github.com/BMogetta/recess/issues/1029)) ([572fd2b](https://github.com/BMogetta/recess/commit/572fd2b9cfadfcde18b2ebd8275d34ebdfd5bb5e))

## [0.9.1-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.9.0-alpha.1...user-service-v0.9.1-alpha.1) (2027-01-01)


### Bug Fixes

* bound and validate chat, settings and report input ([#1016](https://github.com/BMogetta/recess/issues/1016)) ([74e53b4](https://github.com/BMogetta/recess/commit/74e53b4d0e2bc9f6b4046d944806158ab12631db))
* **shared:** check request origin, gate test mode by ENV and refuse NUL text ([#1004](https://github.com/BMogetta/recess/issues/1004)) ([0a0ade4](https://github.com/BMogetta/recess/commit/0a0ade4766814de3f6ca3da2f053a725dbfe6ab2))
* **shared:** stop gRPC clients waiting on the DNS TXT lookup ([#1019](https://github.com/BMogetta/recess/issues/1019)) ([a91ec67](https://github.com/BMogetta/recess/commit/a91ec670792bc32f5d96a5ad76f995e49f7fa5cc))

## [0.9.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.8.2-alpha.1...user-service-v0.9.0-alpha.1) (2027-01-01)


### Features

* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))
* **telemetry:** export each service's readiness as a metric ([#985](https://github.com/BMogetta/recess/issues/985)) ([9ec18f5](https://github.com/BMogetta/recess/commit/9ec18f5bc25b62c7e541959c75c7f027c9294a4c))


### Refactors

* **shared:** share event, channel and task names between services ([#957](https://github.com/BMogetta/recess/issues/957)) ([df2f8e6](https://github.com/BMogetta/recess/commit/df2f8e67a6c5795fbe1b3e25c6f1e5882e1ac61b))

## [0.8.2-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.8.1-alpha.1...user-service-v0.8.2-alpha.1) (2027-01-01)


### Bug Fixes

* **user-service:** end a player's sessions when their invite is removed ([#927](https://github.com/BMogetta/recess/issues/927)) ([c652fff](https://github.com/BMogetta/recess/commit/c652fff5c3e0b00aa64a5cabeed65d4f35cfad52))

## [0.8.1-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.8.0-alpha.1...user-service-v0.8.1-alpha.1) (2027-01-01)


### Bug Fixes

* **notification-service:** decline the friend request from its notification ([#908](https://github.com/BMogetta/recess/issues/908)) ([ce0bd5a](https://github.com/BMogetta/recess/commit/ce0bd5a65d1202d9c3a4a90c994f13fa5fe76c08))
* **user-service:** accept emoji sequences and joiners in profile text ([#913](https://github.com/BMogetta/recess/issues/913)) ([ba5143d](https://github.com/BMogetta/recess/commit/ba5143d9930750f2ce4eb8b3bd855a8e803b3530))
* **user-service:** answer 404 for the profile of an unknown player ([#910](https://github.com/BMogetta/recess/issues/910)) ([123430a](https://github.com/BMogetta/recess/commit/123430a76404a1d7f4375cc8539d25ba8a227a4a))
* **user-service:** match allow-listed emails case-insensitively ([#925](https://github.com/BMogetta/recess/issues/925)) ([5861d6d](https://github.com/BMogetta/recess/commit/5861d6d8539c716907d8f0877bfa062614f2aeab))
* **user-service:** release every service that reads a changed shared schema ([#885](https://github.com/BMogetta/recess/issues/885)) ([288105d](https://github.com/BMogetta/recess/commit/288105d44b15731879d1544c3ab733c4b5fcc5df))

## [0.8.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.7.0-alpha.1...user-service-v0.8.0-alpha.1) (2026-12-31)


### Features

* **frontend:** add an optional tilted table perspective ([#729](https://github.com/BMogetta/recess/issues/729)) ([e61c234](https://github.com/BMogetta/recess/commit/e61c2341d0e643916f0d04e8591486472940acaa))
* **frontend:** add background music with a lobby music setting ([#836](https://github.com/BMogetta/recess/issues/836)) ([b58d525](https://github.com/BMogetta/recess/commit/b58d525d6aa7da25ecdb5ae4d4739bcd274ca1a1))
* **frontend:** add per-game table materials with a table style preference ([#703](https://github.com/BMogetta/recess/issues/703)) ([b8c4033](https://github.com/BMogetta/recess/commit/b8c4033936c86579246f7b365d5c18dff9f5703e))
* **frontend:** add rebindable keyboard shortcuts with a settings section ([#694](https://github.com/BMogetta/recess/issues/694)) ([801258e](https://github.com/BMogetta/recess/commit/801258e9b434c417bcaf48a9a93e0b0fd6bb9d5e))
* **frontend:** add Retro and Nature lobby music profiles ([#849](https://github.com/BMogetta/recess/issues/849)) ([0bbea76](https://github.com/BMogetta/recess/commit/0bbea76e22a95bf3e834c293f90f1d386b94d966))
* **frontend:** give every game a complete sound event map ([#702](https://github.com/BMogetta/recess/issues/702)) ([e24910a](https://github.com/BMogetta/recess/commit/e24910addf77fe3c236d1f939e34e0880c761583))
* **frontend:** let players choose a mouse cursor style ([#798](https://github.com/BMogetta/recess/issues/798)) ([bde0831](https://github.com/BMogetta/recess/commit/bde083141aca1abde31994d7111004b7c611ceaf))
* **frontend:** let players see their hand cards larger ([#674](https://github.com/BMogetta/recess/issues/674)) ([ab3aa0d](https://github.com/BMogetta/recess/commit/ab3aa0d9e1143cd90ea39cc8e20565e4f3984bc2))
* **frontend:** let players sort and reorder their hand ([#701](https://github.com/BMogetta/recess/issues/701)) ([b4126cc](https://github.com/BMogetta/recess/commit/b4126cc9915f7e46e523c55f51b38cbdabcae741))
* **frontend:** let players watch their friends' games ([#715](https://github.com/BMogetta/recess/issues/715)) ([8e9dc7c](https://github.com/BMogetta/recess/commit/8e9dc7cf0ae4544eab958b188bde7b23561baa8d))
* **frontend:** ship the chosen UI sounds for every profile ([#805](https://github.com/BMogetta/recess/issues/805)) ([495c6e2](https://github.com/BMogetta/recess/commit/495c6e2b4710ae34abe5a8357bad20d2c02cb458))
* **game-server:** accept Idempotency-Key on room, move, friend request and DM writes ([#690](https://github.com/BMogetta/recess/issues/690)) ([67e6172](https://github.com/BMogetta/recess/commit/67e6172a7b7aaf2d1f25b0d329da449d777c3e18))
* **game-server:** support solo sessions in the game engine and lobby ([#799](https://github.com/BMogetta/recess/issues/799)) ([5b4a2ec](https://github.com/BMogetta/recess/commit/5b4a2ecee080e7ce4e1c8f6f7a4592067468723f))
* serve pprof on an internal port in every service ([#711](https://github.com/BMogetta/recess/issues/711)) ([7900783](https://github.com/BMogetta/recess/commit/790078322182f8bfeac9f41ec1c70b218fc6cf25))
* **shared:** give each service its own Postgres role with least-privilege grants ([#790](https://github.com/BMogetta/recess/issues/790)) ([5890b31](https://github.com/BMogetta/recess/commit/5890b3137477d0103f2d24c698c1b8580c04d0dd))
* **shared:** reload database credentials without restarting services ([#801](https://github.com/BMogetta/recess/issues/801)) ([2f19cd9](https://github.com/BMogetta/recess/commit/2f19cd9a9900e9a32934b9a4e6c166a89159ef9b))
* **user-service:** add admin tools to inspect, replay and discard dead letters ([#698](https://github.com/BMogetta/recess/issues/698)) ([277e414](https://github.com/BMogetta/recess/commit/277e41439f2870cb5ef8bdd80ef45fd08561d5f9))
* **user-service:** audit every admin action with actor, target and reason ([#689](https://github.com/BMogetta/recess/issues/689)) ([74551cf](https://github.com/BMogetta/recess/commit/74551cfb148ceacc57cda52206aa662173b3149b))
* **user-service:** list the caller's blocked players ([#621](https://github.com/BMogetta/recess/issues/621)) ([67a2294](https://github.com/BMogetta/recess/commit/67a2294e7dcae79bd81ea8e6e884fb8fff80ce6f))
* **user-service:** store in-app feedback and list it for admins ([#657](https://github.com/BMogetta/recess/issues/657)) ([80a5d32](https://github.com/BMogetta/recess/commit/80a5d328c2aa33a8ce18b06811a5ae7fee38b04b))


### Bug Fixes

* **auth-service:** validate the bot-login body and check every body route ([#606](https://github.com/BMogetta/recess/issues/606)) ([2daac91](https://github.com/BMogetta/recess/commit/2daac91e52ed7622a7391f15e324573d2326cf39))
* **deps:** upgrade Go to 1.27 across all modules ([#743](https://github.com/BMogetta/recess/issues/743)) ([02963d8](https://github.com/BMogetta/recess/commit/02963d8d0d729cc7a60bd25ccfb787607ab4cf8a))
* **game-server:** connect every service and Asynq to Redis as its own ACL user ([#792](https://github.com/BMogetta/recess/issues/792)) ([eefaa2e](https://github.com/BMogetta/recess/commit/eefaa2eaa571bd7a5bf7cedb273cce43c4e726b0))
* **game-server:** escape untrusted values before they reach log lines ([#807](https://github.com/BMogetta/recess/issues/807)) ([5bc87c6](https://github.com/BMogetta/recess/commit/5bc87c6f5822ebc7e0acd5ea185340c2e7929122))
* rate-limit every player write endpoint per caller ([#688](https://github.com/BMogetta/recess/issues/688)) ([8b1d092](https://github.com/BMogetta/recess/commit/8b1d0928d09c10df11d0ea38eeaf3ed6f07f9a97))
* **user-service:** clear the friendship in both directions when blocking ([#683](https://github.com/BMogetta/recess/issues/683)) ([ac7939b](https://github.com/BMogetta/recess/commit/ac7939bdbda4921cfc0baf555bc00ade46f95c0f))
* **user-service:** return an empty array for players without achievements ([#636](https://github.com/BMogetta/recess/issues/636)) ([1517889](https://github.com/BMogetta/recess/commit/1517889f77ea888e2f314591aa8fc42ced22d0ea))
* **user-service:** serve achievement definitions without auth ([#598](https://github.com/BMogetta/recess/issues/598)) ([a93d359](https://github.com/BMogetta/recess/commit/a93d35963873d93b37b6f0100eb92684229981ba))


### Refactors

* run Go services on distroless images ([#614](https://github.com/BMogetta/recess/issues/614)) ([8754d0f](https://github.com/BMogetta/recess/commit/8754d0f5ea16e3c6fad1ce87101cabe2ba0da9a2))

## [0.7.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.6.0-alpha.1...user-service-v0.7.0-alpha.1) (2026-12-30)


### Features

* **frontend:** add an emoji picker with a skin-tone preference to chat ([#563](https://github.com/BMogetta/recess/issues/563)) ([d4cdb8a](https://github.com/BMogetta/recess/commit/d4cdb8a3090954739ff2c30c2006d2b566301570))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.5.0-alpha.1...user-service-v0.6.0-alpha.1) (2026-12-30)


### Features

* add a dependency-aware /readyz to every Go service ([#543](https://github.com/BMogetta/recess/issues/543)) ([4f3b90e](https://github.com/BMogetta/recess/commit/4f3b90e7b142504392587c40479f2cb68ad597c8))
* add appearance, accessibility and notification preferences ([#506](https://github.com/BMogetta/recess/issues/506)) ([d493677](https://github.com/BMogetta/recess/commit/d4936774281a34fd3f18a431de90f7791532fa53))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **auth-service:** sign access tokens with Ed25519 and derive auth-only keys from one seed ([#394](https://github.com/BMogetta/recess/issues/394)) ([bcae661](https://github.com/BMogetta/recess/commit/bcae66172ae7cdc075596a93441acf221ed49861))
* **frontend:** let players show the friends entry in the header ([#561](https://github.com/BMogetta/recess/issues/561)) ([578b0de](https://github.com/BMogetta/recess/commit/578b0de7cad860cf732988467b36023b8f4ee54e))
* **user-service:** add avatar builder and profile identity fields ([#508](https://github.com/BMogetta/recess/issues/508)) ([4619e88](https://github.com/BMogetta/recess/commit/4619e88a57ce0b515da5e78f1869d0c62c4e00bc))
* **user-service:** presence privacy, audited admin aborts, unified audit trail and per-admin rate limits ([#392](https://github.com/BMogetta/recess/issues/392)) ([026d377](https://github.com/BMogetta/recess/commit/026d3775503756c9ae9d2bc1a5b982575e4006bc))
* **user-service:** refund admin rate limits only before side effects and fold DM-read audits ([#393](https://github.com/BMogetta/recess/issues/393)) ([0ba45d2](https://github.com/BMogetta/recess/commit/0ba45d2993cb68dc43c18eb6567ff6e03ace4a22))
* **user-service:** ship avatars inside player lists, generate defaults on read ([#526](https://github.com/BMogetta/recess/issues/526)) ([b39ae2c](https://github.com/BMogetta/recess/commit/b39ae2c496820700b53f2fcad0eeff5b8c1914c6))


### Bug Fixes

* **user-service:** harden admin routes, role checks and moderation side effects ([#382](https://github.com/BMogetta/recess/issues/382)) ([41d416b](https://github.com/BMogetta/recess/commit/41d416b72ce59ece5ffde7f9c9aa30ef2ce17efc))


### Refactors

* **chat-service:** ask user-service whether a DM may be sent ([#523](https://github.com/BMogetta/recess/issues/523)) ([a6b8d31](https://github.com/BMogetta/recess/commit/a6b8d31ed63f3ddf43340523a1f768e4f4f15cb0)), refs [#507](https://github.com/BMogetta/recess/issues/507)

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.4.3-alpha.1...user-service-v0.5.0-alpha.1) (2026-12-30)


### Features

* propagate traces across async hops, correlate logs and add queue metrics ([#351](https://github.com/BMogetta/recess/issues/351)) ([4355944](https://github.com/BMogetta/recess/commit/4355944f7316b2f9e02e552b29c3e2ebe1dedb7f))


### Bug Fixes

* presence, queue, chat, achievements, friends and game-server races ([#352](https://github.com/BMogetta/recess/issues/352)) ([8a8cd62](https://github.com/BMogetta/recess/commit/8a8cd62c64d3bf5e5cb50f35163dd3164bc2d36f))

## [0.4.3-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.4.2-alpha.1...user-service-v0.4.3-alpha.1) (2026-12-30)


### Bug Fixes

* **game-server:** re-arm turn timers, finish sessions once, add an event outbox ([#333](https://github.com/BMogetta/recess/issues/333)) ([2a3534c](https://github.com/BMogetta/recess/commit/2a3534c6f4427db6fc9461affe2eec9430375bbd))
* harden notifications, achievements, bans and blocks ([#334](https://github.com/BMogetta/recess/issues/334)) ([0872dd7](https://github.com/BMogetta/recess/commit/0872dd7714f4430bc2a34025e91d4deabdfcec83))
* refresh base images and Go dependencies so releases ship again ([#329](https://github.com/BMogetta/recess/issues/329)) ([3fa481a](https://github.com/BMogetta/recess/commit/3fa481a06ebe4ef46ef3766f7dbe7df01534c800))

## [0.4.2-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.4.1-alpha.1...user-service-v0.4.2-alpha.1) (2026-07-24)


### Bug Fixes

* unblock CI govulncheck across all Go modules ([#222](https://github.com/BMogetta/recess/issues/222)) ([5acf403](https://github.com/BMogetta/recess/commit/5acf403b19862a920ab8959bf318f644c2f374bf))

## [0.4.1-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.4.0-alpha.1...user-service-v0.4.1-alpha.1) (2026-05-16)


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.3.0-alpha.1...user-service-v0.4.0-alpha.1) (2026-05-16)


### Features

* **asynq:** migrate notification channels to Asynq (P3.6 Phase 3b) ([#131](https://github.com/BMogetta/recess/issues/131)) ([7430c8a](https://github.com/BMogetta/recess/commit/7430c8a0a0343a985c282ee0b4b5a2b3f7965e06))
* **streams:** migrate game.session.finished to Streams (P3.6 Phase 1) ([#125](https://github.com/BMogetta/recess/issues/125)) ([6900806](https://github.com/BMogetta/recess/commit/69008068252adc646a474be33b8d25fcb048d893))
* **streams:** migrate player.banned to Streams (P3.6 Phase 2) ([#127](https://github.com/BMogetta/recess/issues/127)) ([71a5598](https://github.com/BMogetta/recess/commit/71a5598639432e01b6b5ab00b9175be282e22a3d))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-v0.2.0-alpha.1...user-service-v0.3.0-alpha.1) (2026-04-26)


### Features

* **observability:** expose /metrics on auth, user, chat, rating, notification   services ([#83](https://github.com/BMogetta/recess/issues/83)) ([9b2c805](https://github.com/BMogetta/recess/commit/9b2c8054b5a4505fec57f70f0be3cd127b3b4bd6))


### Bug Fixes

* **user-service:** bump pgx v5.9.1 to v5.9.2 (CVE GHSA-j88v-2chj-qfwx) ([680d210](https://github.com/BMogetta/recess/commit/680d2104c4f2669ece6eeec3c95ac96824801f66))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/user-service-vv0.1.0-alpha.1...user-service-vv0.2.0-alpha.1) (2026-04-20)


### Features

* **achievements:** add achievement system with tracking and UI ([679e8cf](https://github.com/BMogetta/recess/commit/679e8cf57dd693ffe438688bc99ae024c3ff8b2b))
* **achievements:** expose definitions API, drop frontend duplicate ([2c6f7b0](https://github.com/BMogetta/recess/commit/2c6f7b02c764d67835e2c2988ec22665d9529622))
* add admin audit logs backend ([57f7c47](https://github.com/BMogetta/recess/commit/57f7c476fb6fd07ea20577007364f09601a5cd99))
* add admin broadcast message endpoint ([6cf489b](https://github.com/BMogetta/recess/commit/6cf489b4543dcf942ca17d3b2a1a5219b424d326))
* add friend by username search in FriendsPanel ([08f23cf](https://github.com/BMogetta/recess/commit/08f23cf52fcaaf95a21d3ff18e226b9b15347e63))
* add JSON Schema coverage for user-service ([0c8c8cb](https://github.com/BMogetta/recess/commit/0c8c8cbf4514a291cc556f47166e803b121e7e0b))
* add MaxBytesReader body size limit middleware ([f577e0e](https://github.com/BMogetta/recess/commit/f577e0e368ff843527868fb133adb8b86f2dae82))
* add test coverage, routing validation, and bug fixes ([8f92532](https://github.com/BMogetta/recess/commit/8f925329d876d632d2b95f39374df5ce3c28a7e8))
* **backend:** add lobby duplicate prevention + paginate DM history and admin players ([4d73800](https://github.com/BMogetta/recess/commit/4d73800139562cbf8828c0413984f47fa30f54d8))
* **bots:** add players.bot_profile + surface difficulty in UI badge ([64cf7d1](https://github.com/BMogetta/recess/commit/64cf7d1468e603f3a1ce16571df621220d83c931))
* **flags:** gate per-service flows with feature flags (3.3) ([9430375](https://github.com/BMogetta/recess/commit/94303757b76c2ced7b76326a4275da5df131eb06))
* friends system, DM inbox, and global presence ([537d358](https://github.com/BMogetta/recess/commit/537d358d1985404382e4cef56ea50b9e633f4a31))
* **frontend:** broadcast banner stack + fix moderation tab null.filter ([a005db3](https://github.com/BMogetta/recess/commit/a005db3e02c9d929176725aabb2cef6a307fe508))
* **pagination:** add limit/offset to rooms, notifications, and messages ([ae13032](https://github.com/BMogetta/recess/commit/ae13032b3b5b4070562cc2be31cb2abf2550ae14))
* **profile:** BOT badge on profile page + enriched identity in PlayerProfile ([5cd6460](https://github.com/BMogetta/recess/commit/5cd6460e14af343dc0a48f6680a0f6a8dc9fbd4d))
* **services:** init unleash client + wrap maintenance middleware (3.1+3.2) ([d696044](https://github.com/BMogetta/recess/commit/d69604400992369db085d4775466f79ca1283265))
* ws-gateway tests, shadow key pattern, and infra cleanup ([f7d0b6e](https://github.com/BMogetta/recess/commit/f7d0b6ef58d2a27ff56812ed4b00f1f618e257bc))


### Bug Fixes

* add ownership and participant checks to chat-service and user-service endpoints ([b7b7879](https://github.com/BMogetta/recess/commit/b7b78793b16ef9ea7647769fed6fa759df6e7c63))
* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* Grafana dashboards, Prometheus networking, mutes nil slice ([82874bc](https://github.com/BMogetta/recess/commit/82874bc13299331872c01f834587f235c998a034))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* notification accept creates friendship + panel auto-clear bug ([feda800](https://github.com/BMogetta/recess/commit/feda800ac7f203bfeb3eef82a045d1b2090405de))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))


### Refactors

* **achievements:** move registry to shared/, auto-register via init() ([792fb5d](https://github.com/BMogetta/recess/commit/792fb5de952cf996606054ef1d8c41fd53311a37))
* **achievements:** push rules into Definition.ComputeProgress closures ([6bb95be](https://github.com/BMogetta/recess/commit/6bb95be8d15a8f7be1371d539d00346f880332fb))
* **achievements:** route names and descriptions through i18n keys ([74c017d](https://github.com/BMogetta/recess/commit/74c017d9067c5c83d694f4e3798460449fb1385e))
* move Grafana from path prefix to subdomain, remove login ([ee5d652](https://github.com/BMogetta/recess/commit/ee5d652cd71b158052f82cda9692ff1d18f3d4a5))
* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))
