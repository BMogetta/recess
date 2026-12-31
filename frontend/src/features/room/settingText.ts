import type { TFunction } from 'i18next'
import type { LobbySetting } from '@/lib/schema-generated.zod'

const ROOT = 'room.settingText'

/**
 * Locale keys tried for a room setting, most specific first: the game's own
 * entry (a game may declare a key another game also uses, with other
 * options), then the platform entry shared by every game.
 */
export function settingTextKeys(gameId: string, settingKey: string): string[] {
  return [`${ROOT}.games.${gameId}.${settingKey}`, `${ROOT}.platform.${settingKey}`]
}

/**
 * Returns the setting with its name, description and option labels in the
 * player's language. game-server sends them in English; they stay as the
 * fallback for a setting the locale files do not know yet.
 */
export function localizeSetting(t: TFunction, gameId: string, setting: LobbySetting): LobbySetting {
  const keys = settingTextKeys(gameId, setting.key)
  const pick = (suffix: string, fallback: string) =>
    t(
      keys.map(k => `${k}.${suffix}`),
      { defaultValue: fallback },
    )
  return {
    ...setting,
    label: pick('label', setting.label),
    description: setting.description
      ? pick('description', setting.description)
      : setting.description,
    options: setting.options?.map(opt => ({
      ...opt,
      label: pick(`options.${opt.value}`, opt.label),
    })),
  }
}
