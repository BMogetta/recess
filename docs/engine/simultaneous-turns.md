# Simultaneous turns

Some designs need every player to act on the same event at the same time: in
a roll-and-write game the active player rolls, everyone picks from that one
roll, and the picks are revealed together. The runtime used to accept a move
only from `state.CurrentPlayerID`. This document describes the opt-in
capability that lets a game run simultaneous phases, and why it works the way
it does.

Code: `engine.SimultaneousGame` (`services/game-server/internal/domain/engine/game.go`),
`runtime_simultaneous.go` in `internal/domain/runtime`, the
`simultaneous_commits` table (migration `029`), and the test game
`internal/testutil/simgame`.

## The interface

```go
type SimultaneousGame interface {
    SimultaneousPlayers(state GameState) []PlayerID
    SimultaneousTimeoutMove(state GameState, player PlayerID, penalty string) map[string]any
}
```

- `SimultaneousPlayers` returns the players who each owe one move in the
  phase `state` is in, in the order their moves are applied at reveal. Empty
  means the state is turn-based: `CurrentPlayerID` is on the move as before.
  A game can mix both (a turn-based roll, then a phase).
- `SimultaneousTimeoutMove` is the default committed for a player who has not
  committed when the phase deadline passes. It must pass `ValidateMove` with
  `FromTurnTimer` set.

Games that do not implement it never reach any of the code below: the
runtime branches on `engine.SimultaneousPlayers(game, state)`, which is nil
for them, and their move, timer, bot and surrender paths are unchanged.

During a phase `CurrentPlayerID` does not authorize anything. Set it to `""`
so clients and tools that read it do not show one player on the move.

## State shape

| Piece | Where | Who sees it |
|---|---|---|
| Phase players (apply order) | the game state, through `SimultaneousPlayers` | everyone (it is the public state) |
| Phase id | the session's `move_count` while the phase collects moves | everyone |
| Committed moves | `simultaneous_commits` (session, phase id, player, payload, from_timer, committed_at) | nobody but the server, and the player their own move |

The phase id is the session's `move_count`. A commit does not change the
session row (state, `move_count`, `last_move_at`), so everything keyed by the
turn keeps working unchanged for the phase: the turn timer armed for that
`move_count` is the phase deadline, a pause cancels and a resume re-arms it,
and a restart reschedules it from `last_move_at`.

Committed moves are never stored in the game state. Everything that sends
state to clients (move broadcasts, `GET /sessions/{id}`, history
`state_after`, spectator views) therefore cannot carry them, whatever
`StateFilter` does. This is the main reason for a separate table rather than
a field in `GameState.Data`: hiding would otherwise depend on every path
remembering to strip it.

## Validation

Each commit is validated on its own with `ValidateMove(phaseState, move)`.
The phase state does not change until the reveal, so a move validated at
commit stays valid until then. The game validates per player (their own
sheet, their own options); it must not depend on other players' choices,
which it cannot see.

The runtime rejects, before the game sees the move: a player not in the
phase (`ErrNotYourTurn`, 403), the reserved `surrender` key, a paused session
and a finished one, as for turn-based moves.

## Commit semantics: a commit is final

A player commits once per phase. A second commit is refused with
`ErrAlreadyCommitted` (409) and the first one stands.

Why final rather than "replace until reveal":

- It matches the table: once a pick is written down or a card is placed face
  down, it is done. The committed indicator everyone sees then means
  something.
- The reveal happens the moment the last player commits. With replacement,
  a player's last-moment change can race the reveal; with final commits there
  is no window in which a commit can be lost or applied twice.
- Retries are safe: a client that retries a commit after a lost response gets
  409 and knows its first commit counted (the retry is validated first, so a
  retry with an invalid move gets 400 instead). Bots and the deadline never
  overwrite a human's choice.

The cost is that a misclick cannot be undone. The frontend should confirm
before committing when a choice is costly.

## Reveal and apply order

The commit that completes the phase reveals it in the same transaction:

1. `LockSessionTurn` locks the session row (all phase writes start with it).
2. The commit is inserted; the phase's commits are listed.
3. If every phase player has one, each move is applied with `ApplyMove` in
   the order `SimultaneousPlayers` returned, each from the state the previous
   one produced. Each is recorded as its own `moves` row with consecutive
   move numbers, and `move_count` advances once per move.
4. `IsOver` is checked once, after the whole batch. A game that ends at the
   end of a round therefore sees every pick of that round applied.
5. The commits are deleted, `last_move_at` is touched and the next turn or
   phase starts with a fresh clock.

`ApplyMove` gets the JSON-decoded payload (what `GetStateAt` replays from the
move log), so a replay reproduces the reveal exactly. `ApplyMove` must accept
every move that passed `ValidateMove` against the phase state, whatever its
position in the order; a typical design records each choice and resolves the
phase when the last one is in (see `simgame`).

A failing `ApplyMove` aborts the transaction, so the commit that triggered
the reveal is refused and nothing is half applied. It is a game bug, and it
stalls the session: the last commit and the deadline fail the same way on
every attempt, so only a surrender or an admin force close ends it.

## Deadline and timeouts

One deadline per phase, not one timer per player: every player of a phase
starts at the same moment with the same time, so per-player timers would all
expire together. The existing turn timer (`timer:turn`, task ID
`timer:session:<session_id>:<move_count>`) already identifies the phase.

When it fires, `applyPhaseDeadline`, in one transaction:

1. locks the session at the phase's `move_count`;
2. commits `SimultaneousTimeoutMove` for every player without a commit
   (validated with `FromTurnTimer`, stored with `from_timer`), leaving
   existing commits untouched;
3. reveals as above. A reveal that ends the game ends it with
   `ended_by = timeout`, as for a turn-based timeout.

Asynq delivers at least once. A duplicate or late task finds `move_count`
past the phase and does nothing (`errStaleTurn`). A commit racing the
deadline is serialized by the row lock: whichever locks first decides, and
the other finds the phase revealed (the commit gets `ErrMoveConflict`, 409).
Session events record a `turn_timeout` for each player who got the default.

A commit that reads the session only after the reveal would otherwise be
taken for the next phase. A client prevents that by naming the phase: the
move request's optional `phase` is the `phase_id` the move was made for
(`ApplyPhaseMove` in the runtime). A move that names a phase is refused with
`ErrMoveConflict` (409) unless the session is in a phase with that id, and
the commit then locks the session at that id, so a reveal that lands between
the read and the lock refuses it too. A move without `phase` goes to
whatever phase is open, as before.

## Bots

Each pending bot commits once. `FireBots` fires every uncommitted bot of the
phase; bot turns of one session already run one at a time (`botTurns`), so
the first bot plays and the others are replayed through `WakeBot` as each
one finishes. A bot's turn re-checks that it is in the phase and has not
committed before thinking, and commits only on the phase it read (the same
`expectedMoveCount` guard as turn-based bots). A duplicate commit from
another replica's bot is refused by the primary key.

Bots see the server state, which never contains other players' commits.

With a human in the session each bot commit is paced like a turn-based move
(see "Bot pacing" in `docs/architecture.md`). The phase's bots share one turn
start, the phase's move count and `last_move_at`, which commits do not
change, so each commit lands 5 to 10 s after the phase opened even though
the bots play one at a time, and never later than 2 s before the phase
deadline.

After a restart, `ResumeBotTurns` (startup) wakes the bots of every casual
session that seats one: in a phase it fires the bots without a commit for
the current phase id, so a bot that committed before the restart does not
commit again and the others commit their own pick instead of waiting for the
deadline default. A session without a turn timeout therefore does not stall.
The restart test `restart_phase_pg_test.go` covers it.

Ranked bots are bot-runner clients and play through the public API. A bot
acts when it is pending in the `phase` of `GET /sessions/{id}`, of a
`move_applied` that opens a phase, or of a `simultaneous_commit` event (which
also covers a missed `move_applied`), and its periodic poll covers lost
events. It commits once per phase: it remembers the last phase id it
committed in, a reconnecting bot reads `own_move` from the session instead,
and a 409 on a commit (already committed, revealed first, or the game over)
ends its attempts for that phase instead of being retried; a 409 because
the game is paused does not, since the phase is still open after the
resume. Each commit names the phase it was decided for (`phase` on the move
request), so a commit sent just as the deadline reveals the phase is refused
with a 409 instead of landing in the next phase; the bot then decides again
for the phase it reads next.

A bot adapter for a simultaneous game decides for `bp.ID`, not for
`CurrentPlayer`: implement `bot.Decider`, or make the search treat the bot as
the acting player.

The bot arena (`internal/bot/arena`, used by bot tests and the benchmark)
plays a phase the same way: every phase player decides against the phase
state, each move is validated against it, and the moves are applied in
`SimultaneousPlayers` order. Each bot gets the phase state (filtered for its
seat when the run is filtered) with `CurrentPlayerID` set to its own seat, so
adapter code that reads the mover from the state (the search, the benchmark
anchors) decides for that seat. Forged Provenance's adapter reads the mover
the same way and, on a state with no mover, takes the first player who still
owes a move, which is the order the runtime applies them in.

## Surrender or leaving mid-phase

- A game without `engine.Withdrawer` (two players): the surrender ends the
  session as before. Pending commits are never revealed or read again; the
  rows stay in `simultaneous_commits` (finish paths shared with turn-based
  games are left untouched) and go when the session row is deleted
  (`ON DELETE CASCADE`). The same holds for a force close or a ready-timeout
  abort.
- A game with `Withdrawer`: `Withdraw` removes the player from the game and
  from `SimultaneousPlayers`. The withdrawal is a recorded move, so
  `move_count` advances and the phase id with it. In the same transaction the
  other players' commits are carried to the new phase id if they still pass
  `ValidateMove` against the new state; a player whose commit no longer does
  is pending again. If everyone left has committed, the phase reveals at
  once. Otherwise the phase keeps the time it had left. If the withdrawal
  leaves one player, or only bots, the game ends by forfeit and the commits
  are dropped.

## What clients see

The game page (`features/game`) keeps the phase in the session cache: from
`GET /sessions/{id}` and from `move_applied` (read with
`asSimultaneousPhase`), updated by `simultaneous_commit` events
(`mergeCommit`, which keeps the player's own move) and by the player's own
accepted commit (`withOwnCommit`, from the `committed: true` answer). A
player who is pending in the phase is on the move; their commits carry the
`phase_id` as `phase`. Renderers get the phase as the optional `phase` prop
(Forged Provenance's opening is the first user).

Nothing about a move before the reveal except who committed.

- `simultaneous_commit` WebSocket event on the room channel (players and
  spectators): `{session_id, player_id, phase}`, schema
  `defs/simultaneous_commit_event.json`. Sent for every commit that does not
  complete the phase.
- `move_applied` / `game_over` payloads gain `phase` when the new state is a
  phase: `{phase_id, players, committed, pending}`
  (`defs/simultaneous_phase.json`), all pending right after a reveal. It is
  absent for turn-based states, so existing games' payloads are unchanged.
- `POST /sessions/{id}/move` takes an optional `phase` (the `phase_id` the
  commit is for; 409 when that phase is no longer open) and answers
  `{move_number, is_over, committed: true}` for a held commit.
- `GET /sessions/{id}` returns `phase` while the session is in one, with
  `own_move`: the caller's own committed move, and only theirs.

## Move log, replay and session events

The move log records the revealed moves only, one row each in apply order,
with `state_after` per move; held commits never appear. History, replay and
`GetMoveLog` need no change: stepping through a reveal shows each pick being
applied. `MovePayloadFilter` still applies to revealed moves of an active
session.

Session events: `simultaneous_commit` (player, `phase_id`, never the move) at
each commit, then a `move_applied` per revealed move.

## Reconnect

A client that reconnects refetches `GET /sessions/{id}` (it already does on
`ws_connected`): the state, the phase status and its own committed move. It
can show "waiting for N players" and its pick without having seen the commit
events it missed.

## Rematch, ranked and ratings

Unchanged. A reveal that ends the game goes through the same finish path as
any move (`finishInTx`): one game result, `game.session.finished` through the
outbox, rating and achievements as before. Rematch starts a new session; a
phase never spans sessions.

## Known limits (follow-ups)

- The replay has no label for `simultaneous_commit`.
- Bots of one phase commit one after another (about 1.5 s each), not in
  parallel.
