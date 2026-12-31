# Design: single-player rooms

Status: steps 1 (#779, backend core), 2 (#780, idle solo sessions), 3
(#781, stats), 4 (#782, lobby and room page) and 5 (#783, game page and
summary) of the [rollout](#rollout) implemented; the other steps are design.
Tracking issue: #762. Notes marked "Implemented:" record where the code
settled a detail this design left open.
Implementation issues: see [Rollout](#rollout).

Every game today needs at least two seats, and the lobby, room and session
flows assume more than one player. Upcoming designs (a roll-and-write game
with a solo mode, where one player plays alone with its own end and scoring
rules) need a room that one person can create, start and finish alone. This
document answers each open point with a recommendation based on the code as
it is today. Practical costs are listed separately from the reasons, and do
not drive the pick.

Terms used below:

- **Solo session**: a session that started with exactly one seat, played by
  one human against the game, under the game's solo rules.
- **Table**: any session with two or more seats (humans, bots or both). A
  game "against bots" is a table.

## Summary of recommendations

| Point | Recommendation |
|---|---|
| Declaring solo support | New optional interface `engine.SoloGame`. `MinPlayers()` keeps meaning "minimum for a table" and stays at 2 or more. |
| Creating a solo room | Explicit choice at creation (`solo: true` on `POST /rooms`), only for games that implement `SoloGame`. The room gets `max_players = 1`. |
| Starting | One seat is enough only in a solo room. The session is marked `solo` in a new `game_sessions.solo` column. |
| Lobby list | Solo rooms never appear in the open rooms list. |
| Privacy and spectators | `room_visibility` defaults to `private`, `allow_spectators` stays `no`. The owner may open both; the #716 spectator rules apply unchanged. |
| Turn timers | No turn timer in a solo session. An idle solo session is ended by the platform after a fixed idle time, as a defeat. |
| Pause | Refused in solo, server side (nothing to pause without a timer, and a pause must not hold a run open past the idle expiry). |
| Surrender | Ends the session with the game's abandoned solo result (a defeat). Never goes through `Withdrawer`. |
| Rematch | Works as today; one vote starts the next session. The button reads "Play again". |
| Summary | The existing team result path: outcome headline, score, the game's own body. No rating line. |
| Results | A solo session records a team result (`team_outcome`, `team_score`, `team_max_score`), like a cooperative session with one player. |
| Ratings | Never rated. |
| Achievements | Count toward games played (global and per game). Never a win, a loss or a streak change (the `win_streak` rule learns to ignore a surrender in a session against the game). Solo specific achievements are possible later from the `solo` flag. |
| Stats | Solo plays are counted apart from table play: they never enter win, loss or win rate totals. Per game: solo plays and best solo score. |
| Event | `game.session.finished` gains `solo: true` (additive within version 1), and carries `cooperative: true` plus `team` as for a cooperative session. |
| Ranked | Excluded, enforced in game-server. |
| Bots | A solo room has no free seat, so no bots. "Against bots" stays a table with competitive rules. |

## Current behaviour this design builds on

Facts from the code, so the recommendations below can be checked.

- `engine.Game` declares `MinPlayers()` and `MaxPlayers()`. Every registered
  game returns 2 or more for `MinPlayers()` (Tic-tac-toe, Borderwatch and
  Central Yard 2 to 2, Root Access and Containment Protocol 2 to 5).
- `lobby.CreateRoom` stores `rooms.max_players = game.MaxPlayers()`; the
  column exists per room. Joins and bot seats go through
  `AddPlayerToRoomNextSeat`, which refuses a full room under a row lock
  (`ErrSeatRoomFull`).
- `lobby.StartGame` refuses a start with fewer than `game.MinPlayers()`
  seats, refuses a ranked start of a cooperative game
  (`ErrCooperativeRanked`), resolves the turn timeout from `game_configs`
  (always a value: the room's timeout clamped, or the game default) and
  creates the session in one transaction. `POST /rooms/{id}/start` always
  starts in casual mode; only match-service starts ranked sessions, through
  gRPC `StartSession`.
- The room page clamps the minimum on its own:
  `Math.max(2, gameInfo?.min_players ?? 2)` in `features/room/Room.tsx`.
- `engine.CooperativeGame` already models "the players against the game":
  `IsOver` returns `engine.CooperativeResult(outcome, score, maxScore)`,
  `AbandonedResult` is recorded when the platform ends the session itself
  (surrender, ready timeout). The platform stores the team columns on
  `game_results` (migration 014), gives every player the `cooperative`
  outcome (or `forfeit` to the one who surrendered), never rates the session
  and refuses to start it ranked.
- `engine.Withdrawer` (competitive games of three or more): a surrender
  removes the player and the game goes on; its `IsOver` "must report the end
  once a single player is left". A competitive game that also had a
  one-player mode could not tell "started alone" from "everyone else left"
  through the player count alone.
- `game.session.finished` (`shared/events`, contract in `shared/contracts.md`)
  is consumed by three groups and no other service:
  - rating-service: skips anything not `ranked`, aborted
    (`ready_timeout`, `admin`) or cooperative (`IsCooperative()`, which is
    also true when `team` is set or any player has the `cooperative`
    outcome), and sessions with fewer than two players.
  - user-service: achievement progress for every player of every session
    that is not aborted. `games_played` counts any outcome; `games_won` only
    `win`; `win_streak` resets on anything but `win` and `cooperative`.
  - match-service: clears each player's `queue:in_session` guard, and keeps
    no-show counts for `ranked` sessions only.
- Player stats are computed by game-server from `game_result_players`
  (`GetPlayerStats`, `ListPlayerGameStats`). `cooperative` rows count as
  played but never as decided in the per game stats, so they do not move
  that win rate or the streaks; `forfeit` rows count as decided. The profile
  header's global win rate is different: it divides `wins` by `total_games`
  (`Profile.tsx`), so cooperative plays already lower it today.
- `normalizeCooperative` strips the team result from any game that does not
  implement `CooperativeGame` and logs an error; such a result then goes
  through the competitive branch of `buildGameResultParams`.
- Turn timers are Asynq tasks armed per turn (`timer:turn`). On expiry the
  game's `TurnTimeoutHandler.TimeoutMove` is applied for the current player.
  A session with no `turn_timeout_secs` arms no timer (`Schedule` returns,
  `ListSessionsNeedingTimer` skips it) and the frontend `TurnTimer` hides.
- game-server has no presence signal: ws-gateway owns presence, and the
  `player_disconnected` session event type is declared but never emitted.
  There is no abandonment rule beyond surrender and the ready handshake.
- Pause and resume need a vote from every human still in the session; with
  one human, one vote pauses. A paused session has no expiry.
- Rematch: when every seated player voted (bots vote automatically), the
  room goes back to `waiting` and `StartRematch` starts the next game for
  the room, whoever cast the last vote (no owner check; it only starts a
  casual rematch). Ranked sessions refuse rematch. Finished rooms are soft-deleted
  by the reaper after 10 minutes.
- `ListWaitingRooms` lists every waiting room, private ones with the code
  redacted. The lobby's open rooms list has no filters today.
- Spectators (#716, "Spectator rules" in `docs/security.md`): admitted only
  when `allow_spectators` is `yes`, the room is not ranked, no seated player
  is in a block with the viewer, and the room is public or the viewer is a
  friend of a seated player.
- Ranked: match-service pairs two players and calls `CreateRankedRoom`,
  which seats exactly two and sets `session_mode = ranked`.
- The match summary (`MatchSummary.tsx`) already renders a team result
  headline (`victory`, `defeat`, `completed`) and the game's own body;
  `useRatingChange` is enabled only for finished ranked sessions the viewer
  played.
- Profile match history (`ListPlayerMatches`) shows the first other seated
  player as the opponent; with no other player it shows "Unknown" (after
  "with" for a team result).
- The player facing copy assumes others: team outcomes read "Team victory"
  and "Team defeat", and the surrender confirmation says "Your opponent
  wins."
- Room chat is for participants only: chat-service refuses spectators for
  sending, history and reports.

## 1. How a game declares solo support

**Recommendation.** Add an optional engine interface:

```go
// SoloGame is an optional interface for a game that one player can play
// alone against the game, under its solo rules. The lobby then offers a
// solo room for it. A solo session starts with exactly one player (Init
// gets a one-element slice: that is how the game knows it runs solo), its
// IsOver must return engine.CooperativeResult, and it is never rated or
// ranked.
//
// SoloAbandonedResult returns the result the platform records when it
// ends a solo session itself (a surrender, an idle expiry, a ready
// timeout). The outcome should be TeamDefeat.
type SoloGame interface {
    SoloAbandonedResult(state GameState) TeamResult
}
```

`MinPlayers()` keeps its meaning, the minimum for a table, and must stay at 2
or more: add a registry test that fails on a game returning less than 2.

Reasons:

- Solo is a different mode with its own rules and its own kind of result
  (against the game, not against players), not a smaller table. The engine
  already expresses "against the game" with `CooperativeGame` and the team
  result; a solo run maps onto it exactly (the target game ends in defeat on
  collapse, or completes with a score).
- Lowering `MinPlayers()` to 1 would let any table start with one seat and
  record a competitive result with the lone player as winner, and would
  collide with the `Withdrawer` contract (a competitive game must end once a
  single player is left).
- An interface is how every other capability is declared (`Withdrawer`,
  `CooperativeGame`, `SettingsInitializer`, `TurnTimeoutHandler`), so the
  platform can check it with a type assertion, list it in `GET /games` and
  refuse solo for every game that lacks it.
- A game that is both `SoloGame` and `Withdrawer` records solo in its state
  at `Init`: the `Withdrawer` rule "report the end once a single player is
  left" does not apply to a solo session (a solo surrender never withdraws,
  see section 4). The `Withdrawer` comment is amended in the same PR.
- A cooperative game that adds solo implements `SoloAbandonedResult` too
  (usually delegating to `AbandonedResult`); nothing else changes for it.

Not recommended: a game-level "solo mode" lobby setting. Whether the session
is solo is decided by the room, at creation (next section), and the game
learns it from the player count in `Init`, so a setting would only duplicate
that and could disagree with it.

**Simultaneous turns (#761).** Nothing here depends on turn order. A solo
session in a simultaneous phase has one pending player; its commit closes the
phase and reveals at once. The per-player timers of a phase follow the solo
timer rule below (none).

## 2. Room creation and start with one seat

**Recommendation.** Solo is chosen when the room is created:

- `POST /api/v1/rooms` accepts an optional `solo` boolean
  (`create_room.request.json`). With `solo: true`, game-server refuses a
  game that does not implement `SoloGame` (400) and creates the room with
  `max_players = 1`. `turn_timeout_secs` is ignored for a solo room (see
  timers).
- `StartGame` accepts one seat when the room's `max_players` is 1 and the
  game implements `SoloGame`; otherwise `MinPlayers()` applies as today. It
  sets `solo = true` on the new session and creates it with no turn timeout.
- A ranked start of a solo room is refused with a new `ErrSoloRanked`
  (unreachable from match-service, which seats two, but enforced like
  `ErrCooperativeRanked`, and mapped to `FailedPrecondition` in the gRPC
  `StartSession` handler as that error is).
- The game declares nothing about first movers for solo: with one player the
  first mover resolution already returns seat 0.

Implemented: `lobby.CreateSoloRoom` creates the room (`ErrSoloNotSupported`
for a game without `SoloGame`), and `StartGame` creates the session through
a separate `store.CreateSoloGameSession` (casual, no turn timeout,
`solo = true`), so `CreateGameSession` and its callers are unchanged.

Reasons:

- `rooms.max_players` already exists per room and every seat insert already
  respects it, so a capacity of 1 makes joins by code and bot seats fail with
  the existing errors (`room is full`; a bot for a game without a bot
  adapter is refused even earlier). No new room column, no new checks.
- Deciding at creation keeps the room's purpose honest from the start: a room
  that will be played alone is never listed or joinable, and an owner waiting
  for friends cannot start a solo run by accident with the Start button.
- The session column makes "solo" a fact of the session, readable by the
  runtime (surrender, timers, finish), the finished event and the stats
  queries without re-deriving it from the room, which the reaper
  soft-deletes.

Practical cost: a player who opened a table and gave up waiting creates a new
solo room (one click). Converting a waiting table into a solo room is not
offered.

## 3. Lobby listing, privacy and spectators

**Recommendation.**

- `ListWaitingRooms` and `CountWaitingRooms` exclude rooms with
  `max_players = 1`. A solo room has nothing to join, so it never belongs in
  the open rooms list.
- `CreateRoom` overrides two defaults for a solo room: `room_visibility`
  becomes `private`; `allow_spectators` keeps its platform default `no`.
  Implemented: `allow_spectators` is set to `no` for a solo room even when
  a game declares another default through `LobbySettingsProvider`. The
  owner may still open it.
- The owner may still change both. They keep their current meaning for
  spectators (#716): with `allow_spectators = yes`, a public solo room can be
  watched by anyone with the link or from the friends panel, a private one
  only by friends through a shared link. No spectator rule changes.
- The room page relabels the visibility setting for a solo room (it no longer
  decides lobby listing, only who may watch), and hides the invite code and
  the bot controls (no free seat).

Reasons: listing is about joining; visibility and spectators are about
watching, and watching a friend's solo run is a reasonable social feature
that the existing rules already make safe. Defaults stay closed because the
player chose to play alone.

## 4. Turn timers and abandonment

**Recommendation.**

- A solo session has no turn timer: `StartGame` creates it with
  `turn_timeout_secs` empty, so nothing is armed per turn and no
  `TimeoutMove` ever plays for the player. The same holds for per-player
  timers in a simultaneous phase (#761).
- Pause is refused in a solo session: `VotePause` returns a new error
  (implemented as `runtime.ErrSoloPause`, `409` on
  `POST /sessions/{id}/pause`) and
  the frontend hides the button. Today one vote suspends a one-player
  session, a suspended session never expires, and resume does not touch
  `last_move_at`; so a pause would either keep the run open forever (if the
  idle loop skips suspended sessions, as every session loop does today) or
  get it expired right after a resume. With no timer there is nothing to
  pause anyway.
- An idle solo session is ended by the platform: a runtime loop in
  game-server (like `RunOutboxRelay`, safe on every replica because the
  finish is one transaction that fails on an already finished session) ends
  each unfinished solo session whose last move is older than a fixed idle
  time (24 hours, `SOLO_IDLE_EXPIRY` through `shared/config`). It records
  `SoloAbandonedResult` with `ended_by = timeout` and the `cooperative`
  outcome, publishes `game.session.finished` through the outbox and
  broadcasts `game_over`, like every other finish path.
  Implemented: `Service.RunSoloIdleExpiry`, every 5 minutes on every
  replica. The finish is `store.FinishIdleSoloSession`, one compare-and-set
  that also re-checks the last move against the cutoff, so a move that
  lands between the listing and the finish keeps the run open.
  `SOLO_IDLE_EXPIRY` is a Go duration (`config.EnvDuration`).
- The ready handshake stays. A ready timeout in a solo session records
  `SoloAbandonedResult` (as `cooperativeReadyTimeout` does for cooperative
  games), so the result shape stays a team result; it is `ready_timeout`, an
  aborted session that consumers skip.

Reasons:

- The turn timer exists so that the other players are not kept waiting. In a
  solo session nobody waits, so a per-turn deadline only plays moves for a
  player who stepped away and pushes the run toward a loss they did not
  choose.
- Pausing on disconnect would need a presence signal from ws-gateway that
  game-server does not have today; without a turn timer there is nothing to
  pause, so that signal is not needed.
- A session must not stay open forever: it keeps the player "in an active
  game" (`IsPlayerInActiveRoom`), and an open session holds a room, its
  state and its timers. A long idle expiry ends only truly abandoned runs and
  leaves every normal break alone. A periodic query is preferred over a
  per-move Asynq task: it costs no enqueue per move, survives a Valkey loss
  and matches the outbox relay pattern.
- Recording the expiry as a defeat (not as an aborted session) matches what a
  surrender records: the run was started and not finished. `timeout` is an
  existing `ended_by` value, so no contract value is added.

Practical cost: a new background loop and one config value.

**Surrender.** `Surrender` checks for a solo session before the `Withdrawer`
branch and ends the session with `SoloAbandonedResult`, `ended_by = forfeit`,
the player's outcome `forfeit` and `surrendered_player_ids` listing them, as a
cooperative surrender does today. This keeps the contract statement "every
surrendered player has the `forfeit` outcome" true.

## 5. Rematch

**Recommendation.** Keep the rematch flow. With one seated player, one vote is
every vote, so the room returns to `waiting` and `StartRematch` starts the next
solo session at once (it has no owner check, and the solo room has finished a game). The
frontend labels the button "Play again" in a solo session instead of the
vote count ("1/1"). `first_mover_policy`, `first_mover_seat` and
`rematch_first_mover_policy` are hidden in a solo room.

Reason: the rematch path already does the right thing for one player; only
the wording is wrong. The 10 minute window before the reaper soft-deletes a
finished room applies as for any room.

## 6. End of match summary

**Recommendation.** No new summary path. The game returns a team result, so
`MatchSummary` shows the team outcome headline (`victory`, `defeat`,
`completed`), the score and the game's own body and reason from
`GAME_SUMMARIES`. Solo score tiers (for example badge labels by score) go in
the game's entry in `GAME_TEAM_RATINGS`, the same hook cooperative games use;
the hook takes only `(score, maxScore)`, so it gains a `solo` argument for a
game that has both cooperative and solo tiers.

The copy must stop assuming a team or an opponent in a solo run: the outcome
headline and status line (not "Team victory"), the surrender confirmation
(no "your opponent wins") and the match history line (no "with Unknown").
`useRatingChange` stays disabled because a solo session is never ranked, so
the rating line never shows. A "personal best" line can be added once the
solo stats below exist (it reads the best solo score of the game).

Reason: the cooperative work (#705 and earlier) already built a summary for a
result against the game; a solo run is that result with one player.

## 7. Stats, achievements and ratings

### Result shape

A solo session records a team result: `game_results.team_outcome`,
`team_score`, `team_max_score`, no winner, `is_draw = false`, and the player's
outcome `cooperative` (`forfeit` after a surrender). `normalizeCooperative`
(implemented as `normalizeTeamResult`, which takes the session) becomes solo
aware: for a solo session it keeps the team result even when the
game is not a `CooperativeGame` (today it would strip it and record the run
as a loss with `ended_by` win), and a solo session whose game returns no team
result is recorded as `SoloAbandonedResult` and logged as an error, as a
cooperative game is today.

Reasons: no new outcome value, no change to the `game_result_players` CHECK
constraint, and every consumer already handles this shape (no rating, no
win or loss), with one exception below (`win_streak` and a surrender).

Gotcha for game authors: the team columns are all set or all empty
(`game_results_team_columns_check`), so a solo game must report a
`max_score`. A game without a natural maximum reports its theoretical one.

### Ratings

Never rated. rating-service already skips the session three times over
(casual mode, `IsCooperative()`, fewer than two players). No rating-service
change is needed; a test with a solo event documents it.

### Achievements

A solo session counts toward `games_played` and the game's own "played"
achievements, and never toward `games_won`. `win_streak` already leaves the
streak alone for the `cooperative` outcome, but resets it on `forfeit`, so a
solo surrender would reset the player's table win streak. user-service
changes one rule: `win_streak` leaves the streak alone for any outcome of a
session against the game (`IsCooperative()`, which includes solo). This also
stops a cooperative surrender from resetting the streak, which it does today
although `shared/contracts.md` says cooperative sessions leave streaks
alone. An aborted solo session
(ready timeout) counts nothing, as today. Solo specific achievements (for
example "finish a solo run without collapse") can be added per game later by
reading `solo` and `team` from the event.

### Stats

Solo plays must not mix with table play:

- `ListPlayerGameStats` gets a `solo` count and a `best_solo_score` per game.
  `games_played` keeps counting solo runs (they are games played), and solo
  sessions are left out of `wins`, `losses`, `draws`, `forfeits`,
  `cooperative`, `win_rate` and the streaks. Without this, a solo surrender
  (`forfeit`) would count as a decided table game and lower the game's win
  rate.
- `GetPlayerStats` (global totals) keeps counting solo plays in
  `total_games` and leaves them out of `wins`, `losses`, `draws` and
  `forfeits`.
- The profile header's win rate is computed from decided games (`wins`
  over `wins + losses + draws + forfeits`) instead of `total_games`, so solo
  runs (and cooperative games, which skew it today) stop lowering it.
- Profile match history shows "Solo" instead of an opponent for a solo
  session (`solo` on `match_history_entry`).

Implemented: `best_solo_score` is the highest `team_score` of any solo run
of the game, surrendered and expired runs included (their score is the one
reached), and is omitted without a solo run. The profile shows the two solo
figures only for a game with a solo run, and the match history line labels
the outcome without "Team" ("Defeat 31/60").

The queries reach `game_sessions.solo` through `game_results.session_id`.

## 8. Marking solo sessions in `game.session.finished`

**Recommendation.** Add one field to `GameSessionFinished`:

```go
// Solo marks a session one player played alone against the game, under
// the game's solo rules. It comes with Cooperative and Team, so a consumer
// that only knows cooperative sessions handles it correctly, except after
// an admin force-close (EndedByAdmin: aborted, no team, as for a
// cooperative game). Omitted for every other session.
Solo bool `json:"solo,omitempty"`
```

A solo session also sets `cooperative: true` and `team`, and its single
player has the `cooperative` outcome (or `forfeit`). Reword the `cooperative`
field's description in `shared/events` and `shared/contracts.md` from "a
cooperative game" to "a session played against the game: a cooperative game
or a solo session".

Versioning: under "Event versioning rules" in `shared/contracts.md`, adding a
field is safe, so this stays version 1, on the same stream. No field is
renamed, removed or retyped, and no outcome or `ended_by` value is added.
Every current consumer keeps working without a deploy:

| Consumer | With a solo event |
|---|---|
| rating-service | Skipped (casual, cooperative, fewer than two players). |
| user-service | Games played +1; no win or loss. A surrender (`forfeit`) would reset `win_streak` until the rule change above ships with step 1. |
| match-service | Clears a queue guard the player never had (a no-op); no-show tracking skips non-ranked sessions. |

Not recommended: a new `mode` value `solo`. `mode` says how the players were
matched (`casual`, `ranked`); solo is about seats and rules, and a later
feature (a daily solo challenge with a leaderboard) could want both. A
boolean next to `cooperative` keeps the two axes apart and is additive.

## 9. Ranked

**Recommendation.** Excluded. A solo room can never be ranked because
match-service rooms always seat two (`CreateRankedRoom`); a solo-capable
game may still be the ranked game as a two-seat table. game-server enforces
it anyway:
`StartGame` returns `ErrSoloRanked` for a ranked start of a solo room, and the
migration adds a CHECK that a session is never both `solo` and `ranked`. A
competitive leaderboard of solo scores, if ever wanted, is a separate feature
with its own design.

## 10. Bots: true solo versus a game against bots

**Recommendation.** They stay two different things.

| | Solo session | Table against bots |
|---|---|---|
| Seats | 1 (`max_players = 1`) | 2 or more, bots fill seats |
| Rules | the game's solo rules | the table rules |
| Result | team result (against the game) | competitive (win, loss, draw, rank) |
| Stats | solo count, best solo score | wins and losses as today |
| Offered for | games with `SoloGame` | games with a bot adapter |

A solo room has no free seat, so `POST /rooms/{id}/bots` fails (400 when the
game has no bot adapter, otherwise 409 `room is full`), and the room page
hides the bot controls. A game without `SoloGame` still cannot start with one
human; with bots in the other seats it can, as today. When the player leaves
a waiting solo room, `LeaveRoom`
deletes it (no human left), as today.

## Frontend

- **Lobby**: games with `solo: true` in `GET /games` (`game_info.json` gains
  `solo`) show a "Solo" badge in the showcase, the player count reads "1 to N
  players" (`formatPlayerCount` with 1 as the minimum when solo is offered),
  and the new game panel offers "Play solo" next to "Create room". Solo rooms
  never reach the open rooms list (server side), so the room cards need no
  change; there are no lobby filters to change.
- **Room page** (solo room, `max_players = 1`): Start is enabled with one
  seat (the `Math.max(2, ...)` clamp applies only to tables), the button reads
  "Start solo", the invite code and bot controls are hidden, first mover
  settings are hidden, the visibility setting is described as "who can
  watch", and the header's player count reads "1 player" instead of the
  game's table range. Chat stays, but only the player can post (chat-service
  refuses spectators).

  Implemented: the room page treats `max_players = 1` as a solo room, shows
  one centred seat, hides the room code in the header as well as the invite
  tool, hides `rematch_first_mover_policy` with the other first mover
  settings, and relabels `room_visibility` "Who can watch" with its own
  description. The spectators setting stays for the owner, closed by
  default. The dev page preview has a solo lobby
  (`/dev/preview?page=lobby&lobby=solo`) and a solo room
  (`/dev/preview?page=room&room=solo`), which mark Root Access as
  solo-capable in mocked data.
- **Game page**: no turn timer (already hidden without
  `turn_timeout_secs`), no pause button, rematch labelled "Play again", solo
  wording for the outcome headline and status line and for the surrender
  confirmation, the summary as described above. `GameSession`
  (`game_session.json`) gains `solo` so the page knows without the room.

  Implemented (#783): the page reads `session.solo`. A solo run never shows
  the pause button, reads "Victory", "Defeat" or "Run complete" instead of
  the team outcomes (status line, banner, summary headline), titles the
  summary "Solo run over" with a "Score N/M" line where the rating line would
  be, labels rematch "Play again" ("Starting the next run..." once voted),
  asks "End this run?" on surrender with no opponent named, and the loading
  screen reads "Starting your run..." instead of waiting for an opponent.
  The `GAME_TEAM_RATINGS` hook keeps `(score, maxScore)` until a game needs
  separate solo tiers. The dev games preview has a "Solo run" view
  (`/dev/games?game=solo`) with mocked results.

  Implemented (#831): the replay page's result badge uses the same solo
  wording.
- **Profile**: match history shows "Solo" for solo sessions (no "with");
  game stats show solo plays and best solo score; the header win rate counts
  decided games only.
- Every new control gets a `testId`; copy in `en` and `es`.

## Data model and migrations

One migration, `031_solo_sessions.up.sql` (029 went to simultaneous
commits, 030 to per-service roles; no grant is needed: `svc_game` has
table grants on `game_sessions`, which cover the new column):

```sql
ALTER TABLE game_sessions
    ADD COLUMN solo BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CONSTRAINT game_sessions_solo_not_ranked CHECK (NOT (solo AND mode = 'ranked'));
```

Additive: existing rows are table sessions (`solo = false`). The alpha data is
disposable, so there is no backfill. Practical cost: every `game_sessions`
query lists its columns and scans through one helper, so the new column
touches each of those queries, the timer queries and the fake store. No change to `rooms` (`max_players`
already carries the capacity), to `game_results` (team columns reused) or to
the outcome CHECK constraints (no new outcome).

Contract changes, all additive:

| Contract | Change |
|---|---|
| `create_room.request.json` | optional `solo` boolean |
| `defs/game_info.json` (`GET /games`) | `solo` boolean |
| `defs/game_session.json` | optional `solo` boolean |
| `defs/match_history_entry.json` | optional `solo` boolean |
| `defs/player_game_stats.json` | `solo`, `best_solo_score` |
| `game.session.finished` | `solo` (version 1, omitted when false) |
| `engine` package | `SoloGame` interface (game authors; `docs/adding-a-game.md`) |

## E2E test plan

No user-visible solo path exists until a game implements `SoloGame`: the
lobby offers solo only for such games. The Playwright spec therefore lands
with the first solo-capable game, and the platform issues before it ship
with Go tests (unit, plus testcontainers for the store and the finish paths)
and Vitest tests on the lobby, room and game components with mocked data.

Spec `frontend/tests/e2e/solo.spec.ts`, using the player pool fixtures and
finding rooms by id (the shared stack rules in `docs/testing.md`):

1. Create a solo room from the lobby: the room page shows one seat, no invite
   code, no bot controls, and Start enabled.
2. The room does not appear in another player's open rooms list, and joining
   it by code fails with "room is full".
3. Start and play to the end (or load a debug scenario near the end): the
   summary shows the team outcome and score and no rating line.
4. "Play again" starts a new session in the same room at once.
5. Surrender mid-run: the summary shows a defeat; the profile match history
   lists the run as "Solo"; the game stats show it under solo and leave the
   win rate unchanged.
6. Spectators: with `allow_spectators = yes` and a public room, a second
   player can watch; with the default settings they cannot.
7. A game without `SoloGame` offers no "Play solo" (API: `solo: true` on
   create returns 400).

Idle expiry is covered by a Go test with a short expiry, not by e2e.

## Rollout

Each step is one PR. The platform steps are invisible to players until a game
implements `SoloGame`, so no feature flag is needed: the game's own
`game-<id>-enabled` flag gates the first solo game as usual.

1. #779 **Backend core**: `engine.SoloGame`, solo rooms (`solo` on create,
   `max_players = 1`, private default), one-seat start, `game_sessions.solo`
   migration, no turn timer, team result normalisation, surrender and ready
   timeout paths, pause refused in solo, ranked refusal, lobby list
   exclusion, `solo` in `GET /games`, `game_session.json` and
   `game.session.finished`, the `win_streak` rule for sessions against the
   game, contract and game author docs.
2. #780 **Idle solo sessions**: the idle expiry loop and its config.
3. #781 **Stats**: solo apart from table totals, solo plays and best solo
   score per game, "Solo" in match history, header win rate from decided
   games (backend and profile UI).
4. #782 **Frontend lobby and room**: solo badge and player count, "Play solo",
   room page for a solo room.
5. #783 **Frontend game page**: no pause, "Play again", solo wording for the
   outcome, status line and surrender confirmation, summary checks.
6. #784 **E2E**: the spec above, with the first solo-capable game.

Steps 2 to 5 depend only on step 1 and can run in parallel after it. Stats
(step 3) must land before the first solo game ships, so solo surrenders never
count against a table win rate. Step 6 is blocked (parked) until a game implements
`SoloGame`. A rematch bug found during this design, unrelated to solo, is
tracked in #785.
