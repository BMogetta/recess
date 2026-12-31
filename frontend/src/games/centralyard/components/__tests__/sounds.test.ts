import { describe, expect, it } from 'vitest'
import { centralYardSoundEvents } from '../sounds'
import type { CentralYardState } from '../types'

type Action = NonNullable<CentralYardState['last_action']>

function state(over: Partial<CentralYardState> & { action?: Partial<Action> | null }) {
  const { action = null, ...rest } = over
  return {
    round: 1,
    round_turns: 0,
    phase: 'playing',
    seals: { a: 0, b: 0 },
    last_round: null,
    last_action: action ? { player_id: 'a', ...action } : null,
    ...rest,
  } as CentralYardState
}

describe('central yard sound events', () => {
  it('deals on the first round and stays quiet on a reload mid-round', () => {
    expect(centralYardSoundEvents(null, state({}))).toEqual(['deal'])
    expect(centralYardSoundEvents(null, state({ round_turns: 3 }))).toEqual([])
  })

  it.each([
    [{ action: 'take_good', slots: [1] }, ['take_good']],
    [{ action: 'take_guards', count: 2 }, ['take_guards']],
    [{ action: 'exchange', taken: ['GOOD_TEA'], given: ['GOOD_CIGS'] }, ['exchange']],
    [{ action: 'sell', good: 'GOOD_TEA', count: 2 }, ['sell']],
    [{ action: 'sell', good: 'GOOD_TEA', count: 4, bonus_tier: 'four' }, ['sell', 'bonus']],
    [{ action: 'take_good', slots: [1], refilled: [1] }, ['take_good', 'market_refill']],
  ] as const)('sounds %o', (action, expected) => {
    const prev = state({ round_turns: 1 })
    expect(
      centralYardSoundEvents(prev, state({ round_turns: 2, action: action as Partial<Action> })),
    ).toEqual(expected)
  })

  it('ends a round, awards the seal and deals the next round after a pause', () => {
    const prev = state({ round_turns: 9, action: { action: 'take_good', slots: [0] } })
    const next = state({
      round: 2,
      round_turns: 0,
      seals: { a: 1, b: 0 },
      last_round: { round: 1 } as CentralYardState['last_round'],
      action: { action: 'sell', good: 'GOOD_PHONE', count: 1 },
    })
    expect(centralYardSoundEvents(prev, next)).toEqual([
      'sell',
      'round_end',
      'seal',
      { event: 'deal', delayMs: 600 },
    ])
  })

  it('ends the last round without a new deal', () => {
    const prev = state({ round: 3, round_turns: 9, seals: { a: 1, b: 1 } })
    const next = state({
      round: 3,
      phase: 'game_over',
      seals: { a: 2, b: 1 },
      last_round: { round: 3 } as CentralYardState['last_round'],
    })
    expect(centralYardSoundEvents(prev, next)).toEqual(['round_end', 'seal'])
  })
})
