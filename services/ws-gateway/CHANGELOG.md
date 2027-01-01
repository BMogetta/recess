# Changelog

## [0.6.2-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.6.1-alpha.1...ws-gateway-v0.6.2-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** send request logs to Loki and add make mcp-setup ([#1029](https://github.com/BMogetta/recess/issues/1029)) ([572fd2b](https://github.com/BMogetta/recess/commit/572fd2b9cfadfcde18b2ebd8275d34ebdfd5bb5e))

## [0.6.1-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.6.0-alpha.1...ws-gateway-v0.6.1-alpha.1) (2027-01-01)


### Bug Fixes

* **shared:** check request origin, gate test mode by ENV and refuse NUL text ([#1004](https://github.com/BMogetta/recess/issues/1004)) ([0a0ade4](https://github.com/BMogetta/recess/commit/0a0ade4766814de3f6ca3da2f053a725dbfe6ab2))
* **shared:** stop gRPC clients waiting on the DNS TXT lookup ([#1019](https://github.com/BMogetta/recess/issues/1019)) ([a91ec67](https://github.com/BMogetta/recess/commit/a91ec670792bc32f5d96a5ad76f995e49f7fa5cc))
* **ws-gateway:** throttle client messages and tighten the CSP ([#1005](https://github.com/BMogetta/recess/issues/1005)) ([3e25091](https://github.com/BMogetta/recess/commit/3e250918e74a7822580ff05ec176dfbf74d9898b))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.5.1-alpha.1...ws-gateway-v0.6.0-alpha.1) (2027-01-01)


### Features

* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))
* **telemetry:** export each service's readiness as a metric ([#985](https://github.com/BMogetta/recess/issues/985)) ([9ec18f5](https://github.com/BMogetta/recess/commit/9ec18f5bc25b62c7e541959c75c7f027c9294a4c))


### Refactors

* **shared:** share event, channel and task names between services ([#957](https://github.com/BMogetta/recess/issues/957)) ([df2f8e6](https://github.com/BMogetta/recess/commit/df2f8e67a6c5795fbe1b3e25c6f1e5882e1ac61b))

## [0.5.1-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.5.0-alpha.1...ws-gateway-v0.5.1-alpha.1) (2027-01-01)


### Bug Fixes

* **ws-gateway:** keep players online across ws-gateway replicas ([#947](https://github.com/BMogetta/recess/issues/947)) ([219ea90](https://github.com/BMogetta/recess/commit/219ea9076efd783cd2708f1f1fbfd793d2b8f8d6))

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.4.0-alpha.1...ws-gateway-v0.5.0-alpha.1) (2026-12-31)


### Features

* serve pprof on an internal port in every service ([#711](https://github.com/BMogetta/recess/issues/711)) ([7900783](https://github.com/BMogetta/recess/commit/790078322182f8bfeac9f41ec1c70b218fc6cf25))
* **ws-gateway:** drain sockets gracefully on shutdown ([#692](https://github.com/BMogetta/recess/issues/692)) ([9f622b1](https://github.com/BMogetta/recess/commit/9f622b136fbc90a7dd59d96b07c55f6287e935f6))


### Bug Fixes

* **deps:** upgrade Go to 1.27 across all modules ([#743](https://github.com/BMogetta/recess/issues/743)) ([02963d8](https://github.com/BMogetta/recess/commit/02963d8d0d729cc7a60bd25ccfb787607ab4cf8a))
* **game-server:** limit session listing and apply block and privacy rules to spectators ([#716](https://github.com/BMogetta/recess/issues/716)) ([386cbcb](https://github.com/BMogetta/recess/commit/386cbcbc341c5e96f1076007c1f3f36f815e072c))
* **game-server:** scope game-server's Redis ACL to its own keys ([#811](https://github.com/BMogetta/recess/issues/811)) ([70eebba](https://github.com/BMogetta/recess/commit/70eebba18d27a03c19cf78d4a329a60668f77b30))
* **ws-gateway:** confirm channel subscriptions before a socket opens ([#699](https://github.com/BMogetta/recess/issues/699)) ([a682caa](https://github.com/BMogetta/recess/commit/a682caac3ee3bf448badf940c945c374d300f8dd))


### Refactors

* run Go services on distroless images ([#614](https://github.com/BMogetta/recess/issues/614)) ([8754d0f](https://github.com/BMogetta/recess/commit/8754d0f5ea16e3c6fad1ce87101cabe2ba0da9a2))

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.3.0-alpha.1...ws-gateway-v0.4.0-alpha.1) (2026-12-30)


### Features

* add a dependency-aware /readyz to every Go service ([#543](https://github.com/BMogetta/recess/issues/543)) ([4f3b90e](https://github.com/BMogetta/recess/commit/4f3b90e7b142504392587c40479f2cb68ad597c8))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **auth-service:** sign access tokens with Ed25519 and derive auth-only keys from one seed ([#394](https://github.com/BMogetta/recess/issues/394)) ([bcae661](https://github.com/BMogetta/recess/commit/bcae66172ae7cdc075596a93441acf221ed49861))
* **user-service:** presence privacy, audited admin aborts, unified audit trail and per-admin rate limits ([#392](https://github.com/BMogetta/recess/issues/392)) ([026d377](https://github.com/BMogetta/recess/commit/026d3775503756c9ae9d2bc1a5b982575e4006bc))


### Bug Fixes

* **auth-service:** revoke sessions on logout, block banned logins and harden the WebSocket gateway ([#379](https://github.com/BMogetta/recess/issues/379)) ([5e78d5d](https://github.com/BMogetta/recess/commit/5e78d5d680ea0d33a0afd788208784086b7b8500))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.2.4-alpha.1...ws-gateway-v0.3.0-alpha.1) (2026-12-30)


### Features

* propagate traces across async hops, correlate logs and add queue metrics ([#351](https://github.com/BMogetta/recess/issues/351)) ([4355944](https://github.com/BMogetta/recess/commit/4355944f7316b2f9e02e552b29c3e2ebe1dedb7f))


### Bug Fixes

* presence, queue, chat, achievements, friends and game-server races ([#352](https://github.com/BMogetta/recess/issues/352)) ([8a8cd62](https://github.com/BMogetta/recess/commit/8a8cd62c64d3bf5e5cb50f35163dd3164bc2d36f))

## [0.2.4-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.2.3-alpha.1...ws-gateway-v0.2.4-alpha.1) (2026-12-30)


### Bug Fixes

* refresh base images and Go dependencies so releases ship again ([#329](https://github.com/BMogetta/recess/issues/329)) ([3fa481a](https://github.com/BMogetta/recess/commit/3fa481a06ebe4ef46ef3766f7dbe7df01534c800))

## [0.2.3-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.2.2-alpha.1...ws-gateway-v0.2.3-alpha.1) (2026-07-24)


### Bug Fixes

* unblock CI govulncheck across all Go modules ([#222](https://github.com/BMogetta/recess/issues/222)) ([5acf403](https://github.com/BMogetta/recess/commit/5acf403b19862a920ab8959bf318f644c2f374bf))

## [0.2.2-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-v0.2.1-alpha.1...ws-gateway-v0.2.2-alpha.1) (2026-05-16)


### Bug Fixes

* **ws-gateway:** unblock multi-replica scaling (P3.6 Phase 3c) ([#134](https://github.com/BMogetta/recess/issues/134)) ([6589fe2](https://github.com/BMogetta/recess/commit/6589fe285b09d096d8b97c5f7fce3cb22871bbbf))


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/ws-gateway-vv0.1.0-alpha.1...ws-gateway-vv0.2.0-alpha.1) (2026-04-20)


### Features

* add admin broadcast message endpoint ([6cf489b](https://github.com/BMogetta/recess/commit/6cf489b4543dcf942ca17d3b2a1a5219b424d326))
* distributed turn timers, test coverage, and tech debt cleanup ([a8e2066](https://github.com/BMogetta/recess/commit/a8e2066f699f160ec87c350a6e8a65e6e1ed1034))
* friends system, DM inbox, and global presence ([537d358](https://github.com/BMogetta/recess/commit/537d358d1985404382e4cef56ea50b9e633f4a31))
* **services:** init unleash client + wrap maintenance middleware (3.1+3.2) ([d696044](https://github.com/BMogetta/recess/commit/d69604400992369db085d4775466f79ca1283265))
* ws-gateway tests, shadow key pattern, and infra cleanup ([f7d0b6e](https://github.com/BMogetta/recess/commit/f7d0b6ef58d2a27ff56812ed4b00f1f618e257bc))
* **ws:** unify dual WebSocket connections into single GatewaySocket ([e78114a](https://github.com/BMogetta/recess/commit/e78114ab36498dc9a4ab18da05ae2a15d8c5b1dd))


### Bug Fixes

* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* e2e backend fixes — empty body, spectator loading, presence offline ([e9d177b](https://github.com/BMogetta/recess/commit/e9d177b776516af3caa5b83b0cb0332f7a0f54de))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))
* use detached context for pre-upgrade gRPC checks in ws-gateway ([54df8cc](https://github.com/BMogetta/recess/commit/54df8cc401d77a5c3b18611978dd6f600fe12891))
* **ws-gateway:** cancel listener goroutines when channels empty ([a0300de](https://github.com/BMogetta/recess/commit/a0300de3559d4279266389209d803756dce32958))
* **ws-gateway:** dedupe consumer events to prevent duplicate broadcasts ([54dfc08](https://github.com/BMogetta/recess/commit/54dfc0892749d506786e0878140f8da71f770123))
* **ws-gateway:** guard send channel close against races ([45e35e0](https://github.com/BMogetta/recess/commit/45e35e085fb27e315ebe05fce92291ff2542f60c))
* **ws-gateway:** spectator WS always rejected + count never broadcast ([6e8a2eb](https://github.com/BMogetta/recess/commit/6e8a2eb38871b6e66b0389364d4f56e8d3d2ad76))


### Refactors

* move Grafana from path prefix to subdomain, remove login ([ee5d652](https://github.com/BMogetta/recess/commit/ee5d652cd71b158052f82cda9692ff1d18f3d4a5))
* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))
* standardize env var access (backend + frontend) ([d63b9a3](https://github.com/BMogetta/recess/commit/d63b9a304f9ab2c8959b4baa9457b3b2f7cd6d33))
