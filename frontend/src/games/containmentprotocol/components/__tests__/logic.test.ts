import { describe, expect, it } from 'vitest'
import {
  clueOptions,
  cluePayload,
  groupDiscard,
  isPlayable,
  knownPlayable,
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
      'horrible',
      'horrible',
      'mediocre',
      'mediocre',
      'honorable',
      'honorable',
      'excellent',
      'excellent',
      'extraordinary',
      'extraordinary',
      'legendary',
    ])
    // Advanced Mode (six systems) has its own top of the table.
    expect([0, 20, 24, 25, 29, 30].map(s => r(s, 30))).toEqual([
      'horrible',
      'excellent',
      'extraordinary',
      'legendaryAdvanced',
      'legendaryAdvanced',
      'divine',
    ])
  })

  it('a card is playable when it extends its stack by one', () => {
    const stacks = { RED: 2, BLUE: 0 }
    expect(isPlayable(stacks, 'RED', 3)).toBe(true)
    expect(isPlayable(stacks, 'RED', 2)).toBe(false)
    expect(isPlayable(stacks, 'BLUE', 1)).toBe(true)
    expect(isPlayable(stacks, 'GREEN', 1)).toBe(true)
    expect(isPlayable(stacks, '', 0)).toBe(false)
  })

  it('clues prove a hidden card playable only when every possibility is', () => {
    const stacks = { RED: 2, BLUE: 0, GREEN: 0 }
    const card = (colors: string[], values: number[]): HandCard => ({
      id: 9,
      color: '',
      value: 0,
      knowledge: { ...k, colors, values, touched: true },
    })
    expect(knownPlayable(stacks, card(['RED'], [3]))).toBe(true)
    expect(knownPlayable(stacks, card(['BLUE', 'GREEN'], [1]))).toBe(true)
    expect(knownPlayable(stacks, card(['RED', 'BLUE'], [1]))).toBe(false)
    expect(knownPlayable(stacks, card(['RED'], [3, 4]))).toBe(false)
    expect(knownPlayable(stacks, card([], [1]))).toBe(false)
  })
})
