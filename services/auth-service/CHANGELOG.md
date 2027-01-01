# Changelog

## [0.10.2-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.10.1-alpha.1...auth-service-v0.10.2-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** send request logs to Loki and add make mcp-setup ([#1029](https://github.com/BMogetta/recess/issues/1029)) ([572fd2b](https://github.com/BMogetta/recess/commit/572fd2b9cfadfcde18b2ebd8275d34ebdfd5bb5e))

## [0.10.1-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.10.0-alpha.1...auth-service-v0.10.1-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** check request origin, gate test mode by ENV and refuse NUL text ([#1004](https://github.com/BMogetta/recess/issues/1004)) ([0a0ade4](https://github.com/BMogetta/recess/commit/0a0ade4766814de3f6ca3da2f053a725dbfe6ab2))

## [0.10.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.9.1-alpha.1...auth-service-v0.10.0-alpha.1) (2027-01-01)


### Features

* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))
* **telemetry:** export each service's readiness as a metric ([#985](https://github.com/BMogetta/recess/issues/985)) ([9ec18f5](https://github.com/BMogetta/recess/commit/9ec18f5bc25b62c7e541959c75c7f027c9294a4c))


### Bug Fixes

* **frontend:** keep the player signed in when /auth/me fails transiently on load ([#950](https://github.com/BMogetta/recess/issues/950)) ([2dee49d](https://github.com/BMogetta/recess/commit/2dee49d70aa53648fa69c705e1ce799d16b1d79c))


### Refactors

* **shared:** share event, channel and task names between services ([#957](https://github.com/BMogetta/recess/issues/957)) ([df2f8e6](https://github.com/BMogetta/recess/commit/df2f8e67a6c5795fbe1b3e25c6f1e5882e1ac61b))

## [0.9.1-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.9.0-alpha.1...auth-service-v0.9.1-alpha.1) (2027-01-01)


### Bug Fixes

* **auth-service:** explain every sign-in error and log out after a key rotation ([#933](https://github.com/BMogetta/recess/issues/933)) ([364a19d](https://github.com/BMogetta/recess/commit/364a19d6e9706796ec60491695d0b9ffc7d215f6))
* **auth-service:** key rate limits and session addresses on the visitor ([#936](https://github.com/BMogetta/recess/issues/936)) ([628f438](https://github.com/BMogetta/recess/commit/628f4386efe33b98e55c5b24e8e67f4aac633e1e))

## [0.9.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.8.0-alpha.1...auth-service-v0.9.0-alpha.1) (2027-01-01)


### Features

* **auth-service:** check the OpenBao transit key in the background ([#898](https://github.com/BMogetta/recess/issues/898)) ([66a5e5a](https://github.com/BMogetta/recess/commit/66a5e5a176c119a38b7dc1358c21205ac367e62a))
* **auth-service:** keep auth-service ready when OpenBao is down ([#892](https://github.com/BMogetta/recess/issues/892)) ([3afe612](https://github.com/BMogetta/recess/commit/3afe612f651dd9e3f744db3ee7304e795a7120be))


### Bug Fixes

* **auth-service:** keep sessions through transient refresh failures ([#911](https://github.com/BMogetta/recess/issues/911)) ([0401106](https://github.com/BMogetta/recess/commit/04011069422167f5fd5a60f201b69100d3f9caa0))
* **user-service:** match allow-listed emails case-insensitively ([#925](https://github.com/BMogetta/recess/issues/925)) ([5861d6d](https://github.com/BMogetta/recess/commit/5861d6d8539c716907d8f0877bfa062614f2aeab))

## [0.8.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.7.0-alpha.1...auth-service-v0.8.0-alpha.1) (2026-12-31)


### Features

* **auth-service:** sign access tokens through OpenBao transit ([#864](https://github.com/BMogetta/recess/issues/864)) ([31106f0](https://github.com/BMogetta/recess/commit/31106f09cb49517394323d12ecb9e9d4c41196e0))

## [0.7.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.6.0-alpha.1...auth-service-v0.7.0-alpha.1) (2026-12-31)


### Features

* serve pprof on an internal port in every service ([#711](https://github.com/BMogetta/recess/issues/711)) ([7900783](https://github.com/BMogetta/recess/commit/790078322182f8bfeac9f41ec1c70b218fc6cf25))
* **shared:** give each service its own Postgres role with least-privilege grants ([#790](https://github.com/BMogetta/recess/issues/790)) ([5890b31](https://github.com/BMogetta/recess/commit/5890b3137477d0103f2d24c698c1b8580c04d0dd))
* **shared:** reload database credentials without restarting services ([#801](https://github.com/BMogetta/recess/issues/801)) ([2f19cd9](https://github.com/BMogetta/recess/commit/2f19cd9a9900e9a32934b9a4e6c166a89159ef9b))
* **user-service:** add admin tools to inspect, replay and discard dead letters ([#698](https://github.com/BMogetta/recess/issues/698)) ([277e414](https://github.com/BMogetta/recess/commit/277e41439f2870cb5ef8bdd80ef45fd08561d5f9))
* **user-service:** audit every admin action with actor, target and reason ([#689](https://github.com/BMogetta/recess/issues/689)) ([74551cf](https://github.com/BMogetta/recess/commit/74551cfb148ceacc57cda52206aa662173b3149b))


### Bug Fixes

* **auth-service:** clear the OAuth state cookie with its original flags ([#813](https://github.com/BMogetta/recess/issues/813)) ([bde1fdc](https://github.com/BMogetta/recess/commit/bde1fdc090ce2e9f0df40b0c943e66b8092f046d))
* **auth-service:** start in TEST_MODE without GitHub OAuth vars ([#594](https://github.com/BMogetta/recess/issues/594)) ([c3ec892](https://github.com/BMogetta/recess/commit/c3ec892b915e77f92bcfebf6b0b455c038f8a32a))
* **auth-service:** validate the bot-login body and check every body route ([#606](https://github.com/BMogetta/recess/issues/606)) ([2daac91](https://github.com/BMogetta/recess/commit/2daac91e52ed7622a7391f15e324573d2326cf39))
* **deps:** upgrade Go to 1.27 across all modules ([#743](https://github.com/BMogetta/recess/issues/743)) ([02963d8](https://github.com/BMogetta/recess/commit/02963d8d0d729cc7a60bd25ccfb787607ab4cf8a))
* **game-server:** connect every service and Asynq to Redis as its own ACL user ([#792](https://github.com/BMogetta/recess/issues/792)) ([eefaa2e](https://github.com/BMogetta/recess/commit/eefaa2eaa571bd7a5bf7cedb273cce43c4e726b0))
* rate-limit every player write endpoint per caller ([#688](https://github.com/BMogetta/recess/issues/688)) ([8b1d092](https://github.com/BMogetta/recess/commit/8b1d0928d09c10df11d0ea38eeaf3ed6f07f9a97))


### Refactors

* run Go services on distroless images ([#614](https://github.com/BMogetta/recess/issues/614)) ([8754d0f](https://github.com/BMogetta/recess/commit/8754d0f5ea16e3c6fad1ce87101cabe2ba0da9a2))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.5.0-alpha.1...auth-service-v0.6.0-alpha.1) (2026-12-30)


### Features

* add a dependency-aware /readyz to every Go service ([#543](https://github.com/BMogetta/recess/issues/543)) ([4f3b90e](https://github.com/BMogetta/recess/commit/4f3b90e7b142504392587c40479f2cb68ad597c8))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **auth-service:** sign access tokens with Ed25519 and derive auth-only keys from one seed ([#394](https://github.com/BMogetta/recess/issues/394)) ([bcae661](https://github.com/BMogetta/recess/commit/bcae66172ae7cdc075596a93441acf221ed49861))


### Bug Fixes

* **auth-service:** revoke sessions on logout, block banned logins and harden the WebSocket gateway ([#379](https://github.com/BMogetta/recess/issues/379)) ([5e78d5d](https://github.com/BMogetta/recess/commit/5e78d5d680ea0d33a0afd788208784086b7b8500))

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.4.2-alpha.1...auth-service-v0.5.0-alpha.1) (2026-12-30)


### Features

* propagate traces across async hops, correlate logs and add queue metrics ([#351](https://github.com/BMogetta/recess/issues/351)) ([4355944](https://github.com/BMogetta/recess/commit/4355944f7316b2f9e02e552b29c3e2ebe1dedb7f))

## [0.4.2-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.4.1-alpha.1...auth-service-v0.4.2-alpha.1) (2026-12-30)


### Bug Fixes

* refresh base images and Go dependencies so releases ship again ([#329](https://github.com/BMogetta/recess/issues/329)) ([3fa481a](https://github.com/BMogetta/recess/commit/3fa481a06ebe4ef46ef3766f7dbe7df01534c800))

## [0.4.1-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.4.0-alpha.1...auth-service-v0.4.1-alpha.1) (2026-07-24)


### Bug Fixes

* unblock CI govulncheck across all Go modules ([#222](https://github.com/BMogetta/recess/issues/222)) ([5acf403](https://github.com/BMogetta/recess/commit/5acf403b19862a920ab8959bf318f644c2f374bf))

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.3.1-alpha.1...auth-service-v0.4.0-alpha.1) (2026-05-16)


### Features

* **streams:** migrate player.banned to Streams (P3.6 Phase 2) ([#127](https://github.com/BMogetta/recess/issues/127)) ([71a5598](https://github.com/BMogetta/recess/commit/71a5598639432e01b6b5ab00b9175be282e22a3d))


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.3.1-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.3.0-alpha.1...auth-service-v0.3.1-alpha.1) (2026-04-26)


### Bug Fixes

* **auth-service:** bump pgx v5.9.1 to v5.9.2 (CVE GHSA-j88v-2chj-qfwx) ([a1bc7e4](https://github.com/BMogetta/recess/commit/a1bc7e4f4b2b507edb894e208bda675415bc8d80))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-v0.2.0-alpha.1...auth-service-v0.3.0-alpha.1) (2026-04-25)


### Features

* **observability:** expose /metrics on auth, user, chat, rating, notification   services ([#83](https://github.com/BMogetta/recess/issues/83)) ([9b2c805](https://github.com/BMogetta/recess/commit/9b2c8054b5a4505fec57f70f0be3cd127b3b4bd6))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/auth-service-vv0.1.0-alpha.1...auth-service-vv0.2.0-alpha.1) (2026-04-20)


### Features

* add MaxBytesReader body size limit middleware ([f577e0e](https://github.com/BMogetta/recess/commit/f577e0e368ff843527868fb133adb8b86f2dae82))
* **auth:** /auth/bot-login for production-safe bot sessions ([50d2b9c](https://github.com/BMogetta/recess/commit/50d2b9c2f4752c915a34689fd6a07e7ef2981df2))
* **auth:** add GET /auth/me/capabilities endpoint (3.4) ([90d45be](https://github.com/BMogetta/recess/commit/90d45bead35b237693de2c802031bc2fefa20670))
* **backend:** add lobby duplicate prevention + paginate DM history and admin players ([4d73800](https://github.com/BMogetta/recess/commit/4d73800139562cbf8828c0413984f47fa30f54d8))
* distributed turn timers, test coverage, and tech debt cleanup ([a8e2066](https://github.com/BMogetta/recess/commit/a8e2066f699f160ec87c350a6e8a65e6e1ed1034))
* implement JWT refresh token rotation with server-side revocation ([357940b](https://github.com/BMogetta/recess/commit/357940b3de5beb1c5328f6d8f72ba5e1635b8c0f))
* postgres and grafana mcp ([4416cc4](https://github.com/BMogetta/recess/commit/4416cc4857a01fa6dd68e7d1b1f0983ec6189cc1))
* ws-gateway tests, shadow key pattern, and infra cleanup ([f7d0b6e](https://github.com/BMogetta/recess/commit/f7d0b6ef58d2a27ff56812ed4b00f1f618e257bc))


### Bug Fixes

* added files that were excluded from other merges ([1f90021](https://github.com/BMogetta/recess/commit/1f9002122c78a2c72e6bec77d244a72815a3fa75))
* **auth:** session cookie must outlive JWT to trigger silent refresh ([8248048](https://github.com/BMogetta/recess/commit/8248048e97d85305836a6725ebbbd6cf41a3ef84))
* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))


### Refactors

* move Grafana from path prefix to subdomain, remove login ([ee5d652](https://github.com/BMogetta/recess/commit/ee5d652cd71b158052f82cda9692ff1d18f3d4a5))
* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))
* standardize env var access (backend + frontend) ([d63b9a3](https://github.com/BMogetta/recess/commit/d63b9a304f9ab2c8959b4baa9457b3b2f7cd6d33))
* **test:** add shared NewTestRedis helper, deduplicate miniredis setup ([2cbd541](https://github.com/BMogetta/recess/commit/2cbd541b0de54f4241f865f7401fc524f4fa87e5))
