import { describe, expect, it } from 'vitest'
import {
  asSimultaneousCommit,
  asSimultaneousPhase,
  keepOwnMove,
  mergeCommit,
  withOwnCommit,
} from '../simultaneous-phase'

const phase = {
  phase_id: 4,
  players: ['a', 'b', 'c'],
  committed: ['b'],
  pending: ['a', 'c'],
}

describe('asSimultaneousPhase', () => {
  it('returns the phase', () => {
    expect(asSimultaneousPhase(phase)).toEqual(phase)
  })

  it('keeps the caller own move', () => {
    const own = { ...phase, own_move: { pick: 2 } }
    expect(asSimultaneousPhase(own)?.own_move).toEqual({ pick: 2 })
  })

  it('returns null outside a phase', () => {
    expect(asSimultaneousPhase(undefined)).toBeNull()
    expect(asSimultaneousPhase(null)).toBeNull()
  })

  it('returns null for a malformed phase', () => {
    expect(asSimultaneousPhase({ phase_id: 'x' })).toBeNull()
    expect(asSimultaneousPhase({ ...phase, pending: 'a' })).toBeNull()
  })

  it('drops fields it does not know', () => {
    expect(asSimultaneousPhase({ ...phase, later: true })).toEqual(phase)
  })
})

describe('asSimultaneousCommit', () => {
  it('returns the event', () => {
    const event = { session_id: 's', player_id: 'b', phase }
    expect(asSimultaneousCommit(event)).toEqual(event)
  })

  it('returns null for a malformed event', () => {
    expect(asSimultaneousCommit({ session_id: 's' })).toBeNull()
    expect(asSimultaneousCommit(null)).toBeNull()
  })
})

describe('mergeCommit', () => {
  const next = { ...phase, committed: ['b', 'c'], pending: ['a'] }

  it('takes the event lists and keeps the own move of the same phase', () => {
    expect(mergeCommit({ ...phase, own_move: { pick: 1 } }, next)).toEqual({
      ...next,
      own_move: { pick: 1 },
    })
  })

  it('drops an own move of another phase', () => {
    expect(mergeCommit({ ...phase, phase_id: 2, own_move: { pick: 1 } }, next)).toEqual(next)
    expect(mergeCommit(null, next)).toEqual(next)
  })
})

describe('keepOwnMove', () => {
  it('keeps the own move while the player is still committed', () => {
    const next = { ...phase, phase_id: 5, committed: ['a'], pending: ['c'] }
    expect(keepOwnMove({ ...phase, own_move: { pick: 2 } }, next, 'a')).toEqual({
      ...next,
      own_move: { pick: 2 },
    })
    expect(keepOwnMove({ ...phase, own_move: { pick: 2 } }, next, 'c')).toEqual(next)
    expect(keepOwnMove({ ...phase, own_move: { pick: 2 } }, null, 'a')).toBeNull()
  })
})

describe('withOwnCommit', () => {
  it('moves the player to committed in phase order and keeps the move', () => {
    expect(withOwnCommit(phase, 'a', { pick: 3 })).toEqual({
      ...phase,
      committed: ['a', 'b'],
      pending: ['c'],
      own_move: { pick: 3 },
    })
  })

  it('leaves a phase the player does not owe untouched', () => {
    expect(withOwnCommit(phase, 'b', { pick: 3 })).toBe(phase)
  })
})
