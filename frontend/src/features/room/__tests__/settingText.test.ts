import i18n from 'i18next'
import { afterEach, describe, expect, it } from 'vitest'
import type { LobbySetting } from '@/lib/schema-generated.zod'
import en from '@/locales/en.json' with { type: 'json' }
import es from '@/locales/es.json' with { type: 'json' }
// Every setting GET /games serves, per game. game-server's
// TestLobbySettingsFixture keeps it in step with the Go definitions.
import fixture from '../../../../../services/game-server/cmd/server/testdata/lobby_settings.json' with {
  type: 'json',
}
import { localizeSetting, settingTextKeys } from '../settingText'

const gameSettings = fixture as Record<string, LobbySetting[]>

function lookup(tree: unknown, path: string): unknown {
  return path
    .split('.')
    .reduce<unknown>(
      (node, part) =>
        node && typeof node === 'object' ? (node as Record<string, unknown>)[part] : undefined,
      tree,
    )
}

/** The first candidate key the locale defines as a string, like i18next resolves it. */
function resolve(locale: unknown, gameId: string, settingKey: string, suffix: string) {
  for (const key of settingTextKeys(gameId, settingKey)) {
    const value = lookup(locale, `${key}.${suffix}`)
    if (typeof value === 'string') return value
  }
  return undefined
}

describe('room setting locale strings', () => {
  it('the fixture lists every game with settings', () => {
    expect(Object.keys(gameSettings).length).toBeGreaterThan(0)
  })

  for (const [lang, locale] of [
    ['en', en],
    ['es', es],
  ] as const) {
    it(`${lang} names every setting, description and option of every game`, () => {
      const missing: string[] = []
      for (const [gameId, settings] of Object.entries(gameSettings)) {
        for (const s of settings) {
          const where = `${gameId}.${s.key}`
          if (!resolve(locale, gameId, s.key, 'label')) missing.push(`${where} label`)
          if (s.description && !resolve(locale, gameId, s.key, 'description')) {
            missing.push(`${where} description`)
          }
          for (const opt of s.options ?? []) {
            if (!resolve(locale, gameId, s.key, `options.${opt.value}`)) {
              missing.push(`${where} option ${opt.value}`)
            }
          }
        }
      }
      expect(missing).toEqual([])
    })
  }
})

describe('localizeSetting', () => {
  afterEach(async () => {
    await i18n.changeLanguage('en')
  })

  const rematch = gameSettings.tictactoe.find(s => s.key === 'rematch_first_mover_policy')

  it('renders a platform setting in the player language', async () => {
    expect(rematch).toBeDefined()
    await i18n.changeLanguage('es')
    const out = localizeSetting(i18n.t, 'tictactoe', rematch as LobbySetting)
    expect(out.label).toBe('Primer turno en la revancha')
    expect(out.options?.find(o => o.value === 'winner_first')?.label).toBe('Empieza el ganador')
    expect(out.default).toBe(rematch?.default)
  })

  it('prefers the game entry over the platform one', async () => {
    await i18n.changeLanguage('es')
    const variant = gameSettings.containmentprotocol.find(s => s.key === 'variant') as LobbySetting
    expect(localizeSetting(i18n.t, 'containmentprotocol', variant).options?.[1].label).toBe(
      'Avanzado (6 sistemas, multicolor)',
    )
  })

  it('falls back to the server text for an unknown setting', async () => {
    await i18n.changeLanguage('es')
    const unknown: LobbySetting = {
      key: 'brand_new',
      label: 'Brand new',
      description: 'Server text',
      type: 'select',
      default: 'a',
      options: [{ value: 'a', label: 'Option A' }],
    }
    const out = localizeSetting(i18n.t, 'tictactoe', unknown)
    expect(out.label).toBe('Brand new')
    expect(out.description).toBe('Server text')
    expect(out.options?.[0].label).toBe('Option A')
  })

  it('leaves a setting without description without one', () => {
    const bare: LobbySetting = { key: 'first_mover_seat', label: 'Seat', type: 'int', default: '0' }
    expect(localizeSetting(i18n.t, 'tictactoe', bare).description).toBeUndefined()
  })
})
