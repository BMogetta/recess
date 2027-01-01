import type { PlayerSettingMap } from '@/lib/schema-generated.zod'
import type { MusicMode } from './modes'
import type { MusicTrackId } from './tracks'

/**
 * A place with background music: a lobby music profile (everything outside a
 * game) or a game. Its tracks play in its mode (see modes.ts).
 */
export interface MusicPlace {
  /** Unique across places; a place change crossfades only when it differs. */
  key: string
  mode: MusicMode
  tracks: readonly MusicTrackId[]
}

/** The `lobby_music` setting: a lobby profile id or `off`. */
export type LobbyMusicSetting = NonNullable<PlayerSettingMap['lobby_music']>
export const LOBBY_MUSIC_OFF = 'off' satisfies LobbyMusicSetting

export interface LobbyMusicProfile extends MusicPlace {
  id: Exclude<LobbyMusicSetting, typeof LOBBY_MUSIC_OFF>
  /** i18n key of the name shown in Settings. */
  labelKey: string
}

/**
 * The lobby music profiles, in the order Settings lists them; the first is
 * the default. Adding one: add its id to the `lobby_music` enum in
 * shared/schemas/defs/player_setting_map.json, run `make gen-types`, add the
 * entry here and its label to the locales.
 */
export const LOBBY_MUSIC_PROFILES: readonly LobbyMusicProfile[] = [
  {
    id: 'tavern',
    key: 'lobby:tavern',
    labelKey: 'settings.lobbyMusicTavern',
    mode: 'shuffle',
    tracks: ['the-old-tower-inn', 'midnight-tale', 'suonatore-di-liuto'],
  },
  {
    id: 'lounge',
    key: 'lobby:lounge',
    labelKey: 'settings.lobbyMusicLounge',
    mode: 'random-loop',
    tracks: ['lobby-time', 'dimly-lit', 'cozy-puzzle-in-game-2'],
  },
  {
    id: 'retro',
    key: 'lobby:retro',
    labelKey: 'settings.lobbyMusicRetro',
    mode: 'shuffle',
    tracks: ['flowerbed-fields-loop', 'crystal-cave', '8bit-bossa', 'in-the-end', 'ice-cave'],
  },
  {
    id: 'nature',
    key: 'lobby:nature',
    labelKey: 'settings.lobbyMusicNature',
    mode: 'random-loop',
    tracks: [
      'rainforest-night',
      'ocean-surf',
      'night-river-crickets-and-frogs',
      'campfire-after-rain',
    ],
  },
]

/** Each game's music, fixed per game, by game id. */
export const GAME_MUSIC: Readonly<Record<string, MusicPlace>> = {
  borderwatch: {
    key: 'game:borderwatch',
    mode: 'random-loop',
    tracks: ['the-bards-tale', 'minstrel-dance', 'kings-feast'],
  },
  bureaucracy: {
    key: 'game:bureaucracy',
    mode: 'random-loop',
    tracks: ['lobby-time', 'deadly-roulette', 'dimly-lit'],
  },
  forgedprovenance: {
    key: 'game:forgedprovenance',
    mode: 'random-loop',
    tracks: ['dimly-lit', 'deadly-roulette', 'lobby-time'],
  },
  centralyard: {
    key: 'game:centralyard',
    mode: 'random-loop',
    tracks: ['dimly-lit', 'deadly-roulette', 'dances-and-dames'],
  },
  containmentprotocol: {
    key: 'game:containmentprotocol',
    mode: 'random-loop',
    tracks: ['laboratory-x11', 'morbid-technology'],
  },
  rootaccess: {
    key: 'game:rootaccess',
    mode: 'shuffle',
    tracks: ['electric-city-part-1-loop', 'net-infiltration', 'brute-force', 'dark-city'],
  },
  tictactoe: {
    key: 'game:tictactoe',
    mode: 'ordered',
    tracks: ['cozy-puzzle-in-game-2', 'magic-puzzle-in-game-1', 'cozy-puzzle-in-game-3'],
  },
}

/**
 * A stored `lobby_music` value this build can play: `off`, a known profile,
 * or the default profile for anything else (a profile removed after the
 * player chose it).
 */
export function normalizeLobbyMusic(setting: string | undefined): LobbyMusicSetting {
  if (setting === LOBBY_MUSIC_OFF) return LOBBY_MUSIC_OFF
  return (LOBBY_MUSIC_PROFILES.find(p => p.id === setting) ?? LOBBY_MUSIC_PROFILES[0]).id
}

/** The lobby place for a `lobby_music` setting: none for `off`. */
export function lobbyMusicPlace(setting: string | undefined): MusicPlace | null {
  const id = normalizeLobbyMusic(setting)
  return LOBBY_MUSIC_PROFILES.find(p => p.id === id) ?? null
}

/**
 * Where the player is: a game page plays that game's music; anywhere else a
 * signed-in player hears the lobby profile they chose.
 */
export function currentMusicPlace(input: {
  signedIn: boolean
  gameId: string | null
  lobbyMusic: string | undefined
}): MusicPlace | null {
  if (!input.signedIn) return null
  if (input.gameId) return GAME_MUSIC[input.gameId] ?? null
  return lobbyMusicPlace(input.lobbyMusic)
}
