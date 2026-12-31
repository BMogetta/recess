import { describe, expect, it } from 'vitest'
import { dropIndex, moveId, orderHand } from '../handOrder'
import type { CardEntry } from '../types'

const hand: CardEntry<number>[] = [5, 2, 9, 2].map((v, i) => ({ id: `c${i}`, data: v }))
const ids = (es: CardEntry<number>[]) => es.map(e => e.id)

describe('orderHand', () => {
  it('keeps draw order for drawn and for a mode the game has no key for', () => {
    expect(ids(orderHand(hand, 'drawn', {}))).toEqual(['c0', 'c1', 'c2', 'c3'])
    expect(ids(orderHand(hand, 'suit', { value: v => [v] }))).toEqual(['c0', 'c1', 'c2', 'c3'])
  })

  it('sorts stably by the key, element by element', () => {
    expect(ids(orderHand(hand, 'value', { value: v => [v] }))).toEqual(['c1', 'c3', 'c0', 'c2'])
    expect(ids(orderHand(hand, 'type', { type: v => [v % 2, -v] }))).toEqual([
      'c1',
      'c3',
      'c2',
      'c0',
    ])
  })

  it('puts numbers before strings and shorter keys first', () => {
    const mixed: CardEntry<string>[] = ['b', '1', 'a'].map(id => ({ id, data: id }))
    const key = (c: string) => (/\d/.test(c) ? [Number(c)] : [c])
    expect(orderHand(mixed, 'value', { value: key }).map(e => e.id)).toEqual(['1', 'a', 'b'])
  })

  it('follows the manual order and appends cards it does not know yet', () => {
    expect(ids(orderHand(hand, 'manual', {}, ['c2', 'gone', 'c0']))).toEqual([
      'c2',
      'c0',
      'c1',
      'c3',
    ])
  })
})

describe('moveId', () => {
  it('moves an id to an index, clamped, and ignores unknown ids', () => {
    expect(moveId(['a', 'b', 'c'], 'a', 2)).toEqual(['b', 'c', 'a'])
    expect(moveId(['a', 'b', 'c'], 'c', 0)).toEqual(['c', 'a', 'b'])
    expect(moveId(['a', 'b', 'c'], 'b', 9)).toEqual(['a', 'c', 'b'])
    expect(moveId(['a', 'b'], 'x', 0)).toEqual(['a', 'b'])
  })
})

describe('dropIndex', () => {
  it('counts the other cards left of the drop point', () => {
    expect(dropIndex(5, [10, 20, 30])).toBe(0)
    expect(dropIndex(25, [10, 20, 30])).toBe(2)
    expect(dropIndex(99, [10, 20, 30])).toBe(3)
  })
})
