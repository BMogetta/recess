import { describe, expect, it } from 'vitest'
import { matchStableIds } from '../stableIds'

function counter() {
  let n = 0
  return () => `new${n++}`
}

describe('matchStableIds', () => {
  it('keeps ids for unchanged values, including duplicates, in order', () => {
    const prev = [
      { id: 'a', value: 'ping' },
      { id: 'b', value: 'ping' },
      { id: 'c', value: 'swap' },
    ]
    const { items, removed } = matchStableIds(prev, ['ping', 'swap', 'ping'], counter())
    expect(items.map(i => i.id)).toEqual(['a', 'c', 'b'])
    expect(removed).toEqual([])
  })

  it('assigns fresh ids to new values and reports removed ones', () => {
    const prev = [
      { id: 'a', value: 'ping' },
      { id: 'b', value: 'root' },
    ]
    const { items, removed } = matchStableIds(prev, ['ping', 'firewall'], counter())
    expect(items.map(i => i.id)).toEqual(['a', 'new0'])
    expect(removed.map(r => r.id)).toEqual(['b'])
  })

  it('treats avoided ids as the ones that left when duplicates are ambiguous', () => {
    const prev = [
      { id: 'a', value: 'ping' },
      { id: 'b', value: 'ping' },
    ]
    const { items, removed } = matchStableIds(prev, ['ping'], counter(), new Set(['a']))
    expect(items.map(i => i.id)).toEqual(['b'])
    expect(removed.map(r => r.id)).toEqual(['a'])
  })
})
