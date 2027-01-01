import { describe, expect, it } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import {
  GAME_SETTINGS,
  GAME_SETTINGS_GAME_IDS,
  hasGameSettings,
  resolveGameSetting,
} from '@/lib/gameSettings'
import en from '@/locales/en.json' with { type: 'json' }
import es from '@/locales/es.json' with { type: 'json' }

function lookup(locale: unknown, key: string): unknown {
  return key
    .split('.')
    .reduce<unknown>((o, k) => (o as Record<string, unknown> | undefined)?.[k], locale)
}

describe('resolveGameSetting', () => {
  it('reads the default when nothing is stored', () => {
    expect(resolveGameSetting(undefined, 'rootaccess', 'play_without_confirmation')).toBe(false)
    expect(resolveGameSetting({}, 'rootaccess', 'play_without_confirmation')).toBe(false)
    expect(resolveGameSetting({ rootaccess: {} }, 'rootaccess', 'play_without_confirmation')).toBe(
      false,
    )
  })

  it('reads the stored value', () => {
    const stored = { rootaccess: { play_without_confirmation: true } }
    expect(resolveGameSetting(stored, 'rootaccess', 'play_without_confirmation')).toBe(true)
  })

  it('ignores a stored value of the wrong type', () => {
    const stored = { rootaccess: { play_without_confirmation: 'yes' } }
    expect(resolveGameSetting(stored, 'rootaccess', 'play_without_confirmation')).toBe(false)
  })

  it('stores nothing by default', () => {
    expect(DEFAULT_SETTINGS.game_settings).toEqual({})
  })
})

describe('GAME_SETTINGS registry', () => {
  it('knows which games have settings', () => {
    expect(hasGameSettings('rootaccess')).toBe(true)
    expect(hasGameSettings('tictactoe')).toBe(false)
    expect(hasGameSettings('constructor')).toBe(false)
  })

  it('has a label and a description in both locales for every setting', () => {
    for (const gameId of GAME_SETTINGS_GAME_IDS) {
      for (const def of Object.values(GAME_SETTINGS[gameId])) {
        for (const key of [def.labelKey, def.descriptionKey]) {
          expect(lookup(en, key), `en ${key}`).toEqual(expect.any(String))
          expect(lookup(es, key), `es ${key}`).toEqual(expect.any(String))
        }
      }
    }
  })
})
