import { describe, expect, it } from 'vitest'
import { borderwatchSoundEvents } from '../sounds'
import type { BorderwatchState, LastAction } from '../types'

function state(turn: number, lastAction: Partial<LastAction> | null, seq = turn): BorderwatchState {
  return {
    turn,
    seq,
    last_action: lastAction ? { player_id: 'p1', ...lastAction } : null,
  } as BorderwatchState
}

describe('borderwatch sound events', () => {
  it('deals on a fresh board and stays quiet on a reload mid-game', () => {
    expect(borderwatchSoundEvents(null, state(1, null))).toEqual(['deal'])
    expect(borderwatchSoundEvents(null, state(5, { action: 'draw', deck: 'troop' }))).toEqual([])
  })

  it.each([
    [{ action: 'play', card: 'CRIMSON_5', post: 2 }, ['play']],
    [{ action: 'play', card: 'ORD_BLIZZARD', post: 2 }, ['play_order']],
    [{ action: 'play', card: 'ORD_REDEPLOY', post: 2, to_post: -1 }, ['play_order', 'discard']],
    [{ action: 'claim', post: 4 }, ['claim']],
    [{ action: 'draw', deck: 'order' }, ['draw']],
    [{ action: 'scout_draw', deck: 'troop' }, ['scout_draw']],
    [{ action: 'scout_return' }, ['scout_return']],
    [{ action: 'pass' }, ['pass']],
    [{ action: 'timeout' }, []],
  ] as const)('sounds %o', (action, expected) => {
    const prev = state(3, { action: 'draw', deck: 'troop' })
    expect(borderwatchSoundEvents(prev, state(4, action as Partial<LastAction>))).toEqual(expected)
  })

  it('does not repeat a sound when the same action is sent again', () => {
    const s = state(4, { action: 'claim', post: 1 })
    expect(borderwatchSoundEvents(s, { ...s })).toEqual([])
  })

  it('sounds two claims in one turn', () => {
    const first = state(4, { action: 'claim', post: 1 })
    expect(borderwatchSoundEvents(first, state(4, { action: 'claim', post: 2 }))).toEqual(['claim'])
  })
})
