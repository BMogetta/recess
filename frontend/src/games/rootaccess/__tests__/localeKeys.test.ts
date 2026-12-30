import { describe, expect, it } from 'vitest'
import en from '@/locales/en.json' with { type: 'json' }
import es from '@/locales/es.json' with { type: 'json' }

// Every source file of the game, as text. Tests are excluded: they may use
// keys on purpose to check fallbacks.
const sources = import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/__tests__/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

// Key maps hold the game's own keys; other dotted strings (sound ids) are not keys.
const GAME_KEY = /^rootaccess\.[\w.]+$/

/** Keys passed to t() as literals, plus the game's key-shaped literals (key maps). */
function usedKeys(): { keys: Set<string>; dynamic: string[] } {
  const keys = new Set<string>()
  const dynamic: string[] = []
  for (const [file, text] of Object.entries(sources)) {
    for (const m of text.matchAll(/\bt\(\s*([^\s,)][^,)]*)/g)) {
      const arg = m[1].trim()
      const literal = arg.match(/^(['"`])([^'"`$]+)\1$/)
      if (literal) keys.add(literal[2])
      else if (!/^[A-Z_]+\[\w+\]$/.test(arg)) dynamic.push(`${file}: t(${arg}`)
    }
    for (const m of text.matchAll(/(['"`])([\w.]+)\1/g)) {
      if (GAME_KEY.test(m[2])) keys.add(m[2])
    }
    // A key built at runtime cannot be checked; keep key maps literal.
    for (const m of text.matchAll(/`rootaccess\.[^`]*\$\{[^`]*`/g)) {
      dynamic.push(`${file}: ${m[0]}`)
    }
  }
  return { keys, dynamic }
}

function lookup(locale: unknown, key: string): unknown {
  return key.split('.').reduce<unknown>((node, part) => {
    if (node && typeof node === 'object') return (node as Record<string, unknown>)[part]
    return undefined
  }, locale)
}

describe('Root Access locale keys', () => {
  const { keys, dynamic } = usedKeys()

  it('finds the keys the components use', () => {
    expect(keys.size).toBeGreaterThan(20)
    expect(keys).toContain('rootaccess.cardEffects.encrypted_key')
  })

  it('only passes literal keys or key-map lookups to t()', () => {
    expect(dynamic).toEqual([])
  })

  it.each([
    ['en', en],
    ['es', es],
  ])('every key resolves to a string in %s', (_, locale) => {
    const missing = [...keys].filter(k => typeof lookup(locale, k) !== 'string')
    expect(missing).toEqual([])
  })
})
