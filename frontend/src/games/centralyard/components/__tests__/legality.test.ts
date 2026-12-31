import { describe, expect, it } from 'vitest'
import { centralYardFixture } from '@/features/devtools/games-preview/centralYardFixtures'
import { centralyardStateSchema } from '@/lib/schema-generated.zod'
import {
  EMPTY_SELECTION,
  evaluateSelection,
  intentPayload,
  type Selection,
  sellableGoods,
} from '../legality'
import type { CentralYardState } from '../types'

const LOCAL = 'p-local'

function state(overrides: Partial<CentralYardState> = {}): CentralYardState {
  return { ...centralYardFixture('mid').state, ...overrides }
}

function sel(s: Partial<Selection>): Selection {
  return { ...EMPTY_SELECTION, ...s }
}

describe('evaluateSelection', () => {
  // mid fixture market: GUARD, CLOTHES, SHIV, SHIV, TEA
  // hand: SHIV, TEA, TEA, CIGS, CIGS, CLOTHES; favors 3

  it('asks for a selection when nothing is picked', () => {
    expect(evaluateSelection(state(), LOCAL, EMPTY_SELECTION)).toEqual({
      intent: null,
      problem: 'select',
    })
  })

  it('takes one market good', () => {
    const ev = evaluateSelection(state(), LOCAL, sel({ market: [2] }))
    expect(ev).toEqual({ intent: { kind: 'take_good', slot: 2 }, problem: null })
    expect(intentPayload(ev.intent!)).toEqual({ action: 'take_good', slot: 2 })
  })

  it('flags a full hand on take', () => {
    const s = state({ hand_counts: { [LOCAL]: 7, 'p-bot': 5 } })
    expect(evaluateSelection(s, LOCAL, sel({ market: [2] })).problem).toBe('handFull')
  })

  it('takes all guards, never as part of an exchange', () => {
    expect(evaluateSelection(state(), LOCAL, sel({ market: [0] })).intent).toEqual({
      kind: 'take_guards',
    })
    expect(evaluateSelection(state(), LOCAL, sel({ market: [0, 1] })).problem).toBe(
      'exchangeNoGuards',
    )
    expect(
      evaluateSelection(state(), LOCAL, sel({ market: [0], hand: ['GOOD_TEA'] })).problem,
    ).toBe('exchangeNoGuards')
  })

  it('builds a legal exchange with hand cards and guards', () => {
    const ev = evaluateSelection(
      state(),
      LOCAL,
      sel({ market: [3, 2], hand: ['GOOD_CIGS'], guards: 1 }),
    )
    expect(ev.problem).toBeNull()
    expect(intentPayload(ev.intent!)).toEqual({
      action: 'exchange',
      take_slots: [2, 3],
      give: ['GOOD_CIGS', 'UTIL_GUARD'],
    })
  })

  it('rejects exchanges that break section 5.2', () => {
    const s = state()
    expect(evaluateSelection(s, LOCAL, sel({ market: [1], hand: ['GOOD_TEA'] })).problem).toBe(
      'exchangeMin',
    )
    expect(evaluateSelection(s, LOCAL, sel({ market: [1, 2], hand: ['GOOD_TEA'] })).problem).toBe(
      'exchangeCount',
    )
    expect(
      evaluateSelection(s, LOCAL, sel({ market: [2, 4], hand: ['GOOD_TEA', 'GOOD_CIGS'] })).problem,
    ).toBe('exchangeSameType')
    // 6 goods in hand, give 2 guards for 2 goods: 8 > 7 (FAQ 2).
    expect(evaluateSelection(s, LOCAL, sel({ market: [1, 2], guards: 2 })).problem).toBe(
      'exchangeHandLimit',
    )
    expect(evaluateSelection(s, LOCAL, sel({ market: [1, 2] })).problem).toBe('exchangePickGive')
    expect(evaluateSelection(s, LOCAL, sel({ guards: 1 })).problem).toBe('exchangePickMarket')
  })

  it('sells one type with minimum sizes and previews tokens and bonus', () => {
    const s = state()
    expect(evaluateSelection(s, LOCAL, sel({ hand: ['GOOD_SHIV'] })).problem).toBe('sellMin')
    expect(evaluateSelection(s, LOCAL, sel({ hand: ['GOOD_TEA', 'GOOD_CIGS'] })).problem).toBe(
      'sellOneType',
    )
    const ev = evaluateSelection(s, LOCAL, sel({ hand: ['GOOD_TEA', 'GOOD_TEA'] }))
    expect(ev.problem).toBeNull()
    expect(ev.sell).toEqual({ tokens: [3, 2], bonusTier: null })

    const four = centralYardFixture('sellBonus').state
    const clothes = evaluateSelection(
      four,
      LOCAL,
      sel({ hand: ['GOOD_CLOTHES', 'GOOD_CLOTHES', 'GOOD_CLOTHES', 'GOOD_CLOTHES'] }),
    )
    expect(clothes.sell).toEqual({ tokens: [5, 3, 3, 2], bonusTier: 'BON_4' })
    expect(intentPayload(clothes.intent!)).toEqual({
      action: 'sell',
      good: 'GOOD_CLOTHES',
      count: 4,
    })
  })

  it('omits the bonus when that pile is empty', () => {
    const s = state({ bonus_counts: { BON_3: 0, BON_4: 6, BON_5: 5 } })
    const ev = evaluateSelection(s, LOCAL, sel({ hand: ['GOOD_TEA', 'GOOD_TEA', 'GOOD_TEA'] }))
    expect(ev.sell?.bonusTier).toBeNull()
  })
})

describe('sellableGoods', () => {
  it('lists goods held in a legal sale size: two for expensive goods, one otherwise', () => {
    const goods = sellableGoods([
      'GOOD_TEA',
      'GOOD_PHONE',
      'UTIL_GUARD',
      'GOOD_SHIV',
      'GOOD_SHIV',
      'GOOD_CIGS',
    ])
    expect([...goods].sort()).toEqual(['GOOD_CIGS', 'GOOD_SHIV', 'GOOD_TEA'])
  })
})

describe('preview fixtures', () => {
  it.each([
    'start',
    'mid',
    'sellBonus',
    'roundEnd',
    'gameOver',
    'opponentTurn',
    'spectator',
  ] as const)('%s matches the generated state schema', scenario => {
    expect(() => centralyardStateSchema.parse(centralYardFixture(scenario).state)).not.toThrow()
  })
})
