import { describe, expect, it } from 'vitest'
import { containmentProtocolSoundEvents } from '../sounds'
import type { ContainmentProtocolState } from '../types'

type Action = NonNullable<ContainmentProtocolState['last_action']>

function state(turn: number, action: Partial<Action> | null, finalRound = false) {
  return {
    turn,
    final_round: finalRound,
    last_action: action
      ? {
          player_id: 'a',
          success: false,
          fault: false,
          bonus_clue: false,
          drew: false,
          ...action,
        }
      : null,
  } as ContainmentProtocolState
}

describe('containment protocol sound events', () => {
  it('deals before the first action, and not on a reload', () => {
    expect(containmentProtocolSoundEvents(null, state(1, null))).toEqual(['deal'])
    expect(containmentProtocolSoundEvents(null, state(6, { action: 'clue' }))).toEqual([])
  })

  it.each([
    [{ action: 'clue', target: 'b', color: 'RED' }, ['clue']],
    [{ action: 'play', success: true, drew: true }, ['play', { event: 'draw', delayMs: 350 }]],
    [{ action: 'play', success: false, fault: true, drew: false }, ['fault']],
    [
      { action: 'play', success: true, bonus_clue: true, drew: true },
      ['play', 'bonus_clue', { event: 'draw', delayMs: 350 }],
    ],
    [{ action: 'discard', drew: false }, ['discard']],
    [{ action: 'timeout' }, []],
  ] as const)('sounds %o', (action, expected) => {
    const prev = state(3, { action: 'clue' })
    expect(containmentProtocolSoundEvents(prev, state(4, action as Partial<Action>))).toEqual(
      expected,
    )
  })

  it('marks the start of the final round once', () => {
    const prev = state(10, { action: 'clue' })
    const next = state(11, { action: 'discard', drew: true }, true)
    expect(containmentProtocolSoundEvents(prev, next)).toContain('final_round')
    expect(containmentProtocolSoundEvents(next, state(12, { action: 'clue' }, true))).toEqual([
      'clue',
    ])
  })
})
