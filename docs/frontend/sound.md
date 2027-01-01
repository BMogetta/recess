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
| `music/` | Background music (see [Background music](#background-music)). |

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
| Bureaucracy | deal, offer, look, pass_on, reveal, take (into a tray), sanction | session events |
| Forged Provenance | place, bid, reveal, seal, cursed (the forgery turns up), lose_crate, eliminated | pass, session events |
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

Music lives in `frontend/src/lib/sfx/music/` and plays on the engine's
AudioContext through the `music` category's channel: volume is
`volume_master` times `volume_music`, times a fixed `MUSIC_GAIN` of 0.5 so
music sits under the game and UI sounds, and `mute_all` (or either volume at
0) stops it within a fraction of a second. Music does not depend on reduce motion or the
animation speed, and it keeps playing in a hidden tab like every other sound.

| Module | Role |
|---|---|
| `tracks.ts` | Every track by id: title, artist, source, licence, exact credit line for CC BY, file, and whether it is made to loop. |
| `places.ts` | The places with music: the lobby profiles (`LOBBY_MUSIC_PROFILES`, data-driven, in Settings order) and each game's music (`GAME_MUSIC`, by game id). |
| `modes.ts` | Pure mode logic: which track plays first and which next. |
| `player.ts` | Playback: loops, crossfades, volume. |
| `useMusic.ts` | `useBackgroundMusic` (app shell) picks the place; `useGameMusic(gameId)` (game route) marks a game page as open. |

### Where music plays

A signed-in player hears the lobby profile they chose everywhere outside a
game (lobby, rooms, profiles, replays). The live game page plays that game's
music from the loading screen on; players do not choose it, and the lobby
setting does not turn it off (the music volume does). The game's music
outlives the page by two seconds when the next page is another game page or a
room page, so a rematch (which remounts the page and loads the new session, or
falls back to the room) keeps it playing; leaving for any other page (the lobby after a forfeit) releases it at
once and the lobby music crossfades in. Signed out, nothing plays.

The `lobby_music` player setting (Settings > Sound > Lobby music) stores the
profile id or `off`, in the player settings like `ui_sound_profile`. A stored
value outside the schema enum (a removed profile) reads as the default
profile, in user-service and in the client's cached copy.

| Place | Mode | Tracks |
|---|---|---|
| Lobby: Tavern (`tavern`, default) | shuffle | The Old Tower Inn, Midnight Tale, Suonatore di Liuto |
| Lobby: Lounge (`lounge`) | random-loop | Lobby Time, Dimly lit, Cozy Puzzle In-Game 2 |
| Lobby: Retro (`retro`) | shuffle | Flowerbed Fields (Loop), Crystal Cave + Mysterious Ambience, 8bit Bossa, In The End, Ice Cave (8 bit lofi) |
| Lobby: Nature (`nature`) | random-loop | Rainforest Night, Ocean Surf, Night River, Crickets and Frogs, Campfire After Rain |
| Borderwatch | random-loop | The Bard's Tale, Minstrel Dance, King's Feast |
| Bureaucracy | random-loop | Lobby Time, Deadly Roulette, Dimly lit |
| Forged Provenance | random-loop | Dimly lit, Deadly Roulette, Lobby Time |
| Central Yard | random-loop | Dimly lit, Deadly Roulette, Dances and Dames |
| Containment Protocol | random-loop | Laboratory X11, Morbid Technology |
| Root Access | shuffle | Electric City (Part 1 loop), Net Infiltration, Brute Force, Dark City |
| Tic-Tac-Toe | ordered | Cozy Puzzle In-Game 2, Magic Puzzle In-Game 1, Cozy Puzzle In-Game 3 |

Teller of the Tales, Sci-fi Puzzle In-Game 2 and Corrupt Data Stream ship
but no place plays them yet.

### Modes

| Mode | Behaviour |
|---|---|
| `loop-one` | The first track, looped. |
| `random-loop` | One track picked at random on entering the place, looped until the player leaves. |
| `shuffle` | Every track once in random order, then a new order; never the same track twice in a row. |
| `ordered` | The tracks in list order, then again from the first. |

### Playback

- A place change crossfades (`PLACE_CROSSFADE_S`, 1 s) from what plays now to the new place's
  first track; a next track already scheduled for a handover is dropped. Staying in the same place (a rematch of the same game, a
  volume change) does not restart it.
- A track that repeats for the whole visit and is made to loop is looped by
  the buffer source, sample-exact. Any other track hands over to the next
  one, or to itself, with a crossfade that ends when the track does. When the
  next track fails to load, the current one plays to its end and the track
  after is tried.
- Only the tracks being played are decoded (a decoded track takes tens of
  megabytes), and decoded buffers are not kept; the file bytes stay in the
  engine's persistent cache. Nothing is fetched while music is silent.
- Browsers keep audio suspended until a user gesture, so after a reload the
  music starts on the first press or key.

### Files

Tracks are self-hosted in `frontend/public/sfx/music/` as Ogg Opus, with
their sources and licences in that directory's `LICENSE.txt` and in
[credits](../credits.md#background-music). Opus decoders drop the encoder
pre-skip, so a decoded loop track has no gap at its seam (MP3 decoding adds
padding that clicks on every loop). nginx serves `/sfx/` with long-lived
cache headers and answers a missing file with a 404, never `index.html`.

### Adding a track or a place

1. Re-encode the source to Ogg Opus with `ffmpeg -i <source> -map_metadata -1
   -c:a libopus -b:a 64k -vbr on -application audio <artist>-<title>.ogg`
   (for a track that is not a loop, trim leading and trailing silence
   first), put it in `public/sfx/music/` and list it in `LICENSE.txt`.
2. Add it to `tracks.ts`; a CC BY track needs its exact credit line in
   `credit`, `docs/credits.md` and the README Credits section.
3. Name it in a place in `places.ts`. A new lobby profile also needs its id
   in the `lobby_music` enum of `shared/schemas/defs/player_setting_map.json`
   (then `make gen-types`) and a label in every locale.

`src/lib/sfx/__tests__/music.test.ts` checks every game has music, every
place names known tracks, the profiles match the schema enum, the shipped
files match the catalog, and every CC BY credit line is in the docs.
