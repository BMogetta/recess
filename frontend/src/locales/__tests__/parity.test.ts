import { describe, expect, it } from 'vitest'
import en from '../en.json' with { type: 'json' }
import es from '../es.json' with { type: 'json' }

function flatKeys(obj: Record<string, unknown>, prefix = ''): string[] {
  return Object.entries(obj).flatMap(([k, v]) =>
    v && typeof v === 'object'
      ? flatKeys(v as Record<string, unknown>, `${prefix}${k}.`)
      : [`${prefix}${k}`],
  )
}

describe('locale parity', () => {
  it('en and es define the same keys', () => {
    const enKeys = new Set(flatKeys(en))
    const esKeys = new Set(flatKeys(es))
    expect([...enKeys].filter(k => !esKeys.has(k))).toEqual([])
    expect([...esKeys].filter(k => !enKeys.has(k))).toEqual([])
  })
})
