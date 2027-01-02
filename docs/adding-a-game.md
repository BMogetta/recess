# Adding a Game

Games are pluggable on both backend and frontend. The engine handles rooms, turns, timers, bots, spectators, and replays — you only implement game logic. A single game folder on the backend holds the engine rules, the bot adapter, and lobby settings; a matching folder on the frontend holds the renderer and rules; a small leaf package under `shared/achievements/` holds the per-game achievements.

Everything below registers via `init()`. Adding a game is additive — no edits to generic code in `engine/`, `runtime/`, `api/`, `adapter/registry.go`, `features/game/`, etc.

## Backend (Go)

### 1. Implement the Game Interface

Create a new package under `services/game-server/games/`:

```
services/game-server/games/mygame/
  mygame.go       # engine.Game implementation
  adapter.go      # bot.BotAdapter implementation (optional)
  lobby_settings.go  # custom lobby settings (optional)
```

The core interface (`services/game-server/internal/domain/engine/game.go`):

```go
type Game interface {
    ID() string                                              // unique id (e.g., "chess")
    Name() string                                            // display name
    MinPlayers() int                                         // minimum for a table: 2 or more
    MaxPlayers() int
    Init(players []Player) (GameState, error)                // set up initial state
    ValidateMove(state GameState, move Move) error           // check legality
    ApplyMove(state GameState, move Move) (GameState, error) // apply and return new state
    IsOver(state GameState) (bool, Result)                   // check termination
}
```

**Key types:**

- `GameState` — contains `CurrentPlayerID` and `Data map[string]any` (your game-specific state).
- `Move` — contains `PlayerID`, `Payload map[string]any`, and `Timestamp`.
- `Result` — contains `Status` (win/draw) and optional `WinnerID`. A game with one loser and no single winner sets `LoserID` instead (Status win): every other player still in the game gets the `win` outcome and ranks above the loser; set `WinnerID` too when a single player is left besides the loser. See `games/bureaucracy`.
- A game with a simultaneous phase (`engine.SimultaneousGame`, docs/engine/simultaneous-turns.md) gets the phase as the renderer's optional `phase` prop (who still owes a move, who committed, the player's own committed move); the game page sends the `phase_id` with each commit. See `games/forgedprovenance`.

**Rules the engine relies on:**

- `ApplyMove` must be pure: same state + same move → same new state, no internal `rand`, no `time.Now()`, no map iteration where order affects output. Deep-copy `state.Data` at entry (use `engine.DeepCopyData` — see `rootaccess.go` and `tictactoe.go`).
- Any randomness comes from a deal secret drawn once in `Init` and stored in state (see "Deal randomness" below).
- Move validation lives in `ValidateMove`; `ApplyMove` is only called after it passes. The runtime enforces the current player's turn before either (in a simultaneous phase, membership in the phase instead; see `SimultaneousGame` below).

**Deal randomness.** Every shuffle and random choice of a game comes from `internal/domain/engine/dealrand`:

- `Init` calls `dealrand.NewSecret()` (256 bits from `crypto/rand`) and stores the secret in state under `dealrand.StateKey` (`deal_secret`).
- A shuffle reads `dealrand.Rand(secret, purpose, round)`: a `math/rand/v2` ChaCha8 stream keyed by HMAC-SHA256 of the secret, a purpose label (`"deal"`, `"round"`, `"timeout"`, ...) and a round number. Use one purpose per kind of choice and derive later rounds by round number; never do arithmetic on the secret.
- The stored initial state and the move log replay every deal. Tests, the benchmark and tools build a fixed secret with `dealrand.SecretFromSeed(seed)`; production code never does.
- The secret never leaves the server. `FilterState` removes it for every viewer (spectators and outsiders included), and the runtime strips `dealrand.StateKey` again from every state it serves: WebSocket broadcasts, `GET /sessions/{id}`, `/history` (live and finished) and the game-started event. A bot adapter's `Determinize` replaces it with a sampled secret. `games/dealsecret_test.go` checks every game that stores one; add a new card game to its list.

### 2. Optional Interfaces

**StateFilter** — for games with hidden information (e.g., cards):

```go
type StateFilter interface {
    FilterState(state GameState, playerID PlayerID) GameState
}
```

The engine calls this before sending state to each player, so opponents only see what they should. `runtime.BroadcastMove` and `runtime.BroadcastSessionStarted` both respect this — implementing it is all that's needed for per-player projection.

**FinishedRedactor**: for secrets that stay secret after the game ends:

```go
type FinishedRedactor interface {
    RedactFinishedState(state GameState) GameState
    RedactFinishedMovePayload(payload map[string]any) map[string]any
}
```

A finished session is a public replay: `/history` and `/events` serve every state and move payload as stored, hidden hands included. A game whose rules keep something hidden for good (which crate a Forged Provenance dealer lost) implements this interface, and the platform passes every finished state and move payload of `GET /sessions/{id}`, `/history` and `/events` through it, for every reader, players included. `RedactFinishedState` gets either a stored state or a reader's `FilterState` view, so it must accept both. `RedactFinishedMovePayload` gets no state, so it removes whatever could name a secret at any point of the game. Remove everything the secret can be inferred from, not only the field that names it (Forged Provenance also empties the later hand and stack of a dealer who lost a crate). Neither may mutate its argument. Games without it replay unchanged, apart from the deal secret, which the platform always removes. See `games/forgedprovenance`.

**TurnTimeoutHandler** — custom behavior when a turn times out:

```go
type TurnTimeoutHandler interface {
    TimeoutMove(penalty string) map[string]any
}
```

Without this, the platform applies its default timeout penalty. The runtime applies the returned move with `Move.FromTurnTimer` set; `ValidateMove` and `ApplyMove` must refuse the same payload without it, so a player cannot send a timeout move (see `games/tictactoe`).

**LobbySettingsProvider** — declare custom pre-game settings the room owner can tune.

The labels a game declares are the English fallback only: the room panel shows each setting's name, description and option labels from the locale files, under `room.settingText.games.<gameId>.<key>` (`label`, `description`, `options.<value>`), or `room.settingText.platform.<key>` for the settings every game shares. After adding or changing a setting, regenerate the fixture with `go test -run TestLobbySettingsFixture . -args -update` in `services/game-server/cmd/server` and add the English and Spanish entries; `cmd/server` fails while the fixture is stale, and `frontend/src/features/room/__tests__/settingText.test.ts` fails on a setting or option without locale strings.

**SettingsInitializer**: read those settings when the match starts.

```go
type SettingsInitializer interface {
    InitWithSettings(players []Player, settings map[string]string) (GameState, error)
}
```

When a game implements it, the lobby calls `InitWithSettings` with the room's settings instead of `Init`. `Init` must still work on its own with the game's defaults. See `games/centralyard` (`match_mode` picks a best-of-3 or single-round match).

**CooperativeGame**: declare a game where every player is on one team against the game.

```go
type CooperativeGame interface {
    AbandonedResult(state GameState) TeamResult
}
```

`IsOver` then returns `engine.CooperativeResult(outcome, score, maxScore)` (outcome `TeamVictory`, `TeamDefeat` or `TeamCompleted`) instead of a winner. The platform records a shared team result (each player gets the `cooperative` outcome), publishes `game.session.finished` with `cooperative: true` and a `team` object, never rates the session and refuses to start it ranked. `AbandonedResult` is the result recorded when the platform ends the session itself (a surrender or a ready timeout); it should be a defeat. On the frontend, add the game's rating label function to `GAME_TEAM_RATINGS` in `registry.tsx` if the rules define one. See `games/containmentprotocol`.

**Withdrawer**: let the others play on when a player surrenders. Required for every competitive game that seats more than two players (`cmd/server` has a test that fails without it).

```go
type Withdrawer interface {
    Withdraw(state GameState, playerID PlayerID) (GameState, error)
}
```

On a surrender the platform calls `Withdraw` instead of ending the session. It removes the player from the game for good (no more turns, scoring or winning), passes the turn on if it was theirs, and returns an error when the player is not in the game. `IsOver` must report the end once a single player of a table is left (a game that is also a `SoloGame` records at `Init` that it runs solo and skips this rule then: a solo session never withdraws). The platform records the surrender as a move, stops listing the session as active for that player and sending them its events, leaves them out of pause votes, frees them from the room so they can create or join another one at once, and places them last among those still playing when the game ends (`forfeit` outcome, a `rank` in `game.session.finished`). When only bots are left after a withdrawal, the platform ends the session itself (`ended_by` `forfeit`, the bots `draw`; a ready timeout instead if the game had not started), without asking `IsOver`. Cooperative games keep their team defeat instead. See `games/rootaccess`.

**SoloGame**: let one player play alone against the game, under the game's solo rules.

```go
type SoloGame interface {
    SoloAbandonedResult(state GameState) TeamResult
}
```

The lobby then offers a solo room for the game (`solo: true` in `GET /games` and on `POST /rooms`). A solo session starts with exactly one player: `Init` gets a one-element slice, which is how the game knows it runs solo. `MinPlayers()` keeps meaning the minimum for a table and stays at 2 or more (`cmd/server` has a test for it). In solo, `IsOver` must return `engine.CooperativeResult(outcome, score, maxScore)`; a solo session that ends without one is recorded as `SoloAbandonedResult` and the error is logged. `SoloAbandonedResult` is the result recorded when the platform ends a solo session itself (a surrender or a ready timeout); it should be a `TeamDefeat`. The team columns are all set or all empty, so always report a `maxScore`; a game without a natural maximum reports its theoretical one. The platform records a team result with the player's `cooperative` outcome, publishes `game.session.finished` with `solo: true`, `cooperative: true` and `team`, arms no turn timer, refuses pause votes and never rates or ranks the session. A cooperative game that adds solo implements `SoloAbandonedResult` too, usually delegating to `AbandonedResult`. `internal/testutil/sologame` is a minimal example (test only, never registered).

**SimultaneousGame**: let several players choose at the same time (for example everyone picking from one shared dice roll), with the choices revealed together.

```go
type SimultaneousGame interface {
    SimultaneousPlayers(state GameState) []PlayerID
    SimultaneousTimeoutMove(state GameState, player PlayerID, penalty string) map[string]any
}
```

While `SimultaneousPlayers` returns players, the state is in a phase: each listed player commits one move, validated with `ValidateMove` against the phase state and held by the server without being applied or shown to anyone. A commit is final. When the last player commits, the runtime applies every move with `ApplyMove` in the listed order, records one move each, and only then calls `IsOver`. Empty means a normal turn for `CurrentPlayerID`, so a game can alternate turns and phases; set `CurrentPlayerID` to `""` during a phase. Rules for the game:

- `ApplyMove` must accept every move that passed `ValidateMove` against the phase state, in any position of the order. Record each choice and resolve the phase when the last one is in.
- Validate each player's move on its own: other players' choices are not visible until the reveal.
- `SimultaneousTimeoutMove` is committed for every player still pending at the phase deadline (the turn timer); it must pass `ValidateMove` with `FromTurnTimer` set.
- With `Withdrawer`, `Withdraw` must remove the leaver from `SimultaneousPlayers`; the others' commits carry over.
- A bot adapter decides for its own player (`bot.Decider`), not for `CurrentPlayer`. Ranked bots (bot-runner) commit once per phase through the public API, from the `phase` field of the session and of move events.

The full design, including what clients receive (`simultaneous_commit` events, `phase` in move payloads and `GET /sessions/{id}`), is in [engine/simultaneous-turns.md](engine/simultaneous-turns.md). `internal/testutil/simgame` is a minimal example.

### 3. Register the Game

Use an `init()` function. Every plugin has one anyway, since the bot adapter (below) registers from the same function or a sibling one:

```go
package mygame

import "github.com/recess/game-server/games"

func init() {
    games.Register(&MyGame{})
}
```

Then blank-import the package in `services/game-server/cmd/server/main.go` (and `cmd/bot-runner/main.go` if your game has a bot):

```go
import _ "github.com/recess/game-server/games/mygame"
```

The registry (`services/game-server/games/registry.go`) panics on duplicate IDs to prevent misregistration.

### 4. Bot Support (optional)

To add AI for your game, put the adapter in the **same package** as the engine (`games/mygame/adapter.go`) and register it from `init()`:

```go
package mygame

import (
    "github.com/recess/game-server/internal/bot"
    botadapter "github.com/recess/game-server/internal/bot/adapter"
)

func init() {
    botadapter.Register("mygame", botadapter.Factory{
        New: func() bot.BotAdapter { return NewAdapter() },
        // Optional: implement if the adapter's heuristics should depend on personality:
        NewWithProfile: func(p bot.PersonalityProfile) bot.BotAdapter {
            return NewAdapterWithProfile(p)
        },
    })
}

type Adapter struct { game *MyGame }
func NewAdapter() *Adapter { return &Adapter{game: &MyGame{}} }
// ...implement bot.BotAdapter: ValidMoves, ApplyMove, IsTerminal, Result,
//   CurrentPlayer, Determinize, RolloutPolicy
```

Because the adapter lives in the same package as the engine, the blank import in `main.go` (step 3) wires both at once. Do NOT create a separate adapter package under `internal/bot/adapter/` — that path exists only for the generic registry and should not gain subdirectories.

See `games/rootaccess/adapter.go`, `games/centralyard/adapter.go` and `games/tictactoe/adapter.go` for working examples. The search is IS-MCTS (`internal/bot/mcts/`) and the personality profiles live in `internal/bot/config.go`. What the engine expects from an adapter:

- `Determinize` reads only what the observer may see. The room bot passes the full server state and bot-runner the filtered one; both must sample worlds of the same shape (hand sizes, deck length), and no real hidden value (opponent cards, deck order, deal secret) may survive.
- One search tree is shared by every sampled world. The engine only walks into children whose move is in `ValidMoves` for the current world, so `ApplyMove` is never handed a move illegal in its state.
- `ApplyMove` and `Determinize` must not mutate their input, and `Clone` must share nothing: concurrent searches share one adapter and one root state.
- `Clone` runs thousands of times per decision, so never JSON round-trip in it. An engine-backed state gets `engine.DeepCopyData` (a hand-written copy that returns exactly what the JSON round-trip would) through `bot.NewBotState`; a simulation state copies its own fields. Prove it with `arena.CheckEngineClone` / `arena.CheckSimClone` on random reachable states.
- Add a `TestTournament_HarderProfilesWin` (see `docs/testing.md`), an `arena.CheckParallelSearch` test run under `-race`, and a `TestAdapter_SearchFitsThinkCap` built on `arena.CheckThinkBudget`.
- The search applies the profile's `Aggressiveness` and `RiskAversion` only at the final move choice, and only when the profile's `StyleMargin` is above 0 and the adapter implements `bot.Styler` (`MoveStyles` rates each root move's attack and risk in [0, 1], reading only what the player to move may see). Otherwise the adapter decides what the weights mean in its heuristics (through `NewWithProfile`). State what they change in the game's `docs/games/` page, or that they do nothing, and declare `bench.PersonalityParams()` in `bench.go` when they do.
- An adapter with its own random source implements `bot.RandomSource` (`Float64`), so a temperature draw uses the same seeded stream and the benchmark replays identically.
- A game with hidden information should honour the profile's `Forgetting` (the memory axis) in `Determinize`: for each fact the public history gives about hidden cards (a played or discarded card, a card an opponent is known to hold), draw from the adapter's seeded source and, when `Forgets` says so, sample as if the fact were unknown, keeping every hidden zone at its real size. Draw nothing when `Forgetting` is zero, so a bot with full memory replays the same worlds, and declare `bench.MemoryParams()` in `bench.go`.

A bot that should pick moves with a direct policy instead of a search (for example a cooperative game played by conventions) can also implement `bot.Decider`:

```go
type Decider interface {
    Decide(s BotGameState, playerID engine.PlayerID) (BotMove, error)
}
```

`BotPlayer.DecideMove` then calls `Decide` and skips MCTS. In-process bots receive the full server state, so `Decide` must project it to the bot's own view first (for example through the game's `FilterState`). See `games/containmentprotocol/adapter.go`.

#### Bot benchmark

To rate the bot with `make bench-bots GAME=mygame` (see "Bot benchmark" in `docs/testing.md`), register the game with the benchmark from `games/mygame/bench.go`:

```go
func init() {
    bench.Register(bench.Game{
        Game: &MyGame{},
        // Build the starting state from seed, deterministically: the deal
        // secret comes from dealrand.SecretFromSeed(seed).
        Deal: func(seed int64, players []engine.Player, settings map[string]string) (engine.GameState, error) {
            return newGame(players, settings, dealrand.SecretFromSeed(seed))
        },
        // A fresh adapter whose every random choice comes from seed.
        NewAdapter: func(cfg bot.BotConfig, _ bench.Values, seed int64) bot.BotAdapter {
            return newSeededAdapter(cfg.Personality, seed)
        },
        // The parameters a configuration may set: what your adapter reads.
        Params:   append(bench.SearchParams(), bench.PersonalityParams()...),
        Filtered: true, // bots see the filtered state, as the bot-runner does
    })
}
```

- The adapter must take its randomness (determinization, rollouts) from a seeded `*rand.Rand`, never the process-wide source or `randutil`, or runs stop being reproducible. Keep the production constructor unseeded and add a seeded one for the benchmark.
- Declare only the parameters the adapter actually reads (the card games add `bench.MemoryParams()`; Tic-tac-toe has no heuristics and declares only `bench.SearchParams()`; a `bot.Decider` like Containment Protocol declares none, and one whose heuristics read only the weights, like Bureaucracy, declares `bench.WeightParams()`). An adapter-specific parameter is a `bench.Param` with a nil `Apply`; the adapter reads it from the `bench.Values` handed to `NewAdapter`.
- Set `Cooperative: true` and `TableSize` for a cooperative game; the run then reports success rate and team score instead of ratings.
- Add `benchmarks/bots/configs/mygame.json`, add the game to the blank imports of `cmd/botbench/main.go` and to the determinism cases in `internal/bot/bench/bench_test.go`, and commit a first run.

### 5. Achievements (optional)

Each game's achievements live in `shared/achievements/games/<gameid>/<gameid>.go` and self-register from `init()`:

```go
package mygame

import (
    "github.com/recess/shared/achievements"
    "github.com/recess/shared/events"
)

func init() {
    achievements.Register(achievements.Definition{
        Key:     "mg_first_win",
        NameKey: achievements.NameKey("mg_first_win"),
        GameID:  "mygame",
        Type:    achievements.TypeFlat,
        Tiers: []achievements.Tier{
            {
                Threshold:      1,
                NameKey:        achievements.TierNameKey("mg_first_win", 1),
                DescriptionKey: achievements.TierDescriptionKey("mg_first_win", 1),
            },
        },
        ComputeProgress: func(cur achievements.Progress, _ events.GameSessionFinished, outcome string) (int, bool) {
            if outcome != "win" {
                return cur.Progress, false
            }
            return 1, true
        },
    })
}
```

The `ComputeProgress` closure replaces any switch in the evaluator: it returns the new progress value and whether the event applied. Co-locating the rule with the metadata keeps the evaluator generic.

Blank-import the plugin package in `services/user-service/cmd/server/main.go`:

```go
import _ "github.com/recess/shared/achievements/games/mygame"
```

Register i18n strings in `frontend/src/locales/{en,es}.json` under the `achievements.{key}` keys:

```json
"mg_first_win": {
  "name": "First Win",
  "description": "Win your first game of My Game",
  "tiers": {
    "1": { "name": "Hacker", "description": "Win your first game" }
  }
}
```

See `shared/achievements/games/tictactoe/tictactoe.go` for a working example, and `docs/frontend/overview.md` for the positional-key contract.

## Frontend (TypeScript)

### 1. Create the Game Package

```
frontend/src/games/mygame/
  index.ts          # barrel export (public API)
  MyGameBoard.tsx   # main renderer
  MyGameRules.tsx   # rules modal content
  types.ts          # game-specific state types
```

All internal exports **must** have `/** @package */` JSDoc. Only the barrel re-exports are public. Biome's `noPrivateImports` rule enforces this for relative-path imports (aliased `@/` imports are a known Biome limitation).

### 2. Register in the Frontend

In `frontend/src/games/registry.tsx`:

```tsx
import { MyGameBoard, MyGameRules, type MyGameState } from '@/games/mygame'

const MyGameRenderer: RendererComponent = ({
  gameData,
  localPlayerId,
  onMove,
  disabled,
  players,
}) => (
  <MyGameBoard
    state={gameData.data as MyGameState}
    currentPlayerId={gameData.current_player_id}
    localPlayerId={localPlayerId}
    onMove={onMove}
    disabled={disabled}
    players={players}
  />
)

// Add to GAME_RENDERERS
mygame: MyGameRenderer,

// Add to GAME_RULES
{ id: 'mygame', label: 'My Game', component: MyGameRules },
```

The game page sets `disabled` whenever the local player cannot act, including while their own move request is in flight. Gate input on it, but derive turn wording (status line, hints) from `currentPlayerId === localPlayerId`: on the own turn with `disabled` set, say the move is sending (or keep "Your turn"), never "Waiting for" with the player's own name.

Both `GAME_RENDERERS` and `GAME_RULES` are consumed dynamically — `features/game/`, `features/game/Replay.tsx`, and `ui/RulesModal.tsx` only know the registry contract, not your specific game.

The rulebook (`ui/RulesModal.tsx`) lists every `GAME_RULES` entry in a searchable index named from `lobby.gameNames.<id>` (falling back to `label`). Opened from a game, replay or room page it shows that game's rules; elsewhere it reopens the last game viewed in the browser session.

### 3. Lobby Preview

The lobby features each game in a showcase: a stage with a vignette of the game's table, a one-line pitch, the player count, a typical duration and mode badges, above a row of game tiles. Every game provides that vignette.

- Add `components/LobbyPreview.tsx` (with `/** @package */`) exporting `MyGameLobbyPreview({ variant })`, and re-export it from the barrel. `variant` is `'hero'` for the stage and `'thumb'` for the picker tile.
- Compose it from the game's own pieces (card faces, tokens, board marks) on a table surface of its own. It must fill its container (size with container query units, the container is the preview's root), carry `aria-hidden`, and wrap any entrance animation in `@media (prefers-reduced-motion: no-preference)`.
- Register it in `GAME_LOBBY_PREVIEWS` in `registry.tsx`. A game without one falls back to its initial.
- Add the pitch to `lobby.showcase.pitch.mygame` in `src/locales/{en,es}.json`, and the duration and modes to `GAME_SHOWCASE` in `features/lobby/gameShowcase.ts`. The stage accent comes from a semantic color token per game in `features/lobby/components/GameShowcase.module.css`.

### 4. Sounds

Add `components/sounds.ts` declaring every event of the game with `defineGameSounds` (each event gets a catalog key or `null`), export the map from the barrel and list it in `GAME_SOUNDS` in `registry.tsx`. Play the game's own events from the renderer, usually with a pure deriver passed to `useGameSounds`; the game page plays the session events (start, turn, timer warning, result). See `docs/frontend/sound.md`.

### 5. Card-Based Games

If your game uses cards, use the shared Card UI kit (`frontend/src/ui/cards/`):

- `Card` — single card with flip animation
- `CardHand` — fan layout; a hovered or focused card grows toward the viewer
- `CardPile` — stack visualization
- `CardZone` — layout container (pile/spread/stack)

Each game provides its own face content via render props. See `rootaccess/` for a full example.

Build card faces the way Borderwatch, Central Yard and Containment Protocol do: a `cardData.ts` record per card (glyph, shape and pattern ids kept in lookup maps), one face component per card kind composed of small primitives with their own module CSS, rooted in `CardFaceFrame`, laid out in card units, with every text block in `FitText` so text is never cut. Export a gallery built on the kit's `CardGallery` from the game barrel and register it in `GAME_CARD_GALLERIES`, so the card text check covers the new cards. The CLAUDE.md "Card faces" paragraph has the rules.

### 6. Table layout and board

Compose the in-game screen with `GameTable` (`frontend/src/ui/layout/`) and put the board inside `BoardStage` (`frontend/src/ui/stage/`). See `borderwatch/` for the reference table:

- `top`: the opponent's seat (hidden hand, compact counters). It straddles the top edge of the felt.
- `bottom`: the local player's seat (hand, own counters, status bar). The hand straddles the bottom edge; a hovered or keyboard-focused hand card stands upright and grows toward the viewer so it reads, and the player's hand card size preference scales the whole hand. A game that needs a larger or smaller hand on roomy desktop tables sets `--gt-hand-share` (default `17cqh` of the table height) in the class it passes as `className`; short and narrow tables keep their own share.
- `objects`: decks and discard piles, lying on the felt beside the board (a row above it on compact screens). Render them at `size='sm'`: the table sets `--card-w-sm` there close to the own hand card size (larger on phones), so they read at a glance.
- `overlay`: anything that floats over the board cell without taking layout space.
- Status and actions: one slim bar in the bottom seat's side column, floating over the board on compact tables (`useFloatingHeight` measures how far the bar reaches over the board, in either position, and gives the board stage the `insets` to keep it clear). Secondary text (legends, limits, reminders) goes behind `TableNotes`, the shared info disclosure, not in a permanent panel.
- `board`: a `BoardStage` wrapping the board at a fixed natural size. The stage fits it to the felt, adds pinch / wheel / keyboard zoom and drag to pan, and never shows scrollbars. Its zoom controls sit in the top-left corner and the fit view keeps them clear. Give it `insets` for other overlays drawn over it, and `data-stage-nopan` on elements that handle their own drag.

The table draws its own look from theme tokens: on the live game page the space around it becomes a quiet room (`--color-room`, vignette `--color-room-edge`), the felt (`--color-felt`) sits in a rail (`--color-rail*`) that drops a shadow onto the room (`--color-table-drop`), a pool of light (`--color-table-light`) falls on the centre and cards on the felt cast short shadows. Do not paint a background on the game root or the felt; text on them must use the text tokens, which the preferences contrast test checks on the room and felt. Keep bare text out of the band right under the felt, where the drop shadow falls (seat plates sit below it).

Lay the game's own material on the felt (`material` on `GameTable`, see `TableMaterial` there; every game has one, for example Borderwatch's frontier map in `components/tableMaterial.ts` and `TableMaterial.module.css`): a class in the game's folder that sets the paper colour, the drawn layers and the pool of light from tokens, as CSS gradients or a small inline SVG. Keep it quieter than the cards: few large shapes, thin lines, ink darker than the paper, and a paper that sits a step away in luminance from the card faces. Add its `--color-<name>-paper` and `--color-<name>-ink` tokens for all four themes in `global.css` (the pool of light and shaded edge, `--color-material-light` and `--color-material-edge`, are shared) and the material to `TABLE_MATERIALS` in `styles/__tests__/preferences-contrast.test.ts`, which caps its line contrast and checks card faces, text and the card rim on it. The player's table style preference (plain felt) and high contrast replace any material with the felt.
The table perspective preference can tilt the far seat and the felt away from the player. Hit testing, the board stage and card kit flights already follow the tilt; game code that turns client coordinates into board positions itself must map them with `readPlane` (`frontend/src/ui/plane/`).

Lay the board out in fixed pixels (the stage scales it), not in viewport or container units. Cards on the board should reuse the same face component as the hand, and show stacks as overlapping cascades rather than full cards side by side. Every game renders on `GameTable`; it keeps the `gv-board` and `gv-hand` test ids that `npm run test:fit` measures.

Wrap each seat's `Avatar` in `SeatReaction` (`frontend/src/ui/reactions/`), so players' quick reactions show beside their seat: `<SeatReaction playerId={id}><Avatar ... /></SeatReaction>`. The bubble overlays the name to the avatar's right and never moves the layout; outside the game page (no provider) the wrapper renders only the avatar.

Pick a target player at their seat: wrap each seat's plate in `SeatTarget` (`frontend/src/ui/seats/`) and provide the pick under way (open seats named after the action, blocked seats with their reason, the selected one, an optional follow-up popover) through `SeatTargetingProvider`. Preselect with `soleTarget` when a single seat can be picked.

Say public declarations (a guess, a declared type, a bid: anything a player would say out loud at the table) beside the speaker's seat: wrap the table in `SeatAnnouncements` (`frontend/src/ui/announcements/`) with every declaration the state shows, each with a stable `key`. `SeatReaction` draws them from the avatar; an own seat without an avatar places `<SeatAnnouncement playerId={me} standalone />` in its plate.

Show a private reveal (something only the local player learns: a card looked at, a piece lost at random) in `RevealDialog` fed by `useRevealQueue` (`frontend/src/ui/reveal/`), never only in a status line. Pass the hook the reveal the current state carries, with a `key` that stays the same while the same reveal is seen again; it captures the reveal on arrival and keeps it, one dialog at a time, until the player closes it, because servers usually drop a reveal on the next move.

### 7. Move hints

Decide what the game shows to every player and what only with the move hints setting, using the criterion in [games/hints/README.md](games/hints/README.md): rules, public state and the response to a card the player has already picked are always shown; bookkeeping, options before intent and one-move consequences are hints; strategy is never shown. Write the game's inventory in `docs/games/hints/<game>.md` (see [borderwatch.md](games/hints/borderwatch.md)) and read the setting only through `useHintsEnabled()`.

## Checklist

Backend:

- [ ] Engine in `services/game-server/games/mygame/mygame.go` + `init()` calling `games.Register(&MyGame{})`
- [ ] `_ "github.com/recess/game-server/games/mygame"` in `cmd/server/main.go` (and `cmd/bot-runner/main.go` if botted)
- [ ] JSON Schema for any new move payloads under `shared/schemas/` (run `make gen-types` after)
- [ ] Bot adapter in `games/mygame/adapter.go` + `init()` calling `botadapter.Register("mygame", ...)` — same package, no new blank import needed
- [ ] Bot benchmark (if botted): `games/mygame/bench.go` with `bench.Register`, a config in `benchmarks/bots/configs/`, the blank import in `cmd/botbench/main.go` and a first committed run
- [ ] Achievements (if any) in `shared/achievements/games/mygame/mygame.go` + blank import in `services/user-service/cmd/server/main.go`
- [ ] Routing entries in `scripts/test-routing.sh` if you added new HTTP endpoints
- [ ] Simultaneous phases (if any): `engine.SimultaneousGame`, with `ApplyMove` accepting each validated phase move in any apply order and `Withdraw` removing the leaver from the phase
- [ ] `testdata/moves.json` with one payload per renderer move builder and a `TestMoveFixtures_EngineAppliesThem` that runs `arena.CheckMoveFixtures` (see "Contracts shared by the frontend and the Go services" in `docs/testing.md`)

Frontend:

- [ ] Game package in `frontend/src/games/mygame/` with barrel export
- [ ] Every move payload built by a builder function (no inline payloads), checked against the engine's `testdata/moves.json` by `components/__tests__/moves.contract.test.ts` (`describeMoveFixtures`)
- [ ] `/** @package */` on all internal exports
- [ ] Registered in `frontend/src/games/registry.tsx` (renderer, rules, lobby preview and sound map)
- [ ] Lobby pitch (`lobby.showcase.pitch.mygame`), duration and modes (`features/lobby/gameShowcase.ts`)
- [ ] Every seat avatar wrapped in `SeatReaction` (quick reactions)
- [ ] Private reveals (if any) in `RevealDialog` through `useRevealQueue`
- [ ] Public declarations (if any) beside the seats through `SeatAnnouncements`
- [ ] Player targets (if any) picked at the seats through `SeatTarget`, never from a name list
- [ ] Hint inventory in `docs/games/hints/<game>.md`, with hints read through `useHintsEnabled()`
- [ ] Layout in `GameTable` with the board in a `BoardStage`; `npm run test:fit` green with the game's scenarios added to `tests/fit/fit.spec.ts`
- [ ] i18n entries in `src/locales/{en,es}.json` — game-specific strings under `mygame.*`, achievement strings under `achievements.{key}.*`
- [ ] No hardcoded user-visible text in the game package (card faces, aria labels, summaries); the game is listed in `AREAS` of `src/games/__tests__/localeKeys.test.ts`, which checks that the literal keys and key-map entries it passes to `t()` exist in both locales (strict areas also reject keys built at runtime)
