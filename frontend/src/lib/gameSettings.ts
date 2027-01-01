/**
 * Per-game player settings: one registry that the Settings dialog, the game
 * table and the games themselves read. Values live in the `game_settings`
 * player setting (game id to key to value), so they follow the player across
 * devices; a missing game or key reads as the default declared here, which is
 * the behaviour before the setting existed.
 *
 * Adding a setting to a game:
 *  1. Add its key to that game's block of `game_settings` in
 *     shared/schemas/defs/player_setting_map.json (a new game needs its block
 *     too) and run `make gen-types`.
 *  2. Declare it below with its default and its locale keys (en and es).
 *  3. Read it in the game with `useGameSettingValue(gameId, key)`.
 * The Settings "Games" category and the table's game settings button list it
 * without further work.
 *
 * Only settings that change how the player operates the table belong here,
 * never settings that change game rules.
 */

/** A setting shown as an on/off switch. */
export interface ToggleGameSetting {
  type: 'toggle'
  default: boolean
  /** Locale key of the switch label. */
  labelKey: string
  /** Locale key of the help line under the label. */
  descriptionKey: string
}

/** Settings by game id, then key. Extend this record to add one. */
export const GAME_SETTINGS = {
  rootaccess: {
    play_without_confirmation: {
      type: 'toggle',
      default: false,
      labelKey: 'gameSettings.rootaccess.playWithoutConfirmation',
      descriptionKey: 'gameSettings.rootaccess.playWithoutConfirmationDescription',
    },
  },
} as const satisfies Record<string, Record<string, ToggleGameSetting>>

export type GameSettingsGameId = keyof typeof GAME_SETTINGS

/** Keys of one game's settings. */
export type GameSettingKey<G extends GameSettingsGameId> = keyof (typeof GAME_SETTINGS)[G] & string

/** Game ids that have settings, in registry order. */
export const GAME_SETTINGS_GAME_IDS = Object.keys(GAME_SETTINGS) as GameSettingsGameId[]

/** Whether a game has any setting to show. */
export function hasGameSettings(gameId: string): gameId is GameSettingsGameId {
  return (GAME_SETTINGS_GAME_IDS as string[]).includes(gameId)
}

/** The declaration of one setting. */
export function gameSettingDef<G extends GameSettingsGameId>(
  gameId: G,
  key: GameSettingKey<G>,
): ToggleGameSetting {
  return (GAME_SETTINGS as Record<string, Record<string, ToggleGameSetting>>)[gameId][key]
}

/** The shape of the stored `game_settings` value. */
export type StoredGameSettings = Partial<Record<string, Partial<Record<string, unknown>>>>

/** One setting's value: the stored one when it is a boolean, else the default. */
export function resolveGameSetting<G extends GameSettingsGameId>(
  stored: StoredGameSettings | undefined,
  gameId: G,
  key: GameSettingKey<G>,
): boolean {
  const def = gameSettingDef(gameId, key)
  const value = stored?.[gameId]?.[key]
  return typeof value === 'boolean' ? value : def.default
}
