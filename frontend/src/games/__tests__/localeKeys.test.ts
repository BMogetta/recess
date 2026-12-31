import { describe, expect, it } from 'vitest'
import en from '@/locales/en.json' with { type: 'json' }
import es from '@/locales/es.json' with { type: 'json' }

// Every source file of the game renderers and the game screen around them, as
// text. Tests are excluded: they may use keys on purpose to check fallbacks.
const sources = import.meta.glob<string>(
  ['../*/**/*.{ts,tsx}', '../../features/game/*.{ts,tsx}', '!../**/__tests__/**'],
  { query: '?raw', import: 'default', eager: true },
)

interface Area {
  /** Source path prefix, relative to this test. */
  dir: string
  /** Locale namespaces the area owns: key-shaped literals under them (key
   * maps) must resolve too. */
  namespaces: string[]
  /** Every key passed to t() must be a literal or a key-map lookup. */
  strict: boolean
}

const AREAS: Record<string, Area> = {
  'Root Access': { dir: '../rootaccess/', namespaces: ['rootaccess'], strict: true },
  'Tic-Tac-Toe': { dir: '../tictactoe/', namespaces: ['ttt'], strict: true },
  Borderwatch: { dir: '../borderwatch/', namespaces: ['borderwatch'], strict: false },
  'Central Yard': { dir: '../centralyard/', namespaces: ['centralyard'], strict: false },
  'Containment Protocol': {
    dir: '../containmentprotocol/',
    namespaces: ['containmentprotocol'],
    strict: false,
  },
  Bureaucracy: { dir: '../bureaucracy/', namespaces: ['bureaucracy'], strict: false },
  'Forged Provenance': {
    dir: '../forgedprovenance/',
    namespaces: ['forgedprovenance'],
    strict: false,
  },
  // Game names are looked up with a default value, so the shell is not strict.
  'Game screen': { dir: '../../features/game/', namespaces: ['game.replay'], strict: false },
}

interface Usage {
  /** Full keys: literal t() arguments, Trans keys and key-map entries. */
  keys: Set<string>
  /** Static heads of template keys (`ns.group.${x}`): each must be a group. */
  groups: Set<string>
  /** t() arguments that are neither literals nor key-map lookups. */
  dynamic: string[]
}

function usage(area: Area): Usage {
  const keys = new Set<string>()
  const groups = new Set<string>()
  const dynamic: string[] = []
  const nsLiteral = new RegExp(
    `^(${area.namespaces.map(n => n.replace('.', '\\.')).join('|')})\\.[\\w.]+$`,
  )
  for (const [file, text] of Object.entries(sources)) {
    if (!file.startsWith(area.dir)) continue
    for (const m of text.matchAll(/\bt\(\s*([^\s,)][^,)]*)/g)) {
      const arg = m[1].trim()
      const literal = arg.match(/^(['"`])([^'"`$]+)\1$/)
      const template = arg.match(/^`([\w.]+)\.\$\{[^`]*`$/)
      if (literal) keys.add(literal[2])
      else if (template) {
        groups.add(template[1])
        if (area.strict) dynamic.push(`${file}: t(${arg}`)
      } else if (area.strict && !/^[A-Z_]+\[[\w.]+\]$/.test(arg)) dynamic.push(`${file}: t(${arg}`)
    }
    // In strict areas a key built at runtime cannot be checked, wherever it
    // is built (a key map entry, a helper): keep every key literal.
    if (area.strict) {
      for (const ns of area.namespaces) {
        const built = new RegExp(`\`${ns.replace('.', '\\.')}\\.[^\`]*\\$\\{[^\`]*\``, 'g')
        for (const m of text.matchAll(built)) dynamic.push(`${file}: ${m[0]}`)
      }
    }
    for (const m of text.matchAll(/i18nKey=['"]([\w.]+)['"]/g)) keys.add(m[1])
    for (const m of text.matchAll(/(['"`])([\w.]+)\1/g)) {
      if (!nsLiteral.test(m[2])) continue
      // Hotkey action ids (`borderwatch.claim`) look like locale keys: the
      // object keys of a game's shortcuts.ts and lookups in its *_HOTKEYS
      // catalog. Their `meta` names are the locale keys.
      const at = m.index ?? 0
      const isObjectKey = text.slice(at + m[0].length).startsWith(':')
      if (file.endsWith('/shortcuts.ts') && isObjectKey) continue
      if (/_HOTKEYS\[$/.test(text.slice(Math.max(0, at - 9), at))) continue
      // A literal ending in a dot is the head of keys built at runtime.
      if (m[2].endsWith('.')) groups.add(m[2].slice(0, -1))
      else keys.add(m[2])
    }
  }
  return { keys, groups, dynamic }
}

function lookup(locale: unknown, key: string): unknown {
  return key.split('.').reduce<unknown>((node, part) => {
    if (node && typeof node === 'object') return (node as Record<string, unknown>)[part]
    return undefined
  }, locale)
}

/** A key resolves to a string, or to plural forms (key_one, key_other). */
function resolves(locale: unknown, key: string): boolean {
  if (typeof lookup(locale, key) === 'string') return true
  return ['one', 'other'].every(form => typeof lookup(locale, `${key}_${form}`) === 'string')
}

const LOCALES = [
  ['en', en],
  ['es', es],
] as const

describe.each(Object.entries(AREAS))('%s locale keys', (_, area) => {
  const { keys, groups, dynamic } = usage(area)

  it('finds the keys the components use', () => {
    expect(keys.size).toBeGreaterThan(0)
  })

  it.runIf(area.strict)('only passes literal keys or key-map lookups to t()', () => {
    expect(dynamic).toEqual([])
  })

  it.each(LOCALES)('every key resolves to a string in %s', (_, locale) => {
    const missing = [...keys].filter(k => !resolves(locale, k))
    expect(missing).toEqual([])
  })

  it.each(LOCALES)('every template key group exists in %s', (_, locale) => {
    const missing = [...groups].filter(g => {
      const node = lookup(locale, g)
      return !node || typeof node !== 'object'
    })
    expect(missing).toEqual([])
  })
})

describe('Root Access locale keys', () => {
  it('sees the card text and emblem key maps', () => {
    const { keys } = usage(AREAS['Root Access'])
    expect(keys.size).toBeGreaterThan(20)
    expect(keys).toContain('rootaccess.cardEffects.encrypted_key')
    expect(keys).toContain('rootaccess.emblems.root')
  })
})
