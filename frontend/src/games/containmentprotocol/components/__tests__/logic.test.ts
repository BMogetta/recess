import { describe, expect, it } from 'vitest'
import {
  clueOptions,
  cluePayload,
  groupDiscard,
  teamRatingKey,
  touchedBy,
  turnOrder,
} from '../logic'
import type { HandCard } from '../types'

const k = { colors: [], values: [], color_clues: [], value_clue: 0, touched: false }
const hand: HandCard[] = [
  { id: 1, color: 'RED', value: 1, knowledge: k },
  { id: 2, color: 'MULTI', value: 3, knowledge: k },
  { id: 3, color: 'BLUE', value: 3, knowledge: k },
]

describe('containmentprotocol logic', () => {
  it('a color clue also points at multicolor cards', () => {
    expect(touchedBy(hand, { color: 'RED' })).toEqual([1, 2])
    expect(touchedBy(hand, { color: 'GREEN' })).toEqual([2])
    expect(touchedBy(hand, { value: 3 })).toEqual([2, 3])
  })

  it('lists every clue with what it touches; multicolor is never offered', () => {
    const opts = clueOptions(hand)
    expect(opts.map(o => o.key)).toEqual([
      'RED',
      'BLUE',
      'GREEN',
      'YELLOW',
      'WHITE',
      '1',
      '2',
      '3',
      '4',
      '5',
    ])
    expect(opts.find(o => o.key === '2')?.touched).toEqual([])
  })

  it('builds clue payloads', () => {
    expect(cluePayload('p2', { color: 'RED' })).toEqual({
      action: 'clue',
      target: 'p2',
      color: 'RED',
    })
    expect(cluePayload('p2', { value: 4 })).toEqual({ action: 'clue', target: 'p2', value: 4 })
  })

  it('orders teammates after the local player', () => {
    expect(turnOrder(['a', 'b', 'c', 'd'], 'c')).toEqual(['d', 'a', 'b'])
  })

  it('groups the discard pile by color', () => {
    const g = groupDiscard(
      [
        { id: 1, color: 'RED', value: 4 },
        { id: 2, color: 'RED', value: 1 },
      ],
      ['RED', 'BLUE'],
    )
    expect(g).toEqual([
      { color: 'RED', values: [1, 4] },
      { color: 'BLUE', values: [] },
    ])
  })

  it('maps scores to the rating table', () => {
    const r = (s: number, m = 25) => teamRatingKey(s, m).split('.').pop()
    expect([0, 5, 6, 10, 11, 15, 16, 20, 21, 24, 25].map(s => r(s))).toEqual([
      'catastrophic',
      'catastrophic',
      'critical',
      'critical',
      'partial',
      'partial',
      'success',
      'success',
      'elite',
      'elite',
      'perfect',
    ])
    expect(r(29, 30)).toBe('elite')
    expect(r(30, 30)).toBe('perfect')
  })
})
