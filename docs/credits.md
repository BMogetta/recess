# Credits and third-party asset licences

Assets bundled with the frontend that come from other projects. Each one
keeps its licence file next to the files it covers.

## Fonts

The font family preference faces under `frontend/public/fonts/<family>/`
carry their SIL Open Font License as `OFL.txt`; Special Elite carries its
Apache 2.0 licence as `fonts/SPECIAL-ELITE-LICENSE.txt`.

## Cursor sets

The cursor style preference (Settings > Appearance > Cursor) offers the
system cursors (the default) and three bundled sets from two sources. Both
are CC0 1.0 (public domain dedication): bundling and modification are
allowed and attribution is not required, but it is given here.

| Set | Source | Author | Licence | Files |
|-----|--------|--------|---------|-------|
| `clean` | [Mocu](https://github.com/sevmeyer/mocu-xcursor), white variant (commit `efdd712`) | sevmeyer | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `frontend/public/cursors/clean/`, licence in `LICENSE.txt` |
| `ink` | [Mocu](https://github.com/sevmeyer/mocu-xcursor), black variant (commit `efdd712`) | sevmeyer | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `frontend/public/cursors/ink/`, licence in `LICENSE.txt` |
| `tabletop` | [Cursor Pack](https://kenney.nl/assets/cursor-pack) 1.1, Outline style | Kenney ([kenney.nl](https://www.kenney.nl)) | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `frontend/public/cursors/tabletop/`, the pack's `License.txt` as `LICENSE.txt` |

### How the files were made

- Mocu ships SVG sources (24px grid) with placeholder colours and a hotspot
  circle. They were recoloured with Mocu's own theme colours (white: fill
  `#fcfcfc`, stroke `#222222`; black: fill `#111111`, stroke `#f9f9f9`;
  shadow `#000000` at 10%), the hotspot circle hidden, and rendered at 4/3
  scale so the canvas is 32px. Hotspots are Mocu's own, scaled the same way
  (as its build script rounds them). The animated `wait` and `progress`
  sources are used at their first frame only.
- The Kenney pack's Outline SVGs are 32px already and were rendered as is.
  The pack has no hotspot data; hotspots were set by hand on the tip of
  each arrow and pointing finger, and at the centre of the symmetric shapes.
- Every cursor is rendered to a 32px PNG and a 64px `@2x` PNG with a
  transparent background. All are static.

### Cursor map and hotspots

Hotspots are in CSS pixels on the 32px image (x, y). The same numbers are in
`frontend/src/styles/preferences.css`.

| Token | `clean` / `ink` (Mocu file) | Hotspot | `tabletop` (Kenney file) | Hotspot |
|-------|-----------------------------|---------|--------------------------|---------|
| `default`, `auto` | `default.svg` | 1, 1 | `gauntlet_default.svg` | 3, 2 |
| `pointer` | `pointer.svg` | 9, 3 | `hand_point.svg` | 10, 3 |
| `text` | `text.svg` | 15, 15 | `bracket_a_vertical.svg` | 16, 16 |
| `grab` | `grab.svg` | 13, 13 | `hand_open.svg` | 16, 16 |
| `grabbing` | `grabbing.svg` | 13, 13 | `hand_closed.svg` | 16, 16 |
| `not-allowed` | `not-allowed.svg` | 16, 16 | `cursor_disabled.svg` | 2, 2 |
| `wait` | `wait.svg` (first frame) | 16, 16 | `busy_hourglass_outline.svg` | 16, 16 |
| `progress` | `progress.svg` (first frame) | 1, 1 | `cursor_busy.svg` | 2, 2 |

### Visibility

Every set draws a light shape with a dark outline (`clean`, `tabletop`) or
a dark shape with a light outline (`ink`), so each cursor reads on light and
dark surfaces in every theme, and each is at least as large as the usual
system cursor at the same scale. High contrast always resets the cursor
tokens to the system cursors, which follow the operating system's own
pointer size and contrast settings.

### Sets considered and not bundled

- [phinger-cursors](https://github.com/phisch/phinger-cursors): CC BY-SA
  4.0, which would put share-alike terms on the modified files; its sources
  are a Figma document only.
- [Bibata](https://github.com/ful1e5/Bibata_Cursor): GPL-3.0; the
  permissive CC0 sets above cover the same states.

## UI sounds

The interface sound profiles (Settings > Sound > Interface sounds) play files
self-hosted in `frontend/public/sfx/ui/`. Its `LICENSE.txt` lists every file
with its source, licence and the events it plays; which file each event plays
in each profile is in [ui-sounds.md](frontend/ui-sounds.md). The files were
trimmed and loudness-matched for Recess, and some are quieter versions
(`-min`) or layered from two source files.

| Source | Author | Licence | Files (prefix) |
|--------|--------|---------|----------------|
| [Interface Sounds](https://kenney.nl/assets/interface-sounds) | Kenney ([kenney.nl](https://www.kenney.nl)) | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `i-` |
| [Digital Audio](https://kenney.nl/assets/digital-audio) | Kenney | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `d-` |
| [Impact Sounds](https://kenney.nl/assets/impact-sounds) | Kenney | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `m-`, and `x-bell-double` (two Impact Sounds bells layered) |
| [The Essential Retro Video Game Sound Effects Collection [512 sounds]](https://opengameart.org/content/512-sound-effects-8-bit-style) | Juhani Junkala (SubspaceAudio) | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `o-` |
| Generated for Recess with a small synthesiser script | Recess | Original work, under the project licence | `g-`, and `x-dm-send-1-down5-soft` |
| The room chat chime the app played before these files | Unknown | Unknown: an existing Recess asset whose origin was not recorded | `r-chat-chime`, `r-chat-chime-min` |

CC0 needs no attribution; it is given here. No CC BY or share-alike material
is used. The chat chime is the one file without a known source: replace it if
its origin turns out to carry terms the project cannot meet.

The card, chip and dice files the games play (served from the sound CDN, see
`frontend/src/lib/sfx/catalog.ts`) are byte-identical to the files of Kenney's
[Casino Audio](https://kenney.nl/assets/casino-audio), CC0 1.0.

## Background music

The lobby music profiles (Settings > Sound > Lobby music) and each game's
music play files self-hosted in `frontend/public/sfx/music/`. Its
`LICENSE.txt` lists every file with its source and licence; which tracks
play where is in [sound.md](frontend/sound.md#background-music). Every file
was re-encoded from the source MP3 to Ogg Opus for gapless loops, and the
tracks that are not loops had their leading and trailing silence trimmed.
The only other changes are these:

- Ice Cave (8 bit lofi): a 160 s section (20 s to 180 s of the original,
  whose music repeats every 32 s) closed into a loop with a 1 s crossfade,
  leaving out the intro and the fade-out.
- The four yorgen (AustralWaves) field recordings: a section of each long
  recording (120 s, or 75 s for Campfire After Rain) closed into a loop with
  a 3 s crossfade. Campfire After Rain was also raised in level, with a
  limiter on the loudest crackles.

Some tracks are not played anywhere yet; they are kept so they can be
assigned later.

| Track | Artist | Licence | File |
|-------|--------|---------|------|
| [Crystal Cave + Mysterious Ambience (seamless loop)](https://opengameart.org/content/crystal-cave-mysterious-ambience-seamless-loop) | cynicmusic | [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/) | `cynicmusic-crystal-cave-mysterious-ambience.ogg` |
| [Dances and Dames](https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1100595) | Kevin MacLeod | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | `kevin-macleod-dances-and-dames.ogg` |
| [Deadly Roulette](https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1600033) | Kevin MacLeod | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | `kevin-macleod-deadly-roulette.ogg` |
| [Lobby Time](https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1600054) | Kevin MacLeod | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | `kevin-macleod-lobby-time.ogg` |
| [Midnight Tale](https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1900004) | Kevin MacLeod | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | `kevin-macleod-midnight-tale.ogg` |
| [Suonatore di Liuto](https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1400023) | Kevin MacLeod | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | `kevin-macleod-suonatore-di-liuto.ogg` |
| [Teller of the Tales](https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1400020) | Kevin MacLeod | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | `kevin-macleod-teller-of-the-tales.ogg` |
| [Dark City](https://opengameart.org/content/dark-city-0) | cinameng | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `cinameng-dark-city.ogg` |
| [In The End](https://opengameart.org/content/chill-chiptunes-collection) (from Chill Chiptunes) | Holizna | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `holizna-in-the-end.ogg` |
| [Dimly lit](https://opengameart.org/content/dimly-lit) | iamoneabe | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `iamoneabe-dimly-lit.ogg` |
| [8bit Bossa](https://opengameart.org/content/bossa-nova) | Joth | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `joth-8bit-bossa.ogg` |
| [Cozy Puzzle In-Game 2](https://opengameart.org/content/cozy-puzzle-in-game-2) | MintoDog | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `mintodog-cozy-puzzle-in-game-2.ogg` |
| [Cozy Puzzle In-Game 3](https://opengameart.org/content/cozy-puzzle-in-game-3) | MintoDog | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `mintodog-cozy-puzzle-in-game-3.ogg` |
| [Magic Puzzle In-Game 1](https://opengameart.org/content/magic-puzzle-in-game-1) | MintoDog | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `mintodog-magic-puzzle-in-game-1.ogg` |
| [Sci-fi Puzzle In-Game 2](https://opengameart.org/content/sci-fi-puzzle-in-game-2) | MintoDog | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `mintodog-sci-fi-puzzle-in-game-2.ogg` |
| [King's Feast](https://opengameart.org/content/medieval-kings-feast) | RandomMind | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `randommind-kings-feast.ogg` |
| [Minstrel Dance](https://opengameart.org/content/medieval-minstrel-dance) | RandomMind | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `randommind-minstrel-dance.ogg` |
| [The Bard's Tale](https://opengameart.org/content/medieval-the-bards-tale) | RandomMind | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `randommind-the-bards-tale.ogg` |
| [The Old Tower Inn](https://opengameart.org/content/medieval-the-old-tower-inn) | RandomMind | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `randommind-the-old-tower-inn.ogg` |
| [Ice Cave (8 bit lofi)](https://opengameart.org/content/8-bit-lofi-ice-cave) | TAD | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `tad-ice-cave-8-bit-lofi.ogg` |
| [Corrupt Data Stream](https://opengameart.org/content/corrupt-data-stream) | Tsorthan Grove | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `tsorthan-grove-corrupt-data-stream.ogg` |
| [Electric City (Part 1 loop)](https://opengameart.org/content/electric-city) | Tsorthan Grove | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `tsorthan-grove-electric-city-part-1-loop.ogg` |
| [Laboratory X11](https://opengameart.org/content/laboratory-x11) | Tsorthan Grove | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `tsorthan-grove-laboratory-x11.ogg` |
| [Morbid Technology](https://opengameart.org/content/morbid-technology) | Tsorthan Grove | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `tsorthan-grove-morbid-technology.ogg` |
| [Brute Force](https://opengameart.org/content/brute-force) | vitalezzz | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `vitalezzz-brute-force.ogg` |
| [Net Infiltration](https://opengameart.org/content/net-infiltration) | vitalezzz | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `vitalezzz-net-infiltration.ogg` |
| [Campfire After Rain](https://opengameart.org/content/cc0-nature-rain-water-ambiences-11-long-field-recordings-%C2%B7-52-min) ("Fire After Rain Forest") | yorgen (AustralWaves) | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `yorgen-campfire-after-rain.ogg` |
| [Night River, Crickets and Frogs](https://opengameart.org/content/cc0-nature-rain-water-ambiences-11-long-field-recordings-%C2%B7-52-min) ("Night River Crickets Frogs") | yorgen (AustralWaves) | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `yorgen-night-river-crickets-and-frogs.ogg` |
| [Ocean Surf](https://opengameart.org/content/cc0-nature-rain-water-ambiences-11-long-field-recordings-%C2%B7-52-min) ("Ocean Surf Chuburna") | yorgen (AustralWaves) | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `yorgen-ocean-surf.ogg` |
| [Rainforest Night](https://opengameart.org/content/cc0-nature-rain-water-ambiences-11-long-field-recordings-%C2%B7-52-min) ("Rainforest Night Guatemala") | yorgen (AustralWaves) | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `yorgen-rainforest-night.ogg` |
| [Flowerbed Fields (Loop)](https://opengameart.org/content/flowerbed-fields-loop) | Zane Little Music | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) | `zane-little-music-flowerbed-fields-loop.ogg` |

The CC BY tracks are credited with these exact lines:

- "Crystal Cave + Mysterious Ambience (seamless loop)" by cynicmusic, pixelsphere.org / The Cynic Project (https://opengameart.org/content/crystal-cave-mysterious-ambience-seamless-loop), licensed under CC BY 3.0 (https://creativecommons.org/licenses/by/3.0/)
- "Dances and Dames" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
- "Deadly Roulette" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
- "Lobby Time" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
- "Midnight Tale" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
- "Suonatore di Liuto" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
- "Teller of the Tales" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/

CC0 needs no attribution; it is given here.
