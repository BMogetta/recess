# Sound

All audio goes through the SFX engine in `frontend/src/lib/sfx/`. Code never
plays a catalog file directly: games play events from their sound map, and the
rest of the app plays UI events through the player's UI sound profile.

## Layers

| Module | Role |
|---|---|
| `catalog.ts` | Every sound file by key (`card.play`, `chip.stack`, ...). An empty URL (or empty array) is a slot whose file does not exist yet. |
| `engine.ts` | `sfx.play(id, { category })`: fetches, caches and plays one file. The category (by default the key's prefix) picks the volume channel and the gating. |
| `soundMap.ts` | A sound map is a fixed set of events, each with a catalog key or `null`. `playCue` plays one and is silent for `null`, an unknown key or a missing file, so a map is declared in full before its files exist. |
| `gameSounds.ts` | Game maps: `defineGameSounds(events, map)` and `playSound(game, event)`. |
| `useGameSounds.ts` | Hook that diffs consecutive game states and plays the events a game's deriver returns. |
| `uiSounds.ts` | The ten UI events (see [ui-sounds.md](ui-sounds.md)) and the selectable profiles. |

What the engine respects for every sound:

- `mute_all` silences everything.
- Volume is `volume_master` times the category's channel: `volume_sfx` (game,
  card, chip and dice sounds), `volume_ui` (UI and chat), `volume_notifications`
  (notifications and the queue) and `volume_music`.
- `notify_sound` off silences the `notification` and `queue` categories; the
  do not disturb window silences `notification`.
- Where the browser has no Web Audio, nothing is fetched or played.

## Game sound maps

Each game package has a `components/sounds.ts`, exported through its barrel and listed in
`GAME_SOUNDS` (`src/games/registry.tsx`). It declares every event of the game
with the sound we chose; players do not pick game sounds. Every map includes
the session events, which the shared game page plays:

| Event | Played by |
|---|---|
| `start` | the game page, when the session loads (players only) |
| `my_turn` | the game socket, when a move makes it the local player's turn |
| `timer_warning` | the turn timer entering its last 10 seconds on the local player's turn, if the timer warning setting is on |
| `win`, `lose`, `tie` | the game page on game over (team result for cooperative games) |

The game's own events are played by its renderer: Root Access calls
`playSound(rootAccessSounds, event)` from its effects; the other games pass a
pure deriver (`(prev, next) => events`, `prev` null on the first render) to
`useGameSounds`, which reads the server's `last_action` so opponents' moves
sound too. A deriver step can carry a delay to land with an animation;
`playSound` scales any delay by the animation speed preference (half at fast,
none when animations are off).

Current maps (events with `null` are silent until a file is chosen; `game.*`
keys are slots whose files do not exist yet):

| Game | Events with a sound | Silent events |
|---|---|---|
| Root Access | deal, draw, play (own card), discard (an opponent's card), debugger_pull, shuffle (new round), token_gain | round_end, elimination, session events |
| Borderwatch | deal, play, play_order, discard (Redeploy off the board), draw, scout_draw, scout_return, claim | pass, session events |
| Central Yard | deal, take_good, take_guards, exchange, sell, bonus, seal | market_refill, round_end, session events |
| Containment Protocol | deal, clue, play, fault, discard, draw, bonus_clue | final_round, session events |
| Tic-Tac-Toe | place | line, session events |

The dice kit (`DiceTray`) plays `die.throw` for one die and `dice.throw` for
several when a roll starts; a game that sounds rolls through its own map
passes `sound={false}`.

### Adding a game or an event

1. Add the event to the game's `sounds.ts` list and give it a catalog key or
   `null`. The type then requires the map entry, and
   `src/lib/sfx/__tests__/soundMaps.test.ts` checks every map covers exactly
   its declared events with catalog keys.
2. Play it from the renderer (`playSound` or the deriver).
3. A new game adds its `sounds.ts`, exports the map from its barrel and lists
   it in `GAME_SOUNDS`.

New files go into `catalog.ts` (see `audio-assets.md` for sources and
licences); filling an empty slot makes every map that uses it audible.

## UI sound profiles

The `ui_sound_profile` player setting (Settings > Sound > Interface) picks one
map for the UI events, stored in the player settings so it follows the player
across devices:

| Profile | Sounds |
|---|---|
| `classic` (default) | Interface clicks and chimes; the player's own room chat messages are silent |
| `tabletop` | Wood, plank, bell and glass impacts, like objects on a table |
| `minimal` | Softer, quieter sounds; the player's own chat messages and DMs are silent. Replaces `quiet`: a stored `quiet` reads as `minimal` |
| `retro` | 8-bit blips |
| `off` | None |

Every profile maps all ten events. The events, their trigger points and the
current file of each event in each profile are in
[ui-sounds.md](ui-sounds.md).

Each UI event keeps its own category whatever file the profile uses, so a
plank knock standing in for a DM still follows the notification volume, the
notification sound toggle and do not disturb. Button sounds come from one
document listener (`listenForButtonSounds`) for `.btn` buttons, silent while a
game page is open (its dialogs included). DMs from the player whose
conversation is open sound as chat messages, not as DM alerts. Error toasts
play the `error` event, once per burst.

Replays render the real game renderers, so stepping a replay sounds each move
like live play.

## Background music

Music is not built yet. It should reuse the same structure: a sound map of
music events (for example `lobby`, `in_game`, `victory`) played with the
`music` category, so `volume_music`, mute and the profile model apply, with a
setting for the music profile if players get to choose. Looping and
crossfading belong in the engine, not in the map.
