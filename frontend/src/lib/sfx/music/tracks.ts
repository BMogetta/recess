/**
 * Every background music track, self-hosted in `public/sfx/music/`.
 *
 * Files are Ogg Opus, re-encoded from the sources below: decoders drop the
 * Opus pre-skip, so a decoded buffer holds exactly the track and a loop
 * track loops without a gap. Tracks that are not loops had their leading and
 * trailing silence trimmed; they repeat with a crossfade instead. Each file
 * is named after its artist and title, so a URL never changes content (the
 * sfx engine caches it for good).
 *
 * Tracks under CC BY carry their exact credit line, which also goes in
 * docs/credits.md, the README and the music LICENSE.txt; `music.test.ts`
 * checks that. Tracks no place plays yet stay here so they can be assigned
 * later.
 */

/** Root-relative URL of a self-hosted music file. */
const music = (file: string) => `/sfx/music/${file}.ogg`

export type MusicLicence = 'cc0' | 'cc-by-3.0' | 'cc-by-4.0'

export interface MusicTrack {
  title: string
  artist: string
  /** Page the track was taken from. */
  source: string
  licence: MusicLicence
  /** Exact credit line; required for CC BY tracks. */
  credit?: string
  file: string
  /**
   * The track is made to loop: playing it again from the start right after
   * its end is seamless. Other tracks end, so they repeat with a crossfade.
   */
  loopable: boolean
}

export const MUSIC_TRACKS = {
  'the-old-tower-inn': {
    title: 'The Old Tower Inn',
    artist: 'RandomMind',
    source: 'https://opengameart.org/content/medieval-the-old-tower-inn',
    licence: 'cc0',
    file: music('randommind-the-old-tower-inn'),
    loopable: true,
  },
  'midnight-tale': {
    title: 'Midnight Tale',
    artist: 'Kevin MacLeod',
    source: 'https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1900004',
    licence: 'cc-by-4.0',
    credit:
      '"Midnight Tale" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/',
    file: music('kevin-macleod-midnight-tale'),
    loopable: false,
  },
  'lobby-time': {
    title: 'Lobby Time',
    artist: 'Kevin MacLeod',
    source: 'https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1600054',
    licence: 'cc-by-4.0',
    credit:
      '"Lobby Time" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/',
    file: music('kevin-macleod-lobby-time'),
    loopable: false,
  },
  'the-bards-tale': {
    title: "The Bard's Tale",
    artist: 'RandomMind',
    source: 'https://opengameart.org/content/medieval-the-bards-tale',
    licence: 'cc0',
    file: music('randommind-the-bards-tale'),
    loopable: true,
  },
  'minstrel-dance': {
    title: 'Minstrel Dance',
    artist: 'RandomMind',
    source: 'https://opengameart.org/content/medieval-minstrel-dance',
    licence: 'cc0',
    file: music('randommind-minstrel-dance'),
    loopable: true,
  },
  'kings-feast': {
    title: "King's Feast",
    artist: 'RandomMind',
    source: 'https://opengameart.org/content/medieval-kings-feast',
    licence: 'cc0',
    file: music('randommind-kings-feast'),
    loopable: true,
  },
  'suonatore-di-liuto': {
    title: 'Suonatore di Liuto',
    artist: 'Kevin MacLeod',
    source: 'https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1400023',
    licence: 'cc-by-4.0',
    credit:
      '"Suonatore di Liuto" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/',
    file: music('kevin-macleod-suonatore-di-liuto'),
    loopable: false,
  },
  'teller-of-the-tales': {
    title: 'Teller of the Tales',
    artist: 'Kevin MacLeod',
    source: 'https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1400020',
    licence: 'cc-by-4.0',
    credit:
      '"Teller of the Tales" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/',
    file: music('kevin-macleod-teller-of-the-tales'),
    loopable: false,
  },
  'dimly-lit': {
    title: 'Dimly lit',
    artist: 'iamoneabe',
    source: 'https://opengameart.org/content/dimly-lit',
    licence: 'cc0',
    file: music('iamoneabe-dimly-lit'),
    loopable: true,
  },
  'deadly-roulette': {
    title: 'Deadly Roulette',
    artist: 'Kevin MacLeod',
    source: 'https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1600033',
    licence: 'cc-by-4.0',
    credit:
      '"Deadly Roulette" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/',
    file: music('kevin-macleod-deadly-roulette'),
    loopable: false,
  },
  'dances-and-dames': {
    title: 'Dances and Dames',
    artist: 'Kevin MacLeod',
    source: 'https://incompetech.com/music/royalty-free/index.html?isrc=USUAN1100595',
    licence: 'cc-by-4.0',
    credit:
      '"Dances and Dames" Kevin MacLeod (incompetech.com), licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/',
    file: music('kevin-macleod-dances-and-dames'),
    loopable: false,
  },
  'laboratory-x11': {
    title: 'Laboratory X11',
    artist: 'Tsorthan Grove',
    source: 'https://opengameart.org/content/laboratory-x11',
    licence: 'cc0',
    file: music('tsorthan-grove-laboratory-x11'),
    loopable: true,
  },
  'morbid-technology': {
    title: 'Morbid Technology',
    artist: 'Tsorthan Grove',
    source: 'https://opengameart.org/content/morbid-technology',
    licence: 'cc0',
    file: music('tsorthan-grove-morbid-technology'),
    loopable: true,
  },
  'sci-fi-puzzle-in-game-2': {
    title: 'Sci-fi Puzzle In-Game 2',
    artist: 'MintoDog',
    source: 'https://opengameart.org/content/sci-fi-puzzle-in-game-2',
    licence: 'cc0',
    file: music('mintodog-sci-fi-puzzle-in-game-2'),
    loopable: true,
  },
  'net-infiltration': {
    title: 'Net Infiltration',
    artist: 'vitalezzz',
    source: 'https://opengameart.org/content/net-infiltration',
    licence: 'cc0',
    file: music('vitalezzz-net-infiltration'),
    loopable: true,
  },
  'brute-force': {
    title: 'Brute Force',
    artist: 'vitalezzz',
    source: 'https://opengameart.org/content/brute-force',
    licence: 'cc0',
    file: music('vitalezzz-brute-force'),
    loopable: true,
  },
  'corrupt-data-stream': {
    title: 'Corrupt Data Stream',
    artist: 'Tsorthan Grove',
    source: 'https://opengameart.org/content/corrupt-data-stream',
    licence: 'cc0',
    file: music('tsorthan-grove-corrupt-data-stream'),
    loopable: false,
  },
  'electric-city-part-1-loop': {
    title: 'Electric City (Part 1 loop)',
    artist: 'Tsorthan Grove',
    source: 'https://opengameart.org/content/electric-city',
    licence: 'cc0',
    file: music('tsorthan-grove-electric-city-part-1-loop'),
    loopable: true,
  },
  'dark-city': {
    title: 'Dark City',
    artist: 'cinameng',
    source: 'https://opengameart.org/content/dark-city-0',
    licence: 'cc0',
    file: music('cinameng-dark-city'),
    loopable: true,
  },
  'cozy-puzzle-in-game-2': {
    title: 'Cozy Puzzle In-Game 2',
    artist: 'MintoDog',
    source: 'https://opengameart.org/content/cozy-puzzle-in-game-2',
    licence: 'cc0',
    file: music('mintodog-cozy-puzzle-in-game-2'),
    loopable: true,
  },
  'cozy-puzzle-in-game-3': {
    title: 'Cozy Puzzle In-Game 3',
    artist: 'MintoDog',
    source: 'https://opengameart.org/content/cozy-puzzle-in-game-3',
    licence: 'cc0',
    file: music('mintodog-cozy-puzzle-in-game-3'),
    loopable: true,
  },
  'magic-puzzle-in-game-1': {
    title: 'Magic Puzzle In-Game 1',
    artist: 'MintoDog',
    source: 'https://opengameart.org/content/magic-puzzle-in-game-1',
    licence: 'cc0',
    file: music('mintodog-magic-puzzle-in-game-1'),
    loopable: true,
  },
  'flowerbed-fields-loop': {
    title: 'Flowerbed Fields (Loop)',
    artist: 'Zane Little Music',
    source: 'https://opengameart.org/content/flowerbed-fields-loop',
    licence: 'cc0',
    file: music('zane-little-music-flowerbed-fields-loop'),
    loopable: true,
  },
  'crystal-cave': {
    title: 'Crystal Cave + Mysterious Ambience (seamless loop)',
    artist: 'cynicmusic',
    source: 'https://opengameart.org/content/crystal-cave-mysterious-ambience-seamless-loop',
    licence: 'cc-by-3.0',
    credit:
      '"Crystal Cave + Mysterious Ambience (seamless loop)" by cynicmusic, pixelsphere.org / The Cynic Project (https://opengameart.org/content/crystal-cave-mysterious-ambience-seamless-loop), licensed under CC BY 3.0 (https://creativecommons.org/licenses/by/3.0/)',
    file: music('cynicmusic-crystal-cave-mysterious-ambience'),
    loopable: true,
  },
  '8bit-bossa': {
    title: '8bit Bossa',
    artist: 'Joth',
    source: 'https://opengameart.org/content/bossa-nova',
    licence: 'cc0',
    file: music('joth-8bit-bossa'),
    loopable: false,
  },
  'in-the-end': {
    title: 'In The End',
    artist: 'Holizna',
    source: 'https://opengameart.org/content/chill-chiptunes-collection',
    licence: 'cc0',
    file: music('holizna-in-the-end'),
    loopable: false,
  },
  'ice-cave': {
    title: 'Ice Cave (8 bit lofi)',
    artist: 'TAD',
    source: 'https://opengameart.org/content/8-bit-lofi-ice-cave',
    licence: 'cc0',
    file: music('tad-ice-cave-8-bit-lofi'),
    loopable: true,
  },
  'rainforest-night': {
    title: 'Rainforest Night',
    artist: 'yorgen (AustralWaves)',
    source:
      'https://opengameart.org/content/cc0-nature-rain-water-ambiences-11-long-field-recordings-%C2%B7-52-min',
    licence: 'cc0',
    file: music('yorgen-rainforest-night'),
    loopable: true,
  },
  'ocean-surf': {
    title: 'Ocean Surf',
    artist: 'yorgen (AustralWaves)',
    source:
      'https://opengameart.org/content/cc0-nature-rain-water-ambiences-11-long-field-recordings-%C2%B7-52-min',
    licence: 'cc0',
    file: music('yorgen-ocean-surf'),
    loopable: true,
  },
  'night-river-crickets-and-frogs': {
    title: 'Night River, Crickets and Frogs',
    artist: 'yorgen (AustralWaves)',
    source:
      'https://opengameart.org/content/cc0-nature-rain-water-ambiences-11-long-field-recordings-%C2%B7-52-min',
    licence: 'cc0',
    file: music('yorgen-night-river-crickets-and-frogs'),
    loopable: true,
  },
  'campfire-after-rain': {
    title: 'Campfire After Rain',
    artist: 'yorgen (AustralWaves)',
    source:
      'https://opengameart.org/content/cc0-nature-rain-water-ambiences-11-long-field-recordings-%C2%B7-52-min',
    licence: 'cc0',
    file: music('yorgen-campfire-after-rain'),
    loopable: true,
  },
} as const satisfies Record<string, MusicTrack>

export type MusicTrackId = keyof typeof MUSIC_TRACKS
