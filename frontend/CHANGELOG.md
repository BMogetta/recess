# Changelog

## [0.13.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.12.0-alpha.1...frontend-v0.13.0-alpha.1) (2027-01-02)


### Features

* **frontend:** make the notepad global and float the dev preview controls ([#1061](https://github.com/BMogetta/recess/issues/1061)) ([50dbb65](https://github.com/BMogetta/recess/commit/50dbb65a97829d8e2970bcc6b2152e7707a6b06c))


### Bug Fixes

* **frontend:** fix the problems found in the first two-player playtest ([#1053](https://github.com/BMogetta/recess/issues/1053)) ([fb45996](https://github.com/BMogetta/recess/commit/fb45996af00e37276414c1c2ff37fbd95ad07f34)), refs [#1047](https://github.com/BMogetta/recess/issues/1047)

## [0.12.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.11.0-alpha.1...frontend-v0.12.0-alpha.1) (2027-01-01)


### Features

* **frontend:** add bots from the empty seat and fix room overlap and lobby music ([#1032](https://github.com/BMogetta/recess/issues/1032)) ([52161b4](https://github.com/BMogetta/recess/commit/52161b4d5245354d8bbf7fc93908a487e9e0ec37))
* **frontend:** add per-game settings with one-click play in Root Access, run the routing check in CI and tidy response headers ([#1041](https://github.com/BMogetta/recess/issues/1041)) ([c4b7fcb](https://github.com/BMogetta/recess/commit/c4b7fcb80eb4032d0edfacdb8865d985585ad860))


### Bug Fixes

* **frontend:** keep the Friends button clear of page content, bind compose ports to loopback and add make migrate ([#1037](https://github.com/BMogetta/recess/issues/1037)) ([da792a1](https://github.com/BMogetta/recess/commit/da792a125db0160131a0ad993a8095c985027212))
* **game-server:** free a withdrawn player from the room and end bot-only sessions ([#1034](https://github.com/BMogetta/recess/issues/1034)) ([fd632d0](https://github.com/BMogetta/recess/commit/fd632d032dc02f5caa411675b714d4d73f30a190))

## [0.11.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.10.0-alpha.1...frontend-v0.11.0-alpha.1) (2027-01-01)


### Features

* **frontend:** add a private notepad to the game table ([#1001](https://github.com/BMogetta/recess/issues/1001)) ([6d547b8](https://github.com/BMogetta/recess/commit/6d547b831f62e1b694d304f79625a2c724bdf614))
* **frontend:** pick target players by clicking their seat ([#1011](https://github.com/BMogetta/recess/issues/1011)) ([12050af](https://github.com/BMogetta/recess/commit/12050af458d028d8e9d920391de7b0ebbaebd990))
* **game-server:** announce public guesses and declarations beside the seat ([#1008](https://github.com/BMogetta/recess/issues/1008)) ([f9ff77d](https://github.com/BMogetta/recess/commit/f9ff77d4de5826ccc162587c03c70ae9db69e0bd))
* **game-server:** keep private reveals in a dialog until dismissed ([#1000](https://github.com/BMogetta/recess/issues/1000)) ([b43d1d4](https://github.com/BMogetta/recess/commit/b43d1d44ce8a0e3168f5e4ffa8431fe9b988b81e))


### Bug Fixes

* bound and validate chat, settings and report input ([#1016](https://github.com/BMogetta/recess/issues/1016)) ([74e53b4](https://github.com/BMogetta/recess/commit/74e53b4d0e2bc9f6b4046d944806158ab12631db))
* **game-server:** return only what the caller may see and bound room and move input ([#1003](https://github.com/BMogetta/recess/issues/1003)) ([3d77f20](https://github.com/BMogetta/recess/commit/3d77f20416014db2daadaf4eebe494d3a32be82c))
* **ws-gateway:** throttle client messages and tighten the CSP ([#1005](https://github.com/BMogetta/recess/issues/1005)) ([3e25091](https://github.com/BMogetta/recess/commit/3e250918e74a7822580ff05ec176dfbf74d9898b))


### Refactors

* **game-server:** derive card deals from a per-game secret ([#992](https://github.com/BMogetta/recess/issues/992)) ([4e0e213](https://github.com/BMogetta/recess/commit/4e0e213998d06f8a1d3d6e8d3a750c2b9ef11312))

## [0.10.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.9.1-alpha.1...frontend-v0.10.0-alpha.1) (2027-01-01)


### Features

* **frontend:** batch and scrub browser telemetry ([#986](https://github.com/BMogetta/recess/issues/986)) ([2673a83](https://github.com/BMogetta/recess/commit/2673a833556780bc83b139f2a860c8ca6772c654))
* **shared:** trace HTTP requests end to end and make telemetry configurable ([#974](https://github.com/BMogetta/recess/issues/974)) ([05b76e1](https://github.com/BMogetta/recess/commit/05b76e14ab9d74593dfac49617d1d7679df12c79))


### Bug Fixes

* **frontend:** keep the player signed in when /auth/me fails transiently on load ([#950](https://github.com/BMogetta/recess/issues/950)) ([2dee49d](https://github.com/BMogetta/recess/commit/2dee49d70aa53648fa69c705e1ce799d16b1d79c))
* **game-server:** describe room views in list_rooms.response ([#977](https://github.com/BMogetta/recess/issues/977)) ([49055a2](https://github.com/BMogetta/recess/commit/49055a2f1e72d4a6063d4ca862f33ac06f158766))


### Performance

* **frontend:** shrink the initial bundle ([#967](https://github.com/BMogetta/recess/issues/967)) ([236edd6](https://github.com/BMogetta/recess/commit/236edd6fa9d7bca557e362d87d6b202555850832))

## [0.9.1-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.9.0-alpha.1...frontend-v0.9.1-alpha.1) (2027-01-01)


### Bug Fixes

* **auth-service:** explain every sign-in error and log out after a key rotation ([#933](https://github.com/BMogetta/recess/issues/933)) ([364a19d](https://github.com/BMogetta/recess/commit/364a19d6e9706796ec60491695d0b9ffc7d215f6))
* **frontend:** cap DM length and skip blank chat messages ([#931](https://github.com/BMogetta/recess/issues/931)) ([c87b6d6](https://github.com/BMogetta/recess/commit/c87b6d60f96fe5e6a878dc518884d478ef0896cd))
* **frontend:** keep cached settings per player and clear them on logout ([#935](https://github.com/BMogetta/recess/issues/935)) ([97c2a4e](https://github.com/BMogetta/recess/commit/97c2a4e383f4cc2dfdfd80c0901f29f119937f4a))
* **frontend:** show the feedback screenshot preview under the CSP ([#928](https://github.com/BMogetta/recess/issues/928)) ([8288048](https://github.com/BMogetta/recess/commit/828804835d69ba64a8aa123120a3613df4d2a6c3))

## [0.9.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.8.0-alpha.1...frontend-v0.9.0-alpha.1) (2027-01-01)


### Features

* **frontend:** tell players when sign-in is temporarily unavailable ([#899](https://github.com/BMogetta/recess/issues/899)) ([c2baf25](https://github.com/BMogetta/recess/commit/c2baf25b0190730902edaee5499f170e7d7ae6c0))
* **game-server:** add the Bureaucracy game ([#875](https://github.com/BMogetta/recess/issues/875)) ([c1f9eb4](https://github.com/BMogetta/recess/commit/c1f9eb48a5608535aae2abce65d66be3e5ba3567))
* **game-server:** add the Forged Provenance game ([#883](https://github.com/BMogetta/recess/issues/883)) ([174e4b9](https://github.com/BMogetta/recess/commit/174e4b9748d1741432faa190c6409fcf09003477))
* **game-server:** keep a game's secrets hidden in finished-game replays ([#894](https://github.com/BMogetta/recess/issues/894)) ([ca6bb8d](https://github.com/BMogetta/recess/commit/ca6bb8d12a4a4b053bde3ca5938c0be85194c147))
* **game-server:** store the loser of a one-loser game ([#878](https://github.com/BMogetta/recess/issues/878)) ([233500b](https://github.com/BMogetta/recess/commit/233500b2ad8ff609d05a7737ea2fb2119d7369a3))


### Bug Fixes

* **auth-service:** keep sessions through transient refresh failures ([#911](https://github.com/BMogetta/recess/issues/911)) ([0401106](https://github.com/BMogetta/recess/commit/04011069422167f5fd5a60f201b69100d3f9caa0))
* **frontend:** refresh pending friend requests when a request arrives ([#872](https://github.com/BMogetta/recess/issues/872)) ([e40e9d4](https://github.com/BMogetta/recess/commit/e40e9d4416bae10fd43032dab401e64ec048ceaf))
* **frontend:** translate the room settings labels ([#882](https://github.com/BMogetta/recess/issues/882)) ([df76b5a](https://github.com/BMogetta/recess/commit/df76b5a34c26ac7119cbcb4fd88b35b0dc565192))

## [0.8.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.7.0-alpha.1...frontend-v0.8.0-alpha.1) (2026-12-31)


### Features

* **game-server:** bind simultaneous commits to the phase they were made for ([#857](https://github.com/BMogetta/recess/issues/857)) ([5323edf](https://github.com/BMogetta/recess/commit/5323edf94ae27fa94afecead811edb3499b15b33))

## [0.7.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.6.0-alpha.1...frontend-v0.7.0-alpha.1) (2026-12-31)


### Features

* **chat-service:** add GIF search in chat through GIPHY ([#749](https://github.com/BMogetta/recess/issues/749)) ([bcd4580](https://github.com/BMogetta/recess/commit/bcd4580457de8e5dab70a09d3d4ee6070866d2f0))
* **chat-service:** load earlier direct messages and clear unread past the newest page ([#758](https://github.com/BMogetta/recess/issues/758)) ([a4c6cad](https://github.com/BMogetta/recess/commit/a4c6cad6e60b7db67bb645055628c5124f2cd54f))
* **frontend:** adapt the game page and summary to solo runs ([#824](https://github.com/BMogetta/recess/issues/824)) ([7b2d675](https://github.com/BMogetta/recess/commit/7b2d675b7ea420c3fcfc0f1fb10560a5626263ec))
* **frontend:** add an optional tilted table perspective ([#729](https://github.com/BMogetta/recess/issues/729)) ([e61c234](https://github.com/BMogetta/recess/commit/e61c2341d0e643916f0d04e8591486472940acaa))
* **frontend:** add background music with a lobby music setting ([#836](https://github.com/BMogetta/recess/issues/836)) ([b58d525](https://github.com/BMogetta/recess/commit/b58d525d6aa7da25ecdb5ae4d4739bcd274ca1a1))
* **frontend:** add end of round and end of match summaries to every game ([#705](https://github.com/BMogetta/recess/issues/705)) ([f5fceff](https://github.com/BMogetta/recess/commit/f5fceff2895cfdf0e79290353cf1f5d9641417b3))
* **frontend:** add per-game table materials with a table style preference ([#703](https://github.com/BMogetta/recess/issues/703)) ([b8c4033](https://github.com/BMogetta/recess/commit/b8c4033936c86579246f7b365d5c18dff9f5703e))
* **frontend:** add rebindable keyboard shortcuts with a settings section ([#694](https://github.com/BMogetta/recess/issues/694)) ([801258e](https://github.com/BMogetta/recess/commit/801258e9b434c417bcaf48a9a93e0b0fd6bb9d5e))
* **frontend:** add Retro and Nature lobby music profiles ([#849](https://github.com/BMogetta/recess/issues/849)) ([0bbea76](https://github.com/BMogetta/recess/commit/0bbea76e22a95bf3e834c293f90f1d386b94d966))
* **frontend:** add the feedback form and the admin feedback tab ([#680](https://github.com/BMogetta/recess/issues/680)) ([84c7ddb](https://github.com/BMogetta/recess/commit/84c7ddba23023492d9700b07daf632dbcae2b328))
* **frontend:** animate capturing a Borderwatch post ([#685](https://github.com/BMogetta/recess/issues/685)) ([50e9f70](https://github.com/BMogetta/recess/commit/50e9f70dbf7d41197e147779f745b5ccc2d942c5))
* **frontend:** bring every game onto the game table ([#719](https://github.com/BMogetta/recess/issues/719)) ([b937131](https://github.com/BMogetta/recess/commit/b9371318d8b9126e200d385517f026e6488d05dc))
* **frontend:** confirm before blocking from the profile page ([#616](https://github.com/BMogetta/recess/issues/616)) ([695f7d4](https://github.com/BMogetta/recess/commit/695f7d476e73fd757578e97ac8267b1e2e9bfdaa))
* **frontend:** define ten UI sound events for every sound profile ([#797](https://github.com/BMogetta/recess/issues/797)) ([970f092](https://github.com/BMogetta/recess/commit/970f092bacdacdd9d09e8d24a73c91cd63dfc6a6))
* **frontend:** draw Borderwatch posts as watchtowers ([#650](https://github.com/BMogetta/recess/issues/650)) ([e3b7f3a](https://github.com/BMogetta/recess/commit/e3b7f3af8056cbb2dc7268de6f4e643783e8e727))
* **frontend:** draw thematic counters for Borderwatch and Central Yard ([#728](https://github.com/BMogetta/recess/issues/728)) ([0712743](https://github.com/BMogetta/recess/commit/071274391fa2ac09cc85f1a74a3e982241ae896b))
* **frontend:** draw thematic supply pieces for Central Yard ([#748](https://github.com/BMogetta/recess/issues/748)) ([8a34cf4](https://github.com/BMogetta/recess/commit/8a34cf4c522bce3aaa1268fc01c62298a940e813))
* **frontend:** draw thematic tokens for Root Access and Containment Protocol ([#724](https://github.com/BMogetta/recess/issues/724)) ([c94cdd8](https://github.com/BMogetta/recess/commit/c94cdd8d4af72dfbaad635dc1eb51f1ba00f2d48))
* **frontend:** give every game a complete sound event map ([#702](https://github.com/BMogetta/recess/issues/702)) ([e24910a](https://github.com/BMogetta/recess/commit/e24910addf77fe3c236d1f939e34e0880c761583))
* **frontend:** give the game table its own room, rail and lighting ([#693](https://github.com/BMogetta/recess/issues/693)) ([b7d9d0b](https://github.com/BMogetta/recess/commit/b7d9d0bab1f276f44bd7061b8e7cdff165e86567))
* **frontend:** let players choose a mouse cursor style ([#798](https://github.com/BMogetta/recess/issues/798)) ([bde0831](https://github.com/BMogetta/recess/commit/bde083141aca1abde31994d7111004b7c611ceaf))
* **frontend:** let players see their hand cards larger ([#674](https://github.com/BMogetta/recess/issues/674)) ([ab3aa0d](https://github.com/BMogetta/recess/commit/ab3aa0d9e1143cd90ea39cc8e20565e4f3984bc2))
* **frontend:** let players sort and reorder their hand ([#701](https://github.com/BMogetta/recess/issues/701)) ([b4126cc](https://github.com/BMogetta/recess/commit/b4126cc9915f7e46e523c55f51b38cbdabcae741))
* **frontend:** let players watch their friends' games ([#715](https://github.com/BMogetta/recess/issues/715)) ([8e9dc7c](https://github.com/BMogetta/recess/commit/8e9dc7cf0ae4544eab958b188bde7b23561baa8d))
* **frontend:** make the table decks and discards larger ([#649](https://github.com/BMogetta/recess/issues/649)) ([236d6e6](https://github.com/BMogetta/recess/commit/236d6e6c668e01899513333f4608d05c3bd41456))
* **frontend:** move friend remove and block into an options menu ([#582](https://github.com/BMogetta/recess/issues/582)) ([f342aff](https://github.com/BMogetta/recess/commit/f342affb5d55ab587ea420d157e93eadb9afff9c))
* **frontend:** move the board zoom controls to the top-left corner ([#627](https://github.com/BMogetta/recess/issues/627)) ([d8d5570](https://github.com/BMogetta/recess/commit/d8d5570748a1bcbcb5c55562948e7a0b80eca6c2))
* **frontend:** offer solo rooms in the lobby and room page ([#822](https://github.com/BMogetta/recess/issues/822)) ([84fee43](https://github.com/BMogetta/recess/commit/84fee43ca43f29a4f24d1fce4f26235a3e13f91e))
* **frontend:** put DM block behind an options menu with confirmation ([#592](https://github.com/BMogetta/recess/issues/592)) ([f6a3b04](https://github.com/BMogetta/recess/commit/f6a3b040899cbcd71e018b2541436ae4b70cdfae))
* **frontend:** ship the chosen UI sounds for every profile ([#805](https://github.com/BMogetta/recess/issues/805)) ([495c6e2](https://github.com/BMogetta/recess/commit/495c6e2b4710ae34abe5a8357bad20d2c02cb458))
* **frontend:** show a keyboard shortcuts overlay in games ([#663](https://github.com/BMogetta/recess/issues/663)) ([31d6b80](https://github.com/BMogetta/recess/commit/31d6b80f30ef59d9e1836d87f67a3d0a0b21d9ae))
* **frontend:** show each bot profile's measured strength in the add-bot picker ([#707](https://github.com/BMogetta/recess/issues/707)) ([37c8a68](https://github.com/BMogetta/recess/commit/37c8a686cbd02b7b67a8e4513326a286d5b07a88))
* **frontend:** show move hints in every game ([#695](https://github.com/BMogetta/recess/issues/695)) ([33b806c](https://github.com/BMogetta/recess/commit/33b806c0316955adaa8fd67ce8851cb1b3915ee0))
* **frontend:** show per game stats and a rating history chart on the profile ([#681](https://github.com/BMogetta/recess/issues/681)) ([f28fb7c](https://github.com/BMogetta/recess/commit/f28fb7c3d01bd9bca355ee1a849b72d21c165853))
* **frontend:** show the paused chat state in direct messages ([#806](https://github.com/BMogetta/recess/issues/806)) ([d073408](https://github.com/BMogetta/recess/commit/d0734084c5ced0f0641c2b63ec6ba9c0b6f793fb))
* **game-server:** accept Idempotency-Key on room, move, friend request and DM writes ([#690](https://github.com/BMogetta/recess/issues/690)) ([67e6172](https://github.com/BMogetta/recess/commit/67e6172a7b7aaf2d1f25b0d329da449d777c3e18))
* **game-server:** add quick reactions during games ([#714](https://github.com/BMogetta/recess/issues/714)) ([b912e78](https://github.com/BMogetta/recess/commit/b912e78e4cb7f05445d440e102de07b5094a88e1))
* **game-server:** count solo runs apart in player stats and match history ([#823](https://github.com/BMogetta/recess/issues/823)) ([47e0ce8](https://github.com/BMogetta/recess/commit/47e0ce862c0725754d828c8ac79f064fa124e91e))
* **game-server:** serve per game player stats and rating history ([#675](https://github.com/BMogetta/recess/issues/675)) ([04b6b71](https://github.com/BMogetta/recess/commit/04b6b718811801047477bbc2ea6186c1a5ec0945))
* **game-server:** support simultaneous turns in the game engine ([#786](https://github.com/BMogetta/recess/issues/786)) ([496e33f](https://github.com/BMogetta/recess/commit/496e33f3d97d71ca878a5c91f3bb75fdf1d5acb9))
* **game-server:** support solo sessions in the game engine and lobby ([#799](https://github.com/BMogetta/recess/issues/799)) ([5b4a2ec](https://github.com/BMogetta/recess/commit/5b4a2ecee080e7ce4e1c8f6f7a4592067468723f))
* **match-service:** add a queue status endpoint and resync the queue on reconnect ([#742](https://github.com/BMogetta/recess/issues/742)) ([e5cd485](https://github.com/BMogetta/recess/commit/e5cd485ccc643c20ad320665ee3c7136a93db1f4))
* **match-service:** add an escalating queue cooldown for ranked no-shows ([#651](https://github.com/BMogetta/recess/issues/651)) ([4bc1d66](https://github.com/BMogetta/recess/commit/4bc1d66970f64db3e96638848e555af26b1b1226))
* **rating-service:** tie rating history points to their game session ([#733](https://github.com/BMogetta/recess/issues/733)) ([d83bafe](https://github.com/BMogetta/recess/commit/d83bafeaea3391359f6c6048359580e577dd3cab))
* **user-service:** add admin tools to inspect, replay and discard dead letters ([#698](https://github.com/BMogetta/recess/issues/698)) ([277e414](https://github.com/BMogetta/recess/commit/277e41439f2870cb5ef8bdd80ef45fd08561d5f9))
* **user-service:** audit every admin action with actor, target and reason ([#689](https://github.com/BMogetta/recess/issues/689)) ([74551cf](https://github.com/BMogetta/recess/commit/74551cfb148ceacc57cda52206aa662173b3149b))
* **user-service:** list the caller's blocked players ([#621](https://github.com/BMogetta/recess/issues/621)) ([67a2294](https://github.com/BMogetta/recess/commit/67a2294e7dcae79bd81ea8e6e884fb8fff80ce6f))
* **user-service:** store in-app feedback and list it for admins ([#657](https://github.com/BMogetta/recess/issues/657)) ([80a5d32](https://github.com/BMogetta/recess/commit/80a5d328c2aa33a8ce18b06811a5ae7fee38b04b))
* **ws-gateway:** drain sockets gracefully on shutdown ([#692](https://github.com/BMogetta/recess/issues/692)) ([9f622b1](https://github.com/BMogetta/recess/commit/9f622b136fbc90a7dd59d96b07c55f6287e935f6))


### Bug Fixes

* **auth-service:** validate the bot-login body and check every body route ([#606](https://github.com/BMogetta/recess/issues/606)) ([2daac91](https://github.com/BMogetta/recess/commit/2daac91e52ed7622a7391f15e324573d2326cf39))
* **chat-service:** load the newest chat messages first ([#744](https://github.com/BMogetta/recess/issues/744)) ([aacdf35](https://github.com/BMogetta/recess/commit/aacdf35ae8e68a609ed17ea3c2d69d75ce1bc4e6))
* **frontend:** close only the topmost overlay on Escape ([#608](https://github.com/BMogetta/recess/issues/608)) ([27b9061](https://github.com/BMogetta/recess/commit/27b9061bb214a59ec86741432e971fddda9a85b0))
* **frontend:** define the semibold font weight token ([#610](https://github.com/BMogetta/recess/issues/610)) ([4618c57](https://github.com/BMogetta/recess/commit/4618c57fe218d8bfd0b54519fe4d9cd49a3e8b9b))
* **frontend:** give every outline: none a focus ring and check it in CI ([#772](https://github.com/BMogetta/recess/issues/772)) ([8ffc555](https://github.com/BMogetta/recess/commit/8ffc5558e310e84953eb72df66dacbc540d8dd0b))
* **frontend:** give every outline: none a focus ring and check it in CI ([#772](https://github.com/BMogetta/recess/issues/772)) ([b679955](https://github.com/BMogetta/recess/commit/b67995581412aba3dd35680a668540fc6c219547))
* **frontend:** keep match_found when the queue join answer arrives late ([#687](https://github.com/BMogetta/recess/issues/687)) ([720cac9](https://github.com/BMogetta/recess/commit/720cac9b75fd2f92609e85027418c3a13bea3d37))
* **frontend:** keep room settings updated while a room fetch is in flight ([#741](https://github.com/BMogetta/recess/issues/741)) ([bbda448](https://github.com/BMogetta/recess/commit/bbda448be8b62856c8b729de7397fec02bdfc841))
* **frontend:** keep the own turn wording while a move is sending ([#791](https://github.com/BMogetta/recess/issues/791)) ([296068d](https://github.com/BMogetta/recess/commit/296068d59411738dd0a6695f738c0176ba00719d))
* **frontend:** let games set the game table hand share ([#725](https://github.com/BMogetta/recess/issues/725)) ([1ead0aa](https://github.com/BMogetta/recess/commit/1ead0aa3fcabdd96349d47ef6ca84e7385321cc1))
* **frontend:** list Central Yard once in the page preview games ([#726](https://github.com/BMogetta/recess/issues/726)) ([ae32d1e](https://github.com/BMogetta/recess/commit/ae32d1e9d456f25d98d06c6acb2566b0bfc29737))
* **frontend:** load feature flags from a same-origin path with a runtime token ([#810](https://github.com/BMogetta/recess/issues/810)) ([ba19aec](https://github.com/BMogetta/recess/commit/ba19aec2217127244791d7763596a4a5efaf2d6a))
* **frontend:** load the blocked players list from the server ([#654](https://github.com/BMogetta/recess/issues/654)) ([c81b990](https://github.com/BMogetta/recess/commit/c81b9902f800e0c1213187770855b96f17277953))
* **frontend:** move the devtools filter input focus ring into a CSS module ([#794](https://github.com/BMogetta/recess/issues/794)) ([21f8bbd](https://github.com/BMogetta/recess/commit/21f8bbd62131c00a0213676f3c2b2aace54f9ed5))
* **frontend:** refresh the notification badge when a notification arrives ([#656](https://github.com/BMogetta/recess/issues/656)) ([5f7fee1](https://github.com/BMogetta/recess/commit/5f7fee116e8a9e4ad75b13778e93060a00c6bec2))
* **frontend:** request admin devtools capabilities from auth-service ([#804](https://github.com/BMogetta/recess/issues/804)) ([3fc6c93](https://github.com/BMogetta/recess/commit/3fc6c938e041610e65fa9707107ff6ee2d2205a8))
* **frontend:** resync room chat history once the room subscription is active ([#731](https://github.com/BMogetta/recess/issues/731)) ([ddb8e34](https://github.com/BMogetta/recess/commit/ddb8e349109edd3cdd40fb2b89a6bfedc9978878))
* **frontend:** show an error when the game page cannot load its session ([#841](https://github.com/BMogetta/recess/issues/841)) ([f7da54d](https://github.com/BMogetta/recess/commit/f7da54d821158ac67e9f3d0c490cab26bbdbc93a))
* **frontend:** translate hardcoded strings in game renderers ([#607](https://github.com/BMogetta/recess/issues/607)) ([5fbabcb](https://github.com/BMogetta/recess/commit/5fbabcbb69066375b9e6a7952e4b8f3bcf479f1f))
* **frontend:** translate the remaining friends and messages strings ([#613](https://github.com/BMogetta/recess/issues/613)) ([56b3d68](https://github.com/BMogetta/recess/commit/56b3d68febe73d6147a4228391df76eb2c862461))
* **frontend:** use defined line-height tokens and voseo in tooManyTabs ([#682](https://github.com/BMogetta/recess/issues/682)) ([1b1b21c](https://github.com/BMogetta/recess/commit/1b1b21c2ce400bacad4ceca1c781f5c89bfd41e8))
* **frontend:** use solo wording on the replay page for solo sessions ([#842](https://github.com/BMogetta/recess/issues/842)) ([f0f0d66](https://github.com/BMogetta/recess/commit/f0f0d66a45ba238af7e8646967aac6a3b7fbe414))
* **game-server:** allow only one active session per room ([#816](https://github.com/BMogetta/recess/issues/816)) ([a98ae4a](https://github.com/BMogetta/recess/commit/a98ae4a24276edd9e327fc360deb9e8fa4c46f25))
* **game-server:** let the others play on after a surrender in 3+ player games ([#634](https://github.com/BMogetta/recess/issues/634)) ([35e5c14](https://github.com/BMogetta/recess/commit/35e5c1463a6e71edc215ddfc71a61a16c9a027d9))
* **game-server:** make rematch votes right after a game ends retryable ([#739](https://github.com/BMogetta/recess/issues/739)) ([ab5cb15](https://github.com/BMogetta/recess/commit/ab5cb155419ce715103f570c5395e398a621d3ad))
* **game-server:** start the rematch when a non-owner casts the last vote ([#793](https://github.com/BMogetta/recess/issues/793)) ([3a99e5c](https://github.com/BMogetta/recess/commit/3a99e5ce784a2c265ff71891ee3c240da04cc4fe))
* rate-limit every player write endpoint per caller ([#688](https://github.com/BMogetta/recess/issues/688)) ([8b1d092](https://github.com/BMogetta/recess/commit/8b1d0928d09c10df11d0ea38eeaf3ed6f07f9a97))

## [0.6.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.5.0-alpha.1...frontend-v0.6.0-alpha.1) (2026-12-30)


### Features

* **frontend:** add a shared icon set backed by lucide-react ([#564](https://github.com/BMogetta/recess/issues/564)) ([9916126](https://github.com/BMogetta/recess/commit/99161268f2c156f9cd3dea85170a61f6ccef62f3))
* **frontend:** add an emoji picker with a skin-tone preference to chat ([#563](https://github.com/BMogetta/recess/issues/563)) ([d4cdb8a](https://github.com/BMogetta/recess/commit/d4cdb8a3090954739ff2c30c2006d2b566301570))

## [0.5.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.4.1-alpha.1...frontend-v0.5.0-alpha.1) (2026-12-30)


### Features

* add appearance, accessibility and notification preferences ([#506](https://github.com/BMogetta/recess/issues/506)) ([d493677](https://github.com/BMogetta/recess/commit/d4936774281a34fd3f18a431de90f7791532fa53))
* **auth-service:** refresh token families, immediate revocation, socket lifecycle and PKCE ([#390](https://github.com/BMogetta/recess/issues/390)) ([175a841](https://github.com/BMogetta/recess/commit/175a841af01541c9d0e9f1427f42862b45049e45))
* **frontend:** anchored popovers, a rulebook for many games and real versions in every build ([#405](https://github.com/BMogetta/recess/issues/405)) ([676d81a](https://github.com/BMogetta/recess/commit/676d81a9ba6e3f958ab000be40e44c7dd946c972))
* **frontend:** fit every game to the screen and redesign the room controls ([#399](https://github.com/BMogetta/recess/issues/399)) ([c7278b8](https://github.com/BMogetta/recess/commit/c7278b88f9ff53cb32883847c1d3e775668a724b))
* **frontend:** give Borderwatch, Central Yard and Containment Protocol cards their own art ([#525](https://github.com/BMogetta/recess/issues/525)) ([9fffa97](https://github.com/BMogetta/recess/commit/9fffa977a210295c5902e34e2cbcbfaa75e1ed18))
* **frontend:** give the lobby leaderboard full width and grid the open rooms ([#553](https://github.com/BMogetta/recess/issues/553)) ([7621519](https://github.com/BMogetta/recess/commit/7621519a0d7129214730b3d8807e723b65bbabf8))
* **frontend:** group settings into categories with a sidebar ([#527](https://github.com/BMogetta/recess/issues/527)) ([df20dfb](https://github.com/BMogetta/recess/commit/df20dfb21837ecb0411cd577d4e1d820125c3c54))
* **frontend:** let players show the friends entry in the header ([#561](https://github.com/BMogetta/recess/issues/561)) ([578b0de](https://github.com/BMogetta/recess/commit/578b0de7cad860cf732988467b36023b8f4ee54e))
* **frontend:** redesign the room as a full-width table with docked chat ([#404](https://github.com/BMogetta/recess/issues/404)) ([ff37988](https://github.com/BMogetta/recess/commit/ff379885375f491b21e9e46c07de6f2067e74649))
* **frontend:** seat Borderwatch at a game table with a pan-and-zoom board ([#407](https://github.com/BMogetta/recess/issues/407)) ([ffcecdd](https://github.com/BMogetta/recess/commit/ffcecdd485d822b23fe7b45aa1398ac61e7d5b85))
* **frontend:** showcase the lobby games with a featured stage and table vignettes ([#403](https://github.com/BMogetta/recess/issues/403)) ([aa22003](https://github.com/BMogetta/recess/commit/aa22003a423b5309351108fc9f7b29ec3f2f2664))
* **game-server:** faster bot search, per-profile think caps and the Central Yard no-progress rule ([#389](https://github.com/BMogetta/recess/issues/389)) ([eefca0c](https://github.com/BMogetta/recess/commit/eefca0c5e72dc87f403b37d8466ab5d6334312b7))
* **match-service:** shortest-waiter spread, backfill for stranded humans and real queue estimates ([#386](https://github.com/BMogetta/recess/issues/386)) ([f1a5d36](https://github.com/BMogetta/recess/commit/f1a5d361a40bb2840f99b033f52a81972587f3ee))
* **user-service:** add avatar builder and profile identity fields ([#508](https://github.com/BMogetta/recess/issues/508)) ([4619e88](https://github.com/BMogetta/recess/commit/4619e88a57ce0b515da5e78f1869d0c62c4e00bc))
* **user-service:** presence privacy, audited admin aborts, unified audit trail and per-admin rate limits ([#392](https://github.com/BMogetta/recess/issues/392)) ([026d377](https://github.com/BMogetta/recess/commit/026d3775503756c9ae9d2bc1a5b982575e4006bc))
* **user-service:** refund admin rate limits only before side effects and fold DM-read audits ([#393](https://github.com/BMogetta/recess/issues/393)) ([0ba45d2](https://github.com/BMogetta/recess/commit/0ba45d2993cb68dc43c18eb6567ff6e03ace4a22))
* **user-service:** ship avatars inside player lists, generate defaults on read ([#526](https://github.com/BMogetta/recess/issues/526)) ([b39ae2c](https://github.com/BMogetta/recess/commit/b39ae2c496820700b53f2fcad0eeff5b8c1914c6))


### Bug Fixes

* **frontend:** restore the right level when unmuting a volume channel ([#542](https://github.com/BMogetta/recess/issues/542)) ([55f7fe3](https://github.com/BMogetta/recess/commit/55f7fe3a49178c57eb496b747a16a6339d8fb9e5))
* **frontend:** trap keyboard focus inside ModalOverlay dialogs ([#544](https://github.com/BMogetta/recess/issues/544)) ([fd735bd](https://github.com/BMogetta/recess/commit/fd735bd41cb52f696c6e5eb71e2818c4094701a2))
* **game-server:** Root Access timeout, penalty, target and token-goal rules ([#397](https://github.com/BMogetta/recess/issues/397)) ([b0938df](https://github.com/BMogetta/recess/commit/b0938dfdd248ae685fdeae1440c673e4483df1cc))
* **user-service:** harden admin routes, role checks and moderation side effects ([#382](https://github.com/BMogetta/recess/issues/382)) ([41d416b](https://github.com/BMogetta/recess/commit/41d416b72ce59ece5ffde7f9c9aa30ef2ce17efc))

## [0.4.1-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.4.0-alpha.1...frontend-v0.4.1-alpha.1) (2026-12-30)


### Bug Fixes

* **game-server:** repair bot search, room bots and ranked backfill ([#371](https://github.com/BMogetta/recess/issues/371)) ([351c5d6](https://github.com/BMogetta/recess/commit/351c5d6e85fec0c4dc7dcc5902ef1e4acd9593d2))

## [0.4.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.3.0-alpha.1...frontend-v0.4.0-alpha.1) (2026-12-30)


### Features

* add cooperative play and the Containment Protocol game ([#370](https://github.com/BMogetta/recess/issues/370)) ([ccbd5c1](https://github.com/BMogetta/recess/commit/ccbd5c14f55b41924ff997a4d52e777df5a8796c))
* add the Borderwatch game with bot support ([#367](https://github.com/BMogetta/recess/issues/367)) ([97d813e](https://github.com/BMogetta/recess/commit/97d813e286f2471b7f31df5da397950ed6332056))
* add the Central Yard game with bot support ([#364](https://github.com/BMogetta/recess/issues/364)) ([decc31a](https://github.com/BMogetta/recess/commit/decc31a0deaa624093af8212eb790272842864b6))


### Bug Fixes

* **frontend:** reach WCAG AA, fix sound fallbacks and polish mobile ([#361](https://github.com/BMogetta/recess/issues/361)) ([772a0e8](https://github.com/BMogetta/recess/commit/772a0e8885f1a0201f4913f4374585f98b689033))
* **match-service:** make the ranked queue atomic, ban-aware and fully notified ([#365](https://github.com/BMogetta/recess/issues/365)) ([a73a5ec](https://github.com/BMogetta/recess/commit/a73a5ecc6cec6fe86bca4bed29aaa62619e111d5))
* **match-service:** serve the longest waiter first and refresh the leaderboard ([#366](https://github.com/BMogetta/recess/issues/366)) ([1adbbe8](https://github.com/BMogetta/recess/commit/1adbbe8c531970f9ddfeb93ffa7be543683cb170))
* presence, queue, chat, achievements, friends and game-server races ([#352](https://github.com/BMogetta/recess/issues/352)) ([8a8cd62](https://github.com/BMogetta/recess/commit/8a8cd62c64d3bf5e5cb50f35163dd3164bc2d36f))

## [0.3.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.2.2-alpha.1...frontend-v0.3.0-alpha.1) (2026-12-30)


### Features

* **frontend:** card kit, page polish, dice and roll and write kits ([#336](https://github.com/BMogetta/recess/issues/336)) ([e9ba002](https://github.com/BMogetta/recess/commit/e9ba00215e99463bd2a1104bb220b6b8276be37a))
* **frontend:** freeform, hex and connected map sheets for roll and write games ([#348](https://github.com/BMogetta/recess/issues/348)) ([64dd65f](https://github.com/BMogetta/recess/commit/64dd65f30b78f9b33553b91f8a78c9708aa82d17))


### Bug Fixes

* **frontend:** leave the game after a successful forfeit ([#349](https://github.com/BMogetta/recess/issues/349)) ([bf528ef](https://github.com/BMogetta/recess/commit/bf528ef022330d1222057eb3c36ada390904e401))
* **frontend:** refresh base images and add a .dockerignore ([#330](https://github.com/BMogetta/recess/issues/330)) ([35c0f15](https://github.com/BMogetta/recess/commit/35c0f1506bea5ca0d0e7894a718674d965a3f4db))
* make matchmaking, rating and lobby seats race-free ([#335](https://github.com/BMogetta/recess/issues/335)) ([074d9c4](https://github.com/BMogetta/recess/commit/074d9c4f2f5df458198c5675d4f0cec6a7c9f956))

## [0.2.2-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.2.1-alpha.1...frontend-v0.2.2-alpha.1) (2026-05-16)


### Refactors

* split release-please into per-component configs ([#158](https://github.com/BMogetta/recess/issues/158)) ([87f91d4](https://github.com/BMogetta/recess/commit/87f91d467b2269ae3d24f0b55d007c2541333311))

## [0.2.1-alpha.1](https://github.com/BMogetta/recess/compare/frontend-v0.2.0-alpha.1...frontend-v0.2.1-alpha.1) (2026-04-27)


### Bug Fixes

* **frontend:** wire VITE_APP_VERSION through to VersionBadge ([#109](https://github.com/BMogetta/recess/issues/109)) ([9078d70](https://github.com/BMogetta/recess/commit/9078d70fd6ce075d191a4b4adc179655a0068ab1))

## [0.2.0-alpha.1](https://github.com/BMogetta/recess/compare/frontend-vv0.1.0-alpha.1...frontend-vv0.2.0-alpha.1) (2026-04-20)


### Features

* **achievements:** add achievement system with tracking and UI ([679e8cf](https://github.com/BMogetta/recess/commit/679e8cf57dd693ffe438688bc99ae024c3ff8b2b))
* **achievements:** expose definitions API, drop frontend duplicate ([2c6f7b0](https://github.com/BMogetta/recess/commit/2c6f7b02c764d67835e2c2988ec22665d9529622))
* add accessibility (WCAG 2.1 AA) and responsive breakpoints ([b702f61](https://github.com/BMogetta/recess/commit/b702f613dcee09d3ca291c8eb5a7abfb1ca1aa32))
* add block/unblock player UI ([767d0c8](https://github.com/BMogetta/recess/commit/767d0c83e38edd3bc96107967e516c819f3ab98c))
* add friend by username search in FriendsPanel ([08f23cf](https://github.com/BMogetta/recess/commit/08f23cf52fcaaf95a21d3ff18e226b9b15347e63))
* add JSON Schema coverage for chat-service ([f863af6](https://github.com/BMogetta/recess/commit/f863af670b938ba6833813321168c941e8faf037))
* add JSON Schema coverage for match-service ([3c946f4](https://github.com/BMogetta/recess/commit/3c946f4c517368ff9cb0a43e3b2b28c4e6ece4d2))
* add JSON Schema coverage for notification-service ([07deb56](https://github.com/BMogetta/recess/commit/07deb5607307cbceb2c2c0dee1a7f4482229fe02))
* add JSON Schema coverage for rating-service ([6171893](https://github.com/BMogetta/recess/commit/61718933e1c4fd3bb314be3fdabc95a73e96b980))
* add JSON Schema coverage for user-service ([0c8c8cb](https://github.com/BMogetta/recess/commit/0c8c8cbf4514a291cc556f47166e803b121e7e0b))
* add orphan room reaper + migrate remaining player_id to JWT ([18f417b](https://github.com/BMogetta/recess/commit/18f417bc859d4086339e4a77bea48132c9b18bed))
* add PWA manifest, favicon, meta tags, and static public files ([a0f9d04](https://github.com/BMogetta/recess/commit/a0f9d04d8208ec127ed9513fd031262c350ecc66))
* add responsive CSS for tablet and mobile breakpoints ([5797a79](https://github.com/BMogetta/recess/commit/5797a796ed70864ce0f016b0202d8af811897424))
* add reusable card UI kit with Framer Motion animations ([90cf1b5](https://github.com/BMogetta/recess/commit/90cf1b57820a65ba1069452b946d6f913b36b46b))
* add SFX engine with Cache API and wire chat.receive sound ([b8884ea](https://github.com/BMogetta/recess/commit/b8884ea6b60e706ed14ced666dfd9417a343ab7c))
* add skeleton loading states for lobby room cards and leaderboard ([687118a](https://github.com/BMogetta/recess/commit/687118aaaad5765289a662d5203e9f4fd11e053e))
* add stack layout, slideIn animation, and token UI kit ([f121a36](https://github.com/BMogetta/recess/commit/f121a36d26a781d6139cbd51d207fa90d18f021f))
* add test coverage, routing validation, and bug fixes ([8f92532](https://github.com/BMogetta/recess/commit/8f925329d876d632d2b95f39374df5ce3c28a7e8))
* add useFocusTrap hook, apply to all 6 dialog modals ([ff545cc](https://github.com/BMogetta/recess/commit/ff545cc91413512cf4a74440dea568c5672e7e9b))
* add Zod schema generation from JSON Schema definitions ([e50cef2](https://github.com/BMogetta/recess/commit/e50cef26cafb4a3bd897c2104ed79dc91cc1b22c))
* **admin:** add stats dashboard, audit log, and broadcast UI ([3958ac2](https://github.com/BMogetta/recess/commit/3958ac24f29a0e0d62c9a1b406d83f29ffbff526))
* **auth:** add GET /auth/me/capabilities endpoint (3.4) ([90d45be](https://github.com/BMogetta/recess/commit/90d45bead35b237693de2c802031bc2fefa20670))
* **backend:** add lobby duplicate prevention + paginate DM history and admin players ([4d73800](https://github.com/BMogetta/recess/commit/4d73800139562cbf8828c0413984f47fa30f54d8))
* **bot-runner:** phase 1 ranked bot runner ([f12ef74](https://github.com/BMogetta/recess/commit/f12ef74c5c1c098d7bc67c2c6361dda38cc5978f))
* **bots:** add players.bot_profile + surface difficulty in UI badge ([64cf7d1](https://github.com/BMogetta/recess/commit/64cf7d1468e603f3a1ce16571df621220d83c931))
* complete JSON Schema coverage for all game-server endpoints ([e53b48b](https://github.com/BMogetta/recess/commit/e53b48bf44b3dc3d4633db43d1adc42e0678d02d))
* **devtools:** scenario picker panel for the in-app debug tools ([03be399](https://github.com/BMogetta/recess/commit/03be399eb0270bcdd78f720e4a92259d4c4b33ad))
* enable audio settings UI ([0c64041](https://github.com/BMogetta/recess/commit/0c640411bc4f0e57f72cbab3e6b88f3d17dc6bc1))
* enable friends-only DMs setting ([09d09d7](https://github.com/BMogetta/recess/commit/09d09d7793f72872d7bebc7a42be384f3e203ed8))
* **engine:** move response as ack, remove polling, add ended_by to WS ([d0245d5](https://github.com/BMogetta/recess/commit/d0245d51a527bc2e73ddbb977231e3cc2b58c1fe))
* expand admin panel with moderation, bans, and rooms tabs ([5e1a684](https://github.com/BMogetta/recess/commit/5e1a6843ced39a6f71af44ad3a4c3c2256fc218f))
* friends system, DM inbox, and global presence ([537d358](https://github.com/BMogetta/recess/commit/537d358d1985404382e4cef56ea50b9e633f4a31))
* frontend domain migration, notifications UI, and game bugfixes ([059b814](https://github.com/BMogetta/recess/commit/059b81459c75182a4d267fbf0e247089d42c98d5))
* **frontend:** add @unleash/proxy-client-react + FlagProvider (4.1) ([2e59694](https://github.com/BMogetta/recess/commit/2e596946f4b65106160b9b5d25d0ffc673753617))
* **frontend:** add useCapability hook for server-computed capabilities (4.2) ([c4c3851](https://github.com/BMogetta/recess/commit/c4c38517be9ba475840a7be235d03a0499f66d9a))
* **frontend:** admin-only devtools panel in prod builds (4.6) ([7a33e97](https://github.com/BMogetta/recess/commit/7a33e97a005f35d5c699b463a3ac4bbece2e522e))
* **frontend:** broadcast banner stack + fix moderation tab null.filter ([a005db3](https://github.com/BMogetta/recess/commit/a005db3e02c9d929176725aabb2cef6a307fe508))
* **frontend:** chat + achievements UI gates on feature flags (4.5) ([3755d92](https://github.com/BMogetta/recess/commit/3755d92bae04a74836a729f6d593081733fb0799))
* **frontend:** in-game BOT badge on opponent surfaces ([a8b58b6](https://github.com/BMogetta/recess/commit/a8b58b612f57e990fa366fc8f065d69b889b7c53))
* **frontend:** maintenance banner gated on maintenance-mode flag (4.3) ([1389f0e](https://github.com/BMogetta/recess/commit/1389f0e803b3557104958edf7a1dedf94bab9901))
* **frontend:** useEnabledGames hook filters lobby by per-game flags (4.4) ([79565a0](https://github.com/BMogetta/recess/commit/79565a09a9565ce1a18ed8a53381cbe267c0859e))
* game replay support, active session detection, navigation guards ([c6a3e69](https://github.com/BMogetta/recess/commit/c6a3e6985c65bdb04c79110d37cb920e6b6c7b26))
* **game:** rebrand Love Letter to Root Access ([b49db78](https://github.com/BMogetta/recess/commit/b49db78a5a02e8b0e9da0873aca0978b29aa6a90))
* **i18n:** add i18next infrastructure with en/es locales ([c7200ac](https://github.com/BMogetta/recess/commit/c7200acce01464808f8197b8882b0d16bdf939f0))
* **i18n:** translate notifications, friends, and lobby components ([f29edaf](https://github.com/BMogetta/recess/commit/f29edaf9a7a90aad3d4e5e825774634adf66cf87))
* **i18n:** translate room, game, tictactoe, and rootaccess components ([5f833c9](https://github.com/BMogetta/recess/commit/5f833c9be4c8693bf65b60cc0147266a78f634de))
* **i18n:** translate ui, auth, and profile components ([6e7aa62](https://github.com/BMogetta/recess/commit/6e7aa62895a2ceb9ebe9d659d4564c1466a95f8c))
* implement JWT refresh token rotation with server-side revocation ([357940b](https://github.com/BMogetta/recess/commit/357940b3de5beb1c5328f6d8f72ba5e1635b8c0f))
* integrate card animation kit into loveletter game ([aef3a95](https://github.com/BMogetta/recess/commit/aef3a95ecca22e7f4b4c9073574aa61f57bae270))
* **k8s:** frontend on go-service chart + document phase 5.5 ([d541883](https://github.com/BMogetta/recess/commit/d541883e2f1cc75b9f7e8335aa0d5bdc5004b5af))
* **leaderboard:** filter bots by default, opt-in toggle + BOT badges ([beb4638](https://github.com/BMogetta/recess/commit/beb4638c2c3a191781efe4b86046a6ed675df99e))
* **pagination:** add limit/offset to rooms, notifications, and messages ([ae13032](https://github.com/BMogetta/recess/commit/ae13032b3b5b4070562cc2be31cb2abf2550ae14))
* parallel e2e with per-project player pools (11 test players) ([482c3fa](https://github.com/BMogetta/recess/commit/482c3faeed02ad738948263cd5fa99b9ec630852))
* postgres and grafana mcp ([4416cc4](https://github.com/BMogetta/recess/commit/4416cc4857a01fa6dd68e7d1b1f0983ec6189cc1))
* **profile:** BOT badge on profile page + enriched identity in PlayerProfile ([5cd6460](https://github.com/BMogetta/recess/commit/5cd6460e14af343dc0a48f6680a0f6a8dc9fbd4d))
* **profile:** enrich match history with opponent identity ([1906f7c](https://github.com/BMogetta/recess/commit/1906f7cff4f94c7b30583d2aefcc091754a42e36))
* **ranked:** remove rematch in ranked, offer back-to-queue instead ([2b16e14](https://github.com/BMogetta/recess/commit/2b16e145db852e6602317a47c75402caf391dfe3))
* replace swagger pipeline with JSON Schema shared types ([6104f88](https://github.com/BMogetta/recess/commit/6104f88cac6949b2f648813222104e6e5ac0e3cc))
* **replay:** resolve opponent usernames via room participants ([f5e539d](https://github.com/BMogetta/recess/commit/f5e539dec665bb201fb39869de36de95b959e8bd))
* **rootaccess:** aesthetic pass + central discard pile ([e2d8166](https://github.com/BMogetta/recess/commit/e2d816644fc553c7013b029cc6fae7fb074d3d37))
* self-host Google Fonts, remove external dependency ([f4ec59a](https://github.com/BMogetta/recess/commit/f4ec59a5512049b31bfa95e75187fe49f6637b82))
* **sfx:** add card, chip, and dice sound categories ([3bf29ab](https://github.com/BMogetta/recess/commit/3bf29ab2b20c58338642f27cddc2bd31ecf8eee8))
* **sfx:** support multi-variant sounds with random anti-repetition ([f9b55c7](https://github.com/BMogetta/recess/commit/f9b55c70b8968083e45b5af0a92761c634eeb1ae))
* **sfx:** wire up sound effects across game and UI ([854a63e](https://github.com/BMogetta/recess/commit/854a63e3d13d731331d52e80283c28318f4abcbe))
* turn notifications when tab is hidden ([729818b](https://github.com/BMogetta/recess/commit/729818b636dc340be910e6a8d6d905c019aa7c62))
* turn timer, pause/resume fixes, Loki dashboard, and cleanup ([f67278c](https://github.com/BMogetta/recess/commit/f67278c1cd71d9b98672d808625a3d51b65ba61d))
* **ui:** add build version badge, surface phase label ([e019d52](https://github.com/BMogetta/recess/commit/e019d52662c3b1195f6e0b0cdc003ad32416d09f))
* **ui:** add game rules modal and hints framework ([9753b8b](https://github.com/BMogetta/recess/commit/9753b8bd8a5410d4086dc3278c0cb7c8dc648fe7))
* ws-gateway tests, shadow key pattern, and infra cleanup ([f7d0b6e](https://github.com/BMogetta/recess/commit/f7d0b6ef58d2a27ff56812ed4b00f1f618e257bc))
* **ws:** unify dual WebSocket connections into single GatewaySocket ([e78114a](https://github.com/BMogetta/recess/commit/e78114ab36498dc9a4ab18da05ae2a15d8c5b1dd))


### Bug Fixes

* **build:** cross-compile Go binaries with GOARCH, drop amd64 target ([6288399](https://github.com/BMogetta/recess/commit/6288399b194fb04d95709b513e58957deaa2368a))
* center login page, OAuth popup flow, and logout redirect ([3a8ec85](https://github.com/BMogetta/recess/commit/3a8ec854597d59bf82a7eff22d8349415151a22c))
* CSP inline scripts, otel strip prefix, rating schema, leaderboard API ([0bbcad8](https://github.com/BMogetta/recess/commit/0bbcad848e607db6d24f8d35316901c8c23a7714))
* **css:** remove all !important overrides using specificity ([480756f](https://github.com/BMogetta/recess/commit/480756f58a9c9a34baf3d118b8b54b01bc50ae0c))
* design system audit, DM fixes, and styling guidelines ([3ad2d4b](https://github.com/BMogetta/recess/commit/3ad2d4b0b6b372dee5d48f69d4e35f9a78e927c6))
* **devtools:** give WsDevtools event list a min-height fallback ([0b175ee](https://github.com/BMogetta/recess/commit/0b175ee0b808fb9fecc89b8855a0d55e787977ee))
* e2e backend fixes — empty body, spectator loading, presence offline ([e9d177b](https://github.com/BMogetta/recess/commit/e9d177b776516af3caa5b83b0cb0332f7a0f54de))
* e2e test fixes for chat, settings, spectator, bot specs (26→45 passing) ([2d08763](https://github.com/BMogetta/recess/commit/2d08763c74fccfae1a1fc7f3b89c848f5bc21186))
* **frontend:** clear biome a11y errors (aria-hidden on icons, roles, semantic buttons) ([e6ca4fa](https://github.com/BMogetta/recess/commit/e6ca4fa56f067ea75bbf7504dc0e52c5027ab22e))
* **frontend:** game selector visible with 1 game + refresh on flag change ([99ed25e](https://github.com/BMogetta/recess/commit/99ed25ecdc6954600c35abbeb29a1504277f2fab))
* **frontend:** override protobufjs &gt;=7.5.5 for GHSA-xq3m-2v4x-88gg ([afe8085](https://github.com/BMogetta/recess/commit/afe80852e34867c7f363701423fc7283bff1c280))
* **frontend:** pin nginx:alpine to the multi-arch index, not an amd64-only digest ([6a9313b](https://github.com/BMogetta/recess/commit/6a9313bc45b3be5a08f4f2bdb3ae203a50093855))
* **frontend:** stop toolbar from collapsing WsDevtools event list ([999ad5b](https://github.com/BMogetta/recess/commit/999ad5b17cd4ec37236c6c5847c065a91ef4dd03))
* **frontend:** type GAME_RENDERERS as Partial for runtime-correct lookup ([d79bda2](https://github.com/BMogetta/recess/commit/d79bda25ea7e5c3a13ed3069ffbcc8f61cfc9eca))
* **frontend:** wrap forEach callbacks in blocks (biome useIterableCallbackReturn) ([cf1f8b1](https://github.com/BMogetta/recess/commit/cf1f8b1eb27fa03bb5ca44a41ebd50d7b12d0dee))
* **game-server:** allow surrender while session is paused; map ErrSuspended ([e2d8166](https://github.com/BMogetta/recess/commit/e2d816644fc553c7013b029cc6fae7fb074d3d37))
* **game-server:** use isBot() store fallback in ready and rematch flows ([33f037a](https://github.com/BMogetta/recess/commit/33f037a6dbd64260ff764524e580c03c05ee5815))
* Game.tsx move mutation race condition and SessionHistory TS errors ([0d54a7d](https://github.com/BMogetta/recess/commit/0d54a7d0253faa47e9cfe90474909a27c3bbff32))
* global maintenance toast + route /achievements/definitions to user-service ([d235b4e](https://github.com/BMogetta/recess/commit/d235b4eb230595e883f7fe2cd36d304e937d2ddd))
* harden Docker with non-root users, resource limits, and log rotation ([b80d9dd](https://github.com/BMogetta/recess/commit/b80d9dd44861fbacc17d82c17f798ed86a48249d))
* **lint:** add type=button, disable useTopLevelRegex, fix mechanical lint errors ([7aaab7d](https://github.com/BMogetta/recess/commit/7aaab7d566634215a455fee6f6dbe484651dee94))
* move cache invalidation to onSettled and fix markRead spam ([5a331e6](https://github.com/BMogetta/recess/commit/5a331e6e6a9822ad777d03c7076ece1f0e7c4718))
* notification accept creates friendship + panel auto-clear bug ([feda800](https://github.com/BMogetta/recess/commit/feda800ac7f203bfeb3eef82a045d1b2090405de))
* OWASP quick fixes — recoverer, auth logging, reflection, devtools, cosign ([43da204](https://github.com/BMogetta/recess/commit/43da2043503c4140b37fcaf54498d8ece06d4884))
* **rating:** add ResultID to GameSessionFinished event ([505c085](https://github.com/BMogetta/recess/commit/505c0851c399510eaa5abac370c6544752f7846e))
* **rating:** add ResultID to GameSessionFinished event ([667d7fc](https://github.com/BMogetta/recess/commit/667d7fc2c145c3e9574940963f27f107189ebb07))
* resolve e2e test failures (9/55 → 36/36 passing) ([627d39e](https://github.com/BMogetta/recess/commit/627d39ef8f406ce38669b48c1197a9d2c1bd386f))
* **rootaccess:** allow ping/target cards when no valid targets exist ([45c8b71](https://github.com/BMogetta/recess/commit/45c8b71c4f71ea9d982ad2efed625ad6fe9757d7))
* **rootaccess:** debugger modal handles duplicate choices ([2e24933](https://github.com/BMogetta/recess/commit/2e24933bf4535ec64c503041a1a2eeb5b594b719))
* **rootaccess:** recover UI when card fly-out animation hangs ([cbf6ab3](https://github.com/BMogetta/recess/commit/cbf6ab394629beb1d347bca6796206585d977229))
* security and infra hardening across all services ([2ce18f1](https://github.com/BMogetta/recess/commit/2ce18f11ecfd413c8d8cd4f1ede71fd00c80af67))
* **telemetry:** stop propagating traceparent to cross-origin fetches ([a9230c8](https://github.com/BMogetta/recess/commit/a9230c8d3c4ed366eb14c850d019275bc2585854))
* **test:** remove unused import in hints test ([3efb2fe](https://github.com/BMogetta/recess/commit/3efb2fe91b72cc9017b26e013126ac5af82673d9))
* type all WebSocket event payloads, remove TODO unknowns ([f12fb8e](https://github.com/BMogetta/recess/commit/f12fb8e725fb8e31523011895a1e17d41b8c3ad6))
* **ws-gateway:** cancel listener goroutines when channels empty ([a0300de](https://github.com/BMogetta/recess/commit/a0300de3559d4279266389209d803756dce32958))
* **ws-gateway:** spectator WS always rejected + count never broadcast ([6e8a2eb](https://github.com/BMogetta/recess/commit/6e8a2eb38871b6e66b0389364d4f56e8d3d2ad76))


### Performance

* reduce turn timeout to 5s in test mode ([c4f83b9](https://github.com/BMogetta/recess/commit/c4f83b9f7f9a7cf59451b5ef6370c108068a6465))


### Refactors

* **achievements:** route names and descriptions through i18n keys ([74c017d](https://github.com/BMogetta/recess/commit/74c017d9067c5c83d694f4e3798460449fb1385e))
* add .btn-sm class, replace 13 inline button styles ([074b110](https://github.com/BMogetta/recess/commit/074b1103a6cfc0548a97d24d491cecb7b4666dd1))
* audit e2e tests — remove 13 redundant, optimize setup, parallelize ([2ccb24b](https://github.com/BMogetta/recess/commit/2ccb24b1116888057e0a9fd9a8ff7715e00b9fb7))
* conditionally render data-testid via testId() helper ([805d38c](https://github.com/BMogetta/recess/commit/805d38ccd7a9b2506168d5e62e3cb6eb97395cbb))
* consolidate to single Zod source, add SchemaError, document setup ([f411507](https://github.com/BMogetta/recess/commit/f41150744ca3df30cbe529c193b7849dccd25a86))
* **flags:** rename ranked-matchmaking-disabled → ranked-matchmaking-enabled ([6f1e99b](https://github.com/BMogetta/recess/commit/6f1e99b955905909cd5ad7fb68ce24c1daba067e))
* **frontend:** centralize socket status and presence in Zustand store ([223e8da](https://github.com/BMogetta/recess/commit/223e8da8c98b262f5bf7b5295732b1b606cf8aef))
* **frontend:** compact in-game chrome, reusable Dropdown, avatar menu ([23f0d22](https://github.com/BMogetta/recess/commit/23f0d221a3c5157276ba797f7d3a5be541f1b068))
* **frontend:** eliminate pages/, reorganize devtools and errors ([e810597](https://github.com/BMogetta/recess/commit/e81059733382b11850a90011001ccf3cce5703e2))
* **frontend:** migrate room view, ownerId, settings to useRoomStore ([e54384a](https://github.com/BMogetta/recess/commit/e54384abf2289606af3986890bdeb36c43912f69))
* **frontend:** reorganize pages into features, extract error screens ([09e0a7f](https://github.com/BMogetta/recess/commit/09e0a7fe9d99b8ced73bc08abb5baa91fc342d57))
* **frontend:** single global SystemBanner for app-wide flag states ([db4dd83](https://github.com/BMogetta/recess/commit/db4dd83cd874e6d8be4ba9152610d2aca2cd7aba))
* **frontend:** split monolithic useAppStore into 5 focused stores ([070df8e](https://github.com/BMogetta/recess/commit/070df8e6e1306672f83fa8fdced029a8338f5ae8))
* rebrand TableForge → Recess ([a9cfab0](https://github.com/BMogetta/recess/commit/a9cfab0491e2afaf35196666b541a9e0c4801e8a))
* redesign Room layout with toolbar + popovers ([999f7a2](https://github.com/BMogetta/recess/commit/999f7a288832f780a482d6c74935c0034aa3f56f))
* remove duplicate types from api.ts, use Zod as source ([7b7cf19](https://github.com/BMogetta/recess/commit/7b7cf199a9e9ba4b7a7ff71896e99cfeb9dc7714))
* replace log with slog in shared, add profile component tests ([3b0f03f](https://github.com/BMogetta/recess/commit/3b0f03f23a6116883d750f5bef11efc4c7eb1b26))
* **replay:** delegate rendering to GAME_RENDERERS registry ([8bd8bf6](https://github.com/BMogetta/recess/commit/8bd8bf635bb5f27d9b15c55486b0ad7c5511ba06))
* **rules-modal:** drop Root Access CardName leak ([2d133ac](https://github.com/BMogetta/recess/commit/2d133ac7d507da0671290bfccfecd70cbda244a9))
* standardize env var access (backend + frontend) ([10c5413](https://github.com/BMogetta/recess/commit/10c5413d20cd8ed598a3f35fc1619598b37622e8))
* standardize env var access (backend + frontend) ([d63b9a3](https://github.com/BMogetta/recess/commit/d63b9a304f9ab2c8959b4baa9457b3b2f7cd6d33))
* use testAttr helper for data-socket-status ([920ad4f](https://github.com/BMogetta/recess/commit/920ad4fabdf88a3c7e795e0ed83e55551b6a3b0c))


### Documentation

* finish tableforge→recess rebrand across docs and locales ([845af24](https://github.com/BMogetta/recess/commit/845af248cb0b01f899fb1319518273c32985d5f6))
