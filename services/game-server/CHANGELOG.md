# Changelog

## [0.11.1-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.11.0-alpha.1...game-server-v0.11.1-alpha.1) (2027-01-01)


### Bug Fixes

* **game-server:** free a withdrawn player from the room and end bot-only sessions ([#1034](https://github.com/BMogetta/recess/issues/1034)) ([fd632d0](https://github.com/BMogetta/recess/commit/fd632d032dc02f5caa411675b714d4d73f30a190))
* **shared:** send request logs to Loki and add make mcp-setup ([#1029](https://github.com/BMogetta/recess/issues/1029)) ([572fd2b](https://github.com/BMogetta/recess/commit/572fd2b9cfadfcde18b2ebd8275d34ebdfd5bb5e))

## [0.11.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.10.0-alpha.1...game-server-v0.11.0-alpha.1) (2027-01-01)


### Features

* **game-server:** announce public guesses and declarations beside the seat ([#1008](https://github.com/BMogetta/recess/issues/1008)) ([f9ff77d](https://github.com/BMogetta/recess/commit/f9ff77d4de5826ccc162587c03c70ae9db69e0bd))
* **game-server:** keep private reveals in a dialog until dismissed ([#1000](https://github.com/BMogetta/recess/issues/1000)) ([b43d1d4](https://github.com/BMogetta/recess/commit/b43d1d44ce8a0e3168f5e4ffa8431fe9b988b81e))
* **game-server:** pace bot moves 5 to 10 s when a human is at the table ([#1002](https://github.com/BMogetta/recess/issues/1002)) ([d9a585c](https://github.com/BMogetta/recess/commit/d9a585c81dec445d19d039110c9e4fa73967dcb9))


### Bug Fixes

* **game-server:** return only what the caller may see and bound room and move input ([#1003](https://github.com/BMogetta/recess/issues/1003)) ([3d77f20](https://github.com/BMogetta/recess/commit/3d77f20416014db2daadaf4eebe494d3a32be82c))
* **shared:** check request origin, gate test mode by ENV and refuse NUL text ([#1004](https://github.com/BMogetta/recess/issues/1004)) ([0a0ade4](https://github.com/BMogetta/recess/commit/0a0ade4766814de3f6ca3da2f053a725dbfe6ab2))
* **shared:** stop gRPC clients waiting on the DNS TXT lookup ([#1019](https://github.com/BMogetta/recess/issues/1019)) ([a91ec67](https://github.com/BMogetta/recess/commit/a91ec670792bc32f5d96a5ad76f995e49f7fa5cc))


### Refactors

* **game-server:** derive card deals from a per-game secret ([#992](https://github.com/BMogetta/recess/issues/992)) ([4e0e213](https://github.com/BMogetta/recess/commit/4e0e213998d06f8a1d3d6e8d3a750c2b9ef11312))

## [0.10.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.9.1-alpha.1...game-server-v0.10.0-alpha.1) (2027-01-01)


### Features

* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))
* **telemetry:** export each service's readiness as a metric ([#985](https://github.com/BMogetta/recess/issues/985)) ([9ec18f5](https://github.com/BMogetta/recess/commit/9ec18f5bc25b62c7e541959c75c7f027c9294a4c))


### Bug Fixes

* **game-server:** describe room views in list_rooms.response ([#977](https://github.com/BMogetta/recess/issues/977)) ([49055a2](https://github.com/BMogetta/recess/commit/49055a2f1e72d4a6063d4ca862f33ac06f158766))


### Refactors

* **shared:** share event, channel and task names between services ([#957](https://github.com/BMogetta/recess/issues/957)) ([df2f8e6](https://github.com/BMogetta/recess/commit/df2f8e67a6c5795fbe1b3e25c6f1e5882e1ac61b))

## [0.9.1-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.9.0-alpha.1...game-server-v0.9.1-alpha.1) (2027-01-01)


### Bug Fixes

* **auth-service:** key rate limits and session addresses on the visitor ([#936](https://github.com/BMogetta/recess/issues/936)) ([628f438](https://github.com/BMogetta/recess/commit/628f4386efe33b98e55c5b24e8e67f4aac633e1e))
* **game-server:** release casual bots from memory when their room ends ([#932](https://github.com/BMogetta/recess/issues/932)) ([2ffadb3](https://github.com/BMogetta/recess/commit/2ffadb32e2ca7d2524fcdcd02fe0a4c6b4552437))
* **game-server:** retry turn timers and bot turns after transient failures ([#929](https://github.com/BMogetta/recess/issues/929)) ([fb2c515](https://github.com/BMogetta/recess/commit/fb2c5158d35b82dc04da4cef182eceaebaadfdc2))

## [0.9.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.8.0-alpha.1...game-server-v0.9.0-alpha.1) (2027-01-01)


### Features

* **game-server:** add the Bureaucracy game ([#875](https://github.com/BMogetta/recess/issues/875)) ([c1f9eb4](https://github.com/BMogetta/recess/commit/c1f9eb48a5608535aae2abce65d66be3e5ba3567))
* **game-server:** add the Forged Provenance game ([#883](https://github.com/BMogetta/recess/issues/883)) ([174e4b9](https://github.com/BMogetta/recess/commit/174e4b9748d1741432faa190c6409fcf09003477))
* **game-server:** choose the bot profiles from a sweep of the bot axes ([#879](https://github.com/BMogetta/recess/issues/879)) ([6203b43](https://github.com/BMogetta/recess/commit/6203b4361d469171f6a44ad56f448c5ade724482))
* **game-server:** keep a game's secrets hidden in finished-game replays ([#894](https://github.com/BMogetta/recess/issues/894)) ([ca6bb8d](https://github.com/BMogetta/recess/commit/ca6bb8d12a4a4b053bde3ca5938c0be85194c147))
* **game-server:** pick the rematch first player after a one-loser game ([#880](https://github.com/BMogetta/recess/issues/880)) ([869db8b](https://github.com/BMogetta/recess/commit/869db8b671e75ebfe187846989077956cb2b13a8))
* **game-server:** store the loser of a one-loser game ([#878](https://github.com/BMogetta/recess/issues/878)) ([233500b](https://github.com/BMogetta/recess/commit/233500b2ad8ff609d05a7737ea2fb2119d7369a3))


### Bug Fixes

* **frontend:** translate the room settings labels ([#882](https://github.com/BMogetta/recess/issues/882)) ([df76b5a](https://github.com/BMogetta/recess/commit/df76b5a34c26ac7119cbcb4fd88b35b0dc565192))
* **game-server:** allocate the bot's sampled tiles at a fixed capacity ([#889](https://github.com/BMogetta/recess/issues/889)) ([e81a2a4](https://github.com/BMogetta/recess/commit/e81a2a4a8d0afdfa6a5baa3fdc8fc0bed3dcdf6b))
* **game-server:** bound the bots' sampled hand sizes ([#887](https://github.com/BMogetta/recess/issues/887)) ([e0a7712](https://github.com/BMogetta/recess/commit/e0a7712889718144afe9d33bd3a86eb9cf2e2b57))
* **game-server:** pick a random card when the timer plays a Bureaucracy offer ([#914](https://github.com/BMogetta/recess/issues/914)) ([666b1b2](https://github.com/BMogetta/recess/commit/666b1b2c68c710fbc993287a9cb3f7032b84218a))
* **game-server:** rate-limit per player instead of per proxy address ([#926](https://github.com/BMogetta/recess/issues/926)) ([42c1202](https://github.com/BMogetta/recess/commit/42c12027ab9623f41aee5b35bfdd00802f6c546e))
* **game-server:** remove the unused player soft delete and its UPDATE grant ([#869](https://github.com/BMogetta/recess/issues/869)) ([f2b4d24](https://github.com/BMogetta/recess/commit/f2b4d247a8f039c4912c5cd908c658d0a4951a68))


### Refactors

* **game-server:** move the tool mains' logic into tested packages ([#897](https://github.com/BMogetta/recess/issues/897)) ([c99b1ba](https://github.com/BMogetta/recess/commit/c99b1baf231341732ed88c364724f3f93d9299e9))

## [0.8.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.7.0-alpha.1...game-server-v0.8.0-alpha.1) (2026-12-31)


### Features

* **game-server:** bind simultaneous commits to the phase they were made for ([#857](https://github.com/BMogetta/recess/issues/857)) ([5323edf](https://github.com/BMogetta/recess/commit/5323edf94ae27fa94afecead811edb3499b15b33))
* **game-server:** let forgotten cards mislead the Borderwatch heuristics ([#856](https://github.com/BMogetta/recess/issues/856)) ([6a19e1f](https://github.com/BMogetta/recess/commit/6a19e1f0359dbc417077051219ec24127f63be30))


### Bug Fixes

* **game-server:** keep ranked rooms out of the owner start and the open rooms list ([#860](https://github.com/BMogetta/recess/issues/860)) ([47599b3](https://github.com/BMogetta/recess/commit/47599b3bec4e689ab3ec31c53784ab91519a4a1d))
* **game-server:** report an already started room as AlreadyExists in StartSession ([#855](https://github.com/BMogetta/recess/issues/855)) ([69116a4](https://github.com/BMogetta/recess/commit/69116a4cb1655741f61fa1a99a3f9a0645e32635))

## [0.7.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.6.0-alpha.1...game-server-v0.7.0-alpha.1) (2026-12-31)


### Features

* **frontend:** let players watch their friends' games ([#715](https://github.com/BMogetta/recess/issues/715)) ([8e9dc7c](https://github.com/BMogetta/recess/commit/8e9dc7cf0ae4544eab958b188bde7b23561baa8d))
* **frontend:** show each bot profile's measured strength in the add-bot picker ([#707](https://github.com/BMogetta/recess/issues/707)) ([37c8a68](https://github.com/BMogetta/recess/commit/37c8a686cbd02b7b67a8e4513326a286d5b07a88))
* **game-server:** accept Idempotency-Key on room, move, friend request and DM writes ([#690](https://github.com/BMogetta/recess/issues/690)) ([67e6172](https://github.com/BMogetta/recess/commit/67e6172a7b7aaf2d1f25b0d329da449d777c3e18))
* **game-server:** add a bot benchmark with ratings, history and charts ([#630](https://github.com/BMogetta/recess/issues/630)) ([ead6451](https://github.com/BMogetta/recess/commit/ead6451bef881c352f9f6ce9dd83d64cc25996ff))
* **game-server:** add a memory and inference axis to the bots ([#844](https://github.com/BMogetta/recess/issues/844)) ([6804c18](https://github.com/BMogetta/recess/commit/6804c18f55aecb74d889f86dbcac8003a27c76b2))
* **game-server:** add cumulative tilt to the bots ([#847](https://github.com/BMogetta/recess/issues/847)) ([7cf16a6](https://github.com/BMogetta/recess/commit/7cf16a65eaccb3b27b04f6f152d22d22fb43c9fa))
* **game-server:** add mistake size and behaviour metrics to the bot benchmark ([#712](https://github.com/BMogetta/recess/issues/712)) ([f24d69b](https://github.com/BMogetta/recess/commit/f24d69b813f423c8af54c9dac28b7d5b28e37efd))
* **game-server:** add move temperature and root-level style to bots ([#840](https://github.com/BMogetta/recess/issues/840)) ([c24830c](https://github.com/BMogetta/recess/commit/c24830cf7208e9817ff0664291a609a962f52e6b))
* **game-server:** add quick reactions during games ([#714](https://github.com/BMogetta/recess/issues/714)) ([b912e78](https://github.com/BMogetta/recess/commit/b912e78e4cb7f05445d440e102de07b5094a88e1))
* **game-server:** cancel the ranked room of a failed match start ([#736](https://github.com/BMogetta/recess/issues/736)) ([4b25c15](https://github.com/BMogetta/recess/commit/4b25c156c8d7072a35a70e6247f3147c2ff4bbaf))
* **game-server:** count solo runs apart in player stats and match history ([#823](https://github.com/BMogetta/recess/issues/823)) ([47e0ce8](https://github.com/BMogetta/recess/commit/47e0ce862c0725754d828c8ac79f064fa124e91e))
* **game-server:** end idle solo sessions as a defeat ([#819](https://github.com/BMogetta/recess/issues/819)) ([131ddba](https://github.com/BMogetta/recess/commit/131ddba93e091bcebf7981b483ff38f0f873d7ec))
* **game-server:** let ranked bots commit in simultaneous phases ([#839](https://github.com/BMogetta/recess/issues/839)) ([60a035f](https://github.com/BMogetta/recess/commit/60a035fc863a466cb31e08c34f3dc8bb96fad622))
* **game-server:** serve per game player stats and rating history ([#675](https://github.com/BMogetta/recess/issues/675)) ([04b6b71](https://github.com/BMogetta/recess/commit/04b6b718811801047477bbc2ea6186c1a5ec0945))
* **game-server:** support simultaneous turns in the game engine ([#786](https://github.com/BMogetta/recess/issues/786)) ([496e33f](https://github.com/BMogetta/recess/commit/496e33f3d97d71ca878a5c91f3bb75fdf1d5acb9))
* **game-server:** support solo sessions in the game engine and lobby ([#799](https://github.com/BMogetta/recess/issues/799)) ([5b4a2ec](https://github.com/BMogetta/recess/commit/5b4a2ecee080e7ce4e1c8f6f7a4592067468723f))
* **game-server:** wake pending phase bots on startup ([#814](https://github.com/BMogetta/recess/issues/814)) ([5d3a004](https://github.com/BMogetta/recess/commit/5d3a00465d9c1bfaec8e366f56e9717feadee4dd))
* serve pprof on an internal port in every service ([#711](https://github.com/BMogetta/recess/issues/711)) ([7900783](https://github.com/BMogetta/recess/commit/790078322182f8bfeac9f41ec1c70b218fc6cf25))
* **shared:** give each service its own Postgres role with least-privilege grants ([#790](https://github.com/BMogetta/recess/issues/790)) ([5890b31](https://github.com/BMogetta/recess/commit/5890b3137477d0103f2d24c698c1b8580c04d0dd))
* **shared:** reload database credentials without restarting services ([#801](https://github.com/BMogetta/recess/issues/801)) ([2f19cd9](https://github.com/BMogetta/recess/commit/2f19cd9a9900e9a32934b9a4e6c166a89159ef9b))
* **user-service:** add admin tools to inspect, replay and discard dead letters ([#698](https://github.com/BMogetta/recess/issues/698)) ([277e414](https://github.com/BMogetta/recess/commit/277e41439f2870cb5ef8bdd80ef45fd08561d5f9))
* **user-service:** audit every admin action with actor, target and reason ([#689](https://github.com/BMogetta/recess/issues/689)) ([74551cf](https://github.com/BMogetta/recess/commit/74551cfb148ceacc57cda52206aa662173b3149b))


### Bug Fixes

* **auth-service:** clear the OAuth state cookie with its original flags ([#813](https://github.com/BMogetta/recess/issues/813)) ([bde1fdc](https://github.com/BMogetta/recess/commit/bde1fdc090ce2e9f0df40b0c943e66b8092f046d))
* **auth-service:** validate the bot-login body and check every body route ([#606](https://github.com/BMogetta/recess/issues/606)) ([2daac91](https://github.com/BMogetta/recess/commit/2daac91e52ed7622a7391f15e324573d2326cf39))
* **deps:** upgrade Go to 1.27 across all modules ([#743](https://github.com/BMogetta/recess/issues/743)) ([02963d8](https://github.com/BMogetta/recess/commit/02963d8d0d729cc7a60bd25ccfb787607ab4cf8a))
* **game-server:** allow only one active session per room ([#816](https://github.com/BMogetta/recess/issues/816)) ([a98ae4a](https://github.com/BMogetta/recess/commit/a98ae4a24276edd9e327fc360deb9e8fa4c46f25))
* **game-server:** apply the spectator rules to the session read routes ([#828](https://github.com/BMogetta/recess/issues/828)) ([a70f378](https://github.com/BMogetta/recess/commit/a70f378d67d4f89192f2dfb59376e5c64a4cb07c))
* **game-server:** connect every service and Asynq to Redis as its own ACL user ([#792](https://github.com/BMogetta/recess/issues/792)) ([eefaa2e](https://github.com/BMogetta/recess/commit/eefaa2eaa571bd7a5bf7cedb273cce43c4e726b0))
* **game-server:** create the add-bot player row in the seat transaction ([#584](https://github.com/BMogetta/recess/issues/584)) ([b243426](https://github.com/BMogetta/recess/commit/b243426ca8352905489c0ae81f9d2a5d3ce0ebcd))
* **game-server:** drop a room bot move computed for an earlier turn ([#604](https://github.com/BMogetta/recess/issues/604)) ([5bcd8b4](https://github.com/BMogetta/recess/commit/5bcd8b40169f18fa3229e8b4bd67f812d0f74d93))
* **game-server:** escape untrusted values before they reach log lines ([#807](https://github.com/BMogetta/recess/issues/807)) ([5bc87c6](https://github.com/BMogetta/recess/commit/5bc87c6f5822ebc7e0acd5ea185340c2e7929122))
* **game-server:** let the others play on after a surrender in 3+ player games ([#634](https://github.com/BMogetta/recess/issues/634)) ([35e5c14](https://github.com/BMogetta/recess/commit/35e5c1463a6e71edc215ddfc71a61a16c9a027d9))
* **game-server:** limit session listing and apply block and privacy rules to spectators ([#716](https://github.com/BMogetta/recess/issues/716)) ([386cbcb](https://github.com/BMogetta/recess/commit/386cbcbc341c5e96f1076007c1f3f36f815e072c))
* **game-server:** make rematch votes right after a game ends retryable ([#739](https://github.com/BMogetta/recess/issues/739)) ([ab5cb15](https://github.com/BMogetta/recess/commit/ab5cb155419ce715103f570c5395e398a621d3ad))
* **game-server:** one game result per session in the database ([#611](https://github.com/BMogetta/recess/issues/611)) ([1cd526a](https://github.com/BMogetta/recess/commit/1cd526aa3bc831664a9a904665a17645ad39fe70))
* **game-server:** resume bot turns and timers after a restart ([#706](https://github.com/BMogetta/recess/issues/706)) ([9d4af25](https://github.com/BMogetta/recess/commit/9d4af251e3494374d1d969f58de1d722857ea60d))
* **game-server:** run one bot turn per session at a time ([#579](https://github.com/BMogetta/recess/issues/579)) ([4326d8d](https://github.com/BMogetta/recess/commit/4326d8d063c8e00838beb6661c4f0ff050ba92ca))
* **game-server:** scope game-server's Redis ACL to its own keys ([#811](https://github.com/BMogetta/recess/issues/811)) ([70eebba](https://github.com/BMogetta/recess/commit/70eebba18d27a03c19cf78d4a329a60668f77b30))
* **game-server:** start the rematch when a non-owner casts the last vote ([#793](https://github.com/BMogetta/recess/issues/793)) ([3a99e5c](https://github.com/BMogetta/recess/commit/3a99e5ce784a2c265ff71891ee3c240da04cc4fe))
* **game-server:** stop the bot-runner backfill when its context is cancelled ([#587](https://github.com/BMogetta/recess/issues/587)) ([5e2ee37](https://github.com/BMogetta/recess/commit/5e2ee3708109b844ba3ba6c00db88c677c03b6bf))
* **game-server:** update the room status after the move commits ([#615](https://github.com/BMogetta/recess/issues/615)) ([0f41bbb](https://github.com/BMogetta/recess/commit/0f41bbb981ee5ca2bb04b1a7f191972dcc2acedc))
* **match-service:** hand a late-started ranked session to its players instead of re-queueing them ([#759](https://github.com/BMogetta/recess/issues/759)) ([bda284c](https://github.com/BMogetta/recess/commit/bda284cc39fb84b971a1196d7cf14e312fb993e8))
* rate-limit every player write endpoint per caller ([#688](https://github.com/BMogetta/recess/issues/688)) ([8b1d092](https://github.com/BMogetta/recess/commit/8b1d0928d09c10df11d0ea38eeaf3ed6f07f9a97))


### Refactors

* run Go services on distroless images ([#614](https://github.com/BMogetta/recess/issues/614)) ([8754d0f](https://github.com/BMogetta/recess/commit/8754d0f5ea16e3c6fad1ce87101cabe2ba0da9a2))


### Documentation

* **game-server:** document what the bot personality weights do per game ([#658](https://github.com/BMogetta/recess/issues/658)) ([9619b3c](https://github.com/BMogetta/recess/commit/9619b3c8b4f9f24cd4a347afba4f304521d2629c))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.5.0-alpha.1...game-server-v0.6.0-alpha.1) (2026-12-30)


### Features

* add a dependency-aware /readyz to every Go service ([#543](https://github.com/BMogetta/recess/issues/543)) ([4f3b90e](https://github.com/BMogetta/recess/commit/4f3b90e7b142504392587c40479f2cb68ad597c8))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **auth-service:** sign access tokens with Ed25519 and derive auth-only keys from one seed ([#394](https://github.com/BMogetta/recess/issues/394)) ([bcae661](https://github.com/BMogetta/recess/commit/bcae66172ae7cdc075596a93441acf221ed49861))
* **game-server:** faster bot search, per-profile think caps and the Central Yard no-progress rule ([#389](https://github.com/BMogetta/recess/issues/389)) ([eefca0c](https://github.com/BMogetta/recess/commit/eefca0c5e72dc87f403b37d8466ab5d6334312b7))
* **match-service:** shortest-waiter spread, backfill for stranded humans and real queue estimates ([#386](https://github.com/BMogetta/recess/issues/386)) ([f1a5d36](https://github.com/BMogetta/recess/commit/f1a5d361a40bb2840f99b033f52a81972587f3ee))
* **user-service:** add avatar builder and profile identity fields ([#508](https://github.com/BMogetta/recess/issues/508)) ([4619e88](https://github.com/BMogetta/recess/commit/4619e88a57ce0b515da5e78f1869d0c62c4e00bc))
* **user-service:** presence privacy, audited admin aborts, unified audit trail and per-admin rate limits ([#392](https://github.com/BMogetta/recess/issues/392)) ([026d377](https://github.com/BMogetta/recess/commit/026d3775503756c9ae9d2bc1a5b982575e4006bc))
* **user-service:** refund admin rate limits only before side effects and fold DM-read audits ([#393](https://github.com/BMogetta/recess/issues/393)) ([0ba45d2](https://github.com/BMogetta/recess/commit/0ba45d2993cb68dc43c18eb6567ff6e03ace4a22))
* **user-service:** ship avatars inside player lists, generate defaults on read ([#526](https://github.com/BMogetta/recess/issues/526)) ([b39ae2c](https://github.com/BMogetta/recess/commit/b39ae2c496820700b53f2fcad0eeff5b8c1914c6))


### Bug Fixes

* **game-server:** make the bot-runner fake API record the ready vote ([#374](https://github.com/BMogetta/recess/issues/374)) ([3ed77f0](https://github.com/BMogetta/recess/commit/3ed77f008b6ad38f4abb8c9ab8d33042676001a4))
* **game-server:** refuse creating rooms for games switched off by their flag ([#376](https://github.com/BMogetta/recess/issues/376)) ([bac403b](https://github.com/BMogetta/recess/commit/bac403bf7f144db1fd0b4ab6d709070c064fca71))
* **game-server:** Root Access timeout, penalty, target and token-goal rules ([#397](https://github.com/BMogetta/recess/issues/397)) ([b0938df](https://github.com/BMogetta/recess/commit/b0938dfdd248ae685fdeae1440c673e4483df1cc))
* **user-service:** harden admin routes, role checks and moderation side effects ([#382](https://github.com/BMogetta/recess/issues/382)) ([41d416b](https://github.com/BMogetta/recess/commit/41d416b72ce59ece5ffde7f9c9aa30ef2ce17efc))

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.4.0-alpha.1...game-server-v0.5.0-alpha.1) (2026-12-30)


### Features

* add cooperative play and the Containment Protocol game ([#370](https://github.com/BMogetta/recess/issues/370)) ([ccbd5c1](https://github.com/BMogetta/recess/commit/ccbd5c14f55b41924ff997a4d52e777df5a8796c))


### Bug Fixes

* **game-server:** keep the raw session state out of game broadcasts ([#368](https://github.com/BMogetta/recess/issues/368)) ([549e569](https://github.com/BMogetta/recess/commit/549e569f094629c75f5dd494e1e8329f1295ef73))
* **game-server:** repair bot search, room bots and ranked backfill ([#371](https://github.com/BMogetta/recess/issues/371)) ([351c5d6](https://github.com/BMogetta/recess/commit/351c5d6e85fec0c4dc7dcc5902ef1e4acd9593d2))

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.3.3-alpha.1...game-server-v0.4.0-alpha.1) (2026-12-30)


### Features

* add the Borderwatch game with bot support ([#367](https://github.com/BMogetta/recess/issues/367)) ([97d813e](https://github.com/BMogetta/recess/commit/97d813e286f2471b7f31df5da397950ed6332056))
* add the Central Yard game with bot support ([#364](https://github.com/BMogetta/recess/issues/364)) ([decc31a](https://github.com/BMogetta/recess/commit/decc31a0deaa624093af8212eb790272842864b6))
* propagate traces across async hops, correlate logs and add queue metrics ([#351](https://github.com/BMogetta/recess/issues/351)) ([4355944](https://github.com/BMogetta/recess/commit/4355944f7316b2f9e02e552b29c3e2ebe1dedb7f))


### Bug Fixes

* presence, queue, chat, achievements, friends and game-server races ([#352](https://github.com/BMogetta/recess/issues/352)) ([8a8cd62](https://github.com/BMogetta/recess/commit/8a8cd62c64d3bf5e5cb50f35163dd3164bc2d36f))
* **rating-service:** streaks by placement, zero-sum multiplayer, stable leaderboard ties ([#363](https://github.com/BMogetta/recess/issues/363)) ([548f852](https://github.com/BMogetta/recess/commit/548f8522d41a43a684c9102de1e81580c9b08b56))

## [0.3.3-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.3.2-alpha.1...game-server-v0.3.3-alpha.1) (2026-12-30)


### Bug Fixes

* **game-server:** re-arm turn timers, finish sessions once, add an event outbox ([#333](https://github.com/BMogetta/recess/issues/333)) ([2a3534c](https://github.com/BMogetta/recess/commit/2a3534c6f4427db6fc9461affe2eec9430375bbd))
* **game-server:** stop leaking hidden state through history and filters ([#331](https://github.com/BMogetta/recess/issues/331)) ([80c85aa](https://github.com/BMogetta/recess/commit/80c85aa0c8eacf25033a194520db525917287a72))
* make matchmaking, rating and lobby seats race-free ([#335](https://github.com/BMogetta/recess/issues/335)) ([074d9c4](https://github.com/BMogetta/recess/commit/074d9c4f2f5df458198c5675d4f0cec6a7c9f956))
* refresh base images and Go dependencies so releases ship again ([#329](https://github.com/BMogetta/recess/issues/329)) ([3fa481a](https://github.com/BMogetta/recess/commit/3fa481a06ebe4ef46ef3766f7dbe7df01534c800))

## [0.3.2-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.3.1-alpha.1...game-server-v0.3.2-alpha.1) (2026-07-24)


### Bug Fixes

* unblock CI govulncheck across all Go modules ([#222](https://github.com/BMogetta/recess/issues/222)) ([5acf403](https://github.com/BMogetta/recess/commit/5acf403b19862a920ab8959bf318f644c2f374bf))

## [0.3.1-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.3.0-alpha.1...game-server-v0.3.1-alpha.1) (2026-05-16)


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-v0.2.1-alpha.1...game-server-v0.3.0-alpha.1) (2026-05-16)


### Features

* **asynq:** migrate bot.activate to Asynq (P3.6 Phase 3a) ([#130](https://github.com/BMogetta/recess/issues/130)) ([2ddf92d](https://github.com/BMogetta/recess/commit/2ddf92dbaf9b94d3630c05a746536047785867af))
* **streams:** migrate game.session.finished to Streams (P3.6 Phase 1) ([#125](https://github.com/BMogetta/recess/issues/125)) ([6900806](https://github.com/BMogetta/recess/commit/69008068252adc646a474be33b8d25fcb048d893))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/game-server-vv0.1.0-alpha.1...game-server-vv0.2.0-alpha.1) (2026-04-20)


### Features

* add admin system stats endpoint ([0243c42](https://github.com/BMogetta/recess/commit/0243c42f0c0137ac31666b947d6ddae3c9f2b06b))
* add MaxBytesReader body size limit middleware ([f577e0e](https://github.com/BMogetta/recess/commit/f577e0e368ff843527868fb133adb8b86f2dae82))
* add orphan room reaper + migrate remaining player_id to JWT ([18f417b](https://github.com/BMogetta/recess/commit/18f417bc859d4086339e4a77bea48132c9b18bed))
* add test coverage, routing validation, and bug fixes ([8f92532](https://github.com/BMogetta/recess/commit/8f925329d876d632d2b95f39374df5ce3c28a7e8))
* **auth:** /auth/bot-login for production-safe bot sessions ([50d2b9c](https://github.com/BMogetta/recess/commit/50d2b9c2f4752c915a34689fd6a07e7ef2981df2))
* **backend:** add lobby duplicate prevention + paginate DM history and admin players ([4d73800](https://github.com/BMogetta/recess/commit/4d73800139562cbf8828c0413984f47fa30f54d8))
* **bot-runner:** phase 1 ranked bot runner ([f12ef74](https://github.com/BMogetta/recess/commit/f12ef74c5c1c098d7bc67c2c6361dda38cc5978f))
* **bot-runner:** profile-based think-time pacing ([96fa752](https://github.com/BMogetta/recess/commit/96fa752d84c4c45a14ada42ea668e6345648a2d9))
* **bots:** add players.bot_profile + surface difficulty in UI badge ([64cf7d1](https://github.com/BMogetta/recess/commit/64cf7d1468e603f3a1ce16571df621220d83c931))
* distributed turn timers, test coverage, and tech debt cleanup ([a8e2066](https://github.com/BMogetta/recess/commit/a8e2066f699f160ec87c350a6e8a65e6e1ed1034))
* enforce active session guard on room create/join ([b55a1b3](https://github.com/BMogetta/recess/commit/b55a1b3cf55e0971171d49827686467e3f315408))
* **engine:** move response as ack, remove polling, add ended_by to WS ([d0245d5](https://github.com/BMogetta/recess/commit/d0245d51a527bc2e73ddbb977231e3cc2b58c1fe))
* **flags:** gate per-service flows with feature flags (3.3) ([9430375](https://github.com/BMogetta/recess/commit/94303757b76c2ced7b76326a4275da5df131eb06))
* frontend domain migration, notifications UI, and game bugfixes ([059b814](https://github.com/BMogetta/recess/commit/059b81459c75182a4d267fbf0e247089d42c98d5))
* game replay support, active session detection, navigation guards ([c6a3e69](https://github.com/BMogetta/recess/commit/c6a3e6985c65bdb04c79110d37cb920e6b6c7b26))
* **game-server:** debug load-state endpoint for scenario testing ([19ff35a](https://github.com/BMogetta/recess/commit/19ff35a49e92687a689d812ee9fc2a987cbca949))
* **game-server:** scenario fixtures registry + load-scenario endpoint ([69e4cca](https://github.com/BMogetta/recess/commit/69e4ccab0007f769af7e829e050bae164053ad55))
* **game:** rebrand Love Letter to Root Access ([b49db78](https://github.com/BMogetta/recess/commit/b49db78a5a02e8b0e9da0873aca0978b29aa6a90))
* migrate match-service to Asynq and implement GetMoveLog RPC ([963eed6](https://github.com/BMogetta/recess/commit/963eed6aab01a0423b079ec8b2c7d1a463f391e3))
* **pagination:** add limit/offset to rooms, notifications, and messages ([ae13032](https://github.com/BMogetta/recess/commit/ae13032b3b5b4070562cc2be31cb2abf2550ae14))
* **profile:** enrich match history with opponent identity ([1906f7c](https://github.com/BMogetta/recess/commit/1906f7cff4f94c7b30583d2aefcc091754a42e36))
* **ranked-bots:** phase 3 backfill — inject bots when humans wait alone ([74e3f92](https://github.com/BMogetta/recess/commit/74e3f921d48e7f6c4022e4a90c1974ee6fe80b3e))
* **ranked:** remove rematch in ranked, offer back-to-queue instead ([2b16e14](https://github.com/BMogetta/recess/commit/2b16e145db852e6602317a47c75402caf391dfe3))
* replace swagger pipeline with JSON Schema shared types ([6104f88](https://github.com/BMogetta/recess/commit/6104f88cac6949b2f648813222104e6e5ac0e3cc))
* **rootaccess:** aesthetic pass + central discard pile ([e2d8166](https://github.com/BMogetta/recess/commit/e2d816644fc553c7013b029cc6fae7fb074d3d37))
* **services:** init unleash client + wrap maintenance middleware (3.1+3.2) ([d696044](https://github.com/BMogetta/recess/commit/d69604400992369db085d4775466f79ca1283265))
* turn timer, pause/resume fixes, Loki dashboard, and cleanup ([f67278c](https://github.com/BMogetta/recess/commit/f67278c1cd71d9b98672d808625a3d51b65ba61d))
* ws-gateway tests, shadow key pattern, and infra cleanup ([f7d0b6e](https://github.com/BMogetta/recess/commit/f7d0b6ef58d2a27ff56812ed4b00f1f618e257bc))


### Bug Fixes

* add auth middleware to rating-service + document public endpoints ([6e294a8](https://github.com/BMogetta/recess/commit/6e294a874863732600179dbcfaee6276be585b0f))
* **api:** source pause/resume broadcast timestamps from session, not time.Now ([11a1747](https://github.com/BMogetta/recess/commit/11a1747d4351fbaa188119ba554d838ea1d6e975))
* **asynq:** pass redis password to asynq client connections ([abc721d](https://github.com/BMogetta/recess/commit/abc721ddffed8803b417940125255c2bbb5235e7))
* **bot-runner:** redial player WS per backfill activation ([686c0e1](https://github.com/BMogetta/recess/commit/686c0e17526d84b762fedaa0790debbcd40c17fc))
* **bot:** re-fire MaybeFireBot when bot stays current after its own move ([ce041d0](https://github.com/BMogetta/recess/commit/ce041d0fad5d914fe8cec7313d0079be6d15a6cd))
* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* **engine:** atomic move persistence and deep-copy state in RootAccess ([f4974e5](https://github.com/BMogetta/recess/commit/f4974e56cb99b6a7d8ce787ea1a2604ed88df6b1))
* **engine:** deterministic shuffle in RootAccess via seeded PRNG ([b299644](https://github.com/BMogetta/recess/commit/b2996443c47b65701ef986097c57f1076d0a665f))
* **engine:** enforce turn order in runtime, replace math/rand in bot jitter ([53da324](https://github.com/BMogetta/recess/commit/53da324aa3c045d4468b617d9bdd95172d1e7f07))
* **engine:** filter state in HTTP responses and route all timeouts through engine ([3c2679b](https://github.com/BMogetta/recess/commit/3c2679b5501bf1736cba40e14ff3a36d474417f9))
* **engine:** homogenize deep-copy + filter initial session broadcasts ([2cfeaf9](https://github.com/BMogetta/recess/commit/2cfeaf95714fcd61c7fbaa8f2beb1460e4088e9d))
* **game-server:** allow surrender while session is paused; map ErrSuspended ([e2d8166](https://github.com/BMogetta/recess/commit/e2d816644fc553c7013b029cc6fae7fb074d3d37))
* **game-server:** fire bot first-move in OnAllReady, not in handleStartGame ([3b9f136](https://github.com/BMogetta/recess/commit/3b9f1362678db21e70da0035c308479e38f0fa7b))
* **game-server:** publish game.session.finished for every mode, not just ranked ([6e11e92](https://github.com/BMogetta/recess/commit/6e11e92a2b96d5f5da3e0453e114929075d5e34f))
* **game-server:** use isBot() store fallback in ready and rematch flows ([33f037a](https://github.com/BMogetta/recess/commit/33f037a6dbd64260ff764524e580c03c05ee5815))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* load JWT_SECRET in test mode when available ([8c5ebf1](https://github.com/BMogetta/recess/commit/8c5ebf1e55a8fe7486f7cc2443231ab48ae514ea))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* **rating:** add ResultID to GameSessionFinished event ([667d7fc](https://github.com/BMogetta/recess/commit/667d7fc2c145c3e9574940963f27f107189ebb07))
* resolve e2e test failures (9/55 → 36/36 passing) ([627d39e](https://github.com/BMogetta/recess/commit/627d39ef8f406ce38669b48c1197a9d2c1bd386f))
* **rootaccess:** allow ping/target cards when no valid targets exist ([45c8b71](https://github.com/BMogetta/recess/commit/45c8b71c4f71ea9d982ad2efed625ad6fe9757d7))
* **rootaccess:** debugger modal handles duplicate choices ([2e24933](https://github.com/BMogetta/recess/commit/2e24933bf4535ec64c503041a1a2eeb5b594b719))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))
* **ws-gateway:** spectator WS always rejected + count never broadcast ([6e8a2eb](https://github.com/BMogetta/recess/commit/6e8a2eb38871b6e66b0389364d4f56e8d3d2ad76))


### Refactors

* **bot-adapter:** invert registry into init-time plugin registration ([0f3e488](https://github.com/BMogetta/recess/commit/0f3e488bbb725de7aa54075c48b7aea7c6eade20))
* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))
* standardize env var access (backend + frontend) ([d63b9a3](https://github.com/BMogetta/recess/commit/d63b9a304f9ab2c8959b4baa9457b3b2f7cd6d33))
* **tictactoe:** co-locate bot adapter inside the game plugin ([ee2ceeb](https://github.com/BMogetta/recess/commit/ee2ceeb8e5687e464f575b860c06380d8c3351fe))


### Documentation

* **scenarios:** add duplicate_firewalls + near_round_win fixtures + README ([3db23b2](https://github.com/BMogetta/recess/commit/3db23b2d31222fb153a31045dc989373a24ba4a6))
