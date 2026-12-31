import { describe, expect, it } from 'vitest'
import { asSimultaneousCommit, asSimultaneousPhase } from '../simultaneous-phase'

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
